import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { createPortal } from 'react-dom'
import { mediaUrl } from '../api'
import { Download, Loader2, MaterialIcon, Play, RotateCw, X } from '../icons'
import {
  canInlineBlob,
  downloadMediaItem,
  fetchMediaBlobUrl,
  formatMediaSize,
  getCachedMediaBlobUrl,
  isVideoMedia,
  normalizePathKey,
  pathBasename,
} from './mediaUtils'
import type { AgentStreamBlock, MediaItemData } from './types'

interface MediaEntry {
  item: MediaItemData
  caption?: string
}

interface MediaContextValue {
  threadId: string
  findMedia: (rawPath: string) => MediaEntry | undefined
  openMedia: (item: MediaItemData, caption?: string) => void
}

const MediaContext = createContext<MediaContextValue | null>(null)

export function useMediaContext(): MediaContextValue | null {
  return useContext(MediaContext)
}

function useResolvedMediaSrc(threadId: string, item: MediaItemData, autoLoad: boolean) {
  const directUrl = useMemo(() => mediaUrl(threadId, item.id, false), [threadId, item.id])
  const inlineBlob = canInlineBlob(item)
  const video = isVideoMedia(item)
  const mime = item.mimeType || (video ? 'video/mp4' : undefined)

  const [attempt, setAttempt] = useState(0)
  const [blobUrl, setBlobUrl] = useState<string | null>(() => getCachedMediaBlobUrl(directUrl) ?? null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [preferBlobFallback, setPreferBlobFallback] = useState(false)

  const shouldFetchBlob = autoLoad && (inlineBlob || preferBlobFallback)

  useEffect(() => {
    setError(null)
    if (!shouldFetchBlob) {
      setLoading(false)
      return
    }
    const cached = getCachedMediaBlobUrl(directUrl)
    if (cached) {
      setBlobUrl(cached)
      setLoading(false)
      return
    }
    let cancelled = false
    setLoading(true)
    fetchMediaBlobUrl(directUrl, mime)
      .then((resolved) => {
        if (cancelled) return
        setBlobUrl(resolved)
        setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : 'Unable to load media')
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [directUrl, mime, shouldFetchBlob, attempt])

  const retry = useCallback(() => {
    setError(null)
    setPreferBlobFallback(false)
    setAttempt((n) => n + 1)
  }, [])

  const onPlaybackError = useCallback(() => {
    if (!shouldFetchBlob && !preferBlobFallback && inlineBlob) {
      setPreferBlobFallback(true)
      return
    }
    setError('Playback unavailable on this connection')
  }, [shouldFetchBlob, preferBlobFallback, inlineBlob])

  const src = shouldFetchBlob ? blobUrl : autoLoad ? directUrl : null

  return { src, blobUrl, loading, error, retry, onPlaybackError, directUrl }
}

const MediaViewerModal: React.FC<{
  threadId: string
  item: MediaItemData
  caption?: string
  onClose: () => void
}> = ({ threadId, item, caption, onClose }) => {
  const video = isVideoMedia(item)
  const { src, blobUrl, loading, error, retry, onPlaybackError } = useResolvedMediaSrc(threadId, item, true)
  const [downloading, setDownloading] = useState(false)
  const size = formatMediaSize(item.size)

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        onClose()
      }
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [onClose])

  const handleDownload = async () => {
    setDownloading(true)
    try {
      await downloadMediaItem(threadId, item, blobUrl)
    } finally {
      setDownloading(false)
    }
  }

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label={item.name}
      className="media-modal"
      onClick={onClose}
    >
      <div className="media-modal-top" onClick={(e) => e.stopPropagation()}>
        <div className="media-modal-info">
          <span className="media-modal-name">{caption || item.name}</span>
          {(caption || size) && (
            <span className="media-modal-sub">
              {caption ? item.name : ''}
              {caption && size ? ' · ' : ''}
              {size}
            </span>
          )}
        </div>
        <div className="media-modal-actions">
          <button
            type="button"
            className="media-modal-btn"
            onClick={() => void handleDownload()}
            disabled={downloading}
            aria-label={`Download ${item.name}`}
          >
            {downloading ? <Loader2 size={16} className="spin" aria-hidden /> : <Download size={16} aria-hidden />}
            <span>Download</span>
          </button>
          <button
            type="button"
            className="media-modal-btn icon"
            onClick={onClose}
            aria-label="Close preview"
          >
            <X size={20} aria-hidden />
          </button>
        </div>
      </div>

      <div className="media-modal-stage" onClick={(e) => e.stopPropagation()}>
        {loading && !src ? (
          <div className="media-state">
            <Loader2 size={20} className="spin" aria-hidden />
            <span>Loading {video ? 'video' : 'image'}…</span>
          </div>
        ) : error ? (
          <div className="media-state">
            <span>{error}</span>
            <div className="media-state-actions">
              <button type="button" className="media-action" onClick={retry}>
                <RotateCw size={14} aria-hidden />
                <span>Retry</span>
              </button>
              <button type="button" className="media-action" onClick={() => void handleDownload()}>
                <Download size={14} aria-hidden />
                <span>Download</span>
              </button>
            </div>
          </div>
        ) : video && src ? (
          <video
            src={src}
            controls
            playsInline
            autoPlay
            preload="metadata"
            onError={onPlaybackError}
            className="media-modal-video"
          />
        ) : src ? (
          <img
            src={src}
            alt={caption || item.name}
            draggable={false}
            onError={onPlaybackError}
            className="media-modal-image"
          />
        ) : null}
      </div>
    </div>,
    document.body,
  )
}

