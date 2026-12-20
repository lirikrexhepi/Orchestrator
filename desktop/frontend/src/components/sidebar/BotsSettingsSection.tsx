import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { KeyRound, X } from '../common/icons';
import { SettingsGroup, SettingsRow } from './SettingsParts';
import { ProviderLogo } from '../bots/BotAvatar';
import {
  BotUsageSummary,
  PresenceSlotModel,
  PresenceStatusModel,
  ProviderOption,
  botsApi,
} from '../bots/types';

function formatTokens(n: number): string {
  if (!n) return '0';
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${Math.round(n / 1_000)}k`;
  return String(n);
}

const MonoSwitch: React.FC<{
  checked: boolean;
  onChange: (next: boolean) => void;
  isLight: boolean;
  label: string;
}> = ({ checked, onChange, isLight, label }) => (
  <button
    type="button"
    role="switch"
    aria-checked={checked}
    aria-label={label}
    onClick={() => onChange(!checked)}
    className={`w-[32px] h-[18px] rounded-full transition-colors relative cursor-pointer shrink-0 ${
      checked
        ? isLight
          ? 'bg-black/85'
          : 'bg-white/90'
        : isLight
          ? 'bg-black/15'
          : 'bg-white/15'
    }`}
  >
    <span
      className={`block w-[14px] h-[14px] rounded-full transition-transform absolute top-[2px] left-[2px] ${
        checked ? 'translate-x-[14px]' : 'translate-x-0'
      } ${checked ? (isLight ? 'bg-white' : 'bg-[#0b0b0d]') : isLight ? 'bg-white' : 'bg-white/70'}`}
    />
  </button>
);

export const BotsSettingsSection: React.FC<{ isLight: boolean }> = ({ isLight }) => {
  const [globalPaused, setGlobalPaused] = useState(false);
  const [aboutMe, setAboutMe] = useState('');
  const [aboutDraft, setAboutDraft] = useState('');
  const [aboutDirty, setAboutDirty] = useState(false);
  const [savingAbout, setSavingAbout] = useState(false);
  const [botUsageStats, setBotUsageStats] = useState<BotUsageSummary | null>(null);
  const [usageWindow, setUsageWindow] = useState<'today' | '7d' | 'all'>('7d');
  const [presence, setPresence] = useState<PresenceStatusModel>({
    enabled: false,
    totalSamples: 0,
    populatedSlots: 0,
    currentScore: 0.5,
  });
  const [presenceSlots, setPresenceSlots] = useState<PresenceSlotModel[]>([]);
  const [providers, setProviders] = useState<ProviderOption[]>([]);
  const [allowedDrivers, setAllowedDrivers] = useState<string[]>([]);
  const [secretNames, setSecretNames] = useState<string[]>([]);
  const [addingSecret, setAddingSecret] = useState(false);
  const [secretName, setSecretName] = useState('');
  const [secretValue, setSecretValue] = useState('');

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const inputBg = isLight ? 'bg-black/[0.04] text-black placeholder:text-black/30' : 'bg-white/[0.04] text-white/90 placeholder:text-white/30';

  const refresh = useCallback(async () => {
    const api = botsApi();
    if (!api) return;
    try {
      const [ov, about, usage, pr, slots, provs, allowed, secrets] = await Promise.all([
        api.GetBotsOverview?.(),
        api.GetBotAboutMe?.(),
        api.GetBotUsageStats?.(),
        api.GetPresenceStatus?.(),
        api.GetPresenceSlots?.(),
        api.ListProviders?.(false),
        api.GetBotAllowedDrivers?.(),
        api.ListBotSecrets?.(),
      ]);
      if (ov) setGlobalPaused(Boolean(ov.globalPaused));
      if (typeof about === 'string') {
        setAboutMe(about);
      }
      if (usage) setBotUsageStats(usage);
      if (pr) setPresence(pr);
      if (Array.isArray(slots)) setPresenceSlots(slots);
      if (Array.isArray(allowed)) setAllowedDrivers(allowed.map((d) => d.toLowerCase()));
      if (Array.isArray(secrets)) setSecretNames(secrets);
      if (Array.isArray(provs)) {
        setProviders(
          provs.map((p) => {
            const raw = p as { displayName?: string };
            return {
              driver: p.driver,
              label: raw.displayName || p.label || p.driver,
              availability: p.availability,
              models: [],
            };
          }),
        );
      }
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void refresh();
    const off = EventsOn('bots:changed', () => {
      void refresh();
    });
    return () => {
      if (typeof off === 'function') off();
    };
  }, [refresh]);

  useEffect(() => {
    if (!aboutDirty) {
      setAboutDraft(aboutMe);
    }
  }, [aboutMe, aboutDirty]);

  const handleToggleGlobalPause = (active: boolean) => {
    const nextPaused = !active;
    setGlobalPaused(nextPaused);
    void botsApi()?.SetBotsGlobalPaused?.(nextPaused).then(() => refresh());
  };

  const handleSaveAboutMe = async () => {
    const api = botsApi();
    if (!api?.SaveBotAboutMe || savingAbout) return;
    setSavingAbout(true);
    try {
      await api.SaveBotAboutMe(aboutDraft);
      setAboutMe(aboutDraft);
      setAboutDirty(false);
    } finally {
      setSavingAbout(false);
    }
  };

  const handleToggleAllowedDriver = (driver: string) => {
    const api = botsApi();
    if (!api?.SetBotAllowedDrivers) return;
    const key = driver.toLowerCase();
    const allKeys = providers.map((p) => p.driver.toLowerCase());
    const current = allowedDrivers.length === 0 ? allKeys : allowedDrivers;
    const next = current.includes(key) ? current.filter((d) => d !== key) : [...current, key];
    if (next.length === 0) return;
    const payload = next.length >= allKeys.length ? [] : next;
    void api.SetBotAllowedDrivers(payload).then((saved) => {
      if (Array.isArray(saved)) setAllowedDrivers(saved.map((d) => d.toLowerCase()));
    });
  };

  const handleSaveSecret = async () => {
    const name = secretName.trim();
    const val = secretValue.trim();
    if (!name || !val) return;
    await botsApi()?.SetBotSecret?.(name, val);
    setSecretName('');
    setSecretValue('');
    setAddingSecret(false);
    void refresh();
  };

  const slotGrid = useMemo(() => {
    const map = new Map<string, number>();
    for (const s of presenceSlots) {
      map.set(`${s.weekday}-${s.hour}`, s.idleOpportunity);
    }
    return map;
  }, [presenceSlots]);

  const totalTokensForWindow = botUsageStats
    ? usageWindow === 'today'
      ? botUsageStats.totalTokensToday
      : usageWindow === '7d'
        ? botUsageStats.totalTokens7d
        : botUsageStats.totalTokensAll
    : 0;
  const totalRunsForWindow = botUsageStats
    ? usageWindow === 'today'
      ? botUsageStats.totalRunsToday
      : usageWindow === '7d'
        ? botUsageStats.totalRuns7d
        : botUsageStats.totalRunsAll
    : 0;
  const totalCacheRead7d = botUsageStats?.totalCacheReadTokens7d ?? 0;
  const totalInput7d = botUsageStats?.totalInputTokens7d ?? 0;
  const cacheHitPct =
    usageWindow === '7d' && totalCacheRead7d > 0 && totalCacheRead7d + totalInput7d > 0
      ? Math.round((totalCacheRead7d / (totalCacheRead7d + totalInput7d)) * 100)
      : null;
  const getBotTokens = (b: NonNullable<typeof botUsageStats>['bots'][number]) =>
    usageWindow === 'today' ? b.tokensToday : usageWindow === '7d' ? b.tokens7d : b.tokensTotal;
  const getBotRuns = (b: NonNullable<typeof botUsageStats>['bots'][number]) =>
    usageWindow === 'today' ? b.runsToday : usageWindow === '7d' ? b.runs7d : b.runsTotal;
  const maxBotTokens = botUsageStats
    ? Math.max(1, ...botUsageStats.bots.slice(0, 8).map(getBotTokens))
    : 1;

  return (
    <div className="flex flex-col gap-5">
      <SettingsGroup title="Runtime" isLight={isLight}>
        <SettingsRow
          title={globalPaused ? 'All bots paused' : 'Bots active'}
          isLight={isLight}
          control={
            <MonoSwitch
              checked={!globalPaused}
              onChange={handleToggleGlobalPause}
              isLight={isLight}
              label="Bots active"
            />
          }
        />
      </SettingsGroup>

      <SettingsGroup title="About you" isLight={isLight}>
        <div className="px-3.5 py-3 space-y-2">
          <div className="flex items-center justify-between gap-2 text-[11px]">
            <span className={`tabular-nums ${muted}`}>{aboutDraft.length} chars</span>
            {aboutDirty && (
              <button
                type="button"
                disabled={savingAbout}
                onClick={() => void handleSaveAboutMe()}
                className={`font-medium cursor-pointer disabled:opacity-40 ${fg}`}
              >
                {savingAbout ? 'Saving…' : 'Save'}
              </button>
            )}
          </div>
          <textarea
            rows={4}
            value={aboutDraft}
            onChange={(e) => {
              setAboutDraft(e.target.value);
              setAboutDirty(true);
            }}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                e.preventDefault();
                void handleSaveAboutMe();
              }
            }}
            placeholder="Shared profile for all bots…"
            className={`w-full p-2.5 rounded-[8px] outline-none resize-none leading-relaxed text-[12px] ${inputBg}`}
          />
        </div>
      </SettingsGroup>

      <SettingsGroup title="Usage" isLight={isLight}>
        <div className="px-3.5 py-3 space-y-3 text-[12px]">
          <div className="flex items-center justify-between gap-2">
            <div className={`text-[11.5px] tabular-nums ${muted}`}>
              {formatTokens(totalTokensForWindow)} · {totalRunsForWindow} runs
              {cacheHitPct !== null && ` · ${cacheHitPct}% cache-hit`}
            </div>
            <div className="flex items-center gap-3 text-[11.5px]">
              {([
                { id: 'today', label: 'Today' },
                { id: '7d', label: '7d' },
                { id: 'all', label: 'All' },
              ] as const).map((w) => (
                <button
                  key={w.id}
                  type="button"
                  onClick={() => setUsageWindow(w.id)}
                  className={`cursor-pointer transition-colors ${
                    usageWindow === w.id
                      ? isLight
                        ? 'text-black font-medium'
                        : 'text-white font-medium'
                      : isLight
                        ? 'text-black/40 hover:text-black/70'
                        : 'text-white/40 hover:text-white/70'
                  }`}
                >
                  {w.label}
                </button>
              ))}
            </div>
          </div>

          {!botUsageStats || botUsageStats.bots.length === 0 ? (
            <div className={`text-[11.5px] ${muted}`}>No runs yet.</div>
          ) : (
            <div className="space-y-2">
              {botUsageStats.bots.slice(0, 8).map((b) => {
                const tokens = getBotTokens(b);
                const runsCount = getBotRuns(b);
                const pct = tokens > 0 ? Math.max(2, Math.round((tokens / maxBotTokens) * 100)) : 0;
                return (
                  <div key={b.botId} className="space-y-1">
                    <div className="flex items-center justify-between text-[11.5px] gap-2">
                      <span className={`truncate ${subtle}`}>{b.botName}</span>
                      <span className={`tabular-nums shrink-0 ${muted}`}>
                        {formatTokens(tokens)} · {runsCount}
                      </span>
                    </div>
                    <div className={`h-[3px] w-full rounded-full overflow-hidden ${isLight ? 'bg-black/10' : 'bg-white/10'}`}>
                      <div
                        className={`h-full rounded-full transition-all ${isLight ? 'bg-black/65' : 'bg-white/65'}`}
                        style={{ width: `${pct}%` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          {botUsageStats && botUsageStats.accounts.length > 0 && (
            <div className={`pt-2 border-t space-y-1 ${isLight ? 'border-black/[0.06]' : 'border-white/[0.06]'}`}>
              {botUsageStats.accounts.slice(0, 5).map((a) => (
                <div
                  key={`${a.driver}:${a.account}`}
                  className="flex items-center justify-between text-[11px] gap-2"
                >
                  <span className={`truncate ${subtle}`}>
                    {a.driver} · {a.account}
                  </span>
                  <span className={`tabular-nums shrink-0 ${muted}`}>
                    {formatTokens(a.tokens7d)}
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      </SettingsGroup>

      <SettingsGroup title="Activity learning" isLight={isLight}>
        <SettingsRow
          title="Learn quiet windows"
          isLight={isLight}
          control={
            <MonoSwitch
              checked={presence.enabled}
              onChange={(v) => void botsApi()?.SetPresenceEnabled?.(v).then(() => refresh())}
              isLight={isLight}
              label="Learn quiet windows"
            />
          }
        >
          {presence.enabled && (
            <div className="pt-2 space-y-2.5">
              <div className="flex items-center justify-between text-[11px]">
                <span className={subtle}>
                  {presence.currentScore >= 0.65 ? 'Quiet window' : 'Active'}
                </span>
                <span className={`tabular-nums ${muted}`}>{Math.round(presence.currentScore * 100)}% idle</span>
              </div>
              <div className="flex flex-col gap-[2px] overflow-x-auto">
                {([
                  [1, 'm'],
                  [2, 't'],
                  [3, 'w'],
                  [4, 't'],
                  [5, 'f'],
                  [6, 's'],
                  [0, 's'],
                ] as const).map(([day, label]) => (
                  <div key={day} className="flex items-center gap-[2px]">
                    <span className={`w-3 text-[9px] shrink-0 ${muted}`}>{label}</span>
                    {Array.from({ length: 24 }, (_, hr) => {
                      const score = slotGrid.get(`${day}-${hr}`) ?? 0;
                      const opacity = score <= 0.05 ? 0.06 : Math.min(0.92, 0.15 + score * 0.77);
                      return (
                        <span
                          key={hr}
                          title={`${label.toUpperCase()} ${String(hr).padStart(2, '0')}:00 · ${Math.round(score * 100)}% idle`}
                          className="w-[8px] h-[8px] rounded-[2px] shrink-0"
                          style={{
                            backgroundColor: isLight
                              ? `rgba(0,0,0,${opacity})`
                              : `rgba(255,255,255,${opacity})`,
                          }}
                        />
                      );
                    })}
                  </div>
                ))}
              </div>
              {presence.bestWindows && presence.bestWindows.length > 0 && (
                <div className={`text-[11px] leading-snug ${muted}`}>
                  {presence.bestWindows
                    .slice(0, 3)
                    .map(
                      (w) =>
                        `${['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'][w.weekday]} ${String(w.hour).padStart(2, '0')}:00`,
                    )
                    .join(', ')}
                </div>
              )}
              <div className="flex items-center justify-between text-[11px]">
                <span className={muted}>{presence.populatedSlots}/168 hours</span>
                <button
                  type="button"
                  onClick={() => void botsApi()?.WipePresenceData?.().then(() => refresh())}
                  className={`cursor-pointer transition-colors ${muted} ${
                    isLight ? 'hover:text-black' : 'hover:text-white'
                  }`}
                >
                  wipe data
                </button>
              </div>
            </div>
          )}
        </SettingsRow>
      </SettingsGroup>

      <SettingsGroup title="Allowed CLIs" isLight={isLight}>
        {providers.length === 0 ? (
          <div className={`px-3.5 py-3 text-[11.5px] ${muted}`}>No providers detected.</div>
        ) : (
          providers.map((p) => {
            const isAllowed =
              allowedDrivers.length === 0 || allowedDrivers.includes(p.driver.toLowerCase());
            return (
              <div key={p.driver} className="px-3.5 py-2.5 flex items-center justify-between gap-3">
                <div className="flex items-center gap-2.5 min-w-0">
                  <ProviderLogo driver={p.driver} isLight={isLight} size={14} />
                  <span className={`text-[12.5px] font-medium truncate ${isAllowed ? fg : muted}`}>
                    {p.label}
                  </span>
                </div>
                <MonoSwitch
                  checked={isAllowed}
                  onChange={() => handleToggleAllowedDriver(p.driver)}
                  isLight={isLight}
                  label={p.label}
                />
              </div>
            );
          })
        )}
      </SettingsGroup>

      <SettingsGroup title="Secret vault" isLight={isLight}>
        <div className="px-3.5 py-3 space-y-2.5 text-[12px]">
          <div className="flex items-center justify-between">
            <span className={`text-[11.5px] ${muted}`}>
              {secretNames.length === 0 ? 'No secrets stored' : `${secretNames.length} stored`}
            </span>
            <button
              type="button"
              onClick={() => setAddingSecret((v) => !v)}
              className={`text-[11.5px] font-medium cursor-pointer transition-colors ${subtle} ${
                isLight ? 'hover:text-black' : 'hover:text-white'
              }`}
            >
              {addingSecret ? 'Cancel' : '+ Add key'}
            </button>
          </div>
          {addingSecret && (
            <div className="space-y-1.5 pt-0.5">
              <input
                type="text"
                value={secretName}
                onChange={(e) => setSecretName(e.target.value)}
                placeholder="KEY_NAME"
                className={`w-full h-[30px] px-2.5 rounded-[8px] font-mono text-[11.5px] outline-none ${inputBg}`}
              />
              <input
                type="password"
                value={secretValue}
                onChange={(e) => setSecretValue(e.target.value)}
                placeholder="Secret value"
                className={`w-full h-[30px] px-2.5 rounded-[8px] font-mono text-[11.5px] outline-none ${inputBg}`}
              />
              <button
                type="button"
                disabled={!secretName.trim() || !secretValue.trim()}
                onClick={() => void handleSaveSecret()}
                className={`h-[28px] px-3 rounded-[8px] text-[11.5px] font-medium cursor-pointer disabled:opacity-40 ${
                  isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
                }`}
              >
                Save secret
              </button>
            </div>
          )}
          {secretNames.length > 0 && (
            <div className="space-y-1.5 pt-0.5">
              {secretNames.map((k) => (
                <div key={k} className="flex items-center justify-between text-[11.5px] font-mono">
                  <span className={`flex items-center gap-2 ${subtle}`}>
                    <KeyRound size={12} className={muted} />
                    {k}
                  </span>
                  <button
                    type="button"
                    onClick={() => void botsApi()?.DeleteBotSecret?.(k).then(() => refresh())}
                    className={`cursor-pointer transition-colors ${muted} ${
                      isLight ? 'hover:text-black' : 'hover:text-white'
                    }`}
                  >
                    <X size={13} />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      </SettingsGroup>
    </div>
  );
};
