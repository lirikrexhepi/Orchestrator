import { MaterialIcon } from '../common/icons';
import { ArtifactContextMenu, ArtifactContextState } from '../common/ArtifactContextMenu';
import { openArtifact } from '../overlay/artifactStore';
import React, { useEffect, useState } from 'react';
import ReactMarkdown, { Components, defaultUrlTransform } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime';

interface ArtifactEndpoint {
  baseUrl: string;
  token: string;
}

let cachedEndpointPromise: Promise<ArtifactEndpoint | null> | null = null;
function getArtifactEndpoint(): Promise<ArtifactEndpoint | null> {
  if (!cachedEndpointPromise) {
    const fn = (window as unknown as { go?: { main?: { App?: { ArtifactServerEndpoint?: () => Promise<ArtifactEndpoint> } } } })?.go?.main?.App?.ArtifactServerEndpoint;
    cachedEndpointPromise = fn ? fn().catch(() => null) : Promise.resolve(null);
  }
  return cachedEndpointPromise;
}

function isLocalArtifactTarget(raw: string): boolean {
  if (!raw) return false;
  const trimmed = raw.trim();
  if (/^file:/i.test(trimmed)) return true;
  if (/^[a-zA-Z]:[\\/]/.test(trimmed)) return true;
  if (trimmed.startsWith('/') && !trimmed.startsWith('//')) return true;
  // Relative local file paths (exclude web protocols, anchors, and protocol-relative URLs)
  if (
    !trimmed.startsWith('#') &&
    !trimmed.startsWith('//') &&
    !/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(trimmed)
  ) {
    return true;
  }
  return false;
}

function artifactUrlTransform(url: string, key?: string): string {
  const trimmed = (url || '').trim();
  if (!trimmed) return '';
  if (isLocalArtifactTarget(trimmed)) {
    return trimmed;
  }
  if (key === 'src' && /^data:image\//i.test(trimmed)) {
    return trimmed;
  }
  return defaultUrlTransform(url);
}

export interface MarkdownTextProps {
  content: string;
  className?: string;
}

/**
 * Renders agent output as markdown. Agents emit bold, inline code, lists and
 * fenced blocks constantly, so raw text reads as noise without this.
 *
 * Element renderers are declared once at module scope: react-markdown remounts
 * the tree whenever the components object identity changes, which would restart
 * every animation on each streamed token.
 */
/**
 * Fenced code block wrapper with a sleek, unobtrusive copy button.
 */
const PreBlock: React.FC<{ children?: React.ReactNode }> = ({ children }) => {
  const [copied, setCopied] = useState(false);

  const extractText = (node: any): string => {
    if (typeof node === 'string') return node;
    if (typeof node === 'number') return String(node);
    if (!node) return '';
    if (Array.isArray(node)) return node.map(extractText).join('');
    if (node.props?.children) return extractText(node.props.children);
    return '';
  };

  const handleCopy = (e: React.MouseEvent) => {
    e.stopPropagation();
    const text = extractText(children).replace(/\n$/, '');
    if (!text) return;
    navigator.clipboard.writeText(text);
    setCopied(true);
    setTimeout(() => setCopied(false), 1600);
  };

  return (
    <div className="relative group/code my-2.5">
      <pre className="px-3.5 py-2.5 pr-14 rounded-[10px] bg-black/35 border border-white/10 overflow-x-auto modern-scroll-area">
        {children}
      </pre>
      <button
        type="button"
        title={copied ? 'Copied to clipboard' : 'Copy command'}
        aria-label={copied ? 'Copied to clipboard' : 'Copy command'}
        onClick={handleCopy}
        className={`absolute top-2 right-2 h-[22px] px-1.5 rounded-[6px] flex items-center gap-1 transition-all duration-150 cursor-pointer select-none ${
          copied
            ? 'bg-emerald-500/25 text-emerald-300 border border-emerald-500/40 shadow-sm opacity-100'
            : 'bg-white/10 hover:bg-white/20 text-white/50 hover:text-white border border-white/10 opacity-0 group-hover/code:opacity-100 focus-visible:opacity-100 active:scale-90 shadow-sm'
        }`}
      >
        <MaterialIcon name={copied ? 'check' : 'content_copy'} className="text-[13px]"/>
        <span className="text-[10px] font-(family-name:--app-font) font-medium leading-none">
          {copied ? 'Copied' : 'Copy'}
        </span>
      </button>
    </div>
  );
};

