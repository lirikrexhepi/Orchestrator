package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"composer/internal/bots"
	"composer/internal/domain"
	"composer/internal/history"
	"composer/internal/mcp"
	"composer/internal/peers"
	"composer/internal/provider"
	"composer/internal/remote"
	"composer/internal/session"
)

type appMCPBackend struct {
	app *App
}

func (b *appMCPBackend) ListProviders(ctx context.Context) ([]mcp.ProviderInfo, error) {
	return b.ListProvidersForScope(ctx, mcp.CallerScope{})
}

func (b *appMCPBackend) ListProvidersForScope(ctx context.Context, scope mcp.CallerScope) ([]mcp.ProviderInfo, error) {
	if b.app == nil || b.app.registry == nil {
		return []mcp.ProviderInfo{}, nil
	}
	snapshots := b.app.registry.Snapshots()
	var out []mcp.ProviderInfo
	for _, s := range snapshots {
		if s.Availability != domain.AvailabilityReady {
			continue
		}
		account := b.resolveAccountForScope(scope.ThreadID, s.Driver, scope.Cwd)
		domainModels := b.accountModelsForSnapshot(s, account)
		var models []string
		for _, m := range domainModels {
			id := strings.TrimSpace(m.ID)
			if id != "" {
				models = append(models, id)
			}
		}
		if len(models) == 0 {
			continue
		}
		out = append(out, mcp.ProviderInfo{
			Driver: string(s.Driver),
			Models: models,
		})
	}
	if out == nil {
		out = []mcp.ProviderInfo{}
	}
	return out, nil
}

func (b *appMCPBackend) accountModelsForSnapshot(s domain.ProviderSnapshot, account string) []domain.Model {
	if s.Driver != domain.DriverAntigravity {
		return s.Models
	}
	if accModels, err := b.app.GetAccountModels(string(s.Driver), account); err == nil && len(accModels) > 0 {
		return accModels
	}
	if account != domain.DefaultAccountID {
		return nil
	}
	return s.Models
}

func (b *appMCPBackend) resolveAccountForScope(callerThreadID string, driver domain.DriverKind, cwd string) string {
	if b.app == nil {
		return domain.DefaultAccountID
	}
	if callerThreadID != "" {
		if b.app.manager != nil {
			if live, ok := b.app.manager.ThreadSession(callerThreadID); ok && live.Driver == driver && live.Account != "" {
				return domain.NormalizeAccount(live.Account)
			}
		}
		if b.app.workspaces != nil {
			if task, ok := b.app.workspaces.TaskByThread(callerThreadID); ok && task.Driver == driver && task.Account != "" {
				return domain.NormalizeAccount(task.Account)
			}
		}
	}
	if b.app.manager != nil {
		if resolved, err := b.app.manager.ResolveAccount(driver, cwd, ""); err == nil && resolved != "" {
			return resolved
		}
	}
	return domain.DefaultAccountID
}

func (b *appMCPBackend) resolveTaskSummary(t domain.Task) (mcp.ThreadSummary, int64) {
	status := string(t.State)
	if b.app != nil && b.app.manager != nil {
		if b.app.manager.TurnInProgress(t.ThreadID) {
			status = "running"
		} else if b.app.manager.HasSession(t.ThreadID) {
			status = "idle"
		}
	}
	perm := t.Permission
	if perm == "" {
		perm = domain.PermissionDefault
	}
	driver := string(t.Driver)
	model := t.Model
	cwd := t.Cwd
	if b.app != nil && b.app.manager != nil {
		if live, ok := b.app.manager.ThreadSession(t.ThreadID); ok {
			if live.Driver != "" {
				driver = string(live.Driver)
			}
			if live.Model != "" {
				model = live.Model
			}
			if live.Cwd != "" {
				cwd = live.Cwd
			}
		}
	}
	updatedAt := t.UpdatedAt
	if updatedAt == 0 {
		updatedAt = t.CreatedAt
	}
	return mcp.ThreadSummary{
		ThreadID:   t.ThreadID,
		Title:      t.Title,
		Driver:     driver,
		Model:      model,
		Cwd:        cwd,
		Status:     status,
		Permission: perm,
	}, updatedAt
}

func (b *appMCPBackend) ListThreads(ctx context.Context, limit int) ([]mcp.ThreadSummary, error) {
	if b.app == nil || b.app.workspaces == nil {
		return []mcp.ThreadSummary{}, nil
	}
	tasks := b.app.workspaces.AllTasks()
	sort.Slice(tasks, func(i, j int) bool {
		ti := tasks[i].UpdatedAt
		if ti == 0 {
			ti = tasks[i].CreatedAt
		}
		tj := tasks[j].UpdatedAt
		if tj == 0 {
			tj = tasks[j].CreatedAt
		}
		return ti > tj
	})
	if limit > 0 && len(tasks) > limit {
		tasks = tasks[:limit]
	}
	out := make([]mcp.ThreadSummary, 0, len(tasks))
	for _, t := range tasks {
		summary, _ := b.resolveTaskSummary(t)
		out = append(out, summary)
	}
	return out, nil
}

