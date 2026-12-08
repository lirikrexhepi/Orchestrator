package bots

import (
	"context"
	"fmt"
	"strings"
)

const maxRoomHandoffDepth = 3

func (e *Engine) CreateOrUpdateRoom(ctx context.Context, room BotRoom) (BotRoom, error) {
	now := e.now()
	room.Name = strings.TrimSpace(room.Name)
	if room.Name == "" {
		return BotRoom{}, fmt.Errorf("room name is required")
	}
	if room.ID == "" {
		room.ID = newID("room")
		room.CreatedAt = now
	} else if existing, ok, _ := e.store.GetRoom(ctx, room.ID); ok {
		room.CreatedAt = existing.CreatedAt
	} else if room.CreatedAt.IsZero() {
		room.CreatedAt = now
	}
	room.UpdatedAt = now
	if room.MemberBotIDs == nil {
		room.MemberBotIDs = []string{}
	}
	// Deduplicate member IDs cleanly.
	seen := make(map[string]struct{}, len(room.MemberBotIDs))
	deduped := make([]string, 0, len(room.MemberBotIDs))
	for _, id := range room.MemberBotIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		deduped = append(deduped, id)
	}
	room.MemberBotIDs = deduped
	if err := e.store.SaveRoom(ctx, room); err != nil {
		return BotRoom{}, err
	}
	e.notify()
	return room, nil
}

func (e *Engine) ListRooms(ctx context.Context) ([]BotRoom, error) {
	return e.store.ListRooms(ctx)
}

func (e *Engine) DeleteRoom(ctx context.Context, id string) error {
	if err := e.store.DeleteRoom(ctx, id); err != nil {
		return err
	}
	e.notify()
	return nil
}

func (e *Engine) ListRoomMessages(ctx context.Context, roomID string, limit int) ([]BotRoomMessage, error) {
	return e.store.ListRoomMessages(ctx, roomID, limit)
}

// PostRoomMessage appends a user message to a Multi-Bot Room and asynchronously dispatches
// targeted (@mentioned) or all enabled member bots, supporting chained @bot handoffs up to maxRoomHandoffDepth.
func (e *Engine) PostRoomMessage(ctx context.Context, roomID, text string) (BotRoomMessage, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return BotRoomMessage{}, fmt.Errorf("message text is required")
	}
	room, ok, err := e.store.GetRoom(ctx, roomID)
	if err != nil {
		return BotRoomMessage{}, err
	}
	if !ok {
		return BotRoomMessage{}, fmt.Errorf("room not found: %s", roomID)
	}

	now := e.now()
	userMsg := BotRoomMessage{
		ID:         newID("rmsg"),
		RoomID:     room.ID,
		SenderKind: "person",
		SenderID:   "person",
		SenderName: "You",
		Text:       e.redactSecrets(text),
		CreatedAt:  now,
	}
	if err := e.store.AppendRoomMessage(ctx, userMsg); err != nil {
		return BotRoomMessage{}, err
	}
	room.UpdatedAt = now
	_ = e.store.SaveRoom(ctx, room)
	e.notify()

	// Resolve member bots in room order.
	members := make([]Bot, 0, len(room.MemberBotIDs))
	for _, botID := range room.MemberBotIDs {
		if b, found, _ := e.store.GetBot(ctx, botID); found && b.Enabled {
			members = append(members, b)
		}
	}
	if len(members) == 0 {
		return userMsg, nil
	}

	targets := resolveRoomTargets(text, members)
	if len(targets) == 0 {
		targets = members
	}

	go e.runRoomDispatch(room, members, targets, 0)
	return userMsg, nil
}

func (e *Engine) runRoomDispatch(room BotRoom, members []Bot, targets []Bot, depth int) {
	if e == nil || e.runner == nil || depth > maxRoomHandoffDepth {
		return
	}
	ctx := context.Background()
	for _, bot := range targets {
		history, _ := e.store.ListRoomMessages(ctx, room.ID, 20)
		prompt := buildRoomTurnPrompt(room, bot, members, history)

		run, err := e.executeRoomBotTurn(ctx, bot, prompt)
		if err != nil {
			_ = e.store.AppendRoomMessage(ctx, BotRoomMessage{
				ID:         newID("rmsg"),
				RoomID:     room.ID,
				SenderKind: "system",
				SenderID:   bot.ID,
				SenderName: bot.Name,
				Text:       fmt.Sprintf("%s could not respond: %s", bot.Name, e.redactSecrets(err.Error())),
				CreatedAt:  e.now(),
			})
			e.notify()
			continue
		}

		replyText := strings.TrimSpace(run.Summary)
		if replyText == "" {
			replyText = "Done."
		}
		botMsg := BotRoomMessage{
			ID:         newID("rmsg"),
			RoomID:     room.ID,
			SenderKind: "bot",
			SenderID:   bot.ID,
			SenderName: bot.Name,
			Text:       e.redactSecrets(replyText),
			RunID:      run.ID,
			CreatedAt:  e.now(),
		}
		_ = e.store.AppendRoomMessage(ctx, botMsg)
		room.UpdatedAt = e.now()
		_ = e.store.SaveRoom(ctx, room)
		e.notify()

		// Bot-to-bot @handoff (exclude self, enforce maxRoomHandoffDepth).
		if depth < maxRoomHandoffDepth {
			handoffs := resolveRoomTargets(replyText, members)
			nextTargets := make([]Bot, 0, len(handoffs))
			for _, h := range handoffs {
				if h.ID != bot.ID {
					nextTargets = append(nextTargets, h)
				}
			}
			if len(nextTargets) > 0 {
				e.runRoomDispatch(room, members, nextTargets, depth+1)
			}
		}
	}
}

