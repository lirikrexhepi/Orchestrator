package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"composer/internal/skills"
)

type InstalledMCPServer struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Source     string   `json:"source"` // "claude", "antigravity", "codex", "opencode", "project"
	SourcePath string   `json:"sourcePath"`
	Transport  string   `json:"transport"` // "stdio", "http", "sse"
	Command    string   `json:"command,omitempty"`
	Args       []string `json:"args,omitempty"`
	URL        string   `json:"url,omitempty"`
	EnvKeys    []string `json:"envKeys,omitempty"`
	Enabled    bool     `json:"enabled"`
}

var (
	mcpOverridesMu   sync.Mutex
	mcpConfigWriteMu sync.Mutex
	mcpNameRe        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
	mcpTargetOrder   = []string{"antigravity", "claude", "codex", "opencode"}
)

type ConnectAppInput struct {
	Name      string            `json:"name"`
	Transport string            `json:"transport"` // "http", "sse", or "stdio"
	URL       string            `json:"url,omitempty"`
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Targets   []string          `json:"targets,omitempty"`
}

type ConnectAppResult struct {
	Name           string   `json:"name"`
	UpdatedTargets []string `json:"updatedTargets"`
	Errors         []string `json:"errors,omitempty"`
}

func (a *App) ListInstalledSkills(projectCwd string) []skills.Info {
	cwd := strings.TrimSpace(projectCwd)
	if cwd == "" && a != nil {
		cwd = a.resolveCwd("")
	}
	out := skills.List(cwd)
	if out == nil {
		return []skills.Info{}
	}
	return out
}

func (a *App) ReadSkillFile(path string) (string, error) {
	return skills.ReadFile(path)
}

func (a *App) ListInstalledMCPServers(projectCwd string) []InstalledMCPServer {
	cwd := strings.TrimSpace(projectCwd)
	if cwd == "" && a != nil {
		cwd = a.resolveCwd("")
	}
	home, _ := os.UserHomeDir()
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	overrides := loadMCPOverrides(mcpOverridesPath())
	list := scanInstalledMCPServers(home, claudeDir, cwd, overrides)

	// Surface Orchestrator's standalone orchestrator-bots MCP server so agents can
	// inspect/trigger bots without bloating the primary orchestrator MCP.
	if a != nil && a.botsMCP != nil {
		ep := a.botsMCP.Endpoint()
		enabled := true
		if pref, err := a.GetUserPreference(botsMCPEnabledKey); err == nil && pref == "false" {
			enabled = false
		}
		list = append([]InstalledMCPServer{{
			ID:         "orchestrator:orchestrator-bots",
			Name:       "orchestrator-bots",
			Source:     "project",
			SourcePath: "Built-in standalone Bots MCP (privilege-separated)",
			Transport:  "http",
			URL:        ep.URL,
			Enabled:    enabled,
		}}, list...)
	}
	return list
}

func (a *App) ToggleMCPServer(id string, enabled bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("mcp server id is required")
	}
	if id == "orchestrator:orchestrator-bots" {
		_ = a.SetUserPreference(botsMCPEnabledKey, fmt.Sprintf("%t", enabled))
		if a.botsMCP != nil {
			if enabled {
				return a.botsMCP.Start()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return a.botsMCP.Close(ctx)
		}
		return nil
	}
	return setMCPOverride(mcpOverridesPath(), id, enabled)
}

func (a *App) ListMCPTargets() []string {
	home, _ := os.UserHomeDir()
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	return detectMCPTargetsAt(home, claudeDir)
}

func (a *App) ConnectMCPApp(input ConnectAppInput) (ConnectAppResult, error) {
	home, _ := os.UserHomeDir()
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	return connectMCPAppAt(home, claudeDir, mcpOverridesPath(), input)
}

func (a *App) DisconnectMCPApp(name string, targets []string) (ConnectAppResult, error) {
	home, _ := os.UserHomeDir()
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	return disconnectMCPAppAt(home, claudeDir, mcpOverridesPath(), name, targets)
}

