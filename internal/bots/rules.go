package bots

import (
	"strings"

	"composer/internal/domain"
)

const (
	// MaxRuleCommandLength bounds exact-command auto-approval rules.
	MaxRuleCommandLength = 4000
	// MaxApprovalRulesPerBot caps stored per-bot rules.
	MaxApprovalRulesPerBot = 200
	// MaxDelegationDepth prevents runaway bot-to-bot chains.
	MaxDelegationDepth = 3
	// MaxDelegationsPerRun bounds delegations initiated by one run.
	MaxDelegationsPerRun = 4
	// DefaultMaxParallelTasks is the default concurrent worktree worker cap per bot.
	DefaultMaxParallelTasks = 4
	// MaxParallelTasksCeiling is the hard ceiling for concurrent worktree workers per bot.
	MaxParallelTasksCeiling = 12
	// GlobalMaxParallelTasks caps concurrent bot worker tasks across all bots.
	GlobalMaxParallelTasks = 8
)

// NormalizeRuleCommand applies the only normalization an exact-command rule gets: trimming surrounding whitespace.
func NormalizeRuleCommand(command string) string {
	return strings.TrimSpace(command)
}

// ExtractRuleCommand extracts an exact, rule-eligible shell command from a live provider ApprovalRequest.
// Only command-execution approvals qualify — never file writes, MCP tools, network grants, or sandbox-disabled commands.
func ExtractRuleCommand(req *domain.ApprovalRequest) (string, bool) {
	if req == nil || req.Tool == nil {
		return "", false
	}
	tool := req.Tool
	if !isCommandTool(tool) {
		return "", false
	}
	if tool.Input != nil {
		if raw, exists := tool.Input["dangerouslyDisableSandbox"]; exists {
			if b, ok := raw.(bool); ok && b {
				return "", false
			}
			if raw != nil {
				if _, isBool := raw.(bool); !isBool {
					return "", false
				}
			}
		}
		for _, blocked := range []string{"networkApprovalContext", "additionalPermissions", "proposedNetworkPolicyAmendments"} {
			if v, exists := tool.Input[blocked]; exists && v != nil {
				if arr, ok := v.([]any); !ok || len(arr) > 0 {
					return "", false
				}
			}
		}
	}

	rawCmd := ""
	if tool.Input != nil {
		for _, key := range []string{"command", "CommandLine", "cmd"} {
			if v, ok := tool.Input[key].(string); ok && strings.TrimSpace(v) != "" {
				rawCmd = v
				break
			}
		}
	}
	if rawCmd == "" && strings.TrimSpace(tool.Target) != "" {
		rawCmd = tool.Target
	}
	if rawCmd == "" && strings.TrimSpace(req.Detail) != "" && isSingleCommandLine(req.Detail) {
		rawCmd = req.Detail
	}

	norm := NormalizeRuleCommand(rawCmd)
	if norm == "" || len(norm) > MaxRuleCommandLength {
		return "", false
	}
	// Never mark destructive/external or credential/payment commands eligible for auto-allow rules.
	if IsPersonOnly(norm) || IsConsequential(norm) {
		return "", false
	}
	return norm, true
}

func isCommandTool(t *domain.ToolCall) bool {
	if t == nil {
		return false
	}
	if t.Category == domain.ToolCategoryCommand {
		return true
	}
	name := strings.ToLower(strings.TrimSpace(t.Name))
	switch name {
	case "bash", "shell", "exec", "run_command", "command_execution", "execute_command", "terminal", "powershell":
		return true
	}
	kind := strings.ToLower(strings.TrimSpace(t.Kind))
	return kind == "command" || kind == "bash" || kind == "shell" || kind == "command_execution"
}

func isSingleCommandLine(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || len(trimmed) > MaxRuleCommandLength {
		return false
	}
	// Reject JSON payloads or multi-section descriptions from being misread as commands.
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return false
	}
	return true
}

// ClampMaxParallelTasks bounds a bot's parallel worker cap into [1, MaxParallelTasksCeiling].
func ClampMaxParallelTasks(n int) int {
	if n <= 0 {
		return DefaultMaxParallelTasks
	}
	if n > MaxParallelTasksCeiling {
		return MaxParallelTasksCeiling
	}
	return n
}
