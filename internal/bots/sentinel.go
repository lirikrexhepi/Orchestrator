package bots

import (
	"strings"
	"sync"
)

// Sentinel watches active bot runs for retry loops (repeated failing tool signatures)
// so a stuck bot is halted before burning through subscription quota.
type Sentinel struct {
	mu           sync.Mutex
	retryLimit   int
	failureCount map[string]map[string]int // runID -> signature -> count
}

func NewSentinel(retryLimit int) *Sentinel {
	if retryLimit <= 0 {
		retryLimit = 3
	}
	return &Sentinel{
		retryLimit:   retryLimit,
		failureCount: make(map[string]map[string]int),
	}
}

// ObserveToolError records a failed tool call for runID and returns (tripped, reason).
func (s *Sentinel) ObserveToolError(runID, toolName, errText string) (bool, string) {
	if runID == "" {
		return false, ""
	}
	sig := normalizeFailureSig(toolName, errText)
	s.mu.Lock()
	defer s.mu.Unlock()
	bySig := s.failureCount[runID]
	if bySig == nil {
		bySig = make(map[string]int)
		s.failureCount[runID] = bySig
	}
	bySig[sig]++
	if bySig[sig] >= s.retryLimit {
		return true, "sentinel: repeated tool failure (" + sig + ")"
	}
	return false, ""
}

func (s *Sentinel) ClearRun(runID string) {
	s.mu.Lock()
	delete(s.failureCount, runID)
	s.mu.Unlock()
}

func normalizeFailureSig(toolName, errText string) string {
	tool := strings.ToLower(strings.TrimSpace(toolName))
	msg := strings.ToLower(strings.TrimSpace(errText))
	if len(msg) > 80 {
		msg = msg[:80]
	}
	return tool + ":" + msg
}
