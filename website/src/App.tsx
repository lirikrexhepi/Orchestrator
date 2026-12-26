import { useEffect } from 'react'
import { MotionConfig } from 'motion/react'
import { useLatestRelease } from './lib/release'
import { preloadShots } from './lib/preload'
import { Header } from './components/Header'
import { HeroSection } from './components/HeroSection'
import { MultiAgentSection } from './components/MultiAgentSection'
import { WorkspaceSection } from './components/WorkspaceSection'
import { BotsSection } from './components/BotsSection'
import { MeshSection } from './components/MeshSection'
import { FooterSection } from './components/FooterSection'

export default function App() {
  const release = useLatestRelease()

  useEffect(() => {
    preloadShots()
  }, [])

  return (
    <MotionConfig reducedMotion="user">
      <div className="min-h-screen bg-white text-[#111113]">
        <Header release={release} />
        <main>
          <HeroSection release={release} />
          <MultiAgentSection />
          <WorkspaceSection />
          <BotsSection />
          <MeshSection />
        </main>
        <FooterSection release={release} />
      </div>
    </MotionConfig>
  )
}