func (b *appMCPBackend) SearchThreads(ctx context.Context, query string, cwd string, limit int) ([]mcp.ThreadSearchMatch, error) {
	if b.app == nil {
		return []mcp.ThreadSearchMatch{}, nil
	}
	q, ok := history.NewSearchQuery(query)
	if !ok {
		return []mcp.ThreadSearchMatch{}, nil
	}
	if limit <= 0 {
		limit = 15
	}
	cwdLower := strings.ToLower(strings.TrimSpace(cwd))
	merged := make(map[string]mcp.ThreadSearchMatch)

	if b.app.historyStore != nil {
		if hits, err := b.app.historyStore.Search(query, cwd, limit*2); err == nil {
			for _, h := range hits {
				merged[h.ThreadID] = mcp.ThreadSearchMatch{
					ThreadID:  h.ThreadID,
					Title:     h.Title,
					Driver:    string(h.Driver),
					Model:     h.Model,
					Cwd:       h.Cwd,
					Status:    string(h.State),
					UpdatedAt: h.UpdatedAt,
					Snippets:  h.Snippets,
				}
			}
		}
	}

	if b.app.workspaces != nil {
		for _, t := range b.app.workspaces.AllTasks() {
			summary, updatedAt := b.resolveTaskSummary(t)
			if cwdLower != "" && !strings.Contains(strings.ToLower(summary.Cwd), cwdLower) {
				delete(merged, t.ThreadID)
				continue
			}

			var liveEvents []domain.RuntimeEvent
			if b.app.manager != nil {
				liveEvents = b.app.manager.History(t.ThreadID)
			}

			acc := q.NewCollector()
			acc.AddText("title", summary.Title)
			acc.AddText("cwd", summary.Cwd)
			acc.AddText("user", t.Prompt)
			acc.AddEvents(liveEvents)

			if acc.Matches() {
				snippets := acc.TopSnippets(3)
				if existing, hasDisk := merged[t.ThreadID]; hasDisk && len(snippets) == 0 {
					snippets = existing.Snippets
				}
				merged[t.ThreadID] = mcp.ThreadSearchMatch{
					ThreadID:  t.ThreadID,
					Title:     summary.Title,
					Driver:    summary.Driver,
					Model:     summary.Model,
					Cwd:       summary.Cwd,
					Status:    summary.Status,
					UpdatedAt: updatedAt,
					Snippets:  snippets,
				}
			} else if existing, hasDisk := merged[t.ThreadID]; hasDisk {
				// Persisted transcript matched on disk; enrich with live status/model/cwd.
				existing.Title = summary.Title
				existing.Driver = summary.Driver
				existing.Model = summary.Model
				existing.Cwd = summary.Cwd
				existing.Status = summary.Status
				if updatedAt > existing.UpdatedAt {
					existing.UpdatedAt = updatedAt
				}
				merged[t.ThreadID] = existing
			}
		}
	}

	out := make([]mcp.ThreadSearchMatch, 0, len(merged))
	for _, m := range merged {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].ThreadID < out[j].ThreadID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (b *appMCPBackend) GetThread(ctx context.Context, threadID string) (mcp.ThreadSummary, bool, error) {
	if b.app == nil || b.app.workspaces == nil {
		return mcp.ThreadSummary{}, false, nil
	}
	task, ok := b.app.workspaces.TaskByThread(threadID)
	if !ok || task == nil {
		return mcp.ThreadSummary{}, false, nil
	}
	summary, _ := b.resolveTaskSummary(*task)
	return summary, true, nil
}

func (b *appMCPBackend) DelegateTask(ctx context.Context, req mcp.DelegateRequest) (mcp.DelegateResult, error) {
	cwd, err := b.app.requireCwd(req.Cwd)
	if err != nil {
		return mcp.DelegateResult{}, err
	}

	driver := req.Driver
	model := req.Model
	account := b.resolveAccountForScope(req.CallerThreadID, driver, cwd)

	// If called by a bot with configured subagent routing (model / driver / ordered account priority),
	// apply those preferences so orchestrating bots can route child work to specific models and drain
	// secondary accounts before touching the primary account.
	if b.app != nil && b.app.bots != nil && req.CallerThreadID != "" {
		if bot, isBot := b.app.bots.BotForThread(req.CallerThreadID); isBot {
			if subDrv := strings.TrimSpace(bot.SubagentDriver); subDrv != "" && (driver == "" || strings.EqualFold(string(driver), bot.Driver)) {
				driver = domain.DriverKind(subDrv)
			}
			if subMdl := strings.TrimSpace(bot.SubagentModel); subMdl != "" && (model == "" || strings.EqualFold(string(driver), bot.Driver) || strings.EqualFold(string(driver), bot.SubagentDriver)) {
				model = subMdl
			}
			if len(bot.SubagentAccounts) > 0 {
				if chosenAcc, _ := b.app.bots.SelectOrderedAccountForDriver(string(driver), bot.SubagentAccounts); chosenAcc != "" {
					account = chosenAcc
				}
			} else if account == domain.DefaultAccountID || account == "" {
				account = b.resolveAccountForScope(req.CallerThreadID, driver, cwd)
			}
		}
	}

	if err := b.app.ensureDriverReadyLocally(driver); err != nil {
		return mcp.DelegateResult{}, err
	}

	if model == "" && b.app.registry != nil {
		for _, s := range b.app.registry.Snapshots() {
			if s.Driver == driver && s.Availability == domain.AvailabilityReady {
				if def, ok := s.Settings.AccountDefaults[account]; ok && def.Model != "" {
					model = def.Model
				} else if s.Settings.Model != "" && (driver != domain.DriverAntigravity || account == domain.DefaultAccountID) {
					model = s.Settings.Model
				} else {
					candidateModels := b.accountModelsForSnapshot(s, account)
					for _, m := range candidateModels {
						if m.Default {
							model = m.ID
							break
						}
					}
					if model == "" && len(candidateModels) > 0 {
						model = candidateModels[0].ID
					}
				}
				break
			}
		}
	}

	var preamble string
	if mem := b.app.projectMemory(cwd); mem != "" {
		preamble = "Project context (long-lived, applies to all work here):\n" + mem
	}

	perm := req.Permission
	if perm == "" {
		perm = domain.PermissionDefault
	}

	childThreadID := b.app.spawner.NextThreadID()

	request := session.SpawnRequest{
		ThreadID:       childThreadID,
		Title:          req.Title,
		Prompt:         req.Prompt,
		Driver:         driver,
		Account:        account,
		Model:          model,
		Cwd:            cwd,
		Permission:     perm,
		IsSubagent:     true,
		Subagent:       true,
		ParentThreadID: req.CallerThreadID,
		Hidden:         true,
		Preamble:       preamble,
	}

	opts := session.SpawnOptions{
		Driver:         driver,
		Account:        account,
		Model:          model,
		Cwd:            cwd,
		UseWorktree:    req.UseWorktree,
		Permission:     perm,
		Subagent:       true,
		ParentThreadID: req.CallerThreadID,
		Hidden:         true,
	}

	var cancelBridge chan struct{}
	if req.CallerThreadID != "" && b.app.manager != nil {
		events, unsubscribe := b.app.manager.Bus().Subscribe()
		cancelBridge = make(chan struct{})
		go b.bridgeChildEvents(req.CallerThreadID, childThreadID, events, unsubscribe, cancelBridge)
	}

	res, err := b.app.spawner.Spawn(ctx, []session.SpawnRequest{request}, opts)
	if err != nil {
		if cancelBridge != nil {
			close(cancelBridge)
		}
		return mcp.DelegateResult{}, err
	}
	if len(res.Tasks) == 0 {
		if cancelBridge != nil {
			close(cancelBridge)
		}
		return mcp.DelegateResult{}, fmt.Errorf("no task was spawned")
	}

	task := res.Tasks[0]
	branch := ""
	taskCwd := cwd
	if task.Worktree != nil {
		branch = task.Worktree.Branch
		if task.Worktree.Path != "" {
			taskCwd = task.Worktree.Path
		}
	}

	if b.app.sessionService != nil {
		_ = b.app.sessionService.CreateSession(ctx, task.ThreadID, task.Title, task.Dir(taskCwd), string(task.Driver), task.Model, branch)
	}

	statusStr := "running"
	if task.State == domain.TaskComplete || task.State == domain.TaskFailed {
		statusStr = string(task.State)
	}

	return mcp.DelegateResult{
		ThreadID: task.ThreadID,
		Title:    task.Title,
		Driver:   string(task.Driver),
		Model:    task.Model,
		Cwd:      taskCwd,
		Branch:   branch,
		Status:   statusStr,
	}, nil
}

const subagentTextFlushInterval = 150 * time.Millisecond

func (b *appMCPBackend) bridgeChildEvents(parentThreadID, childThreadID string, events <-chan domain.RuntimeEvent, unsubscribe func(), cancel <-chan struct{}) {
	defer unsubscribe()
	if b.app == nil || b.app.manager == nil {
		return
	}

	var lastAssistantText string
	deltaTexts := make(map[string]string)
	dirtyItems := make(map[string]int64)
	var dirtyOrder []string

	ticker := time.NewTicker(subagentTextFlushInterval)
	defer ticker.Stop()

	flushText := func() {
		if len(dirtyOrder) == 0 {
			return
		}
		for _, itemID := range dirtyOrder {
			at, ok := dirtyItems[itemID]
			if !ok {
				continue
			}
			text := deltaTexts[itemID]
			if text == "" {
				continue
			}
			b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
				Kind:         domain.EventSubagentMessage,
				ThreadID:     parentThreadID,
				ParentToolID: childThreadID,
				ItemID:       itemID,
				Text:         text,
				At:           at,
			})
		}
		clear(dirtyItems)
		dirtyOrder = dirtyOrder[:0]
	}

	turnStart := time.Now()
	turnActive := true

	for {
		select {
		case <-cancel:
			return
		case <-ticker.C:
			flushText()
		case event, ok := <-events:
			if !ok {
				flushText()
				return
			}
			if event.ThreadID != childThreadID {
				continue
			}

			switch event.Kind {
			case domain.EventTurnStarted:
				turnStart = time.Now()
				lastAssistantText = ""
				turnActive = true

			case domain.EventAgentMessage:
				if event.Text != "" {
					itemID := event.ItemID
					if itemID == "" {
						itemID = event.TurnID + "-msg"
					}
					if event.Delta {
						deltaTexts[itemID] += event.Text
					} else {
						deltaTexts[itemID] = event.Text
					}
					lastAssistantText = deltaTexts[itemID]
					if _, exists := dirtyItems[itemID]; !exists {
						dirtyOrder = append(dirtyOrder, itemID)
					}
					dirtyItems[itemID] = event.At
					if !event.Delta {
						flushText()
					}
				}

			case domain.EventToolCall:
				flushText()
				if event.Tool != nil {
					b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
						Kind:         domain.EventSubagentToolCall,
						ThreadID:     parentThreadID,
						ParentToolID: childThreadID,
						Tool:         event.Tool,
						At:           event.At,
					})
				}

			case domain.EventToolResult:
				flushText()
				if event.Tool != nil {
					b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
						Kind:         domain.EventSubagentToolDone,
						ThreadID:     parentThreadID,
						ParentToolID: childThreadID,
						Tool:         event.Tool,
						At:           event.At,
					})
				}

			case domain.EventTurnCompleted:
				flushText()
				turnActive = false
				dur := time.Since(turnStart).Milliseconds()
				finalOutput := strings.TrimSpace(lastAssistantText)
				b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
					Kind:         domain.EventToolResult,
					ThreadID:     parentThreadID,
					ParentToolID: childThreadID,
					Tool: &domain.ToolCall{
						ID:         childThreadID,
						Status:     domain.ToolCompleted,
						Output:     finalOutput,
						DurationMs: dur,
					},
					At: time.Now().UnixMilli(),
				})

			case domain.EventTurnFailed:
				flushText()
				turnActive = false
				dur := time.Since(turnStart).Milliseconds()
				errText := event.Error
				if errText == "" {
					errText = "Turn failed"
				}
				b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
					Kind:         domain.EventToolResult,
					ThreadID:     parentThreadID,
					ParentToolID: childThreadID,
					Tool: &domain.ToolCall{
						ID:         childThreadID,
						Status:     domain.ToolFailed,
						Output:     errText,
						DurationMs: dur,
					},
					At: time.Now().UnixMilli(),
				})

			case domain.EventSessionStopped:
				flushText()
				if turnActive {
					turnActive = false
					dur := time.Since(turnStart).Milliseconds()
					b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
						Kind:         domain.EventToolResult,
						ThreadID:     parentThreadID,
						ParentToolID: childThreadID,
						Tool: &domain.ToolCall{
							ID:         childThreadID,
							Status:     domain.ToolFailed,
							Output:     "Session stopped",
							DurationMs: dur,
						},
						At: time.Now().UnixMilli(),
					})
				}
				return
			}
		}
	}
}

