package bots

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"composer/internal/domain"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// MigrateLegacyTurnCaps clears the old 25-30 turn cap default on existing bots so
// real coding runs aren't killed mid-task; Sentinel still catches infinite loops.
func (s *Store) MigrateLegacyTurnCaps(ctx context.Context) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET max_turns_per_run = 0 WHERE max_turns_per_run > 0 AND max_turns_per_run <= 30`)
	return err
}

func (s *Store) SaveBot(ctx context.Context, bot Bot) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if bot.MCPServers == nil {
		bot.MCPServers = []string{}
	}
	if bot.AllowedSecrets == nil {
		bot.AllowedSecrets = []string{}
	}
	if bot.ScopePaths == nil {
		bot.ScopePaths = []string{}
	}
	if bot.SubagentAccounts == nil {
		bot.SubagentAccounts = []string{}
	}
	if bot.MaxParallelTasks <= 0 {
		bot.MaxParallelTasks = DefaultMaxParallelTasks
	}
	mcpJSON, _ := json.Marshal(bot.MCPServers)
	secretsJSON, _ := json.Marshal(bot.AllowedSecrets)
	scopePathsJSON, _ := json.Marshal(bot.ScopePaths)
	subagentAccountsJSON, _ := json.Marshal(bot.SubagentAccounts)
	schedJSON, _ := json.Marshal(bot.Schedule)
	enabledInt := 0
	if bot.Enabled {
		enabledInt = 1
	}
	allowBrowserInt := 0
	if bot.AllowBrowser {
		allowBrowserInt = 1
	}
	controlNoAskInt := 0
	if bot.ControlWithoutAsking {
		controlNoAskInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bots (
			id, name, role, description, icon, talking_style, system_prompt, kind, cwd,
			driver, account, model, executor_model, fallback_driver, fallback_account, fallback_model, fallback_instructions,
			subagent_driver, subagent_model, subagent_accounts_json,
			session_id, session_driver, session_tokens, compaction_threshold, compaction_summary,
			allow_browser, allowed_secrets_json,
			mcp_servers_json, approval_mode, control_without_asking, max_parallel_tasks, scope_paths_json,
			schedule_policy_json,
			max_turns_per_run, max_runs_per_hour, max_runs_per_day, max_consecutive_fails,
			consecutive_fails, enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			role = excluded.role,
			description = excluded.description,
			icon = excluded.icon,
			talking_style = excluded.talking_style,
			system_prompt = excluded.system_prompt,
			kind = excluded.kind,
			cwd = excluded.cwd,
			driver = excluded.driver,
			account = excluded.account,
			model = excluded.model,
			executor_model = excluded.executor_model,
			fallback_driver = excluded.fallback_driver,
			fallback_account = excluded.fallback_account,
			fallback_model = excluded.fallback_model,
			fallback_instructions = excluded.fallback_instructions,
			subagent_driver = excluded.subagent_driver,
			subagent_model = excluded.subagent_model,
			subagent_accounts_json = excluded.subagent_accounts_json,
			session_id = excluded.session_id,
			session_driver = excluded.session_driver,
			session_tokens = excluded.session_tokens,
			compaction_threshold = excluded.compaction_threshold,
			compaction_summary = excluded.compaction_summary,
			allow_browser = excluded.allow_browser,
			allowed_secrets_json = excluded.allowed_secrets_json,
			mcp_servers_json = excluded.mcp_servers_json,
			approval_mode = excluded.approval_mode,
			control_without_asking = excluded.control_without_asking,
			max_parallel_tasks = excluded.max_parallel_tasks,
			scope_paths_json = excluded.scope_paths_json,
			schedule_policy_json = excluded.schedule_policy_json,
			max_turns_per_run = excluded.max_turns_per_run,
			max_runs_per_hour = excluded.max_runs_per_hour,
			max_runs_per_day = excluded.max_runs_per_day,
			max_consecutive_fails = excluded.max_consecutive_fails,
			consecutive_fails = excluded.consecutive_fails,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`,
		bot.ID, bot.Name, bot.Role, bot.Description, bot.Icon, bot.TalkingStyle, bot.SystemPrompt, string(bot.Kind), bot.Cwd,
		bot.Driver, bot.Account, bot.Model, bot.ExecutorModel, bot.FallbackDriver, bot.FallbackAccount, bot.FallbackModel, bot.FallbackInstructions,
		bot.SubagentDriver, bot.SubagentModel, string(subagentAccountsJSON),
		bot.SessionID, bot.SessionDriver, bot.SessionTokens, bot.CompactionThreshold, bot.CompactionSummary,
		allowBrowserInt, string(secretsJSON),
		string(mcpJSON), string(bot.ApprovalMode), controlNoAskInt, ClampMaxParallelTasks(bot.MaxParallelTasks), string(scopePathsJSON),
		string(schedJSON),
		bot.MaxTurnsPerRun, bot.MaxRunsPerHour, bot.MaxRunsPerDay, bot.MaxConsecutiveFails,
		bot.ConsecutiveFails, enabledInt, bot.CreatedAt.UTC(), bot.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) GetBot(ctx context.Context, id string) (Bot, bool, error) {
	if s == nil || s.db == nil {
		return Bot{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, role, description, icon, talking_style, system_prompt, kind, cwd,
		       driver, account, model, executor_model, fallback_driver, fallback_account, fallback_model, fallback_instructions,
		       subagent_driver, subagent_model, subagent_accounts_json,
		       session_id, session_driver, session_tokens, compaction_threshold, compaction_summary,
		       allow_browser, allowed_secrets_json,
		       mcp_servers_json, approval_mode, control_without_asking, max_parallel_tasks, scope_paths_json,
		       schedule_policy_json,
		       max_turns_per_run, max_runs_per_hour, max_runs_per_day, max_consecutive_fails,
		       consecutive_fails, enabled, created_at, updated_at
		FROM bots WHERE id = ?`, id)
	bot, err := scanBot(row)
	if err == sql.ErrNoRows {
		return Bot{}, false, nil
	}
	if err != nil {
		return Bot{}, false, err
	}
	if rules, rErr := s.ListApprovalRules(ctx, bot.ID); rErr == nil {
		bot.ApprovalRules = rules
	}
	return bot, true, nil
}

func (s *Store) ListBots(ctx context.Context) ([]Bot, error) {
	if s == nil || s.db == nil {
		return []Bot{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, role, description, icon, talking_style, system_prompt, kind, cwd,
		       driver, account, model, executor_model, fallback_driver, fallback_account, fallback_model, fallback_instructions,
		       subagent_driver, subagent_model, subagent_accounts_json,
		       session_id, session_driver, session_tokens, compaction_threshold, compaction_summary,
		       allow_browser, allowed_secrets_json,
		       mcp_servers_json, approval_mode, control_without_asking, max_parallel_tasks, scope_paths_json,
		       schedule_policy_json,
		       max_turns_per_run, max_runs_per_hour, max_runs_per_day, max_consecutive_fails,
		       consecutive_fails, enabled, created_at, updated_at
		FROM bots ORDER BY created_at ASC`)
	if err != nil {
		return []Bot{}, err
	}
	defer rows.Close()
	out := make([]Bot, 0)
	for rows.Next() {
		b, err := scanBot(rows)
		if err != nil {
			return []Bot{}, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return []Bot{}, err
	}
	for i := range out {
		if rules, rErr := s.ListApprovalRules(ctx, out[i].ID); rErr == nil {
			out[i].ApprovalRules = rules
		}
	}
	return out, nil
}

func (s *Store) UpdateBotSession(ctx context.Context, botID, sessionID, driver string, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET session_id = ?, session_driver = ?, updated_at = ? WHERE id = ?`,
		sessionID, driver, now.UTC(), botID)
	return err
}

func (s *Store) UpdateBotSessionState(ctx context.Context, botID, sessionID, driver string, sessionTokens int64, compactionSummary string, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE bots
		SET session_id = ?, session_driver = ?, session_tokens = ?, compaction_summary = ?, updated_at = ?
		WHERE id = ?`,
		sessionID, driver, sessionTokens, compactionSummary, now.UTC(), botID)
	return err
}

// --- Multi-Bot Rooms ---

func (s *Store) SaveRoom(ctx context.Context, room BotRoom) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if room.MemberBotIDs == nil {
		room.MemberBotIDs = []string{}
	}
	if room.ResponderMode == "" {
		room.ResponderMode = "auto"
	}
	membersJSON, _ := json.Marshal(room.MemberBotIDs)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_rooms (id, name, description, member_bot_ids_json, responder_mode, lead_bot_id, instructions, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			member_bot_ids_json = excluded.member_bot_ids_json,
			responder_mode = excluded.responder_mode,
			lead_bot_id = excluded.lead_bot_id,
			instructions = excluded.instructions,
			updated_at = excluded.updated_at`,
		room.ID, room.Name, room.Description, string(membersJSON), room.ResponderMode, room.LeadBotID, room.Instructions, room.CreatedAt.UTC(), room.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) GetRoom(ctx context.Context, id string) (BotRoom, bool, error) {
	if s == nil || s.db == nil {
		return BotRoom{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, member_bot_ids_json, responder_mode, lead_bot_id, instructions, created_at, updated_at
		FROM bot_rooms WHERE id = ?`, id)
	var r BotRoom
	var membersJSON string
	if err := row.Scan(&r.ID, &r.Name, &r.Description, &membersJSON, &r.ResponderMode, &r.LeadBotID, &r.Instructions, &r.CreatedAt, &r.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return BotRoom{}, false, nil
		}
		return BotRoom{}, false, err
	}
	if r.ResponderMode == "" {
		r.ResponderMode = "auto"
	}
	r.MemberBotIDs = make([]string, 0)
	_ = json.Unmarshal([]byte(membersJSON), &r.MemberBotIDs)
	if r.MemberBotIDs == nil {
		r.MemberBotIDs = make([]string, 0)
	}
	return r, true, nil
}

