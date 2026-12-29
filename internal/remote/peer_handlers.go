package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func (s *Server) handleIdentity(w http.ResponseWriter, r *http.Request) {
	if hook := s.currentHooks().Identity; hook != nil {
		info := hook()
		if len(info.Routes) == 0 {
			info.Routes = s.AdvertisedRoutes()
		}
		if info.TLSFingerprint == "" {
			info.TLSFingerprint = s.TLSFingerprint()
		}
		if info.ProtocolVersion == 0 {
			info.ProtocolVersion = CurrentProtocolVersion
		}
		if len(info.Capabilities) == 0 {
			info.Capabilities = DefaultCapabilities
		}
		writeJSON(w, http.StatusOK, info)
		return
	}
	host, _ := os.Hostname()
	writeJSON(w, http.StatusOK, IdentityInfo{
		DeviceID:             "",
		Name:                 host,
		OS:                   runtime.GOOS,
		ProtocolVersion:      CurrentProtocolVersion,
		Capabilities:         DefaultCapabilities,
		TLSFingerprint:       s.TLSFingerprint(),
		AcceptingDelegations: true,
		Routes:               s.AdvertisedRoutes(),
	})
}

func (s *Server) handlePairExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var req PairExchangeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid pairing request"))
		return
	}
	scope, ok := s.auth.ConsumePairing(req.PairCode)
	if !ok {
		writeError(w, http.StatusUnauthorized, errors.New("invalid or expired pairing code"))
		return
	}
	kind := req.ClientKind
	if kind == "" {
		kind = ClientDesktop
	}
	client, rawToken := s.auth.RegisterClient(req.ClientDeviceID, req.ClientName, req.ClientOS, kind, scope)

	if req.ClientName != "" || req.ClientDeviceID != "" {
		if hook := s.currentHooks().OnClientPaired; hook != nil {
			hook(req.ClientDeviceID, req.ClientName, req.ClientOS, kind)
		}
	}

	if req.Mutual && req.ReverseToken != "" && req.ClientDeviceID != "" {
		if hook := s.currentHooks().OnMutualPaired; hook != nil {
			_ = hook(MutualPairInfo{
				DeviceID:        req.ClientDeviceID,
				Name:            req.ClientName,
				OS:              req.ClientOS,
				Routes:          req.ClientRoutes,
				TLSFingerprint:  req.ClientTLSFingerprint,
				Token:           req.ReverseToken,
				Scope:           scope,
				ProtocolVersion: req.ClientProtoVersion,
				Capabilities:    req.ClientCapabilities,
			})
		}
	}

	var id IdentityInfo
	if hook := s.currentHooks().Identity; hook != nil {
		id = hook()
	} else {
		host, _ := os.Hostname()
		id = IdentityInfo{Name: host, OS: runtime.GOOS, AcceptingDelegations: true}
	}
	if id.ProtocolVersion == 0 {
		id.ProtocolVersion = CurrentProtocolVersion
	}
	if len(id.Capabilities) == 0 {
		id.Capabilities = DefaultCapabilities
	}
	routes := id.Routes
	if len(routes) == 0 {
		routes = s.AdvertisedRoutes()
	}
	fp := id.TLSFingerprint
	if fp == "" {
		fp = s.TLSFingerprint()
	}

	writeJSON(w, http.StatusOK, PairExchangeResponse{
		DeviceID:             id.DeviceID,
		Name:                 id.Name,
		OS:                   id.OS,
		Token:                rawToken,
		ClientID:             client.ID,
		Scope:                scope,
		Routes:               routes,
		TLSFingerprint:       fp,
		ProtocolVersion:      id.ProtocolVersion,
		Capabilities:         id.Capabilities,
		AcceptingDelegations: id.AcceptingDelegations,
	})
}

func (s *Server) handleWSTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	client, _ := ClientFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{
		"ticket": s.auth.IssueWSTicket(client),
	})
}