func detectMCPTargetsAt(home, _ string) []string {
	if home == "" {
		return []string{"antigravity", "claude"}
	}
	pathExists := func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	}
	var out []string
	if pathExists(filepath.Join(home, ".gemini", "antigravity")) {
		out = append(out, "antigravity")
	}
	if pathExists(filepath.Join(home, ".claude.json")) || pathExists(filepath.Join(home, ".claude")) {
		out = append(out, "claude")
	}
	if pathExists(filepath.Join(home, ".codex")) {
		out = append(out, "codex")
	}
	if pathExists(filepath.Join(home, ".config", "opencode")) {
		out = append(out, "opencode")
	}
	if len(out) == 0 {
		return []string{"antigravity", "claude"}
	}
	return out
}

func normalizeMCPTargets(targets []string) []string {
	allowed := map[string]bool{
		"antigravity": true,
		"claude":      true,
		"codex":       true,
		"opencode":    true,
	}
	seen := map[string]bool{}
	var out []string
	for _, raw := range targets {
		t := strings.ToLower(strings.TrimSpace(raw))
		if !allowed[t] || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func mcpConfigPathForTarget(home, target string) string {
	switch target {
	case "antigravity":
		return filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	case "claude":
		return filepath.Join(home, ".claude.json")
	case "codex":
		return filepath.Join(home, ".codex", "config.toml")
	case "opencode":
		return filepath.Join(home, ".config", "opencode", "opencode.json")
	default:
		return ""
	}
}

func cleanStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func connectMCPAppAt(home, claudeDir, overridesPath string, input ConnectAppInput) (ConnectAppResult, error) {
	name := strings.TrimSpace(input.Name)
	if !mcpNameRe.MatchString(name) {
		return ConnectAppResult{}, fmt.Errorf("invalid app name %q (use letters, numbers, - or _)", input.Name)
	}
	if strings.EqualFold(name, "orchestrator-bots") {
		return ConnectAppResult{}, fmt.Errorf("name %q is reserved", name)
	}
	transport := strings.ToLower(strings.TrimSpace(input.Transport))
	if transport == "" {
		if strings.TrimSpace(input.URL) != "" {
			transport = "http"
		} else {
			transport = "stdio"
		}
	}
	if transport != "http" && transport != "sse" && transport != "stdio" {
		return ConnectAppResult{}, fmt.Errorf("unsupported transport %q", input.Transport)
	}

	rawURL := strings.TrimSpace(input.URL)
	cmd := strings.TrimSpace(input.Command)
	var cleanArgs []string
	for _, a := range input.Args {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			cleanArgs = append(cleanArgs, trimmed)
		}
	}
	env := cleanStringMap(input.Env)
	headers := cleanStringMap(input.Headers)

	if transport == "http" || transport == "sse" {
		parsed, err := url.Parse(rawURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return ConnectAppResult{}, fmt.Errorf("invalid URL %q (must start with http:// or https://)", input.URL)
		}
	} else {
		if cmd == "" {
			return ConnectAppResult{}, fmt.Errorf("command is required for stdio servers")
		}
	}

	targets := normalizeMCPTargets(input.Targets)
	if len(targets) == 0 {
		targets = detectMCPTargetsAt(home, claudeDir)
	}

	mcpConfigWriteMu.Lock()
	defer mcpConfigWriteMu.Unlock()

	res := ConnectAppResult{
		Name:           name,
		UpdatedTargets: []string{},
	}
	for _, target := range targets {
		path := mcpConfigPathForTarget(home, target)
		if path == "" {
			continue
		}
		var err error
		switch target {
		case "antigravity":
			err = upsertJSONMCPServer(path, "mcpServers", name, buildAntigravityEntry(transport, rawURL, cmd, cleanArgs, env, headers))
		case "claude":
			err = upsertJSONMCPServer(path, "mcpServers", name, buildClaudeEntry(transport, rawURL, cmd, cleanArgs, env, headers))
		case "opencode":
			err = upsertJSONMCPServer(path, "mcp", name, buildOpenCodeEntry(transport, rawURL, cmd, cleanArgs, env, headers))
		case "codex":
			err = upsertCodexMCPServer(path, name, transport, rawURL, cmd, cleanArgs, env, headers)
		}
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", target, err))
			continue
		}
		res.UpdatedTargets = append(res.UpdatedTargets, target)
		_ = removeMCPOverride(overridesPath, makeMCPServerID(target, name))
	}
	if len(res.UpdatedTargets) == 0 && len(res.Errors) > 0 {
		return res, fmt.Errorf("%s", strings.Join(res.Errors, "; "))
	}
	return res, nil
}

