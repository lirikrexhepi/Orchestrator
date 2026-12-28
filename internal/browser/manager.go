package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"composer/internal/logger"
	"composer/internal/process"
)

var (
	// ErrTabNotFound is returned when a requested tab session does not exist.
	ErrTabNotFound = errors.New("browser tab not found")
	// ErrBrowserClosed is returned when the browser manager is stopped.
	ErrBrowserClosed = errors.New("browser manager is closed")
)

var devToolsWsRegex = regexp.MustCompile(`DevTools listening on (ws://[^\s\r\n]+)`)

const desktopChromeUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

const stealthInitScript = `
(function() {
	try {
		delete Object.getPrototypeOf(navigator).webdriver;
	} catch (e) {}
	try {
		Object.defineProperty(navigator, 'webdriver', {
			get: () => undefined,
			configurable: true,
		});
	} catch (e) {}

	if (!window.chrome) {
		window.chrome = {};
	}
	if (!window.chrome.app) {
		window.chrome.app = {
			isInstalled: false,
			InstallState: { DISABLED: 'disabled', INSTALLED: 'installed', NOT_INSTALLED: 'not_installed' },
			RunningState: { CANNOT_RUN: 'cannot_run', READY_TO_RUN: 'ready_to_run', RUNNING: 'running' }
		};
	}
	if (!window.chrome.runtime) {
		window.chrome.runtime = {
			OnInstalledReason: { CHROME_UPDATE: 'chrome_update', INSTALL: 'install', SHARED_MODULE_UPDATE: 'shared_module_update', UPDATE: 'update' },
			OnRestartRequiredReason: { APP_UPDATE: 'app_update', OS_UPDATE: 'os_update', PERIODIC: 'periodic' },
			PlatformArch: { ARM: 'arm', ARM64: 'arm64', MIPS: 'mips', MIPS64: 'mips64', X86_32: 'x86-32', X86_64: 'x86-64' },
			PlatformNaclArch: { ARM: 'arm', MIPS: 'mips', MIPS64: 'mips64', X86_32: 'x86-32', X86_64: 'x86-64' },
			PlatformOs: { ANDROID: 'android', CROS: 'cros', LINUX: 'linux', MAC: 'mac', OPENBSD: 'openbsd', WIN: 'win' },
			RequestUpdateCheckStatus: { NO_UPDATE: 'no_update', THROTTLED: 'throttled', UPDATE_AVAILABLE: 'update_available' }
		};
	}

	if (!navigator.plugins || navigator.plugins.length === 0) {
		const plugins = [
			{ name: 'Chrome PDF Viewer', filename: 'internal-pdf-viewer', description: 'Portable Document Format' },
			{ name: 'Chromium PDF Viewer', filename: 'internal-pdf-viewer', description: 'Portable Document Format' },
			{ name: 'Microsoft Edge PDF Viewer', filename: 'internal-pdf-viewer', description: 'Portable Document Format' },
			{ name: 'PDF Viewer', filename: 'internal-pdf-viewer', description: 'Portable Document Format' },
			{ name: 'WebKit built-in PDF', filename: 'internal-pdf-viewer', description: 'Portable Document Format' }
		];
		try {
			Object.defineProperty(navigator, 'plugins', {
				get: () => plugins,
				configurable: true,
			});
		} catch (e) {}
	}
	if (!navigator.languages || navigator.languages.length === 0) {
		try {
			Object.defineProperty(navigator, 'languages', {
				get: () => ['en-US', 'en'],
				configurable: true,
			});
		} catch (e) {}
	}
})();
`

// SessionInfo holds the public state of a single CDP browser tab.
type SessionInfo struct {
	ID           string `json:"id"`
	ThreadID     string `json:"threadId"`
	URL          string `json:"url"`
	Title        string `json:"title"`
	Favicon      string `json:"favicon,omitempty"`
	Cursor       string `json:"cursor,omitempty"`
	Loading      bool   `json:"loading"`
	CanGoBack    bool   `json:"canGoBack"`
	CanGoForward bool   `json:"canGoForward"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

// MouseEvent represents pointer interactions forwarded to CDP.
type MouseEvent struct {
	Type       string  `json:"type"` // "mouseMoved", "mousePressed", "mouseReleased", "mouseWheel"
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Button     string  `json:"button"`  // "none", "left", "middle", "right"
	Buttons    int     `json:"buttons"` // bitmask: 1=left, 2=right, 4=middle
	ClickCount int     `json:"clickCount"`
	DeltaX     float64 `json:"deltaX"`
	DeltaY     float64 `json:"deltaY"`
	Modifiers  int     `json:"modifiers"` // Alt=1, Ctrl=2, Meta=4, Shift=8
}

// KeyEvent represents keyboard interactions forwarded to CDP.
type KeyEvent struct {
	Type                  string `json:"type"` // "keyDown", "keyUp", "rawKeyDown", "char"
	Key                   string `json:"key"`
	Code                  string `json:"code"`
	Text                  string `json:"text"`
	UnmodifiedText        string `json:"unmodifiedText"`
	WindowsVirtualKeyCode int    `json:"windowsVirtualKeyCode"`
	NativeVirtualKeyCode  int    `json:"nativeVirtualKeyCode"`
	Modifiers             int    `json:"modifiers"`
}

// AgentAction represents a live browser interaction performed by an agent,
// streamed over WebSocket so the UI can render a real-time cursor and ripple overlay.
type AgentAction struct {
	Kind       string  `json:"kind"` // "move", "click", "drag_start", "drag_move", "drag_end", "wheel", "scroll", "type", "key", "navigate", "screenshot"
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	ToX        float64 `json:"toX,omitempty"`
	ToY        float64 `json:"toY,omitempty"`
	Button     string  `json:"button,omitempty"`
	Label      string  `json:"label,omitempty"`
	DurationMs int     `json:"durationMs,omitempty"`
	Timestamp  int64   `json:"timestamp"`
}

// ConsoleEntry records a browser console message, uncaught exception, or failed network request.
type ConsoleEntry struct {
	Level     string `json:"level"` // "log", "info", "warn", "error", "exception", "network"
	Text      string `json:"text"`
	URL       string `json:"url,omitempty"`
	Line      int    `json:"line,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

type tabEvent struct {
	isBinary    bool
	binary      []byte
	state       SessionInfo
	agentAction *AgentAction
	err         string
}

type tab struct {
	id             string
	threadID       string
	targetID       string
	sessionID      string
	url            string
	title          string
	favicon        string
	faviconURL     string
	cursor         string
	lastCursorAt   time.Time
	cursorInFlight bool
	loading        bool
	canGoBack      bool
	canGoForward   bool
	width          int
	height         int
	dpr            float64
	paused         bool
	lastFrame      []byte
	consoleLogs         []ConsoleEntry
	consoleCursor       int
	droppedConsole      int
	networkLogs         []NetworkLogEntry
	droppedNetwork      int
	inflightRequests    map[string]trackedRequest
	lastNetworkActivity time.Time
	domReady            bool
	loadComplete        bool
	dialogPolicy        DialogPolicy
	pendingDialog       *DialogEvent
	dialogEvents        []DialogEvent
	dialogCursor        int
	downloadDir         string
	downloads           []DownloadEntry
	pendingDownloads    []DownloadEntry
	subscribers         map[chan tabEvent]struct{}
	closed              bool
	native              nativeTabBackend
	nativeMu            sync.RWMutex
	wakeMu              sync.Mutex
	asleep              atomic.Bool
	shown               atomic.Bool
	initScripts         atomic.Int32
	lastUsed            atomic.Int64
	lastAgentPing       time.Time
	chooserGuard        *time.Timer
	recorder            *tabRecorder
	mu                  sync.RWMutex
}

func (t *tab) sendEvent(ev tabEvent) {
	if t == nil {
		return
	}
	t.mu.RLock()
	if t.closed || t.subscribers == nil {
		t.mu.RUnlock()
		return
	}
	for ch := range t.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
	t.mu.RUnlock()
}

func (t *tab) sendFrame(jpegBytes []byte) bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	if t.closed || t.subscribers == nil || len(t.subscribers) == 0 || t.paused {
		t.lastFrame = nil
		t.mu.Unlock()
		return false
	}
	t.lastFrame = jpegBytes
	for ch := range t.subscribers {
		select {
		case ch <- tabEvent{isBinary: true, binary: jpegBytes}:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- tabEvent{isBinary: true, binary: jpegBytes}:
			default:
			}
		}
	}
	t.mu.Unlock()
	return true
}

