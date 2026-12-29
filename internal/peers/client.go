package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"composer/internal/domain"
	"composer/internal/files"
	"composer/internal/remote"
	"composer/internal/servers"
	"composer/internal/slashcmd"
	"composer/internal/terminal"

	"github.com/gorilla/websocket"
)

// Client performs authenticated REST and WebSocket calls against one paired peer.
// It always verifies route transport + device identity before sending tokens,
// or tunnels calls through an active reverse WebSocket relay when no direct route exists.
type Client struct {
	peer       PeerRecord
	baseURL    string
	httpClient *http.Client
	rpcDoer    func(ctx context.Context, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error)
}

// NewClient builds a client bound to a verified base URL for peer.
func NewClient(peer PeerRecord, verifiedBaseURL string, timeout time.Duration) (*Client, error) {
	clean := strings.TrimRight(strings.TrimSpace(verifiedBaseURL), "/")
	if err := ValidateRouteTransport(clean); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		peer:       peer,
		baseURL:    clean,
		httpClient: newHTTPClient(clean, peer.TLSFingerprint, timeout),
	}, nil
}

// NewRelayClient builds a client that sends every API call down the peer's
// open inbound WebSocket instead of dialing a direct LAN/Tailscale port.
func NewRelayClient(peer PeerRecord, doer func(ctx context.Context, req remote.PeerRPCRequest) (remote.PeerRPCResponse, error)) *Client {
	return &Client{
		peer:    peer,
		baseURL: "relay://" + peer.ID,
		rpcDoer: doer,
	}
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}

	var statusCode int
	var respBytes []byte

	if c.rpcDoer != nil {
		resp, err := c.rpcDoer(ctx, remote.PeerRPCRequest{
			Method: method,
			Path:   path,
			Body:   raw,
		})
		if err != nil {
			return err
		}
		if resp.Error != "" && resp.Status == 0 {
			return fmt.Errorf("%s", resp.Error)
		}
		statusCode = resp.Status
		respBytes = resp.Body
		if resp.Error != "" && len(respBytes) == 0 && statusCode >= 400 {
			return fmt.Errorf("%s", resp.Error)
		}
	} else {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
		if err != nil {
			return err
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.peer.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.peer.Token)
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		respBytes, err = io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		statusCode = resp.StatusCode
	}

	if statusCode >= 400 {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(respBytes, &errBody) == nil && errBody.Error != "" {
			return fmt.Errorf("%s", errBody.Error)
		}
		return fmt.Errorf("remote HTTP %d: %s", statusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) Identity(ctx context.Context) (remote.IdentityInfo, error) {
	var out remote.IdentityInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/identity", nil, &out)
	return out, err
}

func (c *Client) Models(ctx context.Context, refresh bool) ([]domain.ProviderSnapshot, error) {
	type modelDTO struct {
		ID      string                    `json:"id"`
		Name    string                    `json:"name"`
		Default bool                      `json:"default,omitempty"`
		Options []domain.OptionDescriptor `json:"options,omitempty"`
	}
	type accountDTO struct {
		ID     string     `json:"id"`
		Name   string     `json:"name"`
		Models []modelDTO `json:"models,omitempty"`
	}
	type providerDTO struct {
		Driver   string       `json:"driver"`
		Name     string       `json:"name"`
		Models   []modelDTO   `json:"models"`
		Accounts []accountDTO `json:"accounts,omitempty"`
	}
	path := "/api/models"
	if refresh {
		path += "?refresh=1"
	}
	var raw []providerDTO
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]domain.ProviderSnapshot, 0, len(raw))
	for _, p := range raw {
		snap := domain.ProviderSnapshot{
			InstanceID:   p.Driver,
			Driver:       domain.DriverKind(p.Driver),
			DisplayName:  p.Name,
			Availability: domain.AvailabilityReady,
			Settings:     domain.ProviderSettings{Enabled: true},
		}
		for _, m := range p.Models {
			snap.Models = append(snap.Models, domain.Model{
				ID:          m.ID,
				DisplayName: m.Name,
				Default:     m.Default,
				Options:     m.Options,
			})
		}
		for _, a := range p.Accounts {
			acc := domain.Account{ID: a.ID, Name: a.Name}
			for _, m := range a.Models {
				acc.Models = append(acc.Models, domain.Model{
					ID:          m.ID,
					DisplayName: m.Name,
					Default:     m.Default,
					Options:     m.Options,
				})
			}
			snap.Accounts = append(snap.Accounts, acc)
		}
		out = append(out, snap)
	}
	return out, nil
}

func (c *Client) Projects(ctx context.Context) ([]PeerProject, error) {
	var out []PeerProject
	err := c.doJSON(ctx, http.MethodGet, "/api/projects", nil, &out)
	return out, err
}

