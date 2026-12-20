package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"composer/internal/bots"
	"composer/internal/domain"
	"composer/internal/provider"
	"composer/internal/session"
	"composer/internal/storage/sqlite"
	"composer/internal/updater"
)

type testUpdateDriver struct {
	kind    domain.DriverKind
	adapter *testUpdateAdapter
}

func (d *testUpdateDriver) Kind() domain.DriverKind                  { return d.kind }
func (d *testUpdateDriver) DisplayName() string                      { return string(d.kind) }
func (d *testUpdateDriver) DefaultSettings() domain.ProviderSettings { return domain.ProviderSettings{} }
func (d *testUpdateDriver) Probe(context.Context, domain.ProviderSettings) domain.ProviderSnapshot {
	return domain.ProviderSnapshot{Driver: d.kind, Availability: domain.AvailabilityReady}
}
func (d *testUpdateDriver) NewAdapter(_ domain.ProviderSettings, emit provider.Emitter) (provider.Adapter, error) {
	d.adapter.mu.Lock()
	d.adapter.emit = emit
	d.adapter.mu.Unlock()
	return d.adapter, nil
}

type testUpdateAdapter struct {
	mu       sync.Mutex
	kind     domain.DriverKind
	emit     provider.Emitter
	sessions map[string]domain.Session
	startFn  func(ctx context.Context, in domain.SessionStartInput) (domain.Session, error)
	sendFn   func(ctx context.Context, in domain.SendTurnInput) error
}

func newTestUpdateAdapter() *testUpdateAdapter {
	return &testUpdateAdapter{
		kind:     domain.DriverClaude,
		sessions: make(map[string]domain.Session),
	}
}

func (a *testUpdateAdapter) Driver() domain.DriverKind         { return a.kind }
func (a *testUpdateAdapter) Capabilities() provider.Capabilities { return provider.Capabilities{} }
func (a *testUpdateAdapter) StartSession(ctx context.Context, in domain.SessionStartInput) (domain.Session, error) {
	a.mu.Lock()
	fn := a.startFn
	a.mu.Unlock()
	if fn != nil {
		sess, err := fn(ctx, in)
		if err != nil {
			return domain.Session{}, err
		}
		a.mu.Lock()
		a.sessions[in.ThreadID] = sess
		a.mu.Unlock()
		return sess, nil
	}
	sess := domain.Session{ThreadID: in.ThreadID, Driver: a.kind, Cwd: in.Cwd}
	a.mu.Lock()
	a.sessions[in.ThreadID] = sess
	a.mu.Unlock()
	return sess, nil
}
func (a *testUpdateAdapter) SendTurn(ctx context.Context, in domain.SendTurnInput) error {
	a.mu.Lock()
	fn := a.sendFn
	a.mu.Unlock()
	if fn != nil {
		return fn(ctx, in)
	}
	return nil
}
func (a *testUpdateAdapter) InterruptTurn(context.Context, string) error { return nil }
func (a *testUpdateAdapter) RespondToApproval(context.Context, string, string, domain.ApprovalDecision) error {
	return nil
}
func (a *testUpdateAdapter) RespondToQuestion(context.Context, string, string, []string) error {
	return nil
}
func (a *testUpdateAdapter) StopSession(_ context.Context, threadID string) error {
	a.mu.Lock()
	delete(a.sessions, threadID)
	a.mu.Unlock()
	return nil
}
func (a *testUpdateAdapter) StopAll(context.Context) error {
	a.mu.Lock()
	clear(a.sessions)
	a.mu.Unlock()
	return nil
}
func (a *testUpdateAdapter) HasSession(threadID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.sessions[threadID]
	return ok
}
func (a *testUpdateAdapter) emitEvent(ev domain.RuntimeEvent) {
	a.mu.Lock()
	emit := a.emit
	a.mu.Unlock()
	if emit != nil {
		emit.Emit(ev)
	}
}

type testBotRunner struct {
	handler func(ctx context.Context, req bots.RunRequest) bots.RunResult
}

