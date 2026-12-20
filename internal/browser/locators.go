package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// LocatorOptions identifies a page element semantically without brittle CSS selectors.
type LocatorOptions struct {
	Kind  string `json:"kind"`            // "role" | "text" | "label" | "placeholder" | "testId"
	Role  string `json:"role,omitempty"`  // ARIA role when Kind == "role"
	Name  string `json:"name,omitempty"`  // Accessible name when Kind == "role"
	Text  string `json:"text,omitempty"`  // Text/label/placeholder substring or exact string
	Value string `json:"value,omitempty"` // data-testid value when Kind == "testId"
	Exact *bool  `json:"exact,omitempty"`
}

// ElementTarget specifies one element target (ref, CSS selector, or semantic locator).
type ElementTarget struct {
	Ref      string          `json:"ref,omitempty"`
	Selector string          `json:"selector,omitempty"`
	Locator  *LocatorOptions `json:"locator,omitempty"`
}

// WaitCondition defines one bounded wait condition for Manager.Wait.
type WaitCondition struct {
	Kind     string          `json:"kind"` // "delay" | "target" | "selector" | "locator" | "text" | "url" | "load"
	TimeMs   int             `json:"timeMs,omitempty"`
	Ref      string          `json:"ref,omitempty"`
	Selector string          `json:"selector,omitempty"`
	Locator  *LocatorOptions `json:"locator,omitempty"`
	Target   *ElementTarget  `json:"target,omitempty"`
	State    string          `json:"state,omitempty"` // target: attached|visible|hidden|detached|enabled|editable; text: present|absent; load: domcontentloaded|load|networkidle
	Text     string          `json:"text,omitempty"`
	Exact    string          `json:"exact,omitempty"`
	Glob     string          `json:"glob,omitempty"`
}

// WaitOptions configures Manager.Wait.
type WaitOptions struct {
	Mode       string          `json:"mode,omitempty"` // "all" (default) | "any"
	Conditions []WaitCondition `json:"conditions"`
	TimeoutMs  int             `json:"timeoutMs,omitempty"`
}

// WaitResult reports completion details for Manager.Wait.
type WaitResult struct {
	TabID   string `json:"tabId"`
	Matched bool   `json:"matched"`
	URL     string `json:"url"`
}

