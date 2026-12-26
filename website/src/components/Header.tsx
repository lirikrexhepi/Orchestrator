import { useEffect, useState } from 'react'
import { motion } from 'motion/react'
import { ArrowUpRight } from 'lucide-react'
import type { ReleaseInfo } from '../lib/release'

const NAV_ITEMS = [
  { id: 'workspace', label: 'Workspace' },
  { id: 'mesh', label: 'Mesh' },
  { id: 'craft', label: 'Craft' },
] as const

export function Header({ release }: { release: ReleaseInfo }) {
  const [scrolled, setScrolled] = useState(false)
  const [active, setActive] = useState<string>('')

  useEffect(() => {
    const onScroll = () => {
      setScrolled(window.scrollY > 56)
      const midpoint = window.scrollY + window.innerHeight * 0.35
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

  return (
    <div className="fixed inset-x-0 top-0 z-50 flex justify-center pointer-events-none px-4 pt-3.5 sm:pt-4">
      <header
        className={`pointer-events-auto w-full flex items-center justify-between transition-[max-width,height,padding,background-color,box-shadow] duration-200 ease-[cubic-bezier(0.23,1,0.32,1)] ${
          scrolled
            ? 'nav-frost rounded-full h-[46px] px-2.5 pl-3.5 gap-4 sm:gap-6 max-w-[560px]'
            : 'max-w-[1200px] h-[52px] px-1 rounded-full'
        }`}
      >
        <a
          href="#top"
          data-gel
          className="flex items-center gap-2.5 rounded-full py-1 pr-2 shrink-0 select-none"
          aria-label="Orchestrator home"
        >
          <img
            src="/assets/app-icon.png"
            alt=""
            width={24}
            height={24}
            className="w-6 h-6 rounded-[7px] grayscale contrast-125"
            draggable={false}
          />
          <span className="text-[14px] font-medium tracking-[-0.02em] text-[#111113]">
            Orchestrator
          </span>
        </a>

        <nav aria-label="Primary" className="hidden sm:flex items-center gap-1 relative isolate">
          {NAV_ITEMS.map((item) => {
            const isActive = active === item.id
            return (
              <a
                key={item.id}
                href={`#${item.id}`}
                data-gel
                className={`relative px-3.5 py-1.5 rounded-full text-[13px] tracking-[-0.01em] transition-colors ${
                  isActive ? 'text-[#111113] font-medium' : 'text-[#52525b] hover:text-[#111113]'
                }`}
              >
                {isActive && (
                  <motion.span
                    layoutId="active-nav-pill"
                    transition={{ type: 'spring', stiffness: 480, damping: 36 }}
                    className="absolute inset-0 rounded-full bg-[#111113]/[0.06] z-0"
                  />
                )}
                <span className="relative z-10">{item.label}</span>
              </a>
            )
          })}
        </nav>

        <div className="flex items-center gap-2 shrink-0">
          {!scrolled && (
            <a
              href={release.releasePageUrl}
              target="_blank"
              rel="noreferrer"
              className="hidden md:inline-flex items-center gap-1 px-2.5 py-1.5 text-[12.5px] font-mono-num text-[#71717a] hover:text-[#111113] transition-colors"
            >
              {release.version}
              <ArrowUpRight className="w-3.5 h-3.5 opacity-60" />
            </a>
          )}
          <a
            href={release.downloadUrl}
            data-gel
            className={`inline-flex items-center justify-center rounded-full bg-[#111113] text-white font-medium tracking-[-0.01em] transition-[background-color,height,padding,font-size,transform] duration-200 hover:bg-[#232327] active:scale-[0.97] ${
              scrolled ? 'h-[32px] px-4 text-[12.5px]' : 'h-[36px] px-4.5 text-[13px]'
            }`}
          >
            Download
          </a>
        </div>
      </header>
    </div>
  )
}
