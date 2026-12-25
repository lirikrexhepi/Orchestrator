import type { ReactNode } from 'react'
import { Menu, type IconComponent } from '../../icons'
import { ICON_STROKE } from './BarButton'

interface PlainButtonProps {
  icon: IconComponent
  label: string
  onClick: () => void
}

export function PlainButton({ icon: Icon, label, onClick }: PlainButtonProps) {
  return (
    <button className="plain-btn" onClick={onClick} aria-label={label}>
      <Icon size={24} strokeWidth={ICON_STROKE} aria-hidden />
    </button>
  )
}

interface TopBarProps {
  onMenu: () => void
  menuIcon?: IconComponent
  menuLabel?: string
  children?: ReactNode
  end?: ReactNode
}

export function TopBar({ onMenu, menuIcon = Menu, menuLabel = 'Open chats', children, end }: TopBarProps) {
  return (
    <header className="topbar">
      <div className="topbar-row">
        <PlainButton icon={menuIcon} label={menuLabel} onClick={onMenu} />
        <div className="topbar-mid">{children}</div>
        {end ?? <span className="plain-btn" aria-hidden />}
      </div>
    </header>
  )
}
