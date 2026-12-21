package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"composer/internal/antigravity"
	"composer/internal/bots"
	"composer/internal/domain"
	"composer/internal/mcp"
	"composer/internal/provider"
	"composer/internal/session"
	"composer/internal/storage/sqlite"
)

type fakeBotDriver struct {
	emitter provider.Emitter
	onStart func(in domain.SessionStartInput)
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
	if a.driver.onStart != nil {
		a.driver.onStart(in)
	}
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

func TestExecuteBotRun_InjectsFallbackInstructionsOnlyOnFallback(t *testing.T) {
	var sentTexts []string
	driver := &fakeBotDriver{}
	driver.onSend = func(emit provider.Emitter, in domain.SendTurnInput) {
		sentTexts = append(sentTexts, in.Text)
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventAgentMessage,
			Text:     "Done.",
			Delta:    true,
		})
		emit.Emit(domain.RuntimeEvent{
			ThreadID: in.ThreadID,
			TurnID:   in.TurnID,
			Kind:     domain.EventTurnCompleted,
		})
	}

	registry := provider.NewRegistry(driver)
	app := &App{manager: session.NewManager(registry)}
	runner := &appBotRunner{app: app}

	runner.ExecuteBotRun(context.Background(), bots.RunRequest{
		Bot:                  bots.Bot{ID: "b1", Name: "B1", Driver: string(domain.DriverAntigravity)},
		RunID:                "r1",
		Cwd:                  t.TempDir(),
		Prompt:               "Check repo",
		IsFallback:           false,
		FallbackInstructions: "Never merge without review",
	})
	runner.ExecuteBotRun(context.Background(), bots.RunRequest{
		Bot:                  bots.Bot{ID: "b1", Name: "B1", Driver: string(domain.DriverAntigravity)},
		RunID:                "r2",
		Cwd:                  t.TempDir(),
		Prompt:               "Check repo",
		IsFallback:           true,
		FallbackInstructions: "Never merge without review",
	})
	if len(sentTexts) != 2 {
		t.Fatalf("expected 2 sent prompts, got %d", len(sentTexts))
	}
	if strings.Contains(sentTexts[0], "<fallback_instructions>") {
		t.Fatalf("primary run should not include fallback instructions: %s", sentTexts[0])
	}
	if !strings.Contains(sentTexts[1], "<fallback_instructions>") || !strings.Contains(sentTexts[1], "Never merge without review") {
		t.Fatalf("fallback run missing fallback instructions: %s", sentTexts[1])
	}
}

func TestMCPUpdateBotConfig_FallbackAccountAndInstructions(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "mcp_fallback.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	eng := bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), bots.Bot{
		Name:       "Orchestrator bot",
		Driver:     "antigravity",
		AccountIDs: []string{"acc-main"},
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	app := &App{bots: eng}
	backend := &appMCPBackend{app: app}
	scope := mcp.CallerScope{IsBot: true, BotID: bot.ID, HumanRooted: true}

	res, err := backend.UpdateBotConfig(context.Background(), scope, map[string]any{
		"fallbackAccount":      "acc-second",
		"fallbackInstructions": "Do not merge without review when quota comes back",
	})
	if err != nil {
		t.Fatalf("UpdateBotConfig: %v", err)
	}
	resMap := res.(map[string]any)
	updated := resMap["bot"].(bots.Bot)
	if updated.FallbackDriver != "antigravity" {
		t.Fatalf("expected FallbackDriver defaulted to antigravity, got %q", updated.FallbackDriver)
	}
	if updated.FallbackAccount != "acc-second" {
		t.Fatalf("expected FallbackAccount=acc-second, got %q", updated.FallbackAccount)
	}
	if updated.FallbackInstructions != "Do not merge without review when quota comes back" {
		t.Fatalf("unexpected FallbackInstructions: %q", updated.FallbackInstructions)
	}
}

