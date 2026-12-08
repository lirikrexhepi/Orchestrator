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
