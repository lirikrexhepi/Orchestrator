import { useLayoutEffect, type ReactNode } from 'react'
import { GlassProvider, GlassToaster } from '@lirikrexhepi/liquid-glass/react'
import type { ThemeDefinition } from '../themes'

export interface GlassRootProps {
  theme: ThemeDefinition
  wallpaper?: string | null
  dim: number
  children: ReactNode
}

type Color = [number, number, number, number]

const LIGHT: Color = [244 / 255, 244 / 255, 247 / 255, 1]
const TUNING = { light: 1 }
const DARK: Color = [7 / 255, 7 / 255, 9 / 255, 1]

export function GlassRoot({ theme, wallpaper, dim, children }: GlassRootProps) {
  const light = theme.id === 'light' || theme.id === 'white'
  const shown = 1 - dim / 100
  const strength: [number, number] = [shown * 0.75, shown]
  useLayoutEffect(() => {
    document.documentElement.dataset.transparency = 'on'
  }, [])
  return (
    <GlassProvider dark={!light} backdrop={{ image: wallpaper, color: light ? LIGHT : DARK, strength }} tuning={TUNING}>
      {children}
      <GlassToaster />
    </GlassProvider>
  )
}
