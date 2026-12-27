package bots

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"composer/internal/bots/voice"
	"composer/internal/domain"
)

// ErrUpdateDraining is returned when an automated trigger attempts to start a run
// while an app update is queued and waiting for active work to drain.
var ErrUpdateDraining = errors.New("automated bot runs paused while app update is queued")

// RunRequest is handed to the decoupled Runner to execute a single bot turn.
type RunRequest struct {
	Bot             Bot
	RunID           string
	ParentRunID     string
	Mode            RunMode
	TaskTitle       string
	HumanRooted     bool
	IsWorktree      bool
	Cwd                  string
	MemoryPath           string
	RuntimeNotice        string
	Prompt               string
	Files                []BotFileRef
	ResumeThread         string
	ResumeSessionID string
	Driver               string // allows fallback provider override
	Account              string // resolved single account for this run attempt
	Model                string
	IsFallback           bool
	FallbackInstructions string
	MaxTurns             int
	OnEvent         func(RunEvent)
	OnUsage         func(tokens, inTokens, outTokens, cacheReadTokens int64)
	OnParkInput     func(ParkedInput)
	OnClearInput    func(requestID string)
}

// RunResult is returned by Runner when a bot execution finishes, pauses, or hits quota.
type RunResult struct {
	ThreadID      string
	SessionID     string
	Summary       string
	NeedsInput    string
	Artifacts     []string
	TurnCount       int
	TokensUsed      int64
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	ContextTokens   int64
	ModelUsed       string
	QuotaHit        bool
	QuotaResetsAt time.Time
	Err           error
}

// Runner abstracts agent session execution so internal/bots never imports Wails or UI code.
type Runner interface {
	ExecuteBotRun(ctx context.Context, req RunRequest) RunResult
	ResumeInteractiveThread(ctx context.Context, threadID, prompt string) error
	RespondApproval(ctx context.Context, threadID, requestID, decision string) error
	RespondQuestion(ctx context.Context, threadID, requestID string, answers []string) error
}

// QuotaChecker provides live subscription quota info per driver/account.
type QuotaChecker func(driver, account string) QuotaSnapshot

// ModelChecker reports whether account supports model on driver.
type ModelChecker func(driver, account, model string) bool

// IdleScorer returns 0..1 indicating how idle this hour typically is (implemented by *presence.Tracker).
type IdleScorer interface {
	CurrentIdleScore(ctx context.Context) float64
}

type EngineOptions struct {
	Store             *Store
	BotsRoot          string
	Vault             *SecretVault
	Runner            Runner
	Quota             QuotaChecker
	ModelSupported    ModelChecker
	Idle              IdleScorer
	InteractiveActive func() bool
	OnChanged         func()
	OnRunEvent        func(RunEvent)
	HTTPClient        *http.Client
	Now               func() time.Time
	MaxRunDuration    time.Duration
}

// Engine is the self-contained Orchestrator Bot runtime, scheduler, trigger evaluator, and state machine.
type Engine struct {
	store             *Store
	botsRoot          string
	vault             *SecretVault
	runner            Runner
	quota             QuotaChecker
	modelSupported    ModelChecker
	idle              IdleScorer
	interactiveActive func() bool
	onChanged         func()
	onRunEvent        func(RunEvent)
	httpClient        *http.Client
	now               func() time.Time
	maxRunDuration    time.Duration

	sentinel       *Sentinel
	globalPaused   atomic.Bool
	updateDraining atomic.Bool
	stopping       atomic.Bool
	runWG          sync.WaitGroup

	mu              sync.Mutex
	mergeMu         sync.Mutex
	activeRuns      map[string]context.CancelFunc // runID -> cancel
	botActive       map[string]string             // botID -> active primary runID
	activeWorkers   map[string]int                // botID -> running parallel worker count
	runBot          map[string]string             // active runID -> botID
	threadBot       map[string]string             // threadID ("bot-<runID>") -> botID
	threadCtx       map[string]ThreadContext      // threadID -> full live provenance & role
	parked          map[string]ParkedInput        // runID -> parked approval/question
	pendingRuleCmds map[string]pendingRuleCmd     // runID+"\x00"+requestID -> verified command
	transcripts     map[string][]RunEvent         // runID -> in-memory live events while running
	childParents    map[string]childParentMeta    // childRunID -> parent delegation/worker info
	allowedDrivers  map[string]bool               // empty = all installed CLIs allowed
	accountCursor   map[string]int                // botID -> next rotation offset for multi-account
	steeredNext     map[string]string             // botID -> prioritized queued runID
	lastBeats       map[string][]string           // botID -> recent harness beat lines for next turn context
	recentAcks      map[string][]string           // botID -> recent general acks to avoid repetition
	liveRunUsage       map[string]liveRunTokens // runID -> live in-flight token totals
	lastInteractiveAt  time.Time
	interactiveYielded map[string]bool // runID -> cancelled to yield to interactive work
	schedCancel        context.CancelFunc
}

type liveRunTokens struct {
	botID     string
	driver    string
	account   string
	tokens    int64
	inTokens  int64
	outTokens int64
	cacheRead int64
}

type childParentMeta struct {
	parentRunID    string
	parentBotID    string
	childLabel     string
	lastProgressAt time.Time
}

func NewEngine(opts EngineOptions) *Engine {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	maxDur := opts.MaxRunDuration
	if maxDur < 0 {
		maxDur = 0
	}
	return &Engine{
		store:             opts.Store,
		botsRoot:          opts.BotsRoot,
		vault:             opts.Vault,
		runner:            opts.Runner,
		quota:             opts.Quota,
		modelSupported:    opts.ModelSupported,
		idle:              opts.Idle,
		interactiveActive: opts.InteractiveActive,
		onChanged:         opts.OnChanged,
		onRunEvent:        opts.OnRunEvent,
		httpClient:        opts.HTTPClient,
		now:               nowFn,
		maxRunDuration:    maxDur,
		sentinel:          NewSentinel(3),
		activeRuns:        make(map[string]context.CancelFunc),
		botActive:         make(map[string]string),
		activeWorkers:     make(map[string]int),
		runBot:            make(map[string]string),
		threadBot:         make(map[string]string),
		threadCtx:         make(map[string]ThreadContext),
		parked:            make(map[string]ParkedInput),
		pendingRuleCmds:   make(map[string]pendingRuleCmd),
		transcripts:       make(map[string][]RunEvent),
		childParents:      make(map[string]childParentMeta),
		accountCursor:     make(map[string]int),
		steeredNext:       make(map[string]string),
		lastBeats:         make(map[string][]string),
		recentAcks:        make(map[string][]string),
		liveRunUsage:       make(map[string]liveRunTokens),
		interactiveYielded: make(map[string]bool),
	}
}

// NormalizeBotAccounts merges single account and accountIds into a deduplicated ordered slice.
func NormalizeBotAccounts(account string, accountIDs []string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range accountIDs {
		add(id)
	}
	if len(out) == 0 {
		raw := strings.TrimSpace(account)
		if raw != "" {
			if strings.HasPrefix(raw, "[") {
				var parsed []string
				if json.Unmarshal([]byte(raw), &parsed) == nil {
					for _, id := range parsed {
						add(id)
					}
				}
			} else if strings.Contains(raw, ",") {
				for _, part := range strings.Split(raw, ",") {
					add(part)
				}
			} else {
				add(raw)
			}
		}
	}
	return out
}

func encodeAccountStorage(ids []string) string {
	switch len(ids) {
	case 0:
		return ""
	case 1:
		return ids[0]
	default:
		b, err := json.Marshal(ids)
		if err != nil {
			return ids[0]
		}
		return string(b)
	}
}

