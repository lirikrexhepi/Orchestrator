import { ArrowUpRight, Download, Monitor, Smartphone } from 'lucide-react'
import { Glass, GlassProvider } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { CLEAR_GLASS, DUNE_COLOR, TUNING } from '../lib/glass'
import type { ReleaseInfo } from '../lib/release'

export function FooterSection({ release }: { release: ReleaseInfo }) {
  return (
    <footer className="on-dark pt-12 sm:pt-16 pb-12 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="glass-host squircle-stage bg-[#070709] shadow-[0_32px_80px_-28px_rgba(7,7,9,0.5)] mb-12 sm:mb-14">
          <GlassProvider
            dark
            backdrop={{
              image: asset('assets/dune.webp'),
              color: DUNE_COLOR,
              strength: [0.36, 0.72],
            }}
            tuning={TUNING}
          >
            <div className="relative z-10 flex flex-col items-center text-center gap-7 py-16 sm:py-24 px-6">
              <h2 className="text-[clamp(2.2rem,5vw,4.1rem)] font-medium leading-[1.03] tracking-[-0.045em] text-white text-balance">
                Start with one agent.
                <br />
                <span className="text-white/55">Scale to every machine.</span>
              </h2>

              <div className="flex flex-wrap items-center justify-center gap-3">
                <Glass
                  as="a"
                  href={release.downloadUrl}
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  className="inline-flex items-center justify-center gap-2 h-[46px] px-7 text-[14px] font-medium text-white cursor-pointer"
                >
                  <Download className="w-4 h-4" strokeWidth={2} />
                  <span>Download for Windows</span>
                </Glass>
                <Glass
                  as="a"
                  href={release.phoneAppUrl}
                  target="_blank"
                  rel="noreferrer"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  className="inline-flex items-center justify-center gap-2 h-[46px] px-6 text-[13.5px] font-medium text-white/90 hover:text-white cursor-pointer"
                >
                  <Smartphone className="w-4 h-4" strokeWidth={1.9} />
                  <span>Phone app</span>
                  <ArrowUpRight className="w-3.5 h-3.5 opacity-70" strokeWidth={2} />
                </Glass>
                <Glass
                  as="a"
                  href={release.releasePageUrl}
                  target="_blank"
                  rel="noreferrer"
                  radius={999}
                  kind="clear"
                  tone={CLEAR_GLASS}
                  data-gel
                  className="inline-flex items-center justify-center gap-1.5 h-[46px] px-6 text-[13.5px] font-medium text-white/85 hover:text-white cursor-pointer"
                >
                  <span>Releases</span>
                  <ArrowUpRight className="w-3.5 h-3.5 opacity-70" strokeWidth={2} />
                </Glass>
              </div>

              <div className="inline-flex items-center gap-4 text-[12px] font-mono-num text-white/55">
                <span>{release.version}</span>
                <span className="inline-flex items-center gap-1.5 font-sans">
                  <Monitor className="w-3.5 h-3.5" strokeWidth={1.8} />
                  <span>Windows 10/11</span>
                </span>
              </div>
            </div>
          </GlassProvider>
        </div>

        <div className="flex flex-col sm:flex-row items-center justify-between gap-4 text-[12.5px] text-[#8a8a93]">
          <div className="flex items-center gap-2">
            <img
              src={asset('assets/app-icon.png')}
              alt=""
              width={18}
              height={18}
              className="w-[18px] h-[18px] rounded-[5px] grayscale opacity-80"
              draggable={false}
            />
            <span className="text-[#111113] font-medium tracking-[-0.01em]">Orchestrator</span>
          </div>
          <nav aria-label="Footer" className="flex flex-wrap items-center justify-center gap-5 sm:gap-6">
            <a href="#speed" className="hover:text-[#111113] transition-colors">
              Multi-Agent
            </a>
            <a href="#workspace" className="hover:text-[#111113] transition-colors">
              Workspace
            </a>
            <a href="#bots" className="hover:text-[#111113] transition-colors">
              Bots
            </a>
            <a href="#remote" className="hover:text-[#111113] transition-colors">
              Remote
            </a>
            <a
              href={release.phoneAppUrl}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[#111113] transition-colors"
            >
              Phone App
            </a>
            <a
              href={release.repoUrl}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[#111113] transition-colors"
            >
              GitHub
            </a>
          </nav>
        </div>
      </div>
    </footer>
  )
}
