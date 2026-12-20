package browser

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	maxNetworkEntries  = 500
	maxTrackedInflight = 1024
)

// NetworkLogEntry records bounded HTTP/WS request metadata without headers, cookies, or bodies.
type NetworkLogEntry struct {
	Kind         string `json:"kind"`
	Method       string `json:"method"`
	URL          string `json:"url"`
	ResourceType string `json:"resourceType,omitempty"`
	Status       int    `json:"status,omitempty"`
	DurationMs   int64  `json:"durationMs,omitempty"`
	Failed       bool   `json:"failed,omitempty"`
	ErrorText    string `json:"errorText,omitempty"`
	Timestamp    int64  `json:"timestamp"`
}

type trackedRequest struct {
	url          string
	method       string
	resourceType string
	status       int
	startedAt    time.Time
}

// LogsOptions configures Manager.Logs filtering and truncation.
type LogsOptions struct {
	IncludeConsole *bool
	IncludeNetwork *bool
	Limit          int
	Clear          bool
}

// LogsResult returns bounded console and network diagnostics for a browser tab.
type LogsResult struct {
	TabID          string            `json:"tabId"`
	Console        []ConsoleEntry    `json:"console,omitempty"`
	Network        []NetworkLogEntry `json:"network,omitempty"`
	DroppedConsole int               `json:"droppedConsole,omitempty"`
	DroppedNetwork int               `json:"droppedNetwork,omitempty"`
	Inflight       int               `json:"inflight"`
}

// RedactURL strips credentials, fragments, and query parameter values so logs never leak secrets.
func RedactURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "about:blank"
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "invalid:[redacted]"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" && scheme != "ws" && scheme != "wss" && scheme != "about" {
		if scheme == "" {
			return "invalid:[redacted]"
		}
		return scheme + ":[redacted]"
	}
	u.User = nil
	u.Fragment = ""
	if u.RawQuery != "" {
		q := u.Query()
		for k, vals := range q {
			for i := range vals {
				vals[i] = "[REDACTED]"
			}
			q[k] = vals
		}
		u.RawQuery = q.Encode()
	}
	out := u.String()
	if len(out) > 2048 {
		return out[:2048] + "…"
	}
	return out
}

func (t *tab) appendNetworkLocked(entry NetworkLogEntry) {
	t.networkLogs = append(t.networkLogs, entry)
	if len(t.networkLogs) > maxNetworkEntries {
		trim := len(t.networkLogs) - maxNetworkEntries
		t.networkLogs = t.networkLogs[trim:]
		t.droppedNetwork += trim
	}
}

func (t *tab) recordNetworkRequest(requestID, method, rawURL, resourceType string) {
	if requestID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.inflightRequests == nil {
		t.inflightRequests = make(map[string]trackedRequest)
	}
	if len(t.inflightRequests) >= maxTrackedInflight {
		// Evict stale entries older than 60s before dropping
		cutoff := time.Now().Add(-60 * time.Second)
		for k, v := range t.inflightRequests {
			if v.startedAt.Before(cutoff) {
				delete(t.inflightRequests, k)
			}
		}
	}
	if method == "" {
		method = "GET"
	}
	t.inflightRequests[requestID] = trackedRequest{
		url:          RedactURL(rawURL),
		method:       strings.ToUpper(method),
		resourceType: resourceType,
		startedAt:    time.Now(),
	}
	t.lastNetworkActivity = time.Now()
}

func (t *tab) recordNetworkResponse(requestID string, status int, rawURL, resourceType string) {
	t.mu.Lock()
	if t.inflightRequests == nil {
		t.inflightRequests = make(map[string]trackedRequest)
	}
	req, ok := t.inflightRequests[requestID]
	if ok {
		req.status = status
		if rawURL != "" {
			req.url = RedactURL(rawURL)
		}
		if resourceType != "" {
			req.resourceType = resourceType
		}
		t.inflightRequests[requestID] = req
	}
	t.lastNetworkActivity = time.Now()
	t.mu.Unlock()

	if status >= 400 {
		u := RedactURL(rawURL)
		if ok {
			u = req.url
		}
		t.appendConsole(ConsoleEntry{
			Level:     "network",
			Text:      fmt.Sprintf("HTTP %d %s %s", status, req.method, u),
			URL:       u,
			Timestamp: time.Now().UnixMilli(),
		})
	}
}

