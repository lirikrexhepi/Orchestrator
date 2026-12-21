package bots

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"composer/internal/bots/voice"
)

type BeatKind string

const (
	BeatAck       BeatKind = "ack"
	BeatMilestone BeatKind = "milestone"
)

// BeatWriteRequest asks the runner's lightweight fast model to write a single
// short user-facing acknowledgement or milestone update while the main turn runs.
type BeatWriteRequest struct {
	Bot     Bot
	RunID   string
	Driver  string
	Account string
	Cwd     string
	Prompt  string
	Kind    BeatKind
}

// BeatWriter is optionally implemented by Runner to generate immediate DuskBot-style
// turn acknowledgements and long-turn milestones on a cheap fast model.
type BeatWriter interface {
	WriteTurnBeat(ctx context.Context, req BeatWriteRequest) (string, error)
}

var GeneralAcks = []string{
	"One sec",
	"Looking now",
	"Checking",
	"Give me a moment",
	"Let me look",
	"Sure, looking",
	"Taking a look",
	"Let me check",
	"Just a sec",
	"Hang on",
	"Let me see",
}

const (
	beatAckMemory  = 5
	beatAskMaxLen  = 1500
	beatSaidMaxLen = 300
	beatParrotRun  = 6
)

var (
	beatWorkHintRe = regexp.MustCompile(`(?i)\b(?:fix|implement|refactor|edit|update|change|write|build|test|debug|deploy|release|commit|push|merge|revert|install|uninstall|create|delete|remove|search|lookup|browse|open|run|exec|execute|audit|review|check|inspect|analyze|migrate|generate|spawn|scrape|compress|script|board|tickets?|issues?|prs?|logs?|files?|bug|remind|reminder|notify|alert|watch|monitor|track|every|daily|weekly|cancel|stop|move|set up|go ahead|do it|do that|finish|continue|remaining|left)\b`)
	beatPureAckRe  = regexp.MustCompile(`(?i)^\s*(?:hi|hey|hello|yo|sup|morning|afternoon|evening|thanks|thank you|thx|ty|ok|okay|k|kk|got it|cool|nice|great|awesome|lol|lmao|haha|sounds good|bet|yep|yeah|yes|nope|no|sure|alright|good)[\s!.?]*$`)
	beatGeneralRe  = regexp.MustCompile(`(?i)^GENERAL\.?$`)
	beatSkipRe     = regexp.MustCompile(`(?i)\bSKIP\b`)
	beatPrefixRe   = regexp.MustCompile(`(?i)^(?:message|ack|reply|answer)\s*:\s*`)
	beatStockAckRe = regexp.MustCompile(`(?i)^(?:on it|on it now|one sec(?:ond)?|looking now|got it|sure|sure thing|okay|ok|will do|right away|working on it|checking|let me check|let me look)$`)
	beatAboutSelf  = regexp.MustCompile(`(?i)\ba (?:brief |short |quick )?confirmation\b|\bmy (?:reply|response|answer)\b|\bmatch(?:es)? your (?:message|request)\b`)
	beatWordToken  = regexp.MustCompile(`[\p{L}\p{N}']+`)
	beatTimeGreet  = regexp.MustCompile(`(?i)^\s*(?:good\s+(?:morning|afternoon|evening|day)\s*[,.]*|(?:morning|evening)\s*[,.]+)\s*`)
	beatStockOpen  = regexp.MustCompile(`(?i)^on it\s*[,.:;-]\s*`)
)

// PickGeneralAck picks a fresh short acknowledgement skipping the bot's most recent ones.
func PickGeneralAck(recent []string, seed int) string {
	used := make(map[string]bool, len(recent))
	for _, r := range recent {
		used[strings.ToLower(strings.TrimSpace(r))] = true
	}
	pool := make([]string, 0, len(GeneralAcks))
	for _, ack := range GeneralAcks {
		if !used[strings.ToLower(ack)] {
			pool = append(pool, ack)
		}
	}
	if len(pool) == 0 {
		pool = GeneralAcks
	}
	if seed < 0 {
		seed = -seed
	}
	return pool[seed%len(pool)]
}

