import { asset } from './asset'

const PRELOAD_SHOTS = [
  'assets/wallpapers/blue-dune.webp',
  'assets/wallpapers/duo-wave.webp',
  'assets/wallpapers/midnight-horizon.webp',
  'assets/shots/desktop-home-dune-2000.webp',
  'assets/shots/desktop-chat-dune-2000.webp',
  'assets/shots/desktop-models-dune-2000.webp',
  'assets/shots/desktop-bots-dune-2000.webp',
  'assets/shots/desktop-devices-dune-2000.webp',
  'assets/shots/mobile-chat-live.webp',
]

export function preloadShots(): void {
  if (typeof window === 'undefined') return
  for (const path of PRELOAD_SHOTS) {
    const img = new Image()
    img.decoding = 'async'
    img.src = asset(path)
  }
}
