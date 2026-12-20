package session

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"composer/internal/domain"
	"composer/internal/provider"
)

type fakeTurnDriver struct {
	kind    domain.DriverKind
	adapter *fakeTurnAdapter
}

func (d *fakeTurnDriver) Kind() domain.DriverKind                     { return d.kind }
func (d *fakeTurnDriver) DisplayName() string                         { return string(d.kind) }
func (d *fakeTurnDriver) DefaultSettings() domain.ProviderSettings    { return domain.ProviderSettings{} }
func (d *fakeTurnDriver) Probe(context.Context, domain.ProviderSettings) domain.ProviderSnapshot {
	return domain.ProviderSnapshot{Driver: d.kind, Availability: domain.AvailabilityReady}
}
func (d *fakeTurnDriver) NewAdapter(_ domain.ProviderSettings, emit provider.Emitter) (provider.Adapter, error) {
	d.adapter.mu.Lock()
	d.adapter.emit = emit
	d.adapter.mu.Unlock()
	return d.adapter, nil
}

type fakeTurnAdapter struct {
	mu          sync.Mutex
	kind        domain.DriverKind
	emit        provider.Emitter
	sessions    map[string]domain.Session
	startFn     func(ctx context.Context, in domain.SessionStartInput, emit provider.Emitter) (domain.Session, error)
	sendFn      func(ctx context.Context, in domain.SendTurnInput, emit provider.Emitter) error
}

func newFakeTurnAdapter(kind domain.DriverKind) *fakeTurnAdapter {
	return &fakeTurnAdapter{
		kind:     kind,
		sessions: make(map[string]domain.Session),
	}
}

func (a *fakeTurnAdapter) Driver() domain.DriverKind { return a.kind }
func (a *fakeTurnAdapter) Capabilities() provider.Capabilities {
	return provider.Capabilities{}
}

func (a *fakeTurnAdapter) StartSession(ctx context.Context, in domain.SessionStartInput) (domain.Session, error) {
	a.mu.Lock()
	fn := a.startFn
	emit := a.emit
	a.mu.Unlock()

	if fn != nil {
		sess, err := fn(ctx, in, emit)
		if err != nil {
			return domain.Session{}, err
		}
		a.mu.Lock()
		a.sessions[in.ThreadID] = sess
		a.mu.Unlock()
		return sess, nil
	}
	sess := domain.Session{ThreadID: in.ThreadID, Driver: a.kind, Cwd: in.Cwd, Model: in.Model}
	a.mu.Lock()
	a.sessions[in.ThreadID] = sess
	a.mu.Unlock()
	return sess, nil
}

func (a *fakeTurnAdapter) SendTurn(ctx context.Context, in domain.SendTurnInput) error {
	a.mu.Lock()
	fn := a.sendFn
	emit := a.emit
	a.mu.Unlock()
	if fn != nil {
		return fn(ctx, in, emit)
	}
	return nil
}

func (a *fakeTurnAdapter) InterruptTurn(context.Context, string) error { return nil }
func (a *fakeTurnAdapter) RespondToApproval(context.Context, string, string, domain.ApprovalDecision) error {
	return nil
}
func (a *fakeTurnAdapter) RespondToQuestion(context.Context, string, string, []string) error {
	return nil
}
func (a *fakeTurnAdapter) StopSession(_ context.Context, threadID string) error {
	a.mu.Lock()
	delete(a.sessions, threadID)
	a.mu.Unlock()
	return nil
}
func (a *fakeTurnAdapter) StopAll(context.Context) error {
	a.mu.Lock()
	clear(a.sessions)
	a.mu.Unlock()
	return nil
}
func (a *fakeTurnAdapter) HasSession(threadID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.sessions[threadID]
	return ok
}

func (a *fakeTurnAdapter) emitEvent(ev domain.RuntimeEvent) {
	a.mu.Lock()
	emit := a.emit
	a.mu.Unlock()
	if emit != nil {
		emit.Emit(ev)
	}
}

func newTestManager(adapter *fakeTurnAdapter) *Manager {
	drv := &fakeTurnDriver{kind: adapter.kind, adapter: adapter}
	reg := provider.NewRegistry(drv)
	return NewManager(reg)
}