// ResolveSingleAccount returns the primary single account ID from a stored Account field.
func ResolveSingleAccount(account string) string {
	ids := NormalizeBotAccounts(account, nil)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// HydrateBotAccounts expands encoded storage into AccountIDs and keeps Account as the primary ID.
func HydrateBotAccounts(b *Bot) {
	if b == nil {
		return
	}
	ids := NormalizeBotAccounts(b.Account, b.AccountIDs)
	b.AccountIDs = ids
	if len(ids) > 0 {
		b.Account = ids[0]
	} else {
		b.Account = ""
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

func (e *Engine) Vault() *SecretVault {
	if e == nil {
		return nil
	}
	return e.vault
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

func (e *Engine) UpdateDraining() bool {
	return e != nil && e.updateDraining.Load()
}

func (e *Engine) SetUpdateDraining(draining bool) {
	if e == nil {
		return
	}
	e.updateDraining.Store(draining)
}

// SetAllowedDrivers restricts which CLI providers bots are allowed to run or fail over to.
// Passing an empty slice allows all installed providers.
func (e *Engine) SetAllowedDrivers(drivers []string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	if len(drivers) == 0 {
		e.allowedDrivers = nil
	} else {
		m := make(map[string]bool, len(drivers))
		for _, d := range drivers {
			k := strings.ToLower(strings.TrimSpace(d))
			if k != "" {
				m[k] = true
			}
		}
		e.allowedDrivers = m
	}
	e.mu.Unlock()
	e.notify()
}

func (e *Engine) AllowedDrivers() []string {
	if e == nil {
		return []string{}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]string, 0, len(e.allowedDrivers))
	for d := range e.allowedDrivers {
		out = append(out, d)
	}
	return out
}

func (e *Engine) IsDriverAllowed(driver string) bool {
	if e == nil {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.allowedDrivers) == 0 {
		return true
	}
	return e.allowedDrivers[strings.ToLower(strings.TrimSpace(driver))]
}

func (e *Engine) HasActiveRuns() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.activeRuns) > 0
}

func (e *Engine) IsBotRunThread(threadID string) bool {
	if e == nil || threadID == "" {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.threadBot[threadID]
	return ok
}

func (e *Engine) ActiveBotWorkCount() int {
	if e == nil {
		return 0
	}
	e.mu.Lock()
	count := len(e.activeRuns)
	botIDs := make([]string, 0, len(e.botActive))
	for botID := range e.botActive {
		botIDs = append(botIDs, botID)
	}
	e.mu.Unlock()
	if len(botIDs) > 0 && e.store != nil {
		count += e.store.CountQueuedPersonRunsForBots(context.Background(), botIDs)
	}
	return count
}

func (e *Engine) registerThreadBot(threadID, botID string) {
	if e == nil || threadID == "" || botID == "" {
		return
	}
	e.mu.Lock()
	e.threadBot[threadID] = botID
	e.mu.Unlock()
}

func (e *Engine) unregisterThreadBot(threadID string) {
	if e == nil || threadID == "" {
		return
	}
	e.mu.Lock()
	delete(e.threadBot, threadID)
	e.mu.Unlock()
}

func (e *Engine) BotForThread(threadID string) (Bot, bool) {
	if e == nil || e.store == nil || threadID == "" {
		return Bot{}, false
	}
	e.mu.Lock()
	botID, ok := e.threadBot[threadID]
	e.mu.Unlock()
	if !ok {
		return Bot{}, false
	}
	bot, found, err := e.store.GetBot(context.Background(), botID)
	if err != nil || !found {
		return Bot{}, false
	}
	HydrateBotAccounts(&bot)
	return bot, true
}

// AllowBrowserForThread returns true if threadID belongs to a bot with AllowBrowser enabled.
func (e *Engine) AllowBrowserForThread(threadID string) (bool, string) {
	bot, ok := e.BotForThread(threadID)
	if !ok {
		return false, "unknown bot thread"
	}
	if !bot.AllowBrowser {
		return false, fmt.Sprintf("browser access is disabled for bot %q — enable Allow Browser in Bot Inspector", bot.Name)
	}
	return true, ""
}

func (e *Engine) ActiveRunCount() int {
	if e == nil {
		return 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.activeRuns)
}

// Start recovers interrupted runs from SQLite and starts the background scheduler loop.
func (e *Engine) Start(tickInterval time.Duration) {
	if e == nil || e.store == nil {
		return
	}
	e.stopping.Store(false)
	_ = e.store.RecoverInterruptedRuns(context.Background(), e.now())
	_ = e.store.MigrateLegacyTurnCaps(context.Background())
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
	e.stopping.Store(true)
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

	// Give active runs a brief window to persist interrupted state as queued before shutdown closes SQLite.
	done := make(chan struct{})
	go func() {
		e.runWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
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
		// New bots default to human-rooted cross-chat control enabled unless explicitly configured.
		if !bot.ControlWithoutAsking && bot.MaxParallelTasks == 0 {
			bot.ControlWithoutAsking = true
		}
	} else if existing, ok, _ := e.store.GetBot(ctx, bot.ID); ok {
		bot.CreatedAt = existing.CreatedAt
		// Preserve persistent session continuity unless driver changed or explicitly cleared.
		if bot.SessionID == "" && strings.EqualFold(existing.Driver, bot.Driver) {
			bot.SessionID = existing.SessionID
			bot.SessionDriver = existing.SessionDriver
			bot.SessionTokens = existing.SessionTokens
			if bot.CompactionSummary == "" {
				bot.CompactionSummary = existing.CompactionSummary
			}
		}
		if !strings.EqualFold(existing.Driver, bot.Driver) {
			bot.SessionID = ""
			bot.SessionDriver = ""
			bot.SessionTokens = 0
		}
	} else if bot.CreatedAt.IsZero() {
		bot.CreatedAt = now
	}
	if bot.CompactionThreshold <= 0 {
		bot.CompactionThreshold = DefaultCompactionThreshold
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
	if bot.MaxTurnsPerRun < 0 {
		bot.MaxTurnsPerRun = 0
	}
	if bot.MaxRunsPerHour <= 0 {
		bot.MaxRunsPerHour = 6
	}
	if bot.MaxRunsPerDay < 0 {
		bot.MaxRunsPerDay = 0
	}
	if bot.MaxConsecutiveFails <= 0 {
		bot.MaxConsecutiveFails = 3
	}
	bot.MaxParallelTasks = ClampMaxParallelTasks(bot.MaxParallelTasks)
	if bot.ScopePaths == nil {
		bot.ScopePaths = []string{}
	}
	if bot.Schedule.QuotaReservePct <= 0 {
		bot.Schedule.QuotaReservePct = 25
	}
	if bot.Schedule.UseItOrLoseItMins <= 0 {
		bot.Schedule.UseItOrLoseItMins = 90
	}

	accountIDs := NormalizeBotAccounts(bot.Account, bot.AccountIDs)
	toSave := bot
	toSave.Account = encodeAccountStorage(accountIDs)
	toSave.AccountIDs = accountIDs

	if e.botsRoot != "" {
		if _, _, _, err := EnsureBotHome(e.botsRoot, bot.ID); err != nil {
			return Bot{}, err
		}
	}
	if err := e.store.SaveBot(ctx, toSave); err != nil {
		return Bot{}, err
	}
	HydrateBotAccounts(&toSave)
	e.notify()
	return toSave, nil
}

func (e *Engine) ListBots(ctx context.Context) ([]Bot, error) {
	list, err := e.store.ListBots(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		HydrateBotAccounts(&list[i])
	}
	return list, nil
}

func (e *Engine) GetBot(ctx context.Context, id string) (Bot, bool, error) {
	bot, ok, err := e.store.GetBot(ctx, id)
	if ok {
		HydrateBotAccounts(&bot)
	}
	return bot, ok, err
}

func (e *Engine) DeleteBot(ctx context.Context, id string) error {
	// Cancel any active run and clean up orphaned git worktrees first.
	e.mu.Lock()
	if runID, ok := e.botActive[id]; ok {
		if cancel, ok := e.activeRuns[runID]; ok {
			cancel()
		}
	}
	e.mu.Unlock()

	if bot, ok, _ := e.store.GetBot(ctx, id); ok && bot.Kind == KindRepo && bot.Cwd != "" {
		if runs, err := e.store.ListRuns(ctx, id, 50); err == nil {
			for _, r := range runs {
				if r.WorktreePath != "" {
					_ = DiscardWorktree(ctx, bot.Cwd, r.WorktreePath, r.BranchName)
				}
			}
		}
	}
	if err := e.store.DeleteBot(ctx, id); err != nil {
		return err
	}
	if e.botsRoot != "" && id != "" {
		_ = os.RemoveAll(BotHomeDir(e.botsRoot, id))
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
	HydrateBotAccounts(&bot)
	bot.Enabled = enabled
	if enabled {
		bot.ConsecutiveFails = 0
	}
	bot.UpdatedAt = e.now()
	toSave := bot
	toSave.Account = encodeAccountStorage(bot.AccountIDs)
	if err := e.store.SaveBot(ctx, toSave); err != nil {
		return Bot{}, err
	}
	e.notify()
	return bot, nil
}

// ResetBotSession clears a bot's persisted provider session and compaction context so its next run starts fresh.
func (e *Engine) ResetBotSession(ctx context.Context, id string) error {
	if e == nil || e.store == nil {
		return nil
	}
	if err := e.store.UpdateBotSessionState(ctx, id, "", "", 0, "", e.now()); err != nil {
		return err
	}
	e.notify()
	return nil
}

// CompactBotSession summarizes the bot's active persistent thread into CompactionSummary
// and rotates to a fresh provider session so long-lived bots never hit context-window exhaustion.
func (e *Engine) CompactBotSession(ctx context.Context, botID string) (string, error) {
	if e == nil || e.store == nil {
		return "", fmt.Errorf("bots engine unavailable")
	}
	bot, ok, err := e.store.GetBot(ctx, botID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("bot not found: %s", botID)
	}
	if bot.SessionID == "" {
		return "", fmt.Errorf("bot %q has no active session to compact", bot.Name)
	}
	if e.runner == nil {
		return "", fmt.Errorf("bot runner unavailable")
	}

	workDir := bot.Cwd
	var memPath string
	if e.botsRoot != "" {
		_, wsDir, mp, err := EnsureBotHome(e.botsRoot, bot.ID)
		if err == nil {
			memPath = mp
			if bot.Kind == KindWorkspace || workDir == "" {
				workDir = wsDir
			}
		}
	}

	compactRunID := newID("cmp")
	compactPrompt := "Context compaction pass: summarize our active goals, key decisions, open tasks, and important file paths in <= 12 concise bullet points so a fresh session can continue seamlessly. Also update your MEMORY.md if needed."
	cCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	res := e.runner.ExecuteBotRun(cCtx, RunRequest{
		Bot:             bot,
		RunID:           compactRunID,
		Mode:            ModeQuickReply,
		Cwd:             workDir,
		MemoryPath:      memPath,
		Prompt:          compactPrompt,
		ResumeSessionID: bot.SessionID,
		Driver:          bot.SessionDriver,
		Model:           bot.Model,
		MaxTurns:        4,
	})
	if res.Err != nil {
		return "", res.Err
	}

	summary := e.redactSecrets(strings.TrimSpace(res.Summary))
	if summary == "" {
		summary = "Previous session compacted; check MEMORY.md for details."
	}
	if err := e.store.UpdateBotSessionState(ctx, bot.ID, "", "", 0, summary, e.now()); err != nil {
		return "", err
	}
	e.notify()
	return summary, nil
}

func (e *Engine) recordBotSessionUsage(ctx context.Context, bot Bot, sessionID, driver string, tokensUsed, contextTokens int64) {
	if e == nil || e.store == nil {
		return
	}
	if latest, ok, err := e.store.GetBot(ctx, bot.ID); err == nil && ok {
		bot = latest
	}
	nextSess := bot.SessionID
	nextDriver := bot.SessionDriver
	if strings.TrimSpace(sessionID) != "" {
		nextSess = strings.TrimSpace(sessionID)
		nextDriver = driver
	}
	// Drive auto-compaction from real context window fill when reported, so cached
	// multi-tool bursts don't prematurely trigger expensive compaction passes.
	nextTokens := bot.SessionTokens + tokensUsed
	effectiveFill := nextTokens
	if contextTokens > 0 {
		nextTokens = contextTokens
		effectiveFill = contextTokens
	}
	// Once a fresh session starts, the previous one-shot compaction summary has been consumed.
	nextSummary := bot.CompactionSummary
	if bot.SessionID == "" && nextSess != "" {
		nextSummary = ""
	}
	_ = e.store.UpdateBotSessionState(ctx, bot.ID, nextSess, nextDriver, nextTokens, nextSummary, e.now())

	threshold := bot.CompactionThreshold
	if threshold <= 0 {
		threshold = DefaultCompactionThreshold
	}
	if nextSess != "" && effectiveFill >= threshold {
		if _, err := e.CompactBotSession(ctx, bot.ID); err == nil {
			e.appendRunEvent(RunEvent{
				BotID: bot.ID,
				Kind:  "status",
				Text:  fmt.Sprintf("Auto-compacted session at %d context tokens and rotated to a fresh thread", effectiveFill),
			})
		}
	}
}

func (e *Engine) ListRuns(ctx context.Context, botID string, limit int) ([]BotRun, error) {
	return e.store.ListRuns(ctx, botID, limit)
}

func (e *Engine) UsageStats(ctx context.Context) (BotUsageSummary, error) {
	if e == nil || e.store == nil {
		return BotUsageSummary{Bots: []BotUsageEntry{}, Accounts: []AccountUsageEntry{}}, nil
	}
	return e.store.ComputeUsageStats(ctx, e.now())
}

// WindowBotUsage returns per-bot token and run totals for one driver/account inside the
// given window, overlaying live in-flight tokens from currently executing runs.
func (e *Engine) WindowBotUsage(ctx context.Context, driver, account string, since time.Time) ([]BotWindowUsage, error) {
	if e == nil || e.store == nil {
		return []BotWindowUsage{}, nil
	}
	normDriver := strings.ToLower(strings.TrimSpace(driver))
	if normDriver == "" {
		return []BotWindowUsage{}, nil
	}
	normAccount := strings.ToLower(domain.NormalizeAccount(account))

	items, err := e.store.ComputeWindowBotUsage(ctx, normDriver, normAccount, since)
	if err != nil {
		return []BotWindowUsage{}, err
	}

	e.mu.Lock()
	live := make([]liveRunTokens, 0, len(e.liveRunUsage))
	for _, lu := range e.liveRunUsage {
		live = append(live, lu)
	}
	e.mu.Unlock()

	if len(live) == 0 {
		return items, nil
	}

	idxByBot := make(map[string]int, len(items))
	for i := range items {
		idxByBot[items[i].BotID] = i
	}
	for _, lu := range live {
		if !strings.EqualFold(lu.driver, normDriver) {
			continue
		}
		if !strings.EqualFold(domain.NormalizeAccount(lu.account), normAccount) {
			continue
		}
		if idx, ok := idxByBot[lu.botID]; ok {
			items[idx].Tokens += lu.tokens
			items[idx].InputTokens += lu.inTokens
			items[idx].OutputTokens += lu.outTokens
			items[idx].CacheReadTokens += lu.cacheRead
			if items[idx].ActiveRuns == 0 {
				items[idx].ActiveRuns = 1
			}
		} else {
			name := lu.botID
			icon := ""
			if b, found, _ := e.store.GetBot(ctx, lu.botID); found {
				name = b.Name
				icon = b.Icon
			}
			idxByBot[lu.botID] = len(items)
			items = append(items, BotWindowUsage{
				BotID:           lu.botID,
				BotName:         name,
				BotIcon:         icon,
				Runs:            1,
				ActiveRuns:      1,
				Tokens:          lu.tokens,
				InputTokens:     lu.inTokens,
				OutputTokens:    lu.outTokens,
				CacheReadTokens: lu.cacheRead,
			})
		}
	}
	sortBotWindowUsage(items)
	return items, nil
}

func (e *Engine) GetRun(ctx context.Context, runID string) (BotRun, bool, error) {
	return e.store.GetRun(ctx, runID)
}

// --- Triggers / Routines CRUD ---

func (e *Engine) SaveTrigger(ctx context.Context, trig BotTrigger) (BotTrigger, error) {
	if strings.TrimSpace(trig.BotID) == "" {
		return BotTrigger{}, fmt.Errorf("botId is required")
	}
	if strings.TrimSpace(trig.Kind) == "" {
		return BotTrigger{}, fmt.Errorf("trigger kind is required")
	}
	if trig.Kind == "cron" {
		cfg := ParseTriggerConfig(trig.ConfigJSON)
		expr, err := ParseCron(cfg.Cron)
		if err != nil {
			return BotTrigger{}, err
		}
		if next, ok := expr.NextAfter(e.now()); ok {
			trig.NextRunAt = &next
		}
	}
	if trig.ID == "" {
		trig.ID = newID("trg")
		trig.CreatedAt = e.now()
	}
	if err := e.store.SaveTrigger(ctx, trig); err != nil {
		return BotTrigger{}, err
	}
	e.notify()
	return trig, nil
}

func (e *Engine) ListTriggers(ctx context.Context, botID string) ([]BotTrigger, error) {
	return e.store.ListTriggers(ctx, botID)
}

func (e *Engine) DeleteTrigger(ctx context.Context, id string) error {
	if err := e.store.DeleteTrigger(ctx, id); err != nil {
		return err
	}
	e.notify()
	return nil
}

// --- Memory CRUD ---

func (e *Engine) ListMemory(ctx context.Context, botID string) ([]BotMemoryEntry, error) {
	return e.store.ListMemory(ctx, botID)
}

func (e *Engine) PutMemory(ctx context.Context, botID, key, valueJSON string) error {
	err := e.store.PutMemory(ctx, botID, key, valueJSON, e.now())
	if err == nil {
		e.notify()
	}
	return err
}

func (e *Engine) DeleteMemory(ctx context.Context, botID, key string) error {
	err := e.store.DeleteMemory(ctx, botID, key)
	if err == nil {
		e.notify()
	}
	return err
}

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

func (e *Engine) WriteBotMemoryFile(botID, content string) error {
	if e == nil || e.botsRoot == "" || botID == "" {
		return fmt.Errorf("bot home unavailable")
	}
	_, _, memFile, err := EnsureBotHome(e.botsRoot, botID)
	if err != nil {
		return err
	}
	if err := os.WriteFile(memFile, []byte(content), 0o644); err != nil {
		return err
	}
	e.notify()
	return nil
}

// --- Worktree Diff / Merge / Discard ---

func (e *Engine) GetRunDiff(ctx context.Context, runID string) (WorktreeDiff, error) {
	run, ok, err := e.store.GetRun(ctx, runID)
	if err != nil {
		return WorktreeDiff{}, err
	}
	if !ok {
		return WorktreeDiff{}, fmt.Errorf("run not found: %s", runID)
	}
	if run.WorktreePath == "" {
		return WorktreeDiff{BranchName: run.BranchName}, nil
	}
	repoDir := ""
	if bot, bok, _ := e.store.GetBot(ctx, run.BotID); bok {
		repoDir = bot.Cwd
	}
	return InspectWorktreeDiff(ctx, repoDir, run.WorktreePath, run.BranchName)
}

func (e *Engine) MergeRunWorktree(ctx context.Context, runID, commitMsg string, push bool) error {
	run, ok, err := e.store.GetRun(ctx, runID)
	if err != nil || !ok {
		return fmt.Errorf("run not found: %s", runID)
	}
	bot, bok, err := e.store.GetBot(ctx, run.BotID)
	if err != nil || !bok {
		return fmt.Errorf("bot not found for run %s", runID)
	}
	if err := MergeWorktree(ctx, bot.Cwd, run.WorktreePath, run.BranchName, commitMsg, push); err != nil {
		return err
	}
	run.WorktreePath = ""
	if run.Outcome == "done" || run.Outcome == "" {
		run.Outcome = "merged"
	}
	_ = e.store.SaveRun(ctx, run)
	e.notify()
	return nil
}

func (e *Engine) DiscardRunWorktree(ctx context.Context, runID string) error {
	run, ok, err := e.store.GetRun(ctx, runID)
	if err != nil || !ok {
		return fmt.Errorf("run not found: %s", runID)
	}
	bot, bok, err := e.store.GetBot(ctx, run.BotID)
	if err != nil || !bok {
		return fmt.Errorf("bot not found for run %s", runID)
	}
	if run.WorktreePath != "" {
		if err := DiscardWorktree(ctx, bot.Cwd, run.WorktreePath, run.BranchName); err != nil {
			return err
		}
	}
	run.WorktreePath = ""
	run.BranchName = ""
	run.Outcome = "discarded"
	_ = e.store.SaveRun(ctx, run)
	e.notify()
	return nil
}

// --- Quota Reset Auto-Resume Queue ---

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

func (e *Engine) ListWaitingQuotaResumes(ctx context.Context) ([]QuotaResumeItem, error) {
	return e.store.ListWaitingQuotaResumes(ctx)
}

// --- Parked Inputs (Live Approvals & Questions) ---

func (e *Engine) ListParkedInputs() []ParkedInput {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]ParkedInput, 0, len(e.parked))
	for _, p := range e.parked {
		out = append(out, p)
	}
	return out
}

func (e *Engine) GetParkedInput(runID string) (ParkedInput, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.parked[runID]
	return p, ok
}

// RespondParkedInput answers a live parked approval or question for a running bot,
// checking the opaque requestID handle (OpenBot invariant) before forwarding to Runner.
func (e *Engine) RespondParkedInput(ctx context.Context, runID, requestID, decision string, answers []string) error {
	e.mu.Lock()
	p, ok := e.parked[runID]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("no parked input for run %s", runID)
	}
	if requestID != "" && p.RequestID != requestID {
		return fmt.Errorf("stale input handle for run %s", runID)
	}
	if strings.HasPrefix(p.RequestID, "ask-") {
		e.mu.Lock()
		if cur, exists := e.parked[runID]; exists && cur.RequestID == p.RequestID {
			delete(e.parked, runID)
		}
		e.mu.Unlock()

		now := e.now()
		if decision == "deny" {
			if run, found, _ := e.store.GetRun(ctx, runID); found {
				run.Status = StatusCancelled
				run.Outcome = "rejected"
				run.NeedsInputMsg = ""
				run.FinishedAt = &now
				_ = e.store.SaveRun(ctx, run)
			}
			e.notify()
			return nil
		}

		if run, found, _ := e.store.GetRun(ctx, runID); found {
			run.Status = StatusCompleted
			run.Outcome = "done"
			run.NeedsInputMsg = ""
			run.FinishedAt = &now
			_ = e.store.SaveRun(ctx, run)
		}
		e.notify()

		ans := strings.TrimSpace(strings.Join(answers, ", "))
		if ans == "" {
			ans = "Proceed."
		}
		followUpPrompt := ans
		if bot, found, _ := e.GetBot(ctx, p.BotID); found && bot.SessionID == "" && strings.TrimSpace(p.Title) != "" {
			followUpPrompt = fmt.Sprintf("Re: %s — %s", p.Title, ans)
		}
		_, err := e.TriggerRun(ctx, p.BotID, OriginPerson, followUpPrompt)
		return err
	}

	if e.runner == nil {
		return fmt.Errorf("bot runner unavailable")
	}

	var err error
	if p.Kind == "question" {
		err = e.runner.RespondQuestion(ctx, p.ThreadID, p.RequestID, answers)
	} else {
		err = e.runner.RespondApproval(ctx, p.ThreadID, p.RequestID, decision)
	}
	if err != nil {
		return err
	}

	e.mu.Lock()
	if cur, exists := e.parked[runID]; exists && cur.RequestID == p.RequestID {
		delete(e.parked, runID)
	}
	e.mu.Unlock()

	if run, found, _ := e.store.GetRun(ctx, runID); found && run.Status == StatusNeedsInput {
		run.Status = StatusRunning
		run.NeedsInputMsg = ""
		_ = e.store.SaveRun(ctx, run)
	}
	e.notify()
	return nil
}

// --- Run Transcripts ---

func (e *Engine) transcriptPath(botID, runID string) string {
	return filepath.Join(BotHomeDir(e.botsRoot, botID), "runs", runID+".json")
}

func (e *Engine) redactSecrets(text string) string {
	if text == "" || e == nil || e.vault == nil {
		return text
	}
	for _, name := range e.vault.ListNames() {
		val, ok := e.vault.Get(name)
		if !ok || len(val) < 4 {
			continue
		}
		if strings.Contains(text, val) {
			text = strings.ReplaceAll(text, val, "[REDACTED:"+name+"]")
		}
	}
	return text
}

func (e *Engine) appendRunEvent(ev RunEvent) {
	if ev.At == 0 {
		ev.At = e.now().UnixMilli()
	}
	ev.Text = e.redactSecrets(ev.Text)
	ev.ToolTarget = e.redactSecrets(ev.ToolTarget)
	var parentProgress *RunEvent
	e.mu.Lock()
	list := e.transcripts[ev.RunID]
	if ev.Delta && len(list) > 0 && list[len(list)-1].Kind == ev.Kind && list[len(list)-1].Delta {
		list[len(list)-1].Text += ev.Text
		list[len(list)-1].At = ev.At
		e.transcripts[ev.RunID] = list
	} else {
		if len(list) < 500 {
			e.transcripts[ev.RunID] = append(list, ev)
		}
	}
	if meta, hasParent := e.childParents[ev.RunID]; hasParent && (ev.Kind == "tool" || ev.Kind == "needs_input" || (ev.Kind == "status" && !strings.HasPrefix(ev.Text, "Started on "))) {
		now := e.now()
		if ev.Kind == "needs_input" || meta.lastProgressAt.IsZero() || now.Sub(meta.lastProgressAt) >= 3*time.Second {
			step := strings.TrimSpace(ev.Text)
			if ev.ToolName != "" {
				step = ev.ToolName
				if ev.ToolTarget != "" {
					step += ": " + ev.ToolTarget
				}
			}
			if step != "" {
				meta.lastProgressAt = now
				e.childParents[ev.RunID] = meta
				parentProgress = &RunEvent{
					RunID:      meta.parentRunID,
					BotID:      meta.parentBotID,
					Kind:       "delegation_progress",
					Text:       fmt.Sprintf("%s: %s", meta.childLabel, step),
					ChildRunID: ev.RunID,
					At:         ev.At,
				}
			}
		}
	}
	e.mu.Unlock()

	if e.onRunEvent != nil {
		e.onRunEvent(ev)
	}
	if parentProgress != nil {
		e.appendRunEvent(*parentProgress)
	}
}

func (e *Engine) flushTranscript(botID, runID string) {
	e.mu.Lock()
	events := append([]RunEvent(nil), e.transcripts[runID]...)
	delete(e.transcripts, runID)
	e.mu.Unlock()

	if e.botsRoot == "" || len(events) == 0 {
		return
	}
	p := e.transcriptPath(botID, runID)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if data, err := json.Marshal(events); err == nil {
		_ = os.WriteFile(p, data, 0o644)
	}
}

func (e *Engine) GetRunTranscript(ctx context.Context, runID string) []RunEvent {
	e.mu.Lock()
	if live, ok := e.transcripts[runID]; ok {
		cp := append([]RunEvent(nil), live...)
		e.mu.Unlock()
		return cp
	}
	e.mu.Unlock()

	if e.botsRoot == "" {
		return []RunEvent{}
	}
	run, ok, err := e.store.GetRun(ctx, runID)
	if err != nil || !ok {
		return []RunEvent{}
	}
	data, err := os.ReadFile(e.transcriptPath(run.BotID, run.ID))
	if err != nil {
		return []RunEvent{}
	}
	out := make([]RunEvent, 0)
	_ = json.Unmarshal(data, &out)
	if out == nil {
		return []RunEvent{}
	}
	return out
}

// --- Quota Floor & Execution ---

func (e *Engine) quotaAllowsStart(driver, account string, sched SchedulePolicy) (allowed bool, resetsAt time.Time) {
	if e.quota == nil {
		return true, time.Time{}
	}
	snap := e.quota(driver, account)
	if !snap.Known {
		return true, time.Time{}
	}
	if snap.RemainingPct <= 1 {
		return false, snap.ResetsAt
	}
	floor := float64(sched.QuotaReservePct)
	// Never let 5h "use it or lose it" burn past the weekly reserve floor.
	if snap.WeeklyKnown && snap.WeeklyRemainingPct < floor {
		rAt := snap.WeeklyResetsAt
		if rAt.IsZero() {
			rAt = snap.ResetsAt
		}
		return false, rAt
	}
	if !snap.ResetsAt.IsZero() && sched.UseItOrLoseItMins > 0 {
		window := time.Duration(sched.UseItOrLoseItMins) * time.Minute
		untilReset := snap.ResetsAt.Sub(e.now())
		weeklyExpiringSoon := !snap.WeeklyKnown || (!snap.WeeklyResetsAt.IsZero() && snap.WeeklyResetsAt.Sub(e.now()) <= window)
		if untilReset > 0 && untilReset <= window && weeklyExpiringSoon {
			return true, snap.ResetsAt
		}
	}
	if snap.RemainingPct < floor {
		return false, snap.ResetsAt
	}
	return true, snap.ResetsAt
}

func (e *Engine) nextAccountOffset(botID string, n int) int {
	if n <= 1 {
		return 0
	}
	e.mu.Lock()
	if e.accountCursor == nil {
		e.accountCursor = make(map[string]int)
	}
	idx := e.accountCursor[botID] % n
	e.accountCursor[botID] = (idx + 1) % n
	e.mu.Unlock()
	return idx
}

func (e *Engine) saveBotPreservingAccounts(ctx context.Context, bot Bot) error {
	ids := NormalizeBotAccounts(bot.Account, bot.AccountIDs)
	toSave := bot
	toSave.Account = encodeAccountStorage(ids)
	toSave.AccountIDs = ids
	return e.store.SaveBot(ctx, toSave)
}

func (e *Engine) accountSupportsModel(driver, account, model string) bool {
	if e == nil || e.modelSupported == nil || strings.TrimSpace(model) == "" {
		return true
	}
	return e.modelSupported(driver, account, model)
}

func (e *Engine) accountNotHardExhausted(driver, account string) bool {
	if e.quota == nil {
		return true
	}
	snap := e.quota(driver, account)
	if !snap.Known {
		return true
	}
	return snap.RemainingPct > 1
}

// SelectOrderedAccountForDriver picks the first non-exhausted account in priority order
// (draining earlier accounts first before falling back to later ones).
func (e *Engine) SelectOrderedAccountForDriver(driver string, orderedAccounts []string) (primary string, backups []string) {
	clean := NormalizeBotAccounts("", orderedAccounts)
	if len(clean) == 0 {
		return "", nil
	}
	if len(clean) == 1 {
		return clean[0], nil
	}
	for idx, acc := range clean {
		if e.accountNotHardExhausted(driver, acc) {
			var rest []string
			for j := idx + 1; j < len(clean); j++ {
				rest = append(rest, clean[j])
			}
			return acc, rest
		}
	}
	return clean[0], clean[1:]
}

// selectAccountForDriver picks a non-exhausted account (rotating across bot.AccountIDs if multiple are selected)
// and returns the remaining fallback accounts for mid-run failover.
func (e *Engine) selectAccountForDriver(bot Bot, driver string, origin RunOrigin) (primary string, backups []string, quotaOK bool, resetsAt time.Time) {
	accounts := NormalizeBotAccounts(bot.Account, bot.AccountIDs)
	if len(accounts) > 1 && strings.TrimSpace(bot.Model) != "" && e.modelSupported != nil {
		compatible := make([]string, 0, len(accounts))
		for _, acc := range accounts {
			if e.accountSupportsModel(driver, acc, bot.Model) {
				compatible = append(compatible, acc)
			}
		}
		if len(compatible) > 0 {
			accounts = compatible
		}
	}
	if len(accounts) == 0 {
		if origin == OriginPerson {
			return "", nil, true, time.Time{}
		}
		ok, rAt := e.quotaAllowsStart(driver, "", bot.Schedule)
		return "", nil, ok, rAt
	}
	if len(accounts) == 1 {
		if origin == OriginPerson {
			return accounts[0], nil, true, time.Time{}
		}
		ok, rAt := e.quotaAllowsStart(driver, accounts[0], bot.Schedule)
		return accounts[0], nil, ok, rAt
	}

	offset := e.nextAccountOffset(bot.ID, len(accounts))
	rotated := make([]string, 0, len(accounts))
	for i := 0; i < len(accounts); i++ {
		rotated = append(rotated, accounts[(offset+i)%len(accounts)])
	}

	var earliestReset time.Time
	for idx, acc := range rotated {
		var ok bool
		var rAt time.Time
		if origin == OriginPerson {
			ok = e.accountNotHardExhausted(driver, acc)
		} else {
			ok, rAt = e.quotaAllowsStart(driver, acc, bot.Schedule)
		}
		if ok {
			var rest []string
			for j, cand := range rotated {
				if j != idx {
					rest = append(rest, cand)
				}
			}
			return acc, rest, true, rAt
		}
		if !rAt.IsZero() && (earliestReset.IsZero() || rAt.Before(earliestReset)) {
			earliestReset = rAt
		}
	}

	if origin == OriginPerson {
		return rotated[0], rotated[1:], true, time.Time{}
	}
	return rotated[0], nil, false, earliestReset
}

func effectiveFallbackDriver(bot Bot) string {
	if d := strings.TrimSpace(bot.FallbackDriver); d != "" {
		return d
	}
	if strings.TrimSpace(bot.FallbackAccount) != "" {
		return strings.TrimSpace(bot.Driver)
	}
	return ""
}

func (e *Engine) resolveFallbackTarget(bot Bot, curDriver, curAccount string) (fbDriver, fbAccount, fbModel string, ok bool) {
	fbDrv := effectiveFallbackDriver(bot)
	fbAcc := strings.TrimSpace(bot.FallbackAccount)
	if fbDrv == "" || !e.IsDriverAllowed(fbDrv) {
		return "", "", "", false
	}
	if strings.EqualFold(fbDrv, curDriver) {
		if fbAcc == "" || strings.EqualFold(fbAcc, curAccount) {
			return "", "", "", false
		}
		return fbDrv, fbAcc, strings.TrimSpace(bot.FallbackModel), true
	}
	return fbDrv, fbAcc, strings.TrimSpace(bot.FallbackModel), true
}

func formatDriverAccount(driver, account string) string {
	if strings.TrimSpace(account) != "" {
		return fmt.Sprintf("%s (%s)", driver, account)
	}
	return driver
}

func fallbackRequiresReview(instructions string) bool {
	low := strings.ToLower(strings.TrimSpace(instructions))
	if low == "" {
		return false
	}
	if strings.Contains(low, "review") {
		return true
	}
	for _, phrase := range []string{
		"don't merge", "dont merge", "do not merge",
		"shouldn't merge", "shouldnt merge", "should not merge",
		"never merge", "without merge", "no auto-merge", "no automerge",
	} {
		if strings.Contains(low, phrase) {
			return true
		}
	}
	return false
}

type startSelection struct {
	driver     string
	account    string
	backups    []string
	model      string
	isFallback bool
}

func (e *Engine) selectDriverForStart(bot Bot, origin RunOrigin) (sel startSelection, quotaOK bool, resetsAt time.Time) {
	primaryAllowed := e.IsDriverAllowed(bot.Driver)

	if origin == OriginPerson {
		if primaryAllowed {
			acc, backups, _, _ := e.selectAccountForDriver(bot, bot.Driver, origin)
			// If primary account is already known hard-exhausted (<=1%), try fallback immediately.
			if len(backups) == 0 && e.quota != nil && !e.accountNotHardExhausted(bot.Driver, acc) {
				if fbDrv, fbAcc, fbMdl, fbOK := e.resolveFallbackTarget(bot, bot.Driver, acc); fbOK && e.accountNotHardExhausted(fbDrv, fbAcc) {
					return startSelection{driver: fbDrv, account: fbAcc, model: fbMdl, isFallback: true}, true, time.Time{}
				}
			}
			return startSelection{driver: bot.Driver, account: acc, backups: backups, model: bot.Model}, true, time.Time{}
		}
		if fbDrv, fbAcc, fbMdl, fbOK := e.resolveFallbackTarget(bot, bot.Driver, ""); fbOK {
			return startSelection{driver: fbDrv, account: fbAcc, model: fbMdl, isFallback: true}, true, time.Time{}
		}
		return startSelection{}, true, time.Time{}
	}
	if primaryAllowed {
		if acc, backups, ok, rAt := e.selectAccountForDriver(bot, bot.Driver, origin); ok {
			return startSelection{driver: bot.Driver, account: acc, backups: backups, model: bot.Model}, true, rAt
		} else {
			if fbDrv, fbAcc, fbMdl, fbOK := e.resolveFallbackTarget(bot, bot.Driver, acc); fbOK {
				if fOK, fAt := e.quotaAllowsStart(fbDrv, fbAcc, bot.Schedule); fOK {
					return startSelection{driver: fbDrv, account: fbAcc, model: fbMdl, isFallback: true}, true, fAt
				}
			}
			return startSelection{driver: bot.Driver, account: acc, model: bot.Model}, false, rAt
		}
	}
	if fbDrv, fbAcc, fbMdl, fbOK := e.resolveFallbackTarget(bot, bot.Driver, ""); fbOK {
		if fOK, fAt := e.quotaAllowsStart(fbDrv, fbAcc, bot.Schedule); fOK {
			return startSelection{driver: fbDrv, account: fbAcc, model: fbMdl, isFallback: true}, true, fAt
		} else {
			return startSelection{driver: fbDrv, account: fbAcc, model: fbMdl, isFallback: true}, false, fAt
		}
	}
	return startSelection{}, true, time.Time{}
}

// TriggerRun enqueues and asynchronously executes a bot run while enforcing rate limits,
// quota floors, fallback failover, and workspace/worktree isolation.
func (e *Engine) TriggerRun(ctx context.Context, botID string, origin RunOrigin, promptOverride string) (BotRun, error) {
	return e.TriggerRunWithFiles(ctx, botID, origin, promptOverride, nil)
}

// TriggerRunWithFiles is TriggerRun with optional attached file/image refs.
func (e *Engine) TriggerRunWithFiles(ctx context.Context, botID string, origin RunOrigin, promptOverride string, files []BotFileRef) (BotRun, error) {
	bot, ok, err := e.GetBot(ctx, botID)
	if err != nil {
		return BotRun{}, err
	}
	if !ok {
		return BotRun{}, fmt.Errorf("bot not found: %s", botID)
	}
	if origin != OriginPerson && e.UpdateDraining() {
		return BotRun{}, ErrUpdateDraining
	}
	if origin != OriginPerson && (!bot.Enabled || e.GlobalPaused()) {
		return BotRun{}, fmt.Errorf("bot %q is paused", bot.Name)
	}

	now := e.now()
	if origin != OriginPerson && bot.MaxRunsPerHour > 0 {
		recentCount, err := e.store.CountRecentAutoRuns(ctx, bot.ID, now.Add(-time.Hour))
		if err == nil && recentCount >= bot.MaxRunsPerHour {
			return BotRun{}, fmt.Errorf("hourly run cap reached (%d/%d) for bot %q", recentCount, bot.MaxRunsPerHour, bot.Name)
		}
	}
	if origin != OriginPerson && bot.MaxRunsPerDay > 0 {
		startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		dayCount, err := e.store.CountRecentAutoRuns(ctx, bot.ID, startOfDay)
		if err == nil && dayCount >= bot.MaxRunsPerDay {
			return BotRun{}, fmt.Errorf("daily run cap reached (%d/%d) for bot %q", dayCount, bot.MaxRunsPerDay, bot.Name)
		}
	}

	prompt := strings.TrimSpace(promptOverride)
	if prompt == "" {
		prompt = bot.SystemPrompt
	}

	run := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Mode:           ModeDirect,
		HumanRooted:    origin == OriginPerson,
		Origin:         origin,
		Status:         StatusQueued,
		PromptSnapshot: prompt,
		Files:          files,
		CreatedAt:      now,
	}

	// Atomically claim the bot's active slot before launching to eliminate concurrent-trigger races.
	// If the user explicitly sends a distinct prompt while the bot is busy, enqueue it FIFO in SQLite.
	e.mu.Lock()
	if existingRunID, busy := e.botActive[bot.ID]; busy {
		e.mu.Unlock()
		if origin == OriginPerson && (strings.TrimSpace(promptOverride) != "" || len(files) > 0) {
			run.Status = StatusQueued
			run.Summary = "Up next"
			if err := e.store.SaveRun(ctx, run); err != nil {
				return BotRun{}, err
			}
			e.notify()
			return run, nil
		}
		return BotRun{}, fmt.Errorf("bot %q already has an active run (%s)", bot.Name, existingRunID)
	}
	e.botActive[bot.ID] = run.ID
	e.mu.Unlock()

	releaseClaim := func() {
		e.mu.Lock()
		if e.botActive[bot.ID] == run.ID {
			delete(e.botActive, bot.ID)
		}
		e.mu.Unlock()
	}

	sel, okQuota, resetsAt := e.selectDriverForStart(bot, origin)
	if sel.driver == "" {
		releaseClaim()
		return BotRun{}, fmt.Errorf("provider %q is disabled in Allowed Bot CLIs", bot.Driver)
	}
	if !okQuota {
		releaseClaim()
		// Avoid stacking duplicate waiting_quota runs and quota_resume_queue items for automated triggers.
		if origin != OriginPerson {
			if existing, listErr := e.store.ListRuns(ctx, bot.ID, 5); listErr == nil {
				for _, r := range existing {
					if r.Status == StatusWaitingQuota {
						return r, nil
					}
				}
			}
		}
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
				Driver:     sel.driver,
				Account:    sel.account,
				ResumeAt:   resetsAt,
				Prompt:     prompt,
			})
		}
		e.notify()
		return run, nil
	}
	run.UsedFallback = sel.isFallback
	run.Status = StatusRunning
	run.StartedAt = &now
	run.SessionDriver = sel.driver
	run.SessionAccount = sel.account

	if err := e.store.SaveRun(ctx, run); err != nil {
		releaseClaim()
		return BotRun{}, err
	}
	e.notify()

	e.launchRun(bot, run, sel.driver, sel.account, sel.backups, sel.model)
	return run, nil
}

