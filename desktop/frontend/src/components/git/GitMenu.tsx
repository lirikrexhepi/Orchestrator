import { Popover } from '../../kit';
import React, { useEffect, useRef, useState } from 'react';

export interface GitMenuProps {
  trigger: (open: boolean, toggle: () => void) => React.ReactNode;
  onOpen?: () => void;
  width?: number;
  align?: 'left' | 'right';
  children: (close: () => void) => React.ReactNode;
}

export const GitMenu: React.FC<GitMenuProps> = ({
  trigger,
  onOpen,
  width = 260,
  align = 'left',
  children,
}) => {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const away = (event: MouseEvent) => {
      if (root.current && !root.current.contains(event.target as Node)) setOpen(false);
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.stopPropagation();
        setOpen(false);
      }
    };
    window.addEventListener('mousedown', away);
    window.addEventListener('keydown', escape, true);
    return () => {
      window.removeEventListener('mousedown', away);
      window.removeEventListener('keydown', escape, true);
    };
  }, [open]);

  const toggle = () => {
    setOpen((value) => {
      if (!value) onOpen?.();
      return !value;
    });
  };

  return (
    <div ref={root} className="relative">
      {trigger(open, toggle)}
      <Popover
        open={open}
        origin={[align === 'right' ? 1 : 0, 0]}
        radius={12}
        style={{ width }}
        className={`absolute top-[calc(100%+6px)] z-50 ${align === 'right' ? 'right-0' : 'left-0'}`}
        bodyClassName="p-px overflow-hidden"
      >
        {children(() => setOpen(false))}
      </Popover>
    </div>
  );
};

export default GitMenu;
