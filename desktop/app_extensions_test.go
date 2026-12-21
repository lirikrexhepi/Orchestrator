package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanInstalledMCPServersRedactsSecretsAndParsesConfigs(t *testing.T) {
	home := t.TempDir()
	proj := filepath.Join(home, "proj")
	if err := os.MkdirAll(proj, 0755); err != nil {
		t.Fatal(err)
	}

	// 1. Claude global + project-specific config
	claudeCfg := `{
		"mcpServers": {
			"github": {
				"command": "npx",
				"args": ["-y", "@modelcontextprotocol/server-github", "--token=ghp_supersecret123", "--api-key", "secret_val_456"],
				"env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_env_secret_789", "PUBLIC_FLAG": "1"}
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(claudeCfg), 0600); err != nil {
		t.Fatal(err)
	}

	// 2. Project .mcp.json with URL credentials/query + headers
	projCfg := `{
		"mcpServers": {
			"remote-api": {
				"url": "https://user:pass_secret@example.com/mcp?apiKey=query_secret_999",
				"headers": {"Authorization": "Bearer header_secret_abc", "X-Custom": "safe-header-val"}
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(proj, ".mcp.json"), []byte(projCfg), 0600); err != nil {
		t.Fatal(err)
	}

	// 3. Antigravity config
	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agDir, "mcp_config.json"), []byte(`{
		"mcpServers": {
			"paper": {"command": "npx", "args": ["@paper/mcp"], "env": {"PAPER_KEY": "paper_secret_000"}}
		}
	}`), 0600); err != nil {
		t.Fatal(err)
	}

	// 4. Codex config.toml
	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0755); err != nil {
		t.Fatal(err)
	}
	codexToml := `
[mcp_servers.context7]
command = "npx"
args = ["-y", "@upstash/context7-mcp"]
enabled = true

[mcp_servers.context7.env]
CONTEXT7_API_KEY = "ctx7_secret_toml_111"
`
	if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte(codexToml), 0600); err != nil {
		t.Fatal(err)
	}

	// 5. OpenCode config
	ocDir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(ocDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ocDir, "opencode.json"), []byte(`{
		"mcp": {
			"sentry": {
				"type": "remote",
				"url": "https://mcp.sentry.dev/mcp?secret=oc_secret_222",
				"headers": {"Authorization": "Bearer oc_bearer_333"},
				"enabled": false
			}
		}
	}`), 0600); err != nil {
		t.Fatal(err)
	}

	servers := scanInstalledMCPServers(home, "", proj, map[string]bool{"opencode:sentry": true})
	if len(servers) != 5 {
		t.Fatalf("expected 5 servers across all sources, got %d: %+v", len(servers), servers)
	}

	forbiddenSecrets := []string{
		"ghp_supersecret123",
		"secret_val_456",
		"ghp_env_secret_789",
		"pass_secret",
		"query_secret_999",
		"header_secret_abc",
		"safe-header-val",
		"paper_secret_000",
		"ctx7_secret_toml_111",
		"oc_secret_222",
		"oc_bearer_333",
	}

	byID := map[string]InstalledMCPServer{}
	for _, s := range servers {
		byID[s.ID] = s
		joined := s.Command + " " + strings.Join(s.Args, " ") + " " + s.URL + " " + strings.Join(s.EnvKeys, " ")
		for _, sec := range forbiddenSecrets {
			if strings.Contains(joined, sec) {
				t.Fatalf("secret %q leaked in server %+v", sec, s)
			}
		}
	}

	gh, ok := byID["claude:github"]
	if !ok {
		t.Fatalf("missing claude:github server")
	}
	if strings.Join(gh.EnvKeys, ",") != "GITHUB_PERSONAL_ACCESS_TOKEN,PUBLIC_FLAG" {
		t.Fatalf("unexpected github env keys: %v", gh.EnvKeys)
	}

	remote, ok := byID["project:remote-api"]
	if !ok {
		t.Fatalf("missing project:remote-api")
	}
	if remote.URL != "https://example.com/mcp" {
		t.Fatalf("expected sanitized URL https://example.com/mcp, got %q", remote.URL)
	}

	sentry, ok := byID["opencode:sentry"]
	if !ok {
		t.Fatalf("missing opencode:sentry")
	}
	if !sentry.Enabled {
		t.Fatalf("expected override to enable opencode:sentry")
	}
}

func TestMCPOverridePersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp_overrides.json")
	if err := setMCPOverride(path, "claude:github", false); err != nil {
		t.Fatalf("setMCPOverride: %v", err)
	}
	if err := setMCPOverride(path, "codex:context7", true); err != nil {
		t.Fatalf("setMCPOverride second: %v", err)
	}
	loaded := loadMCPOverrides(path)
	if loaded["claude:github"] != false || loaded["codex:context7"] != true {
		t.Fatalf("unexpected persisted overrides: %+v", loaded)
	}
}

