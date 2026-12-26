import { ArrowUpRight } from 'lucide-react'
import type { ReleaseInfo } from '../lib/release'

export function FooterSection({ release }: { release: ReleaseInfo }) {
  return (
    <footer className="pt-20 sm:pt-28 pb-12 px-5 sm:px-8">
      <div className="mx-auto max-w-[1200px]">
        <div className="flex flex-col items-center text-center gap-7 pb-20 sm:pb-24">
          <h2 className="text-[clamp(2.4rem,5.2vw,4.25rem)] font-medium leading-[1.03] tracking-[-0.045em] text-[#111113] text-balance">
            Start with one agent.
            <br />
            <span className="text-[#8a8a93]">Scale to every machine.</span>
          </h2>

          <div className="flex flex-wrap items-center justify-center gap-3">
            <a
              href={release.downloadUrl}
              data-gel
              className="inline-flex items-center justify-center h-[46px] px-7 rounded-full bg-[#111113] text-white text-[14.5px] font-medium tracking-[-0.01em] transition-colors hover:bg-[#232327] active:scale-[0.97]"
            >
              Download for Windows
            </a>
            <a
              href={release.releasePageUrl}
              target="_blank"
              rel="noreferrer"
              data-gel
              className="inline-flex items-center justify-center gap-1.5 h-[46px] px-6 rounded-full bg-[#f2f2f4] text-[#111113] text-[14px] font-medium tracking-[-0.01em] transition-colors hover:bg-[#e8e8ec] active:scale-[0.97]"
            >
              Releases
              <ArrowUpRight className="w-4 h-4 opacity-60" />
            </a>
          </div>

          <span className="text-[12px] font-mono-num text-[#8a8a93]">
            {release.version}
            {release.sizeLabel ? ` · ${release.sizeLabel}` : ''} · Windows 10/11
          </span>
        </div>

        {/* Borderless single-row footer */}
        <div className="flex flex-col sm:flex-row items-center justify-between gap-4 text-[12.5px] text-[#8a8a93]">
          <div className="flex items-center gap-2">
            <img
              src="/assets/app-icon.png"
              alt=""
              width={18}
              height={18}
              className="w-[18px] h-[18px] rounded-[5px] grayscale opacity-80"
              draggable={false}
            />
            <span className="text-[#111113] font-medium tracking-[-0.01em]">Orchestrator</span>
          </div>
          <nav aria-label="Footer" className="flex items-center gap-6">
            <a href="#workspace" className="hover:text-[#111113] transition-colors">
              Workspace
            </a>
            <a href="#mesh" className="hover:text-[#111113] transition-colors">
              Mesh
            </a>
            <a href="#craft" className="hover:text-[#111113] transition-colors">
              Craft
            </a>
            <a
              href="https://github.com/lirikrexhepi/Orchestrator"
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
