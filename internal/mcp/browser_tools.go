package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"composer/internal/browser"
)

// BrowserScreenshotResult holds a captured screenshot plus tab metadata.
type BrowserScreenshotResult struct {
	TabID      string                  `json:"tabId"`
	URL        string                  `json:"url"`
	Width      int                     `json:"width"`
	Height     int                     `json:"height"`
	Clip       *browser.ScreenshotClip `json:"clip,omitempty"`
	Scale      float64                 `json:"scale,omitempty"`
	Frames     int                     `json:"frames,omitempty"`
	UserMarks  int                     `json:"userMarks,omitempty"`
	Base64Data string                  `json:"-"`
	MimeType   string                  `json:"-"`
}

type BrowserScreenshotOptions struct {
	Grid       bool
	Clip       *browser.ScreenshotClip
	Scale      float64
	Format     string
	Marks      []browser.AimMark
	Frames     int
	IntervalMs int
}

type BrowserEvalOptions struct {
	TimeoutMs int
	Until     bool
}

type BrowserMoveResult struct {
	TabID  string                 `json:"tabId"`
	X      float64                `json:"x"`
	Y      float64                `json:"y"`
	Held   string                 `json:"held,omitempty"`
	Errors []browser.ConsoleEntry `json:"errors,omitempty"`
}

const maxBatchSteps = 100

// BrowserPointResult reports the coordinates of a click/interaction.
type BrowserPointResult struct {
	TabID  string                 `json:"tabId"`
	X      float64                `json:"x"`
	Y      float64                `json:"y"`
	Errors []browser.ConsoleEntry `json:"errors,omitempty"`
}

// BrowserActionResult reports a generic action result plus any new console/network errors.
type BrowserActionResult struct {
	OK     bool                   `json:"ok"`
	Errors []browser.ConsoleEntry `json:"errors,omitempty"`
}

// BrowserBackend is optionally implemented by Backend to expose the embedded
// Chromium CDP browser to agents across all providers.
type BrowserBackend interface {
	BrowserOpen(ctx context.Context, threadID, url string, width, height int) (browser.SessionInfo, error)
	BrowserListTabs(ctx context.Context, threadID string) ([]browser.SessionInfo, error)
	BrowserNavigate(ctx context.Context, threadID, tabID, url string) (browser.SessionInfo, error)
	BrowserScreenshot(ctx context.Context, threadID, tabID string, opts BrowserScreenshotOptions) (BrowserScreenshotResult, error)
	BrowserSnapshot(ctx context.Context, threadID, tabID string) (browser.SnapshotResult, error)
	BrowserClick(ctx context.Context, threadID, tabID string, opts browser.ClickOptions) (BrowserPointResult, error)
	BrowserDrag(ctx context.Context, threadID, tabID string, opts browser.DragOptions) ([]browser.ConsoleEntry, error)
	BrowserWheel(ctx context.Context, threadID, tabID string, x, y, deltaX, deltaY float64, modifiers []string) error
	BrowserType(ctx context.Context, threadID, tabID, text, ref, selector string) ([]browser.ConsoleEntry, error)
	BrowserPress(ctx context.Context, threadID, tabID, key string, modifiers []string) ([]browser.ConsoleEntry, error)
	BrowserEval(ctx context.Context, threadID, tabID, expression string, opts BrowserEvalOptions) (any, error)
	BrowserConsole(ctx context.Context, threadID, tabID string, clear bool) ([]browser.ConsoleEntry, error)
	BrowserResize(ctx context.Context, threadID, tabID string, width, height int) (browser.SessionInfo, error)
	BrowserBatch(ctx context.Context, threadID, tabID string, steps []browser.BatchStep, timeoutMs int) (browser.BatchResult, []browser.ConsoleEntry, error)
	BrowserMove(ctx context.Context, threadID, tabID string, opts browser.MoveOptions) (BrowserMoveResult, error)
	BrowserAddInitScript(ctx context.Context, threadID, tabID, source string, runNow bool) (string, error)
	BrowserRemoveInitScript(ctx context.Context, threadID, tabID, identifier string) error
	BrowserMarks(ctx context.Context, threadID, tabID string, clear bool) ([]browser.MarkTarget, error)
}

// BrowserAutomationBackend extends BrowserBackend with Synara-grade observability,
// semantic waits, workspace-scoped uploads, and sandboxed scripted flows.
type BrowserAutomationBackend interface {
	BrowserLogs(ctx context.Context, threadID, tabID string, opts browser.LogsOptions) (browser.LogsResult, error)
	BrowserWait(ctx context.Context, threadID, tabID string, opts browser.WaitOptions) (browser.WaitResult, error)
	BrowserUpload(ctx context.Context, threadID, workspaceRoot, tabID string, opts browser.UploadOptions) (browser.UploadResult, error)
	BrowserRun(ctx context.Context, threadID, workspaceRoot, tabID, code string, timeoutMs int) (browser.RunResult, error)
	BrowserTypeWithLocator(ctx context.Context, threadID, tabID, text, ref, selector string, locator *browser.LocatorOptions, appendMode bool) ([]browser.ConsoleEntry, error)
}

