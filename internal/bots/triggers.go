package bots

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// TriggerConfig holds structured JSON config stored in bot_triggers.config_json.
type TriggerConfig struct {
	// cron: e.g. "0 8 * * 1-5" or "@hourly"
	Cron string `json:"cron,omitempty"`
	// interval / poll interval in minutes (used by interval, falacy_board, shell_check, file_watch)
	IntervalMinutes int `json:"intervalMinutes,omitempty"`
	// falacy_board
	BoardName   string `json:"boardName,omitempty"`
	BoardID     string `json:"boardId,omitempty"`
	FalacyURL   string `json:"falacyUrl,omitempty"`
	SecretKey   string `json:"secretKey,omitempty"` // default "FALACY_API_KEY"
	MinItems    int    `json:"minItems,omitempty"`  // minimum active items before firing (0 = any change)
	// shell_check
	Command       string `json:"command,omitempty"`
	Cwd           string `json:"cwd,omitempty"`
	FireOnNonZero bool   `json:"fireOnNonZero,omitempty"`
	// file_watch
	WatchDir string `json:"watchDir,omitempty"`
	// smart_idle
	MinIdleScore    float64 `json:"minIdleScore,omitempty"`
	CooldownMinutes int     `json:"cooldownMinutes,omitempty"`
	// optional prompt appended when this specific routine fires
	Prompt string `json:"prompt,omitempty"`
}

func ParseTriggerConfig(raw string) TriggerConfig {
	var cfg TriggerConfig
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return cfg
}

type TriggerEvalResult struct {
	Fired       bool
	NewHash     string
	DeltaPrompt string
	NextRunAt   *time.Time
}