func (r *testBotRunner) ExecuteBotRun(ctx context.Context, req bots.RunRequest) bots.RunResult {
	if r.handler != nil {
		return r.handler(ctx, req)
	}
	return bots.RunResult{ThreadID: "bot-" + req.RunID, Summary: "done"}
}
func (r *testBotRunner) ResumeInteractiveThread(context.Context, string, string) error { return nil }
func (r *testBotRunner) RespondApproval(context.Context, string, string, string) error { return nil }
func (r *testBotRunner) RespondQuestion(context.Context, string, string, []string) error {
	return nil
}

type emittedEvent struct {
	name string
	data []interface{}
}

type updateTestHarness struct {
	app      *App
	adapter  *testUpdateAdapter
	botEng   *bots.Engine
	botStore *bots.Store
	botRun   *testBotRunner
	installs atomic.Int32
	mu       sync.Mutex
	events   []emittedEvent
}

func newUpdateTestHarness(t *testing.T) *updateTestHarness {
	t.Helper()
	adapter := newTestUpdateAdapter()
	drv := &testUpdateDriver{kind: domain.DriverClaude, adapter: adapter}
	reg := provider.NewRegistry(drv)
	mgr := session.NewManager(reg)

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "update_test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	store := bots.NewStore(db.Raw())
	runner := &testBotRunner{}
	eng := bots.NewEngine(bots.EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
	})
	t.Cleanup(func() { eng.Stop() })

	h := &updateTestHarness{
		adapter:  adapter,
		botEng:   eng,
		botStore: store,
		botRun:   runner,
	}
	app := &App{
		manager: mgr,
		bots:    eng,
		appUpdater: &appUpdaterState{
			client: updater.NewClient("1.0.0"),
			lastStatus: updater.Status{
				CurrentVersion: "1.0.0",
				LatestVersion:  "1.2.3",
				DownloadURL:    "https://example.com/Orchestrator-1.2.3-setup.exe",
				Available:      true,
				Supported:      true,
				IsDevBuild:     false,
			},
			checkedAt:    time.Now(),
			pollInterval: 10 * time.Millisecond,
			idleSettle:   60 * time.Millisecond,
			installFn: func() error {
				h.installs.Add(1)
				return nil
			},
		},
	}
	app.emitHook = func(name string, data ...interface{}) {
		h.mu.Lock()
		h.events = append(h.events, emittedEvent{name: name, data: data})
		h.mu.Unlock()
	}
	h.app = app
	return h
}

func (h *updateTestHarness) waitForInstalls(t *testing.T, want int32, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if h.installs.Load() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d install(s), got %d", want, h.installs.Load())
}

func (h *updateTestHarness) hasProgressError(want string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ev := range h.events {
		if ev.name != appUpdateProgressChannel || len(ev.data) == 0 {
			continue
		}
		if p, ok := ev.data[0].(updater.Progress); ok && p.Stage == "error" && p.Error == want {
			return true
		}
	}
	return false
}

func (h *updateTestHarness) queuedEventCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, ev := range h.events {
		if ev.name == appUpdateQueuedChannel {
			n++
		}
	}
	return n
}

func TestQueueAppUpdate_InstallsImmediatelyWhenIdle(t *testing.T) {
	h := newUpdateTestHarness(t)
	res, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	if res.State != "installing" || res.Version != "1.2.3" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if h.installs.Load() != 1 {
		t.Fatalf("expected 1 install, got %d", h.installs.Load())
	}
	if h.app.IsAppUpdateQueued() {
		t.Fatal("expected not queued after immediate install")
	}
}

func TestQueueAppUpdate_QueuesWhileInteractiveAgentRunning(t *testing.T) {
	h := newUpdateTestHarness(t)
	ctx := context.Background()
	if _, err := h.app.manager.Start(ctx, domain.DriverClaude, domain.SessionStartInput{ThreadID: "agent-1"}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	h.adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnStarted, ThreadID: "agent-1", TurnID: "t1"})

	res, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	if res.State != "queued" || res.ActiveWork.ActiveAgents != 1 || res.ActiveWork.Summary != "1 agent" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if h.installs.Load() != 0 {
		t.Fatal("expected update not to install while agent is running")
	}

	h.adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnCompleted, ThreadID: "agent-1", TurnID: "t1"})
	h.waitForInstalls(t, 1, 500*time.Millisecond)
	if h.botEng.UpdateDraining() {
		t.Fatal("expected draining cleared after install returns without exiting")
	}
}

