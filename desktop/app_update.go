package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"composer/internal/logger"
	"composer/internal/updater"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	appUpdateAvailableChannel = "app:update-available"
	appUpdateProgressChannel  = "app:update-progress"
	appUpdateQueuedChannel    = "app:update-queued"

	appUpdateCacheTTL      = 3 * time.Minute
	appUpdateCheckInterval = 15 * time.Minute

	defaultUpdateQueuePollInterval = 500 * time.Millisecond
	defaultUpdateQueueIdleSettle   = 3 * time.Second
)

type ActiveWorkStatus struct {
	HasActive    bool   `json:"hasActive"`
	ActiveBots   int    `json:"activeBots"`
	ActiveAgents int    `json:"activeAgents"`
	ActiveOps    int    `json:"activeOps"`
	Summary      string `json:"summary,omitempty"`
}

type AppUpdateRequestResult struct {
	State      string           `json:"state"` // "installing" | "queued"
	Version    string           `json:"version,omitempty"`
	ActiveWork ActiveWorkStatus `json:"activeWork,omitempty"`
}

type appUpdaterState struct {
	mu            sync.Mutex
	client        *updater.Client
	lastStatus    updater.Status
	checkedAt     time.Time
	installing    bool
	exitingUpdate bool
	queued        bool
	queueGen      uint64
	queueCancel   context.CancelFunc
	pollInterval  time.Duration
	idleSettle    time.Duration
	installFn     func() error
}

func newAppUpdater() *appUpdaterState {
	return &appUpdaterState{
		client: updater.NewClient(AppVersion),
	}
}

func (a *App) updatingForInstall() bool {
	if a.appUpdater == nil {
		return false
	}
	a.appUpdater.mu.Lock()
	defer a.appUpdater.mu.Unlock()
	return a.appUpdater.exitingUpdate
}

// GetAppVersion returns the build version string (e.g. "1.0.0" or "dev").
func (a *App) GetAppVersion() string {
	return AppVersion
}

// CheckAppUpdate returns the cached update status when recent, or checks GitHub Releases.
func (a *App) CheckAppUpdate() updater.Status {
	return a.checkAppUpdate(false)
}

// CheckAppUpdateNow forces an immediate check against GitHub Releases.
func (a *App) CheckAppUpdateNow() updater.Status {
	return a.checkAppUpdate(true)
}

func (a *App) checkAppUpdate(force bool) updater.Status {
	if a.appUpdater == nil {
		a.appUpdater = newAppUpdater()
	}

	a.appUpdater.mu.Lock()
	if !force && !a.appUpdater.checkedAt.IsZero() && time.Since(a.appUpdater.checkedAt) < appUpdateCacheTTL {
		cached := a.appUpdater.lastStatus
		a.appUpdater.mu.Unlock()
		return cached
	}
	client := a.appUpdater.client
	a.appUpdater.mu.Unlock()

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	status := client.Check(ctx)

	a.appUpdater.mu.Lock()
	a.appUpdater.lastStatus = status
	a.appUpdater.checkedAt = time.Now()
	a.appUpdater.mu.Unlock()

	if status.Available {
		a.emit(appUpdateAvailableChannel, status)
	}
	return status
}

// ActiveWorkStatus reports how many bots, interactive agents, and bounded tasks are currently running.
func (a *App) ActiveWorkStatus() ActiveWorkStatus {
	var out ActiveWorkStatus
	if a.bots != nil {
		out.ActiveBots = a.bots.ActiveBotWorkCount()
	}
	if a.manager != nil {
		for _, tid := range a.manager.ActiveThreadIDs() {
			if a.bots != nil && a.bots.IsBotRunThread(tid) {
				continue
			}
			out.ActiveAgents++
		}
	}
	out.ActiveOps = int(a.activeOps.Load())
	out.HasActive = out.ActiveBots > 0 || out.ActiveAgents > 0 || out.ActiveOps > 0
	out.Summary = formatActiveWorkSummary(out)
	return out
}

func formatActiveWorkSummary(work ActiveWorkStatus) string {
	parts := make([]string, 0, 3)
	if work.ActiveAgents == 1 {
		parts = append(parts, "1 agent")
	} else if work.ActiveAgents > 1 {
		parts = append(parts, fmt.Sprintf("%d agents", work.ActiveAgents))
	}
	if work.ActiveBots == 1 {
		parts = append(parts, "1 bot")
	} else if work.ActiveBots > 1 {
		parts = append(parts, fmt.Sprintf("%d bots", work.ActiveBots))
	}
	if work.ActiveOps == 1 {
		parts = append(parts, "1 task")
	} else if work.ActiveOps > 1 {
		parts = append(parts, fmt.Sprintf("%d tasks", work.ActiveOps))
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + ", and " + parts[len(parts)-1]
	}
}

func (a *App) IsAppUpdateQueued() bool {
	if a.appUpdater == nil {
		return false
	}
	a.appUpdater.mu.Lock()
	defer a.appUpdater.mu.Unlock()
	return a.appUpdater.queued
}

