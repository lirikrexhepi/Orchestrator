package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"composer/internal/antigravity"
	"composer/internal/domain"
	"composer/internal/git"
	"composer/internal/logger"
	"composer/internal/peers"
	"composer/internal/projects"
	"composer/internal/remote"
	"composer/internal/servers"
	"composer/internal/session"
	"composer/internal/slashcmd"
	"composer/internal/terminal"
)

func (a *App) GetRemoteInfo() remote.RemoteInfo {
	if a.remoteServer == nil {
		return remote.RemoteInfo{Enabled: false}
	}
	return a.remoteServer.Info()
}

func (a *App) StartRemoteServer(port int) (remote.RemoteInfo, error) {
	if a.remoteServer == nil {
		a.remoteServer = remote.NewServer(port, a.manager, a.coordinator, a.orchestrator, a.spawner, a.projects, a.recorder, a.historyStore)
		a.remoteServer.SetStoragePath(filepath.Join(configRoot(), "remote_auth.json"))
		a.wireRemote()
	}
	err := a.remoteServer.Start(context.Background())
	if err != nil && !a.headless && headlessRunning() {
		logger.Infof("App", "Port held by the background instance; asking it to hand over")
		takeOverFromHeadless()
		err = a.remoteServer.Start(context.Background())
	}
	if err != nil {
		logger.Errorf("App", "Failed to start remote server: %v", err)
		return a.remoteServer.Info(), err
	}
	return a.remoteServer.Info(), nil
}

func (a *App) ownsGateway() bool {
	return a.remoteServer != nil && a.remoteServer.Info().Enabled
}

func (a *App) StopRemoteServer() error {
	if a.remoteServer != nil {
		a.remoteServer.Stop()
	}
	return nil
}

func (a *App) RegenerateRemoteToken() (remote.RemoteInfo, error) {
	if a.remoteServer == nil {
		return remote.RemoteInfo{Enabled: false}, nil
	}
	return a.remoteServer.RegenerateToken(), nil
}

