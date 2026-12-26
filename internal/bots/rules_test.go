package bots_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"composer/internal/bots"
	"composer/internal/domain"
	"composer/internal/storage/sqlite"
)

func TestExtractRuleCommand(t *testing.T) {
	// Eligible shell command
	cmd, ok := bots.ExtractRuleCommand(&domain.ApprovalRequest{
		RequestID: "req-1",
		Tool: &domain.ToolCall{
			Name:     "Bash",
			Category: domain.ToolCategoryCommand,
			Input:    map[string]any{"command": "  go test ./...  "},
		},
	})
	if !ok || cmd != "go test ./..." {
		t.Fatalf("expected trimmed command, got ok=%v cmd=%q", ok, cmd)
	}

	// Reject sandbox-disabled command
	if _, ok := bots.ExtractRuleCommand(&domain.ApprovalRequest{
		RequestID: "req-2",
		Tool: &domain.ToolCall{
			Name:     "Bash",
			Category: domain.ToolCategoryCommand,
			Input:    map[string]any{"command": "rm -rf /tmp/x", "dangerouslyDisableSandbox": true},
		},
	}); ok {
		t.Fatalf("expected dangerouslyDisableSandbox command to be rejected")
	}

	// Reject file write / non-command tools
	if _, ok := bots.ExtractRuleCommand(&domain.ApprovalRequest{
		RequestID: "req-3",
		Tool: &domain.ToolCall{
			Name:     "edit_file",
			Category: domain.ToolCategoryEdit,
			Target:   "main.go",
		},
	}); ok {
		t.Fatalf("expected edit_file to never qualify for exact-command rule")
	}

	// Reject MCP tool
	if _, ok := bots.ExtractRuleCommand(&domain.ApprovalRequest{
		RequestID: "req-4",
		Tool: &domain.ToolCall{
			Name:     "mcp_custom",
			Category: domain.ToolCategoryMCP,
			Input:    map[string]any{"command": "echo hi"},
		},
	}); ok {
		t.Fatalf("expected MCP tool to never qualify for exact-command rule")
	}
}

type blockingRunner struct {
	mu      sync.Mutex
	started chan string
	release chan struct{}
}

func (r *blockingRunner) ExecuteBotRun(ctx context.Context, req bots.RunRequest) bots.RunResult {
	if r.started != nil {
		select {
		case r.started <- req.RunID:
		default:
		}
	}
	if r.release != nil {
		select {
		case <-r.release:
		case <-ctx.Done():
			return bots.RunResult{ThreadID: "bot-" + req.RunID, Err: ctx.Err()}
		}
	}
	return bots.RunResult{ThreadID: "bot-" + req.RunID, Summary: "done " + req.TaskTitle}
}

func (r *blockingRunner) ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error {
	return nil
}

func (r *blockingRunner) RespondApproval(ctx context.Context, threadID, requestID, decision string) error {
	return nil
}

func (r *blockingRunner) RespondQuestion(ctx context.Context, threadID, requestID string, answers []string) error {
	return nil
}

func openTestBotsEngine(t *testing.T, runner bots.Runner) *bots.Engine {
	t.Helper()
	tmp := t.TempDir()
	db, err := sqlite.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	engine := bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(db.Raw()),
		BotsRoot: filepath.Join(tmp, "bots"),
		Runner:   runner,
	})
	t.Cleanup(engine.Stop)
	return engine
}

