import fs from 'node:fs'
import path from 'node:path'
import { spawn } from 'node:child_process'
import sharp from 'sharp'
import { launch, openDesktop, DESKTOP_URL } from './desktop.mjs'

const RAW = path.resolve('../shots/raw')
const OUT = path.resolve('../public/assets/shots')
const only = new Set(process.argv.slice(2))
fs.mkdirSync(RAW, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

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

const settle = (page, ms = 1100) => page.waitForTimeout(ms)

const frontendDir = path.resolve('../../desktop/frontend')
const vite = spawn(process.platform === 'win32' ? 'npm.cmd' : 'npm', ['run', 'dev', '--', '--port', '9245', '--strictPort', '--host', '127.0.0.1'], {
  cwd: frontendDir,
  stdio: 'pipe',
  shell: true,
})

const stopVite = () => {
  if (vite.pid) {
    if (process.platform === 'win32') {
      spawn('taskkill', ['/pid', String(vite.pid), '/f', '/t'], { stdio: 'ignore' })
    } else {
      vite.kill('SIGTERM')
    }
  }
}

try {
  await waitForServer(DESKTOP_URL)
  const browser = await launch()
  try {
    const capture = async (name, opts, fn) => {
      if (only.size > 0 && !only.has(name)) return
      const { ctx, page } = await openDesktop(browser, opts)
      try {
        await fn(page)
        await settle(page, 900)
        const rawPath = path.join(RAW, `desktop-${name}.png`)
        await page.screenshot({ path: rawPath })
        for (const w of [2000, 1000]) {
          await sharp(rawPath)
            .resize({ width: w })
            .webp({ quality: w === 2000 ? 86 : 84, effort: 5 })
            .toFile(path.join(OUT, `desktop-${name}-${w}.webp`))
        }
        console.log(`Captured desktop-${name}`)
      } finally {
        await ctx.close()
      }
    }

    await capture('home-dune', { populate: false }, async (page) => {
      await settle(page, 1200)
    })

    await capture('chat-dune', { populate: true, width: 1680, height: 1050 }, async (page) => {
      await settle(page, 900)
      const fold = page.getByText(/Worked for/).first()
      if ((await fold.count()) > 0) {
        await fold.click().catch(() => {})
        await settle(page, 600)
      }
    })

    await capture('git-dune', { populate: true }, async (page) => {
      await settle(page, 700)
      const navGit = page.locator('[aria-label*="Changes"], [title*="Changes"], [aria-label*="Diff"], [title*="Diff"], button:has-text("Changes")').first()
      if ((await navGit.count()) > 0) {
        await navGit.click().catch(() => {})
      } else {
        await page.locator('[aria-label*="Git"], [title*="Git"]').first().click().catch(() => {})
      }
      await settle(page, 1300)
    })

    await capture('models-dune', { populate: false }, async (page) => {
      await settle(page, 800)
      const modelBtn = page.locator('button').filter({ hasText: /Claude|Opus|Codex|OpenCode|Antigravity/ }).last()
      if ((await modelBtn.count()) > 0) {
        await modelBtn.click().catch(() => {})
      }
      await settle(page, 900)
    })

    await capture('bots-dune', { populate: false }, async (page) => {
      const botsBtn = page.locator('[aria-label*="Bots"], [title*="Bots"]').first()
      if ((await botsBtn.count()) > 0) {
        await botsBtn.click().catch(() => {})
        await settle(page, 1200)
        const room = page.getByText('Shipping', { exact: true }).first()
        if ((await room.count()) > 0) {
          await room.click().catch(() => {})
          await settle(page, 1100)
        }
      }
    })

    await capture('devices-dune', { populate: false }, async (page) => {
      const settingsBtn = page.locator('[aria-label*="Settings"], [title*="Settings"]').first()
      if ((await settingsBtn.count()) > 0) {
        await settingsBtn.click().catch(() => {})
        await settle(page, 900)
        const devNav = page.locator('nav button').filter({ hasText: /^Devices$/ }).first()
        if ((await devNav.count()) > 0) {
          await devNav.click().catch(() => {})
          await settle(page, 800)
        }
      }
    })

    const homeRaw = path.join(RAW, 'desktop-home-dune.png')
    if (fs.existsSync(homeRaw)) {
      await sharp(homeRaw)
        .resize({ width: 1200, height: 630, fit: 'cover', position: 'center' })
        .jpeg({ quality: 86 })
        .toFile(path.resolve('../public/assets/og.jpg'))
      console.log('Generated public/assets/og.jpg')
    }
  } finally {
    await browser.close()
  }
} finally {
  stopVite()
}
