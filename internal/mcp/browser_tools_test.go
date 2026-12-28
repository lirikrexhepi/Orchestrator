package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"composer/internal/browser"
)

type fakeBrowserBackend struct {
	mockBackend
	shotOpts     BrowserScreenshotOptions
	moveOpts     browser.MoveOptions
	evalOpts     BrowserEvalOptions
	batchTimeout int
	batchSteps   int
	initSource   string
	initRunNow   bool
	removed      string
	marksClear   bool
	logsOpts     browser.LogsOptions
	waitOpts     browser.WaitOptions
	uploadOpts   browser.UploadOptions
	uploadCwd    string
	runCode      string
	runTimeout   int
	typeAppend   bool
	typeLocator  *browser.LocatorOptions
	clickOpts    browser.ClickOptions
}

func (f *fakeBrowserBackend) BrowserOpen(context.Context, string, string, int, int) (browser.SessionInfo, error) {
	return browser.SessionInfo{}, nil
}
func (f *fakeBrowserBackend) BrowserListTabs(context.Context, string) ([]browser.SessionInfo, error) {
	return nil, nil
}
func (f *fakeBrowserBackend) BrowserNavigate(context.Context, string, string, string) (browser.SessionInfo, error) {
	return browser.SessionInfo{}, nil
}
func (f *fakeBrowserBackend) BrowserScreenshot(_ context.Context, _, _ string, opts BrowserScreenshotOptions) (BrowserScreenshotResult, error) {
	f.shotOpts = opts
	mime := "image/jpeg"
	if opts.Format == "png" {
		mime = "image/png"
	}
	return BrowserScreenshotResult{TabID: "t1", Base64Data: "AAAA", MimeType: mime, Clip: opts.Clip}, nil
}
func (f *fakeBrowserBackend) BrowserSnapshot(context.Context, string, string) (browser.SnapshotResult, error) {
	return browser.SnapshotResult{}, nil
}
func (f *fakeBrowserBackend) BrowserClick(_ context.Context, _, _ string, opts browser.ClickOptions) (BrowserPointResult, error) {
	f.clickOpts = opts
	return BrowserPointResult{}, nil
}
func (f *fakeBrowserBackend) BrowserDrag(context.Context, string, string, browser.DragOptions) ([]browser.ConsoleEntry, error) {
	return nil, nil
}
func (f *fakeBrowserBackend) BrowserWheel(context.Context, string, string, float64, float64, float64, float64, []string) error {
	return nil
}
func (f *fakeBrowserBackend) BrowserType(context.Context, string, string, string, string, string) ([]browser.ConsoleEntry, error) {
	return nil, nil
}
func (f *fakeBrowserBackend) BrowserPress(context.Context, string, string, string, []string) ([]browser.ConsoleEntry, error) {
	return nil, nil
}
func (f *fakeBrowserBackend) BrowserEval(_ context.Context, _, _, _ string, opts BrowserEvalOptions) (any, error) {
	f.evalOpts = opts
	return true, nil
}
func (f *fakeBrowserBackend) BrowserConsole(context.Context, string, string, bool) ([]browser.ConsoleEntry, error) {
	return nil, nil
}
func (f *fakeBrowserBackend) BrowserResize(context.Context, string, string, int, int) (browser.SessionInfo, error) {
	return browser.SessionInfo{}, nil
}
func (f *fakeBrowserBackend) BrowserBatch(_ context.Context, _, _ string, steps []browser.BatchStep, timeoutMs int) (browser.BatchResult, []browser.ConsoleEntry, error) {
	f.batchSteps = len(steps)
	f.batchTimeout = timeoutMs
	return browser.BatchResult{TabID: "t1", CompletedSteps: len(steps), TotalSteps: len(steps)}, nil, nil
}
func (f *fakeBrowserBackend) BrowserMove(_ context.Context, _, _ string, opts browser.MoveOptions) (BrowserMoveResult, error) {
	f.moveOpts = opts
	return BrowserMoveResult{TabID: "t1", X: 1, Y: 2}, nil
}
func (f *fakeBrowserBackend) BrowserAddInitScript(_ context.Context, _, _, source string, runNow bool) (string, error) {
	f.initSource = source
	f.initRunNow = runNow
	return "9", nil
}
func (f *fakeBrowserBackend) BrowserRemoveInitScript(_ context.Context, _, _, identifier string) error {
	f.removed = identifier
	return nil
}

