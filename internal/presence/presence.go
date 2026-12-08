package presence

import (
	"context"
	"database/sql"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// ActiveThreshold defines how recently OS input must have occurred to count the user as active.
const ActiveThreshold = 5 * time.Minute

// emaAlpha gives ~4 weeks of smooth adaptation while staying O(1) in storage (max 168 rows forever).
const emaAlpha = 0.08

// Slot is one (weekday, hour) bucket in the bounded 168-row local presence profile.
type Slot struct {
	Weekday             int       `json:"weekday"` // 0 = Sunday .. 6 = Saturday
	Hour                int       `json:"hour"`    // 0..23
	Samples             int64     `json:"samples"`
	PCOnlineEMA         float64   `json:"pcOnlineEma"`
	UserActiveEMA       float64   `json:"userActiveEma"`
	InteractiveAgentEMA float64   `json:"interactiveAgentEma"`
	BotAgentEMA         float64   `json:"botAgentEma"`
	IdleOpportunity     float64   `json:"idleOpportunity"` // 0..1: PC online, low interactive agent usage
	UpdatedAt           time.Time `json:"updatedAt"`
}

// Status summarizes the opt-in presence tracker state for the UI.
type Status struct {
	Enabled         bool   `json:"enabled"`
	TotalSamples    int64  `json:"totalSamples"`
	PopulatedSlots  int    `json:"populatedSlots"`
	CurrentScore    float64 `json:"currentScore"`
	BestWindows     []Slot `json:"bestWindows"`
}

// Probe supplies live boolean activity signals to the sampler without coupling to session internals.
type Probe struct {
	InteractiveActive func() bool
	BotActive         func() bool
	IdleDuration      func() (time.Duration, bool)
	Now               func() time.Time
}

// Tracker maintains an opt-in, 100% local, bounded 168-row SQLite presence profile.
// When disabled (the default), zero samples are collected and zero rows are written.
type Tracker struct {
	db      *sql.DB
	probe   Probe
	enabled atomic.Bool

	mu     sync.Mutex
	cancel context.CancelFunc
}

func NewTracker(db *sql.DB, probe Probe) *Tracker {
	if probe.IdleDuration == nil {
		probe.IdleDuration = userIdleDuration
	}
	if probe.Now == nil {
		probe.Now = time.Now
	}
	return &Tracker{
		db:    db,
		probe: probe,
	}
}

func (t *Tracker) Enabled() bool {
	return t != nil && t.enabled.Load()
}

func (t *Tracker) SetEnabled(enabled bool) {
	if t == nil {
		return
	}
	t.enabled.Store(enabled)
}

// Start runs the 60-second local sampler in the background until Stop is called.
// Sampling is a no-op while Enabled() is false.
func (t *Tracker) Start(interval time.Duration) {
	if t == nil || t.db == nil {
		return
	}
	if interval <= 0 {
		interval = time.Minute
	}
	t.mu.Lock()
	if t.cancel != nil {
		t.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.mu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !t.enabled.Load() {
					continue
				}
				_ = t.RecordSample(ctx)
			}
		}
	}()
}

