package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// BotPeerInfo describes another configured bot visible to a bot caller.
type BotPeerInfo struct {
	BotID       string   `json:"botId"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Kind        string   `json:"kind"`
	Cwd         string   `json:"cwd,omitempty"`
	ScopePaths  []string `json:"scopePaths,omitempty"`
	Status      string   `json:"status"`
	You         bool     `json:"you,omitempty"`
}

// BotWorkerTaskSpec describes one isolated worktree task spawned in parallel by a bot.
type BotWorkerTaskSpec struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	Cwd    string `json:"cwd,omitempty"`
	Driver string `json:"driver,omitempty"`
	Model  string `json:"model,omitempty"`
}

// BotBackend is an optional extension of Backend enabling unified bot orchestration tools
// directly on the primary /mcp server with caller-scoped visibility and provenance checks.
type BotBackend interface {
	ListBotPeers(ctx context.Context, scope CallerScope) ([]BotPeerInfo, error)
	DelegateToBot(ctx context.Context, scope CallerScope, targetBotID, brief string) (any, error)
	SpawnBotTasks(ctx context.Context, scope CallerScope, tasks []BotWorkerTaskSpec) (any, error)
	ListBotTasks(ctx context.Context, scope CallerScope) (any, error)
	ExecBotCommandWithSecrets(ctx context.Context, scope CallerScope, command, cwd string) (any, error)
	RememberBotNote(ctx context.Context, scope CallerScope, key, note string) error
	GetBotConfig(ctx context.Context, scope CallerScope, botID string) (any, error)
	UpdateBotConfig(ctx context.Context, scope CallerScope, patch map[string]any) (any, error)
	CreateBot(ctx context.Context, scope CallerScope, spec map[string]any) (any, error)
	SendBotMessage(ctx context.Context, scope CallerScope, text string) error
	SetBotStatus(ctx context.Context, scope CallerScope, status string) error
	ReactBotMessage(ctx context.Context, scope CallerScope, emoji string) error
	AskBotUser(ctx context.Context, scope CallerScope, question string, options []string, defaultOption string) (any, error)
}

var botTools = []Tool{
	{
		Name:        "bot_list_peers",
		Description: "List other Orchestrator Bots (id, name, description, kind, cwd, scopePaths, status). Use a botId with bot_delegate.",
		InputSchema: ToolInputSchema{
			Type: "object",
		},
	},
	{
		Name:        "bot_delegate",
		Description: "Hand work to another Orchestrator Bot. It starts a run with your brief while preserving human-rooted provenance; max chain depth 3, no cycles, at most 4 delegations per run.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"botId": {Type: "string", Description: "Target bot ID from bot_list_peers"},
				"brief": {Type: "string", Description: "Clear task brief and definition of done"},
			},
			Required: []string{"botId", "brief"},
		},
	},
	{
		Name:        "bot_spawn_tasks",
		Description: "Spawn 1 to 8 parallel worker tasks in isolated git worktrees (full edit access inside each worktree) so independent pieces of work execute concurrently. Returns spawned task run IDs immediately; do not poll in a loop.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"tasks": {
					Type:        "array",
					Description: "List of independent tasks to run in parallel worktrees (each with title, prompt, and optional cwd/driver/model)",
					Items:       &PropertySchema{Type: "object"},
				},
			},
			Required: []string{"tasks"},
		},
	},
	{
		Name:        "bot_list_tasks",
		Description: "List worker tasks and peer delegations spawned by your bot, including their live status, branch, and summary.",
		InputSchema: ToolInputSchema{
			Type: "object",
		},
	},
	{
		Name:        "bot_exec_with_secrets",
		Description: "Run a shell command in your workspace with ONLY this bot's allowed vault secrets injected as environment variables; all secret values are scrubbed from output.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"command": {Type: "string", Description: "Shell command to run"},
				"cwd":     {Type: "string", Description: "Optional working directory"},
			},
			Required: []string{"command"},
		},
	},
	{
		Name:        "bot_remember",
		Description: "Persist a durable key-value note in this bot's isolated memory so future runs remember user preferences, facts, or handled items.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"key":  {Type: "string", Description: "Short slug key (e.g. 'pr-style', 'last-checked')"},
				"note": {Type: "string", Description: "Concise fact or preference to remember"},
			},
			Required: []string{"key", "note"},
		},
	},
	{
		Name:        "bot_get_config",
		Description: "Inspect a bot's full configuration, available providers/accounts, triggers, recent runs/errors, approval rules, and PC idle-learning status (bots inspect themselves; interactive agents pass botId or bot name).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"botId": {Type: "string", Description: "Bot ID or name (required for interactive agents; omitted by bots)"},
			},
		},
	},
	{
		Name:        "bot_update_config",
		Description: "Update a bot's configuration (isolation kind, cwd, fallback account/driver/instructions, model, enabled, schedule, triggers, approval rules, or session). Pass only fields to change (interactive agents pass botId or bot name; bots target themselves on human-rooted turns).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"botId":                {Type: "string", Description: "Bot ID or name (required for interactive agents; omitted by bots)"},
				"name":                 {Type: "string"},
				"role":                 {Type: "string", Description: "Short role/title subtitle (e.g. 'Repo engineer')"},
				"description":          {Type: "string"},
				"icon":                 {Type: "string"},
				"talkingStyle":         {Type: "string", Description: "Texting voice preset: warm, casual, crisp, or native"},
				"kind":                 {Type: "string", Description: "Isolation mode: repo, workspace, or general"},
				"enabled":              {Type: "boolean"},
				"driver":               {Type: "string"},
				"model":                {Type: "string"},
				"executorModel":        {Type: "string", Description: "Executor model for Orchestrator planner/executor pairing (hydrogen, helium, neon, sonnet)"},
				"fallbackDriver":       {Type: "string", Description: "Fallback provider (can be the same driver as primary when using fallbackAccount, or '' to wait for reset)"},
				"fallbackAccount":      {Type: "string", Description: "Specific fallback account ID to fail over to on quota exhaustion"},
				"fallbackModel":        {Type: "string"},
				"fallbackInstructions": {Type: "string", Description: "Custom instructions applied only when running in quota fallback mode"},
				"subagentDriver":       {Type: "string", Description: "Preferred provider for delegated child subagents/workers (defaults to primary driver)"},
				"subagentModel":        {Type: "string", Description: "Preferred model for delegated child subagents/workers (e.g. gemini-4-hydrogen)"},
				"subagentAccounts":     {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Ordered account priority list for child subagents/workers (drains earlier accounts first)"},
				"accountIds":           {Type: "array", Items: &PropertySchema{Type: "string"}},
				"approvalMode":         {Type: "string", Description: "review or auto"},
				"allowBrowser":         {Type: "boolean"},
				"controlWithoutAsking": {Type: "boolean"},
				"cwd":                  {Type: "string"},
				"scopePaths":           {Type: "array", Items: &PropertySchema{Type: "string"}},
				"maxTurnsPerRun":       {Type: "integer", Description: "0 for unlimited"},
				"maxRunsPerHour":       {Type: "integer"},
				"maxRunsPerDay":        {Type: "integer", Description: "Max automatic runs per day (0 for unlimited)"},
				"maxConsecutiveFails":  {Type: "integer"},
				"maxParallelTasks":     {Type: "integer"},
				"compactionThreshold":  {Type: "integer"},
				"systemPrompt":         {Type: "string"},
				"smartIdle":            {Type: "boolean", Description: "Only run scheduled/polling checks when PC is idle"},
				"intervalMinutes":      {Type: "integer", Description: "Cooldown / interval in minutes (e.g. 480 for 3x/day)"},
				"onBoot":               {Type: "boolean"},
				"onQuotaReset":         {Type: "boolean"},
				"yieldToInteractive":   {Type: "boolean", Description: "Pause new runs while any interactive agent is active"},
				"quotaReservePct":      {Type: "integer"},
				"useItOrLoseItMins":    {Type: "integer"},
				"triggers":             {Type: "array", Items: &PropertySchema{Type: "object"}, Description: "Triggers to create or update ({id?, kind?, label?, enabled?, config?})"},
				"deleteTriggerIds":     {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Trigger IDs owned by this bot to delete"},
				"removeApprovalRules":  {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Exact-command auto-allow rules to remove"},
				"memoryFile":           {Type: "string", Description: "Replace this bot's isolated MEMORY.md content"},
				"deleteMemoryKeys":     {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Key-value memory ledger keys to delete"},
				"compactSession":       {Type: "boolean", Description: "Compact this bot's persistent session now"},
				"resetSession":         {Type: "boolean", Description: "Reset this bot's persistent session"},
				"presenceEnabled":      {Type: "boolean", Description: "Enable or disable local PC idle/activity learning"},
			},
		},
	},
	{
		Name:        "bot_create",
		Description: "Create a new Orchestrator Bot with optional schedule/triggers, model/account routing, and subagent preferences.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"name":                 {Type: "string", Description: "Bot name"},
				"role":                 {Type: "string", Description: "Short role/title subtitle"},
				"description":          {Type: "string"},
				"icon":                 {Type: "string", Description: "Mascot icon: cat, blob, star, ghost, crab, owl, sprout, spark"},
				"talkingStyle":         {Type: "string", Description: "Texting voice preset: warm, casual, crisp, or native"},
				"kind":                 {Type: "string", Description: "Isolation mode: repo, workspace, or general"},
				"enabled":              {Type: "boolean"},
				"driver":               {Type: "string"},
				"model":                {Type: "string"},
				"executorModel":        {Type: "string", Description: "Executor model for Orchestrator planner/executor pairing"},
				"accountIds":           {Type: "array", Items: &PropertySchema{Type: "string"}},
				"fallbackDriver":       {Type: "string"},
				"fallbackAccount":      {Type: "string"},
				"fallbackModel":        {Type: "string"},
				"fallbackInstructions": {Type: "string"},
				"subagentDriver":       {Type: "string"},
				"subagentModel":        {Type: "string"},
				"subagentAccounts":     {Type: "array", Items: &PropertySchema{Type: "string"}},
				"approvalMode":         {Type: "string", Description: "review or auto"},
				"allowBrowser":         {Type: "boolean"},
				"controlWithoutAsking": {Type: "boolean"},
				"cwd":                  {Type: "string"},
				"scopePaths":           {Type: "array", Items: &PropertySchema{Type: "string"}},
				"maxTurnsPerRun":       {Type: "integer", Description: "0 for unlimited"},
				"maxRunsPerHour":       {Type: "integer"},
				"maxRunsPerDay":        {Type: "integer"},
				"maxConsecutiveFails":  {Type: "integer"},
				"maxParallelTasks":     {Type: "integer"},
				"systemPrompt":         {Type: "string"},
				"smartIdle":            {Type: "boolean"},
				"intervalMinutes":      {Type: "integer"},
				"onBoot":               {Type: "boolean"},
				"onQuotaReset":         {Type: "boolean"},
				"yieldToInteractive":   {Type: "boolean"},
				"quotaReservePct":      {Type: "integer"},
				"useItOrLoseItMins":    {Type: "integer"},
				"triggers":             {Type: "array", Items: &PropertySchema{Type: "object"}, Description: "Initial triggers ({kind, label?, enabled?, config?})"},
			},
			Required: []string{"name"},
		},
	},
	{
		Name:        "bot_send_message",
		Description: "Send the person one short chat bubble immediately mid-turn (e.g. a quick ack, a milestone, or one part of the result). Do not repeat what you send here in your final reply.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"text": {Type: "string", Description: "Plain short message text"},
			},
			Required: []string{"text"},
		},
	},
	{
		Name:        "bot_set_status",
		Description: "Update your live status line while you work (2 to 6 word gerund phrase, e.g. 'checking recent test failures', no ellipsis). Never mention this tool to the user.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"status": {Type: "string", Description: "Short gerund phrase describing current step"},
			},
			Required: []string{"status"},
		},
	},
	{
		Name:        "bot_react",
		Description: "React with one emoji to the user's latest message (e.g. '👍', '❤️', '🔥'). Use sparingly when it fits; can stand alone if you reply (pass).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"emoji": {Type: "string", Description: "Single emoji"},
			},
			Required: []string{"emoji"},
		},
	},
	{
		Name:        "bot_ask_user",
		Description: "Ask the person only what you cannot settle yourself (personal choices, credentials, or before irreversible/external actions). Decide everything else yourself and state what you chose.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"question":      {Type: "string", Description: "Clear single question"},
				"options":       {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Concrete short answer choices"},
				"defaultOption": {Type: "string", Description: "Recommended default choice"},
			},
			Required: []string{"question"},
		},
	},
}

var botToolAcceptedKeys = map[string][]string{
	"bot_list_peers":        {},
	"bot_delegate":          {"botId", "brief"},
	"bot_spawn_tasks":       {"tasks"},
	"bot_list_tasks":        {},
	"bot_exec_with_secrets": {"command", "cwd"},
	"bot_remember":          {"key", "note"},
	"bot_get_config":        {"botId"},
	"bot_update_config":     {"botId", "name", "role", "description", "icon", "talkingStyle", "kind", "enabled", "driver", "model", "executorModel", "fallbackDriver", "fallbackAccount", "fallbackModel", "fallbackInstructions", "subagentDriver", "subagentModel", "subagentAccounts", "accountIds", "approvalMode", "allowBrowser", "controlWithoutAsking", "cwd", "scopePaths", "maxTurnsPerRun", "maxRunsPerHour", "maxRunsPerDay", "maxConsecutiveFails", "maxParallelTasks", "compactionThreshold", "systemPrompt", "smartIdle", "intervalMinutes", "onBoot", "onQuotaReset", "yieldToInteractive", "quotaReservePct", "useItOrLoseItMins", "triggers", "deleteTriggerIds", "removeApprovalRules", "memoryFile", "deleteMemoryKeys", "compactSession", "resetSession", "presenceEnabled"},
	"bot_create":            {"name", "role", "description", "icon", "talkingStyle", "kind", "enabled", "driver", "model", "executorModel", "accountIds", "fallbackDriver", "fallbackAccount", "fallbackModel", "fallbackInstructions", "subagentDriver", "subagentModel", "subagentAccounts", "approvalMode", "allowBrowser", "controlWithoutAsking", "cwd", "scopePaths", "maxTurnsPerRun", "maxRunsPerHour", "maxRunsPerDay", "maxConsecutiveFails", "maxParallelTasks", "systemPrompt", "smartIdle", "intervalMinutes", "onBoot", "onQuotaReset", "yieldToInteractive", "quotaReservePct", "useItOrLoseItMins", "triggers"},
	"bot_send_message":      {"text"},
	"bot_set_status":        {"status"},
	"bot_react":             {"emoji"},
	"bot_ask_user":          {"question", "options", "defaultOption"},
}

func isBotTool(name string) bool {
	_, ok := botToolAcceptedKeys[name]
	return ok
}

func botToolAllowedForScope(name string, scope CallerScope) bool {
	if !scope.IsBot {
		if scope.IsSubagent {
			return false
		}
		switch name {
		case "bot_list_peers", "bot_get_config", "bot_update_config", "bot_create":
			return true
		default:
			return false
		}
	}
	switch name {
	case "bot_delegate", "bot_spawn_tasks":
		return scope.BotMode != "worker"
	case "bot_update_config", "bot_create":
		return scope.BotMode != "worker" && scope.HumanRooted
	case "bot_exec_with_secrets":
		return scope.HasAllowedSecrets
	case "bot_list_peers", "bot_list_tasks", "bot_remember", "bot_get_config", "bot_send_message", "bot_set_status", "bot_react", "bot_ask_user":
		return true
	default:
		return false
	}
}

func botToolsForScope(scope CallerScope) []Tool {
	out := make([]Tool, 0, len(botTools))
	for _, t := range botTools {
		if botToolAllowedForScope(t.Name, scope) {
			out = append(out, t)
		}
	}
	return out
}

func executeBotTool(ctx context.Context, backend Backend, scope CallerScope, name string, rawArgs json.RawMessage) CallToolResult {
	if !botToolAllowedForScope(name, scope) {
		return toolError(fmt.Sprintf("tool %q is not available for this caller", name))
	}
	bb, ok := backend.(BotBackend)
	if !ok {
		return toolError("bot tools are not supported on this server")
	}

	switch name {
	case "bot_list_peers":
		peers, err := bb.ListBotPeers(ctx, scope)
		if err != nil {
			return toolError(err.Error())
		}
		if peers == nil {
			peers = []BotPeerInfo{}
		}
		return toolSuccess(map[string]any{"bots": peers})

	case "bot_delegate":
		var args struct {
			BotID string `json:"botId"`
			Brief string `json:"brief"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		args.BotID = strings.TrimSpace(args.BotID)
		args.Brief = strings.TrimSpace(args.Brief)
		if args.BotID == "" || args.Brief == "" {
			return toolError("botId and brief are required")
		}
		res, err := bb.DelegateToBot(ctx, scope, args.BotID, args.Brief)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_spawn_tasks":
		var args struct {
			Tasks []BotWorkerTaskSpec `json:"tasks"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if len(args.Tasks) == 0 {
			return toolError("tasks array must contain at least one task")
		}
		if len(args.Tasks) > 8 {
			return toolError("at most 8 parallel tasks may be spawned per call")
		}
		for i := range args.Tasks {
			args.Tasks[i].Title = strings.TrimSpace(args.Tasks[i].Title)
			args.Tasks[i].Prompt = strings.TrimSpace(args.Tasks[i].Prompt)
			if args.Tasks[i].Title == "" || args.Tasks[i].Prompt == "" {
				return toolError(fmt.Sprintf("task[%d] requires both title and prompt", i))
			}
		}
		res, err := bb.SpawnBotTasks(ctx, scope, args.Tasks)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_list_tasks":
		res, err := bb.ListBotTasks(ctx, scope)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_exec_with_secrets":
		var args struct {
			Command string `json:"command"`
			Cwd     string `json:"cwd"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		args.Command = strings.TrimSpace(args.Command)
		if args.Command == "" {
			return toolError("command is required")
		}
		res, err := bb.ExecBotCommandWithSecrets(ctx, scope, args.Command, strings.TrimSpace(args.Cwd))
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_remember":
		var args struct {
			Key  string `json:"key"`
			Note string `json:"note"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		args.Key = strings.TrimSpace(args.Key)
		args.Note = strings.TrimSpace(args.Note)
		if args.Key == "" || args.Note == "" {
			return toolError("key and note are required")
		}
		if err := bb.RememberBotNote(ctx, scope, args.Key, args.Note); err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]any{"ok": true, "key": args.Key})

	case "bot_get_config":
		var args struct {
			BotID string `json:"botId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		res, err := bb.GetBotConfig(ctx, scope, strings.TrimSpace(args.BotID))
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_update_config":
		var patch map[string]any
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &patch); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		hasUpdateField := false
		for k := range patch {
			if k != "botId" {
				hasUpdateField = true
				break
			}
		}
		if !hasUpdateField {
			return toolError("provide at least one config field to update")
		}
		res, err := bb.UpdateBotConfig(ctx, scope, patch)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_create":
		var spec map[string]any
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &spec); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if nameStr, _ := spec["name"].(string); strings.TrimSpace(nameStr) == "" {
			return toolError("name is required")
		}
		res, err := bb.CreateBot(ctx, scope, spec)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "bot_send_message":
		var args struct {
			Text string `json:"text"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.Text) == "" {
			return toolError("text is required")
		}
		if err := bb.SendBotMessage(ctx, scope, strings.TrimSpace(args.Text)); err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]any{"sent": true, "note": "Shown in chat now. Do not repeat it in your final reply."})

	case "bot_set_status":
		var args struct {
			Status string `json:"status"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.Status) == "" {
			return toolError("status is required")
		}
		if err := bb.SetBotStatus(ctx, scope, strings.TrimSpace(args.Status)); err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]any{"ok": true})

	case "bot_react":
		var args struct {
			Emoji string `json:"emoji"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.Emoji) == "" {
			return toolError("emoji is required")
		}
		if err := bb.ReactBotMessage(ctx, scope, strings.TrimSpace(args.Emoji)); err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]any{"ok": true})

	case "bot_ask_user":
		var args struct {
			Question      string   `json:"question"`
			Options       []string `json:"options"`
			DefaultOption string   `json:"defaultOption"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.Question) == "" {
			return toolError("question is required")
		}
		res, err := bb.AskBotUser(ctx, scope, strings.TrimSpace(args.Question), args.Options, strings.TrimSpace(args.DefaultOption))
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	default:
		return toolError(fmt.Sprintf("unknown bot tool %q", name))
	}
}
