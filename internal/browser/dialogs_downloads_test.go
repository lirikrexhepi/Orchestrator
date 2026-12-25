package browser

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordingCDPCaller struct {
	mu          sync.Mutex
	calls       []recordedCDP
	sends       []recordedCDP
	failMethods map[string]error
	sentCh      chan recordedCDP
}

type recordedCDP struct {
	method string
	params map[string]any
}

func newRecordingCDPCaller() *recordingCDPCaller {
	return &recordingCDPCaller{
		failMethods: make(map[string]error),
		sentCh:      make(chan recordedCDP, 32),
	}
}

func (r *recordingCDPCaller) Call(_ context.Context, _ string, method string, params any, _ any) error {
	r.mu.Lock()
	err := r.failMethods[method]
	m := toParamMap(params)
	r.calls = append(r.calls, recordedCDP{method: method, params: m})
	r.mu.Unlock()
	select {
	case r.sentCh <- recordedCDP{method: method, params: m}:
	default:
	}
	return err
}

func (r *recordingCDPCaller) Send(_ string, method string, params any) error {
	r.mu.Lock()
	err := r.failMethods[method]
	m := toParamMap(params)
	r.sends = append(r.sends, recordedCDP{method: method, params: m})
	r.mu.Unlock()
	select {
	case r.sentCh <- recordedCDP{method: method, params: m}:
	default:
	}
	return err
}

func toParamMap(params any) map[string]any {
	if params == nil {
		return nil
	}
	b, err := json.Marshal(params)
	if err != nil {
		return nil
	}
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func (r *recordingCDPCaller) waitForMethod(t *testing.T, method string) recordedCDP {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case rec := <-r.sentCh:
			if rec.method == method {
				return rec
			}
		case <-deadline:
			t.Fatalf("timed out waiting for CDP method %s", method)
		}
	}
}

type ddNativeTab struct {
	caller *recordingCDPCaller
}

func (n *ddNativeTab) Caller() cdpCaller                      { return n.caller }
func (n *ddNativeTab) Navigate(context.Context, string) error { return nil }
func (n *ddNativeTab) Back(context.Context) error             { return nil }
func (n *ddNativeTab) Forward(context.Context) error          { return nil }
func (n *ddNativeTab) Reload(context.Context) error           { return nil }
func (n *ddNativeTab) Stop(context.Context) error             { return nil }
func (n *ddNativeTab) SetBounds(NativeBounds) error           { return nil }
func (n *ddNativeTab) KeepAlive(time.Duration)                {}
func (n *ddNativeTab) OpenDevTools(context.Context) error     { return nil }
func (n *ddNativeTab) EnsureResumed()                         {}
func (n *ddNativeTab) Close() error                           { return nil }

func newDialogDownloadTestTab(t *testing.T) (*Manager, *tab, *recordingCDPCaller) {
	t.Helper()
	mgr := NewManager("")
	mgr.SetDownloadRoot(t.TempDir())
	caller := newRecordingCDPCaller()
	tb := &tab{
		id:          "tab-dd",
		threadID:    "thread/../escape",
		sessionID:   "tab-dd",
		url:         "http://localhost:5173/",
		width:       1280,
		height:      800,
		dpr:         1.0,
		native:      &ddNativeTab{caller: caller},
		subscribers: make(map[chan tabEvent]struct{}),
	}
	mgr.mu.Lock()
	mgr.tabs[tb.id] = tb
	mgr.mu.Unlock()
	return mgr, tb, caller
}

func TestDialogAutoHandlingDefaultsAndDrain(t *testing.T) {
	mgr, tb, caller := newDialogDownloadTestTab(t)

	mgr.handleTabCDPEvent(tb, "Page.javascriptDialogOpening", json.RawMessage(`{"type":"alert","message":"Saved","url":"https://example.com/app?token=secret"}`))
	rec := caller.waitForMethod(t, "Page.handleJavaScriptDialog")
	if rec.params["accept"] != true {
		t.Fatalf("expected alert to be accepted, got %+v", rec.params)
	}

	mgr.handleTabCDPEvent(tb, "Page.javascriptDialogOpening", json.RawMessage(`{"type":"confirm","message":"Delete?","url":"https://example.com/app"}`))
	rec = caller.waitForMethod(t, "Page.handleJavaScriptDialog")
	if rec.params["accept"] != false {
		t.Fatalf("expected confirm to be dismissed by default, got %+v", rec.params)
	}

	mgr.handleTabCDPEvent(tb, "Page.javascriptDialogOpening", json.RawMessage(`{"type":"beforeunload","message":"Leave?","url":"https://example.com/app"}`))
	rec = caller.waitForMethod(t, "Page.handleJavaScriptDialog")
	if rec.params["accept"] != true {
		t.Fatalf("expected beforeunload to be accepted, got %+v", rec.params)
	}

	drained := mgr.DrainNewDialogs(tb.id)
	if len(drained) != 3 {
		t.Fatalf("expected 3 drained dialogs, got %d: %+v", len(drained), drained)
	}
	if strings.Contains(drained[0].URL, "secret") {
		t.Fatalf("expected dialog URL redacted, got %q", drained[0].URL)
	}
	if drained[0].Action != "accept" || drained[1].Action != "dismiss" || drained[2].Action != "accept" {
		t.Fatalf("unexpected dialog actions: %+v", drained)
	}
	if second := mgr.DrainNewDialogs(tb.id); len(second) != 0 {
		t.Fatalf("expected empty second drain, got %+v", second)
	}
}

