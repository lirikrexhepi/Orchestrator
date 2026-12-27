import { GlassPill } from '../../ui'
import type { AccountInfo } from '../../types'

interface AccountRowProps {
  accounts: AccountInfo[]
  selected: string
  onPick: (account: string) => void
}

export function AccountRow({ accounts, selected, onPick }: AccountRowProps) {
  const active = selected || 'default'
  return (
    <div className="account-row" role="radiogroup" aria-label="Account">
      {accounts.map((account) => {
        const id = account.id || 'default'
        const isSelected = id === active
        const label = account.authMode === 'api_key' ? `${account.name} · API` : account.name
        return (
          <GlassPill
            key={id}
            as="button"
            height={34}
            fill={isSelected ? 'var(--surface-3)' : 'var(--surface-2)'}
            border={false}
            pressable={false}
            role="radio"
            aria-checked={isSelected}
            className="account-pill"
            onClick={() => onPick(id)}
          >
            {label}
          </GlassPill>
        )
      })}
    </div>
  )
}

export function accountName(accounts: AccountInfo[] | undefined, id?: string): string {
  if (!accounts || accounts.length < 2) return ''
  const target = id || 'default'
  return accounts.find((a) => (a.id || 'default') === target)?.name ?? ''
}