func TestConnectAndDisconnectMCPAppAcrossAllCLIs(t *testing.T) {
	home := t.TempDir()
	overridesPath := filepath.Join(home, "mcp_overrides.json")

	// Pre-populate unrelated settings & servers across all 4 targets
	agDir := filepath.Join(home, ".gemini", "antigravity")
	codexDir := filepath.Join(home, ".codex")
	ocDir := filepath.Join(home, ".config", "opencode")
	for _, dir := range []string{agDir, codexDir, ocDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(agDir, "mcp_config.json"), []byte(`{"theme":"dark","mcpServers":{"keep-ag":{"command":"node","args":["keep.js"]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"hasCompletedOnboarding":true,"projects":{"C:\\repo":{"allowedTools":["Read"]}},"mcpServers":{"keep-claude":{"command":"node","args":["keep.js"]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ocDir, "opencode.json"), []byte(`{"$schema":"https://opencode.ai/config.json","mcp":{"keep-oc":{"type":"local","command":["node","keep.js"],"enabled":true}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("model = \"o3\"\n\n[mcp_servers.keep-codex]\ncommand = \"node\"\nargs = [\"keep.js\"]\nenabled = true\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Pre-seed a false override to verify connect clears it
	if err := setMCPOverride(overridesPath, "claude:falacy", false); err != nil {
		t.Fatal(err)
	}

	// Validation checks
	if _, err := connectMCPAppAt(home, "", overridesPath, ConnectAppInput{Name: "bad name!", Transport: "http", URL: "https://example.com/mcp"}); err == nil {
		t.Fatalf("expected error for invalid app name")
	}
	if _, err := connectMCPAppAt(home, "", overridesPath, ConnectAppInput{Name: "badurl", Transport: "http", URL: "ftp://example.com/mcp"}); err == nil {
		t.Fatalf("expected error for invalid URL scheme")
	}

	// Connect remote app (falacy) and stdio app (github) across all 4 targets
	allTargets := []string{"antigravity", "claude", "codex", "opencode"}
	resRemote, err := connectMCPAppAt(home, "", overridesPath, ConnectAppInput{
		Name:      "falacy",
		Transport: "http",
		URL:       "https://falacy.xyz/api/mcp",
		Headers:   map[string]string{"Authorization": "Bearer fal_secret_xyz"},
		Targets:   allTargets,
	})
	if err != nil {
		t.Fatalf("connect falacy: %v", err)
	}
	if len(resRemote.UpdatedTargets) != 4 {
		t.Fatalf("expected 4 updated targets for falacy, got %v", resRemote.UpdatedTargets)
	}

	resStdio, err := connectMCPAppAt(home, "", overridesPath, ConnectAppInput{
		Name:      "github",
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-github"},
		Env:       map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_secret_abc"},
		Targets:   allTargets,
	})
	if err != nil {
		t.Fatalf("connect github: %v", err)
	}
	if len(resStdio.UpdatedTargets) != 4 {
		t.Fatalf("expected 4 updated targets for github, got %v", resStdio.UpdatedTargets)
	}

	// Verify override was cleared
	if ov := loadMCPOverrides(overridesPath); len(ov) != 0 {
		t.Fatalf("expected false override to be cleared, got %+v", ov)
	}

	// Verify scanInstalledMCPServers discovers everything and redacts secrets
	servers := scanInstalledMCPServers(home, "", "", loadMCPOverrides(overridesPath))
	if len(servers) != 12 {
		t.Fatalf("expected 12 servers (4 kept + 4 falacy + 4 github), got %d: %+v", len(servers), servers)
	}
	for _, s := range servers {
		joined := s.Command + " " + strings.Join(s.Args, " ") + " " + s.URL + " " + strings.Join(s.EnvKeys, " ")
		if strings.Contains(joined, "fal_secret_xyz") || strings.Contains(joined, "ghp_secret_abc") {
			t.Fatalf("secret leaked in scanned server %+v", s)
		}
	}

	// Verify unrelated keys were preserved
	claudeRaw, _ := os.ReadFile(filepath.Join(home, ".claude.json"))
	if !strings.Contains(string(claudeRaw), `"hasCompletedOnboarding": true`) || !strings.Contains(string(claudeRaw), `"allowedTools"`) {
		t.Fatalf("claude unrelated keys lost: %s", string(claudeRaw))
	}
	agRaw, _ := os.ReadFile(filepath.Join(agDir, "mcp_config.json"))
	if !strings.Contains(string(agRaw), `"theme": "dark"`) {
		t.Fatalf("antigravity unrelated keys lost: %s", string(agRaw))
	}
	ocRaw, _ := os.ReadFile(filepath.Join(ocDir, "opencode.json"))
	if !strings.Contains(string(ocRaw), `"$schema"`) {
		t.Fatalf("opencode unrelated keys lost: %s", string(ocRaw))
	}
	codexRaw, _ := os.ReadFile(filepath.Join(codexDir, "config.toml"))
	if !strings.Contains(string(codexRaw), `model = "o3"`) {
		t.Fatalf("codex unrelated keys lost: %s", string(codexRaw))
	}

	// Disconnect falacy from all targets
	disRes, err := disconnectMCPAppAt(home, "", overridesPath, "falacy", nil)
	if err != nil {
		t.Fatalf("disconnect falacy: %v", err)
	}
	if len(disRes.UpdatedTargets) != 4 {
		t.Fatalf("expected 4 targets removed for falacy, got %v", disRes.UpdatedTargets)
	}

	after := scanInstalledMCPServers(home, "", "", loadMCPOverrides(overridesPath))
	if len(after) != 8 {
		t.Fatalf("expected 8 servers after disconnecting falacy, got %d: %+v", len(after), after)
	}
	for _, s := range after {
		if strings.EqualFold(s.Name, "falacy") {
			t.Fatalf("falacy should have been removed: %+v", s)
		}
	}
}
