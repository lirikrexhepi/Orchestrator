package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"composer/internal/browser"
	"composer/internal/mcp"
)

func (b *appMCPBackend) ensureBrowser() (*browser.Manager, error) {
	if b.app == nil || b.app.browsers == nil {
		return nil, browser.ErrBrowserClosed
	}
	return b.app.browsers, nil
}

func (b *appMCPBackend) checkBotBrowserPermission(threadID string) error {
	if !strings.HasPrefix(threadID, "bot-") {
		return nil
	}
	if b.app == nil || b.app.bots == nil {
		return fmt.Errorf("browser access is disabled for bot threads")
	}
	allowed, reason := b.app.bots.AllowBrowserForThread(threadID)
	if !allowed {
		return fmt.Errorf("%s", reason)
	}
	return nil
}

func (b *appMCPBackend) emitBrowserTabOpened(threadID string, info browser.SessionInfo) {
	if b.app == nil {
		return
	}
	b.app.emit("browser:agent_tab_opened", map[string]any{
		"threadId": threadID,
		"tab":      info,
	})
}

func (b *appMCPBackend) resolveTab(threadID, tabID string) (*browser.Manager, string, error) {
	if err := b.checkBotBrowserPermission(threadID); err != nil {
		return nil, "", err
	}
	mgr, err := b.ensureBrowser()
	if err != nil {
		return nil, "", err
	}
	resolved, err := mgr.ResolveTabID(threadID, tabID)
	if err != nil {
		return nil, "", fmt.Errorf("no open browser tab for this thread — call browser_open first")
	}
	return mgr, resolved, nil
}

func (b *appMCPBackend) BrowserOpen(ctx context.Context, threadID, url string, width, height int) (browser.SessionInfo, error) {
	if err := b.checkBotBrowserPermission(threadID); err != nil {
		return browser.SessionInfo{}, err
	}
	mgr, err := b.ensureBrowser()
	if err != nil {
		return browser.SessionInfo{}, err
	}
	if width <= 0 {
		width = 1280
	}
	if height <= 0 {
		height = 800
	}
	openCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	info, err := mgr.Open(openCtx, threadID, url, width, height)
	if err != nil {
		return browser.SessionInfo{}, err
	}
	b.emitBrowserTabOpened(threadID, info)
	// Brief settle so initial navigation begins before agent inspects
	time.Sleep(350 * time.Millisecond)
	if updated, ok := mgr.GetTabInfo(info.ID); ok {
		info = updated
	}
	return info, nil
}

func (b *appMCPBackend) BrowserListTabs(ctx context.Context, threadID string) ([]browser.SessionInfo, error) {
	mgr, err := b.ensureBrowser()
	if err != nil {
		return nil, err
	}
	return mgr.ListTabs(threadID), nil
}

func (b *appMCPBackend) BrowserNavigate(ctx context.Context, threadID, tabID, url string) (browser.SessionInfo, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.SessionInfo{}, err
	}
	navCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := mgr.Navigate(navCtx, id, url); err != nil {
		return browser.SessionInfo{}, err
	}
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
		return info, nil
	}
	return browser.SessionInfo{ID: id, ThreadID: threadID, URL: url}, nil
}

func clampTimeout(ms, def, max int) time.Duration {
	if ms <= 0 {
		ms = def
	}
	if ms > max {
		ms = max
	}
	return time.Duration(ms) * time.Millisecond
}

func (b *appMCPBackend) BrowserScreenshot(ctx context.Context, threadID, tabID string, opts mcp.BrowserScreenshotOptions) (mcp.BrowserScreenshotResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return mcp.BrowserScreenshotResult{}, err
	}
	shotCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	shot, err := mgr.CaptureAgentScreenshot(shotCtx, id, browser.ScreenshotOptions{
		Clip:    opts.Clip,
		Scale:   opts.Scale,
		Format:  opts.Format,
		Quality: 82,
	})
	if err != nil {
		return mcp.BrowserScreenshotResult{}, err
	}
	b64, w, h, mime := shot.Data, shot.Width, shot.Height, shot.MimeType
	if opts.Grid && b64 != "" {
		ox, oy, cw, ch := 0.0, 0.0, float64(w), float64(h)
		if shot.Clip != nil {
			ox, oy, cw, ch = shot.Clip.X, shot.Clip.Y, shot.Clip.Width, shot.Clip.Height
		}
		if gridded, gErr := browser.OverlayGridRegion(b64, mime, ox, oy, cw, ch); gErr == nil {
			b64 = gridded
		}
	}
	info, _ := mgr.GetTabInfo(id)
	b.emitBrowserTabOpened(threadID, info)
	if b.app != nil && b64 != "" {
		b.app.emit("browser:agent_screenshot", map[string]any{
			"threadId": threadID,
			"tabId":    id,
			"url":      info.URL,
			"width":    w,
			"height":   h,
			"dataUrl":  "data:" + mime + ";base64," + b64,
			"at":       time.Now().UnixMilli(),
		})
	}
	return mcp.BrowserScreenshotResult{
		TabID:      id,
		URL:        info.URL,
		Width:      w,
		Height:     h,
		Clip:       shot.Clip,
		Scale:      shot.Scale,
		Base64Data: b64,
		MimeType:   mime,
	}, nil
}

