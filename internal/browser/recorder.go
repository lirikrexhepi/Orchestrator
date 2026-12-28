package browser

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxRecordingDuration = 5 * time.Minute
	maxRecordedFrames    = 9000
	recordingFrameBufCap = 64
	fallbackPollInterval = 80 * time.Millisecond
	fallbackStaleAfter   = 250 * time.Millisecond
	fallbackNudgeSettle  = 90 * time.Millisecond
	frameDedupForceAfter = 400 * time.Millisecond
)

var validBackgroundPresets = map[string]bool{
	"night-dune": true,
	"dune":       true,
	"silk":       true,
	"twilight":   true,
	"canyon":     true,
	"sierra":     true,
	"studio":     true,
	"obsidian":   true,
	"light":      true,
}

var validFrameStyles = map[string]bool{
	"macos":       true,
	"macos-light": true,
	"minimal":     true,
	"none":        true,
}

var validQualities = map[string]bool{
	"compact":  true,
	"balanced": true,
	"high":     true,
}

type RecordingOptions struct {
	Background   string  `json:"background,omitempty"`
	Frame        string  `json:"frame,omitempty"`
	Zoom         *bool   `json:"zoom,omitempty"`
	ZoomScale    float64 `json:"zoomScale,omitempty"`
	Cursor       *bool   `json:"cursor,omitempty"`
	TrimDeadTime *bool   `json:"trimDeadTime,omitempty"`
	FPS          int     `json:"fps,omitempty"`
	Width        int     `json:"width,omitempty"`
	Height       int     `json:"height,omitempty"`
	Quality      string  `json:"quality,omitempty"`
	Title        string  `json:"title,omitempty"`
	Subtitle     string  `json:"subtitle,omitempty"`
	Captions     bool    `json:"captions,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

func forceEven(v int) int {
	if v%2 != 0 {
		v--
	}
	return v
}

func NormalizeRecordingOptions(opts RecordingOptions) RecordingOptions {
	bg := strings.ToLower(strings.TrimSpace(opts.Background))
	if !validBackgroundPresets[bg] {
		bg = "night-dune"
	}
	frame := strings.ToLower(strings.TrimSpace(opts.Frame))
	if !validFrameStyles[frame] {
		frame = "macos"
	}
	zoom := boolPtr(true)
	if opts.Zoom != nil {
		zoom = boolPtr(*opts.Zoom)
	}
	zoomScale := opts.ZoomScale
	if zoomScale <= 0 {
		zoomScale = 1.25
	} else if zoomScale < 1.15 {
		zoomScale = 1.15
	} else if zoomScale > 2.6 {
		zoomScale = 2.6
	}
	cursor := boolPtr(true)
	if opts.Cursor != nil {
		cursor = boolPtr(*opts.Cursor)
	}
	trimDead := boolPtr(true)
	if opts.TrimDeadTime != nil {
		trimDead = boolPtr(*opts.TrimDeadTime)
	}
	fps := 60
	if opts.FPS > 0 && opts.FPS <= 30 {
		fps = 30
	}
	width := opts.Width
	if width <= 0 {
		width = 1920
	}
	width = forceEven(clamp(width, 640, 1920))
	height := opts.Height
	if height <= 0 {
		height = 1008
	}
	height = forceEven(clamp(height, 360, 1200))

	quality := strings.ToLower(strings.TrimSpace(opts.Quality))
	if !validQualities[quality] {
		quality = "balanced"
	}

	title := strings.TrimSpace(opts.Title)
	if len(title) > 120 {
		title = strings.TrimSpace(title[:120])
	}
	subtitle := strings.TrimSpace(opts.Subtitle)
	if len(subtitle) > 200 {
		subtitle = strings.TrimSpace(subtitle[:200])
	}

	return RecordingOptions{
		Background:   bg,
		Frame:        frame,
		Zoom:         zoom,
		ZoomScale:    zoomScale,
		Cursor:       cursor,
		TrimDeadTime: trimDead,
		FPS:          fps,
		Width:        width,
		Height:       height,
		Quality:      quality,
		Title:        title,
		Subtitle:     subtitle,
		Captions:     opts.Captions,
	}
}

type RecordingInfo struct {
	RecordingID string           `json:"recordingId"`
	TabID       string           `json:"tabId"`
	StartedAt   int64            `json:"startedAt"`
	Options     RecordingOptions `json:"options"`
}

type RecordedFrame struct {
	Index  int    `json:"index"`
	File   string `json:"file"`
	TimeMs int64  `json:"timeMs"`
	URL    string `json:"url"`
	Title  string `json:"title,omitempty"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type RecordedAction struct {
	Kind       string  `json:"kind"`
	TimeMs     int64   `json:"timeMs"`
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	ToX        float64 `json:"toX,omitempty"`
	ToY        float64 `json:"toY,omitempty"`
	Width      int     `json:"width,omitempty"`
	Height     int     `json:"height,omitempty"`
	Button     string  `json:"button,omitempty"`
	Label      string  `json:"label,omitempty"`
	URL        string  `json:"url,omitempty"`
	DurationMs int     `json:"durationMs,omitempty"`
}

type RecordingBundle struct {
	RecordingID   string           `json:"recordingId"`
	TabID         string           `json:"tabId"`
	ThreadID      string           `json:"threadId"`
	TempDir       string           `json:"-"`
	Options       RecordingOptions `json:"options"`
	StartedAt     int64            `json:"startedAt"`
	RawDurationMs int64            `json:"rawDurationMs"`
	Frames        []RecordedFrame  `json:"frames"`
	Actions       []RecordedAction `json:"actions"`
}

func (b *RecordingBundle) Cleanup() {
	if b == nil || b.TempDir == "" {
		return
	}
	_ = os.RemoveAll(b.TempDir)
}

type rawFrameJob struct {
	base64Data     string
	jpegBytes      []byte
	timeMs         int64
	url            string
	title          string
	width          int
	height         int
	fromScreencast bool
}

type tabRecorder struct {
	id         string
	tabID      string
	threadID   string
	tempDir    string
	options    RecordingOptions
	startedAt  time.Time
	ctx        context.Context
	cancel     context.CancelFunc
	frameCh    chan rawFrameJob
	nudgeCh    chan struct{}
	writerDone chan struct{}
	pollDone   chan struct{}
	capturing  atomic.Bool
	closeOnce  sync.Once

	mu               sync.Mutex
	stopped          bool
	frames           []RecordedFrame
	actions          []RecordedAction
	lastFrameAt      int64
	lastFrameHash    [32]byte
	lastScreencastAt time.Time
	screencastActive bool
	lastActionTimeMs int64
	hasSCOrigin      bool
	scOriginWallMs   int64
	scOriginMetaSec  float64
}

func newRecordingID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("rec-%d", time.Now().UnixNano())
	}
	return "rec-" + hex.EncodeToString(b)
}

