import { useState } from 'react'
import { motion } from 'motion/react'
import {
  ArrowLeftRight,
  Check,
  KeyRound,
  Laptop,
  Monitor,
  Smartphone,
  Wifi,
} from 'lucide-react'
import { Glass, GlassProvider, GlassSegments } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { BACKDROPS, CLEAR_GLASS, TUNING } from '../lib/glass'

const MESH_MODES = [
  {
    id: 'pc',
    label: 'Linked PC',
    icon: Monitor,
    caption: 'Pair computers over Tailscale or LAN TLS with per-device revocation.',
  },
  {
    id: 'laptop',
    label: 'Laptop',
    icon: Laptop,
    caption: 'Pick which online machine runs a task right from the composer.',
  },
  {
    id: 'phone',
    label: 'Phone',
    icon: Smartphone,
    caption: 'Approve tool calls and follow live sessions from anywhere.',
  },
] as const

export function MeshSection() {
  const [mode, setMode] = useState<string>('pc')
  const [approved, setApproved] = useState(false)
  const current = MESH_MODES.find((m) => m.id === mode) ?? MESH_MODES[0]

  return (
    <section id="remote" className="on-dark py-6 sm:py-10 px-3 sm:px-6">
      <div className="glass-host mx-auto max-w-[1320px] squircle-stage bg-[#070b14] shadow-[0_40px_100px_-30px_rgba(7,11,20,0.55)]">
        <GlassProvider dark backdrop={BACKDROPS.blueDuneDark} tuning={TUNING}>
          <div className="relative z-10 w-full px-5 sm:px-10 md:px-14 pt-14 sm:pt-20 pb-12 sm:pb-16">
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start mb-10 sm:mb-12">
              <div className="lg:col-span-6">
                <h2 className="text-[clamp(2.4rem,5vw,4.25rem)] font-medium leading-[1.01] tracking-[-0.045em] text-white text-balance">
                  Every machine.
                  <br />
                  <span className="text-white/45">One quiet mesh.</span>
                </h2>
              </div>
              <div className="lg:col-span-6 flex flex-col gap-5 lg:items-end lg:text-right lg:pt-2">
                <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-white/65 max-w-[40ch]">
                  Pair your computers once. Offload heavy runs mid-chat and stay connected from a clean laptop or phone.
                </p>

                <Glass radius={999} kind="clear" tone={CLEAR_GLASS} className="inline-flex p-1 self-start lg:self-end">
                  <GlassSegments
                    active={mode}
                    onPick={setMode}
                    role="tablist"
                    aria-label="Remote device views"
                    className="flex items-center gap-0.5"
                  >
                    {MESH_MODES.map((item) => {
                      const Icon = item.icon
                      const active = item.id === mode
                      return (
                        <button
                          key={item.id}
                          type="button"
                          role="tab"
                          aria-selected={active}
                          data-segment={item.id}
                          data-gel
                          onClick={() => setMode(item.id)}
                          className={`inline-flex items-center gap-1.5 px-3.5 h-[32px] rounded-full text-[12.5px] tracking-[-0.01em] cursor-pointer transition-colors select-none whitespace-nowrap ${
                            active ? 'text-white font-medium' : 'text-white/60 hover:text-white'
                          }`}
                        >
                          <Icon className="w-3.5 h-3.5 shrink-0" strokeWidth={1.9} />
                          <span>{item.label}</span>
                        </button>
                      )
                    })}
                  </GlassSegments>
                </Glass>
              </div>
            </div>

            {mode === 'phone' ? (
              <div className="w-full py-6 sm:py-10 flex flex-col sm:flex-row items-center justify-center gap-8 sm:gap-14">
                <div className="relative h-[420px] sm:h-[490px] aspect-[780/1688] rounded-[36px] sm:rounded-[42px] bg-[#050507] p-[7px] shadow-[0_30px_70px_rgba(0,0,0,0.65),0_0_0_1px_rgba(255,255,255,0.14)] shrink-0">
                  <div className="w-full h-full rounded-[30px] sm:rounded-[35px] overflow-hidden bg-black">
                    <img
                      src={asset('assets/shots/mobile-chat-live.webp')}
                      width={780}
                      height={1688}
                      alt="Orchestrator phone companion following an active agent"
                      decoding="async"
                      draggable={false}
                      className="w-full h-full object-cover object-top"
                    />
                  </div>
                </div>

                <div className="flex flex-col items-center sm:items-start text-center sm:text-left gap-4 max-w-[330px]">
                  <span className="text-[12.5px] font-mono-num text-white/50">
                    Live approval
                  </span>
                  <p className="text-[19px] sm:text-[21px] font-medium leading-[1.3] tracking-[-0.025em] text-white">
                    Studio PC asks to run{' '}
                    <span className="text-white/60 whitespace-nowrap">go test -short ./...</span>
                  </p>
                  <Glass
                    as="button"
                    type="button"
                    radius={999}
                    kind="clear"
                    tone={CLEAR_GLASS}
                    data-gel
                    onClick={() => setApproved((a) => !a)}
                    className="inline-flex items-center justify-center gap-2 h-[42px] px-5.5 text-[13.5px] font-medium text-white cursor-pointer"
                  >
                    {approved ? (
                      <motion.span
                        key="ok"
                        initial={{ scale: 0.78, opacity: 0 }}
                        animate={{ scale: 1, opacity: 1 }}
                        transition={{ type: 'spring', stiffness: 520, damping: 28 }}
                        className="inline-flex items-center gap-1.5"
                      >
                        <Check className="w-4 h-4 text-emerald-300" strokeWidth={2.2} />
                        <span>Approved on PC</span>
                      </motion.span>
                    ) : (
                      <span>Allow on Studio PC</span>
                    )}
                  </Glass>
                </div>
              </div>
            ) : (
              <div className="relative w-full aspect-[16/10] sm:aspect-[16/9.4] squircle-inner overflow-hidden bg-[#070709] shadow-[0_30px_80px_rgba(0,0,0,0.55)]">
                <img
                  src={asset('assets/shots/desktop-devices-dune-2000.webp')}
                  srcSet={`${asset('assets/shots/desktop-devices-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-devices-dune-2000.webp')} 2000w`}
                  sizes="(min-width: 1280px) 1180px, 92vw"
                  width={2000}
                  height={1250}
                  alt="Settings Devices panel showing paired computers and Tailscale network"
                  decoding="async"
                  draggable={false}
                  className={`shot-layer absolute inset-0 w-full h-full object-cover object-center transition-[opacity,transform] duration-300 ease-[cubic-bezier(0.23,1,0.32,1)] ${
                    mode === 'pc' ? 'opacity-100 scale-100' : 'opacity-0 scale-[1.006] pointer-events-none'
                  }`}
                />
                <img
                  src={asset('assets/shots/desktop-home-dune-2000.webp')}
                  srcSet={`${asset('assets/shots/desktop-home-dune-1000.webp')} 1000w, ${asset('assets/shots/desktop-home-dune-2000.webp')} 2000w`}
                  sizes="(min-width: 1280px) 1180px, 92vw"
                  width={2000}
                  height={1250}
                  alt="Laptop Home view with inline linked devices strip"
                  decoding="async"
                  draggable={false}
                  className={`shot-layer absolute inset-0 w-full h-full object-cover object-bottom transition-[opacity,transform] duration-300 ease-[cubic-bezier(0.23,1,0.32,1)] ${
                    mode === 'laptop' ? 'opacity-100 scale-100' : 'opacity-0 scale-[1.006] pointer-events-none'
                  }`}
                />
              </div>
            )}

            <div className="mt-5 text-[13px] text-white/55 text-center">
              {current.caption}
            </div>

            <div className="grid grid-cols-1 md:grid-cols-3 gap-6 md:gap-10 mt-12 sm:mt-14">
              <div className="flex items-start gap-3">
                <span className="inline-flex items-center justify-center w-8 h-8 rounded-[10px] bg-white/[0.08] text-white/90 shrink-0">
                  <Wifi className="w-4 h-4" strokeWidth={1.8} />
                </span>
                <div>
                  <h3 className="text-[15px] font-medium tracking-[-0.015em] text-white">
                    Direct peer mesh
                  </h3>
                  <p className="text-[13.5px] leading-[1.5] text-white/55 mt-0.5">
                    Pairs over Tailscale or pinned LAN TLS with per-device revocation.
                  </p>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <span className="inline-flex items-center justify-center w-8 h-8 rounded-[10px] bg-white/[0.08] text-white/90 shrink-0">
                  <ArrowLeftRight className="w-4 h-4" strokeWidth={1.8} />
                </span>
                <div>
                  <h3 className="text-[15px] font-medium tracking-[-0.015em] text-white">
                    Mid-chat offloading
                  </h3>
                  <p className="text-[13.5px] leading-[1.5] text-white/55 mt-0.5">
                    Uncommitted edits sync cleanly into an isolated worktree on your faster PC.
                  </p>
                </div>
              </div>
              <div className="flex items-start gap-3">
                <span className="inline-flex items-center justify-center w-8 h-8 rounded-[10px] bg-white/[0.08] text-white/90 shrink-0">
                  <KeyRound className="w-4 h-4" strokeWidth={1.8} />
                </span>
                <div>
                  <h3 className="text-[15px] font-medium tracking-[-0.015em] text-white">
                    Shared subscriptions
                  </h3>
                  <p className="text-[13.5px] leading-[1.5] text-white/55 mt-0.5">
                    Use the CLIs installed on your desktop from a clean laptop.
                  </p>
                </div>
              </div>
            </div>
          </div>
        </GlassProvider>
      </div>
    </section>
  )
}
