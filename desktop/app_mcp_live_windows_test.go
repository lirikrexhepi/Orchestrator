//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"composer/internal/browser"
	"composer/internal/domain"
	"composer/internal/mcp"

	"golang.org/x/sys/windows"
)

func openLiveWindow(t *testing.T) uintptr {
	t.Helper()
	user32 := windows.NewLazySystemDLL("user32.dll")
	ready := make(chan uintptr, 1)
	go func() {
		runtime.LockOSThread()
		class, _ := windows.UTF16PtrFromString("STATIC")
		const visibleClippedWindow = 0x00CF0000 | 0x10000000 | 0x02000000
		hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, visibleClippedWindow, 40, 40, 1100, 800, 0, 0, 0, 0)
		ready <- hwnd
		var msg [64]byte
		for {
			got, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(got) <= 0 {
				return
			}
			_, _, _ = user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	hwnd := <-ready
	if hwnd == 0 {
		t.Fatal("no window")
	}
	return hwnd
}

func TestLiveBrowserToolsReturnScreenshots(t *testing.T) {
	if os.Getenv("ORCH_LIVE_WEBVIEW2") == "" {
		t.Skip("set ORCH_LIVE_WEBVIEW2=1 to run against a real WebView2 runtime")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<title>%s</title><body style="background:#246;height:3000px"><h1 id=x>ready</h1>`, r.URL.Path)
	}))
	defer site.Close()
	profile, err := os.MkdirTemp("", "orch-live-mcp-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(profile) }()
	tabs := browser.NewManager(profile)
	tabs.SetParentWindow(openLiveWindow(t))
	time.Sleep(300 * time.Millisecond)
	defer tabs.CloseAll()

	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	srv := mcp.NewServer(&appMCPBackend{app: &App{browsers: tabs, headless: true}})
	endpoint, err := srv.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srv.Close(context.Background()) }()
	cred, err := srv.Registry().Issue(endpoint, mcp.CallerScope{ThreadID: "live", Driver: domain.DriverClaude, Cwd: profile, Permission: domain.PermissionBypass})
	if err != nil {
		t.Fatal(err)
	}

	session := ""
	rpc := func(method string, params any) string {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		defer func() { _ = resp.Body.Close() }()
		if id := resp.Header.Get("Mcp-Session-Id"); id != "" {
			session = id
		}
		var out strings.Builder
		buf := make([]byte, 64*1024)
		for {
			n, readErr := resp.Body.Read(buf)
			out.Write(buf[:n])
			if readErr != nil {
				return out.String()
			}
		}
	}
	rpc("initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"}})

	for _, step := range []struct {
		tool  string
		args  map[string]any
		wants string
	}{
		{"browser_open", map[string]any{"url": site.URL + "/one", "screenshot": true}, "/one"},
		{"browser_navigate", map[string]any{"url": site.URL + "/two", "screenshot": true}, "/two"},
		{"browser_open", map[string]any{"url": site.URL + "/two#part", "screenshot": true}, "/two#part"},
		{"browser_open", map[string]any{"url": site.URL + "/two#part", "screenshot": true}, "/two#part"},
		{"browser_open", map[string]any{"url": site.URL + "/three", "screenshot": true}, `"title":"/three"`},
		{"browser_eval", map[string]any{"expression": "document.getElementById('x').textContent", "screenshot": true}, "ready"},
		{"browser_resize", map[string]any{"width": 700, "height": 500, "screenshot": true}, "700"},
		{"browser_wheel", map[string]any{"deltaY": 300, "screenshot": true}, ""},
		{"browser_wait", map[string]any{"conditions": []any{map[string]any{"kind": "selector", "selector": "#x"}}, "screenshot": true}, ""},
	} {
		started := time.Now()
		var reply struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
					Data string `json:"data"`
				} `json:"content"`
			} `json:"result"`
		}
		raw := rpc("tools/call", map[string]any{"name": step.tool, "arguments": step.args})
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatalf("%s: %v in %.200s", step.tool, err, raw)
		}
		text, images := "", 0
		for _, part := range reply.Result.Content {
			text += part.Text
			if part.Type == "image" && len(part.Data) > 1000 {
				images++
			}
		}
		t.Logf("%s: %d image, %s, %.160s", step.tool, images, time.Since(started).Round(time.Millisecond), text)
		if reply.Result.IsError || images != 1 || !strings.Contains(text, step.wants) {
			t.Errorf("%s: want %q and one image", step.tool, step.wants)
		}
	}
}
