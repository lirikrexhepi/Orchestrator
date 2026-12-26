import { chromium } from 'playwright-core'
import fs from 'node:fs'
import path from 'node:path'
import os from 'node:os'
import * as D from './desk-story.mjs'

const BROWSER_CANDIDATES = [
  'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
  'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
  path.join(os.homedir(), 'AppData/Local/ms-playwright/chromium-1234/chrome-win64/chrome.exe'),
]

export const exe = BROWSER_CANDIDATES.find((p) => fs.existsSync(p))
export const DESKTOP_URL = 'http://127.0.0.1:9245/'

const makeHeatmapDays = () => {
  const days = []
  const now = new Date()
  for (let i = 364; i >= 0; i--) {
    const d = new Date(now)
    d.setDate(now.getDate() - i)
    const key = d.toISOString().slice(0, 10)
    const recent = i < 72
    const wave = Math.sin(i * 0.43) * Math.cos(i * 0.19)
    const count = recent
      ? (i % 7 === 0 ? 0 : Math.max(0, Math.round(14 + wave * 18 + (i % 5) * 4)))
      : (i % 13 === 0 ? Math.round(2 + (i % 4)) : 0)
    days.push({ date: key, count })
  }
  return days
}

const injected = (data) => {
  const listeners = new Map()
  const resolved = (v) => Promise.resolve(v)
  const handlers = {
    ListProjects: () => data.projects,
    ActiveProject: () => data.projects[0],
    SelectProject: (id) => data.projects.find((p) => p.id === id) || data.projects[0],
    ListProviders: () => data.providers,
    ListProvidersForHost: () => data.providers,
    ListProjectsForHost: () => data.projects,
    ListRemoteThreads: () => data.remoteThreads,
    ListHistory: () => data.history,
    GetAllUserPreferences: () => ({
      onboarding_completed: 'true',
      restore_open_chats: 'false',
    }),
    GetUserPreference: (key) => {
      if (key === 'onboarding_completed') return 'true'
      if (key === 'restore_open_chats') return data.restoreOpen ? 'true' : 'false'
      if (key === 'open_chats_state' && data.restoreOpen) return data.openChatsState
      return ''
    },
    LoadHistory: () => data.loadedSession,
    LoadHistoryTail: () => data.loadedSession,
    SetUserPreference: () => null,
    GetBackgroundSettings: () => ({ startMode: 'normal', keepRunningOnClose: false, supported: true, exePath: '' }),
    GetRemoteInfo: () => data.remote,
    GetLocalDevice: () => data.localDevice,
    ListDevices: () => data.devices,
    DiscoverTailnetDevices: () => data.tailnetDevices,
    GetChatDefaults: () => ({
      project: data.projects[0],
      resolved: { driver: 'claude', accounts: { claude: 'personal', antigravity: 'default' } },
    }),
    ActivityOverview: (period) => data.activity[period] || data.activity.today,
    GetBotsOverview: () => data.botsOverview,
    GetBotUsageStats: () => data.botUsage,
    GetBotAllowedDrivers: () => ['claude', 'opencode', 'antigravity'],
    ListBotRuns: () => data.botRuns,
    GetBotRuns: () => data.botRuns,
    ListBotMessages: () => data.botRuns,
    ListRoomMessages: () => data.roomMessages,
    GetRoomMessages: () => data.roomMessages,
    ListBotRoomMessages: () => data.roomMessages,
    ListBotRoomRuns: () => [],
    ListBotTriggers: () => [],
    ListBotMemory: () => [],
    GetPresenceStatus: () => ({ enabled: true, totalSamples: 140, populatedSlots: 64, currentScore: 0.72 }),
    UsageReport: () => data.usage,
    RefreshUsage: () => data.usage,
    ListServers: () => data.servers,
    ListManagedServers: () => [],
    GitOverview: () => data.worktrees,
    GitOverviewAt: () => data.worktrees,
    GitOverviewForHost: () => data.worktrees,
    GitBranches: () => [
      { name: 'main', current: true, remote: false },
      { name: 'agent/dark-mode', current: false, remote: false },
      { name: 'agent/uuid-keys', current: false, remote: false },
      { name: 'origin/main', current: false, remote: true },
    ],
    GitFileDiff: (wt, file) => (String(file).includes('useTheme') ? data.diffNew : data.diffFile),
    GitFileDiffForHost: (h, wt, file) => (String(file).includes('useTheme') ? data.diffNew : data.diffFile),
    GitCommitDiff: () => [data.diffFile],
    ResolveFileReposForHost: () => [],
    BrowserListTabs: () => [],
    ClaudeUpdateStatus: () => ({ installed: '2.1.289', latest: '2.1.289', available: false, checkedAt: Date.now() }),
    ListAccounts: (driver) =>
      driver === 'claude'
        ? [
            { id: 'personal', name: 'Personal' },
            { id: 'studio', name: 'Studio' },
          ]
        : [],
    GetAccountModels: (driver) => {
      const p = data.providers.find((x) => x.driver === driver)
      return p?.models || []
    },
    AccountStatus: () => ({ signedIn: true, known: true }),
    ListSkills: () => [],
    ListSlashCommands: () => [],
    GetAppIcon: () => 'blue-base',
    IsGitRepo: () => true,
    IsProviderEnabled: () => true,
    ProjectIcon: () => '',
    OrchestratorAuto: () => false,
    OrchestratorLatest: () => null,
    OrchestratorAgents: () => [],
    CoordinatorHistory: () => data.coordinator || [],
    ListSessions: () => [],
    ListSessionsMeta: () => [],
    ListClaudeCodeSessions: () => [],
    GetAgentTasks: () => [],
    WorkspaceTasks: () => [],
    GetSessionTasks: () => [],
    ThreadHistory: () => [],
    ContextStatus: () => ({}),
    GetProviderSettings: () => ({ enabled: true }),
    ProjectTree: () => [],
    ProjectTreeStatus: () => ({ isGit: true, files: {}, dirs: {} }),
    WindowIsMaximised: () => false,
    WindowIsFullscreen: () => false,
  }
  window.go = {
    main: {
      App: new Proxy(
        {},
        {
          get:
            (_, name) =>
            (...args) => {
              const h = handlers[name]
              if (typeof name === 'string') (window.__calls = window.__calls || []).push(name)
              return resolved(h ? h(...args) : null)
            },
        },
      ),
    },
  }
  const on = (name, cb) => {
    if (!listeners.has(name)) listeners.set(name, new Set())
    listeners.get(name).add(cb)
    return () => listeners.get(name)?.delete(cb)
  }
  window.runtime = new Proxy(
    {
      EventsOnMultiple: (name, cb) => on(name, cb),
      EventsOn: (name, cb) => on(name, cb),
      EventsOff: () => {},
      EventsOffAll: () => {},
      EventsEmit: () => {},
      Environment: () => resolved({ buildType: 'production', platform: 'windows', arch: 'amd64' }),
      WindowIsMaximised: () => resolved(false),
      WindowIsFullscreen: () => resolved(false),
      WindowGetSize: () => resolved({ w: window.innerWidth, h: window.innerHeight }),
      ScreenGetAll: () => resolved([]),
    },
    { get: (t, k) => (k in t ? t[k] : () => resolved(null)) },
  )
  window.__emit = (name, payload) => {
    for (const cb of listeners.get(name) || []) cb(payload)
  }
}

