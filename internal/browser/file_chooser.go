package browser

import (
	"context"
	"time"
)

const (
	chooserGuardFor     = 5 * time.Second
	chooserGuardTimeout = 2 * time.Second
)

func (m *Manager) interceptFileChooser(t *tab, enabled bool) {
	_, cdp, err := m.tabCaller(t.id)
	if err != nil || cdp == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), chooserGuardTimeout)
	defer cancel()
	_ = cdp.Call(ctx, t.sessionID, "Page.setInterceptFileChooserDialog", map[string]any{"enabled": enabled}, nil)
}

func (m *Manager) guardFileChooser(t *tab) {
	t.mu.Lock()
	if t.chooserGuard != nil && t.chooserGuard.Stop() {
		t.chooserGuard.Reset(chooserGuardFor)
		t.mu.Unlock()
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(chooserGuardFor, func() {
		t.mu.Lock()
		current := t.chooserGuard == timer
		if current {
			t.chooserGuard = nil
		}
		t.mu.Unlock()
		if current {
			m.interceptFileChooser(t, false)
		}
	})
	t.chooserGuard = timer
	t.mu.Unlock()
	m.interceptFileChooser(t, true)
}

func (m *Manager) handleFileChooser(t *tab) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.appendDialogLocked(DialogEvent{
		Type:      "filechooser",
		Message:   "The page asked for a file. No window was shown to the user; use browser_upload to pick files.",
		URL:       RedactURL(t.url),
		Action:    "blocked",
		Timestamp: time.Now().UnixMilli(),
	})
}
