import { useCallback, useEffect, useState } from 'react'
import { api, getToken } from './api'
import { setPresence, startSync } from './store'
import { resyncPush } from './push'
import AuthScreen from './screens/Auth'
import Drawer from './screens/Drawer'
import Chat from './screens/Chat'
import { BotsHome } from './screens/bots/BotsHome'
import { BotConversation } from './screens/bots/BotConversation'
import ProjectScreen from './screens/Project'
import { useDrawer } from './screens/shell/useDrawer'
import { PcDownNotice } from './components/status/PcDownNotice'
import { setChromeSurface } from './theme'
import { replaceRoute } from './platform/route'

/** #/t/<threadId> opens a conversation; anything else is a new chat. */
function routeFromHash(): string | null {
  const m = window.location.hash.match(/^#\/t\/(.+)$/)
  return m ? decodeURIComponent(m[1]) : null
}

/** #/p/<path> opens a project's files and changes. */
function projectFromHash(): string | null {
  const m = window.location.hash.match(/^#\/p\/(.+)$/)
  return m ? decodeURIComponent(m[1]) : null
}

type BotRoute = { bot: string } | { room: string } | 'list'

function botFromHash(): BotRoute | null {
  const m = window.location.hash.match(/^#\/(b|r)(?:\/(.+))?$/)
  if (!m) return null
  if (!m[2]) return 'list'
  const id = decodeURIComponent(m[2])
  return m[1] === 'r' ? { room: id } : { bot: id }
}

export default function App() {
  const [authenticated, setAuthenticated] = useState<boolean | null | 'offline'>(() => (getToken() ? true : null))
  const [threadId, setThreadId] = useState<string | null>(routeFromHash())
  const [project, setProject] = useState<string | null>(projectFromHash())
  const [bots, setBots] = useState<BotRoute | null>(botFromHash())

  const probe = useCallback(() => {
    const token = getToken()
    return api
      .status()
      .then((s) => setAuthenticated(s.authenticated !== false))
      .catch((e) => {
        const status = e && typeof e === 'object' && 'status' in e ? (e as { status: number }).status : 0
        setAuthenticated(status === 401 || status === 403 || !token ? false : 'offline')
      })
  }, [])

  const checkAuth = useCallback(() => {
    setAuthenticated(null)
    void probe()
  }, [probe])

  useEffect(() => {
    void probe()
  }, [probe])

  useEffect(() => {
    if (authenticated !== 'offline') return
    const retry = () => void probe()
    const timer = window.setInterval(retry, 3000)
    const onVisible = () => {
      if (document.visibilityState === 'visible') retry()
    }
    window.addEventListener('online', retry)
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      window.clearInterval(timer)
      window.removeEventListener('online', retry)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [authenticated, probe])

  useEffect(() => {
    if (!authenticated) return
    startSync()
    if (authenticated === true) void resyncPush()
  }, [authenticated])

  useEffect(() => {
    setPresence(project || bots ? null : threadId)
  }, [threadId, project, bots])

  useEffect(() => {
    if (!('serviceWorker' in navigator)) return
    const onMessage = (event: MessageEvent) => {
      const data = event.data as { type?: string; url?: string } | null
      if (data?.type !== 'open' || !data.url) return
      const target = new URL(data.url, window.location.origin)
      replaceRoute(target.hash)
    }
    navigator.serviceWorker.addEventListener('message', onMessage)
    return () => navigator.serviceWorker.removeEventListener('message', onMessage)
  }, [])

  useEffect(() => {
    const onHash = () => {
      setThreadId(routeFromHash())
      setProject(projectFromHash())
      setBots(botFromHash())
    }
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  if (authenticated === null) return <div className="screen" />
  if (authenticated === false) return <AuthScreen onDone={checkAuth} />
  return <Shell threadId={threadId} project={project} bots={bots} />
}

function Shell({ threadId, project, bots }: { threadId: string | null; project: string | null; bots: BotRoute | null }) {
  const { shell, open, covered, setOpen, handlers } = useDrawer()

  useEffect(() => {
    setChromeSurface(covered ? 'drawer' : 'chat')
    return () => setChromeSurface('chat')
  }, [covered])

  const go = useCallback(
    (id: string | null) => {
      replaceRoute(id ? `#/t/${encodeURIComponent(id)}` : '#/new')
      setOpen(false)
    },
    [setOpen],
  )
  const openProject = useCallback(
    (path: string) => {
      replaceRoute(`#/p/${encodeURIComponent(path)}`)
      setOpen(false)
    },
    [setOpen],
  )

  const openBots = useCallback(() => {
    replaceRoute('#/b')
    setOpen(false)
  }, [setOpen])

  return (
    <div className="shell" ref={shell} {...handlers}>
      <nav className="drawer" aria-hidden={!open} {...({ inert: open ? undefined : '' } as object)} aria-label="Chats">
        <Drawer current={project || bots ? null : threadId} project={project} bots={Boolean(bots)} go={go} openProject={openProject} openBots={openBots} />
      </nav>
      <main className="main">
        {project ? (
          <ProjectScreen key={project} path={project} openDrawer={() => setOpen(true)} />
        ) : bots === 'list' ? (
          <BotsHome openDrawer={() => setOpen(true)} />
        ) : bots ? (
          <BotConversation key={'bot' in bots ? bots.bot : bots.room} target={bots} />
        ) : (
          <Chat key={threadId ?? 'new'} threadId={threadId} openDrawer={() => setOpen(true)} go={go} />
        )}
        {project ? <PcDownNotice /> : null}
        {covered ? <div className="main-cover" role="button" aria-label="Close menu" onClick={() => setOpen(false)} /> : null}
      </main>
    </div>
  )
}
