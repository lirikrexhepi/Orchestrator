package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"composer/internal/domain"
)

type pendingRPCCall struct {
	owner *wsClient
	ch    chan PeerRPCResponse
}

func (c *wsClient) writeJSON(v any, timeout time.Duration) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if timeout > 0 {
		_ = c.conn.SetWriteDeadline(time.Now().Add(timeout))
	}
	return c.conn.WriteJSON(v)
}

func (c *wsClient) writeMessage(msgType int, data []byte, timeout time.Duration) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if timeout > 0 {
		_ = c.conn.SetWriteDeadline(time.Now().Add(timeout))
	}
	return c.conn.WriteMessage(msgType, data)
}

func newRPCID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "rpc_" + hex.EncodeToString(b)
}

// SlimEvent strips large redundant fields before shipping runtime events over a peer WebSocket.
func SlimEvent(event domain.RuntimeEvent) domain.RuntimeEvent {
	return slimEvent(event)
}

// HasPeerSocket reports whether deviceID currently maintains an active inbound WebSocket.
func (s *Server) HasPeerSocket(deviceID string) bool {
	if s == nil || deviceID == "" {
		return false
	}
	s.mu.RLock()
	wc, ok := s.peerSockets[deviceID]
	s.mu.RUnlock()
	return ok && wc != nil
}

// PeerSocketDisconnectCh returns a channel closed when deviceID's active inbound
// peer WebSocket disconnects, or nil if no socket is currently active.
func (s *Server) PeerSocketDisconnectCh(deviceID string) <-chan struct{} {
	if s == nil || deviceID == "" {
		return nil
	}
	s.mu.RLock()
	wc, ok := s.peerSockets[deviceID]
	s.mu.RUnlock()
	if !ok || wc == nil {
		return nil
	}
	return wc.closedCh
}

// SetPeerRelayEvents instructs an inbound desktop peer socket whether to push
// its local runtime events back up this WebSocket (used when no direct route exists).
func (s *Server) SetPeerRelayEvents(deviceID string, enabled bool) error {
	if s == nil || deviceID == "" {
		return errors.New("peer socket unavailable")
	}
	s.mu.RLock()
	wc := s.peerSockets[deviceID]
	s.mu.RUnlock()
	if wc == nil {
		return errors.New("peer socket not connected")
	}
	return wc.writeJSON(ServerMessage{
		Type:        "peer_relay_events",
		RelayEvents: &enabled,
	}, 5*time.Second)
}

// SendPeerRPC sends an HTTP API request down deviceID's open inbound WebSocket
// and waits for the matching PeerRPCResponse.
func (s *Server) SendPeerRPC(ctx context.Context, deviceID string, req PeerRPCRequest) (PeerRPCResponse, error) {
	if s == nil || deviceID == "" {
		return PeerRPCResponse{}, errors.New("peer socket unavailable")
	}
	if req.ID == "" {
		req.ID = newRPCID()
	}

	s.mu.Lock()
	wc := s.peerSockets[deviceID]
	if wc == nil {
		s.mu.Unlock()
		return PeerRPCResponse{}, errors.New("peer socket not connected")
	}
	if s.pendingRPC == nil {
		s.pendingRPC = make(map[string]pendingRPCCall)
	}
	ch := make(chan PeerRPCResponse, 1)
	s.pendingRPC[req.ID] = pendingRPCCall{owner: wc, ch: ch}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.pendingRPC, req.ID)
		s.mu.Unlock()
	}()

	writeTimeout := 30 * time.Second
	if len(req.Body) > 1<<20 {
		writeTimeout = 2 * time.Minute
	}
	if err := wc.writeJSON(ServerMessage{
		Type: "peer_rpc_req",
		RPC:  &req,
	}, writeTimeout); err != nil {
		return PeerRPCResponse{}, err
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			return PeerRPCResponse{}, errors.New("peer disconnected")
		}
		return resp, nil
	case <-wc.closedCh:
		return PeerRPCResponse{}, errors.New("peer disconnected")
	case <-ctx.Done():
		return PeerRPCResponse{}, ctx.Err()
	}
}

func (s *Server) deliverPeerRPCResponse(resp *PeerRPCResponse) {
	if resp == nil || resp.ID == "" {
		return
	}
	s.mu.Lock()
	call, ok := s.pendingRPC[resp.ID]
	if ok {
		delete(s.pendingRPC, resp.ID)
	}
	s.mu.Unlock()
	if !ok {
		return
	}
	select {
	case call.ch <- *resp:
	default:
	}
}

func (s *Server) failPendingRPCsForSocket(wc *wsClient) {
	var toFail []chan PeerRPCResponse
	s.mu.Lock()
	for id, call := range s.pendingRPC {
		if call.owner == wc {
			delete(s.pendingRPC, id)
			toFail = append(toFail, call.ch)
		}
	}
	s.mu.Unlock()
	for _, ch := range toFail {
		close(ch)
	}
}

func isAllowedRelayPath(rawPath string) bool {
	path := rawPath
	if idx := strings.IndexByte(path, '?'); idx >= 0 {
		path = path[:idx]
	}
	if !strings.HasPrefix(path, "/api/") {
		return false
	}
	if strings.HasPrefix(path, "/api/local/") {
		return false
	}
	switch path {
	case "/api/pair/exchange", "/api/ws", "/api/terminal/ws":
		return false
	}
	return true
}

// HandlePeerRPC executes a tunneled peer HTTP API request directly against this
// server's registered API mux with the authenticated peer scope injected.
func (s *Server) HandlePeerRPC(ctx context.Context, client *TrustedClient, req PeerRPCRequest) PeerRPCResponse {
	if client == nil {
		return PeerRPCResponse{ID: req.ID, Status: http.StatusForbidden, Error: "forbidden"}
	}
	if !isAllowedRelayPath(req.Path) {
		return PeerRPCResponse{ID: req.ID, Status: http.StatusForbidden, Error: "path not permitted over peer relay"}
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	mux := s.ensureAPIMux()
	httpReq, err := http.NewRequestWithContext(WithClient(ctx, client), method, req.Path, bytes.NewReader(req.Body))
	if err != nil {
		return PeerRPCResponse{ID: req.ID, Status: http.StatusBadRequest, Error: err.Error()}
	}
	if len(req.Body) > 0 {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for k, v := range req.Headers {
		if strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "Cookie") {
			continue
		}
		httpReq.Header.Set(k, v)
	}

	rw := newMemResponseWriter()
	mux.ServeHTTP(rw, httpReq)
	status := rw.status
	if status == 0 {
		status = http.StatusOK
	}
	return PeerRPCResponse{
		ID:          req.ID,
		Status:      status,
		ContentType: rw.header.Get("Content-Type"),
		Body:        rw.body.Bytes(),
	}
}

type memResponseWriter struct {
	mu     sync.Mutex
	header http.Header
	body   bytes.Buffer
	status int
}

func newMemResponseWriter() *memResponseWriter {
	return &memResponseWriter{header: make(http.Header)}
}

func (w *memResponseWriter) Header() http.Header {
	return w.header
}

func (w *memResponseWriter) WriteHeader(code int) {
	w.mu.Lock()
	if w.status == 0 {
		w.status = code
	}
	w.mu.Unlock()
}

func (w *memResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.body.Write(p)
	w.mu.Unlock()
	return n, err
}