export async function launch() {
  if (!exe) throw new Error('No local Chromium/Chrome/Edge executable found')
  return chromium.launch({
    executablePath: exe,
    headless: true,
    args: [
      '--enable-webgl',
      '--ignore-gpu-blocklist',
      '--use-gl=angle',
      '--use-angle=swiftshader-webgl',
      '--enable-unsafe-swiftshader',
    ],
  })
}

const qrSvg = (size = 29) => {
  let seed = 7
  const rnd = () => {
    seed = (seed * 1103515245 + 12345) & 0x7fffffff
    return seed / 0x7fffffff
  }
  const cells = []
  const finder = (x, y) =>
    x < 8 && y < 8 ? [0, 0] : x >= size - 8 && y < 8 ? [size - 7, 0] : x < 8 && y >= size - 8 ? [0, size - 7] : null
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const f = finder(x, y)
      let on
      if (f) {
        const dx = x - f[0]
        const dy = y - f[1]
        if (dx < 0 || dy < 0 || dx > 6 || dy > 6) on = false
        else on = dx === 0 || dy === 0 || dx === 6 || dy === 6 || (dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4)
      } else on = rnd() > 0.52
      if (on) cells.push(`<rect x="${x}" y="${y}" width="1" height="1"/>`)
    }
  }
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-1 -1 ${size + 2} ${size + 2}" shape-rendering="crispEdges"><rect x="-1" y="-1" width="${size + 2}" height="${size + 2}" fill="#fff"/><g fill="#000">${cells.join('')}</g></svg>`
}

