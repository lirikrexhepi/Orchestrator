package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/drivers"
	"composer/internal/provider"
	"composer/internal/shell"
)

func TestSleepingAntigravityResumesWithMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live CLI smoke test in short mode")
	}
	if _, ok := shell.LookPath("agy", shell.BaseEnvironment()); !ok {
		t.Skip("agy not installed")
	}

	const thread = "sleep-live"
	manager := NewManager(provider.NewRegistry(drivers.All()...))
	events, unsubscribe := manager.Bus().Subscribe()
	defer unsubscribe()
	defer manager.StopAll(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cwd := t.TempDir()
	options := domain.ModelOptions{domain.OptionEffort: "low"}
	if _, err := manager.Start(ctx, domain.DriverAntigravity, domain.SessionStartInput{
		ThreadID: thread, Cwd: cwd, Model: "gemini-helium", Options: options, Permission: domain.PermissionBypass,
	}); err != nil {
		t.Fatal(err)
	}
	ask := func(turnID, prompt string) string {
		t.Helper()
		if err := manager.Send(ctx, domain.SendTurnInput{ThreadID: thread, TurnID: turnID, Text: prompt}); err != nil {
			t.Fatalf("send: %v", err)
		}
		var text strings.Builder
		for {
			select {
			case <-ctx.Done():
				t.Fatal("timed out")
			case event := <-events:
				if event.TurnID != turnID {
					continue
				}
				switch event.Kind {
				case domain.EventAgentMessage:
					text.WriteString(event.Text)
				case domain.EventTurnFailed:
					t.Fatalf("turn failed: %s", event.Error)
				case domain.EventTurnCompleted:
					return text.String()
				}
			}
		}
	}

	ask("one", "The code word is marigold. Reply with only: ok")
	time.Sleep(time.Second)
	entry, err := manager.lookup(thread)
	if err != nil {
		t.Fatal(err)
	}
	native := entry.session.ProviderSessionID
	if !manager.Sleep(ctx, thread, time.Millisecond) {
		t.Fatal("the idle chat was not put to sleep")
	}
	if manager.HasSession(thread) {
		t.Fatal("the chat still has a live process")
	}

	started := time.Now()
	result := NewSpawner(manager, nil).Resume(ctx, []ResumeRequest{{
		ThreadID: thread, Driver: domain.DriverAntigravity, Model: "gemini-helium", Options: options,
		Cwd: cwd, ProviderSessionID: native, Permission: domain.PermissionBypass,
	}})
	if len(result.Outcomes) != 1 || !result.Outcomes[0].Continued {
		t.Fatalf("not continued: %+v", result.Outcomes)
	}
	answer := ask("two", "What is the code word? Reply with only the word.")
	t.Logf("answered %q %s after waking", answer, time.Since(started).Round(time.Millisecond))
	if !strings.Contains(strings.ToLower(answer), "marigold") {
		t.Fatalf("the chat lost its memory: %q", answer)
	}
}
