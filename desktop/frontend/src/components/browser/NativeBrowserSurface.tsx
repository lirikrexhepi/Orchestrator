import React, { useCallback, useEffect, useRef, useState } from 'react';
import { BrowserClose, BrowserEndpoint, BrowserInspectAt, BrowserOpen } from '../../../wailsjs/go/main/App';
import { browser } from '../../../wailsjs/go/models';
import { CircleAlert, RefreshCw } from '../common/icons';
import type { CdpBrowserAction, CdpBrowserSurfaceProps } from './CdpBrowserSurface';
import { useNativeBrowserSuppressed } from './nativeOverlay';

interface NativeBrowserBindings {
  BrowserSetBounds?: (id: string, x: number, y: number, w: number, h: number, visible: boolean) => Promise<void>;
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

interface AgentActionPayload {
  kind: 'move' | 'click' | 'drag_start' | 'drag_move' | 'drag_end' | 'wheel' | 'type' | 'key' | 'navigate' | 'screenshot';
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

  const syncBounds = useCallback(() => {
    const id = sessionRef.current?.id;
    const el = containerRef.current;
    if (!id || !el) return;

    const rect = el.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    const x = Math.round(rect.left * dpr);
    const y = Math.round(rect.top * dpr);
    const w = Math.max(0, Math.round(rect.width * dpr));
    const h = Math.max(0, Math.round(rect.height * dpr));

    const visible =
      !paused &&
      !wantsSnapshotOverlay &&
      !overlaySuppressed &&
      !errorMessage &&
      w >= 4 &&
      h >= 4 &&
      el.offsetParent !== null;

    void nativeApp()?.BrowserSetBounds?.(id, x, y, w, h, visible)?.catch(() => {});
  }, [paused, wantsSnapshotOverlay, overlaySuppressed, errorMessage]);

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

  // Keep native child HWND geometry & visibility synced with DOM layout and modals.
  useEffect(() => {
    syncBounds();
    const el = containerRef.current;
    if (!el) return;

    const ro = new ResizeObserver(() => syncBounds());
    ro.observe(el);
    window.addEventListener('resize', syncBounds);
    window.addEventListener('scroll', syncBounds, true);
    const interval = window.setInterval(syncBounds, 250);

    return () => {
      ro.disconnect();
      window.removeEventListener('resize', syncBounds);
      window.removeEventListener('scroll', syncBounds, true);
      window.clearInterval(interval);
    };
  }, [syncBounds, sessionId]);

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
          session = await BrowserOpen(threadId, initialUrlRef.current, w, h);
          createdId = session.id;
        }

        if (unmounted) {
          if (createdId) void BrowserClose(createdId);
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
            } else if (payload.type === 'agent_action' && payload.action) {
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
      if (createdId) {
        if (sessionRef.current?.id === createdId) sessionRef.current = null;
        void BrowserClose(createdId);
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
