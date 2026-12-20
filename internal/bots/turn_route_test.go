package bots_test

import (
	"strings"
	"testing"

	"composer/internal/bots"
	"composer/internal/domain"
)

func TestShouldUseFastTurn(t *testing.T) {
	tests := []struct {
		name     string
		prompt   string
		hasFiles bool
		isBusy   bool
		want     bool
	}{
		{"busy always fast", "Refactor the entire engine\nline2\nline3\nline4\nline5", true, true, true},
		{"casual greeting", "hey!", false, false, true},
		{"yes/no reply", "yes, sounds good", false, false, true},
		{"short status question", "what are you working on?", false, false, true},
		{"short opinion question", "which name sounds cleaner, Atlas or Nova?", false, false, true},
		{"empty prompt", "   ", false, false, false},
		{"has files", "hey", true, false, false},
		{"over 280 chars", strings.Repeat("a", 281), false, false, false},
		{"exactly 280 chars", strings.Repeat("a", 280), false, false, true},
		{"over 4 lines", "1\n2\n3\n4\n5", false, false, false},
		{"4 lines ok", "1\n2\n3\n4", false, false, true},
		{"code fence", "look:\n```go\nx := 1\n```", false, false, false},
		{"http url", "what is http://example.com", false, false, false},
		{"https url", "see https://example.com", false, false, false},
		{"windows path", `look at C:\src\app`, false, false, false},
		{"posix users path", "look at /Users/alice/notes", false, false, false},
		{"relative path", "look at ./Makefile", false, false, false},
		{"home path", "look at ~/notes.md", false, false, false},
		{"go file", "main.go?", false, false, false},
		{"ts file", "index.ts", false, false, false},
		{"tsx file", "App.tsx", false, false, false},
		{"py file", "util.py", false, false, false},
		{"json file", "package.json", false, false, false},
		{"action verb fix", "fix the typo", false, false, false},
		{"action verb implement", "implement dark mode", false, false, false},
		{"action verb run", "run the suite", false, false, false},
		{"action verb search", "search for docs", false, false, false},
		{"action verb deploy", "deploy now", false, false, false},
		{"word containing verb substring", "that sounds goodly", false, false, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := bots.ShouldUseFastTurn(tc.prompt, tc.hasFiles, tc.isBusy)
			if got != tc.want {
				t.Fatalf("ShouldUseFastTurn(%q, hasFiles=%v, isBusy=%v) = %v, want %v",
					tc.prompt, tc.hasFiles, tc.isBusy, got, tc.want)
			}
		})
	}
}

func TestPickCheapestFastModel(t *testing.T) {
	effortOpt := func(ids ...string) []domain.OptionDescriptor {
		choices := make([]domain.OptionChoice, 0, len(ids))
		for _, id := range ids {
			choices = append(choices, domain.OptionChoice{ID: id, Label: id})
		}
		return []domain.OptionDescriptor{{
			ID:      domain.OptionEffort,
			Label:   "Effort",
			Type:    domain.OptionSelect,
			Choices: choices,
		}}
	}

	t.Run("antigravity prefers gemini-helium", func(t *testing.T) {
		avail := []domain.Model{
			{ID: "gemini-4-neon", Options: effortOpt("low", "high")},
			{ID: "gemini-helium", Options: effortOpt("low", "medium", "high")},
		}
		m, opts := bots.PickCheapestFastModel("antigravity", avail, "gemini-4-neon")
		if m != "gemini-helium" || opts.String(domain.OptionEffort) != "low" {
			t.Fatalf("got (%q, %v), want (gemini-helium, effort=low)", m, opts)
		}
	})

	t.Run("antigravity falls back to gemini-4-hydrogen when helium absent", func(t *testing.T) {
		avail := []domain.Model{
			{ID: "gemini-4-neon", Options: effortOpt("low", "high")},
			{ID: "gemini-4-hydrogen", Options: effortOpt("low", "medium")},
		}
		m, opts := bots.PickCheapestFastModel("antigravity", avail, "gemini-4-neon")
		if m != "gemini-4-hydrogen" || opts.String(domain.OptionEffort) != "low" {
			t.Fatalf("got (%q, %v), want (gemini-4-hydrogen, effort=low)", m, opts)
		}
	})

	t.Run("antigravity omits effort when low unavailable", func(t *testing.T) {
		avail := []domain.Model{
			{ID: "gemini-4-neon", Options: effortOpt("medium", "high")},
		}
		m, opts := bots.PickCheapestFastModel("antigravity", avail, "")
		if m != "gemini-4-neon" || opts != nil {
			t.Fatalf("got (%q, %v), want (gemini-4-neon, nil)", m, opts)
		}
	})

	t.Run("antigravity never selects unoffered model", func(t *testing.T) {
		avail := []domain.Model{
			{ID: "some-custom-model"},
		}
		m, opts := bots.PickCheapestFastModel("antigravity", avail, "gemini-helium")
		if m != "" || opts != nil {
			t.Fatalf("got (%q, %v), want (\"\", nil)", m, opts)
		}
	})

	t.Run("claude prefers haiku-5-5 then haiku-4-5 then sonnet-5-5", func(t *testing.T) {
		avail := []domain.Model{
			{ID: "claude-sonnet-5-5", Options: effortOpt("low", "high")},
			{ID: "claude-haiku-4-5", Options: effortOpt("low", "medium")},
		}
		m, opts := bots.PickCheapestFastModel("claude", avail, "claude-opus-5-5")
		if m != "claude-haiku-4-5" || opts.String(domain.OptionEffort) != "low" {
			t.Fatalf("got (%q, %v), want (claude-haiku-4-5, effort=low)", m, opts)
		}
	})

	t.Run("codex prefers gpt-6-luna then gpt-5.6-luna then gpt-5.5", func(t *testing.T) {
		avail := []domain.Model{
			{ID: "gpt-5.5", Options: effortOpt("low", "high")},
			{ID: "gpt-5.6-luna", Options: effortOpt("low", "high")},
		}
		m, opts := bots.PickCheapestFastModel("codex", avail, "gpt-6")
		if m != "gpt-5.6-luna" || opts.String(domain.OptionEffort) != "low" {
			t.Fatalf("got (%q, %v), want (gpt-5.6-luna, effort=low)", m, opts)
		}
	})

	t.Run("opencode keeps fallbackModel", func(t *testing.T) {
		m, opts := bots.PickCheapestFastModel("opencode", []domain.Model{{ID: "other"}}, "free-fast")
		if m != "free-fast" || opts != nil {
			t.Fatalf("got (%q, %v), want (free-fast, nil)", m, opts)
		}
	})

	t.Run("empty catalog defaults", func(t *testing.T) {
		m, opts := bots.PickCheapestFastModel("antigravity", nil, "fallback")
		if m != "gemini-helium" || opts.String(domain.OptionEffort) != "low" {
			t.Fatalf("antigravity empty got (%q, %v)", m, opts)
		}
		m, opts = bots.PickCheapestFastModel("claude", nil, "fallback")
		if m != "claude-haiku-5-5" || opts.String(domain.OptionEffort) != "low" {
			t.Fatalf("claude empty got (%q, %v)", m, opts)
		}
		m, opts = bots.PickCheapestFastModel("codex", nil, "my-codex")
		if m != "my-codex" || opts != nil {
			t.Fatalf("codex empty got (%q, %v)", m, opts)
		}
	})
}
