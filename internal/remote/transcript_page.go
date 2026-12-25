package remote

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"composer/internal/domain"
)

const (
	maxPhoneOutput    = 4000
	maxPhoneInput     = 2000
	maxPhoneTarget    = 200
	maxPhoneDiff      = 48 << 10
	maxPageBytes      = 400 << 10
	maxPageTurns      = 100
	maxSubagentSteps  = 60
	cachedTranscripts = 6
	threadWriteWindow = 3 * time.Minute
)

var phoneTargetKeys = []string{"file_path", "command", "pattern", "path", "url", "query", "description", "prompt"}

var editBodyKeys = map[string]bool{
	"old_string": true, "new_string": true, "oldString": true, "newString": true, "old_str": true, "new_str": true,
	"content": true, "edits": true, "TargetContent": true, "ReplacementContent": true, "CodeContent": true, "ReplacementChunks": true,
}

type threadPage struct {
	Events    []domain.RuntimeEvent `json:"events"`
	LastSeq   uint64                `json:"lastSeq"`
	Start     int                   `json:"start"`
	Turns     int                   `json:"turns"`
	Version   string                `json:"version"`
	Unchanged bool                  `json:"unchanged,omitempty"`
}

type transcriptCache struct {
	mu      sync.Mutex
	entries map[string]cachedTranscript
	order   []string
}

type cachedTranscript struct {
	key    string
	events []domain.RuntimeEvent
}

func (c *transcriptCache) get(threadID, key string, load func() []domain.RuntimeEvent) []domain.RuntimeEvent {
	c.mu.Lock()
	if hit, ok := c.entries[threadID]; ok && hit.key == key {
		c.mu.Unlock()
		return hit.events
	}
	c.mu.Unlock()
	events := load()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]cachedTranscript)
	}
	if _, known := c.entries[threadID]; !known {
		c.order = append(c.order, threadID)
		if len(c.order) > cachedTranscripts {
			delete(c.entries, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.entries[threadID] = cachedTranscript{key: key, events: events}
	return events
}

func (s *Server) phoneTranscript(threadID string) ([]domain.RuntimeEvent, uint64) {
	live, lastSeq := s.manager.HistorySnapshot(threadID)
	if len(live) == 0 {
		stamp := s.transcriptStamp(threadID)
		if stamp == "" {
			return slimEvents(s.threadHistory(threadID)), 0
		}
		return s.transcripts.get(threadID, "file:"+stamp, func() []domain.RuntimeEvent {
			return slimEvents(s.threadHistory(threadID))
		}), 0
	}
	first := live[0]
	key := fmt.Sprintf("live:%s|%s|%s|%d", first.Kind, first.TurnID, first.ItemID, first.At)
	earlier := s.transcripts.get(threadID, key, func() []domain.RuntimeEvent {
		stored, _ := s.storedTranscript(threadID)
		return slimEvents(stored[:storedPrefix(stored, first)])
	})
	out := make([]domain.RuntimeEvent, 0, len(earlier)+len(live))
	out = append(out, earlier...)
	for _, event := range live {
		out = append(out, slimEvent(event))
	}
	return out, lastSeq
}

func (s *Server) transcriptStamp(threadID string) string {
	if s.recorder == nil || s.history == nil {
		return ""
	}
	workspaceID, ok := s.recorder.WorkspaceOf(threadID)
	if !ok {
		return ""
	}
	return s.history.TranscriptStamp(workspaceID, threadID)
}

func (s *Server) handleThread(w http.ResponseWriter, r *http.Request) {
	threadID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/thread/"), "/")
	if threadID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("missing thread id"))
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(threadWriteWindow))

	events, lastSeq := s.phoneTranscript(threadID)
	query := r.URL.Query()
	limit, err := strconv.Atoi(query.Get("turns"))
	if err != nil || limit <= 0 {
		writeJSON(w, http.StatusOK, map[string]any{"events": events, "lastSeq": lastSeq})
		return
	}
	limit = min(limit, maxPageTurns)

	version := fmt.Sprintf("%d-%d-%d", s.epoch, lastSeq, len(events))
	if known := query.Get("version"); known != "" && known == version {
		writeJSON(w, http.StatusOK, threadPage{Events: []domain.RuntimeEvent{}, LastSeq: lastSeq, Version: version, Unchanged: true})
		return
	}
	before, from := -1, -1
	if n, err := strconv.Atoi(query.Get("before")); err == nil {
		before = n
	}
	if n, err := strconv.Atoi(query.Get("from")); err == nil {
		from = n
	}
	page := pageOf(events, limit, before, from)
	page.LastSeq, page.Version = lastSeq, version
	writeJSON(w, http.StatusOK, page)
}

func pageOf(events []domain.RuntimeEvent, limit, before, from int) threadPage {
	starts := turnStarts(events)
	total := len(starts)
	last := total
	if before >= 0 && before < total {
		last = before
	}
	first := last
	size := 0
	at := func(turn int) int {
		if turn >= total {
			return len(events)
		}
		return starts[turn]
	}
	if from >= 0 && from < last {
		first = from
	} else {
		for first > 0 && last-first < limit {
			for _, event := range events[at(first-1):at(first)] {
				size += weight(event)
			}
			if size > maxPageBytes && first < last {
				break
			}
			first--
		}
	}
	return threadPage{Events: trimSubagents(events[at(first):at(last)]), Start: first, Turns: total}
}

