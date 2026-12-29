package remote

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"crypto/tls"

	"composer/internal/domain"
	"composer/internal/history"
	"composer/internal/logger"
	"composer/internal/projects"
	"composer/internal/session"

	"github.com/gorilla/websocket"
)

//go:embed all:mobile/dist
var webAssets embed.FS

type Server struct {
	mu           sync.RWMutex
	port         int
	auth         *AuthManager
	tunnel       *TunnelManager
	listener      net.Listener
	httpServer    *http.Server
	tlsListener   net.Listener
	tlsServer     *http.Server
	tlsCert       *LocalTLSCert
	tlsPort       int
	apiMux        *http.ServeMux
	clients       map[*websocket.Conn]*wsClient
	peerSockets   map[string]*wsClient
	pendingRPC    map[string]pendingRPCCall
	upgrader      websocket.Upgrader
	transcripts   transcriptCache
	epoch         int64
	localOnly     bool
	botsDirty     atomic.Bool
	botRuns       botLineCache
	manager       *session.Manager
	coordinator   *session.Coordinator
	orchestrator  *session.Constructor
	spawner       *session.Spawner
	projects      *projects.Store
	recorder      *history.Recorder
	history       *history.Store
	cancelFeed    func()
	running       bool
	hooks         Hooks
	previews      *PreviewManager
	local         *LocalControl
	notifier      *Notifier
	presence      map[*websocket.Conn]clientPresence
	cancelNotify  func()
	awake         awakeHold
	awakeStop     chan struct{}
	lastWorkAt    time.Time
	phoneLogs     *phoneLogStore
	disableFunnel bool
	listenHost    string
}

type wsClient struct {
	conn     *websocket.Conn
	clientID string
	deviceID string
	kind     ClientKind
	writeMu  sync.Mutex
	closedCh chan struct{}
	once     sync.Once
}

func (c *wsClient) markClosed() {
	c.once.Do(func() {
		close(c.closedCh)
	})
}

type clientPresence struct {
	threadID    string
	visible     bool
	keepAwake   bool
	at          time.Time
	lastVisible time.Time
}

func NewServer(
	port int,
	manager *session.Manager,
	coordinator *session.Coordinator,
	orchestrator *session.Constructor,
	spawner *session.Spawner,
	projectsStore *projects.Store,
	recorder *history.Recorder,
	historyStore *history.Store,
) *Server {
	if port < 0 {
		port = 4545
	}
	s := &Server{
		port:         port,
		auth:         NewAuthManager(),
		tunnel:       NewTunnelManager(port),
		previews:     NewPreviewManager(port),
		notifier:     NewNotifier(),
		presence:     make(map[*websocket.Conn]clientPresence),
		clients:      make(map[*websocket.Conn]*wsClient),
		peerSockets:  make(map[string]*wsClient),
		pendingRPC:   make(map[string]pendingRPCCall),
		manager:      manager,
		coordinator:  coordinator,
		orchestrator: orchestrator,
		spawner:      spawner,
		projects:     projectsStore,
		recorder:     recorder,
		history:      historyStore,
		phoneLogs:    newPhoneLogStore(""),
		epoch:        time.Now().UnixMilli(),
		upgrader: websocket.Upgrader{
			EnableCompression: true,
			CheckOrigin: func(r *http.Request) bool {
				return true // Allows mobile phone connecting over local LAN, Tailscale, or Cloudflare tunnel
			},
		},
	}
	s.previews.funnelBase = s.publicURL
	return s
}

func (s *Server) ServeLocally(port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running || port <= 0 {
		return
	}
	s.port, s.localOnly = port, true
}

func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}

	host := s.effectiveListenHostLocked()
	listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, s.port))
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("remote server failed to bind port %d: %w", s.port, err)
	}

	s.port = listener.Addr().(*net.TCPAddr).Port
	s.listener = listener
	s.running = true
	s.mu.Unlock()

	mux := s.ensureAPIMux()

	s.httpServer = &http.Server{
		Handler:      corsMiddleware(compressMiddleware(mux)),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// Optional secondary LAN TLS listener with pinned self-signed ECDSA cert
	// so non-Tailscale LAN peers stay encrypted without external CAs.
	s.startTLSListener(mux)

	// Start background event pump from orchestrator manager bus to connected clients
	events, cancel := s.manager.Bus().Subscribe()
	s.cancelFeed = cancel
	go s.broadcastEvents(events)

	s.notifier.subject = s.publicURL
	s.notifier.summaries = s.threadSummaries
	s.notifier.viewing = s.viewing
	notifyEvents, cancelNotify := s.manager.Bus().Subscribe()
	s.cancelNotify = cancelNotify
	go s.notifier.Run(notifyEvents)

	s.awakeStop = make(chan struct{})
	go s.watchAwake(s.awakeStop)

	// Publish through Tailscale Funnel (with Serve fallback) unless disabled (e.g. unit tests or local-only mode)
	s.mu.RLock()
	skipTunnel := s.localOnly || s.disableFunnel
	s.mu.RUnlock()
	if !skipTunnel {
		go s.tunnel.KeepPublicTunnel(ctx)
	}

	go func() {
		logger.Infof("RemoteServer", "Remote gateway listening on 0.0.0.0:%d (tls port %d)", s.port, s.tlsPort)
		if err := s.httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			logger.Errorf("RemoteServer", "HTTP server exited with error: %v", err)
		}
	}()

	return nil
}