func TestMCPInteractiveAgentCanInspectAndFixBot(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "mcp_interactive_bot_fix.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	eng := bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
	})
	nonGitDir := t.TempDir()
	bot, err := eng.CreateOrUpdateBot(context.Background(), bots.Bot{
		Name:             "Relay Bot",
		Kind:             bots.KindRepo,
		Cwd:              nonGitDir,
		ConsecutiveFails: 2,
		Enabled:          false,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	// Record an autonomous failure so recentRuns contains the diagnostic error.
	if _, err := eng.TriggerRun(context.Background(), bot.ID, bots.OriginSchedule, "auto"); err == nil {
		t.Fatal("expected paused schedule trigger to fail")
	}

	backend := &appMCPBackend{app: &App{bots: eng, registry: provider.NewRegistry()}}
	interactiveScope := mcp.CallerScope{ThreadID: "interactive-1", IsBot: false, IsSubagent: false}
	subagentScope := mcp.CallerScope{ThreadID: "sub-1", IsBot: false, IsSubagent: true}

	// Subagent must be rejected.
	if _, err := backend.GetBotConfig(context.Background(), subagentScope, bot.ID); err == nil {
		t.Fatal("expected subagent GetBotConfig to be rejected")
	}

	// Interactive agent can look up bot by name and inspect config + recentRuns (without private memory).
	cfgAny, err := backend.GetBotConfig(context.Background(), interactiveScope, "Relay Bot")
	if err != nil {
		t.Fatalf("GetBotConfig by name: %v", err)
	}
	if _, err := json.Marshal(cfgAny); err != nil {
		t.Fatalf("GetBotConfig response must be JSON-serializable: %v", err)
	}
	cfg := cfgAny.(map[string]any)
	if _, hasMem := cfg["memoryFile"]; hasMem {
		t.Fatal("interactive agent must NOT see bot private memoryFile")
	}
	if _, hasRuns := cfg["recentRuns"]; !hasRuns {
		t.Fatal("expected recentRuns in GetBotConfig response")
	}

	// Interactive agent cannot write bot memory.
	if _, err := backend.UpdateBotConfig(context.Background(), interactiveScope, map[string]any{
		"botId":      bot.ID,
		"memoryFile": "hacked",
	}); err == nil {
		t.Fatal("expected non-bot memoryFile update to be rejected")
	}

	// Interactive agent fixes Relay Bot from repo -> general, sets maxRunsPerDay, and re-enables it.
	updAny, err := backend.UpdateBotConfig(context.Background(), interactiveScope, map[string]any{
		"botId":         "Relay Bot",
		"kind":          "general",
		"enabled":       true,
		"maxRunsPerDay": 5,
	})
	if err != nil {
		t.Fatalf("UpdateBotConfig by name: %v", err)
	}
	updated := updAny.(map[string]any)["bot"].(bots.Bot)
	if updated.Kind != bots.KindGeneral || !updated.Enabled || updated.ConsecutiveFails != 0 || updated.MaxRunsPerDay != 5 {
		t.Fatalf("unexpected updated bot state: %+v", updated)
	}
}

type fakeBotAccountDriver struct {
	fakeBotDriver
}

func (d *fakeBotAccountDriver) Binary(domain.ProviderSettings) string        { return "agy" }
func (d *fakeBotAccountDriver) AccountEnv(dir string) map[string]string      { return map[string]string{"ANTIGRAVITY_GEMINI_DIR": dir} }
func (d *fakeBotAccountDriver) AccountUnset() []string                       { return nil }
func (d *fakeBotAccountDriver) DefaultConfigDir(map[string]string) string    { return "" }
func (d *fakeBotAccountDriver) SharedSettings() []string                     { return nil }
func (d *fakeBotAccountDriver) SignInArgs() []string                         { return nil }
func (d *fakeBotAccountDriver) StatusArgs() []string                         { return nil }
func (d *fakeBotAccountDriver) ParseStatus(provider.CommandResult) provider.AccountStatus {
	return provider.AccountStatus{SignedIn: true, Known: true}
}

func seedTestAntigravityModelCache(t *testing.T, entries map[string]any) {
	t.Helper()
	cacheFile := filepath.Join(t.TempDir(), "account_models.json")
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	antigravity.InitAccountModelsCache(cacheFile)
	t.Cleanup(func() {
		antigravity.InitAccountModelsCache("")
		antigravity.InvalidateAccountModels("")
	})
}

func TestExecuteBotRun_FallbackDoesNotInheritPrimaryModel(t *testing.T) {
	now := time.Now().UnixMilli()
	seedTestAntigravityModelCache(t, map[string]any{
		"default": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-helium", DisplayName: "Gemini Helium"},
				{ID: "gemini-4-hydrogen", DisplayName: "Gemini Hydrogen"},
			},
			"fetchedAt": now,
			"email":     "def@example.com",
			"version":   2,
		},
	})

	var started []domain.SessionStartInput
	driver := &fakeBotAccountDriver{
		fakeBotDriver: fakeBotDriver{
			onStart: func(in domain.SessionStartInput) {
				started = append(started, in)
			},
			onSend: func(emit provider.Emitter, in domain.SendTurnInput) {
				emit.Emit(domain.RuntimeEvent{ThreadID: in.ThreadID, TurnID: in.TurnID, Kind: domain.EventTurnCompleted})
			},
		},
	}
	registry := provider.NewRegistry(driver)
	app := &App{registry: registry, manager: session.NewManager(registry)}
	runner := &appBotRunner{app: app}

	// Empty req.Model on fallback must NOT copy req.Bot.Model.
	runner.ExecuteBotRun(context.Background(), bots.RunRequest{
		Bot:        bots.Bot{ID: "b1", Name: "B1", Driver: string(domain.DriverAntigravity), Model: "gemini-pro-orchestrator-neon"},
		RunID:      "fb-empty",
		Cwd:        t.TempDir(),
		Prompt:     "check",
		Account:    "default",
		Model:      "",
		IsFallback: true,
	})
	// Explicit unsupported fallback model on Antigravity account is cleared to account default.
	runner.ExecuteBotRun(context.Background(), bots.RunRequest{
		Bot:        bots.Bot{ID: "b1", Name: "B1", Driver: string(domain.DriverAntigravity), Model: "gemini-pro-orchestrator-neon"},
		RunID:      "fb-bad",
		Cwd:        t.TempDir(),
		Prompt:     "check",
		Account:    "default",
		Model:      "gemini-pro-orchestrator-neon",
		IsFallback: true,
	})

	if len(started) != 2 {
		t.Fatalf("expected 2 StartSession calls, got %d", len(started))
	}
	if started[0].Model != "" {
		t.Fatalf("expected empty model when req.Model is empty on fallback, got %q", started[0].Model)
	}
	if started[1].Model != "" {
		t.Fatalf("expected unsupported fallback model cleared on default account, got %q", started[1].Model)
	}
}