func (s *Store) ListRooms(ctx context.Context) ([]BotRoom, error) {
	if s == nil || s.db == nil {
		return []BotRoom{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, member_bot_ids_json, responder_mode, lead_bot_id, instructions, created_at, updated_at
		FROM bot_rooms ORDER BY updated_at DESC`)
	if err != nil {
		return []BotRoom{}, err
	}
	defer rows.Close()
	out := make([]BotRoom, 0)
	for rows.Next() {
		var r BotRoom
		var membersJSON string
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &membersJSON, &r.ResponderMode, &r.LeadBotID, &r.Instructions, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return []BotRoom{}, err
		}
		if r.ResponderMode == "" {
			r.ResponderMode = "auto"
		}
		r.MemberBotIDs = make([]string, 0)
		_ = json.Unmarshal([]byte(membersJSON), &r.MemberBotIDs)
		if r.MemberBotIDs == nil {
			r.MemberBotIDs = make([]string, 0)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteRoom(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM bot_rooms WHERE id = ?`, id)
	return err
}

func (s *Store) AppendRoomMessage(ctx context.Context, msg BotRoomMessage) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if msg.Files == nil {
		msg.Files = []BotFileRef{}
	}
	filesJSON, _ := json.Marshal(msg.Files)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_room_messages (id, room_id, sender_kind, sender_id, sender_name, text, files_json, run_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		msg.ID, msg.RoomID, msg.SenderKind, msg.SenderID, msg.SenderName, msg.Text, string(filesJSON), msg.RunID, msg.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListRoomMessages(ctx context.Context, roomID string, limit int) ([]BotRoomMessage, error) {
	if s == nil || s.db == nil {
		return []BotRoomMessage{}, nil
	}
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, room_id, sender_kind, sender_id, sender_name, text, files_json, run_id, created_at
		FROM (
			SELECT rowid AS _rid, id, room_id, sender_kind, sender_id, sender_name, text, files_json, run_id, created_at
			FROM bot_room_messages WHERE room_id = ? ORDER BY created_at DESC, rowid DESC LIMIT ?
		) ORDER BY created_at ASC, _rid ASC`, roomID, limit)
	if err != nil {
		return []BotRoomMessage{}, err
	}
	defer rows.Close()
	out := make([]BotRoomMessage, 0)
	for rows.Next() {
		var m BotRoomMessage
		var filesJSON string
		if err := rows.Scan(&m.ID, &m.RoomID, &m.SenderKind, &m.SenderID, &m.SenderName, &m.Text, &filesJSON, &m.RunID, &m.CreatedAt); err != nil {
			return []BotRoomMessage{}, err
		}
		if filesJSON != "" && filesJSON != "[]" {
			_ = json.Unmarshal([]byte(filesJSON), &m.Files)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBot(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM bots WHERE id = ?`, id)
	return err
}

func (s *Store) SaveRun(ctx context.Context, run BotRun) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if run.Artifacts == nil {
		run.Artifacts = []string{}
	}
	if run.Files == nil {
		run.Files = []BotFileRef{}
	}
	if run.Mode == "" {
		run.Mode = ModeDirect
	}
	humanRootedInt := 0
	if run.HumanRooted {
		humanRootedInt = 1
	}
	usedFallbackInt := 0
	if run.UsedFallback {
		usedFallbackInt = 1
	}
	artJSON, _ := json.Marshal(run.Artifacts)
	filesJSON, _ := json.Marshal(run.Files)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_runs (
			id, bot_id, room_id, parent_run_id, mode, task_title, human_rooted, used_fallback,
			origin, status, outcome, thread_id, worktree_path, branch_name,
			session_id, session_driver, session_account,
			resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json, files_json,
			turn_count, tokens_used, input_tokens, output_tokens, cache_read_tokens, context_tokens, model_used,
			error_text, created_at, started_at, finished_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status = excluded.status,
			outcome = excluded.outcome,
			used_fallback = excluded.used_fallback,
			thread_id = excluded.thread_id,
			worktree_path = excluded.worktree_path,
			branch_name = excluded.branch_name,
			session_id = excluded.session_id,
			session_driver = excluded.session_driver,
			session_account = excluded.session_account,
			resume_at = excluded.resume_at,
			prompt_snapshot = excluded.prompt_snapshot,
			summary = excluded.summary,
			needs_input_msg = excluded.needs_input_msg,
			artifacts_json = excluded.artifacts_json,
			files_json = excluded.files_json,
			turn_count = excluded.turn_count,
			tokens_used = excluded.tokens_used,
			input_tokens = excluded.input_tokens,
			output_tokens = excluded.output_tokens,
			cache_read_tokens = excluded.cache_read_tokens,
			context_tokens = excluded.context_tokens,
			model_used = excluded.model_used,
			error_text = excluded.error_text,
			started_at = excluded.started_at,
			finished_at = excluded.finished_at
	`,
		run.ID, run.BotID, run.RoomID, run.ParentRunID, string(run.Mode), run.TaskTitle, humanRootedInt, usedFallbackInt,
		string(run.Origin), string(run.Status), run.Outcome,
		run.ThreadID, run.WorktreePath, run.BranchName,
		run.SessionID, run.SessionDriver, run.SessionAccount,
		nullTime(run.ResumeAt), run.PromptSnapshot, run.Summary, run.NeedsInputMsg, string(artJSON), string(filesJSON),
		run.TurnCount, run.TokensUsed, run.InputTokens, run.OutputTokens, run.CacheReadTokens, run.ContextTokens, run.ModelUsed,
		run.ErrorText, run.CreatedAt.UTC(), nullTime(run.StartedAt), nullTime(run.FinishedAt),
	)
	return err
}

const botRunSelectCols = `id, bot_id, room_id, parent_run_id, mode, task_title, human_rooted, used_fallback,
		       origin, status, outcome, thread_id, worktree_path, branch_name,
		       session_id, session_driver, session_account,
		       resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json, files_json,
		       turn_count, tokens_used, input_tokens, output_tokens, cache_read_tokens, context_tokens, model_used,
		       error_text, created_at, started_at, finished_at`

func (s *Store) GetRun(ctx context.Context, id string) (BotRun, bool, error) {
	if s == nil || s.db == nil {
		return BotRun{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE id = ?`, id)
	run, err := scanRun(row)
	if err == sql.ErrNoRows {
		return BotRun{}, false, nil
	}
	if err != nil {
		return BotRun{}, false, err
	}
	return run, true, nil
}

