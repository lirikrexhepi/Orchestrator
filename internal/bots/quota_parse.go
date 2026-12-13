package bots

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reRelativeDuration = regexp.MustCompile(`(?i)(?:resets?\s+in|try\s+again\s+in|available\s+in|wait)\s+((?:\d+\s*d(?:ays?)?\s*)?(?:\d+\s*h(?:ours?|rs?)?\s*)?(?:\d+\s*m(?:in(?:ute)?s?)?\s*)?(?:\d+\s*s(?:ec(?:ond)?s?)?)?)`)
	reClock12          = regexp.MustCompile(`(?i)resets?\s+(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)`)
	reClock24               = regexp.MustCompile(`(?i)resets?\s+(?:at\s+)?(\d{1,2}):(\d{2})(?:\s|$|\.)`)
	reRFC3339               = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`)
	reDurPart               = regexp.MustCompile(`(?i)(\d+)\s*(d|h|m|s)`)
	reStandaloneQuotaBanner = regexp.MustCompile(`(?i)^(?:⚠\x{fe0f}?\s*)?(?:individual quota reached|usage limit reached|you['’]?ve hit your (?:usage )?limit|quota exceeded|rate limit exceeded)\b`)
)

// IsQuotaError reports whether an error string represents a provider rate/usage/quota limit.
func IsQuotaError(errText string) bool {
	low := strings.ToLower(strings.TrimSpace(errText))
	if low == "" {
		return false
	}
	markers := []string{
		"quota reached",
		"quota exceeded",
		"individual quota",
		"usage limit",
		"rate limit",
		"rate_limit",
		"too many requests",
		"resource_exhausted",
		"resource exhausted",
		"limit reached",
		"hit your limit",
		"resets in ",
		"429",
	}
	for _, m := range markers {
		if strings.Contains(low, m) {
			return true
		}
	}
	return false
}

// IsStandaloneQuotaBanner reports whether text ends with a genuine standalone
// provider quota/rate-limit banner in its trailing non-empty line (e.g. Antigravity
// ACP emitting "⚠ Individual quota reached. ... Resets in 46m47s." as assistant text).
// It rejects quoted, backticked, bulleted, fenced, or long prose references.
func IsStandaloneQuotaBanner(text string) (string, bool) {
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	trimmed := strings.TrimSpace(normalized)
	if trimmed == "" {
		return "", false
	}
	lines := strings.Split(trimmed, "\n")
	lastIdx := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			lastIdx = i
			break
		}
	}
	if lastIdx < 0 {
		return "", false
	}

	inFence := false
	fencePrefix := ""
	for i := 0; i < lastIdx; i++ {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, "```") {
			if !inFence {
				inFence = true
				fencePrefix = "```"
			} else if fencePrefix == "```" {
				inFence = false
				fencePrefix = ""
			}
		} else if strings.HasPrefix(t, "~~~") {
			if !inFence {
				inFence = true
				fencePrefix = "~~~"
			} else if fencePrefix == "~~~" {
				inFence = false
				fencePrefix = ""
			}
		}
	}
	if inFence {
		return "", false
	}

	line := strings.TrimSpace(lines[lastIdx])
	if len([]rune(line)) > 220 {
		return "", false
	}
	if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
		return "", false
	}
	if strings.ContainsRune(line, '`') || strings.ContainsAny(line, "\"“”") {
		return "", false
	}
	if strings.HasPrefix(line, "'") || strings.HasSuffix(line, "'") ||
		strings.HasPrefix(line, "‘") || strings.HasSuffix(line, "’") {
		return "", false
	}
	if strings.Contains(line, "**") || strings.Contains(line, "__") || strings.Contains(line, "](") {
		return "", false
	}
	if !reStandaloneQuotaBanner.MatchString(line) {
		return "", false
	}
	return line, true
}

// ParseQuotaResetTime extracts the exact reset timestamp from provider error messages or
// live QuotaSnapshot fallback. Returns (resetsAt, isQuotaErr).
func ParseQuotaResetTime(now time.Time, errText string, liveResetsAt time.Time) (time.Time, bool) {
	if !IsQuotaError(errText) && liveResetsAt.IsZero() {
		return time.Time{}, false
	}
	isQuota := IsQuotaError(errText)

	// 1. Explicit ISO-8601 / RFC3339 timestamp inside the error string.
	if m := reRFC3339.FindString(errText); m != "" {
		if parsed, err := time.Parse(time.RFC3339, m); err == nil && parsed.After(now) {
			return parsed.Add(15 * time.Second), true
		}
	}

	// 2. Relative duration: e.g. "Resets in 4h18m1s", "Try again in 45 minutes".
	if m := reRelativeDuration.FindStringSubmatch(errText); len(m) > 1 {
		if d := parseDurationParts(m[1]); d > 0 {
			return now.Add(d).Add(15 * time.Second), true
		}
	}

	// 3. 12-hour clock time: e.g. "Resets 4:50 AM", "resets at 11 PM".
	if m := reClock12.FindStringSubmatch(errText); len(m) == 4 {
		hr, _ := strconv.Atoi(m[1])
		min := 0
		if m[2] != "" {
			min, _ = strconv.Atoi(m[2])
		}
		ampm := strings.ToLower(m[3])
		if hr >= 1 && hr <= 12 && min >= 0 && min <= 59 {
			if ampm == "pm" && hr != 12 {
				hr += 12
			} else if ampm == "am" && hr == 12 {
				hr = 0
			}
			cand := time.Date(now.Year(), now.Month(), now.Day(), hr, min, 15, 0, now.Location())
			if !cand.After(now) {
				cand = cand.AddDate(0, 0, 1)
			}
			return cand, true
		}
	}

	// 4. 24-hour clock time: e.g. "Resets at 16:30".
	if m := reClock24.FindStringSubmatch(errText); len(m) == 3 {
		hr, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		if hr >= 0 && hr <= 23 && min >= 0 && min <= 59 {
			cand := time.Date(now.Year(), now.Month(), now.Day(), hr, min, 15, 0, now.Location())
			if !cand.After(now) {
				cand = cand.AddDate(0, 0, 1)
			}
			return cand, true
		}
	}

	// 5. Fallback to live provider QuotaSnapshot reset time if known and in the future.
	if !liveResetsAt.IsZero() && liveResetsAt.After(now) {
		return liveResetsAt.Add(15 * time.Second), isQuota
	}

	// 6. Last resort for confirmed quota error without explicit time: retry in 30m.
	if isQuota {
		return now.Add(30 * time.Minute), true
	}
	return time.Time{}, false
}

func parseDurationParts(raw string) time.Duration {
	matches := reDurPart.FindAllStringSubmatch(raw, -1)
	var total time.Duration
	for _, m := range matches {
		if len(m) != 3 {
			continue
		}
		val, err := strconv.Atoi(m[1])
		if err != nil || val <= 0 {
			continue
		}
		switch strings.ToLower(m[2]) {
		case "d":
			total += time.Duration(val) * 24 * time.Hour
		case "h":
			total += time.Duration(val) * time.Hour
		case "m":
			total += time.Duration(val) * time.Minute
		case "s":
			total += time.Duration(val) * time.Second
		}
	}
	return total
}
