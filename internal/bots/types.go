package bots

import (
	"time"

	"composer/internal/domain"
)

type BotKind string

const (
	KindRepo      BotKind = "repo"
	KindWorkspace BotKind = "workspace"
	KindGeneral   BotKind = "general"
)

type ApprovalMode string

const (
	ApprovalReview ApprovalMode = "review"
	ApprovalAuto   ApprovalMode = "auto"
)

type RunOrigin string

const (
	OriginPerson     RunOrigin = "person"
	OriginSchedule   RunOrigin = "schedule"
	OriginTrigger    RunOrigin = "trigger"
	OriginQuotaReset RunOrigin = "quota_reset"
	OriginAgentMCP   RunOrigin = "agent_mcp"
	OriginSmartIdle  RunOrigin = "smart_idle"
)

type RunStatus string

const (
	StatusQueued        RunStatus = "queued"
	StatusWaitingWindow RunStatus = "waiting_window"
	StatusWaitingQuota  RunStatus = "waiting_quota"
	StatusRunning       RunStatus = "running"
	StatusNeedsInput    RunStatus = "needs_input"
	StatusCompleted     RunStatus = "completed"
	StatusFailed        RunStatus = "failed"
	StatusCancelled     RunStatus = "cancelled"
)

const DefaultInteractiveCooldownMins = 30

type SchedulePolicy struct {
	SmartIdle               bool `json:"smartIdle"`
	OnBoot                  bool `json:"onBoot"`
	OnQuotaReset            bool `json:"onQuotaReset"`
	IntervalMinutes         int  `json:"intervalMinutes"`         // 0 = disabled
	QuotaReservePct         int  `json:"quotaReservePct"`         // default 25
	UseItOrLoseItMins       int  `json:"useItOrLoseItMins"`       // default 90
	YieldToInteractive      bool `json:"yieldToInteractive"`      // pause new starts when user is actively chatting
	InteractiveCooldownMins int  `json:"interactiveCooldownMins"` // 0 = default 30m, -1 = no cooldown
}

func DefaultSchedulePolicy() SchedulePolicy {
	return SchedulePolicy{
		SmartIdle:               true,
		OnBoot:                  false,
		OnQuotaReset:            true,
		IntervalMinutes:         0,
		QuotaReservePct:         25,
		UseItOrLoseItMins:       90,
		YieldToInteractive:      true,
		InteractiveCooldownMins: DefaultInteractiveCooldownMins,
	}
}

func EffectiveInteractiveCooldown(p SchedulePolicy) time.Duration {
	if !p.YieldToInteractive || p.InteractiveCooldownMins < 0 {
		return 0
	}
	if p.InteractiveCooldownMins == 0 {
		return DefaultInteractiveCooldownMins * time.Minute
	}
	return time.Duration(p.InteractiveCooldownMins) * time.Minute
}

type RunMode string

const (
	ModeDirect     RunMode = "direct"
	ModeCoordinator RunMode = "coordinator"
	ModeWorker     RunMode = "worker"
	ModeQuickReply RunMode = "quick_reply"
)

// BotFileRef attaches an image or file path to a bot or room message.
type BotFileRef struct {
	Path string `json:"path"`
	Mime string `json:"mime,omitempty"`
	Name string `json:"name,omitempty"`
}

type ApprovalRule struct {
	BotID     string    `json:"botId"`
	Kind      string    `json:"kind"` // "command"
	Command   string    `json:"command"`
	CreatedAt time.Time `json:"createdAt"`
}

type DelegationState string

const (
	DelegationSent      DelegationState = "sent"
	DelegationRunning   DelegationState = "running"
	DelegationWaiting   DelegationState = "waiting"
	DelegationCompleted DelegationState = "completed"
	DelegationFailed    DelegationState = "failed"
	DelegationCancelled DelegationState = "cancelled"
)