// LooksLikeWork reports whether a user message likely triggers tool work worth
// acknowledging right away before the main turn emits its first message.
func LooksLikeWork(prompt string, fileCount int) bool {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" && fileCount == 0 {
		return false
	}
	if beatPureAckRe.MatchString(trimmed) && fileCount == 0 {
		return false
	}
	if fileCount > 0 {
		return true
	}
	if !ShouldUseFastTurn(trimmed, false, false) {
		return true
	}
	return beatWorkHintRe.MatchString(trimmed)
}

func cutBeatRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// BuildBeatPrompt constructs a compact prompt for the fast model to write a single
// short, natural chat update in the bot's voice.
func BuildBeatPrompt(kind BeatKind, bot Bot, ask string, steps []string, said []string, elapsedMins int) string {
	name := strings.TrimSpace(bot.Name)
	if name == "" {
		name = "assistant"
	}
	askClip := cutBeatRunes(strings.TrimSpace(ask), beatAskMaxLen)
	stepLines := "- (none yet)"
	if len(steps) > 0 {
		start := 0
		if len(steps) > 10 {
			start = len(steps) - 10
		}
		var sb strings.Builder
		for i := start; i < len(steps); i++ {
			if sb.Len() > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString("- ")
			sb.WriteString(steps[i])
		}
		stepLines = sb.String()
	}
	saidLines := "- (nothing yet)"
	if len(said) > 0 {
		start := 0
		if len(said) > 4 {
			start = len(said) - 4
		}
		var sb strings.Builder
		for i := start; i < len(said); i++ {
			if sb.Len() > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString("- ")
			sb.WriteString(cutBeatRunes(strings.TrimSpace(said[i]), beatSaidMaxLen))
		}
		saidLines = sb.String()
	}

	persona := fmt.Sprintf("%s texts like a sharp, helpful teammate: quick, direct, plain words.", name)
	if voice.DetectVoice(bot.Name, bot.Role, bot.Description, bot.SystemPrompt, bot.Kind == KindRepo) == voice.VoicePersonal {
		persona = fmt.Sprintf("%s texts like a smart, warm friend: quick, plain words.", name)
	}

	shared := strings.Join([]string{
		fmt.Sprintf("- Write as %s, first person, matching the user's language, normal capitals.", name),
		"- Plain, warm, and specific. No greeting, no emoji, no exclamation marks, no questions, no apology.",
		"- Never state results, numbers, or facts not given above. Never promise a time.",
		"- Never name tools, models, files, paths, MCP servers, or internal steps.",
		"- If nothing useful and true can be said, reply exactly SKIP.",
		"Reply with the message only.",
	}, "\n")

	if kind == BeatAck {
		return strings.Join([]string{
			fmt.Sprintf("You write one short chat message for %s. %s is working on the user's request right now; another process does the work.", name, name),
			persona,
			"",
			"The user's message:",
			"<<<",
			askClip,
			">>>",
			"",
			"Write the short acknowledgement the user sees first.",
			"- Small quick lookup or simple question: reply exactly GENERAL.",
			"- Bigger ask (multi-step, fixing, auditing, building, updating, setting up, finishing remaining items): one line under 14 words saying what you will do, starting with \"I'll\" or a verb, no trailing period (e.g. \"I'll work through the rest of the board now\", \"I'll check what broke and get a fix in\").",
			"- Never \"On it\", never \"I'd be happy to help\", never \"Great question\", never parrot their full sentence back.",
			"- Reply exactly SKIP if the message is a greeting, thanks, small talk, or venting.",
			shared,
		}, "\n")
	}

	return strings.Join([]string{
		fmt.Sprintf("You write one short progress message for %s.", name),
		persona,
		"",
		"The user's message:",
		"<<<",
		askClip,
		">>>",
		"",
		fmt.Sprintf("%s has been working for about %d minutes. Already said:", name, elapsedMins),
		saidLines,
		"",
		"Recent high-level progress:",
		stepLines,
		"",
		"Write one short concrete progress note (8 to 25 words) based only on the progress above. Not a generic status ping.",
		shared,
	}, "\n")
}

func parrotsAsk(ack, ask string) bool {
	said := beatWordToken.FindAllString(strings.ToLower(ask), -1)
	if len(said) < beatParrotRun {
		return false
	}
	line := " " + strings.Join(beatWordToken.FindAllString(strings.ToLower(ack), -1), " ") + " "
	for i := 0; i+beatParrotRun <= len(said); i++ {
		if strings.Contains(line, " "+strings.Join(said[i:i+beatParrotRun], " ")+" ") {
			return true
		}
	}
	return false
}

