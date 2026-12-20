import { useCallback, useEffect, useState } from 'react';
import {
  CheckAppUpdate,
  CheckAppUpdateNow,
  InstallAppUpdate,
} from '../../../wailsjs/go/main/App';
import { updater } from '../../../wailsjs/go/models';
import { EventsOn } from '../../../wailsjs/runtime/runtime';

export interface ActiveWorkInfo {
  hasActive: boolean;
  activeBots: number;
  activeAgents: number;
  activeOps?: number;
  summary?: string;
}

export interface AppUpdateProgress {
  stage: 'downloading' | 'verifying' | 'installing' | 'error';
  downloaded?: number;
  total?: number;
  percent?: number;
  error?: string;
}

export interface AppUpdateState {
  status: updater.Status | null;
  checking: boolean;
  installing: boolean;
  queued: boolean;
  activeWork: ActiveWorkInfo | null;
  progress: AppUpdateProgress | null;
  error: string | null;
  checkNow: () => Promise<void>;
  install: () => Promise<void>;
  installOrConfirm: () => Promise<void>;
  queueForLater: () => Promise<void>;
  cancelQueued: () => Promise<void>;
}

interface UpdateExtraApi {
  RequestAppUpdate?: () => Promise<{ state: 'installing' | 'queued'; version?: string; activeWork?: ActiveWorkInfo }>;
  ActiveWorkStatus?: () => Promise<ActiveWorkInfo>;
  QueueAppUpdate?: () => Promise<void>;
  CancelQueuedAppUpdate?: () => Promise<void>;
  IsAppUpdateQueued?: () => Promise<boolean>;
}

function updateExtraApi(): UpdateExtraApi | undefined {
  return (window as unknown as { go?: { main?: { App?: UpdateExtraApi } } })?.go?.main?.App;
}

export function useAppUpdate(): AppUpdateState {
  const [status, setStatus] = useState<updater.Status | null>(null);
  const [checking, setChecking] = useState(false);
  const [installing, setInstalling] = useState(false);
  const [queued, setQueued] = useState(false);
  const [activeWork, setActiveWork] = useState<ActiveWorkInfo | null>(null);
  const [progress, setProgress] = useState<AppUpdateProgress | null>(null);
  const [error, setError] = useState<string | null>(null);

  const checkNow = useCallback(async () => {
    setChecking(true);
    setError(null);
    try {
      const res = await CheckAppUpdateNow();
      setStatus(res);
      if (res.error) setError(res.error);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setChecking(false);
    }
  }, []);

  const install = useCallback(async () => {
    setQueued(false);
    setActiveWork(null);
    setInstalling(true);
    setError(null);
    setProgress({ stage: 'downloading', percent: 0 });
    try {
      await InstallAppUpdate();
    } catch (cause) {
      setInstalling(false);
      setProgress(null);
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  }, []);

  const queueForLater = useCallback(async () => {
    setError(null);
    const fn = updateExtraApi()?.QueueAppUpdate;
    if (!fn) {
      await install();
      return;
    }
    try {
      await fn();
      setQueued(true);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  }, [install]);

  const cancelQueued = useCallback(async () => {
    setQueued(false);
    setActiveWork(null);
    await updateExtraApi()?.CancelQueuedAppUpdate?.().catch(() => undefined);
  }, []);

  const installOrConfirm = useCallback(async () => {
    setError(null);
    const api = updateExtraApi();
    if (api?.RequestAppUpdate) {
      try {
        const res = await api.RequestAppUpdate();
        if (res?.state === 'queued') {
          setQueued(true);
          setActiveWork(res.activeWork ?? null);
          setInstalling(false);
          setProgress(null);
        } else if (res?.state === 'installing') {
          setInstalling(true);
          setQueued(false);
          setActiveWork(null);
          setProgress({ stage: 'downloading', percent: 0 });
        }
      } catch (cause) {
        setInstalling(false);
        setQueued(false);
        setProgress(null);
        setError(cause instanceof Error ? cause.message : String(cause));
      }
      return;
    }
    if (api?.QueueAppUpdate) {
      const work = await api.ActiveWorkStatus?.().catch(() => null);
      if (work?.hasActive) {
        setActiveWork(work);
        await queueForLater();
        return;
      }
    }
    await install();
  }, [install, queueForLater]);

  useEffect(() => {
    let alive = true;

    // Fast initial check against cache or server
    CheckAppUpdate()
      .then((res) => {
        if (alive && res) setStatus(res);
      })
      .catch(() => undefined);

    updateExtraApi()?.IsAppUpdateQueued?.()
      .then((q) => {
        if (!alive) return;
        const isQ = Boolean(q);
        setQueued(isQ);
        if (isQ) {
          updateExtraApi()?.ActiveWorkStatus?.()
            .then((work) => {
              if (alive && work) setActiveWork(work);
            })
            .catch(() => undefined);
        }
      })
      .catch(() => undefined);

    // Refresh immediately after startup (3s) to ensure fresh GitHub releases state
    const bootTimer = window.setTimeout(() => {
      if (alive) void checkNow();
    }, 3000);

    // Periodic automatic background check every 3 minutes
    const interval = window.setInterval(() => {
      if (alive) void checkNow();
    }, 3 * 60 * 1000);

    // Check automatically whenever the user brings the app into focus
    const onFocus = () => {
      if (alive) void checkNow();
    };
    window.addEventListener('focus', onFocus);

    const offAvailable = EventsOn('app:update-available', (payload: updater.Status) => {
      if (alive && payload) setStatus(payload);
    });
    const offProgress = EventsOn('app:update-progress', (payload: AppUpdateProgress) => {
      if (!alive || !payload) return;
      setProgress(payload);
      if (payload.stage === 'error') {
        setInstalling(false);
        setError(payload.error || 'Update failed');
      } else {
        setInstalling(true);
        setQueued(false);
      }
    });
    const offQueued = EventsOn(
      'app:update-queued',
      (payload: { queued?: boolean; version?: string; activeWork?: ActiveWorkInfo }) => {
        if (!alive || !payload) return;
        setQueued(Boolean(payload.queued));
        setActiveWork(payload.queued ? (payload.activeWork ?? null) : null);
      },
    );

    return () => {
      alive = false;
      window.clearTimeout(bootTimer);
      window.clearInterval(interval);
      window.removeEventListener('focus', onFocus);
      offAvailable();
      offProgress();
      offQueued();
    };
  }, [checkNow]);

  return {
    status,
    checking,
    installing,
    queued,
    activeWork,
    progress,
    error,
    checkNow,
    install,
    installOrConfirm,
    queueForLater,
    cancelQueued,
  };
}
