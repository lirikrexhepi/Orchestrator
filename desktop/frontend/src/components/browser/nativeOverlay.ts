import { useEffect, useState } from 'react';

interface NativeBrowserAppBindings {
  BrowserHideAll?: () => Promise<void>;
}

let suppressedCount = 0;
const listeners = new Set<(suppressed: boolean) => void>();

function notify() {
  const active = suppressedCount > 0;
  for (const fn of listeners) {
    fn(active);
  }
}

export function suppressNativeBrowser(): () => void {
  suppressedCount += 1;
  if (suppressedCount === 1) {
    const app = (window as unknown as { go?: { main?: { App?: NativeBrowserAppBindings } } })?.go?.main?.App;
    void app?.BrowserHideAll?.().catch(() => {});
  }
  notify();
  let released = false;
  return () => {
    if (released) return;
    released = true;
    suppressedCount = Math.max(0, suppressedCount - 1);
    notify();
  };
}

export function useSuppressNativeBrowser(active: boolean): void {
  useEffect(() => {
    if (!active) return;
    return suppressNativeBrowser();
  }, [active]);
}

export function useNativeBrowserSuppressed(): boolean {
  const [suppressed, setSuppressed] = useState(() => suppressedCount > 0);
  useEffect(() => {
    setSuppressed(suppressedCount > 0);
    const handler = (next: boolean) => setSuppressed(next);
    listeners.add(handler);
    return () => {
      listeners.delete(handler);
    };
  }, []);
  return suppressed;
}
