import { useLayoutEffect, type ReactNode } from 'react'
import { GlassProvider } from '@lirikrexhepi/liquid-glass/react'
import type { ThemeDefinition } from '../themes'

export interface GlassRootProps {
  theme: ThemeDefinition
  wallpaper?: string | null
  children: ReactNode
}

type Color = [number, number, number, number]

const LIGHT: Color = [244 / 255, 244 / 255, 247 / 255, 1]
const TUNING = { light: 1 }
const DARK: Color = [7 / 255, 7 / 255, 9 / 255, 1]

export function GlassRoot({ theme, wallpaper, children }: GlassRootProps) {
  const light = theme.id === 'light' || theme.id === 'white'
  const strength: [number, number] = theme.id === 'glass' ? [0.34, 0.42] : light ? [0.1, 0.2] : [0.15, 0.22]
  useLayoutEffect(() => {
    document.documentElement.dataset.transparency = 'on'
  }, [])
  return (
    <GlassProvider dark={!light} backdrop={{ image: wallpaper, color: light ? LIGHT : DARK, strength }} tuning={TUNING}>
      {children}
    </GlassProvider>
  )
}
