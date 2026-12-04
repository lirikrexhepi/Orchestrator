package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"composer/internal/antigravity"
	"composer/internal/domain"
	"composer/internal/history"
	"composer/internal/projects"
	"composer/internal/provider"
	"composer/internal/session"
)

type fakeIsolationAdapter struct {
	driver   domain.DriverKind
	mu       sync.Mutex
	started  []domain.SessionStartInput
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
func (a *fakeIsolationAdapter) SendTurn(ctx context.Context, in domain.SendTurnInput) error { return nil }
func (a *fakeIsolationAdapter) InterruptTurn(ctx context.Context, threadID string) error    { return nil }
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
		},
		"neon-acc": map[string]any{
			"models": []domain.Model{
				{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"},
				{ID: "gemini-pro-orchestrator", DisplayName: "Orchestrator"},
			},
			"fetchedAt": now,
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
