import { useEffect, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'

const WORKFLOW_STEPS = [
  {
    id: 'chat',
    label: 'Chat',
    title: 'Focused turns, zero noise.',
    line: 'Reasoning folds into one calm line while edits stay scannable.',
    pillLeft: 'Worked for 42s',
    pillRight: '3 files edited',
    src: '/assets/shots/desktop-chat-dune-2000.webp',
    srcSet: '/assets/shots/desktop-chat-dune-1000.webp 1000w, /assets/shots/desktop-chat-dune-2000.webp 2000w',
    alt: 'Fullscreen Orchestrator chat view with folded reasoning and right-side context panel',
  },
  {
    id: 'models',
    label: 'Models',
    title: 'Any model, any account.',
    line: 'Switch providers mid-chat and track every quota from one panel.',
    pillLeft: 'Claude Opus 5',
    pillRight: 'Personal · Studio',
    src: '/assets/shots/desktop-models-dune-2000.webp',
    srcSet: '/assets/shots/desktop-models-dune-1000.webp 1000w, /assets/shots/desktop-models-dune-2000.webp 2000w',
    alt: 'Single-panel model and account picker floating over Orchestrator Home',
  },
  {
    id: 'diffs',
    label: 'Diffs',
    title: 'Review before it lands.',
    line: 'Inspect staged changes, commit, and open PRs inside each worktree.',
    pillLeft: 'agent/dark-mode',
    pillRight: '+148 −34',
    src: '/assets/shots/desktop-git-dune-2000.webp',
    srcSet: '/assets/shots/desktop-git-dune-1000.webp 1000w, /assets/shots/desktop-git-dune-2000.webp 2000w',
    alt: 'Git changes and unified diff review inside Orchestrator',
  },
  {
    id: 'bots',
    label: 'Bots',
    title: 'Always-on teammates.',
    line: 'Schedule checks, pair bots in rooms, and step in only when needed.',
    pillLeft: '3 active bots',
    pillRight: 'Shipping room',
    src: '/assets/shots/desktop-bots-dune-2000.webp',
    srcSet: '/assets/shots/desktop-bots-dune-1000.webp 1000w, /assets/shots/desktop-bots-dune-2000.webp 2000w',
    alt: 'Autonomous bots view with monochrome avatars and active group room',
  },
] as const

const CYCLE_MS = 6500

export function WorkflowSection() {
  const [activeId, setActiveId] = useState<string>('chat')
  const [paused, setPaused] = useState(false)
  const activeStep = WORKFLOW_STEPS.find((s) => s.id === activeId) ?? WORKFLOW_STEPS[0]

  useEffect(() => {
    if (paused) return
    const t = window.setInterval(() => {
      setActiveId((cur) => {
        const idx = WORKFLOW_STEPS.findIndex((s) => s.id === cur)
        return WORKFLOW_STEPS[(idx + 1) % WORKFLOW_STEPS.length].id
      })
    }, CYCLE_MS)
    return () => window.clearInterval(t)
  }, [paused])

  return (
    <section
      id="workspace"
      className="py-20 sm:py-28 px-5 sm:px-8"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
    >
      <div className="mx-auto max-w-[1200px]">
        {/* Synaps single-row section header + borderless tabs */}
        <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-5 mb-7 sm:mb-9">
          <h2 className="text-[clamp(2rem,3.6vw,3rem)] font-medium leading-[1.06] tracking-[-0.04em] text-[#111113]">
            How it works
          </h2>

          <div
            role="tablist"
            aria-label="Workspace workflow"
            className="relative isolate inline-flex items-center gap-1 self-start sm:self-auto"
          >
            {WORKFLOW_STEPS.map((step) => {
              const active = step.id === activeId
              return (
                <button
                  key={step.id}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  data-gel
                  onClick={() => {
                    setActiveId(step.id)
                    setPaused(true)
                  }}
                  className={`relative px-4 h-[36px] rounded-full text-[13px] tracking-[-0.01em] cursor-pointer transition-colors select-none ${
                    active ? 'text-[#111113] font-medium' : 'text-[#8a8a93] hover:text-[#111113]'
                  }`}
                >
                  {active && (
                    <motion.span
                      layoutId="workflow-tab-wash"
                      transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                      className="absolute inset-0 rounded-full bg-[#f2f2f4] z-0"
                    />
                  )}
                  <span className="relative z-10">{step.label}</span>
                </button>
              )
            })}
          </div>
        </div>

        {/* Spacious gallery stage with concentric inner frame + OLED Dynamic Island pill */}
        <div className="squircle-stage bg-[#f6f6f7] p-5 sm:p-8 md:p-10">
          <div className="flex flex-col items-center text-center mb-6 sm:mb-8 min-h-[72px] justify-center">
            <AnimatePresence mode="wait" initial={false}>
              <motion.div
                key={activeStep.id}
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.24, ease: [0.23, 1, 0.32, 1] }}
                className="flex flex-col items-center gap-1.5"
              >
                <h3 className="text-[22px] sm:text-[26px] font-medium tracking-[-0.03em] text-[#111113]">
                  {activeStep.title}
                </h3>
                <p className="text-[14.5px] sm:text-[15.5px] text-[#52525b] max-w-[58ch]">
                  {activeStep.line}
                </p>
              </motion.div>
            </AnimatePresence>
          </div>

          <div className="relative w-full aspect-[16/10] squircle-inner overflow-hidden bg-[#070709] shadow-[0_24px_60px_-20px_rgba(17,17,19,0.22),0_0_0_1px_rgba(17,17,19,0.06)]">
            {WORKFLOW_STEPS.map((step) => {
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

          {/* Dynamic Island live-activity capsule anchored cleanly beneath the frame */}
          <div className="flex justify-center mt-5 sm:mt-6">
            <motion.div
              layout
              transition={{ type: 'spring', stiffness: 460, damping: 34 }}
              className="inline-flex items-center gap-4 h-[40px] px-4.5 rounded-full bg-[#050507] text-white shadow-[0_14px_30px_-10px_rgba(5,5,7,0.45)] overflow-hidden"
            >
              <AnimatePresence mode="wait" initial={false}>
                <motion.div
                  key={activeStep.id}
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, y: -6 }}
                  transition={{ duration: 0.2, ease: [0.23, 1, 0.32, 1] }}
                  className="inline-flex items-center gap-3 text-[12.5px] whitespace-nowrap"
                >
                  <span className="font-medium tracking-[-0.01em] text-white">
                    {activeStep.pillLeft}
                  </span>
                  <span className="text-white/25" aria-hidden="true">
                    ·
                  </span>
                  <span className="font-mono-num text-[11.5px] text-white/60">
                    {activeStep.pillRight}
                  </span>
                </motion.div>
              </AnimatePresence>
            </motion.div>
          </div>
        </div>
      </div>
    </section>
  )
}