func (r *tabRecorder) elapsedMs() int64 {
	d := time.Since(r.startedAt).Milliseconds()
	if d < 0 {
		return 0
	}
	return d
}

func (r *tabRecorder) resolveScreencastTimeMs(metaTimestampSec float64) int64 {
	wallMs := r.elapsedMs()
	if metaTimestampSec <= 0 {
		return wallMs
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasSCOrigin {
		r.hasSCOrigin = true
		r.scOriginMetaSec = metaTimestampSec
		r.scOriginWallMs = wallMs
		return wallMs
	}
	metaMs := r.scOriginWallMs + int64(math.Round((metaTimestampSec-r.scOriginMetaSec)*1000))
	if metaMs >= 0 && math.Abs(float64(metaMs-wallMs)) <= 750 {
		return metaMs
	}
	return wallMs
}

func (r *tabRecorder) enqueueFrame(rawBase64 string, jpegBytes []byte, timeMs int64, url, title string, w, h int, fromScreencast bool) {
	if rawBase64 == "" && len(jpegBytes) == 0 {
		return
	}
	if timeMs < 0 {
		timeMs = r.elapsedMs()
	}
	r.mu.Lock()
	if r.stopped || len(r.frames) >= maxRecordedFrames {
		r.mu.Unlock()
		return
	}
	if fromScreencast {
		r.screencastActive = true
		r.lastScreencastAt = time.Now()
	}
	job := rawFrameJob{
		base64Data:     rawBase64,
		jpegBytes:      jpegBytes,
		timeMs:         timeMs,
		url:            url,
		title:          title,
		width:          w,
		height:         h,
		fromScreencast: fromScreencast,
	}
	select {
	case r.frameCh <- job:
	default:
		select {
		case <-r.frameCh:
		default:
		}
		select {
		case r.frameCh <- job:
		default:
		}
	}
	r.mu.Unlock()
}

func (r *tabRecorder) recordAction(act AgentAction, url string, w, h int) {
	if act.Kind == "" || act.Kind == "active" || act.Kind == "screenshot" {
		return
	}
	ms := r.elapsedMs()
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	if ms < r.lastActionTimeMs {
		ms = r.lastActionTimeMs
	}
	r.lastActionTimeMs = ms
	if act.Kind == "navigate" && act.Label != "" {
		url = act.Label
	}
	r.actions = append(r.actions, RecordedAction{
		Kind:       act.Kind,
		TimeMs:     ms,
		X:          act.X,
		Y:          act.Y,
		ToX:        act.ToX,
		ToY:        act.ToY,
		Width:      w,
		Height:     h,
		Button:     act.Button,
		Label:      act.Label,
		URL:        url,
		DurationMs: act.DurationMs,
	})
	r.mu.Unlock()

	select {
	case r.nudgeCh <- struct{}{}:
	default:
	}
}

func (r *tabRecorder) runWriter() {
	defer close(r.writerDone)
	for job := range r.frameCh {
		data := job.jpegBytes
		if len(data) == 0 && job.base64Data != "" {
			decoded, err := base64.StdEncoding.DecodeString(job.base64Data)
			if err != nil || len(decoded) == 0 {
				continue
			}
			data = decoded
		}
		if len(data) == 0 {
			continue
		}
		hash := sha256.Sum256(data)

		r.mu.Lock()
		count := len(r.frames)
		if count >= maxRecordedFrames {
			r.mu.Unlock()
			continue
		}
		sameAsPrev := count > 0 && hash == r.lastFrameHash
		recent := count > 0 && (job.timeMs-r.lastFrameAt) < frameDedupForceAfter.Milliseconds()
		if sameAsPrev && recent {
			r.mu.Unlock()
			continue
		}
		timeMs := job.timeMs
		if count > 0 && timeMs < r.frames[count-1].TimeMs {
			timeMs = r.frames[count-1].TimeMs
		}
		r.mu.Unlock()

		fileName := fmt.Sprintf("f_%06d.jpg", count)
		fullPath := filepath.Join(r.tempDir, fileName)
		if err := os.WriteFile(fullPath, data, 0o600); err != nil {
			continue
		}

		r.mu.Lock()
		r.lastFrameHash = hash
		r.lastFrameAt = timeMs
		r.frames = append(r.frames, RecordedFrame{
			Index:  count,
			File:   fileName,
			TimeMs: timeMs,
			URL:    job.url,
			Title:  job.title,
			Width:  job.width,
			Height: job.height,
		})
		r.mu.Unlock()
	}
}

func (r *tabRecorder) closeQueueAndWait() {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.stopped = true
		r.mu.Unlock()
		r.cancel()
		if r.pollDone != nil {
			<-r.pollDone
		}
		close(r.frameCh)
		<-r.writerDone
	})
}

