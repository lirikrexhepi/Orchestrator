package bots

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RunRequest is handed to the decoupled Runner to execute a single bot turn.
type RunRequest struct {
	Bot          Bot
	RunID        string
	Cwd          string
	MemoryPath   string
	Prompt       string
	ResumeThread string
}

// RunResult is returned by Runner when a bot execution finishes, pauses, or hits quota.
type RunResult struct {
	ThreadID      string
	Summary       string
	NeedsInput    string
	Artifacts     []string
	TurnCount     int
	TokensUsed    int64
	QuotaHit      bool
	QuotaResetsAt time.Time
	Err           error
}

// Runner abstracts agent session execution so internal/bots never imports Wails or UI code.
type Runner interface {
	ExecuteBotRun(ctx context.Context, req RunRequest) RunResult
	ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error
}

// QuotaChecker provides live subscription quota info per driver/account.
type QuotaChecker func(driver, account string) QuotaSnapshot

// IdleScorer returns 0..1 indicating how idle this hour typically is (implemented by *presence.Tracker).
type IdleScorer interface {
	CurrentIdleScore(ctx context.Context) float64
}

type EngineOptions struct {
	Store             *Store
	BotsRoot          string
	Runner            Runner
	Quota             QuotaChecker
	Idle              IdleScorer
	InteractiveActive func() bool
	OnChanged         func()
	Now               func() time.Time
}

// Engine is the self-contained Orchestrator Bot runtime, scheduler, and state machine.
type Engine struct {
	store             *Store
	botsRoot          string
	runner            Runner
	quota             QuotaChecker
	idle              IdleScorer
	interactiveActive func() bool
	onChanged         func()
	now               func() time.Time

	sentinel     *Sentinel
	globalPaused atomic.Bool

	mu          sync.Mutex
	activeRuns  map[string]context.CancelFunc // runID -> cancel
	botActive   map[string]string             // botID -> runID
	schedCancel context.CancelFunc
}

func NewEngine(opts EngineOptions) *Engine {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Engine{
		store:             opts.Store,
		botsRoot:          opts.BotsRoot,
		runner:            opts.Runner,
		quota:             opts.Quota,
		idle:              opts.Idle,
		interactiveActive: opts.InteractiveActive,
		onChanged:         opts.OnChanged,
		now:               nowFn,
		sentinel:          NewSentinel(3),
		activeRuns:        make(map[string]context.CancelFunc),
		botActive:         make(map[string]string),
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func (e *Engine) notify() {
	if e != nil && e.onChanged != nil {
		e.onChanged()
	}
}

func (e *Engine) GlobalPaused() bool {
	return e != nil && e.globalPaused.Load()
}

func (e *Engine) SetGlobalPaused(paused bool) {
	if e == nil {
		return
	}
	e.globalPaused.Store(paused)
	e.notify()
}

func (e *Engine) HasActiveRuns() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.activeRuns) > 0
}

// Start recovers interrupted runs from SQLite and starts the background scheduler loop.
func (e *Engine) Start(tickInterval time.Duration) {
	if e == nil || e.store == nil {
		return
	}
	_ = e.store.RecoverInterruptedRuns(context.Background(), e.now())
	if tickInterval <= 0 {
		tickInterval = 30 * time.Second
	}

	e.mu.Lock()
	if e.schedCancel != nil {
		e.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.schedCancel = cancel
	e.mu.Unlock()

	go func() {
		// Immediate boot pass for on_boot bots & due quota resumes.
		e.Tick(ctx, true)
		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				e.Tick(ctx, false)
			}
		}
	}()
}

func (e *Engine) Stop() {
	if e == nil {
		return
	}
	e.mu.Lock()
	schedCancel := e.schedCancel
	e.schedCancel = nil
	cancels := make([]context.CancelFunc, 0, len(e.activeRuns))
	for _, c := range e.activeRuns {
		cancels = append(cancels, c)
	}
	e.mu.Unlock()

	if schedCancel != nil {
		schedCancel()
	}
	for _, c := range cancels {
		c()
	}
}