export const demoData = ({ restoreOpen = false } = {}) => {
  const days = makeHeatmapDays()
  const now = Date.now()
  const allEv = D.allEvents()
  const transcripts = {}
  for (const batch of allEv) {
    for (const ev of batch) {
      if (!transcripts[ev.threadId]) transcripts[ev.threadId] = []
      transcripts[ev.threadId].push(ev)
    }
  }
  const historyMeta = {
    workspace: D.spawnResult.workspace,
    tasks: D.tasks,
    createdAt: D.spawnResult.workspace.createdAt,
    updatedAt: D.spawnResult.workspace.updatedAt,
  }
  const loadedSession = { meta: historyMeta, transcripts, truncated: {} }
  const openChatsState = JSON.stringify({
    version: 1,
    activeView: 'chat',
    activeThreadId: D.THREADS.dark,
    tabs: [
      { workspaceId: D.WORKSPACE, threadId: D.THREADS.dark },
      { workspaceId: D.WORKSPACE, threadId: D.THREADS.skeleton },
      { workspaceId: D.WORKSPACE, threadId: D.THREADS.flaky },
    ],
  })
  const activityToday = {
    period: 'today',
    project: '',
    userName: 'Lirik',
    activeProjects: 4,
    current: { messages: 64, sessions: 14, agents: 28, workingMs: 14_700_000, toolCalls: 412, tokens: 184_000_000 },
    previous: { messages: 49, sessions: 11, agents: 22, workingMs: 11_400_000, toolCalls: 308, tokens: 142_000_000 },
    days,
    yearMessages: 1842,
    activeDays: 142,
    currentStreak: 19,
    longestStreak: 31,
    busiestMonth: 'December',
    busiestMonthMessages: 612,
    busiestWeekday: 'Tuesday',
    busiestWeekdayMessages: 328,
    providers: [
      { driver: 'claude', messages: 41, tokens: 118_000_000 },
      { driver: 'opencode', messages: 12, tokens: 34_000_000 },
      { driver: 'antigravity', messages: 11, tokens: 32_000_000 },
    ],
    models: [],
    projects: [],
  }
  const bots = [
    {
      id: 'bot-atlas',
      name: 'Atlas Reviewer',
      description: 'Reviews diffs and flags regressions before merge',
      icon: 'cat',
      role: 'reviewer',
      talkingStyle: 'crisp',
      systemPrompt: 'Review pull requests carefully.',
      kind: 'repo',
      cwd: 'C:/code/atlas',
      driver: 'claude',
      account: 'personal',
      model: 'opus-5',
      fallbackDriver: 'opencode',
      fallbackModel: 'big-pickle',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { smartIdle: true, onBoot: false, onQuotaReset: true, intervalMinutes: 30, quotaReservePct: 20, useItOrLoseItMins: 0, yieldToInteractive: true },
      maxTurnsPerRun: 12,
      maxRunsPerHour: 4,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    },
    {
      id: 'bot-release',
      name: 'Release Watch',
      description: 'Keeps CI green and drafts plain-English release notes',
      icon: 'blob',
      role: 'coordinator',
      talkingStyle: 'warm',
      systemPrompt: 'Watch builds and releases.',
      kind: 'workspace',
      cwd: 'C:/code/atlas',
      driver: 'antigravity',
      account: 'default',
      model: 'gemini',
      fallbackDriver: 'claude',
      fallbackModel: 'sonnet-5',
      mcpServers: [],
      approvalMode: 'auto',
      schedule: { smartIdle: true, onBoot: true, onQuotaReset: false, intervalMinutes: 60, quotaReservePct: 30, useItOrLoseItMins: 0, yieldToInteractive: true },
      maxTurnsPerRun: 10,
      maxRunsPerHour: 3,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    },
    {
      id: 'bot-qa',
      name: 'Design QA',
      description: 'Checks spacing, contrast, and glass refraction in browser',
      icon: 'star',
      role: 'worker',
      talkingStyle: 'crisp',
      systemPrompt: 'Verify UI polish visually.',
      kind: 'repo',
      cwd: 'C:/code/atlas',
      driver: 'opencode',
      account: 'default',
      model: 'big-pickle',
      fallbackDriver: '',
      fallbackModel: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { smartIdle: false, onBoot: false, onQuotaReset: false, intervalMinutes: 120, quotaReservePct: 25, useItOrLoseItMins: 0, yieldToInteractive: true },
      maxTurnsPerRun: 8,
      maxRunsPerHour: 2,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    },
  ]
  return {
    restoreOpen,
    openChatsState,
    loadedSession,
    projects: D.projects,
    providers: D.providers,
    history: [historyMeta],
    usage: D.usage,
    activity: { today: activityToday, week: activityToday, month: activityToday, year: activityToday },
    localDevice: { id: 'self', name: 'MacBook Pro', os: 'darwin', protocolVersion: 1, capabilities: ['sync_worktree', 'terminal_ws', 'git_write'] },
    devices: [
      { id: 'self', name: 'MacBook Pro', os: 'darwin', isSelf: true, online: true, scope: 'full', acceptingDelegations: true, activeAgents: 1, providers: D.providers, projects: D.projects },
      { id: 'pc-1', name: 'Studio PC', os: 'windows', isSelf: false, online: true, scope: 'full', acceptingDelegations: true, activeAgents: 2, latencyMs: 14, lastSeenAt: now, providers: D.providers, projects: D.projects },
      { id: 'mac-2', name: 'Mac Studio', os: 'darwin', isSelf: false, online: true, scope: 'full', acceptingDelegations: true, activeAgents: 0, latencyMs: 22, lastSeenAt: now, providers: D.providers, projects: D.projects },
    ],
    tailnetDevices: [
      { hostName: 'studio-pc', dnsName: 'studio-pc.tail4f2a.ts.net', ip: '100.84.12.9', os: 'windows', online: true },
      { hostName: 'mac-studio', dnsName: 'mac-studio.tail4f2a.ts.net', ip: '100.84.12.14', os: 'darwin', online: true },
    ],
    remoteThreads: [],
    botsOverview: {
      globalPaused: false,
      bots,
      digest: [
        { botId: 'bot-atlas', botName: 'Atlas Reviewer', botIcon: 'cat', enabled: true, status: 'running', lastDid: 'Auditing dark-mode theme toggle', needsYou: '', lastRunAt: new Date(now - 90_000).toISOString(), activeRunId: 'run-1' },
        { botId: 'bot-release', botName: 'Release Watch', botIcon: 'blob', enabled: true, status: 'idle', lastDid: 'v1.3.0 Windows build passing', needsYou: '', lastRunAt: new Date(now - 1_200_000).toISOString() },
        { botId: 'bot-qa', botName: 'Design QA', botIcon: 'star', enabled: true, status: 'idle', lastDid: 'Verified mobile viewports', needsYou: '', lastRunAt: new Date(now - 3_600_000).toISOString() },
      ],
      quotaQueue: [],
      rooms: [
        { id: 'room-ship', name: 'Shipping', description: 'Atlas release coordination', memberBotIds: ['bot-atlas', 'bot-release', 'bot-qa'], responderMode: 'auto', leadBotId: 'bot-release' },
      ],
    },
    botUsage: {
      totalTokensToday: 24_800_000,
      totalTokens7d: 142_000_000,
      totalTokensAll: 680_000_000,
      totalInputTokens7d: 118_000_000,
      totalCacheRead7d: 96_000_000,
      totalRunsToday: 9,
      totalRuns7d: 44,
      totalRunsAll: 210,
      bots: [],
      accounts: [],
    },
    botRuns: [
      {
        id: 'run-1',
        botId: 'bot-atlas',
        mode: 'direct',
        origin: 'schedule',
        status: 'completed',
        outcome: 'ok',
        threadId: 'bot-th-1',
        worktreePath: 'C:/code/atlas-wt/review',
        branchName: 'bot/review-dark-mode',
        promptSnapshot: 'Check the latest dark-mode PR for regressions.',
        summary: 'Theme persistence looks clean. Local storage hydration runs before paint, and all 3 new Vitest checks pass.',
        needsInputMsg: '',
        turnCount: 3,
        tokensUsed: 4_200_000,
        errorText: '',
        createdAt: new Date(now - 240_000).toISOString(),
        startedAt: new Date(now - 235_000).toISOString(),
        finishedAt: new Date(now - 120_000).toISOString(),
      },
    ],
    roomMessages: [
      { id: 'rm-1', roomId: 'room-ship', senderKind: 'person', senderId: 'user', senderName: 'Lirik', text: 'Are we ready to tag v1.3.0?', createdAt: new Date(now - 360_000).toISOString() },
      { id: 'rm-2', roomId: 'room-ship', senderKind: 'bot', senderId: 'bot-atlas', senderName: 'Atlas Reviewer', text: 'Diff is clean. Offload tests passed on Studio PC with zero regressions.', createdAt: new Date(now - 300_000).toISOString() },
      { id: 'rm-3', roomId: 'room-ship', senderKind: 'bot', senderId: 'bot-release', senderName: 'Release Watch', text: 'Release notes validated (4 bullets). Ready to build Windows installer.', createdAt: new Date(now - 240_000).toISOString() },
    ],
    servers: [
      {
        threadId: D.THREADS.dark,
        title: 'Add a dark mode toggle',
        servers: [
          { pid: 4120, port: 5317, address: '127.0.0.1', name: 'Atlas', command: 'vite', kind: 'vite', ownerThreadId: D.THREADS.dark, ours: true, cwd: 'C:/code/atlas-wt/dark-mode' },
        ],
      },
    ],
    worktrees: D.worktrees,
    diffFile: D.diffFile,
    diffNew: D.diffNew,
    coordinator: D.coordinatorEvents(),
    remote: {
      enabled: true,
      port: 4545,
      token: 'a41f0c9e7b2d4a6f8c15e03b9d7e2f64',
      pin: '482 913',
      localUrl: 'http://192.168.1.24:4545',
      tailscaleUrl: 'https://studio-pc.tail4f2a.ts.net',
      publicUrl: '',
      bestUrl: 'https://studio-pc.tail4f2a.ts.net/?token=a41f0c9e7b2d4a6f8c15e03b9d7e2f64',
      qrCodeSvg: qrSvg(),
      activeClients: 1,
      hostname: 'studio-pc',
      lanIps: ['192.168.1.24'],
      connecting: false,
      downloading: false,
    },
  }
}

export async function openDesktop(
  browser,
  { width = 1440, height = 900, scale = 2, storage = {}, theme = 'dark', populate = false } = {},
) {
  const ctx = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: scale, colorScheme: theme })
  const data = demoData({ restoreOpen: populate })
  const baseStorage = {
    'catalyst_theme_id': theme,
    'composer:wallpaper': 'builtin-5',
    'composer:wallpaper:dim': '66',
    ...storage,
  }
  await ctx.addInitScript(
    ({ s }) => {
      for (const [k, v] of Object.entries(s)) localStorage.setItem(k, typeof v === 'string' ? v : JSON.stringify(v))
    },
    { s: baseStorage },
  )
  await ctx.addInitScript(injected, data)
  const page = await ctx.newPage()
  page.on('pageerror', (e) => console.log('pageerror:', e.message.slice(0, 240)))
  page.on('console', (m) => {
    if (m.type() === 'error') console.log('console:', m.text().slice(0, 240))
  })
  await page.goto(DESKTOP_URL, { waitUntil: 'load' })
  await page.waitForTimeout(populate ? 2600 : 1600)
  return { ctx, page }
}