func (m *Manager) captureJPEGFrame(ctx context.Context, t *tab, quality int) ([]byte, error) {
	if t == nil {
		return nil, ErrTabNotFound
	}
	var cdp cdpCaller
	if nt := t.nativeTab(); nt != nil {
		cdp = nt.Caller()
	} else {
		m.mu.Lock()
		cdp = m.cdp
		m.mu.Unlock()
	}
	if cdp == nil {
		return nil, ErrBrowserClosed
	}
	var res struct {
		Data string `json:"data"`
	}
	if err := cdp.Call(ctx, t.sessionID, "Page.captureScreenshot", map[string]any{
		"format":  "jpeg",
		"quality": quality,
	}, &res); err != nil {
		return nil, err
	}
	if res.Data == "" {
		return nil, errors.New("empty screenshot data")
	}
	return base64.StdEncoding.DecodeString(res.Data)
}

func (m *Manager) runCaptureFallback(t *tab, r *tabRecorder) {
	defer close(r.pollDone)
	ticker := time.NewTicker(fallbackPollInterval)
	defer ticker.Stop()

	captureOnce := func(force bool) {
		if time.Since(r.startedAt) >= maxRecordingDuration {
			r.mu.Lock()
			r.stopped = true
			r.mu.Unlock()
			r.cancel()
			return
		}
		r.mu.Lock()
		stopped := r.stopped
		stale := !r.screencastActive || time.Since(r.lastScreencastAt) > fallbackStaleAfter
		r.mu.Unlock()
		if stopped || (!force && !stale) {
			return
		}
		if !r.capturing.CompareAndSwap(false, true) {
			return
		}
		defer r.capturing.Store(false)

		capCtx, cancel := context.WithTimeout(r.ctx, 1200*time.Millisecond)
		data, err := m.captureJPEGFrame(capCtx, t, 90)
		cancel()
		if err != nil || len(data) == 0 {
			return
		}
		t.mu.RLock()
		url, title, w, h := t.url, t.title, t.width, t.height
		t.mu.RUnlock()
		r.enqueueFrame("", data, r.elapsedMs(), url, title, w, h, false)
	}

	for {
		select {
		case <-r.ctx.Done():
			return
		case <-r.nudgeCh:
			timer := time.NewTimer(fallbackNudgeSettle)
			select {
			case <-r.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			r.mu.Lock()
			needNudgeCap := !r.screencastActive || time.Since(r.lastScreencastAt) > fallbackNudgeSettle
			r.mu.Unlock()
			if needNudgeCap {
				captureOnce(true)
			}
		case <-ticker.C:
			captureOnce(false)
		}
	}
}

func (m *Manager) discardRecording(t *tab) {
	if t == nil {
		return
	}
	t.mu.Lock()
	rec := t.recorder
	t.recorder = nil
	t.mu.Unlock()
	if rec == nil {
		return
	}
	rec.closeQueueAndWait()
	_ = os.RemoveAll(rec.tempDir)
}

func (m *Manager) IsRecording(id string) bool {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return false
	}
	t.mu.RLock()
	active := t.recorder != nil
	t.mu.RUnlock()
	return active
}