// CreateOrUpdateBot validates defaults, creates the bot's isolated home, and saves to SQLite.
func (e *Engine) CreateOrUpdateBot(ctx context.Context, bot Bot) (Bot, error) {
	now := e.now()
	bot.Name = strings.TrimSpace(bot.Name)
	if bot.Name == "" {
		return Bot{}, fmt.Errorf("bot name is required")
	}
	if bot.ID == "" {
		bot.ID = newID("bot")
		bot.CreatedAt = now
	} else if existing, ok, _ := e.store.GetBot(ctx, bot.ID); ok {
		bot.CreatedAt = existing.CreatedAt
	} else if bot.CreatedAt.IsZero() {
		bot.CreatedAt = now
	}
	bot.UpdatedAt = now
	if bot.Kind == "" {
		bot.Kind = KindGeneral
	}
	if bot.ApprovalMode == "" {
		bot.ApprovalMode = ApprovalReview
	}
	if bot.Icon == "" {
		bot.Icon = "bot"
	}
	if bot.Driver == "" {
		bot.Driver = "antigravity"
	}
	if bot.MaxTurnsPerRun <= 0 {
		bot.MaxTurnsPerRun = 25
	}
	if bot.MaxRunsPerHour <= 0 {
		bot.MaxRunsPerHour = 6
	}
	if bot.MaxConsecutiveFails <= 0 {
		bot.MaxConsecutiveFails = 3
	}
	if bot.Schedule.QuotaReservePct <= 0 {
		bot.Schedule.QuotaReservePct = 25
	}
	if bot.Schedule.UseItOrLoseItMins <= 0 {
		bot.Schedule.UseItOrLoseItMins = 90
	}

	if e.botsRoot != "" {
		if _, _, _, err := EnsureBotHome(e.botsRoot, bot.ID); err != nil {
			return Bot{}, err
		}
	}
	if err := e.store.SaveBot(ctx, bot); err != nil {
		return Bot{}, err
	}
	e.notify()
	return bot, nil
}

func (e *Engine) ListBots(ctx context.Context) ([]Bot, error) {
	return e.store.ListBots(ctx)
}

func (e *Engine) GetBot(ctx context.Context, id string) (Bot, bool, error) {
	return e.store.GetBot(ctx, id)
}

func (e *Engine) DeleteBot(ctx context.Context, id string) error {
	if err := e.store.DeleteBot(ctx, id); err != nil {
		return err
	}
	e.notify()
	return nil
}

func (e *Engine) SetBotEnabled(ctx context.Context, id string, enabled bool) (Bot, error) {
	bot, ok, err := e.store.GetBot(ctx, id)
	if err != nil {
		return Bot{}, err
	}
	if !ok {
		return Bot{}, fmt.Errorf("bot not found: %s", id)
	}
	bot.Enabled = enabled
	if enabled {
		bot.ConsecutiveFails = 0
	}
	bot.UpdatedAt = e.now()
	if err := e.store.SaveBot(ctx, bot); err != nil {
		return Bot{}, err
	}
	e.notify()
	return bot, nil
}

func (e *Engine) ListRuns(ctx context.Context, botID string, limit int) ([]BotRun, error) {
	return e.store.ListRuns(ctx, botID, limit)
}

func (e *Engine) ListMemory(ctx context.Context, botID string) ([]BotMemoryEntry, error) {
	return e.store.ListMemory(ctx, botID)
}

func (e *Engine) PutMemory(ctx context.Context, botID, key, valueJSON string) error {
	return e.store.PutMemory(ctx, botID, key, valueJSON, e.now())
}

// QueueQuotaResume schedules an automatic resume once the provider's quota resets.
func (e *Engine) QueueQuotaResume(ctx context.Context, item QuotaResumeItem) (QuotaResumeItem, error) {
	if item.ID == "" {
		item.ID = newID("qr")
	}
	if item.Status == "" {
		item.Status = "waiting"
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = e.now()
	}
	if err := e.store.SaveQuotaResume(ctx, item); err != nil {
		return QuotaResumeItem{}, err
	}
	e.notify()
	return item, nil
}

