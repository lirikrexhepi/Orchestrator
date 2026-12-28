package browser

import (
	"context"
	"strings"
	"time"

	"composer/internal/logger"
)

const (
	wakeOpenTimeout = 25 * time.Second
	wakeLoadTimeout = 8 * time.Second
	wakeLoadPoll    = 150 * time.Millisecond
)

type suspendReporter interface {
	Suspended() bool
}

func (t *tab) nativeTab() nativeTabBackend {
	t.nativeMu.RLock()
	defer t.nativeMu.RUnlock()
	return t.native
}

func (t *tab) setNative(native nativeTabBackend) {
	t.nativeMu.Lock()
	t.native = native
	t.nativeMu.Unlock()
}

func (t *tab) touch() {
	t.lastUsed.Store(time.Now().UnixMilli())
}

func (t *tab) canSleep(idle time.Duration) bool {
	if t.asleep.Load() || t.shown.Load() || t.initScripts.Load() > 0 {
		return false
	}
	last := t.lastUsed.Load()
	if last == 0 || time.Since(time.UnixMilli(last)) < idle {
		return false
	}
	reporter, ok := t.nativeTab().(suspendReporter)
	if !ok || !reporter.Suspended() {
		return false
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return !t.closed && !t.loading && t.recorder == nil && len(t.pendingDownloads) == 0 &&
		(strings.HasPrefix(t.url, "http://") || strings.HasPrefix(t.url, "https://"))
}

func (m *Manager) SleepUnused(idle time.Duration, busy func(threadID string) bool) int {
	m.mu.Lock()
	tabs := make([]*tab, 0, len(m.tabs))
	for _, t := range m.tabs {
		tabs = append(tabs, t)
	}
	m.mu.Unlock()

	slept := 0
	for _, t := range tabs {
		if (busy != nil && busy(t.threadID)) || len(m.UserMarks(t.id)) > 0 {
			continue
		}
		t.wakeMu.Lock()
		if t.canSleep(idle) {
			t.asleep.Store(true)
			_ = t.nativeTab().Close()
			slept++
		}
		t.wakeMu.Unlock()
	}
	if slept > 0 {
		logger.Infof("BrowserManager", "Put %d unused tab(s) to sleep", slept)
	}
	return slept
}

func (m *Manager) wake(t *tab, waitForLoad bool) error {
	if !t.asleep.Load() {
		return nil
	}
	t.wakeMu.Lock()
	defer t.wakeMu.Unlock()
	if !t.asleep.Load() {
		return nil
	}
	info := t.info()
	ctx, cancel := context.WithTimeout(context.Background(), wakeOpenTimeout)
	defer cancel()
	native, err := m.native.OpenTab(ctx, t, info.Width, info.Height)
	if err != nil {
		return err
	}
	m.mu.Lock()
	_, open := m.tabs[t.id]
	m.mu.Unlock()
	if !open {
		_ = native.Close()
		return ErrTabNotFound
	}
	t.setNative(native)
	t.asleep.Store(false)
	caller := native.Caller()
	_ = caller.Call(ctx, "", "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": threeHelperInitScript}, nil)
	_ = m.configureDownloadBehavior(ctx, caller, "", t.threadID)
	if err := native.Navigate(ctx, info.URL); err != nil {
		return err
	}
	if waitForLoad {
		waitUntilLoaded(ctx, caller)
	}
	return nil
}

func waitUntilLoaded(ctx context.Context, caller cdpCaller) {
	deadline := time.Now().Add(wakeLoadTimeout)
	for time.Now().Before(deadline) {
		var res struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		err := caller.Call(ctx, "", "Runtime.evaluate", map[string]any{
			"expression":    "location.href === 'about:blank' ? '' : document.readyState",
			"returnByValue": true,
		}, &res)
		if err == nil && res.Result.Value == "complete" {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wakeLoadPoll):
		}
	}
}