// SetDisableTunnel disables spawning the tailscale CLI subprocess (used by tests).
func (s *Server) SetDisableTunnel(disable bool) {
	s.mu.Lock()
	s.disableFunnel = disable
	s.mu.Unlock()
}

// Auth returns the server's AuthManager.
func (s *Server) Auth() *AuthManager {
	return s.auth
}

// Port returns the active HTTP listen port.
func (s *Server) Port() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.port
}

// TLSPort returns the active pinned LAN TLS port (0 if unavailable).
func (s *Server) TLSPort() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tlsPort
}

// TLSFingerprint returns the SHA-256 hex fingerprint of the local LAN TLS cert.
func (s *Server) TLSFingerprint() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.tlsCert == nil {
		return ""
	}
	return s.tlsCert.Fingerprint
}

// AdvertisedRoutes returns ordered transport routes peers can use to reach this host.
func (s *Server) AdvertisedRoutes() []PeerRoute {
	s.mu.RLock()
	port := s.port
	tlsPort := s.tlsPort
	tunnel := s.tunnel
	s.mu.RUnlock()

	var routes []PeerRoute
	if tunnel != nil {
		httpsURL, tsIP := tunnel.TailscaleEndpoints()
		if httpsURL != "" {
			routes = append(routes, PeerRoute{Kind: "tailscale_https", URL: strings.TrimRight(httpsURL, "/")})
		}
		if tsIP != "" && port > 0 {
			routes = append(routes, PeerRoute{Kind: "tailscale_ip", URL: fmt.Sprintf("http://%s:%d", tsIP, port)})
		}
	}
	if tlsPort > 0 {
		for _, ip := range localLANIPs() {
			routes = append(routes, PeerRoute{Kind: "lan_tls", URL: fmt.Sprintf("https://%s:%d", ip, tlsPort)})
		}
	}
	return routes
}

// SetListenHost overrides the bind address (defaults to 0.0.0.0, or 127.0.0.1 when tunnel is disabled).
func (s *Server) SetListenHost(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listenHost = strings.TrimSpace(host)
}

func (s *Server) effectiveListenHostLocked() string {
	if s.listenHost != "" {
		return s.listenHost
	}
	if s.disableFunnel {
		return "127.0.0.1"
	}
	return "0.0.0.0"
}

func (s *Server) effectiveListenHost() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.effectiveListenHostLocked()
}

// RefreshEndpoints quickly queries Tailscale for an active HTTPS URL and IPv4
// so newly generated pairing bundles immediately contain reachable tailnet routes.
func (s *Server) RefreshEndpoints(ctx context.Context) {
	s.mu.RLock()
	tunnel := s.tunnel
	skip := s.disableFunnel || s.localOnly
	s.mu.RUnlock()
	if tunnel == nil || skip {
		return
	}
	tunnel.RefreshEndpoints(ctx)
}

