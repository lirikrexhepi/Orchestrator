package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"composer/internal/domain"
	"composer/internal/files"
	"composer/internal/git"
	"composer/internal/logger"
	"composer/internal/mcp"
	"composer/internal/peers"
	"composer/internal/remote"
	"composer/internal/session"
	"composer/internal/slashcmd"
	"composer/internal/terminal"

	"github.com/gorilla/websocket"
)

const devicesChangedChannel = "devices:changed"
const devicePairedChannel = "device:paired"

// PairingBundle is returned to the UI when initiating a new desktop pairing.
type PairingBundle struct {
	Code           string             `json:"code"`
	URI            string             `json:"uri"`
	Scope          remote.ClientScope `json:"scope"`
	ExpiresAt      int64              `json:"expiresAt"`
	QRCodePNG      string             `json:"qrCodePng,omitempty"`
	Routes         []remote.PeerRoute `json:"routes"`
	TLSFingerprint string             `json:"tlsFingerprint,omitempty"`
	DeviceID       string             `json:"deviceId"`
	DeviceName     string             `json:"deviceName"`
}

// RemoteThreadLoad carries the hydrated snapshot of a remote thread.
type RemoteThreadLoad struct {
	HostID   string                `json:"hostId"`
	HostName string                `json:"hostName"`
	ThreadID string                `json:"threadId"`
	Events   []domain.RuntimeEvent `json:"events"`
	LastSeq  uint64                `json:"lastSeq"`
}

// RemoteSpawnResult returns details for a newly spawned remote agent.
type RemoteSpawnResult struct {
	HostID   string `json:"hostId"`
	HostName string `json:"hostName"`
	ThreadID string `json:"threadId"`
}

type peerDelegateDedup struct {
	res       remote.PeerDelegateResponse
	expiresAt time.Time
}

type peerState struct {
	mu           sync.RWMutex
	threadHost   map[string]string
	delegateSeen map[string]peerDelegateDedup
}

func newPeerState() *peerState {
	return &peerState{
		threadHost:   make(map[string]string),
		delegateSeen: make(map[string]peerDelegateDedup),
	}
}

func (a *App) initPeers() {
	if a.peerState == nil {
		a.peerState = newPeerState()
	}
	dir := configRoot()
	a.deviceIdentity = peers.LoadIdentity(dir)
	a.peerStore = peers.NewStore(dir)
	a.peerManager = peers.NewManager(a.deviceIdentity, a.peerStore)
	a.peerManager.SetCallbacks(a.onRemotePeerEvents, func() {
		a.emit(devicesChangedChannel)
	})
	a.peerManager.SetRelayBridge(a)
	if a.manager != nil {
		a.peerManager.SetLocalEventSource(a.manager.Bus().Subscribe)
	}
}

func (a *App) HasPeerSocket(deviceID string) bool {
	if a.remoteServer == nil {
		return false
	}
	return a.remoteServer.HasPeerSocket(deviceID)
}

func (a *App) PeerSocketDisconnectCh(deviceID string) <-chan struct{} {
	if a.remoteServer == nil {
		return nil
	}
	return a.remoteServer.PeerSocketDisconnectCh(deviceID)
}

func (a *App) SendPeerRPC(ctx context.Context, deviceID string, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error) {
	if a.remoteServer == nil {
		return remote.PeerRPCResponse{}, errors.New("remote server unavailable")
	}
	return a.remoteServer.SendPeerRPC(ctx, deviceID, req)
}

func (a *App) SetPeerRelayEvents(deviceID string, enabled bool) error {
	if a.remoteServer == nil {
		return errors.New("remote server unavailable")
	}
	return a.remoteServer.SetPeerRelayEvents(deviceID, enabled)
}

func (a *App) HandleLocalPeerRPC(ctx context.Context, callerID, callerName, callerOS string, scope remote.ClientScope, req remote.PeerRPCRequest) remote.PeerRPCResponse {
	if a.remoteServer == nil {
		return remote.PeerRPCResponse{ID: req.ID, Status: http.StatusServiceUnavailable, Error: "remote server unavailable"}
	}
	client := &remote.TrustedClient{
		ID:       "relay_" + callerID,
		DeviceID: callerID,
		Name:     callerName,
		OS:       callerOS,
		Kind:     remote.ClientDesktop,
		Scope:    remote.NormalizeScope(scope),
	}
	return a.remoteServer.HandlePeerRPC(ctx, client, req)
}

func (a *App) startPeers(ctx context.Context) {
	if a.peerManager == nil {
		a.initPeers()
	}
	if a.peerManager != nil {
		a.peerManager.SetRelayBridge(a)
		if a.manager != nil {
			a.peerManager.SetLocalEventSource(a.manager.Bus().Subscribe)
		}
	}
	a.peerManager.Start(ctx)
	if a.terminalServer != nil {
		a.terminalServer.SetRemoteDialer(a.dialRemoteTerminal)
	}
	// Backfill normalized GitRemote URLs for existing saved projects in the background
	// so multi-device repo correlation works immediately without re-adding folders.
	if a.projects != nil {
		go func() {
			for _, p := range a.projects.List() {
				if ctx != nil && ctx.Err() != nil {
					return
				}
				if p.IsGit && p.GitRemote == "" && !p.Missing {
					if gr := peers.ProjectGitRemote(ctx, p.Path); gr != "" {
						a.projects.SetGitRemote(p.ID, gr)
					}
				}
			}
		}()
	}
}

