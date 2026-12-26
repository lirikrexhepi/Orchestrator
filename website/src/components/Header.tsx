import { useEffect, useState } from 'react'
import { Bot, Download, Laptop, Layers, LayoutGrid } from 'lucide-react'
import { Glass, GlassProvider, GlassSegments } from '../vendor/liquid-glass/react.js'
import { asset } from '../lib/asset'
import { CLEAR_GLASS, DUNE_COLOR, TUNING } from '../lib/glass'
import type { ReleaseInfo } from '../lib/release'

const NAV_ITEMS = [
  { id: 'speed', label: 'Multi-Agent', icon: Layers },
  { id: 'workspace', label: 'Workspace', icon: LayoutGrid },
  { id: 'bots', label: 'Bots', icon: Bot },
  { id: 'remote', label: 'Remote', icon: Laptop },
] as const

export function Header({ release }: { release: ReleaseInfo }) {
  const [scrolled, setScrolled] = useState(false)
  const [active, setActive] = useState<string>('')

  useEffect(() => {
    const onScroll = () => {
      setScrolled(window.scrollY > 56)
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

  useEffect(() => {
    const t = window.setTimeout(() => {
      window.dispatchEvent(new Event('resize'))
    }, 240)
    return () => window.clearTimeout(t)
  }, [scrolled])

  const scrollToSection = (id: string) => {
    const el = document.getElementById(id)
    if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' })
    setActive(id)
  }

  return (
    <div className="fixed inset-x-0 top-0 z-50 flex justify-center pointer-events-none px-3 sm:px-4 pt-3 sm:pt-4">
      <header
        className={`glass-host pointer-events-auto w-full rounded-full transition-[max-width,height,box-shadow] duration-200 ease-[cubic-bezier(0.23,1,0.32,1)] ${
          scrolled
            ? 'max-w-[740px] h-[50px] shadow-[0_18px_46px_-10px_rgba(7,7,9,0.55)]'
            : 'max-w-[1160px] h-[54px] shadow-[0_14px_38px_-12px_rgba(7,7,9,0.38)]'
        }`}
      >
        <GlassProvider
          dark
          backdrop={{
            image: asset('assets/dune.webp'),
            color: DUNE_COLOR,
            strength: [0.46, 0.72],
          }}
          tuning={TUNING}
        >
          <Glass
            radius={999}
            kind="clear"
            tone={CLEAR_GLASS}
            aria-hidden="true"
            className="absolute inset-0 pointer-events-none"
          />
          <div className="relative z-10 w-full h-full flex items-center justify-between px-2 sm:px-2.5 pl-3 sm:pl-4 gap-2 sm:gap-4">
            <a
              href="#top"
              data-gel
              onClick={() => setActive('')}
              className="flex items-center gap-2 rounded-full py-1 pr-2 shrink-0 select-none"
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
              <span className="text-[14px] font-medium tracking-[-0.02em] text-white">
                Orchestrator
              </span>
            </a>

            <nav aria-label="Primary" className="hidden md:flex items-center">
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
                      className={`inline-flex items-center gap-1.5 h-[34px] px-3.5 rounded-full text-[12.5px] tracking-[-0.01em] cursor-pointer transition-colors select-none whitespace-nowrap ${
                        isActive ? 'text-white font-medium' : 'text-white/65 hover:text-white'
                      }`}
                    >
                      <Icon className="w-3.5 h-3.5 shrink-0 opacity-80" strokeWidth={1.9} />
                      <span>{item.label}</span>
                    </button>
                  )
                })}
              </GlassSegments>
            </nav>

            <div className="flex items-center gap-2 shrink-0">
              {!scrolled && (
                <a
                  href={release.releasePageUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="hidden lg:inline-flex items-center px-2 py-1 text-[12px] font-mono-num text-white/60 hover:text-white transition-colors"
                >
                  {release.version}
                </a>
              )}
              <Glass
                as="a"
                href={release.downloadUrl}
                radius={999}
                kind="clear"
                tone={CLEAR_GLASS}
                data-gel
                className={`inline-flex items-center justify-center gap-1.5 text-white font-medium tracking-[-0.01em] cursor-pointer transition-[height,padding,font-size] duration-200 whitespace-nowrap ${
                  scrolled ? 'h-[34px] px-4 text-[12.5px]' : 'h-[36px] px-4.5 text-[13px]'
                }`}
              >
                <Download className="w-3.5 h-3.5" strokeWidth={2} />
                <span>Download</span>
              </Glass>
            </div>
          </div>
        </GlassProvider>
      </header>
    </div>
  )
}
