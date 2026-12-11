package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"sync"
	"testing"
	"time"
)

type recordedCall struct {
	method string
	params map[string]any
}

type recordingCaller struct {
	mu        sync.Mutex
	calls     []recordedCall
	evalValue string
}

func (c *recordingCaller) record(method string, params any) {
	var m map[string]any
	if params != nil {
		b, _ := json.Marshal(params)
		_ = json.Unmarshal(b, &m)
	}
	c.mu.Lock()
	c.calls = append(c.calls, recordedCall{method: method, params: m})
	c.mu.Unlock()
}

func (c *recordingCaller) Call(_ context.Context, _ string, method string, params any, out any) error {
	c.record(method, params)
	if out == nil {
		return nil
	}
	switch method {
	case "Runtime.evaluate":
		val := c.evalValue
		if val == "" {
			val = `true`
		}
		return json.Unmarshal([]byte(`{"result":{"type":"object","value":`+val+`}}`), out)
	case "Page.addScriptToEvaluateOnNewDocument":
		return json.Unmarshal([]byte(`{"identifier":"7"}`), out)
	case "Page.captureScreenshot":
		return json.Unmarshal([]byte(`{"data":"abc"}`), out)
	}
	return nil
}

func (c *recordingCaller) Send(_, method string, params any) error {
	c.record(method, params)
	return nil
}

func (c *recordingCaller) mouse() []recordedCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []recordedCall
	for _, call := range c.calls {
		if call.method == "Input.dispatchMouseEvent" {
			out = append(out, call)
		}
	}
	return out
}

func (c *recordingCaller) find(method string) (recordedCall, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, call := range c.calls {
		if call.method == method {
			return call, true
		}
	}
	return recordedCall{}, false
}

type recordingNativeTab struct {
	nativeTabBackend
	caller *recordingCaller
}

func (n *recordingNativeTab) Caller() cdpCaller       { return n.caller }
func (n *recordingNativeTab) EnsureResumed()          {}
func (n *recordingNativeTab) KeepAlive(time.Duration) {}

func newRecordingManager(t *testing.T, id string) (*Manager, *recordingCaller) {
	t.Helper()
	mgr := NewManager(t.TempDir())
	caller := &recordingCaller{}
	mgr.tabs[id] = &tab{
		id:          id,
		sessionID:   id,
		width:       1200,
		height:      800,
		dpr:         1.0,
		native:      &recordingNativeTab{caller: caller},
		subscribers: make(map[chan tabEvent]struct{}),
	}
	t.Cleanup(func() { pointerStates.Delete(id) })
	return mgr, caller
}

func fp(v float64) *float64 { return &v }

func TestMoveHoverDispatchesSingleMove(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-hover")
	res, err := mgr.Move(context.Background(), "tab-hover", MoveOptions{X: fp(120), Y: fp(80)})
	if err != nil {
		t.Fatal(err)
	}
	if res.X != 120 || res.Y != 80 || res.Held != "" {
		t.Fatalf("unexpected result %+v", res)
	}
	moves := caller.mouse()
	if len(moves) == 0 {
		t.Fatal("expected mouseMoved events")
	}
	for _, mv := range moves {
		if mv.params["type"] != "mouseMoved" {
			t.Fatalf("hover must not press or release, got %v", mv.params["type"])
		}
	}
	last := moves[len(moves)-1].params
	if last["x"] != 120.0 || last["y"] != 80.0 || last["buttons"] != 0.0 {
		t.Fatalf("unexpected final move %+v", last)
	}
}