func (f *fakeBrowserBackend) BrowserMarks(_ context.Context, _, _ string, clear bool) ([]browser.MarkTarget, error) {
	f.marksClear = clear
	return []browser.MarkTarget{{UserMark: browser.UserMark{Kind: "pin", X: 10, Y: 20, Index: 1}, TargetX: 10, TargetY: 20}}, nil
}

func (f *fakeBrowserBackend) BrowserLogs(_ context.Context, _, _ string, opts browser.LogsOptions) (browser.LogsResult, error) {
	f.logsOpts = opts
	return browser.LogsResult{TabID: "t1"}, nil
}

func (f *fakeBrowserBackend) BrowserWait(_ context.Context, _, _ string, opts browser.WaitOptions) (browser.WaitResult, error) {
	f.waitOpts = opts
	return browser.WaitResult{TabID: "t1", Matched: true}, nil
}

func (f *fakeBrowserBackend) BrowserUpload(_ context.Context, _, cwd, _ string, opts browser.UploadOptions) (browser.UploadResult, error) {
	f.uploadCwd = cwd
	f.uploadOpts = opts
	return browser.UploadResult{TabID: "t1", Files: opts.Paths, Count: len(opts.Paths)}, nil
}

func (f *fakeBrowserBackend) BrowserRun(_ context.Context, _, cwd, _, code string, timeoutMs int) (browser.RunResult, error) {
	f.uploadCwd = cwd
	f.runCode = code
	f.runTimeout = timeoutMs
	return browser.RunResult{TabID: "t1", Value: "ok"}, nil
}

func (f *fakeBrowserBackend) BrowserTypeWithLocator(_ context.Context, _, _, _, _, _ string, locator *browser.LocatorOptions, appendMode bool) ([]browser.ConsoleEntry, error) {
	f.typeLocator = locator
	f.typeAppend = appendMode
	return nil, nil
}

func runBrowserTool(t *testing.T, fb *fakeBrowserBackend, name, args string) CallToolResult {
	t.Helper()
	if err := ValidateToolArguments(name, json.RawMessage(args)); err != nil {
		t.Fatalf("ValidateToolArguments(%s): %v", name, err)
	}
	return executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th"}, name, json.RawMessage(args))
}

func TestBrowserScreenshotZoomRegion(t *testing.T) {
	fb := &fakeBrowserBackend{}
	res := runBrowserTool(t, fb, "browser_screenshot", `{"x":10,"y":20,"width":200,"height":100,"scale":3,"format":"png","grid":true}`)
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	if fb.shotOpts.Clip == nil || fb.shotOpts.Clip.X != 10 || fb.shotOpts.Clip.Height != 100 || fb.shotOpts.Scale != 3 || !fb.shotOpts.Grid {
		t.Fatalf("unexpected options %+v", fb.shotOpts)
	}
	if res.Content[0].MimeType != "image/png" {
		t.Fatalf("mime = %q", res.Content[0].MimeType)
	}

	res = runBrowserTool(t, fb, "browser_screenshot", `{"x":10}`)
	if !res.IsError {
		t.Fatal("expected error when region lacks width/height")
	}

	res = runBrowserTool(t, fb, "browser_screenshot", `{}`)
	if res.IsError || fb.shotOpts.Clip != nil || res.Content[0].MimeType != "image/jpeg" {
		t.Fatalf("default screenshot changed: %+v %+v", fb.shotOpts, res)
	}
}

func TestBrowserMoveTool(t *testing.T) {
	fb := &fakeBrowserBackend{}
	res := runBrowserTool(t, fb, "browser_move", `{"x":5,"y":6,"toX":50,"toY":60,"steps":8,"down":true,"button":"right"}`)
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	o := fb.moveOpts
	if o.X == nil || *o.X != 5 || o.ToY == nil || *o.ToY != 60 || o.Steps != 8 || !o.Down || o.Up || o.Button != "right" {
		t.Fatalf("unexpected move options %+v", o)
	}
}

func TestBrowserBatchLimitAndTimeout(t *testing.T) {
	fb := &fakeBrowserBackend{}
	steps := make([]string, maxBatchSteps)
	for i := range steps {
		steps[i] = `{"action":"wait","ms":1}`
	}
	res := runBrowserTool(t, fb, "browser_batch", `{"timeoutMs":90000,"steps":[`+strings.Join(steps, ",")+`]}`)
	if res.IsError || fb.batchSteps != maxBatchSteps || fb.batchTimeout != 90000 {
		t.Fatalf("batch of %d rejected or timeout lost: %+v", maxBatchSteps, res)
	}
	over := append(steps, `{"action":"wait","ms":1}`)
	res = runBrowserTool(t, fb, "browser_batch", `{"steps":[`+strings.Join(over, ",")+`]}`)
	if !res.IsError {
		t.Fatal("expected error above step limit")
	}
}

