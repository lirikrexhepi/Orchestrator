import React, { useCallback, useEffect, useRef, useState } from 'react';
import { BrowserClose, BrowserEndpoint, BrowserInspectAt, BrowserListTabs, BrowserOpen } from '../../../wailsjs/go/main/App';
import { DETACHED_VIEWPORT, pickReusableSession, shouldCloseSessionOnUnmount } from './browserSessionLifecycle';
import { browser } from '../../../wailsjs/go/models';
import { CircleAlert, RefreshCw } from '../common/icons';
import { syncUserMarks, type CdpBrowserAction, type CdpBrowserSurfaceProps } from './CdpBrowserSurface';
import { useNativeBrowserSuppressed } from './nativeOverlay';
import { EMPTY_OCCLUSION, scanOcclusion, subscribeOverlayMutations, type OcclusionResult } from './occlusion';

const OCCLUSION_SCAN_INTERVAL_MS = 150;
const FALLBACK_SYNC_INTERVAL_MS = 500;

interface NativeBrowserBindings {
  BrowserSetBounds?: (id: string, x: number, y: number, w: number, h: number, visible: boolean) => Promise<void>;
  BrowserSetViewport?: (
    id: string,
    x: number,
    y: number,
    w: number,
    h: number,
    clipX: number,
    clipY: number,
    clipW: number,
    clipH: number,
    visible: boolean,
    holes: HoleRect[],
  ) => Promise<void>;
  BrowserNavigate?: (id: string, url: string) => Promise<void>;
  BrowserBack?: (id: string) => Promise<void>;
  BrowserForward?: (id: string) => Promise<void>;
  BrowserReload?: (id: string) => Promise<void>;
  BrowserOpenDevTools?: (id: string) => Promise<void>;
  BrowserCaptureSnapshot?: (id: string) => Promise<string>;
}

function nativeApp(): NativeBrowserBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: NativeBrowserBindings } } })?.go?.main?.App;
}

function isClippingOverflow(value: string): boolean {
  return value !== 'visible' && value !== '';
}

function clippingAncestors(el: HTMLElement): HTMLElement[] {
  const out: HTMLElement[] = [];
  let node = el.parentElement;
  while (node && node !== document.body && node !== document.documentElement) {
    const style = getComputedStyle(node);
    if (isClippingOverflow(style.overflowX) || isClippingOverflow(style.overflowY) || style.clipPath !== 'none') {
      out.push(node);
    }
    node = node.parentElement;
  }
  return out;
}

interface HoleRect {
  x: number;
  y: number;
  w: number;
  h: number;
  r: number;
}

interface AgentActionPayload {
  kind: 'move' | 'click' | 'drag_start' | 'drag_move' | 'drag_end' | 'wheel' | 'type' | 'key' | 'navigate' | 'screenshot' | 'active';
  x?: number;
  y?: number;
  toX?: number;
  toY?: number;
  label?: string;
}

