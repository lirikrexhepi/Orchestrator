import { Button, ContextMenu } from '../../kit';
import React, { useEffect, useState, useMemo } from 'react';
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
    if (menu) setCopiedAction(null);
  }, [menu]);

  const source = menu?.dataUrl || menu?.path || '';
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
    if (!menu?.path) return;
    await navigator.clipboard.writeText(menu?.path);
    setCopiedAction('path');
    setTimeout(onClose, 250);
  };

  const handleReveal = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!menu?.path) return;
    await actions?.RevealInExplorer?.(menu?.path);
    onClose();
  };

  const handleOpen = (e: React.MouseEvent) => {
    e.stopPropagation();
    openArtifact({ path: menu?.path, dataUrl: menu?.dataUrl, title: menu?.title });
    onClose();
  };

  const at = useMemo(
    () => (menu ? { x: Math.min(menu.x, window.innerWidth - 196), y: Math.min(menu.y, window.innerHeight - 160) } : null),
    [menu],
  );

  return (
    <ContextMenu at={at} onClose={onClose} layer={120} radius={16} className="min-w-[176px] p-[5px] flex flex-col gap-0.5 text-[12px] text-white/85">
      <Button
        onClick={handleOpen}
        variant="ghost"
        tone="normal"
        className="w-full px-2.5 py-1.5 rounded-[10px] flex items-center gap-2 text-left"
      >
        <MaterialIcon name="open_in_full" className="text-[14px] text-white/55" />
        <span>Open in Viewer</span>
      </Button>

      {menu?.isImage && source && actions?.CopyImageToClipboard && (
        <Button
          onClick={handleCopyImage}
          variant="ghost"
          tone="normal"
          className="w-full px-2.5 py-1.5 rounded-[10px] flex items-center gap-2 text-left"
        >
          <MaterialIcon name={copiedAction === 'image' ? 'check' : 'content_copy'} className="text-[14px] text-white/55" />
          <span>{copiedAction === 'image' ? 'Copied Image' : 'Copy Image'}</span>
        </Button>
      )}

      {menu?.path && (
        <>
          <Button
            onClick={handleCopyPath}
            variant="ghost"
            tone="normal"
            className="w-full px-2.5 py-1.5 rounded-[10px] flex items-center gap-2 text-left"
          >
            <MaterialIcon name={copiedAction === 'path' ? 'check' : 'link'} className="text-[14px] text-white/55" />
            <span>{copiedAction === 'path' ? 'Copied Path' : 'Copy Path'}</span>
          </Button>

          <Button
            onClick={handleReveal}
            variant="ghost"
            tone="normal"
            className="w-full px-2.5 py-1.5 rounded-[10px] flex items-center gap-2 text-left"
          >
            <MaterialIcon name="folder_open" className="text-[14px] text-white/55" />
            <span>Reveal in Explorer</span>
          </Button>
        </>
      )}
    </ContextMenu>
  );
};