func (e *Engine) executeRoomBotTurn(ctx context.Context, bot Bot, prompt string) (BotRun, error) {
	run := BotRun{
		ID:             newID("run"),
		BotID:          bot.ID,
		Origin:         OriginPerson,
		Status:         StatusRunning,
		PromptSnapshot: prompt,
		CreatedAt:      e.now(),
	}
	started := e.now()
	run.StartedAt = &started

	workDir := bot.Cwd
	var memPath string
	if e.botsRoot != "" {
		_, wsDir, mp, err := EnsureBotHome(e.botsRoot, bot.ID)
		if err == nil {
			memPath = mp
			if bot.Kind == KindWorkspace || workDir == "" {
				workDir = wsDir
			}
		}
	}
	if bot.Kind == KindRepo && e.botsRoot != "" {
		if strings.TrimSpace(bot.Cwd) == "" {
			return BotRun{}, fmt.Errorf("repo bot requires a repository path")
		}
		wt, branch, err := CreateWorktree(ctx, bot.Cwd, e.botsRoot, bot, run.ID)
		if err != nil {
			return BotRun{}, fmt.Errorf("isolated worktree creation failed: %w", err)
		}
		run.WorktreePath = wt
		run.BranchName = branch
		workDir = wt
	}

	_ = e.store.SaveRun(ctx, run)
	threadID := "bot-" + run.ID
	e.registerThreadBot(threadID, bot.ID)
	defer e.unregisterThreadBot(threadID)

	resumeSessID := ""
	if bot.Kind != KindRepo && bot.SessionID != "" && strings.EqualFold(bot.SessionDriver, bot.Driver) {
		resumeSessID = bot.SessionID
	}

	runCtx, cancel := context.WithTimeout(ctx, e.maxRunDuration)
	defer cancel()

	res := e.runner.ExecuteBotRun(runCtx, RunRequest{
		Bot:             bot,
		RunID:           run.ID,
		Cwd:             workDir,
		MemoryPath:      memPath,
		Prompt:          prompt,
		ResumeSessionID: resumeSessID,
		Driver:          bot.Driver,
		Model:           bot.Model,
		MaxTurns:        bot.MaxTurnsPerRun,
		OnEvent: func(ev RunEvent) {
			ev.RunID = run.ID
			ev.BotID = bot.ID
			e.appendRunEvent(ev)
		},
	})
	e.flushTranscript(bot.ID, run.ID)

	finished := e.now()
	run.ThreadID = res.ThreadID
	run.Summary = e.redactSecrets(strings.TrimSpace(res.Summary))
	run.Artifacts = res.Artifacts
	if run.Artifacts == nil {
		run.Artifacts = []string{}
	}
	run.TurnCount = res.TurnCount
	run.TokensUsed = res.TokensUsed
	run.FinishedAt = &finished

	if res.Err != nil {
		run.Status = StatusFailed
		run.Outcome = "failed"
		run.ErrorText = e.redactSecrets(res.Err.Error())
		_ = e.store.SaveRun(ctx, run)
		return run, res.Err
	}
	run.Status = StatusCompleted
	run.Outcome = "done"
	_ = e.store.SaveRun(ctx, run)

	if bot.Kind != KindRepo {
		e.recordBotSessionUsage(ctx, bot, res.SessionID, bot.Driver, res.TokensUsed)
	}
	return run, nil
}

func resolveRoomTargets(text string, members []Bot) []Bot {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "@all") {
		return members
	}
	matched := make([]Bot, 0)
	seen := make(map[string]struct{})
	for _, m := range members {
		nameLower := strings.ToLower(strings.TrimSpace(m.Name))
		if nameLower == "" {
			continue
		}
		firstWord := strings.Fields(nameLower)[0]
		if strings.Contains(lower, "@"+nameLower) || (len(firstWord) >= 2 && strings.Contains(lower, "@"+firstWord)) {
			if _, ok := seen[m.ID]; !ok {
				seen[m.ID] = struct{}{}
				matched = append(matched, m)
			}
		}
	}
	return matched
}

func buildRoomTurnPrompt(room BotRoom, bot Bot, members []Bot, history []BotRoomMessage) string {
	names := make([]string, 0, len(members))
	for _, m := range members {
		names = append(names, m.Name)
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("You are %s participating in the shared Multi-Bot Room %q.\n", bot.Name, room.Name))
	sb.WriteString("Room members: " + strings.Join(names, ", ") + ".\n")
	sb.WriteString("Reply concisely directly to the room. To hand off to another bot in this room, mention them with @BotName.\n\n")
	sb.WriteString("<room_history>\n")
	for _, msg := range history {
		sb.WriteString(fmt.Sprintf("[%s]: %s\n", msg.SenderName, msg.Text))
	}
	sb.WriteString("</room_history>\n\nRespond as " + bot.Name + ":")
	return sb.String()
}