export const NativeBrowserSurface: React.FC<CdpBrowserSurfaceProps> = ({
  threadId = '',
  tabId = 'default',
  existingSessionId,
  initialUrl,
  paused = false,
  isFocused = true,
  selectMode = false,
  snapshotMode = false,
  onSelectElement,
  hideErrorOverlay = false,
  externalNav,
  actionRef,
  onStateChange,
  onError,
  onAgentActivity,
  userMarks,
  previewOnly = false,
  className = '',
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const sessionRef = useRef<browser.SessionInfo | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const initialUrlRef = useRef(initialUrl || 'about:blank');
  const pendingNavRef = useRef<string | null>(null);

  const onStateChangeRef = useRef(onStateChange);
  onStateChangeRef.current = onStateChange;
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;
  const onAgentActivityRef = useRef(onAgentActivity);
  onAgentActivityRef.current = onAgentActivity;
  const onSelectElementRef = useRef(onSelectElement);
  onSelectElementRef.current = onSelectElement;

  const overlaySuppressed = useNativeBrowserSuppressed();
  const [sessionId, setSessionId] = useState<string>(existingSessionId || '');
  const [reconnectNonce, setReconnectNonce] = useState(0);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [snapshotDataUrl, setSnapshotDataUrl] = useState<string | null>(null);
  const [hoveredElement, setHoveredElement] = useState<browser.InspectedElement | null>(null);
  const [agentCursor, setAgentCursor] = useState<AgentActionPayload | null>(null);

  const inspectTimerRef = useRef<number | null>(null);
  const fadeTimerRef = useRef<number | null>(null);

  const wantsSnapshotOverlay = Boolean(selectMode || snapshotMode);
  const previewRefreshTimerRef = useRef<number | null>(null);
  const lastPreviewCaptureAtRef = useRef<number>(0);
  const sessionThreadKey = existingSessionId || `${threadId}:${tabId}`;

  const captureScreenshot = useCallback(async (): Promise<string | null> => {
    const id = sessionRef.current?.id;
    if (!id) return null;
    try {
      const data = await nativeApp()?.BrowserCaptureSnapshot?.(id);
      if (!data) return null;
      return data.startsWith('data:') ? data : `data:image/png;base64,${data}`;
    } catch {
      return null;
    }
  }, []);

  const lastSentRef = useRef<string>('');
  const clipAncestorsRef = useRef<{ list: HTMLElement[]; at: number }>({ list: [], at: 0 });
  const occlusionRef = useRef<{ value: OcclusionResult; at: number }>({ value: EMPTY_OCCLUSION, at: 0 });
  const trailingOcclusionTimerRef = useRef<number | null>(null);
  const coverStateRef = useRef<'clear' | 'covered'>('clear');
  const stillTimerRef = useRef<number | null>(null);
  const [stillDataUrl, setStillDataUrl] = useState<string | null>(null);

  const sendViewport = useCallback((id: string, values: number[], visible: boolean, holes: HoleRect[]) => {
    const key = `${id}|${values.join(',')}|${visible ? 1 : 0}|${holes.map((r) => `${r.x},${r.y},${r.w},${r.h},${r.r}`).join(';')}`;
    if (key === lastSentRef.current) return;
    lastSentRef.current = key;
    const app = nativeApp();
    const [x, y, w, h, cx, cy, cw, ch] = values;
    if (app?.BrowserSetViewport) {
      void app.BrowserSetViewport(id, x, y, w, h, cx, cy, cw, ch, visible, holes).catch(() => {});
    } else {
      void app?.BrowserSetBounds?.(id, x, y, w, h, visible)?.catch(() => {});
    }
  }, []);

  const syncBounds = useCallback(() => {
    const id = sessionRef.current?.id;
    const el = containerRef.current;
    if (!id || !el) return;
    if (previewOnly) {
      sendViewport(
        id,
        [
          DETACHED_VIEWPORT.x,
          DETACHED_VIEWPORT.y,
          DETACHED_VIEWPORT.width,
          DETACHED_VIEWPORT.height,
          DETACHED_VIEWPORT.clipX,
          DETACHED_VIEWPORT.clipY,
          DETACHED_VIEWPORT.clipW,
          DETACHED_VIEWPORT.clipH,
        ],
        DETACHED_VIEWPORT.visible,
        DETACHED_VIEWPORT.holes,
      );
      return;
    }

    const now = performance.now();
    if (now - clipAncestorsRef.current.at > 1000) {
      clipAncestorsRef.current = { list: clippingAncestors(el), at: now };
    }

    const rect = el.getBoundingClientRect();
    let left = Math.max(0, rect.left);
    let top = Math.max(0, rect.top);
    let right = Math.min(window.innerWidth, rect.right);
    let bottom = Math.min(window.innerHeight, rect.bottom);
    for (const ancestor of clipAncestorsRef.current.list) {
      const a = ancestor.getBoundingClientRect();
      left = Math.max(left, a.left);
      top = Math.max(top, a.top);
      right = Math.min(right, a.right);
      bottom = Math.min(bottom, a.bottom);
    }

    const shown =
      el.isConnected &&
      (typeof el.checkVisibility === 'function'
        ? el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })
        : el.offsetParent !== null);

    const skipOcclusion = !shown || paused || overlaySuppressed || wantsSnapshotOverlay || Boolean(errorMessage);
    if (skipOcclusion) {
      if (trailingOcclusionTimerRef.current !== null) {
        window.clearTimeout(trailingOcclusionTimerRef.current);
        trailingOcclusionTimerRef.current = null;
      }
      occlusionRef.current = { value: EMPTY_OCCLUSION, at: 0 };
    } else {
      const elapsed = now - occlusionRef.current.at;
      if (elapsed >= OCCLUSION_SCAN_INTERVAL_MS) {
        if (trailingOcclusionTimerRef.current !== null) {
          window.clearTimeout(trailingOcclusionTimerRef.current);
          trailingOcclusionTimerRef.current = null;
        }
        occlusionRef.current = { value: scanOcclusion(el, { left, top, right, bottom }), at: now };
      } else if (trailingOcclusionTimerRef.current === null) {
        trailingOcclusionTimerRef.current = window.setTimeout(() => {
          trailingOcclusionTimerRef.current = null;
          syncBoundsRef.current();
        }, OCCLUSION_SCAN_INTERVAL_MS - elapsed);
      }
    }
    const occlusion = occlusionRef.current.value;

    const dpr = window.devicePixelRatio || 1;
    const x = Math.round(rect.left * dpr);
    const y = Math.round(rect.top * dpr);
    const w = Math.max(0, Math.round(rect.width * dpr));
    const h = Math.max(0, Math.round(rect.height * dpr));
    const cx = Math.round(left * dpr);
    const cy = Math.round(top * dpr);
    const cw = Math.max(0, Math.round((right - left) * dpr));
    const ch = Math.max(0, Math.round((bottom - top) * dpr));

    const visible =
      shown &&
      !paused &&
      !wantsSnapshotOverlay &&
      !overlaySuppressed &&
      !errorMessage &&
      !occlusion.full &&
      w >= 4 &&
      h >= 4 &&
      cw >= 4 &&
      ch >= 4;

    const holes: HoleRect[] = visible
      ? occlusion.holes.map((r) => ({
          x: Math.floor(r.left * dpr),
          y: Math.floor(r.top * dpr),
          w: Math.ceil((r.right - r.left) * dpr),
          h: Math.ceil((r.bottom - r.top) * dpr),
          r: Math.round(r.radius * dpr),
        }))
      : [];

    const covered = shown && !paused && !errorMessage && (overlaySuppressed || occlusion.full || holes.length > 0);
    const nextCover = covered ? 'covered' : 'clear';
    if (nextCover !== coverStateRef.current) {
      coverStateRef.current = nextCover;
      if (stillTimerRef.current !== null) {
        window.clearTimeout(stillTimerRef.current);
        stillTimerRef.current = null;
      }
      if (covered) {
        void captureScreenshot().then((url) => {
          if (url && coverStateRef.current === 'covered') setStillDataUrl(url);
        });
      } else {
        stillTimerRef.current = window.setTimeout(() => setStillDataUrl(null), 250);
      }
    }

    sendViewport(
      id,
      visible ? [x, y, w, h, cx, cy, cw, ch] : [0, 0, 0, 0, 0, 0, 0, 0],
      visible,
      holes,
    );
  }, [paused, previewOnly, wantsSnapshotOverlay, overlaySuppressed, errorMessage, sendViewport, captureScreenshot]);

  const hideNative = useCallback((id: string) => {
    lastSentRef.current = '';
    const app = nativeApp();
    if (app?.BrowserSetViewport) {
      void app
        .BrowserSetViewport(
          id,
          DETACHED_VIEWPORT.x,
          DETACHED_VIEWPORT.y,
          DETACHED_VIEWPORT.width,
          DETACHED_VIEWPORT.height,
          DETACHED_VIEWPORT.clipX,
          DETACHED_VIEWPORT.clipY,
          DETACHED_VIEWPORT.clipW,
          DETACHED_VIEWPORT.clipH,
          DETACHED_VIEWPORT.visible,
          DETACHED_VIEWPORT.holes,
        )
        .catch(() => {});
    } else {
      void app
        ?.BrowserSetBounds?.(
          id,
          DETACHED_VIEWPORT.x,
          DETACHED_VIEWPORT.y,
          DETACHED_VIEWPORT.width,
          DETACHED_VIEWPORT.height,
          DETACHED_VIEWPORT.visible,
        )
        ?.catch(() => {});
    }
  }, []);

  // Capture a crisp 1:1 frozen PNG whenever selectMode or annotation tools activate so
  // native HWND steps aside cleanly and element highlights/drawings render without occlusion.
  useEffect(() => {
    if (!wantsSnapshotOverlay || !sessionId) {
      setSnapshotDataUrl(null);
      setHoveredElement(null);
      return;
    }
    let active = true;
    syncBounds();
    void captureScreenshot().then((url) => {
      if (active && url) setSnapshotDataUrl(url);
    });
    return () => {
      active = false;
    };
  }, [wantsSnapshotOverlay, sessionId, captureScreenshot, syncBounds]);

  useEffect(() => {
    if (!previewOnly || !sessionId || paused) return;
    let active = true;
    const refresh = () => {
      const now = performance.now();
      if (now - lastPreviewCaptureAtRef.current < 240) return;
      lastPreviewCaptureAtRef.current = now;
      void captureScreenshot().then((url) => {
        if (active && url) setStillDataUrl(url);
      });
    };
    refresh();
    const interval = window.setInterval(refresh, 1200);
    return () => {
      active = false;
      window.clearInterval(interval);
      if (previewRefreshTimerRef.current !== null) {
        window.clearTimeout(previewRefreshTimerRef.current);
        previewRefreshTimerRef.current = null;
      }
    };
  }, [previewOnly, sessionId, paused, captureScreenshot]);

  const syncBoundsRef = useRef(syncBounds);
  syncBoundsRef.current = syncBounds;

  useEffect(() => {
    syncBounds();
  }, [syncBounds, sessionId]);

  useEffect(() => {
    if (!sessionId) return;
    return () => {
      if (trailingOcclusionTimerRef.current !== null) {
        window.clearTimeout(trailingOcclusionTimerRef.current);
        trailingOcclusionTimerRef.current = null;
      }
      if (stillTimerRef.current !== null) window.clearTimeout(stillTimerRef.current);
      coverStateRef.current = 'clear';
      hideNative(sessionId);
    };
  }, [sessionId, hideNative]);

  useEffect(() => {
    syncUserMarks(sessionId, userMarks);
  }, [sessionId, userMarks]);

  useEffect(() => {
    if (!sessionId || paused || previewOnly || overlaySuppressed || wantsSnapshotOverlay || errorMessage) return;

    let syncFrame = 0;
    const scheduleSync = () => {
      if (syncFrame !== 0) return;
      syncFrame = window.requestAnimationFrame(() => {
        syncFrame = 0;
        syncBoundsRef.current();
      });
    };

    const el = containerRef.current;
    let ro: ResizeObserver | null = null;
    if (typeof ResizeObserver !== 'undefined' && el) {
      ro = new ResizeObserver(scheduleSync);
      ro.observe(el);
      if (el.parentElement) ro.observe(el.parentElement);
    }

    window.addEventListener('resize', scheduleSync, { passive: true });
    window.addEventListener('scroll', scheduleSync, { passive: true, capture: true });
    document.addEventListener('visibilitychange', scheduleSync);
    const unsubOverlays = subscribeOverlayMutations(scheduleSync);
    const fallbackTimer = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        syncBoundsRef.current();
      }
    }, FALLBACK_SYNC_INTERVAL_MS);

    return () => {
      if (syncFrame !== 0) window.cancelAnimationFrame(syncFrame);
      if (ro) ro.disconnect();
      window.removeEventListener('resize', scheduleSync);
      window.removeEventListener('scroll', scheduleSync, { capture: true });
      document.removeEventListener('visibilitychange', scheduleSync);
      unsubOverlays();
      window.clearInterval(fallbackTimer);
    };
  }, [sessionId, paused, overlaySuppressed, wantsSnapshotOverlay, errorMessage]);

  const retry = useCallback(() => {
    setErrorMessage(null);
    if (wsRef.current) {
      try {
        wsRef.current.close();
      } catch {
        // ignore
      }
      wsRef.current = null;
    }
    if (sessionRef.current?.id) {
      const oldId = sessionRef.current.id;
      sessionRef.current = null;
      setSessionId('');
      void BrowserClose(oldId);
    }
    setReconnectNonce((n) => n + 1);
  }, []);

  useEffect(() => {
    if (!actionRef) return;
    actionRef.current = {
      back: () => {
        const id = sessionRef.current?.id;
        if (id) void nativeApp()?.BrowserBack?.(id);
      },
      forward: () => {
        const id = sessionRef.current?.id;
        if (id) void nativeApp()?.BrowserForward?.(id);
      },
      reload: () => {
        const id = sessionRef.current?.id;
        if (id) void nativeApp()?.BrowserReload?.(id);
      },
      navigate: (url: string) => {
        if (url && url !== 'about:blank') {
          initialUrlRef.current = url;
        }
        const id = sessionRef.current?.id;
        if (!id) {
          pendingNavRef.current = url;
          return;
        }
        void nativeApp()?.BrowserNavigate?.(id, url);
      },
      retry,
      captureScreenshot,
      openDevTools: () => {
        const id = sessionRef.current?.id;
        if (id) void nativeApp()?.BrowserOpenDevTools?.(id);
      },
    };
    return () => {
      if (actionRef) actionRef.current = null;
    };
  }, [actionRef, retry, captureScreenshot]);

  const lastNavNonce = useRef<number | undefined>(externalNav?.nonce);
  useEffect(() => {
    if (externalNav && externalNav.nonce !== lastNavNonce.current) {
      lastNavNonce.current = externalNav.nonce;
      if (externalNav.url && externalNav.url !== 'about:blank') {
        initialUrlRef.current = externalNav.url;
      }
      const id = sessionRef.current?.id;
      if (id) {
        void nativeApp()?.BrowserNavigate?.(id, externalNav.url);
      } else {
        pendingNavRef.current = externalNav.url;
      }
    }
  }, [externalNav]);

  useEffect(() => {
    let unmounted = false;
    let createdId = '';
    let ws: WebSocket | null = null;

    async function init() {
      try {
        const rect = containerRef.current?.getBoundingClientRect();
        const w = Math.max(320, Math.round(rect?.width || 1280));
        const h = Math.max(240, Math.round(rect?.height || 800));

        let session: browser.SessionInfo;
        if (existingSessionId) {
          session = new browser.SessionInfo({
            id: existingSessionId,
            threadId,
            url: initialUrlRef.current,
            title: '',
            loading: false,
            canGoBack: false,
            canGoForward: false,
            width: w,
            height: h,
          });
        } else {
          const existingTabs = threadId ? await BrowserListTabs(threadId).catch(() => []) : [];
          const reusable = Array.isArray(existingTabs) ? pickReusableSession(existingTabs, threadId, tabId) : null;
          if (reusable) {
            session = reusable;
          } else {
            session = await BrowserOpen(threadId, initialUrlRef.current, w, h);
            createdId = session.id;
          }
        }

        if (unmounted) {
          if (createdId && shouldCloseSessionOnUnmount()) void BrowserClose(createdId);
          return;
        }

        sessionRef.current = session;
        setSessionId(session.id);

        if (pendingNavRef.current) {
          const target = pendingNavRef.current;
          pendingNavRef.current = null;
          void nativeApp()?.BrowserNavigate?.(session.id, target);
        }

        const endpoint = await BrowserEndpoint();
        if (unmounted) return;
        if (!endpoint?.wsUrl || !endpoint?.token) {
          throw new Error('Browser state endpoint unavailable');
        }

        const wsUrl = `${endpoint.wsUrl}?id=${encodeURIComponent(session.id)}&token=${encodeURIComponent(endpoint.token)}`;
        ws = new WebSocket(wsUrl);
        wsRef.current = ws;

        ws.onmessage = (event) => {
          if (unmounted || typeof event.data !== 'string') return;
          try {
            const payload = JSON.parse(event.data);
            if (payload.type === 'state' && payload.state) {
              const s = payload.state;
              onStateChangeRef.current?.({
                url: s.url,
                title: s.title,
                favicon: s.favicon,
                loading: Boolean(s.loading),
                canGoBack: Boolean(s.canGoBack),
                canGoForward: Boolean(s.canGoForward),
              });
              if (previewOnly) {
                const now = performance.now();
                if (now - lastPreviewCaptureAtRef.current >= 240) {
                  lastPreviewCaptureAtRef.current = now;
                  void captureScreenshot().then((img) => {
                    if (!unmounted && img) setStillDataUrl(img);
                  });
                }
              }
            } else if (payload.type === 'agent_action' && payload.action) {
              onAgentActivityRef.current?.();
              if (previewOnly) {
                const now = performance.now();
                if (now - lastPreviewCaptureAtRef.current >= 240) {
                  lastPreviewCaptureAtRef.current = now;
                  void captureScreenshot().then((img) => {
                    if (!unmounted && img) setStillDataUrl(img);
                  });
                }
              }
              if ((payload.action as AgentActionPayload).kind === 'active') return;
              setAgentCursor(payload.action as AgentActionPayload);
              if (fadeTimerRef.current !== null) window.clearTimeout(fadeTimerRef.current);
              fadeTimerRef.current = window.setTimeout(() => setAgentCursor(null), 2200);
            } else if (payload.type === 'error') {
              const msg = payload.message || 'Browser error';
              setErrorMessage(msg);
              onErrorRef.current?.(msg);
            }
          } catch {
            // ignore
          }
        };
      } catch (err: unknown) {
        if (unmounted) return;
        const msg = err instanceof Error ? err.message : String(err) || 'Failed to open native browser tab';
        setErrorMessage(msg);
        onErrorRef.current?.(msg);
      }
    }

    void init();

    return () => {
      unmounted = true;
      if (inspectTimerRef.current !== null) window.clearTimeout(inspectTimerRef.current);
      if (fadeTimerRef.current !== null) window.clearTimeout(fadeTimerRef.current);
      if (ws) {
        ws.close();
        if (wsRef.current === ws) wsRef.current = null;
      }
      if (createdId && shouldCloseSessionOnUnmount()) {
        if (sessionRef.current?.id === createdId) sessionRef.current = null;
        void BrowserClose(createdId);
      } else if (createdId && sessionRef.current?.id === createdId) {
        sessionRef.current = null;
      }
    };
  }, [sessionThreadKey, existingSessionId, reconnectNonce, threadId]);

  const toViewportCoords = (e: React.PointerEvent<HTMLDivElement>) => {
    const el = containerRef.current;
    if (!el) return { x: 0, y: 0 };
    const rect = el.getBoundingClientRect();
    return {
      x: Math.max(0, e.clientX - rect.left),
      y: Math.max(0, e.clientY - rect.top),
    };
  };

  const handleInspectMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!selectMode || !isFocused || !sessionId) return;
    const { x, y } = toViewportCoords(e);
    if (inspectTimerRef.current !== null) window.clearTimeout(inspectTimerRef.current);
    inspectTimerRef.current = window.setTimeout(async () => {
      try {
        const el = await BrowserInspectAt(sessionId, x, y);
        setHoveredElement(el ?? null);
      } catch {
        setHoveredElement(null);
      }
    }, 35);
  };

  const handleInspectClick = async (e: React.PointerEvent<HTMLDivElement>) => {
    if (!selectMode || !isFocused || !sessionId || e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    const { x, y } = toViewportCoords(e);
    try {
      const el = await BrowserInspectAt(sessionId, x, y);
      if (el) onSelectElementRef.current?.(el, x, y);
    } catch {
      // ignore
    }
  };

  return (
    <div
      ref={containerRef}
      onPointerMove={selectMode ? handleInspectMove : undefined}
      onPointerDown={selectMode ? (e) => void handleInspectClick(e) : undefined}
      className={`relative w-full h-full min-h-0 overflow-hidden bg-[#0A0A0A] ${
        selectMode ? 'cursor-crosshair' : ''
      } ${className}`}
    >
      {!wantsSnapshotOverlay && stillDataUrl && (
        <img
          src={stillDataUrl}
          alt=""
          draggable={false}
          className={`absolute inset-0 w-full h-full select-none pointer-events-none ${
            previewOnly ? 'object-contain' : 'object-fill'
          }`}
        />
      )}

      {wantsSnapshotOverlay && snapshotDataUrl && (
        <img
          src={snapshotDataUrl}
          alt="Browser snapshot"
          draggable={false}
          className="w-full h-full object-contain select-none pointer-events-none"
        />
      )}

      {selectMode && hoveredElement && hoveredElement.width > 0 && hoveredElement.height > 0 && (
        <div className="absolute inset-0 z-25 pointer-events-none overflow-hidden">
          <div
            className="absolute rounded-[3px] border-[1.5px] border-white/75 bg-white/12 transition-all duration-100"
            style={{
              left: hoveredElement.x,
              top: hoveredElement.y,
              width: Math.max(4, hoveredElement.width),
              height: Math.max(4, hoveredElement.height),
            }}
          >
            <div className="absolute left-0 bottom-full mb-1 px-1.5 py-0.5 rounded-[3px] bg-[#141418] border border-white/20 text-white text-[10.5px] font-mono leading-tight whitespace-nowrap shadow-md">
              {hoveredElement.label}
            </div>
          </div>
        </div>
      )}

      {agentCursor?.label && !wantsSnapshotOverlay && (
        <div className="pointer-events-none absolute bottom-3 left-1/2 -translate-x-1/2 z-20 px-2.5 py-1 rounded-md bg-[#141518]/90 text-white/90 text-[11px] font-mono tracking-tight shadow-md border border-white/10">
          {agentCursor.label}
        </div>
      )}

      {!hideErrorOverlay && errorMessage && (
        <div className="absolute inset-0 z-30 bg-[#0A0A0A] flex flex-col items-center justify-center text-center p-6">
          <div className="w-10 h-10 rounded-xl bg-red-500/10 border border-red-500/20 flex items-center justify-center mb-3 text-red-400">
            <CircleAlert size={20} className="text-red-400" />
          </div>
          <h4 className="text-[13.5px] font-semibold text-white/90 mb-1">Browser Unavailable</h4>
          <p className="text-[12px] text-white/50 max-w-sm mb-4 leading-relaxed font-mono">{errorMessage}</p>
          <button
            type="button"
            onClick={retry}
            className="px-3.5 py-1.5 rounded-[8px] bg-white/10 hover:bg-white/18 text-white/90 text-[12px] font-medium flex items-center gap-1.5 active:scale-95 transition-all cursor-pointer border border-white/10"
          >
            <RefreshCw size={13} />
            <span>Retry</span>
          </button>
        </div>
      )}
    </div>
  );
};

export default NativeBrowserSurface;