const MarkdownImage: React.FC<{ src?: string; alt?: string }> = ({ src, alt }) => {
  const [failed, setFailed] = useState(false);
  const [resolvedSrc, setResolvedSrc] = useState<string>(src || '');
  const [menu, setMenu] = useState<ArtifactContextState | null>(null);

  const isLocalFile = Boolean(src && isLocalArtifactTarget(src));
  const fileName = src ? (src.split(/[/\\]/).pop() || alt || 'image') : (alt || 'image');

  useEffect(() => {
    setFailed(false);
    if (!src) {
      setResolvedSrc('');
      return;
    }
    if (!isLocalArtifactTarget(src)) {
      setResolvedSrc(src);
      return;
    }
    let cancelled = false;
    getArtifactEndpoint().then((ep) => {
      if (cancelled || !ep?.baseUrl || !ep?.token) return;
      const url = `${ep.baseUrl}/media?path=${encodeURIComponent(src)}&token=${encodeURIComponent(ep.token)}`;
      setResolvedSrc(url);
    });
    return () => {
      cancelled = true;
    };
  }, [src]);

  if (!src) return null;

  const openViewer = () => {
    if (isLocalFile) {
      openArtifact({ path: src, title: fileName });
    } else {
      openArtifact({ dataUrl: src, title: fileName });
    }
  };

  const handleContextMenu = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setMenu({
      x: e.clientX,
      y: e.clientY,
      path: isLocalFile ? src : undefined,
      dataUrl: !isLocalFile ? src : undefined,
      title: fileName,
      isImage: true,
    });
  };

  if (failed) {
    return (
      <>
        <div
          onContextMenu={handleContextMenu}
          className="my-2.5 inline-flex items-center gap-2 px-3 py-2 rounded-xl bg-white/[0.04] border border-white/10 text-xs text-neutral-300"
        >
          <MaterialIcon name="image" className="text-base text-white/50" />
          <span className="truncate max-w-[280px]" title={src}>{fileName}</span>
          {isLocalFile && (
            <button
              type="button"
              onClick={(e) => {
                e.preventDefault();
                e.stopPropagation();
                openViewer();
              }}
              className="ml-1 text-[11px] font-medium text-white/85 hover:text-white underline cursor-pointer"
            >
              Open
            </button>
          )}
        </div>
        <ArtifactContextMenu menu={menu} onClose={() => setMenu(null)} />
      </>
    );
  }

  return (
    <>
      <div
        onContextMenu={handleContextMenu}
        className="my-2.5 relative inline-block group/img"
      >
        <img
          src={resolvedSrc || src}
          alt={alt || 'Image'}
          loading="lazy"
          onError={() => {
            if (!isLocalFile || resolvedSrc !== src) setFailed(true);
          }}
          className="rounded-xl max-h-[460px] max-w-full object-contain border border-white/10 bg-black/25 shadow-md cursor-pointer hover:opacity-95 transition-opacity"
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            openViewer();
          }}
        />
      </div>
      <ArtifactContextMenu menu={menu} onClose={() => setMenu(null)} />
    </>
  );
};

