package peers

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"composer/internal/domain"
	"composer/internal/logger"
	"composer/internal/remote"

	"github.com/gorilla/websocket"
)

// DeviceView is the live combined view of a machine (local or paired peer)
// exposed to the desktop UI and MCP tools.
type DeviceView struct {
	ID                   string                    `json:"id"`
	Name                 string                    `json:"name"`
	OS                   string                    `json:"os"`
	IsSelf               bool                      `json:"isSelf"`
	Online               bool                      `json:"online"`
	Scope                remote.ClientScope        `json:"scope"`
	AcceptingDelegations bool                      `json:"acceptingDelegations"`
	ActiveAgents         int                       `json:"activeAgents"`
	ConnectedRoute       string                    `json:"connectedRoute,omitempty"`
	LatencyMs            int64                     `json:"latencyMs,omitempty"`
	ProtocolVersion      int                       `json:"protocolVersion,omitempty"`
	Capabilities         []string                  `json:"capabilities,omitempty"`
	LastSeenAt           int64                     `json:"lastSeenAt,omitempty"`
	LastError            string                    `json:"lastError,omitempty"`
	Providers            []domain.ProviderSnapshot `json:"providers,omitempty"`
	Projects             []PeerProject             `json:"projects,omitempty"`
}

// RelayBridge connects PeerManager to remote.Server so peers without any
// reachable LAN or Tailscale port can communicate bidirectionally over the
// single outbound WebSocket they open to this host.
type RelayBridge interface {
	HasPeerSocket(deviceID string) bool
	PeerSocketDisconnectCh(deviceID string) <-chan struct{}
	SendPeerRPC(ctx context.Context, deviceID string, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error)
	SetPeerRelayEvents(deviceID string, enabled bool) error
	HandleLocalPeerRPC(ctx context.Context, callerID, callerName, callerOS string, scope remote.ClientScope, req remote.PeerRPCRequest) remote.PeerRPCResponse
}

// Manager owns one reconnecting WebSocket supervisor goroutine per enabled peer.
// Received events are stamped with HostID and forwarded strictly to UI / child
// callbacks — NEVER back into the local session Bus (guaranteeing zero echo loops).
type Manager struct {
	identity *IdentityStore
	store    *Store

	mu             sync.RWMutex
	conns          map[string]*peerConn
	onRemoteEvents func(peerID string, events []domain.RuntimeEvent)
	onChange       func()
	relay          RelayBridge
	localEventSub  func() (<-chan domain.RuntimeEvent, func())
	childSubs      map[string][]chan domain.RuntimeEvent // key: peerID + "\x00" + threadID
	ctx            context.Context
	cancel         context.CancelFunc
}

type peerConn struct {
	manager *Manager
	peerID  string

	ctx    context.Context
	cancel context.CancelFunc
	wakeCh chan struct{}

	mu              sync.RWMutex
	online          bool
	connectedRoute  string
	latencyMs       int64
	protocolVersion int
	capabilities    []string
	activeAgents    int
	accepting       bool
	lastSeenAt      int64
	lastError       string
	openThreads     map[string]uint64 // threadID -> highest seq applied
	activeClient    *Client
}

// NewManager creates a PeerManager backed by identity and store.
func NewManager(identity *IdentityStore, store *Store) *Manager {
	return &Manager{
		identity:  identity,
		store:     store,
		conns:     make(map[string]*peerConn),
		childSubs: make(map[string][]chan domain.RuntimeEvent),
	}
}

// SetCallbacks wires isolated event delivery and device-status change alerts.
func (m *Manager) SetCallbacks(onEvents func(peerID string, events []domain.RuntimeEvent), onChange func()) {
	m.mu.Lock()
	m.onRemoteEvents = onEvents
	m.onChange = onChange
	m.mu.Unlock()
}

// SetRelayBridge attaches the local remote.Server so peers can tunnel RPCs and
// events bidirectionally over a single outbound WebSocket.
func (m *Manager) SetRelayBridge(bridge RelayBridge) {
	m.mu.Lock()
	m.relay = bridge
	m.mu.Unlock()
}

// SetLocalEventSource configures how outbound peer connections subscribe to
// local bus events when the remote host requests reverse event relaying.
func (m *Manager) SetLocalEventSource(sub func() (<-chan domain.RuntimeEvent, func())) {
	m.mu.Lock()
	m.localEventSub = sub
	m.mu.Unlock()
}

func (m *Manager) relayBridge() RelayBridge {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.relay
}

