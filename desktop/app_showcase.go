package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"composer/internal/browser"
	"composer/internal/mcp"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	showcaseAckTimeout    = 6 * time.Second
	showcaseRenderTimeout = 120 * time.Second
	recordingsDirPrefKey  = "recordings_dir"
)

var showcaseFrameFilePattern = regexp.MustCompile(`^f_\d{6}\.jpg$`)

type ShowcaseJobURLs struct {
	JobID       string `json:"jobId"`
	ManifestURL string `json:"manifestUrl"`
	ResultURL   string `json:"resultUrl"`
	ErrorURL    string `json:"errorUrl"`
}

type showcaseManifestPayload struct {
	JobID         string                   `json:"jobId"`
	RecordingID   string                   `json:"recordingId"`
	TabID         string                   `json:"tabId"`
	FrameBaseURL  string                   `json:"frameBaseUrl"`
	Options       browser.RecordingOptions `json:"options"`
	RawDurationMs int64                    `json:"rawDurationMs"`
	Frames        []browser.RecordedFrame  `json:"frames"`
	Actions       []browser.RecordedAction `json:"actions"`
}

type showcaseRenderResult struct {
	DurationMs   int64
	OutputFrames int
	Width        int
	Height       int
	Err          error
}

type showcaseRenderJob struct {
	id       string
	bundle   *browser.RecordingBundle
	destPath string
	doneCh   chan showcaseRenderResult
	ackCh    chan struct{}

	once    sync.Once
	ackOnce sync.Once
}

func (j *showcaseRenderJob) markAcked() {
	j.ackOnce.Do(func() {
		close(j.ackCh)
	})
}

func (j *showcaseRenderJob) finish(res showcaseRenderResult) {
	j.once.Do(func() {
		j.doneCh <- res
		close(j.doneCh)
	})
}

func newShowcaseJobID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("job-%d", time.Now().UnixNano())
	}
	return "job-" + hex.EncodeToString(b)
}

func isAllowedShowcaseOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "wails.localhost" || strings.HasSuffix(host, ".localhost")
}

func setShowcaseCORS(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" && isAllowedShowcaseOrigin(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Showcase-Duration-Ms, X-Showcase-Frames, X-Showcase-Width, X-Showcase-Height")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Type")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

func (s *artifactMediaServer) authShowcaseRequest(w http.ResponseWriter, r *http.Request) (*showcaseRenderJob, bool) {
	tok := r.URL.Query().Get("token")
	if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return nil, false
	}
	jobID := strings.TrimSpace(r.URL.Query().Get("jobId"))
	if jobID == "" {
		http.Error(w, "Missing jobId", http.StatusBadRequest)
		return nil, false
	}
	s.mu.RLock()
	job, ok := s.showcaseJobs[jobID]
	s.mu.RUnlock()
	if !ok || job == nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return nil, false
	}
	return job, true
}

func (s *artifactMediaServer) RegisterShowcaseJob(bundle *browser.RecordingBundle, destPath string) (*showcaseRenderJob, ShowcaseJobURLs) {
	jobID := newShowcaseJobID()
	job := &showcaseRenderJob{
		id:       jobID,
		bundle:   bundle,
		destPath: destPath,
		doneCh:   make(chan showcaseRenderResult, 1),
		ackCh:    make(chan struct{}),
	}
	s.mu.Lock()
	if s.showcaseJobs == nil {
		s.showcaseJobs = make(map[string]*showcaseRenderJob)
	}
	s.showcaseJobs[jobID] = job
	s.mu.Unlock()

	ep := s.Endpoint()
	q := fmt.Sprintf("jobId=%s&token=%s", url.QueryEscape(jobID), url.QueryEscape(ep.Token))
	return job, ShowcaseJobURLs{
		JobID:       jobID,
		ManifestURL: fmt.Sprintf("%s/showcase/manifest?%s", ep.BaseURL, q),
		ResultURL:   fmt.Sprintf("%s/showcase/result?%s", ep.BaseURL, q),
		ErrorURL:    fmt.Sprintf("%s/showcase/error?%s", ep.BaseURL, q),
	}
}

