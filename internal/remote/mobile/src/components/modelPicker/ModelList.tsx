import { Check, RefreshCw } from '../../icons'
import { GlassSquircle } from '../../ui'
import type { ModelChoice, ModelInfo, ProviderInfo } from '../../types'
import { effortLabel, effortOption, selectedEffort } from './effort'
import { ProviderIcon } from './ProviderIcon'

interface ModelListProps {
  provider?: ProviderInfo
  models: ModelInfo[]
  account: string
  value?: ModelChoice
  status: 'ready' | 'checking' | 'none'
  loading: boolean
  error: string | null
  providersError: string | null
  onPick: (modelId: string) => void
  onRetryAccount: () => void
  onRetry: () => void
}

export function ModelList({
  provider,
  models,
  account,
  value,
  status,
  loading,
  error,
  providersError,
  onPick,
  onRetryAccount,
  onRetry,
}: ModelListProps) {
  if (status !== 'ready' || !provider) {
    return (
      <div className="picker-list picker-empty">
        {status === 'checking' ? (
          <>
            <RefreshCw size={20} className="spin" aria-hidden />
            <span>Loading models…</span>
          </>
        ) : (
          <>
            <span>{providersError || 'No agent CLIs found on your PC'}</span>
            <GlassSquircle as="button" radius={12} fill="var(--surface-2)" border={false} className="picker-retry" onClick={onRetry}>
              Retry
            </GlassSquircle>
          </>
        )}
      </div>
    )
  }

  if (loading && models.length === 0) {
    return (
      <div className="picker-list picker-empty">
        <RefreshCw size={20} className="spin" aria-hidden />
        <span>Loading models…</span>
      </div>
    )
  }

  if (error && models.length === 0) {
    return (
      <div className="picker-list picker-empty">
        <span>{error}</span>
        <GlassSquircle as="button" radius={12} fill="var(--surface-2)" border={false} className="picker-retry" onClick={onRetryAccount}>
          Retry
        </GlassSquircle>
      </div>
    )
  }

  if (models.length === 0) {
    return (
      <div className="picker-list picker-empty">
        <span>No models available for this account</span>
        <GlassSquircle as="button" radius={12} fill="var(--surface-2)" border={false} className="picker-retry" onClick={onRetryAccount}>
          Refresh
        </GlassSquircle>
      </div>
    )
  }

  const activeAccount = account || 'default'
  const current = value?.driver === provider.driver && (value.account || 'default') === activeAccount ? value : undefined

  return (
    <div className="picker-list" role="listbox" aria-label={`${provider.name} models`}>
      {models.map((m) => {
        const selected = current?.model === m.id
        const effort = selected ? selectedEffort(effortOption(m), current) : undefined
        return (
          <button key={m.id || 'default'} role="option" aria-selected={selected} className="model-row" onClick={() => onPick(m.id)}>
            <ProviderIcon driver={provider.driver} name={provider.name} size={24} />
            <span className="model-row-name">{m.name}</span>
            {effort ? <span className="model-row-effort">{effortLabel(effort)}</span> : null}
            {selected && !effort ? <Check size={14} className="model-row-effort" aria-hidden /> : null}
          </button>
        )
      })}
    </div>
  )
}
