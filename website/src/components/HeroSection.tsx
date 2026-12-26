import { useEffect, useState } from 'react'
import { motion } from 'motion/react'
import { ArrowDown } from 'lucide-react'
import { Glass, GlassProvider, GlassSegments } from '../vendor/liquid-glass/react.js'
import type { ReleaseInfo } from '../lib/release'

const HERO_VIEWS = [
  {
    id: 'home',
    label: 'Home',
    src: '/assets/shots/desktop-home-dune-2000.webp',
    srcSet: '/assets/shots/desktop-home-dune-1000.webp 1000w, /assets/shots/desktop-home-dune-2000.webp 2000w',
    alt: 'Orchestrator Home screen over golden Mojave dunes with activity heatmap and inline device strip',
  },
  {
    id: 'chat',
    label: 'Chat',
    src: '/assets/shots/desktop-chat-dune-2000.webp',
    srcSet: '/assets/shots/desktop-chat-dune-1000.webp 1000w, /assets/shots/desktop-chat-dune-2000.webp 2000w',
    alt: 'Active agent session with folded reasoning steps and floating Liquid Glass composer',
  },
  {
    id: 'diffs',
    label: 'Diffs',
    src: '/assets/shots/desktop-git-dune-2000.webp',
    srcSet: '/assets/shots/desktop-git-dune-1000.webp 1000w, /assets/shots/desktop-git-dune-2000.webp 2000w',
    alt: 'Inline git diff review inside the Orchestrator workspace',
  },
  {
    id: 'bots',
    label: 'Bots',
    src: '/assets/shots/desktop-bots-dune-2000.webp',
    srcSet: '/assets/shots/desktop-bots-dune-1000.webp 1000w, /assets/shots/desktop-bots-dune-2000.webp 2000w',
    alt: 'Autonomous bots and shared room conversation inside Orchestrator',
  },
] as const

const PROVIDERS = [
  { name: 'Claude', src: '/assets/providers/claude.png' },
  { name: 'Codex', src: '/assets/providers/codex.svg' },
  { name: 'OpenCode', src: '/assets/providers/opencode-light.png' },
  { name: 'Antigravity', src: '/assets/providers/antigravity.png' },
] as const