func (t *tab) closeSubscribers() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if !t.closed {
		t.closed = true
		for ch := range t.subscribers {
			close(ch)
		}
		t.subscribers = nil
		t.lastFrame = nil
	}
	t.mu.Unlock()
}

func (t *tab) info() SessionInfo {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return SessionInfo{
		ID:           t.id,
		ThreadID:     t.threadID,
		URL:          t.url,
		Title:        t.title,
		Favicon:      t.favicon,
		Cursor:       t.cursor,
		Loading:      t.loading,
		CanGoBack:    t.canGoBack,
		CanGoForward: t.canGoForward,
		Width:        t.width,
		Height:       t.height,
	}
}

// Manager lazily manages native WebView2 child tabs (when attached to a Windows parent HWND)
// or falls back to a headless Chromium instance multiplexed via CDP.
type Manager struct {
	profileDir     string
	downloadRoot   string
	isTempProfile  bool
	anchorTargetID string

	native     nativeHostBackend
	mu         sync.Mutex
	proc       *process.Process
	cdp        *CDPClient
	tabs       map[string]*tab
	nextTabNum int
	idleTimer  *time.Timer
	isClosed   bool
}

// NewManager creates a browser manager configured with a profile directory.
// It does NOT launch a browser until the first tab is opened.
func NewManager(profileDir string) *Manager {
	m := &Manager{
		profileDir: profileDir,
		tabs:       make(map[string]*tab),
	}
	m.native = newNativeHost(m, profileDir)
	return m
}

// SetParentWindow attaches the main desktop window HWND so native child WebView2 tabs can be embedded.
func (m *Manager) SetParentWindow(hwnd uintptr) {
	if m != nil && m.native != nil {
		m.native.SetParentWindow(hwnd)
	}
}

// Mode reports "native" when embedded OS WebView2 child HWNDs are active, or "screencast" otherwise.
func (m *Manager) Mode() string {
	if m != nil && m.native != nil && m.native.Available() {
		return "native"
	}
	return "screencast"
}

func (m *Manager) tabCaller(id string) (*tab, cdpCaller, error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	cdp := m.cdp
	m.mu.Unlock()
	if !ok || t == nil {
		return nil, nil, ErrTabNotFound
	}
	t.touch()
	if err := m.wake(t, true); err != nil {
		return nil, nil, err
	}
	if t.nativeTab() != nil {
		return t, t.nativeTab().Caller(), nil
	}
	if cdp == nil {
		return nil, nil, ErrBrowserClosed
	}
	return t, cdp, nil
}

func (m *Manager) ensureChromiumLocked(ctx context.Context) error {
	if m.isClosed {
		return ErrBrowserClosed
	}
	if m.cdp != nil && m.proc != nil {
		if !m.cdp.Alive() {
			m.stopChromiumLocked()
		} else {
			select {
			case <-m.proc.Done():
				// Process died unexpectedly, clean up state
				m.stopChromiumLocked()
			case <-m.cdp.Done():
				m.stopChromiumLocked()
			default:
				return nil
			}
		}
	}

	execPath, err := FindChromium()
	if err != nil {
		return err
	}

	profile := m.profileDir
	if profile == "" {
		tempDir, err := os.MkdirTemp("", "orchestrator-chrome-profile-*")
		if err != nil {
			return fmt.Errorf("failed to create temp browser profile: %w", err)
		}
		profile = tempDir
		m.isTempProfile = true
		m.profileDir = profile
	}
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return fmt.Errorf("failed to create browser profile directory: %w", err)
	}

	// Clean stale SingletonLock / SingletonSocket / SingletonCookie before launch when no process is tracked.
	if m.proc == nil && !m.isTempProfile {
		if cleanStaleProfileLocks(profile) {
			logger.Infof("BrowserManager", "Removed stale Chromium lock files in %s", profile)
		}
	}

	wsURL, lockFailure, err := m.launchChromiumLocked(ctx, execPath, profile, false)
	if err != nil && lockFailure && !m.isTempProfile {
		logger.Warnf("BrowserManager", "Chromium exited with profile lock error (%v), cleaning locks and retrying...", err)
		_ = cleanStaleProfileLocks(profile)
		wsURL, lockFailure, err = m.launchChromiumLocked(ctx, execPath, profile, false)
		if err != nil && lockFailure {
			// Persistent profile is genuinely locked by another active Chromium instance; fall back cleanly to a temp profile.
			tempDir, tempErr := os.MkdirTemp("", "orchestrator-chrome-profile-*")
			if tempErr == nil {
				logger.Warnf("BrowserManager", "Persistent profile %s remains locked, falling back to temp profile %s", profile, tempDir)
				m.isTempProfile = true
				m.profileDir = tempDir
				wsURL, _, err = m.launchChromiumLocked(ctx, execPath, tempDir, false)
			}
		}
	}
	if err != nil && !lockFailure {
		// Fall back once to software rendering if GPU initialization failed on this system.
		logger.Warnf("BrowserManager", "Chromium GPU launch failed (%v), retrying with --disable-gpu", err)
		wsURL, _, err = m.launchChromiumLocked(ctx, execPath, m.profileDir, true)
	}
	if err != nil {
		return err
	}

	cdpClient, err := DialCDP(ctx, wsURL)
	if err != nil {
		m.stopChromiumLocked()
		return fmt.Errorf("failed to connect to chromium CDP: %w", err)
	}
	m.cdp = cdpClient

	// Query and establish an internal anchor page target so headless Chrome never exits when user tabs close
	var targetsResult struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
		} `json:"targetInfos"`
	}
	targetsCtx, targetsCancel := context.WithTimeout(ctx, 3*time.Second)
	_ = m.cdp.Call(targetsCtx, "", "Target.getTargets", nil, &targetsResult)
	targetsCancel()

	for _, info := range targetsResult.TargetInfos {
		if info.Type == "page" {
			m.anchorTargetID = info.TargetID
			break
		}
	}
	if m.anchorTargetID == "" {
		var createAnchor struct {
			TargetID string `json:"targetId"`
		}
		createCtx, createCancel := context.WithTimeout(ctx, 3*time.Second)
		_ = m.cdp.Call(createCtx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &createAnchor)
		createCancel()
		m.anchorTargetID = createAnchor.TargetID
	}

	logger.Infof("BrowserManager", "Headless Chromium started (pid=%d, cdp=%s, anchor=%s)", m.proc.PID(), wsURL, m.anchorTargetID)

	// Watch for unexpected Chromium/CDP exit while tabs are open so viewers never hang black/spinning.
	watchedProc := m.proc
	watchedCDP := m.cdp
	go func() {
		select {
		case <-watchedProc.Done():
		case <-watchedCDP.Done():
		}
		m.mu.Lock()
		if m.cdp != watchedCDP && m.proc != watchedProc {
			m.mu.Unlock()
			return
		}
		stderrTail := ""
		if watchedProc != nil {
			stderrTail = strings.TrimSpace(watchedProc.StderrTail())
		}
		openTabs := make([]*tab, 0, len(m.tabs))
		for _, t := range m.tabs {
			openTabs = append(openTabs, t)
		}
		m.mu.Unlock()

		if len(openTabs) == 0 {
			return
		}
		logger.Warnf("BrowserManager", "Headless Chromium exited unexpectedly with %d open tab(s) (stderr: %s)", len(openTabs), stderrTail)
		errMsg := "Headless Chromium exited unexpectedly"
		if stderrTail != "" {
			errMsg += ": " + stderrTail
		}
		for _, t := range openTabs {
			t.mu.Lock()
			t.loading = false
			t.mu.Unlock()
			m.broadcastState(t)
			t.sendEvent(tabEvent{err: errMsg})
		}
	}()

	return nil
}