func (m *Manager) eventSource() func() (<-chan domain.RuntimeEvent, func()) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.localEventSub
}

// NotifyInboundPeer wakes the supervisor for deviceID immediately when that
// peer opens an outbound WebSocket to this host.
func (m *Manager) NotifyInboundPeer(deviceID string) {
	m.mu.RLock()
	pc, ok := m.conns[deviceID]
	m.mu.RUnlock()
	if !ok {
		return
	}
	select {
	case pc.wakeCh <- struct{}{}:
	default:
	}
}

// HandleInboundPeerEvents applies events pushed up a peer's reverse WebSocket,
// keeping seq cursors updated without ever echoing back into the local bus.
func (m *Manager) HandleInboundPeerEvents(peerID string, events []domain.RuntimeEvent) {
	if len(events) == 0 {
		return
	}
	m.mu.RLock()
	pc, ok := m.conns[peerID]
	m.mu.RUnlock()
	if ok {
		pc.mu.Lock()
		pc.lastSeenAt = time.Now().UnixMilli()
		pc.mu.Unlock()
		pc.recordSeqs(events)
	}
	m.dispatchEvents(peerID, events)
}

// Start launches supervisor loops for all saved enabled peers.
func (m *Manager) Start(parent context.Context) {
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	m.ctx, m.cancel = context.WithCancel(parent)
	peers := m.store.List()
	for _, p := range peers {
		if p.Enabled {
			m.startConnLocked(p.ID)
		}
	}
	m.mu.Unlock()
}

// Stop terminates all peer supervisors and closes child subscriber channels.
func (m *Manager) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	m.cancel = nil
	conns := make([]*peerConn, 0, len(m.conns))
	for _, c := range m.conns {
		conns = append(conns, c)
	}
	m.conns = make(map[string]*peerConn)
	for k, list := range m.childSubs {
		for _, ch := range list {
			close(ch)
		}
		delete(m.childSubs, k)
	}
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	for _, c := range conns {
		c.cancel()
	}
}

func (m *Manager) startConnLocked(peerID string) {
	if m.ctx == nil {
		return
	}
	if old, ok := m.conns[peerID]; ok {
		old.cancel()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	pc := &peerConn{
		manager:     m,
		peerID:      peerID,
		ctx:         ctx,
		cancel:      cancel,
		wakeCh:      make(chan struct{}, 1),
		openThreads: make(map[string]uint64),
		accepting:   true,
	}
	m.conns[peerID] = pc
	go pc.run()
}

// UpsertPeer saves a peer and starts (or restarts) its supervisor immediately.
func (m *Manager) UpsertPeer(rec PeerRecord) error {
	if err := m.store.Upsert(rec); err != nil {
		return err
	}
	m.mu.Lock()
	if rec.Enabled {
		m.startConnLocked(rec.ID)
	} else if old, ok := m.conns[rec.ID]; ok {
		old.cancel()
		delete(m.conns, rec.ID)
	}
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
	return nil
}

// RemovePeer deletes a peer and tears down its connection loop.
func (m *Manager) RemovePeer(peerID string) bool {
	removed := m.store.Remove(peerID)
	m.mu.Lock()
	if old, ok := m.conns[peerID]; ok {
		old.cancel()
		delete(m.conns, peerID)
	}
	cb := m.onChange
	m.mu.Unlock()
	if removed && cb != nil {
		cb()
	}
	return removed
}

// ProbeAll triggers immediate reconnect/probe on every saved peer supervisor.
func (m *Manager) ProbeAll() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, c := range m.conns {
		select {
		case c.wakeCh <- struct{}{}:
		default:
		}
	}
}

// TrackOpenThread registers a remote thread for seq-cursor gap recovery across reconnects.
func (m *Manager) TrackOpenThread(peerID, threadID string, lastSeq uint64) {
	m.mu.RLock()
	pc, ok := m.conns[peerID]
	m.mu.RUnlock()
	if !ok {
		return
	}
	pc.mu.Lock()
	if lastSeq >= pc.openThreads[threadID] {
		pc.openThreads[threadID] = lastSeq
	}
	pc.mu.Unlock()
}

// UntrackOpenThread removes a remote thread from gap recovery without stopping it on the host.
func (m *Manager) UntrackOpenThread(peerID, threadID string) {
	m.mu.RLock()
	pc, ok := m.conns[peerID]
	m.mu.RUnlock()
	if !ok {
		return
	}
	pc.mu.Lock()
	delete(pc.openThreads, threadID)
	pc.mu.Unlock()
}