type DelegationError struct {
	Code      string `json:"code"` // quota_limit | timeout | cancelled | bot_paused | provider_error | unknown
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type BotDelegation struct {
	ID            string           `json:"id"`
	ParentRunID   string           `json:"parentRunId,omitempty"`
	FromBotID     string           `json:"fromBotId"`
	FromBotName   string           `json:"fromBotName,omitempty"`
	ToBotID       string           `json:"toBotId"`
	ToBotName     string           `json:"toBotName,omitempty"`
	ChildRunID    string           `json:"childRunId,omitempty"`
	Brief         string           `json:"brief"`
	Depth         int              `json:"depth"`
	Chain         []string         `json:"chain,omitempty"`
	HumanRooted   bool             `json:"humanRooted"`
	State         DelegationState  `json:"state"`
	ResultSummary string           `json:"resultSummary,omitempty"`
	Error         *DelegationError `json:"error,omitempty"`
	CreatedAt     time.Time        `json:"createdAt"`
	SettledAt     *time.Time       `json:"settledAt,omitempty"`
}

const DefaultCompactionThreshold int64 = 60000

type Bot struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	Role                 string         `json:"role,omitempty"`
	Description          string         `json:"description"`
	Icon                 string         `json:"icon"`
	TalkingStyle         string         `json:"talkingStyle,omitempty"`
	SystemPrompt         string         `json:"systemPrompt"`
	Kind                 BotKind        `json:"kind"`
	Cwd                  string         `json:"cwd"`
	Driver               string         `json:"driver"`
	Account              string         `json:"account"`
	AccountIDs           []string       `json:"accountIds,omitempty"`
	Model                string         `json:"model"`
	ExecutorModel        string         `json:"executorModel,omitempty"`
	FallbackDriver       string         `json:"fallbackDriver"`
	FallbackAccount      string         `json:"fallbackAccount"`
	FallbackModel        string         `json:"fallbackModel"`
	FallbackInstructions string         `json:"fallbackInstructions"`
	SubagentDriver       string         `json:"subagentDriver,omitempty"`
	SubagentModel        string         `json:"subagentModel,omitempty"`
	SubagentAccounts     []string       `json:"subagentAccounts,omitempty"`
	SessionID            string         `json:"sessionId"`
	SessionDriver        string         `json:"sessionDriver"`
	SessionTokens        int64          `json:"sessionTokens"`
	CompactionThreshold  int64          `json:"compactionThreshold"`
	CompactionSummary    string         `json:"compactionSummary"`
	AllowBrowser         bool           `json:"allowBrowser"`
	AllowedSecrets       []string       `json:"allowedSecrets"`
	MCPServers           []string       `json:"mcpServers"`
	ApprovalMode         ApprovalMode   `json:"approvalMode"`
	ControlWithoutAsking bool           `json:"controlWithoutAsking"`
	MaxParallelTasks     int            `json:"maxParallelTasks"`
	ScopePaths           []string       `json:"scopePaths"`
	ApprovalRules        []ApprovalRule `json:"approvalRules,omitempty"`
	Schedule             SchedulePolicy `json:"schedule"`
	MaxTurnsPerRun       int            `json:"maxTurnsPerRun"`
	MaxRunsPerHour       int            `json:"maxRunsPerHour"`
	MaxRunsPerDay        int            `json:"maxRunsPerDay"`
	MaxConsecutiveFails  int            `json:"maxConsecutiveFails"`
	ConsecutiveFails     int            `json:"consecutiveFails"`
	Enabled              bool           `json:"enabled"`
	CreatedAt            time.Time      `json:"createdAt"`
	UpdatedAt            time.Time      `json:"updatedAt"`
}

