package sqlite

import (
	"context"
	"fmt"
)

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial_schema",
		sql: `
-- Workspaces
CREATE TABLE IF NOT EXISTS workspaces (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- Sessions (Agent Workers)
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    custom_name TEXT,
    project_path TEXT NOT NULL,
    branch TEXT,
    driver TEXT NOT NULL,
    model TEXT NOT NULL,
    cli_session_id TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active', 'idle', 'completed', 'archived')),
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_workspace ON sessions(workspace_id);
CREATE INDEX IF NOT EXISTS idx_sessions_cli_session ON sessions(driver, cli_session_id);

-- Tasks (Session checklists and future cron/queue items)
CREATE TABLE IF NOT EXISTS tasks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT REFERENCES sessions(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending', 'in_progress', 'done', 'completed', 'failed', 'cancelled')),
    priority TEXT NOT NULL DEFAULT 'normal' CHECK(priority IN ('low', 'normal', 'high')),
    order_index INTEGER NOT NULL DEFAULT 0,
    source TEXT NOT NULL DEFAULT 'agent' CHECK(source IN ('agent', 'user', 'cron', 'queue')),
    scheduled_at DATETIME,
    started_at DATETIME,
    completed_at DATETIME,
    created_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_session_order ON tasks(session_id, order_index);
CREATE INDEX IF NOT EXISTS idx_tasks_status_scheduled ON tasks(status, scheduled_at);

-- Providers (Permissions, default models, and CLI paths)
CREATE TABLE IF NOT EXISTS providers (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    is_enabled INTEGER NOT NULL DEFAULT 1,
    preferred_model TEXT,
    binary_path TEXT,
    permission_granted_at DATETIME,
    updated_at DATETIME NOT NULL
);

-- User Preferences (Wallpapers, themes, window modes)
CREATE TABLE IF NOT EXISTS user_preferences (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at DATETIME NOT NULL
);

-- Projects
CREATE TABLE IF NOT EXISTS projects (
    path TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    is_git INTEGER NOT NULL DEFAULT 0,
    last_opened_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_projects_last_opened ON projects(last_opened_at DESC);
`,
	},
	{
		version: 2,
		name:    "activity_daily",
		sql: `
CREATE TABLE IF NOT EXISTS activity_daily (
    day TEXT NOT NULL,
    project TEXT NOT NULL DEFAULT '',
    driver TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT '',
    messages INTEGER NOT NULL DEFAULT 0,
    sessions INTEGER NOT NULL DEFAULT 0,
    tool_calls INTEGER NOT NULL DEFAULT 0,
    input_tokens INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (day, project, driver, model)
);

CREATE INDEX IF NOT EXISTS idx_activity_daily_day ON activity_daily(day);
`,
	},
	{
		version: 3,
		name:    "activity_agents_and_working",
		sql: `
ALTER TABLE activity_daily ADD COLUMN agents INTEGER NOT NULL DEFAULT 0;
ALTER TABLE activity_daily ADD COLUMN working_ms INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		version: 4,
		name:    "presence_profile_bounded",
		sql: `
-- Bounded O(1) presence profile: at most 168 rows (7 weekdays x 24 hours).
-- Strictly opt-in, 100% local, numeric EMA signals only (< 20 KB forever).
CREATE TABLE IF NOT EXISTS presence_profile (
    weekday               INTEGER NOT NULL CHECK(weekday BETWEEN 0 AND 6),
    hour                  INTEGER NOT NULL CHECK(hour BETWEEN 0 AND 23),
    samples               INTEGER NOT NULL DEFAULT 0,
    pc_online_ema         REAL    NOT NULL DEFAULT 0,
    user_active_ema       REAL    NOT NULL DEFAULT 0,
    interactive_agent_ema REAL    NOT NULL DEFAULT 0,
    bot_agent_ema         REAL    NOT NULL DEFAULT 0,
    updated_at            DATETIME NOT NULL,
    PRIMARY KEY (weekday, hour)
);
`,
	},
	{
		version: 5,
		name:    "orchestrator_bots",
		sql: `
CREATE TABLE IF NOT EXISTS bots (
    id                    TEXT PRIMARY KEY,
    name                  TEXT NOT NULL,
    description           TEXT NOT NULL DEFAULT '',
    icon                  TEXT NOT NULL DEFAULT 'bot',
    system_prompt         TEXT NOT NULL DEFAULT '',
    kind                  TEXT NOT NULL DEFAULT 'general' CHECK(kind IN ('repo', 'workspace', 'general')),
    cwd                   TEXT NOT NULL DEFAULT '',
    driver                TEXT NOT NULL DEFAULT 'antigravity',
    account               TEXT NOT NULL DEFAULT '',
    model                 TEXT NOT NULL DEFAULT '',
    fallback_driver       TEXT NOT NULL DEFAULT '',
    fallback_model        TEXT NOT NULL DEFAULT '',
    mcp_servers_json      TEXT NOT NULL DEFAULT '[]',
    approval_mode         TEXT NOT NULL DEFAULT 'review' CHECK(approval_mode IN ('review', 'auto')),
    schedule_policy_json  TEXT NOT NULL DEFAULT '{}',
    max_turns_per_run     INTEGER NOT NULL DEFAULT 25,
    max_runs_per_hour     INTEGER NOT NULL DEFAULT 6,
    max_consecutive_fails INTEGER NOT NULL DEFAULT 3,
    consecutive_fails     INTEGER NOT NULL DEFAULT 0,
    enabled               INTEGER NOT NULL DEFAULT 1,
    created_at            DATETIME NOT NULL,
    updated_at            DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS bot_triggers (
    id              TEXT PRIMARY KEY,
    bot_id          TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK(kind IN ('cron', 'interval', 'on_boot', 'quota_reset', 'falacy_board', 'shell_check', 'file_watch', 'smart_idle')),
    label           TEXT NOT NULL DEFAULT '',
    config_json     TEXT NOT NULL DEFAULT '{}',
    last_state_hash TEXT NOT NULL DEFAULT '',
    last_checked_at DATETIME,
    next_run_at     DATETIME,
    enabled         INTEGER NOT NULL DEFAULT 1,
    created_at      DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_bot_triggers_bot ON bot_triggers(bot_id);

CREATE TABLE IF NOT EXISTS bot_runs (
    id              TEXT PRIMARY KEY,
    bot_id          TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    origin          TEXT NOT NULL DEFAULT 'person' CHECK(origin IN ('person', 'schedule', 'trigger', 'quota_reset', 'agent_mcp', 'smart_idle')),
    status          TEXT NOT NULL DEFAULT 'queued' CHECK(status IN ('queued', 'waiting_window', 'waiting_quota', 'running', 'needs_input', 'completed', 'failed', 'cancelled')),
    outcome         TEXT NOT NULL DEFAULT '',
    thread_id       TEXT NOT NULL DEFAULT '',
    worktree_path   TEXT NOT NULL DEFAULT '',
    branch_name     TEXT NOT NULL DEFAULT '',
    resume_at       DATETIME,
    prompt_snapshot TEXT NOT NULL DEFAULT '',
    summary         TEXT NOT NULL DEFAULT '',
    needs_input_msg TEXT NOT NULL DEFAULT '',
    artifacts_json  TEXT NOT NULL DEFAULT '[]',
    turn_count      INTEGER NOT NULL DEFAULT 0,
    tokens_used     INTEGER NOT NULL DEFAULT 0,
    error_text      TEXT NOT NULL DEFAULT '',
    created_at      DATETIME NOT NULL,
    started_at      DATETIME,
    finished_at     DATETIME
);

CREATE INDEX IF NOT EXISTS idx_bot_runs_bot_created ON bot_runs(bot_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_bot_runs_status ON bot_runs(status);

CREATE TABLE IF NOT EXISTS bot_memory (
    bot_id     TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    value_json TEXT NOT NULL DEFAULT '{}',
    updated_at DATETIME NOT NULL,
    PRIMARY KEY (bot_id, key)
);

CREATE TABLE IF NOT EXISTS quota_resume_queue (
    id          TEXT PRIMARY KEY,
    target_kind TEXT NOT NULL CHECK(target_kind IN ('bot_run', 'interactive_thread')),
    target_id   TEXT NOT NULL,
    driver      TEXT NOT NULL,
    account     TEXT NOT NULL DEFAULT '',
    resume_at   DATETIME NOT NULL,
    prompt      TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'waiting' CHECK(status IN ('waiting', 'resumed', 'cancelled', 'failed')),
    created_at  DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_quota_resume_waiting ON quota_resume_queue(status, resume_at);
`,
	},
	{
		version: 6,
		name:    "orchestrator_bots_continuity",
		sql: `
ALTER TABLE bots ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE bots ADD COLUMN session_driver TEXT NOT NULL DEFAULT '';
`,
	},
	{
		version: 7,
		name:    "orchestrator_bots_flagship",
		sql: `
ALTER TABLE bots ADD COLUMN allow_browser INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bots ADD COLUMN allowed_secrets_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE bots ADD COLUMN session_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bots ADD COLUMN compaction_threshold INTEGER NOT NULL DEFAULT 120000;
ALTER TABLE bots ADD COLUMN compaction_summary TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS bot_rooms (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    member_bot_ids_json TEXT NOT NULL DEFAULT '[]',
    created_at          DATETIME NOT NULL,
    updated_at          DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS bot_room_messages (
    id          TEXT PRIMARY KEY,
    room_id     TEXT NOT NULL REFERENCES bot_rooms(id) ON DELETE CASCADE,
    sender_kind TEXT NOT NULL CHECK(sender_kind IN ('person', 'bot', 'system')),
    sender_id   TEXT NOT NULL DEFAULT '',
    sender_name TEXT NOT NULL DEFAULT '',
    text        TEXT NOT NULL DEFAULT '',
    run_id      TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_bot_room_messages_room ON bot_room_messages(room_id, created_at ASC);
`,
	},
	{
		version: 8,
		name:    "orchestrator_bots_mates_upgrade",
		sql: `
ALTER TABLE bots ADD COLUMN control_without_asking INTEGER NOT NULL DEFAULT 1;
ALTER TABLE bots ADD COLUMN max_parallel_tasks INTEGER NOT NULL DEFAULT 4;
ALTER TABLE bots ADD COLUMN scope_paths_json TEXT NOT NULL DEFAULT '[]';

ALTER TABLE bot_runs ADD COLUMN parent_run_id TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN human_rooted INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bot_runs ADD COLUMN task_title TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN mode TEXT NOT NULL DEFAULT 'direct';

CREATE INDEX IF NOT EXISTS idx_bot_runs_parent ON bot_runs(parent_run_id);

CREATE TABLE IF NOT EXISTS bot_approval_rules (
    bot_id     TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL DEFAULT 'command' CHECK(kind IN ('command')),
    command    TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (bot_id, kind, command)
);

CREATE TABLE IF NOT EXISTS bot_delegations (
    id             TEXT PRIMARY KEY,
    parent_run_id  TEXT NOT NULL DEFAULT '',
    from_bot_id    TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    to_bot_id      TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    child_run_id   TEXT NOT NULL DEFAULT '',
    brief          TEXT NOT NULL DEFAULT '',
    depth          INTEGER NOT NULL DEFAULT 1,
    chain_json     TEXT NOT NULL DEFAULT '[]',
    human_rooted   INTEGER NOT NULL DEFAULT 0,
    state          TEXT NOT NULL DEFAULT 'sent',
    result_summary TEXT NOT NULL DEFAULT '',
    created_at     DATETIME NOT NULL,
    settled_at     DATETIME
);

CREATE INDEX IF NOT EXISTS idx_bot_delegations_from ON bot_delegations(from_bot_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_bot_delegations_to ON bot_delegations(to_bot_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_bot_delegations_parent ON bot_delegations(parent_run_id);
`,
	},
	{
		version: 9,
		name:    "bot_runs_session_resume",
		sql: `
ALTER TABLE bot_runs ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN session_driver TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN session_account TEXT NOT NULL DEFAULT '';
`,
	},
	{
		version: 10,
		name:    "bots_fallback_and_room_runs",
		sql: `
ALTER TABLE bots ADD COLUMN fallback_account TEXT NOT NULL DEFAULT '';
ALTER TABLE bots ADD COLUMN fallback_instructions TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN room_id TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN used_fallback INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_bot_runs_room ON bot_runs(room_id, created_at DESC);
`,
	},
	{
		version: 11,
		name:    "bots_max_runs_per_day",
		sql: `
ALTER TABLE bots ADD COLUMN max_runs_per_day INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		version: 12,
		name:    "bots_subagent_routing_and_files",
		sql: `
ALTER TABLE bots ADD COLUMN subagent_driver TEXT NOT NULL DEFAULT '';
ALTER TABLE bots ADD COLUMN subagent_model TEXT NOT NULL DEFAULT '';
ALTER TABLE bots ADD COLUMN subagent_accounts_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE bot_runs ADD COLUMN files_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE bot_room_messages ADD COLUMN files_json TEXT NOT NULL DEFAULT '[]';
`,
	},
	{
		version: 13,
		name:    "bot_delegations_typed_error",
		sql: `
ALTER TABLE bot_delegations ADD COLUMN error_json TEXT NOT NULL DEFAULT '';
`,
	},
	{
		version: 14,
		name:    "bots_v2_dusk_parity",
		sql: `
ALTER TABLE bots ADD COLUMN role TEXT NOT NULL DEFAULT '';
ALTER TABLE bots ADD COLUMN talking_style TEXT NOT NULL DEFAULT 'warm';
ALTER TABLE bots ADD COLUMN executor_model TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_rooms ADD COLUMN responder_mode TEXT NOT NULL DEFAULT 'auto';
ALTER TABLE bot_rooms ADD COLUMN lead_bot_id TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_rooms ADD COLUMN instructions TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN input_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bot_runs ADD COLUMN output_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bot_runs ADD COLUMN cache_read_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bot_runs ADD COLUMN context_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bot_runs ADD COLUMN model_used TEXT NOT NULL DEFAULT '';
`,
	},
	{
		version: 15,
		name:    "custom_wallpapers",
		sql: `
CREATE TABLE IF NOT EXISTS custom_wallpapers (
    id          TEXT PRIMARY KEY,
    label       TEXT NOT NULL,
    mime_type   TEXT NOT NULL,
    data        BLOB NOT NULL,
    created_at  DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_custom_wallpapers_created ON custom_wallpapers(created_at ASC);
`,
	},
}

func (d *DB) migrate(ctx context.Context) error {
	_, err := d.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	for _, m := range migrations {
		var exists int
		row := d.db.QueryRowContext(ctx, "SELECT COUNT(1) FROM schema_migrations WHERE version = ?", m.version)
		if err := row.Scan(&exists); err != nil {
			return fmt.Errorf("failed to check migration version %d: %w", m.version, err)
		}
		if exists > 0 {
			continue
		}

		tx, err := d.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("failed to begin transaction for migration %d: %w", m.version, err)
		}

		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed executing migration %d (%s): %w", m.version, m.name, err)
		}

		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version, name) VALUES (?, ?)", m.version, m.name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed recording migration %d: %w", m.version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit migration %d: %w", m.version, err)
		}
	}

	return nil
}