// SendChatMessage handles interactive 1-on-1 user messages to a bot. When the bot is idle it
// starts a normal run; when the bot already has an active background run, it spawns a concurrent
// quick-reply turn so the user gets an immediate human-like response instead of waiting behind
// a long task (and automatically queues a follow-up run if code/workspace edits are needed).
func (e *Engine) SendChatMessage(ctx context.Context, botID, prompt string, files []BotFileRef) (BotRun, error) {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" && len(files) == 0 {
		return BotRun{}, fmt.Errorf("message is required")
	}
	bot, ok, err := e.GetBot(ctx, botID)
	if err != nil {
		return BotRun{}, err
	}
	if !ok {
		return BotRun{}, fmt.Errorf("bot not found: %s", botID)
	}

	e.mu.Lock()
	existingRunID, busy := e.botActive[bot.ID]
	e.mu.Unlock()
	if !busy {
		return e.TriggerRunWithFiles(ctx, botID, OriginPerson, trimmed, files)
	}

	// Bot is actively running another task — respond immediately with a concurrent quick-reply turn.
	sel, _, _ := e.selectDriverForStart(bot, OriginPerson)
	if sel.driver == "" {
		return BotRun{}, fmt.Errorf("provider %q is disabled in Allowed Bot CLIs", bot.Driver)
	}

	activeSummary := existingRunID
	if activeRun, found, _ := e.store.GetRun(ctx, existingRunID); found {
		taskPreview := strings.TrimSpace(activeRun.TaskTitle)
		if taskPreview == "" {
			taskPreview = strings.TrimSpace(activeRun.PromptSnapshot)
		}
		if len(taskPreview) > 140 {
			taskPreview = taskPreview[:137] + "..."
		}
		evs := e.GetRunTranscript(ctx, existingRunID)
		var lastStep string
		for i := len(evs) - 1; i >= 0; i-- {
			if evs[i].Kind == "tool_call" && evs[i].ToolName != "" {
				lastStep = evs[i].ToolName
				if evs[i].ToolTarget != "" {
					lastStep += " " + evs[i].ToolTarget
				}
				break
			}
			if evs[i].Kind == "status" && evs[i].Text != "" {
				lastStep = evs[i].Text
				break
			}
		}
		if taskPreview != "" && lastStep != "" {
			activeSummary = fmt.Sprintf("%s (task: %q; latest step: %s)", existingRunID, taskPreview, lastStep)
		} else if taskPreview != "" {
			activeSummary = fmt.Sprintf("%s (task: %q)", existingRunID, taskPreview)
		}
	}

	now := e.now()
	run := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		ParentRunID:    existingRunID,
		Mode:           ModeQuickReply,
		HumanRooted:    true,
		UsedFallback:   sel.isFallback,
		Origin:         OriginPerson,
		Status:         StatusRunning,
		PromptSnapshot: trimmed,
		Files:          files,
		TaskTitle:      activeSummary,
		CreatedAt:      now,
		StartedAt:      &now,
	}
	if err := e.store.SaveRun(ctx, run); err != nil {
		return BotRun{}, err
	}
	e.launchRun(bot, run, sel.driver, sel.account, sel.backups, sel.model)
	return run, nil
}