// CleanBeatLine validates and normalizes a fast-model beat reply.
// Returns isGeneral=true when the caller should substitute a fresh line from GeneralAcks.
func CleanBeatLine(kind BeatKind, raw, ask string) (text string, isGeneral bool, ok bool) {
	s := strings.ReplaceAll(raw, "\r", "")
	s = strings.TrimSpace(s)
	if strings.Contains(s, "```") {
		return "", false, false
	}
	s = beatPrefixRe.ReplaceAllString(s, "")
	s = strings.Trim(s, "\"“”'‘’` ")
	s = voice.CleanBotVoice(s, "")
	if kind == BeatAck && beatGeneralRe.MatchString(s) {
		return "", true, true
	}
	if s == "" || beatSkipRe.MatchString(s) {
		return "", false, false
	}
	nonEmptyLines := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			nonEmptyLines++
		}
	}
	if nonEmptyLines > 2 {
		return "", false, false
	}
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, "!", ".")
	s = strings.TrimRight(s, " ")
	for strings.HasSuffix(s, "..") {
		s = strings.TrimSuffix(s, "..") + "."
	}
	if kind == BeatAck {
		s = strings.TrimSuffix(s, ".")
		greeted := beatStockOpen.ReplaceAllString(beatTimeGreet.ReplaceAllString(s, ""), "")
		if greeted != s && len(beatWordToken.FindAllString(greeted, -1)) > 0 {
			r := []rune(greeted)
			s = strings.ToUpper(string(r[0])) + string(r[1:])
		}
	}
	if strings.HasSuffix(strings.TrimSpace(s), "?") || beatAboutSelf.MatchString(s) {
		return "", false, false
	}
	words := len(strings.Fields(s))
	if kind == BeatAck {
		if words < 1 || words > 20 {
			return "", false, false
		}
		trimmedCheck := strings.ToLower(strings.Trim(s, ".,…"))
		if beatStockAckRe.MatchString(trimmedCheck) || parrotsAsk(s, ask) || words > 16 {
			return "", true, true
		}
		return s, false, true
	}
	if words < 3 || words > 35 {
		return "", false, false
	}
	return s, false, true
}

// BeatsNote formats harness-sent lines so the main session stays consistent on the next turn.
func BeatsNote(lines []string) string {
	var clean []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			clean = append(clean, fmt.Sprintf("%q", t))
		}
	}
	if len(clean) == 0 {
		return ""
	}
	return fmt.Sprintf("(While you worked on the person's previous request, these short updates were sent to them in your name: %s Stay consistent with them.)", strings.Join(clean, " "))
}

func summarizeBeatStep(toolName string) string {
	name := strings.ToLower(strings.TrimSpace(toolName))
	switch {
	case name == "":
		return ""
	case strings.Contains(name, "falacy"):
		return "checked board items"
	case strings.Contains(name, "browser"):
		return "checked a web page"
	case strings.Contains(name, "web") || strings.Contains(name, "fetch"):
		return "researched online"
	case strings.Contains(name, "edit") || strings.Contains(name, "write") || strings.Contains(name, "patch"):
		return "updated the code"
	case strings.Contains(name, "test") || strings.Contains(name, "bash") || strings.Contains(name, "exec") || strings.Contains(name, "command") || strings.Contains(name, "shell"):
		return "ran checks and commands"
	case strings.Contains(name, "read") || strings.Contains(name, "view") || strings.Contains(name, "search") || strings.Contains(name, "grep") || strings.Contains(name, "find"):
		return "reviewed the codebase"
	case strings.Contains(name, "bot_") || strings.Contains(name, "delegate"):
		return "coordinated tasks"
	default:
		return "worked on the request"
	}
}

// TurnBeatConfig configures timing for TurnBeatController.
type TurnBeatConfig struct {
	AckMinDelay         time.Duration
	AckIdleDelay        time.Duration
	AckSilentDelay      time.Duration
	MilestoneQuietDelay time.Duration
	MaxMilestones       int
	WriteTimeout        time.Duration
	TickInterval        time.Duration
}

