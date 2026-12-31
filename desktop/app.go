package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"composer/internal/activity"
	"composer/internal/antigravity"
	"composer/internal/attachments"
	"composer/internal/bots"
	"composer/internal/botsmcp"
	"composer/internal/browser"
	"composer/internal/claude"
	"composer/internal/devserver"
	"composer/internal/domain"
	"composer/internal/drivers"
	"composer/internal/history"
	"composer/internal/logger"
	"composer/internal/mcp"
	"composer/internal/memory"
	"composer/internal/opencode"
	"composer/internal/peers"
	"composer/internal/presence"
	"composer/internal/process"
	"composer/internal/projects"
	"composer/internal/provider"
	"composer/internal/remote"
	"composer/internal/servers"
	"composer/internal/service"
	"composer/internal/session"
	"composer/internal/storage/sqlite"
	"composer/internal/terminal"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// runtimeEventsChannel carries batches of runtime events. Emitting one IPC
// message per streamed token made the webview re-render per token; batches
// are flushed every eventFlushInterval with consecutive deltas pre-merged.
const runtimeEventsChannel = "agent:events"

const eventFlushInterval = 16 * time.Millisecond

const eventBatchLimit = 256

const serversChangedChannel = "servers:changed"

const quotaChangedChannel = "usage:quota"

const orchestratorSpawnedChannel = "orchestrator:spawned"

const historyChangedChannel = "history:changed"

const providersChangedChannel = "providers:changed"

// projectsChangedChannel tells the window its saved project list changed
// somewhere else, such as a folder added from the phone.
const projectsChangedChannel = "projects:changed"

// cliUpdateChannel tells the window a newer Claude Code release is published,
// so it can offer the update. Nothing installs from this event alone.
const cliUpdateChannel = "cli:update-available"

type App struct {
	ctx           context.Context
	registry      *provider.Registry
	manager       *session.Manager
	coordinator   *session.Coordinator
	workspaces    *session.Workspaces
	spawner       *session.Spawner
	orchestrator  *session.Constructor
	usage            *session.UsageTracker
	quota            *claude.QuotaSource
	opencodeQuota    *opencode.GoQuotaSource
	antigravityQuota *antigravity.QuotaSource
	accountQuota     *accountQuotas
	scanner       *servers.Scanner
	devservers    *devserver.Manager
	control       *devserver.Control
	historyStore  *history.Store
	recorder      *history.Recorder
	projects      *projects.Store
	attachments   *attachments.Store
	memory        *memory.Store
	remoteServer   *remote.Server
	deviceIdentity *peers.IdentityStore
	peerStore      *peers.Store
	peerManager    *peers.Manager
	peerState      *peerState
	mcpServer      *mcp.Server
	terminals      *terminal.Manager
	terminalServer *terminal.Server
	browsers       *browser.Manager
	browserServer  *browser.Server
	artifactSrv    *artifactMediaServer
	artifactWatch  artifactWatcher
	secrets        *secretBroker
	stopFeed       func()

	// headless is set when the app runs without a window (see headless.go).
	// Window-bound calls check it, since Wails' runtime exits the process when
	// handed a context it did not create.
	headless bool
	// requestStop ends a headless run; nil in the desktop app.
	requestStop func(reason string)

	db             *sqlite.DB
	sessionService *service.SessionService
	taskService    *service.TaskService
	prefService    *service.PreferenceService
	activityRepo   *sqlite.ActivityRepo
	prefRepo       *sqlite.PreferenceRepo
	wallpaperRepo  *sqlite.WallpaperRepo
	activity       *activity.Tracker
	presence       *presence.Tracker
	bots           *bots.Engine
	botsMCP        *botsmcp.Server
	tray           *systemTray
	titles          chatTitles
	appUpdater      *appUpdaterState
	warmingAgModels atomic.Bool
	forceQuit       atomic.Bool
	activeOps       atomic.Int32
	quotaMsgMu      sync.Mutex
	quotaTurnMsg    map[string]string
	emitHook        func(name string, data ...interface{})
}

