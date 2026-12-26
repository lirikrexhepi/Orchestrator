import { useState } from 'react'
import { motion } from 'motion/react'
import { Check } from 'lucide-react'
import { Glass, GlassProvider, GlassSegments } from '../vendor/liquid-glass/react.js'

const MESH_MODES = [
  {
    id: 'laptop',
    label: 'Laptop',
    caption: 'Start from Home. Switch target machines inline.',
  },
  {
    id: 'pc',
    label: 'Linked PC',
    caption: 'Direct Tailscale or LAN TLS. Zero cloud relay.',
  },
  {
    id: 'phone',
    label: 'Phone',
    caption: 'Approve actions and follow live runs anywhere.',
  },
] as const

export function MeshSection() {
  const [mode, setMode] = useState<string>('laptop')
  const [approved, setApproved] = useState(false)
  const current = MESH_MODES.find((m) => m.id === mode) ?? MESH_MODES[0]

  return (
    <section id="mesh" className="on-dark py-6 sm:py-10 px-3 sm:px-6">
      <div className="glass-host mx-auto max-w-[1320px] squircle-stage bg-[#070709] shadow-[0_40px_100px_-30px_rgba(7,7,9,0.55)]">
        <GlassProvider
          dark
          backdrop={{
            image: '/assets/dune.webp',
            color: [7 / 255, 7 / 255, 9 / 255, 1],
            strength: [0.22, 0.5],
          }}
          tuning={{ light: 1 }}
        >
          <div className="relative z-10 w-full px-5 sm:px-10 md:px-14 pt-14 sm:pt-20 pb-12 sm:pb-16">
          {/* Editorial monolith header */}
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-end mb-10 sm:mb-12">
            <div className="lg:col-span-7">
              <h2 className="text-[clamp(2.4rem,5vw,4.25rem)] font-medium leading-[1.01] tracking-[-0.045em] text-white text-balance">
                Every machine.
                <br />
                <span className="text-white/45">One quiet mesh.</span>
              </h2>
            </div>
            <div className="lg:col-span-5 flex flex-col gap-5 lg:items-end lg:text-right">
              <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-white/60 max-w-[38ch]">
                Pair your computers once. Offload heavy tests mid-chat and keep working from a clean laptop or phone.
              </p>

              {/* Real WebGL2 Liquid Glass mode switcher */}
              <Glass radius={999} kind="clear" size="small" className="inline-flex p-1 self-start lg:self-end">
                <GlassSegments
                  active={mode}
                  onPick={setMode}
                  role="tablist"
                  aria-label="Mesh device views"
                  className="flex items-center gap-0.5"
                >
                  {MESH_MODES.map((item) => {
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
                        className={`px-4 h-[32px] rounded-full text-[12.5px] tracking-[-0.01em] cursor-pointer transition-colors select-none ${
                          active ? 'text-white font-medium' : 'text-white/55 hover:text-white'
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

          {/* Stacked zero-flicker visual showcase */}
          <div className="relative w-full aspect-[16/10] sm:aspect-[16/9.4] squircle-inner overflow-hidden bg-[#0a0a0d] shadow-[0_30px_80px_rgba(0,0,0,0.55),0_0_0_1px_rgba(255,255,255,0.08)]">
            {/* Laptop view */}
            <img
              src="/assets/shots/desktop-home-dune-2000.webp"
              srcSet="/assets/shots/desktop-home-dune-1000.webp 1000w, /assets/shots/desktop-home-dune-2000.webp 2000w"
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

            {/* Linked PC Devices Settings view */}
            <img
              src="/assets/shots/desktop-devices-dune-2000.webp"
              srcSet="/assets/shots/desktop-devices-dune-1000.webp 1000w, /assets/shots/desktop-devices-dune-2000.webp 2000w"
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

            {/* Phone companion view with interactive approval micro-interaction */}
            <div
              className={`shot-layer absolute inset-0 flex flex-col sm:flex-row items-center justify-center gap-6 sm:gap-12 p-6 sm:p-10 transition-[opacity,transform] duration-300 ease-[cubic-bezier(0.23,1,0.32,1)] ${
                mode === 'phone' ? 'opacity-100 scale-100' : 'opacity-0 scale-[0.985] pointer-events-none'
              }`}
              style={{
                background:
                  'radial-gradient(ellipse at 50% 20%, rgba(255,255,255,0.06) 0%, rgba(7,7,9,0.92) 70%)',
              }}
            >
              <div className="relative h-full max-h-[540px] aspect-[780/1688] rounded-[36px] sm:rounded-[42px] bg-[#050507] p-[7px] shadow-[0_30px_70px_rgba(0,0,0,0.7),0_0_0_1px_rgba(255,255,255,0.14)] shrink-0">
                <div className="w-full h-full rounded-[30px] sm:rounded-[35px] overflow-hidden bg-black">
                  <img
                    src="/assets/shots/mobile-chat-live.webp"
                    width={780}
                    height={1688}
                    alt="Orchestrator phone companion following an active agent"
                    decoding="async"
                    draggable={false}
                    className="w-full h-full object-cover object-top"
                  />
                </div>
              </div>

              <div className="hidden sm:flex flex-col gap-4 max-w-[330px]">
                <div className="text-[13px] font-mono-num text-white/45">
                  Live approval
                </div>
                <p className="text-[20px] font-medium leading-[1.3] tracking-[-0.025em] text-white">
                  Studio PC asks to run{' '}
                  <span className="text-white/50 whitespace-nowrap">go test -short ./...</span>
                </p>
                <button
                  type="button"
                  data-gel
                  onClick={() => setApproved((a) => !a)}
                  className={`inline-flex items-center justify-center gap-2 self-start h-[40px] px-5 rounded-full text-[13.5px] font-medium tracking-[-0.01em] cursor-pointer transition-colors active:scale-[0.97] ${
                    approved
                      ? 'bg-white/14 text-white'
                      : 'bg-white text-[#070709] hover:bg-white/90'
                  }`}
                >
                  {approved ? (
                    <motion.span
                      key="ok"
                      initial={{ scale: 0.7, opacity: 0 }}
                      animate={{ scale: 1, opacity: 1 }}
                      transition={{ type: 'spring', stiffness: 520, damping: 28 }}
                      className="inline-flex items-center gap-1.5"
                    >
                      <Check className="w-4 h-4" />
                      Approved on PC
                    </motion.span>
                  ) : (
                    'Allow on Studio PC'
                  )}
                </button>
              </div>
            </div>
          </div>

          <div className="mt-4 text-[13px] text-white/45 text-center">
            {current.caption}
          </div>

          {/* 3 calm hairline-divided footnotes */}
          <div className="grid grid-cols-1 md:grid-cols-3 gap-6 md:gap-10 mt-10 sm:mt-14 pt-8 border-t border-white/[0.08]">
            <div>
              <div className="text-[11.5px] font-mono-num text-white/35 mb-2">01</div>
              <h3 className="text-[15.5px] font-medium tracking-[-0.015em] text-white mb-1">
                Direct peer mesh
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-white/50">
                Pairs over Tailscale or pinned LAN TLS with per-device revocation.
              </p>
            </div>
            <div>
              <div className="text-[11.5px] font-mono-num text-white/35 mb-2">02</div>
              <h3 className="text-[15.5px] font-medium tracking-[-0.015em] text-white mb-1">
                Mid-chat offloading
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-white/50">
                Uncommitted edits sync cleanly into an isolated worktree on your faster PC.
              </p>
            </div>
            <div>
              <div className="text-[11.5px] font-mono-num text-white/35 mb-2">03</div>
              <h3 className="text-[15.5px] font-medium tracking-[-0.015em] text-white mb-1">
                Shared subscriptions
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-white/50">
                Use the CLIs installed on your desktop from a clean laptop.
              </p>
            </div>
          </div>
          </div>
        </GlassProvider>
      </div>
    </section>
  )
}
