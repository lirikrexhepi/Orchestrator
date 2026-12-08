package bots

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"composer/internal/storage/sqlite"
)

type fakeRunner struct {
	mu             sync.Mutex
	calls          []RunRequest
	resumedThreads []string
	approvals      []string
	questions      [][]string
	handler        func(ctx context.Context, req RunRequest) RunResult
	nextResult     RunResult
	doneCh         chan struct{}
}

func (f *fakeRunner) ExecuteBotRun(ctx context.Context, req RunRequest) RunResult {
	f.mu.Lock()
	f.calls = append(f.calls, req)
	h := f.handler
	res := f.nextResult
	ch := f.doneCh
	f.mu.Unlock()
	if h != nil {
		res = h(ctx, req)
	}
	if ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
	return res
}

func (f *fakeRunner) ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error {
	f.mu.Lock()
	f.resumedThreads = append(f.resumedThreads, threadID)
	f.mu.Unlock()
	return nil
}

func (f *fakeRunner) RespondApproval(ctx context.Context, threadID, requestID, decision string) error {
	f.mu.Lock()
	f.approvals = append(f.approvals, requestID+":"+decision)
	f.mu.Unlock()
	return nil
}

func (f *fakeRunner) RespondQuestion(ctx context.Context, threadID, requestID string, answers []string) error {
	f.mu.Lock()
	f.questions = append(f.questions, answers)
	f.mu.Unlock()
	return nil
}

func TestCron_ParseAndNext(t *testing.T) {
	expr, err := ParseCron("0 8 * * 1-5")
	if err != nil {
		t.Fatalf("parse cron: %v", err)
	}
	// Friday Dec 11 2026 09:00 -> next weekday 08:00 is Monday Dec 14 2026 08:00
	from := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	next, ok := expr.NextAfter(from)
	if !ok {
		t.Fatal("expected next match")
	}
	if next.Weekday() != time.Monday || next.Hour() != 8 || next.Minute() != 0 {
		t.Fatalf("expected Monday 08:00, got %v", next)
	}
	if _, err := ParseCron("bad cron"); err == nil {
		t.Fatal("expected error for invalid cron")
	}
}

func TestQuotaParse_Formats(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 32, 0, 0, time.UTC)

	// Relative duration (Antigravity format from Falacy screenshot)
	ts, ok := ParseQuotaResetTime(now, "Individual quota reached. Resets in 4h18m1s.", time.Time{})
	if !ok {
		t.Fatal("expected quota error detected")
	}
	want := now.Add(4*time.Hour + 18*time.Minute + 16*time.Second)
	if !ts.Equal(want) {
		t.Fatalf("got %v, want %v", ts, want)
	}

	// 12-hour clock format
	ts2, ok := ParseQuotaResetTime(now, "Usage limit reached · Resets 4:50 AM", time.Time{})
	if !ok || ts2.Hour() != 4 || ts2.Minute() != 50 {
		t.Fatalf("unexpected 12h parse: ok=%v ts=%v", ok, ts2)
	}

	// Non-quota error
	if _, isQuota := ParseQuotaResetTime(now, "syntax error on line 42", time.Time{}); isQuota {
		t.Fatal("expected syntax error not to be classified as quota error")
	}
}