func TestBrowserEvalUntil(t *testing.T) {
	fb := &fakeBrowserBackend{}
	res := runBrowserTool(t, fb, "browser_eval", `{"expression":"window.ready","until":true,"timeoutMs":8000}`)
	if res.IsError || !fb.evalOpts.Until || fb.evalOpts.TimeoutMs != 8000 {
		t.Fatalf("unexpected eval options %+v %+v", fb.evalOpts, res)
	}
}

func TestBrowserInitScriptTool(t *testing.T) {
	fb := &fakeBrowserBackend{}
	res := runBrowserTool(t, fb, "browser_init_script", `{"source":"window.h=1"}`)
	if res.IsError || fb.initSource != "window.h=1" || !fb.initRunNow {
		t.Fatalf("unexpected add: %+v", res)
	}
	if !strings.Contains(res.Content[0].Text, `"identifier":"9"`) {
		t.Fatalf("identifier missing: %s", res.Content[0].Text)
	}
	runBrowserTool(t, fb, "browser_init_script", `{"source":"x","runNow":false}`)
	if fb.initRunNow {
		t.Fatal("runNow:false ignored")
	}
	res = runBrowserTool(t, fb, "browser_init_script", `{"remove":"9"}`)
	if res.IsError || fb.removed != "9" {
		t.Fatalf("unexpected remove: %+v", res)
	}
	res = runBrowserTool(t, fb, "browser_init_script", `{}`)
	if !res.IsError {
		t.Fatal("expected error without source or remove")
	}
}

func TestBrowserToolsHaveAcceptedKeys(t *testing.T) {
	for _, tool := range browserTools {
		keys, ok := browserToolAcceptedKeys[tool.Name]
		if !ok {
			t.Fatalf("%s has no accepted keys entry", tool.Name)
		}
		set := map[string]bool{}
		for _, k := range keys {
			set[k] = true
		}
		for prop := range tool.InputSchema.Properties {
			if !set[prop] {
				t.Errorf("%s: schema property %q not in accepted keys", tool.Name, prop)
			}
		}
	}
}

func TestBrowserScreenshotMarksAndFrames(t *testing.T) {
	fb := &fakeBrowserBackend{}
	res := runBrowserTool(t, fb, "browser_screenshot", `{"marks":[{"x":12,"y":34,"label":"stair"}],"frames":4,"intervalMs":200}`)
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	if len(fb.shotOpts.Marks) != 1 || fb.shotOpts.Marks[0].X != 12 || fb.shotOpts.Marks[0].Label != "stair" {
		t.Fatalf("marks not forwarded: %+v", fb.shotOpts.Marks)
	}
	if fb.shotOpts.Frames != 4 || fb.shotOpts.IntervalMs != 200 {
		t.Fatalf("frames not forwarded: %+v", fb.shotOpts)
	}
	for _, bad := range []string{`{"frames":1}`, `{"frames":13}`, `{"intervalMs":5000}`} {
		if r := runBrowserTool(t, fb, "browser_screenshot", bad); !r.IsError {
			t.Fatalf("expected error for %s", bad)
		}
	}
}

func TestBrowserMarksTool(t *testing.T) {
	fb := &fakeBrowserBackend{}
	res := runBrowserTool(t, fb, "browser_marks", `{"clear":true}`)
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	if !fb.marksClear {
		t.Fatal("clear not forwarded")
	}
	if !strings.Contains(res.Content[0].Text, `"targetX":10`) || !strings.Contains(res.Content[0].Text, `"count":1`) {
		t.Fatalf("unexpected marks payload: %s", res.Content[0].Text)
	}
}

