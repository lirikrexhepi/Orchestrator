import { useCallback, useEffect, useRef, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { RefreshUsage, UsageReport } from '../../../wailsjs/go/main/App';
import { session } from '../../../wailsjs/go/models';

const QUOTA_CHANNEL = 'usage:quota';
const HEARTBEAT_MS = 10_000;
const BACKGROUND_REFRESH_MS = 10 * 60_000;

export interface Usage {
  report: session.UsageReport | null;
  error: string | null;
}

/**
 * Keeps the quota report fresh while the panel is open and refreshes in the
 * background every 10 minutes when closed so the indicator does not go stale.
 */
export function useUsage(isOpen: boolean): Usage {
  const [report, setReport] = useState<session.UsageReport | null>(null);
  const [error, setError] = useState<string | null>(null);
  const lastRefreshAtRef = useRef({ at: Date.now() });

  const read = useCallback(async (force: boolean) => {
    try {
      if (force) {
        lastRefreshAtRef.current.at = Date.now();
      }
      setReport(await (force ? RefreshUsage() : UsageReport()));
      setError(null);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  }, [lastRefreshAtRef]);

  // Always load cached usage once on mount and react to backend quota updates.
  useEffect(() => {
    void read(false);
    return EventsOn(QUOTA_CHANNEL, () => void read(false));
  }, [read]);

  // Force-refresh and run the 10s heartbeat while a usage panel is open,
  // or refresh every 10 minutes in the background while closed.
  useEffect(() => {
    if (isOpen) {
      void read(true);
      const heartbeat = window.setInterval(() => void read(false), HEARTBEAT_MS);
      return () => {
        window.clearInterval(heartbeat);
      };
    }

    const bgTimer = window.setInterval(() => {
      if (typeof document === 'undefined' || !document.hidden) {
        void read(true);
      }
    }, BACKGROUND_REFRESH_MS);

    const onVisibility = () => {
      if (!document.hidden && Date.now() - lastRefreshAtRef.current.at >= BACKGROUND_REFRESH_MS) {
        void read(true);
      }
    };
    document.addEventListener('visibilitychange', onVisibility);

    return () => {
      window.clearInterval(bgTimer);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [isOpen, read, lastRefreshAtRef]);

  return { report, error };
}
