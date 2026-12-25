package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"composer/internal/bots"
	"composer/internal/domain"
)

const (
	botRunsShown     = 30
	botMessagesShown = 80
	botBubblesPerRun = 4
	cachedBotRuns    = 400
	botPingInterval  = 800 * time.Millisecond
)

type BotHooks struct {
	Overview     func() (bots.Overview, error)
	Parked       func() []bots.ParkedInput
	Runs         func(botID string, limit int) ([]bots.BotRun, error)
	Transcript   func(runID string) []bots.RunEvent
	Send         func(botID, text string, files []bots.BotFileRef) (bots.BotRun, error)
	Respond      func(runID, requestID, decision string, answers []string) error
	Cancel       func(runID string) error
	SetEnabled   func(botID string, enabled bool) (bots.Bot, error)
	RoomMessages func(roomID string, limit int) ([]bots.BotRoomMessage, error)
	RoomRuns     func(roomID string, limit int) ([]bots.BotRun, error)
	RoomSend     func(roomID, text string, files []bots.BotFileRef) (bots.BotRoomMessage, error)
}

type BotView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Enabled   bool   `json:"enabled"`
	Status    string `json:"status"`
	LastDid   string `json:"lastDid,omitempty"`
	NeedsYou  string `json:"needsYou,omitempty"`
	LastRunAt int64  `json:"lastRunAt,omitempty"`
}

type BotRoomView struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Members   []string `json:"members"`
	UpdatedAt int64    `json:"updatedAt,omitempty"`
}

type BotListView struct {
	Paused bool          `json:"paused"`
	Bots   []BotView     `json:"bots"`
	Rooms  []BotRoomView `json:"rooms"`
}

type BotLine struct {
	ID      string            `json:"id"`
	From    string            `json:"from"`
	BotID   string            `json:"botId,omitempty"`
	Text    string            `json:"text"`
	Files   []bots.BotFileRef `json:"files,omitempty"`
	At      int64             `json:"at"`
	Pending bool              `json:"pending,omitempty"`
}

type BotChatView struct {
	Lines   []BotLine          `json:"lines"`
	Working []string           `json:"working"`
	Step    string             `json:"step,omitempty"`
	Asks    []bots.ParkedInput `json:"asks"`
}

type botLineCache struct {
	mu    sync.Mutex
	lines map[string][]BotLine
}

func (c *botLineCache) get(key string) ([]BotLine, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	lines, ok := c.lines[key]
	return lines, ok
}

func (c *botLineCache) put(key string, lines []BotLine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lines == nil || len(c.lines) >= cachedBotRuns {
		c.lines = make(map[string][]BotLine)
	}
	c.lines[key] = lines
}

func (s *Server) BotsChanged() {
	s.botsDirty.Store(true)
}

func (s *Server) handleBots(w http.ResponseWriter, _ *http.Request) {
	hooks := s.currentHooks().Bots
	if hooks.Overview == nil {
		writeJSON(w, http.StatusOK, BotListView{Bots: []BotView{}, Rooms: []BotRoomView{}})
		return
	}
	overview, err := hooks.Overview()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, botList(overview))
}

func botList(overview bots.Overview) BotListView {
	view := BotListView{Paused: overview.GlobalPaused, Bots: []BotView{}, Rooms: []BotRoomView{}}
	digest := make(map[string]bots.DigestRow, len(overview.Digest))
	for _, row := range overview.Digest {
		digest[row.BotID] = row
	}
	for _, bot := range overview.Bots {
		row := digest[bot.ID]
		view.Bots = append(view.Bots, BotView{
			ID: bot.ID, Name: bot.Name, Role: bot.Role, Icon: bot.Icon, Enabled: bot.Enabled, Status: row.Status,
			LastDid: clip(row.LastDid, 200), NeedsYou: clip(row.NeedsYou, 200), LastRunAt: millis(row.LastRunAt),
		})
	}
	sort.SliceStable(view.Bots, func(i, j int) bool { return view.Bots[i].LastRunAt > view.Bots[j].LastRunAt })
	for _, room := range overview.Rooms {
		members := room.MemberBotIDs
		if members == nil {
			members = []string{}
		}
		view.Rooms = append(view.Rooms, BotRoomView{ID: room.ID, Name: room.Name, Members: members, UpdatedAt: millis(&room.UpdatedAt)})
	}
	return view
}

