import { Button } from '../../kit';
import React, { useCallback, useEffect, useState } from 'react';
import {
  Quit,
  WindowIsMaximised,
  WindowMinimise,
  WindowToggleMaximise,
} from '../../../wailsjs/runtime/runtime';

/**
 * Window chrome for a frameless window.
 *
 * The strip itself is transparent so the wallpaper runs to the top edge; only
 * the controls are drawn. Everything else in the strip is a drag region, which
 * is what replaces the title bar the OS no longer provides.
 */
export interface TitleBarProps {
  children?: React.ReactNode;
}

export const TitleBar: React.FC<TitleBarProps> = ({ children }) => {
  const [isMaximised, setMaximised] = useState(false);
  const [isActive, setActive] = useState(() => document.hasFocus());

  useEffect(() => {
    const update = () => setActive(document.hasFocus());
    window.addEventListener('focus', update);
    window.addEventListener('blur', update);
    return () => {
      window.removeEventListener('focus', update);
      window.removeEventListener('blur', update);
    };
  }, []);

  const syncMaximised = useCallback(() => {
    void WindowIsMaximised()
      .then(setMaximised)
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    syncMaximised();
    // The window can also be maximised by snapping or a double-click on the
    // drag strip, neither of which routes through the button below.
    window.addEventListener('resize', syncMaximised);
    return () => window.removeEventListener('resize', syncMaximised);
  }, [syncMaximised]);

  const toggleMaximise = useCallback(() => {
    WindowToggleMaximise();
    // The runtime reports the old value if asked immediately, so the read waits
    // for the resize to land.
    window.setTimeout(syncMaximised, 60);
  }, [syncMaximised]);

  return (
    <div className="fixed top-0 left-0 right-0 h-[52px] z-[60] flex items-center pointer-events-none select-none">
      {/* Full-width drag surface (stopping before the traffic lights). Double-click toggles maximise. */}
      <div
        className="absolute left-[74px] right-0 top-0 h-[48px] pointer-events-auto"
        style={{ ['--wails-draggable' as string]: 'drag' }}
        onDoubleClick={toggleMaximise}
      />

      {/* Center: Top Dynamic Island */}
      {children && (
        <div
          className="absolute left-1/2 -translate-x-1/2 top-3 z-20 pointer-events-auto flex items-center justify-center"
          style={{ ['--wails-draggable' as string]: 'no-drag' }}
        >
          {children}
        </div>
      )}

      {/* Traffic lights: left-aligned above the navigation rail */}
      <div
        data-idle={isActive ? undefined : ''}
        className="k-lights fixed left-[15px] top-[15px] flex items-center gap-2 pointer-events-auto z-50"
        style={{ ['--wails-draggable' as string]: 'no-drag' }}
      >
        <TrafficLight
          label="Close"
          glyph="M3.6 3.6l4.8 4.8M8.4 3.6L3.6 8.4"
          onClick={Quit}
          className="bg-[#ff5f57]"
        />
        <TrafficLight
          label="Minimise"
          glyph="M2.9 6h6.2"
          onClick={WindowMinimise}
          className="bg-[#febc2e]"
        />
        <TrafficLight
          label={isMaximised ? 'Restore' : 'Maximise'}
          glyph="M6 2.9v6.2M2.9 6h6.2"
          onClick={toggleMaximise}
          className="bg-[#28c840]"
        />
      </div>
    </div>
  );
};

interface TrafficLightProps {
  label: string;
  glyph: string;
  className: string;
  onClick: () => void;
}

/**
 * One 12px macOS-style window control.
 */
const TrafficLight: React.FC<TrafficLightProps> = ({ label, glyph, className, onClick }) => (
  <Button
    title={label}
    aria-label={label}
    onClick={(e) => {
      e.stopPropagation();
      onClick();
    }}
    style={{ ['--wails-draggable' as string]: 'no-drag' }}
    className={`w-[12px] h-[12px] rounded-full ${className}`}
  >
    <svg viewBox="0 0 12 12" width={12} height={12} aria-hidden="true">
      <path d={glyph} />
    </svg>
  </Button>
);

export default TitleBar;