func (s *Server) startTLSListener(mux *http.ServeMux) {
	s.mu.RLock()
	certDir := ""
	if s.auth != nil && s.auth.storagePath != "" {
		certDir = filepath.Dir(s.auth.storagePath)
	}
	basePort := s.port
	disableFunnel := s.disableFunnel
	s.mu.RUnlock()

	lc, err := LoadOrCreateLocalTLSCert(certDir)
	if err != nil {
		logger.Errorf("RemoteServer", "LAN TLS cert unavailable: %v", err)
		return
	}
	host := s.effectiveListenHost()
	var ln net.Listener
	if !disableFunnel && basePort > 0 {
		// Use deterministic port+2 (4547 when HTTP is 4545, skipping 4546 used by
		// --local-only mode) so Windows Firewall rules and paired routes stay stable.
		ln, err = net.Listen("tcp", fmt.Sprintf("%s:%d", host, basePort+2))
	}
	if ln == nil {
		ln, err = net.Listen("tcp", fmt.Sprintf("%s:0", host))
	}
	if err != nil {
		logger.Errorf("RemoteServer", "LAN TLS listener unavailable: %v", err)
		return
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{lc.Certificate},
		MinVersion:   tls.VersionTLS12,
	}
	tlsLn := tls.NewListener(ln, tlsCfg)
	srv := &http.Server{
		Handler:      corsMiddleware(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	s.mu.Lock()
	s.tlsCert = lc
	s.tlsListener = tlsLn
	s.tlsServer = srv
	s.tlsPort = ln.Addr().(*net.TCPAddr).Port
	s.mu.Unlock()

	go func() {
		if err := srv.Serve(tlsLn); err != nil && err != http.ErrServerClosed {
			logger.Errorf("RemoteServer", "LAN TLS server exited with error: %v", err)
		}
	}()
}

func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}

	if s.cancelFeed != nil {
		s.cancelFeed()
	}
	if s.cancelNotify != nil {
		s.cancelNotify()
	}

	if !s.localOnly {
		s.tunnel.Stop()
	}

	if s.awakeStop != nil {
		close(s.awakeStop)
		s.awakeStop = nil
	}
	s.applyAwake(false)

	if s.previews != nil {
		s.previews.StopAll()
	}

	if s.httpServer != nil {
		_ = s.httpServer.Close()
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	if s.tlsServer != nil {
		_ = s.tlsServer.Close()
	}
	if s.tlsListener != nil {
		_ = s.tlsListener.Close()
	}
	s.tlsPort = 0

	for client := range s.clients {
		_ = client.Close()
	}
	for _, wc := range s.peerSockets {
		wc.markClosed()
	}
	for id, call := range s.pendingRPC {
		close(call.ch)
		delete(s.pendingRPC, id)
	}
	s.clients = make(map[*websocket.Conn]*wsClient)
	s.peerSockets = make(map[string]*wsClient)
	s.pendingRPC = make(map[string]pendingRPCCall)
	s.running = false
	logger.Infof("RemoteServer", "Remote server stopped")
}

func (s *Server) ensureAPIMux() *http.ServeMux {
	s.mu.Lock()
	if s.apiMux != nil {
		mux := s.apiMux
		s.mu.Unlock()
		return mux
	}
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	s.apiMux = mux
	s.mu.Unlock()
	return mux
}

func (s *Server) SetStoragePath(path string) {
	if s != nil && s.auth != nil {
		s.auth.SetStoragePath(path)
	}
	if s != nil && s.phoneLogs != nil && path != "" {
		s.phoneLogs.setStorageDir(filepath.Dir(path))
	}
	if s != nil && s.notifier != nil && path != "" {
		if err := s.notifier.Load(filepath.Join(filepath.Dir(path), "remote_push.json")); err != nil {
			logger.Errorf("RemoteServer", "Push notifications unavailable: %v", err)
		}
	}
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	// Static web assets (SPA — serve index.html for all non-asset routes)
	webContent, err := fs.Sub(webAssets, "mobile/dist")
	if err == nil {
		fileServer := http.FileServer(http.FS(webContent))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			// Auto-set cookie if authenticated via URL param
			if token := r.URL.Query().Get("token"); token != "" && s.auth.Validate(token) {
				http.SetCookie(w, &http.Cookie{
					Name:     CookieName,
					Value:    token,
					Path:     "/",
					Expires:  time.Now().Add(30 * 24 * time.Hour),
					SameSite: http.SameSiteLaxMode,
				})
			}
			// For SPA: serve index.html for routes that don't match a real file
			path := r.URL.Path
			if path != "/" && !strings.HasPrefix(path, "/assets/") &&
				!strings.HasSuffix(path, ".svg") && !strings.HasSuffix(path, ".json") &&
				!strings.HasSuffix(path, ".png") && !strings.HasSuffix(path, ".ico") {
				// Try to open the file; if not found, serve index.html
				if f, ferr := webContent.Open(strings.TrimPrefix(path, "/")); ferr != nil {
					r.URL.Path = "/"
				} else {
					_ = f.Close()
				}
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	// Public unauthenticated metadata / single-use pairing exchange
	mux.HandleFunc("/api/identity", s.handleIdentity)
	mux.HandleFunc("/api/pair/exchange", s.handlePairExchange)

	// API routes
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/ws/ticket", s.requireAuth(s.handleWSTicket))
	mux.HandleFunc("/api/history", s.requireAuth(s.handleHistory))
	mux.HandleFunc("/api/agents", s.requireAuth(s.handleAgents))
	mux.HandleFunc("/api/projects", s.requireAuth(s.handleProjects))
	mux.HandleFunc("/api/agent/", s.requireAuth(s.handleAgentHistory))
	mux.HandleFunc("/api/coordinator/send", s.requireWrite(s.handleSendCoordinator))
	mux.HandleFunc("/api/coordinator/interrupt", s.requireWrite(s.handleInterruptCoordinator))
	mux.HandleFunc("/api/coordinator/new", s.requireWrite(s.handleNewCoordinator))
	mux.HandleFunc("/api/agent/send", s.requireWrite(s.handleSendAgent))
	mux.HandleFunc("/api/agent/stop", s.requireWrite(s.handleStopAgent))
	mux.HandleFunc("/api/approve", s.requireWrite(s.handleApprove))
	mux.HandleFunc("/api/question/answer", s.requireWrite(s.handleAnswerQuestion))
	mux.HandleFunc("/api/plan/execute", s.requireWrite(s.handleExecutePlan))
	mux.HandleFunc("/api/threads", s.requireAuth(s.handleThreads))
	mux.HandleFunc("/api/thread/delete", s.requireWrite(s.handleThreadDelete))
	mux.HandleFunc("/api/thread/rename", s.requireWrite(s.handleThreadRename))
	mux.HandleFunc("/api/thread/", s.requireAuth(s.handleThread))
	mux.HandleFunc("/api/models", s.requireAuth(s.handleModels))
	mux.HandleFunc("/api/models/account", s.requireAuth(s.handleAccountModels))
	mux.HandleFunc("/api/slash-commands", s.requireAuth(s.handleSlashCommands))
	mux.HandleFunc("/api/media", s.requireAuth(s.handleMedia))
	mux.HandleFunc("/api/send", s.requireWrite(s.handleThreadSend))
	mux.HandleFunc("/api/interrupt", s.requireWrite(s.handleThreadInterrupt))
	mux.HandleFunc("/api/agent/new", s.requireWrite(s.handleNewAgent))
	mux.HandleFunc("/api/upload", s.requireWrite(s.handleUpload))
	mux.HandleFunc("/api/upload/preview", s.requireAuth(s.handleUploadPreview))
	mux.HandleFunc("/api/servers", s.requireAuth(s.handleServers))
	mux.HandleFunc("/api/preview/start", s.requireWrite(s.handlePreviewStart))
	mux.HandleFunc("/api/preview/stop", s.requireWrite(s.handlePreviewStop))
	mux.HandleFunc("/api/devserver/start", s.requireWrite(s.handleDevServerStart))
	mux.HandleFunc("/api/devserver/status", s.requireAuth(s.handleDevServerStatus))
	mux.HandleFunc("/api/devserver/stop", s.requireWrite(s.handleDevServerStop))
	mux.HandleFunc("/api/pc/monitors", s.requireAuth(s.handleMonitors))
	mux.HandleFunc("/api/pc/monitors/off", s.requireWrite(s.handleMonitorsOff))
	mux.HandleFunc("/api/pc/monitors/auto", s.requireWrite(s.handleMonitorsAuto))
	mux.HandleFunc("/api/pc/diagnostics", s.requireAuth(s.handleDiagnostics))
	mux.HandleFunc("/api/pc/stats", s.requireAuth(s.handlePCStats))
	mux.HandleFunc("/api/phone/logs", s.requireAuth(s.handlePhoneLogs))
	mux.HandleFunc("/api/bots", s.requireAuth(s.handleBots))
	mux.HandleFunc("/api/bots/chat", s.requireAuth(s.handleBotChat))
	mux.HandleFunc("/api/bots/", s.requireAuth(s.handleBotAction))
	mux.HandleFunc("/api/device/status", s.requireAuth(s.handleDeviceStatus))
	mux.HandleFunc("/api/device/prefs", s.requireWrite(s.handleDevicePrefs))
	mux.HandleFunc("/api/terminal/open", s.requireWrite(s.handleTerminalOpen))
	mux.HandleFunc("/api/terminal/list", s.requireAuth(s.handleTerminalList))
	mux.HandleFunc("/api/terminal/resize", s.requireWrite(s.handleTerminalResize))
	mux.HandleFunc("/api/terminal/close", s.requireWrite(s.handleTerminalClose))
	mux.HandleFunc("/api/terminal/ws", s.handleTerminalWS)
	mux.HandleFunc("/api/peer/worktree-probe", s.requireWrite(s.handleWorktreeProbe))
	mux.HandleFunc("/api/peer/sync-worktree", s.requireWrite(s.handleSyncWorktree))
	mux.HandleFunc("/api/peer/mcp/delegate", s.requireWrite(s.handlePeerMCPDelegate))
	mux.HandleFunc("/api/peer/mcp/threads", s.requireAuth(s.handlePeerMCPListThreads))
	mux.HandleFunc("/api/peer/mcp/search", s.requireAuth(s.handlePeerMCPSearchThreads))
	mux.HandleFunc("/api/peer/mcp/read", s.requireAuth(s.handlePeerMCPReadThread))
	mux.HandleFunc("/api/peer/mcp/send", s.requireWrite(s.handlePeerMCPSendThread))
	mux.HandleFunc("/api/peer/mcp/stop", s.requireWrite(s.handlePeerMCPStopThread))
	mux.HandleFunc("/api/ws", s.handleWebSocket)
	mux.HandleFunc("/api/system/shutdown", s.requireWrite(s.handleSystemShutdown))
	mux.HandleFunc("/api/push/key", s.requireAuth(s.handlePushKey))
	mux.HandleFunc("/api/push/subscribe", s.requireWrite(s.handlePushSubscribe))
	mux.HandleFunc("/api/push/unsubscribe", s.requireWrite(s.handlePushUnsubscribe))
	mux.HandleFunc("/api/push/test", s.requireWrite(s.handlePushTest))
	s.registerWorkspaceRoutes(mux)
	mux.HandleFunc("/api/local/instance", s.handleLocalInstance)
	mux.HandleFunc("/api/local/shutdown", s.handleLocalShutdown)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if client, ok := ClientFromContext(r.Context()); ok {
			next(w, r.WithContext(WithClient(r.Context(), client)))
			return
		}
		client, ok := s.auth.AuthenticateClient(r)
		if !ok {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r.WithContext(WithClient(r.Context(), client)))
	}
}

func (s *Server) requireWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		client, ok := ClientFromContext(r.Context())
		if !ok {
			client, ok = s.auth.AuthenticateClient(r)
			if !ok {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
		}
		if client.Scope == ScopeReadOnly {
			http.Error(w, `{"error":"forbidden: read-only client"}`, http.StatusForbidden)
			return
		}
		next(w, r.WithContext(WithClient(r.Context(), client)))
	}
}

// DisconnectClient immediately closes active WebSockets belonging to a revoked client or device.
func (s *Server) DisconnectClient(clientID, deviceID string) {
	s.mu.Lock()
	var toClose []*websocket.Conn
	for conn, info := range s.clients {
		if (clientID != "" && info.clientID == clientID) || (deviceID != "" && info.deviceID == deviceID) {
			toClose = append(toClose, conn)
			delete(s.clients, conn)
			delete(s.presence, conn)
		}
	}
	s.mu.Unlock()
	for _, conn := range toClose {
		_ = conn.Close()
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if !s.auth.AuthenticateRequest(r) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"authenticated": false})
		return
	}

	activeProj := ""
	if s.projects != nil {
		if p, ok := s.projects.Active(); ok {
			activeProj = p.Name
		}
	}

	var agents []session.AgentView
	if s.orchestrator != nil {
		agents = s.orchestrator.ListAgents()
	}
	running := 0
	for _, a := range agents {
		if a.State == domain.TaskRunning {
			running++
		}
	}

	deviceName, deviceOS := "", runtime.GOOS
	if hook := s.currentHooks().Identity; hook != nil {
		info := hook()
		deviceName = strings.TrimSpace(info.Name)
		if osName := strings.TrimSpace(info.OS); osName != "" {
			deviceOS = osName
		}
	}
	if deviceName == "" {
		if host, err := os.Hostname(); err == nil {
			deviceName = strings.TrimSpace(host)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(RemoteStatus{
		Project:       activeProj,
		TotalAgents:   len(agents),
		RunningAgents: running,
		CanPowerOff:   s.currentHooks().PowerOff != nil,
		DeviceName:    deviceName,
		DeviceOS:      deviceOS,
	})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	events := s.threadHistory(session.CoordinatorThreadID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(events)
}

// threadHistory prefers live memory, then falls back to the on-disk history
// store. Memory alone goes blank for finished threads and after restarts,
// which is why chat history used to show nothing.
func (s *Server) threadHistory(threadID string) []domain.RuntimeEvent {
	if live := s.manager.History(threadID); len(live) > 0 {
		return live
	}
	if s.recorder == nil || s.history == nil {
		return []domain.RuntimeEvent{}
	}
	stored, known := s.storedTranscript(threadID)
	if !known && threadID == session.CoordinatorThreadID {
		return s.coordinator.History()
	}
	return stored
}

func (s *Server) storedTranscript(threadID string) ([]domain.RuntimeEvent, bool) {
	if s.recorder == nil || s.history == nil {
		return []domain.RuntimeEvent{}, false
	}
	workspaceID, ok := s.recorder.WorkspaceOf(threadID)
	if !ok {
		return []domain.RuntimeEvent{}, false
	}
	loaded, err := s.history.Load(workspaceID)
	if err != nil {
		return []domain.RuntimeEvent{}, true
	}
	if events, ok := loaded.Transcripts[threadID]; ok {
		return events, true
	}
	return []domain.RuntimeEvent{}, true
}

func joinTranscripts(stored, live []domain.RuntimeEvent) []domain.RuntimeEvent {
	if len(stored) == 0 || len(live) == 0 {
		return live
	}
	cut := storedPrefix(stored, live[0])
	if cut == 0 {
		return live
	}
	out := make([]domain.RuntimeEvent, 0, cut+len(live))
	out = append(out, stored[:cut]...)
	return append(out, live...)
}

func storedPrefix(stored []domain.RuntimeEvent, first domain.RuntimeEvent) int {
	for i, event := range stored {
		if event.Kind == first.Kind && event.TurnID == first.TurnID && event.ItemID == first.ItemID && event.At == first.At {
			return i
		}
	}
	for i, event := range stored {
		if event.At >= first.At {
			return i
		}
	}
	return len(stored)
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	views := s.visibleAgents()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(views)
}

// visibleAgents mirrors the desktop: finished workspaces that are no longer
// live are history, not chats. Without this the phone fills with phantom
// projects whose stored state still says "running".
func (s *Server) visibleAgents() []RemoteAgentView {
	if s.orchestrator == nil {
		return []RemoteAgentView{}
	}
	agents := s.orchestrator.ListAgents()
	views := make([]RemoteAgentView, 0, len(agents))
	for _, a := range agents {
		if a.State == domain.TaskClosed && !a.Live {
			continue
		}
		views = append(views, RemoteAgentView{
			ThreadID:   a.ThreadID,
			Title:      a.Title,
			Driver:     string(a.Driver),
			Model:      a.Model,
			State:      a.State,
			Cwd:        a.Cwd,
			ProjectCwd: a.ProjectCwd,
			Branch:     a.Branch,
			Live:       a.Live,
		})
	}
	return views
}

// handleProjects returns the user's real projects from the projects store —
// the same list the desktop shows — with their live agents attached.
// Running means a live session in TaskRunning state; stored states from old
// workspaces are never trusted, which is what used to paint phantom projects.
func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	type projectEntry struct {
		ID            string            `json:"id"`
		Name          string            `json:"name"`
		Path          string            `json:"path"`
		IsGit         bool              `json:"isGit,omitempty"`
		GitRemote     string            `json:"gitRemote,omitempty"`
		Agents        []RemoteAgentView `json:"agents"`
		TotalAgents   int               `json:"totalAgents"`
		RunningAgents int               `json:"runningAgents"`
		LastActivity  int64             `json:"lastActivity"`
	}
	agents := s.visibleAgents()

	out := make([]*projectEntry, 0)
	if s.projects != nil {
		for _, p := range s.projects.List() {
			e := &projectEntry{ID: p.ID, Name: p.Name, Path: p.Path, IsGit: p.IsGit, GitRemote: p.GitRemote, Agents: []RemoteAgentView{}}
			for _, a := range agents {
				if !underPath(a.ProjectCwd, p.Path) && !underPath(a.Cwd, p.Path) {
					continue
				}
				e.Agents = append(e.Agents, a)
				e.TotalAgents++
				if a.Live && a.State == domain.TaskRunning {
					e.RunningAgents++
				}
				if at := s.manager.LastActivity(a.ThreadID); at > e.LastActivity {
					e.LastActivity = at
				}
			}
			out = append(out, e)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func underPath(child, parent string) bool {
	if child == "" || parent == "" {
		return false
	}
	lc, lp := strings.ToLower(child), strings.ToLower(parent)
	if lc == lp {
		return true
	}
	if !strings.HasPrefix(lc, lp) {
		return false
	}
	sep := lc[len(lp)]
	return sep == '/' || sep == '\\'
}

// handleAgentHistory returns the event history for a specific agent thread.
// URL pattern: /api/agent/{threadId}/history
func (s *Server) handleAgentHistory(w http.ResponseWriter, r *http.Request) {
	// Parse threadId from path: /api/agent/<threadId>/history
	path := strings.TrimPrefix(r.URL.Path, "/api/agent/")
	path = strings.TrimSuffix(path, "/history")
	threadID := strings.TrimSuffix(path, "/")
	if threadID == "" {
		http.Error(w, `{"error":"missing threadId"}`, http.StatusBadRequest)
		return
	}
	events := s.threadHistory(threadID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(events)
}

func (s *Server) handleSendCoordinator(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Text == "" {
		http.Error(w, `{"error":"invalid text"}`, http.StatusBadRequest)
		return
	}

	cfg := s.currentCoordinatorConfig()
	s.orchestrator.Remember(cfg)
	turnID, err := s.coordinator.Send(context.Background(), cfg, body.Text)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"turnId": turnID})
}

func (s *Server) handleInterruptCoordinator(w http.ResponseWriter, r *http.Request) {
	_ = s.coordinator.Interrupt(context.Background())
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleExecutePlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tasks []PlanTaskItem `json:"tasks"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tasks) == 0 {
		http.Error(w, `{"error":"no tasks"}`, http.StatusBadRequest)
		return
	}

	go s.dispatchPlanTasks(body.Tasks)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleSendAgent(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		return
	}
	var body struct {
		ThreadID string `json:"threadId"`
		Text     string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ThreadID == "" || body.Text == "" {
		http.Error(w, `{"error":"threadId and text required"}`, http.StatusBadRequest)
		return
	}
	turnID, err := s.sendAgent(context.Background(), body.ThreadID, body.Text)
	if err != nil {
		if strings.Contains(err.Error(), "no active session") {
			http.Error(w, `{"error":"session_ended"}`, http.StatusGone)
			return
		}
		http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"turnId": turnID})
}

func (s *Server) handleStopAgent(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		return
	}
	var body struct {
		ThreadID string `json:"threadId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ThreadID == "" {
		http.Error(w, `{"error":"threadId required"}`, http.StatusBadRequest)
		return
	}
	_ = s.manager.Stop(context.Background(), body.ThreadID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleNewCoordinator(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		return
	}
	_ = s.coordinator.Reset(context.Background())
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		return
	}
	var body struct {
		ThreadID  string `json:"threadId"`
		RequestID string `json:"requestId"`
		Decision  string `json:"decision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ThreadID == "" || body.RequestID == "" {
		http.Error(w, `{"error":"threadId, requestId required"}`, http.StatusBadRequest)
		return
	}
	if body.Decision == "" {
		body.Decision = "allowOnce"
	}
	if err := s.manager.Respond(context.Background(), body.ThreadID, body.RequestID, domain.ApprovalDecision(body.Decision)); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleAnswerQuestion(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		return
	}
	var body struct {
		ThreadID  string   `json:"threadId"`
		RequestID string   `json:"requestId"`
		Answers   []string `json:"answers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ThreadID == "" || body.RequestID == "" {
		http.Error(w, `{"error":"threadId, requestId required"}`, http.StatusBadRequest)
		return
	}
	if err := s.manager.RespondQuestion(context.Background(), body.ThreadID, body.RequestID, body.Answers); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Range")
		w.Header().Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Range, Content-Length, Content-Disposition")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	var client *TrustedClient
	var ok bool
	if ticket := r.URL.Query().Get("ticket"); ticket != "" {
		client, ok = s.auth.ConsumeWSTicket(ticket)
	} else {
		client, ok = s.auth.AuthenticateClient(r)
	}
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	wc := &wsClient{
		conn:     conn,
		clientID: client.ID,
		deviceID: client.DeviceID,
		kind:     client.Kind,
		closedCh: make(chan struct{}),
	}
	isDesktopPeer := client.Kind == ClientDesktop && client.DeviceID != ""
	s.mu.Lock()
	s.clients[conn] = wc
	if isDesktopPeer {
		if s.peerSockets == nil {
			s.peerSockets = make(map[string]*wsClient)
		}
		s.peerSockets[client.DeviceID] = wc
	}
	s.mu.Unlock()

	if isDesktopPeer {
		if hook := s.currentHooks().OnPeerConnected; hook != nil {
			go hook(client.DeviceID)
		}
	}

	defer func() {
		wc.markClosed()
		s.failPendingRPCsForSocket(wc)
		lostPeer := false
		s.mu.Lock()
		delete(s.clients, conn)
		delete(s.presence, conn)
		if isDesktopPeer && s.peerSockets[client.DeviceID] == wc {
			delete(s.peerSockets, client.DeviceID)
			lostPeer = true
		}
		s.mu.Unlock()
		if lostPeer {
			if hook := s.currentHooks().OnPeerDisconnected; hook != nil {
				go hook(client.DeviceID)
			}
		}
		s.updateAwake()
		_ = conn.Close()
	}()

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var msg ClientMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			continue
		}
		if msg.Action == "peer_rpc_resp" {
			if isDesktopPeer {
				s.deliverPeerRPCResponse(msg.RPCResp)
			}
			continue
		}
		if msg.Action == "peer_events" {
			if isDesktopPeer && len(msg.Events) > 0 {
				if hook := s.currentHooks().OnPeerEvents; hook != nil {
					hook(client.DeviceID, msg.Events)
				}
			}
			continue
		}
		if msg.Action == "phone_logs" || len(msg.Logs) > 0 {
			if s.phoneLogs != nil {
				s.phoneLogs.Ingest(msg.Logs, conn.RemoteAddr().String())
			}
			if msg.Action == "phone_logs" {
				continue
			}
		}
		if msg.Action == "presence" {
			s.mu.Lock()
			prev := s.presence[conn]
			lastVis := prev.lastVisible
			if msg.Visible {
				lastVis = time.Now()
			}
			s.presence[conn] = clientPresence{
				threadID:    msg.ThreadID,
				visible:     msg.Visible,
				keepAwake:   msg.KeepAwake,
				at:          time.Now(),
				lastVisible: lastVis,
			}
			s.mu.Unlock()
			s.updateAwake()
			continue
		}
		if client.Scope == ScopeReadOnly {
			continue
		}
		s.handleClientAction(msg)
	}
}

