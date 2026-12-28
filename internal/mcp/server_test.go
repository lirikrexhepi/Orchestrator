package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"composer/internal/domain"
)

type mockBackend struct {
	providers    []ProviderInfo
	threads      map[string]ThreadSummary
	delegateFunc func(req DelegateRequest) (DelegateResult, error)
	readFunc     func(threadID, view string, limit, maxChars int) (ThreadReadResult, error)
	sendFunc     func(callerID, targetID, message string) error
	stopFunc     func(callerID, targetID string, interruptOnly bool) error
	secretFunc   func(callerID string, req SecretRequestInput) (SecretRequestResult, error)
}

func (m *mockBackend) ListProviders(ctx context.Context) ([]ProviderInfo, error) {
	return m.providers, nil
}
func (m *mockBackend) ListThreads(ctx context.Context, limit int) ([]ThreadSummary, error) {
	var list []ThreadSummary
	for _, t := range m.threads {
		list = append(list, t)
		if len(list) >= limit {
			break
		}
	}
	return list, nil
}
func (m *mockBackend) GetThread(ctx context.Context, threadID string) (ThreadSummary, bool, error) {
	t, ok := m.threads[threadID]
	return t, ok, nil
}
func (m *mockBackend) DelegateTask(ctx context.Context, req DelegateRequest) (DelegateResult, error) {
	if m.delegateFunc != nil {
		return m.delegateFunc(req)
	}
	return DelegateResult{ThreadID: "t-child", Title: req.Title, Driver: string(req.Driver), Status: "running"}, nil
}
func (m *mockBackend) ReadThread(ctx context.Context, threadID string, view string, limit int, maxChars int) (ThreadReadResult, error) {
	if m.readFunc != nil {
		return m.readFunc(threadID, view, limit, maxChars)
	}
	return ThreadReadResult{
		Thread: ThreadSummary{ThreadID: threadID},
		Items:  []ThreadReadItem{},
	}, nil
}
func (m *mockBackend) SendToThread(ctx context.Context, callerID, targetID, message string) error {
	if m.sendFunc != nil {
		return m.sendFunc(callerID, targetID, message)
	}
	return nil
}
func (m *mockBackend) StopThread(ctx context.Context, callerID, targetID string, interruptOnly bool) error {
	if m.stopFunc != nil {
		return m.stopFunc(callerID, targetID, interruptOnly)
	}
	return nil
}
func (m *mockBackend) RequestSecret(ctx context.Context, callerID string, req SecretRequestInput) (SecretRequestResult, error) {
	if m.secretFunc != nil {
		return m.secretFunc(callerID, req)
	}
	return SecretRequestResult{Cancelled: true}, nil
}

func TestTokenBudgetsAndSchemas(t *testing.T) {
	tools := AllTools()
	if len(tools) != 32 {
		t.Fatalf("expected 32 tools, got %d", len(tools))
	}

	for _, tool := range tools {
		b, err := json.Marshal(tool)
		if err != nil {
			t.Fatalf("failed to marshal tool %s: %v", tool.Name, err)
		}
		if len(b) >= 900 {
			t.Errorf("tool %s exceeds 900 bytes budget: got %d bytes", tool.Name, len(b))
		}

		// Ensure all enums are non-empty strings and no non-string types
		for propName, prop := range tool.InputSchema.Properties {
			for _, enumVal := range prop.Enum {
				if enumVal == "" {
					t.Errorf("tool %s prop %s has empty enum value", tool.Name, propName)
				}
			}
		}
	}

	listResult := map[string]any{"tools": tools}
	listBytes, err := json.Marshal(listResult)
	if err != nil {
		t.Fatalf("failed to marshal tools/list: %v", err)
	}
	t.Logf("tools/list exact serialized byte count: %d bytes", len(listBytes))

	if len(listBytes) >= 12800 {
		t.Errorf("tools/list exceeds 12,800 bytes budget: got %d bytes", len(listBytes))
	}
}