func DefaultTurnBeatConfig() TurnBeatConfig {
	return TurnBeatConfig{
		AckMinDelay:         1500 * time.Millisecond,
		AckIdleDelay:        4000 * time.Millisecond,
		AckSilentDelay:      6000 * time.Millisecond,
		MilestoneQuietDelay: 60 * time.Second,
		MaxMilestones:       2,
		WriteTimeout:        15 * time.Second,
		TickInterval:        250 * time.Millisecond,
	}
}

type TurnBeatOptions struct {
	Bot        Bot
	RunID      string
	Driver     string
	Account    string
	Cwd        string
	Ask        string
	FileCount  int
	RecentAcks []string
	Writer     BeatWriter
	OnPost     func(kind BeatKind, text string, segment int)
	Now        func() time.Time
	Config     TurnBeatConfig
}

type beatPhase int

const (
	beatIdle beatPhase = iota
	beatWriting
	beatReady
	beatPosted
	beatDropped
)

type beatSlot struct {
	phase  beatPhase
	text   string
	cancel context.CancelFunc
}

// TurnBeatController mirrors DuskBot's server/turn-beats.ts: it asks a fast model
// for a single immediate acknowledgement while the main turn spins up and drops it
// instantly if the main engine speaks first.
type TurnBeatController struct {
	opts TurnBeatOptions
	cfg  TurnBeatConfig
	now  func() time.Time

	mu               sync.Mutex
	parentCtx        context.Context
	loopCancel       context.CancelFunc
	startedAt        time.Time
	work             bool
	tools            int
	thinking         bool
	waiting          bool
	engineSpoke      bool
	engineTextAt     time.Time
	lastWordAt       time.Time
	steps            []string
	stepsAtLastWord  int
	said             []string
	ack              beatSlot
	milestone        beatSlot
	milestonesPosted int
	nextSeg          int
	stopped          bool
	wg               sync.WaitGroup
}

func NewTurnBeatController(opts TurnBeatOptions) *TurnBeatController {
	cfg := opts.Config
	def := DefaultTurnBeatConfig()
	if cfg.AckMinDelay <= 0 {
		cfg.AckMinDelay = def.AckMinDelay
	}
	if cfg.AckIdleDelay <= 0 {
		cfg.AckIdleDelay = def.AckIdleDelay
	}
	if cfg.AckSilentDelay <= 0 {
		cfg.AckSilentDelay = def.AckSilentDelay
	}
	if cfg.MilestoneQuietDelay <= 0 {
		cfg.MilestoneQuietDelay = def.MilestoneQuietDelay
	}
	if cfg.MaxMilestones <= 0 {
		cfg.MaxMilestones = def.MaxMilestones
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = def.WriteTimeout
	}
	if cfg.TickInterval <= 0 {
		cfg.TickInterval = def.TickInterval
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &TurnBeatController{
		opts:    opts,
		cfg:     cfg,
		now:     nowFn,
		work:    LooksLikeWork(opts.Ask, opts.FileCount),
		nextSeg: -1,
	}
}

func (c *TurnBeatController) Start(ctx context.Context) {
	if c == nil || c.opts.Writer == nil || c.opts.OnPost == nil {
		return
	}
	c.mu.Lock()
	if c.loopCancel != nil || c.stopped {
		c.mu.Unlock()
		return
	}
	loopCtx, cancel := context.WithCancel(ctx)
	c.parentCtx = loopCtx
	c.loopCancel = cancel
	c.startedAt = c.now()
	c.mu.Unlock()

	c.tick()

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(c.cfg.TickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
				c.tick()
			}
		}
	}()
}

func (c *TurnBeatController) Stop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	loopCancel := c.loopCancel
	ackCancel := c.ack.cancel
	msCancel := c.milestone.cancel
	c.ack.cancel = nil
	c.milestone.cancel = nil
	if c.ack.phase == beatWriting || c.ack.phase == beatReady {
		c.ack.phase = beatDropped
	}
	if c.milestone.phase == beatWriting || c.milestone.phase == beatReady {
		c.milestone.phase = beatDropped
	}
	c.mu.Unlock()

	if ackCancel != nil {
		ackCancel()
	}
	if msCancel != nil {
		msCancel()
	}
	if loopCancel != nil {
		loopCancel()
	}
	c.wg.Wait()
}

func (c *TurnBeatController) SetWaiting(waiting bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.waiting = waiting
	c.mu.Unlock()
}