func (a *App) stopPeers() {
	if a.peerManager != nil {
		a.peerManager.Stop()
	}
}

// onRemotePeerEvents emits remote events straight to the local Wails UI, NEVER
// into the local session Bus or local history Recorder (zero echo loops).
func (a *App) onRemotePeerEvents(peerID string, events []domain.RuntimeEvent) {
	if a.headless || len(events) == 0 {
		return
	}
	a.emit(runtimeEventsChannel, events)
}

func (a *App) registerRemoteThreadHost(threadID, hostID string) {
	if threadID == "" || hostID == "" {
		return
	}
	if a.peerState == nil {
		a.peerState = newPeerState()
	}
	a.peerState.mu.Lock()
	a.peerState.threadHost[threadID] = hostID
	a.peerState.mu.Unlock()
}

func (a *App) unregisterRemoteThreadHost(threadID string) {
	if threadID == "" || a.peerState == nil {
		return
	}
	a.peerState.mu.Lock()
	delete(a.peerState.threadHost, threadID)
	a.peerState.mu.Unlock()
}

func (a *App) hostOfThread(threadID string) string {
	if threadID == "" || a.peerState == nil {
		return ""
	}
	a.peerState.mu.RLock()
	defer a.peerState.mu.RUnlock()
	return a.peerState.threadHost[threadID]
}

