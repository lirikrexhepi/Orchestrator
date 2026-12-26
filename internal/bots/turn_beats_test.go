package bots

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"composer/internal/storage/sqlite"
)

type fakeBeatRunner struct {
	fakeRunner
	beatFn func(ctx context.Context, req BeatWriteRequest) (string, error)
}

func (f *fakeBeatRunner) WriteTurnBeat(ctx context.Context, req BeatWriteRequest) (string, error) {
	if f.beatFn != nil {
		return f.beatFn(ctx, req)
	}
	return "", nil
}

func TestTurnBeats_Helpers(t *testing.T) {
	if LooksLikeWork("", 0) {
		t.Fatal("empty prompt should not look like work")
	}
	if LooksLikeWork("thanks!", 0) || LooksLikeWork("hi", 0) || LooksLikeWork("ok got it", 0) {
		t.Fatal("greeting/ack should not look like work")
	}
	if !LooksLikeWork("fix everything left on the board", 0) {
		t.Fatal("board fix prompt should look like work")
	}
	if !LooksLikeWork("check this", 1) {
		t.Fatal("attachment prompt should look like work")
	}

	// CleanBeatLine checks
	if text, gen, ok := CleanBeatLine(BeatAck, "GENERAL", "check status"); !ok || !gen || text != "" {
		t.Fatalf("expected GENERAL mapping, got text=%q gen=%v ok=%v", text, gen, ok)
	}
	if _, gen, ok := CleanBeatLine(BeatAck, "On it", "fix the board"); !ok || !gen {
		t.Fatalf("expected stock 'On it' mapped to general ack, got gen=%v ok=%v", gen, ok)
	}
	if _, _, ok := CleanBeatLine(BeatAck, "SKIP", "hi"); ok {
		t.Fatal("expected SKIP rejected")
	}
	if _, _, ok := CleanBeatLine(BeatAck, "Which repo should I check?", "fix it"); ok {
		t.Fatal("expected question rejected")
	}
	if _, _, ok := CleanBeatLine(BeatAck, "```go\nfmt.Println()\n```", "fix it"); ok {
		t.Fatal("expected code fence rejected")
	}
	got, gen, ok := CleanBeatLine(BeatAck, `Ack: "I'll work through the rest of the board now."`, "fix everything left on the board")
	if !ok || gen || got != "I'll work through the rest of the board now" {
		t.Fatalf("unexpected cleaned ack: text=%q gen=%v ok=%v", got, gen, ok)
	}
	// Parroting 6+ consecutive words from ask falls back to general.
	if _, gen, ok := CleanBeatLine(BeatAck, "I'll fix everything left on the board right now", "please fix everything left on the board today"); !ok || !gen {
		t.Fatalf("expected parroted prompt mapped to general, got gen=%v ok=%v", gen, ok)
	}

	// PickGeneralAck avoids recent items.
	recent := append([]string(nil), GeneralAcks[:len(GeneralAcks)-1]...)
	wantLast := GeneralAcks[len(GeneralAcks)-1]
	if picked := PickGeneralAck(recent, 0); picked != wantLast {
		t.Fatalf("expected %q skipping recent, got %q", wantLast, picked)
	}

	// BeatsNote formatting.
	if note := BeatsNote(nil); note != "" {
		t.Fatalf("expected empty BeatsNote, got %q", note)
	}
	if note := BeatsNote([]string{"Looking now"}); !strings.Contains(note, `"Looking now"`) {
		t.Fatalf("unexpected BeatsNote: %q", note)
	}
}

