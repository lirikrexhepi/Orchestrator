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
  moveFloatingBrowserRect,
  placeFloatingBrowserRect,
  resizeFloatingBrowserRect,
  type FloatingBrowserAvoidBounds,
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

export const FloatingBrowserPreview: React.FC<FloatingBrowserPreviewProps> = ({
  threadId,
  sessionId,
  url,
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
  const composerBoundsRef = useRef<FloatingBrowserAvoidBounds | null>(null);
  const sidePanelBoundsRef = useRef<FloatingBrowserAvoidBounds | null>(null);

  const [panelRect, setPanelRect] = useState<FloatingBrowserRect>(DEFAULT_RECT);
  const [menuOpen, setMenuOpen] = useState(false);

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
      const placed = placeFloatingBrowserRect(
        next,
        hostSize(host),
        composerBoundsRef.current,
        sidePanelBoundsRef.current,
      );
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
    let observedSidePanel: HTMLElement | null = null;

    const toRelativeBounds = (el: HTMLElement | null, hostRect: DOMRect): FloatingBrowserAvoidBounds | null => {
      const rect = el?.getBoundingClientRect();
      if (!rect || rect.width <= 0 || rect.height <= 0) return null;
      return {
        left: rect.left - hostRect.left,
        right: rect.right - hostRect.left,
        top: rect.top - hostRect.top,
        bottom: rect.bottom - hostRect.top,
      };
    };

    const measure = () => {
      const hostRect = host.getBoundingClientRect();
      const compBounds = toRelativeBounds(observedComposer, hostRect);
      const sideBounds = toRelativeBounds(observedSidePanel, hostRect);
      composerBoundsRef.current = compBounds;
      sidePanelBoundsRef.current = sideBounds;
      if (interactingRef.current) return;

      const size = hostSize(host);
      if (!hasMeasuredRef.current) {
        hasMeasuredRef.current = true;
        commitPanelRect(initialFloatingBrowserRect(size), host);
        return;
      }

      const placed = placeFloatingBrowserRect(panelRectRef.current, size, compBounds, sideBounds);
      applyPanelRect(placed);
      setPanelRect(placed);
    };

    const resizeObserver = new ResizeObserver(measure);
    const refreshAvoidElements = () => {
      const comp = pane.querySelector<HTMLElement>('[data-floating-composer-avoid="true"]');
      const side = document.querySelector<HTMLElement>('[data-floating-sidepanel-avoid="true"]');
      if (comp !== observedComposer) {
        if (observedComposer) resizeObserver.unobserve(observedComposer);
        observedComposer = comp;
        if (comp) resizeObserver.observe(comp);
      }
      if (side !== observedSidePanel) {
        if (observedSidePanel) resizeObserver.unobserve(observedSidePanel);
        observedSidePanel = side;
        if (side) resizeObserver.observe(side);
      }
      measure();
    };

    resizeObserver.observe(host);
    refreshAvoidElements();
    const paneObserver = new MutationObserver(refreshAvoidElements);
    paneObserver.observe(pane, { childList: true, subtree: true });
    const bodyObserver = new MutationObserver(refreshAvoidElements);
    bodyObserver.observe(document.body, { childList: true });

    return () => {
      resizeObserver.disconnect();
      paneObserver.disconnect();
      bodyObserver.disconnect();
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
      applyPanelRect(
        placeFloatingBrowserRect(next, size, composerBoundsRef.current, sidePanelBoundsRef.current),
      );
    };

    document.body.style.cursor = cursor;
    document.body.style.userSelect = 'none';
    window.addEventListener('pointermove', onMove, true);
    window.addEventListener('pointerup', finish, true);
    window.addEventListener('pointercancel', finish, true);
    activeCleanupRef.current = finish;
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
    const startRect = panelRectRef.current;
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
        commitPanelRect(panelRectRef.current, host);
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
      const next = moveFloatingBrowserRect(startRect, delta, size);
      applyPanelRect(
        placeFloatingBrowserRect(next, size, composerBoundsRef.current, sidePanelBoundsRef.current),
      );
    };

    window.addEventListener('pointermove', onMove, true);
    window.addEventListener('pointerup', onUp, true);
    window.addEventListener('pointercancel', onAbort, true);
    activeCleanupRef.current = onAbort;
  };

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
        className="pointer-events-auto absolute flex flex-col overflow-visible rounded-2xl border border-white/[0.12] bg-[#0d0d10]/95 shadow-[0_18px_48px_rgba(0,0,0,0.68)] backdrop-blur-xl"
      >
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
            className="w-full h-full pointer-events-none"
          />
        </div>

        <div
          role="presentation"
          title="Drag to move preview"
          onPointerDown={(e) => startDrag(e, false)}
          className="absolute inset-0 z-40 rounded-[inherit] cursor-grab active:cursor-grabbing"
        />

        <div ref={controlsRef} className="pointer-events-auto absolute right-2 top-2 z-[70]">
          <div className="flex items-center gap-0.5 rounded-full border border-white/12 bg-[#141418]/92 p-0.5 text-white/75 shadow-md backdrop-blur-xl">
            <button
              type="button"
              aria-label="Floating preview options"
              aria-expanded={menuOpen}
              title="Drag to move · Click for options"
              onPointerDown={(e) => startDrag(e, true)}
              className="w-6 h-6 rounded-full flex items-center justify-center hover:bg-white/10 hover:text-white transition-colors cursor-grab active:cursor-grabbing"
            >
              <MoreHorizontal size={14} strokeWidth={1.9} />
            </button>

            {menuOpen && (
              <div className="flex items-center gap-0.5 pr-0.5">
                <button
                  type="button"
                  aria-label="Dock browser to sidebar"
                  title="Put back on sidebar"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={(e) => {
                    e.stopPropagation();
                    setMenuOpen(false);
                    onDockToSidebar();
                  }}
                  className="w-6 h-6 rounded-full flex items-center justify-center text-white/80 hover:bg-white/12 hover:text-white transition-colors cursor-pointer"
                >
                  <PanelRight size={13} strokeWidth={1.85} />
                </button>
                <button
                  type="button"
                  aria-label="Close floating preview"
                  title="Close preview"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={(e) => {
                    e.stopPropagation();
                    setMenuOpen(false);
                    onClose();
                  }}
                  className="w-6 h-6 rounded-full flex items-center justify-center text-white/70 hover:bg-white/12 hover:text-white transition-colors cursor-pointer"
                >
                  <X size={13} strokeWidth={1.9} />
                </button>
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
