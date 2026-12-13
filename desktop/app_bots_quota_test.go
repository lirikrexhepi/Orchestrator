package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"composer/internal/bots"
	"composer/internal/domain"
	"composer/internal/provider"
	"composer/internal/session"
	"composer/internal/storage/sqlite"
)

type fakeBotDriver struct {
	emitter provider.Emitter
	onSend  func(emit provider.Emitter, in domain.SendTurnInput)
}

func (d *fakeBotDriver) Kind() domain.DriverKind { return domain.DriverAntigravity }
func (d *fakeBotDriver) DisplayName() string     { return "FakeAG" }
func (d *fakeBotDriver) DefaultSettings() domain.ProviderSettings {
	return domain.ProviderSettings{Enabled: true}
}
func (d *fakeBotDriver) Probe(ctx context.Context, settings domain.ProviderSettings) domain.ProviderSnapshot {
	return domain.ProviderSnapshot{Availability: domain.AvailabilityReady}
}
func (d *fakeBotDriver) NewAdapter(settings domain.ProviderSettings, emit provider.Emitter) (provider.Adapter, error) {
	d.emitter = emit
	return &fakeBotAdapter{driver: d}, nil
}

type fakeBotAdapter struct {
	driver *fakeBotDriver
}

func (a *fakeBotAdapter) Driver() domain.DriverKind           { return domain.DriverAntigravity }
func (a *fakeBotAdapter) Capabilities() provider.Capabilities { return provider.Capabilities{} }
func (a *fakeBotAdapter) StartSession(ctx context.Context, in domain.SessionStartInput) (domain.Session, error) {
	return domain.Session{ThreadID: in.ThreadID, ProviderSessionID: "prov-sess-1"}, nil
}
func (a *fakeBotAdapter) SendTurn(ctx context.Context, in domain.SendTurnInput) error {
	if a.driver.onSend != nil {
		go a.driver.onSend(a.driver.emitter, in)
	}
	return nil
}
func (a *fakeBotAdapter) InterruptTurn(ctx context.Context, threadID string) error { return nil }
func (a *fakeBotAdapter) RespondToApproval(ctx context.Context, threadID, requestID string, decision domain.ApprovalDecision) error {
	return nil
}
func (a *fakeBotAdapter) RespondToQuestion(ctx context.Context, threadID, requestID string, answers []string) error {
	return nil
}
func (a *fakeBotAdapter) StopSession(ctx context.Context, threadID string) error { return nil }
func (a *fakeBotAdapter) StopAll(ctx context.Context) error                      { return nil }
func (a *fakeBotAdapter) HasSession(threadID string) bool                        { return true }

