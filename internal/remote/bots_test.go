package remote

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"composer/internal/bots"
)

func TestBotChatReadsLikeAConversation(t *testing.T) {
	at := time.UnixMilli(1_700_000_000_000)
	run := func(id string, minute int, status bots.RunStatus, prompt string, mode bots.RunMode) bots.BotRun {
		return bots.BotRun{ID: id, BotID: "b", Origin: bots.OriginPerson, Status: status, PromptSnapshot: prompt, Mode: mode, CreatedAt: at.Add(time.Duration(minute) * time.Minute)}
	}
	failed := run("r5", 5, bots.StatusFailed, "and this", "")
	failed.ErrorText = "quota reached"
	reads := map[string]int{}
	hooks := BotHooks{
		Runs: func(string, int) ([]bots.BotRun, error) {
			return []bots.BotRun{
				failed,
				run("r4", 4, bots.StatusRunning, "check mail", ""),
				run("r3", 3, bots.StatusCompleted, "check mail", bots.ModeQuickReply),
				run("r2", 2, bots.StatusCompleted, "worker", bots.ModeWorker),
				run("r1", 1, bots.StatusCompleted, "hello", ""),
			}, nil
		},
		Transcript: func(id string) []bots.RunEvent {
			reads[id]++
			switch id {
			case "r1":
				return []bots.RunEvent{{Kind: "message", Text: "Hi there.\n\nWhat's "}, {Kind: "message", Text: "up?"}, {Kind: "tool_call", ToolName: "Bash"}, {Kind: "message", Text: "(pass)"}}
			case "r4":
				return []bots.RunEvent{{Kind: "tool_call", ToolName: "Read", ToolTarget: "inbox"}}
			}
			return nil
		},
		Parked: func() []bots.ParkedInput { return []bots.ParkedInput{{BotID: "b", RunID: "r4"}, {BotID: "other"}} },
	}
	s := &Server{}
	view, err := s.botChat(hooks, "b")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, line := range view.Lines {
		got = append(got, line.From+"="+line.Text)
	}
	want := "me=hello|bot=Hi there.|bot=What's up?|me=check mail|me=and this|error=quota reached"
	if strings.Join(got, "|") != want {
		t.Fatalf("lines = %s", strings.Join(got, "|"))
	}
	if len(view.Working) != 1 || view.Step != "Read inbox" || len(view.Asks) != 1 {
		t.Fatalf("working %v, step %q, asks %d", view.Working, view.Step, len(view.Asks))
	}
	_, _ = s.botChat(hooks, "b")
	if reads["r1"] != 1 || reads["r4"] != 2 {
		t.Fatalf("transcripts read %v", reads)
	}
}

func TestBotStopCancelsOnlyActiveRuns(t *testing.T) {
	var cancelled []string
	hooks := BotHooks{
		Send: func(string, string, []bots.BotFileRef) (bots.BotRun, error) { return bots.BotRun{}, nil },
		Runs: func(string, int) ([]bots.BotRun, error) {
			return []bots.BotRun{{ID: "a", Status: bots.StatusRunning}, {ID: "b", Status: bots.StatusCompleted}, {ID: "c", Status: bots.StatusNeedsInput}}, nil
		},
		Cancel: func(id string) error { cancelled = append(cancelled, id); return nil },
	}
	s := &Server{}
	s.SetHooks(Hooks{Bots: hooks})
	post := func(action string) int {
		rec := httptest.NewRecorder()
		s.handleBotAction(rec, httptest.NewRequest(http.MethodPost, "/api/bots/"+action, strings.NewReader(`{"bot":"x"}`)))
		return rec.Code
	}
	if code := post("stop"); code != http.StatusOK || strings.Join(cancelled, "") != "ac" {
		t.Fatalf("code %d, cancelled %v", code, cancelled)
	}
	if code := post("nope"); code != http.StatusBadRequest {
		t.Fatalf("unknown action gave %d", code)
	}
}