func TestQueueAppUpdate_QueuesWhileSessionStartingOrSending(t *testing.T) {
	h := newUpdateTestHarness(t)
	enteredStart := make(chan struct{})
	releaseStart := make(chan struct{})
	h.adapter.startFn = func(ctx context.Context, in domain.SessionStartInput) (domain.Session, error) {
		close(enteredStart)
		<-releaseStart
		return domain.Session{ThreadID: in.ThreadID, Driver: domain.DriverClaude}, nil
	}

	startDone := make(chan error, 1)
	go func() {
		_, err := h.app.manager.Start(context.Background(), domain.DriverClaude, domain.SessionStartInput{ThreadID: "agent-start"})
		startDone <- err
	}()
	<-enteredStart

	res, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("RequestAppUpdate during StartSession: %v", err)
	}
	if res.State != "queued" || res.ActiveWork.ActiveAgents != 1 {
		t.Fatalf("expected queued with 1 active agent during StartSession, got %+v", res)
	}

	close(releaseStart)
	if err := <-startDone; err != nil {
		t.Fatalf("Start: %v", err)
	}

	// SendTurn pending window also keeps the update queued until completed.
	if err := h.app.manager.Send(context.Background(), domain.SendTurnInput{ThreadID: "agent-start", TurnID: "t1", Text: "hi"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if h.installs.Load() != 0 {
		t.Fatal("expected update to remain queued while SendTurn is pending")
	}

	h.adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnStarted, ThreadID: "agent-start", TurnID: "t1"})
	h.adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnCompleted, ThreadID: "agent-start", TurnID: "t1"})
	h.waitForInstalls(t, 1, 500*time.Millisecond)
}

func TestQueueAppUpdate_QueuesWhileBotRunningAndBlocksAutoTriggers(t *testing.T) {
	h := newUpdateTestHarness(t)
	started := make(chan struct{})
	release := make(chan struct{})
	h.botRun.handler = func(ctx context.Context, req bots.RunRequest) bots.RunResult {
		close(started)
		<-release
		return bots.RunResult{ThreadID: "bot-" + req.RunID, Summary: "done"}
	}

	ctx := context.Background()
	bot, err := h.botEng.CreateOrUpdateBot(ctx, bots.Bot{
		Name:           "Worker Bot",
		Kind:           bots.KindGeneral,
		SystemPrompt:   "work",
		Enabled:        true,
		MaxRunsPerHour: 10,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	if _, err := h.botEng.TriggerRun(ctx, bot.ID, bots.OriginPerson, "do work"); err != nil {
		t.Fatalf("trigger run: %v", err)
	}
	<-started

	res, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	if res.State != "queued" || res.ActiveWork.ActiveBots != 1 || res.ActiveWork.Summary != "1 bot" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !h.botEng.UpdateDraining() {
		t.Fatal("expected bots update draining enabled while update queued")
	}
	if _, err := h.botEng.TriggerRun(ctx, bot.ID, bots.OriginSmartIdle, "auto"); !errors.Is(err, bots.ErrUpdateDraining) {
		t.Fatalf("expected ErrUpdateDraining while queued, got %v", err)
	}

	close(release)
	h.waitForInstalls(t, 1, 500*time.Millisecond)
}

func TestQueueAppUpdate_WaitsForBotSetupChatAndActiveOps(t *testing.T) {
	h := newUpdateTestHarness(t)
	ctx := context.Background()

	// Bot setup thread uses "bot-setup-" prefix and must NOT be skipped as a bot run thread.
	if _, err := h.app.manager.Start(ctx, domain.DriverClaude, domain.SessionStartInput{ThreadID: "bot-setup-1"}); err != nil {
		t.Fatalf("Start bot-setup-1: %v", err)
	}
	h.adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnStarted, ThreadID: "bot-setup-1", TurnID: "t1"})

	doneOp := h.app.beginActiveOp()
	res, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	if res.State != "queued" || res.ActiveWork.ActiveAgents != 1 || res.ActiveWork.ActiveOps != 1 || res.ActiveWork.Summary != "1 agent and 1 task" {
		t.Fatalf("unexpected result: %+v", res)
	}

	// Finish bot-setup turn; activeOp still keeps update queued.
	h.adapter.emitEvent(domain.RuntimeEvent{Kind: domain.EventTurnCompleted, ThreadID: "bot-setup-1", TurnID: "t1"})
	time.Sleep(100 * time.Millisecond)
	if h.installs.Load() != 0 {
		t.Fatal("expected update to stay queued while activeOp is in flight")
	}

	doneOp()
	h.waitForInstalls(t, 1, 500*time.Millisecond)
}

