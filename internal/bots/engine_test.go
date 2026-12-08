package bots

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"composer/internal/storage/sqlite"
)

type fakeRunner struct {
	mu              sync.Mutex
	calls           []RunRequest
	resumedThreads  []string
	nextResult      RunResult
	doneCh          chan struct{}
}

func (f *fakeRunner) ExecuteBotRun(ctx context.Context, req RunRequest) RunResult {
	f.mu.Lock()
	f.calls = append(f.calls, req)
	res := f.nextResult
	ch := f.doneCh
	f.mu.Unlock()
	if ch != nil {
		defer close(ch)
	}
	return res
}

func (f *fakeRunner) ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error {
	f.mu.Lock()
	f.resumedThreads = append(f.resumedThreads, threadID)
	f.mu.Unlock()
	return nil
}

func TestEngine_QuotaReserveAndUseItOrLoseIt(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	snap := QuotaSnapshot{Known: true, RemainingPct: 15, ResetsAt: now.Add(4 * time.Hour)}
	runner := &fakeRunner{nextResult: RunResult{Summary: "Fixed 2 Falacy items"}}

	eng := NewEngine(EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Quota:    func(driver, account string) QuotaSnapshot { return snap },
		Now:      func() time.Time { return now },
	})

	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:         "Falacy Fixer",
		SystemPrompt: "Fix open items on the falacy board.",
		Kind:         KindGeneral,
		Driver:       "antigravity",
		Enabled:      true,
		Schedule:     DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// Below 25% reserve floor and reset is 4h away -> must queue as waiting_quota.
	run, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "")
	if err != nil {
		t.Fatalf("trigger run: %v", err)
	}
	if run.Status != StatusWaitingQuota {
		t.Fatalf("expected waiting_quota, got %s", run.Status)
	}

	// Within 90-minute use-it-or-lose-it window -> allowed to run!
	snap.ResetsAt = now.Add(45 * time.Minute)
	runner.doneCh = make(chan struct{})
	run2, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "")
	if err != nil {
		t.Fatalf("trigger in use-it-or-lose-it window: %v", err)
	}
	<-runner.doneCh
	time.Sleep(25 * time.Millisecond)

	stored, ok, _ := NewStore(db.Raw()).GetRun(ctx, run2.ID)
	if !ok || stored.Status != StatusCompleted {
		t.Fatalf("expected completed run, got ok=%v status=%s", ok, stored.Status)
	}
}

func TestEngine_QuotaResumeInteractiveThread(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots2.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	runner := &fakeRunner{}
	eng := NewEngine(EngineOptions{
		Store:  NewStore(db.Raw()),
		Runner: runner,
		Now:    func() time.Time { return now },
	})

	ctx := context.Background()
	_, err = eng.QueueQuotaResume(ctx, QuotaResumeItem{
		TargetKind: "interactive_thread",
		TargetID:   "thread-abc",
		Driver:     "antigravity",
		ResumeAt:   now.Add(10 * time.Minute),
		Prompt:     "Continue where you left off",
	})
	if err != nil {
		t.Fatalf("queue resume: %v", err)
	}

	eng.Tick(ctx, false)
	if len(runner.resumedThreads) != 0 {
		t.Fatalf("expected not resumed before reset time")
	}

	now = now.Add(15 * time.Minute)
	eng.Tick(ctx, false)
	if len(runner.resumedThreads) != 1 || runner.resumedThreads[0] != "thread-abc" {
		t.Fatalf("expected thread-abc to resume at reset, got %v", runner.resumedThreads)
	}
}

func TestSentinel_RetryLoopTrips(t *testing.T) {
	s := NewSentinel(3)
	if tripped, _ := s.ObserveToolError("r1", "run_command", "exit status 1"); tripped {
		t.Fatal("should not trip on 1st error")
	}
	if tripped, _ := s.ObserveToolError("r1", "run_command", "exit status 1"); tripped {
		t.Fatal("should not trip on 2nd error")
	}
	if tripped, _ := s.ObserveToolError("r1", "run_command", "exit status 1"); !tripped {
		t.Fatal("expected trip on 3rd identical failure")
	}
}
