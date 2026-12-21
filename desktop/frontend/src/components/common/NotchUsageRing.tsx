import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { AnimatePresence, motion } from 'motion/react';
import { ChevronLeft, ChevronRight, MaterialIcon, RefreshCw } from './icons';
import { GlassBorder } from '../../ui/glass/GlassBorder';
import { session } from '../../../wailsjs/go/models';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import claudeLogo from '../../assets/logo/claude-icon-logo.png';
import antigravityLogo from '../../assets/logo/antigravity-icon-logo.png';
import { useOrchestratorStore } from '../orchestrator/useOrchestratorStore';
import { providerIcon } from '../orchestrator/providerIcons';
import { windowLabel } from '../sidebar/usageBars';
import { useSuppressNativeBrowser } from '../browser/nativeOverlay';
import { BotAvatar } from '../bots/BotAvatar';
import { botsApi, type BotWindowUsageModel } from '../bots/types';

export type UsageDriverName = 'claude' | 'codex' | 'antigravity' | 'opencode';

export interface UseNotchUsageStateOptions {
  usageReport?: session.UsageReport | null;
  usageError?: string | null;
  defaultDriver?: UsageDriverName;
  defaultAccount?: string;
  isLight?: boolean;
  isOpen: boolean;
}

// Resets timer label
function formatResets(resetsAtSeconds: number): string {
  if (!resetsAtSeconds) return '';
  const minutes = Math.round((resetsAtSeconds * 1000 - Date.now()) / 60_000);
  if (minutes <= 0) return 'resets soon';
  if (minutes < 60) return `Resets in ${minutes} min`;
  const hours = Math.floor(minutes / 60);
  const remMinutes = minutes % 60;
  if (hours < 24) {
    return remMinutes > 0 ? `Resets in ${hours}h ${remMinutes}m` : `Resets in ${hours}h`;
  }
  const date = new Date(resetsAtSeconds * 1000);
  const dayName = date.toLocaleDateString('en-US', { weekday: 'short' });
  const timeStr = date.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  return `Resets ${dayName} ${timeStr}`;
}

function compactCount(value: number): string {
  if (!value) return '0';
  if (value < 1000) return `${value}`;
  if (value < 1_000_000) {
    const v = value / 1000;
    return `${v >= 100 ? Math.round(v) : v.toFixed(1).replace(/\.0$/, '')}K`;
  }
  const v = value / 1_000_000;
  return `${v >= 100 ? Math.round(v) : v.toFixed(1).replace(/\.0$/, '')}M`;
}

// Clean OpenAI swirl icon
export const OpenAISwirlIcon: React.FC<{ className?: string }> = ({ className = 'w-3 h-3' }) => (
  <svg viewBox="0 0 24 24" fill="currentColor" className={className}>
    <path d="M22.2819 9.8211a5.9847 5.9847 0 0 0-.5157-4.9108 6.0462 6.0462 0 0 0-6.5098-2.9A6.0651 6.0651 0 0 0 4.9807 4.1818a5.9847 5.9847 0 0 0-3.9977 2.9 6.0462 6.0462 0 0 0 .7427 7.0966 5.98 5.98 0 0 0 .511 4.9107 6.051 6.051 0 0 0 6.5146 2.9001A5.9847 5.9847 0 0 0 13.2599 24a6.0557 6.0557 0 0 0 5.7718-4.2058 5.9894 5.9894 0 0 0 3.9977-2.9001 6.0557 6.0557 0 0 0-.7475-7.0729zm-9.022 12.6081a4.4755 4.4755 0 0 1-2.8764-1.0408l.1419-.0804 4.7783-2.7582a.7948.7948 0 0 0 .3927-.6813v-6.7369l2.02 1.1683a.071.071 0 0 1 .038.052v5.5826a4.5045 4.5045 0 0 1-4.4945 4.4947zm-9.6607-4.1254a4.4708 4.4708 0 0 1-.5346-3.0137l.142.0852 4.783 2.7582a.7712.7712 0 0 0 .7806 0l5.8428-3.3685v2.3324a.0804.0804 0 0 1-.0332.0615L9.74 19.9502a4.4992 4.4992 0 0 1-6.1408-1.6464zM2.3408 7.8956a4.485 4.485 0 0 1 2.3655-1.9728V11.6a.7664.7664 0 0 0 .3879.6765l5.8144 3.3543-2.0201 1.1683a.0757.0757 0 0 1-.071 0l-4.8303-2.7866A4.504 4.504 0 0 1 2.3408 7.872zm16.5963 3.8558L13.1038 8.364 15.1192 7.2a.0757.0757 0 0 1 .071 0l4.8303 2.7913a4.4944 4.4944 0 0 1-.6765 8.1042v-5.6772a.79.79 0 0 0-.407-.6669zm2.0107-3.0231l-.142-.0852-4.7735-2.7818a.7759.7759 0 0 0-.7854 0L9.4097 9.2297V6.8974a.0662.0662 0 0 1 .0284-.0615l4.8303-2.7866a4.4992 4.4992 0 0 1 6.6802 4.66zM8.3065 12.863l-2.02-1.1636a.0804.0804 0 0 1-.038-.0567V6.0742a4.4992 4.4992 0 0 1 7.3757-3.4537l-.142.0805L8.704 5.459a.7948.7948 0 0 0-.3927.6813v6.7227zm1.1444-2.8298l2.5484-1.4678 2.5484 1.4678v2.9356l-2.5484 1.4678-2.5484-1.4678z" />
  </svg>
);

