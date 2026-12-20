import React, { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { FileText, X } from '../common/icons';
import { PreviewAttachment } from '../../../wailsjs/go/main/App';
import { BotFileRef } from './types';

function isImageRef(file: BotFileRef): boolean {
  if (file.mime?.startsWith('image/')) return true;
  return /\.(png|jpe?g|gif|webp|bmp|svg)$/i.test(file.path || file.name || '');
}

function fileDisplayName(file: BotFileRef): string {
  if (file.name) return file.name;
  const parts = (file.path || '').split(/[\\/]/);
  return parts[parts.length - 1] || 'file';
}

const FilePreviewChip: React.FC<{
  file: BotFileRef;
  isLight: boolean;
  onOpen: (src: string, name: string) => void;
}> = ({ file, isLight, onOpen }) => {
  const isImage = isImageRef(file);
  const [src, setSrc] = useState<string | null>(null);

  useEffect(() => {
    if (!isImage || !file.path) return;
    let active = true;
    PreviewAttachment(file.path)
      .then((data) => {
        if (active) setSrc(data || null);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [file.path, isImage]);

  const name = fileDisplayName(file);
  if (isImage && src) {
    return (
      <button
        type="button"
        onClick={() => onOpen(src, name)}
        title={name}
        className="w-20 h-20 rounded-[10px] overflow-hidden cursor-zoom-in transition-transform duration-150 hover:scale-[1.02] bg-white/[0.04]"
      >
        <img src={src} alt={name} className="w-full h-full object-cover" />
      </button>
    );
  }

  return (
    <div
      className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-[10px] text-[11.5px] ${
        isLight ? 'bg-black/[0.06] text-black/75' : 'bg-white/[0.07] text-white/75'
      }`}
    >
      <FileText size={12} className="opacity-65 shrink-0" />
      <span className="truncate max-w-[160px]">{name}</span>
    </div>
  );
};

export const BotFileChips: React.FC<{
  files?: BotFileRef[];
  isLight: boolean;
  align?: 'start' | 'end';
}> = ({ files, isLight, align = 'end' }) => {
  const [lightbox, setLightbox] = useState<{ src: string; name: string } | null>(null);
  if (!files || files.length === 0) return null;

  return (
    <>
      <div className={`flex flex-wrap gap-1.5 max-w-[78%] ${align === 'end' ? 'justify-end' : 'justify-start'}`}>
        {files.map((f, idx) => (
          <FilePreviewChip
            key={`${f.path}-${idx}`}
            file={f}
            isLight={isLight}
            onOpen={(src, name) => setLightbox({ src, name })}
          />
        ))}
      </div>
      {lightbox &&
        createPortal(
          <div
            className="fixed inset-0 z-[9999] bg-black/80 flex items-center justify-center p-6"
            onClick={() => setLightbox(null)}
          >
            <button
              type="button"
              onClick={() => setLightbox(null)}
              className="absolute top-4 right-4 p-2 rounded-full text-white/70 hover:text-white cursor-pointer"
              aria-label="Close preview"
            >
              <X size={18} />
            </button>
            <img
              src={lightbox.src}
              alt={lightbox.name}
              className="max-w-[90vw] max-h-[86vh] rounded-[12px] object-contain"
              onClick={(e) => e.stopPropagation()}
            />
          </div>,
          document.body,
        )}
    </>
  );
};
