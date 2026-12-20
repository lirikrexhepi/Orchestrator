import React, { useEffect, useState } from 'react';
import { motion, AnimatePresence } from 'motion/react';
import { Check, Copy, MaterialIcon, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { useTheme } from '../../themes';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';
import { useArtifactViewerStore } from './artifactStore';
import { MarkdownText } from '../agent-session/MarkdownText';

interface ResolvedArtifact {
  kind: string;
  absPath: string;
  fileName: string;
  ext: string;
  size: number;
  mimeType: string;
  language?: string;
  mediaUrl: string;
  content?: string;
}

interface ArtifactAppBindings {
  ResolveArtifact?: (rawPath: string, projectCwd: string) => Promise<ResolvedArtifact>;
  CopyImageToClipboard?: (source: string) => Promise<void>;
  RevealInExplorer?: (rawPath: string) => Promise<void>;
}

function artifactBindings(): ArtifactAppBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: ArtifactAppBindings } } })?.go?.main?.App;
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function dirname(absPath: string): string {
  if (!absPath) return '';
  const idx = Math.max(absPath.lastIndexOf('/'), absPath.lastIndexOf('\\'));
  if (idx < 0) return '';
  if (idx === 2 && absPath[1] === ':') return absPath.slice(0, 3);
  return idx === 0 ? absPath.slice(0, 1) : absPath.slice(0, idx);
}