func (m *Manager) launchChromiumLocked(ctx context.Context, execPath, profile string, disableGPU bool) (string, bool, error) {
	wsURLCh := make(chan string, 1)
	var once sync.Once

	flags := []string{
		"--headless=new",
		"--remote-debugging-port=0",
		"--remote-allow-origins=*",
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--autoplay-policy=no-user-gesture-required",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
		"--disable-backgrounding-occluded-windows",
		"--disable-features=CalculateNativeWinOcclusion",
		"--disable-dev-shm-usage",
		"--window-size=1920,1080",
		"--disable-blink-features=AutomationControlled",
		"--user-agent=" + desktopChromeUserAgent,
		"--lang=en-US,en",
	}
	if disableGPU {
		flags = append(flags, "--disable-gpu", "--disable-gpu-sandbox")
	}

	spec := process.Spec{
		Command:       execPath,
		Args:          flags,
		KillTree:      true,
		DieWithParent: true,
		Stderr: func(line string) {
			if matches := devToolsWsRegex.FindStringSubmatch(line); len(matches) > 1 {
				once.Do(func() {
					wsURLCh <- matches[1]
				})
			}
		},
	}

	startAt := time.Now()
	// Chromium's lifetime is managed by Manager (idle timer / CloseAll / DieWithParent),
	// never by the short-lived caller ctx of a single Open() RPC (whose defer cancel()
	// would otherwise kill Chromium as soon as Open returns).
	proc, err := process.Start(context.Background(), spec)
	if err != nil {
		return "", false, fmt.Errorf("failed to start headless chromium: %w", err)
	}
	m.proc = proc

	select {
	case u := <-wsURLCh:
		return u, false, nil
	case <-proc.Done():
		stderrTail := proc.StderrTail()
		exitErr := proc.ExitError()
		quickExit := time.Since(startAt) <= 2*time.Second
		lockErr := isProfileLockError(stderrTail) || (quickExit && hasProfileLockFiles(profile))
		m.stopChromiumLocked()
		return "", lockErr, fmt.Errorf("chromium exited prematurely: %v (stderr: %s)", exitErr, stderrTail)
	case <-time.After(15 * time.Second):
		stderrTail := proc.StderrTail()
		m.stopChromiumLocked()
		return "", false, fmt.Errorf("timed out waiting for DevTools WebSocket URL from chromium (stderr: %s)", stderrTail)
	case <-ctx.Done():
		m.stopChromiumLocked()
		return "", false, ctx.Err()
	}
}

var profileLockFiles = []string{"SingletonLock", "SingletonSocket", "SingletonCookie"}

func hasProfileLockFiles(profileDir string) bool {
	if profileDir == "" {
		return false
	}
	for _, name := range profileLockFiles {
		if _, err := os.Lstat(filepath.Join(profileDir, name)); err == nil {
			return true
		}
	}
	return false
}

func cleanStaleProfileLocks(profileDir string) bool {
	if profileDir == "" {
		return false
	}
	singletonPath := filepath.Join(profileDir, "SingletonLock")
	if target, err := os.Readlink(singletonPath); err == nil && target != "" {
		if isLiveSingletonTarget(target) {
			return false
		}
	}
	removed := false
	for _, name := range profileLockFiles {
		p := filepath.Join(profileDir, name)
		if _, err := os.Lstat(p); err == nil {
			if rmErr := os.Remove(p); rmErr == nil {
				removed = true
			}
		}
	}
	return removed
}

func isProfileLockError(stderrTail string) bool {
	if stderrTail == "" {
		return false
	}
	msg := strings.ToLower(stderrTail)
	return strings.Contains(msg, "singletonlock") ||
		strings.Contains(msg, "processsingleton") ||
		strings.Contains(msg, "profile appears to be in use") ||
		strings.Contains(msg, "in use by another") ||
		strings.Contains(msg, "cannot create a lock")
}

func (m *Manager) stopChromiumLocked() {
	m.anchorTargetID = ""
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}

	if m.cdp != nil {
		_ = m.cdp.Close()
		m.cdp = nil
	}

	if m.proc != nil {
		pid := m.proc.PID()
		_ = m.proc.Shutdown(1 * time.Second)
		m.proc = nil

		// Fallback for Windows to kill child processes in tree
		if runtime.GOOS == "windows" && pid > 0 {
			killCmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
			hideConsoleWindow(killCmd)
			_ = killCmd.Run()
		}
	}

	if m.isTempProfile && m.profileDir != "" {
		_ = os.RemoveAll(m.profileDir)
		m.profileDir = ""
		m.isTempProfile = false
	}
}

