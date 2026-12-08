package botsmcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"composer/internal/bots"
)

type EndpointInfo struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// Server is a standalone, loopback-only MCP server dedicated to Orchestrator Bots.
// Kept separate from the primary orchestrator MCP so normal agents stay lean and
// automated callers cannot alter owner-only bot safety settings.
type Server struct {
	engine        *bots.Engine
	token         string
	url           string
	discoveryPath string
	listener      net.Listener
	httpSrv       *http.Server
	mu            sync.RWMutex
}

func NewServer(engine *bots.Engine) *Server {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return &Server{
		engine: engine,
		token:  base64.RawURLEncoding.EncodeToString(b),
	}
}

// SetDiscoveryPath configures a 0600 JSON file (e.g. ~/.orchestrator/bots_mcp.json)
// written on Start and removed on Close so local agents/bridges can connect cleanly.
func (s *Server) SetDiscoveryPath(path string) {
	s.mu.Lock()
	s.discoveryPath = path
	s.mu.Unlock()
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.listener = ln
	port := ln.Addr().(*net.TCPAddr).Port
	s.url = fmt.Sprintf("http://127.0.0.1:%d/mcp", port)

	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleMCP)
	s.httpSrv = &http.Server{Handler: mux}
	if s.discoveryPath != "" {
		_ = os.MkdirAll(filepath.Dir(s.discoveryPath), 0o700)
		if data, err := json.MarshalIndent(EndpointInfo{URL: s.url, Token: s.token}, "", "  "); err == nil {
			_ = os.WriteFile(s.discoveryPath, data, 0o600)
		}
	}
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return nil
}

func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	disc := s.discoveryPath
	s.httpSrv = nil
	s.listener = nil
	s.mu.Unlock()
	if disc != "" {
		_ = os.Remove(disc)
	}
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func (s *Server) Endpoint() EndpointInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return EndpointInfo{URL: s.url, Token: s.token}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	// Refuse browser cross-origin requests before checking auth (OpenBot pattern).
	if r.Header.Get("Origin") != "" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if auth == "" || subtle.ConstantTimeCompare([]byte(auth), []byte(s.token)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, rpcResponse{JSONRPC: "2.0", ID: nil, Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}

	switch req.Method {
	case "initialize":
		writeJSON(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]string{"name": "orchestrator-bots", "version": "1.0.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			},
		})
	case "tools/list":
		writeJSON(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": toolDefinitions()},
		})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			writeJSON(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}})
			return
		}
		out, err := s.callTool(r.Context(), params.Name, params.Arguments)
		if err != nil {
			writeJSON(w, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]string{{"type": "text", "text": err.Error()}},
				},
			})
			return
		}
		text, _ := json.MarshalIndent(out, "", "  ")
		writeJSON(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]string{{"type": "text", "text": string(text)}},
			},
		})
	default:
		writeJSON(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}})
	}
}

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) (any, error) {
	if s.engine == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	str := func(k string) string {
		v, _ := args[k].(string)
		return strings.TrimSpace(v)
	}
	switch name {
	case "list_bots":
		return s.engine.Overview(ctx)
	case "get_bot_runs":
		limit := 15
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		return s.engine.ListRuns(ctx, str("bot_id"), limit)
	case "get_bot_run_diff":
		runID := str("run_id")
		if runID == "" {
			return nil, fmt.Errorf("run_id is required")
		}
		return s.engine.GetRunDiff(ctx, runID)
	case "list_bot_triggers":
		return s.engine.ListTriggers(ctx, str("bot_id"))
	case "trigger_bot":
		botID := str("bot_id")
		if botID == "" {
			return nil, fmt.Errorf("bot_id is required")
		}
		return s.engine.TriggerRun(ctx, botID, bots.OriginAgentMCP, str("prompt"))
	case "read_bot_memory":
		botID := str("bot_id")
		if botID == "" {
			return nil, fmt.Errorf("bot_id is required")
		}
		entries, err := s.engine.ListMemory(ctx, botID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"memoryFile": s.engine.ReadBotMemoryFile(botID),
			"entries":    entries,
		}, nil
	case "bot_exec_with_secrets":
		botID := str("bot_id")
		command := str("command")
		if botID == "" || command == "" {
			return nil, fmt.Errorf("bot_id and command are required")
		}
		out, exitCode, err := s.engine.ExecWithBotSecrets(ctx, botID, command, str("cwd"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"output": out, "exitCode": exitCode}, nil
	case "append_bot_note":
		botID := str("bot_id")
		key := str("key")
		note := str("note")
		if botID == "" || key == "" || note == "" {
			return nil, fmt.Errorf("bot_id, key, and note are required")
		}
		payload, _ := json.Marshal(map[string]any{"note": note, "at": time.Now().UTC().Format(time.RFC3339)})
		if err := s.engine.PutMemory(ctx, botID, key, string(payload)); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "pause_bot":
		return s.engine.SetBotEnabled(ctx, str("bot_id"), false)
	case "resume_bot":
		return s.engine.SetBotEnabled(ctx, str("bot_id"), true)
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{"name": "list_bots", "description": "List configured Orchestrator Bots and their latest run digest.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "get_bot_runs", "description": "List recent runs for a bot.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}}}},
		{"name": "get_bot_run_diff", "description": "Inspect the isolated git worktree diff for a repo bot run.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"run_id": map[string]any{"type": "string"}}, "required": []string{"run_id"}}},
		{"name": "list_bot_triggers", "description": "List configured routines and zero-token triggers for a bot.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}}}},
		{"name": "trigger_bot", "description": "Trigger a bot run with an optional task note (subject to bot rate limits and quota floor).", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}, "prompt": map[string]any{"type": "string"}}, "required": []string{"bot_id"}}},
		{"name": "read_bot_memory", "description": "Read a bot's isolated memory file and key-value ledger.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}}, "required": []string{"bot_id"}}},
		{"name": "bot_exec_with_secrets", "description": "Run a shell command in the bot's workspace with ONLY that bot's allowed vault secrets injected as environment variables; all secret values are scrubbed from output.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}, "command": map[string]any{"type": "string"}, "cwd": map[string]any{"type": "string"}}, "required": []string{"bot_id", "command"}}},
		{"name": "append_bot_note", "description": "Leave a scoped handoff note in a bot's isolated memory.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}, "key": map[string]any{"type": "string"}, "note": map[string]any{"type": "string"}}, "required": []string{"bot_id", "key", "note"}}},
		{"name": "pause_bot", "description": "Pause a bot.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}}, "required": []string{"bot_id"}}},
		{"name": "resume_bot", "description": "Resume a paused bot.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"bot_id": map[string]any{"type": "string"}}, "required": []string{"bot_id"}}},
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