func (b *appMCPBackend) ReadThread(ctx context.Context, threadID string, view string, limit int, maxChars int) (mcp.ThreadReadResult, error) {
	summary, found, err := b.GetThread(ctx, threadID)
	if err != nil {
		return mcp.ThreadReadResult{}, err
	}
	if !found {
		summary = mcp.ThreadSummary{ThreadID: threadID}
	}

	var events []domain.RuntimeEvent
	if b.app.manager != nil {
		events = b.app.manager.History(threadID)
	}
	if len(events) == 0 && b.app.historyStore != nil && b.app.workspaces != nil {
		if task, ok := b.app.workspaces.TaskByThread(threadID); ok && task.WorkspaceID != "" {
			if sess, err := b.app.historyStore.Load(task.WorkspaceID); err == nil {
				events = sess.Transcripts[threadID]
			}
		}
	}

	items := collapseAndFilterEvents(events, view)
	if limit > 0 && len(items) > limit {
		items = items[len(items)-limit:]
	}
	for i := range items {
		items[i].Index = i
	}

	res := mcp.ThreadReadResult{
		Thread: summary,
		Items:  items,
	}
	if maxChars > 0 {
		mcp.TrimThreadReadResult(&res, maxChars)
	}
	return res, nil
}

func collapseAndFilterEvents(events []domain.RuntimeEvent, view string) []mcp.ThreadReadItem {
	var items []mcp.ThreadReadItem
	toolIndex := make(map[string]int)

	for _, ev := range events {
		switch ev.Kind {
		case domain.EventUserMessage:
			items = append(items, mcp.ThreadReadItem{
				Kind: "user",
				Text: ev.Text,
			})

		case domain.EventAgentMessage:
			n := len(items)
			if n > 0 && items[n-1].Kind == "assistant" {
				items[n-1].Text += ev.Text
			} else {
				items = append(items, mcp.ThreadReadItem{
					Kind: "assistant",
					Text: ev.Text,
				})
			}

		case domain.EventTurnFailed, domain.EventDiagnostic:
			text := ev.Error
			if text == "" {
				text = ev.Text
			}
			if text != "" {
				items = append(items, mcp.ThreadReadItem{
					Kind: "error",
					Text: text,
				})
			}

		case domain.EventToolCall, domain.EventToolResult:
			if view != "activity" || ev.Tool == nil {
				continue
			}
			snippet := ev.Tool.Output
			if snippet == "" && len(ev.Tool.Input) > 0 {
				if b, err := json.Marshal(ev.Tool.Input); err == nil {
					snippet = string(b)
				}
			}
			if snippet == "" {
				snippet = ev.Text
			}
			snippet = truncateSnippet(snippet, 300)

			status := string(ev.Tool.Status)
			if status == "" {
				if ev.Kind == domain.EventToolResult {
					status = "completed"
				} else {
					status = "pending"
				}
			}

			if ev.Tool.ID != "" {
				if idx, exists := toolIndex[ev.Tool.ID]; exists {
					if status != "" {
						items[idx].Status = status
					}
					if snippet != "" {
						items[idx].Text = snippet
					}
					if ev.Tool.Target != "" && items[idx].Target == "" {
						items[idx].Target = ev.Tool.Target
					}
					continue
				}
				toolIndex[ev.Tool.ID] = len(items)
			}

			items = append(items, mcp.ThreadReadItem{
				Kind:   "tool",
				Tool:   ev.Tool.Name,
				Target: ev.Tool.Target,
				Status: status,
				Text:   snippet,
			})
		}
	}

	if items == nil {
		items = []mcp.ThreadReadItem{}
	}
	return items
}

func truncateSnippet(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > maxLen {
		return string(runes[:maxLen]) + "..."
	}
	return s
}

func (b *appMCPBackend) SendToThread(ctx context.Context, callerThreadID, targetThreadID, message string) error {
	text := message
	if b.app != nil && b.app.bots != nil {
		if tc, ok := b.app.bots.ThreadContextFor(callerThreadID); ok && tc.BotName != "" {
			text = fmt.Sprintf("[From %s]\n%s", tc.BotName, message)
		}
	}
	turnID := fmt.Sprintf("%s-turn-%d", targetThreadID, time.Now().UnixMilli())
	return b.app.SendTurn(domain.SendTurnInput{
		ThreadID: targetThreadID,
		TurnID:   turnID,
		Text:     text,
	})
}

func (b *appMCPBackend) StopThread(ctx context.Context, callerThreadID, targetThreadID string, interruptOnly bool) error {
	if b.app != nil && b.app.bots != nil && b.app.manager != nil {
		if tc, ok := b.app.bots.ThreadContextFor(callerThreadID); ok && tc.BotName != "" {
			b.app.manager.Bus().Publish(domain.RuntimeEvent{
				Kind:     domain.EventNotice,
				ThreadID: targetThreadID,
				Text:     fmt.Sprintf("Stopped by %s", tc.BotName),
				At:       time.Now().UnixMilli(),
			})
		}
	}
	if interruptOnly {
		return b.app.InterruptTurn(targetThreadID)
	}
	return b.app.OrchestratorStopAgent(targetThreadID)
}

func (b *appMCPBackend) RequestSecret(ctx context.Context, callerThreadID string, req mcp.SecretRequestInput) (mcp.SecretRequestResult, error) {
	if b.app == nil || b.app.secrets == nil {
		return mcp.SecretRequestResult{}, fmt.Errorf("secret broker unavailable")
	}
	return b.app.secrets.Request(ctx, callerThreadID, req)
}

// --- BotBackend implementation for unified caller-scoped /mcp bot tools ---

func (b *appMCPBackend) ListBotPeers(ctx context.Context, scope mcp.CallerScope) ([]mcp.BotPeerInfo, error) {
	if b.app == nil || b.app.bots == nil {
		return []mcp.BotPeerInfo{}, nil
	}
	ov, err := b.app.bots.Overview(ctx)
	if err != nil {
		return nil, err
	}
	statusByID := make(map[string]string, len(ov.Digest))
	for _, row := range ov.Digest {
		statusByID[row.BotID] = row.Status
	}
	peers := make([]mcp.BotPeerInfo, 0, len(ov.Bots))
	for _, bot := range ov.Bots {
		st := statusByID[bot.ID]
		if st == "" {
			if bot.Enabled {
				st = "idle"
			} else {
				st = "paused"
			}
		}
		peers = append(peers, mcp.BotPeerInfo{
			BotID:       bot.ID,
			Name:        bot.Name,
			Description: bot.Description,
			Kind:        string(bot.Kind),
			Cwd:         bot.Cwd,
			ScopePaths:  bot.ScopePaths,
			Status:      st,
			You:         bot.ID == scope.BotID,
		})
	}
	return peers, nil
}