func (e *Engine) CancelQuotaResume(ctx context.Context, id string) error {
	if err := e.store.UpdateQuotaResumeStatus(ctx, id, "cancelled"); err != nil {
		return err
	}
	e.notify()
	return nil
}

// quotaAllowsStart enforces the Quota Reserve Floor with a Use-It-Or-Lose-It bypass
// when reset is imminent (< UseItOrLoseItMins).
func (e *Engine) quotaAllowsStart(bot Bot) (allowed bool, resetsAt time.Time) {
	if e.quota == nil {
		return true, time.Time{}
	}
	snap := e.quota(bot.Driver, bot.Account)
	if !snap.Known {
		return true, time.Time{}
	}
	if snap.RemainingPct <= 1 {
		return false, snap.ResetsAt
	}
	// Use-it-or-lose-it window: if quota resets soon, allow burning remaining capacity.
	if !snap.ResetsAt.IsZero() && bot.Schedule.UseItOrLoseItMins > 0 {
		untilReset := snap.ResetsAt.Sub(e.now())
		if untilReset > 0 && untilReset <= time.Duration(bot.Schedule.UseItOrLoseItMins)*time.Minute {
			return true, snap.ResetsAt
		}
	}
	floor := float64(bot.Schedule.QuotaReservePct)
	if snap.RemainingPct < floor {
		return false, snap.ResetsAt
	}
	return true, snap.ResetsAt
}

// TriggerRun enqueues and asynchronously executes a bot run while enforcing rate limits,
// quota floors, and workspace/worktree isolation.
func (e *Engine) TriggerRun(ctx context.Context, botID string, origin RunOrigin, promptOverride string) (BotRun, error) {
	bot, ok, err := e.store.GetBot(ctx, botID)
	if err != nil {
		return BotRun{}, err
	}
	if !ok {
		return BotRun{}, fmt.Errorf("bot not found: %s", botID)
	}
	if origin != OriginPerson && (!bot.Enabled || e.GlobalPaused()) {
		return BotRun{}, fmt.Errorf("bot %q is paused", bot.Name)
	}

	// Enforce per-hour run cap (OpenBot pattern: prevents runaway scripts/triggers).
	recentCount, err := e.store.CountRecentRuns(ctx, bot.ID, e.now().Add(-time.Hour))
	if err == nil && bot.MaxRunsPerHour > 0 && recentCount >= bot.MaxRunsPerHour {
		return BotRun{}, fmt.Errorf("hourly run cap reached (%d/%d) for bot %q", recentCount, bot.MaxRunsPerHour, bot.Name)
	}

	e.mu.Lock()
	if existingRunID, busy := e.botActive[bot.ID]; busy {
		e.mu.Unlock()
		return BotRun{}, fmt.Errorf("bot %q already has an active run (%s)", bot.Name, existingRunID)
	}
	e.mu.Unlock()

	now := e.now()
	prompt := strings.TrimSpace(promptOverride)
	if prompt == "" {
		prompt = bot.SystemPrompt
	}

	run := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Origin:         origin,
		Status:         StatusQueued,
		PromptSnapshot: prompt,
		CreatedAt:      now,
	}

	// Non-manual runs respect quota reserve floor.
	if origin != OriginPerson {
		if okQuota, resetsAt := e.quotaAllowsStart(bot); !okQuota {
			run.Status = StatusWaitingQuota
			if !resetsAt.IsZero() {
				run.ResumeAt = &resetsAt
			}
			run.Summary = "Waiting for quota reset"
			if err := e.store.SaveRun(ctx, run); err != nil {
				return BotRun{}, err
			}
			if !resetsAt.IsZero() && bot.Schedule.OnQuotaReset {
				_, _ = e.QueueQuotaResume(ctx, QuotaResumeItem{
					TargetKind: "bot_run",
					TargetID:   run.ID,
					Driver:     bot.Driver,
					Account:    bot.Account,
					ResumeAt:   resetsAt,
					Prompt:     prompt,
				})
			}
			e.notify()
			return run, nil
		}
	}

	if err := e.store.SaveRun(ctx, run); err != nil {
		return BotRun{}, err
	}

	e.launchRun(bot, run)
	return run, nil
}