// EvaluateTrigger runs a zero-token deterministic check for trig.
// When Fired == false, zero LLM tokens are spent.
func EvaluateTrigger(
	ctx context.Context,
	trig BotTrigger,
	bot Bot,
	now time.Time,
	isBoot bool,
	idleScore float64,
	vault *SecretVault,
	httpClient *http.Client,
) (TriggerEvalResult, error) {
	cfg := ParseTriggerConfig(trig.ConfigJSON)

	switch trig.Kind {
	case "on_boot":
		if !isBoot {
			return TriggerEvalResult{}, nil
		}
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
		}, nil

	case "cron":
		expr, err := ParseCron(cfg.Cron)
		if err != nil {
			return TriggerEvalResult{}, err
		}
		if trig.NextRunAt == nil {
			if next, ok := expr.NextAfter(now); ok {
				return TriggerEvalResult{NextRunAt: &next}, nil
			}
			return TriggerEvalResult{}, nil
		}
		if now.Before(*trig.NextRunAt) {
			return TriggerEvalResult{NextRunAt: trig.NextRunAt}, nil
		}
		var nextPtr *time.Time
		if next, ok := expr.NextAfter(now); ok {
			nextPtr = &next
		}
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
			NextRunAt:   nextPtr,
		}, nil

	case "interval":
		mins := cfg.IntervalMinutes
		if mins <= 0 {
			mins = 60
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(mins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(mins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(mins) * time.Minute)
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
			NextRunAt:   &next,
		}, nil

	case "smart_idle":
		minScore := cfg.MinIdleScore
		if minScore <= 0 {
			minScore = 0.65
		}
		cooldown := cfg.CooldownMinutes
		if cooldown <= 0 {
			cooldown = 120
		}
		if idleScore < minScore {
			return TriggerEvalResult{}, nil
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(cooldown)*time.Minute {
			return TriggerEvalResult{}, nil
		}
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
		}, nil

	case "falacy_board":
		pollMins := cfg.IntervalMinutes
		if pollMins <= 0 {
			pollMins = 15
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(pollMins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(pollMins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(pollMins) * time.Minute)
		hash, summary, activeCount, err := pollFalacyBoard(ctx, cfg, vault, httpClient)
		if err != nil {
			return TriggerEvalResult{NextRunAt: &next}, err
		}
		if cfg.MinItems > 0 && activeCount < cfg.MinItems {
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		// Seed initial state without burning a turn if there's nothing new, or fire if items exist and hash changed.
		if hash == "" || hash == trig.LastStateHash {
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		prompt := strings.TrimSpace(cfg.Prompt)
		if summary != "" {
			if prompt != "" {
				prompt += "\n\n"
			}
			prompt += summary
		}
		return TriggerEvalResult{
			Fired:       true,
			NewHash:     hash,
			DeltaPrompt: prompt,
			NextRunAt:   &next,
		}, nil

	case "shell_check":
		pollMins := cfg.IntervalMinutes
		if pollMins <= 0 {
			pollMins = 15
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(pollMins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(pollMins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(pollMins) * time.Minute)
		workDir := strings.TrimSpace(cfg.Cwd)
		if workDir == "" {
			workDir = bot.Cwd
		}
		hash, out, exitCode, err := runShellCheck(ctx, cfg.Command, workDir)
		if err != nil {
			return TriggerEvalResult{NextRunAt: &next}, err
		}
		shouldFire := false
		if cfg.FireOnNonZero {
			shouldFire = exitCode != 0 && hash != trig.LastStateHash
		} else {
			shouldFire = exitCode == 0 && strings.TrimSpace(out) != "" && hash != trig.LastStateHash
		}
		if !shouldFire {
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		prompt := strings.TrimSpace(cfg.Prompt)
		if out != "" {
			if prompt != "" {
				prompt += "\n\n"
			}
			prompt += "Shell trigger output:\n" + out
		}
		return TriggerEvalResult{
			Fired:       true,
			NewHash:     hash,
			DeltaPrompt: prompt,
			NextRunAt:   &next,
		}, nil

	case "file_watch":
		pollMins := cfg.IntervalMinutes
		if pollMins <= 0 {
			pollMins = 5
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(pollMins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(pollMins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(pollMins) * time.Minute)
		dir := strings.TrimSpace(cfg.WatchDir)
		if dir == "" {
			dir = bot.Cwd
		}
		hash, listing, err := scanWatchDir(dir)
		if err != nil {
			return TriggerEvalResult{NextRunAt: &next}, err
		}
		if trig.LastStateHash == "" {
			// Record baseline snapshot on first scan so existing files don't spam a trigger.
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		if hash == trig.LastStateHash {
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		prompt := strings.TrimSpace(cfg.Prompt)
		if listing != "" {
			if prompt != "" {
				prompt += "\n\n"
			}
			prompt += "Watched folder changed (" + dir + "):\n" + listing
		}
		return TriggerEvalResult{
			Fired:       true,
			NewHash:     hash,
			DeltaPrompt: prompt,
			NextRunAt:   &next,
		}, nil
	}

	return TriggerEvalResult{}, nil
}

func pollFalacyBoard(ctx context.Context, cfg TriggerConfig, vault *SecretVault, client *http.Client) (hash string, summary string, activeCount int, err error) {
	secretName := strings.TrimSpace(cfg.SecretKey)
	if secretName == "" {
		secretName = "FALACY_API_KEY"
	}
	apiKey := ""
	if vault != nil {
		apiKey, _ = vault.Get(secretName)
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv(secretName))
	}
	if apiKey == "" {
		apiKey = resolveFalacyAPIKeyFallback(secretName)
	}
	if apiKey == "" {
		return "", "", 0, fmt.Errorf("missing secret %s for falacy_board trigger", secretName)
	}

	endpoint := strings.TrimSpace(cfg.FalacyURL)
	if endpoint == "" {
		endpoint = "https://falacy.xyz/api/mcp"
	}
	args := map[string]any{}
	if strings.TrimSpace(cfg.BoardID) != "" {
		args["board_id"] = strings.TrimSpace(cfg.BoardID)
	} else if strings.TrimSpace(cfg.BoardName) != "" {
		args["board_name"] = strings.TrimSpace(cfg.BoardName)
	}
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "get_items",
			"arguments": args,
		},
	})

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", "", 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", 0, fmt.Errorf("falacy MCP HTTP %d", resp.StatusCode)
	}

	var rpc struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &rpc); err != nil {
		return "", "", 0, err
	}
	if rpc.Error != nil {
		return "", "", 0, fmt.Errorf("falacy MCP: %s", rpc.Error.Message)
	}
	if len(rpc.Result.Content) == 0 {
		return "", "", 0, nil
	}

	var parsed struct {
		Items []struct {
			ID        string `json:"id"`
			Title     string `json:"title"`
			Content   string `json:"content"`
			Archived  bool   `json:"archived"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &parsed); err != nil {
		return "", "", 0, err
	}

	var active []string
	var lines []string
	for _, it := range parsed.Items {
		if it.Archived {
			continue
		}
		stamp := it.UpdatedAt
		if stamp == "" {
			stamp = it.CreatedAt
		}
		active = append(active, it.ID+"@"+stamp)
		snippet := strings.TrimSpace(it.Title)
		if snippet == "" {
			snippet = strings.TrimSpace(it.Content)
		}
		if len(snippet) > 140 {
			snippet = snippet[:140] + "…"
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s", it.ID, snippet))
	}
	if len(active) == 0 {
		return "", "", 0, nil
	}
	sort.Strings(active)
	sum := sha256.Sum256([]byte(strings.Join(active, "\n")))
	boardLabel := cfg.BoardName
	if boardLabel == "" {
		boardLabel = cfg.BoardID
	}
	return hex.EncodeToString(sum[:16]), fmt.Sprintf("Falacy board %q updated (%d active items):\n%s", boardLabel, len(lines), strings.Join(lines, "\n")), len(active), nil
}

func runShellCheck(ctx context.Context, command, cwd string) (hash, output string, exitCode int, err error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", "", 0, fmt.Errorf("shell_check command is empty")
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.CommandContext(runCtx, "sh", "-c", command)
	}
	hideWindow(cmd)
	if cwd != "" {
		cmd.Dir = cwd
	}
	outBytes, runErr := cmd.CombinedOutput()
	if len(outBytes) > 64*1024 {
		outBytes = outBytes[:64*1024]
	}
	output = strings.TrimSpace(string(outBytes))
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return "", output, -1, runErr
		}
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s", exitCode, output)))
	return hex.EncodeToString(sum[:16]), output, exitCode, nil
}

func scanWatchDir(dir string) (hash, listing string, err error) {
	if strings.TrimSpace(dir) == "" {
		return "", "", fmt.Errorf("watchDir is empty")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", err
	}
	var records []string
	var names []string
	for i, e := range entries {
		if i >= 500 {
			break
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil {
			continue
		}
		records = append(records, fmt.Sprintf("%s|%d|%d", e.Name(), info.Size(), info.ModTime().Unix()))
		names = append(names, filepath.Join(dir, e.Name()))
	}
	sort.Strings(records)
	sort.Strings(names)
	sum := sha256.Sum256([]byte(strings.Join(records, "\n")))
	if len(names) > 25 {
		names = append(names[:25], fmt.Sprintf("... (%d more)", len(names)-25))
	}
	return hex.EncodeToString(sum[:16]), strings.Join(names, "\n"), nil
}

func resolveFalacyAPIKeyFallback(secretName string) string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = strings.TrimSpace(os.Getenv("USERPROFILE"))
		if home == "" {
			home = strings.TrimSpace(os.Getenv("HOME"))
		}
	}
	if home == "" {
		return ""
	}
	return resolveFalacyAPIKeyFromHome(home, secretName)
}

func resolveFalacyAPIKeyFromHome(home, secretName string) string {
	if strings.TrimSpace(home) == "" {
		return ""
	}
	// 1. Check ~/.falacy/{auth.json, credentials, config.json}
	for _, name := range []string{"auth.json", "credentials", "config.json"} {
		data, err := os.ReadFile(filepath.Join(home, ".falacy", name))
		if err != nil {
			continue
		}
		if key := extractFalacyKeyFromCredFile(data, secretName); key != "" {
			return key
		}
	}

	// 2. Check installed user MCP configs.
	claudeDir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
	if claudeDir == "" {
		claudeDir = filepath.Join(home, ".claude")
	}
	jsonConfigs := []struct {
		path     string
		openCode bool
		claude   bool
	}{
		{path: filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")},
		{path: filepath.Join(home, ".claude.json"), claude: true},
		{path: filepath.Join(claudeDir, "mcp.json")},
		{path: filepath.Join(home, ".config", "opencode", "opencode.json"), openCode: true},
	}
	for _, cfg := range jsonConfigs {
		data, err := os.ReadFile(cfg.path)
		if err != nil {
			continue
		}
		if key := extractFalacyKeyFromMCPJSON(data, secretName, cfg.openCode, cfg.claude); key != "" {
			return key
		}
	}

	if data, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); err == nil {
		if key := extractFalacyKeyFromCodexTOML(data, secretName); key != "" {
			return key
		}
	}
	return ""
}

func extractFalacyKeyFromCredFile(data []byte, secretName string) string {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj != nil {
		candidates := []string{"apiKey", "api_key", "token", "falacy_api_key", "FALACY_API_KEY"}
		if secretName != "" {
			candidates = append([]string{secretName}, candidates...)
		}
		for _, cand := range candidates {
			for k, v := range obj {
				if strings.EqualFold(k, cand) {
					if s, ok := v.(string); ok {
						if tok := cleanFalacyToken(s); tok != "" {
							return tok
						}
					}
				}
			}
		}
		return ""
	}

	// Raw token file (e.g. "fal_live_...") or KEY=VALUE lines.
	if !strings.ContainsAny(trimmed, "\r\n \t") && strings.HasPrefix(trimmed, "fal_") {
		return cleanFalacyToken(trimmed)
	}
	for _, line := range strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.Contains(line, "=") && !strings.Contains(line, ":") {
			if strings.HasPrefix(line, "fal_") {
				return cleanFalacyToken(line)
			}
			continue
		}
		sep := "="
		if !strings.Contains(line, "=") {
			sep = ":"
		}
		k, v, _ := strings.Cut(line, sep)
		k = strings.TrimSpace(k)
		if strings.EqualFold(k, secretName) || strings.EqualFold(k, "FALACY_API_KEY") ||
			strings.EqualFold(k, "api_key") || strings.EqualFold(k, "apiKey") || strings.EqualFold(k, "token") {
			if tok := cleanFalacyToken(v); tok != "" {
				return tok
			}
		}
	}
	return ""
}

type mcpServerTokenEntry struct {
	Headers     map[string]string `json:"headers"`
	Env         map[string]string `json:"env"`
	Environment map[string]string `json:"environment"`
	Disabled    bool              `json:"disabled"`
	Enabled     *bool             `json:"enabled"`
}

func extractFalacyKeyFromMCPJSON(data []byte, secretName string, isOpenCode, isClaude bool) string {
	if isOpenCode {
		var doc struct {
			MCP map[string]mcpServerTokenEntry `json:"mcp"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			return ""
		}
		return extractFalacyKeyFromServerMap(doc.MCP, secretName)
	}

	var doc struct {
		MCPServers map[string]mcpServerTokenEntry `json:"mcpServers"`
		Projects   map[string]struct {
			MCPServers map[string]mcpServerTokenEntry `json:"mcpServers"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ""
	}
	if key := extractFalacyKeyFromServerMap(doc.MCPServers, secretName); key != "" {
		return key
	}
	if isClaude {
		var projPaths []string
		for p := range doc.Projects {
			projPaths = append(projPaths, p)
		}
		sort.Strings(projPaths)
		for _, p := range projPaths {
			if key := extractFalacyKeyFromServerMap(doc.Projects[p].MCPServers, secretName); key != "" {
				return key
			}
		}
	}
	return ""
}

func extractFalacyKeyFromServerMap(servers map[string]mcpServerTokenEntry, secretName string) string {
	if len(servers) == 0 {
		return ""
	}
	var names []string
	for name := range servers {
		low := strings.ToLower(strings.TrimSpace(name))
		if low == "falacy" {
			names = append([]string{name}, names...)
		} else if strings.Contains(low, "falacy") {
			names = append(names, name)
		}
	}
	for _, name := range names {
		entry := servers[name]
		if entry.Disabled || (entry.Enabled != nil && !*entry.Enabled) {
			continue
		}
		for hk, hv := range entry.Headers {
			if strings.EqualFold(strings.TrimSpace(hk), "authorization") {
				if tok := cleanBearerOrRawToken(hv); tok != "" {
					return tok
				}
			}
		}
		for _, envMap := range []map[string]string{entry.Env, entry.Environment} {
			for ek, ev := range envMap {
				if (secretName != "" && strings.EqualFold(ek, secretName)) || strings.EqualFold(ek, "FALACY_API_KEY") {
					if tok := cleanFalacyToken(ev); tok != "" {
						return tok
					}
				}
			}
		}
	}
	return ""
}

func extractFalacyKeyFromCodexTOML(data []byte, secretName string) string {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	activeFalacy := false
	section := "" // "", "root", "headers", "env"
	for _, rawLine := range lines {
		line := strings.TrimSpace(stripTOMLLineComment(rawLine))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			hdr := strings.TrimSpace(line[1 : len(line)-1])
			activeFalacy, section = parseCodexFalacySection(hdr)
			continue
		}
		if !activeFalacy {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.Trim(k, `"'`))
		v = strings.TrimSpace(v)
		switch section {
		case "headers":
			if strings.EqualFold(k, "authorization") {
				if tok := cleanBearerOrRawToken(unquoteTOMLString(v)); tok != "" {
					return tok
				}
			}
		case "env":
			if (secretName != "" && strings.EqualFold(k, secretName)) || strings.EqualFold(k, "FALACY_API_KEY") {
				if tok := cleanFalacyToken(unquoteTOMLString(v)); tok != "" {
					return tok
				}
			}
		case "root":
			if strings.EqualFold(k, "http_headers") || strings.EqualFold(k, "headers") {
				if tok := extractAuthFromInlineTOMLTable(v); tok != "" {
					return tok
				}
			}
		}
	}
	return ""
}

func parseCodexFalacySection(header string) (bool, string) {
	parts := splitTOMLPath(header)
	if len(parts) < 2 || parts[0] != "mcp_servers" {
		return false, ""
	}
	srvName := strings.ToLower(strings.TrimSpace(parts[1]))
	if srvName != "falacy" && !strings.Contains(srvName, "falacy") {
		return false, ""
	}
	if len(parts) == 2 {
		return true, "root"
	}
	if len(parts) == 3 {
		switch strings.ToLower(parts[2]) {
		case "headers", "http_headers":
			return true, "headers"
		case "env":
			return true, "env"
		}
	}
	return false, ""
}

func splitTOMLPath(header string) []string {
	var parts []string
	var cur strings.Builder
	var quote rune
	for _, r := range header {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		if r == '"' || r == '\'' {
			quote = r
			continue
		}
		if r == '.' {
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		parts = append(parts, strings.TrimSpace(cur.String()))
	}
	return parts
}

func stripTOMLLineComment(line string) string {
	var quote rune
	escaped := false
	for i, r := range line {
		if escaped {
			escaped = false
			continue
		}
		if quote == '"' && r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '"' || r == '\'' {
			quote = r
			continue
		}
		if r == '#' {
			return line[:i]
		}
	}
	return line
}

func unquoteTOMLString(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func extractAuthFromInlineTOMLTable(v string) string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "{") || !strings.HasSuffix(v, "}") {
		return ""
	}
	inner := v[1 : len(v)-1]
	for _, pair := range strings.Split(inner, ",") {
		k, val, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.Trim(k, `"'`))
		if strings.EqualFold(k, "authorization") {
			if tok := cleanBearerOrRawToken(unquoteTOMLString(val)); tok != "" {
				return tok
			}
		}
	}
	return ""
}

func cleanBearerOrRawToken(v string) string {
	s := strings.TrimSpace(v)
	if len(s) >= 7 && strings.EqualFold(s[:7], "bearer ") {
		s = strings.TrimSpace(s[7:])
	}
	return cleanFalacyToken(s)
}

func cleanFalacyToken(v string) string {
	s := strings.TrimSpace(v)
	s = strings.Trim(s, `"'`)
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "$") || strings.Contains(s, "{{") || strings.HasPrefix(s, "<") {
		return ""
	}
	return s
}