func (s *Store) ListRuns(ctx context.Context, botID string, limit int) ([]BotRun, error) {
	if s == nil || s.db == nil {
		return []BotRun{}, nil
	}
	if limit <= 0 {
		limit = 30
	}
	var rows *sql.Rows
	var err error
	if botID != "" {
		rows, err = s.db.QueryContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE bot_id = ? AND room_id = '' ORDER BY created_at DESC LIMIT ?`, botID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE room_id = '' ORDER BY created_at DESC LIMIT ?`, limit)
	}
	if err != nil {
		return []BotRun{}, err
	}
	defer rows.Close()
	out := make([]BotRun, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return []BotRun{}, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListRoomRuns(ctx context.Context, roomID string, limit int) ([]BotRun, error) {
	if s == nil || s.db == nil || roomID == "" {
		return []BotRun{}, nil
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE room_id = ? ORDER BY created_at DESC LIMIT ?`, roomID, limit)
	if err != nil {
		return []BotRun{}, err
	}
	defer rows.Close()
	out := make([]BotRun, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return []BotRun{}, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListChildRuns(ctx context.Context, parentRunID string) ([]BotRun, error) {
	if s == nil || s.db == nil || parentRunID == "" {
		return []BotRun{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE parent_run_id = ? ORDER BY created_at ASC`, parentRunID)
	if err != nil {
		return []BotRun{}, err
	}
	defer rows.Close()
	out := make([]BotRun, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return []BotRun{}, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// NextQueuedRun returns the oldest queued top-level run (FIFO) for a bot, if any.
func (s *Store) NextQueuedRun(ctx context.Context, botID string) (BotRun, bool, error) {
	if s == nil || s.db == nil {
		return BotRun{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE bot_id = ? AND room_id = '' AND status = 'queued' AND parent_run_id = '' AND mode != 'worker' AND mode != 'quick_reply' ORDER BY created_at ASC, rowid ASC LIMIT 1`, botID)
	run, err := scanRun(row)
	if err == sql.ErrNoRows {
		return BotRun{}, false, nil
	}
	if err != nil {
		return BotRun{}, false, err
	}
	return run, true, nil
}

// NextQueuedPersonRun returns the oldest queued person-initiated top-level run (FIFO) for a bot.
func (s *Store) NextQueuedPersonRun(ctx context.Context, botID string) (BotRun, bool, error) {
	if s == nil || s.db == nil {
		return BotRun{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `SELECT `+botRunSelectCols+` FROM bot_runs WHERE bot_id = ? AND room_id = '' AND status = 'queued' AND parent_run_id = '' AND origin = 'person' AND mode != 'worker' AND mode != 'quick_reply' ORDER BY created_at ASC, rowid ASC LIMIT 1`, botID)
	run, err := scanRun(row)
	if err == sql.ErrNoRows {
		return BotRun{}, false, nil
	}
	if err != nil {
		return BotRun{}, false, err
	}
	return run, true, nil
}

// ListQueuedBotIDs returns distinct bot IDs that currently have FIFO queued runs waiting.
func (s *Store) ListQueuedBotIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.db == nil {
		return []string{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT bot_id FROM bot_runs WHERE status = 'queued' AND room_id = '' AND parent_run_id = '' AND mode != 'worker' AND mode != 'quick_reply'`)
	if err != nil {
		return []string{}, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return []string{}, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListQueuedPersonBotIDs returns distinct bot IDs that have queued person-initiated runs waiting.
func (s *Store) ListQueuedPersonBotIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.db == nil {
		return []string{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT bot_id FROM bot_runs WHERE status = 'queued' AND origin = 'person' AND room_id = '' AND parent_run_id = '' AND mode != 'worker' AND mode != 'quick_reply'`)
	if err != nil {
		return []string{}, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return []string{}, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CountQueuedPersonRunsForBots counts FIFO queued person-initiated runs for the given bots.
func (s *Store) CountQueuedPersonRunsForBots(ctx context.Context, botIDs []string) int {
	if s == nil || s.db == nil || len(botIDs) == 0 {
		return 0
	}
	placeholders := make([]string, len(botIDs))
	args := make([]any, len(botIDs))
	for i, id := range botIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf(
		`SELECT COUNT(*) FROM bot_runs WHERE status = 'queued' AND origin = 'person' AND room_id = '' AND parent_run_id = '' AND bot_id IN (%s)`,
		strings.Join(placeholders, ","),
	)
	var count int
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0
	}
	return count
}

func (s *Store) CountRecentRuns(ctx context.Context, botID string, since time.Time) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM bot_runs WHERE bot_id = ? AND created_at >= ?`, botID, since.UTC()).Scan(&count)
	return count, err
}

func (s *Store) CountRecentAutoRuns(ctx context.Context, botID string, since time.Time) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM bot_runs WHERE bot_id = ? AND origin != 'person' AND status != 'cancelled' AND mode != 'worker' AND mode != 'quick_reply' AND created_at >= ?`, botID, since.UTC()).Scan(&count)
	return count, err
}

// RecoverInterruptedRuns re-queues top-level runs left in "running" state from a crash/reboot
// so they rerun automatically on startup, and settles any orphaned child/room runs as interrupted.
func (s *Store) RecoverInterruptedRuns(ctx context.Context, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE bot_runs
		SET status = 'queued',
		    outcome = 'interrupted',
		    summary = 'Interrupted by app restart; queued to rerun',
		    error_text = '',
		    started_at = NULL,
		    finished_at = NULL
		WHERE status = 'running'
		  AND room_id = ''
		  AND parent_run_id = ''
		  AND mode != 'worker'`,
	); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE bot_runs
		SET status = 'failed',
		    outcome = 'interrupted',
		    error_text = 'interrupted by app restart',
		    finished_at = ?
		WHERE status = 'running'
		  AND (room_id != '' OR parent_run_id != '' OR mode = 'worker')`,
		now.UTC(),
	); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE bot_delegations
		SET state = 'failed',
		    result_summary = CASE WHEN result_summary = '' THEN 'interrupted by app restart' ELSE result_summary END,
		    settled_at = ?
		WHERE state IN ('sent', 'running', 'waiting')
		  AND child_run_id IN (SELECT id FROM bot_runs WHERE status = 'failed' AND outcome = 'interrupted')`,
		now.UTC(),
	)
	return err
}

func (s *Store) PutMemory(ctx context.Context, botID, key, valueJSON string, now time.Time) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_memory (bot_id, key, value_json, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(bot_id, key) DO UPDATE SET
			value_json = excluded.value_json,
			updated_at = excluded.updated_at`,
		botID, key, valueJSON, now.UTC(),
	)
	return err
}

func (s *Store) ListMemory(ctx context.Context, botID string) ([]BotMemoryEntry, error) {
	if s == nil || s.db == nil {
		return []BotMemoryEntry{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT bot_id, key, value_json, updated_at FROM bot_memory WHERE bot_id = ? ORDER BY updated_at DESC`, botID)
	if err != nil {
		return []BotMemoryEntry{}, err
	}
	defer rows.Close()
	out := make([]BotMemoryEntry, 0)
	for rows.Next() {
		var e BotMemoryEntry
		if err := rows.Scan(&e.BotID, &e.Key, &e.ValueJSON, &e.UpdatedAt); err != nil {
			return []BotMemoryEntry{}, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMemory(ctx context.Context, botID, key string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM bot_memory WHERE bot_id = ? AND key = ?`, botID, key)
	return err
}

func (s *Store) SaveTrigger(ctx context.Context, trig BotTrigger) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	enabled := 0
	if trig.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_triggers (id, bot_id, kind, label, config_json, last_state_hash, last_checked_at, next_run_at, enabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			kind = excluded.kind,
			label = excluded.label,
			config_json = excluded.config_json,
			last_state_hash = excluded.last_state_hash,
			last_checked_at = excluded.last_checked_at,
			next_run_at = excluded.next_run_at,
			enabled = excluded.enabled`,
		trig.ID, trig.BotID, trig.Kind, trig.Label, trig.ConfigJSON, trig.LastStateHash,
		nullTime(trig.LastCheckedAt), nullTime(trig.NextRunAt), enabled, trig.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListTriggers(ctx context.Context, botID string) ([]BotTrigger, error) {
	if s == nil || s.db == nil {
		return []BotTrigger{}, nil
	}
	var rows *sql.Rows
	var err error
	if botID != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, bot_id, kind, label, config_json, last_state_hash, last_checked_at, next_run_at, enabled, created_at
			FROM bot_triggers WHERE bot_id = ? ORDER BY created_at ASC`, botID)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, bot_id, kind, label, config_json, last_state_hash, last_checked_at, next_run_at, enabled, created_at
			FROM bot_triggers ORDER BY created_at ASC`)
	}
	if err != nil {
		return []BotTrigger{}, err
	}
	defer rows.Close()
	out := make([]BotTrigger, 0)
	for rows.Next() {
		var t BotTrigger
		var lastChecked, nextRun sql.NullTime
		var enabled int
		if err := rows.Scan(&t.ID, &t.BotID, &t.Kind, &t.Label, &t.ConfigJSON, &t.LastStateHash, &lastChecked, &nextRun, &enabled, &t.CreatedAt); err != nil {
			return nil, err
		}
		if lastChecked.Valid {
			v := lastChecked.Time
			t.LastCheckedAt = &v
		}
		if nextRun.Valid {
			v := nextRun.Time
			t.NextRunAt = &v
		}
		t.Enabled = enabled != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) DeleteTrigger(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM bot_triggers WHERE id = ?`, id)
	return err
}

func (s *Store) SaveQuotaResume(ctx context.Context, item QuotaResumeItem) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO quota_resume_queue (id, target_kind, target_id, driver, account, resume_at, prompt, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			resume_at = excluded.resume_at,
			prompt = excluded.prompt,
			status = excluded.status`,
		item.ID, item.TargetKind, item.TargetID, item.Driver, item.Account,
		item.ResumeAt.UTC(), item.Prompt, item.Status, item.CreatedAt.UTC(),
	)
	return err
}

func (s *Store) ListWaitingQuotaResumes(ctx context.Context) ([]QuotaResumeItem, error) {
	if s == nil || s.db == nil {
		return []QuotaResumeItem{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, target_kind, target_id, driver, account, resume_at, prompt, status, created_at
		FROM quota_resume_queue WHERE status = 'waiting' ORDER BY resume_at ASC`)
	if err != nil {
		return []QuotaResumeItem{}, err
	}
	defer rows.Close()
	out := make([]QuotaResumeItem, 0)
	for rows.Next() {
		var it QuotaResumeItem
		if err := rows.Scan(&it.ID, &it.TargetKind, &it.TargetID, &it.Driver, &it.Account, &it.ResumeAt, &it.Prompt, &it.Status, &it.CreatedAt); err != nil {
			return []QuotaResumeItem{}, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) UpdateQuotaResumeStatus(ctx context.Context, id, status string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE quota_resume_queue SET status = ? WHERE id = ?`, status, id)
	return err
}

// --- Per-Bot Exact-Command Approval Rules ---

func (s *Store) AddApprovalRule(ctx context.Context, rule ApprovalRule) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	kind := rule.Kind
	if kind == "" {
		kind = "command"
	}
	cmd := NormalizeRuleCommand(rule.Command)
	if cmd == "" || len(cmd) > MaxRuleCommandLength {
		return fmt.Errorf("invalid approval rule command")
	}
	created := rule.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_approval_rules (bot_id, kind, command, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(bot_id, kind, command) DO NOTHING`,
		rule.BotID, kind, cmd, created.UTC(),
	)
	return err
}

func (s *Store) RemoveApprovalRule(ctx context.Context, botID, command string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM bot_approval_rules WHERE bot_id = ? AND kind = 'command' AND command = ?`,
		botID, NormalizeRuleCommand(command),
	)
	return err
}

func (s *Store) HasApprovalRule(ctx context.Context, botID, command string) (bool, error) {
	if s == nil || s.db == nil {
		return false, nil
	}
	cmd := NormalizeRuleCommand(command)
	if cmd == "" {
		return false, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(1) FROM bot_approval_rules WHERE bot_id = ? AND kind = 'command' AND command = ?`,
		botID, cmd,
	).Scan(&count)
	return count > 0, err
}

func (s *Store) ListApprovalRules(ctx context.Context, botID string) ([]ApprovalRule, error) {
	if s == nil || s.db == nil {
		return []ApprovalRule{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT bot_id, kind, command, created_at
		FROM bot_approval_rules WHERE bot_id = ? ORDER BY created_at ASC`, botID)
	if err != nil {
		return []ApprovalRule{}, err
	}
	defer rows.Close()
	out := make([]ApprovalRule, 0)
	for rows.Next() {
		var r ApprovalRule
		if err := rows.Scan(&r.BotID, &r.Kind, &r.Command, &r.CreatedAt); err != nil {
			return []ApprovalRule{}, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Bot Delegations ---

func (s *Store) SaveDelegation(ctx context.Context, d BotDelegation) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if d.Chain == nil {
		d.Chain = []string{}
	}
	chainJSON, _ := json.Marshal(d.Chain)
	errorJSON := ""
	if d.Error != nil {
		if raw, err := json.Marshal(d.Error); err == nil {
			errorJSON = string(raw)
		}
	}
	humanInt := 0
	if d.HumanRooted {
		humanInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_delegations (
			id, parent_run_id, from_bot_id, to_bot_id, child_run_id, brief,
			depth, chain_json, human_rooted, state, result_summary, error_json, created_at, settled_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			child_run_id = excluded.child_run_id,
			state = excluded.state,
			result_summary = excluded.result_summary,
			error_json = excluded.error_json,
			settled_at = excluded.settled_at`,
		d.ID, d.ParentRunID, d.FromBotID, d.ToBotID, d.ChildRunID, d.Brief,
		d.Depth, string(chainJSON), humanInt, string(d.State), d.ResultSummary, errorJSON,
		d.CreatedAt.UTC(), nullTime(d.SettledAt),
	)
	return err
}

func (s *Store) GetDelegationByChildRun(ctx context.Context, childRunID string) (BotDelegation, bool, error) {
	if s == nil || s.db == nil || childRunID == "" {
		return BotDelegation{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, parent_run_id, from_bot_id, to_bot_id, child_run_id, brief,
		       depth, chain_json, human_rooted, state, result_summary, error_json, created_at, settled_at
		FROM bot_delegations WHERE child_run_id = ? LIMIT 1`, childRunID)
	d, err := scanDelegation(row)
	if err == sql.ErrNoRows {
		return BotDelegation{}, false, nil
	}
	if err != nil {
		return BotDelegation{}, false, err
	}
	return d, true, nil
}

func (s *Store) ListDelegationsForBot(ctx context.Context, botID string, limit int) ([]BotDelegation, error) {
	if s == nil || s.db == nil {
		return []BotDelegation{}, nil
	}
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, parent_run_id, from_bot_id, to_bot_id, child_run_id, brief,
		       depth, chain_json, human_rooted, state, result_summary, error_json, created_at, settled_at
		FROM bot_delegations
		WHERE from_bot_id = ? OR to_bot_id = ?
		ORDER BY created_at DESC LIMIT ?`, botID, botID, limit)
	if err != nil {
		return []BotDelegation{}, err
	}
	defer rows.Close()
	out := make([]BotDelegation, 0)
	for rows.Next() {
		d, err := scanDelegation(rows)
		if err != nil {
			return []BotDelegation{}, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CountDelegationsByParentRun(ctx context.Context, parentRunID string) (int, error) {
	if s == nil || s.db == nil || parentRunID == "" {
		return 0, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM bot_delegations WHERE parent_run_id = ?`, parentRunID).Scan(&count)
	return count, err
}

func scanDelegation(r rowScanner) (BotDelegation, error) {
	var d BotDelegation
	var chainJSON, errorJSON, state string
	var humanInt int
	var settledAt sql.NullTime
	if err := r.Scan(
		&d.ID, &d.ParentRunID, &d.FromBotID, &d.ToBotID, &d.ChildRunID, &d.Brief,
		&d.Depth, &chainJSON, &humanInt, &state, &d.ResultSummary, &errorJSON, &d.CreatedAt, &settledAt,
	); err != nil {
		return BotDelegation{}, err
	}
	d.HumanRooted = humanInt != 0
	d.State = DelegationState(state)
	d.Chain = make([]string, 0)
	_ = json.Unmarshal([]byte(chainJSON), &d.Chain)
	if strings.TrimSpace(errorJSON) != "" {
		var parsedErr DelegationError
		if json.Unmarshal([]byte(errorJSON), &parsedErr) == nil && parsedErr.Code != "" {
			d.Error = &parsedErr
		}
	}
	if settledAt.Valid {
		t := settledAt.Time
		d.SettledAt = &t
	}
	return d, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBot(r rowScanner) (Bot, error) {
	var b Bot
	var kind, approval, subagentAccountsJSON, secretsJSON, mcpJSON, scopePathsJSON, schedJSON string
	var enabled, allowBrowser, controlNoAsk int
	if err := r.Scan(
		&b.ID, &b.Name, &b.Role, &b.Description, &b.Icon, &b.TalkingStyle, &b.SystemPrompt, &kind, &b.Cwd,
		&b.Driver, &b.Account, &b.Model, &b.ExecutorModel, &b.FallbackDriver, &b.FallbackAccount, &b.FallbackModel, &b.FallbackInstructions,
		&b.SubagentDriver, &b.SubagentModel, &subagentAccountsJSON,
		&b.SessionID, &b.SessionDriver, &b.SessionTokens, &b.CompactionThreshold, &b.CompactionSummary,
		&allowBrowser, &secretsJSON,
		&mcpJSON, &approval, &controlNoAsk, &b.MaxParallelTasks, &scopePathsJSON,
		&schedJSON,
		&b.MaxTurnsPerRun, &b.MaxRunsPerHour, &b.MaxRunsPerDay, &b.MaxConsecutiveFails,
		&b.ConsecutiveFails, &enabled, &b.CreatedAt, &b.UpdatedAt,
	); err != nil {
		return Bot{}, err
	}
	b.Kind = BotKind(kind)
	b.ApprovalMode = ApprovalMode(approval)
	b.Enabled = enabled != 0
	b.AllowBrowser = allowBrowser != 0
	b.ControlWithoutAsking = controlNoAsk != 0
	b.MaxParallelTasks = ClampMaxParallelTasks(b.MaxParallelTasks)
	if b.CompactionThreshold <= 0 {
		b.CompactionThreshold = DefaultCompactionThreshold
	}
	if b.TalkingStyle == "" {
		b.TalkingStyle = "warm"
	}
	b.Schedule = DefaultSchedulePolicy()
	b.SubagentAccounts = make([]string, 0)
	_ = json.Unmarshal([]byte(subagentAccountsJSON), &b.SubagentAccounts)
	if b.SubagentAccounts == nil {
		b.SubagentAccounts = make([]string, 0)
	}
	b.AllowedSecrets = make([]string, 0)
	_ = json.Unmarshal([]byte(secretsJSON), &b.AllowedSecrets)
	if b.AllowedSecrets == nil {
		b.AllowedSecrets = make([]string, 0)
	}
	b.MCPServers = make([]string, 0)
	_ = json.Unmarshal([]byte(mcpJSON), &b.MCPServers)
	if b.MCPServers == nil {
		b.MCPServers = make([]string, 0)
	}
	b.ScopePaths = make([]string, 0)
	_ = json.Unmarshal([]byte(scopePathsJSON), &b.ScopePaths)
	if b.ScopePaths == nil {
		b.ScopePaths = make([]string, 0)
	}
	_ = json.Unmarshal([]byte(schedJSON), &b.Schedule)
	return b, nil
}

func scanRun(r rowScanner) (BotRun, error) {
	var run BotRun
	var mode, origin, status, artJSON, filesJSON string
	var humanInt, usedFallbackInt int
	var resumeAt, startedAt, finishedAt sql.NullTime
	if err := r.Scan(
		&run.ID, &run.BotID, &run.RoomID, &run.ParentRunID, &mode, &run.TaskTitle, &humanInt, &usedFallbackInt,
		&origin, &status, &run.Outcome,
		&run.ThreadID, &run.WorktreePath, &run.BranchName,
		&run.SessionID, &run.SessionDriver, &run.SessionAccount,
		&resumeAt, &run.PromptSnapshot, &run.Summary, &run.NeedsInputMsg, &artJSON, &filesJSON,
		&run.TurnCount, &run.TokensUsed, &run.InputTokens, &run.OutputTokens, &run.CacheReadTokens, &run.ContextTokens, &run.ModelUsed,
		&run.ErrorText, &run.CreatedAt, &startedAt, &finishedAt,
	); err != nil {
		return BotRun{}, err
	}
	run.Mode = RunMode(mode)
	if run.Mode == "" {
		run.Mode = ModeDirect
	}
	run.HumanRooted = humanInt != 0
	run.UsedFallback = usedFallbackInt != 0
	run.Origin = RunOrigin(origin)
	run.Status = RunStatus(status)
	if resumeAt.Valid {
		t := resumeAt.Time
		run.ResumeAt = &t
	}
	if startedAt.Valid {
		t := startedAt.Time
		run.StartedAt = &t
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		run.FinishedAt = &t
	}
	run.Artifacts = make([]string, 0)
	_ = json.Unmarshal([]byte(artJSON), &run.Artifacts)
	if run.Artifacts == nil {
		run.Artifacts = make([]string, 0)
	}
	if filesJSON != "" && filesJSON != "[]" {
		_ = json.Unmarshal([]byte(filesJSON), &run.Files)
	}
	return run, nil
}

// ComputeUsageStats aggregates token and run usage across all bots and accounts.
func (s *Store) ComputeUsageStats(ctx context.Context, now time.Time) (BotUsageSummary, error) {
	summary := BotUsageSummary{
		Bots:     []BotUsageEntry{},
		Accounts: []AccountUsageEntry{},
	}
	if s == nil || s.db == nil {
		return summary, nil
	}
	botsList, err := s.ListBots(ctx)
	if err != nil {
		return summary, err
	}
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UTC()
	sevenDaysAgo := now.Add(-7 * 24 * time.Hour).UTC()

	botIdx := make(map[string]int, len(botsList))
	for _, b := range botsList {
		botIdx[b.ID] = len(summary.Bots)
		summary.Bots = append(summary.Bots, BotUsageEntry{
			BotID:   b.ID,
			BotName: b.Name,
			BotIcon: b.Icon,
		})
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT bot_id, session_driver, session_account, tokens_used, input_tokens, cache_read_tokens, created_at
		FROM bot_runs
		WHERE status != 'cancelled'
		ORDER BY created_at DESC`,
	)
	if err != nil {
		return summary, err
	}
	defer rows.Close()

	accMap := make(map[string]*AccountUsageEntry)
	for rows.Next() {
		var botID, drv, acc string
		var tokens, inTokens, cacheRead int64
		var createdAt time.Time
		if err := rows.Scan(&botID, &drv, &acc, &tokens, &inTokens, &cacheRead, &createdAt); err != nil {
			return summary, err
		}
		summary.TotalRunsAll++
		summary.TotalTokensAll += tokens
		summary.TotalInputTokensAll += inTokens
		summary.TotalCacheReadAll += cacheRead
		is7d := !createdAt.UTC().Before(sevenDaysAgo)
		isToday := !createdAt.UTC().Before(startOfToday)
		if is7d {
			summary.TotalRuns7d++
			summary.TotalTokens7d += tokens
			summary.TotalInputTokens7d += inTokens
			summary.TotalCacheRead7d += cacheRead
		}
		if isToday {
			summary.TotalRunsToday++
			summary.TotalTokensToday += tokens
		}
		if idx, ok := botIdx[botID]; ok {
			entry := &summary.Bots[idx]
			entry.RunsTotal++
			entry.TokensTotal += tokens
			entry.InputTokensAll += inTokens
			entry.CacheReadTotal += cacheRead
			if is7d {
				entry.Runs7d++
				entry.Tokens7d += tokens
				entry.InputTokens7d += inTokens
				entry.CacheRead7d += cacheRead
			}
			if isToday {
				entry.RunsToday++
				entry.TokensToday += tokens
			}
			if entry.LastRunAt == nil || createdAt.After(*entry.LastRunAt) {
				t := createdAt
				entry.LastRunAt = &t
			}
		}
		if drv != "" || acc != "" {
			key := drv + "\x00" + acc
			ae, ok := accMap[key]
			if !ok {
				ae = &AccountUsageEntry{Driver: drv, Account: acc}
				accMap[key] = ae
			}
			ae.TokensTotal += tokens
			if is7d {
				ae.Runs7d++
				ae.Tokens7d += tokens
			}
		}
	}
	if err := rows.Err(); err != nil {
		return summary, err
	}
	for _, ae := range accMap {
		summary.Accounts = append(summary.Accounts, *ae)
	}
	return summary, nil
}

// ComputeWindowBotUsage aggregates per-bot run and token usage for one driver/account
// within the rolling/active window starting at since.
func (s *Store) ComputeWindowBotUsage(ctx context.Context, driver, account string, since time.Time) ([]BotWindowUsage, error) {
	if s == nil || s.db == nil {
		return []BotWindowUsage{}, nil
	}
	normDriver := strings.ToLower(strings.TrimSpace(driver))
	if normDriver == "" {
		return []BotWindowUsage{}, nil
	}
	normAccount := strings.ToLower(domain.NormalizeAccount(account))

	botsList, err := s.ListBots(ctx)
	if err != nil {
		return []BotWindowUsage{}, err
	}
	botByID := make(map[string]Bot, len(botsList))
	for _, b := range botsList {
		botByID[b.ID] = b
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, bot_id, session_driver, session_account, status, tokens_used, input_tokens, output_tokens, cache_read_tokens, created_at, finished_at
		FROM bot_runs
		WHERE status != 'cancelled'
		ORDER BY created_at DESC`,
	)
	if err != nil {
		return []BotWindowUsage{}, err
	}
	defer rows.Close()

	sinceUTC := since.UTC()
	cutoffUTC := sinceUTC.Add(-24 * time.Hour)
	byBot := make(map[string]*BotWindowUsage)

	for rows.Next() {
		var runID, botID, sessionDriver, sessionAccount, status string
		var tokens, inTokens, outTokens, cacheRead int64
		var createdAt time.Time
		var finishedAt sql.NullTime
		if err := rows.Scan(&runID, &botID, &sessionDriver, &sessionAccount, &status, &tokens, &inTokens, &outTokens, &cacheRead, &createdAt, &finishedAt); err != nil {
			return []BotWindowUsage{}, err
		}
		_ = runID
		if status != string(StatusRunning) && createdAt.UTC().Before(cutoffUTC) {
			break
		}
		refTime := createdAt.UTC()
		if finishedAt.Valid && finishedAt.Time.UTC().After(refTime) {
			refTime = finishedAt.Time.UTC()
		}
		if status != string(StatusRunning) && refTime.Before(sinceUTC) {
			continue
		}
		bot, ok := botByID[botID]
		if !ok {
			continue
		}
		runDriver := strings.TrimSpace(sessionDriver)
		runAccount := strings.TrimSpace(sessionAccount)
		if runDriver == "" && status == string(StatusRunning) {
			runDriver = strings.TrimSpace(bot.Driver)
			runAccount = ResolveSingleAccount(bot.Account)
		}
		if !strings.EqualFold(runDriver, normDriver) {
			continue
		}
		if !strings.EqualFold(domain.NormalizeAccount(runAccount), normAccount) {
			continue
		}
		entry := byBot[botID]
		if entry == nil {
			entry = &BotWindowUsage{
				BotID:   bot.ID,
				BotName: bot.Name,
				BotIcon: bot.Icon,
			}
			byBot[botID] = entry
		}
		entry.Runs++
		if status == string(StatusRunning) {
			entry.ActiveRuns++
		}
		entry.Tokens += tokens
		entry.InputTokens += inTokens
		entry.OutputTokens += outTokens
		entry.CacheReadTokens += cacheRead
	}
	if err := rows.Err(); err != nil {
		return []BotWindowUsage{}, err
	}

	out := make([]BotWindowUsage, 0, len(byBot))
	for _, entry := range byBot {
		out = append(out, *entry)
	}
	sortBotWindowUsage(out)
	return out, nil
}

func sortBotWindowUsage(items []BotWindowUsage) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Tokens != items[j].Tokens {
			return items[i].Tokens > items[j].Tokens
		}
		if items[i].ActiveRuns != items[j].ActiveRuns {
			return items[i].ActiveRuns > items[j].ActiveRuns
		}
		if items[i].Runs != items[j].Runs {
			return items[i].Runs > items[j].Runs
		}
		return strings.ToLower(items[i].BotName) < strings.ToLower(items[j].BotName)
	})
}

func nullTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC()
}
