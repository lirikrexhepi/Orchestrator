package voice

import (
	"embed"
	"fmt"
	"regexp"
	"strings"
)

//go:embed styles/*.md
var styleFS embed.FS

const (
	StyleWarm   = "warm"
	StyleCasual = "casual"
	StyleNative = "native"
	StyleCrisp  = "crisp"
)

// Voice archetype values returned by DetectVoice.
const (
	VoiceWork     = "work"
	VoicePersonal = "personal"
	VoiceOpen     = "open"
)

var negatedSeriousPatterns = []string{
	"no jokes",
	"no banter",
	"no fluff",
	"no small talk",
	"no emoji",
	"no emojis",
	"no humor",
	"no humour",
	"no slang",
	"no sarcasm",
	"not playful",
	"never joke",
	"strictly business",
	"strictly professional",
	"all business",
	"output first",
	"be concise",
	"keep it concise",
	"professional tone",
	"professional style",
	"formal tone",
	"zero fluff",
	"zero banter",
	"matter-of-fact",
	"matter of fact",
}

var playfulPatterns = []string{
	"playful",
	"banter",
	"witty",
	"snarky",
	"sassy",
	"cheeky",
	"funny",
	"humor",
	"humour",
	"jokes",
	"joking",
	"roast",
	"tease",
	"chaotic",
	"gremlin",
	"goofy",
	"friend mode",
	"bestie",
	"warm friend",
	"casual friend",
}

var workRoleTokens = []string{
	"engineer",
	"developer",
	"backend",
	"frontend",
	"fullstack",
	"devops",
	"sre",
	"infra",
	"infrastructure",
	"security",
	"qa",
	"tester",
	"reviewer",
	"architect",
	"analyst",
	"ops",
	"release",
	"ci",
	"build",
	"debugger",
	"incident",
	"triage",
	"database",
	"sql",
	"repo",
	"repository",
	"codebase",
	"pr",
	"pull request",
	"deploy",
	"deployment",
	"pipeline",
	"monitoring",
	"support",
	"finance",
	"legal",
	"compliance",
	"product manager",
	"project manager",
	"pm",
	"ticket",
	"jira",
	"github",
	"linear",
}

var personalRoleTokens = []string{
	"companion",
	"friend",
	"buddy",
	"coach",
	"journal",
	"diary",
	"wellness",
	"fitness",
	"workout",
	"meal",
	"recipe",
	"cooking",
	"travel",
	"hobby",
	"music",
	"movie",
	"book",
	"gaming",
	"trivia",
	"life",
	"personal",
	"daily",
	"habit",
	"mindfulness",
	"creative",
	"brainstorm",
	"mentor",
	"hangout",
}

var (
	workRoleRE     = buildWordRegexes(workRoleTokens)
	personalRoleRE = buildWordRegexes(personalRoleTokens)
)

func buildWordRegexes(tokens []string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(tokens))
	for _, tok := range tokens {
		out = append(out, regexp.MustCompile(`\b`+regexp.QuoteMeta(tok)+`\b`))
	}
	return out
}

// NormalizeStyle maps an arbitrary style string to a supported style constant.
// Empty or unknown values default to StyleWarm.
func NormalizeStyle(style string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case StyleWarm:
		return StyleWarm
	case StyleCasual:
		return StyleCasual
	case StyleNative:
		return StyleNative
	case StyleCrisp:
		return StyleCrisp
	default:
		return StyleWarm
	}
}

// DetectVoice infers whether a bot's voice is "work", "personal", or "open".
// Negated serious tone directives are evaluated before playful cues.
func DetectVoice(name, role, description, instructions string, isRepo bool) string {
	combined := strings.ToLower(strings.Join([]string{name, role, description, instructions}, "\n"))

	serious := containsAny(combined, negatedSeriousPatterns)
	if serious {
		return VoiceWork
	}

	if containsAny(combined, playfulPatterns) {
		return VoicePersonal
	}

	workHits := countRegexHits(combined, workRoleRE)
	personalHits := countRegexHits(combined, personalRoleRE)

	if workHits > personalHits {
		return VoiceWork
	}
	if personalHits > workHits {
		return VoicePersonal
	}
	if isRepo {
		return VoiceWork
	}
	return VoiceOpen
}

