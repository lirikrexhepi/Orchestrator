export const SCRUB = {
  hold: 150,
  slop: 5,
  maxChats: 40,
  step: 60,
  itemHeight: 44,
  pxPerChat: 42,
  overscroll: 0.35,
  idleMs: 110,
  follow: { damping: 1, response: 0.085 },
  settle: { damping: 1, response: 0.18 },
  edgeBand: 56,
  edgeGive: 0.32,
  driftGap: 32,
  maxDrift: 5.5,
  armFraction: 0.12,
  armMin: 44,
  disarmRatio: 0.65,
  lockPull: 18,
  unlockPull: 10,
  flickPull: 26,
  flickVelocity: 240,
  ticks: 9,
  tickMin: 4,
  tickMax: 12,
} as const

export const bell = (d: number, sigma: number) => Math.exp(-(d * d) / (2 * sigma * sigma))

const clamp01 = (v: number) => Math.min(1, Math.max(0, v))

export function softBounds(raw: number, max: number): number {
  if (raw < 0) return raw * SCRUB.edgeGive
  if (raw > max) return max + (raw - max) * SCRUB.edgeGive
  return raw
}

export function driftStarts(y0: number, top: number, bottom: number) {
  return {
    up: Math.min(top + SCRUB.edgeBand, y0 - SCRUB.driftGap),
    down: Math.max(bottom - SCRUB.edgeBand, y0 + SCRUB.driftGap),
  }
}

export function edgeDrift(y: number, up: number, down: number): number {
  const into = y < up ? y - up : y > down ? y - down : 0
  if (into === 0) return 0
  const t = clamp01(Math.abs(into) / SCRUB.edgeBand)
  return Math.sign(into) * SCRUB.maxDrift * t * t
}

export function slotPose(d: number, armness: number, pullProgress = 0) {
  const dist = Math.abs(d)
  const focused = bell(d, 0.35)
  const pull = clamp01(pullProgress)
  const scale = Math.max(0.74, 1 - 0.12 * dist) * (1 + (0.04 * pull + 0.04 * armness) * focused)
  const baseOpacity = dist <= 2 ? 1 - 0.3 * dist : Math.max(0, 0.4 * (1 - (dist - 2) / 0.7))
  const dimOthers = dist > 0.5 ? 1 - 0.38 * clamp01(pull + armness * 0.5) : 1
  const opacity = baseOpacity * dimOthers
  const x = 12 * bell(d, 1.1)
  return { scale, opacity, x, y: d * SCRUB.step }
}

export function tickLength(k: number, active: boolean) {
  const center = (SCRUB.ticks - 1) / 2
  const peak = active ? SCRUB.tickMax + 2 : SCRUB.tickMax
  return SCRUB.tickMin + (peak - SCRUB.tickMin) * bell(k - center, 2)
}
