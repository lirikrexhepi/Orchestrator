import { useEffect, useState } from 'react'
import { Bot, Download, Laptop, Layers, LayoutGrid } from 'lucide-react'
import { GlassSegments } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import type { ReleaseInfo } from '../lib/release'

const NAV_ITEMS = [
  { id: 'speed', label: 'Multi-Agent', icon: Layers },
  { id: 'workspace', label: 'Workspace', icon: LayoutGrid },
  { id: 'bots', label: 'Bots', icon: Bot },
  { id: 'remote', label: 'Remote', icon: Laptop },
] as const

export function Header({ release }: { release: ReleaseInfo }) {
  const [active, setActive] = useState<string>('')

  useEffect(() => {
    const onScroll = () => {
      const midpoint = window.scrollY + window.innerHeight * 0.38
      let next = ''
      for (const item of NAV_ITEMS) {
        const el = document.getElementById(item.id)
        if (!el) continue
        if (el.offsetTop <= midpoint) next = item.id
      }
      setActive(next)
    }
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  const scrollToSection = (id: string) => {
    const el = document.getElementById(id)
    if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' })
    setActive(id)
  }

  return (
    <div className="fixed inset-x-0 top-0 z-50 flex justify-center pointer-events-none px-3 sm:px-4 pt-3 sm:pt-4">
      <header className="nav-glass pointer-events-auto w-full max-w-[680px] h-[50px] rounded-full flex items-center justify-between px-2 pl-3.5 gap-2 sm:gap-4">
        <a
          href="#top"
          data-gel
          onClick={() => setActive('')}
          className="flex items-center gap-2 rounded-full py-1 pr-1.5 shrink-0 select-none"
          aria-label="Orchestrator home"
        >
          <img
            src={asset('assets/app-icon.png')}
            alt=""
            width={24}
            height={24}
            className="w-6 h-6 rounded-[7px]"
            draggable={false}
          />
          <span className="text-[14px] font-medium tracking-[-0.02em] text-[#111113]">
            Orchestrator
          </span>
        </a>

        <nav aria-label="Primary" className="hidden md:flex items-center nav-segments">
          <GlassSegments
            active={active || null}
            onPick={scrollToSection}
            className="flex items-center gap-0.5 p-0.5 rounded-full"
          >
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon
              const isActive = active === item.id
              return (
                <button
                  key={item.id}
                  type="button"
                  data-segment={item.id}
                  data-gel
                  onClick={() => scrollToSection(item.id)}
                  className={`inline-flex items-center gap-1.5 h-[32px] px-3 rounded-full text-[12.5px] tracking-[-0.01em] cursor-pointer transition-colors select-none whitespace-nowrap ${
                    isActive ? 'text-[#111113] font-medium' : 'text-[#52525b] hover:text-[#111113]'
                  }`}
                >
                  <Icon className="w-3.5 h-3.5 shrink-0 opacity-75" strokeWidth={1.9} />
                  <span>{item.label}</span>
                </button>
              )
            })}
          </GlassSegments>
        </nav>

        <a
          href={release.downloadUrl}
          data-gel
          className="inline-flex items-center justify-center gap-1.5 h-[34px] px-4 rounded-full bg-[#111113] text-white text-[12.5px] font-medium tracking-[-0.01em] hover:bg-[#232327] transition-colors shrink-0 whitespace-nowrap"
        >
          <Download className="w-3.5 h-3.5" strokeWidth={2} />
          <span>Download</span>
        </a>
      </header>
    </div>
  )
}
