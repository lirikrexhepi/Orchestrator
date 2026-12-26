export const SHOTS = [
  '/assets/dune.webp',
  '/assets/shots/desktop-home-dune-2000.webp',
  '/assets/shots/desktop-chat-dune-2000.webp',
  '/assets/shots/desktop-git-dune-2000.webp',
  '/assets/shots/desktop-models-dune-2000.webp',
  '/assets/shots/desktop-bots-dune-2000.webp',
  '/assets/shots/desktop-devices-dune-2000.webp',
  '/assets/shots/mobile-chat-live.webp',
] as const

export function preloadShots(): void {
  for (const src of SHOTS) {
    const img = new Image()
    img.decoding = 'async'
    img.src = src
    if (typeof img.decode === 'function') {
      img.decode().catch(() => {})
    }
  }
}