const locatorHelpersJS = `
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
const isElemVisible = (el) => {
	if (!el || !el.isConnected) return false;
	const st = getComputedStyle(el);
	if (st.display === 'none' || st.visibility === 'hidden' || parseFloat(st.opacity) === 0) return false;
	const r = el.getBoundingClientRect();
	return r.width >= 1 && r.height >= 1;
};
const implicitRole = (el) => {
	const explicit = (el.getAttribute('role') || '').trim().toLowerCase();
	if (explicit) return explicit;
	const tag = el.tagName.toLowerCase();
	if (tag === 'button') return 'button';
	if (tag === 'a' && el.hasAttribute('href')) return 'link';
	if (tag === 'select') return el.multiple ? 'listbox' : 'combobox';
	if (tag === 'textarea') return 'textbox';
	if (tag === 'img') return 'img';
	if (tag === 'nav') return 'navigation';
	if (tag === 'main') return 'main';
	if (tag === 'dialog') return 'dialog';
	if (/^h[1-6]$/.test(tag)) return 'heading';
	if (tag === 'input') {
		const t = (el.getAttribute('type') || 'text').toLowerCase();
		if (t === 'checkbox') return 'checkbox';
		if (t === 'radio') return 'radio';
		if (t === 'range') return 'slider';
		if (t === 'number') return 'spinbutton';
		if (t === 'search') return 'searchbox';
		if (t === 'submit' || t === 'reset' || t === 'button') return 'button';
		return 'textbox';
	}
	return '';
};
const labelTextFor = (el) => {
	if (!el) return '';
	const aria = el.getAttribute('aria-label');
	if (aria) return aria;
	const labelledBy = el.getAttribute('aria-labelledby');
	if (labelledBy) {
		const parts = labelledBy.split(/\s+/).map((id) => document.getElementById(id)?.innerText || '').filter(Boolean);
		if (parts.length) return parts.join(' ');
	}
	if (el.id) {
		const lbl = document.querySelector('label[for="' + CSS.escape(el.id) + '"]');
		if (lbl) return lbl.innerText || lbl.textContent || '';
	}
	const parentLbl = el.closest && el.closest('label');
	if (parentLbl) return parentLbl.innerText || parentLbl.textContent || '';
	return '';
};
const accessibleName = (el) => {
	const lbl = labelTextFor(el);
	if (lbl) return lbl.replace(/\s+/g, ' ').trim();
	const alt = el.getAttribute('alt') || el.getAttribute('title') || el.getAttribute('placeholder');
	if (alt) return alt.replace(/\s+/g, ' ').trim();
	if (el.tagName.toLowerCase() === 'input') {
		const t = (el.getAttribute('type') || '').toLowerCase();
		if ((t === 'submit' || t === 'button' || t === 'reset') && el.value) {
			return String(el.value).replace(/\s+/g, ' ').trim();
		}
	}
	return (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim();
};
const matchStr = (candidate, needle, exact) => {
	if (!needle) return true;
	const c = String(candidate || '').replace(/\s+/g, ' ').trim();
	const n = String(needle || '').replace(/\s+/g, ' ').trim();
	if (exact) return c === n;
	return c.toLowerCase().includes(n.toLowerCase());
};
const findAllMatches = (spec) => {
	if (spec.ref) {
		const el = window.__orchRefs && window.__orchRefs[spec.ref];
		return el && el.isConnected ? [el] : [];
	}
	const all = collectDeep(document.documentElement);
	if (spec.selector) {
		const out = [];
		try {
			for (const el of document.querySelectorAll(spec.selector)) out.push(el);
		} catch (_) {}
		for (const el of all) {
			if (el.shadowRoot) {
				try {
					for (const s of el.shadowRoot.querySelectorAll(spec.selector)) out.push(s);
				} catch (_) {}
			}
		}
		return out;
	}
	const loc = spec.locator;
	if (!loc) return [];
	const exact = Boolean(loc.exact);
	switch (loc.kind) {
		case 'role': {
			const wantRole = String(loc.role || '').toLowerCase();
			return all.filter((el) => implicitRole(el) === wantRole && (!loc.name || matchStr(accessibleName(el), loc.name, exact)));
		}
		case 'text': {
			const matches = all.filter((el) => {
				const ownText = Array.from(el.childNodes).filter((n) => n.nodeType === 3).map((n) => n.textContent || '').join(' ').trim();
				const txt = ownText || (el.children.length === 0 ? (el.innerText || el.textContent || '') : '') || accessibleName(el);
				return matchStr(txt, loc.text, exact);
			});
			if (matches.length > 0) return matches;
			return all.filter((el) => matchStr(el.innerText || el.textContent || '', loc.text, exact));
		}
		case 'label':
			return all.filter((el) => matchStr(labelTextFor(el), loc.text, exact));
		case 'placeholder':
			return all.filter((el) => matchStr(el.getAttribute('placeholder') || '', loc.text, exact));
		case 'testId':
			return all.filter((el) => el.getAttribute('data-testid') === loc.value);
		default:
			return [];
	}
};
const pickBestMatch = (matches) => {
	if (!matches || matches.length === 0) return null;
	return matches.find(isElemVisible) || matches[0];
};
`

type resolvedTargetSpec struct {
	Ref      string          `json:"ref,omitempty"`
	Selector string          `json:"selector,omitempty"`
	Locator  *LocatorOptions `json:"locator,omitempty"`
}

