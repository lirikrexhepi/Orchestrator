package browser

import (
	"context"
	"testing"
	"time"
)

type fakeCDPCaller struct {
	calls     []string
	sends     []string
	evalValue any
	shotData  string
	onCall    func(method string, params any, out any) error
	onSend    func(method string, params any) error
}

func (f *fakeCDPCaller) Call(_ context.Context, _ string, method string, params any, out any) error {
	f.calls = append(f.calls, method)
	if f.onCall != nil {
		return f.onCall(method, params, out)
	}
	switch method {
	case "Runtime.evaluate":
		if ptr, ok := out.(*struct {
			Result struct {
				Type        string `json:"type"`
				Subtype     string `json:"subtype"`
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"result"`
			ExceptionDetails *struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}); ok {
			ptr.Result.Type = "string"
			ptr.Result.Value = f.evalValue
		}
	case "Page.captureScreenshot":
		if ptr, ok := out.(*struct {
			Data string `json:"data"`
		}); ok {
			ptr.Data = f.shotData
		}
	}
	return nil
}

func (f *fakeCDPCaller) Send(_ string, method string, params any) error {
	f.sends = append(f.sends, method)
	if f.onSend != nil {
		return f.onSend(method, params)
	}
	return nil
}

type fakeNativeTab struct {
	caller       *fakeCDPCaller
	bounds       []NativeBounds
	keepAlives   []time.Duration
	navigatedURL string
	closed       bool
}

func (f *fakeNativeTab) Caller() cdpCaller         { return f.caller }
func (f *fakeNativeTab) Navigate(_ context.Context, u string) error {
	f.navigatedURL = u
	return nil
}
func (f *fakeNativeTab) Back(context.Context) error    { return nil }
func (f *fakeNativeTab) Forward(context.Context) error { return nil }
func (f *fakeNativeTab) Reload(context.Context) error  { return nil }
func (f *fakeNativeTab) Stop(context.Context) error    { return nil }
func (f *fakeNativeTab) SetBounds(b NativeBounds) error {
	f.bounds = append(f.bounds, b)
	return nil
}
func (f *fakeNativeTab) KeepAlive(d time.Duration) {
	f.keepAlives = append(f.keepAlives, d)
}
func (f *fakeNativeTab) OpenDevTools(context.Context) error { return nil }
func (f *fakeNativeTab) EnsureResumed()                     {}
func (f *fakeNativeTab) Close() error {
	f.closed = true
	return nil
}

func TestDetachedSessionSurvivesAndNeverShrinksToOneByOne(t *testing.T) {
	mgr := NewManager("")
	caller := &fakeCDPCaller{
		evalValue: "alive",
		shotData:  "AAAA",
	}
	native := &fakeNativeTab{caller: caller}
	tb := &tab{
		id:          "tab-detach-1",
		threadID:    "thread-A",
		sessionID:   "tab-detach-1",
		url:         "http://localhost:5186/",
		width:       1280,
		height:      800,
		dpr:         1.0,
		native:      native,
		subscribers: make(map[chan tabEvent]struct{}),
	}
	mgr.mu.Lock()
	mgr.tabs[tb.id] = tb
	mgr.mu.Unlock()

	_, _, _, cancel, err := mgr.Subscribe(tb.id)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}
	cancel()

	if err := mgr.SetViewport(tb.id, NativeBounds{X: 0, Y: 0, Width: 1, Height: 1, Visible: false}); err != nil {
		t.Fatalf("SetViewport 1x1 hidden failed: %v", err)
	}
	if err := mgr.SetBounds(tb.id, 0, 0, 0, 0, false); err != nil {
		t.Fatalf("SetBounds 0x0 hidden failed: %v", err)
	}

	info, ok := mgr.GetTabInfo(tb.id)
	if !ok {
		t.Fatal("expected tab to survive view detach")
	}
	if info.Width != 1280 || info.Height != 800 {
		t.Fatalf("expected viewport to remain 1280x800 when detached, got %dx%d", info.Width, info.Height)
	}
	if native.closed {
		t.Fatal("expected native tab controller to remain open when detached")
	}
	if len(native.bounds) == 0 {
		t.Fatal("expected native SetBounds call when hiding")
	}
	for i, b := range native.bounds {
		if b.Visible {
			t.Fatalf("bounds[%d] unexpectedly visible", i)
		}
		if b.Width != 1280 || b.Height != 800 {
			t.Fatalf("bounds[%d] collapsed to %dx%d instead of preserving 1280x800", i, b.Width, b.Height)
		}
	}

	val, err := mgr.Evaluate(context.Background(), tb.id, "1+1")
	if err != nil || val != "alive" {
		t.Fatalf("Evaluate on detached tab failed: val=%v err=%v", val, err)
	}
	shot, err := mgr.CaptureScreenshot(context.Background(), tb.id)
	if err != nil || shot != "AAAA" {
		t.Fatalf("CaptureScreenshot on detached tab failed: shot=%q err=%v", shot, err)
	}
	if err := mgr.Navigate(context.Background(), tb.id, "http://localhost:5186/next"); err != nil {
		t.Fatalf("Navigate on detached tab failed: %v", err)
	}
	if native.navigatedURL != "http://localhost:5186/next" {
		t.Fatalf("expected navigate URL recorded, got %q", native.navigatedURL)
	}

	mgr.CloseThread("thread-A")
	if _, ok := mgr.GetTabInfo(tb.id); ok {
		t.Fatal("expected tab to close when CloseThread is called")
	}
	if !native.closed {
		t.Fatal("expected native tab controller to close when CloseThread is called")
	}
}