func (a *App) peerClient(ctx context.Context, hostID string) (*peers.Client, error) {
	if a.peerManager == nil {
		return nil, errors.New("peer manager not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return a.peerManager.Client(ctx, hostID)
}

func (a *App) remoteIdentityInfo() remote.IdentityInfo {
	if a.deviceIdentity == nil {
		return remote.IdentityInfo{ProtocolVersion: remote.CurrentProtocolVersion, Capabilities: remote.DefaultCapabilities, AcceptingDelegations: true}
	}
	id := a.deviceIdentity.Get()
	var routes []remote.PeerRoute
	fp := ""
	if a.remoteServer != nil {
		routes = a.remoteServer.AdvertisedRoutes()
		fp = a.remoteServer.TLSFingerprint()
	}
	accepting := true
	if a.peerStore != nil {
		accepting = a.peerStore.Prefs().AcceptingDelegations
	}
	return remote.IdentityInfo{
		DeviceID:             id.ID,
		Name:                 id.Name,
		OS:                   id.OS,
		ProtocolVersion:      id.ProtocolVersion,
		Capabilities:         id.Capabilities,
		TLSFingerprint:       fp,
		AcceptingDelegations: accepting,
		Routes:               routes,
	}
}

func (a *App) remoteDeviceStatus() remote.DeviceStatusPayload {
	id := a.deviceIdentity.Get()
	prefs := a.peerStore.Prefs()
	active := 0
	if a.orchestrator != nil {
		for _, ag := range a.orchestrator.ListAgents() {
			if ag.Live && ag.State == domain.TaskRunning {
				active++
			}
		}
	}
	return remote.DeviceStatusPayload{
		DeviceID:             id.ID,
		Name:                 id.Name,
		OS:                   id.OS,
		AcceptingDelegations: prefs.AcceptingDelegations,
		KeepAwakeForPeers:    prefs.KeepAwakeForPeers,
		ActiveAgents:         active,
	}
}

func (a *App) remoteUpdateDevicePrefs(update remote.DevicePrefsUpdate) (remote.DeviceStatusPayload, error) {
	_, err := a.peerStore.UpdatePrefs(func(p *peers.LocalPreferences) {
		if update.AcceptingDelegations != nil {
			p.AcceptingDelegations = *update.AcceptingDelegations
		}
		if update.KeepAwakeForPeers != nil {
			p.KeepAwakeForPeers = *update.KeepAwakeForPeers
		}
	})
	if err != nil {
		return remote.DeviceStatusPayload{}, err
	}
	a.emit(devicesChangedChannel)
	return a.remoteDeviceStatus(), nil
}

// GetLocalDevice returns this machine's persistent identity.
func (a *App) GetLocalDevice() peers.DeviceIdentity {
	if a.deviceIdentity == nil {
		a.initPeers()
	}
	return a.deviceIdentity.Get()
}

// RenameLocalDevice updates this machine's display name.
func (a *App) RenameLocalDevice(name string) (peers.DeviceIdentity, error) {
	if a.deviceIdentity == nil {
		a.initPeers()
	}
	id, err := a.deviceIdentity.Rename(name)
	if err == nil {
		a.emit(devicesChangedChannel)
	}
	return id, err
}

// ListDevices returns this machine plus every paired desktop peer with live status.
func (a *App) ListDevices() []peers.DeviceView {
	if a.peerManager == nil {
		a.initPeers()
	}
	id := a.deviceIdentity.Get()
	prefs := a.peerStore.Prefs()
	localProvs := []domain.ProviderSnapshot{}
	if a.registry != nil {
		for _, snap := range a.registry.Snapshots() {
			if snap.Availability == domain.AvailabilityReady {
				localProvs = append(localProvs, snap)
			}
		}
	}
	localProjs := []peers.PeerProject{}
	if a.projects != nil {
		for _, p := range a.projects.List() {
			localProjs = append(localProjs, peers.PeerProject{
				ID:        p.ID,
				Name:      p.Name,
				Path:      p.Path,
				IsGit:     p.IsGit,
				GitRemote: p.GitRemote,
			})
		}
	}
	active := 0
	if a.orchestrator != nil {
		for _, ag := range a.orchestrator.ListAgents() {
			if ag.Live && ag.State == domain.TaskRunning {
				active++
			}
		}
	}
	self := peers.DeviceView{
		ID:                   id.ID,
		Name:                 id.Name,
		OS:                   id.OS,
		IsSelf:               true,
		Online:               true,
		Scope:                remote.ScopeFull,
		AcceptingDelegations: prefs.AcceptingDelegations,
		ActiveAgents:         active,
		ProtocolVersion:      id.ProtocolVersion,
		Capabilities:         id.Capabilities,
		Providers:            localProvs,
		Projects:             localProjs,
	}
	out := make([]peers.DeviceView, 0, 1)
	out = append(out, self)
	out = append(out, a.peerManager.ListPeers()...)
	return out
}

// StartDevicePairing starts the remote gateway (if stopped) and generates a
// 10-minute single-use pairing code and URI bundle for another desktop.
func (a *App) StartDevicePairing(scope string) (PairingBundle, error) {
	if a.remoteServer == nil || !a.remoteServer.Info().Enabled {
		if _, err := a.StartRemoteServer(4545); err != nil {
			return PairingBundle{}, err
		}
	}
	if a.remoteServer != nil {
		refreshCtx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		a.remoteServer.RefreshEndpoints(refreshCtx)
		cancel()
	}
	sc := remote.NormalizeScope(remote.ClientScope(scope))
	offer := a.remoteServer.Auth().StartPairing(sc)
	id := a.remoteIdentityInfo()
	bundle := PairingBundle{
		Code:           offer.Code,
		Scope:          offer.Scope,
		ExpiresAt:      offer.ExpiresAt,
		Routes:         id.Routes,
		TLSFingerprint: id.TLSFingerprint,
		DeviceID:       id.DeviceID,
		DeviceName:     id.Name,
	}
	raw, _ := json.Marshal(map[string]any{
		"code":   offer.Code,
		"routes": id.Routes,
		"fp":     id.TLSFingerprint,
		"id":     id.DeviceID,
		"name":   id.Name,
	})
	uri := "orch://pair?d=" + base64.RawURLEncoding.EncodeToString(raw)
	bundle.URI = uri
	if qr, err := remote.GenerateQRCodePNG(uri); err == nil {
		bundle.QRCodePNG = qr
	}
	return bundle, nil
}

// PairWithDevice accepts an `orch://pair?d=...` URI or JSON bundle and completes
// a 1-step (optionally mutual) pairing handshake over verified TLS/Tailscale transport.
func (a *App) PairWithDevice(bundleInput string, mutual bool) (peers.DeviceView, error) {
	trimmed := strings.TrimSpace(bundleInput)
	if trimmed == "" {
		return peers.DeviceView{}, errors.New("paste a pairing link from the other computer")
	}

	var payload struct {
		Code   string             `json:"code"`
		Routes []remote.PeerRoute `json:"routes"`
		FP     string             `json:"fp"`
		ID     string             `json:"id"`
		Name   string             `json:"name"`
	}
	if strings.HasPrefix(trimmed, "orch://pair") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return peers.DeviceView{}, fmt.Errorf("invalid pairing link: %w", err)
		}
		decoded, err := base64.RawURLEncoding.DecodeString(u.Query().Get("d"))
		if err != nil {
			return peers.DeviceView{}, fmt.Errorf("corrupted pairing link: %w", err)
		}
		if err := json.Unmarshal(decoded, &payload); err != nil {
			return peers.DeviceView{}, fmt.Errorf("invalid pairing link data: %w", err)
		}
	} else if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
			return peers.DeviceView{}, fmt.Errorf("invalid pairing JSON: %w", err)
		}
	} else {
		return peers.DeviceView{}, errors.New("paste the full pairing link copied from the other computer")
	}
	if payload.Code == "" || len(payload.Routes) == 0 {
		return peers.DeviceView{}, errors.New("pairing link is missing code or reachable routes")
	}

	if mutual {
		if a.remoteServer == nil || !a.remoteServer.Info().Enabled {
			_, _ = a.StartRemoteServer(4545)
		}
		if a.remoteServer != nil {
			refreshCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			a.remoteServer.RefreshEndpoints(refreshCtx)
			cancel()
		}
	}

	self := a.remoteIdentityInfo()
	if payload.ID != "" && payload.ID == self.DeviceID {
		return peers.DeviceView{}, errors.New("cannot pair a computer with itself")
	}

	probeRecord := peers.PeerRecord{
		ID:             payload.ID,
		Name:           payload.Name,
		Routes:         payload.Routes,
		TLSFingerprint: payload.FP,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	routeURL, _, err := peers.VerifyAndSelectRoute(ctx, probeRecord)
	if err != nil {
		return peers.DeviceView{}, fmt.Errorf("could not reach other device: %w", err)
	}

	reverseToken := ""
	if mutual && a.remoteServer != nil && a.remoteServer.Info().Enabled {
		reverseToken = remote.GenerateToken()
		a.remoteServer.Auth().RegisterClientWithToken(payload.ID, payload.Name, "", remote.ClientDesktop, remote.ScopeFull, reverseToken)
	}

	reqBody := remote.PairExchangeRequest{
		PairCode:             payload.Code,
		ClientDeviceID:       self.DeviceID,
		ClientName:           self.Name,
		ClientOS:             self.OS,
		ClientKind:           remote.ClientDesktop,
		Mutual:               mutual && reverseToken != "",
		ClientRoutes:         self.Routes,
		ClientTLSFingerprint: self.TLSFingerprint,
		ReverseToken:         reverseToken,
		ClientProtoVersion:   self.ProtocolVersion,
		ClientCapabilities:   self.Capabilities,
	}
	raw, _ := json.Marshal(reqBody)
	httpClient := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: peers.TLSConfigForRoute(routeURL, payload.FP),
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(routeURL, "/")+"/api/pair/exchange", bytes.NewReader(raw))
	if err != nil {
		return peers.DeviceView{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		if reverseToken != "" && payload.ID != "" {
			a.remoteServer.Auth().RevokeByDeviceID(payload.ID)
		}
		return peers.DeviceView{}, err
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		if reverseToken != "" && payload.ID != "" {
			a.remoteServer.Auth().RevokeByDeviceID(payload.ID)
		}
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(bodyBytes, &errBody) == nil && errBody.Error != "" {
			return peers.DeviceView{}, errors.New(errBody.Error)
		}
		return peers.DeviceView{}, fmt.Errorf("pairing failed (HTTP %d)", resp.StatusCode)
	}

	var ex remote.PairExchangeResponse
	if err := json.Unmarshal(bodyBytes, &ex); err != nil {
		return peers.DeviceView{}, err
	}

	routes := append([]remote.PeerRoute(nil), payload.Routes...)
	seen := make(map[string]bool)
	for _, r := range routes {
		seen[r.URL] = true
	}
	for _, r := range ex.Routes {
		if !seen[r.URL] {
			routes = append(routes, r)
			seen[r.URL] = true
		}
	}

	rec := peers.PeerRecord{
		ID:                   ex.DeviceID,
		Name:                 ex.Name,
		OS:                   ex.OS,
		Routes:               routes,
		TLSFingerprint:       ex.TLSFingerprint,
		Token:                ex.Token,
		Scope:                ex.Scope,
		Enabled:              true,
		AcceptingDelegations: ex.AcceptingDelegations,
		ProtocolVersion:      ex.ProtocolVersion,
		Capabilities:         ex.Capabilities,
		LastWorkingRoute:     routeURL,
		LastSeenAt:           time.Now().UnixMilli(),
		AddedAt:              time.Now().UnixMilli(),
	}
	if err := a.peerManager.UpsertPeer(rec); err != nil {
		return peers.DeviceView{}, err
	}
	if reverseToken != "" && ex.DeviceID != "" && payload.ID != ex.DeviceID {
		a.remoteServer.Auth().RevokeByDeviceID(payload.ID)
		a.remoteServer.Auth().RegisterClientWithToken(ex.DeviceID, ex.Name, ex.OS, remote.ClientDesktop, ex.Scope, reverseToken)
	}
	a.peerManager.ProbeAll()
	a.emit(devicesChangedChannel)
	a.emit(devicePairedChannel, map[string]string{
		"deviceId": rec.ID,
		"name":     rec.Name,
		"os":       rec.OS,
	})
	return peers.DeviceView{
		ID:                   rec.ID,
		Name:                 rec.Name,
		OS:                   rec.OS,
		Online:               true,
		Scope:                rec.Scope,
		AcceptingDelegations: rec.AcceptingDelegations,
		ProtocolVersion:      rec.ProtocolVersion,
		Capabilities:         rec.Capabilities,
		LastSeenAt:           rec.LastSeenAt,
	}, nil
}