func (b *appMCPBackend) DelegateToBot(ctx context.Context, scope mcp.CallerScope, targetBotID, brief string) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	return b.app.bots.DelegateToBot(ctx, scope.ThreadID, targetBotID, brief)
}

func (b *appMCPBackend) SpawnBotTasks(ctx context.Context, scope mcp.CallerScope, tasks []mcp.BotWorkerTaskSpec) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	specs := make([]bots.WorkerTaskSpec, 0, len(tasks))
	for _, t := range tasks {
		specs = append(specs, bots.WorkerTaskSpec{
			Title:  t.Title,
			Prompt: t.Prompt,
			Cwd:    t.Cwd,
			Driver: t.Driver,
			Model:  t.Model,
		})
	}
	runs, err := b.app.bots.SpawnWorkerTasks(ctx, scope.ThreadID, specs)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"status": "started",
		"count":  len(runs),
		"tasks":  runs,
		"note":   "Tasks are running in parallel isolated git worktrees. Tell the user concisely what you started and end your turn.",
	}, nil
}

func (b *appMCPBackend) ListBotTasks(ctx context.Context, scope mcp.CallerScope) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return map[string]any{"runs": []bots.BotRun{}, "delegations": []bots.BotDelegation{}}, nil
	}
	runs, _ := b.app.bots.ListRuns(ctx, scope.BotID, 20)
	dels, _ := b.app.bots.ListDelegations(ctx, scope.BotID, 20)
	return map[string]any{
		"runs":        runs,
		"delegations": dels,
	}, nil
}

func (b *appMCPBackend) ExecBotCommandWithSecrets(ctx context.Context, scope mcp.CallerScope, command, cwd string) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	if scope.BotID == "" {
		return nil, fmt.Errorf("only bot sessions can execute with bot vault secrets")
	}
	out, exitCode, err := b.app.bots.ExecWithBotSecrets(ctx, scope.BotID, command, cwd)
	if err != nil {
		return nil, err
	}
	return map[string]any{"output": out, "exitCode": exitCode}, nil
}

func (b *appMCPBackend) RememberBotNote(ctx context.Context, scope mcp.CallerScope, key, note string) error {
	if b.app == nil || b.app.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	if scope.BotID == "" {
		return fmt.Errorf("only bot sessions can write bot memory")
	}
	payload, _ := json.Marshal(map[string]any{"note": note, "at": time.Now().UTC().Format(time.RFC3339)})
	return b.app.bots.PutMemory(ctx, scope.BotID, key, string(payload))
}

func (b *appMCPBackend) resolveBotForScope(ctx context.Context, scope mcp.CallerScope, botRef string) (bots.Bot, error) {
	ref := strings.TrimSpace(botRef)
	if scope.IsBot {
		if scope.BotID == "" {
			return bots.Bot{}, fmt.Errorf("bot identity unavailable")
		}
		if ref != "" && !strings.EqualFold(ref, scope.BotID) && !strings.EqualFold(ref, scope.BotName) {
			return bots.Bot{}, fmt.Errorf("bots can only inspect or update their own configuration")
		}
		bot, found, err := b.app.bots.GetBot(ctx, scope.BotID)
		if err != nil {
			return bots.Bot{}, err
		}
		if !found {
			return bots.Bot{}, fmt.Errorf("bot %q not found", scope.BotID)
		}
		return bot, nil
	}
	if scope.IsSubagent {
		return bots.Bot{}, fmt.Errorf("subagents cannot inspect or update bot configurations")
	}
	if ref == "" {
		return bots.Bot{}, fmt.Errorf("botId is required (pass a bot ID or name from bot_list_peers)")
	}
	if bot, found, err := b.app.bots.GetBot(ctx, ref); err != nil {
		return bots.Bot{}, err
	} else if found {
		return bot, nil
	}
	all, err := b.app.bots.ListBots(ctx)
	if err != nil {
		return bots.Bot{}, err
	}
	var matches []bots.Bot
	for _, cand := range all {
		if strings.EqualFold(strings.TrimSpace(cand.Name), ref) {
			matches = append(matches, cand)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for _, m := range matches {
			ids = append(ids, m.ID)
		}
		return bots.Bot{}, fmt.Errorf("multiple bots named %q; specify botId (%s)", ref, strings.Join(ids, ", "))
	}
	return bots.Bot{}, fmt.Errorf("bot %q not found", ref)
}

func (b *appMCPBackend) GetBotConfig(ctx context.Context, scope mcp.CallerScope, botID string) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	bot, err := b.resolveBotForScope(ctx, scope, botID)
	if err != nil {
		return nil, err
	}
	triggers, _ := b.app.bots.ListTriggers(ctx, bot.ID)
	recentRuns, _ := b.app.bots.ListRuns(ctx, bot.ID, 10)
	presenceEnabled := false
	if b.app.presence != nil {
		if st, err := b.app.presence.Status(ctx); err == nil {
			presenceEnabled = st.Enabled
		}
	}
	var availableProviders []map[string]any
	if b.app.registry != nil {
		for _, snap := range b.app.enrichProviderSnapshots(b.app.registry.Snapshots()) {
			accs := make([]map[string]any, 0, len(snap.Accounts))
			for _, acc := range snap.Accounts {
				entry := map[string]any{
					"id":        acc.ID,
					"name":      acc.Name,
					"isDefault": acc.IsDefault(),
				}
				if len(acc.Models) > 0 {
					var modelIDs []string
					for _, m := range acc.Models {
						if m.ID == "gemini-pro-orchestrator" {
							var plannerChoices []domain.OptionChoice
							for _, opt := range m.Options {
								if opt.ID == domain.OptionPlannerModel && len(opt.Choices) > 0 {
									plannerChoices = opt.Choices
									break
								}
							}
							if len(plannerChoices) > 0 {
								for _, choice := range plannerChoices {
									if choice.ID == "carbon" {
										modelIDs = append(modelIDs, "gemini-pro-orchestrator")
									} else {
										modelIDs = append(modelIDs, "gemini-pro-orchestrator-"+choice.ID)
									}
								}
								continue
							}
						}
						if m.ID != "" {
							modelIDs = append(modelIDs, m.ID)
						}
					}
					if len(modelIDs) > 0 {
						entry["models"] = modelIDs
					}
				}
				accs = append(accs, entry)
			}
			availableProviders = append(availableProviders, map[string]any{
				"driver":       string(snap.Driver),
				"label":        snap.DisplayName,
				"availability": string(snap.Availability),
				"accounts":     accs,
			})
		}
	}
	res := map[string]any{
		"bot":                bot,
		"availableProviders": availableProviders,
		"triggers":           triggers,
		"recentRuns":         recentRuns,
		"presenceEnabled":    presenceEnabled,
	}
	if scope.IsBot {
		entries, _ := b.app.bots.ListMemory(ctx, bot.ID)
		res["memoryFile"] = b.app.bots.ReadBotMemoryFile(bot.ID)
		res["memoryEntries"] = entries
	}
	return res, nil
}

func (b *appMCPBackend) CreateBot(ctx context.Context, scope mcp.CallerScope, spec map[string]any) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	if scope.IsBot && (!scope.HumanRooted || scope.BotMode == "worker") {
		return nil, fmt.Errorf("bot_create is only permitted for interactive agents or human-rooted coordinator bots")
	}
	if scope.IsSubagent {
		return nil, fmt.Errorf("subagents cannot create bots")
	}
	bot := bots.Bot{
		Kind:                 bots.KindGeneral,
		Driver:               "antigravity",
		ApprovalMode:         bots.ApprovalReview,
		ControlWithoutAsking: true,
		Enabled:              true,
		Schedule:             bots.DefaultSchedulePolicy(),
	}
	if b.app.projects != nil {
		if active := b.app.projects.ActivePath(); active != "" {
			bot.Cwd = active
			bot.Kind = bots.KindRepo
		}
	}
	return b.saveBotWithPatch(ctx, scope, bot, spec, true)
}

func (b *appMCPBackend) UpdateBotConfig(ctx context.Context, scope mcp.CallerScope, patch map[string]any) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	if scope.IsBot && !scope.HumanRooted {
		return nil, fmt.Errorf("bot_update_config is only permitted on human-rooted turns")
	}
	botRef, _ := patch["botId"].(string)
	bot, err := b.resolveBotForScope(ctx, scope, botRef)
	if err != nil {
		return nil, err
	}
	return b.saveBotWithPatch(ctx, scope, bot, patch, false)
}

