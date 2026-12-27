package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"composer/internal/domain"
	"composer/internal/git"
	"composer/internal/history"
	"composer/internal/logger"
	"composer/internal/session"

)

func (a *App) StartSession(driver string, input domain.SessionStartInput) (domain.Session, error) {
	var err error
	if input.Cwd, err = a.requireCwd(input.Cwd); err != nil {
		return domain.Session{}, err
	}
	logger.Infof("App", "StartSession: driver=%s threadID=%s model=%s cwd=%s resume=%s", driver, input.ThreadID, input.Model, input.Cwd, input.Resume)
	sess, err := a.manager.Start(a.ctx, domain.DriverKind(driver), input)
	if err != nil {
		logger.Errorf("App", "StartSession failed: %v", err)
		return domain.Session{}, err
	}
	if !strings.HasPrefix(sess.ThreadID, "bot-") && a.bots != nil {
		a.bots.NotifyInteractiveTurnStarted()
	}
	if a.sessionService != nil {
		title := input.ThreadID
		if title == "" {
			title = sess.ThreadID
		}
		_ = a.sessionService.CreateSession(a.ctx, sess.ThreadID, title, input.Cwd, driver, input.Model, "")
	}
	return sess, nil
}

func (a *App) SendTurn(input domain.SendTurnInput) error {
	if hostID := a.hostOfThread(input.ThreadID); hostID != "" {
		return a.SendRemoteTurn(hostID, input.ThreadID, input.Text, input.Files, nil)
	}
	if !strings.HasPrefix(input.ThreadID, "bot-") && a.bots != nil {
		a.bots.NotifyInteractiveTurnStarted()
	}
	preview := input.Text
	if len(preview) > 80 {
		preview = preview[:80] + "..."
	}
	logger.Infof("App", "SendTurn: threadID=%s turnID=%s files=%d prompt=%q", input.ThreadID, input.TurnID, len(input.Files), preview)
	busy := a.manager.TurnInProgress(input.ThreadID)
	children := a.runningChildren(input.ThreadID)
	a.manager.RecordUserMessage(input.ThreadID, input.TurnID, input.Text, input.Files...)
	input.Text += midTaskNote(input.Text, busy, children)
	err := a.manager.Send(a.ctx, input)
	if errors.Is(err, session.ErrNoSession) {
		err = a.resumeAndSend(input, err)
	}
	if err != nil {
		logger.Errorf("App", "SendTurn failed: %v", err)
	} else {
		a.emit(historyChangedChannel)
	}
	return err
}

func (a *App) resumeAndSend(input domain.SendTurnInput, cause error) error {
	workspaceID := ""
	if task, ok := a.workspaces.TaskByThread(input.ThreadID); ok {
		workspaceID = task.WorkspaceID
	}
	if workspaceID == "" {
		workspaceID, _ = a.recorder.WorkspaceOf(input.ThreadID)
	}
	if workspaceID == "" {
		return cause
	}
	logger.Infof("App", "SendTurn: thread %s has no live session; resuming it", input.ThreadID)
	result, err := a.ResumeHistoryThread(workspaceID, input.ThreadID)
	if err != nil {
		return fmt.Errorf("resume %s: %w", input.ThreadID, err)
	}
	for _, outcome := range result.Outcomes {
		if outcome.ThreadID == input.ThreadID && !outcome.Live {
			return fmt.Errorf("resume %s: %s", input.ThreadID, outcome.Reason)
		}
	}
	return a.manager.Send(a.ctx, input)
}

func (a *App) InterruptTurn(threadID string) error {
	if hostID := a.hostOfThread(threadID); hostID != "" {
		client, err := a.peerClient(a.ctx, hostID)
		if err != nil {
			return err
		}
		return client.InterruptThread(a.ctx, threadID)
	}
	logger.Infof("App", "InterruptTurn: threadID=%s", threadID)
	return a.manager.Interrupt(a.ctx, threadID)
}

func (a *App) RespondToApproval(threadID, requestID, decision string) error {
	if hostID := a.hostOfThread(threadID); hostID != "" {
		client, err := a.peerClient(a.ctx, hostID)
		if err != nil {
			return err
		}
		return client.Approve(a.ctx, threadID, requestID, decision)
	}
	logger.Infof("App", "RespondToApproval: threadID=%s requestID=%s decision=%s", threadID, requestID, decision)
	return a.manager.Respond(a.ctx, threadID, requestID, domain.ApprovalDecision(decision))
}