export function useNotchUsageState({
  usageReport,
  usageError,
  defaultDriver,
  defaultAccount,
  isLight = false,
  isOpen,
}: UseNotchUsageStateOptions) {
  const autoDriverName = useMemo<UsageDriverName>(() => {
    if (defaultDriver) return defaultDriver;

    // Fallback based on drivers in report
    const available = usageReport?.drivers?.map((d) => d.driver) || [];
    if (available.includes('claude')) return 'claude';
    if (available.includes('codex')) return 'codex';
    if (available.includes('antigravity')) return 'antigravity';
    if (available.includes('opencode')) return 'opencode';
    return 'claude';
  }, [defaultDriver, usageReport]);

  const [viewedDriver, setViewedDriver] = useState<UsageDriverName | null>(null);
  const [viewedAccounts, setViewedAccounts] = useState<Record<string, string>>({});
  const [showAllLimits, setShowAllLimits] = useState(false);
  const driverName = viewedDriver ?? autoDriverName;

  useEffect(() => {
    if (!isOpen) {
      setViewedDriver(null);
      setViewedAccounts({});
      setShowAllLimits(false);
    }
  }, [isOpen]);

  const usageDrivers = useMemo<UsageDriverName[]>(() => {
    const order: UsageDriverName[] = ['claude', 'codex', 'antigravity', 'opencode'];
    const present = new Set((usageReport?.drivers ?? []).map((d) => d.driver));
    const list = order.filter((name) => present.has(name));
    return list.includes(autoDriverName) ? list : [autoDriverName, ...list];
  }, [usageReport, autoDriverName]);

  const stepDriver = (delta: number) => {
    const index = usageDrivers.indexOf(driverName);
    const next = usageDrivers[(index + delta + usageDrivers.length) % usageDrivers.length];
    setViewedDriver(next);
    setShowAllLimits(false);
  };

  const storeProviders = useOrchestratorStore((state) => state.providers);
  const storeShownAccount = useOrchestratorStore((state) => state.shownAccount(driverName));
  const shownAccount =
    viewedAccounts[driverName] ??
    (driverName === autoDriverName && defaultAccount ? defaultAccount : storeShownAccount);
  const driverAccounts = useMemo(() => {
    const byId = new Map<string, { id: string; name: string }>();
    const providerAccounts = storeProviders.find((p) => p.id === driverName)?.accounts ?? [];
    for (const acc of providerAccounts) {
      const id = acc.id || 'default';
      byId.set(id, { id, name: acc.name || id || 'Default' });
    }
    const entries = usageReport?.drivers?.filter((d) => d.driver === driverName) ?? [];
    for (const d of entries) {
      const id = d.account || 'default';
      if (!byId.has(id) || d.accountName) {
        byId.set(id, { id, name: d.accountName || byId.get(id)?.name || id || 'Default' });
      }
    }
    return Array.from(byId.values());
  }, [storeProviders, usageReport, driverName]);

  const stepAccount = () => {
    if (driverAccounts.length < 2) return;
    const index = driverAccounts.findIndex((account) => account.id === shownAccount);
    const next = driverAccounts[(index + 1) % driverAccounts.length];
    setViewedAccounts((prev) => ({ ...prev, [driverName]: next.id }));
  };
  const shownAccountName =
    driverAccounts.find((account) => account.id === shownAccount)?.name ?? driverAccounts[0]?.name;

  const driverData = useMemo(() => {
    const entries = usageReport?.drivers?.filter((d) => d.driver === driverName) ?? [];
    const exact = entries.find((d) => (d.account || 'default') === shownAccount);
    if (driverAccounts.length > 1) {
      return exact;
    }
    if (exact && (exact.limits?.length ?? 0) > 0) return exact;
    return (
      entries.find((d) => (d.limits?.length ?? 0) > 0) ||
      exact ||
      entries.find((d) => (d.account || 'default') === 'default') ||
      entries[0]
    );
  }, [usageReport, driverName, shownAccount, driverAccounts.length]);

  const limits = driverData?.limits ?? [];
  const hasQuota = limits.length > 0;

  const fiveHourSinceUnix = useMemo(() => {
    const nowSec = Math.floor(Date.now() / 1000);
    const fiveH =
      limits.find((l) => l.window === 'five_hour') ??
      limits.find((l) => (l.window || '').startsWith('Gemini ·') && (l.window || '').toLowerCase().includes('5h')) ??
      limits.find((l) => (l.window || '').toLowerCase().includes('5h'));
    if (fiveH?.resetsAt && fiveH.resetsAt > 0) {
      const resetsSec = fiveH.resetsAt > 1e12 ? Math.floor(fiveH.resetsAt / 1000) : Math.floor(fiveH.resetsAt);
      const start = resetsSec - 5 * 3600;
      if (resetsSec > nowSec && start <= nowSec) {
        return start;
      }
    }
    return nowSec - 5 * 3600;
  }, [limits]);

  const [botWindowUsage, setBotWindowUsage] = useState<BotWindowUsageModel[]>([]);

  useEffect(() => {
    if (!isOpen) return;
    let cancelled = false;
    const load = () => {
      const api = botsApi();
      if (!api?.GetBotWindowUsage) return;
      api
        .GetBotWindowUsage(driverName, shownAccount || 'default', fiveHourSinceUnix)
        .then((items) => {
          if (!cancelled) {
            setBotWindowUsage(Array.isArray(items) ? items : []);
          }
        })
        .catch(() => {
          if (!cancelled) setBotWindowUsage([]);
        });
    };
    load();
    const off = EventsOn('bots:changed', load);
    return () => {
      cancelled = true;
      if (typeof off === 'function') off();
    };
  }, [isOpen, driverName, shownAccount, fiveHourSinceUnix]);

  // Primary quota figure for the subtle circular ring around the notch logo.
  // Works for all CLIs: prefers 5h session limit, falling back to weekly if 5h is 0%
  // while weekly has active usage, so Claude/Antigravity/OpenCode all show progress.
  const notchUsedPercent = useMemo<number | undefined>(() => {
    if (limits.length === 0) return undefined;
    const fiveH =
      limits.find((l) => l.window === 'five_hour' && typeof l.usedPercent === 'number') ??
      limits.find((l) => (l.window || '').startsWith('Gemini ·') && (l.window || '').toLowerCase().includes('5h') && typeof l.usedPercent === 'number') ??
      limits.find((l) => (l.window || '').toLowerCase().includes('5h') && typeof l.usedPercent === 'number');
    const weekly =
      limits.find((l) => l.window === 'seven_day' && typeof l.usedPercent === 'number') ??
      limits.find((l) => (l.window || '').startsWith('Gemini ·') && (l.window || '').toLowerCase().includes('weekly') && typeof l.usedPercent === 'number') ??
      limits.find((l) => (l.window || '').toLowerCase().includes('weekly') && typeof l.usedPercent === 'number');
    const first = limits.find((l) => typeof l.usedPercent === 'number');
    const chosen =
      fiveH && (fiveH.usedPercent ?? 0) > 0
        ? fiveH
        : weekly && (weekly.usedPercent ?? 0) > 0
          ? weekly
          : fiveH ?? weekly ?? first;
    return typeof chosen?.usedPercent === 'number' ? Math.max(0, Math.min(100, chosen.usedPercent)) : undefined;
  }, [limits]);

  const notchRingColor = useMemo(() => {
    if (notchUsedPercent === undefined) return 'transparent';
    // Smooth, restrained transition: sage-emerald (0%) -> warm amber (65%) -> muted coral-red (100%)
    const t = notchUsedPercent / 100;
    const hue = t <= 0.65
      ? 142 - (t / 0.65) * 102 // 142 -> 40
      : 40 - ((t - 0.65) / 0.35) * 36; // 40 -> 4
    const sat = isLight ? 52 : 48;
    const light = isLight ? 42 : 52;
    const alpha = isLight ? 0.72 : 0.76;
    return `hsla(${Math.round(hue)}, ${sat}%, ${light}%, ${alpha})`;
  }, [notchUsedPercent, isLight]);

  const emptyQuotaMessage = (() => {
    if (driverData?.limitsError) return driverData.limitsError;
    if (usageError) return usageError;
    switch (driverName) {
      case 'opencode':
        return 'No quota — sign in to OpenCode Go for limits';
      case 'antigravity':
        return 'Sign in to Antigravity for quota limits';
      case 'claude':
        return 'Sign in to Claude for quota limits';
      case 'codex':
      default:
        return 'No quota limits reported';
    }
  })();

  // Theme color for selected model (inspired by user Image 2)
  const modelTheme = useMemo(() => {
    switch (driverName) {
      case 'claude':
        return {
          name: 'Claude',
          ringColor: '#f97316', // Coral/Orange from Image 2
          barColor: '#f97316',
          icon: <img src={claudeLogo} alt="Claude" className="w-[12px] h-[12px] object-contain" />,
        };
      case 'codex':
        return {
          name: 'OpenAI',
          ringColor: '#10b981', // Teal from Image 2
          barColor: '#10b981',
          icon: <OpenAISwirlIcon className={`w-[12px] h-[12px] ${isLight ? 'text-[#1d1d1f]' : 'text-white'}`} />,
        };
      case 'opencode':
        return {
          name: 'OpenCode',
          ringColor: '#3b82f6',
          barColor: '#3b82f6',
          icon: (
            <img
              src={providerIcon('opencode', isLight)}
              alt="OpenCode"
              className="w-[12px] h-[12px] object-contain rounded-[2px]"
            />
          ),
        };
      case 'antigravity':
      default:
        return {
          name: 'Antigravity',
          ringColor: '#eab308', // Amber/Yellow from Image 2
          barColor: '#eab308',
          icon: <img src={antigravityLogo} alt="Antigravity" className="w-[12px] h-[12px] object-contain" />,
        };
    }
  }, [driverName, isLight]);

  return {
    driverName,
    autoDriverName,
    usageDrivers,
    stepDriver,
    driverAccounts,
    shownAccount,
    stepAccount,
    shownAccountName,
    driverData,
    limits,
    hasQuota,
    notchUsedPercent,
    notchRingColor,
    emptyQuotaMessage,
    modelTheme,
    showAllLimits,
    setShowAllLimits,
    botWindowUsage,
  };
}