func (t *tab) recordNetworkFinished(requestID string) {
	if requestID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	t.lastNetworkActivity = now
	if t.inflightRequests == nil {
		return
	}
	req, ok := t.inflightRequests[requestID]
	if !ok {
		return
	}
	delete(t.inflightRequests, requestID)
	t.appendNetworkLocked(NetworkLogEntry{
		Kind:         "network",
		Method:       req.method,
		URL:          req.url,
		ResourceType: req.resourceType,
		Status:       req.status,
		DurationMs:   max(0, now.Sub(req.startedAt).Milliseconds()),
		Failed:       req.status >= 400,
		Timestamp:    now.UnixMilli(),
	})
}

func (t *tab) recordNetworkFailed(requestID, resourceType, errorText string, canceled bool) {
	now := time.Now()
	t.mu.Lock()
	t.lastNetworkActivity = now
	var req trackedRequest
	var ok bool
	if t.inflightRequests != nil && requestID != "" {
		req, ok = t.inflightRequests[requestID]
		delete(t.inflightRequests, requestID)
	}
	if !canceled {
		method := req.method
		if method == "" {
			method = "GET"
		}
		rtype := req.resourceType
		if rtype == "" {
			rtype = resourceType
		}
		t.appendNetworkLocked(NetworkLogEntry{
			Kind:         "network",
			Method:       method,
			URL:          req.url,
			ResourceType: rtype,
			Status:       req.status,
			DurationMs:   max(0, now.Sub(req.startedAt).Milliseconds()),
			Failed:       true,
			ErrorText:    errorText,
			Timestamp:    now.UnixMilli(),
		})
	}
	t.mu.Unlock()

	if !canceled && errorText != "" {
		label := resourceType
		if ok && req.resourceType != "" {
			label = req.resourceType
		}
		if label == "" {
			label = "Network"
		}
		t.appendConsole(ConsoleEntry{
			Level:     "network",
			Text:      fmt.Sprintf("[%s] %s", label, errorText),
			URL:       req.url,
			Timestamp: now.UnixMilli(),
		})
	}
}

// Logs returns bounded console/exception logs and network request/response/failure metadata.
func (m *Manager) Logs(id string, opts LogsOptions) (LogsResult, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return LogsResult{}, ErrTabNotFound
	}

	incConsole := opts.IncludeConsole == nil || *opts.IncludeConsole
	incNetwork := opts.IncludeNetwork == nil || *opts.IncludeNetwork
	limit := opts.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	res := LogsResult{
		TabID:          id,
		DroppedConsole: t.droppedConsole,
		DroppedNetwork: t.droppedNetwork,
		Inflight:       len(t.inflightRequests),
	}
	if incConsole && len(t.consoleLogs) > 0 {
		start := 0
		if len(t.consoleLogs) > limit {
			start = len(t.consoleLogs) - limit
		}
		res.Console = make([]ConsoleEntry, len(t.consoleLogs)-start)
		copy(res.Console, t.consoleLogs[start:])
	}
	if incNetwork && len(t.networkLogs) > 0 {
		start := 0
		if len(t.networkLogs) > limit {
			start = len(t.networkLogs) - limit
		}
		res.Network = make([]NetworkLogEntry, len(t.networkLogs)-start)
		copy(res.Network, t.networkLogs[start:])
	}

	if opts.Clear {
		if incConsole {
			t.consoleLogs = nil
			t.consoleCursor = 0
			t.droppedConsole = 0
		}
		if incNetwork {
			t.networkLogs = nil
			t.droppedNetwork = 0
		}
	}
	return res, nil
}