// DiscoverTailnetDevices lists online machines visible on the local Tailscale network.
func (a *App) DiscoverTailnetDevices() []remote.DiscoveredTailnetPeer {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return remote.DiscoverTailnetPeers(ctx)
}

// UnlinkDevice removes an outbound paired peer AND revokes any inbound credential for it.
func (a *App) UnlinkDevice(deviceID string) error {
	if a.peerManager != nil {
		a.peerManager.RemovePeer(deviceID)
	}
	if a.remoteServer != nil {
		a.remoteServer.Auth().RevokeByDeviceID(deviceID)
		a.remoteServer.DisconnectClient("", deviceID)
	}
	a.emit(devicesChangedChannel)
	return nil
}

// ListTrustedClients returns non-secret metadata for inbound clients allowed to reach this host.
func (a *App) ListTrustedClients() []remote.TrustedClientView {
	if a.remoteServer == nil {
		return []remote.TrustedClientView{}
	}
	return a.remoteServer.Auth().ListClients()
}

// RevokeTrustedClient revokes one inbound client without affecting phones or other devices.
func (a *App) RevokeTrustedClient(clientID string) error {
	if a.remoteServer == nil {
		return nil
	}
	a.remoteServer.Auth().RevokeClient(clientID)
	a.remoteServer.DisconnectClient(clientID, "")
	a.emit(devicesChangedChannel)
	return nil
}

// ListProvidersForHost returns ready providers for local ("") or a linked peer.
func (a *App) ListProvidersForHost(hostID string, force bool) ([]domain.ProviderSnapshot, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.ListProviders(force), nil
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		if rec, ok := a.peerStore.Get(hostID); ok && len(rec.CachedProviders) > 0 {
			return rec.CachedProviders, nil
		}
		return nil, err
	}
	snaps, err := client.Models(a.ctx, force)
	if err != nil {
		return nil, err
	}
	a.peerStore.UpdateCache(hostID, func(p *peers.PeerRecord) { p.CachedProviders = snaps })
	return snaps, nil
}

