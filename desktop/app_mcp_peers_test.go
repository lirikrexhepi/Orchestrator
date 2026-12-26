package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/mcp"
	"composer/internal/peers"
	"composer/internal/projects"
	"composer/internal/provider"
	"composer/internal/remote"
	"composer/internal/session"
)

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func makePeerTestApp(t *testing.T, name string, readyDrivers ...domain.DriverKind) (*App, map[domain.DriverKind]*testFakeAdapter) {
	t.Helper()
	dir := t.TempDir()
	adapters := make(map[domain.DriverKind]*testFakeAdapter)
	var drvs []provider.Driver
	for _, kind := range readyDrivers {
		ad := &testFakeAdapter{}
		adapters[kind] = ad
		drvs = append(drvs, &testFakeDriver{kind: kind, adapter: ad})
	}
	reg := provider.NewRegistry(drvs...)
	if len(drvs) > 0 {
		reg.Probe(context.Background(), true)
	}
	mgr := session.NewManager(reg)
	ws := session.NewWorkspaces()
	coord := session.NewCoordinator(mgr)
	spawner := session.NewSpawner(mgr, ws)
	ctor := session.NewConstructor(mgr, coord, spawner, ws)
	projStore := projects.New(dir)

	srv := remote.NewServer(0, mgr, coord, ctor, spawner, projStore, nil, nil)
	srv.SetDisableTunnel(true)
	srv.SetStoragePath(filepath.Join(dir, "remote_auth.json"))

	idStore := peers.LoadIdentity(dir)
	if _, err := idStore.Rename(name); err != nil {
		t.Fatal(err)
	}
	peerStore := peers.NewStore(dir)
	peerMgr := peers.NewManager(idStore, peerStore)

	app := &App{
		ctx:            context.Background(),
		registry:       reg,
		manager:        mgr,
		workspaces:     ws,
		coordinator:    coord,
		spawner:        spawner,
		orchestrator:   ctor,
		projects:       projStore,
		remoteServer:   srv,
		deviceIdentity: idStore,
		peerStore:      peerStore,
		peerManager:    peerMgr,
		peerState:      newPeerState(),
		headless:       true,
		emitHook:       func(string, ...interface{}) {},
	}
	peerMgr.SetCallbacks(app.onRemotePeerEvents, func() {})
	srv.SetHooks(remote.Hooks{
		Identity: func() remote.IdentityInfo {
			info := app.remoteIdentityInfo()
			if srv.TLSPort() > 0 {
				info.Routes = []remote.PeerRoute{
					{Kind: "lan_tls", URL: fmt.Sprintf("https://127.0.0.1:%d", srv.TLSPort())},
				}
			}
			return info
		},
		DeviceStatus:      app.remoteDeviceStatus,
		UpdateDevicePrefs: app.remoteUpdateDevicePrefs,
		Providers: func(refresh bool) []domain.ProviderSnapshot {
			if refresh {
				reg.Probe(context.Background(), true)
			}
			return reg.Snapshots()
		},
		WorktreeProbe:     app.remoteWorktreeProbe,
		SyncWorktree:      app.remoteSyncWorktree,
		PeerMCP: remote.PeerMCPHooks{
			Delegate: app.remotePeerMCPDelegate,
			ListThreads: func(ctx context.Context, limit int) (any, error) {
				return (&appMCPBackend{app: app}).ListThreads(ctx, limit)
			},
			SearchThreads: func(ctx context.Context, query, cwd string, limit int) (any, error) {
				return (&appMCPBackend{app: app}).SearchThreads(ctx, query, cwd, limit)
			},
			ReadThread: func(ctx context.Context, threadID, view string, limit, maxChars int) (any, error) {
				return (&appMCPBackend{app: app}).ReadThread(ctx, threadID, view, limit, maxChars)
			},
			SendToThread: func(ctx context.Context, callerThreadID, targetThreadID, message string) error {
				return (&appMCPBackend{app: app}).SendToThread(ctx, callerThreadID, targetThreadID, message)
			},
			StopThread: func(ctx context.Context, callerThreadID, targetThreadID string, interruptOnly bool) error {
				return (&appMCPBackend{app: app}).StopThread(ctx, callerThreadID, targetThreadID, interruptOnly)
			},
		},
	})

	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("start %s server: %v", name, err)
	}
	peerMgr.Start(context.Background())

	t.Cleanup(func() {
		peerMgr.Stop()
		srv.Stop()
	})
	return app, adapters
}

