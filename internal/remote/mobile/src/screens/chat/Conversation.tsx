import { useCallback, useEffect, useRef, useState } from 'react'
import { ArrowDown, ChevronDown, MessageCirclePlus, Play } from '../../icons'
import { GlassPill } from '../../ui'
import { VirtualFeed, type VirtualFeedHandle } from '../../feed/VirtualFeed'
import { MediaProvider } from '../../feed/MediaBlock'
import { ModelPicker } from '../../components/modelPicker/ModelPicker'
import Elapsed from '../../components/Elapsed'
import { ChatFrame } from '../../components/chrome/ChatFrame'
import { BAR_FROST } from '../../components/chrome/BarButton'
import { TopBar, TopBarAction, TopBarGroup } from '../../components/chrome/TopBar'
import { ModelSwitch } from '../../components/chrome/ModelSwitch'
import { usageRatio } from '../../components/chrome/usageTone'
import { Composer } from '../../components/composer/Composer'
import { providerIcon } from '../../components/providerIcons'
import { StatusCard } from '../../components/status/StatusCard'
import { HistoryScrubber } from '../../components/scrubber/HistoryScrubber'
import { api } from '../../api'
import { choiceModelName } from '../../format'
import { effectiveChoice, failure, interrupt, isUnreachable, loadOlder, loadProviders, loadThread, refreshSummaries, setChoice, useStore } from '../../store'
import { ChatActions } from './ChatActions'
import { usePreviewFlow } from './usePreviewFlow'

interface ConversationProps {
  threadId: string
  openDrawer: () => void
  go: (id: string | null) => void
}

const EMPTY: never[] = []
const NO_TIMES: Record<string, number> = {}