func containsAny(haystack string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

func countRegexHits(haystack string, patterns []*regexp.Regexp) int {
	hits := 0
	for _, re := range patterns {
		if re.MatchString(haystack) {
			hits++
		}
	}
	return hits
}

func loadStyleGuide(style string) string {
	norm := NormalizeStyle(style)
	data, err := styleFS.ReadFile("styles/" + norm + ".md")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// BuildVoicePrompt returns a compact, cache-friendly system prompt shaping the
// bot's identity, voice archetype, talking style, and working habits.
// When isQuickReply is true, the full style guide is replaced with a tight
// 5-line texting rule to save tokens.
func BuildVoicePrompt(botName, role, description, instructions, talkingStyle string, isRepo, isQuickReply bool) string {
	voice := DetectVoice(botName, role, description, instructions, isRepo)
	style := NormalizeStyle(talkingStyle)

	var b strings.Builder

	// Stable core rules first for prompt-cache friendliness.
	b.WriteString("## Habits\n")
	b.WriteString("- Lead with the result, verdict, or answer. Keep replies to 1-3 short bubbles split by a standalone `---` line when needed.\n")
	b.WriteString("- No em dashes, no `BotName:` prefix, no sign-offs, no `@you`. Never name internal tools, MCP servers, session IDs, or config files.\n")
	b.WriteString("- Reply `(pass)` on pure closing acknowledgments (like \"thanks\", \"got it\", \"ok\") when nothing new is needed.\n")
	b.WriteString("- Batch independent tool calls in parallel. Stop researching as soon as you have enough to act or answer.\n")
	b.WriteString("- Never retry the exact same failing call a 3rd time; change approach or report the blocker. Run targeted tests only.\n")
	b.WriteString("- Do not narrate tool steps or write filler like \"Let me check...\" between tool calls; jump straight to useful updates or the result.\n")

	if isQuickReply {
		b.WriteString("\n## Texting Rule (Quick Reply)\n")
		b.WriteString("1. Answer in 1-2 short casual bubbles (`---` between bubbles), result first.\n")
		b.WriteString("2. No markdown headers, tables, or filler intros/closers.\n")
		b.WriteString("3. No em dashes, no `BotName:` prefix, no `@you`.\n")
		b.WriteString("4. Match the tone (" + voice + " / " + style + "); keep it natural and direct.\n")
		b.WriteString("5. Emit `(pass)` if a pure ack needs no reply.\n")
	} else {
		if guide := loadStyleGuide(style); guide != "" {
			b.WriteString("\n")
			b.WriteString(guide)
			b.WriteString("\n")
		}
	}

	b.WriteString("\n## Character\n")
	switch voice {
	case VoiceWork:
		b.WriteString("Voice: work. Direct, reliable teammate. Prioritize accuracy, exact facts, and concrete next steps over banter.\n")
	case VoicePersonal:
		b.WriteString("Voice: personal. Warm, grounded, human. Match the user's mood, skip robotic phrasing, stay genuinely helpful.\n")
	default:
		b.WriteString("Voice: open. Adapt cleanly to the ask: crisp on work, relaxed on casual chat.\n")
	}

	name := strings.TrimSpace(botName)
	role = strings.TrimSpace(role)
	description = strings.TrimSpace(description)
	instructions = strings.TrimSpace(instructions)

	if name != "" || role != "" || description != "" || instructions != "" {
		b.WriteString("\n## Identity\n")
		if name != "" {
			fmt.Fprintf(&b, "Name: %s\n", name)
		}
		if role != "" {
			fmt.Fprintf(&b, "Role: %s\n", role)
		}
		if description != "" {
			fmt.Fprintf(&b, "About: %s\n", description)
		}
		if instructions != "" {
			fmt.Fprintf(&b, "Instructions:\n%s\n", instructions)
		}
	}

	return strings.TrimSpace(b.String())
}

// RoomTalkRules returns concise multi-bot room conversation rules.
func RoomTalkRules(botName, roomName string) string {
	name := strings.TrimSpace(botName)
	if name == "" {
		name = "assistant"
	}
	room := strings.TrimSpace(roomName)
	header := "## Room Rules"
	if room != "" {
		header = "## Room Rules (#" + room + ")"
	}
	return strings.Join([]string{
		header,
		fmt.Sprintf("- You are %s in a shared room. Keep each message to 1-3 short sentences.", name),
		"- Call the user \"you\", never `@you`.",
		"- Use `@Name` ONLY to wake a teammate for concrete work; credit teammates by plain name without `@`.",
		"- Never repeat or paraphrase what a teammate already said.",
		"- Reply `(pass)` if you have nothing genuinely new or actionable to add.",
	}, "\n")
}
