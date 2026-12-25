package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxDialogEvents    = 50
	maxDownloadEntries = 100
)

type DialogEvent struct {
	Type          string `json:"type"`
	Message       string `json:"message"`
	DefaultPrompt string `json:"defaultPrompt,omitempty"`
	URL           string `json:"url,omitempty"`
	Action        string `json:"action"`
	PromptText    string `json:"promptText,omitempty"`
	Pending       bool   `json:"pending,omitempty"`
	Timestamp     int64  `json:"timestamp"`
}

type DialogPolicy struct {
	Mode       string `json:"mode"`
	PromptText string `json:"promptText,omitempty"`
}

type DialogOptions struct {
	Action string `json:"action,omitempty"`
	Text   string `json:"text,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Clear  bool   `json:"clear,omitempty"`
}

type DialogStatus struct {
	TabID      string        `json:"tabId"`
	Mode       string        `json:"mode"`
	PromptText string        `json:"promptText,omitempty"`
	Handled    bool          `json:"handled,omitempty"`
	Pending    *DialogEvent  `json:"pending,omitempty"`
	Events     []DialogEvent `json:"events,omitempty"`
}

type DownloadEntry struct {
	GUID              string `json:"guid"`
	URL               string `json:"url,omitempty"`
	SuggestedFilename string `json:"suggestedFilename,omitempty"`
	SavedPath         string `json:"savedPath,omitempty"`
	State             string `json:"state"`
	ReceivedBytes     int64  `json:"receivedBytes,omitempty"`
	TotalBytes        int64  `json:"totalBytes,omitempty"`
	Timestamp         int64  `json:"timestamp"`
}

type DownloadsResult struct {
	TabID       string          `json:"tabId"`
	DownloadDir string          `json:"downloadDir,omitempty"`
	Downloads   []DownloadEntry `json:"downloads"`
}

func (m *Manager) SetDownloadRoot(dir string) {
	m.mu.Lock()
	m.downloadRoot = strings.TrimSpace(dir)
	m.mu.Unlock()
}

func sanitizeSegment(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}
	var b strings.Builder
	for _, r := range trimmed {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		if b.Len() >= 64 {
			break
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		return fallback
	}
	return out
}

func sanitizeFilename(raw, fallback string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	base := filepath.Base(normalized)
	if base == "" || base == "." || base == ".." {
		return fallback
	}
	var b strings.Builder
	for _, r := range base {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			b.WriteByte('_')
		default:
			if r < 0x20 {
				b.WriteByte('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if out == "" || out == "." || out == ".." {
		return fallback
	}
	if len(out) > 180 {
		ext := filepath.Ext(out)
		if len(ext) > 16 {
			ext = ""
		}
		out = out[:180-len(ext)] + ext
	}
	return out
}

func (m *Manager) downloadDirLocked(threadID string) (string, error) {
	root := m.downloadRoot
	profile := m.profileDir

	if root == "" {
		if strings.TrimSpace(profile) != "" {
			root = filepath.Join(filepath.Dir(profile), "browser-downloads")
		} else {
			root = filepath.Join(os.TempDir(), "orchestrator-browser-downloads")
		}
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(absRoot, sanitizeSegment(threadID, "default"))
	rel, err := filepath.Rel(absRoot, dir)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid download directory for thread")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create download directory: %w", err)
	}
	return dir, nil
}

func (m *Manager) DownloadDir(threadID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.downloadDirLocked(threadID)
}

func (m *Manager) configureDownloadBehaviorWithDir(ctx context.Context, cdp cdpCaller, sessionID, dir string) error {
	if cdp == nil {
		return nil
	}
	if err := cdp.Call(ctx, sessionID, "Browser.setDownloadBehavior", map[string]any{
		"behavior":      "allow",
		"downloadPath":  dir,
		"eventsEnabled": true,
	}, nil); err != nil {
		if fbErr := cdp.Call(ctx, sessionID, "Page.setDownloadBehavior", map[string]any{
			"behavior":     "allow",
			"downloadPath": dir,
		}, nil); fbErr != nil {
			return fbErr
		}
	}
	return nil
}

func (m *Manager) configureDownloadBehaviorLocked(ctx context.Context, cdp cdpCaller, sessionID, threadID string) error {
	if cdp == nil {
		return nil
	}
	dir, err := m.downloadDirLocked(threadID)
	if err != nil {
		return err
	}
	return m.configureDownloadBehaviorWithDir(ctx, cdp, sessionID, dir)
}

func (m *Manager) configureDownloadBehavior(ctx context.Context, cdp cdpCaller, sessionID, threadID string) error {
	if cdp == nil {
		return nil
	}
	dir, err := m.DownloadDir(threadID)
	if err != nil {
		return err
	}
	return m.configureDownloadBehaviorWithDir(ctx, cdp, sessionID, dir)
}

func (t *tab) appendDialogLocked(ev DialogEvent) {
	if len(ev.Message) > 1000 {
		ev.Message = ev.Message[:1000] + "…"
	}
	t.dialogEvents = append(t.dialogEvents, ev)
	if len(t.dialogEvents) > maxDialogEvents {
		trim := len(t.dialogEvents) - maxDialogEvents
		t.dialogEvents = t.dialogEvents[trim:]
		t.dialogCursor -= trim
		if t.dialogCursor < 0 {
			t.dialogCursor = 0
		}
	}
}

func normalizeDialogMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", "auto":
		return "auto", nil
	case "accept", "dismiss", "manual":
		return mode, nil
	default:
		return "", fmt.Errorf("invalid dialog mode %q (expected auto, accept, dismiss, or manual)", raw)
	}
}

func (m *Manager) handleDialogOpening(t *tab, params json.RawMessage) {
	var ev struct {
		URL           string `json:"url"`
		Message       string `json:"message"`
		Type          string `json:"type"`
		DefaultPrompt string `json:"defaultPrompt"`
	}
	if err := json.Unmarshal(params, &ev); err != nil {
		return
	}
	dialogType := strings.ToLower(strings.TrimSpace(ev.Type))
	if dialogType == "" {
		dialogType = "alert"
	}

	now := time.Now().UnixMilli()
	var accept bool
	var promptText string
	var action string
	var pending bool

	t.mu.Lock()
	mode := t.dialogPolicy.Mode
	if mode == "" {
		mode = "auto"
	}
	switch mode {
	case "manual":
		pending = true
		action = "pending"
	case "accept":
		accept = true
		action = "accept"
		if dialogType == "prompt" {
			promptText = t.dialogPolicy.PromptText
			if promptText == "" {
				promptText = ev.DefaultPrompt
			}
		}
	case "dismiss":
		accept = false
		action = "dismiss"
	default:
		if dialogType == "alert" || dialogType == "beforeunload" {
			accept = true
			action = "accept"
		} else {
			accept = false
			action = "dismiss"
		}
	}

	entry := DialogEvent{
		Type:          dialogType,
		Message:       ev.Message,
		DefaultPrompt: ev.DefaultPrompt,
		URL:           RedactURL(ev.URL),
		Action:        action,
		PromptText:    promptText,
		Pending:       pending,
		Timestamp:     now,
	}
	if pending {
		cp := entry
		t.pendingDialog = &cp
	}
	t.appendDialogLocked(entry)
	sessID := t.sessionID
	t.mu.Unlock()

	if pending {
		return
	}
	_, cdp, err := m.tabCaller(t.id)
	if err != nil || cdp == nil {
		return
	}
	payload := map[string]any{"accept": accept}
	if dialogType == "prompt" && accept {
		payload["promptText"] = promptText
	}
	go func() {
		_ = cdp.Send(sessID, "Page.handleJavaScriptDialog", payload)
	}()
}

func (m *Manager) handleDialogClosed(t *tab, _ json.RawMessage) {
	t.mu.Lock()
	t.pendingDialog = nil
	t.mu.Unlock()
}

func (m *Manager) ConfigureDialog(ctx context.Context, id string, opts DialogOptions) (DialogStatus, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return DialogStatus{}, err
	}

	action := strings.ToLower(strings.TrimSpace(opts.Action))
	if action != "" && action != "accept" && action != "dismiss" {
		return DialogStatus{}, fmt.Errorf("invalid dialog action %q (expected accept or dismiss)", opts.Action)
	}
	var nextMode string
	if strings.TrimSpace(opts.Mode) != "" {
		nextMode, err = normalizeDialogMode(opts.Mode)
		if err != nil {
			return DialogStatus{}, err
		}
	}

	var pendingCopy *DialogEvent
	t.mu.Lock()
	if nextMode != "" {
		t.dialogPolicy = DialogPolicy{
			Mode:       nextMode,
			PromptText: opts.Text,
		}
	}
	if action != "" && t.pendingDialog != nil {
		cp := *t.pendingDialog
		pendingCopy = &cp
	}
	sessID := t.sessionID
	t.mu.Unlock()

	handled := false
	if pendingCopy != nil {
		accept := action == "accept"
		promptText := opts.Text
		if accept && pendingCopy.Type == "prompt" && promptText == "" {
			promptText = pendingCopy.DefaultPrompt
		}
		payload := map[string]any{"accept": accept}
		if accept && pendingCopy.Type == "prompt" {
			payload["promptText"] = promptText
		}
		if err := cdp.Call(ctx, sessID, "Page.handleJavaScriptDialog", payload, nil); err != nil {
			return DialogStatus{}, err
		}
		handled = true
		t.mu.Lock()
		t.pendingDialog = nil
		resolved := false
		for i := len(t.dialogEvents) - 1; i >= 0; i-- {
			if t.dialogEvents[i].Pending {
				t.dialogEvents[i].Pending = false
				t.dialogEvents[i].Action = action
				t.dialogEvents[i].PromptText = promptText
				resolved = true
				break
			}
		}
		if !resolved {
			pendingCopy.Pending = false
			pendingCopy.Action = action
			pendingCopy.PromptText = promptText
			t.appendDialogLocked(*pendingCopy)
		}
		t.mu.Unlock()
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	mode := t.dialogPolicy.Mode
	if mode == "" {
		mode = "auto"
	}
	status := DialogStatus{
		TabID:      id,
		Mode:       mode,
		PromptText: t.dialogPolicy.PromptText,
		Handled:    handled,
	}
	if t.pendingDialog != nil {
		cp := *t.pendingDialog
		status.Pending = &cp
	}
	if len(t.dialogEvents) > 0 {
		status.Events = make([]DialogEvent, len(t.dialogEvents))
		copy(status.Events, t.dialogEvents)
	}
	if opts.Clear {
		t.dialogEvents = nil
		t.dialogCursor = 0
	}
	return status, nil
}

func (m *Manager) DrainNewDialogs(id string) []DialogEvent {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dialogCursor >= len(t.dialogEvents) {
		return nil
	}
	out := make([]DialogEvent, len(t.dialogEvents)-t.dialogCursor)
	copy(out, t.dialogEvents[t.dialogCursor:])
	t.dialogCursor = len(t.dialogEvents)
	return out
}

func (m *Manager) Dialogs(id string, clear bool) ([]DialogEvent, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return nil, ErrTabNotFound
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]DialogEvent, len(t.dialogEvents))
	copy(out, t.dialogEvents)
	if clear {
		t.dialogEvents = nil
		t.dialogCursor = 0
	}
	return out, nil
}

func (t *tab) upsertDownloadLocked(entry DownloadEntry) int {
	for i := range t.downloads {
		if t.downloads[i].GUID == entry.GUID {
			existing := t.downloads[i]
			if entry.URL != "" {
				existing.URL = entry.URL
			}
			if entry.SuggestedFilename != "" {
				existing.SuggestedFilename = entry.SuggestedFilename
			}
			if entry.SavedPath != "" {
				existing.SavedPath = entry.SavedPath
			}
			if entry.State != "" {
				existing.State = entry.State
			}
			if entry.ReceivedBytes > 0 {
				existing.ReceivedBytes = entry.ReceivedBytes
			}
			if entry.TotalBytes > 0 {
				existing.TotalBytes = entry.TotalBytes
			}
			existing.Timestamp = entry.Timestamp
			t.downloads[i] = existing
			return i
		}
	}
	t.downloads = append(t.downloads, entry)
	if len(t.downloads) > maxDownloadEntries {
		trim := len(t.downloads) - maxDownloadEntries
		t.downloads = t.downloads[trim:]
	}
	return len(t.downloads) - 1
}

func uniqueDownloadPath(dir, filename string) string {
	target := filepath.Join(dir, filename)
	if _, err := os.Stat(target); os.IsNotExist(err) {
		return target
	}
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	for i := 1; i < 1000; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return target
}

func (m *Manager) handleDownloadWillBegin(t *tab, params json.RawMessage) {
	var ev struct {
		GUID              string `json:"guid"`
		URL               string `json:"url"`
		SuggestedFilename string `json:"suggestedFilename"`
	}
	if err := json.Unmarshal(params, &ev); err != nil || strings.TrimSpace(ev.GUID) == "" {
		return
	}
	dir, _ := m.DownloadDir(t.threadID)
	safeName := sanitizeFilename(ev.SuggestedFilename, sanitizeSegment(ev.GUID, "download"))
	savedPath := ""
	if dir != "" {
		savedPath = filepath.Join(dir, safeName)
	}
	t.mu.Lock()
	if t.downloadDir == "" {
		t.downloadDir = dir
	}
	t.upsertDownloadLocked(DownloadEntry{
		GUID:              ev.GUID,
		URL:               RedactURL(ev.URL),
		SuggestedFilename: safeName,
		SavedPath:         savedPath,
		State:             "inProgress",
		Timestamp:         time.Now().UnixMilli(),
	})
	t.mu.Unlock()
}

func (m *Manager) handleDownloadProgress(t *tab, params json.RawMessage) {
	var ev struct {
		GUID          string `json:"guid"`
		TotalBytes    int64  `json:"totalBytes"`
		ReceivedBytes int64  `json:"receivedBytes"`
		State         string `json:"state"`
	}
	if err := json.Unmarshal(params, &ev); err != nil || strings.TrimSpace(ev.GUID) == "" {
		return
	}
	state := strings.TrimSpace(ev.State)
	if state == "" {
		state = "inProgress"
	}

	t.mu.Lock()
	dir := t.downloadDir
	t.mu.Unlock()
	if dir == "" {
		dir, _ = m.DownloadDir(t.threadID)
	}

	t.mu.Lock()
	prevState := ""
	suggested := ""
	savedPath := ""
	for i := range t.downloads {
		if t.downloads[i].GUID == ev.GUID {
			prevState = t.downloads[i].State
			suggested = t.downloads[i].SuggestedFilename
			savedPath = t.downloads[i].SavedPath
			break
		}
	}
	if state == "completed" && dir != "" {
		guidPath := filepath.Join(dir, sanitizeSegment(ev.GUID, ev.GUID))
		targetName := sanitizeFilename(suggested, sanitizeSegment(ev.GUID, "download"))
		if _, err := os.Stat(guidPath); err == nil {
			target := uniqueDownloadPath(dir, targetName)
			if target != guidPath {
				if renameErr := os.Rename(guidPath, target); renameErr == nil {
					savedPath = target
				} else {
					savedPath = guidPath
				}
			} else {
				savedPath = guidPath
			}
		} else if savedPath == "" {
			savedPath = filepath.Join(dir, targetName)
		}
	}
	idx := t.upsertDownloadLocked(DownloadEntry{
		GUID:          ev.GUID,
		SavedPath:     savedPath,
		State:         state,
		ReceivedBytes: ev.ReceivedBytes,
		TotalBytes:    ev.TotalBytes,
		Timestamp:     time.Now().UnixMilli(),
	})
	if (state == "completed" || state == "canceled") && prevState != state {
		t.pendingDownloads = append(t.pendingDownloads, t.downloads[idx])
		if len(t.pendingDownloads) > maxDownloadEntries {
			t.pendingDownloads = t.pendingDownloads[len(t.pendingDownloads)-maxDownloadEntries:]
		}
	}
	t.mu.Unlock()
}

func (m *Manager) Downloads(id string, clear bool) (DownloadsResult, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return DownloadsResult{}, ErrTabNotFound
	}
	dir := ""
	t.mu.Lock()
	dir = t.downloadDir
	t.mu.Unlock()
	if dir == "" {
		dir, _ = m.DownloadDir(t.threadID)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.downloadDir == "" {
		t.downloadDir = dir
	}
	out := make([]DownloadEntry, len(t.downloads))
	copy(out, t.downloads)
	if clear {
		t.downloads = nil
		t.pendingDownloads = nil
	}
	return DownloadsResult{
		TabID:       id,
		DownloadDir: dir,
		Downloads:   out,
	}, nil
}

func (m *Manager) DrainNewDownloads(id string) []DownloadEntry {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.pendingDownloads) == 0 {
		return nil
	}
	out := make([]DownloadEntry, len(t.pendingDownloads))
	copy(out, t.pendingDownloads)
	t.pendingDownloads = nil
	return out
}