func (c *Client) Threads(ctx context.Context) ([]remote.ThreadSummary, error) {
	var out []remote.ThreadSummary
	if err := c.doJSON(ctx, http.MethodGet, "/api/threads", nil, &out); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].HostID = c.peer.ID
	}
	return out, nil
}

func (c *Client) ThreadSnapshot(ctx context.Context, threadID string) ([]domain.RuntimeEvent, uint64, error) {
	var resp struct {
		Events  []domain.RuntimeEvent `json:"events"`
		LastSeq uint64                `json:"lastSeq"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/thread/"+url.PathEscape(threadID), nil, &resp); err != nil {
		return nil, 0, err
	}
	for i := range resp.Events {
		resp.Events[i].HostID = c.peer.ID
	}
	return resp.Events, resp.LastSeq, nil
}

func (c *Client) NewAgent(ctx context.Context, req remote.NewAgentRequest) (string, error) {
	var resp struct {
		ThreadID string `json:"threadId"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/agent/new", req, &resp)
	return resp.ThreadID, err
}

func (c *Client) SendThread(ctx context.Context, threadID, text string, files []domain.FileRef, choice *remote.ModelChoice) error {
	return c.doJSON(ctx, http.MethodPost, "/api/send", map[string]any{
		"threadId": threadID,
		"text":     text,
		"files":    files,
		"choice":   choice,
	}, nil)
}

func (c *Client) InterruptThread(ctx context.Context, threadID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/interrupt", map[string]string{"threadId": threadID}, nil)
}

func (c *Client) StopAgent(ctx context.Context, threadID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/agent/stop", map[string]string{"threadId": threadID}, nil)
}

func (c *Client) Approve(ctx context.Context, threadID, requestID, decision string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/approve", map[string]string{
		"threadId":  threadID,
		"requestId": requestID,
		"decision":  decision,
	}, nil)
}

func (c *Client) AnswerQuestion(ctx context.Context, threadID, requestID string, answers []string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/question/answer", map[string]any{
		"threadId":  threadID,
		"requestId": requestID,
		"answers":   answers,
	}, nil)
}

func (c *Client) DeleteThread(ctx context.Context, threadID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/thread/delete", map[string]string{"threadId": threadID}, nil)
}

func (c *Client) RenameThread(ctx context.Context, threadID, title string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/thread/rename", map[string]string{"threadId": threadID, "title": title}, nil)
}

func (c *Client) UploadFile(ctx context.Context, name, mime, base64Data string) (domain.FileRef, error) {
	var ref domain.FileRef
	err := c.doJSON(ctx, http.MethodPost, "/api/upload", map[string]string{
		"name": name,
		"mime": mime,
		"data": base64Data,
	}, &ref)
	return ref, err
}

