import { useCallback, useRef, type PointerEvent, type ReactNode } from 'react'
import { AnimatePresence, motion, useDragControls } from 'motion/react'
import { squircle } from '@lirikrexhepi/liquid-glass/react'

export interface WindowProps {
  open: boolean
  onClose: () => void
  label?: string
  radius?: number
  layer?: number
  side?: 'center' | 'right'
  className?: string
  children: ReactNode
}

const MOTION = {
  center: {
    initial: { scale: 0.94, opacity: 0 },
    animate: { scale: 1, opacity: 1 },
    exit: { scale: 0.96, opacity: 0, transition: { duration: 0.14 } },
    transition: { type: 'spring' as const, stiffness: 380, damping: 32, mass: 0.9 },
  },
  right: {
    initial: { x: 48, opacity: 0 },
    animate: { x: 0, opacity: 1 },
    exit: { x: 32, opacity: 0, transition: { duration: 0.16, ease: [0.23, 1, 0.32, 1] as const } },
    transition: { duration: 0.26, ease: [0.32, 0.72, 0, 1] as const },
  },
}

const HEADER = 60
const CONTROLS = 'button, a, input, textarea, select, [role="button"], [role="switch"], [contenteditable]'

export function Window({ open, onClose, label, radius = 26, layer = 60, side = 'center', className = '', children }: WindowProps) {
  const shape = useCallback((node: HTMLDivElement | null) => (node ? squircle(node, radius) : undefined), [radius])
  const area = useRef<HTMLDivElement>(null)
  const drag = useDragControls()
  const movable = side === 'center'
  const grab = (event: PointerEvent<HTMLDivElement>) => {
    if (!movable || event.button !== 0 || (event.target as Element).closest(CONTROLS)) return
    if (event.clientY - event.currentTarget.getBoundingClientRect().top > HEADER) return
    drag.start(event)
  }
  return (
    <AnimatePresence>
      {open && (
        <motion.div
          ref={area}
          className={`k-scrim fixed inset-0 flex items-center pointer-events-auto ${side === 'right' ? 'justify-end p-4' : 'justify-center'}`}
          style={{ zIndex: layer }}
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0, transition: { duration: 0.16 } }}
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) onClose()
          }}
        >
          <motion.div
            ref={shape}
            role="dialog"
            aria-label={label}
            {...MOTION[side]}
            drag={movable}
            dragListener={false}
            dragControls={drag}
            dragConstraints={area}
            dragElastic={0.14}
            dragMomentum={false}
            onPointerDown={grab}
            className={`k-window lg-frost overflow-hidden font-(family-name:--app-font) select-none ${className}`}
            style={{ borderRadius: radius }}
          >
            {children}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}
