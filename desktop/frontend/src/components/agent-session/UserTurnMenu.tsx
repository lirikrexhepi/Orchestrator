import { Button, ContextMenu } from '../../kit';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import { MaterialIcon } from '../common/icons';
import { useTheme } from '../../themes';

export interface UserTurnMenuProps {
  turnId?: string;
  getDelete: () => ((turnId: string) => Promise<void> | void) | undefined;
  children: React.ReactNode;
}

const MENU_WIDTH = 248;

export const UserTurnMenu: React.FC<UserTurnMenuProps> = ({ turnId, getDelete, children }) => {
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const [menu, setMenu] = useState<{ x: number; y: number; canDelete: boolean } | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);

  const close = useCallback(() => {
    setMenu(null);
    setConfirming(false);
  }, []);

  if (!turnId) return <>{children}</>;

  const onContextMenu = (event: React.MouseEvent) => {
    if (window.getSelection()?.toString()) return;
    event.preventDefault();
    event.stopPropagation();
    setConfirming(false);
    setMenu({
      x: Math.min(event.clientX, window.innerWidth - MENU_WIDTH - 8),
      y: Math.min(event.clientY, window.innerHeight - 96),
      canDelete: Boolean(getDelete()),
    });
  };

  const onDelete = async () => {
    const remove = getDelete();
    if (!remove || busy) return;
    if (!confirming) {
      setConfirming(true);
      return;
    }
    setBusy(true);
    try {
      await remove(turnId);
    } finally {
      setBusy(false);
      close();
    }
  };

  const muted = isLight ? 'text-black/45' : 'text-white/45';

  return (
    <div className="contents" onContextMenu={onContextMenu}>
      {children}
      <ContextMenu at={menu} onClose={close} width={MENU_WIDTH} className="p-[5px]">
            {menu?.canDelete ? (
              <Button
                onClick={onDelete}
                disabled={busy}
                variant="ghost"
                className="flex w-full items-start gap-2.5 rounded-[10px] px-2.5 py-2 text-left"
              >
                <span className="mt-[1px] inline-flex text-rose-500">
                  <MaterialIcon name={busy ? 'hourglass_empty' : 'delete'} size={15} />
                </span>
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className="text-[12.5px] font-medium text-rose-500">
                    {busy ? 'Deleting…' : confirming ? 'Click again to delete' : 'Delete message and reply'}
                  </span>
                  <span className={`text-[11px] leading-snug ${muted}`}>
                    The agent will forget this message was ever sent.
                  </span>
                </span>
              </Button>
            ) : (
              <div className={`px-2.5 py-2 text-[12px] ${muted}`}>Wait for the agent to finish to delete this message.</div>
            )}
      </ContextMenu>
    </div>
  );
};