func (e *Engine) drainQueuedRun(botID string) {
	if e == nil || e.store == nil || e.stopping.Load() {
		return
	}
	ctx := context.Background()
	bot, ok, err := e.GetBot(ctx, botID)
	if err != nil || !ok {
		return
	}
	personOnly := e.GlobalPaused() || e.UpdateDraining() || !bot.Enabled || e.interactiveYieldBlocking(bot, e.now())

	e.mu.Lock()
	if _, busy := e.botActive[botID]; busy {
		e.mu.Unlock()
		return
	}
	steeredID := e.steeredNext[botID]
	e.mu.Unlock()

	var nextRun BotRun
	var found bool
	if steeredID != "" {
		if r, rFound, rErr := e.store.GetRun(ctx, steeredID); rErr == nil && rFound && r.BotID == botID && r.Status == StatusQueued && (!personOnly || r.Origin == OriginPerson) {
			nextRun = r
			found = true
		}
	}
	if !found {
		if personOnly {
			nextRun, found, err = e.store.NextQueuedPersonRun(ctx, botID)
		} else {
			nextRun, found, err = e.store.NextQueuedRun(ctx, botID)
		}
		if err != nil || !found {
			if steeredID != "" {
				e.mu.Lock()
				if e.steeredNext[botID] == steeredID {
					delete(e.steeredNext, botID)
				}
				e.mu.Unlock()
			}
			return
		}
	}

	e.mu.Lock()
	if _, busy := e.botActive[botID]; busy {
		e.mu.Unlock()
		return
	}
	e.botActive[botID] = nextRun.ID
	if (steeredID != "" && e.steeredNext[botID] == steeredID) || e.steeredNext[botID] == nextRun.ID {
		delete(e.steeredNext, botID)
	}
	e.mu.Unlock()

	sel, okQuota, resetsAt := e.selectDriverForStart(bot, nextRun.Origin)
	if sel.driver == "" {
		e.mu.Lock()
		if e.botActive[botID] == nextRun.ID {
			delete(e.botActive, botID)
		}
		e.mu.Unlock()
		finished := e.now()
		nextRun.Status = StatusFailed
		nextRun.Outcome = "error"
		nextRun.ErrorText = fmt.Sprintf("provider %q is disabled in Allowed Bot CLIs", bot.Driver)
		nextRun.FinishedAt = &finished
		_ = e.store.SaveRun(ctx, nextRun)
		e.notify()
		return
	}
	if !okQuota {
		e.mu.Lock()
		if e.botActive[botID] == nextRun.ID {
			delete(e.botActive, botID)
		}
		e.mu.Unlock()
		nextRun.Status = StatusWaitingQuota
		if !resetsAt.IsZero() {
			nextRun.ResumeAt = &resetsAt
		}
		nextRun.Summary = "Waiting for quota reset"
		_ = e.store.SaveRun(ctx, nextRun)
		if !resetsAt.IsZero() && bot.Schedule.OnQuotaReset {
			_, _ = e.QueueQuotaResume(ctx, QuotaResumeItem{
				TargetKind: "bot_run",
				TargetID:   nextRun.ID,
				Driver:     sel.driver,
				Account:    sel.account,
				ResumeAt:   resetsAt,
				Prompt:     nextRun.PromptSnapshot,
			})
		}
		e.notify()
		return
	}
	nextRun.UsedFallback = sel.isFallback
	e.launchRun(bot, nextRun, sel.driver, sel.account, sel.backups, sel.model)
}

