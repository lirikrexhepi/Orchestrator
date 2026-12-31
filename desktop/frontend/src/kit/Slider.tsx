import { GlassSlider } from '@lirikrexhepi/liquid-glass/react'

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
  return (
    <GlassSlider
      value={value}
      onChange={onChange}
      aria-label={label}
      min={min}
      max={max}
      step={step}
      size="sm"
      className={className}
    />
  )
}
