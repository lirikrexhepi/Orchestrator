package voice

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reFencedCode    = regexp.MustCompile("(?s)```.*?```")
	reInlineCode    = regexp.MustCompile("`[^`\n]+`")
	reURL           = regexp.MustCompile(`https?://[^\s<>()]+`)
	reQueueFollowup = regexp.MustCompile(`\[QUEUE_FOLLOWUP\]`)
	reAtYouPoss     = regexp.MustCompile(`(?i)@you['’]s\b`)
	reAtYouLead     = regexp.MustCompile(`(?im)^[ \t]*@you,\s*`)
	reAtYouClose    = regexp.MustCompile(`(?im),\s*@you([.!?]?)[ \t]*$`)
	reAtYouMid      = regexp.MustCompile(`(?i)@you\b`)
	reLineStartDash = regexp.MustCompile(`(?m)^([ \t]*)[—–][ \t]*`)
	reSpacedDash    = regexp.MustCompile(`[ \t]*(?:—| – )[ \t]*`)
	reMultiComma    = regexp.MustCompile(`,[ \t]*,+`)
	reCommaBeforeEnd = regexp.MustCompile(`,[ \t]*([.!?])`)
	reTrailComma    = regexp.MustCompile(`(?m),[ \t]*$`)
	reMultiSpace    = regexp.MustCompile(`[ \t]{2,}`)
	reMultiBlank    = regexp.MustCompile(`\n{3,}`)
)

type maskTable struct {
	entries []string
	prefix  string
}

func newMaskTable(prefix string) *maskTable {
	return &maskTable{prefix: prefix}
}

func (m *maskTable) mask(re *regexp.Regexp, s string) string {
	return re.ReplaceAllStringFunc(s, func(match string) string {
		idx := len(m.entries)
		m.entries = append(m.entries, match)
		return fmt.Sprintf("\x00%s%d\x00", m.prefix, idx)
	})
}

func (m *maskTable) restore(s string) string {
	for i := len(m.entries) - 1; i >= 0; i-- {
		tok := fmt.Sprintf("\x00%s%d\x00", m.prefix, i)
		s = strings.ReplaceAll(s, tok, m.entries[i])
	}
	return s
}

// CleanBotVoice normalizes raw model output into clean bot voice text while
// preserving fenced code blocks, inline code, URLs, and standalone `---`
// bubble separators.
func CleanBotVoice(text, selfName string) string {
	if text == "" {
		return ""
	}

	// Normalize CRLF to LF for predictable line handling.
	s := strings.ReplaceAll(text, "\r\n", "\n")

	// Mask fenced code, inline code, and URLs before any prose rewrites.
	masks := newMaskTable("CVMASK")
	s = masks.mask(reFencedCode, s)
	s = masks.mask(reInlineCode, s)
	s = masks.mask(reURL, s)

	// Strip [QUEUE_FOLLOWUP] control markers.
	s = reQueueFollowup.ReplaceAllString(s, "")

	// Remove standalone (pass) lines.
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.EqualFold(strings.TrimSpace(line), "(pass)") {
			continue
		}
		kept = append(kept, line)
	}
	s = strings.Join(kept, "\n")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	// Strip leading "<SelfName>:" prefix and trailing "- <SelfName>" / "— <SelfName>" sign-off.
	name := strings.TrimSpace(selfName)
	if name != "" {
		reLead := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(name) + `:[ \t]*`)
		s = reLead.ReplaceAllString(s, "")

		reSignoff := regexp.MustCompile(`(?i)\n[ \t]*(?:-|—|–)[ \t]*` + regexp.QuoteMeta(name) + `[ \t]*$`)
		s = reSignoff.ReplaceAllString(s, "")
	}

	// Clean @you / @you's forms.
	s = reAtYouPoss.ReplaceAllString(s, "your")
	s = reAtYouLead.ReplaceAllString(s, "")
	s = reAtYouClose.ReplaceAllString(s, "$1")
	s = reAtYouMid.ReplaceAllString(s, "you")

	// Replace em dashes and spaced en dashes line by line so standalone `---`
	// bubble separators remain completely untouched.
	outLines := strings.Split(s, "\n")
	for i, line := range outLines {
		if strings.TrimSpace(line) == "---" {
			continue
		}
		// Line-start em/en dash becomes "- ".
		line = reLineStartDash.ReplaceAllString(line, "${1}- ")
		// Remaining em dashes and spaced en dashes become ", ".
		line = reSpacedDash.ReplaceAllString(line, ", ")
		// Tidy punctuation artifacts introduced by replacements.
		line = reMultiComma.ReplaceAllString(line, ",")
		line = reCommaBeforeEnd.ReplaceAllString(line, "$1")
		line = reTrailComma.ReplaceAllString(line, "")
		line = reMultiSpace.ReplaceAllString(line, " ")
		// Preserve intentional leading indentation only when not flattened; trim trailing spaces.
		line = strings.TrimRight(line, " \t")
		outLines[i] = line
	}
	s = strings.Join(outLines, "\n")

	// Collapse excessive blank lines outside code blocks (code blocks are still masked).
	s = reMultiBlank.ReplaceAllString(s, "\n\n")
	s = strings.TrimSpace(s)

	// Restore masked URLs, inline code, and fenced code blocks in reverse order.
	s = masks.restore(s)

	return s
}