func (e *Engine) launchRun(bot Bot, run BotRun) {
	runCtx, cancel := context.WithCancel(context.Background())

	e.mu.Lock()
	e.activeRuns[run.ID] = cancel
	e.botActive[bot.ID] = run.ID
	e.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			e.sentinel.ClearRun(run.ID)
			e.mu.Lock()
			delete(e.activeRuns, run.ID)
			if e.botActive[bot.ID] == run.ID {
				delete(e.botActive, bot.ID)
			}
			e.mu.Unlock()
			e.notify()
		}()

		started := e.now()
		run.Status = StatusRunning
		run.StartedAt = &started

		var memPath string
		workDir := bot.Cwd
		if e.botsRoot != "" {
			_, wsDir, mp, err := EnsureBotHome(e.botsRoot, bot.ID)
			if err == nil {
				memPath = mp
				if bot.Kind == KindWorkspace || workDir == "" {
					workDir = wsDir
				}
			}
		}

		// Repo bots run in isolated git worktrees so the user's live tree is untouched.
		if bot.Kind == KindRepo && bot.Cwd != "" && e.botsRoot != "" {
			if wt, branch, err := CreateWorktree(runCtx, bot.Cwd, e.botsRoot, bot, run.ID); err == nil {
				run.WorktreePath = wt
				run.BranchName = branch
				workDir = wt
			}
		}

		_ = e.store.SaveRun(context.Background(), run)
		e.notify()

		if e.runner == nil {
			finished := e.now()
			run.Status = StatusFailed
			run.Outcome = "error"
			run.ErrorText = "no bot runner configured"
			run.FinishedAt = &finished
			_ = e.store.SaveRun(context.Background(), run)
			return
		}

		res := e.runner.ExecuteBotRun(runCtx, RunRequest{
			Bot:        bot,
			RunID:      run.ID,
			Cwd:        workDir,
			MemoryPath: memPath,
			Prompt:     run.PromptSnapshot,
		})

		finished := e.now()
		run.ThreadID = res.ThreadID
		run.Summary = strings.TrimSpace(res.Summary)
		run.Artifacts = res.Artifacts
		run.TurnCount = res.TurnCount
		run.TokensUsed = res.TokensUsed

		switch {
		case res.QuotaHit:
			run.Status = StatusWaitingQuota
			run.Outcome = "quota_hit"
			if !res.QuotaResetsAt.IsZero() {
				t := res.QuotaResetsAt
				run.ResumeAt = &t
			}
			if run.Summary == "" {
				run.Summary = "Paused at usage limit; scheduled to resume at reset"
			}
			if !res.QuotaResetsAt.IsZero() && bot.Schedule.OnQuotaReset {
				_, _ = e.QueueQuotaResume(context.Background(), QuotaResumeItem{
					TargetKind: "bot_run",
					TargetID:   run.ID,
					Driver:     bot.Driver,
					Account:    bot.Account,
					ResumeAt:   res.QuotaResetsAt,
					Prompt:     "Continue from where you hit the usage limit.",
				})
			}
		case res.NeedsInput != "":
			run.Status = StatusNeedsInput
			run.Outcome = "needs_input"
			run.NeedsInputMsg = res.NeedsInput
		case res.Err != nil:
			if runCtx.Err() != nil {
				run.Status = StatusCancelled
				run.Outcome = "cancelled"
			} else {
				run.Status = StatusFailed
				run.Outcome = "failed"
				run.ErrorText = res.Err.Error()
				bot.ConsecutiveFails++
				if bot.MaxConsecutiveFails > 0 && bot.ConsecutiveFails >= bot.MaxConsecutiveFails {
					bot.Enabled = false
				}
				bot.UpdatedAt = finished
				_ = e.store.SaveBot(context.Background(), bot)
			}
			run.FinishedAt = &finished
		default:
			run.Status = StatusCompleted
			run.Outcome = "done"
			run.FinishedAt = &finished
			if bot.ConsecutiveFails > 0 {
				bot.ConsecutiveFails = 0
				bot.UpdatedAt = finished
				_ = e.store.SaveBot(context.Background(), bot)
			}
		}

		_ = e.store.SaveRun(context.Background(), run)
	}()
}