func (c *TurnBeatController) ObserveEvent(ev RunEvent) {
	if c == nil {
		return
	}
	var ackCancel context.CancelFunc
	var msCancel context.CancelFunc
	shouldTick := false

	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	switch ev.Kind {
	case "thought":
		c.thinking = true
		shouldTick = true
	case "tool_call":
		c.tools++
		if step := summarizeBeatStep(ev.ToolName); step != "" {
			if len(c.steps) == 0 || c.steps[len(c.steps)-1] != step {
				c.steps = append(c.steps, step)
			}
		}
		shouldTick = true
	case "message":
		if ev.Segment >= 0 && strings.TrimSpace(ev.Text) != "" {
			c.engineSpoke = true
			c.engineTextAt = c.now()
			if c.ack.phase == beatWriting || c.ack.phase == beatReady || c.ack.phase == beatIdle {
				c.ack.phase = beatDropped
				ackCancel = c.ack.cancel
				c.ack.cancel = nil
			}
			if c.milestone.phase == beatWriting || c.milestone.phase == beatReady {
				c.milestone.phase = beatDropped
				msCancel = c.milestone.cancel
				c.milestone.cancel = nil
			}
		}
	}
	c.mu.Unlock()

	if ackCancel != nil {
		ackCancel()
	}
	if msCancel != nil {
		msCancel()
	}
	if shouldTick {
		c.tick()
	}
}