// ListProjectsForHost returns saved projects for local ("") or a linked peer.
func (a *App) ListProjectsForHost(hostID string) ([]peers.PeerProject, error) {
	if strings.TrimSpace(hostID) == "" {
		out := []peers.PeerProject{}
		if a.projects != nil {
			for _, p := range a.projects.List() {
				out = append(out, peers.PeerProject{ID: p.ID, Name: p.Name, Path: p.Path, IsGit: p.IsGit, GitRemote: p.GitRemote})
			}
		}
		return out, nil
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		if rec, ok := a.peerStore.Get(hostID); ok && len(rec.CachedProjects) > 0 {
			return rec.CachedProjects, nil
		}
		return nil, err
	}
	projs, err := client.Projects(a.ctx)
	if err != nil {
		return nil, err
	}
	a.peerStore.UpdateCache(hostID, func(p *peers.PeerRecord) { p.CachedProjects = projs })
	return projs, nil
}

// BrowseRemoteFolders browses folders on a paired peer for picking remote projects.
func (a *App) BrowseRemoteFolders(hostID, path string) (map[string]any, error) {
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return nil, err
	}
	return client.Folders(a.ctx, path)
}

// AddRemoteProject remembers a folder on a paired peer without changing the peer's active project.
func (a *App) AddRemoteProject(hostID, path string) (peers.PeerProject, error) {
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return peers.PeerProject{}, err
	}
	proj, err := client.AddProject(a.ctx, path)
	if err != nil {
		return peers.PeerProject{}, err
	}
	a.emit(devicesChangedChannel)
	return proj, nil
}

// ListRemoteThreads returns thread summaries from one peer (or all online peers if hostID is empty).
func (a *App) ListRemoteThreads(hostID string) ([]remote.ThreadSummary, error) {
	if a.peerManager == nil {
		return []remote.ThreadSummary{}, nil
	}
	var targets []string
	if strings.TrimSpace(hostID) != "" {
		targets = []string{hostID}
	} else {
		for _, dv := range a.peerManager.ListPeers() {
			if dv.Online {
				targets = append(targets, dv.ID)
			}
		}
	}
	var out []remote.ThreadSummary
	for _, tid := range targets {
		client, err := a.peerClient(a.ctx, tid)
		if err != nil {
			continue
		}
		threads, err := client.Threads(a.ctx)
		if err != nil {
			continue
		}
		for i := range threads {
			threads[i].HostID = tid
			a.registerRemoteThreadHost(threads[i].ThreadID, tid)
		}
		out = append(out, threads...)
	}
	if out == nil {
		out = []remote.ThreadSummary{}
	}
	return out, nil
}

// LoadRemoteThread fetches a thread's snapshot from its owning peer and registers
// it for live WS streaming & reconnect gap recovery.
func (a *App) LoadRemoteThread(hostID, threadID string) (RemoteThreadLoad, error) {
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return RemoteThreadLoad{}, err
	}
	events, lastSeq, err := client.ThreadSnapshot(a.ctx, threadID)
	if err != nil {
		return RemoteThreadLoad{}, err
	}
	a.registerRemoteThreadHost(threadID, hostID)
	a.peerManager.TrackOpenThread(hostID, threadID, lastSeq)
	name := hostID
	if rec, ok := a.peerStore.Get(hostID); ok {
		name = rec.Name
	}
	return RemoteThreadLoad{
		HostID:   hostID,
		HostName: name,
		ThreadID: threadID,
		Events:   events,
		LastSeq:  lastSeq,
	}, nil
}

// DetachRemoteThread closes local tracking for a remote thread without stopping it on the host.
func (a *App) DetachRemoteThread(hostID, threadID string) {
	if a.peerManager != nil && hostID != "" {
		a.peerManager.UntrackOpenThread(hostID, threadID)
	}
	a.unregisterRemoteThreadHost(threadID)
}

func (a *App) uploadFilesToPeer(ctx context.Context, client *peers.Client, localFiles []domain.FileRef) ([]domain.FileRef, error) {
	if len(localFiles) == 0 {
		return nil, nil
	}
	out := make([]domain.FileRef, 0, len(localFiles))
	for _, f := range localFiles {
		raw, err := os.ReadFile(f.Path)
		if err != nil {
			return nil, fmt.Errorf("read attachment %s: %w", filepath.Base(f.Path), err)
		}
		if len(raw) > 18<<20 {
			return nil, fmt.Errorf("attachment %s exceeds remote 18 MiB limit", filepath.Base(f.Path))
		}
		b64 := base64.StdEncoding.EncodeToString(raw)
		ref, err := client.UploadFile(ctx, filepath.Base(f.Path), f.MIME, b64)
		if err != nil {
			return nil, fmt.Errorf("upload attachment %s: %w", filepath.Base(f.Path), err)
		}
		out = append(out, ref)
	}
	return out, nil
}

// SpawnRemoteAgent uploads any local staged attachments and spawns a new agent on hostID.
func (a *App) SpawnRemoteAgent(hostID string, req remote.NewAgentRequest) (RemoteSpawnResult, error) {
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return RemoteSpawnResult{}, err
	}
	remoteFiles, err := a.uploadFilesToPeer(a.ctx, client, req.Files)
	if err != nil {
		return RemoteSpawnResult{}, err
	}
	req.Files = remoteFiles
	threadID, err := client.NewAgent(a.ctx, req)
	if err != nil {
		return RemoteSpawnResult{}, err
	}
	a.registerRemoteThreadHost(threadID, hostID)
	a.peerManager.TrackOpenThread(hostID, threadID, 0)
	name := hostID
	if rec, ok := a.peerStore.Get(hostID); ok {
		name = rec.Name
	}
	return RemoteSpawnResult{HostID: hostID, HostName: name, ThreadID: threadID}, nil
}