func TestBrowserAutomationParityTools(t *testing.T) {
	fb := &fakeBrowserBackend{}

	if res := runBrowserTool(t, fb, "browser_click", `{"locator":{"kind":"role","role":"button","name":"Save"}}`); res.IsError {
		t.Fatalf("browser_click locator failed: %+v", res)
	}
	if fb.clickOpts.Locator == nil || fb.clickOpts.Locator.Kind != "role" || fb.clickOpts.Locator.Name != "Save" {
		t.Fatalf("locator not forwarded: %+v", fb.clickOpts.Locator)
	}

	if res := runBrowserTool(t, fb, "browser_type", `{"locator":{"kind":"label","text":"Email"},"text":"a@b.com","append":false}`); res.IsError {
		t.Fatalf("browser_type locator failed: %+v", res)
	}
	if fb.typeLocator == nil || fb.typeLocator.Kind != "label" || fb.typeAppend {
		t.Fatalf("expected label locator with append=false, got %+v append=%v", fb.typeLocator, fb.typeAppend)
	}

	if res := runBrowserTool(t, fb, "browser_logs", `{"includeConsole":false,"includeNetwork":true,"limit":50,"clear":true}`); res.IsError {
		t.Fatalf("browser_logs failed: %+v", res)
	}
	if fb.logsOpts.IncludeConsole == nil || *fb.logsOpts.IncludeConsole || fb.logsOpts.Limit != 50 || !fb.logsOpts.Clear {
		t.Fatalf("unexpected logsOpts: %+v", fb.logsOpts)
	}

	if res := runBrowserTool(t, fb, "browser_wait", `{"mode":"all","conditions":[{"kind":"load","state":"networkidle"}]}`); res.IsError {
		t.Fatalf("browser_wait failed: %+v", res)
	}
	if fb.waitOpts.Mode != "all" || len(fb.waitOpts.Conditions) != 1 || fb.waitOpts.Conditions[0].Kind != "load" {
		t.Fatalf("unexpected waitOpts: %+v", fb.waitOpts)
	}

	if res := runBrowserTool(t, fb, "browser_upload", `{"selector":"input[type=file]","paths":["a.png"]}`); res.IsError {
		t.Fatalf("browser_upload failed: %+v", res)
	}
	if fb.uploadOpts.Selector != "input[type=file]" || len(fb.uploadOpts.Paths) != 1 {
		t.Fatalf("unexpected uploadOpts: %+v", fb.uploadOpts)
	}

	if res := runBrowserTool(t, fb, "browser_run", `{"code":"return page.url();","timeoutMs":5000}`); res.IsError {
		t.Fatalf("browser_run failed: %+v", res)
	}
	if fb.runCode != "return page.url();" || fb.runTimeout != 5000 {
		t.Fatalf("unexpected run args: code=%q timeout=%d", fb.runCode, fb.runTimeout)
	}
}

type fakeDialogDownloadBackend struct {
	fakeBrowserBackend
	dialogOpts      browser.DialogOptions
	downloadsClear  bool
	drainedDialogs  []browser.DialogEvent
	drainedDownload []browser.DownloadEntry
}

func (f *fakeDialogDownloadBackend) BrowserDialog(_ context.Context, _, _ string, opts browser.DialogOptions) (browser.DialogStatus, error) {
	f.dialogOpts = opts
	return browser.DialogStatus{TabID: "t1", Mode: opts.Mode, Handled: opts.Action != ""}, nil
}

func (f *fakeDialogDownloadBackend) BrowserDownloads(_ context.Context, _, _ string, clear bool) (browser.DownloadsResult, error) {
	f.downloadsClear = clear
	return browser.DownloadsResult{TabID: "t1", DownloadDir: "tmp/dl"}, nil
}

func (f *fakeDialogDownloadBackend) BrowserDrainEvents(_ context.Context, _, _ string) ([]browser.DialogEvent, []browser.DownloadEntry) {
	d := f.drainedDialogs
	dl := f.drainedDownload
	f.drainedDialogs = nil
	f.drainedDownload = nil
	return d, dl
}

func TestBrowserDialogAndDownloadsTools(t *testing.T) {
	fb := &fakeDialogDownloadBackend{
		drainedDialogs: []browser.DialogEvent{{Type: "alert", Message: "hi", Action: "accept"}},
		drainedDownload: []browser.DownloadEntry{{
			GUID:      "g1",
			State:     "completed",
			SavedPath: "tmp/dl/a.txt",
		}},
	}

	if err := ValidateToolArguments("browser_dialog", json.RawMessage(`{"mode":"manual","action":"accept","text":"ok"}`)); err != nil {
		t.Fatalf("ValidateToolArguments(browser_dialog): %v", err)
	}
	res := executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th"}, "browser_dialog", json.RawMessage(`{"mode":"manual","action":"accept","text":"ok"}`))
	if res.IsError || fb.dialogOpts.Mode != "manual" || fb.dialogOpts.Action != "accept" || fb.dialogOpts.Text != "ok" {
		t.Fatalf("browser_dialog unexpected result: %+v opts=%+v", res, fb.dialogOpts)
	}

	if err := ValidateToolArguments("browser_downloads", json.RawMessage(`{"clear":true}`)); err != nil {
		t.Fatalf("ValidateToolArguments(browser_downloads): %v", err)
	}
	res = executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th"}, "browser_downloads", json.RawMessage(`{"clear":true}`))
	if res.IsError || !fb.downloadsClear {
		t.Fatalf("browser_downloads unexpected result: %+v clear=%v", res, fb.downloadsClear)
	}

	res = executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th"}, "browser_click", json.RawMessage(`{"x":10,"y":20}`))
	if res.IsError {
		t.Fatalf("browser_click failed: %+v", res)
	}
	if !strings.Contains(res.Content[0].Text, `"dialogs"`) || !strings.Contains(res.Content[0].Text, `"downloads"`) {
		t.Fatalf("expected drained dialogs and downloads in click result, got %s", res.Content[0].Text)
	}
}