func (s *Server) handleBotChat(w http.ResponseWriter, r *http.Request) {
	hooks := s.currentHooks().Bots
	botID, roomID := r.URL.Query().Get("bot"), r.URL.Query().Get("room")
	if hooks.Runs == nil || (botID == "") == (roomID == "") {
		writeError(w, http.StatusBadRequest, fmt.Errorf("bot or room required"))
		return
	}
	var view BotChatView
	var err error
	if roomID != "" {
		view, err = roomChat(hooks, roomID)
	} else {
		view, err = s.botChat(hooks, botID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) botChat(hooks BotHooks, botID string) (BotChatView, error) {
	runs, err := hooks.Runs(botID, botRunsShown)
	if err != nil {
		return BotChatView{}, err
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].CreatedAt.Before(runs[j].CreatedAt) })
	view := BotChatView{Lines: []BotLine{}, Working: []string{}, Asks: []bots.ParkedInput{}}
	active := map[string]bool{}
	var said []bots.BotRun
	for _, run := range runs {
		if run.Mode == bots.ModeWorker || cleanedUp(run) {
			continue
		}
		if run.Origin == bots.OriginPerson && !repeats(said, run) && (strings.TrimSpace(run.PromptSnapshot) != "" || len(run.Files) > 0) {
			view.Lines = append(view.Lines, BotLine{
				ID: run.ID + ":ask", From: "me", Text: strings.TrimSpace(run.PromptSnapshot), Files: run.Files,
				At: run.CreatedAt.UnixMilli(), Pending: run.Status == bots.StatusQueued,
			})
			said = append(said, run)
		}
		live := run.Status == bots.StatusRunning || run.Status == bots.StatusNeedsInput
		if live {
			active[run.ID] = true
			if run.Status == bots.StatusRunning {
				view.Working = []string{botID}
			}
			events := hooks.Transcript(run.ID)
			view.Step = lastStep(events)
			view.Lines = append(view.Lines, botLines(run, events)...)
			continue
		}
		key := fmt.Sprintf("%s:%s:%d", run.ID, run.Status, millis(run.FinishedAt))
		lines, ok := s.botRuns.get(key)
		if !ok {
			lines = botLines(run, hooks.Transcript(run.ID))
			s.botRuns.put(key, lines)
		}
		view.Lines = append(view.Lines, lines...)
	}
	view.Asks = asksFor(hooks, func(ask bots.ParkedInput) bool { return ask.BotID == botID })
	return view, nil
}

func roomChat(hooks BotHooks, roomID string) (BotChatView, error) {
	messages, err := hooks.RoomMessages(roomID, botMessagesShown)
	if err != nil {
		return BotChatView{}, err
	}
	view := BotChatView{Lines: []BotLine{}, Working: []string{}}
	for _, message := range messages {
		line := BotLine{ID: message.ID, From: "note", Text: message.Text, Files: message.Files, At: message.CreatedAt.UnixMilli()}
		switch message.SenderKind {
		case "person":
			line.From = "me"
		case "bot":
			line.From, line.BotID = "bot", message.SenderID
			for i, part := range bubbles(message.Text) {
				split := line
				split.ID, split.Text = fmt.Sprintf("%s:%d", line.ID, i), part
				if i > 0 {
					split.Files = nil
				}
				view.Lines = append(view.Lines, split)
			}
			continue
		}
		view.Lines = append(view.Lines, line)
	}
	runs, err := hooks.RoomRuns(roomID, botRunsShown)
	if err != nil {
		return BotChatView{}, err
	}
	active := map[string]bool{}
	for _, run := range runs {
		if run.Status == bots.StatusRunning || run.Status == bots.StatusNeedsInput {
			active[run.ID] = true
			if run.Status == bots.StatusRunning {
				view.Working = append(view.Working, run.BotID)
			}
		}
	}
	view.Asks = asksFor(hooks, func(ask bots.ParkedInput) bool { return active[ask.RunID] })
	return view, nil
}

func asksFor(hooks BotHooks, match func(bots.ParkedInput) bool) []bots.ParkedInput {
	out := []bots.ParkedInput{}
	if hooks.Parked == nil {
		return out
	}
	for _, ask := range hooks.Parked() {
		if match(ask) {
			out = append(out, ask)
		}
	}
	return out
}

func cleanedUp(run bots.BotRun) bool {
	return run.Status == bots.StatusCancelled && (run.Outcome == "deduplicated" || strings.HasPrefix(run.Summary, "Cleaned stacked"))
}

func repeats(earlier []bots.BotRun, run bots.BotRun) bool {
	if run.Mode == bots.ModeQuickReply {
		return false
	}
	for i := len(earlier) - 1; i >= 0 && i >= len(earlier)-6; i-- {
		prior := earlier[i]
		if prior.Mode == bots.ModeQuickReply && strings.TrimSpace(prior.PromptSnapshot) == strings.TrimSpace(run.PromptSnapshot) && len(prior.Files) == len(run.Files) {
			return true
		}
	}
	return false
}

