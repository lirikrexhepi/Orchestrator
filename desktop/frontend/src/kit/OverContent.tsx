import { createContext, useContext, type ReactNode, type RefObject } from 'react'
import { usePane } from '@lirikrexhepi/liquid-glass/react'

const Over = createContext(false)

export const useSurface = () => (useContext(Over) ? 'frost' : 'lens')

export function useMorphingPane(ref: RefObject<HTMLElement | null>, resting: boolean) {
  const lens = useSurface() === 'lens' && resting
  const live = usePane(ref, lens ? {} : null)
  return lens && live ? '' : 'lg-frost'
}

export function OverContent({ on = true, children }: { on?: boolean; children: ReactNode }) {
  return <Over.Provider value={on}>{children}</Over.Provider>
}
