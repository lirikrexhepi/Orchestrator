package main

import (
	"context"
	"encoding/json"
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
	botsChangedChannel  = "bots:changed"
	botRunEventChannel  = "bots:run_event"
	quotaLimitChannel   = "quota:limit_hit"
	presencePrefKey       = "presence.tracking.enabled"
	botsMCPEnabledKey     = "bots.mcp.enabled"
	botsAllowedDriversKey = "bots.allowed_drivers"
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

	vault := bots.NewSecretVault(filepath.Join(configRoot(), "bots_secrets.json"))
	a.bots = bots.NewEngine(bots.EngineOptions{
		Store:    bots.NewStore(a.db.Raw()),
		BotsRoot: filepath.Join(configRoot(), "bots"),
		Vault:    vault,
		Runner:   &appBotRunner{app: a},
		Quota:    a.botQuotaSnapshot,
		Idle:     a.presence,
		InteractiveActive: func() bool {
			return a.hasInteractiveTurn()
		},
		OnChanged: func() {
			a.emit(botsChangedChannel)
		},
		OnRunEvent: func(ev bots.RunEvent) {
			a.emit(botRunEventChannel, ev)
		},
	})
	if pref, err := a.GetUserPreference(botsAllowedDriversKey); err == nil && strings.TrimSpace(pref) != "" {
		var allowed []string
		if err := json.Unmarshal([]byte(pref), &allowed); err == nil {
			a.bots.SetAllowedDrivers(allowed)
		}
	}
	a.botsMCP = botsmcp.NewServer(a.bots)
	a.botsMCP.SetDiscoveryPath(filepath.Join(configRoot(), "bots_mcp.json"))
}

