import { useEffect, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import {
  Activity,
  CheckCircle2,
  Cpu,
  GitBranch,
  GitCompare,
  Globe,
  Home,
  MessageSquare,
  SlidersHorizontal,
  Sparkles,
  Terminal,
} from 'lucide-react'
import { Glass, GlassProvider, GlassSegments } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { CLEAR_GLASS, DUNE_COLOR, TUNING } from '../lib/glass'

const WORKSPACE_VIEWS = [
  {
    id: 'models',
    label: 'Models',
    icon: SlidersHorizontal,
    title: 'Any model, any account.',
    line: 'Switch providers mid-chat and keep every quota visible from one compact panel.',
    statusIcon: Sparkles,
    statusLeft: 'Claude Opus 4.6',
    statusRight: 'Personal & Studio',
    src: asset('assets/shots/desktop-models-dune-2000.webp'),
    srcSet: `${asset('assets/shots/desktop-models-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-models-dune-2000.webp')} 2000w`,
    alt: 'Single-panel model and account picker floating over Orchestrator Home',
  },
  {
    id: 'chat',
    label: 'Chat',
    icon: MessageSquare,
    title: 'Focused turns, zero noise.',
    line: 'Reasoning folds into one calm line while file edits and context stay right beside you.',
    statusIcon: CheckCircle2,
    statusLeft: 'Worked for 42s',
    statusRight: '3 files edited',
    src: asset('assets/shots/desktop-chat-dune-2000.webp'),
    srcSet: `${asset('assets/shots/desktop-chat-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-chat-dune-2000.webp')} 2000w`,
    alt: 'Fullscreen Orchestrator chat view with folded reasoning and right-side context panel',
  },
  {
    id: 'diffs',
    label: 'Diffs',
    icon: GitCompare,
    title: 'Review before it lands.',
    line: 'Inspect staged changes, commit, and publish pull requests inside each worktree.',
    statusIcon: GitBranch,
    statusLeft: 'agent/dark-mode',
    statusRight: '+148 -34',
    src: asset('assets/shots/desktop-git-dune-2000.webp'),
    srcSet: `${asset('assets/shots/desktop-git-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-git-dune-2000.webp')} 2000w`,
    alt: 'Git changes and unified diff review inside Orchestrator',
  },
  {
    id: 'home',
    label: 'Home',
    icon: Home,
    title: 'Your entire studio at a glance.',
    line: 'See daily usage, active bots, running sessions, and linked machines in one place.',
    statusIcon: Activity,
    statusLeft: '184M tokens',
    statusRight: '4 active projects',
    src: asset('assets/shots/desktop-home-dune-2000.webp'),
    srcSet: `${asset('assets/shots/desktop-home-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-home-dune-2000.webp')} 2000w`,
    alt: 'Orchestrator Home screen showing activity heatmap and active bots',
  },
] as const

const CAPABILITIES = [
  { icon: Cpu, title: 'All major providers', line: 'Claude, Codex, OpenCode, and Antigravity under one roof.' },
  { icon: GitBranch, title: 'Isolated worktrees', line: 'Every task runs in its own branch so agents never collide.' },
  { icon: Terminal, title: 'Inline diffs & commits', line: 'Review changes, stage hunks, and ship without leaving.' },
  { icon: Globe, title: 'Embedded live browser', line: 'Preview running dev servers right beside the conversation.' },
] as const

const CYCLE_MS = 6500

export function WorkspaceSection() {
  const [activeId, setActiveId] = useState<string>('models')
  const [paused, setPaused] = useState(false)
  const activeView = WORKSPACE_VIEWS.find((s) => s.id === activeId) ?? WORKSPACE_VIEWS[0]
  const StatusIcon = activeView.statusIcon

  useEffect(() => {
    if (paused) return
    const t = window.setInterval(() => {
      setActiveId((cur) => {
        const idx = WORKSPACE_VIEWS.findIndex((s) => s.id === cur)
        return WORKSPACE_VIEWS[(idx + 1) % WORKSPACE_VIEWS.length].id
      })
    }, CYCLE_MS)
    return () => window.clearInterval(t)
  }, [paused])

  return (
    <section
      id="workspace"
      className="on-dark py-16 sm:py-24 px-5 sm:px-8"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
    >
      <div className="mx-auto max-w-[1200px]">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-end mb-8 sm:mb-10">
          <div className="lg:col-span-7">
            <h2 className="text-[clamp(2.1rem,3.9vw,3.35rem)] font-medium leading-[1.04] tracking-[-0.044em] text-[#111113]">
              Everything in one place.
            </h2>
          </div>
          <div className="lg:col-span-5 lg:pb-1">
            <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-[#52525b] max-w-[44ch]">
              Models, accounts, git diffs, live previews, and terminal runs inside a single native window.
            </p>
          </div>
        </div>

        <div className="glass-host squircle-stage bg-[#070709] shadow-[0_36px_90px_-28px_rgba(7,7,9,0.52)]">
          <GlassProvider
            dark
            backdrop={{
              image: asset('assets/dune.webp'),
              color: DUNE_COLOR,
              strength: [0.42, 0.72],
            }}
            tuning={TUNING}
          >
            <div className="relative z-10 p-4 sm:p-7 md:p-9">
              <div className="flex flex-col md:flex-row md:items-center justify-between gap-4 mb-6 sm:mb-7">
                <div className="min-h-[58px] flex items-center">
                  <AnimatePresence mode="wait" initial={false}>
                    <motion.div
                      key={activeView.id}
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -6 }}
                      transition={{ duration: 0.2, ease: [0.23, 1, 0.32, 1] }}
                    >
                      <h3 className="text-[20px] sm:text-[24px] font-medium tracking-[-0.03em] text-white">
                        {activeView.title}
                      </h3>
                      <p className="text-[13.5px] sm:text-[14.5px] text-white/62 mt-0.5 max-w-[56ch]">
                        {activeView.line}
                      </p>
                    </motion.div>
                  </AnimatePresence>
                </div>

                <Glass
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  className="inline-flex p-1 self-start md:self-auto shrink-0"
                >
                  <GlassSegments
                    active={activeId}
                    onPick={(id) => {
                      setActiveId(id)
                      setPaused(true)
                    }}
                    role="tablist"
                    aria-label="Workspace tools"
                    className="flex items-center gap-0.5"
                  >
                    {WORKSPACE_VIEWS.map((step) => {
                      const Icon = step.icon
                      const active = step.id === activeId
                      return (
                        <button
                          key={step.id}
                          type="button"
                          role="tab"
                          aria-selected={active}
                          data-segment={step.id}
                          data-gel
                          onClick={() => {
                            setActiveId(step.id)
                            setPaused(true)
                          }}
                          className={`inline-flex items-center gap-1.5 h-[32px] px-3 sm:px-3.5 rounded-full text-[12.5px] tracking-[-0.01em] cursor-pointer transition-colors select-none whitespace-nowrap ${
                            active ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                          }`}
                        >
                          <Icon className="w-3.5 h-3.5 shrink-0" strokeWidth={1.9} />
                          <span>{step.label}</span>
                        </button>
                      )
                    })}
                  </GlassSegments>
                </Glass>
              </div>

              <div className="relative w-full aspect-[16/10] squircle-inner overflow-hidden bg-[#070709] shadow-[0_24px_60px_rgba(0,0,0,0.5),0_0_0_1px_rgba(255,255,255,0.08)]">
                {WORKSPACE_VIEWS.map((step) => {
                  const active = step.id === activeId
                  return (
                    <img
                      key={step.id}
                      src={step.src}
                      srcSet={step.srcSet}
                      sizes="(min-width: 1280px) 1120px, 92vw"
                      width={2000}
                      height={1250}
                      alt={step.alt}
                      decoding="async"
                      draggable={false}
                      className={`shot-layer absolute inset-0 w-full h-full object-cover object-top transition-[opacity,transform] duration-300 ease-[cubic-bezier(0.23,1,0.32,1)] ${
                        active ? 'opacity-100 scale-100' : 'opacity-0 scale-[1.005] pointer-events-none'
                      }`}
                    />
                  )
                })}
              </div>

              <div className="flex justify-center mt-5">
                <Glass radius={999} kind="clear" tone={CLEAR_GLASS} className="inline-flex h-[38px] px-4 items-center">
                  <AnimatePresence mode="wait" initial={false}>
                    <motion.div
                      key={activeView.id}
                      initial={{ opacity: 0, y: 5 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -5 }}
                      transition={{ duration: 0.18, ease: [0.23, 1, 0.32, 1] }}
                      className="inline-flex items-center gap-2.5 text-[12px] whitespace-nowrap"
                    >
                      <StatusIcon className="w-3.5 h-3.5 text-white/80" strokeWidth={1.9} />
                      <span className="font-medium text-white">{activeView.statusLeft}</span>
                      <span className="h-3 w-px bg-white/20" aria-hidden="true" />
                      <span className="font-mono-num text-[11.5px] text-white/65">
                        {activeView.statusRight}
                      </span>
                    </motion.div>
                  </AnimatePresence>
                </Glass>
              </div>
            </div>
          </GlassProvider>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6 sm:gap-8 mt-10 sm:mt-12">
          {CAPABILITIES.map((cap) => {
            const Icon = cap.icon
            return (
              <div key={cap.title} className="flex flex-col gap-2.5">
                <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113]">
                  <Icon className="w-4 h-4" strokeWidth={1.9} />
                </span>
                <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                  {cap.title}
                </h3>
                <p className="text-[13.5px] leading-[1.5] text-[#52525b]">
                  {cap.line}
                </p>
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}