func TestExecuteBotRun_StandaloneQuotaBannerOnTurnCompletedPreventsWorktreeMerge(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, string(out), err)
		}
	}
	runGit("init")
	runGit("config", "user.email", "bot@test.local")
	runGit("config", "user.name", "Test Bot")
	_ = os.WriteFile(filepath.Join(repo, "app.go"), []byte("package main\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	driver := &fakeBotDriver{}
	driver.onSend = func(emit provider.Emitter, in domain.SendTurnInput) {
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventAgentMessage,
			Text:     "I started editing app.go.",
			Delta:    true,
		})
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventToolCall,
			Tool:     &domain.ToolCall{ID: "tc-1", Name: "edit_file", Target: "app.go", Status: domain.ToolCompleted},
		})
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventAgentMessage,
			Text:     "⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.",
			Delta:    true,
		})
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventTurnCompleted,
		})
	}

	registry := provider.NewRegistry(driver)
	app := &App{
		manager: session.NewManager(registry),
	}

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := bots.NewStore(db.Raw())
	eng := bots.NewEngine(bots.EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   &appBotRunner{app: app},
	})
	app.bots = eng

	bot, err := eng.CreateOrUpdateBot(context.Background(), bots.Bot{
		Name:         "Quota Guard Bot",
		Kind:         bots.KindRepo,
		Cwd:          repo,
		Driver:       string(domain.DriverAntigravity),
		ApprovalMode: bots.ApprovalAuto,
		Schedule:     bots.DefaultSchedulePolicy(),
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// Also verify direct ExecuteBotRun behavior and worktree non-merge via Engine.
	run, err := eng.TriggerRun(context.Background(), bot.ID, bots.OriginPerson, "Refactor app.go")
	if err != nil {
		t.Fatalf("trigger manual: %v", err)
	}

	var got bots.BotRun
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		r, ok, _ := store.GetRun(context.Background(), run.ID)
		if ok && r.Status != bots.StatusQueued && r.Status != bots.StatusRunning {
			got = r
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got.Status != bots.StatusWaitingQuota || got.Outcome != "quota_hit" {
		t.Fatalf("expected waiting_quota / quota_hit (not completed+merged), got status=%q outcome=%q err=%q", got.Status, got.Outcome, got.ErrorText)
	}
	if got.SessionID != "prov-sess-1" {
		t.Fatalf("expected SessionID=prov-sess-1 saved on paused run, got %q", got.SessionID)
	}
	if got.ResumeAt == nil || got.ResumeAt.Before(time.Now().Add(45*time.Minute)) {
		t.Fatalf("expected ResumeAt ~46m47s from now, got %v", got.ResumeAt)
	}
	if got.WorktreePath == "" {
		t.Fatal("expected WorktreePath preserved for quota resume")
	}
}

func TestExecuteBotRun_ProseQuotaMentionDoesNotFalsePositive(t *testing.T) {
	driver := &fakeBotDriver{}
	driver.onSend = func(emit provider.Emitter, in domain.SendTurnInput) {
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventAgentMessage,
			Text:     "- `⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.`\nFixed the parser.",
			Delta:    true,
		})
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventTurnCompleted,
		})
	}

	registry := provider.NewRegistry(driver)
	app := &App{
		manager: session.NewManager(registry),
	}
	runner := &appBotRunner{app: app}

	res := runner.ExecuteBotRun(context.Background(), bots.RunRequest{
		Bot: bots.Bot{
			ID:     "bot-prose",
			Name:   "Prose Bot",
			Driver: string(domain.DriverAntigravity),
		},
		RunID:  "run-prose-1",
		Cwd:    t.TempDir(),
		Prompt: "Explain the banner",
	})
	if res.Err != nil {
		t.Fatalf("unexpected err: %v", res.Err)
	}
	if res.QuotaHit {
		t.Fatalf("expected QuotaHit=false for prose mentioning quota banner, got %+v", res)
	}
	if !strings.Contains(res.Summary, "Fixed the parser") {
		t.Fatalf("unexpected summary: %q", res.Summary)
	}
}

func TestObserveQuotaEvent_InteractiveStandaloneBanner(t *testing.T) {
	var emitted []map[string]any
	app := &App{
		emitHook: func(name string, data ...interface{}) {
			if name == quotaLimitChannel && len(data) > 0 {
				if m, ok := data[0].(map[string]any); ok {
					emitted = append(emitted, m)
				}
			}
		},
	}

	// Standalone banner on interactive thread -> should emit quota:limit_hit.
	app.observeQuotaEvent(domain.RuntimeEvent{
		ThreadID: "interactive-1",
		Driver:   domain.DriverAntigravity,
		Account:  "acc-1",
		Kind:     domain.EventAgentMessage,
		Text:     "⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.",
		Delta:    true,
	})
	app.observeQuotaEvent(domain.RuntimeEvent{
		ThreadID: "interactive-1",
		Driver:   domain.DriverAntigravity,
		Account:  "acc-1",
		Kind:     domain.EventTurnCompleted,
	})
	if len(emitted) != 1 {
		t.Fatalf("expected 1 quota:limit_hit emission, got %d (%+v)", len(emitted), emitted)
	}
	if emitted[0]["threadId"] != "interactive-1" {
		t.Fatalf("unexpected threadId: %+v", emitted[0])
	}

	// Prose bullet mentioning banner on interactive thread -> must NOT emit.
	app.observeQuotaEvent(domain.RuntimeEvent{
		ThreadID: "interactive-2",
		Driver:   domain.DriverAntigravity,
		Kind:     domain.EventAgentMessage,
		Text:     "- \"Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.\"",
		Delta:    true,
	})
	app.observeQuotaEvent(domain.RuntimeEvent{
		ThreadID: "interactive-2",
		Driver:   domain.DriverAntigravity,
		Kind:     domain.EventTurnCompleted,
	})
	if len(emitted) != 1 {
		t.Fatalf("expected no false positive emission for prose, got %d (%+v)", len(emitted), emitted)
	}
}
