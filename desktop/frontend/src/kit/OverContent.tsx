import { createContext, useContext, type ReactNode, type RefObject } from 'react'
import { usePane } from '@lirikrexhepi/liquid-glass/react'
import { useTheme } from '../themes'
import { DARK_GLASS } from './material'

const Over = createContext(false)

export const useSurface = () => (useContext(Over) ? 'frost' : 'lens')

export function useTone() {
  const id = useTheme().currentTheme.id
  return id === 'light' || id === 'white' ? undefined : DARK_GLASS
}

export function useMorphingPane(ref: RefObject<HTMLElement | null>, resting: boolean) {
  const lens = useSurface() === 'lens' && resting
  const tone = useTone()
  const live = usePane(ref, lens ? { tone } : null)
  return lens && live ? '' : 'lg-frost'
}

export function OverContent({ on = true, children }: { on?: boolean; children: ReactNode }) {
  return <Over.Provider value={on}>{children}</Over.Provider>
}