func disconnectMCPAppAt(home, _ string, overridesPath, name string, targets []string) (ConnectAppResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ConnectAppResult{}, fmt.Errorf("app name is required")
	}
	if strings.EqualFold(name, "orchestrator-bots") {
		return ConnectAppResult{}, fmt.Errorf("built-in server %q cannot be removed", name)
	}

	resolvedTargets := normalizeMCPTargets(targets)
	if len(resolvedTargets) == 0 {
		for _, t := range mcpTargetOrder {
			p := mcpConfigPathForTarget(home, t)
			if p != "" {
				if _, err := os.Stat(p); err == nil {
					resolvedTargets = append(resolvedTargets, t)
				}
			}
		}
	}

	mcpConfigWriteMu.Lock()
	defer mcpConfigWriteMu.Unlock()

	res := ConnectAppResult{
		Name:           name,
		UpdatedTargets: []string{},
	}
	for _, target := range resolvedTargets {
		path := mcpConfigPathForTarget(home, target)
		if path == "" {
			continue
		}
		var (
			changed bool
			err     error
		)
		switch target {
		case "antigravity", "claude":
			changed, err = deleteJSONMCPServer(path, "mcpServers", name)
		case "opencode":
			changed, err = deleteJSONMCPServer(path, "mcp", name)
		case "codex":
			changed, err = deleteCodexMCPServer(path, name)
		}
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", target, err))
			continue
		}
		if changed {
			res.UpdatedTargets = append(res.UpdatedTargets, target)
			_ = removeMCPOverride(overridesPath, makeMCPServerID(target, name))
		}
	}
	if len(res.UpdatedTargets) == 0 && len(res.Errors) > 0 {
		return res, fmt.Errorf("%s", strings.Join(res.Errors, "; "))
	}
	return res, nil
}

func buildAntigravityEntry(transport, rawURL, cmd string, args []string, env, headers map[string]string) map[string]any {
	if transport == "http" || transport == "sse" {
		entry := map[string]any{
			"serverUrl": rawURL,
			"url":       rawURL,
		}
		if len(headers) > 0 {
			entry["headers"] = headers
		}
		return entry
	}
	entry := map[string]any{
		"command": cmd,
	}
	if len(args) > 0 {
		entry["args"] = args
	}
	if len(env) > 0 {
		entry["env"] = env
	}
	return entry
}

func buildClaudeEntry(transport, rawURL, cmd string, args []string, env, headers map[string]string) map[string]any {
	if transport == "http" || transport == "sse" {
		entry := map[string]any{
			"type": transport,
			"url":  rawURL,
		}
		if len(headers) > 0 {
			entry["headers"] = headers
		}
		return entry
	}
	entry := map[string]any{
		"command": cmd,
	}
	if len(args) > 0 {
		entry["args"] = args
	}
	if len(env) > 0 {
		entry["env"] = env
	}
	return entry
}

func buildOpenCodeEntry(transport, rawURL, cmd string, args []string, env, headers map[string]string) map[string]any {
	if transport == "http" || transport == "sse" {
		entry := map[string]any{
			"type":    "remote",
			"url":     rawURL,
			"enabled": true,
		}
		if len(headers) > 0 {
			entry["headers"] = headers
		}
		return entry
	}
	cmdArr := make([]string, 0, 1+len(args))
	cmdArr = append(cmdArr, cmd)
	cmdArr = append(cmdArr, args...)
	entry := map[string]any{
		"type":    "local",
		"command": cmdArr,
		"enabled": true,
	}
	if len(env) > 0 {
		entry["environment"] = env
	}
	return entry
}

func atomicWriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func upsertJSONMCPServer(path, mapKey, name string, entry map[string]any) error {
	root := map[string]any{}
	if data, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
		}
		if root == nil {
			root = map[string]any{}
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}

	var servers map[string]any
	if existing, ok := root[mapKey]; ok && existing != nil {
		if m, ok := existing.(map[string]any); ok {
			servers = m
		} else {
			return fmt.Errorf("%s.%s is not an object", filepath.Base(path), mapKey)
		}
	} else {
		servers = map[string]any{}
	}
	servers[name] = entry
	root[mapKey] = servers

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return atomicWriteFile(path, encoded)
}

func deleteJSONMCPServer(path, mapKey, name string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return false, nil
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return false, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	existing, ok := root[mapKey]
	if !ok || existing == nil {
		return false, nil
	}
	servers, ok := existing.(map[string]any)
	if !ok {
		return false, nil
	}
	foundKey := ""
	if _, exact := servers[name]; exact {
		foundKey = name
	} else {
		for k := range servers {
			if strings.EqualFold(k, name) {
				foundKey = k
				break
			}
		}
	}
	if foundKey == "" {
		return false, nil
	}
	delete(servers, foundKey)
	root[mapKey] = servers
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, err
	}
	encoded = append(encoded, '\n')
	return true, atomicWriteFile(path, encoded)
}

func stripCodexMCPSections(content, name string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var out []string
	skipping := false
	removed := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(stripTOMLComment(line))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			header := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			secName, _ := parseCodexSectionHeader(header)
			if secName != "" && strings.EqualFold(secName, name) {
				skipping = true
				removed = true
				continue
			}
			skipping = false
		}
		if !skipping {
			out = append(out, line)
		}
	}
	joined := strings.TrimRight(strings.Join(out, "\n"), "\n")
	if joined != "" {
		joined += "\n"
	}
	return joined, removed
}

func formatCodexTOMLKey(key string) string {
	if mcpNameRe.MatchString(key) {
		return key
	}
	return strconv.Quote(key)
}

func formatCodexMCPBlock(name, transport, rawURL, cmd string, args []string, env, headers map[string]string) string {
	secKey := formatCodexTOMLKey(name)
	var b strings.Builder
	fmt.Fprintf(&b, "[mcp_servers.%s]\n", secKey)
	if transport == "http" || transport == "sse" {
		fmt.Fprintf(&b, "url = %s\n", strconv.Quote(rawURL))
		b.WriteString("enabled = true\n")
		if len(headers) > 0 {
			fmt.Fprintf(&b, "\n[mcp_servers.%s.http_headers]\n", secKey)
			keys := make([]string, 0, len(headers))
			for k := range headers {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(&b, "%s = %s\n", formatCodexTOMLKey(k), strconv.Quote(headers[k]))
			}
		}
	} else {
		fmt.Fprintf(&b, "command = %s\n", strconv.Quote(cmd))
		if len(args) > 0 {
			quoted := make([]string, len(args))
			for i, a := range args {
				quoted[i] = strconv.Quote(a)
			}
			fmt.Fprintf(&b, "args = [%s]\n", strings.Join(quoted, ", "))
		}
		b.WriteString("enabled = true\n")
		if len(env) > 0 {
			fmt.Fprintf(&b, "\n[mcp_servers.%s.env]\n", secKey)
			keys := make([]string, 0, len(env))
			for k := range env {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(&b, "%s = %s\n", formatCodexTOMLKey(k), strconv.Quote(env[k]))
			}
		}
	}
	return b.String()
}

func upsertCodexMCPServer(path, name, transport, rawURL, cmd string, args []string, env, headers map[string]string) error {
	existing := ""
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}
	cleaned, _ := stripCodexMCPSections(existing, name)
	block := formatCodexMCPBlock(name, transport, rawURL, cmd, args, env, headers)
	var next string
	if strings.TrimSpace(cleaned) == "" {
		next = block
	} else {
		next = cleaned + "\n" + block
	}
	return atomicWriteFile(path, []byte(next))
}

