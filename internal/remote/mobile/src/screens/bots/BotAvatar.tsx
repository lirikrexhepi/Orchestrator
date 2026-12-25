type PixelMascotId = 'cat' | 'blob' | 'star' | 'ghost' | 'crab' | 'owl' | 'sprout' | 'spark'

const PIXEL_MASCOTS: Array<{ id: PixelMascotId; label: string; color: string }> = [
  { id: 'cat', label: 'cat', color: '#8b5cf6' },
  { id: 'blob', label: 'blob', color: '#3b82f6' },
  { id: 'star', label: 'star', color: '#eab308' },
  { id: 'ghost', label: 'ghost', color: '#10b981' },
  { id: 'crab', label: 'crab', color: '#f97316' },
  { id: 'owl', label: 'owl', color: '#ec4899' },
  { id: 'sprout', label: 'sprout', color: '#84cc16' },
  { id: 'spark', label: 'spark', color: '#06b6d4' },
]

function resolveMascotId(icon?: string, fallbackSeed?: string): PixelMascotId {
  const valid = PIXEL_MASCOTS.find((m) => m.id === icon)
  if (valid) return valid.id
  if (icon === 'git') return 'crab'
  if (icon === 'sparkles') return 'star'
  if (icon === 'bot') return 'cat'
  const seed = fallbackSeed || icon || 'cat'
  let hash = 0
  for (let i = 0; i < seed.length; i++) {
    hash = (hash * 31 + seed.charCodeAt(i)) >>> 0
  }
  return PIXEL_MASCOTS[hash % PIXEL_MASCOTS.length].id
}

interface BotAvatarProps {
  icon?: string
  seed?: string
  size?: number
  status?: string
}