func (a *App) RespondToQuestion(threadID, requestID string, answers []string) error {
	if hostID := a.hostOfThread(threadID); hostID != "" {
		client, err := a.peerClient(a.ctx, hostID)
		if err != nil {
			return err
		}
		return client.AnswerQuestion(a.ctx, threadID, requestID, answers)
	}
	logger.Infof("App", "RespondToQuestion: threadID=%s requestID=%s answers=%v", threadID, requestID, answers)
	return a.manager.RespondQuestion(a.ctx, threadID, requestID, answers)
}

func (a *App) StopSession(threadID string) error {
	if hostID := a.hostOfThread(threadID); hostID != "" {
		client, err := a.peerClient(a.ctx, hostID)
		if err != nil {
			return err
		}
		err = client.StopAgent(a.ctx, threadID)
		a.DetachRemoteThread(hostID, threadID)
		return err
	}
	logger.Infof("App", "StopSession: threadID=%s", threadID)
	err := a.manager.Stop(a.ctx, threadID)
	if a.terminals != nil {
		a.terminals.CloseThread(threadID)
	}
	if a.browsers != nil {
		a.browsers.CloseThread(threadID)
	}
	// A closed card is a closed task: without this the coordinator's agent
	// manifest keeps offering it as a routing target.
	if _, ok := a.workspaces.TaskByThread(threadID); ok {
		a.workspaces.SetState(threadID, domain.TaskClosed)
		a.recorder.UpdateTaskState(threadID, domain.TaskClosed, "")
	}
	return err
}

func (a *App) ListSessions() []domain.Session {
	return a.manager.Sessions()
}

func (a *App) ThreadHistory(threadID string) []domain.RuntimeEvent {
	workspaceID := ""
	if a.workspaces != nil {
		if task, ok := a.workspaces.TaskByThread(threadID); ok {
			workspaceID = task.WorkspaceID
		}
	}
	if workspaceID == "" && a.recorder != nil {
		workspaceID, _ = a.recorder.WorkspaceOf(threadID)
	}
	return a.mergeThreadTranscript(workspaceID, threadID)
}

// SpawnTasks starts one agent session per task, optionally isolating each in
// its own git worktree.
func (a *App) SpawnTasks(requests []session.SpawnRequest, opts session.SpawnOptions) (session.SpawnResult, error) {
	done := a.beginActiveOp()
	defer done()
	var err error
	if opts.Cwd, err = a.requireCwd(opts.Cwd); err != nil {
		// A plan that explicitly names a folder may be launched without an active
		// project. Use that directory as the workspace context, but never use the
		// desktop application's own process directory.
		for _, request := range requests {
			if strings.TrimSpace(request.Cwd) == "" {
				continue
			}
			if opts.Cwd, err = a.requireCwd(request.Cwd); err == nil {
				break
			}
		}
		if err != nil {
			if strings.TrimSpace(opts.Cwd) == "" && (a.projects == nil || a.projects.ActivePath() == "") {
				opts.Cwd = a.generalChatDir()
				err = nil
			} else {
				return session.SpawnResult{}, err
			}
		}
	}
	// A per-task directory still wins, so a plan that names another project
	// keeps working; only the unset ones inherit the active project.
	for i := range requests {
		if strings.TrimSpace(requests[i].Cwd) == "" {
			requests[i].Cwd = opts.Cwd
			continue
		}
		if requests[i].Cwd, err = a.requireCwd(requests[i].Cwd); err != nil {
			return session.SpawnResult{}, err
		}
	}
	for i := range requests {
		cwd := requests[i].Cwd
		if cwd == "" {
			cwd = opts.Cwd
		}
		if mem := a.projectMemory(cwd); mem != "" {
			requests[i].Preamble = "Project context (long-lived, applies to all work here):\n" + mem
		}
	}
	res, err := a.spawner.Spawn(a.ctx, requests, opts)
	if a.sessionService != nil && len(res.Tasks) > 0 {
		for _, task := range res.Tasks {
			branch := ""
			cwd := opts.Cwd
			if task.Worktree != nil {
				branch = task.Worktree.Branch
				if task.Worktree.Path != "" {
					cwd = task.Worktree.Path
				}
			}
			_ = a.sessionService.CreateSession(a.ctx, task.ThreadID, task.Title, task.Dir(cwd), string(task.Driver), task.Model, branch)
		}
	}
	a.emit(historyChangedChannel)
	return res, err
}

