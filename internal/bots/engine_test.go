package bots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func TestWorktree_InspectIgnoresNewerRepoCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, string(out), err)
		}
	}
	runGit(repo, "init")
	runGit(repo, "config", "user.email", "bot@test.local")
	runGit(repo, "config", "user.name", "Test Bot")
	_ = os.WriteFile(filepath.Join(repo, "hello.txt"), []byte("v1\n"), 0o644)
	runGit(repo, "add", ".")
	runGit(repo, "commit", "-m", "initial")

	botsRoot := t.TempDir()
	bot := Bot{ID: "bot-1", Name: "Falacy Fixer", Kind: KindRepo, Cwd: repo}
	wtClean, branchClean, err := CreateWorktree(context.Background(), repo, botsRoot, bot, "run-clean111")
	if err != nil {
		t.Fatalf("create clean worktree: %v", err)
	}
	wtEdited, branchEdited, err := CreateWorktree(context.Background(), repo, botsRoot, bot, "run-edit2222")
	if err != nil {
		t.Fatalf("create edited worktree: %v", err)
	}

	// Edit and commit inside wtEdited.
	_ = os.WriteFile(filepath.Join(wtEdited, "feature.txt"), []byte("bot feature\n"), 0o644)
	runGit(wtEdited, "add", "feature.txt")
	runGit(wtEdited, "commit", "-m", "add feature")

	// Advance the main repo ahead of both worktrees.
	_ = os.WriteFile(filepath.Join(repo, "main-only.txt"), []byte("newer commit on dev\n"), 0o644)
	runGit(repo, "add", "main-only.txt")
	runGit(repo, "commit", "-m", "advance dev")

	cleanDiff, err := InspectWorktreeDiff(context.Background(), repo, wtClean, branchClean)
	if err != nil {
		t.Fatalf("inspect clean worktree: %v", err)
	}
	if cleanDiff.HasChanges || len(cleanDiff.Files) != 0 {
		t.Fatalf("expected clean worktree behind dev to report no changes, got %+v", cleanDiff)
	}

	editedDiff, err := InspectWorktreeDiff(context.Background(), repo, wtEdited, branchEdited)
	if err != nil {
		t.Fatalf("inspect edited worktree: %v", err)
	}
	if !editedDiff.HasChanges || len(editedDiff.Files) != 1 || editedDiff.Files[0].Path != "feature.txt" {
		t.Fatalf("expected only feature.txt in worktree diff, got %+v", editedDiff)
	}
}

func TestEngine_RepoAutoMergeAndEmptyCleanup(t *testing.T) {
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
	_ = os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	runner := &fakeRunner{}
	runner.handler = func(ctx context.Context, req RunRequest) RunResult {
		switch req.Prompt {
		case "auto-edit":
			_ = os.WriteFile(filepath.Join(req.Cwd, "auto.txt"), []byte("auto merged\n"), 0o644)
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "Added auto.txt"}
		case "review-edit":
			_ = os.WriteFile(filepath.Join(req.Cwd, "review.txt"), []byte("needs review\n"), 0o644)
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "Added review.txt"}
		default:
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "No edits"}
		}
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})

	waitRun := func(runID string) BotRun {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			r, ok, _ := eng.store.GetRun(context.Background(), runID)
			if ok && (r.Status == StatusCompleted || r.Status == StatusFailed) {
				return r
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for run %s", runID)
		return BotRun{}
	}

	autoBot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:         "Auto Bot",
		SystemPrompt: "Edit repo files.",
		Kind:         KindRepo,
		Cwd:          repo,
		Driver:       "claude",
		ApprovalMode: ApprovalAuto,
		Enabled:      true,
		Schedule:     DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("create auto bot: %v", err)
	}
	rAuto, err := eng.TriggerRun(context.Background(), autoBot.ID, OriginPerson, "auto-edit")
	if err != nil {
		t.Fatalf("trigger auto run: %v", err)
	}
	doneAuto := waitRun(rAuto.ID)
	if doneAuto.Status != StatusCompleted || doneAuto.Outcome != "merged" || doneAuto.WorktreePath != "" {
		t.Fatalf("expected auto-merged run with cleared worktree, got %+v", doneAuto)
	}
	if content, err := os.ReadFile(filepath.Join(repo, "auto.txt")); err != nil || !strings.Contains(string(content), "auto merged") {
		t.Fatalf("expected auto.txt merged into main repo, err=%v content=%q", err, string(content))
	}

	reviewBot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:         "Review Bot",
		SystemPrompt: "Review repo files.",
		Kind:         KindRepo,
		Cwd:          repo,
		Driver:       "claude",
		ApprovalMode: ApprovalReview,
		Enabled:      true,
		Schedule:     DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("create review bot: %v", err)
	}
	rEmpty, err := eng.TriggerRun(context.Background(), reviewBot.ID, OriginPerson, "no-op")
	if err != nil {
		t.Fatalf("trigger empty run: %v", err)
	}
	doneEmpty := waitRun(rEmpty.ID)
	if doneEmpty.Status != StatusCompleted || doneEmpty.WorktreePath != "" {
		t.Fatalf("expected empty worktree to be cleaned up, got %+v", doneEmpty)
	}

	rReview, err := eng.TriggerRun(context.Background(), reviewBot.ID, OriginPerson, "review-edit")
	if err != nil {
		t.Fatalf("trigger review run: %v", err)
	}
	doneReview := waitRun(rReview.ID)
	if doneReview.Status != StatusCompleted || doneReview.WorktreePath == "" || doneReview.Outcome != "done" {
		t.Fatalf("expected review run to keep worktree for manual merge, got %+v", doneReview)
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

	eng := newTestEngine(t, EngineOptions{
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
	eng := newTestEngine(t, EngineOptions{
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
	eng := newTestEngine(t, EngineOptions{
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

func TestStore_EmptyListsNeverNil(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
	})
	ov, err := eng.Overview(context.Background())
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	raw, err := json.Marshal(ov)
	if err != nil {
		t.Fatalf("marshal overview: %v", err)
	}
	if strings.Contains(string(raw), `"bots":null`) || strings.Contains(string(raw), `"digest":null`) || strings.Contains(string(raw), `"quotaQueue":null`) {
		t.Fatalf("overview JSON must never contain null arrays, got: %s", string(raw))
	}
}

func TestEngine_PersistentSessionAndReset(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "sess.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	callNum := 0
	var seenResume []string
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			callNum++
			seenResume = append(seenResume, req.ResumeSessionID)
			return RunResult{
				ThreadID:  "bot-" + req.RunID,
				SessionID: "prov-sess-42",
				Summary:   "done",
			}
		},
	}
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:         "Persistent Bot",
		Kind:         KindWorkspace,
		Driver:       "claude",
		SystemPrompt: "Be helpful",
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	if _, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "first"); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	time.Sleep(40 * time.Millisecond)

	if _, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "second"); err != nil {
		t.Fatalf("run 2: %v", err)
	}
	time.Sleep(40 * time.Millisecond)

	if len(seenResume) != 2 || seenResume[0] != "" || seenResume[1] != "prov-sess-42" {
		t.Fatalf("expected resume sequence ['', 'prov-sess-42'], got %v", seenResume)
	}

	if err := eng.ResetBotSession(ctx, bot.ID); err != nil {
		t.Fatalf("reset session: %v", err)
	}
	if _, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "third"); err != nil {
		t.Fatalf("run 3: %v", err)
	}
	time.Sleep(40 * time.Millisecond)

	if len(seenResume) != 3 || seenResume[2] != "" {
		t.Fatalf("expected empty resume after reset, got %v", seenResume)
	}
}

func TestEngine_FIFOQueueDrain(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "fifo.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondDone := make(chan struct{})
	var mu sync.Mutex
	var prompts []string

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			mu.Lock()
			prompts = append(prompts, req.Prompt)
			n := len(prompts)
			mu.Unlock()
			if n == 1 {
				close(firstStarted)
				<-releaseFirst
			} else if n == 2 {
				close(secondDone)
			}
			return RunResult{Summary: "ok " + req.Prompt}
		},
	}
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:           "Queue Bot",
		Kind:           KindGeneral,
		SystemPrompt:   "work",
		Enabled:        true,
		MaxRunsPerHour: 10,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	if _, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "task-1"); err != nil {
		t.Fatalf("trigger 1: %v", err)
	}
	<-firstStarted

	r2, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "task-2")
	if err != nil {
		t.Fatalf("trigger 2 should enqueue FIFO, got error: %v", err)
	}
	if r2.Status != StatusQueued {
		t.Fatalf("expected task-2 status queued, got %s", r2.Status)
	}

	close(releaseFirst)
	select {
	case <-secondDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for FIFO queued run to drain")
	}
	deadline := time.Now().Add(time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(prompts) != 2 || prompts[0] != "task-1" || prompts[1] != "task-2" {
		t.Fatalf("expected FIFO prompts [task-1, task-2], got %v", prompts)
	}
}

func TestEngine_RepoWorktreeHardFailure(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "wtfail.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	runnerCalled := false
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			runnerCalled = true
			return RunResult{Summary: "should not run"}
		},
	}
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:         "Repo Bot",
		Kind:         KindRepo,
		Cwd:          t.TempDir(), // not a git repo!
		SystemPrompt: "fix tests",
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// Autonomous/background runs MUST hard-fail rather than running without a worktree.
	run, err := eng.TriggerRun(ctx, bot.ID, OriginSchedule, "check")
	if err != nil {
		t.Fatalf("trigger: %v", err)
	}
	time.Sleep(150 * time.Millisecond)

	if runnerCalled {
		t.Fatal("autonomous repo bot must NOT execute when worktree creation fails")
	}
	got, ok, _ := eng.GetRun(ctx, run.ID)
	if !ok || got.Status != StatusFailed || !strings.Contains(got.ErrorText, "worktree") {
		t.Fatalf("expected failed run with worktree error, got status=%s err=%q", got.Status, got.ErrorText)
	}
}