func TestAuthAndSecurity(t *testing.T) {
	backend := &mockBackend{}
	srv := NewServer(backend)
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Close(context.Background())

	scope := CallerScope{
		ThreadID:   "th-1",
		Driver:     domain.DriverClaude,
		Cwd:        "/workspace",
		Permission: domain.PermissionDefault,
	}
	cred, err := srv.Registry().Issue(endpoint, scope)
	if err != nil {
		t.Fatalf("failed to issue credential: %v", err)
	}

	client := &http.Client{}

	// 1. Missing Authorization header -> 401
	{
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", resp.StatusCode)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("expected Cache-Control: no-store, got %s", resp.Header.Get("Cache-Control"))
		}
		if !strings.Contains(resp.Header.Get("WWW-Authenticate"), "invalid_token") {
			t.Errorf("expected WWW-Authenticate header, got %s", resp.Header.Get("WWW-Authenticate"))
		}
	}

	// 2. Bad token -> 401
	{
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer bad-token-xyz")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d", resp.StatusCode)
		}
	}

	// 3. Origin header present -> 403 Forbidden
	{
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		req.Header.Set("Origin", "http://attacker.example.com")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("expected 403 Forbidden, got %d", resp.StatusCode)
		}
	}

	// 4. Initialize session -> 200 OK + Mcp-Session-Id header
	var sessionID string
	{
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("expected 200 OK, got %d", resp.StatusCode)
		}
		sessionID = resp.Header.Get("Mcp-Session-Id")
		if sessionID == "" {
			t.Fatalf("expected Mcp-Session-Id header")
		}
	}

	// 5. DELETE /mcp with sessionID -> 204 No Content
	{
		req, _ := http.NewRequest(http.MethodDelete, endpoint, nil)
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		req.Header.Set("Mcp-Session-Id", sessionID)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("expected 204 No Content, got %d", resp.StatusCode)
		}
	}

	// 6. DELETE /mcp again -> 404 Not Found
	{
		req, _ := http.NewRequest(http.MethodDelete, endpoint, nil)
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		req.Header.Set("Mcp-Session-Id", sessionID)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("expected 404 Not Found, got %d", resp.StatusCode)
		}
	}

	// 7. Oversized body (>1 MB rejected)
	{
		oversized := make([]byte, (1<<20)+1024)
		req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(oversized))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("expected 413 Request Entity Too Large, got %d", resp.StatusCode)
		}
	}

	// 8. Revoking thread cascades to HTTP sessions (401)
	{
		cred2, _ := srv.Registry().Issue(endpoint, CallerScope{ThreadID: "th-cascade", Permission: domain.PermissionDefault})
		// Initialize session for cred2
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred2.Token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		s2ID := resp.Header.Get("Mcp-Session-Id")
		resp.Body.Close()

		if s2ID == "" {
			t.Fatalf("expected session ID for cred2")
		}

		// Verify session is active
		srv.mu.Lock()
		_, existsBefore := srv.sessions[s2ID]
		srv.mu.Unlock()
		if !existsBefore {
			t.Fatalf("session should exist before revoke")
		}

		// Revoke thread
		srv.Registry().RevokeThread("th-cascade")

		// Verify session was cascaded and removed
		srv.mu.Lock()
		_, existsAfter := srv.sessions[s2ID]
		srv.mu.Unlock()
		if existsAfter {
			t.Errorf("expected session to be cascade-deleted after thread revocation")
		}

		// Request with revoked token returns 401
		req2, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"ping"}`))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("Authorization", "Bearer "+cred2.Token)
		resp2, err := client.Do(req2)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp2.Body.Close()
		if resp2.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected 401 after revocation, got %d", resp2.StatusCode)
		}
	}
}

func TestToolsCallContentAndOmission(t *testing.T) {
	backend := &mockBackend{
		providers: []ProviderInfo{{Driver: "claude", Models: []string{"claude-3-5-sonnet"}}},
	}
	srv := NewServer(backend)
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Close(context.Background())

	cred, _ := srv.Registry().Issue(endpoint, CallerScope{
		ThreadID:   "th-main",
		Driver:     domain.DriverClaude,
		Cwd:        "/repo",
		Permission: domain.PermissionDefault,
	})

	client := &http.Client{}

	// Successful tool call
	callPayload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"orchestrator_capabilities","arguments":{}}}`
	req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(callPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cred.Token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Verify structuredContent is NOT present
	if strings.Contains(bodyStr, "structuredContent") {
		t.Errorf("found duplicate structuredContent field: %s", bodyStr)
	}
	// Verify isError is omitted when false
	if strings.Contains(bodyStr, "isError") {
		t.Errorf("isError should be omitted when false: %s", bodyStr)
	}
	// Verify content text is present
	if !strings.Contains(bodyStr, `"content":[{"type":"text"`) {
		t.Errorf("expected content: [{ type: text, text }]: %s", bodyStr)
	}

	// Tool call error (unknown argument) -> isError MUST be true
	errPayload := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"orchestrator_capabilities","arguments":{"invalidKey":"val"}}}`
	req2, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(errPayload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+cred.Token)
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp2.Body.Close()

	body2, _ := io.ReadAll(resp2.Body)
	bodyStr2 := string(body2)

	if !strings.Contains(bodyStr2, `"isError":true`) {
		t.Errorf("expected isError: true on tool error: %s", bodyStr2)
	}
	if !strings.Contains(bodyStr2, "unknown argument") {
		t.Errorf("expected error message mentioning unknown argument: %s", bodyStr2)
	}
}

func TestPermissionFencing(t *testing.T) {
	backend := &mockBackend{
		threads: map[string]ThreadSummary{
			"th-high": {
				ThreadID:   "th-high",
				Permission: domain.PermissionBypass,
			},
			"th-low": {
				ThreadID:   "th-low",
				Permission: domain.PermissionPlan,
			},
		},
	}
	srv := NewServer(backend)
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Close(context.Background())

	// Caller with PermissionDefault (rank 1)
	cred, _ := srv.Registry().Issue(endpoint, CallerScope{
		ThreadID:   "th-caller",
		Driver:     domain.DriverClaude,
		Cwd:        "/app",
		Permission: domain.PermissionDefault,
	})

	client := &http.Client{}

	callTool := func(name string, args map[string]any) (CallToolResult, error) {
		argsBytes, _ := json.Marshal(args)
		payload := map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": json.RawMessage(argsBytes),
			},
		}
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		resp, err := client.Do(req)
		if err != nil {
			return CallToolResult{}, err
		}
		defer resp.Body.Close()
		var r struct {
			Result CallToolResult `json:"result"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			return CallToolResult{}, err
		}
		return r.Result, nil
	}

	// 1. Delegate task: escalate to bypassPermissions (rank 3 > caller rank 1) -> denied
	res, err := callTool("delegate_task", map[string]any{
		"title":          "Child",
		"task":           "Do work",
		"permissionMode": "bypassPermissions",
	})
	if err != nil {
		t.Fatalf("delegate_task failed: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "escalation denied") {
		t.Errorf("expected escalation denied error, got: %+v", res)
	}

	// 2. Delegate task: requested permissionPlan (rank 0 <= rank 1) -> allowed
	res, err = callTool("delegate_task", map[string]any{
		"title":          "Child",
		"task":           "Do work",
		"permissionMode": "plan",
	})
	if err != nil {
		t.Fatalf("delegate_task failed: %v", err)
	}
	if res.IsError {
		t.Errorf("expected delegate_task allowed, got error: %+v", res)
	}

	// 3. Send to target with higher permission (th-high: rank 3 > caller rank 1) -> denied
	res, err = callTool("send_to_thread", map[string]any{
		"threadId": "th-high",
		"message":  "hello",
	})
	if err != nil {
		t.Fatalf("send_to_thread failed: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "permission denied") {
		t.Errorf("expected permission denied for higher permission target, got: %+v", res)
	}

	// 4. Send to target with lower permission (th-low: rank 0 <= rank 1) -> allowed
	res, err = callTool("send_to_thread", map[string]any{
		"threadId": "th-low",
		"message":  "hello",
	})
	if err != nil {
		t.Fatalf("send_to_thread failed: %v", err)
	}
	if res.IsError {
		t.Errorf("expected send_to_thread allowed, got error: %+v", res)
	}

	// 5. Send to self thread -> denied
	res, err = callTool("send_to_thread", map[string]any{
		"threadId": "th-caller",
		"message":  "self message",
	})
	if err != nil {
		t.Fatalf("send_to_thread failed: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "caller's own thread") {
		t.Errorf("expected self-thread denied, got: %+v", res)
	}

	// 6. Stop target with higher permission -> denied
	res, err = callTool("stop_thread", map[string]any{
		"threadId": "th-high",
	})
	if err != nil {
		t.Fatalf("stop_thread failed: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "permission denied") {
		t.Errorf("expected permission denied for stop_thread, got: %+v", res)
	}

	// 7. Stop self thread -> denied
	res, err = callTool("stop_thread", map[string]any{
		"threadId": "th-caller",
	})
	if err != nil {
		t.Fatalf("stop_thread failed: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "caller's own thread") {
		t.Errorf("expected self-stop denied, got: %+v", res)
	}
}

func TestReadThreadDefaultsAndSafetyNet(t *testing.T) {
	// 10,000 runes text including multi-byte UTF-8 emojis and characters
	sampleRune := "🚀 Hello 世界! "
	var sb strings.Builder
	for sb.Len() < 10000 {
		sb.WriteString(sampleRune)
	}
	bigText := sb.String()

	var recordedView string
	backend := &mockBackend{
		readFunc: func(threadID, view string, limit, maxChars int) (ThreadReadResult, error) {
			recordedView = view
			return ThreadReadResult{
				Thread: ThreadSummary{ThreadID: threadID},
				Items: []ThreadReadItem{
					{Index: 0, Kind: "user", Text: bigText},
					{Index: 1, Kind: "assistant", Text: "second item"},
				},
			}, nil
		},
	}

	srv := NewServer(backend)
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Close(context.Background())

	cred, _ := srv.Registry().Issue(endpoint, CallerScope{ThreadID: "th-read", Permission: domain.PermissionDefault})

	client := &http.Client{}
	callPayload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_thread","arguments":{"threadId":"th-target","maxChars":800}}}`
	req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(callPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cred.Token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	var r struct {
		Result CallToolResult `json:"result"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&r)

	// Verify view default was "messages"
	if recordedView != "messages" {
		t.Errorf("expected default view 'messages', got %q", recordedView)
	}

	var readRes ThreadReadResult
	if err := json.Unmarshal([]byte(r.Result.Content[0].Text), &readRes); err != nil {
		t.Fatalf("failed to parse read_thread result: %v", err)
	}

	if !readRes.Truncated {
		t.Errorf("expected Truncated: true")
	}

	totalRunes := 0
	for _, item := range readRes.Items {
		if !utf8.ValidString(item.Text) {
			t.Errorf("trimmed text is not valid UTF-8: %s", item.Text)
		}
		totalRunes += utf8.RuneCountInString(item.Text)
	}

	if totalRunes > 800 {
		t.Errorf("expected total runes <= 800, got %d", totalRunes)
	}
}

func TestSessionCapAndOldestEviction(t *testing.T) {
	backend := &mockBackend{}
	srv := NewServer(backend)

	// Allocate 260 sessions
	for i := 0; i < 260; i++ {
		srv.allocateSession("hash-test")
	}

	srv.mu.Lock()
	count := len(srv.sessions)
	srv.mu.Unlock()

	if count > 256 {
		t.Errorf("expected session count capped at <= 256, got %d", count)
	}
}

func TestRequestSecretTool(t *testing.T) {
	var gotReq SecretRequestInput
	var gotCaller string
	backend := &mockBackend{
		secretFunc: func(callerID string, req SecretRequestInput) (SecretRequestResult, error) {
			gotCaller = callerID
			gotReq = req
			return SecretRequestResult{Value: "sk-test-secret-123"}, nil
		},
	}

	srv := NewServer(backend)
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Close(context.Background())

	cred, _ := srv.Registry().Issue(endpoint, CallerScope{ThreadID: "th-secret", Permission: domain.PermissionDefault})
	callPayload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"request_secret","arguments":{"name":"GitHub Token","description":"Need repo push access","envVar":"GITHUB_TOKEN"}}}`
	req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(callPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cred.Token)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	var r struct {
		Result CallToolResult `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if r.Result.IsError {
		t.Fatalf("unexpected tool error: %+v", r.Result.Content)
	}
	if gotCaller != "th-secret" || gotReq.Name != "GitHub Token" || gotReq.EnvVar != "GITHUB_TOKEN" {
		t.Fatalf("unexpected forwarded args: caller=%q req=%+v", gotCaller, gotReq)
	}
	var res SecretRequestResult
	if err := json.Unmarshal([]byte(r.Result.Content[0].Text), &res); err != nil {
		t.Fatalf("unmarshal secret result: %v", err)
	}
	if res.Value != "sk-test-secret-123" || res.Cancelled {
		t.Fatalf("unexpected secret result: %+v", res)
	}
}

type mockSearchBackend struct {
	mockBackend
	searchFunc func(query, cwd string, limit int) ([]ThreadSearchMatch, error)
}

func (m *mockSearchBackend) SearchThreads(ctx context.Context, query string, cwd string, limit int) ([]ThreadSearchMatch, error) {
	if m.searchFunc != nil {
		return m.searchFunc(query, cwd, limit)
	}
	return nil, nil
}

func TestSearchThreadsAndListThreadsQuery(t *testing.T) {
	// 1. Backend implementing SearchBackend
	var gotQuery, gotCwd string
	var gotLimit int
	searchBackend := &mockSearchBackend{
		mockBackend: mockBackend{
			threads: map[string]ThreadSummary{
				"th-1": {
					ThreadID:   "th-1",
					Title:      "Refactor MCP search",
					Driver:     "claude",
					Cwd:        "/repos/orchestrator",
					Status:     "idle",
					Permission: domain.PermissionAcceptEdits,
				},
			},
		},
		searchFunc: func(query, cwd string, limit int) ([]ThreadSearchMatch, error) {
			gotQuery = query
			gotCwd = cwd
			gotLimit = limit
			return []ThreadSearchMatch{
				{
					ThreadID:  "th-1",
					Title:     "Refactor MCP search",
					Driver:    "claude",
					Cwd:       "/repos/orchestrator",
					Status:    "idle",
					UpdatedAt: 1700000000000,
					Snippets:  []string{"[assistant] Added keyword search to MCP server"},
				},
			}, nil
		},
	}

	srv := NewServer(searchBackend)
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close(context.Background())

	cred, _ := srv.Registry().Issue(endpoint, CallerScope{ThreadID: "th-caller", Permission: domain.PermissionDefault})
	client := &http.Client{}

	callTool := func(name string, args map[string]any) CallToolResult {
		t.Helper()
		argsBytes, _ := json.Marshal(args)
		payload := map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": json.RawMessage(argsBytes),
			},
		}
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("tool call %s failed: %v", name, err)
		}
		defer resp.Body.Close()
		var r struct {
			Result CallToolResult `json:"result"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		return r.Result
	}

	// Empty query -> tool error
	errRes := callTool("search_threads", map[string]any{"query": "   "})
	if !errRes.IsError || !strings.Contains(errRes.Content[0].Text, "query is required") {
		t.Fatalf("expected query required error, got %+v", errRes)
	}

	// Valid search_threads call
	searchRes := callTool("search_threads", map[string]any{
		"query": "keyword search",
		"cwd":   "orchestrator",
		"limit": 10,
	})
	if searchRes.IsError {
		t.Fatalf("unexpected search_threads error: %+v", searchRes.Content)
	}
	if gotQuery != "keyword search" || gotCwd != "orchestrator" || gotLimit != 10 {
		t.Fatalf("unexpected SearchThreads args: query=%q cwd=%q limit=%d", gotQuery, gotCwd, gotLimit)
	}
	var matches []ThreadSearchMatch
	if err := json.Unmarshal([]byte(searchRes.Content[0].Text), &matches); err != nil {
		t.Fatalf("unmarshal search_threads: %v", err)
	}
	if len(matches) != 1 || matches[0].ThreadID != "th-1" || len(matches[0].Snippets) != 1 {
		t.Fatalf("unexpected search_threads matches: %+v", matches)
	}

	// list_threads with query delegates to SearchBackend and preserves Permission
	listRes := callTool("list_threads", map[string]any{"query": "MCP", "limit": 5})
	if listRes.IsError {
		t.Fatalf("unexpected list_threads error: %+v", listRes.Content)
	}
	if gotQuery != "MCP" || gotLimit != 5 {
		t.Fatalf("unexpected list_threads SearchThreads args: query=%q limit=%d", gotQuery, gotLimit)
	}
	var summaries []ThreadSummary
	if err := json.Unmarshal([]byte(listRes.Content[0].Text), &summaries); err != nil {
		t.Fatalf("unmarshal list_threads: %v", err)
	}
	if len(summaries) != 1 || summaries[0].ThreadID != "th-1" || summaries[0].Permission != domain.PermissionAcceptEdits {
		t.Fatalf("unexpected list_threads summaries: %+v", summaries)
	}

	// 2. Fallback when Backend does not implement SearchBackend
	fallbackBackend := &mockBackend{
		threads: map[string]ThreadSummary{
			"th-a": {ThreadID: "th-a", Title: "Fix auth bug", Cwd: "/repos/api", Driver: "claude", Status: "idle"},
			"th-b": {ThreadID: "th-b", Title: "Build UI", Cwd: "/repos/web", Driver: "codex", Status: "idle"},
		},
	}
	fbSrv := NewServer(fallbackBackend)
	fbEndpoint, err := fbSrv.Start(context.Background())
	if err != nil {
		t.Fatalf("start fallback server: %v", err)
	}
	defer fbSrv.Close(context.Background())
	fbCred, _ := fbSrv.Registry().Issue(fbEndpoint, CallerScope{ThreadID: "th-fb", Permission: domain.PermissionDefault})

	fbPayload := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_threads","arguments":{"query":"auth api"}}}`
	fbReq, _ := http.NewRequest(http.MethodPost, fbEndpoint, strings.NewReader(fbPayload))
	fbReq.Header.Set("Content-Type", "application/json")
	fbReq.Header.Set("Authorization", "Bearer "+fbCred.Token)
	fbResp, err := client.Do(fbReq)
	if err != nil {
		t.Fatalf("fallback list_threads failed: %v", err)
	}
	defer fbResp.Body.Close()
	var fbDecoded struct {
		Result CallToolResult `json:"result"`
	}
	if err := json.NewDecoder(fbResp.Body).Decode(&fbDecoded); err != nil {
		t.Fatalf("decode fallback: %v", err)
	}
	if fbDecoded.Result.IsError {
		t.Fatalf("fallback list_threads error: %+v", fbDecoded.Result.Content)
	}
	var fbList []ThreadSummary
	if err := json.Unmarshal([]byte(fbDecoded.Result.Content[0].Text), &fbList); err != nil {
		t.Fatalf("unmarshal fallback list: %v", err)
	}
	if len(fbList) != 1 || fbList[0].ThreadID != "th-a" {
		t.Fatalf("expected only th-a from fallback query, got %+v", fbList)
	}
}

func TestScopedToolBudgetsAndAnnotations(t *testing.T) {
	cases := []struct {
		name      string
		scope     CallerScope
		wantCount int
		maxBytes  int
	}{
		{
			name:      "normal-agent",
			scope:     CallerScope{ThreadID: "t-norm", Permission: domain.PermissionDefault},
			wantCount: 36,
			maxBytes:  15500,
		},
		{
			name:      "linked-device-agent",
			scope:     CallerScope{ThreadID: "t-peer", Permission: domain.PermissionDefault, HasLinkedDevices: true},
			wantCount: 38,
			maxBytes:  16500,
		},
		{
			name: "bot-coordinator-full",
			scope: CallerScope{
				ThreadID:          "t-bot",
				IsBot:             true,
				BotID:             "b1",
				BotMode:           "direct",
				HumanRooted:       true,
				AllowBrowser:      true,
				HasAllowedSecrets: true,
			},
			wantCount: 45,
			maxBytes:  20000,
		},
		{
			name: "bot-worker",
			scope: CallerScope{
				ThreadID: "t-wrk",
				IsBot:    true,
				BotID:    "b1",
				BotMode:  "worker",
			},
			wantCount: 16,
			maxBytes:  8000,
		},
	}
	for _, tc := range cases {
		tools := ToolsForScope(tc.scope)
		b, err := json.Marshal(map[string]any{"tools": tools})
		if err != nil {
			t.Fatalf("%s: marshal failed: %v", tc.name, err)
		}
		t.Logf("%s: %d tools, %d bytes", tc.name, len(tools), len(b))
		if len(tools) != tc.wantCount {
			t.Errorf("%s: expected %d tools, got %d", tc.name, tc.wantCount, len(tools))
		}
		if len(b) >= tc.maxBytes {
			t.Errorf("%s: serialized size %d >= %d budget", tc.name, len(b), tc.maxBytes)
		}
	}

	byName := make(map[string]Tool)
	for _, tool := range ToolsForScope(CallerScope{ThreadID: "t-all", IsBot: true, BotMode: "direct", HumanRooted: true, AllowBrowser: true, HasAllowedSecrets: true}) {
		byName[tool.Name] = tool
	}
	for _, ro := range []string{"orchestrator_capabilities", "browser_snapshot"} {
		tool, ok := byName[ro]
		if !ok || tool.Annotations == nil || !tool.Annotations.ReadOnly || tool.Annotations.Destructive {
			t.Errorf("expected %s to have readOnlyHint=true destructiveHint=false, got %+v", ro, tool.Annotations)
		}
	}
	for _, dest := range []string{"stop_thread", "browser_run", "bot_exec_with_secrets"} {
		tool, ok := byName[dest]
		if !ok || tool.Annotations == nil || !tool.Annotations.Destructive || tool.Annotations.ReadOnly {
			t.Errorf("expected %s to have destructiveHint=true readOnlyHint=false, got %+v", dest, tool.Annotations)
		}
	}
}

func TestSetVersionInInitialize(t *testing.T) {
	srv := NewServer(&mockBackend{})
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(context.Background())
	cred, _ := srv.Registry().Issue(endpoint, CallerScope{ThreadID: "t-ver", Permission: domain.PermissionDefault})

	doInit := func() string {
		req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			Result struct {
				ServerInfo struct {
					Version string `json:"version"`
				} `json:"serverInfo"`
			} `json:"result"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out.Result.ServerInfo.Version
	}

	if got := doInit(); got != "0.1.0" {
		t.Fatalf("expected default version 0.1.0, got %q", got)
	}
	srv.SetVersion("1.3.10")
	if got := doInit(); got != "1.3.10" {
		t.Fatalf("expected updated version 1.3.10, got %q", got)
	}
	srv.SetVersion("   ")
	if got := doInit(); got != "1.3.10" {
		t.Fatalf("expected blank SetVersion to preserve 1.3.10, got %q", got)
	}
}

func TestRegistryResolveConcurrent(t *testing.T) {
	reg := NewRegistry(nil)
	cred, err := reg.Issue("http://127.0.0.1:0/mcp", CallerScope{ThreadID: "t-race", Permission: domain.PermissionDefault})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errCh := make(chan string, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				scope, _, _, ok := reg.Resolve(cred.Token)
				if !ok || scope.ThreadID != "t-race" {
					select {
					case errCh <- "unexpected Resolve failure":
					default:
					}
					return
				}
			}
		}()
	}
	wg.Wait()
	select {
	case msg := <-errCh:
		t.Fatal(msg)
	default:
	}
}

type slowSecretBackend struct {
	mockBackend
	delay time.Duration
}

func (s *slowSecretBackend) ListProviders(context.Context) ([]ProviderInfo, error) {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	return []ProviderInfo{{Driver: "claude", Models: []string{"sonnet"}}}, nil
}

func TestSSEProgressKeepalive(t *testing.T) {
	sb := &slowSecretBackend{delay: 80 * time.Millisecond}
	srv := NewServer(sb)
	srv.progressInterval = 25 * time.Millisecond
	endpoint, err := srv.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(context.Background())
	cred, _ := srv.Registry().Issue(endpoint, CallerScope{ThreadID: "t-sse", Permission: domain.PermissionDefault})

	// 1. Slow call with Accept: text/event-stream and _meta.progressToken emits progress + final result.
	payload := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"orchestrator_capabilities","arguments":{},"_meta":{"progressToken":"tok-1"}}}`
	req, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+cred.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := string(raw)
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream for slow call, got %q (body=%s)", ct, body)
	}
	if !strings.Contains(body, `"notifications/progress"`) || !strings.Contains(body, `"tok-1"`) {
		t.Fatalf("expected progress notification with tok-1, got: %s", body)
	}
	if !strings.Contains(body, `"id":7`) || !strings.Contains(body, `claude`) {
		t.Fatalf("expected final JSON-RPC result in SSE stream, got: %s", body)
	}

	// 2. Fast call stays plain application/json (zero SSE overhead).
	sb.delay = 0
	req2, _ := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(payload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Accept", "application/json, text/event-stream")
	req2.Header.Set("Authorization", "Bearer "+cred.Token)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if ct := resp2.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("expected application/json for fast call, got %q (body=%s)", ct, string(raw2))
	}
	if !strings.Contains(string(raw2), `claude`) {
		t.Fatalf("expected claude in fast JSON response, got: %s", string(raw2))
	}
}
