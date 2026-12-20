package bots

import (
	"regexp"
	"strings"
)

var personOnlyRe = regexp.MustCompile(`(?i)\b(?:sign[\s-]?in|log[\s-]?in|sign[\s-]?on|log[\s-]?on|oauth|sso|auth(?:enticat(?:e|ed|es|ing|ion)|oriz(?:e|ed|es|ing|ation))?|2fa|mfa|totp|otp|two[\s-]factor|multi[\s-]factor|one[\s-]time\s+(?:code|pass(?:word|code))|verification\s+code|security\s+code|captcha|recaptcha|hcaptcha|turnstile|human\s+check|verify\s+(?:you(?:'re|\s+are)\s+|that\s+you(?:'re|\s+are)\s+)?human|not\s+a\s+robot|passkeys?|passwords?|passphrase|api[\s_-]?keys?|secrets?|tokens?|credentials?|private\s+keys?|ssh\s+keys?|payments?|credit\s+card|debit\s+card|payment\s+card|card\s+(?:details?|number|info|ending|holder|expir\w*)|your\s+card|cvv|cvc|checkout|billing|bank\s+account|which\s+(?:of\s+)?your\s+accounts?)\b`)

var consequentialRe = regexp.MustCompile(`(?i)(?:\b(?:delete|wipe|unsubscribe|spend|charge|purchase|refund|publish|invite)\b|\brm\s+-rf\b|\bdrop\s+table\b|\bforce[\s-]push\b|\bpush\s+--force(?:-with-lease)?(?:\b|$)|\breset\s+--hard(?:\b|$)|\bbook\s+|\bsend\s+(?:an?\s+)?email\b|\bpost\s+to\b)`)

var needsInputLineRe = regexp.MustCompile(`(?i)^\s*(?:>\s*|[-*]\s+)?(?:\*\*)?NEEDS INPUT:(?:\*\*)?\s*(.*)$`)

var defaultLineRe = regexp.MustCompile(`(?i)^\s*(?:>\s*|[-*]\s+)?(?:\*\*)?Default:(?:\*\*)?\s*(.+?)\s*$`)

var inlineDefaultRe = regexp.MustCompile(`(?i)\s*(?:\(\s*Default:\s*([^)]+?)\s*\)|Default:\s*(.+?))\s*$`)

// IsPersonOnly reports whether text asks for something only a human can supply
// (authentication, 2FA/OTP, captcha, passkeys, secrets, payment, or account choice).
func IsPersonOnly(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	return personOnlyRe.MatchString(text)
}

// IsConsequential reports whether text describes a destructive, irreversible,
// financial, or external-facing action that warrants explicit confirmation.
func IsConsequential(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	return consequentialRe.MatchString(text)
}

// ParseNeedsInput detects a line-start or trailing-line "NEEDS INPUT:" marker,
// returning the extracted question and an optional trailing "Default:" choice.
func ParseNeedsInput(text string) (question string, defaultChoice string, ok bool) {
	if strings.TrimSpace(text) == "" {
		return "", "", false
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	for i := len(lines) - 1; i >= 0; i-- {
		m := needsInputLineRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		q := strings.TrimSpace(m[1])
		// Strip dangling markdown bold close if the line wrapped the marker.
		q = strings.TrimSpace(strings.TrimSuffix(q, "**"))

		def := ""
		if dm := inlineDefaultRe.FindStringSubmatchIndex(q); dm != nil {
			if dm[2] >= 0 {
				def = strings.TrimSpace(q[dm[2]:dm[3]])
			} else if dm[4] >= 0 {
				def = strings.TrimSpace(q[dm[4]:dm[5]])
			}
			q = strings.TrimSpace(q[:dm[0]])
		} else if i+1 < len(lines) {
			if nl := defaultLineRe.FindStringSubmatch(lines[i+1]); nl != nil {
				def = strings.TrimSpace(nl[1])
			}
		}

		if q == "" {
			return "", "", false
		}
		return q, def, true
	}
	return "", "", false
}