func (s *artifactMediaServer) UnregisterShowcaseJob(jobID string) {
	if s == nil || jobID == "" {
		return
	}
	s.mu.Lock()
	delete(s.showcaseJobs, jobID)
	s.mu.Unlock()
}

func (s *artifactMediaServer) handleShowcaseManifest(w http.ResponseWriter, r *http.Request) {
	if setShowcaseCORS(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	job, ok := s.authShowcaseRequest(w, r)
	if !ok {
		return
	}
	job.markAcked()

	ep := s.Endpoint()
	payload := showcaseManifestPayload{
		JobID:         job.id,
		RecordingID:   job.bundle.RecordingID,
		TabID:         job.bundle.TabID,
		FrameBaseURL:  fmt.Sprintf("%s/showcase/frame?jobId=%s&token=%s", ep.BaseURL, url.QueryEscape(job.id), url.QueryEscape(ep.Token)),
		Options:       job.bundle.Options,
		RawDurationMs: job.bundle.RawDurationMs,
		Frames:        job.bundle.Frames,
		Actions:       job.bundle.Actions,
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *artifactMediaServer) handleShowcaseFrame(w http.ResponseWriter, r *http.Request) {
	if setShowcaseCORS(w, r) {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	job, ok := s.authShowcaseRequest(w, r)
	if !ok {
		return
	}
	rawFile := r.URL.Query().Get("file")
	if rawFile == "" || strings.ContainsAny(rawFile, `/\`) || strings.Contains(rawFile, "..") || !showcaseFrameFilePattern.MatchString(rawFile) {
		http.Error(w, "Invalid frame file", http.StatusBadRequest)
		return
	}
	fullPath := filepath.Join(job.bundle.TempDir, filepath.Base(rawFile))
	f, err := os.Open(fullPath)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, rawFile, info.ModTime(), f)
}

func isValidMP4Header(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var buf [12]byte
	n, err := io.ReadFull(f, buf[:])
	if err != nil || n < 12 {
		return false
	}
	return bytes.Equal(buf[4:8], []byte("ftyp"))
}

func (s *artifactMediaServer) handleShowcaseResult(w http.ResponseWriter, r *http.Request) {
	if setShowcaseCORS(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	job, ok := s.authShowcaseRequest(w, r)
	if !ok {
		return
	}
	if err := os.MkdirAll(filepath.Dir(job.destPath), 0o755); err != nil {
		job.finish(showcaseRenderResult{Err: err})
		http.Error(w, "Failed to prepare output directory", http.StatusInternalServerError)
		return
	}

	tmpPath := job.destPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		job.finish(showcaseRenderResult{Err: err})
		http.Error(w, "Failed to create output file", http.StatusInternalServerError)
		return
	}

	limited := io.LimitReader(r.Body, mcp.MaxVideoBytes+1)
	written, copyErr := io.Copy(f, limited)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		err := copyErr
		if err == nil {
			err = closeErr
		}
		job.finish(showcaseRenderResult{Err: err})
		http.Error(w, "Failed to write output file", http.StatusInternalServerError)
		return
	}
	if written > mcp.MaxVideoBytes {
		_ = os.Remove(tmpPath)
		err := fmt.Errorf("rendered video exceeds maximum allowed size (%d bytes)", mcp.MaxVideoBytes)
		job.finish(showcaseRenderResult{Err: err})
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	if !isValidMP4Header(tmpPath) {
		_ = os.Remove(tmpPath)
		err := errors.New("rendered output is not a valid MP4 file")
		job.finish(showcaseRenderResult{Err: err})
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := os.Rename(tmpPath, job.destPath); err != nil {
		_ = os.Remove(tmpPath)
		job.finish(showcaseRenderResult{Err: err})
		http.Error(w, "Failed to finalize output file", http.StatusInternalServerError)
		return
	}

	durMs, _ := strconv.ParseInt(r.Header.Get("X-Showcase-Duration-Ms"), 10, 64)
	outFrames, _ := strconv.Atoi(r.Header.Get("X-Showcase-Frames"))
	outW, _ := strconv.Atoi(r.Header.Get("X-Showcase-Width"))
	outH, _ := strconv.Atoi(r.Header.Get("X-Showcase-Height"))
	job.finish(showcaseRenderResult{
		DurationMs:   durMs,
		OutputFrames: outFrames,
		Width:        outW,
		Height:       outH,
	})
	w.WriteHeader(http.StatusOK)
}

func (s *artifactMediaServer) handleShowcaseError(w http.ResponseWriter, r *http.Request) {
	if setShowcaseCORS(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	job, ok := s.authShowcaseRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body)
	msg := strings.TrimSpace(body.Error)
	if msg == "" {
		msg = "frontend showcase renderer reported an error"
	}
	job.finish(showcaseRenderResult{Err: errors.New(msg)})
	w.WriteHeader(http.StatusOK)
}

func defaultRecordingsDir() string {
	return filepath.Join(configRoot(), "recordings")
}

func (a *App) GetDefaultRecordingsFolder() string {
	return defaultRecordingsDir()
}

func (a *App) GetRecordingsFolder() string {
	if a != nil && a.prefService != nil {
		if val, err := a.GetUserPreference(recordingsDirPrefKey); err == nil {
			if trimmed := strings.TrimSpace(val); trimmed != "" {
				return filepath.Clean(trimmed)
			}
		}
	}
	return defaultRecordingsDir()
}

func (a *App) ChooseRecordingsFolder() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose recordings folder",
		DefaultDirectory: a.GetRecordingsFolder(),
	})
	if err != nil {
		return "", err
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", nil
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := a.SetUserPreference(recordingsDirPrefKey, dir); err != nil {
		return "", err
	}
	return dir, nil
}

func (a *App) ResetRecordingsFolder() (string, error) {
	if err := a.SetUserPreference(recordingsDirPrefKey, ""); err != nil {
		return "", err
	}
	return defaultRecordingsDir(), nil
}

func (a *App) OpenRecordingsFolder() error {
	dir := a.GetRecordingsFolder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return a.OpenPath(dir)
}

func resolveRecordingOutputPath(rawPath, cwd, recordingsDir string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		baseDir := strings.TrimSpace(recordingsDir)
		if baseDir == "" {
			baseDir = defaultRecordingsDir()
		}
		randBytes := make([]byte, 3)
		_, _ = rand.Read(randBytes)
		name := fmt.Sprintf("showcase-%s-%s.mp4", time.Now().Format("20060102-150405"), hex.EncodeToString(randBytes))
		return filepath.Join(baseDir, name), nil
	}
	if !filepath.IsAbs(trimmed) {
		base := strings.TrimSpace(cwd)
		if base == "" {
			return "", fmt.Errorf("relative outputPath %q requires a workspace cwd", rawPath)
		}
		trimmed = filepath.Join(base, trimmed)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if !strings.EqualFold(filepath.Ext(abs), ".mp4") {
		abs += ".mp4"
	}
	return abs, nil
}

func renderShowcaseWithFFmpeg(ctx context.Context, bundle *browser.RecordingBundle, destPath string) (showcaseRenderResult, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return showcaseRenderResult{}, errors.New("WebCodecs renderer unavailable and ffmpeg was not found on PATH")
	}
	if len(bundle.Frames) == 0 {
		return showcaseRenderResult{}, errors.New("no recorded frames available for ffmpeg fallback")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return showcaseRenderResult{}, err
	}

	var b strings.Builder
	var totalDur float64
	for i, f := range bundle.Frames {
		fp := filepath.ToSlash(filepath.Join(bundle.TempDir, f.File))
		var dur float64
		if i < len(bundle.Frames)-1 {
			dur = float64(bundle.Frames[i+1].TimeMs-f.TimeMs) / 1000.0
		} else {
			dur = float64(bundle.RawDurationMs-f.TimeMs) / 1000.0
			if dur <= 0.1 {
				dur = 0.6
			}
		}
		if dur < 0.016 {
			dur = 0.016
		} else if dur > 2.0 {
			dur = 2.0
		}
		totalDur += dur
		fmt.Fprintf(&b, "file '%s'\nduration %.4f\n", strings.ReplaceAll(fp, "'", "'\\''"), dur)
	}
	last := filepath.ToSlash(filepath.Join(bundle.TempDir, bundle.Frames[len(bundle.Frames)-1].File))
	fmt.Fprintf(&b, "file '%s'\n", strings.ReplaceAll(last, "'", "'\\''"))

	listPath := filepath.Join(bundle.TempDir, "frames.txt")
	if err := os.WriteFile(listPath, []byte(b.String()), 0o600); err != nil {
		return showcaseRenderResult{}, err
	}

	w := bundle.Options.Width
	h := bundle.Options.Height
	fps := bundle.Options.FPS
	if fps <= 0 {
		fps = 30
	}
	crf := "23"
	switch strings.ToLower(strings.TrimSpace(bundle.Options.Quality)) {
	case "compact":
		crf = "26"
	case "high":
		crf = "19"
	}
	vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=#0b0e16,fps=%d", w, h, w, h, fps)
	tmpOut := destPath + ".tmp"
	args := []string{
		"-y",
		"-f", "concat",
		"-safe", "0",
		"-i", listPath,
		"-vf", vf,
		"-c:v", "libx264",
		"-preset", "fast",
		"-crf", crf,
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		"-an",
		tmpOut,
	}
	cmd := updateExec(ctx, ffmpegPath, args...)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		_ = os.Remove(tmpOut)
		return showcaseRenderResult{}, fmt.Errorf("ffmpeg fallback failed: %w (%s)", runErr, strings.TrimSpace(string(out)))
	}
	if err := os.Rename(tmpOut, destPath); err != nil {
		_ = os.Remove(tmpOut)
		return showcaseRenderResult{}, err
	}
	durMs := int64(totalDur * 1000)
	return showcaseRenderResult{
		DurationMs:   durMs,
		OutputFrames: int(totalDur * float64(fps)),
		Width:        w,
		Height:       h,
	}, nil
}

func (a *App) renderShowcaseWithApp(ctx context.Context, bundle *browser.RecordingBundle, destPath string) (showcaseRenderResult, error) {
	if a == nil || a.artifactSrv == nil {
		return renderShowcaseWithFFmpeg(ctx, bundle, destPath)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return showcaseRenderResult{}, err
	}
	job, urls := a.artifactSrv.RegisterShowcaseJob(bundle, destPath)
	defer a.artifactSrv.UnregisterShowcaseJob(job.id)

	a.emit("browser:showcase_render", urls)

	ackTimer := time.NewTimer(showcaseAckTimeout)
	defer ackTimer.Stop()
	renderTimer := time.NewTimer(showcaseRenderTimeout)
	defer renderTimer.Stop()

	acked := false
	for {
		var ackCh <-chan struct{}
		var ackTimerCh <-chan time.Time
		if !acked {
			ackCh = job.ackCh
			ackTimerCh = ackTimer.C
		}
		select {
		case res := <-job.doneCh:
			if res.Err == nil {
				return res, nil
			}
			if fbRes, fbErr := renderShowcaseWithFFmpeg(ctx, bundle, destPath); fbErr == nil {
				return fbRes, nil
			}
			return showcaseRenderResult{}, res.Err
		case <-ackCh:
			acked = true
			if !ackTimer.Stop() {
				select {
				case <-ackTimer.C:
				default:
				}
			}
		case <-ackTimerCh:
			return renderShowcaseWithFFmpeg(ctx, bundle, destPath)
		case <-renderTimer.C:
			return renderShowcaseWithFFmpeg(ctx, bundle, destPath)
		case <-ctx.Done():
			return showcaseRenderResult{}, ctx.Err()
		}
	}
}

func (b *appMCPBackend) BrowserRecordStart(ctx context.Context, threadID, tabID string, opts browser.RecordingOptions) (browser.RecordingInfo, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.RecordingInfo{}, err
	}
	startCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info, err := mgr.StartRecording(startCtx, id, opts)
	if err != nil {
		return browser.RecordingInfo{}, err
	}
	if tabInfo, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, tabInfo)
	}
	return info, nil
}

func (b *appMCPBackend) BrowserRecordStop(ctx context.Context, threadID, workspaceRoot, tabID string, opts mcp.BrowserRecordStopOptions) (mcp.BrowserRecordStopResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return mcp.BrowserRecordStopResult{}, err
	}
	stopCtx, cancel := context.WithTimeout(ctx, showcaseRenderTimeout+15*time.Second)
	defer cancel()

	bundle, err := mgr.StopRecording(stopCtx, id)
	if err != nil {
		return mcp.BrowserRecordStopResult{}, err
	}
	defer bundle.Cleanup()

	if strings.TrimSpace(opts.Title) != "" {
		bundle.Options.Title = strings.TrimSpace(opts.Title)
	}
	if strings.TrimSpace(opts.Subtitle) != "" {
		bundle.Options.Subtitle = strings.TrimSpace(opts.Subtitle)
	}

	recDir := ""
	if b.app != nil {
		recDir = b.app.GetRecordingsFolder()
	}
	destPath, err := resolveRecordingOutputPath(opts.OutputPath, workspaceRoot, recDir)
	if err != nil {
		return mcp.BrowserRecordStopResult{}, err
	}

	renderRes, err := b.app.renderShowcaseWithApp(stopCtx, bundle, destPath)
	if err != nil {
		return mcp.BrowserRecordStopResult{}, err
	}

	info, err := os.Stat(destPath)
	if err != nil {
		return mcp.BrowserRecordStopResult{}, fmt.Errorf("rendered showcase missing: %w", err)
	}

	width := renderRes.Width
	if width <= 0 {
		width = bundle.Options.Width
	}
	height := renderRes.Height
	if height <= 0 {
		height = bundle.Options.Height
	}

	showInChat := true
	if opts.ShowInChat != nil {
		showInChat = *opts.ShowInChat
	}

	var mediaID string
	shown := false
	if showInChat && b.app != nil && b.app.artifactSrv != nil {
		caption := strings.TrimSpace(opts.Caption)
		if caption == "" && bundle.Options.Title != "" {
			caption = bundle.Options.Title
		}
		if res, showErr := b.ShowMedia(ctx, threadID, mcp.ShowMediaRequest{
			Files: []mcp.MediaFile{{
				Path:     destPath,
				Name:     filepath.Base(destPath),
				Kind:     "video",
				MimeType: "video/mp4",
				Size:     info.Size(),
			}},
			Caption: caption,
		}); showErr == nil && len(res.Items) > 0 {
			mediaID = res.Items[0].ID
			shown = true
		}
	}

	return mcp.BrowserRecordStopResult{
		Path:          destPath,
		MediaID:       mediaID,
		ShownInChat:   shown,
		Width:         width,
		Height:        height,
		FPS:           bundle.Options.FPS,
		DurationMs:    renderRes.DurationMs,
		RawDurationMs: bundle.RawDurationMs,
		RawFrames:     len(bundle.Frames),
		OutputFrames:  renderRes.OutputFrames,
		Actions:       len(bundle.Actions),
		SizeBytes:     info.Size(),
	}, nil
}