export interface NotchUsageRingButtonProps {
  driverName: UsageDriverName;
  modelName: string;
  usedPercent?: number;
  ringColor: string;
  isLight?: boolean;
  onClick: (e: React.MouseEvent) => void;
  className?: string;
}

export const NotchUsageRingButton = React.forwardRef<HTMLButtonElement, NotchUsageRingButtonProps>(
  ({ driverName, modelName, usedPercent, ringColor, isLight = false, onClick, className = '' }, ref) => (
    <button
      ref={ref}
      type="button"
      onClick={onClick}
      style={{ ['--wails-draggable' as string]: 'no-drag' }}
      className={`relative flex items-center justify-center w-[28px] h-[28px] rounded-full ${
        isLight ? 'hover:bg-black/[0.06]' : 'hover:bg-white/[0.08]'
      } active:scale-95 transition-all cursor-pointer shrink-0${className ? ` ${className}` : ''}`}
      title={
        usedPercent !== undefined
          ? `${modelName} · ${usedPercent}% used\nClick to inspect`
          : `${modelName} Quota & Usage\nClick to inspect`
      }
      aria-label="Model Quota"
    >
      {usedPercent !== undefined && (() => {
        const r = 11.5;
        const circ = 2 * Math.PI * r;
        const usedFrac = usedPercent > 0 ? Math.max(0.03, usedPercent / 100) : 0;
        return (
          <svg
            width="26"
            height="26"
            viewBox="0 0 26 26"
            fill="none"
            aria-hidden="true"
            className="absolute inset-0 m-auto -rotate-90 pointer-events-none"
          >
            <circle
              cx="13"
              cy="13"
              r={r}
              stroke={isLight ? 'rgba(0, 0, 0, 0.11)' : 'rgba(255, 255, 255, 0.12)'}
              strokeWidth="1.4"
            />
            {usedFrac > 0 && (
              <circle
                cx="13"
                cy="13"
                r={r}
                stroke={ringColor}
                strokeWidth="1.5"
                strokeLinecap="round"
                strokeDasharray={circ}
                strokeDashoffset={circ * (1 - usedFrac)}
                className="transition-[stroke-dashoffset,stroke] duration-500 ease-out"
              />
            )}
          </svg>
        );
      })()}
      <img
        src={providerIcon(driverName, isLight) || antigravityLogo}
        alt={modelName}
        className="relative w-[15px] h-[15px] object-contain"
      />
    </button>
  ),
);

