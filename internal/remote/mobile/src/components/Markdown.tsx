import React, { useState } from 'react'
import ReactMarkdown, { defaultUrlTransform } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { MaterialIcon, Play } from '../icons'
import { useMediaContext } from '../feed/MediaBlock'
import { isFileUrl, isMediaFilePath, isVideoMedia, parseFileUrlPath } from '../feed/mediaUtils'

const PLUGINS = [remarkGfm]
const LOCAL_URL = /^https?:\/\/(?:localhost|127\.0\.0\.1):(\d+)(?:\/|$)/i

function urlTransform(value: string): string {
  // react-markdown v10 strips file:// URLs by default, turning local showcase
  // links into dead empty anchors before our link component can intercept them.
  if (isFileUrl(value)) return value
  return defaultUrlTransform(value)
}

function LocalFileLink({ href, children }: { href: string; children: React.ReactNode }) {
  const mediaCtx = useMediaContext()
  const [notice, setNotice] = useState<'copied' | 'pc' | null>(null)
  const localPath = parseFileUrlPath(href)
  const matched = mediaCtx?.findMedia(localPath)

  if (matched && mediaCtx) {
    const video = isVideoMedia(matched.item)
    return (
      <button
        type="button"
        className="md-file-link media"
        title={matched.item.name}
        onClick={(e) => {
          e.preventDefault()
          e.stopPropagation()
          mediaCtx.openMedia(matched.item, matched.caption)
        }}
      >
        {video ? <Play size={12} aria-hidden /> : <MaterialIcon name="image" size={12} aria-hidden />}
        <span>{children}</span>
      </button>
    )
  }

  const hint = isMediaFilePath(localPath) ? 'On PC' : 'PC path'
  return (
    <button
      type="button"
      className="md-file-link muted"
      title={`Saved on PC: ${localPath}`}
      onClick={(e) => {
        e.preventDefault()
        e.stopPropagation()
        if (navigator.clipboard?.writeText) {
          void navigator.clipboard
            .writeText(localPath)
            .then(() => {
              setNotice('copied')
              window.setTimeout(() => setNotice(null), 1600)
            })
            .catch(() => {
              setNotice('pc')
              window.setTimeout(() => setNotice(null), 1600)
            })
        } else {
          setNotice('pc')
          window.setTimeout(() => setNotice(null), 1600)
        }
      }}
    >
      <span className="md-file-label">{children}</span>
      {notice === 'copied' ? (
        <span className="md-file-hint">· Copied</span>
      ) : notice === 'pc' ? (
        <span className="md-file-hint">· {hint}</span>
      ) : null}
    </button>
  )
}

function MarkdownImpl({ content }: { content: string }) {
  return (
    <div className="md">
      <ReactMarkdown
        remarkPlugins={PLUGINS}
        urlTransform={urlTransform}
        components={{
          a: ({ children, href }) => {
            if (isFileUrl(href)) {
              return <LocalFileLink href={href!}>{children}</LocalFileLink>
            }
            const match = href ? LOCAL_URL.exec(href) : null
            const port = match ? Number(match[1]) : 0
            return (
              <a
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                onClick={
                  port > 0
                    ? (e) => {
                        e.preventDefault()
                        window.dispatchEvent(new CustomEvent('orchestrator:open-preview', { detail: { port } }))
                      }
                    : undefined
                }
              >
                {children}
              </a>
            )
          },
        }}
      >
        {content}
      </ReactMarkdown>
    </div>
  )
}

export default React.memo(MarkdownImpl)