func (b *appMCPBackend) BrowserSnapshot(ctx context.Context, threadID, tabID string) (browser.SnapshotResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.SnapshotResult{}, err
	}
	snapCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return mgr.Snapshot(snapCtx, id)
}

func (b *appMCPBackend) BrowserClick(ctx context.Context, threadID, tabID string, opts browser.ClickOptions) (mcp.BrowserPointResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return mcp.BrowserPointResult{}, err
	}
	clickCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	x, y, err := mgr.Click(clickCtx, id, opts)
	if err != nil {
		return mcp.BrowserPointResult{}, err
	}
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
	}
	return mcp.BrowserPointResult{TabID: id, X: x, Y: y, Errors: mgr.DrainNewErrors(id)}, nil
}

func (b *appMCPBackend) BrowserDrag(ctx context.Context, threadID, tabID string, opts browser.DragOptions) ([]browser.ConsoleEntry, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, err
	}
	dragCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
	}
	if err := mgr.Drag(dragCtx, id, opts); err != nil {
		return nil, err
	}
	return mgr.DrainNewErrors(id), nil
}

func (b *appMCPBackend) BrowserMove(ctx context.Context, threadID, tabID string, opts browser.MoveOptions) (mcp.BrowserMoveResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return mcp.BrowserMoveResult{}, err
	}
	moveCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
	}
	res, err := mgr.Move(moveCtx, id, opts)
	if err != nil {
		return mcp.BrowserMoveResult{}, err
	}
	return mcp.BrowserMoveResult{TabID: id, X: res.X, Y: res.Y, Held: res.Held, Errors: mgr.DrainNewErrors(id)}, nil
}

func (b *appMCPBackend) BrowserAddInitScript(ctx context.Context, threadID, tabID, source string, runNow bool) (string, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return "", err
	}
	scriptCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return mgr.AddInitScript(scriptCtx, id, source, runNow)
}

func (b *appMCPBackend) BrowserRemoveInitScript(ctx context.Context, threadID, tabID, identifier string) error {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return err
	}
	scriptCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return mgr.RemoveInitScript(scriptCtx, id, identifier)
}

func (b *appMCPBackend) BrowserWheel(ctx context.Context, threadID, tabID string, x, y, deltaX, deltaY float64, modifiers []string) error {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return err
	}
	wheelCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return mgr.Wheel(wheelCtx, id, x, y, deltaX, deltaY, modifiers)
}

func (b *appMCPBackend) BrowserType(ctx context.Context, threadID, tabID, text, ref, selector string) ([]browser.ConsoleEntry, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(threadID, "bot-") && b.app != nil && b.app.bots != nil {
		resolved, err := b.app.bots.ResolveBrowserTextForThread(threadID, text)
		if err != nil {
			return nil, err
		}
		text = resolved
	}
	typeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := mgr.TypeText(typeCtx, id, text, ref, selector); err != nil {
		return nil, err
	}
	return mgr.DrainNewErrors(id), nil
}

func (b *appMCPBackend) BrowserPress(ctx context.Context, threadID, tabID, key string, modifiers []string) ([]browser.ConsoleEntry, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, err
	}
	pressCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := mgr.PressKey(pressCtx, id, key, modifiers); err != nil {
		return nil, err
	}
	return mgr.DrainNewErrors(id), nil
}

func (b *appMCPBackend) BrowserBatch(ctx context.Context, threadID, tabID string, steps []browser.BatchStep, timeoutMs int) (browser.BatchResult, []browser.ConsoleEntry, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.BatchResult{}, nil, err
	}
	batchCtx, cancel := context.WithTimeout(ctx, clampTimeout(timeoutMs, 35000, 180000))
	defer cancel()
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
	}
	res := mgr.Batch(batchCtx, id, steps)
	return res, mgr.DrainNewErrors(id), nil
}

func (b *appMCPBackend) BrowserEval(ctx context.Context, threadID, tabID, expression string, opts mcp.BrowserEvalOptions) (any, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, err
	}
	if opts.Until {
		wait := clampTimeout(opts.TimeoutMs, 5000, 120000)
		evalCtx, cancel := context.WithTimeout(ctx, wait+5*time.Second)
		defer cancel()
		return mgr.WaitFor(evalCtx, id, expression, wait)
	}
	evalCtx, cancel := context.WithTimeout(ctx, clampTimeout(opts.TimeoutMs, 15000, 120000))
	defer cancel()
	return mgr.Evaluate(evalCtx, id, expression)
}

func (b *appMCPBackend) BrowserConsole(ctx context.Context, threadID, tabID string, clear bool) ([]browser.ConsoleEntry, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, err
	}
	return mgr.ConsoleLogs(id, clear)
}

func (b *appMCPBackend) BrowserResize(ctx context.Context, threadID, tabID string, width, height int) (browser.SessionInfo, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.SessionInfo{}, err
	}
	resizeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := mgr.Resize(resizeCtx, id, width, height, 1.0); err != nil {
		return browser.SessionInfo{}, err
	}
	info, _ := mgr.GetTabInfo(id)
	return info, nil
}
