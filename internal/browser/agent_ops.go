package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxConsoleEntries = 200

func (t *tab) appendConsole(entry ConsoleEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(entry.Text) > 2000 {
		entry.Text = entry.Text[:2000] + "…"
	}
	t.consoleLogs = append(t.consoleLogs, entry)
	if len(t.consoleLogs) > maxConsoleEntries {
		trim := len(t.consoleLogs) - maxConsoleEntries
		t.consoleLogs = t.consoleLogs[trim:]
		t.droppedConsole += trim
		t.consoleCursor -= trim
		if t.consoleCursor < 0 {
			t.consoleCursor = 0
		}
	}
}

// DrainNewErrors returns up to 5 new error/exception/network entries since the
// previous drain, keeping MCP tool responses compact while surfacing failures.
func (m *Manager) DrainNewErrors(id string) []ConsoleEntry {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.consoleCursor >= len(t.consoleLogs) {
		return nil
	}
	var out []ConsoleEntry
	for i := t.consoleCursor; i < len(t.consoleLogs); i++ {
		e := t.consoleLogs[i]
		if e.Level == "error" || e.Level == "exception" || e.Level == "network" {
			if len(e.Text) > 200 {
				e.Text = e.Text[:200] + "…"
			}
			out = append(out, e)
			if len(out) >= 5 {
				break
			}
		}
	}
	t.consoleCursor = len(t.consoleLogs)
	return out
}

func (m *Manager) broadcastAgentAction(t *tab, action AgentAction) {
	if t == nil {
		return
	}
	if action.Timestamp == 0 {
		action.Timestamp = time.Now().UnixMilli()
	}
	actCopy := action
	t.mu.RLock()
	rec := t.recorder
	url, w, h := t.url, t.width, t.height
	t.mu.RUnlock()
	if rec != nil {
		rec.recordAction(actCopy, url, w, h)
	}
	t.sendEvent(tabEvent{agentAction: &actCopy})
}

func matchesThreadScope(tabThreadID, threadID string) bool {
	if threadID == "" {
		return true
	}
	if tabThreadID == threadID {
		return true
	}
	return strings.HasPrefix(tabThreadID, threadID+":")
}

// ListTabs returns active tabs scoped to threadID (matching exact threadID or "threadID:*").
// If threadID is empty, returns all tabs.
func (m *Manager) ListTabs(threadID string) []SessionInfo {
	m.mu.Lock()
	out := make([]SessionInfo, 0, len(m.tabs))
	for _, t := range m.tabs {
		if matchesThreadScope(t.threadID, threadID) {
			out = append(out, t.info())
		}
	}
	m.mu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// ResolveTabID finds an existing tab matching tabID (if given) or the most recently created tab for threadID.
func (m *Manager) ResolveTabID(threadID, tabID string) (string, error) {
	id, err := m.resolveTabID(threadID, tabID)
	if err == nil {
		m.MarkAgentActivity(id)
	}
	return id, err
}

func (m *Manager) resolveTabID(threadID, tabID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if tabID != "" {
		if _, ok := m.tabs[tabID]; ok {
			return tabID, nil
		}
		return "", ErrTabNotFound
	}

	var matched []string
	for id, t := range m.tabs {
		if matchesThreadScope(t.threadID, threadID) {
			matched = append(matched, id)
		}
	}
	if len(matched) == 0 {
		return "", ErrTabNotFound
	}
	sort.Strings(matched)
	return matched[len(matched)-1], nil
}

// GetTabInfo returns SessionInfo for a specific tab ID.
func (m *Manager) GetTabInfo(id string) (SessionInfo, bool) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return SessionInfo{}, false
	}
	return t.info(), true
}

// ConsoleLogs returns recent console/exception/network log entries for a tab.
func (m *Manager) ConsoleLogs(id string, clear bool) ([]ConsoleEntry, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return nil, ErrTabNotFound
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]ConsoleEntry, len(t.consoleLogs))
	copy(out, t.consoleLogs)
	if clear {
		t.consoleLogs = nil
	}
	return out, nil
}