// SwitchTaskProvider continues one agent task on a different provider without
// losing context, the same way Zeron/Emdash keep per-task sessions first-class
// instead of tying the transcript to a CLI-native session id.
//
// The switch reuses the same thread id: the old CLI session is stopped and a
// new one starts on the new provider, so the card, its size, its transcript
// and its history file all stay one continuous conversation. A handoff built
// from the canonical transcript (live manager history first, history store
// fallback) rides along with the caller's message as a single turn, so no
// extra turn is burned. SQLite stays the metadata index, JSONL stays the
// transcript, the old CLI session is disposable cache.
func (a *App) SwitchTaskProvider(oldThreadID, driver, model string) (domain.Task, error) {
	return a.SwitchTaskProviderWithOptions(oldThreadID, driver, model, nil, "", "", "", nil)
}

func (a *App) SwitchTaskProviderWithOptions(oldThreadID, driver, model string, options domain.ModelOptions, notice, icon, text string, files []domain.FileRef) (domain.Task, error) {
	return a.SwitchTaskAccountWithOptions(oldThreadID, driver, "", model, options, notice, icon, text, files)
}

func (a *App) SwitchTaskAccountWithOptions(oldThreadID, driver, account, model string, options domain.ModelOptions, notice, icon, text string, files []domain.FileRef) (domain.Task, error) {
	if hostID := a.hostOfThread(oldThreadID); hostID != "" {
		return domain.Task{}, fmt.Errorf("thread %s runs on remote host %s; use SendRemoteTurn", oldThreadID, hostID)
	}
	newDriver := domain.DriverKind(driver)
	if newDriver == "" {
		return domain.Task{}, fmt.Errorf("provider is required")
	}
	oldTask, ok := a.workspaces.TaskByThread(oldThreadID)
	if !ok {
		if workspaceID, found := a.recorder.WorkspaceOf(oldThreadID); found && a.historyStore != nil {
			if meta, loadErr := a.historyStore.LoadMeta(workspaceID); loadErr == nil {
				a.workspaces.Restore(meta.Workspace)
				for _, t := range meta.Tasks {
					_, _ = a.workspaces.RestoreTask(t)
				}
				oldTask, ok = a.workspaces.TaskByThread(oldThreadID)
			}
		}
	}
	if !ok {
		return domain.Task{}, fmt.Errorf("no task for thread %s", oldThreadID)
	}
	workspace := a.workspaces.Get(oldTask.WorkspaceID)
	taskCwd := strings.TrimSpace(a.liveTaskCwd(oldTask))
	if taskCwd == "" {
		return domain.Task{}, fmt.Errorf("task has no working directory")
	}
	cwd, err := a.requireCwd(taskCwd)
	if err != nil {
		return domain.Task{}, err
	}
	projectCwd := cwd
	if workspace != nil && workspace.Cwd != "" {
		projectCwd = workspace.Cwd
	}
	if account == "" && newDriver == oldTask.Driver {
		account = domain.NormalizeAccount(oldTask.Account)
	}
	if account, err = a.manager.ResolveAccount(newDriver, projectCwd, account); err != nil {
		return domain.Task{}, err
	}
	oldAccount := domain.NormalizeAccount(oldTask.Account)

	events := a.threadTranscript(oldTask)
	handoff := session.BuildHandoffPromptForThread(oldTask.Driver, newDriver, oldThreadID, events, cwd)

	a.recorder.ForgetProviderSession(oldThreadID)
	_ = a.manager.Stop(a.ctx, oldThreadID)
	if _, err := a.manager.Start(a.ctx, newDriver, domain.SessionStartInput{
		ThreadID:   oldThreadID,
		Account:    account,
		Cwd:        cwd,
		Model:      model,
		Options:    options,
		Permission: session.TaskPermission(oldTask.Permission),
	}); err != nil {
		a.workspaces.SetState(oldThreadID, domain.TaskFailed)
		a.recorder.UpdateTaskState(oldThreadID, domain.TaskFailed, "")
		return *oldTask, err
	}
	a.workspaces.SetTaskCwd(oldThreadID, cwd)
	a.workspaces.SetTaskModel(oldThreadID, newDriver, model, options)
	a.workspaces.SetTaskAccount(oldThreadID, account)
	a.workspaces.SetState(oldThreadID, domain.TaskRunning)
	updated, _ := a.workspaces.TaskByThread(oldThreadID)
	if updated != nil {
		a.recorder.TrackTask(*updated)
	}
	if notice == "" {
		notice = fmt.Sprintf("Switched from %s: %s to %s: %s",
			a.accountLabel(oldTask.Driver, oldAccount), oldTask.Model, a.accountLabel(newDriver, account), model)
	}
	a.manager.RecordNotice(oldThreadID, notice, icon)

	continuation := handoff + "\n\n--- Current request ---\n\n"
	if strings.TrimSpace(text) != "" {
		continuation += text
	} else {
		continuation += "Continue the task above. Preserve existing work in this directory."
	}
	turnID := fmt.Sprintf("%s-turn-%d", oldThreadID, time.Now().UnixMilli())
	// The transcript shows just the user's message; the handoff rides along
	// to the model inside the sent turn so the chat reads as one conversation.
	displayText := strings.TrimSpace(text)
	if displayText == "" {
		displayText = "Continue from previous provider."
	}
	a.manager.RecordUserMessage(oldThreadID, turnID, displayText, files...)
	if err := a.manager.Send(a.ctx, domain.SendTurnInput{
		ThreadID: oldThreadID,
		TurnID:   turnID,
		Text:     continuation,
		Files:    files,
	}); err != nil {
		a.workspaces.SetState(oldThreadID, domain.TaskFailed)
		a.recorder.UpdateTaskState(oldThreadID, domain.TaskFailed, "")
		return *oldTask, err
	}
	if a.sessionService != nil {
		branch := ""
		if oldTask.Worktree != nil {
			branch = oldTask.Worktree.Branch
		}
		_ = a.sessionService.CreateSession(a.ctx, oldThreadID, oldTask.Title, cwd, string(newDriver), model, branch)
	}
	if updated, _ := a.workspaces.TaskByThread(oldThreadID); updated != nil {
		return *updated, nil
	}
	return *oldTask, nil
}