func (t *Tracker) Stop() {
	if t == nil {
		return
	}
	t.mu.Lock()
	cancel := t.cancel
	t.cancel = nil
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// RecordSample writes one numeric EMA update into the current (weekday, hour) slot.
func (t *Tracker) RecordSample(ctx context.Context) error {
	if t == nil || t.db == nil || !t.enabled.Load() {
		return nil
	}
	now := t.probe.Now()
	weekday := int(now.Weekday())
	hour := now.Hour()

	userActive := 0.0
	if idle, ok := t.probe.IdleDuration(); ok && idle < ActiveThreshold {
		userActive = 1.0
	}
	interactive := 0.0
	if t.probe.InteractiveActive != nil && t.probe.InteractiveActive() {
		interactive = 1.0
	}
	bot := 0.0
	if t.probe.BotActive != nil && t.probe.BotActive() {
		bot = 1.0
	}

	return t.upsertSlot(ctx, weekday, hour, 1.0, userActive, interactive, bot, now)
}

func (t *Tracker) upsertSlot(ctx context.Context, weekday, hour int, pcOnline, userActive, interactive, bot float64, now time.Time) error {
	var samples int64
	var prevPC, prevUser, prevInteractive, prevBot float64
	err := t.db.QueryRowContext(
		ctx,
		`SELECT samples, pc_online_ema, user_active_ema, interactive_agent_ema, bot_agent_ema
		 FROM presence_profile WHERE weekday = ? AND hour = ?`,
		weekday, hour,
	).Scan(&samples, &prevPC, &prevUser, &prevInteractive, &prevBot)

	if err == sql.ErrNoRows {
		_, err = t.db.ExecContext(
			ctx,
			`INSERT INTO presence_profile
			 (weekday, hour, samples, pc_online_ema, user_active_ema, interactive_agent_ema, bot_agent_ema, updated_at)
			 VALUES (?, ?, 1, ?, ?, ?, ?, ?)`,
			weekday, hour, pcOnline, userActive, interactive, bot, now.UTC(),
		)
		return err
	}
	if err != nil {
		return err
	}

	nextPC := blend(prevPC, pcOnline, samples)
	nextUser := blend(prevUser, userActive, samples)
	nextInteractive := blend(prevInteractive, interactive, samples)
	nextBot := blend(prevBot, bot, samples)

	_, err = t.db.ExecContext(
		ctx,
		`UPDATE presence_profile
		 SET samples = samples + 1,
		     pc_online_ema = ?,
		     user_active_ema = ?,
		     interactive_agent_ema = ?,
		     bot_agent_ema = ?,
		     updated_at = ?
		 WHERE weekday = ? AND hour = ?`,
		nextPC, nextUser, nextInteractive, nextBot, now.UTC(), weekday, hour,
	)
	return err
}

func blend(prev, sample float64, samples int64) float64 {
	alpha := emaAlpha
	if samples < 12 {
		alpha = 1.0 / float64(samples+1)
	}
	return prev*(1.0-alpha) + sample*alpha
}

func idleOpportunity(s Slot) float64 {
	// High when PC is usually online during this hour and interactive agents are rarely active.
	score := s.PCOnlineEMA * (1.0 - s.InteractiveAgentEMA)
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

// Slots returns all populated presence slots (at most 168).
func (t *Tracker) Slots(ctx context.Context) ([]Slot, error) {
	if t == nil || t.db == nil {
		return nil, nil
	}
	rows, err := t.db.QueryContext(
		ctx,
		`SELECT weekday, hour, samples, pc_online_ema, user_active_ema, interactive_agent_ema, bot_agent_ema, updated_at
		 FROM presence_profile ORDER BY weekday, hour`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Slot
	for rows.Next() {
		var s Slot
		if err := rows.Scan(
			&s.Weekday, &s.Hour, &s.Samples,
			&s.PCOnlineEMA, &s.UserActiveEMA, &s.InteractiveAgentEMA, &s.BotAgentEMA,
			&s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		s.IdleOpportunity = idleOpportunity(s)
		out = append(out, s)
	}
	return out, rows.Err()
}

// CurrentIdleScore returns the learned idle opportunity score (0..1) for the current weekday & hour.
// If presence tracking is disabled or no data exists yet for this hour, returns 0.5 (neutral).
func (t *Tracker) CurrentIdleScore(ctx context.Context) float64 {
	if t == nil || t.db == nil || !t.enabled.Load() {
		return 0.5
	}
	now := t.probe.Now()
	var s Slot
	err := t.db.QueryRowContext(
		ctx,
		`SELECT weekday, hour, samples, pc_online_ema, user_active_ema, interactive_agent_ema, bot_agent_ema, updated_at
		 FROM presence_profile WHERE weekday = ? AND hour = ?`,
		int(now.Weekday()), now.Hour(),
	).Scan(
		&s.Weekday, &s.Hour, &s.Samples,
		&s.PCOnlineEMA, &s.UserActiveEMA, &s.InteractiveAgentEMA, &s.BotAgentEMA,
		&s.UpdatedAt,
	)
	if err != nil {
		return 0.5
	}
	return idleOpportunity(s)
}

// Status returns a compact summary including the top idle windows for UI display.
func (t *Tracker) Status(ctx context.Context) (Status, error) {
	st := Status{
		Enabled:      t.Enabled(),
		CurrentScore: t.CurrentIdleScore(ctx),
	}
	slots, err := t.Slots(ctx)
	if err != nil {
		return st, err
	}
	st.PopulatedSlots = len(slots)
	for _, s := range slots {
		st.TotalSamples += s.Samples
	}
	ranked := make([]Slot, len(slots))
	copy(ranked, slots)
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].IdleOpportunity == ranked[j].IdleOpportunity {
			return ranked[i].Samples > ranked[j].Samples
		}
		return ranked[i].IdleOpportunity > ranked[j].IdleOpportunity
	})
	if len(ranked) > 6 {
		ranked = ranked[:6]
	}
	st.BestWindows = ranked
	return st, nil
}

// Wipe deletes all learned presence rows from SQLite.
func (t *Tracker) Wipe(ctx context.Context) error {
	if t == nil || t.db == nil {
		return nil
	}
	_, err := t.db.ExecContext(ctx, `DELETE FROM presence_profile`)
	return err
}
