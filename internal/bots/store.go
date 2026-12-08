package bots

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) SaveBot(ctx context.Context, bot Bot) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("bot store unavailable")
	}
	if bot.MCPServers == nil {
		bot.MCPServers = []string{}
	}
	mcpJSON, _ := json.Marshal(bot.MCPServers)
	schedJSON, _ := json.Marshal(bot.Schedule)
	enabledInt := 0
	if bot.Enabled {
		enabledInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bots (
			id, name, description, icon, system_prompt, kind, cwd,
			driver, account, model, fallback_driver, fallback_model,
			session_id, session_driver,
			mcp_servers_json, approval_mode, schedule_policy_json,
			max_turns_per_run, max_runs_per_hour, max_consecutive_fails,
			consecutive_fails, enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			icon = excluded.icon,
			system_prompt = excluded.system_prompt,
			kind = excluded.kind,
			cwd = excluded.cwd,
			driver = excluded.driver,
			account = excluded.account,
			model = excluded.model,
			fallback_driver = excluded.fallback_driver,
			fallback_model = excluded.fallback_model,
			session_id = excluded.session_id,
			session_driver = excluded.session_driver,
			mcp_servers_json = excluded.mcp_servers_json,
			approval_mode = excluded.approval_mode,
			schedule_policy_json = excluded.schedule_policy_json,
			max_turns_per_run = excluded.max_turns_per_run,
			max_runs_per_hour = excluded.max_runs_per_hour,
			max_consecutive_fails = excluded.max_consecutive_fails,
			consecutive_fails = excluded.consecutive_fails,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`,
		bot.ID, bot.Name, bot.Description, bot.Icon, bot.SystemPrompt, string(bot.Kind), bot.Cwd,
		bot.Driver, bot.Account, bot.Model, bot.FallbackDriver, bot.FallbackModel,
		bot.SessionID, bot.SessionDriver,
		string(mcpJSON), string(bot.ApprovalMode), string(schedJSON),
		bot.MaxTurnsPerRun, bot.MaxRunsPerHour, bot.MaxConsecutiveFails,
		bot.ConsecutiveFails, enabledInt, bot.CreatedAt.UTC(), bot.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) GetBot(ctx context.Context, id string) (Bot, bool, error) {
	if s == nil || s.db == nil {
		return Bot{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, icon, system_prompt, kind, cwd,
		       driver, account, model, fallback_driver, fallback_model,
		       session_id, session_driver,
		       mcp_servers_json, approval_mode, schedule_policy_json,
		       max_turns_per_run, max_runs_per_hour, max_consecutive_fails,
		       consecutive_fails, enabled, created_at, updated_at
		FROM bots WHERE id = ?`, id)
	bot, err := scanBot(row)
	if err == sql.ErrNoRows {
		return Bot{}, false, nil
	}
	if err != nil {
		return Bot{}, false, err
	}
	return bot, true, nil
}

