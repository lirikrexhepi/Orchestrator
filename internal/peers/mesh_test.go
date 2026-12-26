package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/remote"
	"composer/internal/session"
)

type testNode struct {
	name     string
	dir      string
	identity *IdentityStore
	store    *Store
	manager  *session.Manager
	server   *remote.Server
	peers    *Manager
	mu       sync.Mutex
	seen     []domain.RuntimeEvent
}

func newTestNode(t *testing.T, name string) *testNode {
	t.Helper()
	dir := t.TempDir()
	id := LoadIdentity(dir)
	if _, err := id.Rename(name); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dir)
	mgr := session.NewManager(nil)
	srv := remote.NewServer(0, mgr, nil, nil, nil, nil, nil, nil)
	srv.SetDisableTunnel(true)
	srv.SetStoragePath(filepath.Join(dir, "remote_auth.json"))
	pm := NewManager(id, store)

	node := &testNode{
		name:     name,
		dir:      dir,
		identity: id,
		store:    store,
		manager:  mgr,
		server:   srv,
		peers:    pm,
	}
	pm.SetCallbacks(func(peerID string, events []domain.RuntimeEvent) {
		node.mu.Lock()
		node.seen = append(node.seen, events...)
		node.mu.Unlock()
	}, nil)

	srv.SetHooks(remote.Hooks{
		Identity: func() remote.IdentityInfo {
			d := id.Get()
			return remote.IdentityInfo{
				DeviceID:             d.ID,
				Name:                 d.Name,
				OS:                   d.OS,
				ProtocolVersion:      d.ProtocolVersion,
				Capabilities:         d.Capabilities,
				TLSFingerprint:       srv.TLSFingerprint(),
				AcceptingDelegations: store.Prefs().AcceptingDelegations,
				Routes: []remote.PeerRoute{
					{Kind: "lan_tls", URL: fmt.Sprintf("https://127.0.0.1:%d", srv.TLSPort())},
				},
			}
		},
		OnMutualPaired: func(info remote.MutualPairInfo) error {
			return pm.UpsertPeer(PeerRecord{
				ID:              info.DeviceID,
				Name:            info.Name,
				OS:              info.OS,
				Routes:          info.Routes,
				TLSFingerprint:  info.TLSFingerprint,
				Token:           info.Token,
				Scope:           info.Scope,
				Enabled:         true,
				AcceptingDelegations: true,
				ProtocolVersion: info.ProtocolVersion,
				Capabilities:    info.Capabilities,
			})
		},
	})

	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("start %s server: %v", name, err)
	}
	pm.Start(context.Background())

	t.Cleanup(func() {
		pm.Stop()
		srv.Stop()
	})
	return node
}

func pairMutual(t *testing.T, a, b *testNode) {
	t.Helper()
	offer := b.server.Auth().StartPairing(remote.ScopeFull)
	bURL := fmt.Sprintf("https://127.0.0.1:%d", b.server.TLSPort())
	aURL := fmt.Sprintf("https://127.0.0.1:%d", a.server.TLSPort())

	reverseTok := remote.GenerateToken()
	a.server.Auth().RegisterClientWithToken(b.identity.Get().ID, b.name, b.identity.Get().OS, remote.ClientDesktop, remote.ScopeFull, reverseTok)

	reqBody := remote.PairExchangeRequest{
		PairCode:             offer.Code,
		ClientDeviceID:       a.identity.Get().ID,
		ClientName:           a.name,
		ClientOS:             a.identity.Get().OS,
		ClientKind:           remote.ClientDesktop,
		Mutual:               true,
		ClientRoutes:         []remote.PeerRoute{{Kind: "lan_tls", URL: aURL}},
		ClientTLSFingerprint: a.server.TLSFingerprint(),
		ReverseToken:         reverseTok,
		ClientProtoVersion:   CurrentProtocolVersion,
		ClientCapabilities:   a.identity.Get().Capabilities,
	}
	raw, _ := json.Marshal(reqBody)
	client := newHTTPClient(bURL, b.server.TLSFingerprint(), 5*time.Second)
	resp, err := client.Post(bURL+"/api/pair/exchange", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("pair exchange failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pair exchange HTTP %d", resp.StatusCode)
	}
	var ex remote.PairExchangeResponse
	if err := json.NewDecoder(resp.Body).Decode(&ex); err != nil {
		t.Fatal(err)
	}
	if err := a.peers.UpsertPeer(PeerRecord{
		ID:                   ex.DeviceID,
		Name:                 ex.Name,
		OS:                   ex.OS,
		Routes:               []remote.PeerRoute{{Kind: "lan_tls", URL: bURL}},
		TLSFingerprint:       ex.TLSFingerprint,
		Token:                ex.Token,
		Scope:                ex.Scope,
		Enabled:              true,
		AcceptingDelegations: ex.AcceptingDelegations,
		ProtocolVersion:      ex.ProtocolVersion,
		Capabilities:         ex.Capabilities,
	}); err != nil {
		t.Fatal(err)
	}
}