func TestQueueAppUpdate_ResetsSettleTimerWhenNewWorkStarts(t *testing.T) {
	h := newUpdateTestHarness(t)
	h.app.appUpdater.mu.Lock()
	h.app.appUpdater.pollInterval = 10 * time.Millisecond
	h.app.appUpdater.idleSettle = 120 * time.Millisecond
	h.app.appUpdater.mu.Unlock()

	done1 := h.app.beginActiveOp()
	if _, err := h.app.RequestAppUpdate(); err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	done1()

	// Wait partway through idleSettle, then start new work before settle completes.
	time.Sleep(55 * time.Millisecond)
	done2 := h.app.beginActiveOp()
	time.Sleep(100 * time.Millisecond)
	if h.installs.Load() != 0 {
		t.Fatal("expected settle timer reset when new work started")
	}

	done2()
	// Shortly after done2 finishes, settle timer must still be running.
	time.Sleep(50 * time.Millisecond)
	if h.installs.Load() != 0 {
		t.Fatal("expected full idleSettle after second op finishes")
	}
	h.waitForInstalls(t, 1, 500*time.Millisecond)
}

func TestQueueAppUpdate_CancelReleasesDrainingAndPreventsInstall(t *testing.T) {
	h := newUpdateTestHarness(t)
	doneOp := h.app.beginActiveOp()
	res, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	if res.State != "queued" || !h.botEng.UpdateDraining() {
		t.Fatalf("expected queued and draining, got %+v draining=%v", res, h.botEng.UpdateDraining())
	}

	h.app.CancelQueuedAppUpdate()
	if h.app.IsAppUpdateQueued() || h.botEng.UpdateDraining() {
		t.Fatal("expected cancel to clear queued and draining flags")
	}
	doneOp()
	time.Sleep(140 * time.Millisecond)
	if h.installs.Load() != 0 {
		t.Fatalf("expected 0 installs after cancel, got %d", h.installs.Load())
	}
}

func TestQueueAppUpdate_CancelAndRequeueNoStaleWatcherRace(t *testing.T) {
	h := newUpdateTestHarness(t)
	h.app.appUpdater.mu.Lock()
	h.app.appUpdater.pollInterval = 10 * time.Millisecond
	h.app.appUpdater.idleSettle = 80 * time.Millisecond
	h.app.appUpdater.mu.Unlock()

	doneOp := h.app.beginActiveOp()
	if _, err := h.app.RequestAppUpdate(); err != nil {
		t.Fatalf("first RequestAppUpdate: %v", err)
	}
	h.app.CancelQueuedAppUpdate()

	if _, err := h.app.RequestAppUpdate(); err != nil {
		t.Fatalf("second RequestAppUpdate: %v", err)
	}
	// Cancel again after requeue; neither watcher may install.
	h.app.CancelQueuedAppUpdate()
	doneOp()
	time.Sleep(160 * time.Millisecond)
	if h.installs.Load() != 0 {
		t.Fatalf("expected no stale watcher install, got %d", h.installs.Load())
	}

	// Requeue again and let only the current generation install once.
	doneOp2 := h.app.beginActiveOp()
	if _, err := h.app.RequestAppUpdate(); err != nil {
		t.Fatalf("third RequestAppUpdate: %v", err)
	}
	doneOp2()
	h.waitForInstalls(t, 1, 500*time.Millisecond)
	time.Sleep(120 * time.Millisecond)
	if h.installs.Load() != 1 {
		t.Fatalf("expected exactly 1 install across cancel/requeue, got %d", h.installs.Load())
	}
}