func TestSecretVault_SealRoundTrip(t *testing.T) {
	vault := NewSecretVault(filepath.Join(t.TempDir(), "secrets.json"))
	if err := vault.Set("FALACY_API_KEY", "fal_live_secret_test_value"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	names := vault.ListNames()
	if len(names) != 1 || names[0] != "FALACY_API_KEY" {
		t.Fatalf("unexpected names: %v", names)
	}
	val, ok := vault.Get("FALACY_API_KEY")
	if !ok || val != "fal_live_secret_test_value" {
		t.Fatalf("unexpected secret value: ok=%v val=%q", ok, val)
	}
	if err := vault.Delete("FALACY_API_KEY"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := vault.Get("FALACY_API_KEY"); ok {
		t.Fatal("expected secret deleted")
	}
}

func TestTriggers_ZeroTokenFalacyAndFileWatch(t *testing.T) {
	itemsJSON := `{"items":[{"id":"item-1","title":"Fix bug","archived":false,"updated_at":"2026-12-08T10:00:00Z"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fal_test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result": map[string]any{
				"content": []map[string]string{{"type": "text", "text": itemsJSON}},
			},
		})
	}))
	defer srv.Close()

	vault := NewSecretVault(filepath.Join(t.TempDir(), "vault.json"))
	_ = vault.Set("FALACY_API_KEY", "fal_test")

	cfgBytes, _ := json.Marshal(TriggerConfig{
		BoardName:       "orchestrator",
		FalacyURL:       srv.URL,
		IntervalMinutes: 15,
	})
	trig := BotTrigger{Kind: "falacy_board", ConfigJSON: string(cfgBytes), Enabled: true}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	// 1st poll: new items -> fires!
	res1, err := EvaluateTrigger(context.Background(), trig, Bot{}, now, false, 0.5, vault, srv.Client())
	if err != nil || !res1.Fired || res1.NewHash == "" {
		t.Fatalf("expected 1st falacy poll to fire: res=%+v err=%v", res1, err)
	}

	// 2nd poll with same items -> 0 tokens (does NOT fire!)
	checked := now
	trig.LastStateHash = res1.NewHash
	trig.LastCheckedAt = &checked
	res2, err := EvaluateTrigger(context.Background(), trig, Bot{}, now.Add(20*time.Minute), false, 0.5, vault, srv.Client())
	if err != nil || res2.Fired {
		t.Fatalf("expected unchanged board NOT to fire: res=%+v err=%v", res2, err)
	}

	// 3rd poll with new item added -> fires!
	itemsJSON = `{"items":[{"id":"item-1","title":"Fix bug","archived":false,"updated_at":"2026-12-08T10:00:00Z"},{"id":"item-2","title":"Add dark mode","archived":false,"updated_at":"2026-12-08T12:30:00Z"}]}`
	res3, err := EvaluateTrigger(context.Background(), trig, Bot{}, now.Add(40*time.Minute), false, 0.5, vault, srv.Client())
	if err != nil || !res3.Fired || !strings.Contains(res3.DeltaPrompt, "item-2") {
		t.Fatalf("expected changed board to fire with item-2: res=%+v err=%v", res3, err)
	}

	// File watch baseline -> no fire, then new file -> fires!
	watchDir := t.TempDir()
	fwCfg, _ := json.Marshal(TriggerConfig{WatchDir: watchDir, IntervalMinutes: 5})
	fwTrig := BotTrigger{Kind: "file_watch", ConfigJSON: string(fwCfg), Enabled: true}
	fw1, err := EvaluateTrigger(context.Background(), fwTrig, Bot{}, now, false, 0.5, nil, nil)
	if err != nil || fw1.Fired || fw1.NewHash == "" {
		t.Fatalf("expected baseline scan not to fire: %+v err=%v", fw1, err)
	}
	fwTrig.LastStateHash = fw1.NewHash
	fwTrig.LastCheckedAt = &checked
	_ = os.WriteFile(filepath.Join(watchDir, "clip01.mp4"), []byte("video"), 0o644)
	fw2, err := EvaluateTrigger(context.Background(), fwTrig, Bot{}, now.Add(10*time.Minute), false, 0.5, nil, nil)
	if err != nil || !fw2.Fired || !strings.Contains(fw2.DeltaPrompt, "clip01.mp4") {
		t.Fatalf("expected new file to trigger watch: %+v err=%v", fw2, err)
	}
}

func TestWorktree_CreateDiffAndMerge(t *testing.T) {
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
	_ = os.WriteFile(filepath.Join(repo, "hello.txt"), []byte("v1\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	botsRoot := t.TempDir()
	bot := Bot{ID: "bot-1", Name: "Falacy Fixer", Kind: KindRepo, Cwd: repo}
	wt, branch, err := CreateWorktree(context.Background(), repo, botsRoot, bot, "run-12345678")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}
	_ = os.WriteFile(filepath.Join(wt, "hello.txt"), []byte("v1\nfixed by bot\n"), 0o644)
	// Also verify committed changes inside the worktree are still detected relative to repo HEAD!
	commitCmd := exec.Command("git", "-C", wt, "commit", "-am", "bot commit inside worktree")
	if out, err := commitCmd.CombinedOutput(); err != nil {
		t.Fatalf("worktree commit: %s (%v)", string(out), err)
	}

	diff, err := InspectWorktreeDiff(context.Background(), repo, wt, branch)
	if err != nil {
		t.Fatalf("inspect diff: %v", err)
	}
	if !diff.HasChanges || len(diff.Files) != 1 || diff.TotalAdditions != 1 {
		t.Fatalf("unexpected diff after bot commit: %+v", diff)
	}

	if err := MergeWorktree(context.Background(), repo, wt, branch, "bot fix", false); err != nil {
		t.Fatalf("merge worktree: %v", err)
	}
	merged, _ := os.ReadFile(filepath.Join(repo, "hello.txt"))
	if !strings.Contains(string(merged), "fixed by bot") {
		t.Fatalf("expected merged content in main repo, got %q", string(merged))
	}
}

func TestEngine_QuotaReserveFallbackAndParkedInput(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	snap := QuotaSnapshot{Known: true, RemainingPct: 15, ResetsAt: now.Add(4 * time.Hour)}
	unblock := make(chan struct{})
	runner := &fakeRunner{}
	runner.handler = func(ctx context.Context, req RunRequest) RunResult {
		if req.OnParkInput != nil {
			req.OnParkInput(ParkedInput{
				ThreadID:  "bot-" + req.RunID,
				RequestID: "req-42",
				Kind:      "approval",
				Title:     "Approve merge?",
				Options:   []string{"Approve", "Skip"},
			})
			<-unblock
		}
		return RunResult{ThreadID: "bot-" + req.RunID, Summary: "Fixed 2 Falacy items"}
	}

	eng := NewEngine(EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Quota: func(driver, account string) QuotaSnapshot {
			if driver == "claude" {
				return QuotaSnapshot{Known: true, RemainingPct: 90}
			}
			return snap
		},
		Now: func() time.Time { return now },
	})

	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:           "Falacy Fixer",
		SystemPrompt:   "Fix open items on the falacy board.",
		Kind:           KindGeneral,
		Driver:         "antigravity",
		FallbackDriver: "claude",
		Enabled:        true,
		Schedule:       DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// Primary below reserve floor -> automatically fails over to claude!
	runner.doneCh = make(chan struct{})
	run, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "")
	if err != nil {
		t.Fatalf("trigger run: %v", err)
	}

	// Wait until parked input appears.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := eng.GetParkedInput(run.ID); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok := eng.GetParkedInput(run.ID); !ok {
		t.Fatal("expected parked input on active run")
	}

	// Stale handle must be rejected (OpenBot invariant).
	if err := eng.RespondParkedInput(ctx, run.ID, "wrong-id", "allow", nil); err == nil {
		t.Fatal("expected stale handle error")
	}
	// Matching handle succeeds and unblocks the run.
	if err := eng.RespondParkedInput(ctx, run.ID, "req-42", "allow", nil); err != nil {
		t.Fatalf("respond parked input: %v", err)
	}
	close(unblock)
	<-runner.doneCh
	time.Sleep(25 * time.Millisecond)

	if probs := eng.CheckInvariants(ctx); len(probs) > 0 {
		t.Fatalf("invariant violations: %v", probs)
	}
	if len(runner.calls) != 1 || runner.calls[0].Driver != "claude" {
		t.Fatalf("expected automatic failover to claude, got %+v", runner.calls)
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

func TestEngine_ConcurrentTriggerRaceGuard(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "race.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	block := make(chan struct{})
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			<-block
			return RunResult{Summary: "ok"}
		},
	}
	eng := NewEngine(EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:           "Race Guard",
		SystemPrompt:   "work",
		Enabled:        true,
		MaxRunsPerHour: 20,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	var wg sync.WaitGroup
	var succeeded int
	var mu sync.Mutex
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, ""); err == nil {
				mu.Lock()
				succeeded++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(block)
	time.Sleep(25 * time.Millisecond)

	if succeeded != 1 {
		t.Fatalf("expected exactly 1 concurrent trigger to win, got %d", succeeded)
	}
}