// wireRemote gives the phone API the app-level operations it shares with the
// desktop: model switching (with handoff across providers), spawning with
// project context, provider discovery and attachment storage.
func (a *App) wireRemote() {
	if a.remoteServer == nil {
		return
	}
	var powerOff func() error
	if a.headless {
		// Only offered headless: with the window open someone is at the PC.
		powerOff = a.remotePowerOff
	}
	a.remoteServer.SetHooks(remote.Hooks{
		PowerOff: powerOff,
		Identity: a.remoteIdentityInfo,
		OnMutualPaired: func(info remote.MutualPairInfo) error {
			if a.peerManager == nil {
				return nil
			}
			err := a.peerManager.UpsertPeer(peers.PeerRecord{
				ID:                   info.DeviceID,
				Name:                 info.Name,
				OS:                   info.OS,
				Routes:               info.Routes,
				TLSFingerprint:       info.TLSFingerprint,
				Token:                info.Token,
				Scope:                info.Scope,
				Enabled:              true,
				AcceptingDelegations: true,
				ProtocolVersion:      info.ProtocolVersion,
				Capabilities:         info.Capabilities,
				AddedAt:              time.Now().UnixMilli(),
			})
			if err == nil {
				a.peerManager.ProbeAll()
				a.emit(devicesChangedChannel)
			}
			return err
		},
		OnClientPaired: func(deviceID, name, osName string, _ remote.ClientKind) {
			a.emit(devicesChangedChannel)
			a.emit(devicePairedChannel, map[string]string{
				"deviceId": deviceID,
				"name":     name,
				"os":       osName,
			})
		},
		OnPeerConnected: func(deviceID string) {
			if a.peerManager != nil {
				a.peerManager.NotifyInboundPeer(deviceID)
			}
			a.emit(devicesChangedChannel)
		},
		OnPeerDisconnected: func(_ string) {
			a.emit(devicesChangedChannel)
		},
		OnPeerEvents: func(deviceID string, events []domain.RuntimeEvent) {
			if a.peerManager != nil {
				a.peerManager.HandleInboundPeerEvents(deviceID, events)
			}
		},
		DeviceStatus:      a.remoteDeviceStatus,
		UpdateDevicePrefs: a.remoteUpdateDevicePrefs,
		RenameThread:      a.RenameChat,
		SlashCommands: func(driver, cwd string) []slashcmd.Command {
			return a.ListSlashCommands(driver, cwd)
		},
		Media: a.remoteServeMedia,
		Terminal: remote.TerminalHooks{
			Open: func(threadID, cwd, title string, cols, rows int) (terminal.SessionInfo, error) {
				return a.TerminalOpen(threadID, cwd, title, cols, rows)
			},
			List: func(threadID string) []terminal.SessionInfo {
				return a.TerminalList(threadID)
			},
			Resize: a.TerminalResize,
			Close:  a.TerminalClose,
			WSURL: func() (string, string) {
				if a.terminalServer == nil {
					return "", ""
				}
				return a.terminalServer.Endpoint()
			},
		},
		WorktreeProbe: a.remoteWorktreeProbe,
		SyncWorktree:  a.remoteSyncWorktree,
		PeerMCP: remote.PeerMCPHooks{
			Delegate: a.remotePeerMCPDelegate,
			ListThreads: func(ctx context.Context, limit int) (any, error) {
				return (&appMCPBackend{app: a}).ListThreads(ctx, limit)
			},
			SearchThreads: func(ctx context.Context, query, cwd string, limit int) (any, error) {
				return (&appMCPBackend{app: a}).SearchThreads(ctx, query, cwd, limit)
			},
			ReadThread: func(ctx context.Context, threadID, view string, limit, maxChars int) (any, error) {
				return (&appMCPBackend{app: a}).ReadThread(ctx, threadID, view, limit, maxChars)
			},
			SendToThread: func(ctx context.Context, callerThreadID, targetThreadID, message string) error {
				return (&appMCPBackend{app: a}).SendToThread(ctx, callerThreadID, targetThreadID, message)
			},
			StopThread: func(ctx context.Context, callerThreadID, targetThreadID string, interruptOnly bool) error {
				return (&appMCPBackend{app: a}).StopThread(ctx, callerThreadID, targetThreadID, interruptOnly)
			},
		},
		Workspace: remote.WorkspaceHooks{
			GitOverview: a.remoteGitOverview,
			GitFileDiff: func(ctx context.Context, checkout, file string, staged bool) (domain.DiffFile, error) {
				if _, err := a.treeRoot(ctx, checkout); err != nil {
					return domain.DiffFile{}, err
				}
				return a.GitFileDiff(checkout, file, staged)
			},
			GitCommitDiff: func(ctx context.Context, checkout, sha string) ([]domain.DiffFile, error) {
				if _, err := a.treeRoot(ctx, checkout); err != nil {
					return nil, err
				}
				return a.GitCommitDiff(checkout, sha)
			},
			GitStage: func(ctx context.Context, checkout string, paths []string, staged bool) error {
				if _, err := a.treeRoot(ctx, checkout); err != nil {
					return err
				}
				if staged {
					return a.GitStage(checkout, paths)
				}
				return a.GitUnstage(checkout, paths)
			},
			GitCommit: func(ctx context.Context, checkout, message string) (string, error) {
				if _, err := a.treeRoot(ctx, checkout); err != nil {
					return "", err
				}
				parts := strings.SplitN(strings.TrimSpace(message), "\n", 2)
				summary := strings.TrimSpace(parts[0])
				desc := ""
				if len(parts) > 1 {
					desc = strings.TrimSpace(parts[1])
				}
				if err := a.GitCommit(checkout, summary, desc); err != nil {
					return "", err
				}
				return "", nil
			},
			GitPush: func(ctx context.Context, checkout string) error {
				if _, err := a.treeRoot(ctx, checkout); err != nil {
					return err
				}
				return a.GitPush(checkout)
			},
			GitPRURL: func(ctx context.Context, checkout string) (string, error) {
				if _, err := a.treeRoot(ctx, checkout); err != nil {
					return "", err
				}
				return a.GitPullRequestURL(checkout)
			},
			ResolveFileRepos: func(ctx context.Context, paths []string) (map[string]any, error) {
				res := a.ResolveFileRepos(paths)
				out := make(map[string]any, len(res))
				for k, v := range res {
					out[k] = v
				}
				return out, nil
			},
			Tree:       a.projectTree,
			TreeStatus: a.projectTreeStatus,
			ReadFile:   a.projectFile,
			AddProject: a.remoteAddProject,
		},
		Bots: remote.BotHooks{
			Overview:     a.GetBotsOverview,
			Parked:       a.ListBotParkedInputs,
			Runs:         a.ListBotRuns,
			Transcript:   a.GetBotRunTranscript,
			Send:         a.TriggerBotRunWithFiles,
			Respond:      a.RespondBotParkedInput,
			Cancel:       a.CancelBotRun,
			SetEnabled:   a.SetBotEnabled,
			RoomMessages: a.ListBotRoomMessages,
			RoomRuns:     a.ListBotRoomRuns,
			RoomSend:     a.PostBotRoomMessageWithFiles,
		},
		Providers: func(force bool) []domain.ProviderSnapshot {
			// Bounded so a slow CLI probe cannot outlive the HTTP write timeout
			// and leave the phone with no providers at all.
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if force {
				antigravity.InvalidateAccountModels("")
			}
			snaps := a.registry.Probe(ctx, force)
			if force {
				a.warmAntigravityAccountModels(ctx)
			}
			return a.enrichProviderSnapshots(snaps)
		},
		AccountModels: func(ctx context.Context, driver, account string, refresh bool) ([]domain.Model, error) {
			kind := domain.DriverKind(driver)
			accID := domain.NormalizeAccount(account)
			if refresh && kind == domain.DriverAntigravity {
				antigravity.InvalidateAccountModels(accID)
			}
			return a.GetAccountModels(driver, accID)
		},
		SendAgent:     a.remoteSendAgent,
		NewAgent:      a.remoteNewAgent,
		SaveUpload:    a.remoteSaveUpload,
		PreviewUpload: a.attachments.PreviewStaged,
		DeleteThread:  a.remoteDeleteThread,
		Servers: func() []servers.Group {
			groups, _ := a.ListServers()
			return groups
		},
		DevServers: remote.DevServerHooks{
			Start:  a.remoteStartDevServer,
			Status: a.remoteDevServerStatus,
			Stop:   a.StopServer,
		},
		PC: a.pcHooks(),
	})
}