// SendRemoteTurn uploads staged local files and delivers a turn directly to hostID.
func (a *App) SendRemoteTurn(hostID, threadID, text string, localFiles []domain.FileRef, choice *remote.ModelChoice) error {
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	remoteFiles, err := a.uploadFilesToPeer(a.ctx, client, localFiles)
	if err != nil {
		return err
	}
	a.registerRemoteThreadHost(threadID, hostID)
	return client.SendThread(a.ctx, threadID, text, remoteFiles, choice)
}

func (a *App) ListSlashCommandsForHost(hostID, driver, cwd string) []slashcmd.Command {
	if strings.TrimSpace(hostID) == "" {
		return a.ListSlashCommands(driver, cwd)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return []slashcmd.Command{}
	}
	cmds, err := client.SlashCommands(a.ctx, driver, cwd)
	if err != nil {
		return []slashcmd.Command{}
	}
	return cmds
}

// Host-aware Git & Files bindings
func (a *App) GitOverviewForHost(hostID, root string) ([]domain.WorktreeChanges, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.GitOverviewAt(root)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return nil, err
	}
	return client.GitOverview(a.ctx, root)
}

func (a *App) GitFileDiffForHost(hostID, checkout, file string, staged bool) (domain.DiffFile, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.GitFileDiff(checkout, file, staged)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return domain.DiffFile{}, err
	}
	return client.GitFileDiff(a.ctx, checkout, file, staged)
}

func (a *App) GitCommitDiffForHost(hostID, checkout, sha string) ([]domain.DiffFile, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.GitCommitDiff(checkout, sha)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return nil, err
	}
	return client.GitCommitDiff(a.ctx, checkout, sha)
}

func (a *App) GitStageForHost(hostID, checkout string, paths []string) error {
	if strings.TrimSpace(hostID) == "" {
		return a.GitStage(checkout, paths)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	return client.GitStage(a.ctx, checkout, paths, true)
}

func (a *App) GitUnstageForHost(hostID, checkout string, paths []string) error {
	if strings.TrimSpace(hostID) == "" {
		return a.GitUnstage(checkout, paths)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	return client.GitStage(a.ctx, checkout, paths, false)
}

func (a *App) GitCommitForHost(hostID, checkout, summary, description string) error {
	if strings.TrimSpace(hostID) == "" {
		return a.GitCommit(checkout, summary, description)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(summary)
	if strings.TrimSpace(description) != "" {
		msg += "\n\n" + strings.TrimSpace(description)
	}
	_, err = client.GitCommit(a.ctx, checkout, msg)
	return err
}

func (a *App) GitPushForHost(hostID, checkout string) error {
	if strings.TrimSpace(hostID) == "" {
		return a.GitPush(checkout)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	return client.GitPush(a.ctx, checkout)
}

func (a *App) GitPullRequestURLForHost(hostID, checkout string) (string, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.GitPullRequestURL(checkout)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return "", err
	}
	return client.GitPRURL(a.ctx, checkout)
}

func (a *App) ResolveFileReposForHost(hostID string, paths []string) map[string]FileRepoScope {
	if strings.TrimSpace(hostID) == "" {
		return a.ResolveFileRepos(paths)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return map[string]FileRepoScope{}
	}
	raw, err := client.ResolveFileRepos(a.ctx, paths)
	if err != nil {
		return map[string]FileRepoScope{}
	}
	b, _ := json.Marshal(raw)
	var out map[string]FileRepoScope
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = map[string]FileRepoScope{}
	}
	return out
}

func (a *App) ProjectTreeForHost(hostID, root, dir string) ([]files.Entry, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.ProjectTree(root, dir)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return nil, err
	}
	return client.Tree(a.ctx, root, dir)
}

func (a *App) ProjectTreeStatusForHost(hostID, root string) (files.TreeStatus, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.ProjectTreeStatus(root)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return files.TreeStatus{}, err
	}
	return client.TreeStatus(a.ctx, root)
}

func (a *App) ProjectFileForHost(hostID, root, path string) (files.Content, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.ProjectFile(root, path)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return files.Content{}, err
	}
	return client.ReadFile(a.ctx, root, path)
}

// Host-aware Terminal bindings + loopback WS relay
func (a *App) TerminalOpenForHost(hostID, threadID, cwd, title string, cols, rows int) (terminal.SessionInfo, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.TerminalOpen(threadID, cwd, title, cols, rows)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return terminal.SessionInfo{}, err
	}
	return client.TerminalOpen(a.ctx, threadID, cwd, title, cols, rows)
}

func (a *App) TerminalListForHost(hostID, threadID string) []terminal.SessionInfo {
	if strings.TrimSpace(hostID) == "" {
		return a.TerminalList(threadID)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return []terminal.SessionInfo{}
	}
	list, err := client.TerminalList(a.ctx, threadID)
	if err != nil {
		return []terminal.SessionInfo{}
	}
	return list
}

