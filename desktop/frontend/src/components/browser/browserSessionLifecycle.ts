export interface ReusableSessionInfo {
  id: string;
  threadId: string;
}

export interface DetachedViewportPayload {
  x: number;
  y: number;
  width: number;
  height: number;
  clipX: number;
  clipY: number;
  clipW: number;
  clipH: number;
  visible: false;
  holes: [];
}

export const MIN_BROWSER_VIEWPORT_WIDTH = 200;
export const MIN_BROWSER_VIEWPORT_HEIGHT = 160;

export const DETACHED_VIEWPORT: DetachedViewportPayload = {
  x: 0,
  y: 0,
  width: 0,
  height: 0,
  clipX: 0,
  clipY: 0,
  clipW: 0,
  clipH: 0,
  visible: false,
  holes: [],
};

export function shouldCloseSessionOnUnmount(): boolean {
  return false;
}

export function isValidViewportSize(width: number, height: number): boolean {
  return (
    Number.isFinite(width) &&
    Number.isFinite(height) &&
    width >= MIN_BROWSER_VIEWPORT_WIDTH &&
    height >= MIN_BROWSER_VIEWPORT_HEIGHT
  );
}

export function pickReusableSession<T extends ReusableSessionInfo>(
  tabs: ReadonlyArray<T>,
  threadId: string,
  tabId = 'default',
): T | null {
  if (!threadId || tabs.length === 0) return null;
  const scopedKey = tabId && tabId !== 'default' ? `${threadId}:${tabId}` : threadId;
  const exactScoped = tabs.filter((tab) => tab.threadId === scopedKey);
  if (exactScoped.length > 0) return exactScoped[exactScoped.length - 1];
  if (!tabId || tabId === 'default') {
    const exactThread = tabs.filter((tab) => tab.threadId === threadId);
    if (exactThread.length > 0) return exactThread[exactThread.length - 1];
    const prefixed = tabs.filter((tab) => tab.threadId.startsWith(`${threadId}:`));
    if (prefixed.length > 0) return prefixed[prefixed.length - 1];
  }
  return null;
}