func botLines(run bots.BotRun, events []bots.RunEvent) []BotLine {
	lines := []BotLine{}
	add := func(text string, at int64) {
		for _, part := range bubbles(text) {
			lines = append(lines, BotLine{ID: fmt.Sprintf("%s:%d", run.ID, len(lines)), From: "bot", BotID: run.BotID, Text: part, At: at})
		}
	}
	var text strings.Builder
	var at int64
	segment := 0
	flush := func() {
		add(text.String(), at)
		text.Reset()
		at = 0
	}
	for _, event := range events {
		switch event.Kind {
		case "tool_call":
			flush()
			segment = 0
		case "message":
			if event.Segment != 0 && segment != 0 && event.Segment != segment {
				flush()
			}
			if event.Segment != 0 {
				segment = event.Segment
			}
			if at == 0 {
				at = event.At
			}
			text.WriteString(event.Text)
		}
	}
	flush()
	if len(lines) > botBubblesPerRun {
		lines = lines[len(lines)-botBubblesPerRun:]
	}
	settled := run.Status == bots.StatusCompleted || run.Status == bots.StatusFailed || run.Status == bots.StatusCancelled
	if !settled {
		return lines
	}
	finished := millis(run.FinishedAt)
	if finished == 0 {
		finished = run.CreatedAt.UnixMilli()
	}
	if len(lines) == 0 && run.Summary != run.ErrorText {
		add(run.Summary, finished)
	}
	if run.Status == bots.StatusFailed && run.ErrorText != "" {
		lines = append(lines, BotLine{ID: run.ID + ":error", From: "error", BotID: run.BotID, Text: clip(run.ErrorText, 400), At: finished})
	}
	return lines
}

var (
	botRule    = regexp.MustCompile(`\r?\n\s*---\s*\r?\n`)
	botBlocks  = regexp.MustCompile("(?m)```|^#{1,6}\\s|^\\s*\\|.+\\|\\s*$|^\\s*[-*+]\\s+|^\\s*\\d+[.)]\\s+")
	botPass    = regexp.MustCompile(`(?im)^\s*\(pass\)\s*$`)
	blankLines = regexp.MustCompile(`\r?\n\s*\r?\n`)
)

func bubbles(text string) []string {
	text = strings.TrimSpace(botPass.ReplaceAllString(strings.ReplaceAll(text, "[QUEUE_FOLLOWUP]", ""), ""))
	if text == "" {
		return nil
	}
	if !strings.Contains(text, "```") {
		if parts := nonEmpty(botRule.Split(text, -1)); len(parts) > 1 {
			return parts
		}
	}
	if botBlocks.MatchString(text) {
		return []string{text}
	}
	if parts := nonEmpty(blankLines.Split(text, -1)); len(parts) > 1 && len(parts) <= 5 {
		return parts
	}
	return []string{text}
}

func nonEmpty(parts []string) []string {
	out := parts[:0:0]
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func lastStep(events []bots.RunEvent) string {
	for i := len(events) - 1; i >= 0; i-- {
		switch events[i].Kind {
		case "tool_call":
			return clip(strings.TrimSpace(events[i].ToolName+" "+events[i].ToolTarget), 120)
		case "status":
			return clip(events[i].Text, 120)
		case "message":
			return ""
		}
	}
	return ""
}

func millis(at *time.Time) int64 {
	if at == nil || at.Year() < 2000 {
		return 0
	}
	return at.UnixMilli()
}

type botRequest struct {
	Bot       string           `json:"bot"`
	Room      string           `json:"room"`
	Text      string           `json:"text"`
	Files     []domain.FileRef `json:"files"`
	RunID     string           `json:"runId"`
	RequestID string           `json:"requestId"`
	Decision  string           `json:"decision"`
	Answers   []string         `json:"answers"`
	Enabled   bool             `json:"enabled"`
}

func (s *Server) handleBotAction(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, fmt.Errorf("POST required"))
		return
	}
	var body botRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	hooks := s.currentHooks().Bots
	if hooks.Send == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("bots are not available"))
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/bots/")
	if err := runBotAction(r.Context(), hooks, action, body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func runBotAction(_ context.Context, hooks BotHooks, action string, body botRequest) error {
	switch action {
	case "send":
		files := make([]bots.BotFileRef, 0, len(body.Files))
		for _, file := range body.Files {
			files = append(files, bots.BotFileRef{Path: file.Path, Mime: file.MIME})
		}
		if body.Room != "" {
			_, err := hooks.RoomSend(body.Room, body.Text, files)
			return err
		}
		_, err := hooks.Send(body.Bot, body.Text, files)
		return err
	case "respond":
		if body.RunID == "" || body.RequestID == "" {
			return fmt.Errorf("runId and requestId required")
		}
		return hooks.Respond(body.RunID, body.RequestID, body.Decision, body.Answers)
	case "enabled":
		_, err := hooks.SetEnabled(body.Bot, body.Enabled)
		return err
	case "stop":
		var runs []bots.BotRun
		var err error
		if body.Room != "" {
			runs, err = hooks.RoomRuns(body.Room, botRunsShown)
		} else {
			runs, err = hooks.Runs(body.Bot, botRunsShown)
		}
		if err != nil {
			return err
		}
		for _, run := range runs {
			if run.Status == bots.StatusRunning || run.Status == bots.StatusNeedsInput {
				if err := hooks.Cancel(run.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return fmt.Errorf("unknown bot action %q", action)
}