// Evaluate executes a JavaScript expression in the tab's main world and returns the JSON-serializable result.
func (m *Manager) Evaluate(ctx context.Context, id, expression string) (any, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return nil, err
	}

	var evalRes struct {
		Result struct {
			Type        string `json:"type"`
			Subtype     string `json:"subtype"`
			Value       any    `json:"value"`
			Description string `json:"description"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}

	if err := cdp.Call(ctx, t.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  true,
		"returnByValue": true,
	}, &evalRes); err != nil {
		return nil, err
	}

	if evalRes.ExceptionDetails != nil {
		msg := strings.TrimSpace(evalRes.ExceptionDetails.Exception.Description)
		if msg == "" {
			msg = strings.TrimSpace(evalRes.ExceptionDetails.Text)
		}
		if msg == "" {
			msg = "JavaScript evaluation threw an exception"
		}
		return nil, fmt.Errorf("%s", msg)
	}

	if evalRes.Result.Value != nil {
		return evalRes.Result.Value, nil
	}
	if evalRes.Result.Type == "undefined" {
		return nil, nil
	}
	if evalRes.Result.Description != "" {
		return evalRes.Result.Description, nil
	}
	return nil, nil
}

// SnapshotElement describes a visible interactive DOM element or canvas with its ref ID and center coordinates.
type SnapshotElement struct {
	Ref         string  `json:"ref"`
	Tag         string  `json:"tag"`
	Role        string  `json:"role,omitempty"`
	Text        string  `json:"text,omitempty"`
	Value       string  `json:"value,omitempty"`
	Placeholder string  `json:"placeholder,omitempty"`
	TestID      string  `json:"testId,omitempty"`
	Disabled    bool    `json:"disabled,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
}

// SnapshotResult summarizes the current page DOM for an agent.
type SnapshotResult struct {
	TabID    string              `json:"tabId"`
	URL      string              `json:"url"`
	Title    string              `json:"title"`
	Width    int                 `json:"width"`
	Height   int                 `json:"height"`
	Canvases []SnapshotElement   `json:"canvases,omitempty"`
	Elements []SnapshotElement   `json:"elements"`
	Bridges  map[string][]string `json:"bridges,omitempty"`
	Text     string              `json:"text,omitempty"`
}

const snapshotJS = `(() => {
	const refs = (window.__orchRefs = Object.create(null));
	let seq = 0;
	const vw = window.innerWidth || document.documentElement.clientWidth || 0;
	const vh = window.innerHeight || document.documentElement.clientHeight || 0;

	const isVisible = (el) => {
		const r = el.getBoundingClientRect();
		if (r.width < 2 || r.height < 2) return false;
		if (r.bottom < 0 || r.right < 0 || r.top > vh || r.left > vw) return false;
		const st = getComputedStyle(el);
		if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
		return true;
	};

	const collectDeep = (root, out = []) => {
		if (!root) return out;
		const walk = (node) => {
			if (!node) return;
			if (node.nodeType === 1) {
				out.push(node);
				if (node.shadowRoot) walk(node.shadowRoot);
			}
			const children = node.children || node.childNodes;
			if (children) {
				for (let i = 0; i < children.length; i++) {
					if (children[i].nodeType === 1) walk(children[i]);
				}
			}
		};
		walk(root);
		return out;
	};

	const labelFor = (el) => {
		let raw = el.getAttribute('aria-label') || '';
		if (!raw && el.id) {
			const lbl = document.querySelector('label[for="' + CSS.escape(el.id) + '"]');
			if (lbl) raw = lbl.innerText || lbl.textContent || '';
		}
		if (!raw && el.closest) {
			const parentLbl = el.closest('label');
			if (parentLbl) raw = parentLbl.innerText || parentLbl.textContent || '';
		}
		if (!raw) {
			raw = el.getAttribute('title') || el.getAttribute('placeholder') || el.innerText || el.textContent || '';
		}
		return raw.replace(/\s+/g, ' ').trim().slice(0, 80);
	};

	const allDeep = collectDeep(document.documentElement);
	const canvases = [];
	for (const c of allDeep) {
		if (c.tagName.toLowerCase() !== 'canvas' || !isVisible(c)) continue;
		const r = c.getBoundingClientRect();
		const ref = 'c' + (++seq);
		refs[ref] = c;
		canvases.push({
			ref,
			tag: 'canvas',
			text: c.getAttribute('aria-label') || c.id || c.className?.toString().slice(0, 40) || 'canvas',
			x: Math.round(r.left + r.width / 2),
			y: Math.round(r.top + r.height / 2),
			width: Math.round(r.width),
			height: Math.round(r.height),
		});
	}

	const interactiveSelector = 'a[href], button, input, select, textarea, [role="button"], [role="tab"], [role="menuitem"], [role="checkbox"], [role="switch"], [role="slider"], [role="link"], [role="textbox"], [contenteditable="true"], [tabindex]:not([tabindex="-1"])';
	const elements = [];
	const seen = new Set();
	for (const el of allDeep) {
		if (elements.length >= 160) break;
		if (seen.has(el)) continue;
		let isInteractive = false;
		try { isInteractive = el.matches(interactiveSelector); } catch (_) {}
		if (!isInteractive || !isVisible(el)) continue;
		seen.add(el);
		const r = el.getBoundingClientRect();
		const ref = 'e' + (++seq);
		refs[ref] = el;
		const placeholder = el.getAttribute('placeholder') || '';
		const testId = el.getAttribute('data-testid') || '';
		const disabled = Boolean(el.disabled) || el.getAttribute('aria-disabled') === 'true';
		const item = {
			ref,
			tag: el.tagName.toLowerCase(),
			role: el.getAttribute('role') || el.getAttribute('type') || undefined,
			text: labelFor(el) || undefined,
			placeholder: placeholder ? placeholder.slice(0, 60) : undefined,
			testId: testId ? testId.slice(0, 60) : undefined,
			disabled: disabled || undefined,
			x: Math.round(r.left + r.width / 2),
			y: Math.round(r.top + r.height / 2),
			width: Math.round(r.width),
			height: Math.round(r.height),
		};
		if ('value' in el && typeof el.value === 'string' && el.value.length > 0 && el.type !== 'password') {
			item.value = el.value.slice(0, 80);
		}
		elements.push(item);
	}

	const discoverBridges = () => {
		const candidates = [
			['window.__ORCHESTRATOR_BRIDGE__', window.__ORCHESTRATOR_BRIDGE__],
			['window.__APP_BRIDGE__', window.__APP_BRIDGE__],
			['window.planner.agent', window.planner && window.planner.agent],
			['window.__orchestrator3d', window.__orchestrator3d && window.__orchestrator3d.ready && window.__orchestrator3d.ready() ? window.__orchestrator3d : null],
		];
		const out = {};
		let count = 0;
		for (const [name, obj] of candidates) {
			if (!obj || typeof obj !== 'object') continue;
			const keys = new Set(Object.keys(obj));
			const proto = Object.getPrototypeOf(obj);
			if (proto && proto !== Object.prototype) {
				for (const k of Object.getOwnPropertyNames(proto)) {
					if (k !== 'constructor') keys.add(k);
				}
			}
			const list = Array.from(keys).slice(0, 30);
			if (list.length > 0) {
				out[name] = list;
				count++;
			}
		}
		return count > 0 ? out : undefined;
	};

	const bodyText = (document.body?.innerText || '').replace(/\s+/g, ' ').trim().slice(0, 1200);
	return {
		url: location.href,
		title: document.title || '',
		width: vw,
		height: vh,
		canvases,
		elements,
		bridges: discoverBridges(),
		text: bodyText,
	};
})()`

// Snapshot inspects the current page's visible interactive elements and canvases,
// assigning ref IDs ("e1", "c1", ...) that can be passed to Click/TypeText.
func (m *Manager) Snapshot(ctx context.Context, id string) (SnapshotResult, error) {
	raw, err := m.Evaluate(ctx, id, snapshotJS)
	if err != nil {
		return SnapshotResult{}, err
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return SnapshotResult{}, err
	}
	var res SnapshotResult
	if err := json.Unmarshal(b, &res); err != nil {
		return SnapshotResult{}, err
	}
	res.TabID = id
	return res, nil
}

func (m *Manager) resolveElementCenter(ctx context.Context, id, ref, selector string) (float64, float64, string, error) {
	var expr string
	if ref != "" {
		refJSON, _ := json.Marshal(ref)
		expr = fmt.Sprintf(`(() => {
			const el = window.__orchRefs && window.__orchRefs[%s];
			if (!el || !el.isConnected) return { error: 'element ref not found; call browser_snapshot again' };
			el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
			const r = el.getBoundingClientRect();
			return { x: r.left + r.width / 2, y: r.top + r.height / 2, label: (el.getAttribute('aria-label') || el.innerText || el.tagName || '').trim().slice(0, 40) };
		})()`, string(refJSON))
	} else {
		selJSON, _ := json.Marshal(selector)
		expr = fmt.Sprintf(`(() => {
			const el = document.querySelector(%s);
			if (!el) return { error: 'selector not found: ' + %s };
			el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
			const r = el.getBoundingClientRect();
			return { x: r.left + r.width / 2, y: r.top + r.height / 2, label: (el.getAttribute('aria-label') || el.innerText || el.tagName || '').trim().slice(0, 40) };
		})()`, string(selJSON), string(selJSON))
	}

	raw, err := m.Evaluate(ctx, id, expr)
	if err != nil {
		return 0, 0, "", err
	}
	b, _ := json.Marshal(raw)
	var out struct {
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
		Label string  `json:"label"`
		Error string  `json:"error"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return 0, 0, "", err
	}
	if out.Error != "" {
		return 0, 0, "", fmt.Errorf("%s", out.Error)
	}
	return out.X, out.Y, out.Label, nil
}

// ParseModifiers converts modifier names ("ctrl", "control", "shift", "alt", "meta", "cmd") to CDP bitmask.
func ParseModifiers(mods []string) int {
	mask := 0
	for _, m := range mods {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "alt", "option":
			mask |= 1
		case "ctrl", "control":
			mask |= 2
		case "meta", "cmd", "command", "super":
			mask |= 4
		case "shift":
			mask |= 8
		}
	}
	return mask
}

func buttonBit(button string) (string, int) {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "right":
		return "right", 2
	case "middle":
		return "middle", 4
	default:
		return "left", 1
	}
}

// ClickOptions configures an agent click.
type ClickOptions struct {
	X          *float64
	Y          *float64
	Ref        string
	Selector   string
	Locator    *LocatorOptions
	Button     string
	ClickCount int
	Modifiers  []string
}

// Click moves the pointer and performs a click (or double/triple click) with live cursor feedback.
func (m *Manager) Click(ctx context.Context, id string, opts ClickOptions) (float64, float64, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return 0, 0, ErrTabNotFound
	}

	var x, y float64
	label := ""
	if opts.Ref != "" || opts.Selector != "" || opts.Locator != nil {
		var err error
		x, y, label, err = m.resolveTargetCenter(ctx, id, opts.Ref, opts.Selector, opts.Locator)
		if err != nil {
			return 0, 0, err
		}
	} else if opts.X != nil && opts.Y != nil {
		x, y = *opts.X, *opts.Y
	} else {
		return 0, 0, fmt.Errorf("click requires either (x, y), ref, selector, or locator")
	}

	btn, btnMask := buttonBit(opts.Button)
	clicks := opts.ClickCount
	if clicks <= 0 {
		clicks = 1
	}
	if clicks > 3 {
		clicks = 3
	}
	mods := ParseModifiers(opts.Modifiers)

	actionLabel := fmt.Sprintf("Click (%d, %d)", int(math.Round(x)), int(math.Round(y)))
	if label != "" {
		actionLabel = fmt.Sprintf("Click %q", label)
	}
	m.broadcastAgentAction(t, AgentAction{
		Kind:   "click",
		X:      x,
		Y:      y,
		Button: btn,
		Label:  actionLabel,
	})

	_ = m.DispatchMouse(ctx, id, MouseEvent{
		Type:      "mouseMoved",
		X:         x,
		Y:         y,
		Button:    "none",
		Buttons:   0,
		Modifiers: mods,
	})
	for i := 1; i <= clicks; i++ {
		if err := m.DispatchMouse(ctx, id, MouseEvent{
			Type:       "mousePressed",
			X:          x,
			Y:          y,
			Button:     btn,
			Buttons:    btnMask,
			ClickCount: i,
			Modifiers:  mods,
		}); err != nil {
			return x, y, err
		}
		time.Sleep(25 * time.Millisecond)
		if err := m.DispatchMouse(ctx, id, MouseEvent{
			Type:       "mouseReleased",
			X:          x,
			Y:          y,
			Button:     btn,
			Buttons:    0,
			ClickCount: i,
			Modifiers:  mods,
		}); err != nil {
			return x, y, err
		}
		if i < clicks {
			time.Sleep(35 * time.Millisecond)
		}
	}
	storePointer(id, pointerState{x: x, y: y, known: true})
	return x, y, nil
}

// DragOptions configures a smooth interpolated drag (essential for 3D orbit/pan and canvas drawing).
type DragOptions struct {
	FromX      float64
	FromY      float64
	ToX        float64
	ToY        float64
	Button     string
	Steps      int
	DurationMs int
	Modifiers  []string
}

// Drag performs a smooth interpolated mouse drag from (FromX, FromY) to (ToX, ToY).
func (m *Manager) Drag(ctx context.Context, id string, opts DragOptions) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return ErrTabNotFound
	}

	btn, btnMask := buttonBit(opts.Button)
	mods := ParseModifiers(opts.Modifiers)
	steps := opts.Steps
	if steps <= 0 {
		steps = 14
	}
	if steps > 60 {
		steps = 60
	}
	durMs := opts.DurationMs
	if durMs <= 0 {
		durMs = 260
	}
	if durMs > 3000 {
		durMs = 3000
	}
	stepDelay := time.Duration(durMs/steps) * time.Millisecond

	label := fmt.Sprintf("Drag (%d,%d) → (%d,%d)", int(math.Round(opts.FromX)), int(math.Round(opts.FromY)), int(math.Round(opts.ToX)), int(math.Round(opts.ToY)))
	m.broadcastAgentAction(t, AgentAction{
		Kind:   "drag_start",
		X:      opts.FromX,
		Y:      opts.FromY,
		ToX:    opts.ToX,
		ToY:    opts.ToY,
		Button: btn,
		Label:  label,
	})

	_ = m.DispatchMouse(ctx, id, MouseEvent{
		Type:      "mouseMoved",
		X:         opts.FromX,
		Y:         opts.FromY,
		Button:    "none",
		Buttons:   0,
		Modifiers: mods,
	})
	if err := m.DispatchMouse(ctx, id, MouseEvent{
		Type:       "mousePressed",
		X:          opts.FromX,
		Y:          opts.FromY,
		Button:     btn,
		Buttons:    btnMask,
		ClickCount: 1,
		Modifiers:  mods,
	}); err != nil {
		return err
	}

	for i := 1; i <= steps; i++ {
		select {
		case <-ctx.Done():
			_ = m.DispatchMouse(context.Background(), id, MouseEvent{
				Type:       "mouseReleased",
				X:          opts.ToX,
				Y:          opts.ToY,
				Button:     btn,
				Buttons:    0,
				ClickCount: 1,
				Modifiers:  mods,
			})
			return ctx.Err()
		default:
		}
		frac := float64(i) / float64(steps)
		cx := opts.FromX + (opts.ToX-opts.FromX)*frac
		cy := opts.FromY + (opts.ToY-opts.FromY)*frac
		_ = m.DispatchMouse(ctx, id, MouseEvent{
			Type:      "mouseMoved",
			X:         cx,
			Y:         cy,
			Button:    btn,
			Buttons:   btnMask,
			Modifiers: mods,
		})
		m.broadcastAgentAction(t, AgentAction{
			Kind:   "drag_move",
			X:      cx,
			Y:      cy,
			ToX:    opts.ToX,
			ToY:    opts.ToY,
			Button: btn,
			Label:  label,
		})
		if stepDelay > 0 {
			time.Sleep(stepDelay)
		}
	}

	m.broadcastAgentAction(t, AgentAction{
		Kind:   "drag_end",
		X:      opts.ToX,
		Y:      opts.ToY,
		Button: btn,
		Label:  label,
	})
	storePointer(id, pointerState{x: opts.ToX, y: opts.ToY, known: true})
	return m.DispatchMouse(ctx, id, MouseEvent{
		Type:       "mouseReleased",
		X:          opts.ToX,
		Y:          opts.ToY,
		Button:     btn,
		Buttons:    0,
		ClickCount: 1,
		Modifiers:  mods,
	})
}

// Wheel dispatches a mouse wheel scroll/zoom event at (x, y).
func (m *Manager) Wheel(ctx context.Context, id string, x, y, deltaX, deltaY float64, modifiers []string) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return ErrTabNotFound
	}
	m.broadcastAgentAction(t, AgentAction{
		Kind:  "wheel",
		X:     x,
		Y:     y,
		Label: fmt.Sprintf("Scroll (%.0f, %.0f)", deltaX, deltaY),
	})
	prev := loadPointer(id)
	storePointer(id, pointerState{x: x, y: y, known: true, button: prev.button, mask: prev.mask})
	return m.DispatchMouse(ctx, id, MouseEvent{
		Type:      "mouseWheel",
		X:         x,
		Y:         y,
		DeltaX:    deltaX,
		DeltaY:    deltaY,
		Modifiers: ParseModifiers(modifiers),
	})
}

type pointerState struct {
	x      float64
	y      float64
	known  bool
	button string
	mask   int
}

var pointerStates sync.Map

func loadPointer(id string) pointerState {
	if v, ok := pointerStates.Load(id); ok {
		if st, ok := v.(pointerState); ok {
			return st
		}
	}
	return pointerState{}
}

func storePointer(id string, st pointerState) {
	pointerStates.Store(id, st)
}

type MoveOptions struct {
	X          *float64
	Y          *float64
	ToX        *float64
	ToY        *float64
	Steps      int
	DurationMs int
	Button     string
	Down       bool
	Up         bool
	Modifiers  []string
}

type MoveResult struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Held string  `json:"held,omitempty"`
}

func lerpPoint(sx, sy, ex, ey, frac float64) (float64, float64) {
	return sx + (ex-sx)*frac, sy + (ey-sy)*frac
}

func movePlan(opts MoveOptions, prev pointerState) (sx, sy, ex, ey float64, explicitStart bool, steps int, delay time.Duration, err error) {
	switch {
	case opts.ToX != nil && opts.ToY != nil:
		ex, ey = *opts.ToX, *opts.ToY
		if opts.X != nil && opts.Y != nil {
			sx, sy = *opts.X, *opts.Y
			explicitStart = true
		} else if prev.known {
			sx, sy = prev.x, prev.y
		} else {
			sx, sy = ex, ey
			explicitStart = true
		}
	case opts.X != nil && opts.Y != nil:
		ex, ey = *opts.X, *opts.Y
		if prev.known {
			sx, sy = prev.x, prev.y
		} else {
			sx, sy = ex, ey
			explicitStart = true
		}
	default:
		return 0, 0, 0, 0, false, 0, 0, fmt.Errorf("move requires (x, y) or (toX, toY)")
	}

	steps = opts.Steps
	if steps <= 0 {
		if opts.ToX != nil && opts.ToY != nil && (sx != ex || sy != ey) {
			steps = 12
		} else {
			steps = 1
		}
	}
	if steps > 240 {
		steps = 240
	}
	durMs := opts.DurationMs
	if durMs <= 0 {
		durMs = 16 * (steps - 1)
	}
	if durMs > 10000 {
		durMs = 10000
	}
	if steps > 1 {
		delay = time.Duration(durMs/steps) * time.Millisecond
	}
	return sx, sy, ex, ey, explicitStart, steps, delay, nil
}

func (m *Manager) Move(ctx context.Context, id string, opts MoveOptions) (MoveResult, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return MoveResult{}, ErrTabNotFound
	}

	prev := loadPointer(id)
	sx, sy, ex, ey, explicitStart, steps, delay, err := movePlan(opts, prev)
	if err != nil {
		return MoveResult{}, err
	}
	mods := ParseModifiers(opts.Modifiers)

	heldBtn, heldMask := prev.button, prev.mask
	if strings.TrimSpace(opts.Button) != "" && !opts.Down {
		heldBtn, heldMask = buttonBit(opts.Button)
	}
	pressBtn, pressMask := buttonBit(opts.Button)
	if strings.TrimSpace(opts.Button) == "" && heldBtn != "" {
		pressBtn, pressMask = heldBtn, heldMask
	}

	moveButton := func() string {
		if heldBtn == "" {
			return "none"
		}
		return heldBtn
	}

	label := fmt.Sprintf("Hover (%d, %d)", int(math.Round(ex)), int(math.Round(ey)))
	if steps > 1 && (sx != ex || sy != ey) {
		label = fmt.Sprintf("Move (%d,%d) → (%d,%d)", int(math.Round(sx)), int(math.Round(sy)), int(math.Round(ex)), int(math.Round(ey)))
	}
	if opts.Down || heldBtn != "" {
		label = "Hold " + label
	}

	if explicitStart {
		if err := m.DispatchMouse(ctx, id, MouseEvent{
			Type:      "mouseMoved",
			X:         sx,
			Y:         sy,
			Button:    moveButton(),
			Buttons:   heldMask,
			Modifiers: mods,
		}); err != nil {
			return MoveResult{}, err
		}
	}

	if opts.Down {
		if err := m.DispatchMouse(ctx, id, MouseEvent{
			Type:       "mousePressed",
			X:          sx,
			Y:          sy,
			Button:     pressBtn,
			Buttons:    pressMask,
			ClickCount: 1,
			Modifiers:  mods,
		}); err != nil {
			return MoveResult{}, err
		}
		heldBtn, heldMask = pressBtn, pressMask
	}

	cx, cy := sx, sy
	for i := 1; i <= steps; i++ {
		if ctxErr := ctx.Err(); ctxErr != nil {
			storePointer(id, pointerState{x: cx, y: cy, known: true, button: heldBtn, mask: heldMask})
			return MoveResult{X: cx, Y: cy, Held: heldBtn}, ctxErr
		}
		cx, cy = lerpPoint(sx, sy, ex, ey, float64(i)/float64(steps))
		if err := m.DispatchMouse(ctx, id, MouseEvent{
			Type:      "mouseMoved",
			X:         cx,
			Y:         cy,
			Button:    moveButton(),
			Buttons:   heldMask,
			Modifiers: mods,
		}); err != nil {
			return MoveResult{}, err
		}
		m.broadcastAgentAction(t, AgentAction{
			Kind:   "move",
			X:      cx,
			Y:      cy,
			ToX:    ex,
			ToY:    ey,
			Button: heldBtn,
			Label:  label,
		})
		if delay > 0 && i < steps {
			time.Sleep(delay)
		}
	}

	if opts.Up {
		releaseBtn := heldBtn
		if releaseBtn == "" {
			releaseBtn = pressBtn
		}
		if err := m.DispatchMouse(ctx, id, MouseEvent{
			Type:       "mouseReleased",
			X:          ex,
			Y:          ey,
			Button:     releaseBtn,
			Buttons:    0,
			ClickCount: 1,
			Modifiers:  mods,
		}); err != nil {
			return MoveResult{}, err
		}
		heldBtn, heldMask = "", 0
	}

	storePointer(id, pointerState{x: ex, y: ey, known: true, button: heldBtn, mask: heldMask})
	return MoveResult{X: ex, Y: ey, Held: heldBtn}, nil
}

// TypeText optionally clicks a target ref/selector, then inserts text.
func (m *Manager) TypeText(ctx context.Context, id, text, ref, selector string) error {
	return m.TypeWithLocator(ctx, id, text, ref, selector, nil, true)
}

// TypeWithLocator clicks a ref, CSS selector, or semantic locator, optionally replaces existing value, and inserts text.
func (m *Manager) TypeWithLocator(ctx context.Context, id, text, ref, selector string, locator *LocatorOptions, appendMode bool) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return ErrTabNotFound
	}
	var x, y float64
	if ref != "" || selector != "" || locator != nil {
		var err error
		x, y, err = m.Click(ctx, id, ClickOptions{Ref: ref, Selector: selector, Locator: locator})
		if err != nil {
			return err
		}
		time.Sleep(30 * time.Millisecond)
	} else if ptr := loadPointer(id); ptr.known {
		x, y = ptr.x, ptr.y
	}
	if !appendMode {
		_, _ = m.Evaluate(ctx, id, `(() => {
			const el = document.activeElement;
			if (!el) return;
			if ('value' in el) {
				el.value = '';
				el.dispatchEvent(new Event('input', { bubbles: true }));
			} else if (el.isContentEditable) {
				el.textContent = '';
			}
		})()`)
	}
	preview := text
	if len(preview) > 24 {
		preview = preview[:24] + "…"
	}
	m.broadcastAgentAction(t, AgentAction{
		Kind:  "type",
		X:     x,
		Y:     y,
		Label: fmt.Sprintf("Type %q", preview),
	})
	return m.InsertText(ctx, id, text)
}

type keyDef struct {
	key  string
	code string
	vk   int
	text string
}

var namedKeys = map[string]keyDef{
	"escape":     {key: "Escape", code: "Escape", vk: 27},
	"esc":        {key: "Escape", code: "Escape", vk: 27},
	"enter":      {key: "Enter", code: "Enter", vk: 13, text: "\r"},
	"return":     {key: "Enter", code: "Enter", vk: 13, text: "\r"},
	"tab":        {key: "Tab", code: "Tab", vk: 9},
	"backspace":  {key: "Backspace", code: "Backspace", vk: 8},
	"delete":     {key: "Delete", code: "Delete", vk: 46},
	"del":        {key: "Delete", code: "Delete", vk: 46},
	"space":      {key: " ", code: "Space", vk: 32, text: " "},
	" ":          {key: " ", code: "Space", vk: 32, text: " "},
	"arrowup":    {key: "ArrowUp", code: "ArrowUp", vk: 38},
	"up":         {key: "ArrowUp", code: "ArrowUp", vk: 38},
	"arrowdown":  {key: "ArrowDown", code: "ArrowDown", vk: 40},
	"down":       {key: "ArrowDown", code: "ArrowDown", vk: 40},
	"arrowleft":  {key: "ArrowLeft", code: "ArrowLeft", vk: 37},
	"left":       {key: "ArrowLeft", code: "ArrowLeft", vk: 37},
	"arrowright": {key: "ArrowRight", code: "ArrowRight", vk: 39},
	"right":      {key: "ArrowRight", code: "ArrowRight", vk: 39},
	"home":       {key: "Home", code: "Home", vk: 36},
	"end":        {key: "End", code: "End", vk: 35},
	"pageup":     {key: "PageUp", code: "PageUp", vk: 33},
	"pagedown":   {key: "PageDown", code: "PageDown", vk: 34},
}

// PressKey dispatches a keyDown + keyUp pair for a named key or single character (with optional modifiers).
func (m *Manager) PressKey(ctx context.Context, id, key string, modifiers []string) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return ErrTabNotFound
	}

	mods := ParseModifiers(modifiers)
	lower := strings.ToLower(strings.TrimSpace(key))
	def, ok := namedKeys[lower]
	if !ok {
		k := strings.TrimSpace(key)
		if k == "" {
			return fmt.Errorf("key is required")
		}
		def = keyDef{key: k}
		if len(k) == 1 {
			ch := k[0]
			if ch >= 'a' && ch <= 'z' {
				def.code = "Key" + strings.ToUpper(k)
				def.vk = int(ch - 'a' + 'A')
			} else if ch >= 'A' && ch <= 'Z' {
				def.code = "Key" + k
				def.vk = int(ch)
			} else if ch >= '0' && ch <= '9' {
				def.code = "Digit" + k
				def.vk = int(ch)
			}
			if mods == 0 || mods == 8 {
				def.text = k
			}
		}
	}

	label := "Press " + def.key
	if len(modifiers) > 0 {
		label = "Press " + strings.Join(modifiers, "+") + "+" + def.key
	}
	m.broadcastAgentAction(t, AgentAction{
		Kind:  "key",
		Label: label,
	})

	if err := m.DispatchKey(ctx, id, KeyEvent{
		Type:                  "keyDown",
		Key:                   def.key,
		Code:                  def.code,
		Text:                  def.text,
		UnmodifiedText:        def.text,
		WindowsVirtualKeyCode: def.vk,
		NativeVirtualKeyCode:  def.vk,
		Modifiers:             mods,
	}); err != nil {
		return err
	}
	time.Sleep(20 * time.Millisecond)
	return m.DispatchKey(ctx, id, KeyEvent{
		Type:                  "keyUp",
		Key:                   def.key,
		Code:                  def.code,
		WindowsVirtualKeyCode: def.vk,
		NativeVirtualKeyCode:  def.vk,
		Modifiers:             mods,
	})
}

// CaptureScreenshotJPEG captures a JPEG screenshot (smaller for MCP vision payloads) and returns base64 + dimensions.
func (m *Manager) CaptureScreenshotJPEG(ctx context.Context, id string, quality int) (string, int, int, error) {
	res, err := m.CaptureAgentScreenshot(ctx, id, ScreenshotOptions{Format: "jpeg", Quality: quality})
	if err != nil {
		return "", 0, 0, err
	}
	return res.Data, res.Width, res.Height, nil
}

type ScreenshotClip struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type ScreenshotOptions struct {
	Clip    *ScreenshotClip
	Scale   float64
	Format  string
	Quality int
}

type ScreenshotResult struct {
	Data     string
	MimeType string
	Width    int
	Height   int
	Clip     *ScreenshotClip
	Scale    float64
}

const maxScreenshotEdge = 2400.0

func normalizeScreenshotFormat(format string) (string, string) {
	if strings.EqualFold(strings.TrimSpace(format), "png") {
		return "png", "image/png"
	}
	return "jpeg", "image/jpeg"
}

func clipScale(clip ScreenshotClip, requested, dpr float64) float64 {
	if dpr <= 0 {
		dpr = 1
	}
	edge := math.Max(clip.Width, clip.Height)
	scale := requested
	if scale <= 0 {
		scale = 1000 / edge
		if scale < 1 {
			scale = 1
		}
		if scale > 4 {
			scale = 4
		}
	}
	if scale < 0.25 {
		scale = 0.25
	}
	if scale > 4 {
		scale = 4
	}
	if edge*scale*dpr > maxScreenshotEdge {
		scale = maxScreenshotEdge / (edge * dpr)
	}
	return scale
}

func (m *Manager) CaptureAgentScreenshot(ctx context.Context, id string, opts ScreenshotOptions) (ScreenshotResult, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return ScreenshotResult{}, err
	}
	format, mime := normalizeScreenshotFormat(opts.Format)
	quality := opts.Quality
	if quality <= 0 || quality > 100 {
		quality = 82
	}

	params := map[string]any{"format": format}
	if format == "jpeg" {
		params["quality"] = quality
	}

	t.mu.RLock()
	w, h := t.width, t.height
	t.mu.RUnlock()
	out := ScreenshotResult{MimeType: mime, Width: w, Height: h}

	label := "Captured screenshot"
	if opts.Clip != nil {
		clip := *opts.Clip
		if clip.Width < 1 || clip.Height < 1 {
			return ScreenshotResult{}, fmt.Errorf("clip width and height must be at least 1")
		}
		raw, evalErr := m.Evaluate(ctx, id, `[window.scrollX || 0, window.scrollY || 0, window.devicePixelRatio || 1]`)
		if evalErr != nil {
			return ScreenshotResult{}, evalErr
		}
		sx, sy, dpr := 0.0, 0.0, 1.0
		if arr, ok := raw.([]any); ok && len(arr) == 3 {
			sx, _ = arr[0].(float64)
			sy, _ = arr[1].(float64)
			dpr, _ = arr[2].(float64)
		}
		scale := clipScale(clip, opts.Scale, dpr)
		params["clip"] = map[string]any{
			"x":      clip.X + sx,
			"y":      clip.Y + sy,
			"width":  clip.Width,
			"height": clip.Height,
			"scale":  scale,
		}
		out.Clip = &clip
		out.Scale = math.Round(scale*100) / 100
		label = fmt.Sprintf("Zoomed screenshot %.1fx", out.Scale)
	}

	m.broadcastAgentAction(t, AgentAction{
		Kind:  "screenshot",
		Label: label,
	})

	var res struct {
		Data string `json:"data"`
	}
	if err := cdp.Call(ctx, t.sessionID, "Page.captureScreenshot", params, &res); err != nil {
		return ScreenshotResult{}, err
	}
	out.Data = res.Data
	return out, nil
}

func (m *Manager) AddInitScript(ctx context.Context, id, source string, runNow bool) (string, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(source) == "" {
		return "", fmt.Errorf("source is required")
	}
	var res struct {
		Identifier string `json:"identifier"`
	}
	if err := cdp.Call(ctx, t.sessionID, "Page.addScriptToEvaluateOnNewDocument", map[string]any{
		"source": source,
	}, &res); err != nil {
		return "", err
	}
	t.initScripts.Add(1)
	if runNow {
		if _, err := m.Evaluate(ctx, id, source); err != nil {
			return res.Identifier, fmt.Errorf("registered as %s, but running it on the current page failed: %w", res.Identifier, err)
		}
	}
	return res.Identifier, nil
}

func (m *Manager) RemoveInitScript(ctx context.Context, id, identifier string) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(identifier) == "" {
		return fmt.Errorf("identifier is required")
	}
	return cdp.Call(ctx, t.sessionID, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{
		"identifier": identifier,
	}, nil)
}

func isTruthy(v any) bool {
	switch val := v.(type) {
	case nil:
		return false
	case bool:
		return val
	case float64:
		return val != 0 && !math.IsNaN(val)
	case string:
		return val != ""
	default:
		return true
	}
}

func (m *Manager) WaitFor(ctx context.Context, id, expression string, timeout time.Duration) (any, error) {
	if strings.TrimSpace(expression) == "" {
		return nil, fmt.Errorf("expression is required")
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	deadline := time.Now().Add(timeout)
	var last any
	var lastErr error
	for {
		val, err := m.Evaluate(ctx, id, expression)
		if err == nil && isTruthy(val) {
			return val, nil
		}
		last, lastErr = val, err
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return last, fmt.Errorf("condition not met within %dms: %v", timeout.Milliseconds(), lastErr)
	}
	return last, fmt.Errorf("condition not met within %dms (last value: %v)", timeout.Milliseconds(), last)
}

// InspectedElement describes a DOM element under a viewport coordinate for selection mode.
type InspectedElement struct {
	Tag       string  `json:"tag"`
	ID        string  `json:"id,omitempty"`
	ClassName string  `json:"className,omitempty"`
	Label     string  `json:"label"`
	Selector  string  `json:"selector"`
	Text      string  `json:"text,omitempty"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
}

// InspectElementAt returns the bounding box and selector info for the DOM element at (x, y).
func (m *Manager) InspectElementAt(ctx context.Context, id string, x, y float64) (*InspectedElement, error) {
	expr := fmt.Sprintf(`(() => {
		const el = document.elementFromPoint(%f, %f);
		if (!el) return null;
		const r = el.getBoundingClientRect();
		const tag = el.tagName.toLowerCase();
		const elId = el.id ? String(el.id) : '';
		const rawCls = typeof el.className === 'string' ? el.className : (el.className && el.className.baseVal ? el.className.baseVal : '');
		const classes = rawCls.trim().split(/\s+/).filter(Boolean).slice(0, 3);
		let label = tag;
		if (elId) label += '#' + elId;
		else if (classes.length > 0) label += '.' + classes.slice(0, 2).join('.');
		let selector = tag;
		if (elId) selector += '#' + CSS.escape(elId);
		else if (classes.length > 0) selector += '.' + classes.map(c => CSS.escape(c)).join('.');
		const text = (el.getAttribute('aria-label') || el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 120);
		return {
			tag,
			id: elId || undefined,
			className: classes.join(' ') || undefined,
			label,
			selector,
			text: text || undefined,
			x: r.left,
			y: r.top,
			width: r.width,
			height: r.height,
		};
	})()`, x, y)

	raw, err := m.Evaluate(ctx, id, expr)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var el InspectedElement
	if err := json.Unmarshal(b, &el); err != nil {
		return nil, err
	}
	return &el, nil
}

// BatchStep defines one action inside a browser_batch sequence.
// SmoothScrollOptions configures a cubic-eased requestAnimationFrame scroll.
type SmoothScrollOptions struct {
	Selector   string
	Y          *float64
	DeltaY     float64
	Offset     *float64
	DurationMs int
}

// SmoothScroll smoothly animates vertical scrolling via requestAnimationFrame,
// using behavior: 'instant' per step so CSS scroll-behavior does not fight the animation.
func (m *Manager) SmoothScroll(ctx context.Context, id string, opts SmoothScrollOptions) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return ErrTabNotFound
	}
	dur := opts.DurationMs
	if dur <= 0 {
		dur = 1200
	}
	dur = clamp(dur, 150, 8000)
	offset := -56.0
	if opts.Offset != nil {
		offset = *opts.Offset
	}
	sel := strings.TrimSpace(opts.Selector)
	label := "Scroll"
	if sel != "" {
		label = "Scroll to " + sel
	}
	m.broadcastAgentAction(t, AgentAction{
		Kind:       "scroll",
		DurationMs: dur,
		Label:      label,
	})

	selJSON, _ := json.Marshal(sel)
	hasY := opts.Y != nil
	yVal := 0.0
	if hasY {
		yVal = *opts.Y
	}
	expr := fmt.Sprintf(`(() => {
		const sel = %s;
		const hasY = %t;
		const targetY = %g;
		const deltaY = %g;
		const offset = %g;
		const dur = %d;
		const startY = window.scrollY;
		const maxY = Math.max(0, document.documentElement.scrollHeight - window.innerHeight);
		let endY = startY + deltaY;
		const lower = sel.toLowerCase();
		if (lower === 'bottom') {
			endY = maxY;
		} else if (lower === 'top') {
			endY = 0;
		} else if (sel !== '') {
			const el = document.querySelector(sel);
			if (el) endY = el.getBoundingClientRect().top + window.scrollY + offset;
		} else if (hasY) {
			endY = targetY < 0 ? maxY : targetY;
		}
		endY = Math.min(Math.max(0, endY), maxY);
		const ease = (p) => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
		const t0 = performance.now();
		const step = (now) => {
			const p = Math.min(1, (now - t0) / Math.max(1, dur));
			window.scrollTo({ top: startY + (endY - startY) * ease(p), left: window.scrollX, behavior: 'instant' });
			if (p < 1) requestAnimationFrame(step);
		};
		requestAnimationFrame(step);
		return { startY, endY, durationMs: dur };
	})()`, string(selJSON), hasY, yVal, opts.DeltaY, offset, dur)

	if _, err := m.Evaluate(ctx, id, expr); err != nil {
		return err
	}
	timer := time.NewTimer(time.Duration(dur+80) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type BatchStep struct {
	Action     string   `json:"action"`
	Type       string   `json:"type,omitempty"`
	Op         string   `json:"op,omitempty"`
	X          *float64 `json:"x,omitempty"`
	Y          *float64 `json:"y,omitempty"`
	FromX      float64  `json:"fromX,omitempty"`
	FromY      float64  `json:"fromY,omitempty"`
	ToX        *float64 `json:"toX,omitempty"`
	ToY        *float64 `json:"toY,omitempty"`
	Down       bool     `json:"down,omitempty"`
	Up         bool     `json:"up,omitempty"`
	DeltaX     float64  `json:"deltaX,omitempty"`
	DeltaY     float64  `json:"deltaY,omitempty"`
	Offset     *float64 `json:"offset,omitempty"`
	Ref        string          `json:"ref,omitempty"`
	Selector   string          `json:"selector,omitempty"`
	Locator    *LocatorOptions `json:"locator,omitempty"`
	Button     string          `json:"button,omitempty"`
	ClickCount int      `json:"clickCount,omitempty"`
	Modifiers  []string `json:"modifiers,omitempty"`
	Steps      int      `json:"steps,omitempty"`
	DurationMs int      `json:"durationMs,omitempty"`
	Text       string   `json:"text,omitempty"`
	Key        string   `json:"key,omitempty"`
	Expression string   `json:"expression,omitempty"`
	URL        string   `json:"url,omitempty"`
	Ms         int      `json:"ms,omitempty"`
}

// BatchResult summarizes a multi-step browser_batch execution.
type BatchResult struct {
	TabID          string          `json:"tabId"`
	CompletedSteps int             `json:"completedSteps"`
	TotalSteps     int             `json:"totalSteps"`
	LastEval       any             `json:"lastEval,omitempty"`
	LastSnapshot   *SnapshotResult `json:"lastSnapshot,omitempty"`
	FailedStep     int             `json:"failedStep,omitempty"`
	Error          string          `json:"error,omitempty"`
}

// Batch executes multiple browser actions sequentially in one tool call, stopping on first error.
func (m *Manager) Batch(ctx context.Context, id string, steps []BatchStep) BatchResult {
	res := BatchResult{
		TabID:      id,
		TotalSteps: len(steps),
	}
	for i, st := range steps {
		var stepErr error
		action := strings.ToLower(strings.TrimSpace(st.Action))
		if action == "" {
			action = strings.ToLower(strings.TrimSpace(st.Type))
		}
		if action == "" {
			action = strings.ToLower(strings.TrimSpace(st.Op))
		}
		switch action {
		case "click":
			_, _, stepErr = m.Click(ctx, id, ClickOptions{
				X:          st.X,
				Y:          st.Y,
				Ref:        st.Ref,
				Selector:   st.Selector,
				Locator:    st.Locator,
				Button:     st.Button,
				ClickCount: st.ClickCount,
				Modifiers:  st.Modifiers,
			})
		case "drag":
			var tx, ty float64
			if st.ToX != nil {
				tx = *st.ToX
			}
			if st.ToY != nil {
				ty = *st.ToY
			}
			stepErr = m.Drag(ctx, id, DragOptions{
				FromX:      st.FromX,
				FromY:      st.FromY,
				ToX:        tx,
				ToY:        ty,
				Button:     st.Button,
				Steps:      st.Steps,
				DurationMs: st.DurationMs,
				Modifiers:  st.Modifiers,
			})
		case "move", "hover":
			_, stepErr = m.Move(ctx, id, MoveOptions{
				X:          st.X,
				Y:          st.Y,
				ToX:        st.ToX,
				ToY:        st.ToY,
				Steps:      st.Steps,
				DurationMs: st.DurationMs,
				Button:     st.Button,
				Down:       st.Down,
				Up:         st.Up,
				Modifiers:  st.Modifiers,
			})
		case "waitfor", "wait_for":
			ms := st.Ms
			if ms <= 0 {
				ms = 5000
			}
			if ms > 60000 {
				ms = 60000
			}
			var val any
			val, stepErr = m.WaitFor(ctx, id, st.Expression, time.Duration(ms)*time.Millisecond)
			if stepErr == nil {
				res.LastEval = val
			}
		case "wheel":
			var wx, wy float64
			if st.X != nil {
				wx = *st.X
			}
			if st.Y != nil {
				wy = *st.Y
			}
			stepErr = m.Wheel(ctx, id, wx, wy, st.DeltaX, st.DeltaY, st.Modifiers)
		case "scroll", "smoothscroll", "smooth_scroll":
			stepErr = m.SmoothScroll(ctx, id, SmoothScrollOptions{
				Selector:   st.Selector,
				Y:          st.Y,
				DeltaY:     st.DeltaY,
				Offset:     st.Offset,
				DurationMs: st.DurationMs,
			})
		case "type":
			stepErr = m.TypeWithLocator(ctx, id, st.Text, st.Ref, st.Selector, st.Locator, true)
		case "fill":
			stepErr = m.TypeWithLocator(ctx, id, st.Text, st.Ref, st.Selector, st.Locator, false)
		case "press":
			stepErr = m.PressKey(ctx, id, st.Key, st.Modifiers)
		case "navigate":
			stepErr = m.Navigate(ctx, id, st.URL)
		case "eval":
			var val any
			val, stepErr = m.Evaluate(ctx, id, st.Expression)
			if stepErr == nil {
				res.LastEval = val
			}
		case "snapshot":
			var snap SnapshotResult
			snap, stepErr = m.Snapshot(ctx, id)
			if stepErr == nil {
				res.LastSnapshot = &snap
			}
		case "wait":
			ms := st.Ms
			if ms <= 0 {
				ms = 250
			}
			if ms > 30000 {
				ms = 30000
			}
			select {
			case <-ctx.Done():
				stepErr = ctx.Err()
			case <-time.After(time.Duration(ms) * time.Millisecond):
			}
		default:
			stepErr = fmt.Errorf("unknown batch action %q", st.Action)
		}
		if stepErr != nil {
			res.FailedStep = i + 1
			res.Error = stepErr.Error()
			return res
		}
		res.CompletedSteps = i + 1
		if i < len(steps)-1 {
			time.Sleep(40 * time.Millisecond)
		}
	}
	return res
}
