//go:build windows

package browser

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	swMinimize         = 6
	swRestore          = 9
)

func startLiveParentWindow(t *testing.T) uintptr {
	t.Helper()
	ready := make(chan uintptr, 1)
	go func() {
		runtime.LockOSThread()
		name, _ := windows.UTF16PtrFromString("OrchestratorLiveTestParent")
		hInst, _, _ := procWvGetModuleHandleW.Call(0)
		wndProc := syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
			r, _, _ := procWvDefWindowProcW.Call(hwnd, msg, wParam, lParam)
			return r
		})
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   wndProc,
			hInstance:     hInst,
			lpszClassName: name,
		}
		_, _, _ = procWvRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		hwnd, _, _ := procWvCreateWindowExW.Call(0, uintptr(unsafe.Pointer(name)), 0, wsOverlappedWindow|wsVisible|wsClipChildren, 40, 40, 1100, 800, 0, 0, hInst, 0)
		ready <- hwnd
		var m wvMsg
		for {
			ret, _, _ := procWvGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				return
			}
			procWvTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procWvDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	hwnd := <-ready
	if hwnd == 0 {
		t.Fatal("failed to create parent window")
	}
	return hwnd
}

var procWvGetWindowRgnBox = wvUser32.NewProc("GetWindowRgnBox")