func (s *Server) handleClientAction(msg ClientMessage) {
	ctx := context.Background()
	switch msg.Action {
	case "send_coordinator":
		if msg.Text != "" {
			cfg := s.currentCoordinatorConfig()
			if msg.Model != "" {
				cfg.Model = msg.Model
			}
			if msg.Driver != "" && msg.Driver != cfg.Driver {
				cfg.Driver, cfg.Account = msg.Driver, ""
			}
			s.orchestrator.Remember(cfg)
			if _, err := s.coordinator.Send(ctx, cfg, msg.Text); err != nil {
				s.publishSendError(session.CoordinatorThreadID, err)
			}
		}
	case "interrupt_coordinator":
		_ = s.coordinator.Interrupt(ctx)
	case "execute_plan":
		if len(msg.Tasks) > 0 {
			go s.dispatchPlanTasks(msg.Tasks)
		}
	case "send_agent":
		if msg.ThreadID != "" && msg.Text != "" {
			if _, err := s.sendAgent(ctx, msg.ThreadID, msg.Text); err != nil {
				s.publishSendError(msg.ThreadID, err)
			}
		}
	case "stop_agent":
		if msg.ThreadID != "" {
			_ = s.manager.Stop(ctx, msg.ThreadID)
		}
	case "new_chat":
		_ = s.coordinator.Reset(ctx)
	case "approve":
		if msg.ThreadID != "" && msg.RequestID != "" {
			decision := msg.Decision
			if decision == "" {
				decision = "allowOnce"
			}
			if err := s.manager.Respond(ctx, msg.ThreadID, msg.RequestID, domain.ApprovalDecision(decision)); err != nil {
				s.publishSendError(msg.ThreadID, err)
			}
		}
	case "answer_question":
		if msg.ThreadID != "" && msg.RequestID != "" {
			if err := s.manager.RespondQuestion(ctx, msg.ThreadID, msg.RequestID, msg.Answers); err != nil {
				s.publishSendError(msg.ThreadID, err)
			}
		}
	}
}

