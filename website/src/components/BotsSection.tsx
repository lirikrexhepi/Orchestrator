import { useEffect, useRef, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import {
  AppWindow,
  Bell,
  Clock,
  Eye,
  Hash,
  MessagesSquare,
  PackageCheck,
  Play,
  RotateCcw,
  ShieldCheck,
  Users,
} from 'lucide-react'
import {
  Glass,
  GlassProvider,
  GlassSegments,
  GlassSwitch,
} from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { CLEAR_GLASS, DUNE_COLOR, TUNING } from '../lib/glass'

const BOTS = [
  { id: 'reviewer', name: 'Atlas Reviewer', role: 'Diff review', icon: ShieldCheck, detail: 'Watches pull requests' },
  { id: 'qa', name: 'Design QA', role: 'Visual check', icon: Eye, detail: 'Verifies mobile viewports' },
  { id: 'release', name: 'Release Watch', role: 'Release guard', icon: PackageCheck, detail: 'Checks builds and notes' },
] as const

const ROOM_MESSAGES = [
  {
    id: 'm1',
    botId: 'reviewer',
    time: '10:38 PM',
    text: 'Diff looks clean. Offloaded unit tests finished on Studio PC with zero regressions.',
  },
  {
    id: 'm2',
    botId: 'qa',
    time: '10:39 PM',
    text: 'Checked 1440px desktop and 390px mobile layouts. Zero horizontal overflow and sharp images.',
  },
  {
    id: 'm3',
    botId: 'release',
    time: '10:39 PM',
    text: 'Release notes validated. Ready to ship v1.3.1 when you say go.',
  },
] as const

export function BotsSection() {
  const [mode, setMode] = useState<'room' | 'app'>('room')
  const [autoRun, setAutoRun] = useState(true)
  const [shownCount, setShownCount] = useState<number>(ROOM_MESSAGES.length)
  const [running, setRunning] = useState(false)
  const timersRef = useRef<number[]>([])

  useEffect(() => {
    return () => {
      for (const id of timersRef.current) window.clearTimeout(id)
    }
  }, [])

  const runCheck = () => {
    for (const id of timersRef.current) window.clearTimeout(id)
    timersRef.current = []
    setMode('room')
    setShownCount(0)
    setRunning(true)

    ROOM_MESSAGES.forEach((_, idx) => {
      const id = window.setTimeout(() => {
        setShownCount(idx + 1)
        if (idx === ROOM_MESSAGES.length - 1) setRunning(false)
      }, (idx + 1) * 650)
      timersRef.current.push(id)
    })
  }

  return (
    <section id="bots" className="on-dark py-16 sm:py-24 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-end mb-8 sm:mb-10">
          <div className="lg:col-span-7">
            <h2 className="text-[clamp(2.1rem,3.9vw,3.35rem)] font-medium leading-[1.04] tracking-[-0.044em] text-[#111113]">
              Autonomous bots.
              <br />
              <span className="text-[#8a8a93]">Always on in shared rooms.</span>
            </h2>
          </div>
          <div className="lg:col-span-5 lg:pb-1">
            <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-[#52525b] max-w-[44ch]">
              Schedule recurring checks, pair bots in group rooms, and step in only when something needs your call.
            </p>
          </div>
        </div>

        <div className="glass-host squircle-stage bg-[#070709] shadow-[0_36px_90px_-28px_rgba(7,7,9,0.52)]">
          <GlassProvider
            dark
            backdrop={{
              image: asset('assets/dune.webp'),
              color: DUNE_COLOR,
              strength: [0.46, 0.78],
            }}
            tuning={TUNING}
          >
            <div className="relative z-10 p-4 sm:p-7 md:p-9">
              <div className="flex flex-wrap items-center justify-between gap-3 mb-5 sm:mb-6">
                <Glass radius={999} kind="clear" tone={CLEAR_GLASS} className="inline-flex p-1">
                  <GlassSegments
                    active={mode}
                    onPick={(v) => setMode(v as 'room' | 'app')}
                    role="tablist"
                    aria-label="Bots view mode"
                    className="flex items-center gap-0.5"
                  >
                    <button
                      type="button"
                      role="tab"
                      aria-selected={mode === 'room'}
                      data-segment="room"
                      data-gel
                      onClick={() => setMode('room')}
                      className={`inline-flex items-center gap-1.5 h-[32px] px-3.5 rounded-full text-[12.5px] cursor-pointer transition-colors whitespace-nowrap ${
                        mode === 'room' ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                      }`}
                    >
                      <MessagesSquare className="w-3.5 h-3.5" strokeWidth={1.9} />
                      <span>Live Room</span>
                    </button>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={mode === 'app'}
                      data-segment="app"
                      data-gel
                      onClick={() => setMode('app')}
                      className={`inline-flex items-center gap-1.5 h-[32px] px-3.5 rounded-full text-[12.5px] cursor-pointer transition-colors whitespace-nowrap ${
                        mode === 'app' ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                      }`}
                    >
                      <AppWindow className="w-3.5 h-3.5" strokeWidth={1.9} />
                      <span>In the app</span>
                    </button>
                  </GlassSegments>
                </Glass>

                <Glass
                  as="button"
                  type="button"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  onClick={runCheck}
                  disabled={running}
                  className="inline-flex items-center gap-1.5 h-[38px] px-4 text-[12.5px] font-medium text-white cursor-pointer disabled:opacity-60"
                >
                  {running ? (
                    <RotateCcw className="w-3.5 h-3.5 animate-spin" strokeWidth={2} />
                  ) : (
                    <Play className="w-3.5 h-3.5 fill-current" strokeWidth={1.8} />
                  )}
                  <span>{running ? 'Running check' : 'Run check'}</span>
                </Glass>
              </div>

              <div className="relative squircle-inner overflow-hidden bg-[#0b0b0e]/88 shadow-[0_24px_60px_rgba(0,0,0,0.48),inset_0_0_0_1px_rgba(255,255,255,0.1)] min-h-[360px] sm:min-h-[410px]">
                <AnimatePresence mode="wait" initial={false}>
                  {mode === 'room' ? (
                    <motion.div
                      key="room"
                      initial={{ opacity: 0, y: 10 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -8 }}
                      transition={{ duration: 0.22, ease: [0.23, 1, 0.32, 1] }}
                      className="grid grid-cols-1 lg:grid-cols-12 min-h-[360px] sm:min-h-[410px]"
                    >
                      {/* Left bot roster */}
                      <div className="lg:col-span-4 p-4 sm:p-5 bg-white/[0.025] border-b lg:border-b-0 lg:border-r border-white/[0.07] flex flex-col justify-between gap-5">
                        <div>
                          <div className="inline-flex items-center gap-1.5 text-[12px] font-medium text-white/55 mb-3.5 px-2">
                            <Hash className="w-3.5 h-3.5" strokeWidth={2} />
                            <span>shipping</span>
                          </div>
                          <div className="flex flex-col gap-1.5">
                            {BOTS.map((bot) => {
                              const Icon = bot.icon
                              return (
                                <div
                                  key={bot.id}
                                  className="flex items-center gap-3 p-2.5 rounded-[12px] bg-white/[0.04]"
                                >
                                  <span className="w-8 h-8 rounded-[10px] bg-white/10 text-white flex items-center justify-center shrink-0">
                                    <Icon className="w-4 h-4" strokeWidth={1.8} />
                                  </span>
                                  <div className="min-w-0 flex-1">
                                    <div className="text-[13px] font-medium text-white truncate">
                                      {bot.name}
                                    </div>
                                    <div className="text-[11.5px] text-white/50 truncate">
                                      {bot.detail}
                                    </div>
                                  </div>
                                  <span
                                    className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                                      autoRun ? 'bg-emerald-400' : 'bg-white/25'
                                    }`}
                                  />
                                </div>
                              )
                            })}
                          </div>
                        </div>

                        <div className="flex items-center justify-between gap-3 px-2 pt-3 border-t border-white/[0.07]">
                          <span className="text-[12.5px] text-white/75">Auto-run on push</span>
                          <GlassSwitch
                            checked={autoRun}
                            onChange={setAutoRun}
                            aria-label="Toggle auto-run on push"
                            color="#c99357"
                            width={52}
                            height={26}
                          />
                        </div>
                      </div>

                      {/* Right shared room feed */}
                      <div className="lg:col-span-8 p-5 sm:p-7 flex flex-col justify-between gap-5">
                        <div className="flex flex-col gap-4">
                          <div className="flex items-center justify-between gap-2 pb-3 border-b border-white/[0.07]">
                            <div className="inline-flex items-center gap-2 text-[14px] font-medium text-white">
                              <Hash className="w-4 h-4 text-white/55" strokeWidth={2} />
                              <span>shipping</span>
                            </div>
                            <span className="text-[11.5px] font-mono-num text-white/45">
                              {running ? 'Checking commit' : `${shownCount} updates`}
                            </span>
                          </div>

                          <div className="flex flex-col gap-3 min-h-[210px]">
                            <AnimatePresence initial={false}>
                              {ROOM_MESSAGES.slice(0, shownCount).map((msg) => {
                                const bot = BOTS.find((b) => b.id === msg.botId) ?? BOTS[0]
                                const Icon = bot.icon
                                return (
                                  <motion.div
                                    key={msg.id}
                                    initial={{ opacity: 0, y: 10, scale: 0.985 }}
                                    animate={{ opacity: 1, y: 0, scale: 1 }}
                                    exit={{ opacity: 0 }}
                                    transition={{ type: 'spring', stiffness: 420, damping: 32 }}
                                    className="flex items-start gap-3"
                                  >
                                    <span className="w-7 h-7 rounded-[9px] bg-white/10 text-white/90 flex items-center justify-center shrink-0 mt-0.5">
                                      <Icon className="w-3.5 h-3.5" strokeWidth={1.9} />
                                    </span>
                                    <div className="min-w-0 flex-1">
                                      <div className="flex items-baseline gap-2 mb-1">
                                        <span className="text-[13px] font-medium text-white">
                                          {bot.name}
                                        </span>
                                        <span className="text-[11px] font-mono-num text-white/40">
                                          {msg.time}
                                        </span>
                                      </div>
                                      <div className="inline-block rounded-[14px] bg-white/[0.06] px-3.5 py-2.5 text-[13.5px] leading-[1.48] text-white/85">
                                        {msg.text}
                                      </div>
                                    </div>
                                  </motion.div>
                                )
                              })}
                            </AnimatePresence>

                            {running && shownCount < ROOM_MESSAGES.length && (
                              <motion.div
                                initial={{ opacity: 0 }}
                                animate={{ opacity: 1 }}
                                className="inline-flex items-center gap-2 pl-10 text-[12px] text-white/50"
                              >
                                <span className="w-1.5 h-1.5 rounded-full bg-white/55 animate-pulse" />
                                <span>{BOTS[shownCount]?.name} is reviewing</span>
                              </motion.div>
                            )}
                          </div>
                        </div>

                        <div className="flex items-center justify-between gap-3 pt-3 border-t border-white/[0.07] text-[12px] text-white/50">
                          <span>Press Run check to replay the room sequence.</span>
                          <span className="font-mono-num">
                            {autoRun ? 'Armed' : 'Paused'}
                          </span>
                        </div>
                      </div>
                    </motion.div>
                  ) : (
                    <motion.div
                      key="app"
                      initial={{ opacity: 0, scale: 0.99 }}
                      animate={{ opacity: 1, scale: 1 }}
                      exit={{ opacity: 0 }}
                      transition={{ duration: 0.24, ease: [0.23, 1, 0.32, 1] }}
                      className="relative w-full aspect-[16/10]"
                    >
                      <img
                        src={asset('assets/shots/desktop-bots-dune-2000.webp')}
                        srcSet={`${asset('assets/shots/desktop-bots-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-bots-dune-2000.webp')} 2000w`}
                        sizes="(min-width: 1280px) 1120px, 92vw"
                        width={2000}
                        height={1250}
                        alt="Autonomous bots view and shared group room inside Orchestrator"
                        decoding="async"
                        draggable={false}
                        className="w-full h-full object-cover object-top"
                      />
                    </motion.div>
                  )}
                </AnimatePresence>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-3 gap-6 md:gap-10 mt-8 sm:mt-10 pt-7 border-t border-white/[0.08]">
                <div className="flex items-start gap-3">
                  <span className="inline-flex items-center justify-center w-8 h-8 rounded-[10px] bg-white/[0.08] text-white/90 shrink-0">
                    <Clock className="w-4 h-4" strokeWidth={1.8} />
                  </span>
                  <div>
                    <h3 className="text-[14.5px] font-medium text-white">Scheduled routines</h3>
                    <p className="text-[13px] leading-[1.5] text-white/55 mt-0.5">
                      Run nightly audits, PR sweeps, or smoke checks on your own schedule.
                    </p>
                  </div>
                </div>
                <div className="flex items-start gap-3">
                  <span className="inline-flex items-center justify-center w-8 h-8 rounded-[10px] bg-white/[0.08] text-white/90 shrink-0">
                    <Users className="w-4 h-4" strokeWidth={1.8} />
                  </span>
                  <div>
                    <h3 className="text-[14.5px] font-medium text-white">Shared bot rooms</h3>
                    <p className="text-[13px] leading-[1.5] text-white/55 mt-0.5">
                      Group specialists together so they hand off reviews and verify fixes.
                    </p>
                  </div>
                </div>
                <div className="flex items-start gap-3">
                  <span className="inline-flex items-center justify-center w-8 h-8 rounded-[10px] bg-white/[0.08] text-white/90 shrink-0">
                    <Bell className="w-4 h-4" strokeWidth={1.8} />
                  </span>
                  <div>
                    <h3 className="text-[14.5px] font-medium text-white">Quiet until needed</h3>
                    <p className="text-[13px] leading-[1.5] text-white/55 mt-0.5">
                      Bots stay out of your way and ping you only when approval is required.
                    </p>
                  </div>
                </div>
              </div>
            </div>
          </GlassProvider>
        </div>
      </div>
    </section>
  )
}