// UpdateTaskModel switches model/options on the same provider without losing
// the thread. In-place adapters apply it directly; long-lived procs (Claude)
// are restarted on the same thread with their resume id so the CLI keeps its
// history. A notice divider is recorded into the transcript so reopening
// history shows the switch.
func (a *App) UpdateTaskModel(threadID, driver, model string, options domain.ModelOptions, notice, icon string) (domain.Task, error) {
	if hostID := a.hostOfThread(threadID); hostID != "" {
		return domain.Task{}, fmt.Errorf("thread %s runs on remote host %s; use SendRemoteTurn", threadID, hostID)
	}
	task, ok := a.workspaces.TaskByThread(threadID)
	if !ok {
		if workspaceID, found := a.recorder.WorkspaceOf(threadID); found && a.historyStore != nil {
			if meta, loadErr := a.historyStore.LoadMeta(workspaceID); loadErr == nil {
				a.workspaces.Restore(meta.Workspace)
				for _, t := range meta.Tasks {
					_, _ = a.workspaces.RestoreTask(t)
				}
				task, ok = a.workspaces.TaskByThread(threadID)
			}
		}
	}
	if !ok {
		return domain.Task{}, fmt.Errorf("no task for thread %s", threadID)
	}
	live, alive := a.manager.ThreadSession(threadID)
	liveDriver := task.Driver
	liveAccount := domain.NormalizeAccount(task.Account)
	oldModel := task.Model
	if alive {
		if live.Driver != "" {
			liveDriver = live.Driver
		}
		if live.Account != "" {
			liveAccount = domain.NormalizeAccount(live.Account)
		}
		if live.Model != "" {
			oldModel = live.Model
		}
	}
	newDriver := domain.DriverKind(driver)
	if newDriver != "" && liveDriver != "" && newDriver != liveDriver {
		return domain.Task{}, fmt.Errorf("provider changed: use SwitchTaskProvider")
	}
	if liveDriver == "" {
		liveDriver = newDriver
	}
	if model != "" && model == oldModel && sameModelOptions(task.Options, options) {
		return *task, nil
	}
	if notice == "" {
		notice = fmt.Sprintf("Switched from %s: %s to %s: %s", domain.DriverLabel(liveDriver), oldModel, domain.DriverLabel(liveDriver), model)
	}
	if alive && a.manager.UpdateModel(threadID, model, options) {
		return a.persistTaskModelUpdate(task, threadID, strings.TrimSpace(a.liveTaskCwd(task)), liveDriver, model, options, notice, icon), nil
	}
	taskCwd := strings.TrimSpace(a.liveTaskCwd(task))
	if taskCwd == "" {
		return domain.Task{}, fmt.Errorf("task has no working directory")
	}
	cwd, err := a.requireCwd(taskCwd)
	if err != nil {
		return domain.Task{}, err
	}
	resume := a.manager.ProviderSessionID(threadID)
	if resume == "" {
		resume = a.recorder.ResumeID(threadID)
	}
	transcript := a.threadTranscript(task)
	if alive {
		_ = a.manager.Stop(a.ctx, threadID)
	}
	if _, err := a.manager.StartResumed(a.ctx, liveDriver, domain.SessionStartInput{
		ThreadID:   threadID,
		Account:    liveAccount,
		Cwd:        cwd,
		Model:      model,
		Options:    options,
		Permission: session.TaskPermission(task.Permission),
		Resume:     resume,
	}, transcript); err != nil {
		return *task, err
	}
	return a.persistTaskModelUpdate(task, threadID, cwd, liveDriver, model, options, notice, icon), nil
}