func TestApprovalRulesPersistenceAndServerVerification(t *testing.T) {
	ctx := context.Background()
	eng := openTestBotsEngine(t, &blockingRunner{})

	bot, err := eng.CreateOrUpdateBot(ctx, bots.Bot{
		Name:    "QA Bot",
		Kind:    bots.KindGeneral,
		Driver:  "claude",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// Refuses unknown pending approval (cannot forge arbitrary commands)
	if _, err := eng.AddApprovalRuleFromPending(ctx, "run-missing", "req-missing"); err == nil {
		t.Fatalf("expected AddApprovalRuleFromPending to fail without server-verified pending command")
	}

	// Register pending command as the live approval handler does
	eng.RegisterPendingRuleCommand("run-1", "req-1", bot.ID, "  go test ./internal/bots/...  ")
	updated, err := eng.AddApprovalRuleFromPending(ctx, "run-1", "req-1")
	if err != nil {
		t.Fatalf("AddApprovalRuleFromPending failed: %v", err)
	}
	if len(updated.ApprovalRules) != 1 || updated.ApprovalRules[0].Command != "go test ./internal/bots/..." {
		t.Fatalf("unexpected saved rules: %+v", updated.ApprovalRules)
	}

	if !eng.ShouldAutoApproveCommand(ctx, bot.ID, "go test ./internal/bots/...") {
		t.Fatalf("expected exact command match to auto-approve")
	}
	if eng.ShouldAutoApproveCommand(ctx, bot.ID, "go test ./internal/bots/... && rm -rf /") {
		t.Fatalf("expected modified command NOT to auto-approve")
	}

	afterRemove, err := eng.RemoveApprovalRule(ctx, bot.ID, "go test ./internal/bots/...")
	if err != nil {
		t.Fatalf("RemoveApprovalRule failed: %v", err)
	}
	if len(afterRemove.ApprovalRules) != 0 {
		t.Fatalf("expected 0 rules after removal, got %d", len(afterRemove.ApprovalRules))
	}
}

func TestParallelWorkerTasksAndDelegationGuards(t *testing.T) {
	ctx := context.Background()
	runner := &blockingRunner{
		started: make(chan string, 10),
		release: make(chan struct{}),
	}
	eng := openTestBotsEngine(t, runner)
	defer close(runner.release)

	botA, err := eng.CreateOrUpdateBot(ctx, bots.Bot{
		Name:             "Alpha",
		Kind:             bots.KindGeneral,
		Driver:           "claude",
		MaxParallelTasks: 3,
		Enabled:          true,
	})
	if err != nil {
		t.Fatalf("create botA: %v", err)
	}
	botB, err := eng.CreateOrUpdateBot(ctx, bots.Bot{
		Name:    "Beta",
		Kind:    bots.KindGeneral,
		Driver:  "claude",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("create botB: %v", err)
	}

	parentRun, err := eng.TriggerRun(ctx, botA.ID, bots.OriginPerson, "do two things")
	if err != nil {
		t.Fatalf("trigger parent: %v", err)
	}
	select {
	case <-runner.started:
	case <-time.After(3 * time.Second):
		t.Fatalf("parent run did not start in time")
	}

	parentThread := "bot-" + parentRun.ID

	// Spawn 2 parallel worker tasks under Alpha
	workers, err := eng.SpawnWorkerTasks(ctx, parentThread, []bots.WorkerTaskSpec{
		{Title: "Task 1", Prompt: "first"},
		{Title: "Task 2", Prompt: "second"},
	})
	if err != nil {
		t.Fatalf("SpawnWorkerTasks failed: %v", err)
	}
	if len(workers) != 2 {
		t.Fatalf("expected 2 workers, got %d", len(workers))
	}
	for _, w := range workers {
		if w.Mode != bots.ModeWorker || w.ParentRunID != parentRun.ID || !w.HumanRooted {
			t.Fatalf("unexpected worker metadata: %+v", w)
		}
	}

	// Self-delegation must be refused
	if _, err := eng.DelegateToBot(ctx, parentThread, botA.ID, "self"); err == nil {
		t.Fatalf("expected self-delegation to fail")
	}

	// Delegation to Beta succeeds and preserves humanRooted
	del, err := eng.DelegateToBot(ctx, parentThread, botB.ID, "handle beta part")
	if err != nil {
		t.Fatalf("DelegateToBot failed: %v", err)
	}
	if del.Depth != 1 || !del.HumanRooted || del.ToBotID != botB.ID {
		t.Fatalf("unexpected delegation: %+v", del)
	}

	// Wait for Beta's thread to register, then verify cycle back to Alpha is rejected!
	betaThread := "bot-" + del.ChildRunID
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := eng.ThreadContextFor(betaThread); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := eng.DelegateToBot(ctx, betaThread, botA.ID, "bounce back"); err == nil {
		t.Fatalf("expected delegation cycle back to Alpha to be refused")
	}
}
