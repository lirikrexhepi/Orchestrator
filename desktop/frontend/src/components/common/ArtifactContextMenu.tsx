import React, { useEffect, useState } from 'react';
import { MaterialIcon } from './icons';
import { openArtifact } from '../overlay/artifactStore';

export interface ArtifactContextState {
  x: number;
  y: number;
  path?: string;
  dataUrl?: string;
  title?: string;
  isImage?: boolean;
}

interface ArtifactContextMenuProps {
  menu: ArtifactContextState | null;
  onClose: () => void;
}

interface AppClipboardBindings {
  CopyImageToClipboard?: (source: string) => Promise<void>;
  RevealInExplorer?: (rawPath: string) => Promise<void>;
}

export function getAppArtifactActions(): AppClipboardBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: AppClipboardBindings } } })?.go?.main?.App;
}

export const ArtifactContextMenu: React.FC<ArtifactContextMenuProps> = ({ menu, onClose }) => {
  const [copiedAction, setCopiedAction] = useState<'image' | 'path' | null>(null);

  useEffect(() => {
    if (!menu) return;
    setCopiedAction(null);
    const close = () => onClose();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('click', close);
    window.addEventListener('contextmenu', close);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('click', close);
      window.removeEventListener('contextmenu', close);
      window.removeEventListener('keydown', onKey);
    };
  }, [menu, onClose]);

  if (!menu) return null;

  const source = menu.dataUrl || menu.path || '';
  const actions = getAppArtifactActions();

  const handleCopyImage = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!source || !actions?.CopyImageToClipboard) return;
    try {
      await actions.CopyImageToClipboard(source);
      setCopiedAction('image');
      setTimeout(onClose, 300);
    } catch (err) {
      console.error('Copy image failed:', err);
      onClose();
    }
  };

  const handleCopyPath = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!menu.path) return;
    await navigator.clipboard.writeText(menu.path);
    setCopiedAction('path');
    setTimeout(onClose, 250);
  };

  const handleReveal = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!menu.path) return;
    await actions?.RevealInExplorer?.(menu.path);
    onClose();
  };

  const handleOpen = (e: React.MouseEvent) => {
    e.stopPropagation();
    openArtifact({ path: menu.path, dataUrl: menu.dataUrl, title: menu.title });
    onClose();
  };

  const left = Math.min(menu.x, window.innerWidth - 196);
  const top = Math.min(menu.y, window.innerHeight - 160);

  return (
    <div
      style={{ left, top }}
      onClick={(e) => e.stopPropagation()}
      onContextMenu={(e) => e.preventDefault()}
      className="fixed z-[120] min-w-[176px] p-1 rounded-[11px] bg-[#141414]/95 backdrop-blur-xl border border-white/12 shadow-[0_14px_36px_rgba(0,0,0,0.6)] flex flex-col gap-0.5 text-[12px] text-white/85 select-none"
    >
      <button
        type="button"
        onClick={handleOpen}
        className="w-full px-2.5 py-1.5 rounded-[7px] flex items-center gap-2 text-left hover:bg-white/[0.08] text-white/90 transition-colors cursor-pointer"
      >
        <MaterialIcon name="open_in_full" className="text-[14px] text-white/55" />
        <span>Open in Viewer</span>
      </button>

      {menu.isImage && source && actions?.CopyImageToClipboard && (
        <button
          type="button"
          onClick={handleCopyImage}
          className="w-full px-2.5 py-1.5 rounded-[7px] flex items-center gap-2 text-left hover:bg-white/[0.08] text-white/90 transition-colors cursor-pointer"
        >
          <MaterialIcon name={copiedAction === 'image' ? 'check' : 'content_copy'} className="text-[14px] text-white/55" />
          <span>{copiedAction === 'image' ? 'Copied Image' : 'Copy Image'}</span>
        </button>
      )}

      {menu.path && (
        <>
          <button
            type="button"
            onClick={handleCopyPath}
            className="w-full px-2.5 py-1.5 rounded-[7px] flex items-center gap-2 text-left hover:bg-white/[0.08] text-white/90 transition-colors cursor-pointer"
          >
            <MaterialIcon name={copiedAction === 'path' ? 'check' : 'link'} className="text-[14px] text-white/55" />
            <span>{copiedAction === 'path' ? 'Copied Path' : 'Copy Path'}</span>
          </button>

          <button
            type="button"
            onClick={handleReveal}
            className="w-full px-2.5 py-1.5 rounded-[7px] flex items-center gap-2 text-left hover:bg-white/[0.08] text-white/90 transition-colors cursor-pointer"
          >
            <MaterialIcon name="folder_open" className="text-[14px] text-white/55" />
            <span>Reveal in Explorer</span>
          </button>
        </>
      )}
    </div>
  );
};
