import { MaterialIcon } from '../common/icons';
import { ArtifactContextMenu, ArtifactContextState } from '../common/ArtifactContextMenu';
import { openArtifact } from '../overlay/artifactStore';
import React, { useContext, useEffect, useMemo, useState } from 'react';
import ReactMarkdown, { Components, defaultUrlTransform } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { viewableFile } from './filePaths';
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

const MarkdownBaseDirContext = React.createContext<string | undefined>(undefined);
export const FileLocatorContext = React.createContext<((file: string) => string) | undefined>(undefined);

function isDrivePath(p: string): boolean {
  return /^[a-zA-Z]:[\\/]/.test(p);
}

function joinNormalizedPath(baseDir: string, relPath: string): string {
  const useBackslash = baseDir.includes('\\') || /^[a-zA-Z]:/.test(baseDir);
  const sep = useBackslash ? '\\' : '/';
  const cleanRel = relPath.replace(/\\/g, '/');

  let prefix = '';
  let baseRest = baseDir.replace(/\\/g, '/');
  if (baseRest.startsWith('//')) {
    const uncMatch = baseRest.match(/^(\/\/[^/]+\/[^/]+)(?:\/(.*))?$/);
    if (uncMatch) {
      prefix = uncMatch[1].replace(/\//g, '\\');
      baseRest = uncMatch[2] || '';
    }
  } else if (/^[a-zA-Z]:/.test(baseRest)) {
    prefix = baseRest.slice(0, 2);
    baseRest = baseRest.slice(2).replace(/^\/+/, '');
  } else if (baseRest.startsWith('/')) {
    prefix = '/';
    baseRest = baseRest.slice(1);
  }

  const stack = baseRest.split('/').filter((s) => s.length > 0 && s !== '.');
  for (const seg of cleanRel.split('/')) {
    if (!seg || seg === '.') continue;
    if (seg === '..') {
      if (stack.length > 0) stack.pop();
    } else {
      stack.push(seg);
    }
  }

  const body = stack.join(sep);
  if (!prefix) return body;
  if (prefix === '/') return '/' + body;
  return prefix + sep + body;
}

function resolveLocalArtifactPath(raw: string, baseDir?: string): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) return '';
  if (/^file:/i.test(trimmed)) {
    try {
      const u = new URL(trimmed);
      let p = decodeURIComponent(u.pathname);
      if (u.host && u.host.toLowerCase() !== 'localhost') {
        p = `\\\\${u.host}${p.replace(/\//g, '\\')}`;
      } else if (/^\/[a-zA-Z]:[\\/]/.test(p)) {
        p = p.slice(1);
      }
      return p;
    } catch {
      const stripped = trimmed.replace(/^file:\/{0,3}/i, '');
      return /^\/[a-zA-Z]:[\\/]/.test(stripped) ? stripped.slice(1) : stripped;
    }
  }
  if (/^\/[a-zA-Z]:[\\/]/.test(trimmed)) {
    return trimmed.slice(1);
  }
  if (isDrivePath(trimmed) || trimmed.startsWith('\\\\') || trimmed.startsWith('/')) {
    return trimmed;
  }
  if (baseDir) {
    return joinNormalizedPath(baseDir, trimmed);
  }
  return trimmed;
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
  baseDir?: string;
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
  const baseDir = useContext(MarkdownBaseDirContext);
  const isLocalFile = Boolean(src && isLocalArtifactTarget(src));
  const resolvedPath = useMemo(
    () => (src && isLocalFile ? resolveLocalArtifactPath(src, baseDir) : src || ''),
    [src, isLocalFile, baseDir]
  );

  const [failed, setFailed] = useState(false);
  const [mediaSrc, setMediaSrc] = useState<string | null>(() => (isLocalFile ? null : src || ''));
  const [menu, setMenu] = useState<ArtifactContextState | null>(null);

  const fileName = resolvedPath ? resolvedPath.split(/[/\\]/).pop() || alt || 'image' : alt || 'image';

  useEffect(() => {
    setFailed(false);
    if (!src) {
      setMediaSrc('');
      return;
    }
    if (!isLocalFile) {
      setMediaSrc(src);
      return;
    }
    setMediaSrc(null);
    let cancelled = false;
    getArtifactEndpoint().then((ep) => {
      if (cancelled) return;
      if (!ep?.baseUrl || !ep?.token) {
        setFailed(true);
        return;
      }
      const url = `${ep.baseUrl}/media?path=${encodeURIComponent(resolvedPath)}&token=${encodeURIComponent(ep.token)}`;
      setMediaSrc(url);
    });
    return () => {
      cancelled = true;
    };
  }, [src, isLocalFile, resolvedPath]);

  if (!src) return null;

  const openViewer = () => {
    if (isLocalFile) {
      openArtifact({ path: resolvedPath, title: fileName });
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
      path: isLocalFile ? resolvedPath : undefined,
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
          <span className="truncate max-w-[280px]" title={resolvedPath || src}>{fileName}</span>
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

  if (isLocalFile && !mediaSrc) {
    return (
      <div className="my-2.5 inline-flex items-center gap-2 px-3 py-2 rounded-xl bg-white/[0.03] border border-white/[0.08] text-xs text-white/45">
        <MaterialIcon name="image" className="text-base text-white/35" />
        <span className="truncate max-w-[240px]">{fileName}</span>
      </div>
    );
  }

  return (
    <>
      <div
        onContextMenu={handleContextMenu}
        className="my-2.5 relative inline-block group/img"
      >
        <img
          src={mediaSrc || undefined}
          alt={alt || 'Image'}
          loading="lazy"
          onError={() => setFailed(true)}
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

const MarkdownLink: React.FC<{ children?: React.ReactNode; href?: string }> = ({ children, href }) => {
  const baseDir = useContext(MarkdownBaseDirContext);
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        if (!href) return;
        if (isLocalArtifactTarget(href)) {
          openArtifact({ path: resolveLocalArtifactPath(href, baseDir) });
          return;
        }
        if (/^(https?:|mailto:)/i.test(href)) void BrowserOpenURL(href);
      }}
      className="text-white/90 hover:text-white underline underline-offset-2 decoration-white/30 [overflow-wrap:anywhere] break-words"
    >
      {children}
    </a>
  );
};