func TestTurnInProgress_StartInFlight(t *testing.T) {
	adapter := newFakeTurnAdapter(domain.DriverClaude)
	entered := make(chan struct{})
	release := make(chan struct{})
	adapter.startFn = func(ctx context.Context, in domain.SessionStartInput, _ provider.Emitter) (domain.Session, error) {
		close(entered)
		<-release
		return domain.Session{ThreadID: in.ThreadID, Driver: domain.DriverClaude}, nil
	}

	mgr := newTestManager(adapter)
	done := make(chan error, 1)
	go func() {
		_, err := mgr.Start(context.Background(), domain.DriverClaude, domain.SessionStartInput{ThreadID: "t-start"})
		done <- err
	}()

	<-entered
	if !mgr.TurnInProgress("t-start") {
		t.Fatal("expected TurnInProgress=true while StartSession is blocked")
	}
	if ids := mgr.ActiveThreadIDs(); !slices.Contains(ids, "t-start") {
		t.Fatalf("expected ActiveThreadIDs to contain t-start, got %v", ids)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	if mgr.TurnInProgress("t-start") {
		t.Fatal("expected TurnInProgress=false after Start returns without a turn")
	}
	if ids := mgr.ActiveThreadIDs(); len(ids) != 0 {
		t.Fatalf("expected no ActiveThreadIDs after Start returns, got %v", ids)
	}
}

func TestTurnInProgress_PendingTurnLifecycle(t *testing.T) {
	adapter := newFakeTurnAdapter(domain.DriverClaude)
	mgr := newTestManager(adapter)
	ctx := context.Background()

	if _, err := mgr.Start(ctx, domain.DriverClaude, domain.SessionStartInput{ThreadID: "t-1"}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// SendTurn returns nil before EventTurnStarted arrives.
	if err := mgr.Send(ctx, domain.SendTurnInput{ThreadID: "t-1", TurnID: "turn-1", Text: "hi"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=true during pendingTurn window")
	}
	if ids := mgr.ActiveThreadIDs(); !slices.Contains(ids, "t-1") {
		t.Fatalf("expected ActiveThreadIDs to contain t-1 during pendingTurn, got %v", ids)
	}

	// EventTurnStarted clears pendingTurn, history keeps TurnInProgress=true.
	adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnStarted, ThreadID: "t-1", TurnID: "turn-1"})
	mgr.mu.RLock()
	_, stillPending := mgr.pendingTurn["t-1"]
	mgr.mu.RUnlock()
	if stillPending {
		t.Fatal("expected pendingTurn cleared on EventTurnStarted")
	}
	if !mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=true after EventTurnStarted")
	}

	// EventTurnCompleted ends turn.
	adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnCompleted, ThreadID: "t-1", TurnID: "turn-1"})
	if mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=false after EventTurnCompleted")
	}

	// Second turn: EventTurnFailed ends turn.
	if err := mgr.Send(ctx, domain.SendTurnInput{ThreadID: "t-1", TurnID: "turn-2", Text: "hi again"}); err != nil {
		t.Fatalf("Send 2: %v", err)
	}
	if !mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=true for turn-2")
	}
	adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnFailed, ThreadID: "t-1", TurnID: "turn-2", Error: "boom"})
	if mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=false after EventTurnFailed")
	}

	// Third turn: Stop clears pendingTurn and TurnInProgress.
	if err := mgr.Send(ctx, domain.SendTurnInput{ThreadID: "t-1", TurnID: "turn-3", Text: "hi 3"}); err != nil {
		t.Fatalf("Send 3: %v", err)
	}
	if !mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=true for turn-3")
	}
	if err := mgr.Stop(ctx, "t-1"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if mgr.TurnInProgress("t-1") {
		t.Fatal("expected TurnInProgress=false after Stop")
	}
	mgr.mu.RLock()
	_, stillPending = mgr.pendingTurn["t-1"]
	_, stillInFlight := mgr.inFlight["t-1"]
	mgr.mu.RUnlock()
	if stillPending || stillInFlight {
		t.Fatalf("expected pendingTurn and inFlight cleared on Stop, pending=%v inFlight=%v", stillPending, stillInFlight)
	}
}

func TestTurnInProgress_SyncTurnDoesNotLeaveStalePending(t *testing.T) {
	adapter := newFakeTurnAdapter(domain.DriverClaude)
	adapter.sendFn = func(ctx context.Context, in domain.SendTurnInput, emit provider.Emitter) error {
		emit.Emit(domain.RuntimeEvent{Kind: domain.EventTurnStarted, ThreadID: in.ThreadID, TurnID: in.TurnID})
		emit.Emit(domain.RuntimeEvent{Kind: domain.EventTurnCompleted, ThreadID: in.ThreadID, TurnID: in.TurnID})
		return nil
	}

	mgr := newTestManager(adapter)
	ctx := context.Background()
	if _, err := mgr.Start(ctx, domain.DriverClaude, domain.SessionStartInput{ThreadID: "t-sync"}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := mgr.Send(ctx, domain.SendTurnInput{ThreadID: "t-sync", TurnID: "turn-sync", Text: "fast"}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if mgr.TurnInProgress("t-sync") {
		t.Fatal("expected TurnInProgress=false after synchronous start+complete")
	}
	mgr.mu.RLock()
	_, stillPending := mgr.pendingTurn["t-sync"]
	mgr.mu.RUnlock()
	if stillPending {
		t.Fatal("expected no stale pendingTurn after synchronous SendTurn")
	}
}

func TestTurnInProgress_SendErrorClearsPending(t *testing.T) {
	adapter := newFakeTurnAdapter(domain.DriverClaude)
	sendErr := errors.New("write failed")
	adapter.sendFn = func(ctx context.Context, in domain.SendTurnInput, emit provider.Emitter) error {
		return sendErr
	}

	mgr := newTestManager(adapter)
	ctx := context.Background()
	if _, err := mgr.Start(ctx, domain.DriverClaude, domain.SessionStartInput{ThreadID: "t-err"}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	err := mgr.Send(ctx, domain.SendTurnInput{ThreadID: "t-err", TurnID: "turn-err", Text: "fail"})
	if !errors.Is(err, sendErr) {
		t.Fatalf("expected %v, got %v", sendErr, err)
	}
	if mgr.TurnInProgress("t-err") {
		t.Fatal("expected TurnInProgress=false after SendTurn error")
	}
	mgr.mu.RLock()
	_, stillPending := mgr.pendingTurn["t-err"]
	mgr.mu.RUnlock()
	if stillPending {
		t.Fatal("expected pendingTurn cleared after SendTurn error")
	}
}
