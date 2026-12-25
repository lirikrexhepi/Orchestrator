import { useEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Popover } from './Popover'

export interface ContextMenuProps {
  at: { x: number; y: number } | null
  onClose: () => void
  width?: number
  radius?: number
  layer?: number
  className?: string
  children: ReactNode
}

export function ContextMenu({ at, onClose, width, radius = 12, layer = 3000, className = '', children }: ContextMenuProps) {
  const last = useRef(at)
  if (at) last.current = at
  const open = at !== null
  const close = useRef(onClose)
  close.current = onClose

  useEffect(() => {
    if (!open) return
    const dismiss = () => close.current()
    window.addEventListener('wheel', dismiss, { passive: true })
    window.addEventListener('resize', dismiss)
    window.addEventListener('blur', dismiss)
    return () => {
      window.removeEventListener('wheel', dismiss)
      window.removeEventListener('resize', dismiss)
      window.removeEventListener('blur', dismiss)
    }
  }, [open])

  return createPortal(
    <Popover
      open={open}
      onClose={onClose}
      origin={[0, 0]}
      radius={radius}
      role="menu"
      onClick={(event) => event.stopPropagation()}
      onContextMenu={(event) => event.preventDefault()}
      style={{ position: 'fixed', left: last.current?.x ?? 0, top: last.current?.y ?? 0, width, zIndex: layer }}
      bodyClassName={`font-(family-name:--app-font) select-none ${className}`}
    >
      {children}
    </Popover>,
    document.body,
  )
}