func (c *TurnBeatController) tick() {
	type postAction struct {
		kind BeatKind
		text string
		seg  int
	}
	type writeAction struct {
		kind   BeatKind
		prompt string
		ctx    context.Context
		cancel context.CancelFunc
	}

	var toPost []postAction
	var toWrite []writeAction

	c.mu.Lock()
	if c.stopped || c.parentCtx == nil || c.parentCtx.Err() != nil {
		c.mu.Unlock()
		return
	}
	now := c.now()
	elapsed := now.Sub(c.startedAt)

	// Start ack generation right away for work asks or as soon as the first tool call arrives.
	if c.ack.phase == beatIdle && !c.engineSpoke && (c.work || c.tools > 0) {
		wCtx, wCancel := context.WithTimeout(c.parentCtx, c.cfg.WriteTimeout)
		c.ack.phase = beatWriting
		c.ack.cancel = wCancel
		toWrite = append(toWrite, writeAction{
			kind:   BeatAck,
			prompt: BuildBeatPrompt(BeatAck, c.opts.Bot, c.opts.Ask, c.steps, c.said, 0),
			ctx:    wCtx,
			cancel: wCancel,
		})
	}

	// Post ready ack once timing gate passes and main engine is still silent.
	if c.ack.phase == beatReady {
		if c.engineSpoke {
			c.ack.phase = beatDropped
			c.ack.text = ""
		} else if !c.waiting && elapsed >= c.cfg.AckMinDelay && (c.tools > 0 || (c.thinking && elapsed >= c.cfg.AckIdleDelay) || (c.work && elapsed >= c.cfg.AckSilentDelay)) {
			text := c.ack.text
			c.ack.phase = beatPosted
			c.ack.text = ""
			c.lastWordAt = now
			c.stepsAtLastWord = len(c.steps)
			c.said = append(c.said, text)
			seg := c.nextSeg
			c.nextSeg--
			toPost = append(toPost, postAction{kind: BeatAck, text: text, seg: seg})
		}
	}

	// Milestone updates for long quiet runs actively invoking tools.
	if c.ack.phase == beatPosted || c.ack.phase == beatDropped {
		if c.milestone.phase == beatPosted || c.milestone.phase == beatDropped {
			c.milestone.phase = beatIdle
			c.milestone.text = ""
			c.milestone.cancel = nil
		}
		lastWord := c.startedAt
		if c.lastWordAt.After(lastWord) {
			lastWord = c.lastWordAt
		}
		if c.engineTextAt.After(lastWord) {
			lastWord = c.engineTextAt
		}
		quietFor := now.Sub(lastWord)
		if c.milestone.phase == beatIdle &&
			c.milestonesPosted < c.cfg.MaxMilestones &&
			!c.waiting &&
			quietFor >= c.cfg.MilestoneQuietDelay &&
			len(c.steps)-c.stepsAtLastWord >= 2 {
			mins := int(math.Max(1, math.Round(elapsed.Minutes())))
			wCtx, wCancel := context.WithTimeout(c.parentCtx, c.cfg.WriteTimeout)
			c.milestone.phase = beatWriting
			c.milestone.cancel = wCancel
			c.milestonesPosted++
			toWrite = append(toWrite, writeAction{
				kind:   BeatMilestone,
				prompt: BuildBeatPrompt(BeatMilestone, c.opts.Bot, c.opts.Ask, c.steps[c.stepsAtLastWord:], c.said, mins),
				ctx:    wCtx,
				cancel: wCancel,
			})
		}
		if c.milestone.phase == beatReady {
			if c.waiting || now.Sub(c.engineTextAt) < c.cfg.MilestoneQuietDelay/2 && !c.engineTextAt.IsZero() {
				if !c.waiting {
					c.milestone.phase = beatDropped
					c.milestone.text = ""
				}
			} else {
				text := c.milestone.text
				c.milestone.phase = beatPosted
				c.milestone.text = ""
				c.lastWordAt = now
				c.stepsAtLastWord = len(c.steps)
				c.said = append(c.said, text)
				seg := c.nextSeg
				c.nextSeg--
				toPost = append(toPost, postAction{kind: BeatMilestone, text: text, seg: seg})
			}
		}
	}
	c.mu.Unlock()

	for _, w := range toWrite {
		w := w
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()
			defer w.cancel()
			raw, err := c.opts.Writer.WriteTurnBeat(w.ctx, BeatWriteRequest{
				Bot:     c.opts.Bot,
				RunID:   c.opts.RunID,
				Driver:  c.opts.Driver,
				Account: c.opts.Account,
				Cwd:     c.opts.Cwd,
				Prompt:  w.prompt,
				Kind:    w.kind,
			})

			c.mu.Lock()
			slot := &c.ack
			if w.kind == BeatMilestone {
				slot = &c.milestone
			}
			if c.stopped || slot.phase != beatWriting {
				c.mu.Unlock()
				return
			}
			slot.cancel = nil
			if err != nil {
				// If the fast writer failed on an ack while tools are actively running and the engine is silent,
				// fall back cleanly to a short rotated general ack.
				if w.kind == BeatAck && !c.engineSpoke && c.tools > 0 {
					slot.text = PickGeneralAck(c.opts.RecentAcks, int(c.now().UnixNano()))
					slot.phase = beatReady
				} else {
					slot.phase = beatDropped
				}
				c.mu.Unlock()
				c.tick()
				return
			}
			text, isGeneral, ok := CleanBeatLine(w.kind, raw, c.opts.Ask)
			if !ok {
				slot.phase = beatDropped
				c.mu.Unlock()
				return
			}
			if isGeneral {
				text = PickGeneralAck(c.opts.RecentAcks, int(c.now().UnixNano()))
			}
			if text == "" {
				slot.phase = beatDropped
				c.mu.Unlock()
				return
			}
			slot.text = text
			slot.phase = beatReady
			c.mu.Unlock()
			c.tick()
		}()
	}

	for _, p := range toPost {
		c.opts.OnPost(p.kind, p.text, p.seg)
	}
}

func (e *Engine) recordBotBeat(botID string, isAck bool, text string) {
	if e == nil || botID == "" || strings.TrimSpace(text) == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lastBeats == nil {
		e.lastBeats = make(map[string][]string)
	}
	list := append(e.lastBeats[botID], text)
	if len(list) > 6 {
		list = list[len(list)-6:]
	}
	e.lastBeats[botID] = list

	if isAck {
		if e.recentAcks == nil {
			e.recentAcks = make(map[string][]string)
		}
		acks := append(e.recentAcks[botID], text)
		if len(acks) > beatAckMemory {
			acks = acks[len(acks)-beatAckMemory:]
		}
		e.recentAcks[botID] = acks
	}
}

func (e *Engine) popLastBeats(botID string) []string {
	if e == nil || botID == "" {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	lines := e.lastBeats[botID]
	delete(e.lastBeats, botID)
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, len(lines))
	copy(out, lines)
	return out
}

func (e *Engine) recentBotAcks(botID string) []string {
	if e == nil || botID == "" {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	acks := e.recentAcks[botID]
	if len(acks) == 0 {
		return nil
	}
	out := make([]string, len(acks))
	copy(out, acks)
	return out
}
