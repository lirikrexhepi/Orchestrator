import { useEffect } from 'react'
import { TopBar } from '../../components/chrome/TopBar'
import { PcDownNotice } from '../../components/status/PcDownNotice'
import { replaceRoute } from '../../platform/route'
import { refreshBots, useStore } from '../../store'
import type { BotSummary } from '../../types'
import { BotAvatar } from './BotAvatar'

const DAY = 86_400_000

function listTime(at?: number): string {
  if (!at) return ''
  const midnight = new Date().setHours(0, 0, 0, 0)
  const date = new Date(at)
  if (at >= midnight) return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  if (at >= midnight - DAY) return 'Yesterday'
  if (at >= midnight - 6 * DAY) return date.toLocaleDateString([], { weekday: 'long' })
  return date.toLocaleDateString([], { day: 'numeric', month: 'short' })
}

function preview(bot: BotSummary): string {
  if (bot.status === 'needs_input') return bot.needsYou || 'Needs your answer'
  if (!bot.enabled) return 'Paused'
  if (bot.status === 'running') return 'Working…'
  return bot.lastDid || bot.role || 'Say hello'
}

export function BotsHome({ openDrawer }: { openDrawer: () => void }) {
  const list = useStore((s) => s.bots)

  useEffect(() => {
    void refreshBots()
  }, [])

  const named = (id: string) => list?.bots.find((b) => b.id === id)

  return (
    <div className="screen bots-home">
      <TopBar onMenu={openDrawer} />
      <div className="bots-scroll">
        <h1>Bots</h1>
        {list?.paused ? <p className="bots-note">All bots are paused on your PC.</p> : null}
        {list?.bots.map((bot) => (
          <button key={bot.id} className="bot-row" onClick={() => replaceRoute(`#/b/${encodeURIComponent(bot.id)}`)}>
            <span className="bot-face">
              <BotAvatar icon={bot.icon} seed={bot.id} size={34} status={bot.enabled ? bot.status : 'paused'} />
            </span>
            <span className="bot-row-text">
              <span className="bot-row-top">
                <span className="bot-row-name">{bot.name}</span>
                <span className="bot-row-time">{listTime(bot.lastRunAt)}</span>
              </span>
              <span className="bot-row-bottom">
                <span className="bot-row-preview">{preview(bot)}</span>
                {bot.status === 'needs_input' ? <span className="bot-badge" aria-label="Needs you" /> : null}
              </span>
            </span>
          </button>
        ))}
        {list?.rooms.map((room) => (
          <button key={room.id} className="bot-row" onClick={() => replaceRoute(`#/r/${encodeURIComponent(room.id)}`)}>
            <span className="bot-face bot-face-room">
              {room.members.slice(0, 2).map((id) => (
                <BotAvatar key={id} icon={named(id)?.icon} seed={id} size={20} />
              ))}
            </span>
            <span className="bot-row-text">
              <span className="bot-row-top">
                <span className="bot-row-name">{room.name}</span>
                <span className="bot-row-time">{listTime(room.updatedAt)}</span>
              </span>
              <span className="bot-row-preview">{room.members.map((id) => named(id)?.name).filter(Boolean).join(', ')}</span>
            </span>
          </button>
        ))}
        {list && list.bots.length === 0 ? <p className="bots-note">No bots yet. Make one on your PC and it shows up here.</p> : null}
        {!list ? <p className="bots-note">Loading…</p> : null}
      </div>
      <div className="bots-foot">
        <PcDownNotice placement="dock" />
      </div>
    </div>
  )
}
