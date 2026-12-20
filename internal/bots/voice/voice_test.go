package voice

import (
	"strings"
	"testing"
)

func TestCleanBotVoice(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		selfName string
		want     string
	}{
		{
			name:     "entire pass message",
			input:    "  (pass)  ",
			selfName: "Nova",
			want:     "",
		},
		{
			name:     "standalone pass line removed",
			input:    "fixed it\n(pass)\n---\nall green",
			selfName: "Nova",
			want:     "fixed it\n---\nall green",
		},
		{
			name:     "queue followup marker stripped",
			input:    "on it [QUEUE_FOLLOWUP]\n---\ndone",
			selfName: "Nova",
			want:     "on it\n---\ndone",
		},
		{
			name:     "leading bot name prefix stripped case-insensitively",
			input:    "nova: shipped to staging",
			selfName: "Nova",
			want:     "shipped to staging",
		},
		{
			name:     "trailing hyphen signoff stripped",
			input:    "tests pass now\n- Nova",
			selfName: "Nova",
			want:     "tests pass now",
		},
		{
			name:     "trailing em-dash signoff stripped",
			input:    "tests pass now\n— nova",
			selfName: "Nova",
			want:     "tests pass now",
		},
		{
			name:     "at-you variants cleaned without touching youtube",
			input:    "@you, checked @you's branch — @you can merge now, @you.\nwatch @youtube later",
			selfName: "Nova",
			want:     "checked your branch, you can merge now.\nwatch @youtube later",
		},
		{
			name:     "em dash and spaced en dash replaced",
			input:    "live now — took 12s – no errors\n— bullet item",
			selfName: "Nova",
			want:     "live now, took 12s, no errors\n- bullet item",
		},
		{
			name:     "code blocks preserved verbatim",
			input:    "Nova: check this —\n```go\n// Nova: @you — keep this\nmsg := \"a — b\"\n```\nand `@you — inline`",
			selfName: "Nova",
			want:     "check this\n```go\n// Nova: @you — keep this\nmsg := \"a — b\"\n```\nand `@you — inline`",
		},
		{
			name:     "urls preserved verbatim",
			input:    "see https://example.com/a—b/@you?x=1&y=2 — looks good",
			selfName: "Nova",
			want:     "see https://example.com/a—b/@you?x=1&y=2, looks good",
		},
		{
			name:     "triple dash bubble separator preserved",
			input:    "first bubble — clean\n---\nsecond bubble",
			selfName: "Nova",
			want:     "first bubble, clean\n---\nsecond bubble",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CleanBotVoice(tc.input, tc.selfName)
			if got != tc.want {
				t.Fatalf("CleanBotVoice() =\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

func TestDetectVoice(t *testing.T) {
	tests := []struct {
		name         string
		botName      string
		role         string
		description  string
		instructions string
		isRepo       bool
		want         string
	}{
		{
			name:   "repo bot defaults to work",
			role:   "Assistant",
			isRepo: true,
			want:   VoiceWork,
		},
		{
			name:         "playful soul is personal",
			botName:      "Pip",
			instructions: "Be warm, witty, and playful with light banter.",
			isRepo:       false,
			want:         VoicePersonal,
		},
		{
			name:         "negated playful overrides playful cues",
			botName:      "Pip",
			instructions: "Playful tone? No jokes. Keep it strictly business and concise.",
			isRepo:       false,
			want:         VoiceWork,
		},
		{
			name:    "default neutral bot is open",
			botName: "Helper",
			role:    "Generalist",
			isRepo:  false,
			want:    VoiceOpen,
		},
		{
			name:         "work role without repo is work",
			botName:      "ShipIt",
			role:         "Release Engineer",
			description:  "Handles CI pipelines and deployments",
			isRepo:       false,
			want:         VoiceWork,
		},
		{
			name:         "personal role without repo is personal",
			botName:      "Sage",
			role:         "Daily Journal Companion",
			description:  "Tracks personal habits and wellness",
			isRepo:       false,
			want:         VoicePersonal,
		},
		{
			name:         "repo bot with explicit playful soul is personal",
			botName:      "Spark",
			instructions: "Be playful and cheeky during code review.",
			isRepo:       true,
			want:         VoicePersonal,
		},
		{
			name:        "recipe does not trigger substring ci work hit",
			botName:     "Chef",
			description: "Helps pick a recipe for dinner.",
			isRepo:      false,
			want:        VoicePersonal,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectVoice(tc.botName, tc.role, tc.description, tc.instructions, tc.isRepo)
			if got != tc.want {
				t.Fatalf("DetectVoice() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeStyle(t *testing.T) {
	if got := NormalizeStyle(""); got != StyleWarm {
		t.Fatalf("empty style = %q, want %q", got, StyleWarm)
	}
	if got := NormalizeStyle("unknown"); got != StyleWarm {
		t.Fatalf("unknown style = %q, want %q", got, StyleWarm)
	}
	for _, s := range []string{StyleWarm, StyleCasual, StyleNative, StyleCrisp} {
		if got := NormalizeStyle(" " + strings.ToUpper(s) + " "); got != s {
			t.Fatalf("NormalizeStyle(%q) = %q, want %q", s, got, s)
		}
	}
}

func TestBuildVoicePrompt(t *testing.T) {
	styles := map[string]string{
		StyleWarm:   "# Warm (Friend Mode)",
		StyleCasual: "# Casual",
		StyleNative: "# Native",
		StyleCrisp:  "# Crisp",
	}

	for style, marker := range styles {
		t.Run("normal_"+style, func(t *testing.T) {
			p := BuildVoicePrompt("Nova", "Backend Engineer", "Owns APIs", "Cite line numbers.", style, true, false)
			if p == "" {
				t.Fatal("expected non-empty prompt")
			}
			if !strings.Contains(p, marker) {
				t.Fatalf("expected style guide marker %q in prompt", marker)
			}
			if !strings.Contains(p, "(pass)") {
				t.Fatal("expected (pass) habit rule in prompt")
			}
			if !strings.Contains(p, "Voice: work.") {
				t.Fatal("expected detected work voice in prompt")
			}
			if len(p) > 4000 {
				t.Fatalf("prompt unexpectedly large: %d chars", len(p))
			}
		})

		t.Run("quick_reply_"+style, func(t *testing.T) {
			normal := BuildVoicePrompt("Nova", "Backend Engineer", "Owns APIs", "", style, true, false)
			quick := BuildVoicePrompt("Nova", "Backend Engineer", "Owns APIs", "", style, true, true)
			if quick == "" {
				t.Fatal("expected non-empty quick-reply prompt")
			}
			if strings.Contains(quick, marker) {
				t.Fatalf("expected full style guide marker %q to be omitted on quick reply", marker)
			}
			if !strings.Contains(quick, "## Texting Rule (Quick Reply)") {
				t.Fatal("expected compact quick-reply texting rule")
			}
			if len(quick) >= len(normal) {
				t.Fatalf("expected quick-reply prompt (%d) to be shorter than normal (%d)", len(quick), len(normal))
			}
		})
	}
}

func TestRoomTalkRules(t *testing.T) {
	rules := RoomTalkRules("Nova", "eng")
	for _, want := range []string{"Nova", "#eng", "@Name", "(pass)", "1-3 short sentences"} {
		if !strings.Contains(rules, want) {
			t.Fatalf("RoomTalkRules missing %q:\n%s", want, rules)
		}
	}
}