type BrowserDialogDownloadBackend interface {
	BrowserDialog(ctx context.Context, threadID, tabID string, opts browser.DialogOptions) (browser.DialogStatus, error)
	BrowserDownloads(ctx context.Context, threadID, tabID string, clear bool) (browser.DownloadsResult, error)
	BrowserDrainEvents(ctx context.Context, threadID, tabID string) ([]browser.DialogEvent, []browser.DownloadEntry)
}

type BrowserRecordStopOptions struct {
	OutputPath string `json:"outputPath,omitempty"`
	Caption    string `json:"caption,omitempty"`
	Title      string `json:"title,omitempty"`
	Subtitle   string `json:"subtitle,omitempty"`
	ShowInChat *bool  `json:"showInChat,omitempty"`
}

type BrowserRecordStopResult struct {
	Path          string `json:"path"`
	MediaID       string `json:"mediaId,omitempty"`
	ShownInChat   bool   `json:"shownInChat"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	FPS           int    `json:"fps"`
	DurationMs    int64  `json:"durationMs"`
	RawDurationMs int64  `json:"rawDurationMs"`
	RawFrames     int    `json:"rawFrames"`
	OutputFrames  int    `json:"outputFrames"`
	Actions       int    `json:"actions"`
	SizeBytes     int64  `json:"sizeBytes"`
}

type BrowserRecordingBackend interface {
	BrowserRecordStart(ctx context.Context, threadID, tabID string, opts browser.RecordingOptions) (browser.RecordingInfo, error)
	BrowserRecordStop(ctx context.Context, threadID, workspaceRoot, tabID string, opts BrowserRecordStopOptions) (BrowserRecordStopResult, error)
}

var browserTools = []Tool{
	{
		Name:        "browser_open",
		Description: "Open or go to a URL in the embedded browser shown beside the chat. Reuses this thread's tab unless newTab. screenshot:true waits for the load and returns the page image.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"url":        {Type: "string"},
				"width":      {Type: "integer"},
				"height":     {Type: "integer"},
				"newTab":     {Type: "boolean"},
				"screenshot": {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"url"},
		},
	},
	{
		Name:        "browser_tabs",
		Description: "List this thread's open tabs.",
		InputSchema: ToolInputSchema{Type: "object"},
	},
	{
		Name:        "browser_navigate",
		Description: "Navigate the active browser tab (or tabId) to a URL.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"url":   {Type: "string"},
				"tabId": {Type: "string"},
			},
			Required: []string{"url"},
		},
	},
	{
		Name:        "browser_screenshot",
		Description: "Capture the viewport. grid:true adds a ruler. Zoom: region x,y,width,height (CSS px) + scale (max 4). marks [{x,y,label}] draws crosshairs to check aim. frames 2-12 + intervalMs returns one contact sheet for motion.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"grid":       {Type: "boolean"},
				"x":          {Type: "number"},
				"y":          {Type: "number"},
				"width":      {Type: "number"},
				"height":     {Type: "number"},
				"scale":      {Type: "number"},
				"format":     {Type: "string", Enum: []string{"jpeg", "png"}},
				"marks":      {Type: "array", Items: &PropertySchema{Type: "object"}},
				"frames":     {Type: "integer"},
				"intervalMs": {Type: "integer"},
				"tabId":      {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_snapshot",
		Description: "Inspect visible interactive DOM elements and <canvas> bounds with ref IDs (e1, c1, ...) and center coordinates.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"tabId": {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_click",
		Description: "Click an element by ref (from browser_snapshot), CSS selector, semantic locator ({kind:'role'|'text'|'label'|'placeholder'|'testId',...}), or (x, y). Set screenshot:true to also return the updated viewport image.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"x":          {Type: "number"},
				"y":          {Type: "number"},
				"ref":        {Type: "string"},
				"selector":   {Type: "string"},
				"locator":    {Type: "object"},
				"button":     {Type: "string", Enum: []string{"left", "middle", "right"}},
				"clickCount": {Type: "integer"},
				"modifiers":  {Type: "array", Items: &PropertySchema{Type: "string", Enum: []string{"ctrl", "shift", "alt", "meta"}}},
				"screenshot": {Type: "boolean"},
				"grid":       {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_drag",
		Description: "Smoothly drag from (fromX, fromY) to (toX, toY) with interpolated steps — ideal for 3D camera orbit/pan, sliders, or canvas drawing.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"fromX":      {Type: "number"},
				"fromY":      {Type: "number"},
				"toX":        {Type: "number"},
				"toY":        {Type: "number"},
				"button":     {Type: "string", Enum: []string{"left", "middle", "right"}},
				"steps":      {Type: "integer"},
				"durationMs": {Type: "integer"},
				"modifiers":  {Type: "array", Items: &PropertySchema{Type: "string", Enum: []string{"ctrl", "shift", "alt", "meta"}}},
				"screenshot": {Type: "boolean"},
				"grid":       {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"fromX", "fromY", "toX", "toY"},
		},
	},
	{
		Name:        "browser_move",
		Description: "Move the real mouse without clicking (hover, sweeps). (x,y) hovers; toX/toY moves along a path from x,y or the last pointer. down presses at start, up releases at end, so a held drag can span calls.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"x":          {Type: "number"},
				"y":          {Type: "number"},
				"toX":        {Type: "number"},
				"toY":        {Type: "number"},
				"steps":      {Type: "integer"},
				"durationMs": {Type: "integer"},
				"button":     {Type: "string", Enum: []string{"left", "middle", "right"}},
				"down":       {Type: "boolean"},
				"up":         {Type: "boolean"},
				"modifiers":  {Type: "array", Items: &PropertySchema{Type: "string", Enum: []string{"ctrl", "shift", "alt", "meta"}}},
				"screenshot": {Type: "boolean"},
				"grid":       {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_wheel",
		Description: "Scroll or zoom (mouse wheel) at viewport coordinates (x, y).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"screenshot": {Type: "boolean"},
				"x":          {Type: "number"},
				"y":          {Type: "number"},
				"deltaX":     {Type: "number"},
				"deltaY":     {Type: "number"},
				"modifiers":  {Type: "array", Items: &PropertySchema{Type: "string", Enum: []string{"ctrl", "shift", "alt", "meta"}}},
				"tabId":      {Type: "string"},
			},
			Required: []string{"x", "y", "deltaY"},
		},
	},
	{
		Name:        "browser_type",
		Description: "Type text into the focused element, or click ref/selector/locator first and type. Set append:false to clear first.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"text":       {Type: "string"},
				"ref":        {Type: "string"},
				"selector":   {Type: "string"},
				"locator":    {Type: "object"},
				"append":     {Type: "boolean"},
				"screenshot": {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"text"},
		},
	},
	{
		Name:        "browser_press",
		Description: "Press a keyboard key or shortcut (e.g. Escape, Enter, Delete, ArrowLeft, or 'z' with modifiers: ['ctrl']).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"key":        {Type: "string"},
				"modifiers":  {Type: "array", Items: &PropertySchema{Type: "string", Enum: []string{"ctrl", "shift", "alt", "meta"}}},
				"screenshot": {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"key"},
		},
	},
	{
		Name:        "browser_batch",
		Description: "Run <=100 steps [{action:'click'|'move'|'drag'|'wheel'|'scroll'|'type'|'press'|'wait'|'waitFor'|'eval'|'navigate'|'snapshot'}].",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"steps":      {Type: "array", Items: &PropertySchema{Type: "object"}},
				"timeoutMs":  {Type: "integer"},
				"snapshot":   {Type: "boolean"},
				"screenshot": {Type: "boolean"},
				"grid":       {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"steps"},
		},
	},
	{
		Name:        "browser_eval",
		Description: "Evaluate JavaScript in the page and return the JSON result. until:true polls until truthy. screenshot:true also returns the page image afterwards, saving a second call.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"screenshot": {Type: "boolean"},
				"expression": {Type: "string"},
				"until":      {Type: "boolean"},
				"timeoutMs":  {Type: "integer"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"expression"},
		},
	},
	{
		Name:        "browser_init_script",
		Description: "Register JS that runs on every page load so helpers survive reloads; also runs now unless runNow:false. Returns an identifier for remove.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"source": {Type: "string"},
				"runNow": {Type: "boolean"},
				"remove": {Type: "string"},
				"tabId":  {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_marks",
		Description: "Read spots the user marked in the browser (pins, boxes, notes, lines) in CSS px, with the DOM element and 3D objects under each.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"clear": {Type: "boolean"},
				"tabId": {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_console",
		Description: "Read recent browser console logs, uncaught JS exceptions, and failed network requests.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"clear": {Type: "boolean"},
				"tabId": {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_resize",
		Description: "Resize the browser viewport to explicit CSS pixel dimensions.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"screenshot": {Type: "boolean"},
				"width":      {Type: "integer"},
				"height":     {Type: "integer"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"width", "height"},
		},
	},
	{
		Name:        "browser_logs",
		Description: "Read console logs, exceptions and network activity with timings (query secrets redacted).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"includeConsole": {Type: "boolean"},
				"includeNetwork": {Type: "boolean"},
				"limit":          {Type: "integer"},
				"clear":          {Type: "boolean"},
				"tabId":          {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_wait",
		Description: "Wait for conditions (all/any): target/selector/locator state, text present/absent, url exact/glob, load (domcontentloaded/load/networkidle), or delay.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"screenshot": {Type: "boolean"},
				"mode":       {Type: "string", Enum: []string{"all", "any"}},
				"conditions": {Type: "array", Items: &PropertySchema{Type: "object"}},
				"timeoutMs":  {Type: "integer"},
				"tabId":      {Type: "string"},
			},
			Required: []string{"conditions"},
		},
	},
	{
		Name:        "browser_upload",
		Description: "Upload workspace files to an <input type=\"file\"> targeted by ref, selector, or locator.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"ref":      {Type: "string"},
				"selector": {Type: "string"},
				"locator":  {Type: "object"},
				"paths":    {Type: "array", Items: &PropertySchema{Type: "string"}},
				"tabId":    {Type: "string"},
			},
			Required: []string{"paths"},
		},
	},
	{
		Name:        "browser_run",
		Description: "Run a multi-step scripted JS flow with page (goto, locator, getByRole/Text/Label/Placeholder/TestId, waitFor*, evaluate, logs) and snapshot().",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"code":      {Type: "string"},
				"timeoutMs": {Type: "integer"},
				"tabId":     {Type: "string"},
			},
			Required: []string{"code"},
		},
	},
	{
		Name:        "browser_dialog",
		Description: "Configure JS dialog policy (auto, accept, dismiss, manual) or respond to a pending alert/confirm/prompt/beforeunload dialog.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"action": {Type: "string", Enum: []string{"accept", "dismiss"}},
				"text":   {Type: "string"},
				"mode":   {Type: "string", Enum: []string{"auto", "accept", "dismiss", "manual"}},
				"clear":  {Type: "boolean"},
				"tabId":  {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_downloads",
		Description: "List downloads captured in this thread's isolated download folder (with saved paths, states, and byte counts).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"clear": {Type: "boolean"},
				"tabId": {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_record_start",
		Description: "Start showcase MP4 recording (frame, backdrop, zoom, cursor, trim).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"background":   {Type: "string", Enum: []string{"night-dune", "dune", "silk", "twilight", "canyon", "sierra", "studio", "obsidian", "light"}},
				"frame":        {Type: "string", Enum: []string{"macos", "macos-light", "minimal", "none"}},
				"zoom":         {Type: "boolean"},
				"zoomScale":    {Type: "number"},
				"cursor":       {Type: "boolean"},
				"trimDeadTime": {Type: "boolean"},
				"fps":          {Type: "integer"},
				"width":        {Type: "integer"},
				"height":       {Type: "integer"},
				"quality":      {Type: "string", Enum: []string{"compact", "balanced", "high"}},
				"title":        {Type: "string"},
				"subtitle":     {Type: "string"},
				"captions":     {Type: "boolean"},
				"tabId":        {Type: "string"},
			},
		},
	},
	{
		Name:        "browser_record_stop",
		Description: "Stop recording, render showcase MP4, and post inline in chat.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"outputPath": {Type: "string"},
				"caption":    {Type: "string"},
				"title":      {Type: "string"},
				"subtitle":   {Type: "string"},
				"showInChat": {Type: "boolean"},
				"tabId":      {Type: "string"},
			},
		},
	},
}

var browserToolAcceptedKeys = map[string][]string{
	"browser_open":        {"height", "newTab", "screenshot", "tabId", "url", "width"},
	"browser_tabs":        {},
	"browser_navigate":    {"screenshot", "tabId", "url"},
	"browser_screenshot":  {"format", "frames", "grid", "height", "intervalMs", "marks", "scale", "tabId", "width", "x", "y"},
	"browser_snapshot":    {"tabId"},
	"browser_click":       {"button", "clickCount", "grid", "locator", "modifiers", "ref", "screenshot", "selector", "tabId", "x", "y"},
	"browser_drag":        {"button", "durationMs", "fromX", "fromY", "grid", "modifiers", "screenshot", "steps", "tabId", "toX", "toY"},
	"browser_move":        {"button", "down", "durationMs", "grid", "modifiers", "screenshot", "steps", "tabId", "toX", "toY", "up", "x", "y"},
	"browser_wheel":       {"screenshot", "deltaX", "deltaY", "modifiers", "tabId", "x", "y"},
	"browser_type":        {"append", "locator", "ref", "screenshot", "selector", "tabId", "text"},
	"browser_press":       {"key", "modifiers", "screenshot", "tabId"},
	"browser_batch":       {"grid", "screenshot", "snapshot", "steps", "tabId", "timeoutMs"},
	"browser_eval":        {"screenshot", "expression", "tabId", "timeoutMs", "until"},
	"browser_init_script": {"remove", "runNow", "source", "tabId"},
	"browser_marks":       {"clear", "tabId"},
	"browser_console":     {"clear", "tabId"},
	"browser_resize":      {"screenshot", "height", "tabId", "width"},
	"browser_logs":        {"clear", "includeConsole", "includeNetwork", "limit", "tabId"},
	"browser_wait":        {"screenshot", "conditions", "mode", "tabId", "timeoutMs"},
	"browser_upload":      {"locator", "paths", "ref", "selector", "tabId"},
	"browser_run":         {"code", "tabId", "timeoutMs"},
	"browser_dialog":      {"action", "clear", "mode", "tabId", "text"},
	"browser_downloads":    {"clear", "tabId"},
	"browser_record_start": {"background", "captions", "cursor", "fps", "frame", "height", "quality", "subtitle", "tabId", "title", "trimDeadTime", "width", "zoom", "zoomScale"},
	"browser_record_stop":  {"caption", "outputPath", "showInChat", "subtitle", "tabId", "title"},
}

func isBrowserTool(name string) bool {
	_, ok := browserToolAcceptedKeys[name]
	return ok
}

func executeBrowserTool(ctx context.Context, backend Backend, scope CallerScope, name string, rawArgs json.RawMessage) CallToolResult {
	bb, ok := backend.(BrowserBackend)
	if !ok || bb == nil {
		return toolError("embedded browser is not available")
	}

	switch name {
	case "browser_open":
		var args struct {
			URL    string `json:"url"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
			NewTab bool   `json:"newTab"`
			TabID  string `json:"tabId"`
			Shot   bool   `json:"screenshot"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.URL) == "" {
			return toolError("url is required")
		}
		finish := func(info browser.SessionInfo) CallToolResult {
			if args.Shot {
				return attachDrainedEvents(ctx, backend, scope.ThreadID, info.ID, pageScreenshot(ctx, bb, scope.ThreadID, info.ID, info))
			}
			return attachDrainedEvents(ctx, backend, scope.ThreadID, info.ID, toolSuccess(info))
		}
		if args.TabID != "" {
			info, err := bb.BrowserNavigate(ctx, scope.ThreadID, args.TabID, args.URL)
			if err != nil {
				return toolError(err.Error())
			}
			return finish(info)
		}
		if !args.NewTab {
			if tabs, err := bb.BrowserListTabs(ctx, scope.ThreadID); err == nil && len(tabs) > 0 {
				tabID := tabs[len(tabs)-1].ID
				if args.Width > 0 && args.Height > 0 {
					_, _ = bb.BrowserResize(ctx, scope.ThreadID, tabID, args.Width, args.Height)
				}
				info, navErr := bb.BrowserNavigate(ctx, scope.ThreadID, tabID, args.URL)
				if navErr == nil {
					return finish(info)
				}
			}
		}
		info, err := bb.BrowserOpen(ctx, scope.ThreadID, args.URL, args.Width, args.Height)
		if err != nil {
			return toolError(err.Error())
		}
		return finish(info)

	case "browser_tabs":
		tabs, err := bb.BrowserListTabs(ctx, scope.ThreadID)
		if err != nil {
			return toolError(err.Error())
		}
		if tabs == nil {
			tabs = []browser.SessionInfo{}
		}
		return toolSuccess(tabs)

	case "browser_navigate":
		var args struct {
			URL   string `json:"url"`
			TabID string `json:"tabId"`
			Shot  bool   `json:"screenshot"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		if strings.TrimSpace(args.URL) == "" {
			return toolError("url is required")
		}
		info, err := bb.BrowserNavigate(ctx, scope.ThreadID, args.TabID, args.URL)
		if err != nil {
			return toolError(err.Error())
		}
		if args.Shot {
			return attachDrainedEvents(ctx, backend, scope.ThreadID, info.ID, pageScreenshot(ctx, bb, scope.ThreadID, info.ID, info))
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, info.ID, toolSuccess(info))

	case "browser_screenshot":
		var args struct {
			Grid       bool              `json:"grid"`
			X          *float64          `json:"x"`
			Y          *float64          `json:"y"`
			Width      *float64          `json:"width"`
			Height     *float64          `json:"height"`
			Scale      float64           `json:"scale"`
			Format     string            `json:"format"`
			Marks      []browser.AimMark `json:"marks"`
			Frames     int               `json:"frames"`
			IntervalMs int               `json:"intervalMs"`
			TabID      string            `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if args.Frames == 1 || args.Frames < 0 || args.Frames > 12 {
			return toolError("frames must be between 2 and 12")
		}
		if args.IntervalMs < 0 || args.IntervalMs > 2000 {
			return toolError("intervalMs must be between 0 and 2000")
		}
		if len(args.Marks) > 20 {
			return toolError("at most 20 marks")
		}
		opts := BrowserScreenshotOptions{Grid: args.Grid, Scale: args.Scale, Format: args.Format, Marks: args.Marks, Frames: args.Frames, IntervalMs: args.IntervalMs}
		if args.Width != nil || args.Height != nil || args.X != nil || args.Y != nil {
			if args.Width == nil || args.Height == nil {
				return toolError("a zoomed screenshot needs width and height (x and y default to 0)")
			}
			clip := browser.ScreenshotClip{Width: *args.Width, Height: *args.Height}
			if args.X != nil {
				clip.X = *args.X
			}
			if args.Y != nil {
				clip.Y = *args.Y
			}
			opts.Clip = &clip
		}
		shot, err := bb.BrowserScreenshot(ctx, scope.ThreadID, args.TabID, opts)
		if err != nil {
			return toolError(err.Error())
		}
		metaBytes, _ := json.Marshal(shot)
		return attachDrainedEvents(ctx, backend, scope.ThreadID, shot.TabID, CallToolResult{
			Content: []ContentItem{
				{
					Type:     "image",
					Data:     shot.Base64Data,
					MimeType: screenshotMime(shot),
				},
				{
					Type: "text",
					Text: string(metaBytes),
				},
			},
		})

	case "browser_snapshot":
		var args struct {
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			_ = json.Unmarshal(rawArgs, &args)
		}
		snap, err := bb.BrowserSnapshot(ctx, scope.ThreadID, args.TabID)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(snap)

	case "browser_click":
		var args struct {
			X          *float64                `json:"x"`
			Y          *float64                `json:"y"`
			Ref        string                  `json:"ref"`
			Selector   string                  `json:"selector"`
			Locator    *browser.LocatorOptions `json:"locator"`
			Button     string                  `json:"button"`
			ClickCount int                     `json:"clickCount"`
			Modifiers  []string                `json:"modifiers"`
			Screenshot bool                    `json:"screenshot"`
			Grid       bool                    `json:"grid"`
			TabID      string                  `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		pt, err := bb.BrowserClick(ctx, scope.ThreadID, args.TabID, browser.ClickOptions{
			X:          args.X,
			Y:          args.Y,
			Ref:        args.Ref,
			Selector:   args.Selector,
			Locator:    args.Locator,
			Button:     args.Button,
			ClickCount: args.ClickCount,
			Modifiers:  args.Modifiers,
		})
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, pt.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, pt.TabID, args.Screenshot, args.Grid, pt))

	case "browser_drag":
		var args struct {
			FromX      float64  `json:"fromX"`
			FromY      float64  `json:"fromY"`
			ToX        float64  `json:"toX"`
			ToY        float64  `json:"toY"`
			Button     string   `json:"button"`
			Steps      int      `json:"steps"`
			DurationMs int      `json:"durationMs"`
			Modifiers  []string `json:"modifiers"`
			Screenshot bool     `json:"screenshot"`
			Grid       bool     `json:"grid"`
			TabID      string   `json:"tabId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		errs, err := bb.BrowserDrag(ctx, scope.ThreadID, args.TabID, browser.DragOptions{
			FromX:      args.FromX,
			FromY:      args.FromY,
			ToX:        args.ToX,
			ToY:        args.ToY,
			Button:     args.Button,
			Steps:      args.Steps,
			DurationMs: args.DurationMs,
			Modifiers:  args.Modifiers,
		})
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, args.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, args.TabID, args.Screenshot, args.Grid, BrowserActionResult{OK: true, Errors: errs}))

	case "browser_move":
		var args struct {
			X          *float64 `json:"x"`
			Y          *float64 `json:"y"`
			ToX        *float64 `json:"toX"`
			ToY        *float64 `json:"toY"`
			Steps      int      `json:"steps"`
			DurationMs int      `json:"durationMs"`
			Button     string   `json:"button"`
			Down       bool     `json:"down"`
			Up         bool     `json:"up"`
			Modifiers  []string `json:"modifiers"`
			Screenshot bool     `json:"screenshot"`
			Grid       bool     `json:"grid"`
			TabID      string   `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		res, err := bb.BrowserMove(ctx, scope.ThreadID, args.TabID, browser.MoveOptions{
			X:          args.X,
			Y:          args.Y,
			ToX:        args.ToX,
			ToY:        args.ToY,
			Steps:      args.Steps,
			DurationMs: args.DurationMs,
			Button:     args.Button,
			Down:       args.Down,
			Up:         args.Up,
			Modifiers:  args.Modifiers,
		})
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, res.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, res.TabID, args.Screenshot, args.Grid, res))

	case "browser_wheel":
		var args struct {
			X         float64  `json:"x"`
			Y         float64  `json:"y"`
			DeltaX    float64  `json:"deltaX"`
			DeltaY    float64  `json:"deltaY"`
			Modifiers []string `json:"modifiers"`
			TabID     string   `json:"tabId"`
			Shot      bool     `json:"screenshot"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		if err := bb.BrowserWheel(ctx, scope.ThreadID, args.TabID, args.X, args.Y, args.DeltaX, args.DeltaY, args.Modifiers); err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, args.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, args.TabID, args.Shot, false, map[string]any{"ok": true}))

	case "browser_type":
		var args struct {
			Text       string                  `json:"text"`
			Ref        string                  `json:"ref"`
			Selector   string                  `json:"selector"`
			Locator    *browser.LocatorOptions `json:"locator"`
			Append     *bool                   `json:"append"`
			Screenshot bool                    `json:"screenshot"`
			TabID      string                  `json:"tabId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		appendMode := args.Append == nil || *args.Append
		var errs []browser.ConsoleEntry
		var err error
		if args.Locator != nil || !appendMode {
			if ab, ok := bb.(BrowserAutomationBackend); ok {
				errs, err = ab.BrowserTypeWithLocator(ctx, scope.ThreadID, args.TabID, args.Text, args.Ref, args.Selector, args.Locator, appendMode)
			} else {
				errs, err = bb.BrowserType(ctx, scope.ThreadID, args.TabID, args.Text, args.Ref, args.Selector)
			}
		} else {
			errs, err = bb.BrowserType(ctx, scope.ThreadID, args.TabID, args.Text, args.Ref, args.Selector)
		}
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, args.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, args.TabID, args.Screenshot, false, BrowserActionResult{OK: true, Errors: errs}))

	case "browser_press":
		var args struct {
			Key        string   `json:"key"`
			Modifiers  []string `json:"modifiers"`
			Screenshot bool     `json:"screenshot"`
			TabID      string   `json:"tabId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		errs, err := bb.BrowserPress(ctx, scope.ThreadID, args.TabID, args.Key, args.Modifiers)
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, args.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, args.TabID, args.Screenshot, false, BrowserActionResult{OK: true, Errors: errs}))

	case "browser_batch":
		var args struct {
			Steps      []browser.BatchStep `json:"steps"`
			TimeoutMs  int                 `json:"timeoutMs"`
			Snapshot   bool                `json:"snapshot"`
			Screenshot bool                `json:"screenshot"`
			Grid       bool                `json:"grid"`
			TabID      string              `json:"tabId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		if len(args.Steps) == 0 {
			return toolError("steps must not be empty")
		}
		if len(args.Steps) > maxBatchSteps {
			return toolError(fmt.Sprintf("maximum %d steps per batch", maxBatchSteps))
		}
		res, errs, err := bb.BrowserBatch(ctx, scope.ThreadID, args.TabID, args.Steps, args.TimeoutMs)
		if err != nil {
			return toolError(err.Error())
		}
		if args.Snapshot && res.LastSnapshot == nil {
			if snap, snapErr := bb.BrowserSnapshot(ctx, scope.ThreadID, res.TabID); snapErr == nil {
				res.LastSnapshot = &snap
			}
		}
		payload := struct {
			browser.BatchResult
			Errors []browser.ConsoleEntry `json:"errors,omitempty"`
		}{BatchResult: res, Errors: errs}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, res.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, res.TabID, args.Screenshot, args.Grid, payload))

	case "browser_eval":
		var args struct {
			Expression string `json:"expression"`
			Until      bool   `json:"until"`
			TimeoutMs  int    `json:"timeoutMs"`
			TabID      string `json:"tabId"`
			Shot       bool   `json:"screenshot"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		val, err := bb.BrowserEval(ctx, scope.ThreadID, args.TabID, args.Expression, BrowserEvalOptions{TimeoutMs: args.TimeoutMs, Until: args.Until})
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, args.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, args.TabID, args.Shot, false, map[string]any{"result": val}))

	case "browser_init_script":
		var args struct {
			Source string `json:"source"`
			RunNow *bool  `json:"runNow"`
			Remove string `json:"remove"`
			TabID  string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.Remove) != "" {
			if err := bb.BrowserRemoveInitScript(ctx, scope.ThreadID, args.TabID, strings.TrimSpace(args.Remove)); err != nil {
				return toolError(err.Error())
			}
			return toolSuccess(map[string]any{"ok": true, "removed": strings.TrimSpace(args.Remove)})
		}
		if strings.TrimSpace(args.Source) == "" {
			return toolError("source is required (or remove:<identifier>)")
		}
		runNow := args.RunNow == nil || *args.RunNow
		identifier, err := bb.BrowserAddInitScript(ctx, scope.ThreadID, args.TabID, args.Source, runNow)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]any{"ok": true, "identifier": identifier})

	case "browser_marks":
		var args struct {
			Clear bool   `json:"clear"`
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		marks, err := bb.BrowserMarks(ctx, scope.ThreadID, args.TabID, args.Clear)
		if err != nil {
			return toolError(err.Error())
		}
		if marks == nil {
			marks = []browser.MarkTarget{}
		}
		return toolSuccess(map[string]any{"marks": marks, "count": len(marks)})

	case "browser_console":
		var args struct {
			Clear bool   `json:"clear"`
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			_ = json.Unmarshal(rawArgs, &args)
		}
		entries, err := bb.BrowserConsole(ctx, scope.ThreadID, args.TabID, args.Clear)
		if err != nil {
			return toolError(err.Error())
		}
		if entries == nil {
			entries = []browser.ConsoleEntry{}
		}
		return toolSuccess(entries)

	case "browser_resize":
		var args struct {
			Width  int    `json:"width"`
			Height int    `json:"height"`
			TabID  string `json:"tabId"`
			Shot   bool   `json:"screenshot"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		info, err := bb.BrowserResize(ctx, scope.ThreadID, args.TabID, args.Width, args.Height)
		if err != nil {
			return toolError(err.Error())
		}
		return withOptionalScreenshot(ctx, bb, scope.ThreadID, args.TabID, args.Shot, false, info)

	case "browser_logs":
		ab, ok := bb.(BrowserAutomationBackend)
		if !ok {
			return toolError("browser_logs is not supported by this backend")
		}
		var args struct {
			IncludeConsole *bool  `json:"includeConsole"`
			IncludeNetwork *bool  `json:"includeNetwork"`
			Limit          int    `json:"limit"`
			Clear          bool   `json:"clear"`
			TabID          string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		res, err := ab.BrowserLogs(ctx, scope.ThreadID, args.TabID, browser.LogsOptions{
			IncludeConsole: args.IncludeConsole,
			IncludeNetwork: args.IncludeNetwork,
			Limit:          args.Limit,
			Clear:          args.Clear,
		})
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "browser_wait":
		ab, ok := bb.(BrowserAutomationBackend)
		if !ok {
			return toolError("browser_wait is not supported by this backend")
		}
		var args struct {
			Mode       string                  `json:"mode"`
			Conditions []browser.WaitCondition `json:"conditions"`
			TimeoutMs  int                     `json:"timeoutMs"`
			TabID      string                  `json:"tabId"`
			Shot       bool                    `json:"screenshot"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		res, err := ab.BrowserWait(ctx, scope.ThreadID, args.TabID, browser.WaitOptions{
			Mode:       args.Mode,
			Conditions: args.Conditions,
			TimeoutMs:  args.TimeoutMs,
		})
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, res.TabID, withOptionalScreenshot(ctx, bb, scope.ThreadID, res.TabID, args.Shot, false, res))

	case "browser_upload":
		ab, ok := bb.(BrowserAutomationBackend)
		if !ok {
			return toolError("browser_upload is not supported by this backend")
		}
		var args struct {
			Ref      string                  `json:"ref"`
			Selector string                  `json:"selector"`
			Locator  *browser.LocatorOptions `json:"locator"`
			Paths    []string                `json:"paths"`
			TabID    string                  `json:"tabId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		res, err := ab.BrowserUpload(ctx, scope.ThreadID, scope.Cwd, args.TabID, browser.UploadOptions{
			Ref:      args.Ref,
			Selector: args.Selector,
			Locator:  args.Locator,
			Paths:    args.Paths,
		})
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "browser_run":
		ab, ok := bb.(BrowserAutomationBackend)
		if !ok {
			return toolError("browser_run is not supported by this backend")
		}
		var args struct {
			Code      string `json:"code"`
			TimeoutMs int    `json:"timeoutMs"`
			TabID     string `json:"tabId"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
		res, err := ab.BrowserRun(ctx, scope.ThreadID, scope.Cwd, args.TabID, args.Code, args.TimeoutMs)
		if err != nil {
			return toolError(err.Error())
		}
		return attachDrainedEvents(ctx, backend, scope.ThreadID, res.TabID, toolSuccess(res))

	case "browser_dialog":
		db, ok := bb.(BrowserDialogDownloadBackend)
		if !ok {
			return toolError("browser_dialog is not supported by this backend")
		}
		var args browser.DialogOptions
		var meta struct {
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
			_ = json.Unmarshal(rawArgs, &meta)
		}
		status, err := db.BrowserDialog(ctx, scope.ThreadID, meta.TabID, args)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(status)

	case "browser_downloads":
		db, ok := bb.(BrowserDialogDownloadBackend)
		if !ok {
			return toolError("browser_downloads is not supported by this backend")
		}
		var args struct {
			Clear bool   `json:"clear"`
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		res, err := db.BrowserDownloads(ctx, scope.ThreadID, args.TabID, args.Clear)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "browser_record_start":
		rb, ok := bb.(BrowserRecordingBackend)
		if !ok {
			return toolError("browser_record_start is not supported by this backend")
		}
		var args browser.RecordingOptions
		var meta struct {
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
			_ = json.Unmarshal(rawArgs, &meta)
		}
		info, err := rb.BrowserRecordStart(ctx, scope.ThreadID, meta.TabID, args)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(info)

	case "browser_record_stop":
		rb, ok := bb.(BrowserRecordingBackend)
		if !ok {
			return toolError("browser_record_stop is not supported by this backend")
		}
		var args BrowserRecordStopOptions
		var meta struct {
			TabID string `json:"tabId"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
			_ = json.Unmarshal(rawArgs, &meta)
		}
		res, err := rb.BrowserRecordStop(ctx, scope.ThreadID, scope.Cwd, meta.TabID, args)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	default:
		return toolError(fmt.Sprintf("unknown browser tool %q", name))
	}
}