func (a *App) persistTaskModelUpdate(task *domain.Task, threadID, cwd string, driver domain.DriverKind, model string, options domain.ModelOptions, notice, icon string) domain.Task {
	if cwd != "" {
		a.workspaces.SetTaskCwd(threadID, cwd)
	}
	a.workspaces.SetTaskModel(threadID, driver, model, options)
	if updated, found := a.workspaces.TaskByThread(threadID); found && updated != nil {
		a.recorder.TrackTask(*updated)
	}
	a.manager.RecordNotice(threadID, notice, icon)
	if a.sessionService != nil {
		branch := ""
		if task.Worktree != nil {
			branch = task.Worktree.Branch
		}
		sessionCwd := cwd
		if sessionCwd == "" {
			sessionCwd = task.Cwd
		}
		_ = a.sessionService.CreateSession(a.ctx, threadID, task.Title, sessionCwd, string(driver), model, branch)
	}
	if updated, found := a.workspaces.TaskByThread(threadID); found && updated != nil {
		return *updated
	}
	return *task
}

func (a *App) liveTaskCwd(task *domain.Task) string {
	workspaceCwd := ""
	if a.workspaces != nil {
		if workspace := a.workspaces.Get(task.WorkspaceID); workspace != nil {
			workspaceCwd = workspace.Cwd
		}
	}
	if dir := task.Dir(workspaceCwd); dir != "" {
		return dir
	}
	if a.manager != nil {
		if live, ok := a.manager.ThreadSession(task.ThreadID); ok && live.Cwd != "" {
			return live.Cwd
		}
	}
	return ""
}

func (a *App) threadTranscript(task *domain.Task) []domain.RuntimeEvent {
	return a.mergeThreadTranscript(task.WorkspaceID, task.ThreadID)
}