type BotTrigger struct {
	ID            string     `json:"id"`
	BotID         string     `json:"botId"`
	Kind          string     `json:"kind"` // cron, interval, on_boot, quota_reset, falacy_board, shell_check, file_watch, smart_idle
	Label         string     `json:"label"`
	ConfigJSON    string     `json:"configJson"`
	LastStateHash string     `json:"lastStateHash"`
	LastCheckedAt *time.Time `json:"lastCheckedAt,omitempty"`
	NextRunAt     *time.Time `json:"nextRunAt,omitempty"`
	Enabled       bool       `json:"enabled"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type BotRun struct {
	ID             string     `json:"id"`
	BotID          string     `json:"botId"`
	RoomID         string     `json:"roomId,omitempty"`
	ParentRunID    string     `json:"parentRunId,omitempty"`
	Mode           RunMode    `json:"mode,omitempty"`
	TaskTitle      string     `json:"taskTitle,omitempty"`
	HumanRooted    bool       `json:"humanRooted,omitempty"`
	UsedFallback   bool       `json:"usedFallback,omitempty"`
	Origin         RunOrigin  `json:"origin"`
	Status         RunStatus  `json:"status"`
	Outcome        string     `json:"outcome"`
	ThreadID       string     `json:"threadId"`
	WorktreePath   string     `json:"worktreePath"`
	BranchName     string     `json:"branchName"`
	SessionID      string     `json:"sessionId,omitempty"`
	SessionDriver  string     `json:"sessionDriver,omitempty"`
	SessionAccount string     `json:"sessionAccount,omitempty"`
	ResumeAt       *time.Time `json:"resumeAt,omitempty"`
	PromptSnapshot string       `json:"promptSnapshot"`
	Summary        string       `json:"summary"`
	NeedsInputMsg  string       `json:"needsInputMsg"`
	Artifacts      []string     `json:"artifacts"`
	Files          []BotFileRef `json:"files,omitempty"`
	TurnCount      int          `json:"turnCount"`
	TokensUsed      int64      `json:"tokensUsed"`
	InputTokens     int64      `json:"inputTokens,omitempty"`
	OutputTokens    int64      `json:"outputTokens,omitempty"`
	CacheReadTokens int64      `json:"cacheReadTokens,omitempty"`
	ContextTokens   int64      `json:"contextTokens,omitempty"`
	ModelUsed       string     `json:"modelUsed,omitempty"`
	ErrorText      string     `json:"errorText"`
	CreatedAt      time.Time  `json:"createdAt"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
}

type BotMemoryEntry struct {
	BotID     string    `json:"botId"`
	Key       string    `json:"key"`
	ValueJSON string    `json:"valueJson"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type QuotaResumeItem struct {
	ID         string    `json:"id"`
	TargetKind string    `json:"targetKind"` // "bot_run" | "interactive_thread"
	TargetID   string    `json:"targetId"`
	Driver     string    `json:"driver"`
	Account    string    `json:"account"`
	ResumeAt   time.Time `json:"resumeAt"`
	Prompt     string    `json:"prompt"`
	Status     string    `json:"status"` // "waiting" | "resumed" | "cancelled" | "failed"
	CreatedAt  time.Time `json:"createdAt"`
}

// QuotaSnapshot describes live remaining capacity for a provider/account.
type QuotaSnapshot struct {
	Known              bool
	RemainingPct       float64   // tightest remaining % across relevant windows (0..100)
	ResetsAt           time.Time // reset time of the tightest window (zero if unknown)
	WeeklyKnown        bool
	WeeklyRemainingPct float64   // weekly remaining % when reported separately (0..100)
	WeeklyResetsAt     time.Time // zero if unknown
}

// DigestRow summarizes a bot's latest activity for the minimal Bot Mode digest table.
type DigestRow struct {
	BotID        string    `json:"botId"`
	BotName      string    `json:"botName"`
	BotIcon      string    `json:"botIcon"`
	Enabled      bool      `json:"enabled"`
	Status       string    `json:"status"` // idle | running | waiting_quota | needs_input | paused
	LastDid      string    `json:"lastDid"`
	NeedsYou     string    `json:"needsYou"`
	LastRunAt    *time.Time `json:"lastRunAt,omitempty"`
	ActiveRunID  string    `json:"activeRunId,omitempty"`
}

type BotRoom struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	MemberBotIDs  []string  `json:"memberBotIds"`
	ResponderMode string    `json:"responderMode,omitempty"` // auto | lead | everyone | mentions
	LeadBotID     string    `json:"leadBotId,omitempty"`
	Instructions  string    `json:"instructions,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type BotRoomMessage struct {
	ID         string       `json:"id"`
	RoomID     string       `json:"roomId"`
	SenderKind string       `json:"senderKind"` // person, bot, system
	SenderID   string       `json:"senderId"`
	SenderName string       `json:"senderName"`
	Text       string       `json:"text"`
	Files      []BotFileRef `json:"files,omitempty"`
	RunID      string       `json:"runId,omitempty"`
	CreatedAt  time.Time    `json:"createdAt"`
}