const COMPONENTS: Components = {
  p: ({ children }) => <p className="my-1.5 leading-[1.65] opacity-90">{children}</p>,

  strong: ({ children }) => <strong className="font-semibold text-current opacity-100">{children}</strong>,
  em: ({ children }) => <em className="italic text-current opacity-95">{children}</em>,

  a: ({ children, href }) => (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        if (!href) return;
        if (isLocalArtifactTarget(href)) {
          openArtifact({ path: href });
          return;
        }
        if (/^(https?:|mailto:)/i.test(href)) void BrowserOpenURL(href);
      }}
      className="text-white/90 hover:text-white underline underline-offset-2 decoration-white/30"
    >
      {children}
    </a>
  ),

  img: ({ src, alt }) => <MarkdownImage src={src} alt={alt} />,

  ul: ({ children }) => <ul className="my-2 pl-4 list-disc marker:text-current/35 space-y-1">{children}</ul>,
  ol: ({ children }) => <ol className="my-2 pl-4 list-decimal marker:text-current/35 space-y-1">{children}</ol>,
  li: ({ children }) => <li className="my-0.5 leading-[1.6] opacity-90">{children}</li>,

  h1: ({ children }) => <h1 className="text-[15px] font-semibold text-current mt-4 mb-2 tracking-tight leading-snug">{children}</h1>,
  h2: ({ children }) => <h2 className="text-[14px] font-semibold text-current mt-3.5 mb-1.5 tracking-tight leading-snug">{children}</h2>,
  h3: ({ children }) => <h3 className="text-[13px] font-semibold text-current mt-3 mb-1 tracking-tight leading-snug">{children}</h3>,
  h4: ({ children }) => <h4 className="text-[12.5px] font-semibold text-current/95 mt-2.5 mb-1 tracking-tight leading-snug">{children}</h4>,
  h5: ({ children }) => <h5 className="text-[12px] font-semibold text-current/90 mt-2 mb-0.5 tracking-tight">{children}</h5>,
  h6: ({ children }) => <h6 className="text-[11.5px] font-semibold uppercase tracking-wider text-current/75 mt-2 mb-0.5">{children}</h6>,

  blockquote: ({ children }) => (
    <blockquote className="my-2 pl-3 border-l-2 border-current/25 opacity-80 italic">{children}</blockquote>
  ),

  hr: () => <hr className="my-4 border-current/15" />,

  code: ({ className, children, ...props }) => {
    // Fenced blocks carry a language class; bare inline code does not.
    const isBlock = Boolean(className?.startsWith('language-'));
    if (!isBlock) {
      return (
        <code
          className="markdown-inline-code px-[5px] py-[1.5px] rounded-[5px] font-['Geist_Mono',monospace] text-[11.5px] tracking-tight font-normal box-decoration-clone"
          {...props}
        >
          {children}
        </code>
      );
    }
    return (
      <code className="block font-mono text-[11.5px] leading-relaxed text-current/90" {...props}>
        {children}
      </code>
    );
  },

  pre: ({ children }) => <PreBlock>{children}</PreBlock>,

  table: ({ children }) => (
    <div className="my-2 overflow-x-auto modern-scroll-area">
      <table className="w-full border-collapse text-[11.5px]">{children}</table>
    </div>
  ),
  th: ({ children }) => (
    <th className="border border-current/15 px-2.5 py-1.5 text-left font-semibold text-current">{children}</th>
  ),
  td: ({ children }) => <td className="border border-current/12 px-2.5 py-1.5 opacity-85">{children}</td>,
};

const PLUGINS = [remarkGfm];

const FENCE = /^( {0,3})(`{3,}|~{3,})[^`~]*$/;
const LIST = /^ {0,3}(?:[-+*]|\d+[.)])\s+/;

function isFenceClose(line: string, fence: string): boolean {
  const marker = fence[0];
  const match = line.match(new RegExp(`^ {0,3}${marker}{${fence.length},}[ \\t]*$`));
  return Boolean(match);
}

function isStandaloneStart(line: string): boolean {
  return /^(?: {0,3}#{1,6}(?:\s|$)| {0,3}(?:`{3,}|~{3,})| {0,3}(?:[-*_][ \t]*){3,}$)/.test(line);
}

function splitMarkdownBlocks(content: string): string[] {
  if (!content) return [''];
  const blocks: string[] = [];
  let start = 0;
  let fence = '';
  let lineStart = 0;
  let previousLine = '';

  for (let i = 0; i <= content.length; i++) {
    if (i !== content.length && content[i] !== '\n') continue;
    const line = content.slice(lineStart, i);
    const end = i < content.length ? i + 1 : i;
    if (fence) {
      if (isFenceClose(line, fence)) fence = '';
    } else {
      const opening = line.match(FENCE);
      if (opening) {
        fence = opening[2];
      } else if (line === '' && previousLine !== '') {
        const nextLineEnd = content.indexOf('\n', end);
        const nextLine = content.slice(end, nextLineEnd === -1 ? content.length : nextLineEnd);
        if (nextLine !== '' && !LIST.test(nextLine) && !/^[ 	>]/.test(nextLine)) {
          blocks.push(content.slice(start, end));
          start = end;
        }
      } else if (isStandaloneStart(line) && lineStart > start) {
        blocks.push(content.slice(start, lineStart));
        start = lineStart;
      }
    }
    previousLine = line;
    lineStart = end;
  }

  if (start < content.length || blocks.length === 0) blocks.push(content.slice(start));
  return blocks;
}

const MarkdownBlock = React.memo(function MarkdownBlock({ content }: { content: string }) {
  return (
    <ReactMarkdown remarkPlugins={PLUGINS} components={COMPONENTS} urlTransform={artifactUrlTransform}>
      {content}
    </ReactMarkdown>
  );
});

const MarkdownTextImpl: React.FC<MarkdownTextProps> = ({ content, className = '' }) => {
  const blocks = React.useMemo(() => splitMarkdownBlocks(content), [content]);
  return (
    <div className={`markdown-body ${className}`}>
      {blocks.map((block, index) => <MarkdownBlock key={index} content={block} />)}
    </div>
  );
};

export const MarkdownText = React.memo(MarkdownTextImpl);
MarkdownText.displayName = 'MarkdownText';

export default MarkdownText;
