import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { MaterialIcon } from '../components/common/icons'
import { ScrollArea } from '../components/common/ScrollArea'
import { Button } from './Button'
import { Popover } from './Popover'

export interface SelectOption {
  value: string
  label: string
}

export interface SelectProps {
  value: string
  options: SelectOption[]
  disabled?: boolean
  placeholder?: string
  onChange: (value: string) => void
  className?: string
}

interface Place {
  top?: number
  bottom?: number
  right: number
  width: number
}

const ROW = 30
const LIST = 180

export function Select({ value, options, disabled = false, placeholder = 'Select…', onChange, className = '' }: SelectProps) {
  const trigger = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const [place, setPlace] = useState<Place | null>(null)
  const label = options.find((option) => option.value === value)?.label || (value === '' ? 'CLI default' : placeholder)

  const toggle = () => {
    if (open || !trigger.current) {
      setOpen(false)
      return
    }
    const rect = trigger.current.getBoundingClientRect()
    const height = Math.min(options.length * ROW, LIST) + 10
    const right = Math.max(window.innerWidth - rect.right, 8)
    const width = Math.max(rect.width, 185)
    const up = window.innerHeight - rect.top < height + 12 && rect.bottom > height + 12
    setPlace(up ? { bottom: window.innerHeight - rect.bottom, right, width } : { top: rect.top, right, width })
    setOpen(true)
  }

  useEffect(() => {
    if (!open) return
    const close = (event: Event) => {
      if (event.type === 'scroll' && (event.target as Element | null)?.closest?.('[data-select-menu]')) return
      setOpen(false)
    }
    window.addEventListener('scroll', close, true)
    window.addEventListener('resize', close)
    return () => {
      window.removeEventListener('scroll', close, true)
      window.removeEventListener('resize', close)
    }
  }, [open])

  return (
    <div className={`relative shrink-0 select-none ${className}`}>
      <Button
        ref={trigger}
        variant="soft"
        tone="normal"
        disabled={disabled}
        onClick={toggle}
        aria-haspopup="listbox"
        aria-expanded={open}
        className="w-full h-[26px] px-[11px] rounded-full flex items-center justify-between gap-1.5 text-left"
      >
        <span className="text-[11.5px] font-medium font-(family-name:--app-font) tracking-tight truncate flex-1">{label}</span>
        <MaterialIcon name="expand_more" className="text-[14px] shrink-0 opacity-50" />
      </Button>
      {createPortal(
        <Popover
          open={open}
          onClose={() => setOpen(false)}
          trigger={trigger}
          keepTrigger={false}
          radius={16}
          role="listbox"
          data-select-menu=""
          style={{ position: 'fixed', zIndex: 99999, top: place?.top, bottom: place?.bottom, right: place?.right, minWidth: place?.width, maxWidth: 260 }}
          bodyClassName="p-1"
        >
          <ScrollArea maxHeight={LIST} className="flex flex-col gap-0.5 pr-0.5">
            {options.map((option) => {
              const selected = option.value === value
              return (
                <Button
                  key={option.value}
                  role="option"
                  aria-selected={selected}
                  variant="ghost"
                  tone="normal"
                  selected={selected}
                  onClick={() => {
                    onChange(option.value)
                    setOpen(false)
                  }}
                  className={`w-full h-[28px] shrink-0 px-2 rounded-[10px] flex items-center justify-between text-left text-[11.5px] font-(family-name:--app-font) ${selected ? 'font-medium' : ''}`}
                >
                  <span className="truncate flex-1 tracking-tight mr-1">{option.label}</span>
                  {selected && <MaterialIcon name="check" className="text-[13px] shrink-0" />}
                </Button>
              )
            })}
          </ScrollArea>
        </Popover>,
        document.body,
      )}
    </div>
  )
}