// SubscribeThread receives live events for one delegated remote child thread.
func (m *Manager) SubscribeThread(peerID, threadID string) (<-chan domain.RuntimeEvent, func()) {
	key := peerID + "\x00" + threadID
	ch := make(chan domain.RuntimeEvent, 256)
	m.mu.Lock()
	m.childSubs[key] = append(m.childSubs[key], ch)
	m.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			list := m.childSubs[key]
			for i, existing := range list {
				if existing == ch {
					m.childSubs[key] = append(list[:i], list[i+1:]...)
					close(ch)
					break
				}
			}
			if len(m.childSubs[key]) == 0 {
				delete(m.childSubs, key)
			}
		})
	}
	return ch, cancel
}

func (m *Manager) dispatchEvents(peerID string, events []domain.RuntimeEvent) {
	if len(events) == 0 {
		return
	}
	stamped := make([]domain.RuntimeEvent, len(events))
	copy(stamped, events)
	for i := range stamped {
		stamped[i].HostID = peerID
	}

	m.mu.RLock()
	onEvents := m.onRemoteEvents
	for _, ev := range stamped {
		key := peerID + "\x00" + ev.ThreadID
		for _, ch := range m.childSubs[key] {
			select {
			case ch <- ev:
			default:
			}
		}
	}
	m.mu.RUnlock()

	if onEvents != nil {
		onEvents(peerID, stamped)
	}
}

func (m *Manager) notifyChange() {
	m.mu.RLock()
	cb := m.onChange
	m.mu.RUnlock()
	if cb != nil {
		cb()
	}
}

// Client returns a verified HTTP client for peerID. If the peer is currently
// online it reuses its verified route; otherwise it performs a quick identity probe.
func (m *Manager) Client(ctx context.Context, peerID string) (*Client, error) {
	rec, ok := m.store.Get(peerID)
	if !ok {
		return nil, fmt.Errorf("device %q is not paired", peerID)
	}
	m.mu.RLock()
	pc, hasConn := m.conns[peerID]
	m.mu.RUnlock()
	if hasConn {
		pc.mu.RLock()
		client := pc.activeClient
		online := pc.online
		pc.mu.RUnlock()
		if online && client != nil {
			return client, nil
		}
	}
	if relay := m.relayBridge(); relay != nil && relay.HasPeerSocket(rec.ID) {
		return NewRelayClient(rec, func(c context.Context, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error) {
			return relay.SendPeerRPC(c, rec.ID, req)
		}), nil
	}
	routeURL, _, err := VerifyAndSelectRoute(ctx, rec)
	if err != nil {
		return nil, fmt.Errorf("%s is offline (%v)", rec.Name, err)
	}
	client, err := NewClient(rec, routeURL, 45*time.Second)
	if err != nil {
		return nil, err
	}
	m.store.UpdateLastRoute(rec.ID, routeURL, time.Now().UnixMilli())
	return client, nil
}

// ListPeers returns live DeviceViews for all paired peers.
func (m *Manager) ListPeers() []DeviceView {
	records := m.store.List()
	out := make([]DeviceView, 0, len(records))
	for _, rec := range records {
		v := DeviceView{
			ID:                   rec.ID,
			Name:                 rec.Name,
			OS:                   rec.OS,
			Scope:                rec.Scope,
			AcceptingDelegations: rec.AcceptingDelegations,
			ProtocolVersion:      rec.ProtocolVersion,
			Capabilities:         rec.Capabilities,
			LastSeenAt:           rec.LastSeenAt,
			Providers:            rec.CachedProviders,
			Projects:             rec.CachedProjects,
		}
		m.mu.RLock()
		pc, ok := m.conns[rec.ID]
		m.mu.RUnlock()
		if ok {
			pc.mu.RLock()
			v.Online = pc.online
			v.ConnectedRoute = pc.connectedRoute
			v.LatencyMs = pc.latencyMs
			v.ActiveAgents = pc.activeAgents
			v.AcceptingDelegations = pc.accepting
			v.LastError = pc.lastError
			if pc.protocolVersion > 0 {
				v.ProtocolVersion = pc.protocolVersion
			}
			if len(pc.capabilities) > 0 {
				v.Capabilities = append([]string(nil), pc.capabilities...)
			}
			if pc.lastSeenAt > v.LastSeenAt {
				v.LastSeenAt = pc.lastSeenAt
			}
			pc.mu.RUnlock()
		}
		out = append(out, v)
	}
	return out
}