export const ArtifactPane: React.FC = () => {
  const { target, closeArtifact } = useArtifactViewerStore();
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';

  const [artifact, setArtifact] = useState<ResolvedArtifact | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [mediaError, setMediaError] = useState(false);
  const [svgFallback, setSvgFallback] = useState(false);
  const [viewMode, setViewMode] = useState<'rendered' | 'raw'>('rendered');
  const [zoom, setZoom] = useState<number>(1);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setZoom(1);
    setViewMode('rendered');
    setMediaError(false);
    setSvgFallback(false);
    setCopied(false);
    if (!target) {
      setArtifact(null);
      setError(null);
      return;
    }
    if (target.dataUrl && !target.path) {
      setArtifact({
        kind: 'image',
        absPath: '',
        fileName: target.title || 'Screenshot',
        ext: '.png',
        size: 0,
        mimeType: 'image/png',
        mediaUrl: target.dataUrl,
      });
      setError(null);
      setLoading(false);
      return;
    }

    let active = true;
    setLoading(true);
    setError(null);
    const fn = artifactBindings()?.ResolveArtifact;
    if (!fn || !target.path) {
      setLoading(false);
      setError('Artifact viewer is unavailable');
      return;
    }
    fn(target.path, target.projectCwd || '')
      .then((res) => {
        if (!active) return;
        setArtifact(res);
      })
      .catch((err) => {
        if (!active) return;
        setError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
    };
  }, [target]);

  useEffect(() => {
    if (!target) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        closeArtifact();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [target, closeArtifact]);

  const handleCopy = async () => {
    if (!artifact) return;
    try {
      if (artifact.kind === 'image') {
        const src = target?.dataUrl || artifact.absPath;
        await artifactBindings()?.CopyImageToClipboard?.(src);
      } else if (artifact.content !== undefined) {
        await navigator.clipboard.writeText(artifact.content);
      } else if (artifact.absPath) {
        await navigator.clipboard.writeText(artifact.absPath);
      }
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      // ignore
    }
  };

  if (!target) return null;

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/45';
  const actionBtn = `h-[26px] px-2 rounded-[7px] flex items-center gap-1.5 text-[11.5px] font-medium transition-colors cursor-pointer ${
    isLight
      ? 'text-black/55 hover:text-black hover:bg-black/[0.05]'
      : 'text-white/55 hover:text-white hover:bg-white/[0.07]'
  }`;

  return (
    <div
      className={`w-full h-full flex flex-col overflow-hidden pt-[52px] font-(family-name:--app-font) ${
        isLight ? 'bg-[#f7f7f9]' : 'bg-[#0A0A0A]'
      }`}
    >
      {/* Header matching side-view browser chrome */}
      <div
        className={`h-[44px] shrink-0 px-4 flex items-center justify-between gap-3 border-b ${
          isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'
        }`}
      >
        <div className="flex items-center gap-2 min-w-0">
          <MaterialIcon
            name={
              artifact?.kind === 'image' || artifact?.kind === 'svg'
                ? 'image'
                : artifact?.kind === 'html'
                  ? 'code'
                  : artifact?.kind === 'video'
                    ? 'movie'
                    : artifact?.kind === 'audio'
                      ? 'audio_file'
                      : artifact?.kind === 'pdf'
                        ? 'picture_as_pdf'
                        : 'description'
            }
            size={15}
            className={muted}
          />
          <span className={`text-[12.5px] font-medium truncate ${fg}`}>
            {artifact?.fileName || target.title || target.path || 'Artifact'}
          </span>
          {artifact?.size ? (
            <span className={`text-[11px] tabular-nums shrink-0 ${muted}`}>{formatBytes(artifact.size)}</span>
          ) : null}
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          {(artifact?.kind === 'markdown' || artifact?.kind === 'html' || artifact?.kind === 'svg') && (
            <div className="flex items-center gap-3 mr-2 text-[12px]">
              <button
                type="button"
                onClick={() => setViewMode('rendered')}
                className={`cursor-pointer transition-colors ${
                  viewMode === 'rendered'
                    ? isLight
                      ? 'text-black font-medium'
                      : 'text-white font-medium'
                    : isLight
                      ? 'text-black/40 hover:text-black/70'
                      : 'text-white/40 hover:text-white/70'
                }`}
              >
                {artifact.kind === 'markdown' ? 'Rendered' : 'Preview'}
              </button>
              <button
                type="button"
                onClick={() => setViewMode('raw')}
                className={`cursor-pointer transition-colors ${
                  viewMode === 'raw'
                    ? isLight
                      ? 'text-black font-medium'
                      : 'text-white font-medium'
                    : isLight
                      ? 'text-black/40 hover:text-black/70'
                      : 'text-white/40 hover:text-white/70'
                }`}
              >
                Raw
              </button>
            </div>
          )}

          {(artifact?.kind === 'image' || (artifact?.kind === 'svg' && viewMode === 'rendered')) && (
            <div className="flex items-center gap-0.5 mr-1">
              <button
                type="button"
                onClick={() => setZoom((z) => Math.max(0.25, +(z - 0.25).toFixed(2)))}
                className={actionBtn}
                title="Zoom out"
              >
                -
              </button>
              <button type="button" onClick={() => setZoom(1)} className={`${actionBtn} tabular-nums`} title="Reset zoom">
                {Math.round(zoom * 100)}%
              </button>
              <button
                type="button"
                onClick={() => setZoom((z) => Math.min(4, +(z + 0.25).toFixed(2)))}
                className={actionBtn}
                title="Zoom in"
              >
                +
              </button>
            </div>
          )}

          {artifact && (
            <button type="button" onClick={() => void handleCopy()} className={actionBtn}>
              {copied ? <Check size={13} /> : <Copy size={13} />}
              <span>{copied ? 'Copied' : artifact.kind === 'image' ? 'Copy Image' : 'Copy'}</span>
            </button>
          )}

          {artifact?.absPath && (
            <button
              type="button"
              onClick={() => void artifactBindings()?.RevealInExplorer?.(artifact.absPath)}
              className={actionBtn}
              title={artifact.absPath}
            >
              <MaterialIcon name="folder_open" size={14} />
              <span>Reveal</span>
            </button>
          )}

          <button
            type="button"
            onClick={closeArtifact}
            aria-label="Close artifact pane"
            className={`w-[26px] h-[26px] rounded-[7px] flex items-center justify-center transition-colors cursor-pointer ${
              isLight ? 'text-black/45 hover:text-black hover:bg-black/[0.06]' : 'text-white/45 hover:text-white hover:bg-white/[0.08]'
            }`}
          >
            <X size={14} />
          </button>
        </div>
      </div>

      {/* Body */}
      <div className="flex-1 min-h-0 flex flex-col">
        {loading ? (
          <div className={`flex-1 flex items-center justify-center text-[12.5px] ${muted}`}>Loading…</div>
        ) : error ? (
          <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2">
            <span className="text-[13px] font-medium text-red-400">Could not load artifact</span>
            <span className={`text-[11.5px] font-mono max-w-md ${muted}`}>{error}</span>
          </div>
        ) : !artifact ? null : artifact.kind === 'image' ? (
          mediaError || !(target.dataUrl || artifact.mediaUrl) ? (
            <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2">
              <MaterialIcon name="image" size={28} className={muted} />
              <span className={`text-[13px] font-medium ${fg}`}>Could not display image</span>
              <span className={`text-[11.5px] font-mono max-w-md truncate ${muted}`}>
                {artifact.absPath || artifact.fileName}
              </span>
            </div>
          ) : (
            <div className="flex-1 min-h-0 overflow-auto modern-scroll-area flex items-center justify-center p-6">
              <img
                src={target.dataUrl || artifact.mediaUrl}
                alt={artifact.fileName}
                draggable={false}
                onError={() => setMediaError(true)}
                className="max-w-full max-h-full object-contain rounded-lg transition-transform duration-150 select-none"
                style={{ transform: `scale(${zoom})`, transformOrigin: 'center center' }}
              />
            </div>
          )
        ) : artifact.kind === 'svg' && viewMode === 'rendered' ? (
          (() => {
            const svgDataUrl = artifact.content
              ? `data:image/svg+xml;charset=utf-8,${encodeURIComponent(artifact.content)}`
              : '';
            const src = !svgFallback && artifact.mediaUrl ? artifact.mediaUrl : svgDataUrl;
            if (mediaError || !src) {
              return (
                <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2">
                  <MaterialIcon name="image" size={28} className={muted} />
                  <span className={`text-[13px] font-medium ${fg}`}>Could not display SVG</span>
                  <span className={`text-[11.5px] font-mono max-w-md truncate ${muted}`}>
                    {artifact.absPath || artifact.fileName}
                  </span>
                </div>
              );
            }
            return (
              <div className="flex-1 min-h-0 overflow-auto modern-scroll-area flex items-center justify-center p-6">
                <img
                  src={src}
                  alt={artifact.fileName}
                  draggable={false}
                  onError={() => {
                    if (!svgFallback && svgDataUrl) {
                      setSvgFallback(true);
                    } else {
                      setMediaError(true);
                    }
                  }}
                  className="max-w-full max-h-full object-contain rounded-lg transition-transform duration-150 select-none"
                  style={{ transform: `scale(${zoom})`, transformOrigin: 'center center' }}
                />
              </div>
            );
          })()
        ) : artifact.kind === 'html' && viewMode === 'rendered' ? (
          <iframe
            srcDoc={artifact.content || ''}
            sandbox="allow-scripts"
            title={artifact.fileName}
            className="flex-1 w-full h-full border-0 bg-white"
          />
        ) : artifact.kind === 'video' ? (
          mediaError || !artifact.mediaUrl ? (
            <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2">
              <MaterialIcon name="movie" size={28} className={muted} />
              <span className={`text-[13px] font-medium ${fg}`}>Could not play video</span>
              <span className={`text-[11.5px] font-mono max-w-md truncate ${muted}`}>
                {artifact.absPath || artifact.fileName}
              </span>
            </div>
          ) : (
            <div className="flex-1 min-h-0 flex items-center justify-center p-6 bg-black/30">
              <video
                src={artifact.mediaUrl}
                controls
                autoPlay={false}
                onError={() => setMediaError(true)}
                className="max-w-full max-h-full rounded-xl outline-none"
              />
            </div>
          )
        ) : artifact.kind === 'audio' ? (
          mediaError || !artifact.mediaUrl ? (
            <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2">
              <MaterialIcon name="graphic_eq" size={28} className={muted} />
              <span className={`text-[13px] font-medium ${fg}`}>Could not play audio</span>
              <span className={`text-[11.5px] font-mono max-w-md truncate ${muted}`}>
                {artifact.absPath || artifact.fileName}
              </span>
            </div>
          ) : (
            <div className="flex-1 min-h-0 flex flex-col items-center justify-center p-8 gap-4">
              <MaterialIcon name="graphic_eq" size={32} className={muted} />
              <span className={`text-[13px] font-medium ${fg}`}>{artifact.fileName}</span>
              <audio src={artifact.mediaUrl} controls onError={() => setMediaError(true)} className="w-full max-w-md" />
            </div>
          )
        ) : artifact.kind === 'pdf' ? (
          mediaError || !artifact.mediaUrl ? (
            <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2">
              <MaterialIcon name="picture_as_pdf" size={28} className={muted} />
              <span className={`text-[13px] font-medium ${fg}`}>Could not display PDF</span>
              <span className={`text-[11.5px] font-mono max-w-md truncate ${muted}`}>
                {artifact.absPath || artifact.fileName}
              </span>
            </div>
          ) : (
            <iframe
              src={artifact.mediaUrl}
              title={artifact.fileName}
              onError={() => setMediaError(true)}
              className="flex-1 w-full h-full border-0 bg-white"
            />
          )
        ) : artifact.kind === 'markdown' && viewMode === 'rendered' ? (
          <ScrollArea className="flex-1 min-h-0">
            <div className={`mx-auto max-w-[780px] px-7 py-6 text-[13px] select-text ${fg}`}>
              <MarkdownText content={artifact.content || ''} baseDir={dirname(artifact.absPath)} />
            </div>
          </ScrollArea>
        ) : (
          <ScrollArea className="flex-1 min-h-0">
            <pre className={`p-5 text-[12px] leading-relaxed font-mono select-text whitespace-pre-wrap break-words ${fg}`}>
              {artifact.content || ''}
            </pre>
          </ScrollArea>
        )}
      </div>
    </div>
  );
};