func (a *App) mergeThreadTranscript(workspaceID, threadID string) []domain.RuntimeEvent {
	var live []domain.RuntimeEvent
	if a.manager != nil {
		live = a.manager.History(threadID)
	}
	var durable []domain.RuntimeEvent
	if workspaceID != "" && a.historyStore != nil {
		if loaded, err := a.historyStore.Load(workspaceID); err == nil {
			rootID := history.RootThreadID(threadID)
			if rootID == "" {
				rootID = threadID
			}
			// Collect the root thread and any split continuation segments (-cont-*) in chronological order
			// so multi-session/handoff context never drops earlier turns.
			var keys []string
			for k := range loaded.Transcripts {
				if k == rootID || strings.HasPrefix(k, rootID+"-cont-") {
					keys = append(keys, k)
				}
			}
			sort.Slice(keys, func(i, j int) bool {
				if keys[i] == rootID {
					return true
				}
				if keys[j] == rootID {
					return false
				}
				ei := loaded.Transcripts[keys[i]]
				ej := loaded.Transcripts[keys[j]]
				var ti, tj int64
				if len(ei) > 0 {
					ti = ei[0].At
				}
				if len(ej) > 0 {
					tj = ej[0].At
				}
				if ti != tj {
					return ti < tj
				}
				return keys[i] < keys[j]
			})
			for _, k := range keys {
				durable = append(durable, loaded.Transcripts[k]...)
			}
		}
	}
	return mergeTranscriptEvents(durable, live)
}

func mergeTranscriptEvents(durable, live []domain.RuntimeEvent) []domain.RuntimeEvent {
	if len(durable) == 0 {
		return live
	}
	if len(live) == 0 {
		return durable
	}

	liveByKey := make(map[string][]int, len(live))
	for i, ev := range live {
		k := transcriptEventKey(ev)
		liveByKey[k] = append(liveByKey[k], i)
	}
	usedLive := make([]bool, len(live))
	out := make([]domain.RuntimeEvent, 0, len(durable)+len(live))

	for _, ev := range durable {
		k := transcriptEventKey(ev)
		if queue := liveByKey[k]; len(queue) > 0 {
			idx := queue[0]
			liveByKey[k] = queue[1:]
			usedLive[idx] = true
			out = append(out, live[idx])
			continue
		}
		out = append(out, ev)
	}
	for i, ev := range live {
		if !usedLive[i] {
			out = append(out, ev)
		}
	}
	return out
}

func transcriptEventKey(ev domain.RuntimeEvent) string {
	if ev.Delta && (ev.Kind == domain.EventAgentMessage || ev.Kind == domain.EventAgentThought) {
		return fmt.Sprintf("delta|%s|%s|%s|%d", ev.Kind, ev.TurnID, ev.ItemID, ev.At)
	}
	if ev.Tool != nil && ev.Tool.ID != "" {
		return fmt.Sprintf("tool|%s|%s|%s|%d", ev.Kind, ev.TurnID, ev.Tool.ID, ev.At)
	}
	return fmt.Sprintf("ev|%s|%s|%s|%d|%s|%s", ev.Kind, ev.TurnID, ev.ItemID, ev.At, ev.Text, ev.Error)
}

func sameModelOptions(a, b domain.ModelOptions) bool {
	if len(a) != len(b) {
		return false
	}
	for key, valueA := range a {
		valueB, ok := b[key]
		if !ok || fmt.Sprint(valueA) != fmt.Sprint(valueB) {
			return false
		}
	}
	return true
}

func (a *App) ListWorkspaces() []domain.Workspace {
	return a.workspaces.List()
}

func (a *App) WorkspaceTasks(workspaceID string) []domain.Task {
	return a.workspaces.Tasks(workspaceID)
}

// TaskHandoff summarises a finished task's branch: size, commit count, and
// whether it merges cleanly. Reporting only — Composer never merges for you.
func (a *App) TaskHandoff(threadID string) (domain.TaskHandoff, error) {
	task, ok := a.workspaces.TaskByThread(threadID)
	if !ok {
		return domain.TaskHandoff{}, fmt.Errorf("no task for thread %s", threadID)
	}
	if task.Worktree == nil {
		return domain.TaskHandoff{TaskID: task.ID, Summary: task.Summary}, nil
	}

	repo, ok := git.Open(a.ctx, task.Worktree.Path)
	if !ok {
		return domain.TaskHandoff{}, fmt.Errorf("worktree %s is not a git repository", task.Worktree.Path)
	}

	handoff, err := repo.Handoff(a.ctx, task.Worktree)
	if err != nil {
		return domain.TaskHandoff{}, err
	}
	handoff.TaskID = task.ID
	handoff.Summary = task.Summary
	return handoff, nil
}