type BotUsageEntry struct {
	BotID          string     `json:"botId"`
	BotName        string     `json:"botName"`
	BotIcon        string     `json:"botIcon"`
	RunsToday      int        `json:"runsToday"`
	Runs7d         int        `json:"runs7d"`
	RunsTotal      int        `json:"runsTotal"`
	TokensToday    int64      `json:"tokensToday"`
	Tokens7d       int64      `json:"tokens7d"`
	TokensTotal    int64      `json:"tokensTotal"`
	InputTokens7d  int64      `json:"inputTokens7d,omitempty"`
	CacheRead7d    int64      `json:"cacheRead7d,omitempty"`
	InputTokensAll int64      `json:"inputTokensAll,omitempty"`
	CacheReadTotal int64      `json:"cacheReadTotal,omitempty"`
	LastRunAt      *time.Time `json:"lastRunAt,omitempty"`
}

type BotWindowUsage struct {
	BotID           string `json:"botId"`
	BotName         string `json:"botName"`
	BotIcon         string `json:"botIcon"`
	Runs            int    `json:"runs"`
	ActiveRuns      int    `json:"activeRuns,omitempty"`
	Tokens          int64  `json:"tokens"`
	InputTokens     int64  `json:"inputTokens,omitempty"`
	OutputTokens    int64  `json:"outputTokens,omitempty"`
	CacheReadTokens int64  `json:"cacheReadTokens,omitempty"`
}

type AccountUsageEntry struct {
	Driver      string `json:"driver"`
	Account     string `json:"account"`
	Runs7d      int    `json:"runs7d"`
	Tokens7d    int64  `json:"tokens7d"`
	TokensTotal int64  `json:"tokensTotal"`
}

type BotUsageSummary struct {
	TotalTokensToday    int64               `json:"totalTokensToday"`
	TotalTokens7d       int64               `json:"totalTokens7d"`
	TotalTokensAll      int64               `json:"totalTokensAll"`
	TotalInputTokens7d  int64               `json:"totalInputTokens7d,omitempty"`
	TotalCacheRead7d    int64               `json:"totalCacheRead7d,omitempty"`
	TotalInputTokensAll int64               `json:"totalInputTokensAll,omitempty"`
	TotalCacheReadAll   int64               `json:"totalCacheReadAll,omitempty"`
	TotalRunsToday      int                 `json:"totalRunsToday"`
	TotalRuns7d         int                 `json:"totalRuns7d"`
	TotalRunsAll        int                 `json:"totalRunsAll"`
	Bots                []BotUsageEntry     `json:"bots"`
	Accounts            []AccountUsageEntry `json:"accounts"`
}

type Overview struct {
	GlobalPaused bool              `json:"globalPaused"`
	Bots         []Bot             `json:"bots"`
	Digest       []DigestRow       `json:"digest"`
	QuotaQueue   []QuotaResumeItem `json:"quotaQueue"`
	Rooms        []BotRoom         `json:"rooms"`
}

// ParkedInput represents a live approval or question request waiting on the owner.
type ParkedInput struct {
	RunID        string   `json:"runId"`
	BotID        string   `json:"botId"`
	ThreadID     string   `json:"threadId"`
	RequestID    string   `json:"requestId"`
	Kind         string   `json:"kind"` // "approval" | "question"
	Title        string   `json:"title"`
	Detail       string   `json:"detail,omitempty"`
	ToolName     string   `json:"toolName,omitempty"`
	Command      string   `json:"command,omitempty"`
	RuleEligible bool     `json:"ruleEligible,omitempty"`
	Options      []string `json:"options,omitempty"`
	At           int64    `json:"at"`
}

// RunEvent is one live streamed or persisted transcript item for a bot run.
type RunEvent struct {
	RunID        string `json:"runId"`
	BotID        string `json:"botId"`
	RoomID       string `json:"roomId,omitempty"`
	Kind         string `json:"kind"` // "message" | "thought" | "tool_call" | "tool_result" | "needs_input" | "rule_allowed" | "task_spawned" | "delegation" | "rollup" | "reaction" | "status" | "error"
	Text         string `json:"text,omitempty"`
	ToolName     string `json:"toolName,omitempty"`
	ToolTarget   string `json:"toolTarget,omitempty"`
	ToolStatus   string `json:"toolStatus,omitempty"`
	Segment      int    `json:"segment,omitempty"`
	DelegationID string             `json:"delegationId,omitempty"`
	ChildRunID   string             `json:"childRunId,omitempty"`
	Media        *domain.MediaBatch `json:"media,omitempty"`
	Delta        bool               `json:"delta,omitempty"`
	At           int64              `json:"at"`
}

