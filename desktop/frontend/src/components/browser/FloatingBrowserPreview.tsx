import { animate } from 'motion/react';
import { IconButton } from '../../kit';
import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { CdpBrowserSurface } from './CdpBrowserSurface';
import { MoreHorizontal, PanelRight, X } from '../common/icons';
import {
  FLOATING_BROWSER_DEFAULT_SIZE,
  FLOATING_BROWSER_MARGIN_PX,
  FLOATING_BROWSER_TOP_INSET_PX,
  floatingBrowserResizeCursor,
  initialFloatingBrowserRect,
  isFloatingBrowserDragGesture,
  dragFloatingBrowserRect,
  moveFloatingBrowserRect,
  throwDistance,
  placeFloatingBrowserRect,
  resizeFloatingBrowserRect,
  type FloatingBrowserComposerBounds,
  type FloatingBrowserHostSize,
  type FloatingBrowserRect,
  type FloatingBrowserResizeEdge,
} from './floatingBrowserLogic';

export interface FloatingBrowserPreviewProps {
  threadId: string;
  sessionId?: string;
  url: string;
  title?: string;
  agentActive?: boolean;
  onDockToSidebar: () => void;
  onClose: () => void;
}

const DEFAULT_RECT: FloatingBrowserRect = {
  left: FLOATING_BROWSER_MARGIN_PX,
  top: FLOATING_BROWSER_TOP_INSET_PX,
  ...FLOATING_BROWSER_DEFAULT_SIZE,
};

const RESIZE_HANDLES: ReadonlyArray<{
  edge: FloatingBrowserResizeEdge;
  className: string;
}> = [
  { edge: 'n', className: 'absolute -top-2 inset-x-4 h-4 cursor-ns-resize' },
  { edge: 'e', className: 'absolute -right-2 inset-y-4 w-4 cursor-ew-resize' },
  { edge: 's', className: 'absolute -bottom-2 inset-x-4 h-4 cursor-ns-resize' },
  { edge: 'w', className: 'absolute -left-2 inset-y-4 w-4 cursor-ew-resize' },
  { edge: 'ne', className: 'absolute -right-2 -top-2 w-5 h-5 cursor-nesw-resize' },
  { edge: 'nw', className: 'absolute -left-2 -top-2 w-5 h-5 cursor-nwse-resize' },
  { edge: 'se', className: 'absolute -bottom-2 -right-2 w-5 h-5 cursor-nwse-resize' },
  { edge: 'sw', className: 'absolute -bottom-2 -left-2 w-5 h-5 cursor-nesw-resize' },
];

function hostSize(host: HTMLElement): FloatingBrowserHostSize {
  const rect = host.getBoundingClientRect();
  return {
    width: host.clientWidth || rect.width,
    height: host.clientHeight || rect.height,
  };
}

function hostDisplayLabel(rawUrl: string, title?: string): string {
  if (title && title !== 'New Tab' && title !== 'Browser') return title;
  try {
    const parsed = new URL(rawUrl);
    return parsed.host || rawUrl;
  } catch {
    return rawUrl || 'Browser';
  }
}

