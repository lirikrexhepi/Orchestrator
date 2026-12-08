package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"composer/internal/bots"
	"composer/internal/botsmcp"
	"composer/internal/domain"
	"composer/internal/logger"
	"composer/internal/presence"
)

const (
	botsChangedChannel = "bots:changed"
	presencePrefKey    = "presence.tracking.enabled"
)

func (a *App) initBots() {
	if a == nil || a.db == nil {
		return
	}

	a.presence = presence.NewTracker(a.db.Raw(), presence.Probe{
		InteractiveActive: func() bool { return a.hasInteractiveTurn() },
		BotActive:         func() bool { return a.bots != nil && a.bots.HasActiveRuns() },
	})
	if pref, err := a.GetUserPreference(presencePrefKey); err == nil && pref == "true" {
		a.presence.SetEnabled(true)
	}

	a.bots = bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(a.db.Raw()),
		BotsRoot: filepath.Join(configRoot(), "bots"),
		Runner:   &appBotRunner{app: a},
		Quota:    a.botQuotaSnapshot,
		Idle:     a.presence,
		InteractiveActive: func() bool {
			return a.hasInteractiveTurn()
		},
		OnChanged: func() {
			a.emit(botsChangedChannel)
		},
	})
	a.botsMCP = botsmcp.NewServer(a.bots)
}

func (a *App) startBots() {
	if a.presence != nil {
		a.presence.Start(time.Minute)
	}
	if a.bots != nil {
		a.bots.Start(30 * time.Second)
	}
	if a.botsMCP != nil {
		if err := a.botsMCP.Start(); err != nil {
			logger.Warnf("BotsMCP", "failed to start orchestrator-bots MCP: %v", err)
		}
	}
}

func (a *App) stopBots() {
	if a.botsMCP != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = a.botsMCP.Close(ctx)
		cancel()
	}
	if a.bots != nil {
		a.bots.Stop()
	}
	if a.presence != nil {
		a.presence.Stop()
	}
}

func (a *App) hasInteractiveTurn() bool {
	if a.manager == nil {
		return false
	}
	for _, s := range a.manager.Sessions() {
		if strings.HasPrefix(s.ThreadID, "bot-") {
			continue
		}
		if a.manager.TurnInProgress(s.ThreadID) {
			return true
		}
	}
	return false
}

func (a *App) botQuotaSnapshot(driver, account string) bots.QuotaSnapshot {
	if a.usage == nil {
		return bots.QuotaSnapshot{Known: false}
	}
	report := a.usage.Report()
	for _, p := range report.Drivers {
		if !strings.EqualFold(string(p.Driver), driver) {
			continue
		}
		if account != "" && p.Account != "" && !strings.EqualFold(p.Account, account) {
			continue
		}
		for _, lim := range p.Limits {
			if lim.UsedPercent == nil {
				continue
			}
			rem := float64(100 - *lim.UsedPercent)
			if rem < 0 {
				rem = 0
			}
			var resetsAt time.Time
			if lim.ResetsAt > 0 {
				if lim.ResetsAt > 1e12 {
					resetsAt = time.UnixMilli(lim.ResetsAt)
				} else {
					resetsAt = time.Unix(lim.ResetsAt, 0)
				}
			}
			return bots.QuotaSnapshot{Known: true, RemainingPct: rem, ResetsAt: resetsAt}
		}
	}
	return bots.QuotaSnapshot{Known: false}
}

// appBotRunner executes bot runs through session.Manager in isolated bot threads
// without polluting normal agent memory or workspaces.
type appBotRunner struct {
	app *App
}