// directChatWorktreeNotice builds a safe fallback notice when a KindRepo bot receives a
// human chat turn but cannot create a git worktree (e.g. non-git folder or missing cwd).
func directChatWorktreeNotice(botCwd, wsDir string, wtErr error) string {
	if strings.TrimSpace(botCwd) == "" {
		return fmt.Sprintf(
			"This repo bot has no repository path (cwd) configured, so this direct user chat turn started safely in your isolated workspace (%s) instead. Use bot_get_config / bot_update_config if the user asks to set cwd or switch isolation mode (kind: \"general\" for a non-git folder, \"workspace\" for your isolated workspace, or \"repo\" for a git repo).",
			wsDir,
		)
	}
	return fmt.Sprintf(
		"Isolated git worktree creation failed for %q (%v). Because this is a direct user chat turn, this session started in your safe isolated workspace (%s) instead of %q. Do NOT edit %q unless the user asks to work without git; you can call bot_update_config (e.g. kind=\"general\" to edit %q directly without git worktrees, kind=\"workspace\" for your isolated workspace, or update cwd) and proceed or reply concisely.",
		botCwd, wtErr, wsDir, botCwd, botCwd, botCwd,
	)
}

func (e *Engine) launchRun(bot Bot, run BotRun, driver, account string, backupAccounts []string, model string) {
	e.launchRunWithChain(bot, run, driver, account, backupAccounts, model, 0, []string{bot.ID})
}

