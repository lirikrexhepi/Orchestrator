import React, { createContext, useContext, useEffect, useRef, useState } from 'react';
import { motion } from 'motion/react';
import { Button, Segments } from '../../kit';
import orchestratorLogo from '../../assets/logo/app-icons/blue-base.png';
import { BotAvatar } from '../bots/BotAvatar';

export type AppMode = 'agents' | 'bots';

export interface ModeDockState {
  mode: AppMode;
  onChange: (mode: AppMode) => void;
  busy?: boolean;
}

export const ModeDockContext = createContext<ModeDockState | null>(null);

const OPEN_AFTER = 60;
const CLOSE_AFTER = 260;
const MORPH = { type: 'spring', bounce: 0.14, duration: 0.4 } as const;
const CLOSED = { width: 40, height: 4, y: 10 };
const OPENED = { width: 188, height: 32, y: 8 };

export function useModeDock() {
  const state = useContext(ModeDockContext);
  const [open, setOpen] = useState(false);
  const zone = useRef<HTMLDivElement>(null);
  const timer = useRef(0);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const settle = (next: boolean) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setOpen(next), next ? OPEN_AFTER : CLOSE_AFTER);
  };

  const leave = (event: React.PointerEvent) => {
    if (event.buttons === 0) {
      settle(false);
      return;
    }
    window.clearTimeout(timer.current);
    window.addEventListener('pointerup', () => settle(Boolean(zone.current?.matches(':hover'))), { once: true });
  };

  const dock = state && (
    <div
      ref={zone}
      onPointerEnter={() => settle(true)}
      onPointerLeave={leave}
      onFocus={() => settle(true)}
      onBlur={() => settle(false)}
      className="absolute inset-x-0 top-full flex justify-center"
      style={{ height: open ? 48 : 24 }}
    >
      <motion.div
        initial={false}
        animate={open ? OPENED : CLOSED}
        transition={MORPH}
        className={`relative overflow-hidden rounded-full ${open ? 'lg-frost' : 'k-homebar'}`}
      >
        <Segments
          active={state.mode}
          onPick={(mode) => state.onChange(mode as AppMode)}
          role="radiogroup"
          aria-label="Workspace"
          className={`absolute left-1/2 top-1/2 z-10 flex h-[32px] w-[188px] -translate-x-1/2 -translate-y-1/2 p-[3px] transition-opacity duration-150 ${open ? 'opacity-100' : 'opacity-0'}`}
        >
          <ModeButton mode="agents" label="Agents" state={state}>
            <img src={orchestratorLogo} alt="" width={15} height={15} className="rounded-[4px] object-contain" draggable={false} />
          </ModeButton>
          <ModeButton mode="bots" label="Bots" state={state}>
            <BotAvatar icon="cat" size={15} />
            {state.busy && state.mode !== 'bots' && (
              <span className="absolute right-3 top-1/2 h-1.5 w-1.5 -translate-y-1/2 rounded-full bg-emerald-400" />
            )}
          </ModeButton>
        </Segments>
      </motion.div>
    </div>
  );

  return { dock, lift: open ? 24 : 0 };
}

export const ModeDockBar: React.FC<{ className?: string }> = ({ className = '' }) => {
  const { dock, lift } = useModeDock();
  return (
    <div
      className={`relative w-full shrink-0 transition-[height] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] ${className}`}
      style={{ height: 24 + lift }}
    >
      <div className="absolute inset-x-0 top-0 h-0">{dock}</div>
    </div>
  );
};

const ModeButton: React.FC<{ mode: AppMode; label: string; state: ModeDockState; children: React.ReactNode }> = ({
  mode,
  label,
  state,
  children,
}) => {
  const selected = state.mode === mode;
  return (
    <Button
      role="radio"
      aria-checked={selected}
      aria-label={label}
      data-segment={mode}
      tone={selected ? 'strong' : 'muted'}
      onClick={() => {
        if (!selected) state.onChange(mode);
      }}
      className="relative flex h-full flex-1 basis-0 items-center justify-center gap-1.5 rounded-full text-[12px] font-medium tracking-tight"
    >
      {children}
      {label}
    </Button>
  );
};
