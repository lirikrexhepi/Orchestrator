import { useRef, useState } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  Keyboard,
  Layers,
  Pause,
  Play,
  PlusCircle,
} from 'lucide-react'
import { Glass, GlassProvider } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { BACKDROPS, CLEAR_GLASS, TUNING } from '../lib/glass'

export function MultiAgentSection() {
  const videoRef = useRef<HTMLVideoElement>(null)
  const [playing, setPlaying] = useState(true)

  const togglePlayback = () => {
    const v = videoRef.current
    if (!v) return
    if (v.paused) {
      void v.play()
      setPlaying(true)
    } else {
      v.pause()
      setPlaying(false)
    }
  }

  return (
    <section id="speed" className="on-dark py-16 sm:py-24 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start mb-8 sm:mb-10">
          <div className="lg:col-span-7">
            <h2 className="text-[clamp(2.1rem,3.9vw,3.35rem)] font-medium leading-[1.04] tracking-[-0.044em] text-[#111113]">
              Built for simplicity.
              <br />
              <span className="text-[#8a8a93]">Fast across every agent.</span>
            </h2>
          </div>
          <div className="lg:col-span-5 lg:pt-2">
            <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-[#52525b] max-w-[44ch]">
              Start new threads in one click, fold noisy tool output, and flip across active chats with Ctrl + Arrow keys.
            </p>
          </div>
        </div>

        <div className="glass-host squircle-stage bg-[#0b101b] shadow-[0_36px_90px_-28px_rgba(12,18,32,0.48)]">
          <GlassProvider dark backdrop={BACKDROPS.blueDune} tuning={TUNING}>
            <div className="relative z-10 p-3 sm:p-6 md:p-8">
              <div className="relative w-full aspect-[16/10] squircle-inner overflow-hidden bg-[#070709] shadow-[0_24px_60px_rgba(0,0,0,0.45),0_0_0_1px_rgba(255,255,255,0.08)]">
                <video
                  ref={videoRef}
                  src={asset('assets/videos/multi-agent.mp4')}
                  poster={asset('assets/shots/desktop-chat-dune-2000.webp')}
                  autoPlay
                  loop
                  muted
                  playsInline
                  preload="metadata"
                  aria-label="Orchestrator multi-agent switching with Ctrl + Arrow keys and new chat creation"
                  className="w-full h-full object-cover object-top"
                />
              </div>

              <div className="flex flex-wrap items-center justify-center gap-3 mt-4 sm:mt-5">
                <Glass
                  as="button"
                  type="button"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  onClick={togglePlayback}
                  aria-label={playing ? 'Pause demo video' : 'Play demo video'}
                  className="inline-flex items-center gap-2 h-[38px] px-4.5 text-[12.5px] font-medium text-white cursor-pointer"
                >
                  {playing ? (
                    <Pause className="w-3.5 h-3.5" strokeWidth={2.2} />
                  ) : (
                    <Play className="w-3.5 h-3.5 fill-current" strokeWidth={1.8} />
                  )}
                  <span>{playing ? 'Pause' : 'Play'}</span>
                </Glass>

                <Glass
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  className="hidden sm:inline-flex items-center gap-2 h-[38px] px-4 text-[12px] text-white/85"
                >
                  <kbd className="kbd-key">Ctrl</kbd>
                  <kbd className="kbd-key" aria-label="Left arrow">
                    <ArrowLeft className="w-3 h-3" strokeWidth={2} />
                  </kbd>
                  <kbd className="kbd-key" aria-label="Right arrow">
                    <ArrowRight className="w-3 h-3" strokeWidth={2} />
                  </kbd>
                  <span className="text-white/65 ml-1">Switch chats</span>
                </Glass>

                <Glass
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  className="hidden sm:inline-flex items-center gap-2 h-[38px] px-4 text-[12px] text-white/85"
                >
                  <kbd className="kbd-key">Ctrl</kbd>
                  <kbd className="kbd-key">N</kbd>
                  <span className="text-white/65 ml-1">New chat</span>
                </Glass>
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
                Step cleanly between every open agent without touching your mouse.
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
                Tool calls collapse into one crisp line until you want to inspect the details.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
