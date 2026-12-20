package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncOrchestratorSettingsPreservesExistingKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	initialCfg := `{
  "plugins": {"swarm": {"enabled": true}},
  "userSettings": {
    "autoExecutionPolicy": "EAGER",
    "orchestratorExecutorModel": "MODEL_PLACEHOLDER_M526"
  }
}`
	if err := os.WriteFile(cfgPath, []byte(initialCfg), 0o600); err != nil {
		t.Fatal(err)
	}

	acpSettingsPath := filepath.Join(dir, "antigravity-acp", "settings.json")
	if err := os.MkdirAll(filepath.Dir(acpSettingsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(acpSettingsPath, []byte(`{"auth":{"type":"oauth-personal"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := SyncOrchestratorSettings(dir, "gemini-4-neon-high", "gemini-helium-medium"); err != nil {
		t.Fatalf("SyncOrchestratorSettings: %v", err)
	}

	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(rawCfg, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["plugins"] == nil {
		t.Fatalf("expected existing plugins key preserved: %s", rawCfg)
	}
	us := cfg["userSettings"].(map[string]any)
	if us["autoExecutionPolicy"] != "EAGER" {
		t.Fatalf("expected autoExecutionPolicy preserved, got %v", us["autoExecutionPolicy"])
	}
	if us["orchestratorModel"] != "MODEL_PLACEHOLDER_M532" {
		t.Fatalf("orchestratorModel = %v, want MODEL_PLACEHOLDER_M532", us["orchestratorModel"])
	}
	if us["orchestratorExecutorModel"] != "MODEL_PLACEHOLDER_M557" {
		t.Fatalf("orchestratorExecutorModel = %v, want MODEL_PLACEHOLDER_M557", us["orchestratorExecutorModel"])
	}

	rawSet, err := os.ReadFile(acpSettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(rawSet, &settings); err != nil {
		t.Fatal(err)
	}
	if settings["auth"] == nil {
		t.Fatalf("expected existing auth key preserved: %s", rawSet)
	}
	orch := settings["orchestrator"].(map[string]any)
	if orch["planner"] != "gemini-4-neon-high" || orch["executor"] != "gemini-helium-medium" {
		t.Fatalf("unexpected orchestrator block: %+v", orch)
	}
}
