import { forwardRef } from 'react'
import { Glass, type GlassProps } from '@lirikrexhepi/liquid-glass/react'
import { useSurface, useTone } from './OverContent'

export type PaneProps = GlassProps

export const Pane = forwardRef<HTMLElement, PaneProps>(function Pane({ surface, size = 'large', tone, ...rest }, ref) {
  const fitting = useSurface()
  const fallback = useTone()
  return <Glass ref={ref} surface={surface ?? fitting} size={size} tone={tone ?? fallback} {...rest} />
})

export type SheetProps = Omit<GlassProps, 'surface'>

export const Sheet = forwardRef<HTMLElement, SheetProps>(function Sheet({ size = 'large', ...rest }, ref) {
  return <Glass ref={ref} surface="frost" size={size} {...rest} />
})
