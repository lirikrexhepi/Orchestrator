import { useCallback, useState } from 'react'
import type { DevServer } from '../../types'
import { PreviewLauncher, PreviewScreen } from '../Preview'

const lastPreview = new Map<string, DevServer>()

export function usePreviewFlow(threadId: string | null, cwd?: string) {
  const [state, setState] = useState<'pick' | DevServer | null>(null)
  const key = threadId || cwd || ''
  const show = useCallback(
    (server: DevServer) => {
      lastPreview.set(key, server)
      setState(server)
    },
    [key],
  )
  const open = useCallback(() => setState(lastPreview.get(key) ?? 'pick'), [key])
  const openPort = useCallback(
    (port: number) => {
      if (!port || port <= 0) return
      show({ pid: 0, port, name: `localhost:${port}`, kind: 'dev' })
    },
    [show],
  )
  const forget = () => lastPreview.delete(key)
  const element =
    state === 'pick' ? (
      <PreviewLauncher threadId={threadId} cwd={cwd} onClose={() => setState(null)} onOpen={show} />
    ) : state ? (
      <PreviewScreen
        port={state.port}
        name={state.name || 'Dev server'}
        onBack={() => setState(null)}
        onGone={() => {
          forget()
          setState('pick')
        }}
        onStopped={() => {
          forget()
          setState(null)
        }}
      />
    ) : null
  return { open, openPort, element }
}
