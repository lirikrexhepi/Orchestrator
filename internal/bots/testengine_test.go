package bots

import "testing"

func newTestEngine(t *testing.T, opts EngineOptions) *Engine {
	t.Helper()
	engine := NewEngine(opts)
	t.Cleanup(engine.Stop)
	return engine
}