func TestEngine_RepoWorktreeHumanChatFallsBackSafelyAndPreservesConfigEdits(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "wtchat.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	nonGitDir := t.TempDir()
	botsRoot := filepath.Join(t.TempDir(), "bots")

	var eng *Engine
	var seenReq RunRequest
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			seenReq = req
			// Simulate the bot updating its own kind via bot_update_config during the chat turn.
			latest, ok, _ := eng.GetBot(ctx, req.Bot.ID)
			if ok {
				latest.Kind = KindGeneral
				_, _ = eng.CreateOrUpdateBot(ctx, latest)
			}
			return RunResult{Summary: "Switched to general mode"}
		},
	}
	eng = newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: botsRoot,
		Runner:   runner,
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:             "Relay Bot",
		Kind:             KindRepo,
		Cwd:              nonGitDir,
		SystemPrompt:     "help with relay",
		ConsecutiveFails: 2, // Ensure end-of-run reset does not clobber KindGeneral update!
		Enabled:          true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	run, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "edit the folder directly without git for now")
	if err != nil {
		t.Fatalf("trigger: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}

	gotRun, ok, _ := eng.GetRun(ctx, run.ID)
	if !ok || gotRun.Status != StatusCompleted {
		t.Fatalf("expected human chat turn to complete with notice, got status=%s err=%q", gotRun.Status, gotRun.ErrorText)
	}
	if seenReq.Cwd == nonGitDir || !strings.Contains(seenReq.Cwd, "workspace") {
		t.Fatalf("expected safe isolated workspace cwd, got %q (nonGitDir=%q)", seenReq.Cwd, nonGitDir)
	}
	if !strings.Contains(seenReq.RuntimeNotice, "bot_update_config") || !strings.Contains(seenReq.RuntimeNotice, nonGitDir) {
		t.Fatalf("expected RuntimeNotice explaining worktree failure and bot_update_config, got %q", seenReq.RuntimeNotice)
	}

	updatedBot, ok, _ := eng.GetBot(ctx, bot.ID)
	if !ok {
		t.Fatal("bot not found")
	}
	if updatedBot.Kind != KindGeneral {
		t.Fatalf("expected bot Kind=general to be preserved after end-of-run ConsecutiveFails reset, got %q", updatedBot.Kind)
	}
	if updatedBot.ConsecutiveFails != 0 {
		t.Fatalf("expected ConsecutiveFails=0 after completed run, got %d", updatedBot.ConsecutiveFails)
	}
}

func TestEngine_ParkedApprovalPausesDeadline(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "park.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	parkedCh := make(chan struct{})
	unblockCh := make(chan struct{})
	doneCh := make(chan struct{})

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			req.OnParkInput(ParkedInput{RequestID: "req-1", Kind: "approval", Title: "Approve deploy"})
			close(parkedCh)
			select {
			case <-unblockCh:
				req.OnClearInput("req-1")
				return RunResult{Summary: "deployed"}
			case <-ctx.Done():
				return RunResult{Err: ctx.Err()}
			}
		},
		doneCh: doneCh,
	}
	eng := newTestEngine(t, EngineOptions{
		Store:          NewStore(db.Raw()),
		BotsRoot:       filepath.Join(t.TempDir(), "bots"),
		Runner:         runner,
		MaxRunDuration: 350 * time.Millisecond,
	})
	ctx := context.Background()
	bot, _ := eng.CreateOrUpdateBot(ctx, Bot{Name: "Park Bot", Kind: KindGeneral, SystemPrompt: "work", Enabled: true})
	run, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "deploy")
	if err != nil {
		t.Fatalf("trigger: %v", err)
	}

	<-parkedCh
	// Wait longer than MaxRunDuration while parked — must NOT be killed!
	time.Sleep(600 * time.Millisecond)
	close(unblockCh)
	<-doneCh
	time.Sleep(40 * time.Millisecond)

	got, _, _ := eng.GetRun(ctx, run.ID)
	if got.Status != StatusCompleted {
		t.Fatalf("expected completed run after unparking, got status=%s err=%q", got.Status, got.ErrorText)
	}
}

func TestEngine_TranscriptSecretRedaction(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "redact.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	vault := NewSecretVault(filepath.Join(t.TempDir(), "secrets.json"))
	if err := vault.Set("API_TOKEN", "sk-super-secret-9999"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	doneCh := make(chan struct{})
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			req.OnEvent(RunEvent{Kind: "message", Text: "Using token sk-super-secret-9999 now"})
			return RunResult{Summary: "leaked sk-super-secret-9999"}
		},
		doneCh: doneCh,
	}
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Vault:    vault,
		Runner:   runner,
	})
	ctx := context.Background()
	bot, _ := eng.CreateOrUpdateBot(ctx, Bot{Name: "Secret Bot", Kind: KindGeneral, SystemPrompt: "work", Enabled: true})
	run, _ := eng.TriggerRun(ctx, bot.ID, OriginPerson, "check")
	<-doneCh
	time.Sleep(40 * time.Millisecond)

	got, _, _ := eng.GetRun(ctx, run.ID)
	if strings.Contains(got.Summary, "sk-super-secret-9999") {
		t.Fatalf("expected secret to be redacted from summary, got %q", got.Summary)
	}
	evs := eng.GetRunTranscript(ctx, run.ID)
	for _, ev := range evs {
		if strings.Contains(ev.Text, "sk-super-secret-9999") {
			t.Fatalf("expected secret to be redacted from transcript, got %q", ev.Text)
		}
	}
}

func TestEngine_AutoCompactionRotatesSession(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "compact.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var mu sync.Mutex
	var calls []string
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			mu.Lock()
			calls = append(calls, req.Prompt)
			mu.Unlock()
			if strings.Contains(req.Prompt, "Context compaction pass") {
				return RunResult{Summary: "- Active goal: watch PRs\n- Key file: store.go"}
			}
			return RunResult{
				ThreadID:   "bot-" + req.RunID,
				SessionID:  "sess-big-1",
				Summary:    "worked hard",
				TokensUsed: 5000,
			}
		},
	}
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:                "Long Lived Bot",
		Kind:                KindWorkspace,
		Driver:              "claude",
		SystemPrompt:        "work",
		CompactionThreshold: 4000,
		Enabled:             true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	if _, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "do task"); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}

	updated, ok, _ := eng.GetBot(ctx, bot.ID)
	if !ok {
		t.Fatal("bot not found")
	}
	if updated.SessionID != "" || updated.SessionTokens != 0 {
		t.Fatalf("expected session to rotate after compaction, got sessionId=%q tokens=%d", updated.SessionID, updated.SessionTokens)
	}
	if !strings.Contains(updated.CompactionSummary, "Active goal: watch PRs") {
		t.Fatalf("expected compaction summary to be persisted, got %q", updated.CompactionSummary)
	}
}

func TestEngine_SecretInjectionAndBrowserGate(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "sec.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	vault := NewSecretVault(filepath.Join(t.TempDir(), "secrets.json"))
	_ = vault.Set("ALLOWED_KEY", "val-allowed-1234")
	_ = vault.Set("FORBIDDEN_KEY", "val-forbidden-9999")

	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Vault:    vault,
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:           "Browser Secret Bot",
		Kind:           KindWorkspace,
		AllowBrowser:   true,
		AllowedSecrets: []string{"ALLOWED_KEY"},
		Enabled:        true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	noBrowserBot, _ := eng.CreateOrUpdateBot(ctx, Bot{
		Name:         "No Browser Bot",
		Kind:         KindGeneral,
		AllowBrowser: false,
		Enabled:      true,
	})

	eng.registerThreadBot("bot-t1", bot.ID)
	eng.registerThreadBot("bot-t2", noBrowserBot.ID)

	if ok, _ := eng.AllowBrowserForThread("bot-t1"); !ok {
		t.Fatal("expected bot-t1 to be allowed browser access")
	}
	if ok, _ := eng.AllowBrowserForThread("bot-t2"); ok {
		t.Fatal("expected bot-t2 to be denied browser access")
	}

	resolved, err := eng.ResolveBrowserTextForThread("bot-t1", "Bearer {{SECRET:ALLOWED_KEY}}")
	if err != nil || resolved != "Bearer val-allowed-1234" {
		t.Fatalf("expected allowed secret placeholder to resolve, got %q err=%v", resolved, err)
	}
	if _, err := eng.ResolveBrowserTextForThread("bot-t1", "{{SECRET:FORBIDDEN_KEY}}"); err == nil {
		t.Fatal("expected unauthorized secret placeholder to fail")
	}

	// Test ExecWithBotSecrets injects ALLOWED_KEY and scrubs its value from stdout.
	secretCmd := "echo $ALLOWED_KEY $FORBIDDEN_KEY"
	if runtime.GOOS == "windows" {
		secretCmd = "echo $env:ALLOWED_KEY $env:FORBIDDEN_KEY"
	}
	out, exitCode, err := eng.ExecWithBotSecrets(ctx, bot.ID, secretCmd, "")
	if err != nil || exitCode != 0 {
		t.Fatalf("exec with secrets failed: exit=%d err=%v out=%q", exitCode, err, out)
	}
	if strings.Contains(out, "val-allowed-1234") || strings.Contains(out, "val-forbidden-9999") {
		t.Fatalf("secret leaked in stdout: %q", out)
	}
	if !strings.Contains(out, "[REDACTED:ALLOWED_KEY]") {
		t.Fatalf("expected injected ALLOWED_KEY to be present and redacted, got %q", out)
	}
}