func TestExecuteBotRun_ResolvesAccountBeforeCatalogLookup(t *testing.T) {
	now := time.Now().UnixMilli()
	seedTestAntigravityModelCache(t, map[string]any{
		"default": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-4-hydrogen", DisplayName: "Gemini Hydrogen"},
			},
			"fetchedAt": now,
			"email":     "def@example.com",
			"version":   2,
		},
		"neon": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-helium", DisplayName: "Gemini Helium"},
				{
					ID:          "gemini-pro-orchestrator",
					DisplayName: "Orchestrator",
					Options: []domain.OptionDescriptor{
						{
							ID:      domain.OptionPlannerModel,
							Choices: []domain.OptionChoice{{ID: "neon", Label: "Neon", Default: true}},
						},
					},
				},
			},
			"fetchedAt": now,
			"email":     "neon@example.com",
			"version":   2,
		},
	})

	var started []domain.SessionStartInput
	driver := &fakeBotAccountDriver{
		fakeBotDriver: fakeBotDriver{
			onStart: func(in domain.SessionStartInput) {
				started = append(started, in)
			},
			onSend: func(emit provider.Emitter, in domain.SendTurnInput) {
				emit.Emit(domain.RuntimeEvent{ThreadID: in.ThreadID, TurnID: in.TurnID, Kind: domain.EventTurnCompleted})
			},
		},
	}
	registry := provider.NewRegistry(driver)
	accounts := provider.NewAccounts(t.TempDir())
	if _, err := accounts.Add(domain.DriverAntigravity, "Neon"); err != nil {
		t.Fatalf("add Neon account: %v", err)
	}
	registry.UseAccounts(accounts)
	mgr := session.NewManager(registry)
	mgr.SetAccountResolver(func(kind domain.DriverKind, cwd string) string {
		if kind == domain.DriverAntigravity {
			return "neon"
		}
		return ""
	})

	app := &App{registry: registry, manager: mgr}
	runner := &appBotRunner{app: app}

	// Empty req.Account resolves via manager to "neon", so neon's catalog MUST be consulted
	// (keeping gemini-pro-orchestrator-neon instead of falsely clearing it against "default").
	runner.ExecuteBotRun(context.Background(), bots.RunRequest{
		Bot:        bots.Bot{ID: "b1", Name: "B1", Driver: string(domain.DriverAntigravity)},
		RunID:      "resolve-first",
		Cwd:        t.TempDir(),
		Prompt:     "check",
		Account:    "",
		Model:      "gemini-pro-orchestrator-neon",
		IsFallback: true,
	})
	if len(started) != 1 {
		t.Fatalf("expected 1 StartSession call, got %d", len(started))
	}
	if started[0].Account != "neon" || started[0].Model != "gemini-pro-orchestrator-neon" {
		t.Fatalf("expected (neon, gemini-pro-orchestrator-neon), got (%q, %q)", started[0].Account, started[0].Model)
	}
}

