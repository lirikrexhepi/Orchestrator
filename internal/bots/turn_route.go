package bots

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"composer/internal/domain"
)

const fastTurnMaxChars = 280
const fastTurnMaxLines = 4

var fastTurnPathRe = regexp.MustCompile(`(?i)(?:[a-z]:\\|/Users/|\./|~/)|\.(?:go|ts|tsx|py|json)(?:\b|$)`)

var fastTurnActionRe = regexp.MustCompile(`(?i)\b(?:fix|implement|refactor|edit|update|change|write|build|test|debug|deploy|release|commit|push|merge|revert|install|uninstall|create|delete|remove|search|lookup|browse|open|run|exec|execute|audit|review|check|inspect|analyze|migrate|generate|spawn|scrape|compress|script)\b`)

// ShouldUseFastTurn reports whether a turn can safely use a lightweight, fast
// model tier instead of the bot's primary model.
func ShouldUseFastTurn(prompt string, hasFiles bool, isBusy bool) bool {
	if isBusy {
		return true
	}
	if hasFiles {
		return false
	}
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return false
	}
	if utf8.RuneCountInString(trimmed) > fastTurnMaxChars {
		return false
	}
	if strings.Count(trimmed, "\n")+1 > fastTurnMaxLines {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "```") || strings.Contains(lower, "http://") || strings.Contains(lower, "https://") {
		return false
	}
	if fastTurnPathRe.MatchString(trimmed) {
		return false
	}
	if fastTurnActionRe.MatchString(trimmed) {
		return false
	}
	return true
}

var fastModelPreferences = map[string][]string{
	"antigravity": {"gemini-helium", "gemini-4-hydrogen", "gemini-4-neon"},
	"claude":      {"claude-haiku-5-5", "claude-haiku-4-5", "claude-sonnet-5-6", "claude-sonnet-5-5"},
	"codex":       {"gpt-6-luna", "gpt-5.6-luna", "gpt-5.5"},
}

// PickCheapestFastModel picks the cheapest fast model offered in available for
// the given driver, never returning an unoffered model ID when available is
// non-empty.
func PickCheapestFastModel(driver string, available []domain.Model, fallbackModel string) (model string, opts domain.ModelOptions) {
	d := strings.ToLower(strings.TrimSpace(driver))

	if d == "opencode" {
		if fallbackModel != "" {
			return fallbackModel, nil
		}
		return "", nil
	}

	if len(available) == 0 {
		switch d {
		case "antigravity":
			return "gemini-helium", domain.ModelOptions{domain.OptionEffort: "low"}
		case "claude":
			return "claude-haiku-5-5", domain.ModelOptions{domain.OptionEffort: "low"}
		default:
			return fallbackModel, nil
		}
	}

	byID := make(map[string]domain.Model, len(available))
	for _, m := range available {
		byID[strings.ToLower(m.ID)] = m
	}

	if prefs, ok := fastModelPreferences[d]; ok {
		for _, cand := range prefs {
			if m, found := byID[strings.ToLower(cand)]; found {
				return m.ID, lowEffortOptions(m)
			}
		}
	}

	if fallbackModel != "" {
		if m, found := byID[strings.ToLower(fallbackModel)]; found {
			return m.ID, lowEffortOptions(m)
		}
	}
	return "", nil
}

func lowEffortOptions(m domain.Model) domain.ModelOptions {
	for _, opt := range m.Options {
		if opt.ID != domain.OptionEffort {
			continue
		}
		if len(opt.Choices) == 0 {
			return domain.ModelOptions{domain.OptionEffort: "low"}
		}
		for _, ch := range opt.Choices {
			if strings.EqualFold(ch.ID, "low") {
				return domain.ModelOptions{domain.OptionEffort: ch.ID}
			}
		}
		return nil
	}
	return nil
}