func (a *App) startBots() {
	if a.presence != nil {
		a.presence.Start(time.Minute)
	}
	if a.bots != nil {
		a.bots.Start(30 * time.Second)
	}
	if a.botsMCP != nil {
		if pref, err := a.GetUserPreference(botsMCPEnabledKey); err != nil || pref != "false" {
			if err := a.botsMCP.Start(); err != nil {
				logger.Warnf("BotsMCP", "failed to start orchestrator-bots MCP: %v", err)
			}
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

// observeQuotaEvent detects usage/rate-limit errors on interactive chat threads
// and notifies the frontend with the exact parsed reset time so the user can
// click "Resume at reset" in one click.
func (a *App) observeQuotaEvent(event domain.RuntimeEvent) {
	if a == nil || strings.HasPrefix(event.ThreadID, "bot-") {
		return
	}
	switch event.Kind {
	case domain.EventTurnFailed:
		if !bots.IsQuotaError(event.Error) {
			return
		}
		live := a.botQuotaSnapshot(string(event.Driver), event.Account)
		resetsAt, ok := bots.ParseQuotaResetTime(time.Now(), event.Error, live.ResetsAt)
		if !ok {
			return
		}
		a.emit(quotaLimitChannel, map[string]any{
			"threadId": event.ThreadID,
			"driver":   string(event.Driver),
			"account":  event.Account,
			"resetsAt": resetsAt.UTC().Format(time.RFC3339),
			"message":  event.Error,
		})
	case domain.EventRateLimit:
		var resetsAt time.Time
		for _, lim := range event.RateLimits {
			if lim.UsedPercent != nil && *lim.UsedPercent >= 100 && lim.ResetsAt > 0 {
				if lim.ResetsAt > 1e12 {
					resetsAt = time.UnixMilli(lim.ResetsAt)
				} else {
					resetsAt = time.Unix(lim.ResetsAt, 0)
				}
				break
			}
		}
		if resetsAt.IsZero() {
			return
		}
		a.emit(quotaLimitChannel, map[string]any{
			"threadId": event.ThreadID,
			"driver":   string(event.Driver),
			"account":  event.Account,
			"resetsAt": resetsAt.UTC().Format(time.RFC3339),
			"message":  "Usage limit reached",
		})
	}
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
// with live event streaming, real parked approvals/questions, turn caps, and secret scrubbing.
type appBotRunner struct {
	app *App
}

func (r *appBotRunner) ExecuteBotRun(ctx context.Context, req bots.RunRequest) bots.RunResult {
	if r.app == nil || r.app.manager == nil {
		return bots.RunResult{Err: fmt.Errorf("session manager unavailable")}
	}
	threadID := "bot-" + req.RunID
	driver := domain.DriverKind(req.Driver)
	if driver == "" {
		driver = domain.DriverKind(req.Bot.Driver)
	}
	if driver == "" {
		driver = domain.DriverAntigravity
	}
	model := req.Model
	if model == "" {
		model = req.Bot.Model
	}
	perm := domain.PermissionMode("full")
	if req.Bot.ApprovalMode == bots.ApprovalReview {
		perm = domain.PermissionMode("ask")
	}

	// Register vault secrets for scrubbing on this bot thread so accidental echoes never leak.
	if r.app.bots != nil && r.app.bots.Vault() != nil {
		for _, name := range r.app.bots.Vault().ListNames() {
			if val, ok := r.app.bots.Vault().Get(name); ok {
				r.app.manager.RegisterThreadSecret(threadID, val)
			}
		}
	}

	startInput := domain.SessionStartInput{
		ThreadID:   threadID,
		Account:    req.Bot.Account,
		Model:      model,
		Cwd:        req.Cwd,
		Permission: perm,
		Resume:     req.ResumeSessionID,
	}
	sess, err := r.app.manager.Start(ctx, driver, startInput)
	if err != nil && startInput.Resume != "" {
		// Previous provider session expired or moved — fall back cleanly to a fresh session.
		logger.Warnf("Bots", "resume session %s failed for bot %s (%v); starting fresh", startInput.Resume, req.Bot.ID, err)
		startInput.Resume = ""
		sess, err = r.app.manager.Start(ctx, driver, startInput)
	}
	if err != nil {
		return bots.RunResult{ThreadID: threadID, Err: err}
	}
	providerSessionID := sess.ProviderSessionID
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = r.app.manager.Stop(stopCtx, threadID)
		cancel()
	}()

	var promptParts []string
	if req.MemoryPath != "" {
		promptParts = append(promptParts, fmt.Sprintf(
			"You are %s, an autonomous Orchestrator Bot running in an isolated workspace (%s).\n"+
				"Your isolated memory file is: %s (read/update it to track handled items; never touch normal agent memory).\n"+
				"Finish with a concise 1-2 sentence summary of what you did.",
			req.Bot.Name, req.Cwd, req.MemoryPath,
		))
	}
	if req.Bot.AllowBrowser {
		promptParts = append(promptParts,
			"Browser access is enabled for this bot: you may use the Orchestrator browser_* tools to inspect pages and interact with web apps.",
		)
	}
	if len(req.Bot.AllowedSecrets) > 0 {
		promptParts = append(promptParts, fmt.Sprintf(
			"Allowed vault secrets (names only — raw values are never exposed): %s.\n"+
				"To type a secret into a browser login field without seeing it, pass {{SECRET:NAME}} to browser_type.\n"+
				"To run a command with these secrets injected as environment variables, call the orchestrator-bots MCP tool bot_exec_with_secrets.",
			strings.Join(req.Bot.AllowedSecrets, ", "),
		))
	}
	if req.ResumeSessionID == "" && strings.TrimSpace(req.Bot.CompactionSummary) != "" {
		promptParts = append(promptParts, "<compacted_context>\n"+strings.TrimSpace(req.Bot.CompactionSummary)+"\n</compacted_context>")
	}
	sysInstr := strings.TrimSpace(req.Bot.SystemPrompt)
	taskPrompt := strings.TrimSpace(req.Prompt)
	if sysInstr != "" && sysInstr != taskPrompt {
		promptParts = append(promptParts, "<bot_instructions>\n"+sysInstr+"\n</bot_instructions>")
	}
	if taskPrompt != "" {
		promptParts = append(promptParts, taskPrompt)
	}
	prompt := strings.Join(promptParts, "\n\n")

	events, unsub := r.app.manager.Bus().Subscribe()
	defer unsub()

	if err := r.app.manager.Send(ctx, domain.SendTurnInput{
		ThreadID: threadID,
		TurnID:   "bot-turn-" + req.RunID,
		Text:     prompt,
	}); err != nil {
		return bots.RunResult{ThreadID: threadID, Err: err}
	}

	emitEv := func(ev bots.RunEvent) {
		if req.OnEvent != nil {
			req.OnEvent(ev)
		}
	}

	var reply strings.Builder
	var tokens int64
	var turns int
	artifactSet := map[string]struct{}{}
	var artifacts []string
	recordArtifact := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if _, dup := artifactSet[p]; !dup {
			artifactSet[p] = struct{}{}
			artifacts = append(artifacts, p)
		}
	}

	for {
		select {
		case <-ctx.Done():
			return bots.RunResult{
				ThreadID:   threadID,
				SessionID:  providerSessionID,
				Summary:    summarizeReply(reply.String()),
				Artifacts:  artifacts,
				TurnCount:  turns,
				TokensUsed: tokens,
				Err:        ctx.Err(),
			}
		case ev, ok := <-events:
			if !ok {
				return bots.RunResult{
					ThreadID:   threadID,
					SessionID:  providerSessionID,
					Summary:    summarizeReply(reply.String()),
					Artifacts:  artifacts,
					TurnCount:  turns,
					TokensUsed: tokens,
				}
			}
			if ev.ThreadID != threadID {
				continue
			}
			switch ev.Kind {
			case domain.EventAgentMessage:
				reply.WriteString(ev.Text)
				emitEv(bots.RunEvent{Kind: "message", Text: ev.Text, Delta: ev.Delta, At: ev.At})
			case domain.EventAgentThought:
				emitEv(bots.RunEvent{Kind: "thought", Text: ev.Text, Delta: ev.Delta, At: ev.At})
			case domain.EventUsage:
				if ev.Usage != nil {
					tokens += ev.Usage.InputTokens + ev.Usage.OutputTokens
				}
			case domain.EventToolCall:
				if ev.Tool != nil {
					emitEv(bots.RunEvent{
						Kind:       "tool_call",
						ToolName:   ev.Tool.Name,
						ToolTarget: ev.Tool.Target,
						ToolStatus: string(ev.Tool.Status),
						At:         ev.At,
					})
					if isArtifactWriteTool(ev.Tool.Name, ev.Tool.Category) {
						if p := extractToolPath(ev.Tool); p != "" {
							recordArtifact(p)
						}
					}
				}
			case domain.EventToolResult:
				turns++
				if ev.Tool != nil {
					emitEv(bots.RunEvent{
						Kind:       "tool_result",
						ToolName:   ev.Tool.Name,
						ToolTarget: ev.Tool.Target,
						ToolStatus: string(ev.Tool.Status),
						At:         ev.At,
					})
					if ev.Tool.Status == domain.ToolFailed && r.app.bots != nil {
						if r.app.bots.ObserveToolError(req.RunID, ev.Tool.Name, ev.Tool.Output) {
							return bots.RunResult{
								ThreadID:   threadID,
								Summary:    "Stopped by Sentinel (repeated tool failure)",
								Artifacts:  artifacts,
								TurnCount:  turns,
								TokensUsed: tokens,
								Err:        fmt.Errorf("sentinel tripped on %s", ev.Tool.Name),
							}
						}
					}
				}
				if req.MaxTurns > 0 && turns >= req.MaxTurns {
					_ = r.app.manager.Interrupt(context.Background(), threadID)
					return bots.RunResult{
						ThreadID:   threadID,
						Summary:    fmt.Sprintf("Stopped at max turn cap (%d turns)", req.MaxTurns),
						Artifacts:  artifacts,
						TurnCount:  turns,
						TokensUsed: tokens,
						Err:        fmt.Errorf("max turns per run reached (%d)", req.MaxTurns),
					}
				}
			case domain.EventApprovalRequest:
				if ev.Approval != nil && req.OnParkInput != nil {
					title := strings.TrimSpace(ev.Approval.Title)
					if title == "" {
						if ev.Approval.Tool != nil && ev.Approval.Tool.Name != "" {
							title = "Approve " + ev.Approval.Tool.Name
						} else {
							title = "Approval required"
						}
					}
					req.OnParkInput(bots.ParkedInput{
						ThreadID:  threadID,
						RequestID: ev.Approval.RequestID,
						Kind:      "approval",
						Title:     title,
						Detail:    ev.Approval.Detail,
						Options:   []string{"Approve", "Deny"},
						At:        ev.At,
					})
				}
			case domain.EventApprovalResolved:
				if req.OnClearInput != nil {
					reqID := ""
					if ev.Approval != nil {
						reqID = ev.Approval.RequestID
					}
					req.OnClearInput(reqID)
				}
			case domain.EventQuestionAsked:
				if ev.Question != nil && req.OnParkInput != nil {
					title := "Bot asked a question"
					var opts []string
					if len(ev.Question.Questions) > 0 {
						title = ev.Question.Questions[0].Question
						opts = ev.Question.Questions[0].Options
					}
					req.OnParkInput(bots.ParkedInput{
						ThreadID:  threadID,
						RequestID: ev.Question.RequestID,
						Kind:      "question",
						Title:     title,
						Options:   opts,
						At:        ev.At,
					})
				}
			case domain.EventQuestionAnswered:
				if req.OnClearInput != nil {
					reqID := ""
					if ev.Question != nil {
						reqID = ev.Question.RequestID
					}
					req.OnClearInput(reqID)
				}
			case domain.EventRateLimit:
				live := r.app.botQuotaSnapshot(string(driver), req.Bot.Account)
				resetsAt, _ := bots.ParseQuotaResetTime(time.Now(), "rate limit", live.ResetsAt)
				return bots.RunResult{
					ThreadID:      threadID,
					Artifacts:     artifacts,
					TurnCount:     turns,
					TokensUsed:    tokens,
					QuotaHit:      true,
					QuotaResetsAt: resetsAt,
					Summary:       "Paused at provider usage limit",
				}
			case domain.EventTurnCompleted:
				return bots.RunResult{
					ThreadID:   threadID,
					SessionID:  providerSessionID,
					Summary:    summarizeReply(reply.String()),
					Artifacts:  artifacts,
					TurnCount:  turns,
					TokensUsed: tokens,
				}
			case domain.EventTurnFailed:
				live := r.app.botQuotaSnapshot(string(driver), req.Bot.Account)
				if resetsAt, isQuota := bots.ParseQuotaResetTime(time.Now(), ev.Error, live.ResetsAt); isQuota {
					return bots.RunResult{
						ThreadID:      threadID,
						SessionID:     providerSessionID,
						Artifacts:     artifacts,
						TurnCount:     turns,
						TokensUsed:    tokens,
						QuotaHit:      true,
						QuotaResetsAt: resetsAt,
						Summary:       "Paused at usage limit",
					}
				}
				return bots.RunResult{
					ThreadID:   threadID,
					SessionID:  providerSessionID,
					Summary:    summarizeReply(reply.String()),
					Artifacts:  artifacts,
					TurnCount:  turns,
					TokensUsed: tokens,
					Err:        fmt.Errorf("%s", ev.Error),
				}
			}
		}
	}
}

func (r *appBotRunner) ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error {
	if r.app == nil {
		return fmt.Errorf("app unavailable")
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = "Usage quota has reset — please continue where you left off."
	}
	// Use SendTurn so even a thread closed before PC reboot is cleanly resumed from history!
	return r.app.SendTurn(domain.SendTurnInput{
		ThreadID: threadID,
		TurnID:   fmt.Sprintf("quota-resume-%d", time.Now().UnixMilli()),
		Text:     prompt,
	})
}

func (r *appBotRunner) RespondApproval(ctx context.Context, threadID, requestID, decision string) error {
	if r.app == nil || r.app.manager == nil {
		return fmt.Errorf("session manager unavailable")
	}
	return r.app.manager.Respond(ctx, threadID, requestID, domain.ApprovalDecision(decision))
}

func (r *appBotRunner) RespondQuestion(ctx context.Context, threadID, requestID string, answers []string) error {
	if r.app == nil || r.app.manager == nil {
		return fmt.Errorf("session manager unavailable")
	}
	return r.app.manager.RespondQuestion(ctx, threadID, requestID, answers)
}

func summarizeReply(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for _, line := range lines {
		clean := strings.TrimSpace(strings.TrimLeft(line, "#-* "))
		if clean != "" {
			if len(clean) > 140 {
				return clean[:140] + "…"
			}
			return clean
		}
	}
	return "Completed"
}

// --- Thin Wails Bindings for Bot Mode, Triggers, Worktrees, Secrets, & Presence ---

func (a *App) GetBotsOverview() (bots.Overview, error) {
	if a.bots == nil {
		return bots.Overview{
			Bots:       []bots.Bot{},
			Digest:     []bots.DigestRow{},
			QuotaQueue: []bots.QuotaResumeItem{},
			Rooms:      []bots.BotRoom{},
		}, nil
	}
	return a.bots.Overview(context.Background())
}

func (a *App) ResetBotSession(botID string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.ResetBotSession(context.Background(), botID)
}

func (a *App) CompactBotSession(botID string) (string, error) {
	if a.bots == nil {
		return "", fmt.Errorf("bots engine unavailable")
	}
	return a.bots.CompactBotSession(context.Background(), botID)
}

func (a *App) ListBotRooms() ([]bots.BotRoom, error) {
	if a.bots == nil {
		return []bots.BotRoom{}, nil
	}
	return a.bots.ListRooms(context.Background())
}

func (a *App) SaveBotRoom(room bots.BotRoom) (bots.BotRoom, error) {
	if a.bots == nil {
		return bots.BotRoom{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.CreateOrUpdateRoom(context.Background(), room)
}

func (a *App) DeleteBotRoom(id string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.DeleteRoom(context.Background(), id)
}

func (a *App) ListBotRoomMessages(roomID string, limit int) ([]bots.BotRoomMessage, error) {
	if a.bots == nil {
		return []bots.BotRoomMessage{}, nil
	}
	return a.bots.ListRoomMessages(context.Background(), roomID, limit)
}

func (a *App) PostBotRoomMessage(roomID, text string) (bots.BotRoomMessage, error) {
	if a.bots == nil {
		return bots.BotRoomMessage{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.PostRoomMessage(context.Background(), roomID, text)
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

func (a *App) GetBotAllowedDrivers() []string {
	if a.bots == nil {
		return []string{}
	}
	return a.bots.AllowedDrivers()
}

func (a *App) SetBotAllowedDrivers(drivers []string) ([]string, error) {
	if a.bots == nil {
		return []string{}, nil
	}
	a.bots.SetAllowedDrivers(drivers)
	clean := a.bots.AllowedDrivers()
	raw, _ := json.Marshal(clean)
	_ = a.SetUserPreference(botsAllowedDriversKey, string(raw))
	return clean, nil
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

func (a *App) ListBotParkedInputs() []bots.ParkedInput {
	if a.bots == nil {
		return []bots.ParkedInput{}
	}
	return a.bots.ListParkedInputs()
}

func (a *App) RespondBotParkedInput(runID, requestID, decision string, answers []string) error {
	if a.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	return a.bots.RespondParkedInput(context.Background(), runID, requestID, decision, answers)
}

func (a *App) ListBotRuns(botID string, limit int) ([]bots.BotRun, error) {
	if a.bots == nil {
		return []bots.BotRun{}, nil
	}
	return a.bots.ListRuns(context.Background(), botID, limit)
}

func (a *App) GetBotRunTranscript(runID string) []bots.RunEvent {
	if a.bots == nil {
		return []bots.RunEvent{}
	}
	return a.bots.GetRunTranscript(context.Background(), runID)
}

func (a *App) GetBotRunDiff(runID string) (bots.WorktreeDiff, error) {
	if a.bots == nil {
		return bots.WorktreeDiff{}, nil
	}
	return a.bots.GetRunDiff(context.Background(), runID)
}

func (a *App) MergeBotRunWorktree(runID, commitMsg string, push bool) error {
	if a.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	return a.bots.MergeRunWorktree(context.Background(), runID, commitMsg, push)
}

func (a *App) DiscardBotRunWorktree(runID string) error {
	if a.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	return a.bots.DiscardRunWorktree(context.Background(), runID)
}

func (a *App) SaveBotTrigger(trig bots.BotTrigger) (bots.BotTrigger, error) {
	if a.bots == nil {
		return bots.BotTrigger{}, fmt.Errorf("bots engine unavailable")
	}
	return a.bots.SaveTrigger(context.Background(), trig)
}

func (a *App) ListBotTriggers(botID string) ([]bots.BotTrigger, error) {
	if a.bots == nil {
		return []bots.BotTrigger{}, nil
	}
	return a.bots.ListTriggers(context.Background(), botID)
}

func (a *App) DeleteBotTrigger(id string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.DeleteTrigger(context.Background(), id)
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

func (a *App) SaveBotMemoryFile(botID, content string) error {
	if a.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	return a.bots.WriteBotMemoryFile(botID, content)
}

func (a *App) DeleteBotMemoryKey(botID, key string) error {
	if a.bots == nil {
		return nil
	}
	return a.bots.DeleteMemory(context.Background(), botID, key)
}

func (a *App) SetBotSecret(name, value string) error {
	if a.bots == nil || a.bots.Vault() == nil {
		return fmt.Errorf("bot secret vault unavailable")
	}
	return a.bots.Vault().Set(name, value)
}

func (a *App) DeleteBotSecret(name string) error {
	if a.bots == nil || a.bots.Vault() == nil {
		return nil
	}
	return a.bots.Vault().Delete(name)
}

func (a *App) ListBotSecrets() []string {
	if a.bots == nil || a.bots.Vault() == nil {
		return []string{}
	}
	return a.bots.Vault().ListNames()
}

func (a *App) QueueQuotaResume(targetKind, targetID, driver, account, resumeAtISO, prompt string) (bots.QuotaResumeItem, error) {
	if a.bots == nil {
		return bots.QuotaResumeItem{}, fmt.Errorf("bots engine unavailable")
	}
	resumeAt, err := time.Parse(time.RFC3339, resumeAtISO)
	if err != nil {
		resumeAt = time.Now().Add(30 * time.Minute)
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

func (a *App) GetPresenceSlots() ([]presence.Slot, error) {
	if a.presence == nil {
		return []presence.Slot{}, nil
	}
	return a.presence.Slots(context.Background())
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