// RequestAppUpdate installs immediately when idle, or queues the update and pauses
// automated bot triggers until active agents, bots, and tasks finish and settle.
func (a *App) RequestAppUpdate() (AppUpdateRequestResult, error) {
	if a.appUpdater == nil {
		a.appUpdater = newAppUpdater()
	}
	a.appUpdater.mu.Lock()
	if a.appUpdater.installing {
		a.appUpdater.mu.Unlock()
		return AppUpdateRequestResult{}, errors.New("an update is already in progress")
	}
	status := a.appUpdater.lastStatus
	client := a.appUpdater.client
	a.appUpdater.mu.Unlock()

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if !status.Available || status.DownloadURL == "" {
		if status.IsDevBuild {
			return AppUpdateRequestResult{}, updater.ErrDevBuild
		}
		status = client.Check(ctx)
		a.appUpdater.mu.Lock()
		a.appUpdater.lastStatus = status
		a.appUpdater.checkedAt = time.Now()
		a.appUpdater.mu.Unlock()
	}
	if status.IsDevBuild {
		return AppUpdateRequestResult{}, updater.ErrDevBuild
	}
	if !status.Supported {
		return AppUpdateRequestResult{}, updater.ErrUnsupportedOS
	}
	if !status.Available || status.DownloadURL == "" {
		return AppUpdateRequestResult{}, updater.ErrNoUpdate
	}

	work := a.ActiveWorkStatus()
	if !work.HasActive {
		err := a.InstallAppUpdate()
		return AppUpdateRequestResult{
			State:   "installing",
			Version: status.LatestVersion,
		}, err
	}

	a.appUpdater.mu.Lock()
	if a.appUpdater.installing {
		a.appUpdater.mu.Unlock()
		return AppUpdateRequestResult{}, errors.New("an update is already in progress")
	}
	if a.appUpdater.queued && a.appUpdater.queueCancel != nil {
		a.appUpdater.mu.Unlock()
		a.emit(appUpdateQueuedChannel, map[string]any{
			"queued":     true,
			"version":    status.LatestVersion,
			"activeWork": work,
		})
		return AppUpdateRequestResult{
			State:      "queued",
			Version:    status.LatestVersion,
			ActiveWork: work,
		}, nil
	}
	a.appUpdater.queued = true
	a.appUpdater.queueGen++
	gen := a.appUpdater.queueGen
	watchCtx, watchCancel := context.WithCancel(ctx)
	a.appUpdater.queueCancel = watchCancel
	a.appUpdater.mu.Unlock()

	if a.bots != nil {
		a.bots.SetUpdateDraining(true)
	}
	a.emit(appUpdateQueuedChannel, map[string]any{
		"queued":     true,
		"version":    status.LatestVersion,
		"activeWork": work,
	})
	go a.waitAndInstallQueuedUpdate(watchCtx, gen)
	return AppUpdateRequestResult{
		State:      "queued",
		Version:    status.LatestVersion,
		ActiveWork: work,
	}, nil
}

// QueueAppUpdate defers installing the available update until all active bots, agents, and tasks finish.
func (a *App) QueueAppUpdate() error {
	_, err := a.RequestAppUpdate()
	return err
}

func (a *App) CancelQueuedAppUpdate() {
	if a.appUpdater == nil {
		return
	}
	a.appUpdater.mu.Lock()
	a.appUpdater.queued = false
	a.appUpdater.queueGen++
	cancel := a.appUpdater.queueCancel
	a.appUpdater.queueCancel = nil
	a.appUpdater.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if a.bots != nil {
		a.bots.SetUpdateDraining(false)
	}
	a.emit(appUpdateQueuedChannel, map[string]any{"queued": false})
}

func (a *App) waitAndInstallQueuedUpdate(ctx context.Context, gen uint64) {
	a.appUpdater.mu.Lock()
	pollInterval := a.appUpdater.pollInterval
	idleSettle := a.appUpdater.idleSettle
	a.appUpdater.mu.Unlock()
	if pollInterval <= 0 {
		pollInterval = defaultUpdateQueuePollInterval
	}
	if idleSettle <= 0 {
		idleSettle = defaultUpdateQueueIdleSettle
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	var idleSince time.Time
	var lastWork ActiveWorkStatus
	hasLastWork := false

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.appUpdater.mu.Lock()
			active := a.appUpdater.queued && a.appUpdater.queueGen == gen && !a.appUpdater.installing
			version := a.appUpdater.lastStatus.LatestVersion
			a.appUpdater.mu.Unlock()
			if !active {
				return
			}

			work := a.ActiveWorkStatus()
			if work.HasActive {
				idleSince = time.Time{}
				if !hasLastWork || work != lastWork {
					lastWork = work
					hasLastWork = true
					a.emit(appUpdateQueuedChannel, map[string]any{
						"queued":     true,
						"version":    version,
						"activeWork": work,
					})
				}
				continue
			}

			if idleSince.IsZero() {
				idleSince = time.Now()
				if hasLastWork && lastWork.HasActive {
					lastWork = work
					a.emit(appUpdateQueuedChannel, map[string]any{
						"queued":     true,
						"version":    version,
						"activeWork": work,
					})
				}
			}
			if time.Since(idleSince) < idleSettle {
				continue
			}

			recheck := a.ActiveWorkStatus()
			if recheck.HasActive {
				idleSince = time.Time{}
				if !hasLastWork || recheck != lastWork {
					lastWork = recheck
					hasLastWork = true
					a.emit(appUpdateQueuedChannel, map[string]any{
						"queued":     true,
						"version":    version,
						"activeWork": recheck,
					})
				}
				continue
			}

			a.appUpdater.mu.Lock()
			if !a.appUpdater.queued || a.appUpdater.queueGen != gen || a.appUpdater.installing {
				a.appUpdater.mu.Unlock()
				return
			}
			a.appUpdater.queued = false
			cancel := a.appUpdater.queueCancel
			a.appUpdater.queueCancel = nil
			a.appUpdater.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			a.emit(appUpdateQueuedChannel, map[string]any{"queued": false})
			if err := a.InstallAppUpdate(); err != nil {
				logger.Warnf("Updater", "Queued update install failed: %v", err)
			}
			return
		}
	}
}

