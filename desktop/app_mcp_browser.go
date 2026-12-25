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

const navigationSettle = 5 * time.Second

func waitForLoad(ctx context.Context, mgr *browser.Manager, id string, limit time.Duration) (browser.SessionInfo, bool) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		info, ok := mgr.GetTabInfo(id)
		if !ok || !info.Loading {
			return info, ok
		}
		select {
		case <-ctx.Done():
			return info, ok
		case <-ticker.C:
		}
	}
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
	if info, ok := waitForLoad(navCtx, mgr, id, navigationSettle); ok {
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
	frames := opts.Frames
	if frames < 2 {
		frames = 1
	}
	if frames > 12 {
		frames = 12
	}
	interval := time.Duration(opts.IntervalMs) * time.Millisecond
	if opts.IntervalMs <= 0 {
		interval = 150 * time.Millisecond
	}
	if interval > 2*time.Second {
		interval = 2 * time.Second
	}
	shotCtx, cancel := context.WithTimeout(ctx, 15*time.Second+time.Duration(frames)*(interval+2*time.Second))
	defer cancel()

	var shot browser.ScreenshotResult
	images := make([]string, 0, frames)
	labels := make([]string, 0, frames)
	start := time.Now()
	for i := 0; i < frames; i++ {
		if i > 0 {
			wait := time.Until(start.Add(time.Duration(i) * interval))
			if wait > 0 {
				select {
				case <-shotCtx.Done():
					return mcp.BrowserScreenshotResult{}, shotCtx.Err()
				case <-time.After(wait):
				}
			}
		}
		taken := time.Now()
		next, err := mgr.CaptureAgentScreenshot(shotCtx, id, browser.ScreenshotOptions{
			Clip:    opts.Clip,
			Scale:   opts.Scale,
			Format:  opts.Format,
			Quality: 82,
		})
		if err != nil {
			return mcp.BrowserScreenshotResult{}, err
		}
		shot = next
		data := next.Data
		ox, oy, cw, ch := 0.0, 0.0, float64(next.Width), float64(next.Height)
		if next.Clip != nil {
			ox, oy, cw, ch = next.Clip.X, next.Clip.Y, next.Clip.Width, next.Clip.Height
		}
		if opts.Grid && frames == 1 && data != "" {
			if gridded, gErr := browser.OverlayGridRegion(data, next.MimeType, ox, oy, cw, ch); gErr == nil {
				data = gridded
			}
		}
		if len(opts.Marks) > 0 && data != "" {
			if marked, mErr := browser.DrawAimMarks(data, next.MimeType, ox, oy, cw, ch, opts.Marks); mErr == nil {
				data = marked
			}
		}
		images = append(images, data)
		labels = append(labels, fmt.Sprintf("%d %dms", i+1, taken.Sub(start).Milliseconds()))
	}

	b64, w, h, mime := images[0], shot.Width, shot.Height, shot.MimeType
	if frames > 1 {
		sheet, _, _, sErr := browser.ContactSheet(images, mime, labels)
		if sErr != nil {
			return mcp.BrowserScreenshotResult{}, sErr
		}
		b64 = sheet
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
	result := mcp.BrowserScreenshotResult{
		TabID:      id,
		URL:        info.URL,
		Width:      w,
		Height:     h,
		Clip:       shot.Clip,
		Scale:      shot.Scale,
		UserMarks:  len(mgr.UserMarks(id)),
		Base64Data: b64,
		MimeType:   mime,
	}
	if frames > 1 {
		result.Frames = frames
	}
	return result, nil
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

func (b *appMCPBackend) BrowserMarks(ctx context.Context, threadID, tabID string, clear bool) ([]browser.MarkTarget, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, err
	}
	inspectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	marks, err := mgr.InspectUserMarks(inspectCtx, id)
	if err != nil {
		return nil, err
	}
	if clear {
		mgr.ClearUserMarks(id)
	}
	return marks, nil
}

func (b *appMCPBackend) BrowserLogs(ctx context.Context, threadID, tabID string, opts browser.LogsOptions) (browser.LogsResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.LogsResult{}, err
	}
	return mgr.Logs(id, opts)
}

func (b *appMCPBackend) BrowserWait(ctx context.Context, threadID, tabID string, opts browser.WaitOptions) (browser.WaitResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.WaitResult{}, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, clampTimeout(opts.TimeoutMs, 10000, 35000))
	defer cancel()
	return mgr.Wait(waitCtx, id, opts)
}

func (b *appMCPBackend) BrowserUpload(ctx context.Context, threadID, workspaceRoot, tabID string, opts browser.UploadOptions) (browser.UploadResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.UploadResult{}, err
	}
	upCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
	}
	return mgr.UploadFiles(upCtx, id, workspaceRoot, opts)
}

func (b *appMCPBackend) BrowserRun(ctx context.Context, threadID, workspaceRoot, tabID, code string, timeoutMs int) (browser.RunResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.RunResult{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, clampTimeout(timeoutMs, 15000, 35000))
	defer cancel()
	if info, ok := mgr.GetTabInfo(id); ok {
		b.emitBrowserTabOpened(threadID, info)
	}
	return mgr.RunScript(runCtx, id, workspaceRoot, code, timeoutMs)
}

func (b *appMCPBackend) BrowserTypeWithLocator(ctx context.Context, threadID, tabID, text, ref, selector string, locator *browser.LocatorOptions, appendMode bool) ([]browser.ConsoleEntry, error) {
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
	if err := mgr.TypeWithLocator(typeCtx, id, text, ref, selector, locator, appendMode); err != nil {
		return nil, err
	}
	return mgr.DrainNewErrors(id), nil
}

func (b *appMCPBackend) BrowserDialog(ctx context.Context, threadID, tabID string, opts browser.DialogOptions) (browser.DialogStatus, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.DialogStatus{}, err
	}
	dlgCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return mgr.ConfigureDialog(dlgCtx, id, opts)
}

func (b *appMCPBackend) BrowserDownloads(ctx context.Context, threadID, tabID string, clear bool) (browser.DownloadsResult, error) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return browser.DownloadsResult{}, err
	}
	return mgr.Downloads(id, clear)
}

func (b *appMCPBackend) BrowserDrainEvents(_ context.Context, threadID, tabID string) ([]browser.DialogEvent, []browser.DownloadEntry) {
	mgr, id, err := b.resolveTab(threadID, tabID)
	if err != nil {
		return nil, nil
	}
	return mgr.DrainNewDialogs(id), mgr.DrainNewDownloads(id)
}