export const FloatingBrowserPreview: React.FC<FloatingBrowserPreviewProps> = ({
  threadId,
  sessionId,
  url,
  title,
  agentActive = false,
  onDockToSidebar,
  onClose,
}) => {
  const hostRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const controlsRef = useRef<HTMLDivElement>(null);
  const activeCleanupRef = useRef<(() => void) | null>(null);
  const interactingRef = useRef(false);
  const didDragRef = useRef(false);
  const hasMeasuredRef = useRef(false);
  const panelRectRef = useRef<FloatingBrowserRect>(DEFAULT_RECT);
  const composerBoundsRef = useRef<FloatingBrowserComposerBounds | null>(null);

  const [panelRect, setPanelRect] = useState<FloatingBrowserRect>(DEFAULT_RECT);
  const [menuOpen, setMenuOpen] = useState(false);
  const [liveState, setLiveState] = useState<{ url: string; title: string; loading: boolean }>({
    url,
    title: title || '',
    loading: false,
  });

  useEffect(() => {
    setLiveState((prev) => ({
      url: url || prev.url,
      title: title || prev.title,
      loading: prev.loading,
    }));
  }, [url, title]);

  const applyPanelRect = useCallback((rect: FloatingBrowserRect) => {
    if (rect.width > 0) panelRectRef.current = rect;
    const panel = panelRef.current;
    if (panel) {
      panel.style.display = rect.width === 0 ? 'none' : '';
      panel.style.left = `${rect.left}px`;
      panel.style.top = `${rect.top}px`;
      panel.style.width = `${rect.width}px`;
      panel.style.height = `${rect.height}px`;
    }
  }, []);

  const commitPanelRect = useCallback(
    (next: FloatingBrowserRect, host: HTMLElement) => {
      const placed = placeFloatingBrowserRect(next, hostSize(host), composerBoundsRef.current);
      applyPanelRect(placed);
      setPanelRect(placed);
    },
    [applyPanelRect],
  );

  useLayoutEffect(() => {
    const host = hostRef.current;
    const pane = host?.parentElement;
    if (!host || !pane) return;

    let observedComposer: HTMLElement | null = null;

    const measure = () => {
      const hostRect = host.getBoundingClientRect();
      const compRect = observedComposer?.getBoundingClientRect();
      const bounds: FloatingBrowserComposerBounds | null =
        compRect && compRect.width > 0 && compRect.height > 0
          ? {
              left: compRect.left - hostRect.left,
              right: compRect.right - hostRect.left,
              top: compRect.top - hostRect.top,
              bottom: compRect.bottom - hostRect.top,
            }
          : null;
      composerBoundsRef.current = bounds;
      if (interactingRef.current) return;

      const size = hostSize(host);
      if (!hasMeasuredRef.current) {
        hasMeasuredRef.current = true;
        const initial = initialFloatingBrowserRect(size);
        if (bounds) {
          initial.top = Math.min(
            initial.top,
            bounds.top - initial.height - FLOATING_BROWSER_MARGIN_PX,
          );
        }
        commitPanelRect(initial, host);
        return;
      }

      const current = panelRectRef.current;
      const placed = placeFloatingBrowserRect(current, size, bounds);
      applyPanelRect(placed);
      setPanelRect(placed);
    };

    const resizeObserver = new ResizeObserver(measure);
    const refreshComposer = () => {
      const comp = pane.querySelector<HTMLElement>('[data-floating-composer-avoid="true"]');
      if (comp === observedComposer) return;
      if (observedComposer) resizeObserver.unobserve(observedComposer);
      observedComposer = comp;
      if (comp) resizeObserver.observe(comp);
      measure();
    };

    resizeObserver.observe(host);
    refreshComposer();
    const mutationObserver = new MutationObserver(refreshComposer);
    mutationObserver.observe(pane, { childList: true, subtree: true });

    return () => {
      resizeObserver.disconnect();
      mutationObserver.disconnect();
    };
  }, [applyPanelRect, commitPanelRect]);

  useEffect(() => {
    return () => {
      activeCleanupRef.current?.();
      activeCleanupRef.current = null;
    };
  }, []);

  useEffect(() => {
    if (!menuOpen) return;
    const onPointerDown = (e: PointerEvent) => {
      if (controlsRef.current && !controlsRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenuOpen(false);
    };
    document.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKeyDown, true);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKeyDown, true);
    };
  }, [menuOpen]);

  const startResize = (event: React.PointerEvent<HTMLDivElement>) => {
    const host = hostRef.current;
    if (!host || event.button !== 0) return;

    const target = event.target;
    if (!(target instanceof Element)) return;
    const handle = target.closest<HTMLElement>('[data-floating-resize-edge]');
    const edge = handle?.dataset.floatingResizeEdge as FloatingBrowserResizeEdge | undefined;
    if (!edge) return;

    event.preventDefault();
    event.stopPropagation();
    activeCleanupRef.current?.();

    const startX = event.clientX;
    const startY = event.clientY;
    const startRect = panelRectRef.current;
    const cursor = floatingBrowserResizeCursor(edge);
    const prevCursor = document.body.style.cursor;
    const prevSelect = document.body.style.userSelect;
    let finished = false;
    interactingRef.current = true;

    const finish = () => {
      if (finished) return;
      finished = true;
      interactingRef.current = false;
      window.removeEventListener('pointermove', onMove, true);
      window.removeEventListener('pointerup', finish, true);
      window.removeEventListener('pointercancel', finish, true);
      document.body.style.cursor = prevCursor;
      document.body.style.userSelect = prevSelect;
      if (activeCleanupRef.current === finish) activeCleanupRef.current = null;
      commitPanelRect(panelRectRef.current, host);
    };

    const onMove = (moveEvent: PointerEvent) => {
      const size = hostSize(host);
      const next = resizeFloatingBrowserRect(
        startRect,
        {
          edge,
          deltaX: moveEvent.clientX - startX,
          deltaY: moveEvent.clientY - startY,
        },
        size,
      );
      applyPanelRect(placeFloatingBrowserRect(next, size, composerBoundsRef.current));
    };

    document.body.style.cursor = cursor;
    document.body.style.userSelect = 'none';
    window.addEventListener('pointermove', onMove, true);
    window.addEventListener('pointerup', finish, true);
    window.addEventListener('pointercancel', finish, true);
    activeCleanupRef.current = finish;
  };

  const glide = (host: HTMLElement, vx: number, vy: number) => {
    const from = panelRectRef.current;
    const size = hostSize(host);
    const target = placeFloatingBrowserRect(
      moveFloatingBrowserRect(from, { x: throwDistance(vx), y: throwDistance(vy) }, size),
      size,
      composerBoundsRef.current,
    );
    if (target.width === 0 || matchMedia('(prefers-reduced-motion: reduce)').matches) {
      commitPanelRect(target, host);
      return;
    }
    interactingRef.current = true;
    const live = { ...from };
    const spring = { type: 'spring' as const, stiffness: 210, damping: 25, mass: 1, restDelta: 0.3, restSpeed: 4 };
    const runs = [
      animate(from.left, target.left, { ...spring, velocity: vx, onUpdate: (v) => applyPanelRect(Object.assign(live, { left: v })) }),
      animate(from.top, target.top, { ...spring, velocity: vy, onUpdate: (v) => applyPanelRect(Object.assign(live, { top: v })) }),
    ];
    const stop = () => {
      for (const run of runs) run.stop();
      interactingRef.current = false;
      if (activeCleanupRef.current === stop) activeCleanupRef.current = null;
    };
    activeCleanupRef.current = stop;
    void Promise.all(runs).then(() => {
      if (activeCleanupRef.current !== stop) return;
      stop();
      commitPanelRect(target, host);
    });
  };

  const startDrag = (event: React.PointerEvent<HTMLElement>, toggleMenuOnTap = false) => {
    const host = hostRef.current;
    if (!host || event.button !== 0) return;

    event.preventDefault();
    event.stopPropagation();
    activeCleanupRef.current?.();
    didDragRef.current = false;

    const startX = event.clientX;
    const startY = event.clientY;
    const startRect = { ...panelRectRef.current };
    const trail: { x: number; y: number; t: number }[] = [];
    const prevCursor = document.body.style.cursor;
    const prevSelect = document.body.style.userSelect;
    let finished = false;

    const finish = (allowTap: boolean) => {
      if (finished) return;
      finished = true;
      interactingRef.current = false;
      window.removeEventListener('pointermove', onMove, true);
      window.removeEventListener('pointerup', onUp, true);
      window.removeEventListener('pointercancel', onAbort, true);
      document.body.style.cursor = prevCursor;
      document.body.style.userSelect = prevSelect;
      if (activeCleanupRef.current === onAbort) activeCleanupRef.current = null;
      if (didDragRef.current) {
        const now = performance.now();
        const recent = trail.filter((p) => now - p.t < 90);
        const first = recent[0];
        const last = recent[recent.length - 1];
        const span = first && last ? (last.t - first.t) / 1000 : 0;
        const vx = span > 0.008 ? (last.x - first.x) / span : 0;
        const vy = span > 0.008 ? (last.y - first.y) / span : 0;
        glide(host, vx, vy);
        return;
      }
      if (allowTap && toggleMenuOnTap) {
        setMenuOpen((v) => !v);
      }
    };
    const onUp = () => finish(true);
    const onAbort = () => finish(false);

    const onMove = (moveEvent: PointerEvent) => {
      const delta = {
        x: moveEvent.clientX - startX,
        y: moveEvent.clientY - startY,
      };
      if (!didDragRef.current) {
        if (!isFloatingBrowserDragGesture(delta)) return;
        didDragRef.current = true;
        interactingRef.current = true;
        setMenuOpen(false);
        document.body.style.cursor = 'grabbing';
        document.body.style.userSelect = 'none';
      }
      const size = hostSize(host);
      trail.push({ x: moveEvent.clientX, y: moveEvent.clientY, t: performance.now() });
      if (trail.length > 24) trail.shift();
      applyPanelRect(dragFloatingBrowserRect(startRect, delta, size));
    };

    window.addEventListener('pointermove', onMove, true);
    window.addEventListener('pointerup', onUp, true);
    window.addEventListener('pointercancel', onAbort, true);
    activeCleanupRef.current = onAbort;
  };

  const label = hostDisplayLabel(liveState.url || url, liveState.title || title);

  return (
    <div
      ref={hostRef}
      data-floating-browser-host="true"
      className="pointer-events-none absolute inset-0 z-35 overflow-hidden select-none"
    >
      <div
        ref={panelRef}
        role="region"
        aria-label="Floating browser preview"
        onPointerDown={startResize}
        style={{
          display: panelRect.width === 0 ? 'none' : undefined,
          left: `${panelRect.left}px`,
          top: `${panelRect.top}px`,
          width: `${panelRect.width}px`,
          height: `${panelRect.height}px`,
          touchAction: 'none',
        }}
        className="pointer-events-auto absolute flex flex-col overflow-visible rounded-2xl p-px lg-frost"
      >
        {/* Non-interactive guest surface */}
        <div className="relative flex-1 min-h-0 overflow-hidden rounded-[inherit] bg-[#08080a] pointer-events-none">
          <CdpBrowserSurface
            threadId={threadId}
            tabId={sessionId || 'floating'}
            existingSessionId={sessionId}
            initialUrl={url || 'about:blank'}
            paused={false}
            isFocused={false}
            previewOnly
            hideErrorOverlay
            onStateChange={(s) =>
              setLiveState({
                url: s.url || url,
                title: s.title || '',
                loading: s.loading,
              })
            }
            className="w-full h-full pointer-events-none"
          />
        </div>

        {/* Non-interactive drag-to-move shield (prevents direct page clicks until docked) */}
        <div
          role="presentation"
          title="Drag to move preview · Use top-right menu to dock to sidebar"
          onPointerDown={(e) => startDrag(e, false)}
          className="absolute inset-0 z-40 rounded-[inherit] cursor-grab active:cursor-grabbing"
        />

        {/* Subtle top-left live URL / activity pill */}
        <div className="pointer-events-none absolute left-2 top-2 z-50 max-w-[65%] flex items-center gap-1.5 rounded-full lg-frost px-[11px] py-[5px] text-[11px] font-medium text-white/80" data-size="small">
          {(agentActive || liveState.loading) && (
            <span className="w-1.5 h-1.5 rounded-full bg-white/85 animate-pulse shrink-0" />
          )}
          <span className="truncate">{label}</span>
        </div>

        {/* Top-right 3-dots control pill: dock back to sidebar or close */}
        <div ref={controlsRef} className="pointer-events-auto absolute right-2 top-2 z-[70]">
          <div className="flex items-center gap-0.5 rounded-full lg-frost p-[3px] text-white/75" data-size="small">
            <IconButton
              aria-label="Floating preview options"
              aria-expanded={menuOpen}
              title="Drag to move · Click for options"
              onPointerDown={(e) => startDrag(e, true)}
              size={24}
              tone="inherit"
              className="cursor-grab active:cursor-grabbing"
            >
              <MoreHorizontal size={14} strokeWidth={1.9} />
            </IconButton>

            {menuOpen && (
              <div className="flex items-center gap-0.5 pr-0.5">
                <IconButton
                  aria-label="Dock browser to sidebar"
                  title="Put back on sidebar"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={(e) => {
                    e.stopPropagation();
                    setMenuOpen(false);
                    onDockToSidebar();
                  }}
                  size={24}
                  tone="normal"
                >
                  <PanelRight size={13} strokeWidth={1.85} />
                </IconButton>
                <IconButton
                  aria-label="Close floating preview"
                  title="Close preview"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={(e) => {
                    e.stopPropagation();
                    setMenuOpen(false);
                    onClose();
                  }}
                  size={24}
                  tone="normal"
                >
                  <X size={13} strokeWidth={1.9} />
                </IconButton>
              </div>
            )}
          </div>
        </div>

        {/* 8-edge resize handles */}
        {RESIZE_HANDLES.map(({ edge, className }) => (
          <div
            key={edge}
            aria-hidden="true"
            data-floating-resize-edge={edge}
            className={`z-[60] ${className}`}
          />
        ))}
      </div>
    </div>
  );
};
