import { Fragment, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ChevronLeft, Play, Square } from '../../icons'
import { GlassPill } from '../../ui'
import { api, type BotTarget } from '../../api'
import { ChatFrame } from '../../components/chrome/ChatFrame'
import { BAR_FROST } from '../../components/chrome/BarButton'
import { TopBar } from '../../components/chrome/TopBar'
import { Composer } from '../../components/composer/Composer'
import Markdown from '../../components/Markdown'
import { Sheet, SheetList, SheetRow } from '../../components/sheet'
import { StatusCard } from '../../components/status/StatusCard'
import { basename } from '../../format'
import { replaceRoute } from '../../platform/route'
import { failure, isUnreachable, refreshBots, useStore } from '../../store'
import type { BotChat, BotLine, FileRef } from '../../types'
import { BotAskCard } from './BotAskCard'
import { BotAvatar } from './BotAvatar'

const GAP = 15 * 60 * 1000
const NEAR_BOTTOM = 80
const chats = new Map<string, BotChat>()

function stamp(at: number): string {
  const date = new Date(at)
  const time = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  const midnight = new Date().setHours(0, 0, 0, 0)
  if (at >= midnight) return `Today ${time}`
  if (at >= midnight - 86_400_000) return `Yesterday ${time}`
  return `${date.toLocaleDateString([], { day: 'numeric', month: 'short' })} ${time}`
}