// IsOnline reports whether peerID currently has a live verified connection.
func (m *Manager) IsOnline(peerID string) bool {
	m.mu.RLock()
	pc, ok := m.conns[peerID]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	return pc.online
}

func (pc *peerConn) run() {
	backoff := time.Second
	for {
		if pc.ctx.Err() != nil {
			return
		}
		connectedAt := time.Now()
		err := pc.connectAndServe()
		pc.setOffline(err)
		if pc.ctx.Err() != nil {
			return
		}
		if time.Since(connectedAt) > 15*time.Second {
			backoff = time.Second
		}
		jitter := time.Duration(rand.Int63n(int64(backoff/2 + 1)))
		wait := backoff + jitter
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
		select {
		case <-pc.ctx.Done():
			return
		case <-pc.wakeCh:
			backoff = time.Second
		case <-time.After(wait):
		}
	}
}

func (pc *peerConn) connectAndServe() error {
	rec, ok := pc.manager.store.Get(pc.peerID)
	if !ok || !rec.Enabled {
		return fmt.Errorf("peer removed or disabled")
	}

	relay := pc.manager.relayBridge()
	var routeURL string
	var identity remote.IdentityInfo
	var err error
	start := time.Now()

	if len(rec.Routes) > 0 {
		probeCtx := pc.ctx
		var cancelProbe context.CancelFunc
		if relay != nil && relay.HasPeerSocket(rec.ID) {
			// When the peer already holds an open inbound WebSocket, keep the
			// direct probe snappy so we fall back to the live relay immediately.
			probeCtx, cancelProbe = context.WithTimeout(pc.ctx, 1500*time.Millisecond)
		}
		routeURL, identity, err = VerifyAndSelectRoute(probeCtx, rec)
		if cancelProbe != nil {
			cancelProbe()
		}
	} else {
		err = fmt.Errorf("no direct routes configured")
	}

	if err != nil {
		if relay != nil && relay.HasPeerSocket(rec.ID) {
			return pc.serveViaRelay(rec, relay)
		}
		return err
	}
	latency := time.Since(start).Milliseconds()

	client, err := NewClient(rec, routeURL, 45*time.Second)
	if err != nil {
		return err
	}

	wsEndpoint, err := client.wsURL("/api/ws")
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{
		TLSClientConfig:  TLSConfigForRoute(wsEndpoint, rec.TLSFingerprint),
		HandshakeTimeout: 10 * time.Second,
	}
	hdr := http.Header{}
	if rec.Token != "" {
		hdr.Set("Authorization", "Bearer "+rec.Token)
	}
	conn, _, err := dialer.DialContext(pc.ctx, wsEndpoint, hdr)
	if err != nil {
		if relay != nil && relay.HasPeerSocket(rec.ID) {
			return pc.serveViaRelay(rec, relay)
		}
		return err
	}
	defer conn.Close()

	var writeMu sync.Mutex
	writeJSON := func(v any, timeout time.Duration) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if timeout > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(timeout))
		}
		return conn.WriteJSON(v)
	}

	now := time.Now().UnixMilli()
	pc.mu.Lock()
	pc.online = true
	pc.connectedRoute = routeURL
	pc.latencyMs = latency
	pc.protocolVersion = identity.ProtocolVersion
	pc.capabilities = append([]string(nil), identity.Capabilities...)
	pc.accepting = identity.AcceptingDelegations
	pc.lastSeenAt = now
	pc.lastError = ""
	pc.activeClient = client
	pc.mu.Unlock()

	pc.manager.store.UpdateLastRoute(rec.ID, routeURL, now)
	if identity.Name != "" || len(identity.Routes) > 0 {
		pc.manager.store.UpdateCache(rec.ID, func(p *PeerRecord) {
			if identity.Name != "" {
				p.Name = identity.Name
			}
			if identity.OS != "" {
				p.OS = identity.OS
			}
			p.AcceptingDelegations = identity.AcceptingDelegations
			p.ProtocolVersion = identity.ProtocolVersion
			p.Capabilities = identity.Capabilities
			if len(identity.Routes) > 0 {
				// Preserve existing loopback route for tests if remote didn't advertise one
				merged := append([]remote.PeerRoute(nil), p.Routes...)
				seen := make(map[string]bool)
				for _, r := range merged {
					seen[r.URL] = true
				}
				for _, r := range identity.Routes {
					if !seen[r.URL] {
						merged = append(merged, r)
						seen[r.URL] = true
					}
				}
				p.Routes = merged
			}
		})
	}
	pc.manager.notifyChange()

	// Refresh cached projects, providers, and resync open remote threads after connect.
	go pc.syncAfterConnect(client)

	// Close socket cleanly when context cancels.
	wsCtx, wsCancel := context.WithCancel(pc.ctx)
	defer wsCancel()
	go func() {
		<-wsCtx.Done()
		_ = conn.Close()
	}()

	// Optional reverse event pump (enabled only when the remote host asks for it
	// because it cannot dial back directly over LAN/Tailscale).
	var pushEvents atomic.Bool
	if sub := pc.manager.eventSource(); sub != nil {
		go pc.pumpLocalEvents(wsCtx, sub, &pushEvents, writeJSON)
	}

	// Keep NATs, routers, and Tailscale Funnel WebSockets alive across idle gaps.
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-wsCtx.Done():
				return
			case <-ticker.C:
				writeMu.Lock()
				err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
				writeMu.Unlock()
				if err != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

	for {
		var msg remote.ServerMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return err
		}
		pc.mu.Lock()
		pc.lastSeenAt = time.Now().UnixMilli()
		pc.mu.Unlock()

		switch msg.Type {
		case "events":
			if len(msg.Events) > 0 {
				pc.recordSeqs(msg.Events)
				pc.manager.dispatchEvents(pc.peerID, msg.Events)
			} else if msg.Event != nil {
				pc.recordSeqs([]domain.RuntimeEvent{*msg.Event})
				pc.manager.dispatchEvents(pc.peerID, []domain.RuntimeEvent{*msg.Event})
			}
		case "peer_relay_events":
			if msg.RelayEvents != nil {
				pushEvents.Store(*msg.RelayEvents)
			}
		case "peer_rpc_req":
			if msg.RPC != nil && relay != nil {
				req := *msg.RPC
				go func() {
					current, ok := pc.manager.store.Get(pc.peerID)
					var resp remote.PeerRPCResponse
					if !ok || !current.Enabled {
						resp = remote.PeerRPCResponse{
							ID:     req.ID,
							Status: http.StatusForbidden,
							Error:  "device is not linked",
						}
					} else {
						resp = relay.HandleLocalPeerRPC(wsCtx, current.ID, current.Name, current.OS, current.Scope, req)
					}
					timeout := 30 * time.Second
					if len(resp.Body) > 1<<20 {
						timeout = 2 * time.Minute
					}
					_ = writeJSON(remote.ClientMessage{
						Action:  "peer_rpc_resp",
						RPCResp: &resp,
					}, timeout)
				}()
			}
		case "error":
			if msg.Error != "" {
				logger.Warnf("Peers", "Peer %s sent error: %s", pc.peerID, msg.Error)
			}
		}
	}
}

