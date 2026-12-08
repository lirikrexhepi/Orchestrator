package session

import (
	"context"
	"path/filepath"
	"testing"

	"composer/internal/domain"
	"composer/internal/provider"
)

func TestResumeRejectsMissingWorkingDirectory(t *testing.T) {
	spawner := NewSpawner(NewManager(nil), NewWorkspaces())

	// A worktree that has been merged and pruned is the common case here.
	gone := filepath.Join(t.TempDir(), "worktree-that-was-removed")
	result := spawner.Resume(context.Background(), []ResumeRequest{{
		ThreadID:          "thread-a",
		Driver:            domain.DriverClaude,
		Cwd:               gone,
		ProviderSessionID: "sess-1",
	}})

	if len(result.Outcomes) != 1 {
		t.Fatalf("expected one outcome, got %d", len(result.Outcomes))
	}
	outcome := result.Outcomes[0]
	if outcome.Live {
		t.Error("a task whose directory is gone must not report as live")
	}
	if outcome.Reason == "" {
		t.Error("a refusal must say why")
	}
}

func TestResumeRejectsIncompleteRecord(t *testing.T) {
	spawner := NewSpawner(NewManager(nil), NewWorkspaces())

	result := spawner.Resume(context.Background(), []ResumeRequest{
		{ThreadID: "", Driver: domain.DriverClaude},
		{ThreadID: "thread-b", Driver: ""},
	})

	if len(result.Outcomes) != 2 {
		t.Fatalf("every request must yield an outcome, got %d", len(result.Outcomes))
	}
	for _, outcome := range result.Outcomes {
		if outcome.Live {
			t.Errorf("incomplete record reported live: %+v", outcome)
		}
		if outcome.Reason == "" {
			t.Errorf("incomplete record gave no reason: %+v", outcome)
		}
	}
}

func TestResumeIsIndependentPerTask(t *testing.T) {
	spawner := NewSpawner(NewManager(nil), NewWorkspaces())

	// One bad task must not stop the others from being attempted; each gets its
	// own verdict.
	result := spawner.Resume(context.Background(), []ResumeRequest{
		{ThreadID: "a", Driver: domain.DriverClaude, Cwd: filepath.Join(t.TempDir(), "missing")},
		{ThreadID: "b", Driver: ""},
		{ThreadID: "c", Driver: domain.DriverClaude, Cwd: filepath.Join(t.TempDir(), "also-missing")},
	})

	if len(result.Outcomes) != 3 {
		t.Fatalf("expected 3 outcomes, got %d", len(result.Outcomes))
	}
	for i, outcome := range result.Outcomes {
		if outcome.ThreadID == "" {
			t.Errorf("outcome %d lost its thread id", i)
		}
	}
}

func TestCoordinatorThreadIsPerWorkspace(t *testing.T) {
	// The identity that makes a stored session more than one agent's chat log:
	// each workspace files its orchestrator transcript under its own thread.
	if CoordinatorThreadFor("ws-1") == CoordinatorThreadFor("ws-2") {
		t.Fatal("two workspaces must not share an orchestrator transcript")
	}
	if got := CoordinatorThreadFor(""); got != CoordinatorThreadID {
		t.Errorf("an unbound coordinator should keep the live thread id, got %q", got)
	}
}

type fakeReviveAdapter struct {
	started []domain.SessionStartInput
}

func (f *fakeReviveAdapter) Driver() domain.DriverKind           { return domain.DriverClaude }
func (f *fakeReviveAdapter) Capabilities() provider.Capabilities { return provider.Capabilities{Resume: true} }
func (f *fakeReviveAdapter) StartSession(_ context.Context, in domain.SessionStartInput) (domain.Session, error) {
	f.started = append(f.started, in)
	return domain.Session{
		ThreadID:          in.ThreadID,
		Driver:            domain.DriverClaude,
		ProviderSessionID: in.Resume,
		Cwd:               in.Cwd,
		Model:             in.Model,
	}, nil
}
func (f *fakeReviveAdapter) SendTurn(context.Context, domain.SendTurnInput) error { return nil }
func (f *fakeReviveAdapter) InterruptTurn(context.Context, string) error        { return nil }
func (f *fakeReviveAdapter) RespondToApproval(context.Context, string, string, domain.ApprovalDecision) error {
	return nil
}
func (f *fakeReviveAdapter) RespondToQuestion(context.Context, string, string, []string) error {
	return nil
}
func (f *fakeReviveAdapter) StopSession(context.Context, string) error { return nil }
func (f *fakeReviveAdapter) StopAll(context.Context) error             { return nil }
func (f *fakeReviveAdapter) HasSession(string) bool                    { return false }

type fakeResumeRecorder struct {
	resumeID string
	events   []domain.RuntimeEvent
}

func (r *fakeResumeRecorder) Record(_ string, ev domain.RuntimeEvent) {
	r.events = append(r.events, ev)
}
func (r *fakeResumeRecorder) NoteProviderSession(_, id string) {
	r.resumeID = id
}
func (r *fakeResumeRecorder) ResumeID(string) string {
	return r.resumeID
}

func TestReviveRecoversResumeIDFromRecorderEvenWhenHistoryTrimmed(t *testing.T) {
	mgr := NewManager(nil)
	rec := &fakeResumeRecorder{resumeID: "claude-sess-xyz"}
	mgr.SetRecorder(rec)

	adapter := &fakeReviveAdapter{}
	entry := &record{
		session: domain.Session{
			ThreadID: "th-revive",
			Driver:   domain.DriverClaude,
			Cwd:      t.TempDir(),
			Model:    "claude-sonnet-4-6",
		},
		adapter: adapter,
		input: domain.SessionStartInput{
			ThreadID: "th-revive",
			Cwd:      t.TempDir(),
			Model:    "claude-sonnet-4-6",
		},
	}
	mgr.adapters[adapterKey{driver: domain.DriverClaude, account: domain.DefaultAccountID}] = adapter
	mgr.threads["th-revive"] = entry
	// In-memory history has only user/assistant turns without EventSessionStarted.
	mgr.history["th-revive"] = []domain.RuntimeEvent{
		{Kind: domain.EventUserMessage, Text: "earlier"},
	}

	if err := mgr.revive(context.Background(), "th-revive", entry); err != nil {
		t.Fatalf("revive failed: %v", err)
	}
	if len(adapter.started) != 1 {
		t.Fatalf("started = %d, want 1", len(adapter.started))
	}
	if adapter.started[0].Resume != "claude-sess-xyz" {
		t.Fatalf("Resume = %q, want claude-sess-xyz", adapter.started[0].Resume)
	}
	if got := mgr.takeHandoff("th-revive"); got != "" {
		t.Fatalf("expected no handoff queued when native resume succeeded, got %q", got)
	}
}