type fakeRecordingBackend struct {
	fakeBrowserBackend
	startOpts browser.RecordingOptions
	stopOpts  BrowserRecordStopOptions
}

func (f *fakeRecordingBackend) BrowserRecordStart(_ context.Context, _, tabID string, opts browser.RecordingOptions) (browser.RecordingInfo, error) {
	f.startOpts = opts
	return browser.RecordingInfo{
		RecordingID: "rec-1",
		TabID:       tabID,
		Options:     browser.NormalizeRecordingOptions(opts),
	}, nil
}

func (f *fakeRecordingBackend) BrowserRecordStop(_ context.Context, _, _, _ string, opts BrowserRecordStopOptions) (BrowserRecordStopResult, error) {
	f.stopOpts = opts
	return BrowserRecordStopResult{
		Path:        "C:\\recordings\\showcase.mp4",
		MediaID:     "m1",
		ShownInChat: true,
		Width:       1920,
		Height:      1008,
		FPS:         60,
		DurationMs:  3500,
	}, nil
}

func TestBrowserRecordingTools(t *testing.T) {
	fb := &fakeRecordingBackend{}

	startArgs := json.RawMessage(`{"background":"silk","frame":"macos","zoom":true,"zoomScale":1.8,"fps":60,"quality":"compact","title":"Launch"}`)
	if err := ValidateToolArguments("browser_record_start", startArgs); err != nil {
		t.Fatalf("ValidateToolArguments(browser_record_start): %v", err)
	}
	if err := ValidateToolArguments("browser_record_start", json.RawMessage(`{"bogus":1}`)); err == nil {
		t.Fatalf("expected unknown key rejected for browser_record_start")
	}
	res := executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th"}, "browser_record_start", startArgs)
	if res.IsError || fb.startOpts.Background != "silk" || fb.startOpts.Quality != "compact" || fb.startOpts.Title != "Launch" {
		t.Fatalf("browser_record_start unexpected result: %+v opts=%+v", res, fb.startOpts)
	}

	batchArgs := json.RawMessage(`{"steps":[{"op":"wait","ms":10},{"action":"scroll","selector":"#top","durationMs":300}]}`)
	if err := ValidateToolArguments("browser_batch", batchArgs); err != nil {
		t.Fatalf("ValidateToolArguments(browser_batch): %v", err)
	}
	batchRes := executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th"}, "browser_batch", batchArgs)
	if batchRes.IsError || fb.batchSteps != 2 {
		t.Fatalf("browser_batch unexpected result: %+v steps=%d", batchRes, fb.batchSteps)
	}

	stopArgs := json.RawMessage(`{"caption":"Checkout flow","showInChat":true}`)
	if err := ValidateToolArguments("browser_record_stop", stopArgs); err != nil {
		t.Fatalf("ValidateToolArguments(browser_record_stop): %v", err)
	}
	if err := ValidateToolArguments("browser_record_stop", json.RawMessage(`{"extra":true}`)); err == nil {
		t.Fatalf("expected unknown key rejected for browser_record_stop")
	}
	res = executeBrowserTool(context.Background(), fb, CallerScope{ThreadID: "th", Cwd: "C:\\repo"}, "browser_record_stop", stopArgs)
	if res.IsError || fb.stopOpts.Caption != "Checkout flow" || fb.stopOpts.ShowInChat == nil || !*fb.stopOpts.ShowInChat {
		t.Fatalf("browser_record_stop unexpected result: %+v opts=%+v", res, fb.stopOpts)
	}
	if !strings.Contains(res.Content[0].Text, `"shownInChat":true`) {
		t.Fatalf("expected shownInChat in result: %s", res.Content[0].Text)
	}
}
