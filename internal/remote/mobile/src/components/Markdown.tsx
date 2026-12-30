import React from 'react'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

const PLUGINS = [remarkGfm]
const LOCAL_URL = /^https?:\/\/(?:localhost|127\.0\.0\.1):(\d+)(?:\/|$)/i

function MarkdownImpl({ content }: { content: string }) {
  return (
    <div className="md">
      <ReactMarkdown
        remarkPlugins={PLUGINS}
        components={{
          a: ({ children, href }) => {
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