func linkLaptopToPC(t *testing.T, laptop, pc *App) {
	t.Helper()
	pcID := pc.deviceIdentity.Get()
	token := remote.GenerateToken()
	pc.remoteServer.Auth().RegisterClientWithToken(laptop.deviceIdentity.Get().ID, "Laptop", "windows", remote.ClientDesktop, remote.ScopeFull, token)

	err := laptop.peerManager.UpsertPeer(peers.PeerRecord{
		ID:   pcID.ID,
		Name: pcID.Name,
		OS:   pcID.OS,
		Routes: []remote.PeerRoute{
			{Kind: "lan_tls", URL: fmt.Sprintf("https://127.0.0.1:%d", pc.remoteServer.TLSPort())},
		},
		TLSFingerprint:       pc.remoteServer.TLSFingerprint(),
		Token:                token,
		Scope:                remote.ScopeFull,
		Enabled:              true,
		AcceptingDelegations: true,
		ProtocolVersion:      remote.CurrentProtocolVersion,
		Capabilities:         remote.DefaultCapabilities,
		AddedAt:              time.Now().UnixMilli(),
	})
	if err != nil {
		t.Fatalf("UpsertPeer: %v", err)
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if laptop.peerManager.IsOnline(pcID.ID) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("laptop did not connect to PC within timeout")
}

func TestEnsureDriverReadyLocallySelfCorrecting(t *testing.T) {
	laptop, _ := makePeerTestApp(t, "Laptop", domain.DriverOpenCode)
	pc, _ := makePeerTestApp(t, "Desktop PC", domain.DriverClaude)
	linkLaptopToPC(t, laptop, pc)

	// Wait briefly for cached provider snapshots from PC sync.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		peersList := laptop.peerManager.ListPeers()
		if len(peersList) == 1 && len(peersList[0].Providers) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	err := laptop.ensureDriverReadyLocally(domain.DriverClaude)
	if err == nil {
		t.Fatal("expected error when claude is missing locally")
	}
	msg := err.Error()
	for _, want := range []string{"claude", "opencode", "Desktop PC"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error missing %q: %s", want, msg)
		}
	}
}