// remoteSendAgent sends a phone message to a worker. When the phone picked a
// different provider the thread is continued on it with a handoff (the
// message rides in the same turn); a different model or effort on the same
// provider is applied before sending.
func (a *App) remoteSendAgent(ctx context.Context, threadID, text string, files []domain.FileRef, choice *remote.ModelChoice) error {
	if err := a.orchestrator.EnsureLive(ctx, threadID); err != nil {
		return err
	}
	if choice != nil && choice.Driver != "" {
		task, ok := a.workspaces.TaskByThread(threadID)
		accountChanged := ok && choice.Account != "" && domain.NormalizeAccount(choice.Account) != domain.NormalizeAccount(task.Account)
		if ok && (domain.DriverKind(choice.Driver) != task.Driver || accountChanged) {
			_, err := a.SwitchTaskAccountWithOptions(threadID, choice.Driver, choice.Account, choice.Model, choice.Options, "", "", text, files)
			return err
		}
		if ok && (choice.Model != task.Model || !sameModelOptions(task.Options, choice.Options)) {
			if _, err := a.UpdateTaskModel(threadID, choice.Driver, choice.Model, choice.Options, "", ""); err != nil {
				return err
			}
		}
	}
	turnID := fmt.Sprintf("%s-turn-%d", threadID, time.Now().UnixMilli())
	a.manager.RecordUserMessage(threadID, turnID, text, files...)
	a.workspaces.SetState(threadID, domain.TaskRunning)
	payloadText := text
	if c, ok := remote.ClientFromContext(ctx); !ok || c.Kind == "" || c.Kind == remote.ClientPhone {
		payloadText = text + "\n\n" + remote.SessionNote
	}
	return a.manager.Send(ctx, domain.SendTurnInput{ThreadID: threadID, TurnID: turnID, Text: payloadText, Files: files})
}

