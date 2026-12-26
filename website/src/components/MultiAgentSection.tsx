import { useEffect, useRef, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import {
  ArrowLeft,
  ArrowRight,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Clock,
  FileCode,
  GitBranch,
  Keyboard,
  Layers,
  LayoutGrid,
  Pencil,
  Plus,
  PlusCircle,
  Search,
  Terminal,
} from 'lucide-react'
import { Glass, GlassProvider, GlassSegments } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { CLEAR_GLASS, DUNE_COLOR, TUNING } from '../lib/glass'

type ProviderId = 'claude' | 'codex' | 'opencode' | 'antigravity'

interface ToolStep {
  kind: 'search' | 'read' | 'edit' | 'run'
  label: string
  meta: string
}

interface AgentThread {
  id: string
  name: string
  provider: ProviderId
  model: string
  branch: string
  status: string
  duration: string
  summary: string
  prompt: string
  steps: ToolStep[]
  diff: { file: string; added: number; removed: number; lines: { sign: '+' | '-' | ' '; text: string }[] }
}

const PROVIDER_META: Record<ProviderId, { name: string; model: string; icon: string }> = {
  claude: { name: 'Claude', model: 'Claude Opus 4.6', icon: asset('assets/providers/claude.png') },
  codex: { name: 'Codex', model: 'Codex 5', icon: asset('assets/providers/codex.svg') },
  opencode: { name: 'OpenCode', model: 'OpenCode Zen', icon: asset('assets/providers/opencode-light.png') },
  antigravity: { name: 'Antigravity', model: 'Gemini Pro', icon: asset('assets/providers/antigravity.png') },
}

const INITIAL_THREADS: AgentThread[] = [
  {
    id: 'atlas',
    name: 'Atlas',
    provider: 'claude',
    model: 'Claude Opus 4.6',
    branch: 'feat/dark-mode',
    status: 'Ready for review',
    duration: '38s',
    summary: 'Added persistent theme state and clean dark surface tokens across settings.',
    prompt: 'Add a dark mode toggle to settings and persist the choice across restarts.',
    steps: [
      { kind: 'search', label: 'Search src/settings', meta: '6 files' },
      { kind: 'read', label: 'Read Appearance.tsx', meta: '112 lines' },
      { kind: 'edit', label: 'Update useTheme.ts', meta: '+19 -2' },
      { kind: 'run', label: 'npm test -- theme', meta: '12 passed' },
    ],
    diff: {
      file: 'src/lib/useTheme.ts',
      added: 19,
      removed: 2,
      lines: [
        { sign: ' ', text: 'export function useTheme() {' },
        { sign: '-', text: "  const [theme, setTheme] = useState('light')" },
        { sign: '+', text: "  const [theme, setTheme] = useState(() => readTheme() ?? 'dark')" },
        { sign: '+', text: '  useEffect(() => persistTheme(theme), [theme])' },
      ],
    },
  },
  {
    id: 'relay',
    name: 'Relay',
    provider: 'codex',
    model: 'Codex 5',
    branch: 'fix/peer-reconnect',
    status: 'Running checks',
    duration: '24s',
    summary: 'Exponential backoff added for sleeping laptops returning to a Tailscale mesh.',
    prompt: 'Reconnect dropped peer sockets automatically when a laptop wakes from sleep.',
    steps: [
      { kind: 'search', label: 'Search internal/remote', meta: '4 files' },
      { kind: 'read', label: 'Read peer_client.go', meta: '204 lines' },
      { kind: 'edit', label: 'Patch reconnectLoop', meta: '+28 -9' },
      { kind: 'run', label: 'go test ./internal/remote', meta: 'running' },
    ],
    diff: {
      file: 'internal/remote/peer_client.go',
      added: 28,
      removed: 9,
      lines: [
        { sign: '-', text: '  time.Sleep(5 * time.Second)' },
        { sign: '+', text: '  delay = min(delay*2, 30*time.Second)' },
        { sign: '+', text: '  select { case <-ctx.Done(): return; case <-time.After(delay): }' },
      ],
    },
  },
  {
    id: 'studio',
    name: 'Studio',
    provider: 'antigravity',
    model: 'Gemini Pro',
    branch: 'qa/mobile-layout',
    status: 'Complete',
    duration: '19s',
    summary: 'Tightened safe-area padding and verified zero horizontal overflow on 390px viewports.',
    prompt: 'Verify the mobile approval sheet fits cleanly inside iOS safe areas.',
    steps: [
      { kind: 'search', label: 'Search mobile/src/sheets', meta: '3 files' },
      { kind: 'read', label: 'Read ApprovalSheet.tsx', meta: '88 lines' },
      { kind: 'edit', label: 'Adjust bottom inset', meta: '+6 -3' },
      { kind: 'run', label: 'playwright check 390x844', meta: '0 issues' },
    ],
    diff: {
      file: 'mobile/src/sheets/ApprovalSheet.tsx',
      added: 6,
      removed: 3,
      lines: [
        { sign: '-', text: '  paddingBottom: 12,' },
        { sign: '+', text: '  paddingBottom: "max(16px, env(safe-area-inset-bottom))",' },
      ],
    },
  },
]

const SPAWN_TEMPLATES: Omit<AgentThread, 'id' | 'provider' | 'model'>[] = [
  {
    name: 'Harbor',
    branch: 'perf/startup-trim',
    status: 'Queued',
    duration: '14s',
    summary: 'Deferred secondary history indexing until after the first window paints.',
    prompt: 'Trim cold startup time by deferring non-critical history indexing.',
    steps: [
      { kind: 'search', label: 'Search desktop/app.go', meta: '2 files' },
      { kind: 'edit', label: 'Move indexer to goroutine', meta: '+11 -4' },
      { kind: 'run', label: 'go test -short ./desktop', meta: 'passed' },
    ],
    diff: {
      file: 'desktop/app.go',
      added: 11,
      removed: 4,
      lines: [
        { sign: '-', text: '  a.history.BuildIndex()' },
        { sign: '+', text: '  go a.history.BuildIndexAsync(ctx)' },
      ],
    },
  },
  {
    name: 'Beacon',
    branch: 'feat/shortcut-bar',
    status: 'Working',
    duration: '11s',
    summary: 'Added quick keyboard hints to switch active threads without reaching for the mouse.',
    prompt: 'Show a subtle shortcut hint on deck navigation controls.',
    steps: [
      { kind: 'read', label: 'Read DeckFooter.tsx', meta: '64 lines' },
      { kind: 'edit', label: 'Add Ctrl + Arrow keys', meta: '+14 -1' },
      { kind: 'run', label: 'npm run build', meta: 'passed' },
    ],
    diff: {
      file: 'src/components/DeckFooter.tsx',
      added: 14,
      removed: 1,
      lines: [
        { sign: '+', text: '  if (e.ctrlKey && e.key === "ArrowRight") next()' },
        { sign: '+', text: '  if (e.ctrlKey && e.key === "ArrowLeft") prev()' },
      ],
    },
  },
  {
    name: 'Orbit',
    branch: 'chore/clean-logs',
    status: 'Ready for review',
    duration: '9s',
    summary: 'Removed noisy debug logs from idle WebSocket heartbeats.',
    prompt: 'Silence heartbeat debug logs when no agents are actively streaming.',
    steps: [
      { kind: 'search', label: 'Search internal/ws', meta: '3 files' },
      { kind: 'edit', label: 'Gate verbose logging', meta: '+5 -8' },
      { kind: 'run', label: 'go test ./internal/ws', meta: 'passed' },
    ],
    diff: {
      file: 'internal/ws/hub.go',
      added: 5,
      removed: 8,
      lines: [
        { sign: '-', text: '  log.Printf("heartbeat tick %d", n)' },
        { sign: '+', text: '  if h.debug { log.Printf("heartbeat tick %d", n) }' },
      ],
    },
  },
]

function StepIcon({ kind }: { kind: ToolStep['kind'] }) {
  if (kind === 'search') return <Search className="w-3.5 h-3.5 text-white/55" strokeWidth={1.8} />
  if (kind === 'read') return <FileCode className="w-3.5 h-3.5 text-white/55" strokeWidth={1.8} />
  if (kind === 'edit') return <Pencil className="w-3.5 h-3.5 text-white/75" strokeWidth={1.8} />
  return <Terminal className="w-3.5 h-3.5 text-white/65" strokeWidth={1.8} />
}

export function MultiAgentSection() {
  const sectionRef = useRef<HTMLElement>(null)
  const [threads, setThreads] = useState<AgentThread[]>(INITIAL_THREADS)
  const [activeId, setActiveId] = useState<string>(INITIAL_THREADS[0].id)
  const [view, setView] = useState<'deck' | 'grid'>('deck')
  const [expanded, setExpanded] = useState(false)
  const [pickerOpen, setPickerOpen] = useState(false)
  const spawnCount = useRef(0)

  const activeIdx = Math.max(0, threads.findIndex((t) => t.id === activeId))
  const activeThread = threads[activeIdx] ?? threads[0]

  const goStep = (dir: -1 | 1) => {
    setThreads((list) => {
      if (!list.length) return list
      const cur = Math.max(0, list.findIndex((t) => t.id === activeId))
      const next = (cur + dir + list.length) % list.length
      setActiveId(list[next].id)
      return list
    })
    setExpanded(false)
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = sectionRef.current
      if (!el) return
      const rect = el.getBoundingClientRect()
      const inView = rect.top < window.innerHeight * 0.78 && rect.bottom > window.innerHeight * 0.22
      if (!inView) return
      if (e.ctrlKey && e.key === 'ArrowLeft') {
        e.preventDefault()
        goStep(-1)
      } else if (e.ctrlKey && e.key === 'ArrowRight') {
        e.preventDefault()
        goStep(1)
      } else if (e.ctrlKey && e.code === 'Space') {
        e.preventDefault()
        setView((v) => (v === 'deck' ? 'grid' : 'deck'))
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  })

  const spawnThread = (provider: ProviderId) => {
    const tpl = SPAWN_TEMPLATES[spawnCount.current % SPAWN_TEMPLATES.length]
    spawnCount.current += 1
    const id = `${tpl.name.toLowerCase()}-${Date.now()}`
    const meta = PROVIDER_META[provider]
    const created: AgentThread = {
      ...tpl,
      id,
      provider,
      model: meta.model,
    }
    setThreads((prev) => {
      const next = prev.length >= 6 ? [...prev.slice(1), created] : [...prev, created]
      return next
    })
    setActiveId(id)
    setView('deck')
    setExpanded(true)
    setPickerOpen(false)
  }

  return (
    <section id="speed" ref={sectionRef} className="on-dark py-16 sm:py-24 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-end mb-8 sm:mb-10">
          <div className="lg:col-span-7">
            <h2 className="text-[clamp(2.1rem,3.9vw,3.35rem)] font-medium leading-[1.04] tracking-[-0.044em] text-[#111113]">
              Built for simplicity.
              <br />
              <span className="text-[#8a8a93]">Fast across every agent.</span>
            </h2>
          </div>
          <div className="lg:col-span-5 lg:pb-1">
            <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-[#52525b] max-w-[44ch]">
              Open new threads in one click, fold noisy tool output, and flip across active work with keyboard shortcuts.
            </p>
          </div>
        </div>

        <div className="glass-host squircle-stage bg-[#070709] shadow-[0_36px_90px_-28px_rgba(7,7,9,0.52)]">
          <GlassProvider
            dark
            backdrop={{
              image: asset('assets/dune.webp'),
              color: DUNE_COLOR,
              strength: [0.54, 0.84],
            }}
            tuning={TUNING}
          >
            <div className="relative z-10 p-4 sm:p-7 md:p-9">
              {/* Top control bar */}
              <div className="flex flex-wrap items-center justify-between gap-3 mb-5 sm:mb-6">
                <div className="flex items-center gap-3">
                  <Glass radius={999} kind="clear" tone={CLEAR_GLASS} className="inline-flex p-1">
                    <GlassSegments
                      active={view}
                      onPick={(v) => setView(v as 'deck' | 'grid')}
                      role="tablist"
                      aria-label="Multi-agent view mode"
                      className="flex items-center gap-0.5"
                    >
                      <button
                        type="button"
                        role="tab"
                        aria-selected={view === 'deck'}
                        data-segment="deck"
                        data-gel
                        onClick={() => setView('deck')}
                        className={`inline-flex items-center gap-1.5 h-[32px] px-3.5 rounded-full text-[12.5px] cursor-pointer transition-colors ${
                          view === 'deck' ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                        }`}
                      >
                        <Layers className="w-3.5 h-3.5" strokeWidth={1.9} />
                        <span>Deck</span>
                      </button>
                      <button
                        type="button"
                        role="tab"
                        aria-selected={view === 'grid'}
                        data-segment="grid"
                        data-gel
                        onClick={() => setView('grid')}
                        className={`inline-flex items-center gap-1.5 h-[32px] px-3.5 rounded-full text-[12.5px] cursor-pointer transition-colors ${
                          view === 'grid' ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                        }`}
                      >
                        <LayoutGrid className="w-3.5 h-3.5" strokeWidth={1.9} />
                        <span>Grid</span>
                      </button>
                    </GlassSegments>
                  </Glass>

                  <span className="hidden sm:inline-flex items-center gap-1.5 text-[11.5px] text-white/55">
                    <kbd className="kbd-key">Ctrl</kbd>
                    <kbd className="kbd-key">Space</kbd>
                  </span>
                </div>

                <div className="flex items-center gap-2.5">
                  <span className="hidden sm:inline-flex items-center gap-1.5 text-[12px] font-mono-num text-white/65">
                    <Layers className="w-3.5 h-3.5 opacity-70" strokeWidth={1.8} />
                    <span>{threads.length} active</span>
                  </span>

                  <div className="relative">
                    <Glass
                      as="button"
                      type="button"
                      radius={999}
                      kind="clear"
                      tone={CLEAR_GLASS}
                      data-gel
                      onClick={() => setPickerOpen((o) => !o)}
                      aria-expanded={pickerOpen}
                      className="inline-flex items-center gap-1.5 h-[38px] px-4 text-[12.5px] font-medium text-white cursor-pointer"
                    >
                      <Plus className="w-4 h-4" strokeWidth={2.2} />
                      <span>New chat</span>
                    </Glass>

                    <AnimatePresence>
                      {pickerOpen && (
                        <motion.div
                          initial={{ opacity: 0, y: 8, scale: 0.96 }}
                          animate={{ opacity: 1, y: 0, scale: 1 }}
                          exit={{ opacity: 0, y: 6, scale: 0.97 }}
                          transition={{ duration: 0.16, ease: [0.23, 1, 0.32, 1] }}
                          className="absolute right-0 mt-2 w-[210px] rounded-[18px] bg-[#0f0f12]/95 p-1.5 shadow-[0_24px_50px_rgba(0,0,0,0.6),inset_0_0_0_1px_rgba(255,255,255,0.12)] z-30"
                        >
                          {(['claude', 'codex', 'opencode', 'antigravity'] as ProviderId[]).map((pid) => {
                            const meta = PROVIDER_META[pid]
                            return (
                              <button
                                key={pid}
                                type="button"
                                data-gel
                                onClick={() => spawnThread(pid)}
                                className="w-full flex items-center gap-2.5 h-[36px] px-2.5 rounded-[12px] text-[12.5px] text-white/90 hover:bg-white/10 transition-colors cursor-pointer text-left"
                              >
                                <span className="w-5 h-5 rounded-[6px] bg-white/90 flex items-center justify-center shrink-0">
                                  <img
                                    src={meta.icon}
                                    alt=""
                                    width={13}
                                    height={13}
                                    className="w-[13px] h-[13px] object-contain"
                                    draggable={false}
                                  />
                                </span>
                                <span className="font-medium">{meta.name}</span>
                              </button>
                            )
                          })}
                        </motion.div>
                      )}
                    </AnimatePresence>
                  </div>
                </div>
              </div>

              {/* Interactive Deck or Grid */}
              <div className="min-h-[340px] sm:min-h-[380px]">
                <AnimatePresence mode="wait" initial={false}>
                  {view === 'deck' ? (
                    <motion.div
                      key={`deck-${activeThread.id}`}
                      initial={{ opacity: 0, y: 10, scale: 0.99 }}
                      animate={{ opacity: 1, y: 0, scale: 1 }}
                      exit={{ opacity: 0, y: -8, scale: 0.99 }}
                      transition={{ duration: 0.16, ease: [0.23, 1, 0.32, 1] }}
                      className="squircle-inner bg-[#0c0c0f]/52 p-5 sm:p-7 md:p-8 shadow-[0_24px_60px_rgba(0,0,0,0.38),inset_0_0_0_1px_rgba(255,255,255,0.12)]"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-3 mb-5">
                        <div className="flex items-center gap-3 min-w-0">
                          <span className="w-9 h-9 rounded-[11px] bg-white/92 flex items-center justify-center shrink-0">
                            <img
                              src={PROVIDER_META[activeThread.provider].icon}
                              alt={PROVIDER_META[activeThread.provider].name}
                              width={20}
                              height={20}
                              className="w-5 h-5 object-contain"
                              draggable={false}
                            />
                          </span>
                          <div className="min-w-0">
                            <div className="text-[16px] font-medium tracking-[-0.02em] text-white truncate">
                              {activeThread.name}
                            </div>
                            <div className="text-[12px] text-white/55 truncate">
                              {activeThread.model}
                            </div>
                          </div>
                        </div>

                        <div className="flex flex-wrap items-center gap-2">
                          <span className="inline-flex items-center gap-1.5 h-[28px] px-3 rounded-full bg-white/[0.07] text-[11.5px] font-mono-num text-white/75">
                            <GitBranch className="w-3.5 h-3.5 opacity-70" strokeWidth={1.8} />
                            <span>{activeThread.branch}</span>
                          </span>
                          <span className="inline-flex items-center gap-1.5 h-[28px] px-3 rounded-full bg-white/[0.07] text-[11.5px] text-white/80">
                            <span className="w-1.5 h-1.5 rounded-full bg-[#e0b278]" />
                            <span>{activeThread.status}</span>
                          </span>
                        </div>
                      </div>

                      <div className="text-[15.5px] sm:text-[17px] leading-[1.45] tracking-[-0.015em] text-white/92 mb-5 max-w-[60ch]">
                        {activeThread.prompt}
                      </div>

                      <div className="mb-4">
                        <Glass
                          as="button"
                          type="button"
                          radius={999}
                          kind="clear"
                          tone={CLEAR_GLASS}
                          data-gel
                          onClick={() => setExpanded((e) => !e)}
                          aria-expanded={expanded}
                          className="inline-flex items-center gap-2 h-[34px] px-4 text-[12px] text-white/90 cursor-pointer"
                        >
                          <Clock className="w-3.5 h-3.5 opacity-75" strokeWidth={1.9} />
                          <span className="font-medium">Worked for {activeThread.duration}</span>
                          <span className="text-white/50 font-mono-num">{activeThread.steps.length} steps</span>
                          <ChevronDown
                            className={`w-3.5 h-3.5 opacity-70 transition-transform duration-200 ${
                              expanded ? 'rotate-180' : ''
                            }`}
                            strokeWidth={2}
                          />
                        </Glass>
                      </div>

                      <AnimatePresence initial={false}>
                        {expanded && (
                          <motion.div
                            initial={{ opacity: 0, height: 0 }}
                            animate={{ opacity: 1, height: 'auto' }}
                            exit={{ opacity: 0, height: 0 }}
                            transition={{ duration: 0.24, ease: [0.23, 1, 0.32, 1] }}
                            className="overflow-hidden"
                          >
                            <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 pt-1 pb-5">
                              <div className="lg:col-span-5 flex flex-col gap-1.5">
                                {activeThread.steps.map((step, i) => (
                                  <div
                                    key={i}
                                    className="flex items-center justify-between gap-3 h-[34px] px-3 rounded-[10px] bg-white/[0.045] text-[12px]"
                                  >
                                    <span className="inline-flex items-center gap-2 text-white/85 min-w-0 truncate">
                                      <StepIcon kind={step.kind} />
                                      <span className="truncate">{step.label}</span>
                                    </span>
                                    <span className="font-mono-num text-[11px] text-white/45 shrink-0">
                                      {step.meta}
                                    </span>
                                  </div>
                                ))}
                              </div>
                              <div className="lg:col-span-7 rounded-[12px] bg-black/50 p-3.5 font-mono-num text-[11.5px] leading-[1.6] shadow-[inset_0_0_0_1px_rgba(255,255,255,0.07)] overflow-x-auto">
                                <div className="flex items-center justify-between mb-2 text-[11px] text-white/50">
                                  <span>{activeThread.diff.file}</span>
                                  <span>
                                    <span className="text-emerald-300/90">+{activeThread.diff.added}</span>{' '}
                                    <span className="text-rose-300/80">-{activeThread.diff.removed}</span>
                                  </span>
                                </div>
                                {activeThread.diff.lines.map((line, i) => (
                                  <div
                                    key={i}
                                    className={`px-2 rounded-[4px] whitespace-pre ${
                                      line.sign === '+'
                                        ? 'bg-emerald-500/12 text-emerald-100'
                                        : line.sign === '-'
                                          ? 'bg-rose-500/12 text-rose-100/80'
                                          : 'text-white/60'
                                    }`}
                                  >
                                    {line.sign === ' ' ? '  ' : `${line.sign} `}
                                    {line.text}
                                  </div>
                                ))}
                              </div>
                            </div>
                          </motion.div>
                        )}
                      </AnimatePresence>

                      <p className="text-[14px] sm:text-[15px] leading-[1.55] text-white/70 max-w-[60ch]">
                        {activeThread.summary}
                      </p>
                    </motion.div>
                  ) : (
                    <motion.div
                      key="grid"
                      initial={{ opacity: 0, y: 10 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -8 }}
                      transition={{ duration: 0.16, ease: [0.23, 1, 0.32, 1] }}
                      className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5"
                    >
                      {threads.map((thread) => {
                        const selected = thread.id === activeThread.id
                        return (
                          <button
                            key={thread.id}
                            type="button"
                            data-gel
                            onClick={() => {
                              setActiveId(thread.id)
                              setView('deck')
                            }}
                            className={`text-left squircle-inner p-5 cursor-pointer transition-colors bg-[#0c0c0f]/86 shadow-[inset_0_0_0_1px_rgba(255,255,255,0.1)] hover:bg-[#131318]/92 ${
                              selected ? 'shadow-[inset_0_0_0_1px_rgba(255,255,255,0.34)]' : ''
                            }`}
                          >
                            <div className="flex items-center justify-between gap-2 mb-3">
                              <div className="flex items-center gap-2.5 min-w-0">
                                <span className="w-7 h-7 rounded-[8px] bg-white/92 flex items-center justify-center shrink-0">
                                  <img
                                    src={PROVIDER_META[thread.provider].icon}
                                    alt=""
                                    width={15}
                                    height={15}
                                    className="w-[15px] h-[15px] object-contain"
                                    draggable={false}
                                  />
                                </span>
                                <span className="text-[14px] font-medium text-white truncate">
                                  {thread.name}
                                </span>
                              </div>
                              <span className="text-[11px] font-mono-num text-white/45 shrink-0">
                                {thread.duration}
                              </span>
                            </div>
                            <p className="text-[13px] leading-[1.45] text-white/65 line-clamp-2 mb-3.5">
                              {thread.summary}
                            </p>
                            <div className="inline-flex items-center gap-1.5 text-[11px] font-mono-num text-white/50">
                              <GitBranch className="w-3 h-3" strokeWidth={1.8} />
                              <span className="truncate">{thread.branch}</span>
                            </div>
                          </button>
                        )
                      })}
                    </motion.div>
                  )}
                </AnimatePresence>
              </div>

              {/* Bottom refractive deck switcher + Ctrl + Arrows hint */}
              <div className="flex flex-nowrap items-center justify-center gap-2 sm:gap-3 mt-5 sm:mt-6">
                <Glass
                  as="button"
                  type="button"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  onClick={() => goStep(-1)}
                  aria-label="Previous agent"
                  className="inline-flex items-center justify-center w-[34px] h-[34px] sm:w-[38px] sm:h-[38px] shrink-0 text-white cursor-pointer"
                >
                  <ChevronLeft className="w-4 h-4" strokeWidth={2} />
                </Glass>

                <Glass radius={999} kind="clear" tone={CLEAR_GLASS} className="inline-flex p-1 min-w-0 max-w-[calc(100%-84px)] sm:max-w-full overflow-x-auto">
                  <GlassSegments
                    active={activeThread.id}
                    onPick={(id) => {
                      setActiveId(id)
                      setView('deck')
                      setExpanded(false)
                    }}
                    role="tablist"
                    aria-label="Active agent threads"
                    className="flex items-center gap-0.5"
                  >
                    {threads.map((t) => {
                      const active = t.id === activeThread.id
                      return (
                        <button
                          key={t.id}
                          type="button"
                          role="tab"
                          aria-selected={active}
                          data-segment={t.id}
                          data-gel
                          onClick={() => {
                            setActiveId(t.id)
                            setView('deck')
                            setExpanded(false)
                          }}
                          className={`inline-flex items-center gap-1.5 h-[30px] px-2.5 sm:px-3.5 rounded-full text-[11.5px] sm:text-[12px] cursor-pointer transition-colors whitespace-nowrap ${
                            active ? 'text-white font-medium' : 'text-white/60 hover:text-white'
                          }`}
                        >
                          <img
                            src={PROVIDER_META[t.provider].icon}
                            alt=""
                            width={12}
                            height={12}
                            className="w-3 h-3 object-contain rounded-[3px] bg-white/90 p-[1px]"
                            draggable={false}
                          />
                          <span>{t.name}</span>
                        </button>
                      )
                    })}
                  </GlassSegments>
                </Glass>

                <Glass
                  as="button"
                  type="button"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  onClick={() => goStep(1)}
                  aria-label="Next agent"
                  className="inline-flex items-center justify-center w-[34px] h-[34px] sm:w-[38px] sm:h-[38px] shrink-0 text-white cursor-pointer"
                >
                  <ChevronRight className="w-4 h-4" strokeWidth={2} />
                </Glass>

                <div className="hidden md:inline-flex items-center gap-1.5 ml-2 text-[11.5px] text-white/55">
                  <kbd className="kbd-key">Ctrl</kbd>
                  <kbd className="kbd-key" aria-label="Left arrow">
                    <ArrowLeft className="w-3 h-3" strokeWidth={2} />
                  </kbd>
                  <kbd className="kbd-key" aria-label="Right arrow">
                    <ArrowRight className="w-3 h-3" strokeWidth={2} />
                  </kbd>
                </div>
              </div>
            </div>
          </GlassProvider>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-6 md:gap-10 mt-10 sm:mt-12">
          <div className="flex items-start gap-3">
            <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113] shrink-0">
              <Keyboard className="w-4 h-4" strokeWidth={1.9} />
            </span>
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                Ctrl + Arrow navigation
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-[#52525b] mt-0.5">
                Step across live agents or press Ctrl + Space to view them side by side.
              </p>
            </div>
          </div>

          <div className="flex items-start gap-3">
            <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113] shrink-0">
              <PlusCircle className="w-4 h-4" strokeWidth={1.9} />
            </span>
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                One-click new chats
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-[#52525b] mt-0.5">
                Spin up a fresh thread on any provider or account without losing focus.
              </p>
            </div>
          </div>

          <div className="flex items-start gap-3">
            <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113] shrink-0">
              <Layers className="w-4 h-4" strokeWidth={1.9} />
            </span>
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                Quiet folded turns
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-[#52525b] mt-0.5">
                Tool calls collapse into one crisp line until you want to inspect the diff.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
