import { useState } from 'react'
import { MessageCircleQuestion, ShieldCheck } from '../../icons'
import { api } from '../../api'
import { failure } from '../../store'
import { AskCard } from '../../feed/ask/AskCard'
import { AskButton, AskOption } from '../../feed/ask/AskButton'
import type { BotAsk } from '../../types'

export function BotAskCard({ ask, onDone }: { ask: BotAsk; onDone: () => void }) {
  const [custom, setCustom] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const respond = async (decision: 'allow' | 'deny', answers: string[] = []) => {
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      await api.botAction('respond', { runId: ask.runId, requestId: ask.requestId, decision, answers })
      onDone()
    } catch (e) {
      setError(failure(e))
      setBusy(false)
    }
  }

  if (ask.kind === 'question') {
    const options = ask.options?.length ? ask.options : ['Yes', 'No']
    return (
      <AskCard icon={MessageCircleQuestion} label="Question">
        <div className="ask-card-title">{ask.title}</div>
        {ask.detail ? <div className="bots-ask-detail">{ask.detail}</div> : null}
        <div className="ask-group">
          {options.map((option) => (
            <AskOption key={option} selected={false} onSelect={() => void respond('allow', [option])}>
              {option}
            </AskOption>
          ))}
          <AskOption as="div" selected={false} onSelect={() => undefined}>
            <input className="ask-input" value={custom} onChange={(e) => setCustom(e.target.value)} placeholder="Your own answer" aria-label="Your own answer" />
          </AskOption>
        </div>
        {custom.trim() ? (
          <div className="ask-card-actions">
            <AskButton tone="primary" grow disabled={busy} onClick={() => void respond('allow', [custom.trim()])}>
              Send
            </AskButton>
          </div>
        ) : null}
        {error ? <div className="ask-card-error">{error}</div> : null}
      </AskCard>
    )
  }

  return (
    <AskCard icon={ShieldCheck} label="Permission">
      <div className="ask-card-title">{ask.title}</div>
      {ask.command || ask.detail ? <pre className="ask-card-detail">{ask.command || ask.detail}</pre> : null}
      <div className="ask-card-actions">
        <AskButton grow tone="danger" disabled={busy} onClick={() => void respond('deny')}>
          Deny
        </AskButton>
        <AskButton grow tone="primary" disabled={busy} onClick={() => void respond('allow')}>
          Allow
        </AskButton>
      </div>
      {error ? <div className="ask-card-error">{error}</div> : null}
    </AskCard>
  )
}