export const ArtifactViewer: React.FC = () => {
  const { target, closeArtifact } = useArtifactViewerStore();
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  useSuppressNativeBrowser(Boolean(target));

  return (
    <AnimatePresence>
      {target && (
        <motion.div
          key="artifact-viewer-backdrop"
          className="fixed inset-0 z-[90] flex items-center justify-end p-4 pointer-events-auto"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0, transition: { duration: 0.14 } }}
          style={{ backgroundColor: isLight ? 'rgba(255,255,255,0.22)' : 'rgba(0,0,0,0.45)' }}
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) closeArtifact();
          }}
        >
          <motion.div
            initial={{ x: 48, opacity: 0 }}
            animate={{ x: 0, opacity: 1 }}
            exit={{ x: 32, opacity: 0, transition: { duration: 0.16, ease: [0.23, 1, 0.32, 1] } }}
            transition={{ duration: 0.26, ease: [0.32, 0.72, 0, 1] }}
            className={`w-[min(820px,calc(100vw-88px))] h-[calc(100vh-32px)] rounded-[20px] overflow-hidden border ${
              isLight ? 'border-black/10' : 'border-white/[0.08]'
            }`}
            style={{
              boxShadow: isLight ? '0 24px 64px rgba(0,0,0,0.14)' : '0 28px 80px rgba(0,0,0,0.72)',
            }}
          >
            <ArtifactPane />
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
};

export default ArtifactViewer;
