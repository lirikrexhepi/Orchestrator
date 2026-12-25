import { forwardRef, useEffect, useRef, type CSSProperties, type HTMLAttributes, type ReactNode, type RefObject } from 'react'
import { GlassMorph } from '@lirikrexhepi/liquid-glass/react'

export interface PopoverProps extends HTMLAttributes<HTMLDivElement> {
  open: boolean
  onClose?: () => void
  trigger?: RefObject<HTMLElement | null>
  origin?: [x: number, y: number]
  keepTrigger?: boolean
  radius?: number
  size?: 'small' | 'large'
  bodyClassName?: string
  bodyStyle?: CSSProperties
  children?: ReactNode
}

export const Popover = forwardRef<HTMLDivElement, PopoverProps>(function Popover(
  { open, onClose, trigger, origin, keepTrigger = true, radius = 16, size = 'large', ...rest },
  ref,
) {
  const panel = useRef<HTMLDivElement | null>(null)
  const close = useRef(onClose)
  close.current = onClose
  const closable = Boolean(onClose)

  useEffect(() => {
    if (!open || !closable) return
    const outside = (event: MouseEvent) => {
      const target = event.target as Node
      if (panel.current?.contains(target) || trigger?.current?.contains(target)) return
      close.current?.()
    }
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.stopPropagation()
      close.current?.()
    }
    window.addEventListener('mousedown', outside)
    window.addEventListener('keydown', escape, true)
    return () => {
      window.removeEventListener('mousedown', outside)
      window.removeEventListener('keydown', escape, true)
    }
  }, [open, closable, trigger])

  return (
    <GlassMorph
      ref={(node) => {
        panel.current = node
        if (typeof ref === 'function') ref(node)
        else if (ref) ref.current = node
      }}
      open={open}
      trigger={trigger}
      origin={origin}
      keepTrigger={keepTrigger}
      radius={radius}
      size={size}
      {...rest}
    />
  )
})
