package browser

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRedactURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://user:secret@example.com/path?token=abc&ok=1#frag", "https://example.com/path?ok=%5BREDACTED%5D&token=%5BREDACTED%5D"},
		{"http://localhost:5173/dashboard", "http://localhost:5173/dashboard"},
		{"file:///C:/Users/secret.txt", "file:[redacted]"},
		{"", "about:blank"},
	}
	for _, tc := range cases {
		got := RedactURL(tc.in)
		if got != tc.want {
			t.Errorf("RedactURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNetworkDiagnosticsAndLogs(t *testing.T) {
	mgr := NewManager("")
	tabObj := &tab{
		id:          "tab-diag",
		threadID:    "th-1",
		subscribers: make(map[chan tabEvent]struct{}),
	}
	mgr.mu.Lock()
	mgr.tabs[tabObj.id] = tabObj
	mgr.mu.Unlock()

	mgr.handleTabCDPEvent(tabObj, "Network.requestWillBeSent", json.RawMessage(`{"requestId":"r1","type":"Fetch","request":{"method":"post","url":"https://api.example.com/items?apiKey=secret123"}}`))
	mgr.handleTabCDPEvent(tabObj, "Network.responseReceived", json.RawMessage(`{"requestId":"r1","type":"Fetch","response":{"status":502,"url":"https://api.example.com/items?apiKey=secret123"}}`))
	mgr.handleTabCDPEvent(tabObj, "Network.loadingFinished", json.RawMessage(`{"requestId":"r1"}`))

	mgr.handleTabCDPEvent(tabObj, "Network.requestWillBeSent", json.RawMessage(`{"requestId":"r2","type":"XHR","request":{"method":"GET","url":"http://localhost:3000/ping"}}`))
	mgr.handleTabCDPEvent(tabObj, "Network.loadingFailed", json.RawMessage(`{"requestId":"r2","type":"XHR","errorText":"net::ERR_CONNECTION_REFUSED","canceled":false}`))

	res, err := mgr.Logs("tab-diag", LogsOptions{Limit: 10})
	if err != nil {
		t.Fatalf("Logs failed: %v", err)
	}
	if len(res.Network) != 2 {
		t.Fatalf("expected 2 network entries, got %d: %+v", len(res.Network), res.Network)
	}
	if strings.Contains(res.Network[0].URL, "secret123") {
		t.Fatalf("expected query param to be redacted, got %q", res.Network[0].URL)
	}
	if res.Network[0].Status != 502 || !res.Network[0].Failed || res.Network[0].Method != "POST" {
		t.Fatalf("unexpected first network entry: %+v", res.Network[0])
	}
	if !res.Network[1].Failed || res.Network[1].ErrorText != "net::ERR_CONNECTION_REFUSED" {
		t.Fatalf("unexpected second network entry: %+v", res.Network[1])
	}
	if res.Inflight != 0 {
		t.Fatalf("expected 0 inflight requests, got %d", res.Inflight)
	}

	errs := mgr.DrainNewErrors("tab-diag")
	if len(errs) < 2 {
		t.Fatalf("expected console errors surfaced for HTTP 502 and ERR_CONNECTION_REFUSED, got %+v", errs)
	}

	// Verify clear=true resets logs
	if _, err := mgr.Logs("tab-diag", LogsOptions{Clear: true}); err != nil {
		t.Fatalf("Logs(clear) failed: %v", err)
	}
	after, err := mgr.Logs("tab-diag", LogsOptions{})
	if err != nil {
		t.Fatalf("Logs after clear failed: %v", err)
	}
	if len(after.Network) != 0 || len(after.Console) != 0 {
		t.Fatalf("expected cleared logs, got %+v", after)
	}
}

func TestResolveWorkspaceUploadPaths(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()

	sub := filepath.Join(ws, "fixtures")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	validFile := filepath.Join(sub, "hello.txt")
	if err := os.WriteFile(validFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}

	resolved, err := ResolveWorkspaceUploadPaths(ws, []string{"fixtures/hello.txt"})
	if err != nil {
		t.Fatalf("expected valid relative path to succeed, got %v", err)
	}
	if len(resolved) != 1 || filepath.Base(resolved[0]) != "hello.txt" {
		t.Fatalf("unexpected resolved files: %+v", resolved)
	}

	for _, bad := range [][]string{
		{"../" + filepath.Base(outside) + "/secret.txt"},
		{outsideFile},
		{"fixtures"},
		{"fixtures/missing.txt"},
		{"fixtures/hello.txt", "fixtures/hello.txt"},
	} {
		if _, err := ResolveWorkspaceUploadPaths(ws, bad); err == nil {
			t.Errorf("expected error for %+v", bad)
		}
	}
}

func TestGlobToRegexp(t *testing.T) {
	re, err := globToRegexp("http://localhost:*/app/**")
	if err != nil {
		t.Fatal(err)
	}
	if !re.MatchString("http://localhost:5173/app/users/42") {
		t.Fatal("expected glob to match nested path")
	}
	if re.MatchString("http://localhost:5173/other/page") {
		t.Fatal("expected glob not to match /other/page")
	}
}

func TestRunScriptWithMockCDP(t *testing.T) {
	var methods []string
	var methodsMu sync.Mutex

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		for {
			var req cdpRequest
			if err := conn.ReadJSON(&req); err != nil {
				return
			}
			methodsMu.Lock()
			methods = append(methods, req.Method)
			methodsMu.Unlock()

			var res any = map[string]any{}
			if req.Method == "Runtime.evaluate" {
				b, _ := json.Marshal(req.Params)
				var p struct {
					Expression string `json:"expression"`
				}
				_ = json.Unmarshal(b, &p)
				switch {
				case strings.Contains(p.Expression, "location.href"):
					res = map[string]any{"result": map[string]any{"type": "string", "value": "http://localhost:5173/home"}}
				case strings.Contains(p.Expression, "document.title"):
					res = map[string]any{"result": map[string]any{"type": "string", "value": "Home"}}
				case strings.Contains(p.Expression, "document.readyState"):
					res = map[string]any{"result": map[string]any{"type": "string", "value": "complete"}}
				case strings.Contains(p.Expression, "accessibleName(el)"):
					res = map[string]any{"result": map[string]any{"type": "object", "value": map[string]any{"x": 120.0, "y": 45.0, "label": "Save"}}}
				case strings.Contains(p.Expression, "sum"):
					res = map[string]any{"result": map[string]any{"type": "number", "value": 42}}
				}
			}
			_ = conn.WriteJSON(map[string]any{"id": req.ID, "result": res})
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cdpClient, err := DialCDP(ctx, wsURL)
	if err != nil {
		t.Fatalf("DialCDP failed: %v", err)
	}
	defer cdpClient.Close()

	mgr := NewManager("")
	mgr.cdp = cdpClient
	tabObj := &tab{
		id:          "tab-run",
		threadID:    "th-run",
		sessionID:   "sess-run",
		url:         "http://localhost:5173/home",
		title:       "Home",
		width:       1280,
		height:      800,
		dpr:         1,
		subscribers: make(map[chan tabEvent]struct{}),
	}
	mgr.tabs[tabObj.id] = tabObj

	res, err := mgr.RunScript(ctx, "tab-run", "", `
		console.log("starting");
		await page.getByRole("button", { name: "Save" }).click();
		await page.waitForURL("http://localhost:*/home");
		await page.waitForLoadState("networkidle");
		const total = await page.evaluate((x) => ({ sum: x + 2 }), 40);
		return { url: page.url(), title: page.title(), total };
	`, 5000)
	if err != nil {
		t.Fatalf("RunScript failed: %v", err)
	}
	if len(res.Logs) != 1 || res.Logs[0] != "starting" {
		t.Fatalf("unexpected logs: %+v", res.Logs)
	}
	m, ok := res.Value.(map[string]any)
	if !ok || m["url"] != "http://localhost:5173/home" || m["title"] != "Home" {
		t.Fatalf("unexpected RunScript return value: %#v", res.Value)
	}

	methodsMu.Lock()
	sawMouse := false
	for _, mName := range methods {
		if mName == "Input.dispatchMouseEvent" {
			sawMouse = true
			break
		}
	}
	methodsMu.Unlock()
	if !sawMouse {
		t.Fatal("expected locator.click() to dispatch real Input.dispatchMouseEvent")
	}

	// Verify timeout interrupts runaway loop
	_, err = mgr.RunScript(ctx, "tab-run", "", `while (true) {}`, 150)
	if err == nil {
		t.Fatal("expected runaway script to fail on timeout")
	}
}
