package remote

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"composer/internal/domain"
)

func turnEvents(turn int, body string) []domain.RuntimeEvent {
	id := fmt.Sprintf("turn-%d", turn)
	at := int64(turn * 100)
	return []domain.RuntimeEvent{
		{Kind: domain.EventUserMessage, TurnID: id, Text: "ask " + id, At: at},
		{Kind: domain.EventTurnStarted, TurnID: id, At: at + 1},
		{Kind: domain.EventUserMessage, TurnID: id, Text: "mid-task", At: at + 2},
		{Kind: domain.EventToolResult, TurnID: id, At: at + 3, Tool: &domain.ToolCall{ID: "tool-" + id, Name: "Bash", Output: body}},
		{Kind: domain.EventTurnCompleted, TurnID: id, At: at + 4},
	}
}

func transcriptOf(turns int, body string) []domain.RuntimeEvent {
	var out []domain.RuntimeEvent
	for turn := range turns {
		out = append(out, turnEvents(turn, body)...)
	}
	return out
}

func TestPagesCoverEveryTurnOnce(t *testing.T) {
	events := transcriptOf(23, "ok")
	last := pageOf(events, 10, -1, -1)
	if last.Start != 13 || last.Turns != 23 || last.Events[0].Text != "ask turn-13" {
		t.Fatalf("last page starts at %d of %d with %q", last.Start, last.Turns, last.Events[0].Text)
	}
	middle := pageOf(events, 10, last.Start, -1)
	first := pageOf(events, 10, middle.Start, -1)
	if middle.Start != 3 || first.Start != 0 {
		t.Fatalf("older pages start at %d and %d", middle.Start, first.Start)
	}
	if got := len(first.Events) + len(middle.Events) + len(last.Events); got != len(events) {
		t.Fatalf("pages hold %d events, want %d", got, len(events))
	}
	if resumed := pageOf(events, 10, -1, 13); resumed.Start != 13 || len(resumed.Events) != len(last.Events) {
		t.Fatalf("resumed page starts at %d with %d events", resumed.Start, len(resumed.Events))
	}
}

func TestPageStopsAtSizeButKeepsOneTurn(t *testing.T) {
	page := pageOf(transcriptOf(5, strings.Repeat("x", maxPageBytes+1)), 10, -1, -1)
	if page.Start != 4 {
		t.Fatalf("page starts at %d, want only the newest turn", page.Start)
	}
	if empty := pageOf(nil, 10, -1, -1); len(empty.Events) != 0 || empty.Turns != 0 {
		t.Fatalf("empty chat gave %+v", empty)
	}
}

func TestSlimEventTrimsWithoutTouchingTheOriginal(t *testing.T) {
	long := strings.Repeat("é", maxPhoneOutput)
	event := domain.RuntimeEvent{Kind: domain.EventToolResult, Tool: &domain.ToolCall{
		Name: "Edit", Output: long,
		Input: map[string]any{"file_path": "a.go", "old_string": "a", "new_string": "b"},
		Diffs: []domain.FileDiff{{Path: "a.go", OldText: "a", NewText: "b"}},
	}}
	slim := slimEvent(event)
	if len(slim.Tool.Output) > maxPhoneOutput+8 || !json.Valid([]byte(fmt.Sprintf("%q", slim.Tool.Output))) {
		t.Fatalf("output kept %d bytes", len(slim.Tool.Output))
	}
	if _, kept := slim.Tool.Input["old_string"]; kept || slim.Tool.Input["file_path"] != "a.go" || len(slim.Tool.Diffs) != 1 {
		t.Fatalf("input = %v, diffs = %d", slim.Tool.Input, len(slim.Tool.Diffs))
	}
	if event.Tool.Output != long || event.Tool.Input["old_string"] != "a" {
		t.Fatal("the stored event was changed")
	}
}

func TestLargeDiffKeepsOnlyTheChange(t *testing.T) {
	filler := strings.Repeat("same line\n", 8000)
	diff := slimDiff(domain.FileDiff{OldText: filler + "old\n" + filler, NewText: filler + "new\n" + filler})
	if len(diff.OldText) > 200 || !strings.Contains(diff.OldText, "old") || !strings.Contains(diff.NewText, "new") {
		t.Fatalf("diff kept %d and %d bytes", len(diff.OldText), len(diff.NewText))
	}
}

func TestSubagentStepsAreCappedAndOrphansDropped(t *testing.T) {
	events := []domain.RuntimeEvent{{Kind: domain.EventToolCall, Tool: &domain.ToolCall{ID: "a", Name: "Task"}}}
	for i := range 200 {
		id := fmt.Sprintf("s%d", i)
		for _, parent := range []string{"a", "gone"} {
			events = append(events,
				domain.RuntimeEvent{Kind: domain.EventSubagentToolCall, ParentToolID: parent, Tool: &domain.ToolCall{ID: parent + id}},
				domain.RuntimeEvent{Kind: domain.EventSubagentToolDone, ParentToolID: parent, Tool: &domain.ToolCall{ID: parent + id}},
				domain.RuntimeEvent{Kind: domain.EventSubagentProgress, ParentToolID: parent, Tool: &domain.ToolCall{ToolCount: i}})
		}
	}
	got := trimSubagents(events)
	if want := 1 + 2*maxSubagentSteps + 1; len(got) != want {
		t.Fatalf("kept %d events, want %d", len(got), want)
	}
}

func TestThreadPageAnswersUnchangedAndCompresses(t *testing.T) {
	s, _ := historyServer(t)
	handler := compressMiddleware(http.HandlerFunc(s.handleThread))
	fetch := func(query string) threadPage {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/api/thread/thread-a?"+query, nil)
		request.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request)
		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatal("response was not compressed")
		}
		reader, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		var page threadPage
		if err := json.NewDecoder(reader).Decode(&page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	page := fetch("turns=10")
	if len(page.Events) != 4 || page.Turns != 1 || page.Version == "" {
		t.Fatalf("page = %+v", page)
	}
	if again := fetch("turns=10&version=" + page.Version); !again.Unchanged || len(again.Events) != 0 {
		t.Fatalf("second fetch = %+v", again)
	}
}