// Open creates a new browser tab, using embedded native WebView2 when available
// or falling back to headless Chromium.
func (m *Manager) Open(ctx context.Context, threadID, initialURL string, width, height int) (SessionInfo, error) {
	m.mu.Lock()
	if m.isClosed {
		m.mu.Unlock()
		return SessionInfo{}, ErrBrowserClosed
	}
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}

	if width <= 0 {
		width = 1280
	}
	if height <= 0 {
		height = 800
	}
	width = clamp(width, 200, 3840)
	height = clamp(height, 160, 2400)

	if m.native != nil && m.native.Available() {
		m.nextTabNum++
		tabID := fmt.Sprintf("tab-%d-wv2", m.nextTabNum)
		initURL := initialURL
		if initURL == "" {
			initURL = "about:blank"
		}
		t := &tab{
			id:          tabID,
			threadID:    threadID,
			sessionID:   tabID,
			url:         initURL,
			loading:     initURL != "about:blank",
			width:       width,
			height:      height,
			dpr:         1.0,
			subscribers: make(map[chan tabEvent]struct{}),
		}
		nativeHost := m.native
		m.mu.Unlock()

		nativeTab, err := nativeHost.OpenTab(ctx, t, width, height)
		if err != nil {
			return SessionInfo{}, err
		}

		m.mu.Lock()
		if m.isClosed {
			m.mu.Unlock()
			_ = nativeTab.Close()
			return SessionInfo{}, ErrBrowserClosed
		}
		t.setNative(nativeTab)
		t.touch()
		m.tabs[tabID] = t
		m.mu.Unlock()

		_ = nativeTab.Caller().Call(ctx, "", "Page.addScriptToEvaluateOnNewDocument", map[string]any{
			"source": threeHelperInitScript,
		}, nil)
		_ = m.configureDownloadBehavior(ctx, nativeTab.Caller(), "", threadID)

		if initialURL != "" && initialURL != "about:blank" {
			go func() {
				navCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_ = m.Navigate(navCtx, tabID, initialURL)
			}()
		}
		return t.info(), nil
	}
	defer m.mu.Unlock()

	if err := m.ensureChromiumLocked(ctx); err != nil {
		return SessionInfo{}, err
	}

	// 1. Create target with auto-recovery retry on dead CDP connection
	var createResult struct {
		TargetID string `json:"targetId"`
	}
	createTargetParams := map[string]any{
		"url": "about:blank",
	}
	if err := m.cdp.Call(ctx, "", "Target.createTarget", createTargetParams, &createResult); err != nil {
		stderrTail := ""
		if m.proc != nil {
			stderrTail = m.proc.StderrTail()
		}
		if isClosedCDPError(err) || !m.cdp.Alive() {
			logger.Warnf("BrowserManager", "Target.createTarget failed with closed CDP (%v), resetting and retrying once... (stderr: %s)", err, stderrTail)
			m.stopChromiumLocked()
			if recErr := m.ensureChromiumLocked(ctx); recErr != nil {
				return SessionInfo{}, fmt.Errorf("failed to recover chromium after cdp error: %w (stderr: %s)", recErr, stderrTail)
			}
			if retryErr := m.cdp.Call(ctx, "", "Target.createTarget", createTargetParams, &createResult); retryErr != nil {
				if m.proc != nil {
					stderrTail = m.proc.StderrTail()
				}
				return SessionInfo{}, fmt.Errorf("failed to create target after recovery: %w (stderr: %s)", retryErr, stderrTail)
			}
		} else {
			return SessionInfo{}, fmt.Errorf("failed to create target: %w (stderr: %s)", err, stderrTail)
		}
	}

	// 2. Attach with flatten: true
	var attachResult struct {
		SessionID string `json:"sessionId"`
	}
	attachParams := map[string]any{
		"targetId": createResult.TargetID,
		"flatten":  true,
	}
	if err := m.cdp.Call(ctx, "", "Target.attachToTarget", attachParams, &attachResult); err != nil {
		_ = m.cdp.Call(ctx, "", "Target.closeTarget", map[string]any{"targetId": createResult.TargetID}, nil)
		return SessionInfo{}, fmt.Errorf("failed to attach to target: %w", err)
	}

	m.nextTabNum++
	tabID := fmt.Sprintf("tab-%d-%s", m.nextTabNum, createResult.TargetID[:min(8, len(createResult.TargetID))])

	initURL := initialURL
	if initURL == "" {
		initURL = "about:blank"
	}

	t := &tab{
		id:          tabID,
		threadID:    threadID,
		targetID:    createResult.TargetID,
		sessionID:   attachResult.SessionID,
		url:         initURL,
		loading:     initURL != "about:blank",
		width:       width,
		height:      height,
		dpr:         1.0,
		subscribers: make(map[chan tabEvent]struct{}),
	}
	m.tabs[tabID] = t

	// 3. Enable Page, Runtime, and Network domains, focus the target, configure anti-bot stealth and device metrics
	_ = m.cdp.Call(ctx, t.sessionID, "Page.enable", nil, nil)
	_ = m.cdp.Call(ctx, t.sessionID, "Runtime.enable", nil, nil)
	_ = m.cdp.Call(ctx, t.sessionID, "Network.enable", nil, nil)
	_ = m.configureDownloadBehaviorLocked(ctx, m.cdp, t.sessionID, threadID)
	_ = m.cdp.Call(ctx, t.sessionID, "Network.setUserAgentOverride", map[string]any{
		"userAgent":      desktopChromeUserAgent,
		"acceptLanguage": "en-US,en;q=0.9",
		"platform":       "Win32",
	}, nil)
	_ = m.cdp.Call(ctx, t.sessionID, "Page.addScriptToEvaluateOnNewDocument", map[string]any{
		"source": stealthInitScript,
	}, nil)
	_ = m.cdp.Call(ctx, t.sessionID, "Page.addScriptToEvaluateOnNewDocument", map[string]any{
		"source": threeHelperInitScript,
	}, nil)
	_ = m.cdp.Call(ctx, t.sessionID, "Emulation.setFocusEmulationEnabled", map[string]any{
		"enabled": true,
	}, nil)
	_ = m.cdp.Send(t.sessionID, "Page.bringToFront", nil)
	_ = m.cdp.Call(ctx, t.sessionID, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             width,
		"height":            height,
		"deviceScaleFactor": 1.0,
		"mobile":            false,
	}, nil)

	// 4. Register event handler
	m.cdp.RegisterSession(t.sessionID, func(method string, params json.RawMessage) {
		m.handleTabCDPEvent(t, method, params)
	})

	// 5. Navigate if initial URL provided
	if initialURL != "" && initialURL != "about:blank" {
		go func() {
			navCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if navErr := m.Navigate(navCtx, tabID, initialURL); navErr != nil {
				t.sendEvent(tabEvent{err: navErr.Error()})
			}
		}()
	}

	return t.info(), nil
}

