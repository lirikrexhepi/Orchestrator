import { mediaUrl } from '../api'
import type { MediaItemData } from './types'

/**
 * Videos up to this size are fetched once into an in-memory Blob URL with a
 * simple CORS GET (no Range preflight). This guarantees inline playback,
 * seeking, and reliable cross-origin downloads on iOS Safari, Android Chrome,
 * and remote laptops even when connected to an older desktop host that does
 * not yet return Accept-Ranges / 206 Partial Content.
 */
export const MAX_INLINE_BLOB_BYTES = 25 * 1024 * 1024

const MAX_CACHE_ENTRIES = 16
const blobUrlCache = new Map<string, string>()
const inflightCache = new Map<string, Promise<string>>()

export function isVideoMedia(item: { kind?: string; mimeType?: string; name?: string }): boolean {
  if (item.kind === 'video') return true
  if (item.mimeType && item.mimeType.toLowerCase().startsWith('video/')) return true
  return /\.(?:mp4|webm|mov|m4v)$/i.test(item.name || '')
}

export function isMediaFilePath(raw: string): boolean {
  return /\.(?:mp4|webm|mov|m4v|png|jpe?g|webp|gif)$/i.test(raw.trim())
}

export function formatMediaSize(bytes: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

export function isFileUrl(href: string | undefined): boolean {
  return Boolean(href && /^file:\/\//i.test(href.trim()))
}

export function parseFileUrlPath(href: string): string {
  let raw = href.trim()
  if (/^file:\/\//i.test(raw)) {
    raw = raw.slice('file://'.length)
  }
  const hashIdx = raw.indexOf('#')
  if (hashIdx >= 0) raw = raw.slice(0, hashIdx)
  const qIdx = raw.indexOf('?')
  if (qIdx >= 0) raw = raw.slice(0, qIdx)
  try {
    raw = decodeURIComponent(raw)
  } catch {
    // Keep undecoded string if malformed escape sequence.
  }
  if (/^\/[a-zA-Z]:/.test(raw)) {
    raw = raw.slice(1)
  }
  return raw
}

export function normalizePathKey(raw: string): string {
  let s = raw.trim()
  if (/^file:\/\//i.test(s)) {
    s = parseFileUrlPath(s)
  }
  s = s.replace(/\\/g, '/').replace(/\/+$/, '')
  if (/^\/[a-zA-Z]:/.test(s)) {
    s = s.slice(1)
  }
  return s.toLowerCase()
}

export function pathBasename(raw: string): string {
  const normalized = normalizePathKey(raw)
  const idx = normalized.lastIndexOf('/')
  return idx >= 0 ? normalized.slice(idx + 1) : normalized
}

export function canInlineBlob(item: { size?: number }): boolean {
  return !item.size || item.size <= MAX_INLINE_BLOB_BYTES
}

function cacheBlobUrl(key: string, objectUrl: string) {
  if (blobUrlCache.has(key)) {
    const prev = blobUrlCache.get(key)!
    if (prev !== objectUrl) URL.revokeObjectURL(prev)
    blobUrlCache.delete(key)
  }
  blobUrlCache.set(key, objectUrl)
  while (blobUrlCache.size > MAX_CACHE_ENTRIES) {
    const oldestKey = blobUrlCache.keys().next().value
    if (!oldestKey) break
    const oldestUrl = blobUrlCache.get(oldestKey)
    blobUrlCache.delete(oldestKey)
    if (oldestUrl) URL.revokeObjectURL(oldestUrl)
  }
}

export function getCachedMediaBlobUrl(url: string): string | undefined {
  return blobUrlCache.get(url)
}

export async function fetchMediaBlobUrl(url: string, fallbackMime?: string): Promise<string> {
  const cached = blobUrlCache.get(url)
  if (cached) return cached

  const existing = inflightCache.get(url)
  if (existing) return existing

  const promise = (async () => {
    const res = await fetch(url, { credentials: 'same-origin' })
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`)
    }
    const headerMime = (res.headers.get('Content-Type') || '').split(';')[0].trim()
    const mime =
      headerMime && headerMime !== 'application/octet-stream'
        ? headerMime
        : fallbackMime || headerMime || 'application/octet-stream'
    const buf = await res.arrayBuffer()
    const blob = new Blob([buf], { type: mime })
    const objectUrl = URL.createObjectURL(blob)
    cacheBlobUrl(url, objectUrl)
    return objectUrl
  })()

  inflightCache.set(url, promise)
  try {
    return await promise
  } finally {
    inflightCache.delete(url)
  }
}

function triggerAnchorDownload(href: string, filename: string, openInNewTab = false) {
  const a = document.createElement('a')
  a.href = href
  a.download = filename
  a.rel = 'noopener noreferrer'
  if (openInNewTab) a.target = '_blank'
  a.style.display = 'none'
  document.body.appendChild(a)
  a.click()
  window.setTimeout(() => {
    document.body.removeChild(a)
  }, 100)
}

export async function downloadMediaItem(
  threadId: string,
  item: MediaItemData,
  cachedBlobUrl?: string | null,
): Promise<void> {
  const filename = item.name || pathBasename(item.path) || 'media'
  if (cachedBlobUrl) {
    triggerAnchorDownload(cachedBlobUrl, filename)
    return
  }
  const directUrl = mediaUrl(threadId, item.id, false)
  const downloadEndpointUrl = mediaUrl(threadId, item.id, true)
  if (canInlineBlob(item)) {
    try {
      const objectUrl = await fetchMediaBlobUrl(directUrl, item.mimeType || (isVideoMedia(item) ? 'video/mp4' : undefined))
      triggerAnchorDownload(objectUrl, filename)
      return
    } catch {
      // Fall through to direct download URL below.
    }
  }
  triggerAnchorDownload(downloadEndpointUrl, filename, true)
}
