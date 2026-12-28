package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizeRecordingOptions(t *testing.T) {
	def := NormalizeRecordingOptions(RecordingOptions{})
	if def.Background != "night-dune" {
		t.Fatalf("expected default background night-dune, got %q", def.Background)
	}
	if def.Frame != "macos" {
		t.Fatalf("expected default frame macos, got %q", def.Frame)
	}
	if def.Zoom == nil || !*def.Zoom {
		t.Fatalf("expected default zoom true")
	}
	if def.ZoomScale != 1.25 {
		t.Fatalf("expected default zoomScale 1.25, got %v", def.ZoomScale)
	}
	if def.Quality != "balanced" {
		t.Fatalf("expected default quality balanced, got %q", def.Quality)
	}
	if def.Cursor == nil || !*def.Cursor {
		t.Fatalf("expected default cursor true")
	}
	if def.TrimDeadTime == nil || !*def.TrimDeadTime {
		t.Fatalf("expected default trimDeadTime true")
	}
	if def.FPS != 60 || def.Width != 1920 || def.Height != 1008 {
		t.Fatalf("unexpected default dimensions/fps: %+v", def)
	}

	custom := NormalizeRecordingOptions(RecordingOptions{
		Background: "invalid-bg",
		Frame:      "weird",
		Zoom:       boolPtr(false),
		ZoomScale:  5.0,
		Cursor:     boolPtr(false),
		FPS:        24,
		Width:      1281,
		Height:     723,
		Quality:    "COMPACT",
		Title:      "  Demo  ",
	})
	if custom.Background != "night-dune" || custom.Frame != "macos" {
		t.Fatalf("expected invalid presets to fall back, got bg=%q frame=%q", custom.Background, custom.Frame)
	}
	if custom.Quality != "compact" {
		t.Fatalf("expected quality compact, got %q", custom.Quality)
	}
	if invalidQ := NormalizeRecordingOptions(RecordingOptions{Quality: "ultra"}); invalidQ.Quality != "balanced" {
		t.Fatalf("expected invalid quality to fall back to balanced, got %q", invalidQ.Quality)
	}
	if highQ := NormalizeRecordingOptions(RecordingOptions{Quality: "high"}); highQ.Quality != "high" {
		t.Fatalf("expected quality high, got %q", highQ.Quality)
	}
	if *custom.Zoom || *custom.Cursor {
		t.Fatalf("expected zoom/cursor false preserved")
	}
	if custom.ZoomScale != 2.6 {
		t.Fatalf("expected zoomScale clamped to 2.6, got %v", custom.ZoomScale)
	}
	if custom.FPS != 30 {
		t.Fatalf("expected fps normalized to 30, got %d", custom.FPS)
	}
	if custom.Width != 1280 || custom.Height != 722 {
		t.Fatalf("expected even clamped dimensions 1280x722, got %dx%d", custom.Width, custom.Height)
	}
	if custom.Title != "Demo" {
		t.Fatalf("expected trimmed title Demo, got %q", custom.Title)
	}
}