func deleteCodexMCPServer(path, name string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	cleaned, removed := stripCodexMCPSections(string(data), name)
	if !removed {
		return false, nil
	}
	return true, atomicWriteFile(path, []byte(cleaned))
}

func removeMCPOverride(path, id string) error {
	if path == "" || id == "" {
		return nil
	}
	mcpOverridesMu.Lock()
	defer mcpOverridesMu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	overrides := map[string]bool{}
	if err := json.Unmarshal(data, &overrides); err != nil || overrides == nil {
		return nil
	}
	if _, ok := overrides[id]; !ok {
		return nil
	}
	delete(overrides, id)
	encoded, err := json.MarshalIndent(overrides, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, encoded)
}

func mcpOverridesPath() string {
	return filepath.Join(configRoot(), "mcp_overrides.json")
}

func loadMCPOverrides(path string) map[string]bool {
	mcpOverridesMu.Lock()
	defer mcpOverridesMu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]bool{}
	}
	var out map[string]bool
	if err := json.Unmarshal(data, &out); err != nil || out == nil {
		return map[string]bool{}
	}
	return out
}

func setMCPOverride(path, id string, enabled bool) error {
	mcpOverridesMu.Lock()
	defer mcpOverridesMu.Unlock()

	overrides := map[string]bool{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &overrides)
		if overrides == nil {
			overrides = map[string]bool{}
		}
	}
	overrides[id] = enabled

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(overrides, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func scanInstalledMCPServers(home, claudeDir, projectCwd string, overrides map[string]bool) []InstalledMCPServer {
	var all []InstalledMCPServer

	readAndAppend := func(path string, fn func([]byte, string, map[string]bool) []InstalledMCPServer) {
		if path == "" {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		all = append(all, fn(data, path, overrides)...)
	}

	if projectCwd != "" {
		readAndAppend(filepath.Join(projectCwd, ".mcp.json"), func(b []byte, p string, ov map[string]bool) []InstalledMCPServer {
			return parseMCPServersJSON(b, "project", p, ov)
		})
	}

	if home != "" {
		// Claude configs (~/.claude.json + CLAUDE_CONFIG_DIR/settings.json if present)
		readAndAppend(filepath.Join(home, ".claude.json"), func(b []byte, p string, ov map[string]bool) []InstalledMCPServer {
			return parseClaudeConfigJSON(b, p, projectCwd, ov)
		})
		if claudeDir == "" {
			claudeDir = filepath.Join(home, ".claude")
		}
		readAndAppend(filepath.Join(claudeDir, "mcp.json"), func(b []byte, p string, ov map[string]bool) []InstalledMCPServer {
			return parseMCPServersJSON(b, "claude", p, ov)
		})

		// Antigravity configs
		readAndAppend(filepath.Join(home, ".gemini", "antigravity", "mcp_config.json"), func(b []byte, p string, ov map[string]bool) []InstalledMCPServer {
			return parseMCPServersJSON(b, "antigravity", p, ov)
		})
		readAndAppend(filepath.Join(home, ".gemini", "settings.json"), func(b []byte, p string, ov map[string]bool) []InstalledMCPServer {
			return parseMCPServersJSON(b, "antigravity", p, ov)
		})

		// Codex TOML config
		readAndAppend(filepath.Join(home, ".codex", "config.toml"), func(b []byte, p string, ov map[string]bool) []InstalledMCPServer {
			return parseCodexTOML(b, p, ov)
		})

		// OpenCode config
		readAndAppend(filepath.Join(home, ".config", "opencode", "opencode.json"), parseOpenCodeMCPJSON)
	}

	// Deduplicate by ID (keeping first discovered precedence)
	seen := make(map[string]bool, len(all))
	deduped := make([]InstalledMCPServer, 0, len(all))
	for _, s := range all {
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		deduped = append(deduped, s)
	}

	sort.Slice(deduped, func(i, j int) bool {
		if deduped[i].Name != deduped[j].Name {
			return strings.ToLower(deduped[i].Name) < strings.ToLower(deduped[j].Name)
		}
		return deduped[i].Source < deduped[j].Source
	})
	return deduped
}

type rawMCPServerJSON struct {
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	URL       string            `json:"url"`
	HTTPUrl   string            `json:"httpUrl"`
	Type      string            `json:"type"`
	Transport string            `json:"transport"`
	Env       map[string]string `json:"env"`
	Headers   map[string]string `json:"headers"`
	Disabled  bool              `json:"disabled"`
	Enabled   *bool             `json:"enabled"`
}

func parseMCPServersJSON(data []byte, source, sourcePath string, overrides map[string]bool) []InstalledMCPServer {
	var doc struct {
		MCPServers map[string]rawMCPServerJSON `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	return buildServersFromRawMap(doc.MCPServers, source, sourcePath, overrides)
}

func parseClaudeConfigJSON(data []byte, sourcePath, projectCwd string, overrides map[string]bool) []InstalledMCPServer {
	var doc struct {
		MCPServers map[string]rawMCPServerJSON `json:"mcpServers"`
		Projects   map[string]struct {
			MCPServers map[string]rawMCPServerJSON `json:"mcpServers"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	out := buildServersFromRawMap(doc.MCPServers, "claude", sourcePath, overrides)
	normCwd := normalizeComparePath(projectCwd)
	for projPath, proj := range doc.Projects {
		if len(proj.MCPServers) == 0 {
			continue
		}
		if normCwd != "" && normalizeComparePath(projPath) != normCwd {
			continue
		}
		if normCwd == "" {
			continue
		}
		out = append(out, buildServersFromRawMap(proj.MCPServers, "claude", sourcePath, overrides)...)
	}
	return out
}

func buildServersFromRawMap(m map[string]rawMCPServerJSON, source, sourcePath string, overrides map[string]bool) []InstalledMCPServer {
	if len(m) == 0 {
		return nil
	}
	var out []InstalledMCPServer
	for name, entry := range m {
		id := makeMCPServerID(source, name)
		urlVal := firstNonEmpty(entry.URL, entry.HTTPUrl)
		transport := detectTransport(entry.Transport, entry.Type, urlVal)
		enabled := !entry.Disabled
		if entry.Enabled != nil {
			enabled = *entry.Enabled
		}
		if ov, hasOv := overrides[id]; hasOv {
			enabled = ov
		}
		out = append(out, InstalledMCPServer{
			ID:         id,
			Name:       name,
			Source:     source,
			SourcePath: sourcePath,
			Transport:  transport,
			Command:    sanitizeSecretText(strings.TrimSpace(entry.Command)),
			Args:       sanitizeMCPArgs(entry.Args),
			URL:        sanitizeMCPURL(urlVal),
			EnvKeys:    collectSortedKeys(entry.Env, entry.Headers),
			Enabled:    enabled,
		})
	}
	return out
}

func parseOpenCodeMCPJSON(data []byte, sourcePath string, overrides map[string]bool) []InstalledMCPServer {
	var doc struct {
		MCP map[string]struct {
			Type        string            `json:"type"`
			Command     any               `json:"command"`
			Args        []string          `json:"args"`
			URL         string            `json:"url"`
			Environment map[string]string `json:"environment"`
			Env         map[string]string `json:"env"`
			Headers     map[string]string `json:"headers"`
			Enabled     *bool             `json:"enabled"`
		} `json:"mcp"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var out []InstalledMCPServer
	for name, entry := range doc.MCP {
		cmd, args := unpackOpenCodeCommand(entry.Command, entry.Args)
		id := makeMCPServerID("opencode", name)
		enabled := true
		if entry.Enabled != nil {
			enabled = *entry.Enabled
		}
		if ov, hasOv := overrides[id]; hasOv {
			enabled = ov
		}
		out = append(out, InstalledMCPServer{
			ID:         id,
			Name:       name,
			Source:     "opencode",
			SourcePath: sourcePath,
			Transport:  detectTransport("", entry.Type, entry.URL),
			Command:    sanitizeSecretText(cmd),
			Args:       sanitizeMCPArgs(args),
			URL:        sanitizeMCPURL(entry.URL),
			EnvKeys:    collectSortedKeys(entry.Environment, entry.Env, entry.Headers),
			Enabled:    enabled,
		})
	}
	return out
}

func unpackOpenCodeCommand(raw any, fallbackArgs []string) (string, []string) {
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v), fallbackArgs
	case []any:
		var parts []string
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		if len(parts) == 0 {
			return "", fallbackArgs
		}
		args := parts[1:]
		if len(args) == 0 && len(fallbackArgs) > 0 {
			args = fallbackArgs
		}
		return parts[0], args
	default:
		return "", fallbackArgs
	}
}

func parseCodexTOML(data []byte, sourcePath string, overrides map[string]bool) []InstalledMCPServer {
	type codexDraft struct {
		name      string
		command   string
		args      []string
		url       string
		transport string
		envKeys   map[string]bool
		enabled   bool
	}
	drafts := map[string]*codexDraft{}
	getDraft := func(name string) *codexDraft {
		d, ok := drafts[name]
		if !ok {
			d = &codexDraft{
				name:    name,
				envKeys: map[string]bool{},
				enabled: true,
			}
			drafts[name] = d
		}
		return d
	}

	sectionKind := "" // "", "root", "env", "headers"
	activeName := ""
	lines := strings.Split(string(data), "\n")
	for i := 0; i < len(lines); i++ {
		line := stripTOMLComment(lines[i])
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			header := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			activeName, sectionKind = parseCodexSectionHeader(header)
			if activeName != "" {
				getDraft(activeName)
			}
			continue
		}
		if activeName == "" {
			continue
		}
		key, rawVal, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		key = unquoteTOMLKey(strings.TrimSpace(key))
		val := strings.TrimSpace(rawVal)
		// Support multi-line array values for args = [...]
		for strings.HasPrefix(val, "[") && !strings.Contains(val, "]") && i+1 < len(lines) {
			i++
			val += " " + strings.TrimSpace(stripTOMLComment(lines[i]))
		}

		d := getDraft(activeName)
		if sectionKind == "env" || sectionKind == "headers" {
			if key != "" {
				d.envKeys[key] = true
			}
			continue
		}
		switch key {
		case "command":
			d.command = unquoteTOMLValue(val)
		case "url":
			d.url = unquoteTOMLValue(val)
		case "type", "transport":
			d.transport = unquoteTOMLValue(val)
		case "enabled":
			d.enabled = strings.EqualFold(val, "true")
		case "args":
			d.args = parseTOMLStringArray(val)
		case "env", "http_headers", "headers":
			for _, k := range parseTOMLInlineTableKeys(val) {
				d.envKeys[k] = true
			}
		}
	}

	var out []InstalledMCPServer
	for _, d := range drafts {
		id := makeMCPServerID("codex", d.name)
		enabled := d.enabled
		if ov, hasOv := overrides[id]; hasOv {
			enabled = ov
		}
		keys := make([]string, 0, len(d.envKeys))
		for k := range d.envKeys {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out = append(out, InstalledMCPServer{
			ID:         id,
			Name:       d.name,
			Source:     "codex",
			SourcePath: sourcePath,
			Transport:  detectTransport(d.transport, "", d.url),
			Command:    sanitizeSecretText(strings.TrimSpace(d.command)),
			Args:       sanitizeMCPArgs(d.args),
			URL:        sanitizeMCPURL(d.url),
			EnvKeys:    keys,
			Enabled:    enabled,
		})
	}
	return out
}

func parseCodexSectionHeader(header string) (serverName, sectionKind string) {
	if !strings.HasPrefix(header, "mcp_servers.") {
		return "", ""
	}
	rest := strings.TrimPrefix(header, "mcp_servers.")
	if rest == "" {
		return "", ""
	}
	if strings.HasPrefix(rest, `"`) {
		if end := strings.Index(rest[1:], `"`); end >= 0 {
			name := rest[1 : 1+end]
			tail := strings.TrimPrefix(strings.TrimSpace(rest[2+end:]), ".")
			return name, tomlSubSection(tail)
		}
	}
	parts := strings.Split(rest, ".")
	name := unquoteTOMLKey(parts[0])
	if len(parts) == 1 {
		return name, "root"
	}
	return name, tomlSubSection(parts[1])
}

func tomlSubSection(sub string) string {
	switch sub {
	case "":
		return "root"
	case "env":
		return "env"
	case "headers", "http_headers":
		return "headers"
	default:
		return "other"
	}
}

func stripTOMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\\' && inDouble {
			i++
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '"' && !inSingle {
			inDouble = !inDouble
		} else if c == '#' && !inSingle && !inDouble {
			return line[:i]
		}
	}
	return line
}

func unquoteTOMLKey(s string) string {
	s = strings.TrimSpace(s)
	return strings.Trim(s, `"'`)
}

func unquoteTOMLValue(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func parseTOMLStringArray(raw string) []string {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "[") {
		return nil
	}
	if end := strings.LastIndex(raw, "]"); end > 0 {
		raw = raw[1:end]
	}
	var out []string
	var cur strings.Builder
	quote := byte(0)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quote != 0 {
			if c == '\\' && quote == '"' && i+1 < len(raw) {
				i++
				cur.WriteByte(raw[i])
				continue
			}
			if c == quote {
				out = append(out, cur.String())
				cur.Reset()
				quote = 0
				continue
			}
			cur.WriteByte(c)
		} else if c == '"' || c == '\'' {
			quote = c
		}
	}
	return out
}