func (e *Engine) launchRunWithChain(bot Bot, run BotRun, driver, account string, backupAccounts []string, model string, depth int, chain []string) {
	// Park-aware execution deadline: active execution is capped at e.maxRunDuration,
	// while parked user approvals/questions pause the execution timer (up to 24h).
	runCtx, cancel := context.WithCancel(context.Background())
	var isParked atomic.Bool
	var timedOut atomic.Bool
	watchdogDone := make(chan struct{})
	go func() {
		defer close(watchdogDone)
		watchInterval := 2 * time.Second
		if e.maxRunDuration > 0 && e.maxRunDuration/4 < watchInterval {
			watchInterval = e.maxRunDuration / 4
			if watchInterval < 25*time.Millisecond {
				watchInterval = 25 * time.Millisecond
			}
		}
		tick := time.NewTicker(watchInterval)
		defer tick.Stop()
		var activeElapsed time.Duration
		var parkedElapsed time.Duration
		const maxParkedDuration = 24 * time.Hour
		last := time.Now()
		for {
			select {
			case <-runCtx.Done():
				return
			case now := <-tick.C:
				dt := now.Sub(last)
				last = now
				if isParked.Load() {
					parkedElapsed += dt
					if parkedElapsed >= maxParkedDuration {
						timedOut.Store(true)
						cancel()
						return
					}
				} else {
					activeElapsed += dt
					if e.maxRunDuration > 0 && activeElapsed >= e.maxRunDuration {
						timedOut.Store(true)
						cancel()
						return
					}
				}
			}
		}
	}()

	if driver == "" {
		driver = bot.Driver
		model = bot.Model
	}
	if run.Mode == "" {
		run.Mode = ModeDirect
	}
	isWorker := run.Mode == ModeWorker
	isQuickReply := run.Mode == ModeQuickReply

	e.mu.Lock()
	e.activeRuns[run.ID] = cancel
	e.runBot[run.ID] = bot.ID
	if run.ParentRunID != "" {
		parentBotID := e.runBot[run.ParentRunID]
		if parentBotID == "" && e.store != nil {
			if pRun, ok, _ := e.store.GetRun(context.Background(), run.ParentRunID); ok {
				parentBotID = pRun.BotID
			}
		}
		label := bot.Name
		if isWorker && strings.TrimSpace(run.TaskTitle) != "" {
			label = strings.TrimSpace(run.TaskTitle)
		}
		if label == "" {
			label = run.ID
		}
		e.childParents[run.ID] = childParentMeta{
			parentRunID: run.ParentRunID,
			parentBotID: parentBotID,
			childLabel:  label,
		}
	}
	if isWorker || isQuickReply {
		e.activeWorkers[bot.ID]++
	} else {
		e.botActive[bot.ID] = run.ID
	}
	e.mu.Unlock()

	e.runWG.Add(1)
	go func() {
		defer e.runWG.Done()
		defer func() {
			cancel()
			<-watchdogDone
			e.sentinel.ClearRun(run.ID)
			e.flushTranscript(bot.ID, run.ID)
			e.clearPendingRuleCommandsForRun(run.ID)
			e.mu.Lock()
			delete(e.activeRuns, run.ID)
			delete(e.runBot, run.ID)
			delete(e.childParents, run.ID)
			delete(e.liveRunUsage, run.ID)
			delete(e.interactiveYielded, run.ID)
			if p, hasParked := e.parked[run.ID]; !hasParked || !strings.HasPrefix(p.RequestID, "ask-") || run.Status != StatusNeedsInput {
				delete(e.parked, run.ID)
			}
			if isWorker || isQuickReply {
				if e.activeWorkers[bot.ID] > 1 {
					e.activeWorkers[bot.ID]--
				} else {
					delete(e.activeWorkers, bot.ID)
				}
			} else if e.botActive[bot.ID] == run.ID {
				delete(e.botActive, bot.ID)
			}
			e.mu.Unlock()
			e.settleRunRelations(context.Background(), run.ID)
			e.notify()
			if !isWorker && !isQuickReply && !e.stopping.Load() {
				e.drainQueuedRun(bot.ID)
			}
		}()

		var runMu sync.Mutex
		started := e.now()
		runMu.Lock()
		wasInterrupted := run.Outcome == "interrupted"
		wasYielded := run.Outcome == "yielded_interactive"
		prevSessionDriver := run.SessionDriver
		prevSessionAccount := run.SessionAccount
		run.Status = StatusRunning
		run.Outcome = ""
		run.Summary = ""
		run.ErrorText = ""
		run.SessionDriver = driver
		run.SessionAccount = account
		run.StartedAt = &started
		run.FinishedAt = nil
		_ = e.store.SaveRun(context.Background(), run)
		runMu.Unlock()
		e.notify()

		var memPath string
		var wsDir string
		var runtimeNotice string
		workDir := bot.Cwd
		if e.botsRoot != "" {
			_, resolvedWsDir, mp, err := EnsureBotHome(e.botsRoot, bot.ID)
			if err == nil {
				memPath = mp
				wsDir = resolvedWsDir
				if bot.Kind == KindWorkspace || workDir == "" {
					workDir = wsDir
				}
			}
		}

		// Repo bots and spawned worktree workers run in an isolated git worktree so edits never
		// touch the user's live checkout directly. Reuse an existing worktree on resume (e.g. quota reset)
		// if it still exists on disk; otherwise clear it so wantWorktree recreates it cleanly.
		if strings.TrimSpace(run.WorktreePath) != "" {
			if info, statErr := os.Stat(run.WorktreePath); statErr == nil && info.IsDir() {
				workDir = run.WorktreePath
			} else {
				run.WorktreePath = ""
			}
		}
		wantWorktree := (bot.Kind == KindRepo || isWorker) && !isQuickReply && e.botsRoot != "" && run.WorktreePath == ""
		if wantWorktree {
			if strings.TrimSpace(bot.Cwd) == "" {
				if bot.Kind == KindRepo {
					if run.Origin == OriginPerson && !isWorker && wsDir != "" {
						workDir = wsDir
						runtimeNotice = directChatWorktreeNotice(bot.Cwd, wsDir, nil)
					} else {
						finished := e.now()
						runMu.Lock()
						run.Status = StatusFailed
						run.Outcome = "error"
						run.ErrorText = "repo bot requires a repository path (cwd)"
						run.FinishedAt = &finished
						_ = e.store.SaveRun(context.Background(), run)
						runMu.Unlock()
						return
					}
				}
			} else {
				wt, branch, err := CreateWorktree(runCtx, bot.Cwd, e.botsRoot, bot, run.ID)
				if err != nil {
					if bot.Kind == KindRepo {
						if run.Origin == OriginPerson && !isWorker && wsDir != "" {
							workDir = wsDir
							runtimeNotice = directChatWorktreeNotice(bot.Cwd, wsDir, err)
						} else {
							finished := e.now()
							runMu.Lock()
							run.Status = StatusFailed
							run.Outcome = "error"
							run.ErrorText = fmt.Sprintf("isolated worktree creation failed (refusing to edit live repo): %v", err)
							run.FinishedAt = &finished
							_ = e.store.SaveRun(context.Background(), run)
							runMu.Unlock()
							return
						}
					}
				} else {
					runMu.Lock()
					run.WorktreePath = wt
					run.BranchName = branch
					runMu.Unlock()
					workDir = wt
				}
			}
		}

		if isQuickReply {
			quickNotice := fmt.Sprintf(
				"You are currently busy running an active background task: %s.\n"+
					"The user just messaged you in chat. Respond immediately and naturally like a human teammate (1-3 concise sentences): answer their question directly using your memory, context, and active task status, or confirm you got their update.\n"+
					"Do NOT make code edits in this quick reply. If the user's message asks for code/workspace changes or follow-up work that should run once your active task finishes, append [QUEUE_FOLLOWUP] on a new line at the very end of your reply.",
				run.TaskTitle,
			)
			if runtimeNotice != "" {
				runtimeNotice += "\n\n" + quickNotice
			} else {
				runtimeNotice = quickNotice
			}
		}
		if wasInterrupted {
			restartNotice := "Previous attempt of this run was interrupted by an app restart and is now rerunning automatically. Check the workspace/worktree for any partial changes before continuing."
			if runtimeNotice != "" {
				runtimeNotice += "\n\n" + restartNotice
			} else {
				runtimeNotice = restartNotice
			}
		} else if wasYielded {
			yieldNotice := "Previous attempt of this run paused automatically while the user worked interactively and is now resuming after the idle cooldown. Check the workspace/worktree for any partial changes before continuing."
			if runtimeNotice != "" {
				runtimeNotice += "\n\n" + yieldNotice
			} else {
				runtimeNotice = yieldNotice
			}
		}

		runMu.Lock()
		_ = e.store.SaveRun(context.Background(), run)
		runMu.Unlock()
		startText := "Started on " + driver
		if wasInterrupted {
			startText = "Resuming interrupted run after restart on " + driver
		} else if wasYielded {
			startText = "Resuming paused run after idle cooldown on " + driver
		}
		e.appendRunEvent(RunEvent{RunID: run.ID, BotID: bot.ID, Kind: "status", Text: startText})
		e.notify()

		if e.runner == nil {
			finished := e.now()
			runMu.Lock()
			run.Status = StatusFailed
			run.Outcome = "error"
			run.ErrorText = "no bot runner configured"
			run.FinishedAt = &finished
			_ = e.store.SaveRun(context.Background(), run)
			runMu.Unlock()
			return
		}

		execOnce := func(drv, acc, mdl string, isFallback bool) RunResult {
			threadID := "bot-" + run.ID
			e.registerThreadContext(threadID, ThreadContext{
				BotID:                bot.ID,
				BotName:              bot.Name,
				RunID:                run.ID,
				ParentRunID:          run.ParentRunID,
				Mode:                 run.Mode,
				HumanRooted:          run.HumanRooted,
				ControlWithoutAsking: bot.ControlWithoutAsking,
				AllowBrowser:         bot.AllowBrowser,
				HasAllowedSecrets:    len(bot.AllowedSecrets) > 0,
				IsWorktree:           run.WorktreePath != "",
				Depth:                depth,
				Chain:                append([]string(nil), chain...),
			})
			defer e.unregisterThreadContext(threadID)
			resumeSessID := ""
			if strings.TrimSpace(run.SessionID) != "" &&
				strings.EqualFold(strings.TrimSpace(prevSessionDriver), strings.TrimSpace(drv)) &&
				strings.EqualFold(strings.TrimSpace(prevSessionAccount), strings.TrimSpace(acc)) {
				resumeSessID = strings.TrimSpace(run.SessionID)
			} else if !isFallback && !isWorker && !isQuickReply && bot.Kind != KindRepo && bot.SessionID != "" && strings.EqualFold(bot.SessionDriver, drv) {
				resumeSessID = bot.SessionID
			}
			attemptNotice := runtimeNotice
			if resumeSessID != "" && !isQuickReply && !isWorker {
				if prevNote := BeatsNote(e.popLastBeats(bot.ID)); prevNote != "" {
					if attemptNotice != "" {
						attemptNotice = prevNote + "\n\n" + attemptNotice
					} else {
						attemptNotice = prevNote
					}
				}
			}
			var beats *TurnBeatController
			if run.Origin == OriginPerson && run.Mode == ModeDirect && !isWorker && !isQuickReply && run.RoomID == "" {
				if bw, ok := e.runner.(BeatWriter); ok {
					beats = NewTurnBeatController(TurnBeatOptions{
						Bot:        bot,
						RunID:      run.ID,
						Driver:     drv,
						Account:    acc,
						Cwd:        workDir,
						Ask:        run.PromptSnapshot,
						FileCount:  len(run.Files),
						RecentAcks: e.recentBotAcks(bot.ID),
						Writer:     bw,
						Now:        e.now,
						OnPost: func(kind BeatKind, text string, seg int) {
							e.appendRunEvent(RunEvent{
								RunID:   run.ID,
								BotID:   bot.ID,
								Kind:    "message",
								Text:    text,
								Segment: seg,
							})
							e.recordBotBeat(bot.ID, kind == BeatAck, text)
							e.notify()
						},
					})
					beats.Start(runCtx)
					defer beats.Stop()
				}
			}
			reqBot := bot
			reqBot.Account = acc
			maxTurns := bot.MaxTurnsPerRun
			if isQuickReply && (maxTurns == 0 || maxTurns > 3) {
				maxTurns = 3
			} else if !run.HumanRooted && maxTurns == 0 {
				// Guard autonomous background runs from unbounded 90+ turn loops that drain weekly quota.
				maxTurns = 40
			}
			return e.runner.ExecuteBotRun(runCtx, RunRequest{
				Bot:                  reqBot,
				RunID:                run.ID,
				ParentRunID:          run.ParentRunID,
				Mode:                 run.Mode,
				TaskTitle:            run.TaskTitle,
				HumanRooted:          run.HumanRooted,
				IsWorktree:           run.WorktreePath != "",
				Cwd:                  workDir,
				MemoryPath:           memPath,
				RuntimeNotice:        attemptNotice,
				Prompt:               run.PromptSnapshot,
				Files:                run.Files,
				ResumeSessionID:      resumeSessID,
				Driver:               drv,
				Account:              acc,
				Model:                mdl,
				IsFallback:           isFallback,
				FallbackInstructions: bot.FallbackInstructions,
				MaxTurns:             maxTurns,
				OnEvent: func(ev RunEvent) {
					ev.RunID = run.ID
					ev.BotID = bot.ID
					if beats != nil {
						beats.ObserveEvent(ev)
					}
					e.appendRunEvent(ev)
				},
				OnUsage: func(tokens, inTokens, outTokens, cacheReadTokens int64) {
					e.mu.Lock()
					e.liveRunUsage[run.ID] = liveRunTokens{
						botID:     bot.ID,
						driver:    drv,
						account:   acc,
						tokens:    tokens,
						inTokens:  inTokens,
						outTokens: outTokens,
						cacheRead: cacheReadTokens,
					}
					e.mu.Unlock()
				},
				OnParkInput: func(p ParkedInput) {
					p.RunID = run.ID
					p.BotID = bot.ID
					if p.At == 0 {
						p.At = e.now().UnixMilli()
					}
					if p.RuleEligible && p.Command != "" {
						e.RegisterPendingRuleCommand(run.ID, p.RequestID, bot.ID, p.Command)
					}
					isParked.Store(true)
					if beats != nil {
						beats.SetWaiting(true)
					}
					e.mu.Lock()
					e.parked[run.ID] = p
					e.mu.Unlock()
					runMu.Lock()
					run.Status = StatusNeedsInput
					run.NeedsInputMsg = p.Title
					_ = e.store.SaveRun(context.Background(), run)
					runMu.Unlock()
					e.appendRunEvent(RunEvent{RunID: run.ID, BotID: bot.ID, Kind: "needs_input", Text: p.Title})
					e.notify()
				},
				OnClearInput: func(reqID string) {
					isParked.Store(false)
					if beats != nil {
						beats.SetWaiting(false)
					}
					e.ClearPendingRuleCommand(run.ID, reqID)
					e.mu.Lock()
					if cur, ok := e.parked[run.ID]; ok && (reqID == "" || cur.RequestID == reqID) {
						delete(e.parked, run.ID)
					}
					e.mu.Unlock()
					runMu.Lock()
					if run.Status == StatusNeedsInput {
						run.Status = StatusRunning
						run.NeedsInputMsg = ""
						_ = e.store.SaveRun(context.Background(), run)
						runMu.Unlock()
						e.notify()
						return
					}
					runMu.Unlock()
				},
			})
		}

		usedDriver := driver
		usedAccount := account
		usedFallback := run.UsedFallback
		res := execOnce(driver, usedAccount, model, usedFallback)

		// Rotate through any remaining selected accounts if the primary account hit quota mid-run.
		if res.QuotaHit && len(backupAccounts) > 0 {
			for _, nextAcc := range backupAccounts {
				if !e.accountSupportsModel(usedDriver, nextAcc, model) {
					continue
				}
				if run.Origin != OriginPerson {
					if ok, _ := e.quotaAllowsStart(usedDriver, nextAcc, bot.Schedule); !ok {
						continue
					}
				} else if !e.accountNotHardExhausted(usedDriver, nextAcc) {
					continue
				}
				e.appendRunEvent(RunEvent{
					RunID: run.ID,
					BotID: bot.ID,
					Kind:  "status",
					Text:  fmt.Sprintf("Quota hit on %s — rotating to next selected account (%s)", formatDriverAccount(usedDriver, usedAccount), nextAcc),
				})
				usedAccount = nextAcc
				res = execOnce(usedDriver, usedAccount, model, usedFallback)
				if !res.QuotaHit {
					break
				}
			}
		}

		// Automatic fallback (another account on the same provider OR another provider) if quota hit.
		if res.QuotaHit {
			if fbDrv, fbAcc, fbMdl, fbOK := e.resolveFallbackTarget(bot, usedDriver, usedAccount); fbOK {
				eligible := true
				if e.quota != nil {
					if run.Origin != OriginPerson {
						eligible, _ = e.quotaAllowsStart(fbDrv, fbAcc, bot.Schedule)
					} else {
						eligible = e.accountNotHardExhausted(fbDrv, fbAcc)
					}
				}
				if eligible {
					e.appendRunEvent(RunEvent{
						RunID: run.ID,
						BotID: bot.ID,
						Kind:  "status",
						Text:  fmt.Sprintf("Quota hit on %s — failing over to %s", formatDriverAccount(usedDriver, usedAccount), formatDriverAccount(fbDrv, fbAcc)),
					})
					usedFallback = true
					usedDriver = fbDrv
					usedAccount = fbAcc
					res = execOnce(fbDrv, fbAcc, fbMdl, true)
				}
			}
		}

		// Persist native provider session ID & trigger auto-compaction if context threshold exceeded.
		if bot.Kind != KindRepo && !isQuickReply && res.Err == nil && !res.QuotaHit && !usedFallback {
			e.recordBotSessionUsage(context.Background(), bot, res.SessionID, usedDriver, res.TokensUsed, res.ContextTokens)
		}

		finished := e.now()
		runMu.Lock()
		run.UsedFallback = usedFallback
		run.SessionDriver = usedDriver
		run.SessionAccount = usedAccount
		run.ThreadID = res.ThreadID
		summaryText := e.redactSecrets(strings.TrimSpace(res.Summary))
		queueFollowup := false
		if isQuickReply && strings.Contains(summaryText, "[QUEUE_FOLLOWUP]") {
			queueFollowup = true
		}
		summaryText = voice.CleanBotVoice(summaryText, bot.Name)
		run.Summary = summaryText
		run.Artifacts = res.Artifacts
		if run.Artifacts == nil {
			run.Artifacts = []string{}
		}
		run.TurnCount = res.TurnCount
		run.TokensUsed = res.TokensUsed
		run.InputTokens = res.InputTokens
		run.OutputTokens = res.OutputTokens
		run.CacheReadTokens = res.CacheReadTokens
		run.ContextTokens = res.ContextTokens
		run.ModelUsed = res.ModelUsed

		parsedNeedsInput := ""
		if res.NeedsInput == "" && res.Err == nil && !res.QuotaHit {
			if q, def, ok := ParseNeedsInput(summaryText); ok {
				parsedNeedsInput = q
				if def != "" {
					parsedNeedsInput = q + " (Default: " + def + ")"
				}
			}
		}

		e.mu.Lock()
		parkedAsk, hasParkedAsk := e.parked[run.ID]
		hasSyntheticAsk := hasParkedAsk && strings.HasPrefix(parkedAsk.RequestID, "ask-")
		e.mu.Unlock()

		switch {
		case res.QuotaHit:
			run.Status = StatusWaitingQuota
			run.Outcome = "quota_hit"
			if sessID := strings.TrimSpace(res.SessionID); sessID != "" {
				run.SessionID = sessID
				run.SessionDriver = usedDriver
				run.SessionAccount = usedAccount
			}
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
					Driver:     usedDriver,
					Account:    usedAccount,
					ResumeAt:   res.QuotaResetsAt,
					Prompt:     "Continue from where you hit the usage limit.",
				})
			}
		case res.NeedsInput != "":
			run.Status = StatusNeedsInput
			run.Outcome = "needs_input"
			run.NeedsInputMsg = res.NeedsInput
		case parsedNeedsInput != "":
			run.Status = StatusNeedsInput
			run.Outcome = "needs_input"
			run.NeedsInputMsg = parsedNeedsInput
		case hasSyntheticAsk && res.Err == nil:
			run.Status = StatusNeedsInput
			run.Outcome = "needs_input"
			run.NeedsInputMsg = parkedAsk.Title
		case res.Err != nil:
			if runCtx.Err() == context.Canceled && !timedOut.Load() {
				if e.stopping.Load() {
					if run.RoomID == "" && run.ParentRunID == "" && !isWorker {
						run.Status = StatusQueued
						run.Outcome = "interrupted"
						run.Summary = "Interrupted by app restart; queued to rerun"
						run.ErrorText = ""
						run.StartedAt = nil
						run.FinishedAt = nil
						if sessID := strings.TrimSpace(res.SessionID); sessID != "" {
							run.SessionID = sessID
							run.SessionDriver = usedDriver
							run.SessionAccount = usedAccount
						}
					} else {
						run.Status = StatusFailed
						run.Outcome = "interrupted"
						run.ErrorText = "interrupted by app restart"
						run.FinishedAt = &finished
					}
				} else if e.consumeInteractiveYield(run.ID) {
					if run.RoomID == "" && run.ParentRunID == "" && !isWorker {
						run.Status = StatusQueued
						run.Outcome = "yielded_interactive"
						run.Summary = "Paused while you work; will resume when idle"
						run.ErrorText = ""
						run.StartedAt = nil
						run.FinishedAt = nil
						if sessID := strings.TrimSpace(res.SessionID); sessID != "" {
							run.SessionID = sessID
							run.SessionDriver = usedDriver
							run.SessionAccount = usedAccount
						}
					} else {
						run.Status = StatusCancelled
						run.Outcome = "yielded_interactive"
						run.Summary = "Paused while you work"
						run.ErrorText = ""
						run.FinishedAt = &finished
					}
				} else {
					run.Status = StatusCancelled
					run.Outcome = "cancelled"
					run.FinishedAt = &finished
				}
			} else {
				run.Status = StatusFailed
				run.Outcome = "failed"
				if timedOut.Load() {
					run.ErrorText = fmt.Sprintf("run exceeded max active duration (%s)", e.maxRunDuration)
				} else {
					run.ErrorText = e.redactSecrets(res.Err.Error())
				}
				// Re-read latest bot state so any config updates made during the run (e.g. bot_update_config) are preserved.
				latestBot := bot
				if fresh, ok, getErr := e.GetBot(context.Background(), bot.ID); getErr == nil && ok {
					latestBot = fresh
				}
				latestBot.ConsecutiveFails++
				if latestBot.MaxConsecutiveFails > 0 && latestBot.ConsecutiveFails >= latestBot.MaxConsecutiveFails {
					latestBot.Enabled = false
				}
				latestBot.UpdatedAt = finished
				_ = e.saveBotPreservingAccounts(context.Background(), latestBot)
				run.FinishedAt = &finished
			}
		default:
			run.Status = StatusCompleted
			run.Outcome = "done"
			run.FinishedAt = &finished
			latestBot := bot
			if fresh, ok, getErr := e.GetBot(context.Background(), bot.ID); getErr == nil && ok {
				latestBot = fresh
			}
			if latestBot.ConsecutiveFails > 0 {
				latestBot.ConsecutiveFails = 0
				latestBot.UpdatedAt = finished
				_ = e.saveBotPreservingAccounts(context.Background(), latestBot)
			}
		}

		settledRun := run
		shouldSettleWorktree := run.Status == StatusCompleted && run.WorktreePath != "" && bot.Kind == KindRepo && !isWorker
		runMu.Unlock()

		if shouldSettleWorktree {
			e.settleCompletedRepoWorktree(context.Background(), bot, &settledRun)
		}

		runMu.Lock()
		run = settledRun
		_ = e.store.SaveRun(context.Background(), run)
		runMu.Unlock()

		if isQuickReply && queueFollowup && run.Status == StatusCompleted && !e.stopping.Load() {
			if _, qErr := e.TriggerRunWithFiles(context.Background(), bot.ID, OriginPerson, run.PromptSnapshot, run.Files); qErr != nil {
				// Ignore errors if hourly limit hit; quick reply already informed the user.
			}
		}
	}()
}

