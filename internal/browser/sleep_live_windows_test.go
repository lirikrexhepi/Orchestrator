//go:build windows

package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestLiveTabSleepsAndWakes(t *testing.T) {
	if os.Getenv("ORCH_LIVE_WEBVIEW2") == "" {
		t.Skip("set ORCH_LIVE_WEBVIEW2=1 to run against a real WebView2 runtime")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<title>Sleepy</title><h1 id=x>ready</h1>`)
	}))
	defer site.Close()
	profile, err := os.MkdirTemp("", "orch-live-sleep-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(profile) }()
	mgr := NewManager(profile)
	mgr.SetParentWindow(startLiveParentWindow(t))
	time.Sleep(300 * time.Millisecond)
	defer mgr.CloseAll()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	info, err := mgr.Open(ctx, "live", site.URL+"/page", 900, 700)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if _, err := mgr.Evaluate(ctx, info.ID, "localStorage.setItem('k','kept')"); err != nil {
		t.Fatal(err)
	}
	shown := NativeBounds{X: 10, Y: 10, Width: 900, Height: 700, ClipX: 10, ClipY: 10, ClipW: 900, ClipH: 700, Visible: true}
	if err := mgr.SetViewport(info.ID, shown); err != nil {
		t.Fatal(err)
	}
	if mgr.SleepUnused(0, nil) != 0 {
		t.Fatal("a visible tab was put to sleep")
	}
	hidden := shown
	hidden.Visible = false
	if err := mgr.SetViewport(info.ID, hidden); err != nil {
		t.Fatal(err)
	}
	if mgr.SleepUnused(0, func(string) bool { return true }) != 0 {
		t.Fatal("a tab of a working agent was put to sleep")
	}
	slept := 0
	for deadline := time.Now().Add(25 * time.Second); slept == 0 && time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		slept = mgr.SleepUnused(0, nil)
	}
	if slept != 1 {
		t.Fatal("hidden tab never went to sleep")
	}
	if tabs := mgr.ListTabs("live"); len(tabs) != 1 || tabs[0].URL != site.URL+"/page" || tabs[0].Title != "Sleepy" {
		t.Fatalf("sleeping tab lost its details: %+v", tabs)
	}
	start := time.Now()
	got, err := mgr.Evaluate(ctx, info.ID, "document.getElementById('x').textContent + localStorage.getItem('k')")
	if err != nil || got != "readykept" {
		t.Fatalf("after waking: %v, %v", got, err)
	}
	t.Logf("woke and answered in %s", time.Since(start).Round(time.Millisecond))
}
