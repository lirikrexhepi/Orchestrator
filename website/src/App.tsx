import { useEffect } from 'react'
import { MotionConfig } from 'motion/react'
import { useLatestRelease } from './lib/release'
import { preloadShots } from './lib/preload'
import { Header } from './components/Header'
import { HeroSection } from './components/HeroSection'
import { WorkflowSection } from './components/WorkflowSection'
import { MeshSection } from './components/MeshSection'
import { CraftSection } from './components/CraftSection'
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
          <WorkflowSection />
          <MeshSection />
          <CraftSection />
        </main>
        <FooterSection release={release} />
      </div>
    </MotionConfig>
  )
}