func (m *Manager) resolveTargetCenter(ctx context.Context, id, ref, selector string, locator *LocatorOptions) (float64, float64, string, error) {
	spec := resolvedTargetSpec{Ref: ref, Selector: selector, Locator: locator}
	specJSON, _ := json.Marshal(spec)
	expr := fmt.Sprintf(`(() => {
		%s
		const spec = %s;
		const matches = findAllMatches(spec);
		const el = pickBestMatch(matches);
		if (!el) {
			if (spec.ref) return { error: 'element ref not found; call browser_snapshot again' };
			if (spec.selector) return { error: 'selector not found: ' + spec.selector };
			return { error: 'locator matched no elements' };
		}
		el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
		const r = el.getBoundingClientRect();
		return {
			x: r.left + r.width / 2,
			y: r.top + r.height / 2,
			label: (accessibleName(el) || el.tagName || '').slice(0, 40),
		};
	})()`, locatorHelpersJS, string(specJSON))

	raw, err := m.Evaluate(ctx, id, expr)
	if err != nil {
		return 0, 0, "", err
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return 0, 0, "", err
	}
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

type elementProbe struct {
	Count     int    `json:"count"`
	Attached  bool   `json:"attached"`
	Visible   bool   `json:"visible"`
	Enabled   bool   `json:"enabled"`
	Editable  bool   `json:"editable"`
	Text      string `json:"text"`
	InnerText string `json:"innerText"`
	Value     string `json:"value"`
}

func (m *Manager) probeTarget(ctx context.Context, id, ref, selector string, locator *LocatorOptions) (elementProbe, error) {
	spec := resolvedTargetSpec{Ref: ref, Selector: selector, Locator: locator}
	specJSON, _ := json.Marshal(spec)
	expr := fmt.Sprintf(`(() => {
		%s
		const matches = findAllMatches(%s);
		const el = pickBestMatch(matches);
		if (!el) return { count: 0, attached: false, visible: false, enabled: false, editable: false, text: '', innerText: '', value: '' };
		const disabled = Boolean(el.disabled) || el.getAttribute('aria-disabled') === 'true';
		const readOnly = Boolean(el.readOnly) || el.getAttribute('aria-readonly') === 'true';
		const tag = el.tagName.toLowerCase();
		const isInputLike = tag === 'input' || tag === 'textarea' || tag === 'select' || el.isContentEditable;
		return {
			count: matches.length,
			attached: Boolean(el.isConnected),
			visible: isElemVisible(el),
			enabled: !disabled,
			editable: isInputLike && !disabled && !readOnly,
			text: el.textContent || '',
			innerText: el.innerText || '',
			value: ('value' in el && typeof el.value === 'string') ? el.value : '',
		};
	})()`, locatorHelpersJS, string(specJSON))

	raw, err := m.Evaluate(ctx, id, expr)
	if err != nil {
		return elementProbe{}, err
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return elementProbe{}, err
	}
	var p elementProbe
	if err := json.Unmarshal(b, &p); err != nil {
		return elementProbe{}, err
	}
	return p, nil
}

// SelectOption selects option values (matching value or label) on a <select> element.
func (m *Manager) SelectOption(ctx context.Context, id, ref, selector string, locator *LocatorOptions, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("at least one option value is required")
	}
	spec := resolvedTargetSpec{Ref: ref, Selector: selector, Locator: locator}
	specJSON, _ := json.Marshal(spec)
	valsJSON, _ := json.Marshal(values)
	expr := fmt.Sprintf(`(() => {
		%s
		const el = pickBestMatch(findAllMatches(%s));
		if (!el || el.tagName.toLowerCase() !== 'select') return { error: 'target did not resolve to a <select> element' };
		const want = new Set(%s);
		const picked = [];
		for (const opt of Array.from(el.options)) {
			const match = want.has(opt.value) || want.has((opt.label || opt.textContent || '').trim());
			if (match) {
				opt.selected = true;
				picked.push(opt.value);
				if (!el.multiple) break;
			} else if (el.multiple) {
				opt.selected = false;
			}
		}
		if (picked.length === 0) return { error: 'none of the requested options matched' };
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.dispatchEvent(new Event('change', { bubbles: true }));
		return { picked };
	})()`, locatorHelpersJS, string(specJSON), string(valsJSON))

	raw, err := m.Evaluate(ctx, id, expr)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var out struct {
		Picked []string `json:"picked"`
		Error  string   `json:"error"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("%s", out.Error)
	}
	return out.Picked, nil
}

func globToRegexp(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				b.WriteString(".*")
				i++
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

func (m *Manager) evaluateWaitCondition(ctx context.Context, t *tab, c WaitCondition) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(c.Kind)) {
	case "delay":
		ms := c.TimeMs
		if ms <= 0 {
			ms = 100
		}
		if ms > 29000 {
			ms = 29000
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Duration(ms) * time.Millisecond):
			return true, nil
		}

	case "target", "selector", "locator":
		ref := c.Ref
		sel := c.Selector
		loc := c.Locator
		if c.Target != nil {
			if ref == "" {
				ref = c.Target.Ref
			}
			if sel == "" {
				sel = c.Target.Selector
			}
			if loc == nil {
				loc = c.Target.Locator
			}
		}
		if ref == "" && sel == "" && loc == nil {
			return false, fmt.Errorf("target wait condition requires ref, selector, or locator")
		}
		p, err := m.probeTarget(ctx, t.id, ref, sel, loc)
		if err != nil {
			return false, nil
		}
		state := strings.ToLower(strings.TrimSpace(c.State))
		if state == "" {
			state = "visible"
		}
		switch state {
		case "attached":
			return p.Attached, nil
		case "detached":
			return !p.Attached, nil
		case "visible":
			return p.Visible, nil
		case "hidden":
			return !p.Visible, nil
		case "enabled":
			return p.Attached && p.Enabled, nil
		case "editable":
			return p.Attached && p.Editable, nil
		default:
			return false, fmt.Errorf("unsupported target state %q", c.State)
		}

	case "text":
		if c.Text == "" {
			return false, fmt.Errorf("text wait condition requires text")
		}
		needleJSON, _ := json.Marshal(c.Text)
		raw, err := m.Evaluate(ctx, t.id, fmt.Sprintf(`Boolean(document.body && (document.body.innerText || '').includes(%s))`, string(needleJSON)))
		if err != nil {
			return false, nil
		}
		present, _ := raw.(bool)
		if strings.ToLower(strings.TrimSpace(c.State)) == "absent" {
			return !present, nil
		}
		return present, nil

	case "url":
		info := t.info()
		current := info.URL
		if raw, err := m.Evaluate(ctx, t.id, `location.href`); err == nil {
			if s, ok := raw.(string); ok && s != "" {
				current = s
			}
		}
		if c.Exact != "" {
			return current == c.Exact, nil
		}
		if c.Glob != "" {
			re, err := globToRegexp(c.Glob)
			if err != nil {
				return false, err
			}
			return re.MatchString(current), nil
		}
		return false, fmt.Errorf("url wait condition requires exact or glob")

	case "load":
		state := strings.ToLower(strings.TrimSpace(c.State))
		if state == "" {
			state = "domcontentloaded"
		}
		raw, err := m.Evaluate(ctx, t.id, `document.readyState`)
		ready, _ := raw.(string)
		if err != nil {
			return false, nil
		}
		switch state {
		case "commit":
			return ready != "", nil
		case "domcontentloaded":
			return ready == "interactive" || ready == "complete", nil
		case "load":
			return ready == "complete", nil
		case "networkidle":
			if ready != "complete" && ready != "interactive" {
				return false, nil
			}
			t.mu.RLock()
			inflight := len(t.inflightRequests)
			lastNet := t.lastNetworkActivity
			t.mu.RUnlock()
			if inflight > 0 {
				return false, nil
			}
			if !lastNet.IsZero() && time.Since(lastNet) < 350*time.Millisecond {
				return false, nil
			}
			return true, nil
		default:
			return false, fmt.Errorf("unsupported load state %q", c.State)
		}

	default:
		return false, fmt.Errorf("unknown wait condition kind %q", c.Kind)
	}
}

// Wait blocks until all (or any) bounded page/network/locator conditions are satisfied.
func (m *Manager) Wait(ctx context.Context, id string, opts WaitOptions) (WaitResult, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return WaitResult{}, ErrTabNotFound
	}
	if len(opts.Conditions) == 0 {
		return WaitResult{}, fmt.Errorf("at least one wait condition is required")
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "all"
	}
	if mode != "all" && mode != "any" {
		return WaitResult{}, fmt.Errorf("mode must be 'all' or 'any'")
	}
	timeout := 10 * time.Second
	if opts.TimeoutMs > 0 {
		ms := min(opts.TimeoutMs, 30000)
		timeout = time.Duration(ms) * time.Millisecond
	}
	deadline := time.Now().Add(timeout)

	// Pure single-delay shortcut
	if len(opts.Conditions) == 1 && strings.EqualFold(opts.Conditions[0].Kind, "delay") {
		if _, err := m.evaluateWaitCondition(ctx, t, opts.Conditions[0]); err != nil {
			return WaitResult{}, err
		}
		return WaitResult{TabID: id, Matched: true, URL: t.info().URL}, nil
	}

	for {
		allMet := true
		anyMet := false
		for _, cond := range opts.Conditions {
			if strings.EqualFold(cond.Kind, "delay") {
				if time.Since(deadline.Add(-timeout)) >= time.Duration(cond.TimeMs)*time.Millisecond {
					anyMet = true
				} else {
					allMet = false
				}
				continue
			}
			met, err := m.evaluateWaitCondition(ctx, t, cond)
			if err != nil {
				return WaitResult{}, err
			}
			if met {
				anyMet = true
			} else {
				allMet = false
			}
		}
		if (mode == "all" && allMet) || (mode == "any" && anyMet) {
			return WaitResult{TabID: id, Matched: true, URL: t.info().URL}, nil
		}
		if time.Now().After(deadline) {
			return WaitResult{TabID: id, Matched: false, URL: t.info().URL}, fmt.Errorf("wait condition timed out after %dms", timeout.Milliseconds())
		}
		select {
		case <-ctx.Done():
			return WaitResult{TabID: id, Matched: false, URL: t.info().URL}, ctx.Err()
		case <-time.After(80 * time.Millisecond):
		}
	}
}
