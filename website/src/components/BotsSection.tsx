import { useRef, useState } from 'react'
import { Bell, Clock, Pause, Play, Users } from 'lucide-react'
import { Glass, GlassProvider } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { BACKDROPS, CLEAR_GLASS, TUNING } from '../lib/glass'

export function BotsSection() {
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
    <section id="bots" className="on-dark py-16 sm:py-24 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start mb-8 sm:mb-10">
          <div className="lg:col-span-7">
            <h2 className="text-[clamp(2.1rem,3.9vw,3.35rem)] font-medium leading-[1.04] tracking-[-0.044em] text-[#111113]">
              Autonomous bots.
              <br />
              <span className="text-[#8a8a93]">Always on in shared rooms.</span>
            </h2>
          </div>
          <div className="lg:col-span-5 lg:pt-2">
            <p className="text-[15.5px] sm:text-[16.5px] leading-[1.5] text-[#52525b] max-w-[44ch]">
              Schedule recurring checks, pair bots in group rooms, and step in only when something needs your call.
            </p>
          </div>
        </div>

        <div className="glass-host squircle-stage bg-[#07090f] shadow-[0_36px_90px_-28px_rgba(7,9,15,0.55)]">
          <GlassProvider dark backdrop={BACKDROPS.midnight} tuning={TUNING}>
            <div className="relative z-10 p-3 sm:p-6 md:p-8">
              <div className="relative w-full aspect-[16/10] squircle-inner overflow-hidden bg-[#070709] shadow-[0_24px_60px_rgba(0,0,0,0.48),0_0_0_1px_rgba(255,255,255,0.08)]">
                <video
                  ref={videoRef}
                  src={asset('assets/videos/bots-live.mp4')}
                  poster={asset('assets/shots/desktop-bots-dune-2000.webp')}
                  autoPlay
                  loop
                  muted
                  playsInline
                  preload="metadata"
                  aria-label="Orchestrator autonomous bots switching between individual bots and shared rooms"
                  className="w-full h-full object-cover object-top"
                />
              </div>

              <div className="flex justify-center mt-4 sm:mt-5">
                <Glass
                  as="button"
                  type="button"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  onClick={togglePlayback}
                  aria-label={playing ? 'Pause bots video' : 'Play bots video'}
                  className="inline-flex items-center gap-2 h-[38px] px-4.5 text-[12.5px] font-medium text-white cursor-pointer"
                >
                  {playing ? (
                    <Pause className="w-3.5 h-3.5" strokeWidth={2.2} />
                  ) : (
                    <Play className="w-3.5 h-3.5 fill-current" strokeWidth={1.8} />
                  )}
                  <span>{playing ? 'Pause' : 'Play'}</span>
                </Glass>
              </div>
            </div>
          </GlassProvider>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-6 md:gap-10 mt-10 sm:mt-12">
          <div className="flex items-start gap-3">
            <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113] shrink-0">
              <Clock className="w-4 h-4" strokeWidth={1.9} />
            </span>
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                Scheduled routines
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-[#52525b] mt-0.5">
                Run nightly audits, PR sweeps, or smoke checks on your own schedule.
              </p>
            </div>
          </div>

          <div className="flex items-start gap-3">
            <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113] shrink-0">
              <Users className="w-4 h-4" strokeWidth={1.9} />
            </span>
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                Shared bot rooms
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-[#52525b] mt-0.5">
                Group specialists together so they hand off reviews and verify fixes.
              </p>
            </div>
          </div>

          <div className="flex items-start gap-3">
            <span className="inline-flex items-center justify-center w-9 h-9 rounded-[11px] bg-[#f4f4f6] text-[#111113] shrink-0">
              <Bell className="w-4 h-4" strokeWidth={1.9} />
            </span>
            <div>
              <h3 className="text-[15px] font-medium tracking-[-0.015em] text-[#111113]">
                Quiet until needed
              </h3>
              <p className="text-[13.5px] leading-[1.5] text-[#52525b] mt-0.5">
                Bots stay out of your way and ping you only when approval is required.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