func parseTOMLInlineTableKeys(raw string) []string {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "{") {
		return nil
	}
	if end := strings.LastIndex(raw, "}"); end > 0 {
		raw = raw[1:end]
	}
	var keys []string
	for _, entry := range strings.Split(raw, ",") {
		k, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		k = unquoteTOMLKey(k)
		if k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

func makeMCPServerID(source, name string) string {
	return strings.ToLower(strings.TrimSpace(source)) + ":" + strings.ToLower(strings.TrimSpace(name))
}

func detectTransport(explicit, kind, rawURL string) string {
	t := strings.ToLower(firstNonEmpty(explicit, kind))
	switch {
	case strings.Contains(t, "sse"):
		return "sse"
	case strings.Contains(t, "http") || strings.Contains(t, "remote"):
		return "http"
	case strings.TrimSpace(rawURL) != "":
		return "http"
	default:
		return "stdio"
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func normalizeComparePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return strings.ToLower(filepath.Clean(p))
}

func collectSortedKeys(maps ...map[string]string) []string {
	set := map[string]bool{}
	for _, m := range maps {
		for k := range m {
			k = strings.TrimSpace(k)
			if k != "" {
				set[k] = true
			}
		}
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sanitizeMCPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		if idx := strings.IndexAny(raw, "?#"); idx >= 0 {
			return raw[:idx]
		}
		return raw
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func isSensitiveKeyName(k string) bool {
	low := strings.ToLower(strings.TrimSpace(k))
	for _, tok := range []string{"token", "secret", "key", "password", "passwd", "pwd", "auth", "bearer", "cookie", "credential"} {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return false
}

func sanitizeSecretText(s string) string {
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "bearer ") {
		return "Bearer [redacted]"
	}
	return s
}

func sanitizeMCPArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, 0, len(args))
	redactNext := false
	for _, arg := range args {
		if redactNext {
			out = append(out, "[redacted]")
			redactNext = false
			continue
		}
		low := strings.ToLower(strings.TrimSpace(arg))
		if strings.HasPrefix(low, "bearer ") {
			out = append(out, "Bearer [redacted]")
			continue
		}
		if eq := strings.IndexByte(arg, '='); eq > 0 && strings.HasPrefix(arg, "-") {
			flag := arg[:eq]
			if isSensitiveKeyName(flag) {
				out = append(out, flag+"=[redacted]")
				continue
			}
		}
		if strings.HasPrefix(arg, "-") && (isSensitiveKeyName(arg) || low == "-h" || low == "--header") {
			out = append(out, arg)
			redactNext = true
			continue
		}
		if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
			out = append(out, sanitizeMCPURL(arg))
			continue
		}
		out = append(out, arg)
	}
	return out
}