func (b *appMCPBackend) saveBotWithPatch(ctx context.Context, scope mcp.CallerScope, bot bots.Bot, patch map[string]any, isCreate bool) (any, error) {
	if !scope.IsBot {
		if _, hasMem := patch["memoryFile"]; hasMem {
			return nil, fmt.Errorf("memoryFile is only permitted for the bot itself")
		}
		if _, hasDelMem := patch["deleteMemoryKeys"]; hasDelMem {
			return nil, fmt.Errorf("deleteMemoryKeys is only permitted for the bot itself")
		}
	}
	strVal := func(k string) (string, bool) {
		v, ok := patch[k]
		if !ok {
			return "", false
		}
		s, ok := v.(string)
		return strings.TrimSpace(s), ok
	}
	boolVal := func(k string) (bool, bool) {
		v, ok := patch[k]
		if !ok {
			return false, false
		}
		bv, ok := v.(bool)
		return bv, ok
	}
	intVal := func(k string) (int, bool) {
		v, ok := patch[k]
		if !ok {
			return 0, false
		}
		switch n := v.(type) {
		case float64:
			return int(n), true
		case int:
			return n, true
		default:
			return 0, false
		}
	}
	strSlice := func(k string) ([]string, bool) {
		v, ok := patch[k]
		if !ok {
			return nil, false
		}
		raw, ok := v.([]any)
		if !ok {
			return nil, false
		}
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out, true
	}

	if v, ok := strVal("name"); ok && v != "" {
		bot.Name = v
	}
	if v, ok := strVal("role"); ok {
		bot.Role = v
	}
	if v, ok := strVal("description"); ok {
		bot.Description = v
	}
	if v, ok := strVal("icon"); ok {
		bot.Icon = v
	}
	if v, ok := strVal("talkingStyle"); ok && v != "" {
		bot.TalkingStyle = v
	}
	if v, ok := strVal("kind"); ok && (v == "repo" || v == "workspace" || v == "general") {
		bot.Kind = bots.BotKind(v)
	}
	if v, ok := boolVal("enabled"); ok {
		bot.Enabled = v
	}
	if v, ok := strVal("driver"); ok && v != "" {
		bot.Driver = v
	}
	if v, ok := strVal("model"); ok {
		bot.Model = v
	}
	if v, ok := strVal("executorModel"); ok {
		bot.ExecutorModel = v
	}
	if v, ok := strVal("fallbackDriver"); ok {
		bot.FallbackDriver = v
		if v == "" {
			if _, hasAcc := patch["fallbackAccount"]; !hasAcc {
				bot.FallbackAccount = ""
			}
		}
	}
	if v, ok := strVal("fallbackAccount"); ok {
		bot.FallbackAccount = b.resolveAccountID(bot, v)
		if bot.FallbackAccount != "" && strings.TrimSpace(bot.FallbackDriver) == "" {
			bot.FallbackDriver = bot.Driver
		}
	}
	if v, ok := strVal("fallbackModel"); ok {
		bot.FallbackModel = v
	}
	if v, ok := strVal("fallbackInstructions"); ok {
		bot.FallbackInstructions = v
	}
	if v, ok := strVal("subagentDriver"); ok {
		bot.SubagentDriver = v
	}
	if v, ok := strVal("subagentModel"); ok {
		bot.SubagentModel = v
	}
	if v, ok := strSlice("subagentAccounts"); ok {
		bot.SubagentAccounts = v
	}
	if v, ok := strSlice("accountIds"); ok {
		resolved := make([]string, 0, len(v))
		for _, id := range v {
			if id == "" {
				continue
			}
			resolved = append(resolved, b.resolveAccountID(bot, id))
		}
		bot.Account = ""
		bot.AccountIDs = resolved
	}
	if v, ok := strVal("approvalMode"); ok && (v == "review" || v == "auto") {
		bot.ApprovalMode = bots.ApprovalMode(v)
	}
	if v, ok := boolVal("allowBrowser"); ok {
		bot.AllowBrowser = v
	}
	if v, ok := boolVal("controlWithoutAsking"); ok {
		bot.ControlWithoutAsking = v
	}
	if v, ok := strVal("cwd"); ok {
		bot.Cwd = v
	}
	if v, ok := strSlice("scopePaths"); ok {
		bot.ScopePaths = v
	}
	if v, ok := intVal("maxTurnsPerRun"); ok && v >= 0 {
		bot.MaxTurnsPerRun = v
	}
	if v, ok := intVal("maxRunsPerHour"); ok && v > 0 {
		bot.MaxRunsPerHour = v
	}
	if v, ok := intVal("maxRunsPerDay"); ok && v >= 0 {
		bot.MaxRunsPerDay = v
	}
	if v, ok := intVal("maxConsecutiveFails"); ok && v > 0 {
		bot.MaxConsecutiveFails = v
	}
	if v, ok := intVal("maxParallelTasks"); ok && v > 0 {
		bot.MaxParallelTasks = bots.ClampMaxParallelTasks(v)
	}
	if v, ok := intVal("compactionThreshold"); ok && v > 0 {
		bot.CompactionThreshold = int64(v)
	}
	if v, ok := strVal("systemPrompt"); ok {
		bot.SystemPrompt = v
	}
	if v, ok := boolVal("smartIdle"); ok {
		bot.Schedule.SmartIdle = v
	}
	if v, ok := intVal("intervalMinutes"); ok && v >= 0 {
		bot.Schedule.IntervalMinutes = v
	}
	if v, ok := boolVal("onBoot"); ok {
		bot.Schedule.OnBoot = v
	}
	if v, ok := boolVal("onQuotaReset"); ok {
		bot.Schedule.OnQuotaReset = v
	}
	if v, ok := boolVal("yieldToInteractive"); ok {
		bot.Schedule.YieldToInteractive = v
	}
	if v, ok := intVal("interactiveCooldownMins"); ok && v >= -1 {
		bot.Schedule.InteractiveCooldownMins = v
	}
	if v, ok := intVal("quotaReservePct"); ok && v >= 0 && v <= 100 {
		bot.Schedule.QuotaReservePct = v
	}
	if v, ok := intVal("useItOrLoseItMins"); ok && v >= 0 {
		bot.Schedule.UseItOrLoseItMins = v
	}
	for _, resetKey := range []string{"enabled", "kind", "cwd", "driver", "model", "accountIds", "fallbackDriver", "fallbackAccount", "fallbackModel"} {
		if _, touched := patch[resetKey]; touched {
			if resetKey != "enabled" || bot.Enabled {
				bot.ConsecutiveFails = 0
				break
			}
		}
	}
	updated, err := b.app.bots.CreateOrUpdateBot(ctx, bot)
	if err != nil {
		return nil, err
	}

	// Optional trigger updates / creations / deletions scoped strictly to this bot.
	var existingTriggers []bots.BotTrigger
	if !isCreate {
		existingTriggers, _ = b.app.bots.ListTriggers(ctx, bot.ID)
	}
	byID := make(map[string]bots.BotTrigger, len(existingTriggers))
	for _, t := range existingTriggers {
		byID[t.ID] = t
	}
	if delIDs, ok := strSlice("deleteTriggerIds"); ok {
		for _, id := range delIDs {
			if _, owned := byID[id]; owned {
				if err := b.app.bots.DeleteTrigger(ctx, id); err != nil {
					return nil, err
				}
				delete(byID, id)
			}
		}
	}
	if rawTrigs, ok := patch["triggers"].([]any); ok {
		for _, item := range rawTrigs {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := m["id"].(string)
			id = strings.TrimSpace(id)
			var trig bots.BotTrigger
			if id != "" {
				cur, owned := byID[id]
				if !owned {
					return nil, fmt.Errorf("trigger %q not found on this bot", id)
				}
				trig = cur
			} else {
				trig = bots.BotTrigger{
					BotID:   bot.ID,
					Enabled: true,
				}
			}
			if k, ok := m["kind"].(string); ok && strings.TrimSpace(k) != "" {
				trig.Kind = strings.TrimSpace(k)
			}
			if lbl, ok := m["label"].(string); ok {
				trig.Label = strings.TrimSpace(lbl)
			}
			if en, ok := m["enabled"].(bool); ok {
				trig.Enabled = en
			}
			if cfgStr, ok := m["configJson"].(string); ok && strings.TrimSpace(cfgStr) != "" {
				trig.ConfigJSON = strings.TrimSpace(cfgStr)
			} else if cfgMap, ok := m["config"].(map[string]any); ok {
				merged := map[string]any{}
				if strings.TrimSpace(trig.ConfigJSON) != "" {
					_ = json.Unmarshal([]byte(trig.ConfigJSON), &merged)
				}
				for ck, cv := range cfgMap {
					merged[ck] = cv
				}
				if rawBytes, err := json.Marshal(merged); err == nil {
					trig.ConfigJSON = string(rawBytes)
				}
			}
			trig.BotID = bot.ID
			if _, err := b.app.bots.SaveTrigger(ctx, trig); err != nil {
				return nil, err
			}
		}
	}

	if cmds, ok := strSlice("removeApprovalRules"); ok {
		for _, cmd := range cmds {
			_, _ = b.app.bots.RemoveApprovalRule(ctx, bot.ID, cmd)
		}
	}
	if memContent, ok := patch["memoryFile"].(string); ok {
		if err := b.app.bots.WriteBotMemoryFile(bot.ID, memContent); err != nil {
			return nil, err
		}
	}
	if keys, ok := strSlice("deleteMemoryKeys"); ok {
		for _, k := range keys {
			_ = b.app.bots.DeleteMemory(ctx, bot.ID, k)
		}
	}
	if v, ok := boolVal("presenceEnabled"); ok && b.app.presence != nil {
		b.app.presence.SetEnabled(v)
	}
	if v, ok := boolVal("resetSession"); ok && v {
		_ = b.app.bots.ResetBotSession(ctx, bot.ID)
	} else if v, ok := boolVal("compactSession"); ok && v {
		_, _ = b.app.bots.CompactBotSession(ctx, bot.ID)
	}

	latestTriggers, _ := b.app.bots.ListTriggers(ctx, bot.ID)
	return map[string]any{
		"bot":      updated,
		"triggers": latestTriggers,
	}, nil
}

