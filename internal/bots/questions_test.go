package bots_test

import (
	"testing"

	"composer/internal/bots"
)

func TestIsPersonOnly(t *testing.T) {
	positives := []string{
		"Please sign in to GitHub to continue.",
		"Waiting for you to log in.",
		"Enter the 2FA code from your authenticator app.",
		"Please provide the OTP sent to your phone.",
		"What is the verification code?",
		"A CAPTCHA appeared on the page.",
		"Please complete the human check.",
		"Touch your passkey to authenticate.",
		"Paste your password to unlock the vault.",
		"I need an API key for OpenAI.",
		"Where is the secret stored?",
		"Provide your access token.",
		"Enter your credentials to proceed.",
		"Approve payment in checkout.",
		"Enter your credit card number.",
		"Update your billing address.",
		"Confirm your card ending in 4242.",
		"Which of your accounts should I use?",
		"Please complete OAuth authorization.",
	}
	for _, s := range positives {
		if !bots.IsPersonOnly(s) {
			t.Errorf("IsPersonOnly(%q) = false, want true", s)
		}
	}

	negatives := []string{
		"",
		"   ",
		"Should I use dark mode or light mode?",
		"Which branch should I create?",
		"The author updated the documentation.",
		"Authority checks are handled by the router.",
		"Update the UI card layout spacing.",
		"Should I discard the unused draft?",
		"Rename the helper function for clarity.",
		"Prefer tabs or spaces for formatting?",
	}
	for _, s := range negatives {
		if bots.IsPersonOnly(s) {
			t.Errorf("IsPersonOnly(%q) = true, want false", s)
		}
	}
}

func TestIsConsequential(t *testing.T) {
	positives := []string{
		"Should I delete the old backups?",
		"Wipe the staging directory?",
		"Run rm -rf dist/ before rebuilding?",
		"Execute DROP TABLE users_legacy;",
		"Should I force push to main?",
		"Run git push --force origin feature?",
		"Run git reset --hard HEAD~2?",
		"Unsubscribe from the mailing list?",
		"Spend $50 on extra credits?",
		"This will charge your account $12.",
		"Confirm purchase of the domain.",
		"Issue a refund for order #123?",
		"Should I book a flight for Tuesday?",
		"Send email to the client now?",
		"Post to #announcements on Slack?",
		"Publish v2.0.0 to npm?",
		"Invite alice@example.com to the workspace?",
	}
	for _, s := range positives {
		if !bots.IsConsequential(s) {
			t.Errorf("IsConsequential(%q) = false, want true", s)
		}
	}

	negatives := []string{
		"",
		"   ",
		"Read the handbook chapter.",
		"Create a bookmark for this URL.",
		"Check the unit tests in internal/bots.",
		"Inspect the diff and summarize changes.",
		"Draft a reply without sending it.",
		"List open pull requests.",
		"Run go test ./... locally.",
	}
	for _, s := range negatives {
		if bots.IsConsequential(s) {
			t.Errorf("IsConsequential(%q) = true, want false", s)
		}
	}
}

func TestParseNeedsInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantQ   string
		wantDef string
		wantOK  bool
	}{
		{
			name:    "single line with default",
			input:   "NEEDS INPUT: Which branch should I target? Default: main",
			wantQ:   "Which branch should I target?",
			wantDef: "main",
			wantOK:  true,
		},
		{
			name:    "single line without default",
			input:   "NEEDS INPUT: Should I keep the legacy config?",
			wantQ:   "Should I keep the legacy config?",
			wantDef: "",
			wantOK:  true,
		},
		{
			name:    "trailing line after commentary",
			input:   "Investigation finished.\nFound two options.\n\nNEEDS INPUT: Pick option A or B? Default: option A",
			wantQ:   "Pick option A or B?",
			wantDef: "option A",
			wantOK:  true,
		},
		{
			name:    "default in parentheses",
			input:   "NEEDS INPUT: Run migrations now? (Default: wait until deploy)",
			wantQ:   "Run migrations now?",
			wantDef: "wait until deploy",
			wantOK:  true,
		},
		{
			name:    "default on next line",
			input:   "Done auditing.\nNEEDS INPUT: Archive old logs?\nDefault: keep 30 days",
			wantQ:   "Archive old logs?",
			wantDef: "keep 30 days",
			wantOK:  true,
		},
		{
			name:    "case insensitive marker",
			input:   "needs input: Continue with cleanup? default: yes",
			wantQ:   "Continue with cleanup?",
			wantDef: "yes",
			wantOK:  true,
		},
		{
			name:   "empty marker",
			input:  "NEEDS INPUT:   ",
			wantOK: false,
		},
		{
			name:   "absent marker",
			input:  "All tests pass and changes are ready.",
			wantOK: false,
		},
		{
			name:   "mid-sentence mention ignored",
			input:  "The UI prints NEEDS INPUT: when a bot pauses.",
			wantOK: false,
		},
		{
			name:    "multiple markers uses trailing line",
			input:   "NEEDS INPUT: Old question? Default: a\nLater text\nNEEDS INPUT: Final question? Default: b",
			wantQ:   "Final question?",
			wantDef: "b",
			wantOK:  true,
		},
		{
			name:   "empty string",
			input:  "",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q, def, ok := bots.ParseNeedsInput(tc.input)
			if ok != tc.wantOK || q != tc.wantQ || def != tc.wantDef {
				t.Fatalf("ParseNeedsInput(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tc.input, q, def, ok, tc.wantQ, tc.wantDef, tc.wantOK)
			}
		})
	}
}