func TestMCPUpdateBotConfig_ClearsAndResolvesAccountIDs(t *testing.T) {
	now := time.Now().UnixMilli()
	seedTestAntigravityModelCache(t, map[string]any{
		"default": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-helium", DisplayName: "Gemini Helium"},
				{ID: "gemini-4-hydrogen", DisplayName: "Gemini Hydrogen"},
			},
			"fetchedAt": now,
			"email":     "def@example.com",
			"version":   2,
		},
		"neon": map[string]any{
			"models": []domain.Model{
				{
					ID:          "gemini-pro-orchestrator",
					DisplayName: "Orchestrator",
					Options: []domain.OptionDescriptor{
						{
							ID: domain.OptionPlannerModel,
							Choices: []domain.OptionChoice{
								{ID: "neon", Label: "Neon", Default: true},
								{ID: "carbon", Label: "Carbon"},
							},
						},
					},
				},
			},
			"fetchedAt": now,
			"email":     "neon@example.com",
			"version":   2,
		},
	})

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "mcp_accounts.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	eng := bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), bots.Bot{
		Name:       "Scoped Bot",
		Driver:     "antigravity",
		AccountIDs: []string{"default"},
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	driver := &fakeBotAccountDriver{}
	registry := provider.NewRegistry(driver)
	accounts := provider.NewAccounts(t.TempDir())
	if _, err := accounts.Add(domain.DriverAntigravity, "Neon"); err != nil {
		t.Fatalf("add Neon account: %v", err)
	}
	registry.UseAccounts(accounts)

	app := &App{bots: eng, registry: registry}
	backend := &appMCPBackend{app: app}
	scope := mcp.CallerScope{ThreadID: "interactive-1", IsBot: false}

	// Resolving account name in accountIds -> "neon".
	updRes, err := backend.UpdateBotConfig(context.Background(), scope, map[string]any{
		"botId":      bot.ID,
		"accountIds": []any{"Neon"},
	})
	if err != nil {
		t.Fatalf("UpdateBotConfig resolve name: %v", err)
	}
	updated := updRes.(map[string]any)["bot"].(bots.Bot)
	if updated.Account != "neon" || len(updated.AccountIDs) != 1 || updated.AccountIDs[0] != "neon" {
		t.Fatalf("expected account resolved to neon, got account=%q ids=%v", updated.Account, updated.AccountIDs)
	}

	// Clearing accountIds: [] must clear bot.Account as well.
	clrRes, err := backend.UpdateBotConfig(context.Background(), scope, map[string]any{
		"botId":      bot.ID,
		"accountIds": []any{},
	})
	if err != nil {
		t.Fatalf("UpdateBotConfig clear accountIds: %v", err)
	}
	cleared := clrRes.(map[string]any)["bot"].(bots.Bot)
	if cleared.Account != "" || len(cleared.AccountIDs) != 0 {
		t.Fatalf("expected account and accountIds cleared, got account=%q ids=%v", cleared.Account, cleared.AccountIDs)
	}

	// GetBotConfig exposes per-account expanded models.
	cfgAny, err := backend.GetBotConfig(context.Background(), scope, bot.ID)
	if err != nil {
		t.Fatalf("GetBotConfig: %v", err)
	}
	cfg := cfgAny.(map[string]any)
	provs := cfg["availableProviders"].([]map[string]any)
	if len(provs) != 1 {
		t.Fatalf("expected 1 provider, got %+v", provs)
	}
	accs := provs[0]["accounts"].([]map[string]any)
	modelsByAcc := map[string][]string{}
	for _, a := range accs {
		if list, ok := a["models"].([]string); ok {
			modelsByAcc[a["id"].(string)] = list
		}
	}
	if strings.Join(modelsByAcc["default"], ",") != "gemini-helium,gemini-4-hydrogen" {
		t.Fatalf("unexpected default models: %v", modelsByAcc["default"])
	}
	if strings.Join(modelsByAcc["neon"], ",") != "gemini-pro-orchestrator-neon,gemini-pro-orchestrator" {
		t.Fatalf("unexpected neon models: %v", modelsByAcc["neon"])
	}
}