func (a *App) TerminalResizeForHost(hostID, id string, cols, rows int) error {
	if strings.TrimSpace(hostID) == "" {
		return a.TerminalResize(id, cols, rows)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	return client.TerminalResize(a.ctx, id, cols, rows)
}

func (a *App) TerminalCloseForHost(hostID, id string) error {
	if strings.TrimSpace(hostID) == "" {
		return a.TerminalClose(id)
	}
	client, err := a.peerClient(a.ctx, hostID)
	if err != nil {
		return err
	}
	return client.TerminalClose(a.ctx, id)
}

func (a *App) TerminalRemoteWSURL(hostID, termID string) TerminalEndpointInfo {
	ep := a.TerminalEndpoint()
	if ep.WSURL == "" || hostID == "" || termID == "" {
		return TerminalEndpointInfo{}
	}
	u, err := url.Parse(ep.WSURL)
	if err != nil {
		return TerminalEndpointInfo{}
	}
	u.Path = "/remote-ws"
	q := u.Query()
	q.Set("host", hostID)
	q.Set("id", termID)
	q.Set("token", ep.Token)
	u.RawQuery = q.Encode()
	return TerminalEndpointInfo{WSURL: u.String(), Token: ep.Token}
}

func (a *App) dialRemoteTerminal(ctx context.Context, hostID, termID string) (*websocket.Conn, error) {
	client, err := a.peerClient(ctx, hostID)
	if err != nil {
		return nil, err
	}
	return client.DialTerminalWS(ctx, termID)
}

// Receiver-side helpers for remote gateway hooks
func (a *App) remoteResolveProjectByGitOrPath(ctx context.Context, gitRemote, requestedPath string) (string, error) {
	if a.projects == nil {
		return "", errors.New("projects store unavailable")
	}
	normWanted := peers.NormalizeGitRemote(gitRemote)
	for _, p := range a.projects.List() {
		if requestedPath != "" && strings.EqualFold(filepath.Clean(p.Path), filepath.Clean(requestedPath)) {
			return p.Path, nil
		}
		if normWanted != "" {
			r := p.GitRemote
			if r == "" && p.IsGit {
				r = peers.ProjectGitRemote(ctx, p.Path)
				if r != "" {
					a.projects.SetGitRemote(p.ID, r)
				}
			}
			if r != "" && r == normWanted {
				return p.Path, nil
			}
		}
	}
	if requestedPath != "" {
		if root, err := a.treeRoot(ctx, requestedPath); err == nil {
			return root, nil
		}
	}
	return "", fmt.Errorf("matching project not found on this device (gitRemote=%q, path=%q)", gitRemote, requestedPath)
}

func (a *App) remoteWorktreeProbe(ctx context.Context, req remote.WorktreeProbeRequest) (remote.WorktreeProbeResponse, error) {
	repoPath, err := a.remoteResolveProjectByGitOrPath(ctx, req.GitRemote, req.Path)
	if err != nil {
		return remote.WorktreeProbeResponse{Found: false, Error: err.Error()}, nil
	}
	branch, shas, err := peers.RepoRecentSHAs(ctx, repoPath, peers.ProbeSHALimit)
	if err != nil {
		return remote.WorktreeProbeResponse{Found: true, ProjectPath: repoPath, Error: err.Error()}, nil
	}
	return remote.WorktreeProbeResponse{
		Found:         true,
		ProjectPath:   repoPath,
		DefaultBranch: branch,
		KnownSHAs:     shas,
	}, nil
}

func (a *App) remoteSyncWorktree(ctx context.Context, req remote.SyncWorktreeRequest) (remote.SyncWorktreeResponse, error) {
	repoPath, err := a.remoteResolveProjectByGitOrPath(ctx, req.GitRemote, req.ProjectPath)
	if err != nil {
		return remote.SyncWorktreeResponse{}, err
	}
	wtRoot, err := git.WorktreeRoot(repoPath)
	if err != nil {
		return remote.SyncWorktreeResponse{}, err
	}
	// Best-effort GC of old finished offload worktrees.
	active := make(map[string]bool)
	if a.manager != nil {
		for _, sess := range a.manager.Sessions() {
			if sess.Cwd != "" {
				active[strings.ToLower(filepath.Clean(sess.Cwd))] = true
			}
		}
	}
	go peers.PruneOffloadWorktrees(context.Background(), repoPath, wtRoot, active, peers.OffloadRetention)

	return peers.ApplyWorkingTreePayload(ctx, repoPath, wtRoot, req)
}

func (a *App) remoteServeMedia(ctx context.Context, threadID, mediaID string) (io.ReadCloser, string, string, error) {
	if a.artifactSrv == nil {
		return nil, "", "", errors.New("media unavailable")
	}
	if _, err := a.ResolveShownMedia(threadID, mediaID); err != nil {
		return nil, "", "", err
	}
	registered, ok := a.artifactSrv.lookupShownMedia(mediaID)
	if !ok {
		return nil, "", "", errors.New("media not found")
	}
	validated, err := mcp.ValidateMediaFile(registered, "")
	if err != nil {
		return nil, "", "", err
	}
	f, err := os.Open(validated.Path)
	if err != nil {
		return nil, "", "", err
	}
	return f, validated.MimeType, validated.Name, nil
}

func (a *App) remotePeerMCPDelegate(ctx context.Context, req remote.PeerDelegateRequest, clientScope remote.ClientScope) (remote.PeerDelegateResponse, error) {
	if clientScope == remote.ScopeReadOnly {
		return remote.PeerDelegateResponse{}, errors.New("read-only peer link cannot delegate tasks")
	}
	if a.peerStore != nil && !a.peerStore.Prefs().AcceptingDelegations {
		return remote.PeerDelegateResponse{}, errors.New("this device is currently paused from accepting remote delegations")
	}
	if req.IdempotencyKey != "" {
		a.peerState.mu.Lock()
		now := time.Now()
		for k, v := range a.peerState.delegateSeen {
			if now.After(v.expiresAt) {
				delete(a.peerState.delegateSeen, k)
			}
		}
		if prev, exists := a.peerState.delegateSeen[req.CallerHostID+":"+req.IdempotencyKey]; exists {
			a.peerState.mu.Unlock()
			return prev.res, nil
		}
		a.peerState.mu.Unlock()
	}

	cwd := req.WorktreePath
	if cwd == "" && req.GitRemote != "" {
		if matched, err := a.remoteResolveProjectByGitOrPath(ctx, req.GitRemote, req.Cwd); err == nil {
			cwd = matched
		}
	}
	if cwd == "" {
		cwd = req.Cwd
	}
	if cwd == "" {
		cwd = a.generalChatDir()
	}

	// Verify requested driver is genuinely ready on this host.
	driver := req.Driver
	if err := a.ensureDriverReadyLocally(driver); err != nil {
		return remote.PeerDelegateResponse{}, err
	}

	// Permission ceiling clamps downward; default safe if unset.
	perm := req.Permission
	if perm == "" {
		perm = domain.PermissionDefault
	}

	// Stamp OriginHostID so A->B->C chaining is always blocked even if CallerHostID was omitted.
	originHost := strings.TrimSpace(req.CallerHostID)
	if originHost == "" {
		originHost = "remote"
	}

	// Spawn via local spawner with OriginHostID stamped so A->B->C chaining is blocked.
	childThreadID := a.spawner.NextThreadID()
	request := session.SpawnRequest{
		ThreadID:       childThreadID,
		Title:          req.Title,
		Prompt:         req.Prompt,
		Driver:         driver,
		Model:          req.Model,
		Cwd:            cwd,
		Permission:     perm,
		IsSubagent:     true,
		Subagent:       true,
		ParentThreadID: req.CallerThreadID,
		Hidden:         true,
		OriginHostID:   originHost,
	}
	opts := session.SpawnOptions{
		Driver:         driver,
		Model:          req.Model,
		Cwd:            cwd,
		UseWorktree:    req.UseWorktree && req.WorktreePath == "",
		Permission:     perm,
		Subagent:       true,
		ParentThreadID: req.CallerThreadID,
		Hidden:         true,
		OriginHostID:   originHost,
	}
	res, err := a.spawner.Spawn(ctx, []session.SpawnRequest{request}, opts)
	if err != nil {
		return remote.PeerDelegateResponse{}, err
	}
	if len(res.Tasks) == 0 {
		return remote.PeerDelegateResponse{}, errors.New("no task was spawned")
	}
	task := res.Tasks[0]
	branch := ""
	taskCwd := cwd
	if task.Worktree != nil {
		branch = task.Worktree.Branch
		if task.Worktree.Path != "" {
			taskCwd = task.Worktree.Path
		}
	}
	if a.sessionService != nil {
		_ = a.sessionService.CreateSession(ctx, task.ThreadID, task.Title, task.Dir(taskCwd), string(task.Driver), task.Model, branch)
	}
	out := remote.PeerDelegateResponse{
		ThreadID: task.ThreadID,
		Title:    task.Title,
		Driver:   string(task.Driver),
		Model:    task.Model,
		Cwd:      taskCwd,
		Branch:   branch,
		Status:   "running",
	}
	if req.IdempotencyKey != "" {
		a.peerState.mu.Lock()
		a.peerState.delegateSeen[req.CallerHostID+":"+req.IdempotencyKey] = peerDelegateDedup{
			res:       out,
			expiresAt: time.Now().Add(10 * time.Minute),
		}
		a.peerState.mu.Unlock()
	}
	logger.Infof("Peers", "Accepted delegated task %s (%s) from host %s", out.ThreadID, out.Driver, req.CallerHostID)
	return out, nil
}

func (a *App) ensureDriverReadyLocally(driver domain.DriverKind) error {
	if a.registry == nil {
		return nil
	}
	var ready []string
	found := false
	for _, s := range a.registry.Snapshots() {
		if s.Availability != domain.AvailabilityReady {
			continue
		}
		ready = append(ready, string(s.Driver))
		if s.Driver == driver {
			found = true
		}
	}
	if found {
		return nil
	}
	devName := "this device"
	if a.deviceIdentity != nil {
		devName = a.deviceIdentity.Get().Name
	}
	readyList := "none"
	if len(ready) > 0 {
		readyList = strings.Join(ready, ", ")
	}
	var alternatives []string
	if a.peerManager != nil {
		for _, dv := range a.peerManager.ListPeers() {
			if !dv.Online {
				continue
			}
			for _, p := range dv.Providers {
				if p.Availability == domain.AvailabilityReady && p.Driver == driver {
					alternatives = append(alternatives, fmt.Sprintf("%s (id: %s)", dv.Name, dv.ID))
					break
				}
			}
		}
	}
	if len(alternatives) > 0 {
		return fmt.Errorf("provider %q is not available on %s (ready locally: %s). Online linked devices with %q: %s. Pass device to run there",
			driver, devName, readyList, driver, strings.Join(alternatives, ", "))
	}
	return fmt.Errorf("provider %q is not available on %s (ready locally: %s)", driver, devName, readyList)
}

func hashIdempotencyKey(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}