func NewApp() *App {
	registry := provider.NewRegistry(drivers.All()...)
	// Applied before anything probes, so a preferred model saved in an earlier
	// run is already in effect for the first CLI detection.
	registry.UsePrefs(provider.NewPrefs(configRoot()))
	registry.UseAccounts(provider.NewAccounts(configRoot()))
	antigravity.InitAccountModelsCache(filepath.Join(configRoot(), "account_models.json"))
	manager := session.NewManager(registry)
	workspaces := session.NewWorkspaces()
	coordinator := session.NewCoordinator(manager)
	spawner := session.NewSpawner(manager, workspaces)

	store := history.New(historyRoot())
	recorder := history.NewRecorder(store)

	devservers := devserver.NewManager()

	// Persistence is attached rather than built in, so the session layer stays
	// testable without a filesystem.
	manager.SetRecorder(recorder)
	coordinator.SetSink(recorder)
	spawner.SetTracker(history.NewTracker(recorder, coordinator))
	constructor := session.NewConstructor(manager, coordinator, spawner, workspaces)
	constructor.SetResumeResolver(recorder.ResumeID)

	var db *sqlite.DB
	var sessionService *service.SessionService
	var taskService *service.TaskService
	var prefService *service.PreferenceService
	var activityRepo *sqlite.ActivityRepo
	var prefRepo *sqlite.PreferenceRepo
	var wallpaperRepo *sqlite.WallpaperRepo

	if d, err := sqlite.Open(filepath.Join(configRoot(), "composer.db")); err == nil {
		db = d
		sRepo := sqlite.NewSessionRepo(d)
		tRepo := sqlite.NewTaskRepo(d)
		provRepo := sqlite.NewProviderRepo(d)
		prefRepo = sqlite.NewPreferenceRepo(d)
		activityRepo = sqlite.NewActivityRepo(d)
		wallpaperRepo = sqlite.NewWallpaperRepo(d)

		sessionService = service.NewSessionService(sRepo)
		taskService = service.NewTaskService(tRepo)
		prefService = service.NewPreferenceService(prefRepo, provRepo)
	} else {
		fmt.Printf("Warning: failed to initialize SQLite database: %v\n", err)
	}

	control := devserver.NewControl(devservers)
	if taskService != nil {
		control.SetTaskService(taskService)
	}

	if sessionService != nil {
		store.SetMetadataFallback(func(threadID string) (history.SessionFallback, bool) {
			rec, err := sessionService.GetSession(context.Background(), threadID)
			if err != nil || rec == nil {
				return history.SessionFallback{}, false
			}
			title := rec.CustomName
			if title == "" {
				title = rec.Title
			}
			return history.SessionFallback{
				Cwd:      rec.ProjectPath,
				Driver:   domain.DriverKind(rec.Driver),
				Model:    rec.Model,
				ResumeID: rec.CLISessionID,
				Title:    title,
			}, true
		})
		recorder.OnProviderSession(func(threadID, providerSessionID string) {
			_ = sessionService.UpdateCLISession(context.Background(), threadID, providerSessionID)
		})
	}

	projectsStore := projects.New(configRoot())
	manager.SetAccountResolver(defaultAccountResolver(registry, projectsStore))
	remoteServer := remote.NewServer(4545, manager, coordinator, constructor, spawner, projectsStore, recorder, store)
	if profileName() != "" {
		remoteServer.ServeLocally(4546)
	}
	remoteServer.SetStoragePath(filepath.Join(configRoot(), "remote_auth.json"))

	var quotaSource *claude.QuotaSource
	if cfgDir := claudeConfigDir(registry); cfgDir != "" {
		quotaSource = claude.NewAccountQuotaSource(cfgDir)
	} else {
		quotaSource = claude.NewQuotaSource("")
	}

	app := &App{
		registry:       registry,
		manager:        manager,
		coordinator:    coordinator,
		workspaces:     workspaces,
		spawner:        spawner,
		orchestrator:   constructor,
		usage:            session.NewUsageTracker(),
		quota:            quotaSource,
		opencodeQuota:    opencode.NewGoQuotaSource(),
		antigravityQuota: antigravity.NewAccountQuotaSource(domain.DefaultAccountID, "", func() string {
			return registry.Settings(domain.DriverAntigravity).BinaryPath
		}),
		accountQuota:     &accountQuotas{sources: make(map[string]*claude.QuotaSource), agSources: make(map[string]*antigravity.QuotaSource)},
		scanner:        servers.NewScanner(),
		devservers:     devservers,
		control:        control,
		historyStore:   store,
		recorder:       recorder,
		projects:       projectsStore,
		attachments:    attachments.New(filepath.Join(configRoot(), "attachments")),
		memory:         memory.New(filepath.Join(configRoot(), "memory")),
		remoteServer:   remoteServer,
		db:             db,
		sessionService: sessionService,
		taskService:    taskService,
		prefService:    prefService,
		activityRepo:   activityRepo,
		prefRepo:       prefRepo,
		wallpaperRepo:  wallpaperRepo,
		terminals:      terminal.NewManager(),
		browsers:       browser.NewManager(filepath.Join(configRoot(), "browser-profile")),
		appUpdater:     newAppUpdater(),
	}
	app.artifactSrv = newArtifactMediaServer(app)
	app.secrets = newSecretBroker(app)
	app.initPeers()
	app.initBots()
	if activityRepo != nil {
		app.activity = activity.NewTracker(activityRepo, app.activityThread)
	}
	registry.UseSnapshotCache(filepath.Join(configRoot(), "provider_snapshots.json"), func() {
		app.emit(providersChangedChannel)
	})
	app.wireRemote()
	manager.SetRefExpander(app.expandChatRefs)
	return app
}

