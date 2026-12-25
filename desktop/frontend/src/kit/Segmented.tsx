import type { ReactNode } from 'react'
import { GlassSegments } from '@lirikrexhepi/liquid-glass/react'
import { Button } from './Button'

export interface SegmentedOption {
  value: string
  label: ReactNode
  title?: string
}

export interface SegmentedProps {
  value: string
  options: SegmentedOption[]
  onChange: (value: string) => void
  label: string
  height?: number
  className?: string
}

export function Segmented({ value, options, onChange, label, height = 36, className = '' }: SegmentedProps) {
  return (
    <GlassSegments
      active={value}
      onPick={onChange}
      role="radiogroup"
      aria-label={label}
      className={`k-track flex shrink-0 rounded-full p-[3px] ${className}`}
      style={{ height }}
    >
      {options.map((option) => {
        const selected = option.value === value
        return (
          <Button
            key={option.value}
            role="radio"
            aria-checked={selected}
            data-segment={option.value}
            title={option.title}
            tone={selected ? 'strong' : 'muted'}
            onClick={(event) => {
              event.stopPropagation()
              if (!selected) onChange(option.value)
            }}
            className="h-full min-w-0 flex-1 basis-0 rounded-full px-2 flex items-center justify-center text-[12px] font-medium tracking-tight"
          >
            <span className="flex min-w-0 items-center justify-center truncate">{option.label}</span>
          </Button>
        )
      })}
    </GlassSegments>
  )
}

export interface StepsProps {
  value: string
  options: string[]
  onChange: (value: string) => void
  label: string
}

export function Steps({ value, options, onChange, label }: StepsProps) {
  const at = options.indexOf(value)
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-baseline justify-between px-3 text-[12px] tracking-tight">
        <span style={{ color: 'rgba(var(--ink), 0.5)' }}>{label}</span>
        <span className="font-medium" style={{ color: 'rgba(var(--ink), 0.95)' }}>{at < 0 ? 'Default' : value}</span>
      </div>
      <GlassSegments active={at < 0 ? null : value} onPick={onChange} role="radiogroup" aria-label={label} className="k-track flex h-[32px] rounded-full p-[3px]">
        {options.map((option, index) => (
          <Button
            key={option}
            role="radio"
            aria-checked={option === value}
            aria-label={option}
            data-segment={option}
            title={option}
            onClick={(event) => {
              event.stopPropagation()
              onChange(option)
            }}
            className="h-full min-w-0 flex-1 basis-0 rounded-full flex items-center justify-center"
          >
            <span className="k-step" data-on={index <= at ? '' : undefined} data-at={index === at ? '' : undefined} />
          </Button>
        ))}
      </GlassSegments>
    </div>
  )
}