// settleCompletedRepoWorktree cleans up empty/already-merged repo worktrees and,
// when ApprovalAuto is enabled, auto-merges any remaining worktree changes back into bot.Cwd.
func (e *Engine) settleCompletedRepoWorktree(ctx context.Context, bot Bot, run *BotRun) {
	if run == nil || run.WorktreePath == "" || strings.TrimSpace(bot.Cwd) == "" {
		return
	}
	diff, err := InspectWorktreeDiff(ctx, bot.Cwd, run.WorktreePath, run.BranchName)
	if err != nil {
		return
	}
	if !diff.HasChanges {
		if err := RemoveWorktree(ctx, bot.Cwd, run.WorktreePath); err != nil {
			return
		}
		if strings.TrimSpace(run.BranchName) != "" {
			_ = gitCmd(ctx, bot.Cwd, "branch", "-d", run.BranchName).Run()
		}
		run.WorktreePath = ""
		return
	}
	if bot.ApprovalMode != ApprovalAuto {
		return
	}
	if run.UsedFallback && fallbackRequiresReview(bot.FallbackInstructions) {
		e.appendRunEvent(RunEvent{
			RunID:  run.ID,
			BotID:  bot.ID,
			RoomID: run.RoomID,
			Kind:   "status",
			Text:   "Fallback worktree left unmerged for review",
		})
		return
	}

	e.mergeMu.Lock()
	defer e.mergeMu.Unlock()

	firstLine := strings.TrimSpace(strings.SplitN(run.Summary, "\n", 2)[0])
	if len(firstLine) > 100 {
		firstLine = strings.TrimSpace(firstLine[:100])
	}
	if firstLine == "" {
		firstLine = "apply changes"
	}
	commitMsg := fmt.Sprintf("bot(%s): %s", bot.Name, firstLine)
	if err := MergeWorktree(ctx, bot.Cwd, run.WorktreePath, run.BranchName, commitMsg, false); err != nil {
		e.appendRunEvent(RunEvent{
			RunID: run.ID,
			BotID: bot.ID,
			Kind:  "status",
			Text:  "Auto-merge skipped: " + err.Error(),
		})
		return
	}
	run.WorktreePath = ""
	run.Outcome = "merged"
	e.appendRunEvent(RunEvent{
		RunID: run.ID,
		BotID: bot.ID,
		Kind:  "status",
		Text:  "Auto-merged worktree changes",
	})
}