// remoteNewAgent starts an agent from the phone and puts it on the desktop
// deck too, the same way orchestrator launches appear there.
func (a *App) remoteNewAgent(ctx context.Context, req remote.NewAgentRequest) (string, error) {
	permission := domain.PermissionDefault
	if req.AutoApprove {
		permission = domain.PermissionBypass
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSpace(req.Prompt)
		if title == "" && len(req.Files) > 0 {
			title = "Photo"
		}
		if len([]rune(title)) > 40 {
			title = string([]rune(title)[:40]) + "…"
		}
	}
	result, err := a.SpawnTasks(
		[]session.SpawnRequest{{
			Title: title, Prompt: req.Prompt, Cwd: req.Cwd,
			Driver: domain.DriverKind(req.Choice.Driver), Account: req.Choice.Account, Model: req.Choice.Model, Options: req.Choice.Options,
			Files: req.Files,
		}},
		session.SpawnOptions{
			Driver: domain.DriverKind(req.Choice.Driver), Account: req.Choice.Account, Model: req.Choice.Model, Options: req.Choice.Options,
			Cwd: req.Cwd, Title: title, Prompt: req.Prompt, Permission: permission,
		},
	)
	if err != nil {
		return "", err
	}
	if len(result.Tasks) == 0 {
		return "", fmt.Errorf("no agent was started")
	}
	a.emit(orchestratorSpawnedChannel, result)
	return result.Tasks[0].ThreadID, nil
}

// remoteGitOverview is the git overview for a project the phone names. An
// empty name means the desktop's active project.
func (a *App) remoteGitOverview(ctx context.Context, project string) ([]domain.WorktreeChanges, error) {
	root, err := a.treeRoot(ctx, project)
	if err != nil {
		return nil, err
	}
	return a.gitOverviewAt(ctx, root)
}

// remoteAddProject saves a folder chosen on the phone without making it the
// desktop's active project, then tells an open window its list changed.
func (a *App) remoteAddProject(ctx context.Context, path string) (projects.Project, error) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return projects.Project{}, fmt.Errorf("%s is not a folder", path)
	}
	_, isGit := git.Open(ctx, path)
	project, err := a.projects.Remember(path, isGit)
	if err != nil {
		return projects.Project{}, err
	}
	if isGit {
		if gr := peers.ProjectGitRemote(ctx, path); gr != "" {
			a.projects.SetGitRemote(project.ID, gr)
			project.GitRemote = gr
		}
	}
	a.emit(projectsChangedChannel)
	return project, nil
}

// remotePowerOff schedules a Windows shutdown, then stops the app so history
// and the database are closed before the OS gets there. Scheduling first means
// a refused shutdown is reported to the phone and leaves the app running.
func (a *App) remotePowerOff() error {
	if err := scheduleSystemShutdown(15 * time.Second); err != nil {
		logger.Errorf("App", "Remote shutdown refused: %v", err)
		return err
	}
	logger.Infof("App", "Windows shutdown scheduled from the phone")
	if a.requestStop != nil {
		// Let the phone's request finish before the gateway goes away.
		time.AfterFunc(500*time.Millisecond, func() { a.requestStop("shutdown requested from the phone") })
	}
	return nil
}

func (a *App) remoteDeleteThread(threadID string) error {
	for _, meta := range a.ListHistory() {
		for _, task := range meta.Tasks {
			if task.ThreadID == threadID {
				return a.SetChatArchived(meta.Workspace.ID, threadID, true)
			}
		}
	}
	return fmt.Errorf("chat %s was not found in history", threadID)
}

func (a *App) remoteSaveUpload(name, mime, payload string) (domain.FileRef, error) {
	saved, err := a.attachments.Save(name, mime, payload)
	if err != nil {
		return domain.FileRef{}, err
	}
	return domain.FileRef{Path: saved.Path, MIME: saved.MIME}, nil
}
