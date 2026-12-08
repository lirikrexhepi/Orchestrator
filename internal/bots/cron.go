package bots

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronExpr represents a standard 5-field cron schedule: minute hour day-of-month month day-of-week.
type CronExpr struct {
	minute [60]bool
	hour   [24]bool
	dom    [32]bool // 1..31
	month  [13]bool // 1..12
	dow    [7]bool  // 0=Sun..6=Sat
	domAny bool
	dowAny bool
}

// ParseCron parses a 5-field cron expression or macro (@hourly, @daily, @weekly, @weekdays).
func ParseCron(raw string) (*CronExpr, error) {
	expr := strings.TrimSpace(raw)
	switch strings.ToLower(expr) {
	case "@hourly":
		expr = "0 * * * *"
	case "@daily", "@midnight":
		expr = "0 0 * * *"
	case "@weekly":
		expr = "0 0 * * 0"
	case "@weekdays":
		expr = "0 8 * * 1-5"
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields (min hour dom month dow), got %q", raw)
	}
	c := &CronExpr{
		domAny: fields[2] == "*",
		dowAny: fields[4] == "*",
	}
	if err := parseCronField(fields[0], 0, 59, c.minute[:]); err != nil {
		return nil, fmt.Errorf("cron minute: %w", err)
	}
	if err := parseCronField(fields[1], 0, 23, c.hour[:]); err != nil {
		return nil, fmt.Errorf("cron hour: %w", err)
	}
	if err := parseCronField(fields[2], 1, 31, c.dom[:]); err != nil {
		return nil, fmt.Errorf("cron day-of-month: %w", err)
	}
	if err := parseCronField(fields[3], 1, 12, c.month[:]); err != nil {
		return nil, fmt.Errorf("cron month: %w", err)
	}
	// Accept 7 as Sunday alias in day-of-week.
	var dowTmp [8]bool
	if err := parseCronField(fields[4], 0, 7, dowTmp[:]); err != nil {
		return nil, fmt.Errorf("cron day-of-week: %w", err)
	}
	for i := 0; i < 7; i++ {
		c.dow[i] = dowTmp[i]
	}
	if dowTmp[7] {
		c.dow[0] = true
	}
	return c, nil
}

func parseCronField(field string, minVal, maxVal int, target []bool) error {
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("empty token")
		}
		step := 1
		if base, stepStr, hasStep := strings.Cut(part, "/"); hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return fmt.Errorf("invalid step %q", stepStr)
			}
			step = n
			part = base
		}

		var start, end int
		switch {
		case part == "*":
			start, end = minVal, maxVal
		case strings.Contains(part, "-"):
			a, b, _ := strings.Cut(part, "-")
			s, err1 := strconv.Atoi(a)
			e, err2 := strconv.Atoi(b)
			if err1 != nil || err2 != nil || s < minVal || e > maxVal || s > e {
				return fmt.Errorf("invalid range %q", part)
			}
			start, end = s, e
		default:
			v, err := strconv.Atoi(part)
			if err != nil || v < minVal || v > maxVal {
				return fmt.Errorf("invalid value %q", part)
			}
			start, end = v, v
		}

		for v := start; v <= end; v += step {
			target[v] = true
		}
	}
	return nil
}

// Matches reports whether t (truncated to minute precision) matches the cron expression.
func (c *CronExpr) Matches(t time.Time) bool {
	if !c.minute[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}
	domMatch := c.dom[t.Day()]
	dowMatch := c.dow[int(t.Weekday())]
	if !c.domAny && !c.dowAny {
		return domMatch || dowMatch
	}
	return domMatch && dowMatch
}

// NextAfter returns the earliest minute strictly after from that matches c (up to 1 year ahead).
func (c *CronExpr) NextAfter(from time.Time) (time.Time, bool) {
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.Add(366 * 24 * time.Hour)
	for !t.After(limit) {
		if !c.month[int(t.Month())] {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		domMatch := c.dom[t.Day()]
		dowMatch := c.dow[int(t.Weekday())]
		dayOK := (domMatch && dowMatch) || (!c.domAny && !c.dowAny && (domMatch || dowMatch))
		if !dayOK {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !c.hour[t.Hour()] {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if c.minute[t.Minute()] {
			return t, true
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, false
}
