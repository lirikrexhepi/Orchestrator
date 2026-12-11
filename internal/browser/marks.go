package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type UserMark struct {
	Kind  string  `json:"kind"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w,omitempty"`
	H     float64 `json:"h,omitempty"`
	Label string  `json:"label,omitempty"`
	Index int     `json:"index"`
	At    int64   `json:"at"`
}

type MarkTarget struct {
	UserMark
	TargetX float64           `json:"targetX"`
	TargetY float64           `json:"targetY"`
	Element *InspectedElement `json:"element,omitempty"`
	Hits    []map[string]any  `json:"hits3d,omitempty"`
}

var userMarks sync.Map

func normalizeMarks(marks []UserMark) []UserMark {
	now := time.Now().UnixMilli()
	out := make([]UserMark, 0, len(marks))
	for i, mk := range marks {
		mk.Kind = strings.ToLower(strings.TrimSpace(mk.Kind))
		if mk.Kind == "" {
			mk.Kind = "pin"
		}
		if mk.Index <= 0 {
			mk.Index = i + 1
		}
		if mk.At == 0 {
			mk.At = now
		}
		out = append(out, mk)
		if len(out) >= 50 {
			break
		}
	}
	return out
}

func (m *Manager) SetUserMarks(id string, marks []UserMark) error {
	m.mu.Lock()
	_, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok {
		return ErrTabNotFound
	}
	if len(marks) == 0 {
		userMarks.Delete(id)
		return nil
	}
	userMarks.Store(id, normalizeMarks(marks))
	return nil
}

func (m *Manager) UserMarks(id string) []UserMark {
	if v, ok := userMarks.Load(id); ok {
		if list, ok := v.([]UserMark); ok {
			out := make([]UserMark, len(list))
			copy(out, list)
			return out
		}
	}
	return nil
}

func (m *Manager) ClearUserMarks(id string) {
	userMarks.Delete(id)
}

func markTargetPoint(mk UserMark) (float64, float64) {
	switch mk.Kind {
	case "box", "rect":
		return mk.X + mk.W/2, mk.Y + mk.H/2
	case "line", "arrow", "stroke":
		return mk.X + mk.W, mk.Y + mk.H
	default:
		return mk.X, mk.Y
	}
}

const markInspectScript = `((points) => points.map(([x, y]) => {
	const out = {};
	try {
		const el = document.elementFromPoint(x, y);
		if (el) {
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
			else if (classes.length > 0) selector += '.' + classes.map((c) => CSS.escape(c)).join('.');
			const text = (el.getAttribute('aria-label') || el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 120);
			out.element = { tag, id: elId || undefined, className: classes.join(' ') || undefined, label, selector, text: text || undefined, x: r.left, y: r.top, width: r.width, height: r.height };
		}
	} catch (e) {}
	try {
		const api = window.__orchestrator3d;
		if (api && api.ready && api.ready()) out.hits = api.pick(x, y, { limit: 3 });
	} catch (e) {}
	return out;
}))(%s)`

func (m *Manager) InspectUserMarks(ctx context.Context, id string) ([]MarkTarget, error) {
	marks := m.UserMarks(id)
	if len(marks) == 0 {
		return []MarkTarget{}, nil
	}
	out := make([]MarkTarget, len(marks))
	points := make([][2]float64, len(marks))
	for i, mk := range marks {
		tx, ty := markTargetPoint(mk)
		out[i] = MarkTarget{UserMark: mk, TargetX: tx, TargetY: ty}
		points[i] = [2]float64{tx, ty}
	}
	pointsJSON, err := json.Marshal(points)
	if err != nil {
		return out, nil
	}
	raw, err := m.Evaluate(ctx, id, fmt.Sprintf(markInspectScript, string(pointsJSON)))
	if err != nil {
		return out, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return out, nil
	}
	var details []struct {
		Element *InspectedElement `json:"element"`
		Hits    []map[string]any  `json:"hits"`
	}
	if err := json.Unmarshal(b, &details); err != nil {
		return out, nil
	}
	for i := range out {
		if i < len(details) {
			out[i].Element = details[i].Element
			out[i].Hits = details[i].Hits
		}
	}
	return out, nil
}