export function BotAvatar({ icon, seed, size = 24, status }: BotAvatarProps) {
  const id = resolveMascotId(icon, seed)
  const meta = PIXEL_MASCOTS.find((m) => m.id === id) || PIXEL_MASCOTS[0]
  const fill = meta.color
  const eye = '#ffffff'
  const isSleepy = status === 'paused' || status === 'waiting_quota'

  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 12 12"
      shapeRendering="crispEdges"
      overflow="visible"
      style={{ flexShrink: 0, opacity: status === 'paused' ? 0.5 : 1 }}
      aria-hidden="true"
    >

      {id === 'cat' && (
        <>
          <rect x="2" y="1" width="1" height="2" fill={fill} />
          <rect x="3" y="2" width="1" height="1" fill={fill} />
          <rect x="9" y="1" width="1" height="2" fill={fill} />
          <rect x="8" y="2" width="1" height="1" fill={fill} />
          <rect x="2" y="3" width="8" height="6" fill={fill} />
          <rect x="1" y="4" width="10" height="4" fill={fill} />
          <rect x="3" y="9" width="6" height="1" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3" y="6" width="2" height="1" fill={eye} />
              <rect x="7" y="6" width="2" height="1" fill={eye} />
            </>
          ) : (
            <>
              <rect x="3" y="5" width="1" height="2" fill={eye} />
              <rect x="8" y="5" width="1" height="2" fill={eye} />
            </>
          )}
        </>
      )}

      {id === 'blob' && (
        <>
          <rect x="3" y="2" width="6" height="8" fill={fill} />
          <rect x="2" y="3" width="8" height="6" fill={fill} />
          <rect x="1" y="4" width="10" height="4" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3" y="6" width="2" height="1" fill={eye} />
              <rect x="7" y="6" width="2" height="1" fill={eye} />
            </>
          ) : (
            <>
              <rect x="3" y="5" width="1" height="2" fill={eye} />
              <rect x="7" y="5" width="2" height="1" fill={eye} />
            </>
          )}
        </>
      )}

      {id === 'star' && (
        <>
          <rect x="5" y="1" width="2" height="10" fill={fill} />
          <rect x="4" y="3" width="4" height="6" fill={fill} />
          <rect x="1" y="4" width="10" height="2" fill={fill} />
          <rect x="2" y="5" width="8" height="2" fill={fill} />
          <rect x="3" y="7" width="2" height="3" fill={fill} />
          <rect x="7" y="7" width="2" height="3" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3.5" y="5.5" width="1.5" height="0.8" fill={eye} />
              <rect x="7" y="5.5" width="1.5" height="0.8" fill={eye} />
            </>
          ) : (
            <>
              <rect x="4" y="5" width="1" height="1" fill={eye} />
              <rect x="7" y="5" width="1" height="1" fill={eye} />
            </>
          )}
        </>
      )}

      {id === 'ghost' && (
        <>
          <rect x="3" y="2" width="6" height="7" fill={fill} />
          <rect x="2" y="3" width="8" height="7" fill={fill} />
          <rect x="2" y="10" width="2" height="1" fill={fill} />
          <rect x="5" y="10" width="2" height="1" fill={fill} />
          <rect x="8" y="10" width="2" height="1" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3" y="6" width="2" height="1" fill={eye} />
              <rect x="7" y="6" width="2" height="1" fill={eye} />
            </>
          ) : (
            <>
              <rect x="4" y="5" width="1" height="2" fill={eye} />
              <rect x="7" y="5" width="1" height="2" fill={eye} />
            </>
          )}
        </>
      )}

      {id === 'crab' && (
        <>
          <rect x="2" y="3" width="8" height="5" fill={fill} />
          <rect x="1" y="4" width="10" height="3" fill={fill} />
          <rect x="3" y="8" width="6" height="1" fill={fill} />
          <rect x="2" y="9" width="1" height="1" fill={fill} />
          <rect x="9" y="9" width="1" height="1" fill={fill} />
          <rect x="3" y={isSleepy ? '6' : '5'} width="2" height="1" fill={eye} />
          <rect x="7" y={isSleepy ? '6' : '5'} width="2" height="1" fill={eye} />
        </>
      )}

      {id === 'owl' && (
        <>
          <rect x="2" y="2" width="2" height="2" fill={fill} />
          <rect x="8" y="2" width="2" height="2" fill={fill} />
          <rect x="2" y="3" width="8" height="6" fill={fill} />
          <rect x="3" y="9" width="6" height="1" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3" y="6" width="2" height="1" fill={eye} />
              <rect x="7" y="6" width="2" height="1" fill={eye} />
            </>
          ) : (
            <>
              <rect x="3" y="5" width="2" height="2" fill={eye} />
              <rect x="7" y="5" width="2" height="2" fill={eye} />
              <rect x="4" y="6" width="1" height="1" fill="#0b0b0d" />
              <rect x="7" y="6" width="1" height="1" fill="#0b0b0d" />
            </>
          )}
        </>
      )}

      {id === 'sprout' && (
        <>
          <rect x="5" y="1" width="2" height="2" fill={fill} />
          <rect x="7" y="1" width="2" height="1" fill={fill} />
          <rect x="3" y="3" width="6" height="6" fill={fill} />
          <rect x="2" y="4" width="8" height="4" fill={fill} />
          <rect x="4" y="9" width="4" height="1" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3" y="6" width="2" height="1" fill={eye} />
              <rect x="7" y="6" width="2" height="1" fill={eye} />
            </>
          ) : (
            <>
              <rect x="4" y="5" width="1" height="2" fill={eye} />
              <rect x="7" y="5" width="1" height="2" fill={eye} />
            </>
          )}
        </>
      )}

      {id === 'spark' && (
        <>
          <rect x="5" y="1" width="2" height="10" fill={fill} />
          <rect x="3" y="3" width="6" height="6" fill={fill} />
          <rect x="1" y="5" width="10" height="2" fill={fill} />
          {isSleepy ? (
            <>
              <rect x="3.5" y="5.5" width="1.5" height="0.8" fill={eye} />
              <rect x="7" y="5.5" width="1.5" height="0.8" fill={eye} />
            </>
          ) : (
            <>
              <rect x="4" y="5" width="1" height="1" fill={eye} />
              <rect x="7" y="5" width="1" height="1" fill={eye} />
            </>
          )}
        </>
      )}
    </svg>
  )
}