func attachDrainedEvents(ctx context.Context, backend Backend, threadID, tabID string, res CallToolResult) CallToolResult {
	if res.IsError {
		return res
	}
	db, ok := backend.(BrowserDialogDownloadBackend)
	if !ok || db == nil {
		return res
	}
	dialogs, downloads := db.BrowserDrainEvents(ctx, threadID, tabID)
	if len(dialogs) == 0 && len(downloads) == 0 {
		return res
	}
	for i := len(res.Content) - 1; i >= 0; i-- {
		if res.Content[i].Type != "text" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(res.Content[i].Text), &obj); err != nil || obj == nil {
			continue
		}
		if len(dialogs) > 0 {
			obj["dialogs"] = dialogs
		}
		if len(downloads) > 0 {
			obj["downloads"] = downloads
		}
		if updated, err := json.Marshal(obj); err == nil {
			res.Content[i].Text = string(updated)
		}
		break
	}
	return res
}

func withOptionalScreenshot(ctx context.Context, bb BrowserBackend, threadID, tabID string, wantShot, grid bool, data any) CallToolResult {
	b, err := json.Marshal(data)
	if err != nil {
		return toolError(fmt.Sprintf("failed to serialize response: %v", err))
	}
	if !wantShot {
		return CallToolResult{Content: []ContentItem{{Type: "text", Text: string(b)}}}
	}
	shot, shotErr := bb.BrowserScreenshot(ctx, threadID, tabID, BrowserScreenshotOptions{Grid: grid})
	if shotErr != nil {
		return CallToolResult{Content: []ContentItem{{Type: "text", Text: string(b)}}}
	}
	return CallToolResult{
		Content: []ContentItem{
			{Type: "image", Data: shot.Base64Data, MimeType: screenshotMime(shot)},
			{Type: "text", Text: string(b)},
		},
	}
}

func screenshotMime(shot BrowserScreenshotResult) string {
	if shot.MimeType != "" {
		return shot.MimeType
	}
	return "image/jpeg"
}
