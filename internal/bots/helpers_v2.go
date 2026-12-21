package bots

import (
	"context"
	"fmt"
	"strings"

	"composer/internal/bots/voice"
)

// GetAboutMe returns the shared cross-bot user profile markdown.
func (e *Engine) GetAboutMe() string {
	if e == nil || e.botsRoot == "" {
		return ""
	}
	return ReadAboutMe(e.botsRoot)
}

// SaveAboutMe persists the shared cross-bot user profile markdown atomically.
func (e *Engine) SaveAboutMe(content string) error {
	if e == nil || e.botsRoot == "" {
		return fmt.Errorf("bots root unavailable")
	}
	return SaveAboutMe(e.botsRoot, content)
}

// BotsRoot exposes the configured bots root directory for budgeted memory reads.
func (e *Engine) BotsRoot() string {
	if e == nil {
		return ""
	}
	return e.botsRoot
}

// DuplicateBot clones a bot's configuration and triggers into a new paused-free copy.
func (e *Engine) DuplicateBot(ctx context.Context, botID string) (Bot, error) {
	src, ok, err := e.GetBot(ctx, botID)
	if err != nil {
		return Bot{}, err
	}
	if !ok {
		return Bot{}, fmt.Errorf("bot not found: %s", botID)
	}
	clone := src
	clone.ID = ""
	clone.Name = src.Name + " (copy)"
	clone.SessionID = ""
	clone.SessionDriver = ""
	clone.SessionTokens = 0
	clone.CompactionSummary = ""
	clone.ConsecutiveFails = 0
	clone.ApprovalRules = nil
	clone.Enabled = false
	created, err := e.CreateOrUpdateBot(ctx, clone)
	if err != nil {
		return Bot{}, err
	}
	if triggers, err := e.store.ListTriggers(ctx, src.ID); err == nil {
		for _, t := range triggers {
			t.ID = ""
			t.BotID = created.ID
			t.LastStateHash = ""
			t.LastCheckedAt = nil
			t.NextRunAt = nil
			_, _ = e.SaveTrigger(ctx, t)
		}
	}
	return created, nil
}

// ClearBotRuns removes finished/cancelled runs for a bot and resets its persistent session.
func (e *Engine) ClearBotRuns(ctx context.Context, botID string) error {
	if e == nil || e.store == nil || e.store.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if _, err := e.store.db.ExecContext(ctx, `DELETE FROM bot_runs WHERE bot_id = ? AND status NOT IN ('running', 'needs_input')`, botID); err != nil {
		return err
	}
	e.mu.Lock()
	for runID, p := range e.parked {
		if p.BotID == botID {
			delete(e.parked, runID)
		}
	}
	e.mu.Unlock()
	_ = e.store.UpdateBotSessionState(ctx, botID, "", "", 0, "", e.now())
	e.notify()
	return nil
}

// SteerQueuedRun promotes a queued follow-up run so it runs next, cancelling any active run
// for the same bot without a sleep race and launching immediately when idle (even if paused).
func (e *Engine) SteerQueuedRun(ctx context.Context, runID string) error {
	run, ok, err := e.store.GetRun(ctx, runID)
	if err != nil || !ok {
		return fmt.Errorf("run not found: %s", runID)
	}
	if run.Status != StatusQueued {
		return nil
	}
	e.mu.Lock()
	if e.steeredNext == nil {
		e.steeredNext = make(map[string]string)
	}
	e.steeredNext[run.BotID] = run.ID
	activeID := e.botActive[run.BotID]
	e.mu.Unlock()

	if activeID != "" && activeID != run.ID {
		_ = e.CancelRun(ctx, activeID)
		e.mu.Lock()
		stillActive := e.botActive[run.BotID]
		e.mu.Unlock()
		if stillActive == "" {
			e.drainQueuedRun(run.BotID)
		}
		return nil
	}
	e.drainQueuedRun(run.BotID)
	return nil
}

// EmitLiveBotEvent lets mid-turn texting MCP tools emit cleaned message bubbles,
// live status updates, or emoji reactions straight into the active run transcript.
func (e *Engine) EmitLiveBotEvent(runID, botID, kind, text string) {
	if e == nil || runID == "" || botID == "" {
		return
	}
	if kind == "message" {
		name := botID
		if b, ok, _ := e.GetBot(context.Background(), botID); ok {
			name = b.Name
		}
		text = voice.CleanBotVoice(text, name)
		if text == "" {
			return
		}
	}
	e.appendRunEvent(RunEvent{
		RunID: runID,
		BotID: botID,
		Kind:  kind,
		Text:  e.redactSecrets(strings.TrimSpace(text)),
		At:    e.now().UnixMilli(),
	})
	e.notify()
}

// ParkBotQuestion records a structured question from bot_ask_user without blocking indefinitely
// when no UI listener answers (WaitForAnswer returns the user's answer or defaultOption).
func (e *Engine) ParkBotQuestion(ctx context.Context, runID, botID, threadID, question string, options []string, defaultOption string) (string, error) {
	reqID := newID("ask")
	p := ParkedInput{
		RunID:     runID,
		BotID:     botID,
		ThreadID:  threadID,
		RequestID: reqID,
		Kind:      "question",
		Title:     strings.TrimSpace(question),
		Options:   options,
		At:        e.now().UnixMilli(),
	}
	if defaultOption != "" {
		p.Detail = "Default: " + defaultOption
	}
	if run, ok, _ := e.store.GetRun(ctx, runID); ok {
		run.Status = StatusNeedsInput
		run.NeedsInputMsg = p.Title
		_ = e.store.SaveRun(ctx, run)
	}
	e.mu.Lock()
	e.parked[runID] = p
	e.mu.Unlock()
	e.notify()
	return reqID, nil
}