func (c *Client) GitOverview(ctx context.Context, project string) ([]domain.WorktreeChanges, error) {
	q := url.Values{}
	if project != "" {
		q.Set("project", project)
	}
	path := "/api/git/overview"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out []domain.WorktreeChanges
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) GitFileDiff(ctx context.Context, checkout, file string, staged bool) (domain.DiffFile, error) {
	q := url.Values{"checkout": {checkout}, "file": {file}}
	if staged {
		q.Set("staged", "1")
	}
	var out domain.DiffFile
	err := c.doJSON(ctx, http.MethodGet, "/api/git/diff?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) GitCommitDiff(ctx context.Context, checkout, sha string) ([]domain.DiffFile, error) {
	q := url.Values{"checkout": {checkout}, "sha": {sha}}
	var out []domain.DiffFile
	err := c.doJSON(ctx, http.MethodGet, "/api/git/commit?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) GitStage(ctx context.Context, checkout string, paths []string, staged bool) error {
	return c.doJSON(ctx, http.MethodPost, "/api/git/stage", map[string]any{
		"checkout": checkout,
		"paths":    paths,
		"staged":   staged,
	}, nil)
}

func (c *Client) GitCommit(ctx context.Context, checkout, message string) (string, error) {
	var resp struct {
		SHA string `json:"sha"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/git/commit/create", map[string]string{
		"checkout": checkout,
		"message":  message,
	}, &resp)
	return resp.SHA, err
}

func (c *Client) GitPush(ctx context.Context, checkout string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/git/push", map[string]string{"checkout": checkout}, nil)
}

func (c *Client) GitPRURL(ctx context.Context, checkout string) (string, error) {
	q := url.Values{"checkout": {checkout}}
	var resp struct {
		URL string `json:"url"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/git/pr-url?"+q.Encode(), nil, &resp)
	return resp.URL, err
}

func (c *Client) ResolveFileRepos(ctx context.Context, paths []string) (map[string]any, error) {
	var out map[string]any
	err := c.doJSON(ctx, http.MethodPost, "/api/git/resolve-repos", map[string]any{"paths": paths}, &out)
	return out, err
}

func (c *Client) Tree(ctx context.Context, root, dir string) ([]files.Entry, error) {
	q := url.Values{"root": {root}, "dir": {dir}}
	var out []files.Entry
	err := c.doJSON(ctx, http.MethodGet, "/api/tree?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) TreeStatus(ctx context.Context, root string) (files.TreeStatus, error) {
	q := url.Values{"root": {root}}
	var out files.TreeStatus
	err := c.doJSON(ctx, http.MethodGet, "/api/tree/status?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) ReadFile(ctx context.Context, root, path string) (files.Content, error) {
	q := url.Values{"root": {root}, "path": {path}}
	var out files.Content
	err := c.doJSON(ctx, http.MethodGet, "/api/file?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) Folders(ctx context.Context, path string) (map[string]any, error) {
	endpoint := "/api/folders"
	if path != "" {
		endpoint += "?path=" + url.QueryEscape(path)
	}
	var out map[string]any
	err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &out)
	return out, err
}

func (c *Client) AddProject(ctx context.Context, path string) (PeerProject, error) {
	var out PeerProject
	err := c.doJSON(ctx, http.MethodPost, "/api/projects/add", map[string]string{"path": path}, &out)
	return out, err
}

func (c *Client) SlashCommands(ctx context.Context, driver, cwd string) ([]slashcmd.Command, error) {
	q := url.Values{"driver": {driver}, "cwd": {cwd}}
	var out []slashcmd.Command
	err := c.doJSON(ctx, http.MethodGet, "/api/slash-commands?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) Servers(ctx context.Context) ([]servers.Group, error) {
	var out []servers.Group
	err := c.doJSON(ctx, http.MethodGet, "/api/servers", nil, &out)
	return out, err
}

func (c *Client) DeviceStatus(ctx context.Context) (remote.DeviceStatusPayload, error) {
	var out remote.DeviceStatusPayload
	err := c.doJSON(ctx, http.MethodGet, "/api/device/status", nil, &out)
	return out, err
}

func (c *Client) UpdateDevicePrefs(ctx context.Context, update remote.DevicePrefsUpdate) (remote.DeviceStatusPayload, error) {
	var out remote.DeviceStatusPayload
	err := c.doJSON(ctx, http.MethodPost, "/api/device/prefs", update, &out)
	return out, err
}

func (c *Client) TerminalOpen(ctx context.Context, threadID, cwd, title string, cols, rows int) (terminal.SessionInfo, error) {
	var out terminal.SessionInfo
	err := c.doJSON(ctx, http.MethodPost, "/api/terminal/open", map[string]any{
		"threadId": threadID,
		"cwd":      cwd,
		"title":    title,
		"cols":     cols,
		"rows":     rows,
	}, &out)
	return out, err
}

func (c *Client) TerminalList(ctx context.Context, threadID string) ([]terminal.SessionInfo, error) {
	var out []terminal.SessionInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/terminal/list?threadId="+url.QueryEscape(threadID), nil, &out)
	return out, err
}

func (c *Client) TerminalResize(ctx context.Context, id string, cols, rows int) error {
	return c.doJSON(ctx, http.MethodPost, "/api/terminal/resize", map[string]any{
		"id":   id,
		"cols": cols,
		"rows": rows,
	}, nil)
}

func (c *Client) TerminalClose(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/terminal/close", map[string]string{"id": id}, nil)
}

func (c *Client) wsURL(path string) (string, error) {
	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return "", err
	}
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	return u.String(), nil
}

// DialTerminalWS attaches to the peer's /api/terminal/ws using Bearer auth.
func (c *Client) DialTerminalWS(ctx context.Context, termID string) (*websocket.Conn, error) {
	if c.rpcDoer != nil {
		return nil, fmt.Errorf("terminal streaming requires a direct LAN or Tailscale route")
	}
	wsEndpoint, err := c.wsURL("/api/terminal/ws?id=" + url.QueryEscape(termID))
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{
		TLSClientConfig:  TLSConfigForRoute(wsEndpoint, c.peer.TLSFingerprint),
		HandshakeTimeout: 10 * time.Second,
	}
	hdr := http.Header{}
	if c.peer.Token != "" {
		hdr.Set("Authorization", "Bearer "+c.peer.Token)
	}
	conn, _, err := dialer.DialContext(ctx, wsEndpoint, hdr)
	return conn, err
}

// RemoteMediaResponse carries a streamed media response from a peer,
// preserving byte-range status and headers when available.
type RemoteMediaResponse struct {
	Body               io.ReadCloser
	StatusCode         int
	ContentType        string
	ContentDisposition string
	ContentLength      string
	ContentRange       string
	AcceptRanges       string
}

// FetchMedia streams a media item from the peer using Go's bearer token.
func (c *Client) FetchMedia(ctx context.Context, threadID, mediaID string) (io.ReadCloser, string, string, error) {
	res, err := c.FetchMediaStream(ctx, threadID, mediaID, "", false)
	if err != nil {
		return nil, "", "", err
	}
	return res.Body, res.ContentType, res.ContentDisposition, nil
}

// FetchMediaStream streams a media item from the peer with optional HTTP Range
// and attachment download semantics.
func (c *Client) FetchMediaStream(ctx context.Context, threadID, mediaID, rangeHeader string, download bool) (*RemoteMediaResponse, error) {
	q := url.Values{"threadId": {threadID}, "id": {mediaID}}
	if download {
		q.Set("download", "1")
	}
	if c.rpcDoer != nil {
		resp, err := c.rpcDoer(ctx, remote.PeerRPCRequest{
			Method: http.MethodGet,
			Path:   "/api/media?" + q.Encode(),
		})
		if err != nil {
			return nil, err
		}
		if resp.Status >= 400 {
			return nil, fmt.Errorf("remote media HTTP %d", resp.Status)
		}
		return &RemoteMediaResponse{
			Body:          io.NopCloser(bytes.NewReader(resp.Body)),
			StatusCode:    http.StatusOK,
			ContentType:   resp.ContentType,
			ContentLength: fmt.Sprintf("%d", len(resp.Body)),
			AcceptRanges:  "bytes",
		}, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/media?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if c.peer.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.peer.Token)
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("remote media HTTP %d", resp.StatusCode)
	}
	return &RemoteMediaResponse{
		Body:               resp.Body,
		StatusCode:         resp.StatusCode,
		ContentType:        resp.Header.Get("Content-Type"),
		ContentDisposition: resp.Header.Get("Content-Disposition"),
		ContentLength:      resp.Header.Get("Content-Length"),
		ContentRange:       resp.Header.Get("Content-Range"),
		AcceptRanges:       resp.Header.Get("Accept-Ranges"),
	}, nil
}

func (c *Client) WorktreeProbe(ctx context.Context, req remote.WorktreeProbeRequest) (remote.WorktreeProbeResponse, error) {
	var out remote.WorktreeProbeResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/peer/worktree-probe", req, &out)
	return out, err
}

func (c *Client) SyncWorktree(ctx context.Context, req remote.SyncWorktreeRequest) (remote.SyncWorktreeResponse, error) {
	var out remote.SyncWorktreeResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/peer/sync-worktree", req, &out)
	return out, err
}

func (c *Client) MCPDelegate(ctx context.Context, req remote.PeerDelegateRequest) (remote.PeerDelegateResponse, error) {
	var out remote.PeerDelegateResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/peer/mcp/delegate", req, &out)
	return out, err
}

func (c *Client) MCPListThreads(ctx context.Context, limit int) (json.RawMessage, error) {
	var out json.RawMessage
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/peer/mcp/threads?limit=%d", limit), nil, &out)
	return out, err
}

func (c *Client) MCPSearchThreads(ctx context.Context, query, cwd string, limit int) (json.RawMessage, error) {
	q := url.Values{"query": {query}, "cwd": {cwd}, "limit": {fmt.Sprintf("%d", limit)}}
	var out json.RawMessage
	err := c.doJSON(ctx, http.MethodGet, "/api/peer/mcp/search?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) MCPReadThread(ctx context.Context, threadID, view string, limit, maxChars int) (json.RawMessage, error) {
	q := url.Values{
		"threadId": {threadID},
		"view":     {view},
		"limit":    {fmt.Sprintf("%d", limit)},
		"maxChars": {fmt.Sprintf("%d", maxChars)},
	}
	var out json.RawMessage
	err := c.doJSON(ctx, http.MethodGet, "/api/peer/mcp/read?"+q.Encode(), nil, &out)
	return out, err
}

func (c *Client) MCPSendToThread(ctx context.Context, callerThreadID, targetThreadID, message string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/peer/mcp/send", map[string]string{
		"callerThreadId": callerThreadID,
		"threadId":       targetThreadID,
		"message":        message,
	}, nil)
}

func (c *Client) MCPStopThread(ctx context.Context, callerThreadID, targetThreadID string, interruptOnly bool) error {
	return c.doJSON(ctx, http.MethodPost, "/api/peer/mcp/stop", map[string]any{
		"callerThreadId": callerThreadID,
		"threadId":       targetThreadID,
		"interruptOnly":  interruptOnly,
	}, nil)
}