func (b *appMCPBackend) SendBotMessage(ctx context.Context, scope mcp.CallerScope, text string) error {
	_ = ctx
	if b.app == nil || b.app.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	if !scope.IsBot || scope.BotRunID == "" {
		return fmt.Errorf("bot_send_message is only available inside an active bot run")
	}
	b.app.bots.EmitLiveBotEvent(scope.BotRunID, scope.BotID, "message", text)
	return nil
}

func (b *appMCPBackend) SetBotStatus(ctx context.Context, scope mcp.CallerScope, status string) error {
	_ = ctx
	if b.app == nil || b.app.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	if !scope.IsBot || scope.BotRunID == "" {
		return fmt.Errorf("bot_set_status is only available inside an active bot run")
	}
	b.app.bots.EmitLiveBotEvent(scope.BotRunID, scope.BotID, "status", status)
	return nil
}

func (b *appMCPBackend) ReactBotMessage(ctx context.Context, scope mcp.CallerScope, emoji string) error {
	_ = ctx
	if b.app == nil || b.app.bots == nil {
		return fmt.Errorf("bots engine unavailable")
	}
	if !scope.IsBot || scope.BotRunID == "" {
		return fmt.Errorf("bot_react is only available inside an active bot run")
	}
	b.app.bots.EmitLiveBotEvent(scope.BotRunID, scope.BotID, "reaction", emoji)
	return nil
}

func (b *appMCPBackend) AskBotUser(ctx context.Context, scope mcp.CallerScope, question string, options []string, defaultOption string) (any, error) {
	if b.app == nil || b.app.bots == nil {
		return nil, fmt.Errorf("bots engine unavailable")
	}
	if !scope.IsBot || scope.BotRunID == "" {
		return nil, fmt.Errorf("bot_ask_user is only available inside an active bot run")
	}
	reqID, err := b.app.bots.ParkBotQuestion(ctx, scope.BotRunID, scope.BotID, scope.ThreadID, question, options, defaultOption)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"requestId": reqID,
		"parked":    true,
		"note":      "Question card shown to the user. End this turn now and wait for their reply.",
	}, nil
}

func (b *appMCPBackend) resolveAccountID(bot bots.Bot, candidate string) string {
	cand := strings.TrimSpace(candidate)
	if cand == "" || b.app == nil || b.app.registry == nil {
		return cand
	}
	targetDrv := strings.TrimSpace(bot.FallbackDriver)
	if targetDrv == "" {
		targetDrv = strings.TrimSpace(bot.Driver)
	}
	for _, snap := range b.app.enrichProviderSnapshots(b.app.registry.Snapshots()) {
		if !strings.EqualFold(string(snap.Driver), targetDrv) {
			continue
		}
		for _, acc := range snap.Accounts {
			if strings.EqualFold(acc.ID, cand) || strings.EqualFold(acc.Name, cand) {
				return acc.ID
			}
		}
	}
	return cand
}

func (a *App) buildHostRuntimeNote() string {
	devName := ""
	osName := runtime.GOOS
	if a.deviceIdentity != nil {
		id := a.deviceIdentity.Get()
		devName = id.Name
		if id.OS != "" {
			osName = id.OS
		}
	}
	if devName == "" {
		if h, err := os.Hostname(); err == nil {
			devName = h
		}
	}
	var ready []string
	if a.registry != nil {
		for _, s := range a.registry.Snapshots() {
			if s.Availability == domain.AvailabilityReady {
				ready = append(ready, string(s.Driver))
			}
		}
	}
	hasLinked := a.peerStore != nil && len(a.peerStore.List()) > 0
	return provider.BuildHostRuntimeNote(devName, osName, ready, hasLinked)
}

func peerSnapshotsToMCPProviders(snaps []domain.ProviderSnapshot) []mcp.ProviderInfo {
	out := make([]mcp.ProviderInfo, 0, len(snaps))
	for _, s := range snaps {
		if s.Availability != "" && s.Availability != domain.AvailabilityReady {
			continue
		}
		var models []string
		for _, m := range s.Models {
			if id := strings.TrimSpace(m.ID); id != "" {
				models = append(models, id)
			}
		}
		out = append(out, mcp.ProviderInfo{
			Driver: string(s.Driver),
			Models: models,
		})
	}
	return out
}

func (b *appMCPBackend) HostDeviceInfo(ctx context.Context) (mcp.DeviceInfo, error) {
	info := mcp.DeviceInfo{
		ID:                   "self",
		Name:                 "This device",
		OS:                   runtime.GOOS,
		IsSelf:               true,
		Online:               true,
		Scope:                string(remote.ScopeFull),
		AcceptingDelegations: true,
	}
	if b.app == nil {
		return info, nil
	}
	if b.app.deviceIdentity != nil {
		id := b.app.deviceIdentity.Get()
		if id.ID != "" {
			info.ID = id.ID
		}
		if id.Name != "" {
			info.Name = id.Name
		}
		if id.OS != "" {
			info.OS = id.OS
		}
	}
	if b.app.peerStore != nil {
		info.AcceptingDelegations = b.app.peerStore.Prefs().AcceptingDelegations
	}
	if b.app.orchestrator != nil {
		active := 0
		for _, ag := range b.app.orchestrator.ListAgents() {
			if ag.Live && ag.State == domain.TaskRunning {
				active++
			}
		}
		info.ActiveAgents = active
	}
	if provs, err := b.ListProviders(ctx); err == nil {
		info.Providers = provs
	}
	if b.app.projects != nil {
		for _, p := range b.app.projects.List() {
			if strings.TrimSpace(p.Name) != "" {
				info.Projects = append(info.Projects, p.Name)
			}
		}
	}
	return info, nil
}

func (b *appMCPBackend) ListDevices(ctx context.Context) ([]mcp.DeviceInfo, error) {
	self, err := b.HostDeviceInfo(ctx)
	if err != nil {
		return nil, err
	}
	out := []mcp.DeviceInfo{self}
	if b.app == nil || b.app.peerManager == nil {
		return out, nil
	}
	for _, dv := range b.app.peerManager.ListPeers() {
		var projs []string
		for _, p := range dv.Projects {
			if strings.TrimSpace(p.Name) != "" {
				projs = append(projs, p.Name)
			}
		}
		out = append(out, mcp.DeviceInfo{
			ID:                   dv.ID,
			Name:                 dv.Name,
			OS:                   dv.OS,
			IsSelf:               false,
			Online:               dv.Online,
			Scope:                string(dv.Scope),
			AcceptingDelegations: dv.AcceptingDelegations,
			ActiveAgents:         dv.ActiveAgents,
			ConnectedRoute:       dv.ConnectedRoute,
			LatencyMs:            dv.LatencyMs,
			Providers:            peerSnapshotsToMCPProviders(dv.Providers),
			Projects:             projs,
		})
	}
	return out, nil
}