export function BotConversation({ target }: { target: BotTarget }) {
  const room = 'room' in target
  const id = room ? target.room : target.bot
  const list = useStore((s) => s.bots)
  const tick = useStore((s) => s.botsTick)
  const [chat, setChat] = useState<BotChat | null>(() => chats.get(id) ?? null)
  const [sent, setSent] = useState<BotLine[]>([])
  const [error, setError] = useState<string | null>(null)
  const [menu, setMenu] = useState(false)
  const scroller = useRef<HTMLDivElement | null>(null)
  const pinned = useRef(true)
  const loading = useRef(false)
  const again = useRef(false)

  const load = useCallback(async () => {
    if (loading.current) {
      again.current = true
      return
    }
    loading.current = true
    try {
      do {
        again.current = false
        const next = await api.botChat(room ? { room: id } : { bot: id })
        chats.set(id, next)
        setChat(next)
        setSent((lines) => lines.filter((l) => !next.lines.some((n) => n.from === 'me' && n.text === l.text && n.at >= l.at - 60_000)))
        setError(null)
      } while (again.current)
    } catch (e) {
      setError(failure(e))
    } finally {
      loading.current = false
    }
  }, [id, room])

  useEffect(() => {
    void load()
  }, [load, tick])

  useEffect(() => {
    if (!list) void refreshBots()
  }, [list])

  const lines = [...(chat?.lines ?? []), ...sent]
  const working = chat?.working ?? []

  useLayoutEffect(() => {
    const el = scroller.current
    if (el && pinned.current) el.scrollTop = el.scrollHeight
  })

  const bot = room ? undefined : list?.bots.find((b) => b.id === id)
  const group = room ? list?.rooms.find((r) => r.id === id) : undefined
  const named = (botId?: string) => list?.bots.find((b) => b.id === botId)
  const name = bot?.name ?? group?.name ?? ''

  const act = async (fn: () => Promise<unknown>) => {
    setError(null)
    try {
      await fn()
      await Promise.all([load(), refreshBots()])
      return true
    } catch (e) {
      setError(failure(e))
      return false
    }
  }

  const send = async (text: string, files: FileRef[]) => {
    const line: BotLine = { id: `sent-${Date.now()}`, from: 'me', text, files, at: Date.now(), pending: true }
    pinned.current = true
    setSent((l) => [...l, line])
    const ok = await act(() => api.botAction('send', { ...target, text, files }))
    if (!ok) setSent((l) => l.filter((x) => x.id !== line.id))
    return ok
  }

  const stop = () => void act(() => api.botAction('stop', target))

  const header = (
    <TopBar onMenu={() => replaceRoute('#/b')} menuIcon={ChevronLeft} menuLabel="All bots">
      <GlassPill
        as="button"
        height={40}
        fill="var(--glass-bar)"
        frost={BAR_FROST}
        className="bot-title-pill"
        onClick={() => setMenu(true)}
        disabled={room && working.length === 0}
        aria-label={`${name}. Options`}
      >
        {bot ? <BotAvatar icon={bot.icon} seed={bot.id} size={24} status={bot.enabled ? bot.status : 'paused'} /> : null}
        <span>{name}</span>
      </GlassPill>
    </TopBar>
  )

  return (
    <div className="screen bot-chat">
      <ChatFrame
        ref={scroller}
        header={header}
        onScroll={(e) => {
          const el = e.currentTarget
          pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < NEAR_BOTTOM
        }}
        dock={
          <Composer
            placeholder={bot && !bot.enabled ? `${name} is paused` : `Message ${name}`}
            onCreate={send}
            onStop={working.length > 0 ? stop : undefined}
          />
        }
      >
        <div className="bot-lines">
          {!chat && !error ? <div className="bots-note">Loading…</div> : null}
          {chat && lines.length === 0 ? (
            <div className="bot-hello">
              {bot ? <BotAvatar icon={bot.icon} seed={bot.id} size={72} /> : null}
              <strong>{name}</strong>
              {bot?.role ? <span>{bot.role}</span> : null}
            </div>
          ) : null}
          {lines.map((line, i) => {
            const prev = lines[i - 1]
            const next = lines[i + 1]
            const gap = !prev || line.at - prev.at > GAP
            const starts = gap || prev.from !== line.from || prev.botId !== line.botId
            const ends = !next || next.from !== line.from || next.botId !== line.botId || next.at - line.at > GAP
            return (
              <Fragment key={line.id}>
                {gap ? <div className="bot-stamp">{stamp(line.at)}</div> : null}
                {room && line.from === 'bot' && starts ? <div className="bot-sender">{named(line.botId)?.name}</div> : null}
                {line.from === 'note' || line.from === 'error' ? (
                  <div className="bot-note" data-from={line.from}>
                    {line.text}
                  </div>
                ) : (
                  <div className="bot-line" data-from={line.from} data-starts={starts} data-ends={ends} data-pending={line.pending}>
                    {line.from === 'me' ? line.text : <Markdown content={line.text} />}
                    {line.files?.map((f) => (
                      <span key={f.path} className="bot-file">
                        {f.name || basename(f.path)}
                      </span>
                    ))}
                  </div>
                )}
              </Fragment>
            )
          })}
          {chat?.asks.map((ask) => <BotAskCard key={ask.requestId} ask={ask} onDone={() => void load()} />)}
          {working.length > 0 ? (
            <div className="bot-typing" role="status" aria-label={`${working.map((w) => named(w)?.name ?? name).join(', ')} working`}>
              <span className="bot-dots" aria-hidden>
                <i />
                <i />
                <i />
              </span>
              {chat?.step ? <span className="bot-step">{chat.step}</span> : null}
            </div>
          ) : null}
          {error && !isUnreachable(error) ? <StatusCard>{error}</StatusCard> : null}
        </div>
      </ChatFrame>
      {menu ? (
        <Sheet title={name} onClose={() => setMenu(false)}>
          {(dismiss) => (
            <SheetList>
              {working.length > 0 ? <SheetRow icon={Square} label="Stop working" onClick={() => dismiss(stop)} /> : null}
              {bot ? (
                <SheetRow
                  icon={bot.enabled ? Square : Play}
                  label={bot.enabled ? 'Pause this bot' : 'Resume this bot'}
                  onClick={() => dismiss(() => void act(() => api.botAction('enabled', { bot: id, enabled: !bot.enabled })))}
                />
              ) : null}
            </SheetList>
          )}
        </Sheet>
      ) : null}
    </div>
  )
}
