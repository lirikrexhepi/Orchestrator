import type { CSSProperties } from 'react'

export interface SliderProps {
  value: number
  onChange: (value: number) => void
  label: string
  min?: number
  max?: number
  step?: number
  className?: string
}

export function Slider({ value, onChange, label, min = 0, max = 100, step = 1, className = '' }: SliderProps) {
  const at = (value - min) / (max - min)
  return (
    <input
      type="range"
      aria-label={label}
      min={min}
      max={max}
      step={step}
      value={value}
      onChange={(event) => onChange(Number(event.target.value))}
      className={`k-slider ${className}`}
      style={{ '--at': at } as CSSProperties}
    />
  )
}