func TestQueueAppUpdate_IdempotentWhenAlreadyQueued(t *testing.T) {
	h := newUpdateTestHarness(t)
	doneOp := h.app.beginActiveOp()
	defer doneOp()

	res1, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("first RequestAppUpdate: %v", err)
	}
	h.app.appUpdater.mu.Lock()
	gen1 := h.app.appUpdater.queueGen
	h.app.appUpdater.mu.Unlock()

	res2, err := h.app.RequestAppUpdate()
	if err != nil {
		t.Fatalf("second RequestAppUpdate: %v", err)
	}
	h.app.appUpdater.mu.Lock()
	gen2 := h.app.appUpdater.queueGen
	h.app.appUpdater.mu.Unlock()

	if res1.State != "queued" || res2.State != "queued" || gen1 != gen2 {
		t.Fatalf("expected idempotent queue without bumping generation: res1=%+v res2=%+v gen1=%d gen2=%d", res1, res2, gen1, gen2)
	}
	if h.queuedEventCount() < 2 {
		t.Fatalf("expected update-queued event emitted on idempotent call, got %d", h.queuedEventCount())
	}
}

func TestQueueAppUpdate_InstallFailureClearsDrainingAndEmitsError(t *testing.T) {
	h := newUpdateTestHarness(t)
	installErr := errors.New("installer boom")
	h.app.appUpdater.mu.Lock()
	h.app.appUpdater.installFn = func() error {
		return installErr
	}
	h.app.appUpdater.mu.Unlock()

	doneOp := h.app.beginActiveOp()
	if _, err := h.app.RequestAppUpdate(); err != nil {
		t.Fatalf("RequestAppUpdate: %v", err)
	}
	if !h.botEng.UpdateDraining() {
		t.Fatal("expected draining=true while queued")
	}
	doneOp()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if h.hasProgressError(installErr.Error()) && !h.botEng.UpdateDraining() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected error progress event and draining cleared after install failure (draining=%v)", h.botEng.UpdateDraining())
}

func TestQueueAppUpdate_DevBuildRejected(t *testing.T) {
	h := newUpdateTestHarness(t)
	h.app.appUpdater.mu.Lock()
	h.app.appUpdater.client = updater.NewClient("dev")
	h.app.appUpdater.lastStatus = updater.Status{
		CurrentVersion: "dev",
		IsDevBuild:     true,
		Available:      false,
	}
	h.app.appUpdater.mu.Unlock()

	if _, err := h.app.RequestAppUpdate(); !errors.Is(err, updater.ErrDevBuild) {
		t.Fatalf("expected ErrDevBuild, got %v", err)
	}
}

func TestBeforeClose_KeepsAliveWhileUpdateQueued(t *testing.T) {
	h := newUpdateTestHarness(t)
	prevHide := hideWindow
	var hidden atomic.Bool
	hideWindow = func(context.Context) { hidden.Store(true) }
	t.Cleanup(func() { hideWindow = prevHide })

	h.app.appUpdater.mu.Lock()
	h.app.appUpdater.queued = true
	h.app.appUpdater.mu.Unlock()

	if !h.app.beforeClose(context.Background()) {
		t.Fatal("expected beforeClose to return true while update is queued")
	}
	if !hidden.Load() {
		t.Fatal("expected hideWindow called when update is queued")
	}

	h.app.appUpdater.mu.Lock()
	h.app.appUpdater.exitingUpdate = true
	h.app.appUpdater.mu.Unlock()
	if h.app.beforeClose(context.Background()) {
		t.Fatal("expected beforeClose to return false when exitingUpdate is true")
	}
}