func TestEngine_MultiBotRoomAndHandoff(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "rooms.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			if req.Bot.Name == "Nova" {
				return RunResult{Summary: "Research complete. @Rivet please implement the fix."}
			}
			return RunResult{Summary: "Fix implemented and verified."}
		},
	}
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	ctx := context.Background()
	nova, _ := eng.CreateOrUpdateBot(ctx, Bot{Name: "Nova", Kind: KindGeneral, Enabled: true})
	rivet, _ := eng.CreateOrUpdateBot(ctx, Bot{Name: "Rivet", Kind: KindGeneral, Enabled: true})

	room, err := eng.CreateOrUpdateRoom(ctx, BotRoom{
		Name:         "Core Team",
		MemberBotIDs: []string{nova.ID, rivet.ID},
	})
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	if _, err := eng.PostRoomMessage(ctx, room.ID, "@Nova look into the bug"); err != nil {
		t.Fatalf("post room msg: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var msgs []BotRoomMessage
	for time.Now().Before(deadline) {
		msgs, _ = eng.ListRoomMessages(ctx, room.ID, 20)
		if len(msgs) >= 3 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(msgs) != 3 {
		t.Fatalf("expected 3 room messages (person + Nova + handoff to Rivet), got %d: %+v", len(msgs), msgs)
	}
	if msgs[1].SenderName != "Nova" || msgs[2].SenderName != "Rivet" {
		t.Fatalf("expected Nova -> Rivet handoff order, got %s -> %s", msgs[1].SenderName, msgs[2].SenderName)
	}

	// Room turns must stay isolated from 1-on-1 bot runs and never overwrite bot sessions.
	novaDirectRuns, err := eng.ListRuns(ctx, nova.ID, 20)
	if err != nil {
		t.Fatalf("list nova runs: %v", err)
	}
	if len(novaDirectRuns) != 0 {
		t.Fatalf("expected 0 direct runs for Nova after room chat, got %d: %+v", len(novaDirectRuns), novaDirectRuns)
	}
	roomRuns, err := eng.ListRoomRuns(ctx, room.ID, 20)
	if err != nil {
		t.Fatalf("list room runs: %v", err)
	}
	if len(roomRuns) != 2 {
		t.Fatalf("expected 2 room runs recorded, got %d", len(roomRuns))
	}
	for _, r := range roomRuns {
		if r.RoomID != room.ID {
			t.Fatalf("expected room run RoomID=%q, got %q", room.ID, r.RoomID)
		}
	}
	for _, call := range runner.calls {
		if call.ResumeSessionID != "" {
			t.Fatalf("expected room turn to not resume 1-on-1 session, got %q", call.ResumeSessionID)
		}
	}
}

func TestEngine_SameProviderAccountFallbackAndReviewGuard(t *testing.T) {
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
	_ = os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "init")

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "fallback.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			if req.Account == "acc-primary" {
				return RunResult{
					QuotaHit:      true,
					QuotaResetsAt: time.Now().Add(40 * time.Minute),
					Summary:       "Paused at limit",
				}
			}
			_ = os.WriteFile(filepath.Join(req.Cwd, "fallback_change.txt"), []byte("from fallback\n"), 0o644)
			return RunResult{Summary: "Applied fix on fallback account"}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	ctx := context.Background()

	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:                 "AG Bot",
		Kind:                 KindRepo,
		Cwd:                  repo,
		Driver:               "antigravity",
		AccountIDs:           []string{"acc-primary"},
		FallbackDriver:       "antigravity",
		FallbackAccount:      "acc-backup",
		FallbackInstructions: "The fallback shouldnt merge its changes without you reviewing them when the quota comes back",
		ApprovalMode:         ApprovalAuto,
		Enabled:              true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	loaded, found, err := eng.GetBot(ctx, bot.ID)
	if err != nil || !found {
		t.Fatalf("get bot: %v (found=%v)", err, found)
	}
	if loaded.FallbackDriver != "antigravity" || loaded.FallbackAccount != "acc-backup" || loaded.FallbackInstructions == "" {
		t.Fatalf("unexpected persisted fallback fields: %+v", loaded)
	}

	runner.doneCh = make(chan struct{})
	run, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "Fix issue")
	if err != nil {
		t.Fatalf("trigger run: %v", err)
	}
	<-runner.doneCh
	// Wait for second call and store save
	deadline := time.Now().Add(2 * time.Second)
	var finalRun BotRun
	for time.Now().Before(deadline) {
		r, ok, _ := eng.GetRun(ctx, run.ID)
		if ok && r.Status == StatusCompleted {
			finalRun = r
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if finalRun.Status != StatusCompleted {
		t.Fatalf("expected completed run after fallback, got %+v", finalRun)
	}
	if !finalRun.UsedFallback {
		t.Fatalf("expected UsedFallback=true, got false")
	}
	if finalRun.WorktreePath == "" {
		t.Fatalf("expected fallback worktree left unmerged for review, but WorktreePath is empty (outcome=%q)", finalRun.Outcome)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("expected 2 runner attempts (primary + fallback), got %d", len(runner.calls))
	}
	if runner.calls[1].Driver != "antigravity" || runner.calls[1].Account != "acc-backup" || !runner.calls[1].IsFallback {
		t.Fatalf("expected fallback call on antigravity/acc-backup with IsFallback=true, got %+v", runner.calls[1])
	}
	if runner.calls[1].FallbackInstructions != bot.FallbackInstructions {
		t.Fatalf("expected FallbackInstructions propagated, got %q", runner.calls[1].FallbackInstructions)
	}
}

func TestEngine_InterruptedCrashRunsRerunOnStart(t *testing.T) {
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
	_ = os.WriteFile(filepath.Join(repo, "app.txt"), []byte("v1\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "crash-rerun.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	botsRoot := filepath.Join(t.TempDir(), "bots")
	store := NewStore(db.Raw())
	ctx := context.Background()

	seedEng := newTestEngine(t, EngineOptions{Store: store, BotsRoot: botsRoot})
	bot, err := seedEng.CreateOrUpdateBot(ctx, Bot{
		Name:         "Crash Recovery Bot",
		Kind:         KindRepo,
		Cwd:          repo,
		Driver:       "claude",
		ApprovalMode: ApprovalAuto,
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	peerBot, err := seedEng.CreateOrUpdateBot(ctx, Bot{
		Name:    "Peer Bot",
		Kind:    KindGeneral,
		Driver:  "claude",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("create peer bot: %v", err)
	}

	wt, branch, err := CreateWorktree(ctx, repo, botsRoot, bot, "run-crashed-1")
	if err != nil {
		t.Fatalf("create worktree: %v", err)
	}
	_ = os.WriteFile(filepath.Join(wt, "partial.txt"), []byte("wip\n"), 0o644)

	startedAt := time.Now().Add(-2 * time.Minute)
	if err := store.SaveRun(ctx, BotRun{
		ID:             "run-crashed-1",
		BotID:          bot.ID,
		Mode:           ModeDirect,
		Origin:         OriginPerson,
		Status:         StatusRunning,
		WorktreePath:   wt,
		BranchName:     branch,
		PromptSnapshot: "Finish the feature",
		CreatedAt:      startedAt,
		StartedAt:      &startedAt,
	}); err != nil {
		t.Fatalf("seed crashed run: %v", err)
	}
	if err := store.SaveRun(ctx, BotRun{
		ID:             "run-worker-1",
		BotID:          bot.ID,
		ParentRunID:    "run-crashed-1",
		Mode:           ModeWorker,
		TaskTitle:      "Subtask",
		Origin:         OriginAgentMCP,
		Status:         StatusRunning,
		PromptSnapshot: "worker",
		CreatedAt:      startedAt,
		StartedAt:      &startedAt,
	}); err != nil {
		t.Fatalf("seed crashed worker: %v", err)
	}
	if err := store.SaveRun(ctx, BotRun{
		ID:             "run-child-1",
		BotID:          peerBot.ID,
		ParentRunID:    "run-crashed-1",
		Mode:           ModeDirect,
		Origin:         OriginAgentMCP,
		Status:         StatusRunning,
		PromptSnapshot: "delegated",
		CreatedAt:      startedAt,
		StartedAt:      &startedAt,
	}); err != nil {
		t.Fatalf("seed crashed child: %v", err)
	}
	if err := store.SaveDelegation(ctx, BotDelegation{
		ID:          "del-1",
		ParentRunID: "run-crashed-1",
		FromBotID:   bot.ID,
		ToBotID:     peerBot.ID,
		ChildRunID:  "run-child-1",
		Brief:       "help",
		Depth:       1,
		State:       DelegationRunning,
		CreatedAt:   startedAt,
	}); err != nil {
		t.Fatalf("seed delegation: %v", err)
	}

	var gotReq RunRequest
	doneCh := make(chan struct{})
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			gotReq = req
			_ = os.WriteFile(filepath.Join(req.Cwd, "done.txt"), []byte("reran\n"), 0o644)
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "Completed after restart"}
		},
		doneCh: doneCh,
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: botsRoot,
		Runner:   runner,
	})
	eng.Start(time.Minute)
	defer eng.Stop()

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for interrupted run to rerun on Start")
	}

	deadline := time.Now().Add(2 * time.Second)
	var finalRun BotRun
	for time.Now().Before(deadline) {
		r, ok, _ := eng.GetRun(ctx, "run-crashed-1")
		if ok && r.Status == StatusCompleted {
			finalRun = r
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalRun.Status != StatusCompleted || finalRun.Outcome != "merged" {
		t.Fatalf("expected interrupted run to rerun, complete, and auto-merge; got %+v", finalRun)
	}
	if gotReq.Cwd != wt || gotReq.Prompt != "Finish the feature" {
		t.Fatalf("expected rerun in preserved worktree %q with original prompt, got cwd=%q prompt=%q", wt, gotReq.Cwd, gotReq.Prompt)
	}
	if !strings.Contains(gotReq.RuntimeNotice, "interrupted by an app restart") {
		t.Fatalf("expected restart RuntimeNotice, got %q", gotReq.RuntimeNotice)
	}
	if _, err := os.Stat(filepath.Join(repo, "done.txt")); err != nil {
		t.Fatalf("expected done.txt merged into repo: %v", err)
	}

	workerRun, _, _ := eng.GetRun(ctx, "run-worker-1")
	if workerRun.Status != StatusFailed || workerRun.Outcome != "interrupted" {
		t.Fatalf("expected orphaned worker run settled as failed/interrupted, got %+v", workerRun)
	}
	del, ok, _ := store.GetDelegationByChildRun(ctx, "run-child-1")
	if !ok || del.State != DelegationFailed {
		t.Fatalf("expected orphaned delegation settled as failed, got %+v (ok=%v)", del, ok)
	}
	if probs := eng.CheckInvariants(ctx); len(probs) > 0 {
		t.Fatalf("invariant violations: %v", probs)
	}
}

func TestEngine_GracefulStopRequeuesAndRerunsOnRestart(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "graceful-rerun.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	botsRoot := filepath.Join(t.TempDir(), "bots")
	store := NewStore(db.Raw())
	ctx := context.Background()

	startedFirst := make(chan struct{})
	runner1 := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			close(startedFirst)
			<-ctx.Done()
			return RunResult{
				ThreadID:  "bot-" + req.RunID,
				SessionID: "sess-graceful-1",
				Err:       ctx.Err(),
			}
		},
	}

	eng1 := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: botsRoot,
		Runner:   runner1,
	})
	eng1.Start(time.Minute)

	bot, err := eng1.CreateOrUpdateBot(ctx, Bot{
		Name:           "Graceful Restart Bot",
		Kind:           KindWorkspace,
		Driver:         "claude",
		Enabled:        true,
		MaxRunsPerHour: 10,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	run1, err := eng1.TriggerRun(ctx, bot.ID, OriginPerson, "First task")
	if err != nil {
		t.Fatalf("trigger run1: %v", err)
	}
	<-startedFirst
	// Enqueue a second run behind run1; Stop() must not drain run2 while shutting down.
	run2, err := eng1.TriggerRun(ctx, bot.ID, OriginPerson, "Second task")
	if err != nil {
		t.Fatalf("trigger run2: %v", err)
	}

	eng1.Stop()

	saved1, ok, _ := store.GetRun(ctx, run1.ID)
	if !ok || saved1.Status != StatusQueued || saved1.Outcome != "interrupted" {
		t.Fatalf("expected run1 saved as queued/interrupted on Stop(), got %+v (ok=%v)", saved1, ok)
	}
	if saved1.SessionID != "sess-graceful-1" {
		t.Fatalf("expected SessionID preserved across graceful Stop(), got %q", saved1.SessionID)
	}
	saved2, _, _ := store.GetRun(ctx, run2.ID)
	if saved2.Status != StatusQueued {
		t.Fatalf("expected run2 to stay queued during Stop(), got %+v", saved2)
	}

	// Simulate app coming back up with a new Engine on the same store.
	var mu sync.Mutex
	var resumed []RunRequest
	bothDone := make(chan struct{})
	runner2 := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			mu.Lock()
			resumed = append(resumed, req)
			n := len(resumed)
			mu.Unlock()
			if n == 2 {
				close(bothDone)
			}
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "Done: " + req.Prompt}
		},
	}

	eng2 := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: botsRoot,
		Runner:   runner2,
	})
	eng2.Start(time.Minute)
	defer eng2.Stop()

	select {
	case <-bothDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for interrupted run1 and queued run2 to rerun after restart")
	}

	deadline := time.Now().Add(2 * time.Second)
	for eng2.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(resumed) != 2 {
		t.Fatalf("expected 2 runs executed after restart, got %d", len(resumed))
	}
	if resumed[0].Prompt != "First task" || resumed[0].ResumeSessionID != "sess-graceful-1" {
		t.Fatalf("expected First task to rerun first with ResumeSessionID=sess-graceful-1, got %+v", resumed[0])
	}
	if resumed[1].Prompt != "Second task" {
		t.Fatalf("expected Second task to drain after First task, got %+v", resumed[1])
	}
}