func (pc *peerConn) serveViaRelay(rec PeerRecord, relay RelayBridge) error {
	disconnectCh := relay.PeerSocketDisconnectCh(rec.ID)
	if disconnectCh == nil {
		return fmt.Errorf("peer relay socket closed")
	}

	client := NewRelayClient(rec, func(ctx context.Context, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error) {
		return relay.SendPeerRPC(ctx, rec.ID, req)
	})

	start := time.Now()
	idCtx, idCancel := context.WithTimeout(pc.ctx, 8*time.Second)
	identity, err := client.Identity(idCtx)
	idCancel()
	if err != nil {
		return fmt.Errorf("relay identity check failed: %w", err)
	}
	if rec.ID != "" && identity.DeviceID != "" && identity.DeviceID != rec.ID {
		return fmt.Errorf("%w: expected %s, got %s over relay", ErrIdentityMismatch, rec.ID, identity.DeviceID)
	}
	latency := time.Since(start).Milliseconds()

	now := time.Now().UnixMilli()
	pc.mu.Lock()
	pc.online = true
	pc.connectedRoute = "relay"
	pc.latencyMs = latency
	pc.protocolVersion = identity.ProtocolVersion
	pc.capabilities = append([]string(nil), identity.Capabilities...)
	pc.accepting = identity.AcceptingDelegations
	pc.lastSeenAt = now
	pc.lastError = ""
	pc.activeClient = client
	pc.mu.Unlock()

	if identity.Name != "" || identity.OS != "" {
		pc.manager.store.UpdateCache(rec.ID, func(p *PeerRecord) {
			if identity.Name != "" {
				p.Name = identity.Name
			}
			if identity.OS != "" {
				p.OS = identity.OS
			}
			p.AcceptingDelegations = identity.AcceptingDelegations
			p.ProtocolVersion = identity.ProtocolVersion
			p.Capabilities = identity.Capabilities
		})
	}
	pc.manager.store.UpdateLastRoute(rec.ID, "relay", now)
	pc.manager.notifyChange()

	_ = relay.SetPeerRelayEvents(rec.ID, true)
	defer func() {
		_ = relay.SetPeerRelayEvents(rec.ID, false)
	}()

	go pc.syncAfterConnect(client)

	select {
	case <-disconnectCh:
		return fmt.Errorf("peer relay disconnected")
	case <-pc.ctx.Done():
		return pc.ctx.Err()
	}
}

