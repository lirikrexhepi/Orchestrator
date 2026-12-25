package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBotSettingsHelpNamesEveryAcceptedKey(t *testing.T) {
	var update string
	for _, tool := range botTools {
		if tool.Name == "bot_update_config" {
			update = tool.InputSchema.Properties["settings"].Description
		}
	}
	for _, key := range botToolAcceptedKeys["bot_create"] {
		if key != "name" && !strings.Contains(botSettingsHelp, key) {
			t.Errorf("bot_create accepts %q but never says so", key)
		}
	}
	for _, key := range botToolAcceptedKeys["bot_update_config"] {
		if key != "name" && key != "botId" && !strings.Contains(botSettingsHelp+update, key) {
			t.Errorf("bot_update_config accepts %q but never says so", key)
		}
	}
}

func TestMergeBotSettings(t *testing.T) {
	merged, err := mergeBotSettings("bot_create", json.RawMessage(`{"name":"Rex","settings":{"role":"Repo engineer","maxRunsPerDay":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateToolArguments("bot_create", merged); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil || got["role"] != "Repo engineer" || got["maxRunsPerDay"] != float64(3) || got["name"] != "Rex" {
		t.Fatalf("merged = %s, %v", merged, err)
	}
	old := json.RawMessage(`{"name":"Rex","role":"Repo engineer"}`)
	if same, err := mergeBotSettings("bot_create", old); err != nil || string(same) != string(old) {
		t.Fatalf("the old flat form changed: %s, %v", same, err)
	}
	if _, err := mergeBotSettings("bot_create", json.RawMessage(`{"name":"a","settings":{"name":"b"}}`)); err == nil {
		t.Fatal("a key set twice must be refused")
	}
	typo, err := mergeBotSettings("bot_update_config", json.RawMessage(`{"botId":"x","settings":{"roel":"y"}}`))
	if err != nil || ValidateToolArguments("bot_update_config", typo) == nil {
		t.Fatal("a misspelled setting must be refused")
	}
}

func TestMergedToolsStayCallable(t *testing.T) {
	listed := toolNames(ToolsForScope(CallerScope{}))
	for name := range unlistedTools {
		if listed[name] {
			t.Errorf("%s is still listed", name)
		}
		if !IsKnownTool(name) {
			t.Errorf("%s can no longer be called by running chats", name)
		}
	}
	if !readOnlyTools["read_thread"] || !listed["browser_logs"] || !listed["browser_open"] {
		t.Fatal("a replacement tool is missing")
	}
}

func TestListedSchemasMatchAcceptedArguments(t *testing.T) {
	for _, tool := range append(AllTools(), listedTools(botTools)...) {
		for key := range tool.InputSchema.Properties {
			args, _ := json.Marshal(map[string]any{key: nil})
			if key == "settings" {
				continue
			}
			if err := ValidateToolArguments(tool.Name, args); err != nil {
				t.Errorf("%s lists %q but refuses it: %v", tool.Name, key, err)
			}
		}
	}
}
