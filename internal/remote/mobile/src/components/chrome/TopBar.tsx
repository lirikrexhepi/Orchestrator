import type { ReactNode } from 'react'
import { Menu, type IconComponent } from '../../icons'
import { GlassPill } from '../../ui'
import { BAR_FROST, BarButton, ICON_STROKE } from './BarButton'

interface TopBarActionProps {
  icon: IconComponent
  label: string
  onClick: () => void
  disabled?: boolean
}

export function TopBarAction({ icon: Icon, label, onClick, disabled }: TopBarActionProps) {
  return (
    <button type="button" className="topbar-group-btn" onClick={onClick} disabled={disabled} aria-label={label}>
      <Icon size={19} strokeWidth={ICON_STROKE} aria-hidden />
    </button>
  )
}

export function TopBarGroup({ children }: { children: ReactNode }) {
  return (
    <GlassPill height={40} fill="var(--glass-bar)" frost={BAR_FROST} className="topbar-group">
      {children}
    </GlassPill>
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
        <BarButton icon={menuIcon} label={menuLabel} onClick={onMenu} />
        <div className="topbar-mid">{children}</div>
        {end ?? <span className="topbar-spacer" aria-hidden />}
      </div>
    </header>
  )
}
