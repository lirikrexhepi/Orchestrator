package main

import (
	"context"
	"time"
)

const (
	idleCheckEvery  = 5 * time.Minute
	agentSleepAfter = 45 * time.Minute
	tabSleepAfter   = time.Hour
)

func (a *App) watchIdle(ctx context.Context) {
	ticker := time.NewTicker(idleCheckEvery)
	defer ticker.Stop()
	measured := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.sleepIdle(ctx)
			if !measured && !a.headless {
				measured = true
				markLargeCaches()
			}
		}
	}
}

func (a *App) sleepIdle(ctx context.Context) {
	if a.updatingForInstall() {
		return
	}
	for _, threadID := range a.manager.IdleThreads(agentSleepAfter) {
		if _, ok := a.workspaces.TaskByThread(threadID); !ok || len(a.runningChildren(threadID)) > 0 {
			continue
		}
		a.manager.Sleep(ctx, threadID, agentSleepAfter)
	}
	if a.browsers != nil {
		a.browsers.SleepUnused(tabSleepAfter, a.manager.TurnInProgress)
	}
}