func (b *appMCPBackend) resolvePeerDevice(query string) (peers.DeviceView, bool, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return peers.DeviceView{}, false, fmt.Errorf("device is required")
	}
	if b.app != nil && b.app.deviceIdentity != nil {
		self := b.app.deviceIdentity.Get()
		if strings.EqualFold(q, "self") || strings.EqualFold(q, "local") ||
			strings.EqualFold(q, self.ID) || strings.EqualFold(q, self.Name) {
			return peers.DeviceView{ID: self.ID, Name: self.Name, OS: self.OS, IsSelf: true, Online: true}, true, nil
		}
	}
	if b.app == nil || b.app.peerManager == nil {
		return peers.DeviceView{}, false, fmt.Errorf("no linked devices are configured")
	}
	list := b.app.peerManager.ListPeers()
	names := make([]string, 0, len(list))
	for _, dv := range list {
		names = append(names, fmt.Sprintf("%s (%s)", dv.Name, dv.ID))
		if strings.EqualFold(dv.ID, q) || strings.EqualFold(dv.Name, q) {
			return dv, false, nil
		}
	}
	if len(names) == 0 {
		return peers.DeviceView{}, false, fmt.Errorf("device %q not found (no linked devices)", q)
	}
	return peers.DeviceView{}, false, fmt.Errorf("device %q not found. Linked devices: %s", q, strings.Join(names, ", "))
}

func (b *appMCPBackend) DeviceControl(ctx context.Context, update mcp.DeviceControlUpdate) (mcp.DeviceControlResult, error) {
	if b.app == nil || b.app.peerStore == nil {
		return mcp.DeviceControlResult{}, fmt.Errorf("device preferences unavailable")
	}
	var resolvedPreferred *string
	if update.PreferredOffloadDevice != nil {
		target := strings.TrimSpace(*update.PreferredOffloadDevice)
		if target == "" {
			empty := ""
			resolvedPreferred = &empty
		} else {
			dv, isSelf, err := b.resolvePeerDevice(target)
			if err != nil {
				return mcp.DeviceControlResult{}, err
			}
			if isSelf {
				return mcp.DeviceControlResult{}, fmt.Errorf("preferredOffloadDevice must be a linked remote device, not this device")
			}
			id := dv.ID
			resolvedPreferred = &id
		}
	}
	updated, err := b.app.peerStore.UpdatePrefs(func(p *peers.LocalPreferences) {
		if update.AcceptingDelegations != nil {
			p.AcceptingDelegations = *update.AcceptingDelegations
		}
		if resolvedPreferred != nil {
			p.PreferredOffloadDevice = *resolvedPreferred
		}
		if update.KeepAwakeForPeers != nil {
			p.KeepAwakeForPeers = *update.KeepAwakeForPeers
		}
	})
	if err != nil {
		return mcp.DeviceControlResult{}, err
	}
	b.app.emit(devicesChangedChannel)
	return mcp.DeviceControlResult{
		AcceptingDelegations:   updated.AcceptingDelegations,
		PreferredOffloadDevice: updated.PreferredOffloadDevice,
		KeepAwakeForPeers:      updated.KeepAwakeForPeers,
	}, nil
}

func (b *appMCPBackend) DelegateTaskRemote(ctx context.Context, scope mcp.CallerScope, device string, syncWorkingTree bool, req mcp.DelegateRequest) (mcp.DelegateResult, error) {
	dv, isSelf, err := b.resolvePeerDevice(device)
	if err != nil {
		return mcp.DelegateResult{}, err
	}
	if isSelf {
		return mcp.DelegateResult{}, fmt.Errorf("%q is this device; omit device to run locally", device)
	}
	if !dv.Online {
		return mcp.DelegateResult{}, fmt.Errorf("device %q is offline; pass no device or choose an online linked device", dv.Name)
	}
	if !dv.AcceptingDelegations {
		return mcp.DelegateResult{}, fmt.Errorf("device %q is currently paused from accepting remote delegations", dv.Name)
	}
	client, err := b.app.peerClient(ctx, dv.ID)
	if err != nil {
		return mcp.DelegateResult{}, err
	}

	provs := dv.Providers
	if len(provs) == 0 {
		if live, mErr := client.Models(ctx, false); mErr == nil {
			provs = live
		}
	}
	if len(provs) > 0 {
		ready := make([]string, 0, len(provs))
		driverOK := false
		for _, p := range provs {
			if p.Availability != "" && p.Availability != domain.AvailabilityReady {
				continue
			}
			ready = append(ready, string(p.Driver))
			if p.Driver == req.Driver {
				driverOK = true
			}
		}
		if !driverOK {
			readyList := "none"
			if len(ready) > 0 {
				readyList = strings.Join(ready, ", ")
			}
			return mcp.DelegateResult{}, fmt.Errorf("provider %q is not available on %s (ready on %s: %s)", req.Driver, dv.Name, dv.Name, readyList)
		}
	}

	gitRemote := ""
	if strings.TrimSpace(req.Cwd) != "" {
		gitRemote = peers.ProjectGitRemote(ctx, req.Cwd)
	}

	worktreePath := ""
	if syncWorkingTree {
		if strings.TrimSpace(req.Cwd) == "" {
			return mcp.DelegateResult{}, fmt.Errorf("syncWorkingTree requires a local git repository cwd")
		}
		probe, err := client.WorktreeProbe(ctx, remote.WorktreeProbeRequest{
			GitRemote: gitRemote,
			Path:      req.Cwd,
		})
		if err != nil {
			return mcp.DelegateResult{}, fmt.Errorf("probe repository on %s: %w", dv.Name, err)
		}
		if !probe.Found {
			msg := probe.Error
			if msg == "" {
				msg = fmt.Sprintf("matching git repository not found on %s (gitRemote=%q, path=%q)", dv.Name, gitRemote, req.Cwd)
			}
			return mcp.DelegateResult{}, fmt.Errorf("%s", msg)
		}
		syncReq, err := peers.BuildWorkingTreePayload(ctx, req.Cwd, probe.KnownSHAs, req.Title)
		if err != nil {
			return mcp.DelegateResult{}, err
		}
		syncReq.ProjectPath = probe.ProjectPath
		syncReq.GitRemote = gitRemote
		synced, err := client.SyncWorktree(ctx, syncReq)
		if err != nil {
			return mcp.DelegateResult{}, fmt.Errorf("sync working tree to %s: %w", dv.Name, err)
		}
		worktreePath = synced.WorktreePath
	}

	callerHostID := ""
	if b.app.deviceIdentity != nil {
		callerHostID = b.app.deviceIdentity.Get().ID
	}
	idemKey := hashIdempotencyKey(
		scope.ThreadID,
		dv.ID,
		req.Title,
		req.Prompt,
		string(req.Driver),
		req.Model,
		req.Cwd,
		fmt.Sprint(syncWorkingTree),
	)
	resp, err := client.MCPDelegate(ctx, remote.PeerDelegateRequest{
		IdempotencyKey: idemKey,
		CallerHostID:   callerHostID,
		CallerThreadID: req.CallerThreadID,
		Title:          req.Title,
		Prompt:         req.Prompt,
		Driver:         req.Driver,
		Model:          req.Model,
		Cwd:            req.Cwd,
		GitRemote:      gitRemote,
		UseWorktree:    req.UseWorktree,
		Permission:     req.Permission,
		WorktreePath:   worktreePath,
	})
	if err != nil {
		return mcp.DelegateResult{}, err
	}

	b.app.registerRemoteThreadHost(resp.ThreadID, dv.ID)
	if req.CallerThreadID != "" && b.app.manager != nil && b.app.peerManager != nil {
		subCh, unsub := b.app.peerManager.SubscribeThread(dv.ID, resp.ThreadID)
		go b.bridgeRemoteChildEvents(client, req.CallerThreadID, resp.ThreadID, subCh, unsub)
	}

	return mcp.DelegateResult{
		ThreadID: resp.ThreadID,
		Title:    resp.Title,
		Driver:   resp.Driver,
		Model:    resp.Model,
		Cwd:      resp.Cwd,
		Branch:   resp.Branch,
		Status:   resp.Status,
	}, nil
}

