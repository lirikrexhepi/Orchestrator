import React, { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { MaterialIcon, X } from '../common/icons';
import { openArtifact } from '../overlay/artifactStore';
import { formatMediaSize, isVideoMedia, MediaItemData } from './media';
import { peerApp } from '../orchestrator/peerBindings';

interface MediaAppBindings {
  ResolveShownMedia?: (threadId: string, mediaId: string) => Promise<string>;
}

function mediaBindings(): MediaAppBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: MediaAppBindings } } })?.go?.main?.App;
}

const MediaLightbox: React.FC<{
  src: string;
  name: string;
  caption?: string;
  onClose: () => void;
}> = ({ src, name, caption, onClose }) => {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [onClose]);

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label={name}
      onClick={onClose}
      className="fixed inset-0 z-[120] bg-black/85 flex flex-col items-center justify-center p-6 gap-3 select-none"
    >
      <button
        type="button"
        onClick={onClose}
        aria-label="Close preview"
        className="absolute top-4 right-4 w-8 h-8 flex items-center justify-center text-white/60 hover:text-white transition-colors cursor-pointer"
      >
        <X size={18} strokeWidth={1.75} />
      </button>
      <img
        src={src}
        alt={caption || name}
        onClick={(e) => e.stopPropagation()}
        draggable={false}
        className="max-w-full max-h-[82vh] object-contain rounded-lg select-none"
      />
      <div onClick={(e) => e.stopPropagation()} className="flex flex-col items-center gap-0.5 text-center max-w-2xl">
        <span className="text-[12px] text-white/70 truncate max-w-full">{caption || name}</span>
        {caption && <span className="text-[11px] font-mono text-white/40 truncate max-w-full">{name}</span>}
      </div>
    </div>,
    document.body,
  );
};

const MediaItemView = React.memo(function MediaItemView({
  threadId,
  hostId,
  item,
  caption,
}: {
  threadId?: string;
  hostId?: string;
  item: MediaItemData;
  caption?: string;
}) {
  const [url, setUrl] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);
  const [lightboxOpen, setLightboxOpen] = useState(false);
  const video = isVideoMedia(item);

  useEffect(() => {
    setFailed(false);
    setUrl(null);
    if (video && !hostId) return;
    const resolve = hostId
      ? (tid: string, mid: string) => peerApp().ResolveRemoteMedia?.(hostId, tid, mid) ?? Promise.resolve('')
      : mediaBindings()?.ResolveShownMedia;
    if (!resolve || !item.id) {
      setFailed(true);
      return;
    }
    let cancelled = false;
    resolve(threadId || '', item.id)
      .then((resolved) => {
        if (cancelled) return;
        if (!resolved) setFailed(true);
        else setUrl(resolved);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, [threadId, hostId, item.id, video]);

  if (video) {
    const size = formatMediaSize(item.size);
    if (hostId) {
      if (failed) {
        return (
          <div
            title={item.path}
            className="inline-flex items-center gap-1.5 py-1 text-[11.5px] text-current/40 select-none"
          >
            <MaterialIcon name="play_arrow" size={14} className="shrink-0" />
            <span className="truncate max-w-[260px]">{item.name}</span>
            {size && <span className="text-[10.5px] tabular-nums text-current/30">{size}</span>}
          </div>
        );
      }
      if (!url) {
        return (
          <div className="inline-flex items-center gap-1.5 py-1 text-[11.5px] text-current/35 select-none">
            <MaterialIcon name="play_arrow" size={14} className="shrink-0" />
            <span className="truncate max-w-[220px]">{item.name}</span>
          </div>
        );
      }
      const downloadUrl = url.includes('?') ? `${url}&download=1` : `${url}?download=1`;
      return (
        <div className="flex flex-col gap-1.5 max-w-[520px]">
          <video
            src={url}
            controls
            playsInline
            preload="metadata"
            onError={() => setFailed(true)}
            className="block w-full max-h-[340px] rounded-lg bg-black/40 object-contain"
          />
          <div className="flex items-center justify-between gap-3 text-[11.5px]">
            <span className="truncate text-white/60" title={item.path}>
              {item.name}
              {size ? <span className="ml-2 tabular-nums text-white/40">{size}</span> : null}
            </span>
            <a
              href={downloadUrl}
              download={item.name}
              className="shrink-0 text-white/60 hover:text-white transition-colors"
            >
              Download
            </a>
          </div>
        </div>
      );
    }
    return (
      <button
        type="button"
        title={item.path}
        onClick={() => openArtifact({ path: item.path, title: item.name })}
        className="group/video inline-flex items-center gap-2 py-1 text-[12.5px] text-current/80 hover:text-current transition-colors cursor-pointer"
      >
        <span className="flex h-[26px] w-[26px] shrink-0 items-center justify-center rounded-full bg-current/[0.1] group-hover/video:bg-current/[0.16] transition-colors">
          <MaterialIcon name="play_arrow" size={15} />
        </span>
        <span className="truncate max-w-[320px] underline underline-offset-2 decoration-current/30">{item.name}</span>
        {size && <span className="text-[11px] tabular-nums text-current/40">{size}</span>}
      </button>
    );
  }

  if (failed) {
    const size = formatMediaSize(item.size);
    return (
      <div
        title={item.path}
        className="inline-flex items-center gap-1.5 py-1 text-[11.5px] text-current/40 select-none"
      >
        <MaterialIcon name="image" size={14} className="shrink-0" />
        <span className="truncate max-w-[260px]">{item.name}</span>
        {size && <span className="text-[10.5px] tabular-nums text-current/30">{size}</span>}
      </div>
    );
  }

  if (!url) {
    return (
      <div className="inline-flex items-center gap-1.5 py-1 text-[11.5px] text-current/35 select-none">
        <MaterialIcon name="image" size={14} className="shrink-0" />
        <span className="truncate max-w-[220px]">{item.name}</span>
      </div>
    );
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setLightboxOpen(true)}
        title={item.name}
        className="block rounded-lg overflow-hidden bg-black/20 cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-white/30"
      >
        <img
          src={url}
          alt={caption || item.name}
          loading="lazy"
          draggable={false}
          onError={() => setFailed(true)}
          className="block max-w-[260px] max-h-[180px] object-contain opacity-95 hover:opacity-100 transition-opacity duration-150"
        />
      </button>
      {lightboxOpen && (
        <MediaLightbox
          src={url}
          name={item.name}
          caption={caption}
          onClose={() => setLightboxOpen(false)}
        />
      )}
    </>
  );
});

export const MediaBlock = React.memo(function MediaBlock({
  threadId,
  hostId,
  items,
  caption,
}: {
  threadId?: string;
  hostId?: string;
  items: MediaItemData[];
  caption?: string;
}) {
  return (
    <div className="flex flex-col items-start gap-1.5 py-0.5 font-(family-name:--app-font)">
      <div className="flex flex-wrap items-start gap-2">
        {items.map((item) => (
          <MediaItemView key={item.id} threadId={threadId} hostId={hostId} item={item} caption={caption} />
        ))}
      </div>
      {caption && (
        <span className="text-[11.5px] leading-snug text-current/55 select-text max-w-[520px]">
          {caption}
        </span>
      )}
    </div>
  );
});