// configRoot is where Composer keeps everything it remembers between runs,
// falling back to the working directory when the user config dir is unavailable.
func configRoot() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "composer"+profileSuffix())
	}
	return ".composer"
}

// historyRoot resolves where sessions are stored.
func historyRoot() string {
	return filepath.Join(configRoot(), "history")
}

func (a *App) startup(ctx context.Context) {
	traceStartup("wails startup")
	a.ctx = ctx
	runtime.WindowShow(ctx)
	a.startCore(ctx)
	traceStartup("core ready")
}

// startCore brings up everything that does not need a window: stored history,
// the phone gateway, and the event feed. The desktop and headless modes share it.
func (a *App) startCore(ctx context.Context) {
	if reaped := process.ReapOrphans(filepath.Join(configRoot(), "process_ledger.json")); reaped > 0 {
		logger.Infof("Process", "Reaped %d orphaned CLI child process(es) from previous session", reaped)
	}
	a.enableManagedServers()
	traceStartup("managed servers")
	a.rehydrateFromHistory()
	traceStartup("history rehydrated")
	a.startActivity()
	traceStartup("activity started")
	go a.watchClaudeUpdates(ctx)
	if a.remoteServer != nil {
		a.wireRemote()
		_ = a.remoteServer.Start(ctx)
		traceStartup("remote started")
	}
	a.mcpServer = mcp.NewServer(&appMCPBackend{app: a})
	a.mcpServer.SetVersion(AppVersion)
	if endpoint, err := a.mcpServer.Start(ctx); err != nil {
		logger.Errorf("App", "Failed to start loopback MCP server: %v", err)
	} else {
		logger.Infof("App", "Loopback MCP server bound to %s", endpoint)
		a.manager.SetMCPProvider(&appMCPProvider{app: a, server: a.mcpServer})
	}
	a.manager.SetHostNoteProvider(a.buildHostRuntimeNote)
	traceStartup("mcp server started")
	a.terminalServer = terminal.NewServer(a.terminals)
	if wsURL, _, err := a.terminalServer.Start(ctx); err != nil {
		logger.Errorf("App", "Failed to start loopback terminal server: %v", err)
	} else {
		logger.Infof("App", "Loopback terminal server bound to %s", wsURL)
	}
	traceStartup("terminal server started")
	a.browserServer = browser.NewServer(a.browsers)
	if wsURL, _, err := a.browserServer.Start(ctx); err != nil {
		logger.Errorf("App", "Failed to start loopback browser server: %v", err)
	} else {
		logger.Infof("App", "Loopback browser server bound to %s", wsURL)
	}
	traceStartup("browser server started")
	if a.artifactSrv != nil {
		if err := a.artifactSrv.Start(); err != nil {
			logger.Errorf("App", "Failed to start artifact media server: %v", err)
		}
	}
	if a.terminalServer != nil {
		a.terminalServer.SetRemoteDialer(a.dialRemoteTerminal)
	}
	a.startPeers(ctx)
	traceStartup("peers started")
	a.startBots()
	a.startTray()
	traceStartup("artifact server started")
	a.orchestrator.SetOnSpawn(func(result session.SpawnResult) {
		if a.sessionService != nil {
			for _, task := range result.Tasks {
				branch := ""
				if task.Worktree != nil {
					branch = task.Worktree.Branch
				}
				_ = a.sessionService.CreateSession(a.ctx, task.ThreadID, task.Title, task.Dir(result.Workspace.Cwd), string(task.Driver), task.Model, branch)
			}
		}
		a.emit(orchestratorSpawnedChannel, result)
	})

	a.devservers.OnChange(func() {
		a.emit(serversChangedChannel)
	})

	a.quota.OnUpdate(func() {
		limits, fetchedAt, err := a.quota.Snapshot()
		a.usage.SetLimits(domain.DriverClaude, limits, fetchedAt)
		if err != nil {
			a.usage.SetQuotaError(domain.DriverClaude, err.Error())
		}
		a.emit(quotaChangedChannel)
	})
	a.opencodeQuota.OnUpdate(func() {
		goLimits, goFetchedAt, goErr := a.opencodeQuota.Snapshot()
		a.usage.SetLimits(domain.DriverOpenCode, goLimits, goFetchedAt)
		if goErr != nil && !errors.Is(goErr, opencode.ErrNoGoCredentials) {
			a.usage.SetQuotaError(domain.DriverOpenCode, goErr.Error())
		}
		a.emit(quotaChangedChannel)
	})
	if a.antigravityQuota != nil {
		a.antigravityQuota.OnUpdate(func() {
			agLimits, agFetchedAt, agErr := a.antigravityQuota.Snapshot()
			a.usage.SetAccountLimits(domain.DriverAntigravity, domain.DefaultAccountID, agLimits, agFetchedAt)
			if agErr != nil && !errors.Is(agErr, antigravity.ErrNoCredentials) {
				a.usage.SetAccountQuotaError(domain.DriverAntigravity, domain.DefaultAccountID, agErr.Error())
			}
			a.emit(quotaChangedChannel)
		})
	}

	if a.recorder != nil {
		a.recorder.OnChanged(func() {
			a.emit(historyChangedChannel)
		})
	}

	events, cancel := a.manager.Bus().Subscribe()
	a.stopFeed = cancel

	go a.pumpEvents(ctx, events)
	go a.prewarmAccountModels(ctx)
	go a.watchAppUpdates(ctx)
	go a.watchQuotaUpdates(ctx)
	go a.watchIdle(ctx)
}

