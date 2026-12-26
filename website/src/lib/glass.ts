import type { GlassProps } from '../vendor/liquid-glass/react.js'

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

export const DUNE_COLOR: [number, number, number, number] = [7 / 255, 7 / 255, 9 / 255, 1]

export const TUNING = { light: 1 } as const