// sendAgent delivers a message to a worker, starting its CLI first (resuming
// the stored conversation) when it is not running, the same as the desktop.
func (s *Server) sendAgent(ctx context.Context, threadID, text string) (string, error) {
	if err := s.orchestrator.EnsureLive(ctx, threadID); err != nil {
		return "", err
	}
	turnID := fmt.Sprintf("%s-turn-%d", threadID, time.Now().UnixMilli())
	s.manager.RecordUserMessage(threadID, turnID, text)
	if err := s.manager.Send(ctx, domain.SendTurnInput{
		ThreadID: threadID,
		TurnID:   turnID,
		Text:     text,
	}); err != nil {
		return "", err
	}
	return turnID, nil
}

func (s *Server) publishSendError(threadID string, err error) {
	if err == nil {
		return
	}
	s.manager.Bus().Publish(domain.RuntimeEvent{
		Kind:     domain.EventTurnFailed,
		ThreadID: threadID,
		Error:    err.Error(),
		At:       time.Now().UnixMilli(),
	})
}

func (s *Server) dispatchPlanTasks(tasks []PlanTaskItem) {
	cfg := s.currentCoordinatorConfig()
	requests := make([]session.SpawnRequest, 0, len(tasks))
	for _, t := range tasks {
		cwd := t.Cwd
		if cwd == "" {
			cwd = cfg.Cwd
		}
		model := t.Model
		if model == "" {
			model = cfg.Model
		}
		requests = append(requests, session.SpawnRequest{
			Title:  t.Title,
			Prompt: t.Prompt,
			Driver: domain.DriverKind(cfg.Driver),
			Model:  model,
			Cwd:    cwd,
		})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	titles := make([]string, 0, len(tasks))
	for _, t := range tasks {
		titles = append(titles, t.Title)
	}

	_, err := s.spawner.Spawn(ctx, requests, session.SpawnOptions{
		Driver:      domain.DriverKind(cfg.Driver),
		Model:       cfg.Model,
		Options:     cfg.Options,
		Cwd:         cfg.Cwd,
		UseWorktree: true,
		Title:       tasks[0].Title,
		Prompt:      strings.Join(titles, ", "),
		Permission:  cfg.Permission,
	})
	if err != nil {
		s.manager.Bus().Publish(domain.RuntimeEvent{
			Kind:     domain.EventTurnFailed,
			ThreadID: session.CoordinatorThreadID,
			Error:    "Remote spawn failed: " + err.Error(),
			At:       time.Now().UnixMilli(),
		})
	}
}

// currentCoordinatorConfig reuses the desktop's live coordinator selection
// so a message from the phone never restarts that session with another model.
func (s *Server) currentCoordinatorConfig() session.Config {
	if cfg, ok := s.coordinator.CurrentConfig(); ok {
		return cfg
	}
	if cfg := s.orchestrator.LastConfig(); cfg.Driver != "" {
		return cfg
	}
	cwd := ""
	if s.projects != nil {
		cwd = s.projects.ActivePath()
	}
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	return session.Config{
		Driver:     string(domain.DriverClaude),
		Cwd:        cwd,
		Permission: domain.PermissionPlan,
	}
}

// broadcastEvents fans events out to phones in batches (every
// broadcastInterval, consecutive deltas of one item pre-merged). Writes
// happen outside the server lock with a deadline, so one stalled phone can
// neither block Stop nor back the event bus up; a client that cannot keep
// up is dropped and reconnects on its own.
func (s *Server) broadcastEvents(events <-chan domain.RuntimeEvent) {
	ticker := time.NewTicker(broadcastInterval)
	defer ticker.Stop()
	batch := make([]domain.RuntimeEvent, 0, 128)

	var pinged time.Time
	push := func(message ServerMessage) {
		payload, err := json.Marshal(message)
		if err != nil {
			return
		}
		s.mu.RLock()
		clients := make([]*wsClient, 0, len(s.clients))
		for _, wc := range s.clients {
			clients = append(clients, wc)
		}
		s.mu.RUnlock()

		for _, wc := range clients {
			if err := wc.writeMessage(websocket.TextMessage, payload, 5*time.Second); err != nil {
				s.mu.Lock()
				delete(s.clients, wc.conn)
				s.mu.Unlock()
				_ = wc.conn.Close()
			}
		}
	}
	flush := func() {
		if len(batch) > 0 {
			push(ServerMessage{Type: "events", Events: batch})
			batch = make([]domain.RuntimeEvent, 0, 128)
		}
		if time.Since(pinged) > botPingInterval && s.botsDirty.Swap(false) {
			pinged = time.Now()
			push(ServerMessage{Type: "bots"})
		}
	}

	for {
		select {
		case event, ok := <-events:
			if !ok {
				flush()
				return
			}
			if event.Kind == domain.EventTurnStarted || event.Kind == domain.EventTurnCompleted ||
				event.Kind == domain.EventTurnFailed || event.Kind == domain.EventSessionStarted ||
				event.Kind == domain.EventSessionStopped {
				go s.updateAwake()
			}
			event = slimEvent(event)
			if n := len(batch); n > 0 && event.Delta && continuesItem(batch[n-1], event) {
				batch[n-1].Text += event.Text
				batch[n-1].Seq = event.Seq
			} else {
				batch = append(batch, event)
			}
			if len(batch) >= 256 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

const broadcastInterval = 40 * time.Millisecond

func continuesItem(prev, next domain.RuntimeEvent) bool {
	return prev.Delta && prev.Kind == next.Kind && prev.ThreadID == next.ThreadID &&
		prev.TurnID == next.TurnID && prev.ItemID == next.ItemID &&
		(next.Kind == domain.EventAgentMessage || next.Kind == domain.EventAgentThought)
}

func (s *Server) Info() RemoteInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	token := s.auth.Token()
	pin := s.auth.PIN()
	public, best, connecting, downloading, lastError := s.tunnel.Status(token)
	if s.localOnly {
		addrs, _ := net.InterfaceAddrs()
		best = localAddress(addrs, s.port, token)
		connecting, lastError = false, ""
	}

	var qrSVG string
	if best != "" {
		qrSVG, _ = GenerateQRCodePNG(best)
	}
	hostname, _ := os.Hostname()

	return RemoteInfo{
		Enabled:       s.running,
		Port:          s.port,
		Token:         token,
		PIN:           pin,
		PublicURL:     public,
		BestURL:       best,
		QRCodeSVG:     qrSVG,
		ActiveClients: len(s.clients),
		Hostname:      hostname,
		Connecting:    connecting,
		Downloading:   downloading,
		Error:         lastError,
	}
}

func (s *Server) RegenerateToken() RemoteInfo {
	s.auth.Regenerate()
	return s.Info()
}

func (s *Server) handlePhoneLogs(w http.ResponseWriter, r *http.Request) {
	if s.phoneLogs == nil {
		http.Error(w, "phone logs not initialized", http.StatusInternalServerError)
		return
	}
	switch r.Method {
	case http.MethodPost:
		var payload PhoneLogsPayload
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&payload); err != nil {
			http.Error(w, "invalid json payload", http.StatusBadRequest)
			return
		}
		source := payload.DeviceID
		if source == "" {
			source = r.RemoteAddr
		}
		s.phoneLogs.Ingest(payload.Logs, source)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "count": len(payload.Logs)})
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.phoneLogs.Recent())
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