func (s *Server) handleThreadRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().RenameThread
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		ThreadID string `json:"threadId"`
		Title    string `json:"title"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || body.ThreadID == "" || strings.TrimSpace(body.Title) == "" {
		writeError(w, http.StatusBadRequest, errors.New("threadId and title are required"))
		return
	}
	if err := hook(body.ThreadID, strings.TrimSpace(body.Title)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSlashCommands(w http.ResponseWriter, r *http.Request) {
	hook := s.currentHooks().SlashCommands
	if hook == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	q := r.URL.Query()
	cmds := hook(q.Get("driver"), q.Get("cwd"))
	if cmds == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	writeJSON(w, http.StatusOK, cmds)
}

func sanitizeMediaFilename(name string) string {
	clean := strings.NewReplacer(`"`, "", "\r", "", "\n", "", `\`, "_", "/", "_").Replace(strings.TrimSpace(name))
	if clean == "" {
		return "media"
	}
	return clean
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().Media
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	q := r.URL.Query()
	rc, mimeType, name, err := hook(r.Context(), q.Get("threadId"), q.Get("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	defer rc.Close()

	if mimeType != "" {
		w.Header().Set("Content-Type", mimeType)
	}
	disposition := "inline"
	if q.Get("download") == "1" || strings.EqualFold(q.Get("download"), "true") {
		disposition = "attachment"
	}
	safeName := sanitizeMediaFilename(name)
	if name != "" {
		w.Header().Set("Content-Disposition", disposition+`; filename="`+safeName+`"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// Serve seekable media (*os.File, *bytes.Reader, etc.) via http.ServeContent
	// so mobile browsers (especially iOS Safari) get Accept-Ranges: bytes,
	// Content-Length, HEAD, and 206 Partial Content byte-range streaming.
	if rs, ok := rc.(io.ReadSeeker); ok {
		var modTime time.Time
		if st, ok := rc.(interface{ Stat() (os.FileInfo, error) }); ok {
			if info, statErr := st.Stat(); statErr == nil {
				modTime = info.ModTime()
			}
		}
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, safeName, modTime, rs)
		return
	}

	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, rc)
	}
}

func (s *Server) handleGitStage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.workspace().GitStage
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		Checkout string   `json:"checkout"`
		Paths    []string `json:"paths"`
		Staged   bool     `json:"staged"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	if err := hook(r.Context(), body.Checkout, body.Paths, body.Staged); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGitCommitCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.workspace().GitCommit
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		Checkout string `json:"checkout"`
		Message  string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	sha, err := hook(r.Context(), body.Checkout, body.Message)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sha": sha})
}

func (s *Server) handleGitPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.workspace().GitPush
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		Checkout string `json:"checkout"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	if err := hook(r.Context(), body.Checkout); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGitPRURL(w http.ResponseWriter, r *http.Request) {
	hook := s.workspace().GitPRURL
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	prURL, err := hook(r.Context(), r.URL.Query().Get("checkout"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": prURL})
}

func (s *Server) handleResolveFileRepos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.workspace().ResolveFileRepos
	if hook == nil {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	res, err := hook(r.Context(), body.Paths)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if res == nil {
		res = map[string]any{}
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeviceStatus(w http.ResponseWriter, r *http.Request) {
	hook := s.currentHooks().DeviceStatus
	if hook == nil {
		host, _ := os.Hostname()
		writeJSON(w, http.StatusOK, DeviceStatusPayload{
			Name:                 host,
			OS:                   runtime.GOOS,
			AcceptingDelegations: true,
			KeepAwakeForPeers:    true,
		})
		return
	}
	writeJSON(w, http.StatusOK, hook())
}

func (s *Server) handleDevicePrefs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().UpdateDevicePrefs
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var update DevicePrefsUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&update); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	res, err := hook(update)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTerminalOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().Terminal.Open
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		ThreadID string `json:"threadId"`
		Cwd      string `json:"cwd"`
		Title    string `json:"title"`
		Cols     int    `json:"cols"`
		Rows     int    `json:"rows"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	info, err := hook(body.ThreadID, body.Cwd, body.Title, body.Cols, body.Rows)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleTerminalList(w http.ResponseWriter, r *http.Request) {
	hook := s.currentHooks().Terminal.List
	if hook == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	list := hook(r.URL.Query().Get("threadId"))
	if list == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleTerminalResize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().Terminal.Resize
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		ID   string `json:"id"`
		Cols int    `json:"cols"`
		Rows int    `json:"rows"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || body.ID == "" {
		writeError(w, http.StatusBadRequest, errors.New("id is required"))
		return
	}
	if err := hook(body.ID, body.Cols, body.Rows); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTerminalClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().Terminal.Close
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || body.ID == "" {
		writeError(w, http.StatusBadRequest, errors.New("id is required"))
		return
	}
	if err := hook(body.ID); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleTerminalWS bridges a peer's authenticated WebSocket upgrade directly
// to the host's loopback terminal WebSocket server.
func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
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
	if client.Scope == ScopeReadOnly {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	wsURLHook := s.currentHooks().Terminal.WSURL
	if wsURLHook == nil {
		http.Error(w, "terminal unavailable", http.StatusNotImplemented)
		return
	}
	termID := r.URL.Query().Get("id")
	if termID == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	baseWS, localTok := wsURLHook()
	if baseWS == "" || localTok == "" {
		http.Error(w, "terminal server not running", http.StatusServiceUnavailable)
		return
	}
	u, err := url.Parse(baseWS)
	if err != nil {
		http.Error(w, "bad terminal url", http.StatusInternalServerError)
		return
	}
	q := u.Query()
	q.Set("id", termID)
	q.Set("token", localTok)
	u.RawQuery = q.Encode()

	backendConn, _, err := websocket.DefaultDialer.DialContext(r.Context(), u.String(), nil)
	if err != nil {
		http.Error(w, "failed to attach terminal", http.StatusBadGateway)
		return
	}
	defer backendConn.Close()

	frontConn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer frontConn.Close()

	done := make(chan struct{}, 2)
	pump := func(dst, src *websocket.Conn) {
		defer func() { done <- struct{}{} }()
		for {
			msgType, data, err := src.ReadMessage()
			if err != nil {
				return
			}
			_ = dst.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := dst.WriteMessage(msgType, data); err != nil {
				return
			}
		}
	}
	go pump(backendConn, frontConn)
	go pump(frontConn, backendConn)
	<-done
}

func (s *Server) handleWorktreeProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().WorktreeProbe
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var req WorktreeProbeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res, err := hook(ctx, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// maxSyncWorktreeBody accommodates base64-encoded 25 MiB snapshots with JSON overhead.
const maxSyncWorktreeBody = 38 << 20

func (s *Server) handleSyncWorktree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().SyncWorktree
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var req SyncWorktreeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSyncWorktreeBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid or oversized sync payload (max 25 MiB)"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	res, err := hook(ctx, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePeerMCPDelegate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().PeerMCP.Delegate
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var req PeerDelegateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid delegate request"))
		return
	}
	client, _ := ClientFromContext(r.Context())
	scope := ScopeFull
	if client != nil {
		scope = client.Scope
		if req.CallerHostID == "" {
			req.CallerHostID = client.DeviceID
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	res, err := hook(ctx, req, scope)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePeerMCPListThreads(w http.ResponseWriter, r *http.Request) {
	hook := s.currentHooks().PeerMCP.ListThreads
	if hook == nil {
		writeJSON(w, http.StatusOK, s.threadSummaries())
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := hook(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePeerMCPSearchThreads(w http.ResponseWriter, r *http.Request) {
	hook := s.currentHooks().PeerMCP.SearchThreads
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	res, err := hook(r.Context(), q.Get("query"), q.Get("cwd"), limit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePeerMCPReadThread(w http.ResponseWriter, r *http.Request) {
	hook := s.currentHooks().PeerMCP.ReadThread
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	maxChars, _ := strconv.Atoi(q.Get("maxChars"))
	res, err := hook(r.Context(), q.Get("threadId"), q.Get("view"), limit, maxChars)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePeerMCPSendThread(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().PeerMCP.SendToThread
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		CallerThreadID string `json:"callerThreadId"`
		ThreadID       string `json:"threadId"`
		Message        string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&body); err != nil || body.ThreadID == "" {
		writeError(w, http.StatusBadRequest, errors.New("threadId and message are required"))
		return
	}
	if err := hook(r.Context(), body.CallerThreadID, body.ThreadID, body.Message); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePeerMCPStopThread(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	hook := s.currentHooks().PeerMCP.StopThread
	if hook == nil {
		writeError(w, http.StatusNotImplemented, errUnavailable)
		return
	}
	var body struct {
		CallerThreadID string `json:"callerThreadId"`
		ThreadID       string `json:"threadId"`
		InterruptOnly  bool   `json:"interruptOnly"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil || body.ThreadID == "" {
		writeError(w, http.StatusBadRequest, errors.New("threadId is required"))
		return
	}
	if err := hook(r.Context(), body.CallerThreadID, body.ThreadID, body.InterruptOnly); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
