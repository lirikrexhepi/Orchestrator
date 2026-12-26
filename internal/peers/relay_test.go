package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/remote"
	"composer/internal/session"
)

type relayAdapter struct {
	server *remote.Server
}

func (r relayAdapter) HasPeerSocket(deviceID string) bool {
	return r.server.HasPeerSocket(deviceID)
}

func (r relayAdapter) PeerSocketDisconnectCh(deviceID string) <-chan struct{} {
	return r.server.PeerSocketDisconnectCh(deviceID)
}

func (r relayAdapter) SendPeerRPC(ctx context.Context, deviceID string, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error) {
	return r.server.SendPeerRPC(ctx, deviceID, req)
}

func (r relayAdapter) SetPeerRelayEvents(deviceID string, enabled bool) error {
	return r.server.SetPeerRelayEvents(deviceID, enabled)
}

func (r relayAdapter) HandleLocalPeerRPC(ctx context.Context, callerID, callerName, callerOS string, scope remote.ClientScope, req remote.PeerRPCRequest) remote.PeerRPCResponse {
	return r.server.HandlePeerRPC(ctx, &remote.TrustedClient{
		ID:       "relay_" + callerID,
		DeviceID: callerID,
		Name:     callerName,
		OS:       callerOS,
		Kind:     remote.ClientDesktop,
		Scope:    remote.NormalizeScope(scope),
	}, req)
}

func wireRelayNode(node *testNode) {
	node.peers.SetRelayBridge(relayAdapter{server: node.server})
	node.peers.SetLocalEventSource(node.manager.Bus().Subscribe)
}

func newZeroPortLaptop(t *testing.T, name string, onRename func(threadID, title string) error) *testNode {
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
	// Intentionally DO NOT call srv.Start(): zero listening ports, zero LAN, zero Tailscale.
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
				AcceptingDelegations: store.Prefs().AcceptingDelegations,
			}
		},
		DeviceStatus: func() remote.DeviceStatusPayload {
			d := id.Get()
			p := store.Prefs()
			return remote.DeviceStatusPayload{
				DeviceID:             d.ID,
				Name:                 d.Name,
				OS:                   d.OS,
				AcceptingDelegations: p.AcceptingDelegations,
				KeepAwakeForPeers:    p.KeepAwakeForPeers,
			}
		},
		UpdateDevicePrefs: func(update remote.DevicePrefsUpdate) (remote.DeviceStatusPayload, error) {
			p, err := store.UpdatePrefs(func(lp *LocalPreferences) {
				if update.AcceptingDelegations != nil {
					lp.AcceptingDelegations = *update.AcceptingDelegations
				}
				if update.KeepAwakeForPeers != nil {
					lp.KeepAwakeForPeers = *update.KeepAwakeForPeers
				}
			})
			if err != nil {
				return remote.DeviceStatusPayload{}, err
			}
			d := id.Get()
			return remote.DeviceStatusPayload{
				DeviceID:             d.ID,
				Name:                 d.Name,
				OS:                   d.OS,
				AcceptingDelegations: p.AcceptingDelegations,
				KeepAwakeForPeers:    p.KeepAwakeForPeers,
			}, nil
		},
		RenameThread: onRename,
	})

	wireRelayNode(node)
	pm.Start(context.Background())
	t.Cleanup(func() {
		pm.Stop()
		srv.Stop()
	})
	return node
}

func newRelayPC(t *testing.T, name string) *testNode {
	t.Helper()
	node := newTestNode(t, name)
	node.server.SetHooks(remote.Hooks{
		Identity: func() remote.IdentityInfo {
			d := node.identity.Get()
			return remote.IdentityInfo{
				DeviceID:             d.ID,
				Name:                 d.Name,
				OS:                   d.OS,
				ProtocolVersion:      d.ProtocolVersion,
				Capabilities:         d.Capabilities,
				TLSFingerprint:       node.server.TLSFingerprint(),
				AcceptingDelegations: node.store.Prefs().AcceptingDelegations,
				Routes: []remote.PeerRoute{
					{Kind: "lan_tls", URL: fmt.Sprintf("https://127.0.0.1:%d", node.server.TLSPort())},
				},
			}
		},
		OnMutualPaired: func(info remote.MutualPairInfo) error {
			return node.peers.UpsertPeer(PeerRecord{
				ID:                   info.DeviceID,
				Name:                 info.Name,
				OS:                   info.OS,
				Routes:               info.Routes,
				TLSFingerprint:       info.TLSFingerprint,
				Token:                info.Token,
				Scope:                info.Scope,
				Enabled:              true,
				AcceptingDelegations: true,
				ProtocolVersion:      info.ProtocolVersion,
				Capabilities:         info.Capabilities,
			})
		},
		OnPeerConnected: func(deviceID string) {
			node.peers.NotifyInboundPeer(deviceID)
		},
		OnPeerEvents: func(deviceID string, events []domain.RuntimeEvent) {
			node.peers.HandleInboundPeerEvents(deviceID, events)
		},
	})
	wireRelayNode(node)
	return node
}