func (r *appBotRunner) ExecuteBotRun(ctx context.Context, req bots.RunRequest) bots.RunResult {
	if r.app == nil || r.app.manager == nil {
		return bots.RunResult{Err: fmt.Errorf("session manager unavailable")}
	}
	threadID := "bot-" + req.RunID
	driver := domain.DriverKind(req.Bot.Driver)
	if driver == "" {
		driver = domain.DriverAntigravity
	}
	perm := domain.PermissionMode("full")
	if req.Bot.ApprovalMode == bots.ApprovalReview {
		perm = domain.PermissionMode("ask")
	}

	_, err := r.app.manager.Start(ctx, driver, domain.SessionStartInput{
		ThreadID:   threadID,
		Account:    req.Bot.Account,
		Model:      req.Bot.Model,
		Cwd:        req.Cwd,
		Permission: perm,
	})
	if err != nil {
		return bots.RunResult{ThreadID: threadID, Err: err}
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = r.app.manager.Stop(stopCtx, threadID)
		cancel()
	}()

	prompt := req.Prompt
	if req.MemoryPath != "" {
		prompt = fmt.Sprintf(
			"You are %s, an autonomous Orchestrator Bot running in an isolated workspace (%s).\n"+
				"Your isolated memory file is: %s (read/update it to remember what you handled; do not touch normal agent memory).\n\n%s",
			req.Bot.Name, req.Cwd, req.MemoryPath, req.Prompt,
		)
	}

	events, unsub := r.app.manager.Bus().Subscribe()
	defer unsub()

	if err := r.app.manager.Send(ctx, domain.SendTurnInput{
		ThreadID: threadID,
		TurnID:   "bot-turn-" + req.RunID,
		Text:     prompt,
	}); err != nil {
		return bots.RunResult{ThreadID: threadID, Err: err}
	}

	var reply strings.Builder
	var tokens int64
	var turns int
	for {
		select {
		case <-ctx.Done():
			return bots.RunResult{ThreadID: threadID, Summary: summarizeReply(reply.String()), Err: ctx.Err()}
		case ev, ok := <-events:
			if !ok {
				return bots.RunResult{ThreadID: threadID, Summary: summarizeReply(reply.String()), TokensUsed: tokens, TurnCount: turns}
			}
			if ev.ThreadID != threadID {
				continue
			}
			switch ev.Kind {
			case domain.EventAgentMessage:
				reply.WriteString(ev.Text)
			case domain.EventUsage:
				if ev.Usage != nil {
					tokens += ev.Usage.InputTokens + ev.Usage.OutputTokens
				}
			case domain.EventToolResult:
				turns++
				if ev.Tool != nil && ev.Tool.Status == domain.ToolFailed && r.app.bots != nil {
					if r.app.bots.ObserveToolError(req.RunID, ev.Tool.Name, ev.Tool.Output) {
						return bots.RunResult{
							ThreadID: threadID,
							Summary:  "Stopped by Sentinel (repeated tool failure)",
							Err:      fmt.Errorf("sentinel tripped on %s", ev.Tool.Name),
						}
					}
				}
			case domain.EventRateLimit:
				return bots.RunResult{
					ThreadID:      threadID,
					QuotaHit:      true,
					QuotaResetsAt: time.Now().Add(time.Hour),
					Summary:       "Paused at provider usage limit",
				}
			case domain.EventTurnCompleted:
				return bots.RunResult{
					ThreadID:   threadID,
					Summary:    summarizeReply(reply.String()),
					TurnCount:  turns,
					TokensUsed: tokens,
				}
			case domain.EventTurnFailed:
				msg := ev.Error
				if strings.Contains(strings.ToLower(msg), "quota") || strings.Contains(strings.ToLower(msg), "limit") {
					return bots.RunResult{
						ThreadID:      threadID,
						QuotaHit:      true,
						QuotaResetsAt: time.Now().Add(time.Hour),
						Summary:       "Paused at usage limit",
					}
				}
				return bots.RunResult{
					ThreadID: threadID,
					Summary:  summarizeReply(reply.String()),
					Err:      fmt.Errorf("%s", msg),
				}
			}
		}
	}
}

func (r *appBotRunner) ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error {
	if r.app == nil || r.app.manager == nil {
		return fmt.Errorf("session manager unavailable")
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = "Quota has reset — please continue where you left off."
	}
	return r.app.manager.Send(ctx, domain.SendTurnInput{
		ThreadID: threadID,
		TurnID:   fmt.Sprintf("quota-resume-%d", time.Now().UnixMilli()),
		Text:     prompt,
	})
}