const quotaAutoRefreshInterval = 10 * time.Minute

func (a *App) watchQuotaUpdates(ctx context.Context) {
	ticker := time.NewTicker(quotaAutoRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.RefreshUsage()
		}
	}
}

func (a *App) prewarmAccountModels(ctx context.Context) {
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return
	}
	a.warmAntigravityAccountModels(ctx)
}

type streamKey struct {
	threadID string
	turnID   string
	itemID   string
	kind     domain.EventKind
}

func claudeConfigDir(registry *provider.Registry) string {
	if registry != nil {
		for k, v := range registry.Settings(domain.DriverClaude).Env {
			if strings.EqualFold(k, "CLAUDE_CONFIG_DIR") && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
}

// pumpEvents feeds every runtime event to the backend observers immediately
// and forwards them to the webview in batches.
func (a *App) pumpEvents(ctx context.Context, events <-chan domain.RuntimeEvent) {
	ticker := time.NewTicker(eventFlushInterval)
	defer ticker.Stop()
	batch := make([]domain.RuntimeEvent, 0, eventBatchLimit)
	deltaIndex := make(map[streamKey]int)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		a.emit(runtimeEventsChannel, batch)
		batch = make([]domain.RuntimeEvent, 0, eventBatchLimit)
		clear(deltaIndex)
	}

	for {
		select {
		case event, ok := <-events:
			if !ok {
				flush()
				return
			}
			a.observe(event)
			if a.headless {
				// No window to batch for; the phone gateway has its own feed.
				continue
			}
			if isCoalescableDelta(event) {
				key := streamKey{
					threadID: event.ThreadID,
					turnID:   event.TurnID,
					itemID:   event.ItemID,
					kind:     event.Kind,
				}
				if idx, exists := deltaIndex[key]; exists {
					batch[idx].Text += event.Text
					batch[idx].Seq = event.Seq
					continue
				}
				deltaIndex[key] = len(batch)
				batch = append(batch, event)
			} else {
				for k := range deltaIndex {
					if k.threadID == event.ThreadID {
						delete(deltaIndex, k)
					}
				}
				batch = append(batch, event)
			}
			if len(batch) >= eventBatchLimit {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func isCoalescableDelta(event domain.RuntimeEvent) bool {
	return event.Delta && (event.Kind == domain.EventAgentMessage || event.Kind == domain.EventAgentThought)
}

func (a *App) observe(event domain.RuntimeEvent) {
	if event.Kind == domain.EventAgentMessage || event.Kind == domain.EventAgentThought {
		logger.Debugf("EventBus", "kind=%s thread=%s delta=%v len=%d", event.Kind, event.ThreadID, event.Delta, len(event.Text))
	} else if event.Kind == domain.EventToolCall || event.Kind == domain.EventToolResult {
		name := ""
		if event.Tool != nil {
			name = event.Tool.Name
		}
		logger.Infof("EventBus", "kind=%s thread=%s tool=%s", event.Kind, event.ThreadID, name)
	} else {
		logger.Infof("EventBus", "kind=%s thread=%s turn=%s err=%s", event.Kind, event.ThreadID, event.TurnID, event.Error)
	}

	a.usage.Observe(event)
	a.activity.Observe(event)
	// Held until a spawn claims it, so the discussion that produced a
	// plan is stored with the agents that plan created.
	a.coordinator.Observe(event)
	// The Orchestrator constructor: executes coordinator plans itself
	// rather than returning JSON for the frontend to format.
	a.orchestrator.Observe(event)
	a.trackTaskState(event)
	a.observeArtifactEvent(event)
	a.observeQuotaEvent(event)
	if !strings.HasPrefix(event.ThreadID, "bot-") && a.bots != nil {
		switch event.Kind {
		case domain.EventTurnStarted:
			a.bots.NotifyInteractiveTurnStarted()
		case domain.EventTurnCompleted, domain.EventTurnFailed, domain.EventUserMessage:
			a.bots.NotifyInteractiveActivity()
		}
	}
	if event.Kind == domain.EventUserMessage {
		a.noteChatMessage(event)
	}
}

func (a *App) domReady(ctx context.Context) {
	traceStartup("dom ready")
	runtime.WindowShow(ctx)
	go a.syncAppIcon()
	go func() {
		if a.browsers == nil {
			return
		}
		for i := 0; i < 20; i++ {
			if hwnd := primaryWindowHWND(); hwnd != 0 {
				a.browsers.SetParentWindow(hwnd)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
}

// trackTaskState keeps a task's stored state in step with its turns, so a
// reopened session shows what finished rather than everything stuck at running.
func (a *App) trackTaskState(event domain.RuntimeEvent) {
	var state domain.TaskState
	switch event.Kind {
	case domain.EventTurnCompleted:
		state = domain.TaskComplete
	case domain.EventTurnFailed:
		state = domain.TaskFailed
	default:
		return
	}

	a.workspaces.SetState(event.ThreadID, state)
	a.recorder.UpdateTaskState(event.ThreadID, state, "")
	if workspaceID, ok := a.recorder.WorkspaceOf(event.ThreadID); ok {
		a.recorder.TouchTask(workspaceID, event.ThreadID, event.At)
	}
	if a.sessionService != nil {
		status := "completed"
		if state == domain.TaskFailed {
			status = "failed"
		}
		_ = a.sessionService.UpdateStatus(a.ctx, event.ThreadID, status)
	}
}

// shutdown stops every agent CLI so none outlive the window.
func (a *App) closeLocalServers() {
	ctx, cancel := context.WithTimeout(context.Background(), localServerCloseWait)
	defer cancel()
	var closing sync.WaitGroup
	closeServer := func(closeFn func(context.Context) error) {
		closing.Add(1)
		go func() {
			defer closing.Done()
			_ = closeFn(ctx)
		}()
	}
	if a.mcpServer != nil {
		closeServer(a.mcpServer.Close)
	}
	if a.terminalServer != nil {
		closeServer(a.terminalServer.Close)
	}
	if a.browserServer != nil {
		closeServer(a.browserServer.Close)
	}
	if a.artifactSrv != nil {
		closeServer(a.artifactSrv.Close)
	}
	closing.Wait()
}

const localServerCloseWait = time.Second

func (a *App) shutdown(ctx context.Context) {
	if !bindingsBuild && !a.headless && !a.updatingForInstall() && a.keepRunningOnClose() && a.ownsGateway() {
		a.handOffToBackground()
	}
	if a.remoteServer != nil {
		a.remoteServer.Stop()
	}
	a.stopPeers()
	a.closeLocalServers()
	if a.terminals != nil {
		a.terminals.CloseAll()
	}
	if a.browsers != nil {
		a.browsers.CloseAll()
	}
	if a.stopFeed != nil {
		a.stopFeed()
	}
	a.stopTray()
	a.stopBots()
	a.manager.StopAll(ctx)
	a.devservers.StopAll()
	a.control.Close()
	// Last write wins the race with process exit: buffered transcript tails are
	// only durable once this returns.
	if a.recorder != nil {
		_ = a.recorder.Close()
	}
	a.closeTitles()
	a.attachments.Cleanup()
	_ = a.activity.Close()
	if a.db != nil {
		_ = a.db.Close()
	}
}

// resolveCwd returns an explicit directory, or the active project when a caller
// sends no directory. It deliberately does not fall back to the app's launch
// directory: a desktop app is commonly started from a user home directory,
// which is never an implicit project choice.
//
// Defaulting here rather than in the frontend means every path into the session
// layer — orchestrator, spawn, and anything added later — lands in the chosen
// project without each one having to remember to ask for it.
func (a *App) resolveCwd(requested string) string {
	if requested = strings.TrimSpace(requested); requested != "" {
		return filepath.Clean(requested)
	}
	if a.projects != nil {
		if act := a.projects.ActivePath(); act != "" {
			return act
		}
	}
	return ""
}

// requireCwd turns a missing or stale project selection into a useful UI error
// before a provider can silently inherit Composer's process directory.
func (a *App) requireCwd(requested string) (string, error) {
	cwd := a.resolveCwd(requested)
	if cwd == "" {
		return "", fmt.Errorf("choose a project folder before starting an agent")
	}
	info, err := os.Stat(cwd)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("working directory is unavailable: %s", cwd)
	}
	return cwd, nil
}

func (a *App) beginActiveOp() func() {
	if a == nil {
		return func() {}
	}
	a.activeOps.Add(1)
	var once sync.Once
	return func() {
		once.Do(func() { a.activeOps.Add(-1) })
	}
}

// generalChatDir returns an isolated scratch folder under configRoot for
// general "No project" agent chats so they never run in Desktop or the app dir.
func (a *App) generalChatDir() string {
	dir := filepath.Join(configRoot(), "scratch")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}