func (b *appMCPBackend) bridgeRemoteChildEvents(client *peers.Client, parentThreadID, childThreadID string, subCh <-chan domain.RuntimeEvent, unsub func()) {
	merged := make(chan domain.RuntimeEvent, 256)
	go func() {
		defer close(merged)
		var highestSeq uint64
		if client != nil {
			snapCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			events, lastSeq, err := client.ThreadSnapshot(snapCtx, childThreadID)
			cancel()
			if err == nil {
				for _, ev := range events {
					if ev.Seq > highestSeq {
						highestSeq = ev.Seq
					}
					merged <- ev
				}
				if lastSeq > highestSeq {
					highestSeq = lastSeq
				}
			}
		}
		for ev := range subCh {
			if ev.Seq > 0 && ev.Seq <= highestSeq {
				continue
			}
			if ev.Seq > highestSeq {
				highestSeq = ev.Seq
			}
			merged <- ev
			if ev.Kind == domain.EventSessionStopped {
				return
			}
		}
	}()
	b.bridgeChildEvents(parentThreadID, childThreadID, merged, unsub, nil)
}

func (b *appMCPBackend) ListThreadsOnDevice(ctx context.Context, device string, limit int) ([]mcp.ThreadSummary, error) {
	dv, isSelf, err := b.resolvePeerDevice(device)
	if err != nil {
		return nil, err
	}
	if isSelf {
		return b.ListThreads(ctx, limit)
	}
	if !dv.Online {
		return nil, fmt.Errorf("device %q is offline", dv.Name)
	}
	client, err := b.app.peerClient(ctx, dv.ID)
	if err != nil {
		return nil, err
	}
	raw, err := client.MCPListThreads(ctx, limit)
	if err != nil {
		return nil, err
	}
	var out []mcp.ThreadSummary
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode threads from %s: %w", dv.Name, err)
	}
	if out == nil {
		out = []mcp.ThreadSummary{}
	}
	return out, nil
}

func (b *appMCPBackend) SearchThreadsOnDevice(ctx context.Context, device, query, cwd string, limit int) ([]mcp.ThreadSearchMatch, error) {
	dv, isSelf, err := b.resolvePeerDevice(device)
	if err != nil {
		return nil, err
	}
	if isSelf {
		return b.SearchThreads(ctx, query, cwd, limit)
	}
	if !dv.Online {
		return nil, fmt.Errorf("device %q is offline", dv.Name)
	}
	client, err := b.app.peerClient(ctx, dv.ID)
	if err != nil {
		return nil, err
	}
	raw, err := client.MCPSearchThreads(ctx, query, cwd, limit)
	if err != nil {
		return nil, err
	}
	var out []mcp.ThreadSearchMatch
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode search results from %s: %w", dv.Name, err)
	}
	if out == nil {
		out = []mcp.ThreadSearchMatch{}
	}
	return out, nil
}

func (b *appMCPBackend) ReadThreadOnDevice(ctx context.Context, device, threadID, view string, limit, maxChars int) (mcp.ThreadReadResult, error) {
	targetDevice := strings.TrimSpace(device)
	if targetDevice == "" {
		hostID := b.app.hostOfThread(threadID)
		if hostID == "" {
			return b.ReadThread(ctx, threadID, view, limit, maxChars)
		}
		targetDevice = hostID
	}
	dv, isSelf, err := b.resolvePeerDevice(targetDevice)
	if err != nil {
		return mcp.ThreadReadResult{}, err
	}
	if isSelf {
		return b.ReadThread(ctx, threadID, view, limit, maxChars)
	}
	if !dv.Online {
		return mcp.ThreadReadResult{}, fmt.Errorf("device %q is offline", dv.Name)
	}
	client, err := b.app.peerClient(ctx, dv.ID)
	if err != nil {
		return mcp.ThreadReadResult{}, err
	}
	raw, err := client.MCPReadThread(ctx, threadID, view, limit, maxChars)
	if err != nil {
		return mcp.ThreadReadResult{}, err
	}
	var out mcp.ThreadReadResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return mcp.ThreadReadResult{}, fmt.Errorf("decode thread read from %s: %w", dv.Name, err)
	}
	return out, nil
}

func (b *appMCPBackend) SendToThreadOnDevice(ctx context.Context, scope mcp.CallerScope, device, targetThreadID, message string) error {
	targetDevice := strings.TrimSpace(device)
	if targetDevice == "" {
		hostID := b.app.hostOfThread(targetThreadID)
		if hostID == "" {
			return fmt.Errorf("thread %q not found", targetThreadID)
		}
		targetDevice = hostID
	}
	dv, isSelf, err := b.resolvePeerDevice(targetDevice)
	if err != nil {
		return err
	}
	if isSelf {
		return b.SendToThread(ctx, scope.ThreadID, targetThreadID, message)
	}
	if !dv.Online {
		return fmt.Errorf("device %q is offline", dv.Name)
	}
	client, err := b.app.peerClient(ctx, dv.ID)
	if err != nil {
		return err
	}
	return client.MCPSendToThread(ctx, scope.ThreadID, targetThreadID, message)
}

func (b *appMCPBackend) StopThreadOnDevice(ctx context.Context, scope mcp.CallerScope, device, targetThreadID string, interruptOnly bool) error {
	targetDevice := strings.TrimSpace(device)
	if targetDevice == "" {
		hostID := b.app.hostOfThread(targetThreadID)
		if hostID == "" {
			return fmt.Errorf("thread %q not found", targetThreadID)
		}
		targetDevice = hostID
	}
	dv, isSelf, err := b.resolvePeerDevice(targetDevice)
	if err != nil {
		return err
	}
	if isSelf {
		return b.StopThread(ctx, scope.ThreadID, targetThreadID, interruptOnly)
	}
	if !dv.Online {
		return fmt.Errorf("device %q is offline", dv.Name)
	}
	client, err := b.app.peerClient(ctx, dv.ID)
	if err != nil {
		return err
	}
	return client.MCPStopThread(ctx, scope.ThreadID, targetThreadID, interruptOnly)
}

type appMCPProvider struct {
	app    *App
	server *mcp.Server
}

func (p *appMCPProvider) Issue(threadID string, driver domain.DriverKind, cwd string, perm domain.PermissionMode, isSubagent bool, originHostID string) (*domain.MCPConfig, error) {
	if p.server == nil || p.server.Registry() == nil {
		return nil, fmt.Errorf("mcp server is not running")
	}
	hasLinked := p.app != nil && p.app.peerStore != nil && len(p.app.peerStore.List()) > 0
	scope := mcp.CallerScope{
		ThreadID:         threadID,
		Driver:           driver,
		Cwd:              cwd,
		Permission:       perm,
		IsSubagent:       isSubagent,
		HasLinkedDevices: hasLinked,
		OriginHostID:     originHostID,
	}
	if p.app != nil && p.app.bots != nil {
		if tc, ok := p.app.bots.ThreadContextFor(threadID); ok {
			scope.IsBot = true
			scope.BotID = tc.BotID
			scope.BotName = tc.BotName
			scope.BotRunID = tc.RunID
			scope.BotMode = string(tc.Mode)
			scope.HumanRooted = tc.HumanRooted
			scope.ControlWithoutAsking = tc.ControlWithoutAsking
			scope.AllowBrowser = tc.AllowBrowser
			scope.HasAllowedSecrets = tc.HasAllowedSecrets
		}
	}
	cred, err := p.server.Registry().Issue(p.server.Endpoint(), scope)
	if err != nil {
		return nil, err
	}
	return &domain.MCPConfig{
		ServerName: "orchestrator",
		Endpoint:   cred.Endpoint,
		AuthHeader: "Bearer " + cred.Token,
	}, nil
}

func (p *appMCPProvider) RevokeThread(threadID string) {
	if p.server != nil && p.server.Registry() != nil {
		p.server.Registry().RevokeThread(threadID)
	}
}