// InstallAppUpdate downloads, verifies, and launches the silent Windows installer
// for the latest release, then exits the running Orchestrator instance cleanly.
func (a *App) InstallAppUpdate() error {
	if a.appUpdater == nil {
		a.appUpdater = newAppUpdater()
	}

	a.appUpdater.mu.Lock()
	if a.appUpdater.installing {
		a.appUpdater.mu.Unlock()
		return errors.New("an update is already in progress")
	}
	status := a.appUpdater.lastStatus
	client := a.appUpdater.client
	installFn := a.appUpdater.installFn
	a.appUpdater.installing = true
	a.appUpdater.queued = false
	a.appUpdater.queueGen++
	cancel := a.appUpdater.queueCancel
	a.appUpdater.queueCancel = nil
	a.appUpdater.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.emit(appUpdateQueuedChannel, map[string]any{"queued": false})

	defer func() {
		a.appUpdater.mu.Lock()
		a.appUpdater.installing = false
		exiting := a.appUpdater.exitingUpdate
		a.appUpdater.mu.Unlock()
		if !exiting && a.bots != nil {
			a.bots.SetUpdateDraining(false)
		}
	}()

	if installFn != nil {
		err := installFn()
		if err != nil {
			a.emit(appUpdateProgressChannel, updater.Progress{Stage: "error", Error: err.Error()})
		}
		return err
	}

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	if status.DownloadURL == "" || !status.Available {
		status = client.Check(ctx)
		a.appUpdater.mu.Lock()
		a.appUpdater.lastStatus = status
		a.appUpdater.checkedAt = time.Now()
		a.appUpdater.mu.Unlock()
	}

	if status.IsDevBuild {
		return updater.ErrDevBuild
	}
	if !status.Supported {
		return updater.ErrUnsupportedOS
	}
	if !status.Available || status.DownloadURL == "" {
		return updater.ErrNoUpdate
	}

	installerPath, err := client.DownloadAndVerify(ctx, status, func(p updater.Progress) {
		a.emit(appUpdateProgressChannel, p)
	})
	if err != nil {
		a.emit(appUpdateProgressChannel, updater.Progress{Stage: "error", Error: err.Error()})
		return err
	}

	installDir := ""
	if exe, exeErr := os.Executable(); exeErr == nil && exe != "" {
		dir := filepath.Dir(exe)
		// Only pin /D= when running from an actual installed directory (contains
		// uninstall.exe); otherwise let NSIS install to its registered/default path.
		if _, statErr := os.Stat(filepath.Join(dir, "uninstall.exe")); statErr == nil {
			installDir = dir
		}
	}

	a.emit(appUpdateProgressChannel, updater.Progress{Stage: "installing", Percent: 100})
	logger.Infof("Updater", "Launching silent update installer %s (target=%s)", installerPath, installDir)

	if err := updater.LaunchInstaller(installerPath, installDir); err != nil {
		a.emit(appUpdateProgressChannel, updater.Progress{Stage: "error", Error: err.Error()})
		return err
	}

	// Mark exitingUpdate so shutdown() skips background phone-gateway handoff
	// and releases Orchestrator.exe cleanly for the installer.
	a.appUpdater.mu.Lock()
	a.appUpdater.exitingUpdate = true
	a.appUpdater.mu.Unlock()

	// Let the RPC response reach the frontend before quitting so the installer
	// can acquire the executable lock immediately and relaunch cleanly.
	if !a.headless && a.ctx != nil {
		quitCtx := a.ctx
		go func() {
			time.Sleep(250 * time.Millisecond)
			runtime.Quit(quitCtx)
		}()
	}
	return nil
}

func (a *App) watchAppUpdates(ctx context.Context) {
	updater.CleanupOldInstallers()
	if a.headless {
		return
	}
	select {
	case <-time.After(3 * time.Second):
	case <-ctx.Done():
		return
	}
	a.checkAppUpdate(true)

	ticker := time.NewTicker(appUpdateCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.checkAppUpdate(true)
		case <-ctx.Done():
			return
		}
	}
}
