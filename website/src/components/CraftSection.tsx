import { useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { ArrowUpRight, Lock } from 'lucide-react'
import {
  Glass,
  GlassProvider,
  GlassSegments,
  GlassSwitch,
} from '../vendor/liquid-glass/react.js'

const SQUIRCLE_STATES = [
  {
    lines: [
      { bright: '4 agents', dim: 'running' },
      { dim: 'across', bright: '2 machines' },
      { bright: '14ms', dim: 'via Tailscale' },
      { dim: 'zero', bright: 'cloud proxy' },
    ],
  },
  {
    lines: [
      { bright: 'Studio PC', dim: 'awake' },
      { dim: 'tests', bright: 'offloaded' },
      { bright: '1 approval', dim: 'waiting' },
      { dim: 'synced to', bright: 'phone' },
    ],
  },
] as const

export function CraftSection() {
  const [glassMode, setGlassMode] = useState<'lens' | 'frost'>('lens')
  const [refractOn, setRefractOn] = useState(true)
  const [squircleIdx, setSquircleIdx] = useState(0)
  const state = SQUIRCLE_STATES[squircleIdx]

  return (
    <section id="craft" className="py-20 sm:py-28 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="flex items-end justify-between gap-4 mb-8 sm:mb-10">
          <h2 className="text-[clamp(2rem,3.6vw,3rem)] font-medium leading-[1.06] tracking-[-0.04em] text-[#111113]">
            Built with restraint
          </h2>
          <span className="hidden sm:inline text-[13px] text-[#8a8a93]">
            Interactive details below
          </span>
        </div>

        {/* Tutundzhian-grade 2x2 borderless gallery grid */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4 sm:gap-5">
          {/* Card 1: Real WebGL2 Liquid Glass playground over the golden Mojave dune */}
          <div className="squircle-stage bg-[#f6f6f7] p-5 sm:p-6 flex flex-col gap-5">
            <div className="glass-host squircle-inner h-[260px] sm:h-[290px] bg-[#070709]">
              <GlassProvider
                dark
                backdrop={{
                  image: '/assets/dune.webp',
                  color: [7 / 255, 7 / 255, 9 / 255, 1],
                  strength: refractOn ? [0.85, 1] : [0.25, 0.4],
                }}
                tuning={{ light: refractOn ? 1 : 0 }}
              >
                <div className="relative z-10 w-full h-full flex flex-col items-center justify-center gap-5 p-6">
                <Glass
                  radius={999}
                  kind={glassMode === 'lens' ? 'clear' : 'regular'}
                  surface={glassMode}
                  className="inline-flex p-1"
                >
                  <GlassSegments
                    active={glassMode}
                    onPick={(v) => setGlassMode(v as 'lens' | 'frost')}
                    className="flex items-center gap-0.5"
                  >
                    {(['lens', 'frost'] as const).map((m) => (
                      <button
                        key={m}
                        type="button"
                        data-segment={m}
                        data-gel
                        onClick={() => setGlassMode(m)}
                        className={`px-5 h-[34px] rounded-full text-[13px] capitalize cursor-pointer transition-colors ${
                          glassMode === m ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                        }`}
                      >
                        {m}
                      </button>
                    ))}
                  </GlassSegments>
                </Glass>

                <div className="flex items-center gap-4">
                  <Glass
                    as="button"
                    type="button"
                    radius={999}
                    kind="clear"
                    surface={glassMode}
                    data-gel
                    onClick={() => setRefractOn((v) => !v)}
                    className="h-[40px] px-5 text-[13px] font-medium text-white cursor-pointer"
                  >
                    {refractOn ? 'Press & feel spring' : 'Dimmed backdrop'}
                  </Glass>
                  <GlassSwitch
                    checked={refractOn}
                    onChange={setRefractOn}
                    aria-label="Toggle dune brightness"
                    color="#c99357"
                  />
                </div>
                </div>
              </GlassProvider>
            </div>
            <div className="px-1 flex items-baseline justify-between gap-4">
              <div>
                <h3 className="text-[16.5px] font-medium tracking-[-0.02em] text-[#111113]">
                  Real Liquid Glass
                </h3>
                <p className="text-[13.5px] text-[#52525b] mt-0.5">
                  WebGL2 refraction and iOS spring physics over the live dune.
                </p>
              </div>
              <a
                href="https://github.com/lirikrexhepi/liquid-glass"
                target="_blank"
                rel="noreferrer"
                className="shrink-0 text-[#8a8a93] hover:text-[#111113] transition-colors"
                aria-label="liquid-glass on GitHub"
              >
                <ArrowUpRight className="w-4 h-4" />
              </a>
            </div>
          </div>

          {/* Card 2: Molded two-tone conversational telemetry squircle (falacy-046dca82 + falacy-edb522fe) */}
          <div className="squircle-stage bg-[#f6f6f7] p-5 sm:p-6 flex flex-col gap-5">
            <div className="squircle-inner h-[260px] sm:h-[290px] bg-[#ececef] flex items-center justify-center p-5">
              <button
                type="button"
                data-gel
                onClick={() => setSquircleIdx((i) => (i + 1) % SQUIRCLE_STATES.length)}
                className="group relative w-[228px] h-[228px] sm:w-[244px] sm:h-[244px] rounded-[54px] bg-gradient-to-b from-[#e3e3e7] to-[#d6d6db] p-[11px] shadow-[0_18px_36px_-10px_rgba(17,17,19,0.14),inset_0_1px_1px_rgba(255,255,255,0.85)] cursor-pointer text-left active:scale-[0.98] transition-transform"
                aria-label="Toggle live status snapshot"
              >
                <div className="w-full h-full rounded-[43px] bg-[#111113] px-6 flex flex-col justify-center overflow-hidden">
                  <AnimatePresence mode="wait" initial={false}>
                    <motion.div
                      key={squircleIdx}
                      initial={{ opacity: 0, y: 8 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -8 }}
                      transition={{ duration: 0.24, ease: [0.23, 1, 0.32, 1] }}
                      className="text-[20px] sm:text-[21px] font-medium leading-[1.28] tracking-[-0.03em]"
                    >
                      {state.lines.map((line, idx) => (
                        <div key={idx}>
                          {idx % 2 === 0 ? (
                            <>
                              <span className="text-white">{line.bright}</span>{' '}
                              <span className="text-[#6e6e73]">{line.dim}</span>
                            </>
                          ) : (
                            <>
                              <span className="text-[#6e6e73]">{line.dim}</span>{' '}
                              <span className="text-white">{line.bright}</span>
                            </>
                          )}
                        </div>
                      ))}
                    </motion.div>
                  </AnimatePresence>
                </div>
              </button>
            </div>
            <div className="px-1">
              <h3 className="text-[16.5px] font-medium tracking-[-0.02em] text-[#111113]">
                Glanceable state
              </h3>
              <p className="text-[13.5px] text-[#52525b] mt-0.5">
                Tap to cycle live mesh status without charts or clutter.
              </p>
            </div>
          </div>

          {/* Card 3: Any model, any account zoomed gallery frame */}
          <div className="squircle-stage bg-[#f6f6f7] p-5 sm:p-6 flex flex-col gap-5 group">
            <div className="squircle-inner overflow-hidden h-[260px] sm:h-[290px] bg-[#070709] shadow-[0_0_0_1px_rgba(17,17,19,0.05)]">
              <img
                src="/assets/shots/desktop-models-dune-2000.webp"
                srcSet="/assets/shots/desktop-models-dune-1000.webp 1000w, /assets/shots/desktop-models-dune-2000.webp 2000w"
                sizes="(min-width: 768px) 540px, 92vw"
                width={2000}
                height={1250}
                alt="Orchestrator model and account switcher"
                decoding="async"
                draggable={false}
                className="w-full h-full object-cover object-bottom transition-transform duration-500 ease-[cubic-bezier(0.23,1,0.32,1)] group-hover:scale-[1.03]"
              />
            </div>
            <div className="px-1">
              <h3 className="text-[16.5px] font-medium tracking-[-0.02em] text-[#111113]">
                Scoped accounts & quotas
              </h3>
              <p className="text-[13.5px] text-[#52525b] mt-0.5">
                Run personal and work accounts side by side with clean limits.
              </p>
            </div>
          </div>

          {/* Card 4: Local-first security */}
          <div className="squircle-stage bg-[#f6f6f7] p-5 sm:p-6 flex flex-col gap-5">
            <div className="squircle-inner h-[260px] sm:h-[290px] bg-[#ffffff] shadow-[0_0_0_1px_rgba(17,17,19,0.05)] flex flex-col items-center justify-center p-8 gap-6">
              <div className="w-12 h-12 rounded-[16px] bg-[#f2f2f4] flex items-center justify-center text-[#111113]">
                <Lock className="w-5 h-5" strokeWidth={1.75} />
              </div>
              <div className="flex items-center gap-3 text-[13px] font-mono-num text-[#52525b]">
                <span className="px-3.5 py-1.5 rounded-full bg-[#f2f2f4] text-[#111113]">Laptop</span>
                <span className="text-[#8a8a93]">⇄</span>
                <span className="px-3.5 py-1.5 rounded-full bg-[#f2f2f4] text-[#111113]">Studio PC</span>
              </div>
              <span className="text-[12px] font-mono-num text-[#8a8a93]">
                Pinned TLS · Revocable per device
              </span>
            </div>
            <div className="px-1">
              <h3 className="text-[16.5px] font-medium tracking-[-0.02em] text-[#111113]">
                Local-first by design
              </h3>
              <p className="text-[13.5px] text-[#52525b] mt-0.5">
                Your CLIs, your keys, your disk. Nothing relays through our servers.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