// CancelRun stops an active bot run.
func (e *Engine) CancelRun(ctx context.Context, runID string) error {
	e.mu.Lock()
	cancel, ok := e.activeRuns[runID]
	delete(e.parked, runID)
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

// ResolveNeedsInput approves or rejects a run parked in post-turn needs_input state.
func (e *Engine) ResolveNeedsInput(ctx context.Context, runID string, approve bool, note string) (BotRun, error) {
	// If there is a live parked approval/question handle, resolve it directly first.
	if p, ok := e.GetParkedInput(runID); ok {
		decision := "deny"
		if approve {
			decision = "allow"
		}
		var answers []string
		if strings.TrimSpace(note) != "" {
			answers = []string{strings.TrimSpace(note)}
		} else if approve && len(p.Options) > 0 {
			answers = []string{p.Options[0]}
		}
		if err := e.RespondParkedInput(ctx, runID, p.RequestID, decision, answers); err != nil {
			return BotRun{}, err
		}
		r, _, _ := e.store.GetRun(ctx, runID)
		return r, nil
	}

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
	bot, ok, err := e.GetBot(ctx, run.BotID)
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
	acc, backups, _, _ := e.selectAccountForDriver(bot, bot.Driver, OriginPerson)
	e.launchRun(bot, run, bot.Driver, acc, backups, bot.Model)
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

func isAutonomousRun(run BotRun) bool {
	return run.Origin != OriginPerson && !run.HumanRooted && run.RoomID == "" && run.Mode != ModeQuickReply
}

func (e *Engine) interactiveYieldBlocking(bot Bot, now time.Time) bool {
	if !bot.Schedule.YieldToInteractive {
		return false
	}
	if e.interactiveActive != nil && e.interactiveActive() {
		e.mu.Lock()
		if now.After(e.lastInteractiveAt) {
			e.lastInteractiveAt = now
		}
		e.mu.Unlock()
		return true
	}
	e.mu.Lock()
	last := e.lastInteractiveAt
	e.mu.Unlock()
	if last.IsZero() {
		return false
	}
	cd := EffectiveInteractiveCooldown(bot.Schedule)
	return cd > 0 && now.Sub(last) < cd
}

func (e *Engine) NotifyInteractiveActivity() {
	if e == nil {
		return
	}
	now := e.now()
	e.mu.Lock()
	if now.After(e.lastInteractiveAt) {
		e.lastInteractiveAt = now
	}
	e.mu.Unlock()
}

func (e *Engine) NotifyInteractiveTurnStarted() {
	if e == nil {
		return
	}
	e.NotifyInteractiveActivity()
	e.pauseAutonomousRunsForInteractive()
}

func (e *Engine) pauseAutonomousRunsForInteractive() {
	if e == nil || e.store == nil {
		return
	}
	type activeEntry struct {
		runID  string
		botID  string
		cancel context.CancelFunc
	}
	e.mu.Lock()
	entries := make([]activeEntry, 0, len(e.activeRuns))
	for runID, cancel := range e.activeRuns {
		entries = append(entries, activeEntry{
			runID:  runID,
			botID:  e.runBot[runID],
			cancel: cancel,
		})
	}
	e.mu.Unlock()

	ctx := context.Background()
	for _, entry := range entries {
		run, ok, err := e.store.GetRun(ctx, entry.runID)
		if err != nil || !ok || !isAutonomousRun(run) {
			continue
		}
		bot, bok, err := e.GetBot(ctx, entry.botID)
		if err != nil || !bok || !bot.Schedule.YieldToInteractive {
			continue
		}
		e.mu.Lock()
		if e.interactiveYielded == nil {
			e.interactiveYielded = make(map[string]bool)
		}
		e.interactiveYielded[entry.runID] = true
		e.mu.Unlock()
		if run.ParentRunID == "" && run.Mode != ModeWorker {
			e.appendRunEvent(RunEvent{
				RunID: entry.runID,
				BotID: entry.botID,
				Kind:  "status",
				Text:  "Paused while you work; will resume when idle",
			})
		}
		entry.cancel()
	}
}

func (e *Engine) consumeInteractiveYield(runID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.interactiveYielded[runID] {
		return false
	}
	delete(e.interactiveYielded, runID)
	return true
}

// Tick evaluates due quota-reset resumes, all configured zero-token triggers (bot_triggers),
// and bot-level schedule policies.
func (e *Engine) Tick(ctx context.Context, isBoot bool) {
	if e == nil || e.store == nil {
		return
	}
	if e.UpdateDraining() {
		return
	}
	now := e.now()
	if e.interactiveActive != nil && e.interactiveActive() {
		e.NotifyInteractiveTurnStarted()
	}

	// 1. Process due quota-reset resumes (both interactive threads and bot runs).
	resumedBotIDs := make(map[string]bool)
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
						e.notify()
					}
				}
			case "bot_run":
				if e.GlobalPaused() {
					continue
				}
				if run, ok, _ := e.store.GetRun(ctx, item.TargetID); ok {
					// Deduplicate stacked waiting items for the same bot so it never fires
					// multiple backlog runs back-to-back after a quota reset.
					if resumedBotIDs[run.BotID] {
						_ = e.store.UpdateQuotaResumeStatus(ctx, item.ID, "cancelled")
						if run.Status == StatusWaitingQuota {
							finished := now
							run.Status = StatusCancelled
							run.Outcome = "deduplicated"
							run.Summary = "Merged into resumed run"
							run.FinishedAt = &finished
							_ = e.store.SaveRun(ctx, run)
						}
						continue
					}
					e.mu.Lock()
					_, busy := e.botActive[run.BotID]
					e.mu.Unlock()
					if busy {
						continue
					}
					if bot, bok, _ := e.GetBot(ctx, run.BotID); bok && bot.Enabled {
						if isAutonomousRun(run) && e.interactiveYieldBlocking(bot, now) {
							continue
						}
						drv := item.Driver
						if drv == "" {
							drv = bot.Driver
						}
						acc := item.Account
						var backups []string
						if acc == "" {
							acc, backups, _, _ = e.selectAccountForDriver(bot, drv, OriginQuotaReset)
						}
						if okQuota, _ := e.quotaAllowsStart(drv, acc, bot.Schedule); !okQuota {
							continue
						}
						resumedBotIDs[run.BotID] = true
						_ = e.store.UpdateQuotaResumeStatus(ctx, item.ID, "resumed")
						run.ResumeAt = nil
						run.PromptSnapshot = appendQuotaResumePrompt(run.PromptSnapshot, item.Prompt, run.WorktreePath, run.BranchName)
						mdl := bot.Model
						if drv != "" && strings.EqualFold(drv, effectiveFallbackDriver(bot)) && (!strings.EqualFold(drv, bot.Driver) || (bot.FallbackAccount != "" && strings.EqualFold(acc, bot.FallbackAccount))) {
							run.UsedFallback = true
							if strings.TrimSpace(bot.FallbackModel) != "" {
								mdl = bot.FallbackModel
							}
						}
						e.launchRun(bot, run, drv, acc, backups, mdl)
					}
				}
			}
		}
	}

	if e.GlobalPaused() {
		if queuedBots, err := e.store.ListQueuedPersonBotIDs(ctx); err == nil {
			for _, botID := range queuedBots {
				e.drainQueuedRun(botID)
			}
		}
		return
	}

	// Drain any crash-persisted FIFO queued runs before evaluating new triggers.
	if queuedBots, err := e.store.ListQueuedBotIDs(ctx); err == nil {
		for _, botID := range queuedBots {
			e.drainQueuedRun(botID)
		}
	}

	botsList, err := e.ListBots(ctx)
	if err != nil {
		return
	}
	idleScore := 0.5
	if e.idle != nil {
		idleScore = e.idle.CurrentIdleScore(ctx)
	}

	for _, bot := range botsList {
		if !bot.Enabled {
			continue
		}
		if e.interactiveYieldBlocking(bot, now) {
			continue
		}

		e.mu.Lock()
		_, busy := e.botActive[bot.ID]
		e.mu.Unlock()
		if busy {
			continue
		}

		// When SmartIdle is enabled and presence tracking reports the user is actively using the PC,
		// defer scheduled/polling runs until the PC enters a quiet window (idleScore >= 0.65).
		deferForActiveUser := bot.Schedule.SmartIdle && e.idle != nil && idleScore < 0.65

		// 2. Evaluate explicit per-bot zero-token triggers / routines first.
		firedTrigger := false
		if triggers, err := e.store.ListTriggers(ctx, bot.ID); err == nil {
			for _, trig := range triggers {
				if !trig.Enabled {
					continue
				}
				if deferForActiveUser && trig.Kind != "on_boot" {
					continue
				}
				evalRes, evalErr := EvaluateTrigger(ctx, trig, bot, now, isBoot, idleScore, e.vault, e.httpClient)
				checked := now
				trig.LastCheckedAt = &checked
				if evalRes.NextRunAt != nil {
					trig.NextRunAt = evalRes.NextRunAt
				}

				if evalErr != nil || !evalRes.Fired {
					if evalRes.NewHash != "" {
						trig.LastStateHash = evalRes.NewHash
					}
					_ = e.store.SaveTrigger(ctx, trig)
					continue
				}
				prompt := bot.SystemPrompt
				if strings.TrimSpace(evalRes.DeltaPrompt) != "" {
					if strings.TrimSpace(prompt) != "" {
						prompt += "\n\n" + evalRes.DeltaPrompt
					} else {
						prompt = evalRes.DeltaPrompt
					}
				}
				origin := OriginTrigger
				if trig.Kind == "cron" || trig.Kind == "interval" || trig.Kind == "on_boot" {
					origin = OriginSchedule
				} else if trig.Kind == "smart_idle" {
					origin = OriginSmartIdle
				}
				if _, err := e.TriggerRun(ctx, bot.ID, origin, prompt); err == nil {
					if evalRes.NewHash != "" {
						trig.LastStateHash = evalRes.NewHash
					}
					_ = e.store.SaveTrigger(ctx, trig)
					firedTrigger = true
					break
				}
				// TriggerRun failed (e.g. hourly/daily cap or paused): preserve old LastStateHash so it retries when eligible.
				_ = e.store.SaveTrigger(ctx, trig)
			}
		}
		if firedTrigger {
			continue
		}

		// 3. Fallback to bot-level schedule flags.
		if isBoot && bot.Schedule.OnBoot {
			_, _ = e.TriggerRun(ctx, bot.ID, OriginSchedule, "")
			continue
		}
		if bot.Schedule.IntervalMinutes > 0 && !deferForActiveUser {
			runs, _ := e.store.ListRuns(ctx, bot.ID, 1)
			due := len(runs) == 0 || now.Sub(runs[0].CreatedAt) >= time.Duration(bot.Schedule.IntervalMinutes)*time.Minute
			if due {
				origin := OriginSchedule
				if bot.Schedule.SmartIdle {
					origin = OriginSmartIdle
				}
				_, _ = e.TriggerRun(ctx, bot.ID, origin, "")
				continue
			}
		}
		if bot.Schedule.SmartIdle && idleScore >= 0.65 {
			cooldown := 2 * time.Hour
			if bot.Schedule.IntervalMinutes > 0 {
				cooldown = time.Duration(bot.Schedule.IntervalMinutes) * time.Minute
			}
			runs, _ := e.store.ListRuns(ctx, bot.ID, 3)
			hasPending := false
			for _, r := range runs {
				if r.Status == StatusWaitingQuota || r.Status == StatusQueued || r.Status == StatusRunning || r.Status == StatusNeedsInput {
					hasPending = true
					break
				}
			}
			due := !hasPending && (len(runs) == 0 || now.Sub(runs[0].CreatedAt) >= cooldown)
			if due {
				_, _ = e.TriggerRun(ctx, bot.ID, OriginSmartIdle, "")
			}
		}
	}
}

// CheckInvariants validates DuskBot-style runtime state invariants (used in tests and diagnostics).
func (e *Engine) CheckInvariants(ctx context.Context) []string {
	var problems []string
	runs, err := e.store.ListRuns(ctx, "", 200)
	if err != nil {
		return []string{"failed to read runs: " + err.Error()}
	}
	e.mu.Lock()
	activeCopy := make(map[string]bool, len(e.activeRuns))
	for id := range e.activeRuns {
		activeCopy[id] = true
	}
	parkedCopy := make(map[string]ParkedInput, len(e.parked))
	for id, p := range e.parked {
		parkedCopy[id] = p
	}
	e.mu.Unlock()

	for _, r := range runs {
		if r.Status == StatusRunning && !activeCopy[r.ID] {
			problems = append(problems, fmt.Sprintf("I1 run %s is marked running without an active worker", r.ID))
		}
		if r.Status == StatusNeedsInput && strings.TrimSpace(r.NeedsInputMsg) == "" {
			if _, hasParked := parkedCopy[r.ID]; !hasParked {
				problems = append(problems, fmt.Sprintf("I2 run %s is needs_input without a message or parked request", r.ID))
			}
		}
		if (r.Status == StatusCompleted || r.Status == StatusFailed || r.Status == StatusCancelled) && r.FinishedAt == nil {
			problems = append(problems, fmt.Sprintf("I3 terminal run %s is missing finishedAt", r.ID))
		}
	}
	return problems
}

// Overview builds the compact snapshot powering Bot Mode's 3-column UI.
func (e *Engine) Overview(ctx context.Context) (Overview, error) {
	botsList, err := e.ListBots(ctx)
	if err != nil {
		return Overview{}, err
	}
	queue, _ := e.store.ListWaitingQuotaResumes(ctx)

	e.mu.Lock()
	activeByBot := make(map[string]string, len(e.botActive))
	for bID, rID := range e.botActive {
		activeByBot[bID] = rID
	}
	anyRunByBot := make(map[string]string, len(e.runBot))
	for rID, bID := range e.runBot {
		if _, exists := anyRunByBot[bID]; !exists {
			anyRunByBot[bID] = rID
		}
	}
	parkedByBot := make(map[string]ParkedInput, len(e.parked))
	for _, p := range e.parked {
		parkedByBot[p.BotID] = p
	}
	e.mu.Unlock()

	digest := make([]DigestRow, 0, len(botsList))

	for _, bot := range botsList {
		runs, _ := e.store.ListRuns(ctx, bot.ID, 8)
		row := DigestRow{
			BotID:    bot.ID,
			BotName:  bot.Name,
			BotIcon:  bot.Icon,
			Enabled:  bot.Enabled,
			Status:   "idle",
			LastDid:  "No runs yet",
			NeedsYou: "No",
		}
		if !bot.Enabled || e.GlobalPaused() {
			row.Status = "paused"
		}
		// Pick the latest meaningful non-queued run for the sidebar preview (skip cancelled/deduplicated housekeeping runs).
		var picked *BotRun
		var queuedFallback *BotRun
		for i := range runs {
			if runs[i].Status == StatusCancelled && (runs[i].Outcome == "deduplicated" || strings.HasPrefix(runs[i].Summary, "Cleaned stacked")) {
				continue
			}
			if runs[i].Status == StatusQueued {
				if queuedFallback == nil {
					queuedFallback = &runs[i]
				}
				continue
			}
			picked = &runs[i]
			break
		}
		if picked == nil {
			if queuedFallback != nil {
				picked = queuedFallback
			} else if len(runs) > 0 {
				picked = &runs[0]
			}
		}
		if picked != nil {
			r := *picked
			t := r.CreatedAt
			row.LastRunAt = &t
			cleanSummary := strings.TrimSpace(strings.ReplaceAll(r.Summary, "[QUEUE_FOLLOWUP]", ""))
			if cleanSummary != "" {
				row.LastDid = cleanSummary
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
		// Live in-memory active state overrides stale/queued SQLite ordering (covers room turns, workers, and follow-ups).
		if p, parked := parkedByBot[bot.ID]; parked {
			row.Status = "needs_input"
			row.ActiveRunID = p.RunID
			if p.Title != "" {
				row.NeedsYou = p.Title
			} else {
				row.NeedsYou = "Needs approval"
			}
		} else if liveRunID := activeByBot[bot.ID]; liveRunID != "" {
			row.Status = "running"
			row.ActiveRunID = liveRunID
		} else if liveRunID := anyRunByBot[bot.ID]; liveRunID != "" {
			row.Status = "running"
			row.ActiveRunID = liveRunID
		}
		digest = append(digest, row)
	}

	rooms, _ := e.store.ListRooms(ctx)
	if botsList == nil {
		botsList = []Bot{}
	}
	if queue == nil {
		queue = []QuotaResumeItem{}
	}
	if rooms == nil {
		rooms = []BotRoom{}
	}
	return Overview{
		GlobalPaused: e.GlobalPaused(),
		Bots:         botsList,
		Digest:       digest,
		QuotaQueue:   queue,
		Rooms:        rooms,
	}, nil
}

func appendQuotaResumePrompt(orig, continuePrompt, worktreePath, branchName string) string {
	const startTag = "<quota_resume>"
	const endTag = "</quota_resume>"
	base := strings.TrimSpace(orig)
	if idx := strings.Index(base, startTag); idx >= 0 {
		if endIdx := strings.Index(base[idx:], endTag); endIdx >= 0 {
			before := strings.TrimSpace(base[:idx])
			after := strings.TrimSpace(base[idx+endIdx+len(endTag):])
			if before != "" && after != "" {
				base = before + "\n\n" + after
			} else if before != "" {
				base = before
			} else {
				base = after
			}
		}
	}
	note := strings.TrimSpace(continuePrompt)
	if note == "" {
		note = "Continue from where you hit the usage limit."
	}
	var lines []string
	lines = append(lines, note)
	if wt := strings.TrimSpace(worktreePath); wt != "" {
		wtLine := "Worktree path: " + wt
		if br := strings.TrimSpace(branchName); br != "" {
			wtLine += " (branch: " + br + ")"
		}
		lines = append(lines, wtLine)
	}
	resumeBlock := startTag + "\n" + strings.Join(lines, "\n") + "\n" + endTag
	if base == "" {
		return resumeBlock
	}
	return base + "\n\n" + resumeBlock
}