func (s *Store) ListBots(ctx context.Context) ([]Bot, error) {
	if s == nil || s.db == nil {
		return []Bot{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, icon, system_prompt, kind, cwd,
		       driver, account, model, fallback_driver, fallback_model,
		       session_id, session_driver,
		       mcp_servers_json, approval_mode, schedule_policy_json,
		       max_turns_per_run, max_runs_per_hour, max_consecutive_fails,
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
	return out, rows.Err()
}

func (s *Store) UpdateBotSession(ctx context.Context, botID, sessionID, driver string, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET session_id = ?, session_driver = ?, updated_at = ? WHERE id = ?`,
		sessionID, driver, now.UTC(), botID)
	return err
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
	artJSON, _ := json.Marshal(run.Artifacts)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO bot_runs (
			id, bot_id, origin, status, outcome, thread_id, worktree_path, branch_name,
			resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json,
			turn_count, tokens_used, error_text, created_at, started_at, finished_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status = excluded.status,
			outcome = excluded.outcome,
			thread_id = excluded.thread_id,
			worktree_path = excluded.worktree_path,
			branch_name = excluded.branch_name,
			resume_at = excluded.resume_at,
			summary = excluded.summary,
			needs_input_msg = excluded.needs_input_msg,
			artifacts_json = excluded.artifacts_json,
			turn_count = excluded.turn_count,
			tokens_used = excluded.tokens_used,
			error_text = excluded.error_text,
			started_at = excluded.started_at,
			finished_at = excluded.finished_at
	`,
		run.ID, run.BotID, string(run.Origin), string(run.Status), run.Outcome,
		run.ThreadID, run.WorktreePath, run.BranchName,
		nullTime(run.ResumeAt), run.PromptSnapshot, run.Summary, run.NeedsInputMsg, string(artJSON),
		run.TurnCount, run.TokensUsed, run.ErrorText, run.CreatedAt.UTC(), nullTime(run.StartedAt), nullTime(run.FinishedAt),
	)
	return err
}

func (s *Store) GetRun(ctx context.Context, id string) (BotRun, bool, error) {
	if s == nil || s.db == nil {
		return BotRun{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, bot_id, origin, status, outcome, thread_id, worktree_path, branch_name,
		       resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json,
		       turn_count, tokens_used, error_text, created_at, started_at, finished_at
		FROM bot_runs WHERE id = ?`, id)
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
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, bot_id, origin, status, outcome, thread_id, worktree_path, branch_name,
			       resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json,
			       turn_count, tokens_used, error_text, created_at, started_at, finished_at
			FROM bot_runs WHERE bot_id = ? ORDER BY created_at DESC LIMIT ?`, botID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, bot_id, origin, status, outcome, thread_id, worktree_path, branch_name,
			       resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json,
			       turn_count, tokens_used, error_text, created_at, started_at, finished_at
			FROM bot_runs ORDER BY created_at DESC LIMIT ?`, limit)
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

// NextQueuedRun returns the oldest queued run (FIFO) for a bot, if any.
func (s *Store) NextQueuedRun(ctx context.Context, botID string) (BotRun, bool, error) {
	if s == nil || s.db == nil {
		return BotRun{}, false, nil
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, bot_id, origin, status, outcome, thread_id, worktree_path, branch_name,
		       resume_at, prompt_snapshot, summary, needs_input_msg, artifacts_json,
		       turn_count, tokens_used, error_text, created_at, started_at, finished_at
		FROM bot_runs WHERE bot_id = ? AND status = 'queued' ORDER BY created_at ASC LIMIT 1`, botID)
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
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT bot_id FROM bot_runs WHERE status = 'queued'`)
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

func (s *Store) CountRecentRuns(ctx context.Context, botID string, since time.Time) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM bot_runs WHERE bot_id = ? AND created_at >= ?`, botID, since.UTC()).Scan(&count)
	return count, err
}

// RecoverInterruptedRuns marks any runs left in "running" state from a crash/reboot as queued
// or interrupted so they are never stranded forever.
func (s *Store) RecoverInterruptedRuns(ctx context.Context, now time.Time) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE bot_runs
		SET status = 'failed', outcome = 'interrupted', error_text = 'interrupted by app restart', finished_at = ?
		WHERE status = 'running'`, now.UTC())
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBot(r rowScanner) (Bot, error) {
	var b Bot
	var kind, approval, mcpJSON, schedJSON string
	var enabled int
	if err := r.Scan(
		&b.ID, &b.Name, &b.Description, &b.Icon, &b.SystemPrompt, &kind, &b.Cwd,
		&b.Driver, &b.Account, &b.Model, &b.FallbackDriver, &b.FallbackModel,
		&b.SessionID, &b.SessionDriver,
		&mcpJSON, &approval, &schedJSON,
		&b.MaxTurnsPerRun, &b.MaxRunsPerHour, &b.MaxConsecutiveFails,
		&b.ConsecutiveFails, &enabled, &b.CreatedAt, &b.UpdatedAt,
	); err != nil {
		return Bot{}, err
	}
	b.Kind = BotKind(kind)
	b.ApprovalMode = ApprovalMode(approval)
	b.Enabled = enabled != 0
	b.Schedule = DefaultSchedulePolicy()
	b.MCPServers = make([]string, 0)
	_ = json.Unmarshal([]byte(mcpJSON), &b.MCPServers)
	if b.MCPServers == nil {
		b.MCPServers = make([]string, 0)
	}
	_ = json.Unmarshal([]byte(schedJSON), &b.Schedule)
	return b, nil
}

func scanRun(r rowScanner) (BotRun, error) {
	var run BotRun
	var origin, status, artJSON string
	var resumeAt, startedAt, finishedAt sql.NullTime
	if err := r.Scan(
		&run.ID, &run.BotID, &origin, &status, &run.Outcome,
		&run.ThreadID, &run.WorktreePath, &run.BranchName,
		&resumeAt, &run.PromptSnapshot, &run.Summary, &run.NeedsInputMsg, &artJSON,
		&run.TurnCount, &run.TokensUsed, &run.ErrorText, &run.CreatedAt, &startedAt, &finishedAt,
	); err != nil {
		return BotRun{}, err
	}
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
	return run, nil
}

func nullTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC()
}