func turnStarts(events []domain.RuntimeEvent) []int {
	starts := []int{}
	if len(events) > 0 {
		starts = append(starts, 0)
	}
	busy, opened := false, true
	for i, event := range events {
		switch event.Kind {
		case domain.EventUserMessage:
			if !busy && !opened {
				starts = append(starts, i)
			}
			opened = true
		case domain.EventTurnStarted:
			if !busy && !opened {
				starts = append(starts, i)
			}
			busy, opened = true, true
		case domain.EventTurnCompleted, domain.EventTurnFailed, domain.EventSessionStopped:
			if busy {
				opened = false
			}
			busy = false
		}
	}
	return starts
}

func weight(event domain.RuntimeEvent) int {
	size := 160 + len(event.Text)
	if tool := event.Tool; tool != nil {
		size += len(tool.Output) + inputWeight(tool.Input)
		for _, diff := range tool.Diffs {
			size += len(diff.OldText) + len(diff.NewText)
		}
	}
	return size
}

func inputWeight(value any) int {
	switch v := value.(type) {
	case string:
		return len(v)
	case map[string]any:
		size := 0
		for key, item := range v {
			size += len(key) + 6 + inputWeight(item)
		}
		return size
	case []any:
		size := 0
		for _, item := range v {
			size += 2 + inputWeight(item)
		}
		return size
	default:
		return 8
	}
}

func trimSubagents(events []domain.RuntimeEvent) []domain.RuntimeEvent {
	spawned := map[string]bool{}
	steps := map[string]int{}
	progress := map[string]int{}
	for i, event := range events {
		switch event.Kind {
		case domain.EventToolCall:
			if event.Tool != nil {
				switch strings.ToLower(event.Tool.Name) {
				case "task", "agent":
					spawned[event.Tool.ID] = true
				}
			}
		case domain.EventSubagentToolCall:
			steps[event.ParentToolID]++
		case domain.EventSubagentProgress:
			progress[event.ParentToolID] = i
		}
	}
	out := make([]domain.RuntimeEvent, 0, len(events))
	seen := map[string]int{}
	kept := map[string]bool{}
	for i, event := range events {
		switch event.Kind {
		case domain.EventSubagentMessage:
			if !spawned[event.ParentToolID] {
				continue
			}
		case domain.EventSubagentProgress:
			if !spawned[event.ParentToolID] || progress[event.ParentToolID] != i {
				continue
			}
		case domain.EventSubagentToolCall:
			seen[event.ParentToolID]++
			if !spawned[event.ParentToolID] || seen[event.ParentToolID] <= steps[event.ParentToolID]-maxSubagentSteps {
				continue
			}
			if event.Tool != nil {
				kept[event.Tool.ID] = true
			}
		case domain.EventSubagentToolDone:
			if event.Tool == nil || !kept[event.Tool.ID] {
				continue
			}
		}
		out = append(out, event)
	}
	return out
}

func slimEvents(events []domain.RuntimeEvent) []domain.RuntimeEvent {
	out := make([]domain.RuntimeEvent, len(events))
	for i, event := range events {
		out[i] = slimEvent(event)
	}
	return out
}

func slimEvent(event domain.RuntimeEvent) domain.RuntimeEvent {
	if event.Tool == nil {
		return event
	}
	tool := *event.Tool
	switch event.Kind {
	case domain.EventSubagentToolCall:
		tool.Input = targetInput(tool.Input)
		tool.Output, tool.Diffs = "", nil
	case domain.EventSubagentToolDone, domain.EventSubagentProgress:
		tool.Input, tool.Output, tool.Diffs = nil, "", nil
	default:
		if len(tool.Diffs) > 0 {
			diffs := make([]domain.FileDiff, len(tool.Diffs))
			for i, diff := range tool.Diffs {
				diffs[i] = slimDiff(diff)
			}
			tool.Diffs = diffs
		}
		tool.Input = slimInput(tool.Input, len(tool.Diffs) > 0)
		tool.Output = clip(tool.Output, maxPhoneOutput)
	}
	event.Tool = &tool
	return event
}

func targetInput(input map[string]any) map[string]any {
	for _, key := range phoneTargetKeys {
		if text, ok := input[key].(string); ok && strings.TrimSpace(text) != "" {
			line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
			return map[string]any{key: clip(line, maxPhoneTarget)}
		}
	}
	return nil
}

func slimInput(input map[string]any, hasDiffs bool) map[string]any {
	if input == nil {
		return nil
	}
	out := make(map[string]any, len(input))
	for key, value := range input {
		if editBodyKeys[key] {
			if hasDiffs {
				continue
			}
			out[key] = clipDeep(value, maxPhoneDiff)
			continue
		}
		out[key] = clipDeep(value, maxPhoneInput)
	}
	return out
}

func clipDeep(value any, limit int) any {
	switch v := value.(type) {
	case string:
		return clip(v, limit)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = clipDeep(item, limit)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = clipDeep(item, limit)
		}
		return out
	default:
		return value
	}
}

func slimDiff(diff domain.FileDiff) domain.FileDiff {
	if len(diff.OldText)+len(diff.NewText) <= maxPhoneDiff {
		return diff
	}
	before, after := strings.Split(diff.OldText, "\n"), strings.Split(diff.NewText, "\n")
	head := 0
	for head < len(before) && head < len(after) && before[head] == after[head] {
		head++
	}
	tail := 0
	for tail < len(before)-head && tail < len(after)-head && before[len(before)-1-tail] == after[len(after)-1-tail] {
		tail++
	}
	const context = 3
	head, tail = max(0, head-context), max(0, tail-context)
	diff.OldText = clip(strings.Join(before[head:len(before)-tail], "\n"), maxPhoneDiff)
	diff.NewText = clip(strings.Join(after[head:len(after)-tail], "\n"), maxPhoneDiff)
	return diff
}

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "\n…"
}