const FileCode: React.FC<{ file: string }> = ({ file }) => {
  const baseDir = useContext(MarkdownBaseDirContext);
  const locate = useContext(FileLocatorContext);
  return (
    <button
      type="button"
      title={`Open ${file}`}
      onClick={(event) => {
        event.stopPropagation();
        const path = resolveLocalArtifactPath(locate?.(file) ?? file, baseDir);
        openArtifact({ path, title: file.split(/[\\/]/).pop() });
      }}
      className="markdown-inline-code px-[5px] py-[1.5px] rounded-[5px] font-['Geist_Mono',monospace] text-[11.5px] tracking-tight font-normal box-decoration-clone text-left underline underline-offset-2 decoration-current/30 hover:decoration-current/80 transition-colors cursor-pointer [overflow-wrap:anywhere]"
    >
      {file}
    </button>
  );
};

const COMPONENTS: Components = {
  p: ({ children }) => <p className="my-1.5 leading-[1.65] opacity-90">{children}</p>,

  strong: ({ children }) => <strong className="font-semibold text-current opacity-100">{children}</strong>,
  em: ({ children }) => <em className="italic text-current opacity-95">{children}</em>,

  a: ({ children, href }) => <MarkdownLink href={href}>{children}</MarkdownLink>,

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
      const file = typeof children === 'string' && !children.includes('\n') ? viewableFile(children) : null;
      if (file) return <FileCode file={file} />;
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

function splitMarkdownBlocks(rawContent: string): string[] {
  const content = rawContent ? rawContent.replace(/\r\n?/g, '\n') : '';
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
      if (isFenceClose(line, fence)) {
        fence = '';
        blocks.push(content.slice(start, end));
        start = end;
      }
    } else {
      const opening = line.match(FENCE);
      if (opening) {
        if (lineStart > start) {
          blocks.push(content.slice(start, lineStart));
          start = lineStart;
        }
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

const CAROUSEL_OPEN = /^ {0,3}(`{3,}|~{3,})[ \t]*carousel[ \t]*$/i;
const SLIDE_SEPARATOR = /^[ \t]*<!--\s*slide\s*-->[ \t]*$/i;

function parseCarouselBlock(block: string): string[] | null {
  const lines = block.replace(/\r\n?/g, '\n').split('\n');
  let first = 0;
  while (first < lines.length && lines[first].trim() === '') first++;
  let last = lines.length - 1;
  while (last >= first && lines[last].trim() === '') last--;
  if (first > last) return null;

  const openMatch = lines[first].match(CAROUSEL_OPEN);
  if (!openMatch) return null;

  const outerFence = openMatch[1];
  const hasClosing = last > first && isFenceClose(lines[last], outerFence);
  const innerLines = lines.slice(first + 1, hasClosing ? last : last + 1);

  const slides: string[] = [];
  let current: string[] = [];
  let innerFence = '';

  for (const line of innerLines) {
    if (innerFence) {
      current.push(line);
      if (isFenceClose(line, innerFence)) innerFence = '';
      continue;
    }
    const innerOpen = line.match(FENCE);
    if (innerOpen) {
      innerFence = innerOpen[2];
      current.push(line);
      continue;
    }
    if (SLIDE_SEPARATOR.test(line)) {
      slides.push(current.join('\n').trim());
      current = [];
      continue;
    }
    current.push(line);
  }
  slides.push(current.join('\n').trim());

  const nonEmpty = slides.filter((s) => s.length > 0);
  return nonEmpty.length > 0 ? nonEmpty : [''];
}

const MarkdownCarousel: React.FC<{ slides: string[] }> = ({ slides }) => {
  const [index, setIndex] = useState(0);
  const safeIndex = Math.min(index, Math.max(0, slides.length - 1));
  const activeSlide = slides[safeIndex] ?? '';
  const slideBlocks = useMemo(() => splitMarkdownBlocks(activeSlide), [activeSlide]);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (slides.length <= 1) return;
    if (e.key === 'ArrowLeft') {
      e.preventDefault();
      setIndex((i) => Math.max(0, i - 1));
    } else if (e.key === 'ArrowRight') {
      e.preventDefault();
      setIndex((i) => Math.min(slides.length - 1, i + 1));
    }
  };

  return (
    <div
      tabIndex={slides.length > 1 ? 0 : undefined}
      onKeyDown={handleKeyDown}
      className="my-3 rounded-[12px] border border-white/[0.08] bg-black/20 overflow-hidden outline-none focus-visible:border-white/25"
    >
      <div className="px-4 py-3">
        {slideBlocks.map((b, i) => (
          <MarkdownBlock key={`${safeIndex}-${i}`} content={b} />
        ))}
      </div>

      {slides.length > 1 && (
        <div className="px-3 py-2 border-t border-white/[0.06] flex items-center justify-between gap-3">
          <span className="text-[11px] tabular-nums text-white/45 select-none">
            {safeIndex + 1} / {slides.length}
          </span>

          <div className="flex items-center gap-1.5">
            {slides.map((_, i) => (
              <button
                key={i}
                type="button"
                aria-label={`Go to slide ${i + 1}`}
                onClick={() => setIndex(i)}
                className={`h-1.5 rounded-full transition-all cursor-pointer ${
                  i === safeIndex ? 'w-3.5 bg-white/85' : 'w-1.5 bg-white/25 hover:bg-white/50'
                }`}
              />
            ))}
          </div>

          <div className="flex items-center gap-1">
            <button
              type="button"
              aria-label="Previous slide"
              disabled={safeIndex === 0}
              onClick={() => setIndex((i) => Math.max(0, i - 1))}
              className="p-1 text-white/55 hover:text-white disabled:opacity-25 disabled:pointer-events-none transition-colors cursor-pointer"
            >
              <MaterialIcon name="chevron_left" size={15} />
            </button>
            <button
              type="button"
              aria-label="Next slide"
              disabled={safeIndex >= slides.length - 1}
              onClick={() => setIndex((i) => Math.min(slides.length - 1, i + 1))}
              className="p-1 text-white/55 hover:text-white disabled:opacity-25 disabled:pointer-events-none transition-colors cursor-pointer"
            >
              <MaterialIcon name="chevron_right" size={15} />
            </button>
          </div>
        </div>
      )}
    </div>
  );
};

const MarkdownBlock = React.memo(function MarkdownBlock({ content }: { content: string }) {
  const carouselSlides = useMemo(() => parseCarouselBlock(content), [content]);
  if (carouselSlides) {
    return <MarkdownCarousel slides={carouselSlides} />;
  }
  return (
    <ReactMarkdown remarkPlugins={PLUGINS} components={COMPONENTS} urlTransform={artifactUrlTransform}>
      {content}
    </ReactMarkdown>
  );
});

const MarkdownTextImpl: React.FC<MarkdownTextProps> = ({ content, className = '', baseDir }) => {
  const blocks = React.useMemo(() => splitMarkdownBlocks(content), [content]);
  return (
    <MarkdownBaseDirContext.Provider value={baseDir}>
      <div className={`markdown-body ${className}`}>
        {blocks.map((block, index) => <MarkdownBlock key={index} content={block} />)}
      </div>
    </MarkdownBaseDirContext.Provider>
  );
};

export const MarkdownText = React.memo(MarkdownTextImpl);
MarkdownText.displayName = 'MarkdownText';

export default MarkdownText;