func (m *Manager) StartRecording(ctx context.Context, id string, opts RecordingOptions) (RecordingInfo, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return RecordingInfo{}, err
	}
	if nt := t.nativeTab(); nt != nil {
		nt.KeepAlive(maxRecordingDuration + 30*time.Second)
	}

	norm := NormalizeRecordingOptions(opts)
	tempDir, err := os.MkdirTemp("", "orchestrator-rec-*")
	if err != nil {
		return RecordingInfo{}, fmt.Errorf("failed to create recording directory: %w", err)
	}

	recCtx, cancel := context.WithCancel(context.Background())
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		cancel()
		_ = os.RemoveAll(tempDir)
		return RecordingInfo{}, ErrTabNotFound
	}
	if t.recorder != nil {
		t.mu.Unlock()
		cancel()
		_ = os.RemoveAll(tempDir)
		return RecordingInfo{}, errors.New("recording already in progress on this tab")
	}
	rec := &tabRecorder{
		id:         newRecordingID(),
		tabID:      t.id,
		threadID:   t.threadID,
		tempDir:    tempDir,
		options:    norm,
		startedAt:  time.Now(),
		ctx:        recCtx,
		cancel:     cancel,
		frameCh:    make(chan rawFrameJob, recordingFrameBufCap),
		nudgeCh:    make(chan struct{}, 1),
		writerDone: make(chan struct{}),
		pollDone:   make(chan struct{}),
	}
	url, title, w, h := t.url, t.title, t.width, t.height
	dpr := t.dpr
	sessID := t.sessionID
	t.recorder = rec
	t.mu.Unlock()

	go rec.runWriter()

	capCtx, capCancel := context.WithTimeout(ctx, 2*time.Second)
	if data, capErr := m.captureJPEGFrame(capCtx, t, 90); capErr == nil && len(data) > 0 {
		rec.enqueueFrame("", data, 0, url, title, w, h, false)
	}
	capCancel()

	scCtx, scCancel := context.WithTimeout(ctx, 2*time.Second)
	rawMaxW := clamp(int(float64(w)*maxFloat(1, dpr)), 200, 1920)
	rawMaxH := clamp(int(float64(h)*maxFloat(1, dpr)), 160, 1200)
	capW, capH := 1536, 960
	if norm.Frame == "none" || (norm.Zoom != nil && *norm.Zoom && norm.ZoomScale >= 1.6) {
		capW = clamp(norm.Width, 1280, 1728)
		capH = clamp(norm.Height, 800, 1080)
	}
	scW := clamp(min(rawMaxW, capW), 200, 1920)
	scH := clamp(min(rawMaxH, capH), 160, 1200)
	scParams := map[string]any{
		"format":        "jpeg",
		"quality":       84,
		"everyNthFrame": 1,
		"maxWidth":      scW,
		"maxHeight":     scH,
	}
	if scErr := cdp.Call(scCtx, sessID, "Page.startScreencast", scParams, nil); scErr == nil {
		rec.mu.Lock()
		rec.screencastActive = true
		rec.lastScreencastAt = time.Now()
		rec.mu.Unlock()
	}
	scCancel()

	go m.runCaptureFallback(t, rec)

	return RecordingInfo{
		RecordingID: rec.id,
		TabID:       rec.tabID,
		StartedAt:   rec.startedAt.UnixMilli(),
		Options:     norm,
	}, nil
}