export function MediaProvider({
  threadId,
  blocks,
  children,
}: {
  threadId: string
  blocks: AgentStreamBlock[]
  children: React.ReactNode
}) {
  const [viewer, setViewer] = useState<MediaEntry | null>(null)

  const index = useMemo(() => {
    const byPath = new Map<string, MediaEntry>()
    const byBase = new Map<string, MediaEntry | null>()
    for (const block of blocks) {
      if (block.type !== 'media') continue
      for (const item of block.items) {
        const entry: MediaEntry = { item, caption: block.caption }
        const pKey = normalizePathKey(item.path)
        if (pKey) byPath.set(pKey, entry)
        const base = pathBasename(item.name || item.path)
        if (base) {
          if (byBase.has(base)) byBase.set(base, null)
          else byBase.set(base, entry)
        }
      }
    }
    return { byPath, byBase }
  }, [blocks])

  const findMedia = useCallback(
    (rawPath: string): MediaEntry | undefined => {
      const pKey = normalizePathKey(rawPath)
      if (!pKey) return undefined
      const exact = index.byPath.get(pKey)
      if (exact) return exact
      const base = pathBasename(rawPath)
      if (base) {
        return index.byBase.get(base) ?? undefined
      }
      return undefined
    },
    [index],
  )

  const openMedia = useCallback((item: MediaItemData, caption?: string) => {
    setViewer({ item, caption })
  }, [])

  const value = useMemo<MediaContextValue>(
    () => ({ threadId, findMedia, openMedia }),
    [threadId, findMedia, openMedia],
  )

  return (
    <MediaContext.Provider value={value}>
      {children}
      {viewer ? (
        <MediaViewerModal
          threadId={threadId}
          item={viewer.item}
          caption={viewer.caption}
          onClose={() => setViewer(null)}
        />
      ) : null}
    </MediaContext.Provider>
  )
}

const VideoItemView = React.memo(function VideoItemView({
  threadId,
  item,
  caption,
}: {
  threadId: string
  item: MediaItemData
  caption?: string
}) {
  const mediaCtx = useMediaContext()
  const { src, blobUrl, loading, error, retry, onPlaybackError } = useResolvedMediaSrc(threadId, item, true)
  const [downloading, setDownloading] = useState(false)
  const size = formatMediaSize(item.size)

  const handleDownload = async () => {
    setDownloading(true)
    try {
      await downloadMediaItem(threadId, item, blobUrl)
    } finally {
      setDownloading(false)
    }
  }

  return (
    <div className="media-video-item">
      <div className="media-video-stage">
        {src ? (
          <video
            src={src}
            controls
            playsInline
            preload="metadata"
            aria-label={caption || item.name}
            onError={onPlaybackError}
            className="media-video"
          />
        ) : error ? (
          <div className="media-placeholder">
            <Play size={18} aria-hidden />
            <span className="media-placeholder-text">{error}</span>
            <button type="button" className="media-action" onClick={retry}>
              <RotateCw size={13} aria-hidden />
              <span>Retry</span>
            </button>
          </div>
        ) : (
          <div className="media-placeholder">
            <Loader2 size={16} className="spin" aria-hidden />
            <span className="media-placeholder-text">{loading ? 'Loading video…' : item.name}</span>
          </div>
        )}
      </div>

      <div className="media-meta">
        <button
          type="button"
          className="media-name-btn"
          title={item.path}
          onClick={() => mediaCtx?.openMedia(item, caption)}
        >
          <span className="media-name">{item.name}</span>
          {size ? <span className="media-size">{size}</span> : null}
        </button>
        <button
          type="button"
          className="media-action"
          onClick={() => void handleDownload()}
          disabled={downloading}
          aria-label={`Download ${item.name}`}
        >
          {downloading ? <Loader2 size={13} className="spin" aria-hidden /> : <Download size={13} aria-hidden />}
          <span>Download</span>
        </button>
      </div>
    </div>
  )
})

const ImageItemView = React.memo(function ImageItemView({
  threadId,
  item,
  caption,
}: {
  threadId: string
  item: MediaItemData
  caption?: string
}) {
  const mediaCtx = useMediaContext()
  const { src, loading, error, retry, onPlaybackError } = useResolvedMediaSrc(threadId, item, true)
  const size = formatMediaSize(item.size)

  if (error) {
    return (
      <div className="media-fallback" title={item.path}>
        <MaterialIcon name="image" size={14} aria-hidden />
        <span className="media-name">{item.name}</span>
        {size ? <span className="media-size">{size}</span> : null}
        <button type="button" className="media-action" onClick={retry}>
          Retry
        </button>
      </div>
    )
  }

  if (!src) {
    return (
      <div className="media-fallback">
        {loading ? <Loader2 size={13} className="spin" aria-hidden /> : <MaterialIcon name="image" size={14} aria-hidden />}
        <span className="media-name">{item.name}</span>
      </div>
    )
  }

  return (
    <button
      type="button"
      className="media-image-btn"
      onClick={() => mediaCtx?.openMedia(item, caption)}
      title={item.name}
    >
      <img
        src={src}
        alt={caption || item.name}
        loading="lazy"
        draggable={false}
        onError={onPlaybackError}
        className="media-image"
      />
    </button>
  )
})

export const MediaBlock = React.memo(function MediaBlock({
  threadId,
  items,
  caption,
}: {
  threadId: string
  items: MediaItemData[]
  caption?: string
}) {
  return (
    <div className="media-block">
      <div className="media-list">
        {items.map((item) =>
          isVideoMedia(item) ? (
            <VideoItemView key={item.id} threadId={threadId} item={item} caption={caption} />
          ) : (
            <ImageItemView key={item.id} threadId={threadId} item={item} caption={caption} />
          ),
        )}
      </div>
      {caption ? <div className="media-caption">{caption}</div> : null}
    </div>
  )
})
