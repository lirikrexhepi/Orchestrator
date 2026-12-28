import { Button, Switch, TextArea, TextField } from '../../kit';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { KeyRound } from '../common/icons';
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
  const [confirmDeleteSecret, setConfirmDeleteSecret] = useState<string | null>(null);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const muted = isLight ? 'text-black/45' : 'text-white/40';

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

  const handleDeleteSecret = async (name: string) => {
    await botsApi()?.DeleteBotSecret?.(name);
    setConfirmDeleteSecret(null);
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
  const getBotTokens = (b: NonNullable<typeof botUsageStats>['bots'][number]) =>
    usageWindow === 'today' ? b.tokensToday : usageWindow === '7d' ? b.tokens7d : b.tokensTotal;
  const getBotRuns = (b: NonNullable<typeof botUsageStats>['bots'][number]) =>
    usageWindow === 'today' ? b.runsToday : usageWindow === '7d' ? b.runs7d : b.runsTotal;
  const maxBotTokens = botUsageStats
    ? Math.max(1, ...botUsageStats.bots.slice(0, 8).map(getBotTokens))
    : 1;

  return (
    <div className="flex flex-col gap-5">
      <SettingsGroup title="Status" isLight={isLight}>
        <SettingsRow
          title={globalPaused ? 'Bots paused' : 'Bots active'}
          isLight={isLight}
          control={
            <Switch
              size="medium"
              checked={!globalPaused}
              onChange={handleToggleGlobalPause}
              label="Bots active"
            />
          }
        />
      </SettingsGroup>

      <SettingsGroup
        title="About you"
        isLight={isLight}
        action={
          aboutDirty ? (
            <Button
              disabled={savingAbout}
              onClick={() => void handleSaveAboutMe()}
              tone="normal"
              className="text-[11.5px] font-medium disabled:opacity-40"
            >
              {savingAbout ? 'Saving…' : 'Save'}
            </Button>
          ) : undefined
        }
      >
        <div className="px-3.5 py-3">
          <TextArea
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
            placeholder="Shared profile for all your bots…"
            className="w-full p-2.5 rounded-[8px] resize-none leading-relaxed text-[12px]"
          />
        </div>
      </SettingsGroup>

      <SettingsGroup title="Usage" isLight={isLight}>
        <div className="px-3.5 py-3 space-y-3 text-[12px]">
          <div className="flex items-center justify-between gap-2">
            <div className={`text-[11.5px] tabular-nums ${muted}`}>
              {totalRunsForWindow} {totalRunsForWindow === 1 ? 'run' : 'runs'} · {formatTokens(totalTokensForWindow)} tokens
            </div>
            <div className="flex items-center gap-3 text-[11.5px]">
              {([
                { id: 'today', label: 'Today' },
                { id: '7d', label: '7 days' },
                { id: 'all', label: 'All' },
              ] as const).map((w) => {
                const selected = usageWindow === w.id;
                return (
                  <Button
                    key={w.id}
                    variant="plain"
                    onClick={() => setUsageWindow(w.id)}
                    className={`tracking-tight transition-colors ${
                      selected
                        ? isLight
                          ? 'text-black font-medium'
                          : 'text-white font-medium'
                        : isLight
                          ? 'text-black/45 hover:text-black/75'
                          : 'text-white/40 hover:text-white/70'
                    }`}
                  >
                    {w.label}
                  </Button>
                );
              })}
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
                        {runsCount} · {formatTokens(tokens)}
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
        </div>
      </SettingsGroup>

      <SettingsGroup title="Quiet hours" isLight={isLight}>
        <SettingsRow
          title="Learn when you're away"
          isLight={isLight}
          control={
            <Switch
              size="medium"
              checked={presence.enabled}
              onChange={(v) => void botsApi()?.SetPresenceEnabled?.(v).then(() => refresh())}
              label="Learn when you're away"
            />
          }
        >
          {presence.enabled && (
            <div className="pt-2 space-y-2.5">
              <div className="flex items-center justify-between text-[11px]">
                <span className={subtle}>
                  {presence.currentScore >= 0.65 ? 'Quiet now' : 'Active now'}
                </span>
                <span className={`tabular-nums ${muted}`}>{Math.round(presence.currentScore * 100)}% idle</span>
              </div>
              <div className="flex flex-col gap-[2px] overflow-x-auto">
                {([
                  [1, 'M'],
                  [2, 'T'],
                  [3, 'W'],
                  [4, 'T'],
                  [5, 'F'],
                  [6, 'S'],
                  [0, 'S'],
                ] as const).map(([day, label]) => (
                  <div key={day} className="flex items-center gap-[2px]">
                    <span className={`w-3 text-[9px] shrink-0 ${muted}`}>{label}</span>
                    {Array.from({ length: 24 }, (_, hr) => {
                      const score = slotGrid.get(`${day}-${hr}`) ?? 0;
                      const opacity = score <= 0.05 ? 0.06 : Math.min(0.92, 0.15 + score * 0.77);
                      return (
                        <span
                          key={hr}
                          title={`${label} ${String(hr).padStart(2, '0')}:00 · ${Math.round(score * 100)}% idle`}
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
              <div className="flex items-center justify-between gap-2 text-[11px]">
                <span className={`truncate ${muted}`}>
                  {presence.bestWindows && presence.bestWindows.length > 0
                    ? `Best times: ${presence.bestWindows
                        .slice(0, 3)
                        .map(
                          (w) =>
                            `${['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][w.weekday]} ${String(w.hour).padStart(2, '0')}:00`,
                        )
                        .join(', ')}`
                    : ''}
                </span>
                <Button
                  onClick={() => void botsApi()?.WipePresenceData?.().then(() => refresh())}
                  tone="muted"
                  className="text-[11px] font-medium shrink-0"
                >
                  Reset
                </Button>
              </div>
            </div>
          )}
        </SettingsRow>
      </SettingsGroup>

      <SettingsGroup title="Providers" isLight={isLight}>
        {providers.length === 0 ? (
          <div className={`px-3.5 py-3 text-[11.5px] ${muted}`}>No providers available.</div>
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
                <Switch
                  size="medium"
                  checked={isAllowed}
                  onChange={() => handleToggleAllowedDriver(p.driver)}
                  label={p.label}
                />
              </div>
            );
          })
        )}
      </SettingsGroup>

      <SettingsGroup
        title="Saved keys"
        isLight={isLight}
        action={
          <Button
            onClick={() => {
              setAddingSecret((v) => !v);
              setSecretName('');
              setSecretValue('');
            }}
            tone="muted"
            className="text-[11.5px] font-medium"
          >
            {addingSecret ? 'Cancel' : 'Add'}
          </Button>
        }
      >
        <div className="px-3.5 py-3 space-y-2.5 text-[12px]">
          {!addingSecret && secretNames.length === 0 && (
            <span className={`text-[11.5px] ${muted}`}>No saved keys</span>
          )}
          {addingSecret && (
            <div className="space-y-2">
              <TextField
                type="text"
                autoFocus
                value={secretName}
                onChange={(e) => setSecretName(e.target.value)}
                placeholder="Key name"
                className="w-full h-[30px] px-3 rounded-full text-[12px]"
              />
              <TextField
                type="password"
                value={secretValue}
                onChange={(e) => setSecretValue(e.target.value)}
                placeholder="Value"
                className="w-full h-[30px] px-3 rounded-full text-[12px]"
              />
              <Button
                disabled={!secretName.trim() || !secretValue.trim()}
                onClick={() => void handleSaveSecret()}
                variant="soft"
                tone="normal"
                className="h-[28px] px-3.5 rounded-full text-[11.5px] font-medium disabled:opacity-40"
              >
                Save
              </Button>
            </div>
          )}
          {secretNames.length > 0 && (
            <div className="space-y-2 pt-0.5">
              {secretNames.map((k) => {
                const confirming = confirmDeleteSecret === k;
                return (
                  <div key={k} className="flex items-center justify-between gap-2 text-[11.5px]">
                    <span className={`flex items-center gap-2 font-mono truncate ${subtle}`}>
                      <KeyRound size={12} className={`shrink-0 ${muted}`} />
                      <span className="truncate">{k}</span>
                    </span>
                    {confirming ? (
                      <div className="flex items-center gap-2.5 shrink-0">
                        <Button
                          onClick={() => void handleDeleteSecret(k)}
                          variant="plain"
                          className="text-[11px] font-medium text-rose-400 hover:text-rose-300"
                        >
                          Remove
                        </Button>
                        <Button
                          onClick={() => setConfirmDeleteSecret(null)}
                          tone="muted"
                          className="text-[11px] font-medium"
                        >
                          Cancel
                        </Button>
                      </div>
                    ) : (
                      <Button
                        onClick={() => setConfirmDeleteSecret(k)}
                        tone="muted"
                        className="text-[11px] font-medium shrink-0"
                      >
                        Remove
                      </Button>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </SettingsGroup>
    </div>
  );
};
