import { forwardRef } from 'react'
import { Glass, type GlassProps } from '@lirikrexhepi/liquid-glass/react'

export type PaneProps = GlassProps

export const Pane = forwardRef<HTMLElement, PaneProps>(function Pane({ surface = 'lens', ...rest }, ref) {
  return <Glass ref={ref} surface={surface} {...rest} />
})

export type SheetProps = Omit<GlassProps, 'surface'>

export const Sheet = forwardRef<HTMLElement, SheetProps>(function Sheet({ size = 'large', ...rest }, ref) {
  return <Glass ref={ref} surface="frost" size={size} {...rest} />
})
