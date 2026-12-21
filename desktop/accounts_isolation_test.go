package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"composer/internal/antigravity"
	"composer/internal/domain"
	"composer/internal/history"
	"composer/internal/mcp"
	"composer/internal/projects"
	"composer/internal/provider"
	"composer/internal/session"
)

type fakeIsolationAdapter struct {
	driver  domain.DriverKind
	mu      sync.Mutex
	started []domain.SessionStartInput
}

func (a *fakeIsolationAdapter) Driver() domain.DriverKind           { return a.driver }
func (a *fakeIsolationAdapter) Capabilities() provider.Capabilities { return provider.Capabilities{} }
func (a *fakeIsolationAdapter) StartSession(ctx context.Context, in domain.SessionStartInput) (domain.Session, error) {
	a.mu.Lock()
	a.started = append(a.started, in)
	a.mu.Unlock()
	return domain.Session{
		ThreadID:          in.ThreadID,
		Driver:            a.driver,
		Account:           in.Account,
		ProviderSessionID: in.Resume,
		Cwd:               in.Cwd,
		Model:             in.Model,
	}, nil
}
func (a *fakeIsolationAdapter) SendTurn(ctx context.Context, in domain.SendTurnInput) error {
	return nil
}
func (a *fakeIsolationAdapter) InterruptTurn(ctx context.Context, threadID string) error { return nil }
func (a *fakeIsolationAdapter) RespondToApproval(ctx context.Context, threadID, requestID string, decision domain.ApprovalDecision) error {
	return nil
}
func (a *fakeIsolationAdapter) RespondToQuestion(ctx context.Context, threadID, requestID string, answers []string) error {
	return nil
}
func (a *fakeIsolationAdapter) StopSession(ctx context.Context, threadID string) error { return nil }
func (a *fakeIsolationAdapter) StopAll(ctx context.Context) error                      { return nil }
func (a *fakeIsolationAdapter) HasSession(threadID string) bool                        { return false }

type fakeIsolationDriver struct {
	kind    domain.DriverKind
	adapter *fakeIsolationAdapter
}

func (d *fakeIsolationDriver) Kind() domain.DriverKind { return d.kind }
func (d *fakeIsolationDriver) DisplayName() string     { return "Fake Driver" }
func (d *fakeIsolationDriver) DefaultSettings() domain.ProviderSettings {
	return domain.ProviderSettings{Enabled: true}
}
func (d *fakeIsolationDriver) Probe(ctx context.Context, settings domain.ProviderSettings) domain.ProviderSnapshot {
	return domain.ProviderSnapshot{Availability: domain.AvailabilityReady}
}
func (d *fakeIsolationDriver) NewAdapter(settings domain.ProviderSettings, emit provider.Emitter) (provider.Adapter, error) {
	return d.adapter, nil
}
func (d *fakeIsolationDriver) Binary(settings domain.ProviderSettings) string { return "fake" }
func (d *fakeIsolationDriver) AccountEnv(dir string) map[string]string {
	return map[string]string{"FAKE_DIR": dir}
}
func (d *fakeIsolationDriver) AccountUnset() []string                        { return nil }
func (d *fakeIsolationDriver) DefaultConfigDir(env map[string]string) string { return "" }
func (d *fakeIsolationDriver) SharedSettings() []string                      { return nil }
func (d *fakeIsolationDriver) SignInArgs() []string                          { return nil }
func (d *fakeIsolationDriver) StatusArgs() []string                          { return nil }
func (d *fakeIsolationDriver) ParseStatus(result provider.CommandResult) provider.AccountStatus {
	return provider.AccountStatus{}
}