export function Conversation({ threadId, openDrawer, go }: ConversationProps) {
  const summaries = useStore((s) => s.summaries)
  const summary = summaries.find((t) => t.threadId === threadId)
  const thread = useStore((s) => s.threads[threadId])
  const providers = useStore((s) => s.providers)
  useStore((s) => s.choices[threadId])
  const choice = effectiveChoice(threadId)
  const pcDown = useStore((s) => s.pcDown)
  const [menu, setMenu] = useState(false)
  const [picking, setPicking] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const coordinator = threadId === 'coordinator'
  const preview = usePreviewFlow(coordinator ? null : threadId, summary?.projectCwd || summary?.cwd)
  const [pinned, setPinned] = useState(true)
  const feed = useRef<VirtualFeedHandle | null>(null)
  const onPinnedChange = useCallback((next: boolean) => setPinned(next), [])
  const older = useCallback(() => void loadOlder(threadId), [threadId])
  const jump = () => feed.current?.jump()

  useEffect(() => {
    void loadThread(threadId)
    void loadProviders()
  }, [threadId])

  useEffect(() => {
    const onOpenPreview = (e: Event) => {
      const port = (e as CustomEvent<{ port?: number }>).detail?.port
      if (typeof port === 'number' && port > 0) preview.openPort(port)
    }
    window.addEventListener('orchestrator:open-preview', onOpenPreview)
    return () => window.removeEventListener('orchestrator:open-preview', onOpenPreview)
  }, [preview.openPort])

  const busy = Boolean(thread?.busy)
  const title = coordinator ? 'Orchestrator' : summary?.title || 'Chat'
  const subtitle = summary?.projectName ? `${title} · ${summary.projectName}` : title

  const act = async (fn: () => Promise<unknown>) => {
    setMenu(false)
    setActionError(null)
    try {
      await fn()
      void refreshSummaries()
    } catch (e) {
      setActionError(failure(e))
    }
  }

  const header = (
    <TopBar
      onMenu={openDrawer}
      end={
        <TopBarGroup>
          <TopBarAction icon={Play} label="Run or preview dev server" onClick={preview.open} />
          <span className="topbar-group-divider" aria-hidden />
          <TopBarAction icon={MessageCirclePlus} label="New chat" onClick={() => go(null)} />
        </TopBarGroup>
      }
    >
      <GlassPill
        as="button"
        height={40}
        fill="var(--glass-bar)"
        frost={BAR_FROST}
        className="chat-title-pill"
        onClick={() => setMenu(true)}
        aria-label={`${subtitle}. Chat actions`}
      >
        <span>{title}</span>
        <ChevronDown size={14} strokeWidth={2.25} aria-hidden />
      </GlassPill>
    </TopBar>
  )

  const dock = (
    <Composer
      threadId={threadId}
      placeholder={busy ? 'Queue a message' : coordinator ? 'Describe the work' : 'Message'}
      model={
        <ModelSwitch
          label={choiceModelName(choice, providers)}
          icon={choice?.driver ? providerIcon(choice.driver) : undefined}
          usage={usageRatio(thread?.context)}
          onClick={() => setPicking(true)}
        />
      }
    />
  )

  const floating = (
    <>
      {pinned ? null : (
        <button className="jump chat-jump" aria-label="Jump to latest" onClick={jump}>
          <ArrowDown size={18} aria-hidden />
        </button>
      )}
      <HistoryScrubber chats={summaries} currentId={threadId} onPick={go} />
    </>
  )

  const blocks = thread?.loaded ? thread.blocks : EMPTY
  return (
    <MediaProvider threadId={threadId} blocks={blocks}>
      <div className="screen">
        <ChatFrame
          header={header}
          dock={dock}
          floating={floating}
          list={(insets) => (
            <VirtualFeed
              insetTop={insets.top}
              insetBottom={insets.bottom}
              key={threadId}
              ref={feed}
              threadId={threadId}
              blocks={blocks}
              turnMs={thread?.turnMs ?? NO_TIMES}
            onPinnedChange={onPinnedChange}
            onNearTop={older}
            header={
              <>
        {thread?.error && !thread.loaded && !isUnreachable(thread.error) ? (
          <div className="feed">
            <StatusCard title="Couldn't load chat" action={{ label: 'Retry', onClick: () => void loadThread(threadId, true) }}>
              {thread.error}
            </StatusCard>
          </div>
        ) : null}
        {thread?.loaded && thread.start > 0 ? (
          <button className="older" onClick={older} disabled={thread.loadingOlder}>
            {thread.loadingOlder ? 'Loading…' : 'Earlier messages'}
          </button>
        ) : null}
        {!thread?.loaded && (!thread?.error || isUnreachable(thread.error)) ? <div className="empty">Loading…</div> : null}
        {thread?.loaded && thread.blocks.length === 0 ? (
          <div className="empty">
            <strong>{coordinator ? 'Plan work across agents' : 'Nothing here yet'}</strong>
            {coordinator ? 'Describe the work. The orchestrator splits it up and starts agents.' : 'Send a message to continue.'}
          </div>
        ) : null}
              </>
            }
            footer={
              <>
        {busy ? (
          <div className="feed" style={{ paddingTop: 0 }}>
            {pcDown ? (
              <div
                className="working paused"
                role="status"
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '8px 14px',
                  borderRadius: 16,
                  background: 'rgba(255, 69, 58, 0.1)',
                  border: '1px solid rgba(255, 69, 58, 0.25)',
                  color: 'rgba(255, 255, 255, 0.85)',
                  fontSize: 13,
                }}
              >
                <span
                  style={{
                    width: 7,
                    height: 7,
                    borderRadius: '50%',
                    background: 'var(--danger, #ff453a)',
                  }}
                  aria-hidden
                />
                <span style={{ fontWeight: 500 }}>Connection lost — status paused</span>
                <button
                  type="button"
                  style={{
                    marginLeft: 'auto',
                    padding: '3px 10px',
                    fontSize: 12,
                    fontWeight: 600,
                    borderRadius: 999,
                    border: '1px solid rgba(255, 255, 255, 0.25)',
                    background: 'rgba(255, 255, 255, 0.12)',
                    color: '#fff',
                    cursor: 'pointer',
                  }}
                  onClick={() => void act(() => interrupt(threadId))}
                >
                  Stop agent
                </button>
              </div>
            ) : (
              <div className="working" role="status">
                <span className="dot" aria-hidden />
                <span className="shimmer">
                  {(() => {
                    const running = thread?.subagents?.filter((a) => a.status === 'running').length ?? 0
                    const total = 1 + running
                    return total === 1 ? 'Working' : `${total} agents running`
                  })()}
                </span>
                <Elapsed since={thread?.turnStartedAt} />
              </div>
            )}
          </div>
        ) : null}
        {actionError ? (
          <div className="feed">
            {isUnreachable(actionError) ? null : <StatusCard>{actionError}</StatusCard>}
          </div>
        ) : null}
              </>
            }
          />
        )}
      />

      {picking ? (
        <ModelPicker value={choice} usage={usageRatio(thread?.context)} onChange={(c) => setChoice(threadId, c)} onClose={() => setPicking(false)} />
      ) : null}
      {preview.element}
      {menu ? (
        <ChatActions
          title={subtitle}
          onPreview={preview.open}
          busy={busy}
          coordinator={coordinator}
          live={Boolean(summary?.live)}
          onStop={() => void act(() => interrupt(threadId))}
          onStartOver={() => void act(() => api.newConversation().then(() => loadThread(threadId, true)))}
          onEndAgent={() => void act(() => api.endAgent(threadId))}
          onClose={() => setMenu(false)}
        />
      ) : null}
      </div>
    </MediaProvider>
  )
}
