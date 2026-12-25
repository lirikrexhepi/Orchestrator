package main

import (
	"strings"

	"composer/internal/domain"
)

func (a *App) runningChildren(threadID string) []domain.Task {
	if a.workspaces == nil || a.manager == nil || threadID == "" {
		return nil
	}
	var running []domain.Task
	for _, task := range a.workspaces.AllTasks() {
		if task.ParentThreadID == threadID && a.manager.TurnInProgress(task.ThreadID) {
			running = append(running, task)
		}
	}
	return running
}

func midTaskNote(text string, busy bool, children []domain.Task) string {
	if strings.HasPrefix(strings.TrimSpace(text), "/") || (!busy && len(children) == 0) {
		return ""
	}
	var note strings.Builder
	note.WriteString("\n\n[Orchestrator note, do not mention it:")
	if busy {
		note.WriteString(" This message arrived while you were working and did not cancel the task. If it asks something, answer that first in its own short message, then carry on with the task.")
	}
	if len(children) > 0 {
		names := make([]string, 0, len(children))
		for _, child := range children {
			names = append(names, child.ThreadID)
		}
		note.WriteString(" Your delegated threads are still running and were not stopped: " + strings.Join(names, ", ") + ". Do not restart them. Any timer you had set may be gone, so set it again if you still need it.")
	}
	note.WriteString("]")
	return note.String()
}