// CancelRun stops an active bot run.
func (e *Engine) CancelRun(ctx context.Context, runID string) error {
	e.mu.Lock()
	cancel, ok := e.activeRuns[runID]
	e.mu.Unlock()
	if ok {
		cancel()
		return nil
	}
	run, found, err := e.store.GetRun(ctx, runID)
	if err != nil || !found {
		return err
	}
	now := e.now()
	run.Status = StatusCancelled
	run.Outcome = "cancelled"
	run.FinishedAt = &now
	if err := e.store.SaveRun(ctx, run); err != nil {
		return err
	}
	e.notify()
	return nil
}

// ResolveNeedsInput approves or rejects a run parked in needs_input state.
func (e *Engine) ResolveNeedsInput(ctx context.Context, runID string, approve bool, note string) (BotRun, error) {
	run, ok, err := e.store.GetRun(ctx, runID)
	if err != nil {
		return BotRun{}, err
	}
	if !ok {
		return BotRun{}, fmt.Errorf("run not found: %s", runID)
	}
	if !approve {
		now := e.now()
		run.Status = StatusCancelled
		run.Outcome = "rejected"
		run.NeedsInputMsg = ""
		run.FinishedAt = &now
		if err := e.store.SaveRun(ctx, run); err != nil {
			return BotRun{}, err
		}
		e.notify()
		return run, nil
	}
	bot, ok, err := e.store.GetBot(ctx, run.BotID)
	if err != nil || !ok {
		return BotRun{}, fmt.Errorf("bot not found for run %s", runID)
	}
	followUp := strings.TrimSpace(note)
	if followUp == "" {
		followUp = "Approved. Proceed."
	}
	run.NeedsInputMsg = ""
	run.PromptSnapshot = followUp
	_ = e.store.SaveRun(ctx, run)
	e.launchRun(bot, run)
	return run, nil
}

// ObserveToolError lets the runner feed tool failures into Sentinel; if tripped, the run is cancelled.
func (e *Engine) ObserveToolError(runID, toolName, errText string) bool {
	if tripped, _ := e.sentinel.ObserveToolError(runID, toolName, errText); tripped {
		_ = e.CancelRun(context.Background(), runID)
		return true
	}
	return false
}

