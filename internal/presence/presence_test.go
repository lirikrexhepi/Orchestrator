package presence

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"composer/internal/storage/sqlite"
)

func TestTracker_OptInAndBoundedRows(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	interactive := false
	tracker := NewTracker(db.Raw(), Probe{
		InteractiveActive: func() bool { return interactive },
		BotActive:         func() bool { return false },
		IdleDuration:      func() (time.Duration, bool) { return time.Minute, true },
		Now:               func() time.Time { return now },
	})

	ctx := context.Background()
	// Disabled by default -> zero writes.
	if err := tracker.RecordSample(ctx); err != nil {
		t.Fatalf("record while disabled: %v", err)
	}
	slots, err := tracker.Slots(ctx)
	if err != nil {
		t.Fatalf("slots: %v", err)
	}
	if len(slots) != 0 {
		t.Fatalf("expected 0 slots while disabled, got %d", len(slots))
	}

	// Opt in and record samples across 200 hours (more than 168) -> must cap at 168 rows.
	tracker.SetEnabled(true)
	for i := 0; i < 200; i++ {
		now = now.Add(time.Hour)
		interactive = (i % 4 == 0)
		if err := tracker.RecordSample(ctx); err != nil {
			t.Fatalf("record sample %d: %v", i, err)
		}
	}
	slots, err = tracker.Slots(ctx)
	if err != nil {
		t.Fatalf("slots after 200h: %v", err)
	}
	if len(slots) != 168 {
		t.Fatalf("expected bounded 168 slots, got %d", len(slots))
	}

	// Wipe must clear all rows cleanly.
	if err := tracker.Wipe(ctx); err != nil {
		t.Fatalf("wipe: %v", err)
	}
	slots, err = tracker.Slots(ctx)
	if err != nil {
		t.Fatalf("slots after wipe: %v", err)
	}
	if len(slots) != 0 {
		t.Fatalf("expected 0 slots after wipe, got %d", len(slots))
	}
}
