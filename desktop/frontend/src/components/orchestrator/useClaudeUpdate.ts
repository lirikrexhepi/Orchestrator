import { useCallback, useEffect, useState } from 'react';
import { ClaudeUpdateStatus, UpdateClaudeCode } from '../../../wailsjs/go/main/App';
import { domain } from '../../../wailsjs/go/models';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { useOrchestratorStore } from './useOrchestratorStore';

export type ClaudeUpdate = domain.ProviderUpdate;

const DISMISSED_KEY = 'orchestrator_claude_update_dismissed';

function readDismissed(): string {
  try {
    return localStorage.getItem(DISMISSED_KEY) || '';
  } catch {
    return '';
  }
}

export interface ClaudeUpdateState {
  status: ClaudeUpdate | null;
  updating: boolean;
  output: string | null;
  error: string | null;
  dismissed: string;
  refresh: () => Promise<void>;
  startUpdate: () => Promise<boolean>;
  dismiss: () => void;
}

/**
 * Tracks the Claude Code release advisory: a force-fresh check on mount and
 * whenever the backend watcher announces a newer release, plus the one-click
 * update that re-probes providers afterwards.
 */
export function useClaudeUpdate(): ClaudeUpdateState {
  const [status, setStatus] = useState<ClaudeUpdate | null>(null);
  const [updating, setUpdating] = useState(false);
  const [output, setOutput] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [dismissed, setDismissed] = useState(readDismissed);

  const refresh = useCallback(async () => {
    try {
      const next = await ClaudeUpdateStatus();
      setStatus(next ?? null);
      setError(null);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  }, []);

  useEffect(() => {
    void refresh();
    return EventsOn('cli:update-available', () => void refresh());
  }, [refresh]);

  const startUpdate = useCallback(async () => {
    setUpdating(true);
    setOutput(null);
    try {
      const result = await UpdateClaudeCode();
      setOutput(result || 'Updated');
      setError(null);
      await useOrchestratorStore.getState().loadProviders(true);
      await refresh();
      return true;
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
      return false;
    } finally {
      setUpdating(false);
    }
  }, [refresh]);

  const dismiss = useCallback(() => {
    const latest = status?.latest ?? '';
    try {
      if (latest) localStorage.setItem(DISMISSED_KEY, latest);
    } catch {
      return;
    }
    setDismissed(latest);
  }, [status?.latest]);

  return { status, updating, output, error, dismissed, refresh, startUpdate, dismiss };
}

export interface ProviderUpdateStatus {
  driver: string;
  installed: string;
  latest: string;
  available: boolean;
  checkedAt: number;
  supportsSelfCheck: boolean;
}

export interface ProviderUpdatesState {
  statuses: Record<string, ProviderUpdateStatus>;
  updating: Record<string, boolean>;
  output: Record<string, string | null>;
  error: Record<string, string | null>;
  refresh: () => Promise<void>;
  startUpdate: (driver: string) => Promise<boolean>;
}

interface ProviderUpdateBindings {
  ProviderUpdateStatuses?: () => Promise<Record<string, ProviderUpdateStatus>>;
  UpdateProviderCLI?: (driver: string) => Promise<{
    driver: string;
    updated: boolean;
    installed: string;
    latest: string;
    output: string;
  }>;
}

function appBindings(): ProviderUpdateBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: ProviderUpdateBindings } } })?.go?.main?.App;
}

export function useProviderUpdates(): ProviderUpdatesState {
  const [statuses, setStatuses] = useState<Record<string, ProviderUpdateStatus>>({});
  const [updating, setUpdating] = useState<Record<string, boolean>>({});
  const [output, setOutput] = useState<Record<string, string | null>>({});
  const [error, setError] = useState<Record<string, string | null>>({});

  const refresh = useCallback(async () => {
    const fn = appBindings()?.ProviderUpdateStatuses;
    if (!fn) return;
    try {
      const next = await fn();
      if (next) setStatuses(next);
    } catch {
      // Ignore background probe errors; individual updates still report errors when triggered.
    }
  }, []);

  useEffect(() => {
    void refresh();
    return EventsOn('cli:update-available', () => void refresh());
  }, [refresh]);

  const startUpdate = useCallback(
    async (driver: string) => {
      setUpdating((prev) => ({ ...prev, [driver]: true }));
      setOutput((prev) => ({ ...prev, [driver]: null }));
      setError((prev) => ({ ...prev, [driver]: null }));
      try {
        const updateFn = appBindings()?.UpdateProviderCLI;
        if (updateFn) {
          const res = await updateFn(driver);
          setOutput((prev) => ({
            ...prev,
            [driver]: res?.output || (res?.updated ? `Updated to ${res.installed}` : 'Up to date'),
          }));
        } else if (driver === 'claude') {
          const out = await UpdateClaudeCode();
          setOutput((prev) => ({ ...prev, [driver]: out || 'Updated' }));
        }
        await useOrchestratorStore.getState().loadProviders(true);
        await refresh();
        return true;
      } catch (cause) {
        setError((prev) => ({
          ...prev,
          [driver]: cause instanceof Error ? cause.message : String(cause),
        }));
        return false;
      } finally {
        setUpdating((prev) => ({ ...prev, [driver]: false }));
      }
    },
    [refresh],
  );

  return { statuses, updating, output, error, refresh, startUpdate };
}