func TestEngine_MaxRunsPerDayAndHashPreserved(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	runner := &fakeRunner{}
	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Vault:    NewSecretVault(filepath.Join(t.TempDir(), "vault.json")),
		Runner:   runner,
	})

	curTime := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	eng.now = func() time.Time { return curTime }

	doneCh := make(chan struct{}, 10)
	runner.handler = func(ctx context.Context, req RunRequest) RunResult {
		doneCh <- struct{}{}
		return RunResult{ThreadID: "th-" + req.RunID, Summary: "ok"}
	}

	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:           "Daily Capped",
		Kind:           KindGeneral,
		MaxRunsPerHour: 10,
		MaxRunsPerDay:  2,
		Enabled:        true,
		Schedule:       SchedulePolicy{SmartIdle: false},
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	// Two automatic runs succeed.
	for i := 0; i < 2; i++ {
		if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginTrigger, "auto"); err != nil {
			t.Fatalf("auto run %d failed: %v", i+1, err)
		}
		<-doneCh
		for eng.HasActiveRuns() {
			time.Sleep(5 * time.Millisecond)
		}
	}

	// 3rd automatic run same day hits daily cap.
	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginTrigger, "auto"); err == nil || !strings.Contains(err.Error(), "daily run cap reached") {
		t.Fatalf("expected daily run cap error, got %v", err)
	}

	// Person-initiated run is NOT blocked by MaxRunsPerDay.
	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "hello"); err != nil {
		t.Fatalf("expected OriginPerson to bypass MaxRunsPerDay, got %v", err)
	}
	<-doneCh
	for eng.HasActiveRuns() {
		time.Sleep(5 * time.Millisecond)
	}

	// Tick with a ready falacy_board trigger while capped: must NOT overwrite LastStateHash.
	itemsJSON := `{"items":[{"id":"b1","title":"Bug 1","archived":false}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result": map[string]any{
				"content": []map[string]string{{"type": "text", "text": itemsJSON}},
			},
		})
	}))
	defer srv.Close()
	_ = eng.vault.Set("FALACY_API_KEY", "fal_test")
	eng.httpClient = srv.Client()

	cfgBytes, _ := json.Marshal(TriggerConfig{
		BoardName:       "orchestrator",
		FalacyURL:       srv.URL,
		IntervalMinutes: 1,
	})
	trig, err := eng.SaveTrigger(context.Background(), BotTrigger{
		BotID:      bot.ID,
		Kind:       "falacy_board",
		Label:      "Watch",
		ConfigJSON: string(cfgBytes),
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("SaveTrigger: %v", err)
	}

	eng.Tick(context.Background(), false)
	trigs, _ := store.ListTriggers(context.Background(), bot.ID)
	if len(trigs) != 1 || trigs[0].ID != trig.ID || trigs[0].LastStateHash != "" {
		t.Fatalf("expected LastStateHash to remain empty when TriggerRun hits daily cap, got %+v", trigs)
	}

	// Next day: daily cap resets -> Tick fires and records LastStateHash!
	curTime = curTime.Add(24 * time.Hour)
	eng.Tick(context.Background(), false)
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for trigger run on next day")
	}
	trigsAfter, _ := store.ListTriggers(context.Background(), bot.ID)
	if trigsAfter[0].LastStateHash == "" {
		t.Fatal("expected LastStateHash to be saved once TriggerRun succeeded")
	}
}

func TestEngine_SendChatMessageQuickReplyAndFollowup(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	primaryStarted := make(chan struct{})
	releasePrimary := make(chan struct{})
	followupDone := make(chan RunRequest, 1)

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			switch req.Mode {
			case "", ModeDirect:
				if strings.Contains(req.Prompt, "primary task") {
					close(primaryStarted)
					<-releasePrimary
					return RunResult{ThreadID: "t1", Summary: "primary done", TokensUsed: 150}
				}
				followupDone <- req
				return RunResult{ThreadID: "t2", Summary: "followup done", TokensUsed: 30}
			case ModeQuickReply:
				return RunResult{
					ThreadID: "tq",
					Summary:  "Sure, I will handle that right after this task. [QUEUE_FOLLOWUP]",
				}
			default:
				return RunResult{}
			}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:     "Quick Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "primary task"); err != nil {
		t.Fatalf("TriggerRun: %v", err)
	}
	<-primaryStarted

	// Overview should show live active status immediately without querying stale queued rows.
	ov, err := eng.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if len(ov.Digest) != 1 || ov.Digest[0].Status != string(StatusRunning) {
		t.Fatalf("expected Digest status running while active, got %+v", ov.Digest)
	}

	// Interactive message while primary is active runs concurrent ModeQuickReply and queues stripped follow-up.
	qr, err := eng.SendChatMessage(context.Background(), bot.ID, "also check css", nil)
	if err != nil {
		t.Fatalf("SendChatMessage: %v", err)
	}
	if qr.Mode != ModeQuickReply {
		t.Fatalf("expected ModeQuickReply, got %q", qr.Mode)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got, ok, _ := store.GetRun(context.Background(), qr.ID)
		if ok && got.Status == StatusCompleted {
			if strings.Contains(got.Summary, "[QUEUE_FOLLOWUP]") {
				t.Fatalf("expected [QUEUE_FOLLOWUP] marker stripped from summary, got %q", got.Summary)
			}
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	close(releasePrimary)
	select {
	case fReq := <-followupDone:
		if fReq.Prompt != "also check css" {
			t.Fatalf("expected follow-up prompt 'also check css', got %q", fReq.Prompt)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for auto-queued follow-up run")
	}

	// Verify UsageStats aggregates runs and tokens across completed runs.
	deadline = time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	stats, err := eng.UsageStats(context.Background())
	if err != nil {
		t.Fatalf("UsageStats: %v", err)
	}
	if stats.TotalTokensToday < 180 || len(stats.Bots) == 0 || stats.Bots[0].RunsToday < 2 {
		t.Fatalf("expected UsageStats to aggregate today's runs & tokens, got %+v", stats)
	}
}

func TestEngine_SelectOrderedAccountForDriver(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	exhaustWork := false
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Quota: func(driver, account string) QuotaSnapshot {
			if exhaustWork && account == "work" {
				return QuotaSnapshot{Known: true, RemainingPct: 0}
			}
			return QuotaSnapshot{Known: true, RemainingPct: 80}
		},
	})

	primary, backups := eng.SelectOrderedAccountForDriver("antigravity", []string{"work", "personal"})
	if primary != "work" || len(backups) != 1 || backups[0] != "personal" {
		t.Fatalf("expected primary 'work' backups ['personal'], got %q %v", primary, backups)
	}

	// Drain/exhaust first account -> should fall through to 'personal' next.
	exhaustWork = true
	primary, backups = eng.SelectOrderedAccountForDriver("antigravity", []string{"work", "personal"})
	if primary != "personal" || len(backups) != 0 {
		t.Fatalf("expected fallback to 'personal' with no backups when 'work' exhausted, got %q %v", primary, backups)
	}
}

func TestEngine_GlobalPauseMarksOverviewPausedAndDelegationTypedErrorAndProgress(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	ctx := context.Background()

	var mu sync.Mutex
	var events []RunEvent
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			if req.ParentRunID != "" {
				if req.OnEvent != nil {
					req.OnEvent(RunEvent{Kind: "tool", ToolName: "read_file", ToolTarget: "main.go"})
				}
				return RunResult{
					ThreadID: "bot-" + req.RunID,
					Err:      fmt.Errorf("Individual quota reached. Resets in 2h"),
				}
			}
			// Parent delegates to worker bot, then waits for child completion.
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "parent done"}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		OnRunEvent: func(ev RunEvent) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	})

	parent, err := eng.CreateOrUpdateBot(ctx, Bot{Name: "Parent", Driver: "claude", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	child, err := eng.CreateOrUpdateBot(ctx, Bot{Name: "Worker", Driver: "claude", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	// Verify GlobalPaused reflects in Overview digest status.
	eng.SetGlobalPaused(true)
	ov, err := eng.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !ov.GlobalPaused {
		t.Fatal("expected Overview.GlobalPaused = true")
	}
	for _, row := range ov.Digest {
		if row.Status != "paused" {
			t.Fatalf("expected paused status under GlobalPaused, got %+v", row)
		}
	}
	eng.SetGlobalPaused(false)

	// Run parent manually, register thread context, and delegate to child.
	parentRun := BotRun{
		ID:        "run-parent-del",
		BotID:     parent.ID,
		Origin:    OriginPerson,
		Status:    StatusRunning,
		ThreadID:  "bot-run-parent-del",
		CreatedAt: time.Now(),
	}
	if err := store.SaveRun(ctx, parentRun); err != nil {
		t.Fatal(err)
	}
	eng.mu.Lock()
	eng.runBot[parentRun.ID] = parent.ID
	eng.threadCtx[parentRun.ThreadID] = ThreadContext{
		RunID:       parentRun.ID,
		BotID:       parent.ID,
		BotName:     parent.Name,
		Mode:        ModeDirect,
		HumanRooted: true,
		Depth:       0,
		Chain:       []string{parent.ID},
	}
	eng.mu.Unlock()

	del, err := eng.DelegateToBot(ctx, parentRun.ThreadID, child.ID, "investigate quota failure")
	if err != nil {
		t.Fatalf("DelegateToBot: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	var settled BotDelegation
	for time.Now().Before(deadline) {
		d, ok, _ := store.GetDelegationByChildRun(ctx, del.ChildRunID)
		if ok && d.State != DelegationRunning {
			settled = d
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if settled.State != DelegationFailed || settled.Error == nil {
		t.Fatalf("expected failed delegation with typed Error, got %+v", settled)
	}
	if settled.Error.Code != "quota_limit" || !settled.Error.Retryable {
		t.Fatalf("expected retryable quota_limit error, got %+v", settled.Error)
	}

	mu.Lock()
	defer mu.Unlock()
	sawProgress := false
	sawSettled := false
	for _, ev := range events {
		if ev.RunID == parentRun.ID && ev.Kind == "delegation_progress" && strings.Contains(ev.Text, "read_file: main.go") {
			sawProgress = true
		}
		if ev.RunID == parentRun.ID && ev.Kind == "delegation_settled" && strings.Contains(ev.Text, "quota_limit") {
			sawSettled = true
		}
	}
	if !sawProgress {
		t.Fatalf("expected delegation_progress event on parent run, got %+v", events)
	}
	if !sawSettled {
		t.Fatalf("expected delegation_settled event on parent run, got %+v", events)
	}
}

func TestEngine_WeeklyQuotaAndDeduplication(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	store := NewStore(db.Raw())
	ctx := context.Background()

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   &fakeRunner{},
		Now:      func() time.Time { return now },
		Quota: func(driver, account string) QuotaSnapshot {
			// 5h window is 30m from reset (inside UseItOrLoseItMins=90),
			// but Weekly remaining is only 10% (below QuotaReservePct=25).
			return QuotaSnapshot{
				Known:              true,
				RemainingPct:       10,
				ResetsAt:           now.Add(30 * time.Minute),
				WeeklyKnown:        true,
				WeeklyRemainingPct: 10,
				WeeklyResetsAt:     now.Add(48 * time.Hour),
			}
		},
	})

	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:    "QuotaBot",
		Driver:  "antigravity",
		Account: "lirikrexhepiii-neon",
		Enabled: true,
		Schedule: SchedulePolicy{
			SmartIdle:         true,
			OnQuotaReset:      true,
			QuotaReservePct:   25,
			UseItOrLoseItMins: 90,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// First smart_idle trigger should pause at waiting_quota (weekly floor beats UseItOrLoseItMins).
	r1, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "check")
	if err != nil {
		t.Fatalf("trigger 1: %v", err)
	}
	if r1.Status != StatusWaitingQuota {
		t.Fatalf("expected StatusWaitingQuota when weekly < reserve, got %s", r1.Status)
	}

	// Second automated trigger while waiting_quota should deduplicate instead of stacking runs/queue items.
	r2, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "check")
	if err != nil {
		t.Fatalf("trigger 2: %v", err)
	}
	if r2.ID != r1.ID {
		t.Fatalf("expected deduplicated waiting_quota run %s, got new run %s", r1.ID, r2.ID)
	}

	items, err := store.ListWaitingQuotaResumes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected exactly 1 waiting quota_resume_queue item, got %d", len(items))
	}
}

func TestParkBotQuestionAndRespond(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	store := NewStore(db.Raw())
	ctx := context.Background()

	var eng *Engine
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			if strings.Contains(req.Prompt, "ask me") {
				if _, err := eng.ParkBotQuestion(ctx, req.RunID, req.Bot.ID, "t-ask", "Which DB?", []string{"Use SQLite", "Use Postgres"}, "Use SQLite"); err != nil {
					return RunResult{Err: err}
				}
				return RunResult{Summary: "Waiting on your choice.", SessionID: "sess-ask"}
			}
			return RunResult{Summary: "Got it: " + req.Prompt, SessionID: "sess-ask"}
		},
	}

	eng = newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Now:      func() time.Time { return now },
	})

	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:    "AskBot",
		Kind:    KindGeneral,
		Driver:  "antigravity",
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Trigger a run that parks a synthetic ask-* question and exits cleanly.
	r1, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "ask me first")
	if err != nil {
		t.Fatalf("trigger r1: %v", err)
	}
	eng.runWG.Wait()

	gotR1, ok, _ := store.GetRun(ctx, r1.ID)
	if !ok || gotR1.Status != StatusNeedsInput {
		t.Fatalf("expected r1 StatusNeedsInput, got ok=%v status=%s", ok, gotR1.Status)
	}
	parked, hasParked := eng.GetParkedInput(r1.ID)
	if !hasParked || !strings.HasPrefix(parked.RequestID, "ask-") {
		t.Fatalf("expected synthetic ask-* parked input preserved, got %+v ok=%v", parked, hasParked)
	}

	// 2. Answering with allow resolves without calling runner.RespondQuestion, completes r1, and triggers follow-up.
	if err := eng.RespondParkedInput(ctx, r1.ID, parked.RequestID, "allow", []string{"Use SQLite"}); err != nil {
		t.Fatalf("respond allow: %v", err)
	}
	eng.runWG.Wait()

	runner.mu.Lock()
	qCalls := len(runner.questions)
	callCount := len(runner.calls)
	lastPrompt := ""
	if callCount > 0 {
		lastPrompt = runner.calls[callCount-1].Prompt
	}
	runner.mu.Unlock()
	if qCalls != 0 {
		t.Fatalf("expected 0 runner.RespondQuestion calls for synthetic ask-*, got %d", qCalls)
	}
	if callCount != 2 || !strings.Contains(lastPrompt, "Use SQLite") {
		t.Fatalf("expected follow-up run with answer 'Use SQLite', got calls=%d lastPrompt=%q", callCount, lastPrompt)
	}
	if _, stillParked := eng.GetParkedInput(r1.ID); stillParked {
		t.Fatalf("expected parked input cleared after allow")
	}
	gotR1After, _, _ := store.GetRun(ctx, r1.ID)
	if gotR1After.Status != StatusCompleted {
		t.Fatalf("expected r1 completed after answer, got %s", gotR1After.Status)
	}

	// 3. Denying a synthetic ask-* question cancels it without triggering a follow-up run.
	r2, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "ask me again")
	if err != nil {
		t.Fatalf("trigger r2: %v", err)
	}
	eng.runWG.Wait()
	parked2, ok := eng.GetParkedInput(r2.ID)
	if !ok {
		t.Fatalf("expected r2 parked input")
	}
	if err := eng.RespondParkedInput(ctx, r2.ID, parked2.RequestID, "deny", nil); err != nil {
		t.Fatalf("respond deny: %v", err)
	}
	eng.runWG.Wait()

	gotR2After, _, _ := store.GetRun(ctx, r2.ID)
	if gotR2After.Status != StatusCancelled || gotR2After.Outcome != "rejected" {
		t.Fatalf("expected r2 cancelled/rejected, got %s/%s", gotR2After.Status, gotR2After.Outcome)
	}
	runner.mu.Lock()
	afterDenyCalls := len(runner.calls)
	runner.mu.Unlock()
	if afterDenyCalls != 3 {
		t.Fatalf("expected no follow-up run after deny (total 3 calls), got %d", afterDenyCalls)
	}
}

func TestEngineUpdateDraining(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "drain.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondDone := make(chan struct{})
	var mu sync.Mutex
	var prompts []string

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			mu.Lock()
			prompts = append(prompts, req.Prompt)
			n := len(prompts)
			mu.Unlock()
			if n == 1 {
				close(firstStarted)
				<-releaseFirst
			} else if n == 2 {
				close(secondDone)
			}
			return RunResult{Summary: "ok " + req.Prompt}
		},
	}

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Now:      func() time.Time { return now },
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:           "Drain Bot",
		Kind:           KindGeneral,
		SystemPrompt:   "work",
		Enabled:        true,
		MaxRunsPerHour: 20,
		Schedule: SchedulePolicy{
			IntervalMinutes: 5,
		},
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// Queue a waiting quota resume to verify Tick skips everything while draining.
	if _, err := eng.QueueQuotaResume(ctx, QuotaResumeItem{
		TargetKind: "interactive_thread",
		TargetID:   "thread-drain",
		Driver:     "claude",
		ResumeAt:   now.Add(-time.Minute),
		Prompt:     "continue",
	}); err != nil {
		t.Fatalf("queue resume: %v", err)
	}

	eng.SetUpdateDraining(true)
	if !eng.UpdateDraining() {
		t.Fatal("expected UpdateDraining=true")
	}

	// Automated trigger must return ErrUpdateDraining.
	if _, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "auto"); !errors.Is(err, ErrUpdateDraining) {
		t.Fatalf("expected ErrUpdateDraining, got %v", err)
	}

	// Tick must not launch runs or process resumes while draining.
	eng.Tick(ctx, false)
	eng.runWG.Wait()
	runner.mu.Lock()
	if len(runner.calls) != 0 || len(runner.resumedThreads) != 0 {
		runner.mu.Unlock()
		t.Fatalf("expected Tick to do nothing while draining, calls=%d resumed=%d", len(runner.calls), len(runner.resumedThreads))
	}
	runner.mu.Unlock()

	// Person-initiated run still works while draining.
	if _, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "person-1"); err != nil {
		t.Fatalf("person trigger while draining: %v", err)
	}
	<-firstStarted

	// Queued person run while active bot is running is counted in ActiveBotWorkCount and drains afterwards.
	r2, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "person-2")
	if err != nil {
		t.Fatalf("queued person trigger while draining: %v", err)
	}
	if r2.Status != StatusQueued {
		t.Fatalf("expected person-2 status queued, got %s", r2.Status)
	}
	if got := eng.ActiveBotWorkCount(); got != 2 {
		t.Fatalf("expected ActiveBotWorkCount=2 (1 active + 1 queued person), got %d", got)
	}

	close(releaseFirst)
	select {
	case <-secondDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for queued person run to drain while update draining")
	}
	eng.runWG.Wait()

	mu.Lock()
	gotPrompts := append([]string(nil), prompts...)
	mu.Unlock()
	if len(gotPrompts) != 2 || gotPrompts[0] != "person-1" || gotPrompts[1] != "person-2" {
		t.Fatalf("expected [person-1 person-2], got %v", gotPrompts)
	}

	// Turning draining off restores normal automated triggering.
	eng.SetUpdateDraining(false)
	if eng.UpdateDraining() {
		t.Fatal("expected UpdateDraining=false")
	}
	if _, err := eng.TriggerRun(ctx, bot.ID, OriginSmartIdle, "auto-after"); err != nil {
		t.Fatalf("expected automated trigger to succeed after clearing drain, got %v", err)
	}
	eng.runWG.Wait()
	if len(runner.calls) != 3 {
		t.Fatalf("expected 3 total runner calls, got %d", len(runner.calls))
	}
}

func TestQuotaAllowsStart_No5hUseItOrLoseItBypassWhenWeeklyActive(t *testing.T) {
	now := time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)
	sched := SchedulePolicy{
		QuotaReservePct:   25,
		UseItOrLoseItMins: 90,
	}

	var snap QuotaSnapshot
	eng := newTestEngine(t, EngineOptions{
		Now:   func() time.Time { return now },
		Quota: func(driver, account string) QuotaSnapshot { return snap },
	})

	// 1. 5h remaining 15% (<25%), 5h resets in 30m, Weekly remaining 60% resets in 48h -> blocked.
	snap = QuotaSnapshot{
		Known:              true,
		RemainingPct:       15,
		ResetsAt:           now.Add(30 * time.Minute),
		WeeklyKnown:        true,
		WeeklyRemainingPct: 60,
		WeeklyResetsAt:     now.Add(48 * time.Hour),
	}
	if allowed, _ := eng.quotaAllowsStart("antigravity", "default", sched); allowed {
		t.Fatal("expected 5h reserve floor enforced when weekly window is not expiring soon")
	}

	// 2. 5h remaining 15%, 5h resets in 30m, Weekly remaining 60%, Weekly resets in 30m -> allowed.
	snap = QuotaSnapshot{
		Known:              true,
		RemainingPct:       15,
		ResetsAt:           now.Add(30 * time.Minute),
		WeeklyKnown:        true,
		WeeklyRemainingPct: 60,
		WeeklyResetsAt:     now.Add(30 * time.Minute),
	}
	if allowed, _ := eng.quotaAllowsStart("antigravity", "default", sched); !allowed {
		t.Fatal("expected use-it-or-lose-it override allowed when both 5h and weekly expire soon")
	}

	// 3. 5h remaining 15%, 5h resets in 30m, WeeklyKnown == false -> allowed.
	snap = QuotaSnapshot{
		Known:        true,
		RemainingPct: 15,
		ResetsAt:     now.Add(30 * time.Minute),
	}
	if allowed, _ := eng.quotaAllowsStart("antigravity", "default", sched); !allowed {
		t.Fatal("expected use-it-or-lose-it override allowed when no weekly cap exists")
	}

	// 4. 5h remaining 60%, Weekly remaining 15% (<25%) -> blocked with WeeklyResetsAt.
	weeklyReset := now.Add(48 * time.Hour)
	snap = QuotaSnapshot{
		Known:              true,
		RemainingPct:       60,
		ResetsAt:           now.Add(30 * time.Minute),
		WeeklyKnown:        true,
		WeeklyRemainingPct: 15,
		WeeklyResetsAt:     weeklyReset,
	}
	allowed, resetAt := eng.quotaAllowsStart("antigravity", "default", sched)
	if allowed {
		t.Fatal("expected weekly reserve floor enforced even when 5h window is healthy")
	}
	if !resetAt.Equal(weeklyReset) {
		t.Fatalf("expected resetAt=%v, got %v", weeklyReset, resetAt)
	}
}

func TestEngine_DrainQueuedPersonRunWhileGlobalPaused(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	primaryStarted := make(chan struct{})
	releasePrimary := make(chan struct{})
	personRan := make(chan string, 2)
	schedRan := make(chan string, 2)

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			switch {
			case req.Prompt == "primary":
				close(primaryStarted)
				<-releasePrimary
				return RunResult{ThreadID: "t1", Summary: "primary done"}
			case req.Prompt == "person-followup" || req.Prompt == "stranded-person":
				personRan <- req.Prompt
				return RunResult{ThreadID: "tp", Summary: "person done"}
			case req.Prompt == "sched-queued":
				schedRan <- req.Prompt
				return RunResult{ThreadID: "ts", Summary: "sched done"}
			default:
				return RunResult{ThreadID: "tx", Summary: "ok"}
			}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:     "Pause Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	// Start primary, pause globally, then queue an automated run and a person run.
	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "primary"); err != nil {
		t.Fatalf("TriggerRun primary: %v", err)
	}
	<-primaryStarted
	eng.SetGlobalPaused(true)

	schedRun := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Mode:           ModeDirect,
		Origin:         OriginSchedule,
		Status:         StatusQueued,
		PromptSnapshot: "sched-queued",
		CreatedAt:      time.Now().Add(-2 * time.Second),
	}
	if err := store.SaveRun(context.Background(), schedRun); err != nil {
		t.Fatalf("SaveRun sched: %v", err)
	}
	personQueued, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "person-followup")
	if err != nil {
		t.Fatalf("TriggerRun person-followup: %v", err)
	}
	if personQueued.Status != StatusQueued {
		t.Fatalf("expected queued status, got %q", personQueued.Status)
	}

	// Verify SendChatMessage marks concurrent quick_reply as running (not queued).
	qr, err := eng.SendChatMessage(context.Background(), bot.ID, "quick ping", nil)
	if err != nil {
		t.Fatalf("SendChatMessage: %v", err)
	}
	if qr.Status != StatusRunning {
		t.Fatalf("expected quick_reply status running, got %q", qr.Status)
	}

	close(releasePrimary)
	select {
	case got := <-personRan:
		if got != "person-followup" {
			t.Fatalf("expected person-followup, got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for person follow-up to drain while globally paused")
	}

	select {
	case got := <-schedRan:
		t.Fatalf("automated run %q should stay paused under GlobalPaused", got)
	case <-time.After(150 * time.Millisecond):
	}

	// Wait for active runs to settle, then verify Tick() drains a stranded person queued run under GlobalPaused.
	deadline := time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	stranded := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Mode:           ModeDirect,
		HumanRooted:    true,
		Origin:         OriginPerson,
		Status:         StatusQueued,
		PromptSnapshot: "stranded-person",
		CreatedAt:      time.Now(),
	}
	if err := store.SaveRun(context.Background(), stranded); err != nil {
		t.Fatalf("SaveRun stranded: %v", err)
	}
	eng.Tick(context.Background(), false)
	select {
	case got := <-personRan:
		if got != "stranded-person" {
			t.Fatalf("expected stranded-person, got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Tick() to drain stranded person queued run while globally paused")
	}
}

func TestEngine_SteerQueuedRunPrioritizesSpecificRun(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	primaryStarted := make(chan struct{})
	var mu sync.Mutex
	order := []string{}
	firstSteered := make(chan struct{}, 1)

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			if req.Prompt == "active" {
				close(primaryStarted)
				<-ctx.Done()
				return RunResult{ThreadID: "t0", Err: ctx.Err()}
			}
			mu.Lock()
			order = append(order, req.Prompt)
			mu.Unlock()
			if req.Prompt == "second-queued" {
				select {
				case firstSteered <- struct{}{}:
				default:
				}
			}
			return RunResult{ThreadID: "t", Summary: "done " + req.Prompt}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:     "Steer Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "active"); err != nil {
		t.Fatalf("TriggerRun active: %v", err)
	}
	<-primaryStarted
	eng.SetGlobalPaused(true)

	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "first-queued"); err != nil {
		t.Fatalf("TriggerRun first-queued: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	second, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "second-queued")
	if err != nil {
		t.Fatalf("TriggerRun second-queued: %v", err)
	}

	if err := eng.SteerQueuedRun(context.Background(), second.ID); err != nil {
		t.Fatalf("SteerQueuedRun: %v", err)
	}
	select {
	case <-firstSteered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for steered run to execute")
	}

	deadline := time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	gotOrder := append([]string(nil), order...)
	mu.Unlock()
	if len(gotOrder) < 1 || gotOrder[0] != "second-queued" {
		t.Fatalf("expected steered run 'second-queued' first, got order %v", gotOrder)
	}

	// Verify steering an idle queued run launches it synchronously even under GlobalPaused.
	idleQueued := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Mode:           ModeDirect,
		HumanRooted:    true,
		Origin:         OriginPerson,
		Status:         StatusQueued,
		PromptSnapshot: "idle-steered",
		CreatedAt:      time.Now(),
	}
	if err := store.SaveRun(context.Background(), idleQueued); err != nil {
		t.Fatalf("SaveRun idleQueued: %v", err)
	}
	if err := eng.SteerQueuedRun(context.Background(), idleQueued.ID); err != nil {
		t.Fatalf("SteerQueuedRun idle: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok, _ := store.GetRun(context.Background(), idleQueued.ID)
		if ok && got.Status == StatusCompleted {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected idle steered run to complete while globally paused")
}

func TestEngine_MaxRunsPerHourBypassesPersonAndIgnoresCancelled(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	runner := &fakeRunner{}
	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Vault:    NewSecretVault(filepath.Join(t.TempDir(), "vault.json")),
		Runner:   runner,
	})

	curTime := time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC)
	eng.now = func() time.Time { return curTime }

	doneCh := make(chan struct{}, 10)
	runner.handler = func(ctx context.Context, req RunRequest) RunResult {
		doneCh <- struct{}{}
		return RunResult{ThreadID: "th-" + req.RunID, Summary: "ok"}
	}

	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:           "Hourly Capped",
		Kind:           KindGeneral,
		Driver:         "antigravity",
		Account:        "default",
		MaxRunsPerHour: 2,
		Enabled:        true,
		Schedule:       SchedulePolicy{SmartIdle: false},
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	// Cancelled, quick_reply, and worker runs must NOT count toward the automated hourly cap.
	for _, extra := range []BotRun{
		{ID: newID("run"), BotID: bot.ID, Origin: OriginTrigger, Mode: ModeDirect, Status: StatusCancelled, CreatedAt: curTime.Add(-10 * time.Minute)},
		{ID: newID("run"), BotID: bot.ID, Origin: OriginTrigger, Mode: ModeQuickReply, Status: StatusCompleted, CreatedAt: curTime.Add(-9 * time.Minute)},
		{ID: newID("run"), BotID: bot.ID, Origin: OriginTrigger, Mode: ModeWorker, Status: StatusCompleted, CreatedAt: curTime.Add(-8 * time.Minute)},
	} {
		if err := store.SaveRun(context.Background(), extra); err != nil {
			t.Fatalf("SaveRun extra: %v", err)
		}
	}

	// Two automated runs succeed.
	for i := 0; i < 2; i++ {
		run, err := eng.TriggerRun(context.Background(), bot.ID, OriginTrigger, "auto")
		if err != nil {
			t.Fatalf("auto run %d failed: %v", i+1, err)
		}
		if run.Status != StatusRunning {
			t.Fatalf("expected newly started run to be StatusRunning immediately, got %s", run.Status)
		}
		<-doneCh
		for eng.HasActiveRuns() {
			time.Sleep(5 * time.Millisecond)
		}
	}

	// Third automated run hits hourly cap.
	if _, err := eng.TriggerRun(context.Background(), bot.ID, OriginTrigger, "auto-3"); err == nil || !strings.Contains(err.Error(), "hourly run cap reached") {
		t.Fatalf("expected hourly run cap error, got %v", err)
	}

	// Person-initiated TriggerRun and SendChatMessage bypass MaxRunsPerHour and start as StatusRunning.
	personRun, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "hello from person")
	if err != nil {
		t.Fatalf("expected OriginPerson TriggerRun to bypass MaxRunsPerHour, got %v", err)
	}
	if personRun.Status != StatusRunning {
		t.Fatalf("expected OriginPerson run status StatusRunning, got %s", personRun.Status)
	}
	<-doneCh
	for eng.HasActiveRuns() {
		time.Sleep(5 * time.Millisecond)
	}

	chatRun, err := eng.SendChatMessage(context.Background(), bot.ID, "follow up chat", nil)
	if err != nil {
		t.Fatalf("expected SendChatMessage to bypass MaxRunsPerHour, got %v", err)
	}
	if chatRun.Status != StatusRunning {
		t.Fatalf("expected SendChatMessage run status StatusRunning, got %s", chatRun.Status)
	}
	<-doneCh
	for eng.HasActiveRuns() {
		time.Sleep(5 * time.Millisecond)
	}
}

func TestEngine_WindowBotUsageScopesDriverAccountAndWindow(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Vault:    NewSecretVault(filepath.Join(t.TempDir(), "vault.json")),
		Runner:   &fakeRunner{},
	})

	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC)
	since := now.Add(-5 * time.Hour)

	botA, err := eng.CreateOrUpdateBot(context.Background(), Bot{Name: "Bot Alpha", Icon: "spark", Kind: KindGeneral, Driver: "antigravity", Account: "default", Enabled: true})
	if err != nil {
		t.Fatalf("create botA: %v", err)
	}
	botB, err := eng.CreateOrUpdateBot(context.Background(), Bot{Name: "Bot Beta", Icon: "cat", Kind: KindGeneral, Driver: "antigravity", Account: "default", Enabled: true})
	if err != nil {
		t.Fatalf("create botB: %v", err)
	}

	finRecent := now.Add(-30 * time.Minute)
	finOld := now.Add(-6 * time.Hour)
	runs := []BotRun{
		// In window, default account, botA
		{ID: "r-a1", BotID: botA.ID, Origin: OriginPerson, Mode: ModeDirect, Status: StatusCompleted, SessionDriver: "antigravity", SessionAccount: "default", TokensUsed: 1200, InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 300, CreatedAt: now.Add(-2 * time.Hour), FinishedAt: &finRecent},
		// Cancelled run — excluded
		{ID: "r-a-cancel", BotID: botA.ID, Origin: OriginPerson, Mode: ModeDirect, Status: StatusCancelled, SessionDriver: "antigravity", SessionAccount: "default", TokensUsed: 9999, CreatedAt: now.Add(-1 * time.Hour)},
		// Different account — excluded
		{ID: "r-a-other-acc", BotID: botA.ID, Origin: OriginPerson, Mode: ModeDirect, Status: StatusCompleted, SessionDriver: "antigravity", SessionAccount: "lirikrexhepiii-neon", TokensUsed: 5000, CreatedAt: now.Add(-1 * time.Hour), FinishedAt: &finRecent},
		// Outside 5h window — excluded
		{ID: "r-a-old", BotID: botA.ID, Origin: OriginPerson, Mode: ModeDirect, Status: StatusCompleted, SessionDriver: "antigravity", SessionAccount: "default", TokensUsed: 7777, CreatedAt: now.Add(-8 * time.Hour), FinishedAt: &finOld},
		// Live running run for botB (0 tokens in DB, overlaid via liveRunUsage)
		{ID: "r-b-live", BotID: botB.ID, Origin: OriginPerson, Mode: ModeDirect, Status: StatusRunning, SessionDriver: "antigravity", SessionAccount: "default", TokensUsed: 0, CreatedAt: now.Add(-5 * time.Minute)},
	}
	for _, r := range runs {
		if err := store.SaveRun(context.Background(), r); err != nil {
			t.Fatalf("SaveRun %s: %v", r.ID, err)
		}
	}

	// Overlay live tokens for botB that exceed botA so botB should sort first.
	eng.mu.Lock()
	eng.liveRunUsage["r-b-live"] = liveRunTokens{
		botID:     botB.ID,
		driver:    "antigravity",
		account:   "default",
		tokens:    3500,
		inTokens:  3000,
		outTokens: 500,
		cacheRead: 800,
	}
	eng.mu.Unlock()

	got, err := eng.WindowBotUsage(context.Background(), "antigravity", "default", since)
	if err != nil {
		t.Fatalf("WindowBotUsage: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 bots in default window, got %+v", got)
	}
	if got[0].BotID != botB.ID || got[0].Tokens != 3500 || got[0].ActiveRuns != 1 || got[0].Runs != 1 {
		t.Fatalf("expected botB first with live 3500 tokens and ActiveRuns=1, got %+v", got[0])
	}
	if got[1].BotID != botA.ID || got[1].Tokens != 1200 || got[1].Runs != 1 || got[1].CacheReadTokens != 300 {
		t.Fatalf("expected botA second with 1200 tokens and 1 run, got %+v", got[1])
	}

	other, err := eng.WindowBotUsage(context.Background(), "antigravity", "lirikrexhepiii-neon", since)
	if err != nil {
		t.Fatalf("WindowBotUsage other account: %v", err)
	}
	if len(other) != 1 || other[0].BotID != botA.ID || other[0].Tokens != 5000 {
		t.Fatalf("expected only botA with 5000 tokens on other account, got %+v", other)
	}
}

func TestResolveFallbackTarget_DoesNotCopyPrimaryModelAcrossAccounts(t *testing.T) {
	eng := newTestEngine(t, EngineOptions{})
	bot := Bot{
		Driver:          "antigravity",
		Account:         "lirikrexhepiii-neon",
		Model:           "gemini-pro-orchestrator-neon",
		FallbackDriver:  "antigravity",
		FallbackAccount: "default",
		FallbackModel:   "",
	}
	fbDrv, fbAcc, fbMdl, ok := eng.resolveFallbackTarget(bot, "antigravity", "lirikrexhepiii-neon")
	if !ok {
		t.Fatal("expected fallback target to be valid")
	}
	if fbDrv != "antigravity" || fbAcc != "default" {
		t.Fatalf("unexpected fallback target: (%q, %q)", fbDrv, fbAcc)
	}
	if fbMdl != "" {
		t.Fatalf("expected empty FallbackModel preserved for default account, got %q", fbMdl)
	}

	bot.FallbackModel = "gemini-helium"
	_, _, fbMdl, ok = eng.resolveFallbackTarget(bot, "antigravity", "lirikrexhepiii-neon")
	if !ok || fbMdl != "gemini-helium" {
		t.Fatalf("expected explicit FallbackModel preserved, got (%v, %q)", ok, fbMdl)
	}
}

func TestSelectAccountForDriver_SkipsAccountsMissingModel(t *testing.T) {
	eng := newTestEngine(t, EngineOptions{
		ModelSupported: func(driver, account, model string) bool {
			if driver == "antigravity" && model == "gemini-pro-orchestrator-neon" {
				return account == "neon-acc"
			}
			return true
		},
	})
	bot := Bot{
		ID:         "bot-rot",
		Driver:     "antigravity",
		AccountIDs: []string{"default", "neon-acc"},
		Model:      "gemini-pro-orchestrator-neon",
	}
	for i := 0; i < 4; i++ {
		acc, backups, ok, _ := eng.selectAccountForDriver(bot, "antigravity", OriginPerson)
		if !ok || acc != "neon-acc" || len(backups) != 0 {
			t.Fatalf("iter %d: expected only neon-acc selected, got acc=%q backups=%v ok=%v", i, acc, backups, ok)
		}
	}
}

func TestSpawnWorkerTasks_DoesNotLeakUnsupportedPrimaryModelToSubagentAccount(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "spawn_scope.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var gotMu sync.Mutex
	var gotCalls []RunRequest
	done := make(chan struct{}, 1)
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			gotMu.Lock()
			gotCalls = append(gotCalls, req)
			gotMu.Unlock()
			select {
			case done <- struct{}{}:
			default:
			}
			return RunResult{Summary: "worker done"}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		ModelSupported: func(driver, account, model string) bool {
			if driver == "antigravity" && model == "gemini-pro-orchestrator-neon" {
				return account == "neon-acc"
			}
			return true
		},
	})
	defer eng.runWG.Wait()
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:             "Coord",
		Kind:             KindGeneral,
		Cwd:              t.TempDir(),
		Driver:           "antigravity",
		AccountIDs:       []string{"neon-acc"},
		Model:            "gemini-pro-orchestrator-neon",
		SubagentAccounts: []string{"default"},
		Enabled:          true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	eng.registerThreadContext("bot-parent-1", ThreadContext{
		BotID:       bot.ID,
		BotName:     bot.Name,
		RunID:       "parent-1",
		Mode:        ModeDirect,
		HumanRooted: true,
		Depth:       0,
		Chain:       []string{bot.ID},
	})
	defer eng.unregisterThreadContext("bot-parent-1")

	spawned, err := eng.SpawnWorkerTasks(ctx, "bot-parent-1", []WorkerTaskSpec{
		{Title: "Check", Prompt: "Run check"},
	})
	if err != nil {
		t.Fatalf("SpawnWorkerTasks: %v", err)
	}
	if len(spawned) != 1 {
		t.Fatalf("expected 1 spawned worker, got %d", len(spawned))
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for spawned worker")
	}
	gotMu.Lock()
	defer gotMu.Unlock()
	if len(gotCalls) != 1 {
		t.Fatalf("expected 1 runner call, got %d", len(gotCalls))
	}
	if gotCalls[0].Account != "default" {
		t.Fatalf("expected worker account=default, got %q", gotCalls[0].Account)
	}
	if gotCalls[0].Model != "" {
		t.Fatalf("expected unsupported primary model cleared for subagent account, got %q", gotCalls[0].Model)
	}
}

func TestEngine_GlobalPauseStopsRoutinesNotDirectMessages(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	var mu sync.Mutex
	var prompts []string
	done := make(chan string, 8)
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			mu.Lock()
			prompts = append(prompts, req.Prompt)
			mu.Unlock()
			done <- req.Prompt
			return RunResult{ThreadID: "th-" + newID("t"), Summary: "ok"}
		},
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	defer eng.runWG.Wait()

	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:     "Routine Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}
	if _, err := eng.SaveTrigger(ctx, BotTrigger{
		BotID:      bot.ID,
		Kind:       "on_boot",
		Label:      "Boot routine",
		ConfigJSON: `{"prompt":"boot-fired"}`,
		Enabled:    true,
	}); err != nil {
		t.Fatalf("SaveTrigger on_boot: %v", err)
	}
	if _, err := eng.SaveTrigger(ctx, BotTrigger{
		BotID:      bot.ID,
		Kind:       "interval",
		Label:      "Interval routine",
		ConfigJSON: `{"intervalMinutes":1,"prompt":"interval-fired"}`,
		Enabled:    true,
	}); err != nil {
		t.Fatalf("SaveTrigger interval: %v", err)
	}

	eng.SetGlobalPaused(true)

	for _, origin := range []RunOrigin{OriginSchedule, OriginTrigger, OriginSmartIdle, OriginQuotaReset} {
		if _, err := eng.TriggerRun(ctx, bot.ID, origin, "auto-"+string(origin)); err == nil {
			t.Fatalf("expected origin %q to be blocked while globally paused", origin)
		}
	}

	eng.Tick(ctx, true)
	select {
	case got := <-done:
		t.Fatalf("expected no routine trigger to run while globally paused, got %q", got)
	case <-time.After(150 * time.Millisecond):
	}

	directRun, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "hello direct")
	if err != nil {
		t.Fatalf("expected direct TriggerRun to succeed while globally paused: %v", err)
	}
	if directRun.Status != StatusRunning {
		t.Fatalf("expected direct run status running, got %q", directRun.Status)
	}
	select {
	case got := <-done:
		if got != "hello direct" {
			t.Fatalf("expected hello direct, got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for direct run while globally paused")
	}

	deadline := time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	chatRun, err := eng.SendChatMessage(ctx, bot.ID, "dm while paused", nil)
	if err != nil {
		t.Fatalf("expected SendChatMessage to succeed while globally paused: %v", err)
	}
	if chatRun.Status != StatusRunning {
		t.Fatalf("expected SendChatMessage status running, got %q", chatRun.Status)
	}
	select {
	case got := <-done:
		if got != "dm while paused" {
			t.Fatalf("expected dm while paused, got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SendChatMessage while globally paused")
	}

	deadline = time.Now().Add(2 * time.Second)
	for eng.HasActiveRuns() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	eng.SetGlobalPaused(false)
	if _, err := eng.TriggerRun(ctx, bot.ID, OriginSchedule, "scheduled resumed"); err != nil {
		t.Fatalf("expected scheduled run after resume: %v", err)
	}
	select {
	case got := <-done:
		if got != "scheduled resumed" {
			t.Fatalf("expected scheduled resumed, got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for scheduled run after resume")
	}
}

func TestInteractiveYieldPausesAutonomousRunAndResumesAfterCooldown(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var clockMu sync.Mutex
	now := time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	started := make(chan int, 4)
	resumedSess := make(chan string, 4)
	completed := make(chan struct{}, 4)
	attempt := 0
	var attemptMu sync.Mutex
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			attemptMu.Lock()
			attempt++
			n := attempt
			attemptMu.Unlock()
			started <- n
			if n == 1 {
				<-ctx.Done()
				return RunResult{ThreadID: "th-auto-1", SessionID: "sess-keep-1", Err: ctx.Err()}
			}
			resumedSess <- req.ResumeSessionID
			close(completed)
			return RunResult{ThreadID: "th-auto-2", SessionID: req.ResumeSessionID, Summary: "finished"}
		},
	}

	store := NewStore(db.Raw())
	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Now:      getNow,
	})
	defer eng.runWG.Wait()

	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:     "Auto Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	run, err := eng.TriggerRun(ctx, bot.ID, OriginTrigger, "check board")
	if err != nil {
		t.Fatalf("TriggerRun: %v", err)
	}
	select {
	case n := <-started:
		if n != 1 {
			t.Fatalf("expected attempt 1, got %d", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for autonomous run start")
	}

	eng.NotifyInteractiveTurnStarted()

	deadline := time.Now().Add(3 * time.Second)
	var pausedRun BotRun
	for time.Now().Before(deadline) {
		r, ok, _ := store.GetRun(ctx, run.ID)
		if ok && r.Status == StatusQueued {
			pausedRun = r
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if pausedRun.Status != StatusQueued {
		t.Fatalf("expected yielded run to be queued, got %q", pausedRun.Status)
	}
	if pausedRun.Outcome != "yielded_interactive" {
		t.Fatalf("expected outcome yielded_interactive, got %q", pausedRun.Outcome)
	}
	if pausedRun.SessionID != "sess-keep-1" {
		t.Fatalf("expected preserved sessionId sess-keep-1, got %q", pausedRun.SessionID)
	}
	if gotBot, ok, _ := eng.GetBot(ctx, bot.ID); !ok || gotBot.ConsecutiveFails != 0 {
		t.Fatalf("expected ConsecutiveFails=0 after interactive yield, got %d", gotBot.ConsecutiveFails)
	}

	advance(15 * time.Minute)
	eng.Tick(ctx, false)
	select {
	case n := <-started:
		t.Fatalf("expected run to remain paused at +15m cooldown, but attempt %d started", n)
	case <-time.After(120 * time.Millisecond):
	}

	eng.NotifyInteractiveActivity()
	advance(31 * time.Minute)
	eng.Tick(ctx, false)
	select {
	case <-completed:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for yielded run to resume after 30m cooldown")
	}
	if gotSess := <-resumedSess; gotSess != "sess-keep-1" {
		t.Fatalf("expected resumed session sess-keep-1, got %q", gotSess)
	}
}

func TestInteractiveYieldDoesNotPausePersonRun(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan RunResult, 2)
	var ctxErr error
	var mu sync.Mutex
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-ctx.Done():
				mu.Lock()
				ctxErr = ctx.Err()
				mu.Unlock()
				return RunResult{ThreadID: "th-p", Err: ctx.Err()}
			case <-release:
				res := RunResult{ThreadID: "th-p", Summary: "person done"}
				done <- res
				return res
			}
		},
	}

	store := NewStore(db.Raw())
	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	defer eng.runWG.Wait()

	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:     "Direct Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	run, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, "hello")
	if err != nil {
		t.Fatalf("TriggerRun person: %v", err)
	}
	<-started
	eng.NotifyInteractiveTurnStarted()
	time.Sleep(120 * time.Millisecond)

	mu.Lock()
	gotErr := ctxErr
	mu.Unlock()
	if gotErr != nil {
		t.Fatalf("expected person run NOT to be cancelled on interactive turn, got %v", gotErr)
	}
	close(release)
	<-done

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r, ok, _ := store.GetRun(ctx, run.ID)
		if ok && r.Status == StatusCompleted {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// A queued person run should still drain during interactive cooldown.
	queuedRun := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Mode:           ModeDirect,
		HumanRooted:    true,
		Origin:         OriginPerson,
		Status:         StatusQueued,
		PromptSnapshot: "queued person msg",
		CreatedAt:      time.Now(),
	}
	if err := store.SaveRun(ctx, queuedRun); err != nil {
		t.Fatalf("SaveRun queued person: %v", err)
	}
	eng.drainQueuedRun(bot.ID)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("expected queued person run to drain during interactive cooldown")
	}
}

func TestInteractiveYieldDefersQuotaResetResumeUntilCooldown(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var clockMu sync.Mutex
	now := time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	resumed := make(chan string, 2)
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			resumed <- req.Prompt
			return RunResult{ThreadID: "th-q", Summary: "resumed"}
		},
	}

	store := NewStore(db.Raw())
	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Now:      getNow,
	})
	defer eng.runWG.Wait()

	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:     "Quota Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	waiting := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Mode:           ModeDirect,
		Origin:         OriginTrigger,
		Status:         StatusWaitingQuota,
		PromptSnapshot: "original task",
		CreatedAt:      getNow(),
	}
	if err := store.SaveRun(ctx, waiting); err != nil {
		t.Fatalf("SaveRun waiting: %v", err)
	}
	if _, err := eng.QueueQuotaResume(ctx, QuotaResumeItem{
		TargetKind: "bot_run",
		TargetID:   waiting.ID,
		Driver:     "claude",
		ResumeAt:   getNow().Add(-time.Minute),
		Prompt:     "continue task",
	}); err != nil {
		t.Fatalf("QueueQuotaResume: %v", err)
	}

	eng.NotifyInteractiveActivity()
	advance(10 * time.Minute)
	eng.Tick(ctx, false)
	select {
	case got := <-resumed:
		t.Fatalf("expected quota resume deferred during cooldown, got %q", got)
	case <-time.After(120 * time.Millisecond):
	}

	advance(21 * time.Minute)
	eng.Tick(ctx, false)
	select {
	case <-resumed:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for quota resume after cooldown")
	}
}
