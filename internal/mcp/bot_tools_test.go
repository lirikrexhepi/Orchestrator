package mcp

import (
	"testing"

	"composer/internal/domain"
)

func toolNames(tools []Tool) map[string]bool {
	m := make(map[string]bool, len(tools))
	for _, t := range tools {
		m[t.Name] = true
	}
	return m
}

func TestToolsForScopeFiltering(t *testing.T) {
	// 1. Normal top-level agent: gets standard + browser tools + bot inspection/config tools,
	//    NEVER bot runtime/secret tools (bot_spawn_tasks, bot_delegate, bot_exec_with_secrets, bot_remember, bot_list_tasks).
	normal := toolNames(ToolsForScope(CallerScope{ThreadID: "t-1", Permission: domain.PermissionDefault}))
	if !normal["delegate_task"] || !normal["browser_open"] {
		t.Fatalf("expected normal agent to see delegate_task and browser_open")
	}
	if !normal["bot_list_peers"] || !normal["bot_get_config"] || !normal["bot_update_config"] || !normal["bot_create"] {
		t.Fatalf("expected normal top-level agent to see bot_list_peers, bot_get_config, bot_update_config, and bot_create")
	}
	if normal["bot_spawn_tasks"] || normal["bot_delegate"] || normal["bot_exec_with_secrets"] || normal["bot_remember"] || normal["bot_list_tasks"] {
		t.Fatalf("normal agent must NOT see bot runtime/secret tools")
	}

	// 1b. Subagent: gets ZERO bot_* tools
	sub := toolNames(ToolsForScope(CallerScope{ThreadID: "t-sub", Permission: domain.PermissionDefault, IsSubagent: true}))
	if sub["bot_list_peers"] || sub["bot_get_config"] || sub["bot_update_config"] || sub["bot_create"] || sub["bot_spawn_tasks"] {
		t.Fatalf("subagent must NOT see any bot_* tools")
	}

	// 2. Bot without browser or secrets: gets bot coordinator tools, NO browser_*, NO bot_exec_with_secrets
	coordBot := toolNames(ToolsForScope(CallerScope{
		ThreadID:          "bot-run-1",
		IsBot:             true,
		BotID:             "bot-1",
		BotMode:           "direct",
		AllowBrowser:      false,
		HasAllowedSecrets: false,
	}))
	if !coordBot["bot_spawn_tasks"] || !coordBot["bot_delegate"] || !coordBot["bot_list_peers"] || !coordBot["bot_remember"] {
		t.Fatalf("expected coordinator bot to see bot orchestration tools")
	}
	if coordBot["browser_open"] {
		t.Fatalf("bot with AllowBrowser=false must NOT see browser_* tools")
	}
	if coordBot["bot_exec_with_secrets"] {
		t.Fatalf("bot without AllowedSecrets must NOT see bot_exec_with_secrets")
	}

	// 3. Bot with browser + secrets enabled sees both
	fullBot := toolNames(ToolsForScope(CallerScope{
		ThreadID:          "bot-run-2",
		IsBot:             true,
		BotID:             "bot-2",
		BotMode:           "direct",
		AllowBrowser:      true,
		HasAllowedSecrets: true,
	}))
	if !fullBot["browser_open"] || !fullBot["bot_exec_with_secrets"] {
		t.Fatalf("expected bot with browser+secrets enabled to see browser_open and bot_exec_with_secrets")
	}

	// 4. Worker bot cannot spawn further tasks/subagents or delegate
	workerBot := toolNames(ToolsForScope(CallerScope{
		ThreadID: "bot-run-3",
		IsBot:    true,
		BotID:    "bot-1",
		BotMode:  "worker",
	}))
	if workerBot["bot_spawn_tasks"] || workerBot["bot_delegate"] || workerBot["delegate_task"] {
		t.Fatalf("worker bot must NOT see spawning or delegation tools")
	}
	if !workerBot["bot_remember"] || !workerBot["bot_list_tasks"] {
		t.Fatalf("worker bot should still see bot_remember and bot_list_tasks")
	}
}

func TestAsymmetricWorktreeEscalationAndHumanRootedControl(t *testing.T) {
	reviewBot := CallerScope{
		ThreadID:             "bot-run-1",
		Permission:           domain.PermissionDefault,
		IsBot:                true,
		BotMode:              "direct",
		HumanRooted:          true,
		ControlWithoutAsking: true,
	}

	// Coordinator bot in review/default mode CAN escalate to bypassPermissions ONLY in an isolated worktree.
	perm, err := ResolveChildPermissionForScope(reviewBot, domain.PermissionBypass, true)
	if err != nil || perm != domain.PermissionBypass {
		t.Fatalf("expected worktree escalation for bot coordinator, got perm=%q err=%v", perm, err)
	}
	// Local checkout escalation remains strictly refused.
	if _, err := ResolveChildPermissionForScope(reviewBot, domain.PermissionBypass, false); err == nil {
		t.Fatalf("expected local checkout escalation to be refused")
	}
	// Normal agent cannot escalate even with worktree=true.
	normal := CallerScope{ThreadID: "t-1", Permission: domain.PermissionDefault}
	if _, err := ResolveChildPermissionForScope(normal, domain.PermissionBypass, true); err == nil {
		t.Fatalf("expected normal agent escalation to be refused")
	}

	// Human-rooted bot with ControlWithoutAsking may drive higher-privileged threads.
	if err := CheckTargetPermissionForScope(reviewBot, domain.PermissionBypass); err != nil {
		t.Fatalf("expected human-rooted bot with ControlWithoutAsking to control target thread: %v", err)
	}

	// Background/automated bot run (HumanRooted=false) CANNOT drive higher-privileged threads.
	bgBot := reviewBot
	bgBot.HumanRooted = false
	if err := CheckTargetPermissionForScope(bgBot, domain.PermissionBypass); err == nil {
		t.Fatalf("expected background bot run (HumanRooted=false) to be denied higher-privileged target control")
	}
}