func TestStartStopRecording_CapturesScreencastAndActions(t *testing.T) {
	mgr, caller := newRecordingManager(t, "tab-rec")
	tb := mgr.tabs["tab-rec"]
	tb.url = "https://example.com/app"
	tb.title = "Example App"

	info, err := mgr.StartRecording(context.Background(), "tab-rec", RecordingOptions{
		Background: "silk",
		Frame:      "macos",
		Title:      "Launch Flow",
	})
	if err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	if info.RecordingID == "" || info.TabID != "tab-rec" || info.Options.Background != "silk" {
		t.Fatalf("unexpected RecordingInfo: %+v", info)
	}
	if !mgr.IsRecording("tab-rec") {
		t.Fatalf("expected IsRecording true")
	}

	fakeJPEG1 := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x01, 0x02, 0x03})
	fakeJPEG2 := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x04, 0x05, 0x06})
	p1, _ := json.Marshal(map[string]any{"data": fakeJPEG1, "sessionId": 1})
	p2, _ := json.Marshal(map[string]any{"data": fakeJPEG2, "sessionId": 2})

	mgr.handleTabCDPEvent(tb, "Page.screencastFrame", p1)
	mgr.broadcastAgentAction(tb, AgentAction{Kind: "click", X: 400, Y: 300, Button: "left", Label: `Click "Sign in"`})
	mgr.broadcastAgentAction(tb, AgentAction{Kind: "active"})
	mgr.broadcastAgentAction(tb, AgentAction{Kind: "screenshot", Label: "skip"})
	mgr.broadcastAgentAction(tb, AgentAction{Kind: "type", X: 400, Y: 300, Label: `Type "hello"`})
	mgr.broadcastAgentAction(tb, AgentAction{Kind: "navigate", Label: "https://example.com/home"})
	time.Sleep(15 * time.Millisecond)
	mgr.handleTabCDPEvent(tb, "Page.screencastFrame", p2)

	bundle, err := mgr.StopRecording(context.Background(), "tab-rec")
	if err != nil {
		t.Fatalf("StopRecording: %v", err)
	}
	defer bundle.Cleanup()

	if mgr.IsRecording("tab-rec") {
		t.Fatalf("expected IsRecording false after stop")
	}
	if len(bundle.Frames) < 2 {
		t.Fatalf("expected at least 2 frames captured, got %d", len(bundle.Frames))
	}
	for _, f := range bundle.Frames {
		if _, err := os.Stat(filepath.Join(bundle.TempDir, f.File)); err != nil {
			t.Fatalf("missing frame file %s: %v", f.File, err)
		}
	}
	if len(bundle.Actions) != 3 {
		t.Fatalf("expected 3 recorded actions (click, type, navigate), got %d: %+v", len(bundle.Actions), bundle.Actions)
	}
	if bundle.Actions[0].Kind != "click" || bundle.Actions[1].Kind != "type" || bundle.Actions[2].Kind != "navigate" {
		t.Fatalf("unexpected action order: %+v", bundle.Actions)
	}
	if bundle.Actions[2].URL != "https://example.com/home" {
		t.Fatalf("expected navigate URL updated, got %q", bundle.Actions[2].URL)
	}

	if _, ok := caller.find("Page.startScreencast"); !ok {
		t.Fatalf("expected Page.startScreencast called")
	}
	if _, ok := caller.find("Page.stopScreencast"); !ok {
		t.Fatalf("expected Page.stopScreencast called")
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	acked := false
	for time.Now().Before(deadline) {
		if _, ok := caller.find("Page.screencastFrameAck"); ok {
			acked = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !acked {
		t.Fatalf("expected async Page.screencastFrameAck to be sent")
	}

	tempDir := bundle.TempDir
	bundle.Cleanup()
	if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir %s deleted on Cleanup", tempDir)
	}
}

func TestStartRecording_RejectsDuplicateAndCleansUpOnClose(t *testing.T) {
	mgr, _ := newRecordingManager(t, "tab-dup")
	tb := mgr.tabs["tab-dup"]

	if _, err := mgr.StartRecording(context.Background(), "tab-dup", RecordingOptions{}); err != nil {
		t.Fatalf("first StartRecording: %v", err)
	}
	if _, err := mgr.StartRecording(context.Background(), "tab-dup", RecordingOptions{}); err == nil {
		t.Fatalf("expected duplicate StartRecording error")
	}
	tb.mu.RLock()
	tempDir := tb.recorder.tempDir
	tb.mu.RUnlock()

	tb.setNative(nil)
	if err := mgr.Close("tab-dup"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir %s deleted when tab closed", tempDir)
	}
}

func TestRecording_SurvivesPauseAndZeroSubscribers(t *testing.T) {
	mgr := NewManager(t.TempDir())
	caller := &recordingCaller{}
	mgr.cdp = &CDPClient{}
	tb := &tab{
		id:          "tab-cdp",
		sessionID:   "sess-1",
		width:       1280,
		height:      800,
		dpr:         1.0,
		native:      &recordingNativeTab{caller: caller},
		subscribers: make(map[chan tabEvent]struct{}),
	}
	mgr.tabs["tab-cdp"] = tb

	if _, err := mgr.StartRecording(context.Background(), "tab-cdp", RecordingOptions{}); err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	fakeJPEG := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x10, 0x20})
	payload, _ := json.Marshal(map[string]any{"data": fakeJPEG, "sessionId": 1})
	mgr.handleTabCDPEvent(tb, "Page.screencastFrame", payload)

	_, _, _, unsub, err := mgr.Subscribe("tab-cdp")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	unsub()

	if err := mgr.SetPaused(context.Background(), "tab-cdp", true); err != nil {
		t.Fatalf("SetPaused: %v", err)
	}

	tb.mu.RLock()
	stillActive := tb.recorder != nil
	tb.mu.RUnlock()
	if !stillActive {
		t.Fatalf("expected recorder active")
	}
	if _, ok := caller.find("Page.stopScreencast"); ok {
		t.Fatalf("stopScreencast should not be called while recording")
	}

	// Verify canSleep refuses while recording
	tb.lastUsed.Store(time.Now().Add(-1 * time.Hour).UnixMilli())
	tb.url = "https://example.com"
	if tb.canSleep(time.Minute) {
		t.Fatalf("expected canSleep false while recording")
	}

	bundle, err := mgr.StopRecording(context.Background(), "tab-cdp")
	if err != nil {
		t.Fatalf("StopRecording: %v", err)
	}
	defer bundle.Cleanup()
	if _, ok := caller.find("Page.stopScreencast"); !ok {
		t.Fatalf("expected stopScreencast called on StopRecording")
	}
}

func TestResolveScreencastTimeMsAndScrollDuration(t *testing.T) {
	rec := &tabRecorder{
		id:        "rec-ts",
		startedAt: time.Now().Add(-500 * time.Millisecond),
		nudgeCh:   make(chan struct{}, 1),
	}
	t0 := rec.resolveScreencastTimeMs(100.000)
	if t0 < 400 || t0 > 700 {
		t.Fatalf("unexpected anchored start time: %d", t0)
	}
	t1 := rec.resolveScreencastTimeMs(100.033)
	if diff := t1 - t0; diff != 33 {
		t.Fatalf("expected +33ms from compositor metadata, got %d (t0=%d t1=%d)", diff, t0, t1)
	}
	tOut := rec.resolveScreencastTimeMs(110.0)
	if tOut < 400 || tOut > 900 {
		t.Fatalf("expected drifted metadata clamped to wall time, got %d", tOut)
	}

	rec.recordAction(AgentAction{Kind: "scroll", DurationMs: 1400, Label: "Scroll to #remote"}, "https://example.com", 1280, 800)
	if len(rec.actions) != 1 || rec.actions[0].Kind != "scroll" || rec.actions[0].DurationMs != 1400 {
		t.Fatalf("unexpected recorded scroll action: %+v", rec.actions)
	}
}
