import fs from 'node:fs'
import path from 'node:path'
import { spawn, execFileSync } from 'node:child_process'
import { demoData, exe, DESKTOP_URL } from './desktop.mjs'
import { chromium } from 'playwright-core'

const FFMPEG = 'C:\\Users\\PC\\tools\\ffmpeg\\bin\\ffmpeg.exe'
const TMP_DIR = path.resolve('../shots/video-tmp')
const OUT_DIR = path.resolve('../public/assets/videos')
fs.rmSync(TMP_DIR, { recursive: true, force: true })
fs.mkdirSync(TMP_DIR, { recursive: true })
fs.mkdirSync(OUT_DIR, { recursive: true })

const waitForServer = async (url, timeoutMs = 45_000) => {
  const end = Date.now() + timeoutMs
  while (Date.now() < end) {
    try {
      const r = await fetch(url)
      if (r.ok) return
    } catch {}
    await new Promise((r) => setTimeout(r, 400))
  }
  throw new Error(`Timed out waiting for ${url}`)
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
      restore_open_chats: data.restoreOpen ? 'true' : 'false',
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
    GitBranches: () => [{ name: 'main', current: true, remote: false }],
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
    GetAccountModels: (driver) => data.providers.find((x) => x.driver === driver)?.models || [],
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
      App: new Proxy({}, { get: (_, name) => (...args) => resolved(handlers[name] ? handlers[name](...args) : null) }),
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

const frontendDir = path.resolve('../../desktop/frontend')
const vite = spawn(process.platform === 'win32' ? 'npm.cmd' : 'npm', ['run', 'dev', '--', '--port', '9245', '--strictPort', '--host', '127.0.0.1'], {
  cwd: frontendDir,
  stdio: 'pipe',
  shell: true,
})

const stopVite = () => {
  if (vite.pid) {
    if (process.platform === 'win32') spawn('taskkill', ['/pid', String(vite.pid), '/f', '/t'], { stdio: 'ignore' })
    else vite.kill('SIGTERM')
  }
}

const recordScene = async (browser, { name, populate, width = 1440, height = 900, prepare, perform }) => {
  const sceneDir = path.join(TMP_DIR, name)
  fs.mkdirSync(sceneDir, { recursive: true })
  const ctx = await browser.newContext({
    viewport: { width, height },
    deviceScaleFactor: 1,
    colorScheme: 'dark',
  })
  const data = demoData({ restoreOpen: populate })
  await ctx.addInitScript(() => {
    localStorage.setItem('catalyst_theme_id', 'dark')
    localStorage.setItem('composer:wallpaper', 'builtin-5')
    localStorage.setItem('composer:wallpaper:dim', '66')
  })
  await ctx.addInitScript(injected, data)
  const page = await ctx.newPage()
  await page.goto(DESKTOP_URL, { waitUntil: 'load' })
  if (prepare) await prepare(page)

  // Start CDP screencast after initial load settles so video begins cleanly
  const cdp = await ctx.newCDPSession(page)
  const frames = []
  let idx = 0
  let recording = true
  cdp.on('Page.screencastFrame', async ({ data: b64, metadata, sessionId }) => {
    if (recording) {
      const file = path.join(sceneDir, `f_${String(idx++).padStart(5, '0')}.jpg`)
      fs.writeFileSync(file, Buffer.from(b64, 'base64'))
      frames.push({ file, ts: metadata.timestamp || Date.now() / 1000 })
    }
    await cdp.send('Page.screencastFrameAck', { sessionId }).catch(() => {})
  })
  await cdp.send('Page.startScreencast', {
    format: 'jpeg',
    quality: 90,
    maxWidth: 1440,
    maxHeight: 900,
    everyNthFrame: 1,
  })
  const endWall = await perform(page)
  await page.waitForTimeout(300)
  recording = false
  await cdp.send('Page.stopScreencast').catch(() => {})
  await ctx.close()

  if (frames.length < 2) throw new Error(`Too few frames captured for ${name}: ${frames.length}`)

  const listPath = path.join(sceneDir, 'frames.txt')
  const lines = []
  for (let i = 0; i < frames.length; i++) {
    const f = frames[i]
    const nextTs = i < frames.length - 1 ? frames[i + 1].ts : Math.max(f.ts + 0.6, endWall)
    const dur = Math.min(Math.max(nextTs - f.ts, 0.033), 2.2)
    lines.push(`file '${f.file.replace(/\\/g, '/')}'`)
    lines.push(`duration ${dur.toFixed(4)}`)
  }
  lines.push(`file '${frames[frames.length - 1].file.replace(/\\/g, '/')}'`)
  fs.writeFileSync(listPath, lines.join('\n'))

  const outPath = path.join(OUT_DIR, `${name}.mp4`)
  execFileSync(
    FFMPEG,
    [
      '-y',
      '-f',
      'concat',
      '-safe',
      '0',
      '-i',
      listPath,
      '-vf',
      'scale=1440:900:flags=lanczos,fps=30',
      '-c:v',
      'libx264',
      '-preset',
      'slow',
      '-crf',
      '22',
      '-pix_fmt',
      'yuv420p',
      '-movflags',
      '+faststart',
      '-an',
      outPath,
    ],
    { stdio: 'pipe' },
  )
  const kb = Math.round(fs.statSync(outPath).size / 1024)
  console.log(`Recorded ${name}.mp4 (${frames.length} raw frames, ${kb} KB)`)
}

try {
  await waitForServer(DESKTOP_URL)
  const browser = await chromium.launch({
    executablePath: exe,
    headless: true,
    args: ['--enable-webgl', '--ignore-gpu-blocklist', '--use-gl=angle', '--use-angle=swiftshader-webgl', '--enable-unsafe-swiftshader'],
  })
  try {
    await recordScene(browser, {
      name: 'multi-agent',
      populate: true,
      width: 1680,
      height: 1050,
      prepare: async (page) => {
        await page.waitForTimeout(2800)
        // Dismiss right inspector panel so full chat reads cleanly
        const closeBtn = page.locator('button[aria-label*="Close"], button[title*="Close"]').first()
        if ((await closeBtn.count()) > 0) await closeBtn.click().catch(() => {})
        await page.waitForTimeout(400)
      },
      perform: async (page) => {
        await page.waitForTimeout(900)
        // Expand folded reasoning pill on Chat 1
        const fold = page.getByText(/Worked for/).first()
        if ((await fold.count()) > 0) {
          await fold.click().catch(() => {})
          await page.waitForTimeout(1600)
          await fold.click().catch(() => {})
          await page.waitForTimeout(700)
        }
        // Step back with Ctrl + ArrowLeft through Skeleton loaders -> Dark mode
        await page.keyboard.press('Control+ArrowLeft')
        await page.waitForTimeout(1800)
        await page.keyboard.press('Control+ArrowLeft')
        await page.waitForTimeout(1800)
        // Quick create new chat via + button on left nav rail
        const plus = page.locator('[aria-label*="New"], [title*="New"]').first()
        if ((await plus.count()) > 0) await plus.click().catch(() => {})
        else await page.keyboard.press('Control+n')
        await page.waitForTimeout(1800)
        // Return to active chat via Ctrl + ArrowRight
        await page.keyboard.press('Control+ArrowRight')
        await page.waitForTimeout(1200)
        return Date.now() / 1000
      },
    })

    await recordScene(browser, {
      name: 'bots-live',
      populate: false,
      prepare: async (page) => {
        await page.waitForTimeout(1800)
        const botsBtn = page.locator('[aria-label*="Bots"], [title*="Bots"]').first()
        if ((await botsBtn.count()) > 0) await botsBtn.click().catch(() => {})
        await page.waitForTimeout(1400)
      },
      perform: async (page) => {
        await page.waitForTimeout(1400)
        const release = page.getByText('Release Watch', { exact: true }).first()
        if ((await release.count()) > 0) {
          await release.click().catch(() => {})
          await page.waitForTimeout(1700)
        }
        const qa = page.getByText('Design QA', { exact: true }).first()
        if ((await qa.count()) > 0) {
          await qa.click().catch(() => {})
          await page.waitForTimeout(1600)
        }
        const room = page.getByText('Shipping', { exact: true }).first()
        if ((await room.count()) > 0) {
          await room.click().catch(() => {})
          await page.waitForTimeout(2600)
        }
        const atlas = page.getByText('Atlas Reviewer', { exact: true }).first()
        if ((await atlas.count()) > 0) {
          await atlas.click().catch(() => {})
          await page.waitForTimeout(1300)
        }
        return Date.now() / 1000
      },
    })
  } finally {
    await browser.close()
  }
} finally {
  stopVite()
  fs.rmSync(TMP_DIR, { recursive: true, force: true })
}
