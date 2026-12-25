package session

import (
	"context"
	"strings"
	"time"

	"composer/internal/domain"
	"composer/internal/logger"
	"composer/internal/process"
	"composer/internal/provider"
)

const helperStartGrace = 90 * time.Second

func (m *Manager) IdleThreads(idle time.Duration) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []string
	for id := range m.threads {
		if m.canSleepLocked(id, idle) {
			out = append(out, id)
		}
	}
	return out
}

func (m *Manager) canSleepLocked(threadID string, idle time.Duration) bool {
	if threadID == CoordinatorThreadID {
		return false
	}
	entry, ok := m.threads[threadID]
	if !ok || entry.session.Driver != domain.DriverAntigravity || entry.session.ProviderSessionID == "" {
		return false
	}
	if entry.lastAt <= 0 || time.Since(time.UnixMilli(entry.lastAt)) < idle || m.turnInProgressLocked(threadID) {
		return false
	}
	for _, event := range m.history[threadID] {
		if event.Tool != nil && strings.Contains(strings.ToLower(event.Tool.Name), "schedule") {
			return false
		}
	}
	return true
}

func (m *Manager) Sleep(ctx context.Context, threadID string, idle time.Duration) bool {
	m.mu.RLock()
	entry, ok := m.threads[threadID]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	reporter, ok := entry.adapter.(provider.ProcessReporter)
	if !ok {
		return false
	}
	pid, ok := reporter.SessionPID(threadID)
	if !ok || process.StartedLaterWork(pid, helperStartGrace) {
		return false
	}

	m.mu.Lock()
	if m.threads[threadID] != entry || !m.canSleepLocked(threadID, idle) {
		m.mu.Unlock()
		return false
	}
	delete(m.threads, threadID)
	delete(m.pendingTurn, threadID)
	m.asleep[threadID] = true
	mcpProv := m.mcp
	m.mu.Unlock()

	if mcpProv != nil {
		mcpProv.RevokeThread(threadID)
	}
	logger.Infof("Manager", "Sleep: thread=%s idle for at least %s, stopping its process until the next message", threadID, idle)
	_ = entry.adapter.StopSession(ctx, threadID)
	return true
}
