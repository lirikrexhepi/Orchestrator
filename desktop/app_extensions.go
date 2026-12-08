package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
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

var mcpOverridesMu sync.Mutex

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
