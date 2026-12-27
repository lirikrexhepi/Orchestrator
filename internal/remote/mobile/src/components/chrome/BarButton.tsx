import type { IconComponent } from '../../icons'
import { GlassCircle } from '../../ui'
import type { Frost } from '../../ui/glass/GlassSquircle'

export const ICON_STROKE = 1.75
export const BAR_FROST: Frost = { blur: 18, saturate: 1.5 }

interface BarButtonProps {
  icon: IconComponent
  label: string
  onClick: () => void
  disabled?: boolean
  size?: number
  iconSize?: number
  fill?: string
  frost?: number | Frost
  iconClassName?: string
}

export function BarButton({
  icon: Icon,
  label,
  onClick,
  disabled,
  size = 40,
  iconSize = 20,
  fill = 'var(--glass-bar)',
  frost = BAR_FROST,
  iconClassName,
}: BarButtonProps) {
  return (
    <GlassCircle
      size={size}
      fill={fill}
      frost={frost}
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      className="bar-circle-btn"
    >
      <Icon size={iconSize} strokeWidth={ICON_STROKE} className={iconClassName} aria-hidden />
    </GlassCircle>
  )
}
