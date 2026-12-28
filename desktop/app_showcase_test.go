package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"composer/internal/browser"
	"composer/internal/session"
)

func TestShowcaseServerRoundTrip(t *testing.T) {
	tempRecDir := t.TempDir()
	frameBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46}
	if err := os.WriteFile(filepath.Join(tempRecDir, "f_000000.jpg"), frameBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	app := &App{manager: session.NewManager(nil)}
	srv := newArtifactMediaServer(app)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close(context.Background())
	app.artifactSrv = srv

	bundle := &browser.RecordingBundle{
		RecordingID:   "rec-test",
		TabID:         "tab-1",
		ThreadID:      "thread-1",
		TempDir:       tempRecDir,
		Options:       browser.NormalizeRecordingOptions(browser.RecordingOptions{Title: "Demo"}),
		RawDurationMs: 2500,
		Frames: []browser.RecordedFrame{
			{Index: 0, File: "f_000000.jpg", TimeMs: 0, URL: "https://example.com", Width: 1280, Height: 800},
		},
		Actions: []browser.RecordedAction{
			{Kind: "click", TimeMs: 500, X: 200, Y: 150, Width: 1280, Height: 800, Label: "Click"},
		},
	}

	destPath := filepath.Join(t.TempDir(), "out", "showcase.mp4")
	job, urls := srv.RegisterShowcaseJob(bundle, destPath)
	defer srv.UnregisterShowcaseJob(job.id)

	// CORS preflight succeeds for local origin
	preReq, _ := http.NewRequest(http.MethodOptions, urls.ManifestURL, nil)
	preReq.Header.Set("Origin", "http://wails.localhost")
	preRes, err := http.DefaultClient.Do(preReq)
	if err != nil {
		t.Fatal(err)
	}
	preRes.Body.Close()
	if preRes.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", preRes.StatusCode)
	}
	if preRes.Header.Get("Access-Control-Allow-Origin") != "http://wails.localhost" {
		t.Fatalf("missing CORS origin header: %q", preRes.Header.Get("Access-Control-Allow-Origin"))
	}

	// Missing token rejected
	badTokenURL := strings.Replace(urls.ManifestURL, srv.token, "wrong", 1)
	badRes, err := http.Get(badTokenURL)
	if err != nil {
		t.Fatal(err)
	}
	badRes.Body.Close()
	if badRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad token, got %d", badRes.StatusCode)
	}

	// Manifest fetch marks job acked and exposes frameBaseUrl
	mRes, err := http.Get(urls.ManifestURL)
	if err != nil {
		t.Fatal(err)
	}
	var manifest showcaseManifestPayload
	if err := json.NewDecoder(mRes.Body).Decode(&manifest); err != nil {
		mRes.Body.Close()
		t.Fatal(err)
	}
	mRes.Body.Close()
	select {
	case <-job.ackCh:
	case <-time.After(time.Second):
		t.Fatalf("expected manifest fetch to mark job acked")
	}

	// Path traversal rejected on frame route
	travRes, err := http.Get(manifest.FrameBaseURL + "&file=../secret.jpg")
	if err != nil {
		t.Fatal(err)
	}
	travRes.Body.Close()
	if travRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for path traversal, got %d", travRes.StatusCode)
	}

	// Valid frame served
	fRes, err := http.Get(manifest.FrameBaseURL + "&file=f_000000.jpg")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(fRes.Body)
	fRes.Body.Close()
	if fRes.StatusCode != http.StatusOK || !bytes.Equal(buf.Bytes(), frameBytes) {
		t.Fatalf("unexpected frame response status=%d len=%d", fRes.StatusCode, buf.Len())
	}

	// Upload valid MP4 header payload
	fakeMP4 := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00}
	upReq, _ := http.NewRequest(http.MethodPost, urls.ResultURL, bytes.NewReader(fakeMP4))
	upReq.Header.Set("Content-Type", "video/mp4")
	upReq.Header.Set("X-Showcase-Duration-Ms", "3200")
	upReq.Header.Set("X-Showcase-Frames", "192")
	upReq.Header.Set("X-Showcase-Width", "1920")
	upReq.Header.Set("X-Showcase-Height", "1008")
	upRes, err := http.DefaultClient.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	upRes.Body.Close()
	if upRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on upload, got %d", upRes.StatusCode)
	}

	res := <-job.doneCh
	if res.Err != nil {
		t.Fatalf("unexpected job error: %v", res.Err)
	}
	if res.DurationMs != 3200 || res.OutputFrames != 192 || res.Width != 1920 || res.Height != 1008 {
		t.Fatalf("unexpected render result metadata: %+v", res)
	}
	saved, err := os.ReadFile(destPath)
	if err != nil || !bytes.Equal(saved, fakeMP4) {
		t.Fatalf("saved MP4 mismatch: err=%v len=%d", err, len(saved))
	}
}

func TestResolveRecordingOutputPath(t *testing.T) {
	defPath, err := resolveRecordingOutputPath("", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filepath.ToSlash(defPath), "/recordings/showcase-") || !strings.HasSuffix(defPath, ".mp4") {
		t.Fatalf("unexpected default recording path: %q", defPath)
	}

	customDir := filepath.Join(t.TempDir(), "my-videos")
	customPath, err := resolveRecordingOutputPath("", "", customDir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(customPath) != customDir || !strings.HasPrefix(filepath.Base(customPath), "showcase-") || !strings.HasSuffix(customPath, ".mp4") {
		t.Fatalf("expected custom recordingsDir %q, got %q", customDir, customPath)
	}

	explicitDir := t.TempDir()
	relPath, err := resolveRecordingOutputPath("demos/launch", explicitDir, customDir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(relPath, filepath.Join("demos", "launch.mp4")) {
		t.Fatalf("expected .mp4 suffix appended to relative path, got %q", relPath)
	}

	if _, err := resolveRecordingOutputPath("relative.mp4", "", customDir); err == nil {
		t.Fatalf("expected error for relative outputPath without cwd")
	}
}
