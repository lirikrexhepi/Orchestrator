package bots

import "time"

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

type SchedulePolicy struct {
	SmartIdle           bool `json:"smartIdle"`
	OnBoot              bool `json:"onBoot"`
	OnQuotaReset        bool `json:"onQuotaReset"`
	IntervalMinutes     int  `json:"intervalMinutes"`     // 0 = disabled
	QuotaReservePct     int  `json:"quotaReservePct"`     // default 25
	UseItOrLoseItMins   int  `json:"useItOrLoseItMins"`   // default 90
	YieldToInteractive  bool `json:"yieldToInteractive"`  // pause new starts when user is actively chatting
}

func DefaultSchedulePolicy() SchedulePolicy {
	return SchedulePolicy{
		SmartIdle:          true,
		OnBoot:             false,
		OnQuotaReset:       true,
		IntervalMinutes:    0,
		QuotaReservePct:    25,
		UseItOrLoseItMins:  90,
		YieldToInteractive: true,
	}
}

type Bot struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	Description         string         `json:"description"`
	Icon                string         `json:"icon"`
	SystemPrompt        string         `json:"systemPrompt"`
	Kind                BotKind        `json:"kind"`
	Cwd                 string         `json:"cwd"`
	Driver              string         `json:"driver"`
	Account             string         `json:"account"`
	AccountIDs          []string       `json:"accountIds,omitempty"`
	Model               string         `json:"model"`
	FallbackDriver      string         `json:"fallbackDriver"`
	FallbackModel       string         `json:"fallbackModel"`
	SessionID           string         `json:"sessionId"`
	SessionDriver       string         `json:"sessionDriver"`
	SessionTokens       int64          `json:"sessionTokens"`
	CompactionThreshold int64          `json:"compactionThreshold"`
	CompactionSummary   string         `json:"compactionSummary"`
	AllowBrowser        bool           `json:"allowBrowser"`
	AllowedSecrets      []string       `json:"allowedSecrets"`
	MCPServers          []string       `json:"mcpServers"`
	ApprovalMode        ApprovalMode   `json:"approvalMode"`
	Schedule            SchedulePolicy `json:"schedule"`
	MaxTurnsPerRun      int            `json:"maxTurnsPerRun"`
	MaxRunsPerHour      int            `json:"maxRunsPerHour"`
	MaxConsecutiveFails int            `json:"maxConsecutiveFails"`
	ConsecutiveFails    int            `json:"consecutiveFails"`
	Enabled             bool           `json:"enabled"`
	CreatedAt           time.Time      `json:"createdAt"`
	UpdatedAt           time.Time      `json:"updatedAt"`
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
	Origin         RunOrigin  `json:"origin"`
	Status         RunStatus  `json:"status"`
	Outcome        string     `json:"outcome"`
	ThreadID       string     `json:"threadId"`
	WorktreePath   string     `json:"worktreePath"`
	BranchName     string     `json:"branchName"`
	ResumeAt       *time.Time `json:"resumeAt,omitempty"`
	PromptSnapshot string     `json:"promptSnapshot"`
	Summary        string     `json:"summary"`
	NeedsInputMsg  string     `json:"needsInputMsg"`
	Artifacts      []string   `json:"artifacts"`
	TurnCount      int        `json:"turnCount"`
	TokensUsed     int64      `json:"tokensUsed"`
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
	Known        bool
	RemainingPct float64   // 0..100
	ResetsAt     time.Time // zero if unknown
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
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	MemberBotIDs []string  `json:"memberBotIds"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type BotRoomMessage struct {
	ID         string    `json:"id"`
	RoomID     string    `json:"roomId"`
	SenderKind string    `json:"senderKind"` // person, bot, system
	SenderID   string    `json:"senderId"`
	SenderName string    `json:"senderName"`
	Text       string    `json:"text"`
	RunID      string    `json:"runId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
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
	RunID     string   `json:"runId"`
	BotID     string   `json:"botId"`
	ThreadID  string   `json:"threadId"`
	RequestID string   `json:"requestId"`
	Kind      string   `json:"kind"` // "approval" | "question"
	Title     string   `json:"title"`
	Detail    string   `json:"detail,omitempty"`
	Options   []string `json:"options,omitempty"`
	At        int64    `json:"at"`
}

// RunEvent is one live streamed or persisted transcript item for a bot run.
type RunEvent struct {
	RunID      string `json:"runId"`
	BotID      string `json:"botId"`
	Kind       string `json:"kind"` // "message" | "thought" | "tool_call" | "tool_result" | "needs_input" | "status" | "error"
	Text       string `json:"text,omitempty"`
	ToolName   string `json:"toolName,omitempty"`
	ToolTarget string `json:"toolTarget,omitempty"`
	ToolStatus string `json:"toolStatus,omitempty"`
	Delta      bool   `json:"delta,omitempty"`
	At         int64  `json:"at"`
}