func TestEnrichProviderSnapshotsPopulatesPerAccountCache(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "account_models.json")
	t.Cleanup(func() {
		antigravity.InitAccountModelsCache("")
		antigravity.InvalidateAccountModels("")
	})

	now := time.Now().UnixMilli()
	payload, err := json.Marshal(map[string]any{
		"default": map[string]any{
			"models":    []domain.Model{{ID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen"}},
			"fetchedAt": now,
			"email":     "primary@example.com",
			"version":   2,
		},
		"neon-acc": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"},
				{ID: "gemini-pro-orchestrator", DisplayName: "Orchestrator"},
			},
			"fetchedAt": now,
			"email":     "neon@example.com",
			"version":   2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	antigravity.InitAccountModelsCache(cacheFile)

	app := &App{headless: true}
	input := []domain.ProviderSnapshot{
		{
			Driver: domain.DriverAntigravity,
			Accounts: []domain.Account{
				{ID: "default", Name: "lirikrexhepi", AuthMode: "keyring"},
				{ID: "neon-acc", Name: "lirikrexhepiii", AuthMode: "keyring"},
			},
		},
	}

	got := app.enrichProviderSnapshots(input)
	if len(input[0].Accounts[0].Models) != 0 || len(input[0].Accounts[1].Models) != 0 {
		t.Fatal("enrichProviderSnapshots mutated input Accounts slice in place")
	}
	if len(got[0].Accounts[0].Models) != 1 || got[0].Accounts[0].Models[0].ID != "gemini-4-hydrogen" {
		t.Fatalf("default account models mismatch: %+v", got[0].Accounts[0].Models)
	}
	if len(got[0].Accounts[1].Models) != 2 || got[0].Accounts[1].Models[0].ID != "gemini-4-neon" {
		t.Fatalf("second account models mismatch: %+v", got[0].Accounts[1].Models)
	}
	if len(got[0].Models) != 1 || got[0].Models[0].ID != "gemini-4-hydrogen" {
		t.Fatalf("top-level fallback Models should be default account models, got %+v", got[0].Models)
	}
}

func TestResumeHistoryThreadPreservesAccountAndWorkspaceCwd(t *testing.T) {
	projectA := t.TempDir()
	projectB := t.TempDir()

	adapter := &fakeIsolationAdapter{driver: domain.DriverAntigravity}
	drv := &fakeIsolationDriver{kind: domain.DriverAntigravity, adapter: adapter}
	reg := provider.NewRegistry(drv)
	accounts := provider.NewAccounts(t.TempDir())
	acc, err := accounts.AddWithMode(domain.DriverAntigravity, "lirikrexhepiii", "keyring")
	if err != nil {
		t.Fatal(err)
	}
	reg.UseAccounts(accounts)

	mgr := session.NewManager(reg)
	workspaces := session.NewWorkspaces()
	spawner := session.NewSpawner(mgr, workspaces)
	store := history.New(t.TempDir())
	recorder := history.NewRecorder(store)
	defer store.Close()

	projStore := projects.New(t.TempDir())
	if _, err := projStore.Add(projectA, false); err != nil {
		t.Fatal(err)
	}
	if _, err := projStore.Add(projectB, true); err != nil {
		t.Fatal(err)
	}

	wsID := "ws-iso-1"
	threadID := "task-iso-1"
	if err := store.SaveMeta(history.Meta{
		Workspace: domain.Workspace{
			ID:    wsID,
			Title: "Isolation Test",
			Cwd:   projectA,
		},
		Tasks: []domain.Task{
			{
				ID:          "iso-1",
				WorkspaceID: wsID,
				ThreadID:    threadID,
				Title:       "Chat A",
				Driver:      domain.DriverAntigravity,
				Model:       "gemini-4-neon",
				Cwd:         projectA,
				State:       domain.TaskComplete,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(wsID, threadID, domain.RuntimeEvent{
		Kind:     domain.EventSessionStarted,
		ThreadID: threadID,
		Driver:   domain.DriverAntigravity,
		Account:  acc.ID,
		Text:     "resume-for-acc",
		At:       time.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}

	app := &App{
		ctx:          context.Background(),
		registry:     reg,
		manager:      mgr,
		workspaces:   workspaces,
		spawner:      spawner,
		historyStore: store,
		recorder:     recorder,
		projects:     projStore,
		headless:     true,
	}

	if _, err := app.ResumeHistoryThread(wsID, threadID); err != nil {
		t.Fatalf("ResumeHistoryThread: %v", err)
	}

	adapter.mu.Lock()
	started := append([]domain.SessionStartInput(nil), adapter.started...)
	adapter.mu.Unlock()
	if len(started) != 1 {
		t.Fatalf("started %d sessions, want 1", len(started))
	}
	if started[0].Account != acc.ID {
		t.Fatalf("started account = %q, want %q", started[0].Account, acc.ID)
	}
	if started[0].Cwd != projectA {
		t.Fatalf("started cwd = %q, want original projectA %q", started[0].Cwd, projectA)
	}
	if started[0].Resume != "resume-for-acc" {
		t.Fatalf("started resume = %q, want resume-for-acc", started[0].Resume)
	}

	reloaded, err := store.LoadMeta(wsID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Workspace.Cwd != projectA {
		t.Fatalf("meta Workspace.Cwd overwritten to %q, want %q", reloaded.Workspace.Cwd, projectA)
	}
}

type memoryKeyring struct {
	mu    sync.Mutex
	items map[string]string
}

func (m *memoryKeyring) Get(service, account string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.items[service+"/"+account]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func (m *memoryKeyring) Set(service, account, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[service+"/"+account] = secret
	return nil
}

func (m *memoryKeyring) Delete(service, account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, service+"/"+account)
	return nil
}

func isolateAntigravityProfile(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	prev := antigravity.DefaultKeyringStore.SwapKeyring(&memoryKeyring{items: map[string]string{}})
	t.Cleanup(func() { antigravity.DefaultKeyringStore.SwapKeyring(prev) })
	return home
}

func writeAntigravityToken(t *testing.T, geminiDir, email string) {
	t.Helper()
	acpDir := antigravity.AccountACPDir(geminiDir)
	if err := os.MkdirAll(acpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tok := `{"token":{"access_token":"tok","expiry":"2099-01-01T00:00:00Z"},"id_token_email":"` + email + `"}`
	if err := os.WriteFile(filepath.Join(acpDir, "antigravity-oauth-token"), []byte(tok), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMCPOptionalScopedCapabilitiesAndDelegateAccount(t *testing.T) {
	home := isolateAntigravityProfile(t)
	writeAntigravityToken(t, filepath.Join(home, ".gemini"), "primary@example.com")
	cacheFile := filepath.Join(t.TempDir(), "account_models.json")
	now := time.Now().UnixMilli()
	seed, err := json.Marshal(map[string]any{
		"default": map[string]any{
			"models":    []domain.Model{{ID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen"}},
			"fetchedAt": now,
			"email":     "primary@example.com",
			"version":   2,
		},
		"lirikrexhepiii": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon", Default: true},
				{ID: "gemini-pro-orchestrator", DisplayName: "Orchestrator"},
			},
			"fetchedAt": now,
			"email":     "neon@example.com",
			"version":   2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, seed, 0o644); err != nil {
		t.Fatal(err)
	}
	antigravity.InitAccountModelsCache(cacheFile)
	t.Cleanup(func() {
		antigravity.InitAccountModelsCache("")
		antigravity.InvalidateAccountModels("")
	})

	adapter := &fakeIsolationAdapter{driver: domain.DriverAntigravity}
	drv := &fakeIsolationDriver{kind: domain.DriverAntigravity, adapter: adapter}
	reg := provider.NewRegistry(drv)
	accounts := provider.NewAccounts(t.TempDir())
	neonAcc, err := accounts.AddWithMode(domain.DriverAntigravity, "lirikrexhepiii", "keyring")
	if err != nil {
		t.Fatal(err)
	}
	writeAntigravityToken(t, neonAcc.ConfigDir, "neon@example.com")
	reg.UseAccounts(accounts)
	if err := reg.SetSettings(domain.DriverAntigravity, domain.ProviderSettings{
		Enabled: true,
		Model:   "gemini-4-hydrogen",
		AccountDefaults: map[string]domain.AccountModelDefault{
			neonAcc.ID: {Model: "gemini-4-neon"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	projDir := t.TempDir()
	projStore := projects.New(t.TempDir())
	proj, err := projStore.Add(projDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := projStore.SetAccount(proj.ID, string(domain.DriverAntigravity), neonAcc.ID); err != nil {
		t.Fatal(err)
	}

	mgr := session.NewManager(reg)
	mgr.SetAccountResolver(func(kind domain.DriverKind, cwd string) string {
		return projStore.AccountFor(cwd, string(kind))
	})
	workspaces := session.NewWorkspaces()
	spawner := session.NewSpawner(mgr, workspaces)

	app := &App{
		ctx:        context.Background(),
		registry:   reg,
		manager:    mgr,
		workspaces: workspaces,
		spawner:    spawner,
		projects:   projStore,
		headless:   true,
	}
	backend := &appMCPBackend{app: app}

	// 1. Project-scoped capabilities must list neonAcc's models, not default's gemini-4-hydrogen.
	provs, err := backend.ListProvidersForScope(context.Background(), mcp.CallerScope{
		ThreadID: "parent-1",
		Driver:   domain.DriverAntigravity,
		Cwd:      projDir,
	})
	if err != nil {
		t.Fatalf("ListProvidersForScope: %v", err)
	}
	if len(provs) != 1 || len(provs[0].Models) != 2 || provs[0].Models[0] != "gemini-4-neon" {
		t.Fatalf("expected neonAcc models [gemini-4-neon gemini-pro-orchestrator], got %+v", provs)
	}

	// 2. Live thread explicitly started on default account must see default's catalog even inside neonAcc's project.
	if _, err := mgr.Start(context.Background(), domain.DriverAntigravity, domain.SessionStartInput{
		ThreadID: "parent-default",
		Account:  domain.DefaultAccountID,
		Cwd:      projDir,
	}); err != nil {
		t.Fatal(err)
	}
	defProvs, err := backend.ListProvidersForScope(context.Background(), mcp.CallerScope{
		ThreadID: "parent-default",
		Driver:   domain.DriverAntigravity,
		Cwd:      projDir,
	})
	if err != nil {
		t.Fatalf("ListProvidersForScope(default): %v", err)
	}
	if len(defProvs) != 1 || len(defProvs[0].Models) != 1 || defProvs[0].Models[0] != "gemini-4-hydrogen" {
		t.Fatalf("expected default models [gemini-4-hydrogen], got %+v", defProvs)
	}

	// 3. DelegateTask without explicit model picks neonAcc's account default model and account.
	delRes, err := backend.DelegateTask(context.Background(), mcp.DelegateRequest{
		CallerThreadID: "parent-1",
		Title:          "Fix in Neon",
		Prompt:         "Investigate",
		Driver:         domain.DriverAntigravity,
		Cwd:            projDir,
	})
	if err != nil {
		t.Fatalf("DelegateTask: %v", err)
	}
	if delRes.Model != "gemini-4-neon" {
		t.Fatalf("DelegateTask Model = %q, want gemini-4-neon", delRes.Model)
	}
	adapter.mu.Lock()
	lastStarted := adapter.started[len(adapter.started)-1]
	adapter.mu.Unlock()
	if lastStarted.Account != neonAcc.ID || lastStarted.Model != "gemini-4-neon" {
		t.Fatalf("spawned child got account=%q model=%q, want (%q, gemini-4-neon)", lastStarted.Account, lastStarted.Model, neonAcc.ID)
	}
}