func (pc *peerConn) pumpLocalEvents(
	ctx context.Context,
	subscribe func() (<-chan domain.RuntimeEvent, func()),
	enabled *atomic.Bool,
	writeJSON func(v any, timeout time.Duration) error,
) {
	ch, cancel := subscribe()
	defer cancel()

	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	batch := make([]domain.RuntimeEvent, 0, 64)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if !enabled.Load() {
			batch = batch[:0]
			return
		}
		toSend := append([]domain.RuntimeEvent(nil), batch...)
		batch = batch[:0]
		_ = writeJSON(remote.ClientMessage{
			Action: "peer_events",
			Events: toSend,
		}, 10*time.Second)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if !enabled.Load() {
				continue
			}
			batch = append(batch, remote.SlimEvent(ev))
			if len(batch) >= 128 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (pc *peerConn) recordSeqs(events []domain.RuntimeEvent) {
	pc.mu.Lock()
	for _, ev := range events {
		if ev.ThreadID == "" || ev.Seq == 0 {
			continue
		}
		if cur, tracked := pc.openThreads[ev.ThreadID]; tracked && ev.Seq > cur {
			pc.openThreads[ev.ThreadID] = ev.Seq
		}
	}
	pc.mu.Unlock()
}

func (pc *peerConn) syncAfterConnect(client *Client) {
	ctx, cancel := context.WithTimeout(pc.ctx, 20*time.Second)
	defer cancel()

	var refreshedProjects []PeerProject
	var refreshedProviders []domain.ProviderSnapshot
	if projs, err := client.Projects(ctx); err == nil {
		refreshedProjects = projs
		active := 0
		for _, p := range projs {
			active += p.RunningAgents
		}
		pc.mu.Lock()
		pc.activeAgents = active
		pc.mu.Unlock()
	}
	if provs, err := client.Models(ctx, false); err == nil {
		refreshedProviders = provs
	}
	if refreshedProjects != nil || refreshedProviders != nil {
		pc.manager.store.UpdateCache(pc.peerID, func(p *PeerRecord) {
			if refreshedProjects != nil {
				p.CachedProjects = refreshedProjects
			}
			if refreshedProviders != nil {
				p.CachedProviders = refreshedProviders
			}
		})
	}
	pc.manager.notifyChange()

	// Gap recovery for every open remote thread tracked locally.
	pc.mu.RLock()
	snapshot := make(map[string]uint64, len(pc.openThreads))
	for tid, seq := range pc.openThreads {
		snapshot[tid] = seq
	}
	pc.mu.RUnlock()

	for tid, lastSeq := range snapshot {
		if pc.ctx.Err() != nil {
			return
		}
		events, newLastSeq, err := client.ThreadSnapshot(ctx, tid)
		if err != nil {
			continue
		}
		var missing []domain.RuntimeEvent
		for _, ev := range events {
			if ev.Seq > lastSeq {
				missing = append(missing, ev)
			}
		}
		if len(missing) > 0 {
			pc.mu.Lock()
			if newLastSeq > pc.openThreads[tid] {
				pc.openThreads[tid] = newLastSeq
			}
			pc.mu.Unlock()
			pc.manager.dispatchEvents(pc.peerID, missing)
		}
	}
}

func (pc *peerConn) setOffline(err error) {
	pc.mu.Lock()
	wasOnline := pc.online
	pc.online = false
	pc.activeClient = nil
	if err != nil && !strings.Contains(err.Error(), "context canceled") {
		pc.lastError = err.Error()
	}
	pc.mu.Unlock()
	if wasOnline || err != nil {
		pc.manager.notifyChange()
	}
}