func TestDialogPolicyAndManualResponse(t *testing.T) {
	mgr, tb, caller := newDialogDownloadTestTab(t)

	status, err := mgr.ConfigureDialog(context.Background(), tb.id, DialogOptions{Mode: "accept", Text: "custom-val"})
	if err != nil {
		t.Fatalf("ConfigureDialog accept failed: %v", err)
	}
	if status.Mode != "accept" || status.PromptText != "custom-val" {
		t.Fatalf("unexpected policy status: %+v", status)
	}

	mgr.handleTabCDPEvent(tb, "Page.javascriptDialogOpening", json.RawMessage(`{"type":"prompt","message":"Name","defaultPrompt":"anon","url":"http://localhost:5173"}`))
	rec := caller.waitForMethod(t, "Page.handleJavaScriptDialog")
	if rec.params["accept"] != true || rec.params["promptText"] != "custom-val" {
		t.Fatalf("expected prompt accepted with custom-val, got %+v", rec.params)
	}

	if _, err := mgr.ConfigureDialog(context.Background(), tb.id, DialogOptions{Mode: "manual"}); err != nil {
		t.Fatalf("ConfigureDialog manual failed: %v", err)
	}
	mgr.handleTabCDPEvent(tb, "Page.javascriptDialogOpening", json.RawMessage(`{"type":"prompt","message":"Code?","defaultPrompt":"0000","url":"http://localhost:5173"}`))

	select {
	case unexpected := <-caller.sentCh:
		t.Fatalf("manual mode unexpectedly dispatched %+v", unexpected)
	case <-time.After(80 * time.Millisecond):
	}

	respStatus, err := mgr.ConfigureDialog(context.Background(), tb.id, DialogOptions{Action: "accept", Text: "4242"})
	if err != nil {
		t.Fatalf("manual accept failed: %v", err)
	}
	if !respStatus.Handled || respStatus.Pending != nil {
		t.Fatalf("expected pending dialog handled and cleared, got %+v", respStatus)
	}
	rec = caller.waitForMethod(t, "Page.handleJavaScriptDialog")
	if rec.params["accept"] != true || rec.params["promptText"] != "4242" {
		t.Fatalf("expected manual prompt accept with 4242, got %+v", rec.params)
	}
}

func TestDownloadDirBehaviorAndCapture(t *testing.T) {
	mgr, tb, caller := newDialogDownloadTestTab(t)
	root := mgr.downloadRoot

	dir, err := mgr.DownloadDir(tb.threadID)
	if err != nil {
		t.Fatalf("DownloadDir failed: %v", err)
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("download dir %q escaped root %q", dir, root)
	}

	caller.failMethods["Browser.setDownloadBehavior"] = errors.New("unsupported")
	if err := mgr.configureDownloadBehavior(context.Background(), caller, tb.sessionID, tb.threadID); err != nil {
		t.Fatalf("configureDownloadBehavior fallback failed: %v", err)
	}
	fallback := caller.waitForMethod(t, "Page.setDownloadBehavior")
	if fallback.params["downloadPath"] != dir || fallback.params["behavior"] != "allow" {
		t.Fatalf("unexpected fallback params: %+v", fallback.params)
	}

	guidPath := filepath.Join(dir, "dl-123")
	if err := os.WriteFile(guidPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr.handleTabCDPEvent(tb, "Browser.downloadWillBegin", json.RawMessage(`{"guid":"dl-123","url":"https://example.com/file?sig=secret","suggestedFilename":"../report.csv"}`))
	mgr.handleTabCDPEvent(tb, "Browser.downloadProgress", json.RawMessage(`{"guid":"dl-123","totalBytes":5,"receivedBytes":2,"state":"inProgress"}`))

	res, err := mgr.Downloads(tb.id, false)
	if err != nil {
		t.Fatalf("Downloads failed: %v", err)
	}
	if len(res.Downloads) != 1 || res.Downloads[0].State != "inProgress" {
		t.Fatalf("expected 1 inProgress download, got %+v", res.Downloads)
	}
	if strings.Contains(res.Downloads[0].URL, "secret") {
		t.Fatalf("expected download URL redacted, got %q", res.Downloads[0].URL)
	}

	mgr.handleTabCDPEvent(tb, "Browser.downloadProgress", json.RawMessage(`{"guid":"dl-123","totalBytes":5,"receivedBytes":5,"state":"completed"}`))

	drained := mgr.DrainNewDownloads(tb.id)
	if len(drained) != 1 {
		t.Fatalf("expected 1 drained completed download, got %+v", drained)
	}
	if drained[0].State != "completed" {
		t.Fatalf("expected completed state, got %+v", drained[0])
	}
	wantPath := filepath.Join(dir, "report.csv")
	if drained[0].SavedPath != wantPath {
		t.Fatalf("expected savedPath %q, got %q", wantPath, drained[0].SavedPath)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected renamed file at %q: %v", wantPath, err)
	}
	if second := mgr.DrainNewDownloads(tb.id); len(second) != 0 {
		t.Fatalf("expected empty second download drain, got %+v", second)
	}
}