func summarizeReply(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for _, line := range lines {
		clean := strings.TrimSpace(strings.TrimLeft(line, "#-* "))
		if clean != "" {
			if len(clean) > 120 {
				return clean[:120] + "…"
			}
			return clean
		}
	}
	return "Completed"
}

// --- Thin Wails Bindings for Bot Mode & Presence ---

func (a *App) GetBotsOverview() (bots.Overview, error) {
	if a.bots == nil {
		return bots.Overview{}, nil
	}
	return a.bots.Overview(context.Background())
}

func (a *App) SaveBot(bot bots.Bot) (bots.Bot, error) {
	if a.bots == nil {
		return bots.Bot{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.CreateOrUpdateBot(context.Background(), bot)
}

func (a *App) DeleteBot(id string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.DeleteBot(context.Background(), id)
}

func (a *App) SetBotEnabled(id string, enabled bool) (bots.Bot, error) {
	if a.bots == nil {
		return bots.Bot{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.SetBotEnabled(context.Background(), id, enabled)
}

func (a *App) SetBotsGlobalPaused(paused bool) bool {
	if a.bots == nil {
		return false
	}
	a.bots.SetGlobalPaused(paused)
	return a.bots.GlobalPaused()
}

func (a *App) TriggerBotRun(botID, prompt string) (bots.BotRun, error) {
	if a.bots == nil {
		return bots.BotRun{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.TriggerRun(context.Background(), botID, bots.OriginPerson, prompt)
}

func (a *App) CancelBotRun(runID string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.CancelRun(context.Background(), runID)
}

func (a *App) ResolveBotNeedsInput(runID string, approve bool, note string) (bots.BotRun, error) {
	if a.bots == nil {
		return bots.BotRun{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.ResolveNeedsInput(context.Background(), runID, approve, note)
}

func (a *App) ListBotRuns(botID string, limit int) ([]bots.BotRun, error) {
	if a.bots == nil {
		return nil, nil
	}
	return a.bots.ListRuns(context.Background(), botID, limit)
}

func (a *App) GetBotMemory(botID string) map[string]any {
	if a.bots == nil {
		return map[string]any{"memoryFile": "", "entries": []bots.BotMemoryEntry{}}
	}
	entries, _ := a.bots.ListMemory(context.Background(), botID)
	return map[string]any{
		"memoryFile": a.bots.ReadBotMemoryFile(botID),
		"entries":    entries,
	}
}

func (a *App) QueueQuotaResume(targetKind, targetID, driver, account, resumeAtISO, prompt string) (bots.QuotaResumeItem, error) {
	if a.bots == nil {
		return bots.QuotaResumeItem{}, fmt.Errorf("bots engine unavailable")
	}
	resumeAt, err := time.Parse(time.RFC3339, resumeAtISO)
	if err != nil {
		resumeAt = time.Now().Add(time.Hour)
	}
	return a.bots.QueueQuotaResume(context.Background(), bots.QuotaResumeItem{
		TargetKind: targetKind,
		TargetID:   targetID,
		Driver:     driver,
		Account:    account,
		ResumeAt:   resumeAt,
		Prompt:     prompt,
	})
}

func (a *App) CancelQuotaResume(id string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.CancelQuotaResume(context.Background(), id)
}

func (a *App) GetPresenceStatus() (presence.Status, error) {
	if a.presence == nil {
		return presence.Status{}, nil
	}
	return a.presence.Status(context.Background())
}

func (a *App) SetPresenceEnabled(enabled bool) (presence.Status, error) {
	_ = a.SetUserPreference(presencePrefKey, strconv.FormatBool(enabled))
	if a.presence != nil {
		a.presence.SetEnabled(enabled)
		return a.presence.Status(context.Background())
	}
	return presence.Status{Enabled: enabled}, nil
}

func (a *App) WipePresenceData() (presence.Status, error) {
	if a.presence != nil {
		_ = a.presence.Wipe(context.Background())
		return a.presence.Status(context.Background())
	}
	return presence.Status{}, nil
}

func (a *App) GetBotsMCPEndpoint() botsmcp.EndpointInfo {
	if a.botsMCP == nil {
		return botsmcp.EndpointInfo{}
	}
	return a.botsMCP.Endpoint()
}