func (m *Manager) handleTabCDPEvent(t *tab, method string, params json.RawMessage) {
	switch method {
	case "Page.screencastFrame":
		var ev struct {
			Data      string `json:"data"`
			SessionID any    `json:"sessionId"`
			Metadata  struct {
				Timestamp float64 `json:"timestamp"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal(params, &ev); err != nil {
			return
		}

		// Immediate fire-and-forget ACK so Chrome/WebView2 keeps delivering frames at full rate.
		// On native WebView2, prefer SendAsync to avoid blocking or spawning a goroutine per frame.
		if ev.SessionID != nil {
			if nt := t.nativeTab(); nt != nil {
				if caller := nt.Caller(); caller != nil {
					sid := ev.SessionID
					if asyncCaller, ok := caller.(cdpAsyncSender); ok {
						_ = asyncCaller.SendAsync("", "Page.screencastFrameAck", map[string]any{
							"sessionId": sid,
						})
					} else {
						go func() {
							_ = caller.Send("", "Page.screencastFrameAck", map[string]any{
								"sessionId": sid,
							})
						}()
					}
				}
			} else {
				m.mu.Lock()
				cdp := m.cdp
				m.mu.Unlock()
				if cdp != nil {
					_ = cdp.Send(t.sessionID, "Page.screencastFrameAck", map[string]any{
						"sessionId": ev.SessionID,
					})
				}
			}
		}

		t.mu.RLock()
		hasActiveViewer := len(t.subscribers) > 0 && !t.paused
		rec := t.recorder
		url, title, w, h := t.url, t.title, t.width, t.height
		t.mu.RUnlock()

		if rec != nil {
			frameMs := rec.resolveScreencastTimeMs(ev.Metadata.Timestamp)
			rec.enqueueFrame(ev.Data, nil, frameMs, url, title, w, h, true)
		}

		if !hasActiveViewer {
			t.mu.Lock()
			t.lastFrame = nil
			t.mu.Unlock()
			return
		}

		jpegBytes, err := base64.StdEncoding.DecodeString(ev.Data)
		if err != nil {
			return
		}

		t.sendFrame(jpegBytes)

	case "Page.frameNavigated":
		var ev struct {
			Frame struct {
				ID       string `json:"id"`
				ParentID string `json:"parentId"`
				URL      string `json:"url"`
				Title    string `json:"title"`
			} `json:"frame"`
		}
		if err := json.Unmarshal(params, &ev); err == nil && ev.Frame.ParentID == "" {
			t.mu.Lock()
			t.url = ev.Frame.URL
			if ev.Frame.Title != "" {
				t.title = ev.Frame.Title
			}
			t.mu.Unlock()
			m.refreshNavHistory(t)
			m.broadcastState(t)
		}

	case "Page.navigatedWithinDocument":
		var ev struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			t.mu.Lock()
			t.url = ev.URL
			t.mu.Unlock()
			m.refreshNavHistory(t)
			m.broadcastState(t)
		}

	case "Page.frameStartedLoading":
		t.mu.Lock()
		t.loading = true
		t.domReady = false
		t.loadComplete = false
		t.mu.Unlock()
		m.broadcastState(t)

	case "Page.domContentEventFired":
		t.mu.Lock()
		t.domReady = true
		t.mu.Unlock()

	case "Page.frameStoppedLoading":
		t.mu.Lock()
		t.loading = false
		t.domReady = true
		t.loadComplete = true
		needFallback := len(t.lastFrame) == 0 && !t.paused && len(t.subscribers) > 0
		t.mu.Unlock()
		m.refreshNavHistory(t)
		m.broadcastState(t)
		go m.refreshTabFavicon(t)
		if needFallback {
			go m.pushFallbackFrame(t)
		}

	case "Page.loadEventFired":
		t.mu.Lock()
		t.domReady = true
		t.loadComplete = true
		needFallback := len(t.lastFrame) == 0 && !t.paused && len(t.subscribers) > 0
		t.mu.Unlock()
		m.refreshNavHistory(t)
		m.broadcastState(t)
		go m.refreshTabFavicon(t)
		if needFallback {
			go m.pushFallbackFrame(t)
		}

	case "Page.windowOpen":
		var ev struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(params, &ev); err == nil && ev.URL != "" {
			go func() {
				_ = m.Navigate(context.Background(), t.id, ev.URL)
			}()
		}

	case "Runtime.consoleAPICalled":
		var ev struct {
			Type string `json:"type"`
			Args []struct {
				Type        string `json:"type"`
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			parts := make([]string, 0, len(ev.Args))
			for _, a := range ev.Args {
				if a.Description != "" {
					parts = append(parts, a.Description)
				} else if a.Value != nil {
					parts = append(parts, fmt.Sprint(a.Value))
				} else if a.Type != "" {
					parts = append(parts, a.Type)
				}
			}
			level := ev.Type
			if level == "warning" {
				level = "warn"
			}
			t.appendConsole(ConsoleEntry{
				Level:     level,
				Text:      strings.Join(parts, " "),
				Timestamp: time.Now().UnixMilli(),
			})
		}

	case "Runtime.exceptionThrown":
		var ev struct {
			ExceptionDetails struct {
				Text       string `json:"text"`
				URL        string `json:"url"`
				LineNumber int    `json:"lineNumber"`
				Exception  struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			msg := strings.TrimSpace(ev.ExceptionDetails.Exception.Description)
			if msg == "" {
				msg = strings.TrimSpace(ev.ExceptionDetails.Text)
			}
			if msg != "" {
				t.appendConsole(ConsoleEntry{
					Level:     "exception",
					Text:      msg,
					URL:       ev.ExceptionDetails.URL,
					Line:      ev.ExceptionDetails.LineNumber + 1,
					Timestamp: time.Now().UnixMilli(),
				})
			}
		}

	case "Network.requestWillBeSent":
		var ev struct {
			RequestID string `json:"requestId"`
			Type      string `json:"type"`
			Request   struct {
				URL    string `json:"url"`
				Method string `json:"method"`
			} `json:"request"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			t.recordNetworkRequest(ev.RequestID, ev.Request.Method, ev.Request.URL, ev.Type)
		}

	case "Network.responseReceived":
		var ev struct {
			RequestID string `json:"requestId"`
			Type      string `json:"type"`
			Response  struct {
				URL    string `json:"url"`
				Status int    `json:"status"`
			} `json:"response"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			t.recordNetworkResponse(ev.RequestID, ev.Response.Status, ev.Response.URL, ev.Type)
		}

	case "Network.loadingFinished":
		var ev struct {
			RequestID string `json:"requestId"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			t.recordNetworkFinished(ev.RequestID)
		}

	case "Network.loadingFailed":
		var ev struct {
			RequestID string `json:"requestId"`
			ErrorText string `json:"errorText"`
			Canceled  bool   `json:"canceled"`
			Type      string `json:"type"`
		}
		if err := json.Unmarshal(params, &ev); err == nil {
			t.recordNetworkFailed(ev.RequestID, ev.Type, ev.ErrorText, ev.Canceled)
		}

	case "Page.javascriptDialogOpening":
		m.handleDialogOpening(t, params)

	case "Page.fileChooserOpened":
		m.handleFileChooser(t)

	case "Page.javascriptDialogClosed":
		m.handleDialogClosed(t, params)

	case "Browser.downloadWillBegin", "Page.downloadWillBegin":
		m.handleDownloadWillBegin(t, params)

	case "Browser.downloadProgress", "Page.downloadProgress":
		m.handleDownloadProgress(t, params)
	}
}

func (m *Manager) refreshNavHistory(t *tab) {
	m.mu.Lock()
	cdp := m.cdp
	m.mu.Unlock()
	if cdp == nil {
		return
	}

	var res struct {
		CurrentIndex int `json:"currentIndex"`
		Entries      []struct {
			ID    int    `json:"id"`
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"entries"`
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := cdp.Call(ctx, t.sessionID, "Page.getNavigationHistory", nil, &res); err != nil {
		return
	}

	t.mu.Lock()
	t.canGoBack = res.CurrentIndex > 0
	t.canGoForward = res.CurrentIndex < len(res.Entries)-1
	if res.CurrentIndex >= 0 && res.CurrentIndex < len(res.Entries) {
		current := res.Entries[res.CurrentIndex]
		if current.URL != "" {
			t.url = current.URL
		}
		if current.Title != "" {
			t.title = current.Title
		}
	}
	t.mu.Unlock()
}

func (m *Manager) broadcastState(t *tab) {
	info := t.info()
	t.sendEvent(tabEvent{state: info})
}

func (m *Manager) pushFallbackFrame(t *tab) {
	t.mu.RLock()
	active := len(t.subscribers) > 0 && !t.paused
	t.mu.RUnlock()
	if !active {
		return
	}
	m.mu.Lock()
	cdp := m.cdp
	m.mu.Unlock()
	if cdp == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var res struct {
		Data string `json:"data"`
	}
	if err := cdp.Call(ctx, t.sessionID, "Page.captureScreenshot", map[string]any{
		"format":  "jpeg",
		"quality": 82,
	}, &res); err != nil || res.Data == "" {
		return
	}
	jpegBytes, err := base64.StdEncoding.DecodeString(res.Data)
	if err != nil || len(jpegBytes) == 0 {
		return
	}
	t.sendFrame(jpegBytes)
}

// Navigate tells a tab to navigate to a URL.
func (m *Manager) Navigate(ctx context.Context, id, url string) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	t.mu.Lock()
	t.loading = true
	t.mu.Unlock()
	m.broadcastState(t)

	if t.nativeTab() != nil {
		if navErr := t.nativeTab().Navigate(ctx, url); navErr != nil {
			t.mu.Lock()
			t.loading = false
			t.mu.Unlock()
			m.broadcastState(t)
			return navErr
		}
		m.broadcastAgentAction(t, AgentAction{Kind: "navigate", Label: url})
		return nil
	}

	var navRes struct {
		ErrorText string `json:"errorText"`
	}
	err = cdp.Call(ctx, t.sessionID, "Page.navigate", map[string]any{"url": url}, &navRes)
	if err != nil {
		logger.Warnf("BrowserManager", "Page.navigate failed for tab=%s url=%q: %v", id, url, err)
		t.mu.Lock()
		t.loading = false
		t.mu.Unlock()
		m.broadcastState(t)
		return err
	}
	if navRes.ErrorText != "" && navRes.ErrorText != "net::ERR_ABORTED" {
		logger.Warnf("BrowserManager", "Page.navigate errorText for tab=%s url=%q: %s", id, url, navRes.ErrorText)
		t.mu.Lock()
		t.loading = false
		t.mu.Unlock()
		m.broadcastState(t)
		return fmt.Errorf("navigation failed: %s", navRes.ErrorText)
	}
	m.broadcastAgentAction(t, AgentAction{Kind: "navigate", Label: url})
	return nil
}

// Back navigates backward in history.
func (m *Manager) Back(ctx context.Context, id string) error {
	t, _, err := m.tabCaller(id)
	if err != nil {
		return err
	}
	if t.nativeTab() != nil {
		return t.nativeTab().Back(ctx)
	}
	return m.moveHistory(ctx, id, -1)
}

// Forward navigates forward in history.
func (m *Manager) Forward(ctx context.Context, id string) error {
	t, _, err := m.tabCaller(id)
	if err != nil {
		return err
	}
	if t.nativeTab() != nil {
		return t.nativeTab().Forward(ctx)
	}
	return m.moveHistory(ctx, id, 1)
}

func (m *Manager) moveHistory(ctx context.Context, id string, offset int) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	var res struct {
		CurrentIndex int `json:"currentIndex"`
		Entries      []struct {
			ID int `json:"id"`
		} `json:"entries"`
	}

	if err := cdp.Call(ctx, t.sessionID, "Page.getNavigationHistory", nil, &res); err != nil {
		return err
	}

	targetIndex := res.CurrentIndex + offset
	if targetIndex < 0 || targetIndex >= len(res.Entries) {
		return nil
	}

	return cdp.Call(ctx, t.sessionID, "Page.navigateToHistoryEntry", map[string]any{
		"entryId": res.Entries[targetIndex].ID,
	}, nil)
}

// Reload reloads the current page.
func (m *Manager) Reload(ctx context.Context, id string) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	t.mu.Lock()
	t.loading = true
	t.mu.Unlock()
	m.broadcastState(t)

	if t.nativeTab() != nil {
		return t.nativeTab().Reload(ctx)
	}
	return cdp.Call(ctx, t.sessionID, "Page.reload", map[string]any{"ignoreCache": false}, nil)
}

// Stop halts pending navigation on a tab.
func (m *Manager) Stop(ctx context.Context, id string) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.loading = false
	t.mu.Unlock()
	m.broadcastState(t)
	if t.nativeTab() != nil {
		return t.nativeTab().Stop(ctx)
	}
	return cdp.Call(ctx, t.sessionID, "Page.stopLoading", nil, nil)
}

// SetBounds positions and toggles visibility of a native child WebView tab.
func (m *Manager) SetBounds(id string, x, y, width, height int, visible bool) error {
	return m.SetViewport(id, fullClip(x, y, width, height, visible))
}

const (
	defaultViewportWidth  = 1280
	defaultViewportHeight = 800
	minViewportWidth      = 200
	minViewportHeight     = 160
)

func (m *Manager) SetViewport(id string, b NativeBounds) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return ErrTabNotFound
	}
	if b.Visible || t.shown.Load() {
		t.touch()
	}
	t.shown.Store(b.Visible)
	if b.Visible {
		if err := m.wake(t, false); err != nil {
			return err
		}
	}
	t.mu.Lock()
	if t.width < minViewportWidth {
		t.width = defaultViewportWidth
	}
	if t.height < minViewportHeight {
		t.height = defaultViewportHeight
	}
	if b.Visible && b.Width >= minViewportWidth && b.Height >= minViewportHeight {
		t.width = clamp(b.Width, minViewportWidth, 7680)
		t.height = clamp(b.Height, minViewportHeight, 4320)
	}
	preservedW, preservedH := t.width, t.height
	t.mu.Unlock()
	if !b.Visible || b.Width < minViewportWidth || b.Height < minViewportHeight {
		b.Width = preservedW
		b.Height = preservedH
	}
	if t.nativeTab() != nil {
		return t.nativeTab().SetBounds(b)
	}
	return nil
}

const agentKeepAlive = 90 * time.Second

func (m *Manager) MarkAgentActivity(id string) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return
	}
	t.touch()
	if err := m.wake(t, true); err != nil {
		return
	}
	if t.nativeTab() != nil {
		t.nativeTab().KeepAlive(agentKeepAlive)
	}
	m.guardFileChooser(t)
	now := time.Now()
	t.mu.Lock()
	recent := now.Sub(t.lastAgentPing) < time.Second
	if !recent {
		t.lastAgentPing = now
	}
	t.mu.Unlock()
	if !recent {
		m.broadcastAgentAction(t, AgentAction{Kind: "active"})
	}
}

// HideAll hides any visible native WebView child HWNDs (e.g. when a modal overlay opens).
func (m *Manager) HideAll() error {
	if m != nil && m.native != nil {
		return m.native.HideAll()
	}
	return nil
}

// OpenDevTools opens the native browser DevTools inspector for a tab when supported.
func (m *Manager) OpenDevTools(ctx context.Context, id string) error {
	t, _, err := m.tabCaller(id)
	if err != nil {
		return err
	}
	if t.nativeTab() != nil {
		return t.nativeTab().OpenDevTools(ctx)
	}
	return nil
}

func screencastParams(width, height int, dpr float64) map[string]any {
	if dpr < 1.0 {
		dpr = 1.0
	} else if dpr > 2.5 {
		dpr = 2.5
	}
	maxW := clamp(int(math.Round(float64(width)*dpr)), 200, 3840)
	maxH := clamp(int(math.Round(float64(height)*dpr)), 160, 2400)
	return map[string]any{
		"format":        "jpeg",
		"quality":       95,
		"everyNthFrame": 1,
		"maxWidth":      maxW,
		"maxHeight":     maxH,
	}
}

// Resize changes the viewport dimensions and device scale factor of the tab.
func (m *Manager) Resize(ctx context.Context, id string, width, height int, dpr float64) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	width = clamp(width, 200, 3840)
	height = clamp(height, 160, 2400)
	if dpr < 1.0 {
		dpr = 1.0
	} else if dpr > 2.5 {
		dpr = 2.5
	}

	t.mu.Lock()
	changed := t.width != width || t.height != height || t.dpr != dpr
	t.width = width
	t.height = height
	t.dpr = dpr
	subCount := len(t.subscribers)
	paused := t.paused
	hasRecorder := t.recorder != nil
	sessID := t.sessionID
	isNative := t.nativeTab() != nil
	t.mu.Unlock()

	if isNative || !changed {
		return nil
	}

	if err := cdp.Call(ctx, sessID, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             width,
		"height":            height,
		"deviceScaleFactor": dpr,
		"mobile":            false,
	}, nil); err != nil {
		return err
	}

	if (subCount > 0 && !paused) || hasRecorder {
		_ = cdp.Call(ctx, sessID, "Page.stopScreencast", nil, nil)
		_ = cdp.Call(ctx, sessID, "Page.startScreencast", screencastParams(width, height, dpr), nil)
	}
	return nil
}

// SetPaused enables or halts screencast delivery on this tab.
func (m *Manager) SetPaused(ctx context.Context, id string, paused bool) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	t.mu.Lock()
	t.paused = paused
	if paused {
		t.lastFrame = nil
	}
	subCount := len(t.subscribers)
	hasRecorder := t.recorder != nil
	params := screencastParams(t.width, t.height, t.dpr)
	sessID := t.sessionID
	isNative := t.nativeTab() != nil
	t.mu.Unlock()

	if isNative {
		return nil
	}
	if paused {
		if hasRecorder {
			return nil
		}
		return cdp.Call(ctx, sessID, "Page.stopScreencast", nil, nil)
	}

	_ = cdp.Send(sessID, "Page.bringToFront", nil)
	if subCount > 0 {
		return cdp.Call(ctx, sessID, "Page.startScreencast", params, nil)
	}

	return nil
}

// CaptureScreenshot captures a full-resolution PNG screenshot of the tab and returns base64-encoded PNG data.
func (m *Manager) CaptureScreenshot(ctx context.Context, id string) (string, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return "", err
	}

	var res struct {
		Data string `json:"data"`
	}
	if err := cdp.Call(ctx, t.sessionID, "Page.captureScreenshot", map[string]any{
		"format": "png",
	}, &res); err != nil {
		return "", err
	}
	return res.Data, nil
}

func normalizeMouseButton(button string) string {
	switch button {
	case "3":
		return "back"
	case "4":
		return "forward"
	default:
		return button
	}
}

// DispatchMouse sends mouse events into the CDP tab.
func (m *Manager) DispatchMouse(ctx context.Context, id string, ev MouseEvent) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	btn := normalizeMouseButton(ev.Button)
	switch ev.Type {
	case "mousePressed":
		if btn == "back" || ((btn == "" || btn == "none") && (ev.Buttons&8) != 0) {
			return m.Back(ctx, id)
		}
		if btn == "forward" || ((btn == "" || btn == "none") && (ev.Buttons&16) != 0) {
			return m.Forward(ctx, id)
		}
	case "mouseReleased":
		if btn == "back" || btn == "forward" {
			return nil
		}
	}

	params := map[string]any{
		"type":        ev.Type,
		"x":           ev.X,
		"y":           ev.Y,
		"button":      btn,
		"buttons":     ev.Buttons,
		"clickCount":  ev.ClickCount,
		"deltaX":      ev.DeltaX,
		"deltaY":      ev.DeltaY,
		"modifiers":   ev.Modifiers,
		"pointerType": "mouse",
	}
	if ev.Type == "mousePressed" {
		_ = cdp.Send(t.sessionID, "Page.bringToFront", nil)
	}
	if ev.Type == "mouseMoved" {
		m.maybeRefreshTabCursor(t, ev.X, ev.Y)
	}
	return cdp.Send(t.sessionID, "Input.dispatchMouseEvent", params)
}

func (m *Manager) maybeRefreshTabCursor(t *tab, x, y float64) {
	if t == nil || t.nativeTab() != nil {
		return
	}
	t.mu.Lock()
	if t.cursorInFlight || time.Since(t.lastCursorAt) < 65*time.Millisecond {
		t.mu.Unlock()
		return
	}
	t.cursorInFlight = true
	t.lastCursorAt = time.Now()
	sessionID := t.sessionID
	t.mu.Unlock()

	go func() {
		defer func() {
			t.mu.Lock()
			t.cursorInFlight = false
			t.mu.Unlock()
		}()

		m.mu.Lock()
		cdp := m.cdp
		m.mu.Unlock()
		if cdp == nil {
			return
		}

		expr := fmt.Sprintf(`(() => {
			const el = document.elementFromPoint(%f, %f);
			if (!el) return 'default';
			const c = getComputedStyle(el).cursor;
			if (c && c !== 'auto') return c;
			if (el.closest('a[href], button, [role="button"], summary, select, label[for]')) return 'pointer';
			if (el.closest('input:not([type="button"]):not([type="submit"]):not([type="checkbox"]):not([type="radio"]):not([type="range"]), textarea, [contenteditable="true"]')) return 'text';
			return 'default';
		})()`, x, y)

		var evalRes struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		if err := cdp.Call(ctx, sessionID, "Runtime.evaluate", map[string]any{
			"expression":    expr,
			"returnByValue": true,
		}, &evalRes); err != nil {
			return
		}
		next := strings.TrimSpace(evalRes.Result.Value)
		if next == "" {
			next = "default"
		}
		t.mu.Lock()
		changed := t.cursor != next
		if changed {
			t.cursor = next
		}
		t.mu.Unlock()
		if changed {
			m.broadcastState(t)
		}
	}()
}

func (m *Manager) refreshTabFavicon(t *tab) {
	t.mu.RLock()
	curURL := t.url
	prevURL := t.faviconURL
	sessionID := t.sessionID
	t.mu.RUnlock()

	if curURL == "" || curURL == "about:blank" || curURL == prevURL {
		return
	}

	_, cdp, err := m.tabCaller(t.id)
	if err != nil || cdp == nil {
		return
	}

	const expr = `(async () => {
		try {
			const links = Array.from(document.querySelectorAll('link[rel*="icon"]'));
			let href = '';
			for (const l of links) {
				if (l.href) { href = l.href; break; }
			}
			if (!href && location.origin && location.origin !== 'null') {
				href = location.origin + '/favicon.ico';
			}
			if (!href) return '';
			if (href.startsWith('data:image/')) {
				return href.length <= 65536 ? href : '';
			}
			const resp = await fetch(href, { credentials: 'include' });
			if (!resp.ok) return '';
			const blob = await resp.blob();
			if (!blob || blob.size === 0 || blob.size > 48000) return '';
			return await new Promise((resolve) => {
				const r = new FileReader();
				r.onloadend = () => resolve(typeof r.result === 'string' ? r.result : '');
				r.onerror = () => resolve('');
				r.readAsDataURL(blob);
			});
		} catch {
			return '';
		}
	})()`

	var evalRes struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := cdp.Call(ctx, sessionID, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  true,
		"returnByValue": true,
	}, &evalRes); err != nil {
		return
	}

	dataURL := strings.TrimSpace(evalRes.Result.Value)
	if !strings.HasPrefix(dataURL, "data:image/") {
		return
	}
	t.mu.Lock()
	t.faviconURL = curURL
	changed := t.favicon != dataURL
	t.favicon = dataURL
	t.mu.Unlock()
	if changed {
		m.broadcastState(t)
	}
}

// DispatchKey sends key events into the CDP tab.
func (m *Manager) DispatchKey(ctx context.Context, id string, ev KeyEvent) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	if ev.Type == "keyDown" && (ev.Key == "Enter" || ev.Code == "Enter" || ev.Code == "NumpadEnter") {
		if ev.Text == "" {
			ev.Text = "\r"
		}
		if ev.UnmodifiedText == "" {
			ev.UnmodifiedText = "\r"
		}
		if ev.WindowsVirtualKeyCode == 0 {
			ev.WindowsVirtualKeyCode = 13
		}
		if ev.NativeVirtualKeyCode == 0 {
			ev.NativeVirtualKeyCode = 13
		}
	}

	params := map[string]any{
		"type":                  ev.Type,
		"key":                   ev.Key,
		"code":                  ev.Code,
		"text":                  ev.Text,
		"unmodifiedText":        ev.UnmodifiedText,
		"windowsVirtualKeyCode": ev.WindowsVirtualKeyCode,
		"nativeVirtualKeyCode":  ev.NativeVirtualKeyCode,
		"modifiers":             ev.Modifiers,
	}
	return cdp.Send(t.sessionID, "Input.dispatchKeyEvent", params)
}

// InsertText inserts text directly into the focused input element (e.g. paste).
func (m *Manager) InsertText(ctx context.Context, id, text string) error {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return err
	}

	return cdp.Send(t.sessionID, "Input.insertText", map[string]any{"text": text})
}

// Close destroys a single tab and triggers idle cleanup if no tabs remain.
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	t, ok := m.tabs[id]
	if !ok || t == nil {
		m.mu.Unlock()
		return nil
	}
	delete(m.tabs, id)
	remaining := len(m.tabs)
	cdp := m.cdp
	m.mu.Unlock()

	m.discardRecording(t)

	if t.nativeTab() != nil {
		_ = t.nativeTab().Close()
	} else if cdp != nil {
		cdp.UnregisterSession(t.sessionID)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = cdp.Call(ctx, "", "Target.closeTarget", map[string]any{"targetId": t.targetID}, nil)
		cancel()
	}

	t.closeSubscribers()

	if remaining == 0 {
		m.mu.Lock()
		if len(m.tabs) == 0 && m.cdp != nil {
			m.scheduleIdleShutdownLocked()
		}
		m.mu.Unlock()
	}

	return nil
}

func (m *Manager) scheduleIdleShutdownLocked() {
	if m.idleTimer != nil {
		m.idleTimer.Stop()
	}
	m.idleTimer = time.AfterFunc(15*time.Second, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if len(m.tabs) == 0 {
			logger.Infof("BrowserManager", "Idle grace expired (0 tabs), shutting down Chromium")
			m.stopChromiumLocked()
		}
	})
}

// CloseThread closes all tabs belonging to threadID.
func (m *Manager) CloseThread(threadID string) {
	m.mu.Lock()
	var toClose []string
	for id, t := range m.tabs {
		if t.threadID == threadID {
			toClose = append(toClose, id)
		}
	}
	m.mu.Unlock()

	for _, id := range toClose {
		_ = m.Close(id)
	}
}

// CloseAll immediately terminates all tabs and browser backends.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	m.isClosed = true
	tabs := make([]*tab, 0, len(m.tabs))
	for id, t := range m.tabs {
		delete(m.tabs, id)
		if t != nil {
			tabs = append(tabs, t)
		}
	}
	cdp := m.cdp
	nativeHost := m.native
	m.mu.Unlock()

	for _, t := range tabs {
		m.discardRecording(t)
		if t.nativeTab() == nil && cdp != nil {
			cdp.UnregisterSession(t.sessionID)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = cdp.Call(ctx, "", "Target.closeTarget", map[string]any{"targetId": t.targetID}, nil)
			cancel()
		}
		t.closeSubscribers()
	}

	if nativeHost != nil {
		nativeHost.CloseAll()
	}

	m.mu.Lock()
	m.stopChromiumLocked()
	m.mu.Unlock()
}

// Subscribe attaches a viewer to a tab, returning its initial state, cached last frame,
// and an event stream. Starts screencast if it is the first subscriber on headless Chromium.
func (m *Manager) Subscribe(id string) (SessionInfo, []byte, chan tabEvent, func(), error) {
	m.mu.Lock()
	t, ok := m.tabs[id]
	cdp := m.cdp
	m.mu.Unlock()

	if !ok || t == nil {
		return SessionInfo{}, nil, nil, nil, ErrTabNotFound
	}

	eventCh := make(chan tabEvent, 32)

	t.mu.Lock()
	if t.closed || t.subscribers == nil {
		t.mu.Unlock()
		return SessionInfo{}, nil, nil, nil, ErrTabNotFound
	}
	t.subscribers[eventCh] = struct{}{}
	initialInfo := SessionInfo{
		ID:           t.id,
		ThreadID:     t.threadID,
		URL:          t.url,
		Title:        t.title,
		Favicon:      t.favicon,
		Loading:      t.loading,
		CanGoBack:    t.canGoBack,
		CanGoForward: t.canGoForward,
		Width:        t.width,
		Height:       t.height,
	}
	lastFrame := make([]byte, len(t.lastFrame))
	copy(lastFrame, t.lastFrame)
	subCount := len(t.subscribers)
	paused := t.paused
	sessID := t.sessionID
	isNative := t.nativeTab() != nil
	scParams := screencastParams(t.width, t.height, t.dpr)
	t.mu.Unlock()

	// Start screencast if first subscriber and not paused (only in headless Chromium fallback mode).
	if !isNative && subCount == 1 && !paused && cdp != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = cdp.Call(ctx, sessID, "Page.startScreencast", scParams, nil)
		}()
	}

	cancel := func() {
		t.mu.Lock()
		if t.closed || t.subscribers == nil {
			t.mu.Unlock()
			return
		}
		delete(t.subscribers, eventCh)
		remaining := len(t.subscribers)
		hasRecorder := t.recorder != nil
		if remaining == 0 {
			t.lastFrame = nil
		}
		t.mu.Unlock()

		// Stop screencast if no subscribers left and not recording
		if !isNative && remaining == 0 && !hasRecorder && cdp != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = cdp.Call(ctx, sessID, "Page.stopScreencast", nil, nil)
			}()
		}
	}

	return initialInfo, lastFrame, eventCh, cancel, nil
}

func clamp(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func isClosedCDPError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrCDPClosed) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "closed") || strings.Contains(msg, "eof") || strings.Contains(msg, "broken pipe")
}