NotchUsageRingButton.displayName = 'NotchUsageRingButton';

export interface NotchUsageCardProps {
  state: ReturnType<typeof useNotchUsageState>;
  isLight?: boolean;
  onClose: () => void;
}

export const NotchUsageCard: React.FC<NotchUsageCardProps> = ({ state, isLight = false, onClose }) => {
  const {
    driverName,
    usageDrivers,
    stepDriver,
    driverAccounts,
    stepAccount,
    shownAccountName,
    driverData,
    limits,
    hasQuota,
    emptyQuotaMessage,
    modelTheme,
    showAllLimits,
    setShowAllLimits,
    botWindowUsage,
  } = state;

  const totalBotWindowTokens = botWindowUsage.reduce((sum, b) => sum + (b.tokens || 0), 0);

  const fg = isLight ? 'text-black/90' : 'text-white';
  const sub = isLight ? 'text-black/45' : 'text-white/45';

  return (
    <div className="flex flex-col w-full p-4 gap-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1 min-w-0">
          {usageDrivers.length > 1 && (
            <button
              type="button"
              title="Previous provider"
              aria-label="Previous provider"
              onClick={() => stepDriver(-1)}
              className={`w-5 h-5 rounded-full ${
                isLight ? 'hover:bg-black/10 text-black/40 hover:text-black' : 'hover:bg-white/10 text-white/40 hover:text-white'
              } active:scale-90 flex items-center justify-center transition-all cursor-pointer`}
            >
              <ChevronLeft size={13} strokeWidth={2} />
            </button>
          )}
          <div className="w-5 h-5 flex items-center justify-center shrink-0">{modelTheme.icon}</div>
          <span className={`text-[13px] font-semibold font-(family-name:--app-font) tracking-tight truncate ${fg}`}>
            {driverAccounts.length > 1 ? modelTheme.name : `${modelTheme.name} Usage`}
          </span>
          {usageDrivers.length > 1 && (
            <button
              type="button"
              title="Next provider"
              aria-label="Next provider"
              onClick={() => stepDriver(1)}
              className={`w-5 h-5 rounded-full ${
                isLight ? 'hover:bg-black/10 text-black/40 hover:text-black' : 'hover:bg-white/10 text-white/40 hover:text-white'
              } active:scale-90 flex items-center justify-center transition-all cursor-pointer`}
            >
              <ChevronRight size={13} strokeWidth={2} />
            </button>
          )}
          {driverAccounts.length > 1 && (
            <button
              type="button"
              title="Switch account"
              onClick={stepAccount}
              className={`ml-1 h-[20px] pl-1.5 pr-1 rounded-full flex items-center gap-1 text-[10px] font-medium font-(family-name:--app-font) tracking-tight shrink-0 active:scale-95 transition-all cursor-pointer ${
                isLight ? 'bg-black/[0.06] text-black/60 hover:bg-black/10' : 'bg-white/[0.08] text-white/60 hover:bg-white/[0.14]'
              }`}
            >
              <span className="max-w-[64px] truncate">{shownAccountName}</span>
              <RefreshCw size={10} strokeWidth={2} />
            </button>
          )}
        </div>
        <button
          type="button"
          onClick={onClose}
          className={`w-5 h-5 rounded-full ${
            isLight ? 'hover:bg-black/10 text-black/40 hover:text-black' : 'hover:bg-white/10 text-white/40 hover:text-white'
          } active:scale-90 flex items-center justify-center transition-all cursor-pointer`}
        >
          <MaterialIcon name="close" className="text-[14px]" />
        </button>
      </div>

      {!hasQuota ? (
        <div className="flex flex-col gap-1.5">
          <div className="flex items-center justify-between text-[11px] font-(family-name:--app-font)">
            <span className={sub}>This run</span>
          </div>
          <div className={`flex items-center gap-3 text-[11px] font-(family-name:--app-font) tabular-nums ${isLight ? 'text-black/80' : 'text-white/80'}`}>
            <span>↓ {compactCount(driverData?.inputTokens ?? 0)} in</span>
            <span>↑ {compactCount(driverData?.outputTokens ?? 0)} out</span>
            {(driverData?.costUsd ?? 0) > 0 && (
              <span>${(driverData?.costUsd ?? 0).toFixed(2)}</span>
            )}
          </div>
          <span className={`text-[10px] font-(family-name:--app-font) leading-snug ${sub}`}>
            {emptyQuotaMessage}
          </span>
        </div>
      ) : (() => {
        const isAntigravity = driverName === 'antigravity';
        const primaryLimits = isAntigravity
          ? limits.filter((l) => (l.window || '').startsWith('Gemini ·'))
          : limits;
        const extraLimits = isAntigravity
          ? limits.filter((l) => !(l.window || '').startsWith('Gemini ·'))
          : [];
        const visibleLimits =
          isAntigravity && primaryLimits.length > 0 && !showAllLimits
            ? primaryLimits
            : limits;

        return (
          <div className="flex flex-col gap-2.5 max-h-[260px] overflow-y-auto custom-scrollbar pr-0.5">
            {visibleLimits.map((limit, idx) => {
              const used = typeof limit.usedPercent === 'number' ? limit.usedPercent : undefined;
              const known = typeof used === 'number';
              const barColor =
                known && used >= 90
                  ? '#fb7185'
                  : known && used >= 75
                  ? '#fcd34d'
                  : idx % 2 === 1 && visibleLimits.length === 2
                  ? '#10b981'
                  : modelTheme.barColor;
              return (
                <div key={`${limit.window}-${idx}`} className="flex flex-col gap-1">
                  <div className="flex items-center justify-between gap-2 text-[11px] font-(family-name:--app-font)">
                    <span className={`truncate ${isLight ? 'text-black/70' : 'text-white/75'}`}>
                      {windowLabel(limit.window || limit.status || '')}
                    </span>
                    <span className="text-[#8E8E93] text-[10px] shrink-0">
                      {limit.resetsAt ? formatResets(limit.resetsAt) : ''}
                    </span>
                  </div>

                  <div className={`h-[4px] rounded-full ${isLight ? 'bg-black/[0.08]' : 'bg-white/[0.12]'} overflow-hidden`}>
                    {known && (
                      <div
                        className="h-full rounded-full transition-all duration-300"
                        style={{
                          width: `${Math.min(100, Math.max(used > 0 ? 3 : 0, used))}%`,
                          backgroundColor: barColor,
                        }}
                      />
                    )}
                  </div>

                  <span className={`text-[10px] font-medium font-(family-name:--app-font) tabular-nums ${isLight ? 'text-black/75' : 'text-white/80'}`}>
                    {known ? `${used}% used` : '—'}
                  </span>
                </div>
              );
            })}
            {isAntigravity && extraLimits.length > 0 && primaryLimits.length > 0 && (
              <button
                type="button"
                onClick={() => setShowAllLimits((prev) => !prev)}
                className={`self-start text-[10.5px] font-medium font-(family-name:--app-font) transition-colors cursor-pointer ${
                  isLight ? 'text-black/45 hover:text-black/75' : 'text-white/40 hover:text-white/75'
                }`}
              >
                {showAllLimits ? 'Hide extra limits' : `Show ${extraLimits.length} more`}
              </button>
            )}
          </div>
        );
      })()}

      {botWindowUsage.length > 0 && (
        <div
          className={`pt-2.5 border-t flex flex-col gap-2 ${
            isLight ? 'border-black/[0.07]' : 'border-white/[0.07]'
          }`}
        >
          <div className="flex items-center justify-between text-[10.5px] font-(family-name:--app-font)">
            <span className={sub}>Bots · 5h</span>
            {totalBotWindowTokens > 0 && (
              <span className={`tabular-nums ${isLight ? 'text-black/60' : 'text-white/60'}`}>
                {compactCount(totalBotWindowTokens)}
              </span>
            )}
          </div>
          <div className="flex flex-col gap-1.5 max-h-[112px] overflow-y-auto custom-scrollbar pr-0.5">
            {botWindowUsage.map((b) => {
              const titleParts = [
                `${b.botName}: ${b.runs} ${b.runs === 1 ? 'run' : 'runs'}`,
                b.tokens > 0 ? `${compactCount(b.tokens)} tokens` : '',
                b.inputTokens ? `${compactCount(b.inputTokens)} in` : '',
                b.outputTokens ? `${compactCount(b.outputTokens)} out` : '',
                b.cacheReadTokens ? `${compactCount(b.cacheReadTokens)} cached` : '',
              ].filter(Boolean);
              return (
                <div
                  key={b.botId}
                  title={titleParts.join(' · ')}
                  className="flex items-center justify-between gap-2 text-[11px] font-(family-name:--app-font)"
                >
                  <div className="flex items-center gap-1.5 min-w-0">
                    <BotAvatar
                      icon={b.botIcon}
                      seed={b.botId}
                      size={13}
                      status={b.activeRuns ? 'running' : undefined}
                    />
                    <span className={`truncate ${isLight ? 'text-black/80' : 'text-white/80'}`}>
                      {b.botName}
                    </span>
                  </div>
                  <span className={`tabular-nums text-[10.5px] shrink-0 ${sub}`}>
                    {b.tokens > 0
                      ? `${compactCount(b.tokens)}${b.activeRuns ? ' · live' : ` · ${b.runs}r`}`
                      : b.activeRuns
                        ? 'Working'
                        : `${b.runs}r`}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
};

export interface NotchUsageTriggerProps {
  usageReport?: session.UsageReport | null;
  usageError?: string | null;
  defaultDriver?: UsageDriverName;
  defaultAccount?: string;
  isLight?: boolean;
  onOpenChange?: (open: boolean) => void;
  className?: string;
}

const POPOVER_WIDTH = 315;
const VIEWPORT_MARGIN = 12;

export const NotchUsageTrigger: React.FC<NotchUsageTriggerProps> = ({
  usageReport,
  usageError,
  defaultDriver,
  defaultAccount,
  isLight = false,
  onOpenChange,
  className,
}) => {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const [position, setPosition] = useState<{ top: number; left: number }>({ top: 0, left: 0 });
  const onOpenChangeRef = useRef(onOpenChange);
  onOpenChangeRef.current = onOpenChange;
  const didMountRef = useRef(false);

  const state = useNotchUsageState({
    usageReport,
    usageError,
    defaultDriver,
    defaultAccount,
    isLight,
    isOpen: open,
  });

  useEffect(() => {
    if (!didMountRef.current) {
      didMountRef.current = true;
      return;
    }
    onOpenChangeRef.current?.(open);
  }, [open]);

  useLayoutEffect(() => {
    if (!open) return;

    const updatePosition = () => {
      const btn = triggerRef.current;
      if (!btn) return;
      const rect = btn.getBoundingClientRect();
      const left = Math.max(
        VIEWPORT_MARGIN,
        Math.min(
          window.innerWidth - POPOVER_WIDTH - VIEWPORT_MARGIN,
          rect.left + rect.width / 2 - POPOVER_WIDTH / 2,
        ),
      );
      const top = Math.max(VIEWPORT_MARGIN, rect.bottom + 8);
      setPosition({ top, left });
    };

    updatePosition();
    window.addEventListener('resize', updatePosition);
    window.addEventListener('scroll', updatePosition, true);
    return () => {
      window.removeEventListener('resize', updatePosition);
      window.removeEventListener('scroll', updatePosition, true);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;

    const handlePointerDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (triggerRef.current?.contains(target) || popoverRef.current?.contains(target)) {
        return;
      }
      setOpen(false);
    };

    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setOpen(false);
      }
    };

    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [open]);

  return (
    <>
      <NotchUsageRingButton
        ref={triggerRef}
        driverName={state.driverName}
        modelName={state.modelTheme.name}
        usedPercent={state.notchUsedPercent}
        ringColor={state.notchRingColor}
        isLight={isLight}
        onClick={(e) => {
          e.stopPropagation();
          setOpen((prev) => !prev);
        }}
        className={className}
      />
      {typeof document !== 'undefined' &&
        createPortal(
          <AnimatePresence>
            {open && (
              <motion.div
                ref={popoverRef}
                key="notch-usage-popover"
                initial={{ opacity: 0, scale: 0.96, y: -4 }}
                animate={{ opacity: 1, scale: 1, y: 0 }}
                exit={{ opacity: 0, scale: 0.96, y: -4 }}
                transition={{ duration: 0.15 }}
                className="fixed z-[95] w-[315px] rounded-[24px] overflow-hidden select-none pointer-events-auto"
                style={{
                  top: position.top,
                  left: position.left,
                  ['--wails-draggable' as string]: 'no-drag',
                  background: isLight
                    ? 'rgba(255, 255, 255, 0.94)'
                    : 'linear-gradient(135deg, #0B0A09 0%, #191616 100%)',
                  boxShadow: isLight
                    ? '0 8px 24px rgba(0, 0, 0, 0.08)'
                    : '0 10px 32px rgba(0, 0, 0, 0.65)',
                }}
              >
                <GlassBorder
                  radius={24}
                  strokeWidth={1}
                  align="inside"
                  gradient={
                    isLight
                      ? 'linear-gradient(135deg, rgba(0, 0, 0, 0.25) 0%, rgba(0, 0, 0, 0.06) 25%, rgba(0, 0, 0, 0) 45%, rgba(0, 0, 0, 0) 55%, rgba(0, 0, 0, 0.04) 75%, rgba(0, 0, 0, 0.18) 100%)'
                      : 'linear-gradient(135deg, rgba(255, 255, 255, 0.45) 0%, rgba(255, 255, 255, 0.10) 25%, rgba(255, 255, 255, 0) 45%, rgba(255, 255, 255, 0) 55%, rgba(255, 255, 255, 0.08) 75%, rgba(255, 255, 255, 0.32) 100%)'
                  }
                />
                <div className="relative z-10 w-full">
                  <NotchUsageCard state={state} isLight={isLight} onClose={() => setOpen(false)} />
                </div>
              </motion.div>
            )}
          </AnimatePresence>,
          document.body,
        )}
    </>
  );
};

export interface NotchMorphPillProps {
  children: React.ReactNode;
  usageReport?: session.UsageReport | null;
  usageError?: string | null;
  defaultDriver?: UsageDriverName;
  defaultAccount?: string;
  isLight?: boolean;
  onOpenChange?: (open: boolean) => void;
  className?: string;
}

const MORPH_SPRING = {
  type: 'spring' as const,
  stiffness: 440,
  damping: 32,
  mass: 0.8,
};

export const NotchMorphPill: React.FC<NotchMorphPillProps> = ({
  children,
  usageReport,
  usageError,
  defaultDriver,
  defaultAccount,
  isLight = false,
  onOpenChange,
  className = '',
}) => {
  const [mode, setMode] = useState<'idle' | 'usage'>('idle');
  const pillRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const compactRef = useRef<HTMLDivElement>(null);
  const [compactWidth, setCompactWidth] = useState<number | null>(null);
  const [contentHeight, setContentHeight] = useState(0);
  const onOpenChangeRef = useRef(onOpenChange);
  onOpenChangeRef.current = onOpenChange;
  const didMountRef = useRef(false);

  const isUsage = mode === 'usage';
  useSuppressNativeBrowser(isUsage);

  const state = useNotchUsageState({
    usageReport,
    usageError,
    defaultDriver,
    defaultAccount,
    isLight,
    isOpen: isUsage,
  });

  useEffect(() => {
    if (!didMountRef.current) {
      didMountRef.current = true;
      return;
    }
    onOpenChangeRef.current?.(isUsage);
  }, [isUsage]);

  useLayoutEffect(() => {
    if (mode !== 'idle') return;
    const el = compactRef.current;
    if (!el) return;
    const measure = () => {
      const next = Math.max(128, Math.ceil(el.getBoundingClientRect().width));
      setCompactWidth((prev) => (prev === next ? prev : next));
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [mode, children]);

  useLayoutEffect(() => {
    if (mode !== 'usage') return;
    const el = contentRef.current;
    if (!el) return;
    const measure = () => {
      const next = Math.ceil(el.getBoundingClientRect().height);
      if (next > 0) setContentHeight((prev) => (prev === next ? prev : next));
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [mode, state.limits.length, state.showAllLimits, state.hasQuota, state.botWindowUsage.length]);

  useEffect(() => {
    if (!isUsage) return;

    const handlePointerDown = (e: MouseEvent) => {
      if (pillRef.current && !pillRef.current.contains(e.target as Node)) {
        setMode('idle');
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setMode('idle');
      }
    };

    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [isUsage]);

  const targetWidth = isUsage ? POPOVER_WIDTH : compactWidth ?? 'auto';
  const targetHeight = isUsage ? Math.max(contentHeight, 120) : 36;
  const targetRadius = isUsage ? 24 : 18;

  return (
    <motion.div
      ref={pillRef}
      initial={false}
      animate={{
        width: targetWidth,
        height: targetHeight,
        borderRadius: targetRadius,
      }}
      transition={MORPH_SPRING}
      className={`relative z-[70] overflow-hidden select-none pointer-events-auto ${className}`}
      style={{
        ['--wails-draggable' as string]: 'no-drag',
        transformOrigin: 'top center',
        background: isLight
          ? 'rgba(255, 255, 255, 0.94)'
          : 'linear-gradient(135deg, #0B0A09 0%, #191616 100%)',
        boxShadow: isLight
          ? '0 8px 24px rgba(0, 0, 0, 0.08)'
          : '0 10px 32px rgba(0, 0, 0, 0.65)',
      }}
    >
      <GlassBorder
        radius={targetRadius}
        width={typeof targetWidth === 'number' ? targetWidth : undefined}
        height={targetHeight}
        strokeWidth={1}
        align="inside"
        gradient={
          isLight
            ? 'linear-gradient(135deg, rgba(0, 0, 0, 0.25) 0%, rgba(0, 0, 0, 0.06) 25%, rgba(0, 0, 0, 0) 45%, rgba(0, 0, 0, 0) 55%, rgba(0, 0, 0, 0.04) 75%, rgba(0, 0, 0, 0.18) 100%)'
            : 'linear-gradient(135deg, rgba(255, 255, 255, 0.45) 0%, rgba(255, 255, 255, 0.10) 25%, rgba(255, 255, 255, 0) 45%, rgba(255, 255, 255, 0) 55%, rgba(255, 255, 255, 0.08) 75%, rgba(255, 255, 255, 0.32) 100%)'
        }
      />

      <div ref={contentRef} className="w-full relative z-10" style={{ height: isUsage ? 'auto' : '100%' }}>
        <AnimatePresence mode="wait" initial={false}>
          {mode === 'idle' ? (
            <motion.div
              key="compact"
              ref={compactRef}
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              transition={{ duration: 0.12 }}
              className="w-max inline-flex items-center justify-between gap-1.5 h-[36px] pl-[9px] pr-[5px] whitespace-nowrap"
            >
              {children}
              <NotchUsageRingButton
                driverName={state.driverName}
                modelName={state.modelTheme.name}
                usedPercent={state.notchUsedPercent}
                ringColor={state.notchRingColor}
                isLight={isLight}
                onClick={(e) => {
                  e.stopPropagation();
                  setMode('usage');
                }}
              />
            </motion.div>
          ) : (
            <motion.div
              key="usage"
              initial={{ opacity: 0, scale: 0.96 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0, scale: 0.96 }}
              transition={{ duration: 0.15 }}
              className="w-full"
            >
              <NotchUsageCard state={state} isLight={isLight} onClose={() => setMode('idle')} />
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </motion.div>
  );
};