func (m *Manager) StopRecording(ctx context.Context, id string) (*RecordingBundle, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return nil, ErrTabNotFound
	}

	t.mu.Lock()
	rec := t.recorder
	if rec == nil {
		t.mu.Unlock()
		return nil, errors.New("no active recording on this tab")
	}
	t.recorder = nil
	url, title, w, h := t.url, t.title, t.width, t.height
	sessID := t.sessionID
	isNative := t.nativeTab() != nil
	hasLiveViewer := len(t.subscribers) > 0 && !t.paused
	t.mu.Unlock()

	finalCtx, finalCancel := context.WithTimeout(ctx, 300*time.Millisecond)
	if data, capErr := m.captureJPEGFrame(finalCtx, t, 90); capErr == nil && len(data) > 0 {
		rec.enqueueFrame("", data, rec.elapsedMs(), url, title, w, h, false)
	}
	finalCancel()

	rec.closeQueueAndWait()

	if isNative || !hasLiveViewer {
		var cdp cdpCaller
		if nt := t.nativeTab(); nt != nil {
			cdp = nt.Caller()
		} else {
			m.mu.Lock()
			cdp = m.cdp
			m.mu.Unlock()
		}
		if cdp != nil {
			stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = cdp.Call(stopCtx, sessID, "Page.stopScreencast", nil, nil)
			stopCancel()
		}
	}

	rec.mu.Lock()
	frames := make([]RecordedFrame, len(rec.frames))
	copy(frames, rec.frames)
	actions := make([]RecordedAction, len(rec.actions))
	copy(actions, rec.actions)
	rec.mu.Unlock()

	rawDuration := rec.elapsedMs()
	if len(frames) > 0 && frames[len(frames)-1].TimeMs > rawDuration {
		rawDuration = frames[len(frames)-1].TimeMs
	}
	if len(frames) == 0 {
		_ = os.RemoveAll(rec.tempDir)
		return nil, errors.New("no frames were captured during recording")
	}

	return &RecordingBundle{
		RecordingID:   rec.id,
		TabID:         rec.tabID,
		ThreadID:      rec.threadID,
		TempDir:       rec.tempDir,
		Options:       rec.options,
		StartedAt:     rec.startedAt.UnixMilli(),
		RawDurationMs: rawDuration,
		Frames:        frames,
		Actions:       actions,
	}, nil
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