func TestDelegateTaskRemoteOfflineError(t *testing.T) {
	laptop, _ := makePeerTestApp(t, "Laptop", domain.DriverClaude)
	if err := laptop.peerStore.Upsert(peers.PeerRecord{
		ID:                   "offline-pc",
		Name:                 "Offline PC",
		OS:                   "windows",
		Scope:                remote.ScopeFull,
		Enabled:              true,
		AcceptingDelegations: true,
	}); err != nil {
		t.Fatal(err)
	}
	backend := &appMCPBackend{app: laptop}
	_, err := backend.DelegateTaskRemote(context.Background(), mcp.CallerScope{ThreadID: "t1"}, "Offline PC", false, mcp.DelegateRequest{
		CallerThreadID: "t1",
		Title:          "Run tests",
		Prompt:         "go test ./...",
		Driver:         domain.DriverClaude,
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "offline") {
		t.Fatalf("expected offline error, got: %v", err)
	}
}

func TestRemotePeerMCPDelegateIdempotency(t *testing.T) {
	pc, adapters := makePeerTestApp(t, "Desktop PC", domain.DriverClaude)
	dir := t.TempDir()
	req := remote.PeerDelegateRequest{
		IdempotencyKey: "dedup-key-123",
		CallerHostID:   "laptop-1",
		CallerThreadID: "parent-1",
		Title:          "Build check",
		Prompt:         "run build",
		Driver:         domain.DriverClaude,
		Cwd:            dir,
	}
	r1, err := pc.remotePeerMCPDelegate(context.Background(), req, remote.ScopeFull)
	if err != nil {
		t.Fatalf("first delegate failed: %v", err)
	}
	r2, err := pc.remotePeerMCPDelegate(context.Background(), req, remote.ScopeFull)
	if err != nil {
		t.Fatalf("second delegate failed: %v", err)
	}
	if r1.ThreadID != r2.ThreadID {
		t.Fatalf("expected deduplicated threadId %q, got %q", r1.ThreadID, r2.ThreadID)
	}
	adapters[domain.DriverClaude].mu.Lock()
	count := len(adapters[domain.DriverClaude].started)
	adapters[domain.DriverClaude].mu.Unlock()
	if count != 1 {
		t.Fatalf("expected exactly 1 spawned session, got %d", count)
	}
}

func TestPeerMCPEndToEndSyncOffloadAndBridge(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	bareDir := filepath.Join(root, "origin.git")
	laptopRepo := filepath.Join(root, "laptop-repo")
	pcRepo := filepath.Join(root, "pc-repo")

	runTestGit(t, root, "init", "--bare", bareDir)
	runTestGit(t, root, "clone", bareDir, laptopRepo)
	runTestGit(t, laptopRepo, "config", "user.email", "dev@example.com")
	runTestGit(t, laptopRepo, "config", "user.name", "Dev")
	if err := os.WriteFile(filepath.Join(laptopRepo, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, laptopRepo, "add", ".")
	runTestGit(t, laptopRepo, "commit", "-m", "init")
	branch := runTestGit(t, laptopRepo, "rev-parse", "--abbrev-ref", "HEAD")
	runTestGit(t, laptopRepo, "push", "-u", "origin", branch)

	runTestGit(t, root, "clone", bareDir, pcRepo)
	runTestGit(t, pcRepo, "config", "user.email", "dev@example.com")
	runTestGit(t, pcRepo, "config", "user.name", "Dev")

	// Dirty changes on laptop that have NOT been pushed.
	if err := os.WriteFile(filepath.Join(laptopRepo, "app.txt"), []byte("v2-dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(laptopRepo, "extra.txt"), []byte("new-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	laptop, _ := makePeerTestApp(t, "Laptop", domain.DriverOpenCode)
	pc, pcAdapters := makePeerTestApp(t, "Desktop PC", domain.DriverClaude)
	if _, err := pc.projects.Add(pcRepo, true); err != nil {
		t.Fatalf("pc.projects.Add: %v", err)
	}
	linkLaptopToPC(t, laptop, pc)

	// Wait for provider cache sync on laptop.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		p := laptop.peerManager.ListPeers()
		if len(p) == 1 && len(p[0].Providers) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	parentThreadID := "parent-laptop-1"
	backendA := &appMCPBackend{app: laptop}
	res, err := backendA.DelegateTaskRemote(ctx, mcp.CallerScope{
		ThreadID: parentThreadID,
		Driver:   domain.DriverOpenCode,
		Cwd:      laptopRepo,
	}, "Desktop PC", true, mcp.DelegateRequest{
		CallerThreadID: parentThreadID,
		Title:          "Run tests on PC",
		Prompt:         "Run go test",
		Driver:         domain.DriverClaude,
		Cwd:            laptopRepo,
		Permission:     domain.PermissionDefault,
	})
	if err != nil {
		t.Fatalf("DelegateTaskRemote: %v", err)
	}

	// Verify session spawned on PC inside isolated worktree with OriginHostID stamped.
	claudePC := pcAdapters[domain.DriverClaude]
	claudePC.mu.Lock()
	if len(claudePC.started) != 1 {
		claudePC.mu.Unlock()
		t.Fatalf("expected 1 session on PC, got %d", len(claudePC.started))
	}
	started := claudePC.started[0]
	emitter := claudePC.emit
	claudePC.mu.Unlock()

	if started.OriginHostID != laptop.deviceIdentity.Get().ID {
		t.Fatalf("expected OriginHostID %q, got %q", laptop.deviceIdentity.Get().ID, started.OriginHostID)
	}
	if strings.EqualFold(filepath.Clean(started.Cwd), filepath.Clean(pcRepo)) {
		t.Fatalf("offload ran in PC main repo instead of isolated worktree: %s", started.Cwd)
	}
	gotApp, err := os.ReadFile(filepath.Join(started.Cwd, "app.txt"))
	if err != nil || strings.ReplaceAll(string(gotApp), "\r\n", "\n") != "v2-dirty\n" {
		t.Fatalf("offload worktree app.txt mismatch: got %q err=%v", string(gotApp), err)
	}
	gotExtra, err := os.ReadFile(filepath.Join(started.Cwd, "extra.txt"))
	if err != nil || strings.ReplaceAll(string(gotExtra), "\r\n", "\n") != "new-file\n" {
		t.Fatalf("offload worktree extra.txt mismatch: got %q err=%v", string(gotExtra), err)
	}
	if status := runTestGit(t, pcRepo, "status", "--porcelain"); status != "" {
		t.Fatalf("PC main repo was modified: %q", status)
	}

	// Emit child events on PC and verify they bridge back into Laptop's parent thread.
	emitter.Emit(domain.RuntimeEvent{
		Kind:     domain.EventAgentMessage,
		ThreadID: res.ThreadID,
		ItemID:   "msg-1",
		Text:     "All 42 tests passed on PC",
		At:       time.Now().UnixMilli(),
	})
	emitter.Emit(domain.RuntimeEvent{
		Kind:     domain.EventTurnCompleted,
		ThreadID: res.ThreadID,
		At:       time.Now().UnixMilli(),
	})

	bridgeDeadline := time.Now().Add(8 * time.Second)
	gotSubMsg := false
	gotToolDone := false
	for time.Now().Before(bridgeDeadline) {
		for _, ev := range laptop.manager.History(parentThreadID) {
			if ev.Kind == domain.EventSubagentMessage && strings.Contains(ev.Text, "All 42 tests passed on PC") {
				gotSubMsg = true
			}
			if ev.Kind == domain.EventToolResult && ev.ParentToolID == res.ThreadID && ev.Tool != nil && ev.Tool.Status == domain.ToolCompleted {
				gotToolDone = true
			}
		}
		if gotSubMsg && gotToolDone {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !gotSubMsg || !gotToolDone {
		t.Fatalf("expected bridged child events on parent (subMsg=%v, toolDone=%v)", gotSubMsg, gotToolDone)
	}

	// Verify ReadThreadOnDevice auto-routes by threadID alone (empty device).
	readRes, err := backendA.ReadThreadOnDevice(ctx, "", res.ThreadID, "messages", 10, 4000)
	if err != nil {
		t.Fatalf("ReadThreadOnDevice auto-route failed: %v", err)
	}
	foundOutput := false
	for _, it := range readRes.Items {
		if strings.Contains(it.Text, "All 42 tests passed on PC") {
			foundOutput = true
		}
	}
	if !foundOutput {
		t.Fatalf("expected auto-routed thread read to include child output, got %+v", readRes.Items)
	}
}
