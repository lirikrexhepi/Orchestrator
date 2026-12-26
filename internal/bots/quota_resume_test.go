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

func TestIsStandaloneQuotaBanner(t *testing.T) {
	positives := []string{
		"⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.",
		"I edited one file.\n\n⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.\n",
		"Usage limit reached. Resets 4:50 AM",
		"You've hit your usage limit. Try again in 1h30m.",
		"You’ve hit your limit. Resets in 15m.",
		"Quota exceeded. Resets in 10m.",
		"Rate limit exceeded. Please try again in 2m.",
	}
	for _, tc := range positives {
		line, ok := IsStandaloneQuotaBanner(tc)
		if !ok || line == "" {
			t.Fatalf("expected standalone quota banner for %q, got ok=%v line=%q", tc, ok, line)
		}
	}

	negatives := []string{
		"",
		"All tests pass.",
		"`⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.`",
		"- ⚠ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s.",
		"* Individual quota reached. Resets in 46m47s.",
		"> ⚠ Individual quota reached. Resets in 46m47s.",
		`"Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 46m47s."`,
		"The provider returned: Individual quota reached. Resets in 46m47s.",
		"```\n⚠ Individual quota reached. Resets in 46m47s.\n```",
		"```\n⚠ Individual quota reached. Resets in 46m47s.",
		"Individual quota reached " + strings.Repeat("word ", 60),
	}
	for _, tc := range negatives {
		if line, ok := IsStandaloneQuotaBanner(tc); ok {
			t.Fatalf("expected non-banner prose not to match for %q, got line=%q", tc, line)
		}
	}
}