export function HeroSection({ release }: { release: ReleaseInfo }) {
  const [view, setView] = useState<string>('home')
  const [userPicked, setUserPicked] = useState(false)

  useEffect(() => {
    if (userPicked) return
    const t = window.setInterval(() => {
      setView((cur) => {
        const idx = HERO_VIEWS.findIndex((v) => v.id === cur)
        return HERO_VIEWS[(idx + 1) % HERO_VIEWS.length].id
      })
    }, 5200)
    return () => window.clearInterval(t)
  }, [userPicked])

  const pickView = (id: string) => {
    setUserPicked(true)
    setView(id)
  }

  return (
    <section id="top" className="relative pt-22 sm:pt-25 pb-14 sm:pb-20 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        {/* Asymmetric Synaps-style split hero */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-7 lg:gap-10 items-end mb-8 sm:mb-9">
          <motion.div
            initial={{ opacity: 0, y: 18 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.55, ease: [0.23, 1, 0.32, 1] }}
            className="lg:col-span-7"
          >
            <h1 className="text-[clamp(2.5rem,4.55vw,4.05rem)] font-medium leading-[1.03] tracking-[-0.048em] text-[#111113]">
              Every agent,
              <br />
              <span className="text-[#8a8a93] sm:whitespace-nowrap">one quiet workspace.</span>
            </h1>
          </motion.div>

          <motion.div
            initial={{ opacity: 0, y: 16 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.55, delay: 0.08, ease: [0.23, 1, 0.32, 1] }}
            className="lg:col-span-5 flex flex-col gap-5 lg:pb-1.5"
          >
            <p className="text-[16px] sm:text-[17px] leading-[1.5] tracking-[-0.015em] text-[#52525b] max-w-[40ch]">
              Claude, Codex, OpenCode, and Antigravity side by side — across your desk, linked computers, and phone.
            </p>

            <div className="flex flex-wrap items-center gap-2.5">
              <a
                href={release.downloadUrl}
                data-gel
                className="inline-flex items-center justify-center h-[42px] px-5.5 rounded-full bg-[#111113] text-white text-[13.5px] font-medium tracking-[-0.01em] transition-colors hover:bg-[#232327] active:scale-[0.97]"
              >
                Download for Windows
              </a>
              <a
                href="#workspace"
                data-gel
                className="inline-flex items-center justify-center gap-1.5 h-[42px] px-5 rounded-full bg-[#f2f2f4] text-[#111113] text-[13.5px] font-medium tracking-[-0.01em] transition-colors hover:bg-[#e8e8ec] active:scale-[0.97]"
              >
                How it works
                <ArrowDown className="w-3.5 h-3.5 opacity-60" />
              </a>
            </div>

            <div className="flex items-center gap-3 pt-0.5">
              <div className="flex items-center gap-2">
                {PROVIDERS.map((p) => (
                  <span
                    key={p.name}
                    title={p.name}
                    className="inline-flex items-center justify-center w-7 h-7 rounded-[9px] bg-[#f5f5f7] transition-transform duration-200 hover:-translate-y-0.5"
                  >
                    <img
                      src={p.src}
                      alt={p.name}
                      width={15}
                      height={15}
                      className="w-[15px] h-[15px] object-contain grayscale opacity-75"
                      draggable={false}
                    />
                  </span>
                ))}
              </div>
              <span className="text-[12px] font-mono-num text-[#8a8a93]">
                {release.version}
                {release.sizeLabel ? ` · ${release.sizeLabel}` : ''}
              </span>
            </div>
          </motion.div>
        </div>

        {/* Hero WebGL2 Liquid Glass + Golden Mojave Dune Stage */}
        <motion.div
          initial={{ opacity: 0, y: 24, scale: 0.99 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          transition={{ duration: 0.7, delay: 0.14, ease: [0.23, 1, 0.32, 1] }}
          className="glass-host squircle-stage shadow-[0_30px_80px_-24px_rgba(17,17,19,0.28)] bg-[#070709]"
        >
          <GlassProvider
            dark
            backdrop={{
              image: '/assets/dune.webp',
              color: [7 / 255, 7 / 255, 9 / 255, 1],
              strength: [0.62, 0.9],
            }}
            tuning={{ light: 1 }}
          >
            <div className="relative z-10 w-full p-3 sm:p-6 md:p-8">
              {/* Inner concentric app frame */}
              <div className="relative w-full aspect-[16/10] squircle-inner overflow-hidden bg-[#070709] shadow-[0_24px_60px_rgba(0,0,0,0.45),0_0_0_1px_rgba(255,255,255,0.08)]">
                {HERO_VIEWS.map((item) => {
                  const active = item.id === view
                  return (
                    <img
                      key={item.id}
                      src={item.src}
                      srcSet={item.srcSet}
                      sizes="(min-width: 1280px) 1140px, 94vw"
                      width={2000}
                      height={1250}
                      alt={item.alt}
                      fetchPriority={item.id === 'home' ? 'high' : 'auto'}
                      decoding="async"
                      draggable={false}
                      className={`shot-layer absolute inset-0 w-full h-full object-cover object-top transition-[opacity,transform] duration-300 ease-[cubic-bezier(0.23,1,0.32,1)] ${
                        active ? 'opacity-100 scale-100' : 'opacity-0 scale-[1.006] pointer-events-none'
                      }`}
                    />
                  )
                })}
              </div>

              {/* Real WebGL2 Liquid Glass switcher floating over the golden Mojave dune */}
              <div className="relative z-10 flex justify-center mt-4 sm:mt-5">
                <Glass
                  radius={999}
                  kind="clear"
                  size="small"
                  className="inline-flex items-center p-1"
                >
                  <GlassSegments
                    active={view}
                    onPick={pickView}
                    role="tablist"
                    aria-label="Preview workspace views"
                    className="flex items-center gap-0.5"
                  >
                    {HERO_VIEWS.map((item) => {
                      const active = item.id === view
                      return (
                        <button
                          key={item.id}
                          type="button"
                          role="tab"
                          aria-selected={active}
                          data-segment={item.id}
                          data-gel
                          onClick={() => pickView(item.id)}
                          className={`relative px-4 sm:px-5 h-[32px] rounded-full text-[12.5px] tracking-[-0.01em] cursor-pointer transition-colors select-none ${
                            active ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                          }`}
                        >
                          {item.label}
                        </button>
                      )
                    })}
                  </GlassSegments>
                </Glass>
              </div>
            </div>
          </GlassProvider>
        </motion.div>
      </div>
    </section>
  )
}