func waitFor(t *testing.T, desc string, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestMeshMutualPairingZeroEchoAndSecurity(t *testing.T) {
	laptop := newTestNode(t, "Laptop")
	pc := newTestNode(t, "HomePC")
	other := newTestNode(t, "OtherBox")

	pairMutual(t, laptop, pc)

	waitFor(t, "laptop -> pc online", 5*time.Second, func() bool { return laptop.peers.IsOnline(pc.identity.Get().ID) })
	waitFor(t, "pc -> laptop online", 5*time.Second, func() bool { return pc.peers.IsOnline(laptop.identity.Get().ID) })

	// 1. Plain HTTP to non-tailnet public IP must be refused.
	if err := ValidateRouteTransport("http://203.0.113.10:4545"); !errors.Is(err, ErrInsecureTransport) {
		t.Fatalf("expected ErrInsecureTransport for public HTTP, got %v", err)
	}
	if err := ValidateRouteTransport("http://100.88.12.34:4545"); err != nil {
		t.Fatalf("expected Tailscale CGNAT HTTP to be allowed, got %v", err)
	}

	// 2. Pinned TLS cert mismatch must fail closed.
	_, err := ProbeIdentity(context.Background(), fmt.Sprintf("https://127.0.0.1:%d", pc.server.TLSPort()), "deadbeef", 3*time.Second)
	if err == nil {
		t.Fatal("expected TLS fingerprint mismatch to fail")
	}

	// 3. Pre-auth /api/identity mismatch must refuse the route BEFORE sending tokens.
	badRec := PeerRecord{
		ID:             pc.identity.Get().ID,
		Name:           "SpoofedPC",
		Routes:         []remote.PeerRoute{{Kind: "lan_tls", URL: fmt.Sprintf("https://127.0.0.1:%d", other.server.TLSPort())}},
		TLSFingerprint: other.server.TLSFingerprint(),
		Token:          "secret-must-not-leak",
	}
	_, _, err = VerifyAndSelectRoute(context.Background(), badRec)
	if !errors.Is(err, ErrIdentityMismatch) {
		t.Fatalf("expected ErrIdentityMismatch, got %v", err)
	}

	// 4. Bidirectional zero-echo: publishing on PC arrives ONCE at Laptop stamped
	// with PC.ID, and NEVER echoes back to PC.
	pc.manager.Bus().Publish(domain.RuntimeEvent{
		Kind:     domain.EventAgentMessage,
		ThreadID: "thread-pc-1",
		Text:     "hello from pc",
		Seq:      1,
		At:       time.Now().UnixMilli(),
	})

	waitFor(t, "laptop receives pc event", 5*time.Second, func() bool {
		laptop.mu.Lock()
		defer laptop.mu.Unlock()
		return len(laptop.seen) > 0
	})
	time.Sleep(150 * time.Millisecond)

	laptop.mu.Lock()
	if len(laptop.seen) != 1 || laptop.seen[0].HostID != pc.identity.Get().ID || laptop.seen[0].Text != "hello from pc" {
		t.Fatalf("unexpected laptop events: %+v", laptop.seen)
	}
	laptop.mu.Unlock()

	pc.mu.Lock()
	if len(pc.seen) != 0 {
		t.Fatalf("echo loop detected on PC: %+v", pc.seen)
	}
	pc.mu.Unlock()

	// 5. Revoking Laptop on PC disconnects only Laptop without touching other clients.
	phoneTok := pc.server.Auth().Token()
	pc.server.Auth().RevokeByDeviceID(laptop.identity.Get().ID)
	pc.server.DisconnectClient("", laptop.identity.Get().ID)

	waitFor(t, "laptop sees pc offline after revoke", 5*time.Second, func() bool {
		return !laptop.peers.IsOnline(pc.identity.Get().ID)
	})
	if !pc.server.Auth().Validate(phoneTok) {
		t.Fatal("revoking laptop must not invalidate legacy phone token")
	}
}

func TestReconnectAndSeqCursorResync(t *testing.T) {
	laptop := newTestNode(t, "Laptop")
	pc := newTestNode(t, "HomePC")
	pc.server.SetHooks(remote.Hooks{
		Identity: func() remote.IdentityInfo {
			d := pc.identity.Get()
			return remote.IdentityInfo{
				DeviceID:             d.ID,
				Name:                 d.Name,
				OS:                   d.OS,
				ProtocolVersion:      d.ProtocolVersion,
				Capabilities:         d.Capabilities,
				TLSFingerprint:       pc.server.TLSFingerprint(),
				AcceptingDelegations: true,
				Routes:               []remote.PeerRoute{{Kind: "lan_tls", URL: fmt.Sprintf("https://127.0.0.1:%d", pc.server.TLSPort())}},
			}
		},
		OnMutualPaired: func(info remote.MutualPairInfo) error { return nil },
	})
	pairMutual(t, laptop, pc)
	pcID := pc.identity.Get().ID
	waitFor(t, "initial online", 5*time.Second, func() bool { return laptop.peers.IsOnline(pcID) })

	// Track an open remote thread at seq=1.
	laptop.peers.TrackOpenThread(pcID, "t-resync", 1)

	// Record event seq=1 (already seen) and seq=2 (missed while socket drops).
	pc.manager.RecordNotice("t-resync", "msg-1", "")
	pc.server.DisconnectClient("", laptop.identity.Get().ID)
	waitFor(t, "offline after drop", 5*time.Second, func() bool { return !laptop.peers.IsOnline(pcID) })

	pc.manager.RecordNotice("t-resync", "msg-2", "")
	laptop.peers.ProbeAll()
	waitFor(t, "reconnected", 5*time.Second, func() bool { return laptop.peers.IsOnline(pcID) })

	waitFor(t, "seq cursor recovered msg-2", 5*time.Second, func() bool {
		laptop.mu.Lock()
		defer laptop.mu.Unlock()
		for _, ev := range laptop.seen {
			if ev.ThreadID == "t-resync" && ev.Text == "msg-2" && ev.HostID == pcID {
				return true
			}
		}
		return false
	})
	laptop.mu.Lock()
	for _, ev := range laptop.seen {
		if ev.ThreadID == "t-resync" && ev.Text == "msg-1" {
			laptop.mu.Unlock()
			t.Fatalf("did not expect already-applied seq=1 event msg-1 to replay: %+v", ev)
		}
	}
	laptop.mu.Unlock()
}

func TestNormalizeGitRemote(t *testing.T) {
	cases := map[string]string{
		"git@github.com:LirikRexhepi/Orchestrator.git":   "github.com/lirikrexhepi/orchestrator",
		"https://github.com/lirikrexhepi/orchestrator/":  "github.com/lirikrexhepi/orchestrator",
		"https://www.github.com/lirikrexhepi/orchestrator.git": "github.com/lirikrexhepi/orchestrator",
		"ssh://git@github.com/LirikRexhepi/Orchestrator": "github.com/lirikrexhepi/orchestrator",
	}
	for in, want := range cases {
		if got := NormalizeGitRemote(in); got != want {
			t.Errorf("NormalizeGitRemote(%q) = %q, want %q", in, got, want)
		}
	}
}
