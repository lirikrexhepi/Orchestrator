package session

import (
	"context"
	"os"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/provider"
)

type sleepyAdapter struct {
	*fakeTurnAdapter
	stopped []string
}

func (a *sleepyAdapter) SessionPID(string) (int, bool) { return os.Getpid(), true }

func (a *sleepyAdapter) StopSession(ctx context.Context, threadID string) error {
	a.stopped = append(a.stopped, threadID)
	return a.fakeTurnAdapter.StopSession(ctx, threadID)
}

func sleepyManager(threadID string, age time.Duration) (*Manager, *sleepyAdapter) {
	m := NewManager(provider.NewRegistry())
	adapter := &sleepyAdapter{fakeTurnAdapter: newFakeTurnAdapter(domain.DriverAntigravity)}
	m.threads[threadID] = &record{
		session: domain.Session{ThreadID: threadID, Driver: domain.DriverAntigravity, ProviderSessionID: "native-1"},
		adapter: adapter,
		lastAt:  time.Now().Add(-age).UnixMilli(),
	}
	m.threadSecrets[threadID] = []string{"hunter2222"}
	return m, adapter
}

func TestIdleThreadSelection(t *testing.T) {
	cases := map[string]struct {
		age    time.Duration
		change func(*Manager)
		want   int
	}{
		"idle":    {time.Hour, func(*Manager) {}, 1},
		"recent":  {time.Minute, func(*Manager) {}, 0},
		"working": {time.Hour, func(m *Manager) { m.history["t"] = []domain.RuntimeEvent{{Kind: domain.EventTurnStarted}} }, 0},
		"has a timer": {time.Hour, func(m *Manager) {
			m.history["t"] = []domain.RuntimeEvent{{Kind: domain.EventToolCall, Tool: &domain.ToolCall{Name: "schedule"}}}
		}, 0},
		"cannot resume":    {time.Hour, func(m *Manager) { m.threads["t"].session.ProviderSessionID = "" }, 0},
		"another provider": {time.Hour, func(m *Manager) { m.threads["t"].session.Driver = domain.DriverClaude }, 0},
	}
	for name, tc := range cases {
		m, _ := sleepyManager("t", tc.age)
		tc.change(m)
		if got := len(m.IdleThreads(45 * time.Minute)); got != tc.want {
			t.Errorf("%s: %d idle threads, want %d", name, got, tc.want)
		}
	}
}

func TestSleepStopsQuietlyAndKeepsRedaction(t *testing.T) {
	m, adapter := sleepyManager("t", time.Hour)
	if !m.Sleep(context.Background(), "t", 45*time.Minute) {
		t.Skip("the test process has long-running children")
	}
	m.record(domain.RuntimeEvent{Kind: domain.EventSessionStopped, ThreadID: "t"})
	if len(adapter.stopped) != 1 || len(m.history["t"]) != 0 {
		t.Fatalf("stopped=%v, events=%d", adapter.stopped, len(m.history["t"]))
	}
	if len(m.threadSecrets["t"]) != 1 {
		t.Fatal("sleeping dropped the secrets that must stay redacted")
	}
	if _, err := m.lookup("t"); err == nil {
		t.Fatal("a sleeping thread must report no live session so the next message resumes it")
	}
}
