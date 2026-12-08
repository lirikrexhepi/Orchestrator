package claude

import (
	"strings"

	"composer/internal/domain"
)

type ModelUsage struct {
	ContextWindow int64 `json:"contextWindow,omitempty"`
}

const (
	defaultContextWindow  = 200_000
	extendedContextWindow = 1_000_000
)

func (s *session) noteModel(model string) {
	if model == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runningModel = model
}

func (s *session) noteContextWindow(window int64) {
	if window <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if window > s.contextWindow {
		s.contextWindow = window
	}
}

func (s *session) contextLimit() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	model := s.runningModel
	if model == "" {
		model = ResolveModelID(s.model, s.options)
	}
	if s.options.String(domain.OptionContextWindow) == "1m" ||
		strings.Contains(strings.ToLower(model), "[1m]") ||
		strings.Contains(strings.ToLower(s.model), "[1m]") {
		if s.contextWindow > extendedContextWindow {
			return s.contextWindow
		}
		return extendedContextWindow
	}
	if s.contextWindow > 0 {
		return s.contextWindow
	}
	return defaultContextWindow
}
