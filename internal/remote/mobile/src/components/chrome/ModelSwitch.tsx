import { GlassRing } from '../../ui'
import { usageTone } from './usageTone'

interface ModelSwitchProps {
  label: string
  icon?: string
  usage?: number
  onClick: () => void
}

export function ModelSwitch({ label, icon, usage = 0, onClick }: ModelSwitchProps) {
  const percent = Math.round(usage * 100)
  return (
    <button className="model-switch" onClick={onClick} aria-label={`Model: ${label}${percent ? `, ${percent}% of its memory used` : ''}. Change`}>
      {icon ? <img src={icon} alt="" className="model-switch-icon" draggable={false} /> : null}
      <span className="model-switch-label">{label}</span>
      {percent > 0 ? <GlassRing size={16} progress={usage} color={usageTone(usage)} strokeWidth={2} trackOpacity={0.25} border={false} /> : null}
    </button>
  )
}