func TestTurnBeatController_PostsAckAndDropsWhenEngineSpeaks(t *testing.T) {
	cfg := TurnBeatConfig{
		AckMinDelay:         20 * time.Millisecond,
		AckIdleDelay:        60 * time.Millisecond,
		AckSilentDelay:      100 * time.Millisecond,
		MilestoneQuietDelay: 10 * time.Second,
		MaxMilestones:       1,
		WriteTimeout:        2 * time.Second,
		TickInterval:        10 * time.Millisecond,
	}

	// 1. Posts tailored ack once tools start and AckMinDelay elapses.
	posted := make(chan struct {
		kind BeatKind
		text string
		seg  int
	}, 2)
	ctrl := NewTurnBeatController(TurnBeatOptions{
		Bot:   Bot{Name: "Falacy Bot", Kind: KindRepo},
		RunID: "run-1",
		Ask:   "fix everything left on the board",
		Writer: &fakeBeatRunner{beatFn: func(ctx context.Context, req BeatWriteRequest) (string, error) {
			return "I'll work through the rest of the board now", nil
		}},
		OnPost: func(kind BeatKind, text string, seg int) {
			posted <- struct {
				kind BeatKind
				text string
				seg  int
			}{kind, text, seg}
		},
		Config: cfg,
	})
	ctrl.Start(context.Background())
	ctrl.ObserveEvent(RunEvent{Kind: "tool_call", ToolName: "read_file"})
	select {
	case p := <-posted:
		if p.kind != BeatAck || p.seg != -1 || p.text != "I'll work through the rest of the board now" {
			t.Fatalf("unexpected posted ack: %+v", p)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for tailored ack")
	}
	ctrl.Stop()

	// 2. Drops/cancels ack immediately when the main engine speaks first.
	beatCancelled := make(chan struct{}, 1)
	var postedCount int
	var mu sync.Mutex
	ctrl2 := NewTurnBeatController(TurnBeatOptions{
		Bot:   Bot{Name: "Falacy Bot", Kind: KindRepo},
		RunID: "run-2",
		Ask:   "fix everything left on the board",
		Writer: &fakeBeatRunner{beatFn: func(ctx context.Context, req BeatWriteRequest) (string, error) {
			<-ctx.Done()
			beatCancelled <- struct{}{}
			return "", ctx.Err()
		}},
		OnPost: func(kind BeatKind, text string, seg int) {
			mu.Lock()
			postedCount++
			mu.Unlock()
		},
		Config: cfg,
	})
	ctrl2.Start(context.Background())
	ctrl2.ObserveEvent(RunEvent{Kind: "message", Text: "Already done.", Segment: 0})
	select {
	case <-beatCancelled:
	case <-time.After(1 * time.Second):
		t.Fatal("expected in-flight beat writer cancelled when engine spoke")
	}
	ctrl2.Stop()
	mu.Lock()
	if postedCount != 0 {
		t.Fatalf("expected 0 beats posted after engine spoke, got %d", postedCount)
	}
	mu.Unlock()

	// 3. Falls back to PickGeneralAck when writer fails while tools run silently.
	fallbackCh := make(chan string, 1)
	ctrl3 := NewTurnBeatController(TurnBeatOptions{
		Bot:   Bot{Name: "Falacy Bot", Kind: KindRepo},
		RunID: "run-3",
		Ask:   "fix everything left on the board",
		Writer: &fakeBeatRunner{beatFn: func(ctx context.Context, req BeatWriteRequest) (string, error) {
			return "", errors.New("boom")
		}},
		OnPost: func(kind BeatKind, text string, seg int) {
			fallbackCh <- text
		},
		Config: cfg,
	})
	ctrl3.Start(context.Background())
	ctrl3.ObserveEvent(RunEvent{Kind: "tool_call", ToolName: "bash"})
	select {
	case txt := <-fallbackCh:
		if txt == "" {
			t.Fatal("expected non-empty fallback general ack")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for fallback general ack")
	}
	ctrl3.Stop()

	// 4. Never posts while waiting on parked approval/question.
	var parkedPosted int
	var pmu sync.Mutex
	ctrl4 := NewTurnBeatController(TurnBeatOptions{
		Bot:   Bot{Name: "Falacy Bot", Kind: KindRepo},
		RunID: "run-4",
		Ask:   "fix everything left on the board",
		Writer: &fakeBeatRunner{beatFn: func(ctx context.Context, req BeatWriteRequest) (string, error) {
			return "Working through the board now", nil
		}},
		OnPost: func(kind BeatKind, text string, seg int) {
			pmu.Lock()
			parkedPosted++
			pmu.Unlock()
		},
		Config: cfg,
	})
	ctrl4.SetWaiting(true)
	ctrl4.Start(context.Background())
	ctrl4.ObserveEvent(RunEvent{Kind: "tool_call", ToolName: "read_file"})
	time.Sleep(150 * time.Millisecond)
	ctrl4.Stop()
	pmu.Lock()
	if parkedPosted != 0 {
		t.Fatalf("expected no beat posted while waiting, got %d", parkedPosted)
	}
	pmu.Unlock()
}

func TestEngine_TurnBeatPreservesFinalSummary(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "bots.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	store := NewStore(db.Raw())
	var eventsMu sync.Mutex
	var seen []RunEvent

	runner := &fakeBeatRunner{
		beatFn: func(ctx context.Context, req BeatWriteRequest) (string, error) {
			return "I'll check the board and handle the rest", nil
		},
	}
	runner.handler = func(ctx context.Context, req RunRequest) RunResult {
		if req.OnEvent != nil {
			req.OnEvent(RunEvent{Kind: "tool_call", ToolName: "read_file", ToolTarget: "main.go"})
		}
		// Wait past DefaultTurnBeatConfig.AckMinDelay (1.5s) so the real engine integration posts Segment=-1.
		time.Sleep(1850 * time.Millisecond)
		if req.OnEvent != nil {
			req.OnEvent(RunEvent{Kind: "message", Text: "All 3 board items are fixed.", Segment: 0})
		}
		return RunResult{ThreadID: "t1", Summary: "All 3 board items are fixed."}
	}

	eng := newTestEngine(t, EngineOptions{
		Store:    store,
		BotsRoot: filepath.Join(t.TempDir(), "bots"),
		Runner:   runner,
		OnRunEvent: func(ev RunEvent) {
			eventsMu.Lock()
			seen = append(seen, ev)
			eventsMu.Unlock()
		},
	})
	bot, err := eng.CreateOrUpdateBot(context.Background(), Bot{
		Name:     "Falacy Bot",
		Kind:     KindGeneral,
		Driver:   "claude",
		Enabled:  true,
		Schedule: DefaultSchedulePolicy(),
	})
	if err != nil {
		t.Fatalf("CreateOrUpdateBot: %v", err)
	}

	run, err := eng.TriggerRun(context.Background(), bot.ID, OriginPerson, "fix everything left on the board")
	if err != nil {
		t.Fatalf("TriggerRun: %v", err)
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		got, ok, _ := store.GetRun(context.Background(), run.ID)
		if ok && got.Status == StatusCompleted {
			if got.Summary != "All 3 board items are fixed." {
				t.Fatalf("expected final summary untouched, got %q", got.Summary)
			}
			eventsMu.Lock()
			defer eventsMu.Unlock()
			foundAck := false
			for _, ev := range seen {
				if ev.RunID == run.ID && ev.Kind == "message" && ev.Segment == -1 && ev.Text == "I'll check the board and handle the rest" {
					foundAck = true
				}
			}
			if !foundAck {
				t.Fatalf("expected ack RunEvent with Segment=-1, seen=%+v", seen)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("timed out waiting for run completion")
}
