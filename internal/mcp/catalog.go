package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"composer/internal/browser"
)

type ToolAnnotations struct {
	ReadOnly    bool `json:"readOnlyHint,omitempty"`
	Destructive bool `json:"destructiveHint,omitempty"`
}

var destructiveTools = map[string]bool{
	"stop_thread":           true,
	"browser_run":           true,
	"bot_exec_with_secrets": true,
}

var readOnlyTools = map[string]bool{
	"orchestrator_capabilities": true,
	"list_devices":              true,
	"list_threads":              true,
	"search_threads":            true,
	"read_thread":               true,
	"browser_tabs":              true,
	"browser_screenshot":        true,
	"browser_snapshot":          true,
	"browser_wait":              true,
	"bot_list_peers":            true,
	"bot_list_tasks":            true,
	"bot_get_config":            true,
}

var unlistedTools = map[string]bool{
	"browser_navigate": true,
	"browser_console":  true,
}

const pageLoadWaitMs = 8000

func listedTools(tools []Tool) []Tool {
	out := make([]Tool, 0, len(tools))
	for _, tool := range tools {
		if unlistedTools[tool.Name] {
			continue
		}
		if readOnlyTools[tool.Name] || destructiveTools[tool.Name] {
			tool.Annotations = &ToolAnnotations{
				ReadOnly:    readOnlyTools[tool.Name],
				Destructive: destructiveTools[tool.Name],
			}
		}
		out = append(out, tool)
	}
	return out
}

func mergeBotSettings(name string, rawArgs json.RawMessage) (json.RawMessage, error) {
	if name != "bot_create" && name != "bot_update_config" {
		return rawArgs, nil
	}
	var args map[string]json.RawMessage
	if len(rawArgs) == 0 || json.Unmarshal(rawArgs, &args) != nil {
		return rawArgs, nil
	}
	rawSettings, ok := args["settings"]
	if !ok {
		return rawArgs, nil
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(rawSettings, &settings); err != nil {
		return nil, fmt.Errorf("settings must be an object: %w", err)
	}
	delete(args, "settings")
	for key, value := range settings {
		if _, twice := args[key]; twice {
			return nil, fmt.Errorf("%q is set both in settings and beside it", key)
		}
		args[key] = value
	}
	return json.Marshal(args)
}

func pageScreenshot(ctx context.Context, bb BrowserBackend, threadID, tabID string, data any) CallToolResult {
	if waiter, ok := bb.(BrowserAutomationBackend); ok {
		_, _ = waiter.BrowserWait(ctx, threadID, tabID, browser.WaitOptions{
			Conditions: []browser.WaitCondition{{Kind: "load", State: "load"}},
			TimeoutMs:  pageLoadWaitMs,
		})
		time.Sleep(pagePaintDelay)
	}
	return withOptionalScreenshot(ctx, bb, threadID, tabID, true, false, data)
}

const pagePaintDelay = 250 * time.Millisecond
