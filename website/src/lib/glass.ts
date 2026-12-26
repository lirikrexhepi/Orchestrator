import type { GlassProps } from '../vendor/liquid-glass/react.js'
import { asset } from './asset'

type Tone = NonNullable<GlassProps['tone']>

export const CLEAR_GLASS: Tone = {
  blur: 7,
  amount: -46,
  height: 17,
  oval: 0.08,
  black: 0.13,
  white: 1.12,
  chroma: 1.4,
  dispersion: 0.22,
  rim: 0.46,
  spec: 0.68,
  gloss: 0.18,
  glossRadius: 5,
  fringe: 0.09,
  shade: 0,
  shadow: 0.34,
  shadowRadius: 26,
  shadowY: 9,
}

export const DARK_GLASS: Tone = {
  ...CLEAR_GLASS,
  blur: 9,
  black: 0.022,
  white: 0.5,
  chroma: 1.15,
  rim: 0.3,
  spec: 0.52,
  gloss: 0.12,
  fringe: 0.05,
  shadow: 0.46,
}

export const SLATE_COLOR: [number, number, number, number] = [9 / 255, 11 / 255, 16 / 255, 1]

export const TUNING = { light: 1 } as const

export const BACKDROPS = {
  duoWave: {
    image: asset('assets/wallpapers/duo-wave.webp'),
    color: SLATE_COLOR,
    strength: [0.68, 0.88] as [number, number],
  },
  blueDune: {
    image: asset('assets/wallpapers/blue-dune.webp'),
    color: SLATE_COLOR,
    strength: [0.68, 0.86] as [number, number],
  },
  blueDuneDark: {
    image: asset('assets/wallpapers/blue-dune.webp'),
    color: SLATE_COLOR,
    strength: [0.44, 0.64] as [number, number],
  },
  midnight: {
    image: asset('assets/wallpapers/midnight-horizon.webp'),
    color: SLATE_COLOR,
    strength: [0.76, 0.94] as [number, number],
  },
} as const
