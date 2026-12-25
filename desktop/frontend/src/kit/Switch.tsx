import { GlassSwitch } from '@lirikrexhepi/liquid-glass/react'

export type SwitchSize = 'small' | 'medium' | 'large'

const SIZES: Record<SwitchSize, [width: number, height: number]> = {
  small: [28, 16],
  medium: [32, 18],
  large: [36, 20],
}

export interface SwitchProps {
  checked: boolean
  onChange: (checked: boolean) => void
  label?: string
  size?: SwitchSize
  disabled?: boolean
  className?: string
}

export function Switch({ checked, onChange, label, size = 'large', disabled, className = '' }: SwitchProps) {
  const [width, height] = SIZES[size]
  return (
    <GlassSwitch
      checked={checked}
      onChange={onChange}
      aria-label={label}
      disabled={disabled}
      width={width}
      height={height}
      inset={2}
      className={`k-switch ${className}`}
    />
  )
}
