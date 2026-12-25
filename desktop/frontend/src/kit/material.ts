import type { GlassProps } from '@lirikrexhepi/liquid-glass/react'

type Tone = NonNullable<GlassProps['tone']>

export const DARK_GLASS: Tone = {
  blur: 6,
  amount: -46,
  height: 17,
  oval: 0.08,
  black: 0.045,
  white: 1.05,
  chroma: 1.35,
  dispersion: 0.22,
  rim: 0.34,
  spec: 0.62,
  gloss: 0.16,
  glossRadius: 5,
  fringe: 0.07,
  shade: 0,
  shadow: 0.42,
  shadowRadius: 26,
  shadowY: 9,
}