func TestMovePathHoldsButtonAcrossCalls(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-path")
	ctx := context.Background()

	res, err := mgr.Move(ctx, "tab-path", MoveOptions{X: fp(0), Y: fp(0), ToX: fp(100), ToY: fp(50), Steps: 4, DurationMs: 1, Down: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Held != "left" {
		t.Fatalf("expected left button held, got %q", res.Held)
	}
	ev := caller.mouse()
	if len(ev) != 6 {
		t.Fatalf("expected start move + press + 4 path moves, got %d", len(ev))
	}
	if ev[1].params["type"] != "mousePressed" {
		t.Fatalf("expected press second, got %v", ev[1].params["type"])
	}
	mid := ev[3].params
	if mid["x"] != 50.0 || mid["y"] != 25.0 || mid["buttons"] != 1.0 {
		t.Fatalf("unexpected interpolated move %+v", mid)
	}

	res, err = mgr.Move(ctx, "tab-path", MoveOptions{ToX: fp(200), ToY: fp(50), Steps: 2, DurationMs: 1, Up: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Held != "" {
		t.Fatalf("expected release, still holding %q", res.Held)
	}
	ev = caller.mouse()[6:]
	if len(ev) != 3 {
		t.Fatalf("expected 2 moves + release from last position, got %d", len(ev))
	}
	if ev[0].params["x"] != 150.0 || ev[0].params["buttons"] != 1.0 {
		t.Fatalf("continuation should start from held position, got %+v", ev[0].params)
	}
	if ev[2].params["type"] != "mouseReleased" || ev[2].params["button"] != "left" {
		t.Fatalf("expected left release, got %+v", ev[2].params)
	}
}

func TestMoveRequiresTarget(t *testing.T) {
	mgr, _ := newRecordingManager(t, "tab-empty")
	if _, err := mgr.Move(context.Background(), "tab-empty", MoveOptions{}); err == nil {
		t.Fatal("expected error without coordinates")
	}
}

func TestClipScaleDefaultsAndCaps(t *testing.T) {
	if got := clipScale(ScreenshotClip{Width: 250, Height: 100}, 0, 1); got != 4 {
		t.Fatalf("small region default scale = %v, want 4", got)
	}
	if got := clipScale(ScreenshotClip{Width: 2000, Height: 1000}, 0, 1); got != 1 {
		t.Fatalf("large region default scale = %v, want 1", got)
	}
	if got := clipScale(ScreenshotClip{Width: 1000, Height: 500}, 4, 1.5); got != 1.6 {
		t.Fatalf("capped scale = %v, want 1.6", got)
	}
}

func TestCaptureAgentScreenshotClipAddsScrollOffset(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-shot")
	caller.evalValue = `[10, 300, 1]`
	res, err := mgr.CaptureAgentScreenshot(context.Background(), "tab-shot", ScreenshotOptions{
		Clip:   &ScreenshotClip{X: 100, Y: 50, Width: 200, Height: 100},
		Format: "png",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.MimeType != "image/png" || res.Scale != 4 || res.Clip == nil || res.Clip.Y != 50 {
		t.Fatalf("unexpected result %+v", res)
	}
	call, ok := caller.find("Page.captureScreenshot")
	if !ok {
		t.Fatal("captureScreenshot not called")
	}
	if call.params["format"] != "png" || call.params["quality"] != nil {
		t.Fatalf("unexpected format params %+v", call.params)
	}
	clip, _ := call.params["clip"].(map[string]any)
	if clip["x"] != 110.0 || clip["y"] != 350.0 || clip["scale"] != 4.0 {
		t.Fatalf("unexpected clip %+v", clip)
	}
}

func TestCaptureScreenshotJPEGUnchanged(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-jpeg")
	data, w, h, err := mgr.CaptureScreenshotJPEG(context.Background(), "tab-jpeg", 0)
	if err != nil || data != "abc" || w != 1200 || h != 800 {
		t.Fatalf("got (%q, %d, %d, %v)", data, w, h, err)
	}
	call, _ := caller.find("Page.captureScreenshot")
	if call.params["format"] != "jpeg" || call.params["quality"] != 82.0 || call.params["clip"] != nil {
		t.Fatalf("default screenshot params changed: %+v", call.params)
	}
}

func TestInitScriptAddRunAndRemove(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-init")
	ident, err := mgr.AddInitScript(context.Background(), "tab-init", "window.__h = 1", true)
	if err != nil || ident != "7" {
		t.Fatalf("AddInitScript = (%q, %v)", ident, err)
	}
	if _, ok := caller.find("Runtime.evaluate"); !ok {
		t.Fatal("runNow should evaluate on the current page")
	}
	if err := mgr.RemoveInitScript(context.Background(), "tab-init", ident); err != nil {
		t.Fatal(err)
	}
	call, ok := caller.find("Page.removeScriptToEvaluateOnNewDocument")
	if !ok || call.params["identifier"] != "7" {
		t.Fatalf("remove not dispatched correctly: %+v", call)
	}
}

func TestWaitForTimesOutOnFalsy(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-wait")
	caller.evalValue = `false`
	start := time.Now()
	if _, err := mgr.WaitFor(context.Background(), "tab-wait", "window.ready", 250*time.Millisecond); err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("WaitFor overran its timeout")
	}
	caller.evalValue = `1`
	if _, err := mgr.WaitFor(context.Background(), "tab-wait", "window.ready", time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestBatchSupportsMoveAndWaitFor(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-batch")
	res := mgr.Batch(context.Background(), "tab-batch", []BatchStep{
		{Action: "move", X: fp(10), Y: fp(10)},
		{Action: "waitFor", Expression: "true", Ms: 500},
		{Action: "drag", FromX: 0, FromY: 0, ToX: fp(20), ToY: fp(20), Steps: 2, DurationMs: 1},
	})
	if res.Error != "" || res.CompletedSteps != 3 {
		t.Fatalf("unexpected batch result %+v", res)
	}
	if len(caller.mouse()) == 0 {
		t.Fatal("expected mouse events from move and drag")
	}
}

func TestOverlayGridRegionPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			img.Set(x, y, color.White)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	src := base64.StdEncoding.EncodeToString(buf.Bytes())
	out, err := OverlayGridRegion(src, "image/png", 130, 40, 100, 50)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(out)
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("output is not PNG: %v", err)
	}
	r, g, b, _ := decoded.At(80, 150).RGBA()
	if r == 0xffff && g == 0xffff && b == 0xffff {
		t.Fatal("expected a grid line at x=150 (pixel 80)")
	}
	if gridStep(100) != 10 || gridStep(1200) != 100 {
		t.Fatalf("unexpected grid steps %d %d", gridStep(100), gridStep(1200))
	}
}
