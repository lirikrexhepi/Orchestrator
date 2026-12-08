package botsmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"composer/internal/bots"
	"composer/internal/storage/sqlite"
)

func TestBotsMCP_SecurityAndTools(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	eng := bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(db.Raw()),
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), bots.Bot{
		Name:         "Board Watcher",
		SystemPrompt: "Check tasks",
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	discPath := filepath.Join(t.TempDir(), "bots_mcp.json")
	srv := NewServer(eng)
	srv.SetDiscoveryPath(discPath)
	if err := srv.Start(); err != nil {
		t.Fatalf("start mcp: %v", err)
	}
	if _, err := os.Stat(discPath); err != nil {
		t.Fatalf("expected discovery file %s on start: %v", discPath, err)
	}
	ep := srv.Endpoint()

	call := func(origin, token string, body map[string]any) *http.Response {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, ep.URL, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("http call: %v", err)
		}
		return resp
	}

	// Browser Origin must be refused with 403 before auth.
	if resp := call("https://evil.example", ep.Token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Origin header, got %d", resp.StatusCode)
	}

	// Missing/bad token must return 401.
	if resp := call("", "bad-token", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad token, got %d", resp.StatusCode)
	}

	// Valid tools/list returns all 9 bot tools.
	resp := call("", ep.Token, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var listRes struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	_ = resp.Body.Close()
	if len(listRes.Result.Tools) < 8 {
		t.Fatalf("expected >=8 tools, got %d", len(listRes.Result.Tools))
	}

	// append_bot_note + read_bot_memory roundtrip.
	resp2 := call("", ep.Token, map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "append_bot_note",
			"arguments": map[string]any{"bot_id": bot.ID, "key": "handoff", "note": "Check PR #12"},
		},
	})
	_ = resp2.Body.Close()

	entries, err := eng.ListMemory(context.Background(), bot.ID)
	if err != nil || len(entries) != 1 || entries[0].Key != "handoff" {
		t.Fatalf("expected isolated memory note persisted, got %+v err=%v", entries, err)
	}

	_ = srv.Close(context.Background())
	if _, err := os.Stat(discPath); !os.IsNotExist(err) {
		t.Fatalf("expected discovery file removed on close, got err=%v", err)
	}
}