func liveHostHWND(mgr *Manager) uintptr {
	h, ok := mgr.native.(*webview2Host)
	if !ok {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hostHWND
}

const liveRAFPage = `data:text/html,<html><body style="background:%23224"><canvas id=c width=200 height=200></canvas><script>window.__raf=0;window.__timer=0;(function f(){window.__raf++;requestAnimationFrame(f)})();setInterval(function(){window.__timer++},10);</script></body></html>`

func measureRates(t *testing.T, mgr *Manager, id string) (float64, float64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	read := func() (float64, float64) {
		v, err := mgr.Evaluate(ctx, id, "[window.__raf, window.__timer]")
		if err != nil {
			t.Fatalf("evaluate: %v", err)
		}
		arr, _ := v.([]any)
		if len(arr) != 2 {
			t.Fatalf("unexpected eval result %#v", v)
		}
		a, _ := arr[0].(float64)
		b, _ := arr[1].(float64)
		return a, b
	}
	r0, t0 := read()
	start := time.Now()
	time.Sleep(1500 * time.Millisecond)
	r1, t1 := read()
	secs := time.Since(start).Seconds()
	return (r1 - r0) / secs, (t1 - t0) / secs
}

func TestLiveWebView2Visibility(t *testing.T) {
	if os.Getenv("ORCH_LIVE_WEBVIEW2") == "" {
		t.Skip("set ORCH_LIVE_WEBVIEW2=1 to run against a real WebView2 runtime")
	}
	parent := startLiveParentWindow(t)
	profile, err := os.MkdirTemp("", "orch-live-webview2-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(profile) }()
	mgr := NewManager(profile)
	mgr.SetParentWindow(parent)
	time.Sleep(300 * time.Millisecond)
	if mgr.Mode() != "native" {
		t.Fatalf("expected native mode, got %q", mgr.Mode())
	}
	defer mgr.CloseAll()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	info, openErr := mgr.Open(ctx, "live", liveRAFPage, 800, 600)
	err = openErr
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	id := info.ID
	time.Sleep(1500 * time.Millisecond)

	report := func(label string) (float64, float64) {
		raf, timer := measureRates(t, mgr, id)
		t.Logf("%-34s raf=%5.1f/s timer=%5.1f/s", label, raf, timer)
		return raf, timer
	}

	if err := mgr.SetViewport(id, NativeBounds{X: 20, Y: 20, Width: 800, Height: 600, ClipX: 20, ClipY: 20, ClipW: 800, ClipH: 600, Visible: true}); err != nil {
		t.Fatal(err)
	}
	visibleRAF, _ := report("visible")

	if err := mgr.SetViewport(id, NativeBounds{X: 20, Y: 20, Width: 800, Height: 600, ClipX: 20, ClipY: 20, ClipW: 400, ClipH: 300, Visible: true}); err != nil {
		t.Fatal(err)
	}
	report("visible, clipped to a quarter")

	holes := []NativeRect{{X: 100, Y: 100, W: 200, H: 150, R: 12}, {X: 400, Y: 300, W: 120, H: 40}}
	if err := mgr.SetViewport(id, NativeBounds{X: 20, Y: 20, Width: 800, Height: 600, ClipX: 20, ClipY: 20, ClipW: 800, ClipH: 600, Holes: holes, Visible: true}); err != nil {
		t.Fatal(err)
	}
	var box wvRect
	rgnType, _, _ := procWvGetWindowRgnBox.Call(liveHostHWND(mgr), uintptr(unsafe.Pointer(&box)))
	t.Logf("host region type=%d box=%+v", rgnType, box)
	if rgnType != 3 {
		t.Errorf("expected a complex window region with a hole, got type %d", rgnType)
	}
	holedRAF, _ := report("visible with a cut-out")
	if holedRAF < 20 {
		t.Errorf("tab with a cut-out rendered only %.1f frames/s", holedRAF)
	}
	if err := mgr.SetViewport(id, NativeBounds{X: 20, Y: 20, Width: 800, Height: 600, ClipX: 20, ClipY: 20, ClipW: 800, ClipH: 600, Visible: true}); err != nil {
		t.Fatal(err)
	}
	rgnType, _, _ = procWvGetWindowRgnBox.Call(liveHostHWND(mgr), uintptr(unsafe.Pointer(&box)))
	if rgnType != 0 {
		t.Errorf("expected the region to be cleared, got type %d", rgnType)
	}

	if err := mgr.SetViewport(id, NativeBounds{X: 20, Y: 20, Width: 800, Height: 600, Visible: false}); err != nil {
		t.Fatal(err)
	}
	graceCtx, graceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	graceShot, graceErr := mgr.CaptureScreenshot(graceCtx, id)
	graceCancel()
	t.Logf("screenshot right after hiding: err=%v bytes=%d", graceErr, len(graceShot))
	if graceErr != nil || len(graceShot) < 100 {
		t.Errorf("screenshot right after hiding failed: %v", graceErr)
	}
	time.Sleep(hiddenGraceKeepAlive + 500*time.Millisecond)
	hiddenRAF, _ := report("hidden, no agent")

	mgr.MarkAgentActivity(id)
	aliveRAF, _ := report("hidden, agent keep-alive")

	shotCtx, shotCancel := context.WithTimeout(context.Background(), 10*time.Second)
	data, err := mgr.CaptureScreenshot(shotCtx, id)
	shotCancel()
	t.Logf("screenshot while hidden+keep-alive: err=%v bytes=%d", err, len(data))

	if err := mgr.SetViewport(id, NativeBounds{X: 20, Y: 20, Width: 800, Height: 600, ClipX: 20, ClipY: 20, ClipW: 800, ClipH: 600, Visible: true}); err != nil {
		t.Fatal(err)
	}
	_, _, _ = procWvShowWindow.Call(parent, swMinimize)
	time.Sleep(500 * time.Millisecond)
	minRAF, _ := report("visible tab, parent minimized")
	_, _, _ = procWvShowWindow.Call(parent, swRestore)

	fmt.Fprintf(os.Stderr, "summary visible=%.1f hidden=%.1f keepalive=%.1f minimized=%.1f\n", visibleRAF, hiddenRAF, aliveRAF, minRAF)
	if visibleRAF < 20 {
		t.Errorf("visible tab rendered only %.1f frames/s", visibleRAF)
	}
	if aliveRAF < 20 {
		t.Errorf("agent keep-alive tab rendered only %.1f frames/s while hidden", aliveRAF)
	}
	if err != nil || len(data) < 100 {
		t.Errorf("screenshot of hidden keep-alive tab failed: %v", err)
	}
}

func TestLiveWebView2AppHelper(t *testing.T) {
	target := os.Getenv("ORCH_LIVE_APP_URL")
	if target == "" {
		t.Skip("set ORCH_LIVE_APP_URL to a running three.js app")
	}
	parent := startLiveParentWindow(t)
	profile, err := os.MkdirTemp("", "orch-live-app-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(profile) }()
	mgr := NewManager(profile)
	mgr.SetParentWindow(parent)
	time.Sleep(300 * time.Millisecond)
	defer mgr.CloseAll()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	info, err := mgr.Open(ctx, "live-app", target, 1280, 800)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := mgr.SetViewport(info.ID, NativeBounds{X: 0, Y: 0, Width: 1280, Height: 800, ClipX: 0, ClipY: 0, ClipW: 1280, ClipH: 800, Visible: true}); err != nil {
		t.Fatal(err)
	}
	script := os.Getenv("ORCH_LIVE_APP_SETUP")
	deadline := time.Now().Add(90 * time.Second)
	var last any
	for time.Now().Before(deadline) {
		if script != "" {
			_, _ = mgr.Evaluate(ctx, info.ID, script)
		}
		v, err := mgr.Evaluate(ctx, info.ID, `(() => { const h = window.__orchestrator3d; if (!h) return 'no helper'; const i = h.info(); return JSON.stringify(i); })()`)
		last = v
		if err == nil {
			if s, ok := v.(string); ok && strings.Contains(s, `"camera"`) && !strings.Contains(s, `"camera":null`) {
				break
			}
		}
		time.Sleep(2 * time.Second)
	}
	t.Logf("info: %v", last)
	pick, err := mgr.Evaluate(ctx, info.ID, `JSON.stringify(window.__orchestrator3d && window.__orchestrator3d.pick(innerWidth/2, innerHeight/2, {limit: 3}))`)
	t.Logf("pick centre: %v err=%v", pick, err)
	found, err := mgr.Evaluate(ctx, info.ID, `JSON.stringify((window.__orchestrator3d && window.__orchestrator3d.find('Mesh') || []).slice(0, 3))`)
	t.Logf("find Mesh: %v err=%v", found, err)
	if probe := os.Getenv("ORCH_LIVE_APP_PROBE"); probe != "" {
		res, err := mgr.Evaluate(ctx, info.ID, probe)
		t.Logf("probe: %v err=%v", res, err)
	}
}