func pairOneWayReachable(t *testing.T, laptop, pc *testNode, advertisedLaptopRoutes []remote.PeerRoute) {
	t.Helper()
	offer := pc.server.Auth().StartPairing(remote.ScopeFull)
	pcURL := fmt.Sprintf("https://127.0.0.1:%d", pc.server.TLSPort())

	reverseTok := remote.GenerateToken()
	laptop.server.Auth().RegisterClientWithToken(pc.identity.Get().ID, pc.name, pc.identity.Get().OS, remote.ClientDesktop, remote.ScopeFull, reverseTok)

	reqBody := remote.PairExchangeRequest{
		PairCode:           offer.Code,
		ClientDeviceID:     laptop.identity.Get().ID,
		ClientName:         laptop.name,
		ClientOS:           laptop.identity.Get().OS,
		ClientKind:         remote.ClientDesktop,
		Mutual:             true,
		ClientRoutes:       advertisedLaptopRoutes,
		ReverseToken:       reverseTok,
		ClientProtoVersion: CurrentProtocolVersion,
		ClientCapabilities: laptop.identity.Get().Capabilities,
	}
	raw, _ := json.Marshal(reqBody)
	client := newHTTPClient(pcURL, pc.server.TLSFingerprint(), 5*time.Second)
	resp, err := client.Post(pcURL+"/api/pair/exchange", "application/json", bytes.NewReader(raw))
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
	if err := laptop.peers.UpsertPeer(PeerRecord{
		ID:                   ex.DeviceID,
		Name:                 ex.Name,
		OS:                   ex.OS,
		Routes:               []remote.PeerRoute{{Kind: "lan_tls", URL: pcURL}},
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

func TestReverseRelayZeroPortLaptopFullBidirectional(t *testing.T) {
	var renameMu sync.Mutex
	var renamedThread, renamedTitle string

	pc := newRelayPC(t, "HomePC")
	laptop := newZeroPortLaptop(t, "Laptop", func(threadID, title string) error {
		renameMu.Lock()
		renamedThread = threadID
		renamedTitle = title
		renameMu.Unlock()
		return nil
	})

	// Laptop advertises an unreachable LAN IP (just like 192.168.1.17:4547).
	// PC MUST still connect cleanly via the laptop's outbound WebSocket relay.
	pairOneWayReachable(t, laptop, pc, []remote.PeerRoute{
		{Kind: "lan_tls", URL: "https://100.64.0.1:4547"},
	})

	pcID := pc.identity.Get().ID
	laptopID := laptop.identity.Get().ID

	waitFor(t, "laptop -> pc online", 5*time.Second, func() bool {
		return laptop.peers.IsOnline(pcID)
	})
	waitFor(t, "pc -> laptop online via relay", 5*time.Second, func() bool {
		for _, v := range pc.peers.ListPeers() {
			if v.ID == laptopID && v.Online && v.ConnectedRoute == "relay" {
				return true
			}
		}
		return false
	})

	// 1. PC -> Laptop READ works over the single outbound WebSocket.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pcToLaptop, err := pc.peers.Client(ctx, laptopID)
	if err != nil {
		t.Fatalf("pc.Client(laptop) failed: %v", err)
	}
	idInfo, err := pcToLaptop.Identity(ctx)
	if err != nil {
		t.Fatalf("relay Identity failed: %v", err)
	}
	if idInfo.DeviceID != laptopID || idInfo.Name != "Laptop" {
		t.Fatalf("unexpected laptop identity over relay: %+v", idInfo)
	}

	// 2. PC -> Laptop WRITE works over the relay (rename + update device prefs).
	if err := pcToLaptop.RenameThread(ctx, "thread-lap-9", "Renamed from PC"); err != nil {
		t.Fatalf("relay RenameThread failed: %v", err)
	}
	renameMu.Lock()
	if renamedThread != "thread-lap-9" || renamedTitle != "Renamed from PC" {
		renameMu.Unlock()
		t.Fatalf("rename hook did not receive expected values: %q %q", renamedThread, renamedTitle)
	}
	renameMu.Unlock()

	acceptFalse := false
	status, err := pcToLaptop.UpdateDevicePrefs(ctx, remote.DevicePrefsUpdate{AcceptingDelegations: &acceptFalse})
	if err != nil {
		t.Fatalf("relay UpdateDevicePrefs failed: %v", err)
	}
	if status.AcceptingDelegations {
		t.Fatal("expected laptop AcceptingDelegations to be updated to false via relay")
	}

	// 3. Disallowed internal endpoints stay blocked over the relay.
	badResp, err := pc.server.SendPeerRPC(ctx, laptopID, remote.PeerRPCRequest{
		Method: http.MethodPost,
		Path:   "/api/local/shutdown",
	})
	if err != nil {
		t.Fatalf("SendPeerRPC returned transport error: %v", err)
	}
	if badResp.Status != http.StatusForbidden {
		t.Fatalf("expected 403 for /api/local/shutdown over relay, got %d", badResp.Status)
	}

	// 4. Laptop -> PC live events flow UP the reverse WS exactly once, zero echo.
	time.Sleep(60 * time.Millisecond)
	laptop.manager.Bus().Publish(domain.RuntimeEvent{
		Kind:     domain.EventAgentMessage,
		ThreadID: "thread-lap-9",
		Text:     "hello from zero-port laptop",
		Seq:      1,
		At:       time.Now().UnixMilli(),
	})
	waitFor(t, "pc receives laptop event via relay", 5*time.Second, func() bool {
		pc.mu.Lock()
		defer pc.mu.Unlock()
		return len(pc.seen) > 0
	})
	time.Sleep(150 * time.Millisecond)

	pc.mu.Lock()
	if len(pc.seen) != 1 || pc.seen[0].HostID != laptopID || pc.seen[0].Text != "hello from zero-port laptop" {
		t.Fatalf("unexpected pc events: %+v", pc.seen)
	}
	pc.mu.Unlock()

	// 5. PC -> Laptop live events flow DOWN the same WS, zero echo back to PC.
	pc.manager.Bus().Publish(domain.RuntimeEvent{
		Kind:     domain.EventAgentMessage,
		ThreadID: "thread-pc-4",
		Text:     "hello from home pc",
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
	if len(laptop.seen) != 1 || laptop.seen[0].HostID != pcID || laptop.seen[0].Text != "hello from home pc" {
		t.Fatalf("unexpected laptop events: %+v", laptop.seen)
	}
	laptop.mu.Unlock()

	pc.mu.Lock()
	if len(pc.seen) != 1 {
		t.Fatalf("echo loop detected on PC: %+v", pc.seen)
	}
	pc.mu.Unlock()

	// 6. Read-only scope on the laptop refuses PC write RPCs over the relay.
	laptop.store.UpdateCache(pcID, func(p *PeerRecord) {
		p.Scope = remote.ScopeReadOnly
	})
	acceptTrue := true
	_, err = pcToLaptop.UpdateDevicePrefs(ctx, remote.DevicePrefsUpdate{AcceptingDelegations: &acceptTrue})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "read-only") {
		t.Fatalf("expected read-only rejection over relay, got: %v", err)
	}

	// 7. Revoking Laptop on PC disconnects the socket and takes both offline.
	pc.server.Auth().RevokeByDeviceID(laptopID)
	pc.server.DisconnectClient("", laptopID)

	waitFor(t, "laptop offline after revoke", 5*time.Second, func() bool {
		return !laptop.peers.IsOnline(pcID)
	})
	waitFor(t, "pc sees laptop offline after revoke", 5*time.Second, func() bool {
		return !pc.peers.IsOnline(laptopID)
	})
}

func TestReverseRelayZeroRoutesLaptop(t *testing.T) {
	pc := newRelayPC(t, "HomePC")
	laptop := newZeroPortLaptop(t, "EmptyRoutesLaptop", nil)

	// Completely empty advertised routes on the laptop.
	pairOneWayReachable(t, laptop, pc, nil)

	laptopID := laptop.identity.Get().ID
	waitFor(t, "pc -> empty-route laptop online via relay", 5*time.Second, func() bool {
		for _, v := range pc.peers.ListPeers() {
			if v.ID == laptopID && v.Online && v.ConnectedRoute == "relay" {
				return true
			}
		}
		return false
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := pc.peers.Client(ctx, laptopID)
	if err != nil {
		t.Fatalf("pc.Client failed: %v", err)
	}
	st, err := c.DeviceStatus(ctx)
	if err != nil {
		t.Fatalf("DeviceStatus over relay failed: %v", err)
	}
	if st.DeviceID != laptopID {
		t.Fatalf("expected %s, got %s", laptopID, st.DeviceID)
	}
}