// Tick evaluates due quota-reset resumes, on-boot triggers, interval schedules, and smart-idle windows.
func (e *Engine) Tick(ctx context.Context, isBoot bool) {
	if e == nil || e.store == nil {
		return
	}
	now := e.now()

	// 1. Always process due quota-reset resumes (even for interactive threads!).
	if items, err := e.store.ListWaitingQuotaResumes(ctx); err == nil {
		for _, item := range items {
			if now.Before(item.ResumeAt) {
				continue
			}
			switch item.TargetKind {
			case "interactive_thread":
				if e.runner != nil {
					if err := e.runner.ResumeInteractiveThread(ctx, item.TargetID, item.Prompt); err == nil {
						_ = e.store.UpdateQuotaResumeStatus(ctx, item.ID, "resumed")
					}
				}
			case "bot_run":
				if e.GlobalPaused() {
					continue
				}
				if run, ok, _ := e.store.GetRun(ctx, item.TargetID); ok {
					if bot, bok, _ := e.store.GetBot(ctx, run.BotID); bok && bot.Enabled {
						_ = e.store.UpdateQuotaResumeStatus(ctx, item.ID, "resumed")
						run.ResumeAt = nil
						if item.Prompt != "" {
							run.PromptSnapshot = item.Prompt
						}
						e.launchRun(bot, run)
					}
				}
			}
		}
	}

	if e.GlobalPaused() {
		return
	}

	botsList, err := e.store.ListBots(ctx)
	if err != nil {
		return
	}
	interactiveBusy := e.interactiveActive != nil && e.interactiveActive()
	idleScore := 0.5
	if e.idle != nil {
		idleScore = e.idle.CurrentIdleScore(ctx)
	}

	for _, bot := range botsList {
		if !bot.Enabled {
			continue
		}
		if interactiveBusy && bot.Schedule.YieldToInteractive {
			continue
		}

		e.mu.Lock()
		_, busy := e.botActive[bot.ID]
		e.mu.Unlock()
		if busy {
			continue
		}

		if isBoot && bot.Schedule.OnBoot {
			_, _ = e.TriggerRun(ctx, bot.ID, OriginSchedule, "")
			continue
		}

		if bot.Schedule.IntervalMinutes > 0 {
			runs, _ := e.store.ListRuns(ctx, bot.ID, 1)
			due := len(runs) == 0 || now.Sub(runs[0].CreatedAt) >= time.Duration(bot.Schedule.IntervalMinutes)*time.Minute
			if due {
				_, _ = e.TriggerRun(ctx, bot.ID, OriginSchedule, "")
				continue
			}
		}

		// Smart Idle: run when learned idle opportunity is high (>= 0.65) and bot hasn't run in last 2 hours.
		if bot.Schedule.SmartIdle && idleScore >= 0.65 {
			runs, _ := e.store.ListRuns(ctx, bot.ID, 1)
			due := len(runs) == 0 || now.Sub(runs[0].CreatedAt) >= 2*time.Hour
			if due {
				_, _ = e.TriggerRun(ctx, bot.ID, OriginSmartIdle, "")
			}
		}
	}
}

// Overview builds the compact snapshot powering Bot Mode's 3-column UI.
func (e *Engine) Overview(ctx context.Context) (Overview, error) {
	botsList, err := e.store.ListBots(ctx)
	if err != nil {
		return Overview{}, err
	}
	queue, _ := e.store.ListWaitingQuotaResumes(ctx)
	digest := make([]DigestRow, 0, len(botsList))

	for _, bot := range botsList {
		runs, _ := e.store.ListRuns(ctx, bot.ID, 1)
		row := DigestRow{
			BotID:    bot.ID,
			BotName:  bot.Name,
			BotIcon:  bot.Icon,
			Enabled:  bot.Enabled,
			Status:   "idle",
			LastDid:  "No runs yet",
			NeedsYou: "No",
		}
		if !bot.Enabled {
			row.Status = "paused"
		}
		if len(runs) > 0 {
			r := runs[0]
			t := r.CreatedAt
			row.LastRunAt = &t
			if r.Summary != "" {
				row.LastDid = r.Summary
			} else if r.ErrorText != "" {
				row.LastDid = r.ErrorText
			} else {
				row.LastDid = string(r.Status)
			}
			switch r.Status {
			case StatusRunning:
				row.Status = "running"
				row.ActiveRunID = r.ID
			case StatusWaitingQuota:
				row.Status = "waiting_quota"
				if r.ResumeAt != nil {
					row.LastDid = "Waiting reset " + r.ResumeAt.Local().Format("3:04 PM")
				}
			case StatusNeedsInput:
				row.Status = "needs_input"
				row.ActiveRunID = r.ID
				if r.NeedsInputMsg != "" {
					row.NeedsYou = r.NeedsInputMsg
				} else {
					row.NeedsYou = "Needs approval"
				}
			}
		}
		digest = append(digest, row)
	}

	return Overview{
		GlobalPaused: e.GlobalPaused(),
		Bots:         botsList,
		Digest:       digest,
		QuotaQueue:   queue,
	}, nil
}

// ReadBotMemoryFile returns the bot's isolated memory.md contents.
func (e *Engine) ReadBotMemoryFile(botID string) string {
	if e == nil || e.botsRoot == "" || botID == "" {
		return ""
	}
	_, _, memFile, err := EnsureBotHome(e.botsRoot, botID)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(memFile)
	if err != nil {
		return ""
	}
	return string(data)
}