func TestEngine_KindRepoQuotaPauseAndResumePreservesWorktreePromptAndSession(t *testing.T) {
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

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := now
	resetAt := now.Add(45 * time.Minute)

	firstDone := make(chan struct{})
	secondDone := make(chan struct{})
	var reqs []RunRequest

	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			mu.Lock()
			reqs = append(reqs, req)
			callNum := len(reqs)
			mu.Unlock()

			if callNum == 1 {
				_ = os.WriteFile(filepath.Join(req.Cwd, "partial.txt"), []byte("half-finished\n"), 0o644)
				close(firstDone)
				return RunResult{
					ThreadID:      "bot-" + req.RunID,
					SessionID:     "sess-ag-1",
					QuotaHit:      true,
					QuotaResetsAt: resetAt,
					Summary:       "Paused at usage limit",
				}
			}
			_ = os.WriteFile(filepath.Join(req.Cwd, "partial.txt"), []byte("completed\n"), 0o644)
			close(secondDone)
			return RunResult{
				ThreadID:  "bot-" + req.RunID,
				SessionID: "sess-ag-1",
				Summary:   "Finished task cleanly",
			}
		},
	}

	sched := DefaultSchedulePolicy()
	sched.OnQuotaReset = true
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return curNow
		},
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:         "Repo Maintainer",
		Kind:         KindRepo,
		Cwd:          repo,
		Driver:       "antigravity",
		Account:      "acc-primary",
		ApprovalMode: ApprovalAuto,
		Schedule:     sched,
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	origPrompt := "Fix bug in hello.txt and add partial.txt"
	run, err := eng.TriggerRun(ctx, bot.ID, OriginPerson, origPrompt)
	if err != nil {
		t.Fatalf("trigger manual: %v", err)
	}

	select {
	case <-firstDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first run")
	}

	// Wait for store save after run 1 settles into StatusWaitingQuota.
	var pausedRun BotRun
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r, ok, _ := eng.store.GetRun(ctx, run.ID)
		if ok && r.Status == StatusWaitingQuota {
			pausedRun = r
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if pausedRun.Status != StatusWaitingQuota {
		t.Fatalf("expected StatusWaitingQuota, got %+v", pausedRun)
	}
	if pausedRun.WorktreePath == "" {
		t.Fatal("expected WorktreePath preserved on quota pause")
	}
	if pausedRun.SessionID != "sess-ag-1" || pausedRun.SessionDriver != "antigravity" || pausedRun.SessionAccount != "acc-primary" {
		t.Fatalf("expected SessionID/Driver/Account persisted on paused run, got %+v", pausedRun)
	}
	if _, err := os.Stat(filepath.Join(repo, "partial.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected partial worktree edit NOT merged into main repo while paused in waiting_quota")
	}

	// Advance clock past reset time and run Tick to resume.
	eng.runWG.Wait()
	mu.Lock()
	curNow = resetAt.Add(time.Minute)
	mu.Unlock()
	eng.Tick(ctx, false)

	select {
	case <-secondDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for resumed run")
	}

	var completedRun BotRun
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r, ok, _ := eng.store.GetRun(ctx, run.ID)
		if ok && r.Status == StatusCompleted {
			completedRun = r
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if completedRun.Status != StatusCompleted || completedRun.Outcome != "merged" {
		t.Fatalf("expected completed+merged after resume, got %+v", completedRun)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 run executions, got %d", len(reqs))
	}
	req2 := reqs[1]
	if req2.Cwd != pausedRun.WorktreePath {
		t.Fatalf("expected resumed Cwd=%q (worktree), got %q (live repo=%q)", pausedRun.WorktreePath, req2.Cwd, repo)
	}
	if !req2.IsWorktree {
		t.Fatal("expected resumed IsWorktree=true")
	}
	if req2.ResumeSessionID != "sess-ag-1" {
		t.Fatalf("expected ResumeSessionID=sess-ag-1 on same driver/account, got %q", req2.ResumeSessionID)
	}
	if !strings.Contains(req2.Prompt, origPrompt) {
		t.Fatalf("expected original prompt preserved, got %q", req2.Prompt)
	}
	if !strings.Contains(req2.Prompt, "Continue from where you hit the usage limit.") {
		t.Fatalf("expected continue instruction appended, got %q", req2.Prompt)
	}
	if !strings.Contains(req2.Prompt, pausedRun.WorktreePath) {
		t.Fatalf("expected worktree context appended, got %q", req2.Prompt)
	}

	merged, err := os.ReadFile(filepath.Join(repo, "partial.txt"))
	if err != nil || strings.TrimSpace(string(merged)) != "completed" {
		t.Fatalf("expected completed partial.txt merged into repo, got %q err=%v", string(merged), err)
	}
}

func TestEngine_KindRepoQuotaResumeRecreatesMissingWorktreeAndSkipsSessionOnAccountChange(t *testing.T) {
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

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots2.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	done := make(chan struct{})
	var gotReq RunRequest
	runner := &fakeRunner{
		handler: func(ctx context.Context, req RunRequest) RunResult {
			gotReq = req
			close(done)
			return RunResult{ThreadID: "bot-" + req.RunID, Summary: "ok"}
		},
	}

	now := time.Date(2026, 12, 13, 13, 0, 0, 0, time.UTC)
	eng := newTestEngine(t, EngineOptions{
		Store:    NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		Now:      func() time.Time { return now },
	})
	ctx := context.Background()
	bot, err := eng.CreateOrUpdateBot(ctx, Bot{
		Name:         "Repo Worker",
		Kind:         KindRepo,
		Cwd:          repo,
		Driver:       "antigravity",
		Account:      "acc-new",
		ApprovalMode: ApprovalReview,
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	missingWT := filepath.Join(t.TempDir(), "deleted-worktree")
	paused := BotRun{
		ID:             "run-recreate-wt",
		BotID:          bot.ID,
		Origin:         OriginPerson,
		Status:         StatusWaitingQuota,
		Outcome:        "quota_hit",
		WorktreePath:   missingWT,
		BranchName:     "bot/repo-worker/run-recr",
		SessionID:      "sess-old-acc",
		SessionDriver:  "antigravity",
		SessionAccount: "acc-old",
		PromptSnapshot: "Original task prompt",
		CreatedAt:      now.Add(-time.Hour),
	}
	if err := eng.store.SaveRun(ctx, paused); err != nil {
		t.Fatalf("save run: %v", err)
	}
	if _, err := eng.QueueQuotaResume(ctx, QuotaResumeItem{
		TargetKind: "bot_run",
		TargetID:   paused.ID,
		Driver:     "antigravity",
		Account:    "acc-new",
		ResumeAt:   now.Add(-time.Minute),
		Prompt:     "Continue from where you hit the usage limit.",
	}); err != nil {
		t.Fatalf("queue resume: %v", err)
	}

	eng.Tick(ctx, false)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for recreated worktree run")
	}

	if gotReq.Cwd == "" || gotReq.Cwd == repo || gotReq.Cwd == missingWT {
		t.Fatalf("expected recreated worktree Cwd, got %q (repo=%q)", gotReq.Cwd, repo)
	}
	if !gotReq.IsWorktree {
		t.Fatal("expected IsWorktree=true after worktree recreation")
	}
	if gotReq.ResumeSessionID != "" {
		t.Fatalf("expected ResumeSessionID empty when account changed, got %q", gotReq.ResumeSessionID)
	}
}

func TestTriggers_FalacyAPIKeyFallback(t *testing.T) {
	t.Setenv("FALACY_API_KEY", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	cases := []struct {
		name     string
		setup    func(t *testing.T, home string)
		expected string
		wantErr  bool
	}{
		{
			name: "falacy auth.json",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".falacy")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "auth.json"), []byte(`{"apiKey":"fal_live_from_auth_json"}`), 0o600)
			},
			expected: "fal_live_from_auth_json",
		},
		{
			name: "falacy credentials raw token",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".falacy")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "credentials"), []byte("fal_live_raw_creds\n"), 0o600)
			},
			expected: "fal_live_raw_creds",
		},
		{
			name: "falacy config.json token",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".falacy")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"token":"fal_live_config_tok"}`), 0o600)
			},
			expected: "fal_live_config_tok",
		},
		{
			name: "antigravity mcp_config.json bearer",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".gemini", "antigravity")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "mcp_config.json"), []byte(`{
					"mcpServers": {
						"falacy": {
							"url": "https://falacy.xyz/api/mcp",
							"headers": {"Authorization": "Bearer fal_live_ag_mcp"}
						}
					}
				}`), 0o600)
			},
			expected: "fal_live_ag_mcp",
		},
		{
			name: "claude.json env FALACY_API_KEY",
			setup: func(t *testing.T, home string) {
				_ = os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{
					"mcpServers": {
						"falacy": {
							"env": {"FALACY_API_KEY": "fal_live_claude_json"}
						}
					}
				}`), 0o600)
			},
			expected: "fal_live_claude_json",
		},
		{
			name: "claude mcp.json bearer",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".claude")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "mcp.json"), []byte(`{
					"mcpServers": {
						"falacy": {
							"headers": {"Authorization": "Bearer fal_live_claude_mcp"}
						}
					}
				}`), 0o600)
			},
			expected: "fal_live_claude_mcp",
		},
		{
			name: "codex config.toml headers",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".codex")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[mcp_servers.falacy.headers]\nAuthorization = \"Bearer fal_live_codex\"\n"), 0o600)
			},
			expected: "fal_live_codex",
		},
		{
			name: "opencode.json headers",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".config", "opencode")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "opencode.json"), []byte(`{
					"mcp": {
						"falacy": {
							"type": "remote",
							"url": "https://falacy.xyz/api/mcp",
							"headers": {"Authorization": "Bearer fal_live_opencode"}
						}
					}
				}`), 0o600)
			},
			expected: "fal_live_opencode",
		},
		{
			name: "ignores unresolved template placeholder",
			setup: func(t *testing.T, home string) {
				dir := filepath.Join(home, ".gemini", "antigravity")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "mcp_config.json"), []byte(`{
					"mcpServers": {
						"falacy": {
							"headers": {"Authorization": "Bearer ${FALACY_API_KEY}"}
						}
					}
				}`), 0o600)
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("USERPROFILE", home)
			t.Setenv("HOME", home)
			tc.setup(t, home)

			var gotAuth string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result": map[string]any{
						"content": []map[string]string{{"type": "text", "text": `{"items":[]}`}},
					},
				})
			}))
			defer srv.Close()

			_, _, err := pollFalacyBoard(context.Background(), TriggerConfig{
				BoardName: "orchestrator",
				FalacyURL: srv.URL,
			}, nil, srv.Client())
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected missing secret error")
				}
				return
			}
			if err != nil {
				t.Fatalf("pollFalacyBoard failed: %v", err)
			}
			if gotAuth != "Bearer "+tc.expected {
				t.Fatalf("expected Authorization %q, got %q", "Bearer "+tc.expected, gotAuth)
			}
		})
	}
}
