import { useMemo } from 'react'
import { useStore } from '../../store'
import { useHiddenChats } from '../../hiddenChats'
import { ModelStack } from '../drawer/ModelStack'
import { relative } from '../../format'
import type { ThreadSummary } from '../../types'

const ROWS = 4

function greeting(): string {
  const hour = new Date().getHours()
  if (hour < 5) return 'Up late'
  if (hour < 12) return 'Good morning'
  if (hour < 18) return 'Good afternoon'
  return 'Good evening'
}

function rank(t: ThreadSummary): number {
  if (t.attention) return 0
  return t.busy ? 1 : 2
}

function status(t: ThreadSummary, pcDown: boolean): { text: string; state?: string } {
  if (t.attention) return { text: t.attention === 'approval' ? 'Needs your OK' : 'Has a question', state: 'attention' }
  if (t.busy) return pcDown ? { text: 'Paused' } : { text: 'Working', state: 'working' }
  return { text: [t.projectName, relative(t.lastActivity)].filter(Boolean).join(' · ') }
}

export function Welcome({ go }: { go: (id: string) => void }) {
  const summaries = useStore((s) => s.summaries)
  const pcDown = useStore((s) => s.pcDown)
  const hidden = useHiddenChats()
  const rows = useMemo(
    () =>
      summaries
        .filter((t) => t.kind !== 'coordinator' && !hidden.has(t.threadId))
        .sort((a, b) => rank(a) - rank(b) || (b.lastActivity ?? 0) - (a.lastActivity ?? 0))
        .slice(0, ROWS),
    [summaries, hidden],
  )
  return (
    <div className="welcome">
      <h1>
        {greeting()}
        <span>What are we building?</span>
      </h1>
      {rows.length > 0 ? (
        <div className="welcome-chats">
          {rows.map((t) => {
            const { text, state } = status(t, pcDown)
            return (
              <button key={t.threadId} className="welcome-chat" onClick={() => go(t.threadId)}>
                <ModelStack drivers={t.drivers?.length ? t.drivers : t.driver ? [t.driver] : []} />
                <span className="dw-chat-text">
                  <span className="welcome-chat-title">{t.title || 'Chat'}</span>
                  <span className="dw-chat-sub" data-state={state}>
                    {text}
                  </span>
                </span>
              </button>
            )
          })}
        </div>
      ) : null}
    </div>
  )
}
