import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowDown, ArrowUp, Check, ChevronDown, ChevronRight, Folder, Hash, KeyRound, Plus, Trash2, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { CleanDropdown } from '../common/CleanDropdown';
import { BotAvatar, PIXEL_MASCOTS, ProviderLogo } from './BotAvatar';
import { INSPECTOR_TABS, InspectorTab } from './botInspectorHelpers';
import {
  computeCacheHitPct7d,
  extractReadableMemoryNote,
  formatApproxUsage,
  formatBotUsagePair,
  formatMemoryEntryTitle,
} from './botUsageHelpers';
import {
  buildScopedModelOptions,
  isModelUnsupportedOnAccounts,
  reconcileModelForAccounts,
} from './botModelScope';
import {
  BotMemoryEntryModel,
  BotModel,
  BotRoomMessageModel,
  BotRoomModel,
  BotTriggerModel,
  BotUsageSummary,
  PresenceSlotModel,
  PresenceStatusModel,
  ProviderOption,
  UsageDriverSnapshot,
  botsApi,
} from './types';

const TALKING_STYLES: ReadonlyArray<{ id: 'warm' | 'casual' | 'crisp' | 'native'; label: string }> = [
  { id: 'warm', label: 'Warm' },
  { id: 'casual', label: 'Casual' },
  { id: 'crisp', label: 'Crisp' },
  { id: 'native', label: 'Native' },
];

const EXECUTOR_OPTIONS: Array<{ value: string; label: string }> = [
  { value: '', label: 'Default (Helium)' },
  { value: 'hydrogen', label: 'Hydrogen' },
  { value: 'helium', label: 'Helium' },
  { value: 'neon', label: 'Neon' },
  { value: 'sonnet', label: 'Sonnet 5.5' },
];

const RESPONDER_MODE_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'auto', label: 'Auto' },
  { value: 'lead', label: 'Lead bot' },
  { value: 'everyone', label: 'Everyone' },
  { value: 'mentions', label: 'Mentions only' },
];

const ToggleSwitch: React.FC<{ checked: boolean; onChange: (v: boolean) => void; isLight: boolean }> = ({
  checked,
  onChange,
  isLight,
}) => (
  <button
    type="button"
    role="switch"
    aria-checked={checked}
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

interface BotInspectorProps {
  isLight: boolean;
  creating: boolean;
  selectedBot: BotModel | null;
  draft: BotModel;
  onDraftChange: React.Dispatch<React.SetStateAction<BotModel>>;
  allBots: BotModel[];
  selectedRoom: BotRoomModel | null;
  creatingRoom: boolean;
  roomDraft: BotRoomModel;
  onRoomDraftChange: React.Dispatch<React.SetStateAction<BotRoomModel>>;
  onSaveRoom: () => void;
  onDeleteRoom: (id: string) => void;
  providers: ProviderOption[];
  allowedDrivers: string[];
  onToggleAllowedDriver: (driver: string) => void;
  globalPaused: boolean;
  onToggleGlobalPause: () => void;
  usageDrivers: UsageDriverSnapshot[];
  botUsageStats?: BotUsageSummary | null;
  botWindowUsageByBotId?: Record<string, number>;
  triggers: BotTriggerModel[];
  memoryFile: string;
  memoryEntries: BotMemoryEntryModel[];
  secretNames: string[];
  presence: PresenceStatusModel;
  presenceSlots: PresenceSlotModel[];
  saving: boolean;
  onSaveBot: () => void;
  onRemoveApprovalRule?: (botId: string, command: string) => Promise<void> | void;
  onDeleteBot: (id: string) => void;
  onDuplicateBot?: (botId: string) => Promise<void> | void;
  onClearBotRuns?: (botId: string) => Promise<void> | void;
  aboutMe?: string;
  onSaveAboutMe?: (content: string) => Promise<void> | void;
  roomMessages?: BotRoomMessageModel[];
  onRefresh: () => void;
  onClose?: () => void;
}

export const BotInspector: React.FC<BotInspectorProps> = ({
  isLight,
  creating,
  selectedBot,
  draft,
  onDraftChange,
  allBots,
  selectedRoom,
  creatingRoom,
  roomDraft,
  onRoomDraftChange,
  onSaveRoom,
  onDeleteRoom,
  providers,
  allowedDrivers,
  onToggleAllowedDriver,
  globalPaused,
  onToggleGlobalPause,
  usageDrivers,
  botUsageStats = null,
  botWindowUsageByBotId = {},
  triggers,
  memoryFile,
  memoryEntries,
  secretNames,
  presence,
  presenceSlots,
  saving,
  onSaveBot,
  onRemoveApprovalRule,
  onDeleteBot,
  onDuplicateBot,
  onClearBotRuns,
  aboutMe = '',
  onSaveAboutMe,
  roomMessages = [],
  onRefresh,
  onClose,
}) => {
  const [tab, setTab] = useState<InspectorTab>('identity');
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [pickingAvatar, setPickingAvatar] = useState(false);
  const [editingName, setEditingName] = useState(false);
  const [nameDraft, setNameDraft] = useState('');
  const nameInputRef = useRef<HTMLInputElement | null>(null);
  const [addingRoutine, setAddingRoutine] = useState(false);
  const [routineKind, setRoutineKind] = useState<BotTriggerModel['kind']>('falacy_board');
  const [routineLabel, setRoutineLabel] = useState('');
  const [routineCron, setRoutineCron] = useState('0 8 * * 1-5');
  const [routineBoard, setRoutineBoard] = useState('falacy');
  const [routineCmd, setRoutineCmd] = useState('');
  const [routineDir, setRoutineDir] = useState('');
  const [routineMins, setRoutineMins] = useState(15);

  const [memDraft, setMemDraft] = useState(memoryFile);
  const [memDirty, setMemDirty] = useState(false);
  const [pendingDeletes, setPendingDeletes] = useState<string[]>([]);
  const pendingDeleteTimersRef = useRef<Map<string, number>>(new Map());
  const [confirmClear, setConfirmClear] = useState(false);
  const confirmClearTimerRef = useRef<number | null>(null);
  const [aboutDraft, setAboutDraft] = useState(aboutMe);
  const [aboutDirty, setAboutDirty] = useState(false);
  const [savingAbout, setSavingAbout] = useState(false);
  const [usageWindow, setUsageWindow] = useState<'today' | '7d' | 'all'>('7d');
  const [copiedTranscript, setCopiedTranscript] = useState(false);
  const copyTimerRef = useRef<number | null>(null);
  const [secretName, setSecretName] = useState('FALACY_API_KEY');
  const [secretValue, setSecretValue] = useState('');
  const [addingSecret, setAddingSecret] = useState(false);
  const [compacting, setCompacting] = useState(false);

  useEffect(() => {
    setMemDraft(memoryFile);
    setMemDirty(false);
  }, [memoryFile, selectedBot?.id]);

  useEffect(() => {
    setAboutDraft(aboutMe);
    setAboutDirty(false);
  }, [aboutMe]);

  useEffect(() => {
    setEditingName(false);
    setAdvancedOpen(false);
    setConfirmClear(false);
    if (confirmClearTimerRef.current !== null) {
      window.clearTimeout(confirmClearTimerRef.current);
      confirmClearTimerRef.current = null;
    }
    const timers = pendingDeleteTimersRef.current;
    timers.forEach((id) => window.clearTimeout(id));
    timers.clear();
    setPendingDeletes([]);
  }, [selectedBot?.id]);

  useEffect(() => {
    if (editingName) {
      nameInputRef.current?.focus();
      nameInputRef.current?.select();
    }
  }, [editingName]);

  useEffect(() => {
    setCopiedTranscript(false);
    if (copyTimerRef.current !== null) {
      window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = null;
    }
  }, [selectedRoom?.id]);

  useEffect(() => {
    const timers = pendingDeleteTimersRef.current;
    return () => {
      timers.forEach((id) => window.clearTimeout(id));
      timers.clear();
      if (confirmClearTimerRef.current !== null) {
        window.clearTimeout(confirmClearTimerRef.current);
        confirmClearTimerRef.current = null;
      }
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, []);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const panelBg = isLight ? 'bg-[#f4f4f7]/75' : 'bg-[#0b0b0e]/78';
  const inputBg = isLight ? 'bg-black/[0.04] text-black' : 'bg-white/[0.04] text-white/90';

  const enabledProviders = useMemo(() => {
    if (allowedDrivers.length === 0) return providers;
    return providers.filter((p) => allowedDrivers.includes(p.driver.toLowerCase()));
  }, [providers, allowedDrivers]);

  const activeProvider = useMemo(
    () => providers.find((p) => p.driver === draft.driver) ?? enabledProviders[0] ?? providers[0],
    [providers, enabledProviders, draft.driver],
  );
  const effectiveFallbackDriver = draft.fallbackDriver || (draft.fallbackAccount ? draft.driver : '');
  const fallbackProvider = useMemo(
    () => providers.find((p) => p.driver === effectiveFallbackDriver),
    [providers, effectiveFallbackDriver],
  );
  const effectiveSubagentDriver = draft.subagentDriver || draft.driver;
  const subagentProvider = useMemo(
    () => providers.find((p) => p.driver === effectiveSubagentDriver) ?? activeProvider,
    [providers, effectiveSubagentDriver, activeProvider],
  );

  const providerOptions = useMemo(() => {
    const list =
      enabledProviders.length > 0
        ? enabledProviders
        : providers.length > 0
          ? providers
          : [
              { driver: 'antigravity', label: 'Antigravity', models: [] },
              { driver: 'claude', label: 'Claude', models: [] },
              { driver: 'opencode', label: 'OpenCode', models: [] },
              { driver: 'codex', label: 'Codex', models: [] },
            ];
    return list.map((p) => ({ value: p.driver, label: p.label }));
  }, [enabledProviders, providers]);

  const activeAccounts = activeProvider?.accounts || [];
  const selectedAccountIds = useMemo(() => {
    if (Array.isArray(draft.accountIds) && draft.accountIds.length > 0) {
      return draft.accountIds;
    }
    return draft.account ? [draft.account] : [];
  }, [draft.accountIds, draft.account]);

  const modelOptions = useMemo(
    () => buildScopedModelOptions(activeProvider, selectedAccountIds, draft.model, 'Default'),
    [activeProvider, selectedAccountIds, draft.model],
  );
  const primaryModelUnsupported = useMemo(
    () => isModelUnsupportedOnAccounts(activeProvider, selectedAccountIds, draft.model),
    [activeProvider, selectedAccountIds, draft.model],
  );

  const fallbackDriverOptions = useMemo(
    () => [
      { value: '', label: 'Wait for reset' },
      ...providers
        .filter((p) => {
          if (p.driver !== draft.driver) return true;
          return (p.accounts?.length || 0) > 1 || draft.fallbackDriver === draft.driver;
        })
        .map((p) => ({
          value: p.driver,
          label: p.driver === draft.driver ? `${p.label} (account)` : p.label,
        })),
    ],
    [providers, draft.driver, draft.fallbackDriver],
  );

  const fallbackAccountOptions = useMemo(() => {
    const accounts = fallbackProvider?.accounts || [];
    if (accounts.length === 0) return [];
    if (effectiveFallbackDriver === draft.driver) {
      const others = accounts.filter((a) => !selectedAccountIds.includes(a.id));
      const pool = others.length > 0 ? others : accounts;
      return pool.map((a) => ({ value: a.id, label: a.name || a.id }));
    }
    return [
      { value: '', label: 'Default' },
      ...accounts.map((a) => ({ value: a.id, label: a.name || a.id })),
    ];
  }, [fallbackProvider, effectiveFallbackDriver, draft.driver, selectedAccountIds]);

  const fallbackModelOptions = useMemo(
    () =>
      buildScopedModelOptions(
        fallbackProvider,
        draft.fallbackAccount ? [draft.fallbackAccount] : [],
        draft.fallbackModel,
        'Default',
      ),
    [fallbackProvider, draft.fallbackAccount, draft.fallbackModel],
  );
  const fallbackModelUnsupported = useMemo(
    () =>
      isModelUnsupportedOnAccounts(
        fallbackProvider,
        draft.fallbackAccount ? [draft.fallbackAccount] : [],
        draft.fallbackModel,
      ),
    [fallbackProvider, draft.fallbackAccount, draft.fallbackModel],
  );

  const subagentDriverOptions = useMemo(
    () => [
      { value: '', label: 'Same as bot' },
      ...providerOptions,
    ],
    [providerOptions],
  );

  const subagentAccounts = subagentProvider?.accounts || [];
  const selectedSubagentAccounts = useMemo(
    () => (Array.isArray(draft.subagentAccounts) ? draft.subagentAccounts : []),
    [draft.subagentAccounts],
  );

  const subagentModelScopeIds = useMemo(
    () =>
      selectedSubagentAccounts.length > 0
        ? selectedSubagentAccounts
        : effectiveSubagentDriver === draft.driver
          ? selectedAccountIds
          : [],
    [selectedSubagentAccounts, effectiveSubagentDriver, draft.driver, selectedAccountIds],
  );

  const subagentModelOptions = useMemo(
    () =>
      buildScopedModelOptions(
        subagentProvider,
        subagentModelScopeIds,
        draft.subagentModel || '',
        'Same as bot',
      ),
    [subagentProvider, subagentModelScopeIds, draft.subagentModel],
  );

  const toggleSubagentAccount = (accId: string) => {
    onDraftChange((d) => {
      const current = Array.isArray(d.subagentAccounts) ? d.subagentAccounts : [];
      const next = current.includes(accId) ? current.filter((id) => id !== accId) : [...current, accId];
      const scopeIds =
        next.length > 0
          ? next
          : (d.subagentDriver || d.driver) === d.driver
            ? Array.isArray(d.accountIds) && d.accountIds.length > 0
              ? d.accountIds
              : d.account
                ? [d.account]
                : []
            : [];
      return {
        ...d,
        subagentAccounts: next,
        subagentModel: reconcileModelForAccounts(subagentProvider, scopeIds, d.subagentModel || ''),
      };
    });
  };

  const moveSubagentAccount = (idx: number, dir: -1 | 1) => {
    onDraftChange((d) => {
      const list = [...(Array.isArray(d.subagentAccounts) ? d.subagentAccounts : [])];
      const nextIdx = idx + dir;
      if (nextIdx < 0 || nextIdx >= list.length) return d;
      const tmp = list[idx];
      list[idx] = list[nextIdx];
      list[nextIdx] = tmp;
      return { ...d, subagentAccounts: list };
    });
  };

  const toggleAccountId = (accId: string) => {
    onDraftChange((d) => {
      const current =
        Array.isArray(d.accountIds) && d.accountIds.length > 0
          ? d.accountIds
          : d.account
            ? [d.account]
            : [];
      const next = current.includes(accId)
        ? current.filter((id) => id !== accId)
        : [...current, accId];
      return {
        ...d,
        accountIds: next,
        account: next[0] || '',
        model: reconcileModelForAccounts(activeProvider, next, d.model),
      };
    });
  };

  const toggleAllAccounts = () => {
    const allIds = activeAccounts.map((a) => a.id);
    const allSelected = allIds.length > 0 && allIds.every((id) => selectedAccountIds.includes(id));
    const nextIds = allSelected ? [] : allIds;
    onDraftChange((d) => ({
      ...d,
      accountIds: nextIds,
      account: nextIds[0] || '',
      model: reconcileModelForAccounts(activeProvider, nextIds, d.model),
    }));
  };

  const activeQuotaLimits = useMemo(() => {
    const primaryAcc = selectedAccountIds[0] || 'default';
    const match =
      usageDrivers.find(
        (d) =>
          d.driver.toLowerCase() === draft.driver.toLowerCase() &&
          (d.account || 'default').toLowerCase() === primaryAcc.toLowerCase(),
      ) ?? usageDrivers.find((d) => d.driver.toLowerCase() === draft.driver.toLowerCase());
    return (match?.limits || []).filter((l) => typeof l.usedPercent === 'number').slice(0, 2);
  }, [usageDrivers, draft.driver, selectedAccountIds]);

  const commitNameEdit = () => {
    const trimmed = nameDraft.trim();
    if (trimmed) {
      onDraftChange((d) => ({ ...d, name: trimmed }));
    }
    setEditingName(false);
  };

  const handleSaveMemory = () => {
    if (!selectedBot) return;
    void botsApi()
      ?.SaveBotMemoryFile?.(selectedBot.id, memDraft)
      .then(() => {
        setMemDirty(false);
        onRefresh();
      });
  };

  const scheduleMemoryKeyDelete = (key: string) => {
    if (!selectedBot) return;
    const botId = selectedBot.id;
    const existing = pendingDeleteTimersRef.current.get(key);
    if (existing !== undefined) window.clearTimeout(existing);
    setPendingDeletes((prev) => (prev.includes(key) ? prev : [...prev, key]));
    const timer = window.setTimeout(() => {
      pendingDeleteTimersRef.current.delete(key);
      setPendingDeletes((prev) => prev.filter((k) => k !== key));
      void botsApi()
        ?.DeleteBotMemoryKey?.(botId, key)
        .then(() => onRefresh());
    }, 5000);
    pendingDeleteTimersRef.current.set(key, timer);
  };

  const undoMemoryKeyDelete = (key: string) => {
    const timer = pendingDeleteTimersRef.current.get(key);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      pendingDeleteTimersRef.current.delete(key);
    }
    setPendingDeletes((prev) => prev.filter((k) => k !== key));
  };

  const handleSaveAboutMe = async () => {
    if (!onSaveAboutMe || savingAbout) return;
    setSavingAbout(true);
    try {
      await onSaveAboutMe(aboutDraft);
      setAboutDirty(false);
    } finally {
      setSavingAbout(false);
    }
  };

  const handleClearClick = () => {
    if (!selectedBot) return;
    if (!confirmClear) {
      setConfirmClear(true);
      if (confirmClearTimerRef.current !== null) window.clearTimeout(confirmClearTimerRef.current);
      confirmClearTimerRef.current = window.setTimeout(() => {
        setConfirmClear(false);
        confirmClearTimerRef.current = null;
      }, 4000);
      return;
    }
    if (confirmClearTimerRef.current !== null) {
      window.clearTimeout(confirmClearTimerRef.current);
      confirmClearTimerRef.current = null;
    }
    setConfirmClear(false);
    void onClearBotRuns?.(selectedBot.id);
  };

  const handleCopyTranscript = () => {
    const text = roomMessages.map((m) => `${m.senderName}: ${m.text}`).join('\n');
    void navigator.clipboard?.writeText(text).then(() => {
      setCopiedTranscript(true);
      if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = window.setTimeout(() => {
        setCopiedTranscript(false);
        copyTimerRef.current = null;
      }, 2000);
    });
  };

  const handleBrowse = async (onPicked: (p: string) => void) => {
    const picked = await botsApi()?.OpenDirectoryDialog?.();
    if (picked) onPicked(picked);
  };

  const handleAddRoutine = async () => {
    if (!selectedBot) return;
    const cfg: Record<string, unknown> = {};
    let label = routineLabel.trim();
    if (routineKind === 'cron') {
      cfg.cron = routineCron.trim();
      if (!label) label = routineCron.trim();
    } else if (routineKind === 'falacy_board') {
      cfg.boardName = routineBoard.trim() || 'falacy';
      cfg.intervalMinutes = routineMins;
      cfg.secretKey = 'FALACY_API_KEY';
      if (!label) label = `Watch ${cfg.boardName} board`;
    } else if (routineKind === 'shell_check') {
      cfg.command = routineCmd.trim();
      cfg.intervalMinutes = routineMins;
      if (!label) label = 'Shell check';
    } else if (routineKind === 'file_watch') {
      cfg.watchDir = routineDir.trim() || draft.cwd;
      cfg.intervalMinutes = routineMins;
      if (!label) label = 'Watch folder';
    } else if (routineKind === 'interval') {
      cfg.intervalMinutes = routineMins;
      if (!label) label = `Every ${routineMins}m`;
    } else if (routineKind === 'smart_idle') {
      cfg.minIdleScore = 0.65;
      if (!label) label = 'Smart idle window';
    } else if (routineKind === 'on_boot') {
      if (!label) label = 'On PC startup';
    }

    await botsApi()?.SaveBotTrigger?.({
      id: '',
      botId: selectedBot.id,
      kind: routineKind,
      label,
      configJson: JSON.stringify(cfg),
      lastStateHash: '',
      enabled: true,
    });
    setAddingRoutine(false);
    setRoutineLabel('');
    onRefresh();
  };

  const handleSaveSecret = async () => {
    if (!secretName.trim() || !secretValue.trim()) return;
    await botsApi()?.SetBotSecret?.(secretName.trim(), secretValue.trim());
    setSecretValue('');
    setAddingSecret(false);
    onRefresh();
  };

  // Compact 7x24 monochrome idle-opportunity matrix (AGENTS.md: dense 8px squares, 2px gap)
  const slotGrid = useMemo(() => {
    const map = new Map<string, number>();
    for (const s of presenceSlots) {
      map.set(`${s.weekday}-${s.hour}`, s.idleOpportunity);
    }
    return map;
  }, [presenceSlots]);

  const presenceSection = (
    <div className="space-y-2.5 text-[12px]">
      <div className="flex items-center justify-between">
        <div className={fg}>Activity learning</div>
        <ToggleSwitch
          checked={presence.enabled}
          onChange={(v) => void botsApi()?.SetPresenceEnabled?.(v).then(() => onRefresh())}
          isLight={isLight}
        />
      </div>
      {presence.enabled && (
        <div className="pt-1 space-y-2">
          <div className="flex items-center justify-between text-[11px]">
            <span className={subtle}>
              right now: {presence.currentScore >= 0.65 ? 'quiet window' : 'active'}
            </span>
            <span className={`tabular-nums ${muted}`}>{Math.round(presence.currentScore * 100)}% idle</span>
          </div>
          <div className="flex flex-col gap-[2px]">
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
                <span className={`w-2.5 text-[8.5px] shrink-0 ${muted}`}>{label}</span>
                {Array.from({ length: 24 }, (_, hr) => {
                  const score = slotGrid.get(`${day}-${hr}`) ?? 0;
                  const opacity = score <= 0.05 ? 0.06 : Math.min(0.92, 0.15 + score * 0.77);
                  return (
                    <span
                      key={hr}
                      title={`${label.toUpperCase()} ${String(hr).padStart(2, '0')}:00 · ${Math.round(score * 100)}% idle`}
                      className="w-[8px] h-[8px] rounded-[2px]"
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
            <div className={`text-[10.5px] leading-snug ${muted}`}>
              {`quietest windows: ${presence.bestWindows
                .slice(0, 3)
                .map((w) => `${['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'][w.weekday]} ${String(w.hour).padStart(2, '0')}:00`)
                .join(', ')}`}
            </div>
          )}
          <div className="flex items-center justify-between text-[10.5px]">
            <span className={muted}>{presence.populatedSlots}/168 hours learned</span>
            <button
              type="button"
              onClick={() => void botsApi()?.WipePresenceData?.().then(() => onRefresh())}
              className={`cursor-pointer ${muted} hover:text-white`}
            >
              wipe data
            </button>
          </div>
        </div>
      )}
    </div>
  );

  // Multi-Bot Room Inspector Mode (unified with Bot Inspector styling)
  if (creatingRoom || selectedRoom) {
    const toggleMember = (botId: string) => {
      onRoomDraftChange((prev) => {
        const has = prev.memberBotIds.includes(botId);
        return {
          ...prev,
          memberBotIds: has
            ? prev.memberBotIds.filter((id) => id !== botId)
            : [...prev.memberBotIds, botId],
        };
      });
    };
    const memberBots = allBots.filter((b) => roomDraft.memberBotIds.includes(b.id));

    return (
      <aside className={`w-[304px] shrink-0 h-full flex flex-col border-l ${hairline} ${panelBg}`}>
        <div className="px-5 pt-[38px] pb-3 flex flex-col items-center text-center relative">
          {onClose && (
            <button
              type="button"
              onClick={onClose}
              title="Close details"
              className={`absolute top-[38px] right-4 p-1 rounded-[7px] cursor-pointer transition-colors ${muted} ${
                isLight ? 'hover:text-black' : 'hover:text-white'
              }`}
            >
              <X size={14} />
            </button>
          )}
          <div className="h-[44px] flex items-center justify-center mb-2">
            {memberBots.length > 0 ? (
              <div className="flex items-center -space-x-1.5">
                {memberBots.slice(0, 4).map((b) => (
                  <BotAvatar key={b.id} icon={b.icon} seed={b.id} size={28} />
                ))}
              </div>
            ) : (
              <Hash size={22} className={muted} />
            )}
          </div>
          <div className={`text-[13.5px] font-medium truncate max-w-full ${fg}`}>
            {roomDraft.name.trim() || (creatingRoom ? 'New Room' : selectedRoom?.name || 'Room')}
          </div>
        </div>
        <ScrollArea className="flex-1 min-h-0 px-5 pb-4">
          <div className="space-y-4 text-[12px]">
            <div>
              <label className={`block mb-1 text-[11px] ${muted}`}>Name</label>
              <input
                type="text"
                value={roomDraft.name}
                onChange={(e) => onRoomDraftChange((r) => ({ ...r, name: e.target.value }))}
                placeholder="Core Team"
                className={`w-full h-[30px] px-2.5 rounded-[8px] outline-none ${inputBg}`}
              />
            </div>
            <div>
              <label className={`block mb-1 text-[11px] ${muted}`}>Who responds</label>
              <CleanDropdown
                value={roomDraft.responderMode || 'auto'}
                options={RESPONDER_MODE_OPTIONS}
                onChange={(v) =>
                  onRoomDraftChange((r) => ({
                    ...r,
                    responderMode: v as BotRoomModel['responderMode'],
                  }))
                }
                className="w-full"
              />
            </div>
            {roomDraft.responderMode === 'lead' && (
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Lead bot</label>
                <CleanDropdown
                  value={roomDraft.leadBotId || ''}
                  options={[
                    { value: '', label: 'First member' },
                    ...memberBots.map((b) => ({ value: b.id, label: b.name })),
                  ]}
                  onChange={(v) => onRoomDraftChange((r) => ({ ...r, leadBotId: v }))}
                  className="w-full"
                />
              </div>
            )}
            <div>
              <label className={`block mb-1 text-[11px] ${muted}`}>Instructions</label>
              <textarea
                rows={3}
                value={roomDraft.instructions || ''}
                onChange={(e) => onRoomDraftChange((r) => ({ ...r, instructions: e.target.value }))}
                placeholder="Shared room instructions…"
                className={`w-full p-2.5 rounded-[8px] outline-none resize-none leading-relaxed ${inputBg}`}
              />
            </div>
            <div>
              <label className={`block mb-1.5 text-[11px] ${muted}`}>Member bots</label>
              {allBots.length === 0 ? (
                <div className={`text-[11.5px] ${muted}`}>Create at least one bot first.</div>
              ) : (
                <div className="space-y-0.5">
                  {allBots.map((b) => {
                    const checked = roomDraft.memberBotIds.includes(b.id);
                    return (
                      <button
                        key={b.id}
                        type="button"
                        onClick={() => toggleMember(b.id)}
                        className={`w-full flex items-center justify-between gap-2 py-1 px-1.5 -mx-1.5 rounded-[7px] text-left cursor-pointer transition-colors ${
                          isLight ? 'hover:bg-black/[0.04]' : 'hover:bg-white/[0.04]'
                        }`}
                      >
                        <span className="min-w-0 flex items-center gap-2">
                          <span
                            className={`w-3.5 h-3.5 rounded-[4px] flex items-center justify-center shrink-0 transition-colors ${
                              checked
                                ? isLight
                                  ? 'bg-black text-white'
                                  : 'bg-white text-[#0b0b0d]'
                                : isLight
                                  ? 'bg-black/[0.08] text-transparent'
                                  : 'bg-white/[0.09] text-transparent'
                            }`}
                          >
                            <Check size={10} strokeWidth={2.5} />
                          </span>
                          <BotAvatar icon={b.icon} seed={b.id} size={16} />
                          <span className={`truncate ${checked ? `${fg} font-medium` : subtle}`}>
                            {b.name}
                          </span>
                        </span>
                        <span className={`text-[10.5px] shrink-0 ${checked ? fg : muted}`}>
                          {checked ? 'Selected' : 'Off'}
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        </ScrollArea>
        <div className={`px-5 py-3 border-t ${hairline} flex items-center justify-between gap-2`}>
          {!creatingRoom && selectedRoom ? (
            <div className="flex items-center gap-3 min-w-0">
              <button
                type="button"
                onClick={() => onDeleteRoom(selectedRoom.id)}
                className={`h-[30px] px-1 rounded-[8px] flex items-center gap-1 text-[11.5px] cursor-pointer ${muted} ${
                  isLight ? 'hover:text-black' : 'hover:text-white'
                }`}
              >
                <Trash2 size={13} />
                <span>Delete</span>
              </button>
              <button
                type="button"
                onClick={handleCopyTranscript}
                className={`h-[30px] text-[11.5px] cursor-pointer shrink-0 transition-colors ${muted} ${
                  isLight ? 'hover:text-black' : 'hover:text-white'
                }`}
              >
                {copiedTranscript ? 'Copied' : 'Copy transcript'}
              </button>
            </div>
          ) : (
            <span />
          )}
          <button
            type="button"
            disabled={saving || !roomDraft.name.trim()}
            onClick={onSaveRoom}
            className={`h-[30px] px-4 rounded-[8px] text-[12px] font-medium cursor-pointer transition-opacity disabled:opacity-50 ${
              isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
            }`}
          >
            {saving ? 'Saving…' : creatingRoom ? 'Create' : 'Save'}
          </button>
        </div>
      </aside>
    );
  }

  if (!creating && !selectedBot) {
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
    const cacheHitPct = usageWindow === '7d' ? computeCacheHitPct7d(botUsageStats) : null;
    const getBotTokens = (b: NonNullable<typeof botUsageStats>['bots'][number]) =>
      usageWindow === 'today' ? b.tokensToday : usageWindow === '7d' ? b.tokens7d : b.tokensTotal;
    const maxBotTokens = botUsageStats
      ? Math.max(1, ...botUsageStats.bots.slice(0, 6).map(getBotTokens))
      : 1;

    return (
      <aside className={`w-[304px] shrink-0 h-full flex flex-col border-l ${hairline} ${panelBg} px-5 pt-[38px] pb-5 space-y-6 overflow-y-auto`}>
        <div className="flex items-center justify-between text-[12px]">
          <div className={fg}>Bots runtime</div>
          <ToggleSwitch
            checked={!globalPaused}
            onChange={() => onToggleGlobalPause()}
            isLight={isLight}
          />
        </div>

        <div className={`pt-4 border-t ${hairline} space-y-2 text-[12px]`}>
          <div className="flex items-center justify-between gap-2">
            <span className={fg}>About you</span>
            <div className="flex items-center gap-2.5 text-[11px]">
              <span className={`tabular-nums ${muted}`}>{aboutDraft.length} chars</span>
              {aboutDirty && onSaveAboutMe && (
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
            placeholder="Shared context for all bots…"
            className={`w-full p-2.5 rounded-[8px] outline-none resize-none leading-relaxed text-[11.5px] ${inputBg}`}
          />
        </div>

        <div className={`pt-4 border-t ${hairline}`}>{presenceSection}</div>

        {botUsageStats && (
          <div className={`pt-4 border-t ${hairline} space-y-2.5 text-[12px]`}>
            <div className="flex items-center justify-between gap-2">
              <span className={fg}>Bot usage</span>
              <div className="flex items-center gap-2.5 text-[11px]">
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
            <div className={`flex items-center justify-between text-[11px] tabular-nums ${muted}`}>
              <span>
                {formatApproxUsage(totalTokensForWindow)} · {totalRunsForWindow} runs
              </span>
              {cacheHitPct !== null && <span>{cacheHitPct}% cached</span>}
            </div>
            {botUsageStats.bots.length === 0 ? (
              <div className={`text-[11px] ${muted}`}>No runs recorded yet.</div>
            ) : (
              <div className="space-y-2">
                {botUsageStats.bots.slice(0, 6).map((b) => {
                  const tokens = getBotTokens(b);
                  const pct = tokens > 0 ? Math.max(2, Math.round((tokens / maxBotTokens) * 100)) : 0;
                  const win5h = botWindowUsageByBotId[b.botId] || 0;
                  return (
                    <div key={b.botId} className="space-y-1">
                      <div className="flex items-center justify-between text-[11px] gap-2">
                        <span className={`truncate ${subtle}`}>{b.botName}</span>
                        <span className={`tabular-nums shrink-0 ${muted}`}>
                          {usageWindow === '7d'
                            ? formatBotUsagePair(win5h, b.tokens7d)
                            : formatApproxUsage(tokens)}
                        </span>
                      </div>
                      <div className={`h-[3px] w-full rounded-full overflow-hidden ${isLight ? 'bg-black/10' : 'bg-white/10'}`}>
                        <div
                          className={`h-full rounded-full transition-all ${isLight ? 'bg-black/60' : 'bg-white/60'}`}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
            {botUsageStats.accounts.length > 0 && (
              <div className="pt-1 space-y-1">
                <div className={`text-[10.5px] ${muted}`}>By account (7d)</div>
                {botUsageStats.accounts.slice(0, 5).map((a) => (
                  <div
                    key={`${a.driver}:${a.account}`}
                    className="flex items-center justify-between text-[11px] gap-2"
                  >
                    <span className={`truncate ${subtle}`}>
                      {a.driver} · {a.account}
                    </span>
                    <span className={`tabular-nums shrink-0 ${muted}`}>
                      {formatApproxUsage(a.tokens7d)}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        <div className={`pt-4 border-t ${hairline} space-y-2.5 text-[12px]`}>
          <div className={fg}>Allowed CLIs</div>
          <div className="space-y-1.5">
            {providers.map((p) => {
              const isAllowed = allowedDrivers.length === 0 || allowedDrivers.includes(p.driver.toLowerCase());
              return (
                <div key={p.driver} className="flex items-center justify-between py-0.5">
                  <div className="flex items-center gap-2 min-w-0">
                    <ProviderLogo driver={p.driver} isLight={isLight} size={14} />
                    <span className={`truncate ${isAllowed ? fg : muted}`}>{p.label}</span>
                  </div>
                  <ToggleSwitch
                    checked={isAllowed}
                    onChange={() => onToggleAllowedDriver(p.driver)}
                    isLight={isLight}
                  />
                </div>
              );
            })}
          </div>
        </div>

        <div className={`pt-4 border-t ${hairline} space-y-2.5 text-[12px]`}>
          <div className="flex items-center justify-between">
            <span className={fg}>Bot secret vault</span>
            <button
              type="button"
              onClick={() => setAddingSecret((v) => !v)}
              className={`text-[11px] cursor-pointer ${muted} hover:text-white`}
            >
              {addingSecret ? 'Cancel' : '+ Add key'}
            </button>
          </div>
          {addingSecret && (
            <div className="space-y-1.5">
              <input
                type="text"
                value={secretName}
                onChange={(e) => setSecretName(e.target.value)}
                placeholder="FALACY_API_KEY"
                className={`w-full h-[28px] px-2 rounded-[7px] font-mono text-[11px] outline-none ${inputBg}`}
              />
              <input
                type="password"
                value={secretValue}
                onChange={(e) => setSecretValue(e.target.value)}
                placeholder="Secret value"
                className={`w-full h-[28px] px-2 rounded-[7px] font-mono text-[11px] outline-none ${inputBg}`}
              />
              <button
                type="button"
                onClick={() => void handleSaveSecret()}
                className={`h-[26px] px-3 rounded-[7px] text-[11px] font-medium cursor-pointer ${
                  isLight ? 'bg-black text-white' : 'bg-white text-black'
                }`}
              >
                Store encrypted
              </button>
            </div>
          )}
          {secretNames.length === 0 ? (
            <div className={`text-[11px] ${muted}`}>No vault secrets stored yet.</div>
          ) : (
            <div className="space-y-1">
              {secretNames.map((k) => (
                <div key={k} className="flex items-center justify-between text-[11px] font-mono">
                  <span className={`flex items-center gap-1.5 ${subtle}`}>
                    <KeyRound size={11} className={muted} />
                    {k}
                  </span>
                  <button
                    type="button"
                    onClick={() => void botsApi()?.DeleteBotSecret?.(k).then(() => onRefresh())}
                    className={`cursor-pointer ${muted} hover:text-white`}
                  >
                    <X size={12} />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      </aside>
    );
  }

  return (
    <aside className={`w-[304px] shrink-0 h-full flex flex-col border-l ${hairline} ${panelBg}`}>
      <div className="px-5 pt-[38px] pb-3 flex flex-col items-center text-center relative">
        {onClose && (
          <button
            type="button"
            onClick={onClose}
            title="Close"
            style={{ ['--wails-draggable' as string]: 'no-drag' }}
            className={`absolute top-[38px] right-4 z-[70] p-1 rounded-[7px] cursor-pointer transition-colors ${muted} ${
              isLight ? 'hover:text-black' : 'hover:text-white'
            }`}
          >
            <X size={14} />
          </button>
        )}
        <button
          type="button"
          onClick={() => setPickingAvatar((v) => !v)}
          title="Change avatar"
          className={`group relative w-[48px] h-[48px] rounded-[12px] flex items-center justify-center mb-2 cursor-pointer transition-colors ${
            pickingAvatar
              ? isLight
                ? 'bg-black/[0.08]'
                : 'bg-white/[0.1]'
              : isLight
                ? 'hover:bg-black/[0.05]'
                : 'hover:bg-white/[0.06]'
          }`}
        >
          <BotAvatar icon={draft.icon} seed={draft.id || draft.name} size={38} />
          <span
            aria-hidden="true"
            className={`pointer-events-none absolute bottom-0.5 right-0.5 w-[15px] h-[15px] rounded-full flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity ${
              isLight ? 'bg-white/90 text-black/80' : 'bg-[#0b0b0d]/85 text-white/85'
            }`}
          >
            <svg width="9" height="9" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M17 3a2.85 2.85 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z" />
            </svg>
          </span>
        </button>
        {editingName ? (
          <input
            ref={nameInputRef}
            type="text"
            value={nameDraft}
            onChange={(e) => setNameDraft(e.target.value)}
            onBlur={commitNameEdit}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                commitNameEdit();
              } else if (e.key === 'Escape') {
                e.preventDefault();
                setEditingName(false);
              }
            }}
            className={`w-full max-w-[220px] text-[13.5px] font-medium text-center bg-transparent outline-none ${fg}`}
          />
        ) : (
          <button
            type="button"
            onClick={() => {
              setNameDraft(draft.name || '');
              setEditingName(true);
            }}
            title="Click to rename"
            className={`text-[13.5px] font-medium truncate max-w-full cursor-pointer transition-opacity hover:opacity-80 ${fg}`}
          >
            {draft.name || 'new bot'}
          </button>
        )}
        {pickingAvatar && (
          <div className="flex flex-wrap items-center justify-center gap-1.5 mt-2.5 max-w-[230px]">
            {PIXEL_MASCOTS.map((m) => {
              const active = draft.icon === m.id;
              return (
                <button
                  key={m.id}
                  type="button"
                  onClick={() => {
                    onDraftChange((d) => ({ ...d, icon: m.id }));
                    setPickingAvatar(false);
                  }}
                  title={m.label}
                  className={`p-1.5 rounded-[8px] cursor-pointer transition-all ${
                    active
                      ? isLight
                        ? 'bg-black/[0.1] scale-105'
                        : 'bg-white/[0.12] scale-105'
                      : 'opacity-55 hover:opacity-100 hover:bg-white/[0.05]'
                  }`}
                >
                  <BotAvatar icon={m.id} size={18} />
                </button>
              );
            })}
          </div>
        )}

        <div className="flex items-center gap-4 mt-3.5 text-[12px]">
          {INSPECTOR_TABS.map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setTab(t.id)}
              className={`cursor-pointer transition-colors ${
                tab === t.id
                  ? isLight
                    ? 'text-black font-medium'
                    : 'text-white font-medium'
                  : isLight
                    ? 'text-black/40 hover:text-black/70'
                    : 'text-white/40 hover:text-white/70'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      <ScrollArea className="flex-1 min-h-0 px-5 pb-4">
        {tab === 'identity' && (
          <div className="space-y-4 text-[12px]">
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <span className={subtle}>Enabled</span>
                <ToggleSwitch
                  checked={draft.enabled}
                  onChange={(v) => onDraftChange((d) => ({ ...d, enabled: v }))}
                  isLight={isLight}
                />
              </div>

              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Name</label>
                <input
                  type="text"
                  value={draft.name}
                  onChange={(e) => onDraftChange((d) => ({ ...d, name: e.target.value }))}
                  placeholder="Falacy Fixer"
                  className={`w-full h-[30px] px-2.5 rounded-[8px] outline-none ${inputBg}`}
                />
              </div>

              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Role</label>
                <input
                  type="text"
                  value={draft.role || ''}
                  onChange={(e) => onDraftChange((d) => ({ ...d, role: e.target.value }))}
                  placeholder="e.g. Bug fixer, Release manager"
                  className={`w-full h-[30px] px-2.5 rounded-[8px] outline-none ${inputBg}`}
                />
              </div>

              <div>
                <div className={`mb-1 text-[11px] ${muted}`}>Talking style</div>
                <div className="flex items-center gap-3.5 text-[12px]">
                  {TALKING_STYLES.map((style) => {
                    const active = (draft.talkingStyle || '') === style.id;
                    return (
                      <button
                        key={style.id}
                        type="button"
                        onClick={() =>
                          onDraftChange((d) => ({
                            ...d,
                            talkingStyle: (d.talkingStyle || '') === style.id ? '' : style.id,
                          }))
                        }
                        className={`cursor-pointer transition-colors ${
                          active
                            ? isLight
                              ? 'text-black font-medium'
                              : 'text-white font-medium'
                            : isLight
                              ? 'text-black/40 hover:text-black/70'
                              : 'text-white/40 hover:text-white/70'
                        }`}
                      >
                        {style.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Instructions</label>
                <textarea
                  rows={4}
                  value={draft.systemPrompt}
                  onChange={(e) => onDraftChange((d) => ({ ...d, systemPrompt: e.target.value }))}
                  placeholder="Describe this bot's job..."
                  className={`w-full p-2.5 rounded-[8px] outline-none resize-none leading-relaxed ${inputBg}`}
                />
              </div>
            </div>

            <div className={`pt-3.5 border-t ${hairline} space-y-3`}>
              <div className={`text-[11px] font-medium ${subtle}`}>Runs on</div>

              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className={`block mb-1 text-[11px] ${muted}`}>Provider</label>
                  <CleanDropdown
                    value={draft.driver}
                    options={providerOptions}
                    onChange={(v) =>
                      onDraftChange((d) => ({
                        ...d,
                        driver: v,
                        model: '',
                        account: '',
                        accountIds: [],
                      }))
                    }
                    className="w-full"
                  />
                </div>
                <div>
                  <label className={`block mb-1 text-[11px] ${muted}`}>Model</label>
                  <CleanDropdown
                    value={draft.model}
                    options={modelOptions}
                    onChange={(v) => onDraftChange((d) => ({ ...d, model: v }))}
                    className="w-full"
                  />
                </div>
              </div>

              {primaryModelUnsupported && (
                <div className={`text-[11px] ${isLight ? 'text-black/60' : 'text-white/55'}`}>
                  Not available on selected account.
                </div>
              )}

              {activeAccounts.length > 0 && (
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between">
                    <span className={`text-[11px] ${muted}`}>
                      Account
                      {selectedAccountIds.length > 1
                        ? ` · rotating ${selectedAccountIds.length}`
                        : selectedAccountIds.length === 0
                          ? ' · default'
                          : ''}
                    </span>
                    {activeAccounts.length > 1 && (
                      <button
                        type="button"
                        onClick={toggleAllAccounts}
                        className={`text-[11px] cursor-pointer transition-colors ${
                          activeAccounts.every((a) => selectedAccountIds.includes(a.id))
                            ? isLight
                              ? 'text-black font-medium'
                              : 'text-white font-medium'
                            : isLight
                              ? 'text-black/45 hover:text-black/75'
                              : 'text-white/40 hover:text-white/75'
                        }`}
                      >
                        All accounts
                      </button>
                    )}
                  </div>
                  <div className="space-y-0.5">
                    {activeAccounts.map((acc) => {
                      const checked = selectedAccountIds.includes(acc.id);
                      const label = acc.name || acc.id;
                      const secondary = acc.name && acc.id && acc.id !== acc.name ? acc.id : '';
                      return (
                        <button
                          key={acc.id}
                          type="button"
                          onClick={() => toggleAccountId(acc.id)}
                          className={`w-full flex items-center justify-between gap-2 py-1 px-1.5 -mx-1.5 rounded-[7px] text-left cursor-pointer transition-colors ${
                            isLight ? 'hover:bg-black/[0.04]' : 'hover:bg-white/[0.04]'
                          }`}
                        >
                          <span className="min-w-0 flex items-center gap-2">
                            <span
                              className={`w-3.5 h-3.5 rounded-[4px] flex items-center justify-center shrink-0 transition-colors ${
                                checked
                                  ? isLight
                                    ? 'bg-black text-white'
                                    : 'bg-white text-[#0b0b0d]'
                                  : isLight
                                    ? 'bg-black/[0.08] text-transparent'
                                    : 'bg-white/[0.09] text-transparent'
                              }`}
                            >
                              <Check size={10} strokeWidth={2.5} />
                            </span>
                            <span className={`truncate ${checked ? `${fg} font-medium` : subtle}`}>
                              {label}
                            </span>
                            {secondary && (
                              <span className={`truncate text-[10.5px] ${muted}`}>{secondary}</span>
                            )}
                          </span>
                          <span className={`text-[10.5px] shrink-0 ${checked ? fg : muted}`}>
                            {checked ? 'Selected' : selectedAccountIds.length === 0 ? 'Auto' : 'Off'}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {activeQuotaLimits.length > 0 && (
                <div className="space-y-2 pt-0.5">
                  {activeQuotaLimits.map((lim) => {
                    const used = Math.max(0, Math.min(100, Math.round(lim.usedPercent ?? 0)));
                    return (
                      <div key={lim.window} className="space-y-1">
                        <div className="flex items-center justify-between text-[11px]">
                          <span className={muted}>{lim.window}</span>
                          <span className={`tabular-nums ${subtle}`}>{used}% used</span>
                        </div>
                        <div className={`h-[3px] rounded-full overflow-hidden ${isLight ? 'bg-black/10' : 'bg-white/10'}`}>
                          <div
                            className={`h-full rounded-full ${isLight ? 'bg-black/60' : 'bg-white/65'}`}
                            style={{ width: `${used}%` }}
                          />
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {selectedBot &&
              botUsageStats &&
              (() => {
                const entry = botUsageStats.bots.find((b) => b.botId === selectedBot.id);
                const tokens5h = botWindowUsageByBotId[selectedBot.id] || 0;
                const tokens7d = entry?.tokens7d || 0;
                if (!entry && tokens5h <= 0) return null;
                return (
                  <div className={`pt-3 border-t ${hairline} flex items-center justify-between gap-2 text-[11px] ${muted}`}>
                    <span>Usage</span>
                    <span className={`tabular-nums ${subtle}`}>
                      {formatBotUsagePair(tokens5h, tokens7d)}
                    </span>
                  </div>
                );
              })()}

            <div className={`pt-3.5 border-t ${hairline}`}>
              <button
                type="button"
                aria-expanded={advancedOpen}
                onClick={() => setAdvancedOpen((v) => !v)}
                className={`w-full flex items-center justify-between py-0.5 cursor-pointer transition-colors ${subtle} ${
                  isLight ? 'hover:text-black' : 'hover:text-white'
                }`}
              >
                <span className="text-[11.5px] font-medium">Advanced</span>
                {advancedOpen ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
              </button>

              {advancedOpen && (
                <div className="space-y-4 pt-3">
                  {draft.driver === 'antigravity' && (draft.model || '').startsWith('gemini-pro-orchestrator') && (
                    <div>
                      <label className={`block mb-1 text-[11px] ${muted}`}>Executor</label>
                      <CleanDropdown
                        value={draft.executorModel || ''}
                        options={EXECUTOR_OPTIONS}
                        onChange={(v) => onDraftChange((d) => ({ ...d, executorModel: v }))}
                        className="w-full"
                      />
                    </div>
                  )}

                  <div className="space-y-2.5">
                    <div className={`text-[11px] ${subtle}`}>Backup</div>
                    <div>
                      <label className={`block mb-1 text-[11px] ${muted}`}>If out of usage</label>
                      <CleanDropdown
                        value={effectiveFallbackDriver}
                        options={fallbackDriverOptions}
                        onChange={(v) => {
                          const nextProv = providers.find((p) => p.driver === v);
                          const nextAccs = nextProv?.accounts || [];
                          let nextFallbackAcc = '';
                          if (v && v === draft.driver && nextAccs.length > 0) {
                            const other = nextAccs.find((a) => !selectedAccountIds.includes(a.id));
                            nextFallbackAcc = other?.id || nextAccs[0].id;
                          }
                          onDraftChange((d) => ({
                            ...d,
                            fallbackDriver: v,
                            fallbackAccount: nextFallbackAcc,
                            fallbackModel: '',
                          }));
                        }}
                        className="w-full"
                      />
                    </div>

                    {effectiveFallbackDriver && (
                      <div className="space-y-2.5">
                        {(fallbackAccountOptions.length > 0 || (fallbackProvider && fallbackProvider.models.length > 0)) && (
                          <div
                            className={`grid gap-2 ${
                              fallbackAccountOptions.length > 0 && fallbackProvider && fallbackProvider.models.length > 0
                                ? 'grid-cols-2'
                                : 'grid-cols-1'
                            }`}
                          >
                            {fallbackAccountOptions.length > 0 && (
                              <div>
                                <label className={`block mb-1 text-[11px] ${muted}`}>Backup account</label>
                                <CleanDropdown
                                  value={draft.fallbackAccount || ''}
                                  options={fallbackAccountOptions}
                                  onChange={(v) =>
                                    onDraftChange((d) => ({
                                      ...d,
                                      fallbackAccount: v,
                                      fallbackModel: reconcileModelForAccounts(
                                        fallbackProvider,
                                        v ? [v] : [],
                                        d.fallbackModel,
                                      ),
                                    }))
                                  }
                                  className="w-full"
                                />
                              </div>
                            )}
                            {fallbackProvider && fallbackProvider.models.length > 0 && (
                              <div>
                                <label className={`block mb-1 text-[11px] ${muted}`}>Backup model</label>
                                <CleanDropdown
                                  value={draft.fallbackModel}
                                  options={fallbackModelOptions}
                                  onChange={(v) => onDraftChange((d) => ({ ...d, fallbackModel: v }))}
                                  className="w-full"
                                />
                              </div>
                            )}
                          </div>
                        )}
                        {fallbackModelUnsupported && (
                          <div className={`text-[11px] ${isLight ? 'text-black/60' : 'text-white/55'}`}>
                            Not available on selected account.
                          </div>
                        )}
                        <div>
                          <label className={`block mb-1 text-[11px] ${muted}`}>Backup instructions</label>
                          <textarea
                            rows={3}
                            value={draft.fallbackInstructions || ''}
                            onChange={(e) =>
                              onDraftChange((d) => ({ ...d, fallbackInstructions: e.target.value }))
                            }
                            placeholder="Optional instructions when using backup…"
                            className={`w-full p-2.5 rounded-[8px] outline-none resize-none leading-relaxed ${inputBg}`}
                          />
                        </div>
                      </div>
                    )}
                  </div>

                  <div className={`pt-3 border-t ${hairline} space-y-2.5`}>
                    <div className={`text-[11px] ${subtle}`}>Helper tasks</div>
                    <div className="grid grid-cols-2 gap-2">
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Provider</label>
                        <CleanDropdown
                          value={draft.subagentDriver || ''}
                          options={subagentDriverOptions}
                          onChange={(v) =>
                            onDraftChange((d) => ({
                              ...d,
                              subagentDriver: v,
                              subagentModel: '',
                              subagentAccounts: [],
                            }))
                          }
                          className="w-full"
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Model</label>
                        <CleanDropdown
                          value={draft.subagentModel || ''}
                          options={subagentModelOptions}
                          onChange={(v) => onDraftChange((d) => ({ ...d, subagentModel: v }))}
                          className="w-full"
                        />
                      </div>
                    </div>
                    {subagentAccounts.length > 0 && (
                      <div className="space-y-1">
                        <div className={`text-[10.5px] ${muted}`}>Account order</div>
                        <div className="space-y-1">
                          {[
                            ...selectedSubagentAccounts
                              .map((id) => subagentAccounts.find((a) => a.id === id))
                              .filter((a): a is NonNullable<typeof a> => Boolean(a)),
                            ...subagentAccounts.filter((a) => !selectedSubagentAccounts.includes(a.id)),
                          ].map((acc) => {
                            const selIdx = selectedSubagentAccounts.indexOf(acc.id);
                            const checked = selIdx >= 0;
                            return (
                              <div key={acc.id} className="flex items-center justify-between gap-2 text-[11px]">
                                <button
                                  type="button"
                                  onClick={() => toggleSubagentAccount(acc.id)}
                                  className={`flex items-center gap-1.5 min-w-0 cursor-pointer ${
                                    checked ? fg : muted
                                  }`}
                                >
                                  <Check size={11} className={checked ? 'opacity-90' : 'opacity-0'} />
                                  {checked && <span className={`tabular-nums ${muted}`}>{selIdx + 1}.</span>}
                                  <span className="truncate">{acc.name || acc.id}</span>
                                </button>
                                {checked && selectedSubagentAccounts.length > 1 && (
                                  <span className="flex items-center gap-1 shrink-0">
                                    <button
                                      type="button"
                                      disabled={selIdx === 0}
                                      onClick={() => moveSubagentAccount(selIdx, -1)}
                                      className={`cursor-pointer disabled:opacity-20 ${muted} hover:text-white`}
                                      title="Move up"
                                    >
                                      <ArrowUp size={11} />
                                    </button>
                                    <button
                                      type="button"
                                      disabled={selIdx === selectedSubagentAccounts.length - 1}
                                      onClick={() => moveSubagentAccount(selIdx, 1)}
                                      className={`cursor-pointer disabled:opacity-20 ${muted} hover:text-white`}
                                      title="Move down"
                                    >
                                      <ArrowDown size={11} />
                                    </button>
                                  </span>
                                )}
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    )}
                  </div>

                  <div className={`pt-3 border-t ${hairline} space-y-2`}>
                    <div className={`text-[11px] ${subtle}`}>Limits</div>
                    <div className="grid grid-cols-2 gap-2">
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Parallel tasks</label>
                        <input
                          type="number"
                          min={1}
                          max={12}
                          value={draft.maxParallelTasks ?? 4}
                          onChange={(e) =>
                            onDraftChange((d) => ({
                              ...d,
                              maxParallelTasks: Math.min(12, Math.max(1, Number(e.target.value) || 4)),
                            }))
                          }
                          className={`w-full h-[28px] px-2 rounded-[7px] tabular-nums outline-none ${inputBg}`}
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Max turns</label>
                        <input
                          type="number"
                          min={0}
                          max={500}
                          placeholder="∞"
                          value={draft.maxTurnsPerRun}
                          onChange={(e) => onDraftChange((d) => ({ ...d, maxTurnsPerRun: Math.max(0, Number(e.target.value) || 0) }))}
                          className={`w-full h-[28px] px-2 rounded-[7px] tabular-nums outline-none ${inputBg}`}
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Runs / hr</label>
                        <input
                          type="number"
                          min={1}
                          max={60}
                          value={draft.maxRunsPerHour}
                          onChange={(e) => onDraftChange((d) => ({ ...d, maxRunsPerHour: Number(e.target.value) || 6 }))}
                          className={`w-full h-[28px] px-2 rounded-[7px] tabular-nums outline-none ${inputBg}`}
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Runs / day</label>
                        <input
                          type="number"
                          min={0}
                          max={200}
                          placeholder="∞"
                          value={draft.maxRunsPerDay ?? 0}
                          onChange={(e) => onDraftChange((d) => ({ ...d, maxRunsPerDay: Math.max(0, Number(e.target.value) || 0) }))}
                          className={`w-full h-[28px] px-2 rounded-[7px] tabular-nums outline-none ${inputBg}`}
                        />
                      </div>
                    </div>
                  </div>
                </div>
              )}
            </div>
          </div>
        )}

        {tab === 'abilities' && (
          <div className="space-y-4 text-[12px]">
            <div className="space-y-3">
              <div className={`text-[11px] font-medium ${subtle}`}>Permissions</div>
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Approval</label>
                <CleanDropdown
                  value={draft.approvalMode}
                  options={[
                    { value: 'review', label: 'Review' },
                    { value: 'auto', label: 'Autonomous' },
                  ]}
                  onChange={(v) =>
                    onDraftChange((d) => ({ ...d, approvalMode: v as 'review' | 'auto' }))
                  }
                  className="w-full"
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className={fg}>Can message other chats</span>
                <ToggleSwitch
                  checked={draft.controlWithoutAsking !== false}
                  onChange={(v) => onDraftChange((d) => ({ ...d, controlWithoutAsking: v }))}
                  isLight={isLight}
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className={fg}>Browser access</span>
                <ToggleSwitch
                  checked={Boolean(draft.allowBrowser)}
                  onChange={(v) => onDraftChange((d) => ({ ...d, allowBrowser: v }))}
                  isLight={isLight}
                />
              </div>
            </div>

            <div className={`pt-3.5 border-t ${hairline} space-y-3`}>
              <div className={`text-[11px] font-medium ${subtle}`}>Workspace</div>
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Mode</label>
                <CleanDropdown
                  value={draft.kind}
                  options={[
                    { value: 'repo', label: 'Repo worktree' },
                    { value: 'workspace', label: 'Workspace folder' },
                    { value: 'general', label: 'General' },
                  ]}
                  onChange={(v) =>
                    onDraftChange((d) => ({ ...d, kind: v as 'repo' | 'workspace' | 'general' }))
                  }
                  className="w-full"
                />
              </div>
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Folder</label>
                <div className="flex items-center gap-1.5">
                  <input
                    type="text"
                    value={draft.cwd}
                    onChange={(e) => onDraftChange((d) => ({ ...d, cwd: e.target.value }))}
                    placeholder="C:\Users\..."
                    className={`flex-1 h-[30px] px-2.5 rounded-[8px] outline-none font-mono text-[11px] ${inputBg}`}
                  />
                  <button
                    type="button"
                    onClick={() => void handleBrowse((p) => onDraftChange((d) => ({ ...d, cwd: p })))}
                    className={`w-[30px] h-[30px] rounded-[8px] flex items-center justify-center cursor-pointer ${inputBg}`}
                  >
                    <Folder size={13} />
                  </button>
                </div>
              </div>
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Allowed paths</label>
                <input
                  type="text"
                  value={(draft.scopePaths || []).join(', ')}
                  onChange={(e) =>
                    onDraftChange((d) => ({
                      ...d,
                      scopePaths: e.target.value
                        .split(',')
                        .map((s) => s.trim())
                        .filter(Boolean),
                    }))
                  }
                  placeholder="desktop/frontend/**, internal/bots/**"
                  className={`w-full h-[28px] px-2.5 rounded-[8px] outline-none font-mono text-[11px] ${inputBg}`}
                />
              </div>
            </div>

            <div className={`pt-3.5 border-t ${hairline} space-y-1.5`}>
              <div className={`text-[11px] font-medium ${subtle}`}>Saved keys</div>
              {secretNames.length === 0 ? (
                <div className={`text-[11px] ${muted}`}>None configured</div>
              ) : (
                <div className="space-y-1 pt-0.5">
                  {secretNames.map((name) => {
                    const allowed = (draft.allowedSecrets || []).includes(name);
                    return (
                      <button
                        key={name}
                        type="button"
                        onClick={() =>
                          onDraftChange((d) => {
                            const cur = d.allowedSecrets || [];
                            return {
                              ...d,
                              allowedSecrets: allowed ? cur.filter((s) => s !== name) : [...cur, name],
                            };
                          })
                        }
                        className="w-full flex items-center justify-between py-1 text-left cursor-pointer"
                      >
                        <span className={`font-mono text-[11px] ${allowed ? fg : muted}`}>{name}</span>
                        <span className={`text-[11px] ${allowed ? `${fg} font-medium` : muted}`}>
                          {allowed ? 'Allowed' : 'Off'}
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>

            {selectedBot && !creating && (selectedBot.approvalRules?.length || 0) > 0 && (
              <div className={`pt-3.5 border-t ${hairline} space-y-1.5`}>
                <div className={`text-[11px] font-medium ${subtle}`}>
                  Saved approvals ({selectedBot.approvalRules?.length})
                </div>
                <div className="space-y-1">
                  {selectedBot.approvalRules!.map((rule) => (
                    <div
                      key={rule.command}
                      className="flex items-center justify-between gap-2 text-[11px]"
                    >
                      <span
                        title={rule.command}
                        className={`font-mono truncate ${subtle}`}
                      >
                        {rule.command}
                      </span>
                      {onRemoveApprovalRule && (
                        <button
                          type="button"
                          onClick={() => void onRemoveApprovalRule(selectedBot.id, rule.command)}
                          title="Remove"
                          className={`shrink-0 cursor-pointer ${muted} hover:text-white`}
                        >
                          <X size={12} />
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        )}

        {tab === 'schedule' && (
          <div className="space-y-4 text-[12px]">
            {selectedBot && !creating && (
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className={subtle}>Routines</span>
                  <button
                    type="button"
                    onClick={() => setAddingRoutine((v) => !v)}
                    className={`flex items-center gap-1 text-[11px] cursor-pointer ${fg}`}
                  >
                    <Plus size={12} />
                    <span>Add</span>
                  </button>
                </div>

                {addingRoutine && (
                  <div className={`p-3 rounded-[10px] space-y-2 ${isLight ? 'bg-black/[0.04]' : 'bg-white/[0.04]'}`}>
                    <CleanDropdown
                      value={routineKind}
                      options={[
                        { value: 'falacy_board', label: 'Falacy board' },
                        { value: 'cron', label: 'Cron schedule' },
                        { value: 'file_watch', label: 'Folder watch' },
                        { value: 'shell_check', label: 'Shell check' },
                        { value: 'interval', label: 'Interval' },
                        { value: 'smart_idle', label: 'Quiet hours' },
                        { value: 'on_boot', label: 'On startup' },
                      ]}
                      onChange={(v) => setRoutineKind(v as BotTriggerModel['kind'])}
                      className="w-full"
                    />

                    <input
                      type="text"
                      value={routineLabel}
                      onChange={(e) => setRoutineLabel(e.target.value)}
                      placeholder="Label (e.g. Morning brief)"
                      className={`w-full h-[28px] px-2 rounded-[7px] outline-none ${inputBg}`}
                    />

                    {routineKind === 'cron' && (
                      <input
                        type="text"
                        value={routineCron}
                        onChange={(e) => setRoutineCron(e.target.value)}
                        placeholder="0 8 * * 1-5"
                        className={`w-full h-[28px] px-2 rounded-[7px] font-mono text-[11px] outline-none ${inputBg}`}
                      />
                    )}
                    {routineKind === 'falacy_board' && (
                      <input
                        type="text"
                        value={routineBoard}
                        onChange={(e) => setRoutineBoard(e.target.value)}
                        placeholder="Board name (e.g. falacy)"
                        className={`w-full h-[28px] px-2 rounded-[7px] outline-none ${inputBg}`}
                      />
                    )}
                    {routineKind === 'shell_check' && (
                      <input
                        type="text"
                        value={routineCmd}
                        onChange={(e) => setRoutineCmd(e.target.value)}
                        placeholder="Command returning output when work exists"
                        className={`w-full h-[28px] px-2 rounded-[7px] font-mono text-[11px] outline-none ${inputBg}`}
                      />
                    )}
                    {routineKind === 'file_watch' && (
                      <div className="flex gap-1">
                        <input
                          type="text"
                          value={routineDir}
                          onChange={(e) => setRoutineDir(e.target.value)}
                          placeholder="Folder to watch"
                          className={`flex-1 h-[28px] px-2 rounded-[7px] font-mono text-[11px] outline-none ${inputBg}`}
                        />
                        <button
                          type="button"
                          onClick={() => void handleBrowse(setRoutineDir)}
                          className={`w-[28px] h-[28px] rounded-[7px] flex items-center justify-center cursor-pointer ${inputBg}`}
                        >
                          <Folder size={12} />
                        </button>
                      </div>
                    )}
                    {(routineKind === 'falacy_board' || routineKind === 'shell_check' || routineKind === 'file_watch' || routineKind === 'interval') && (
                      <div className="flex items-center justify-between text-[11px]">
                        <span className={muted}>Check every (mins)</span>
                        <input
                          type="number"
                          min={1}
                          max={1440}
                          value={routineMins}
                          onChange={(e) => setRoutineMins(Number(e.target.value) || 15)}
                          className={`w-[64px] h-[26px] px-2 rounded-[6px] tabular-nums outline-none ${inputBg}`}
                        />
                      </div>
                    )}
                    <div className="flex justify-end gap-2 pt-1">
                      <button
                        type="button"
                        onClick={() => setAddingRoutine(false)}
                        className={`text-[11px] cursor-pointer ${muted}`}
                      >
                        Cancel
                      </button>
                      <button
                        type="button"
                        onClick={() => void handleAddRoutine()}
                        className={`h-[26px] px-3 rounded-[7px] text-[11px] font-medium cursor-pointer ${
                          isLight ? 'bg-black text-white' : 'bg-white text-black'
                        }`}
                      >
                        Add routine
                      </button>
                    </div>
                  </div>
                )}

                {triggers.length === 0 ? (
                  <div className={`text-[11px] ${muted}`}>No routines yet.</div>
                ) : (
                  <div className="space-y-1.5">
                    {triggers.map((tr) => (
                      <div
                        key={tr.id}
                        className={`flex items-center justify-between gap-2 py-2 px-2.5 rounded-[9px] ${
                          isLight ? 'bg-black/[0.03]' : 'bg-white/[0.03]'
                        }`}
                      >
                        <div className="min-w-0">
                          <div className={`text-[12px] truncate ${fg}`}>{tr.label || tr.kind}</div>
                          <div className={`text-[10.5px] truncate ${muted}`}>
                            {tr.kind}
                            {tr.lastCheckedAt
                              ? ` · checked ${new Date(tr.lastCheckedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`
                              : ''}
                          </div>
                        </div>
                        <div className="flex items-center gap-2 shrink-0">
                          <ToggleSwitch
                            checked={tr.enabled}
                            onChange={(v) =>
                              void botsApi()
                                ?.SaveBotTrigger?.({ ...tr, enabled: v })
                                .then(() => onRefresh())
                            }
                            isLight={isLight}
                          />
                          <button
                            type="button"
                            onClick={() => void botsApi()?.DeleteBotTrigger?.(tr.id).then(() => onRefresh())}
                            className={`cursor-pointer ${muted} hover:text-white`}
                          >
                            <X size={12} />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}

            <div className={`space-y-3 pt-3 border-t ${hairline}`}>
              <div className="flex items-center justify-between">
                <div className={fg}>Quiet hours</div>
                <ToggleSwitch
                  checked={draft.schedule.smartIdle}
                  onChange={(v) => onDraftChange((d) => ({ ...d, schedule: { ...d.schedule, smartIdle: v } }))}
                  isLight={isLight}
                />
              </div>
              <div className="flex items-center justify-between">
                <div className={fg}>Resume after reset</div>
                <ToggleSwitch
                  checked={draft.schedule.onQuotaReset}
                  onChange={(v) => onDraftChange((d) => ({ ...d, schedule: { ...d.schedule, onQuotaReset: v } }))}
                  isLight={isLight}
                />
              </div>
              <div className="flex items-center justify-between">
                <div className={fg}>Pause while I chat</div>
                <ToggleSwitch
                  checked={draft.schedule.yieldToInteractive}
                  onChange={(v) =>
                    onDraftChange((d) => ({ ...d, schedule: { ...d.schedule, yieldToInteractive: v } }))
                  }
                  isLight={isLight}
                />
              </div>

              <div>
                <div className="flex items-center justify-between mb-1">
                  <span className={muted}>Keep free</span>
                  <span className={`tabular-nums ${fg}`}>{draft.schedule.quotaReservePct}%</span>
                </div>
                <input
                  type="range"
                  min={0}
                  max={60}
                  step={5}
                  value={draft.schedule.quotaReservePct}
                  onChange={(e) =>
                    onDraftChange((d) => ({
                      ...d,
                      schedule: { ...d.schedule, quotaReservePct: Number(e.target.value) },
                    }))
                  }
                  className="w-full accent-white cursor-pointer"
                />
              </div>
            </div>

            <div className={`pt-3.5 border-t ${hairline}`}>{presenceSection}</div>
          </div>
        )}

        {tab === 'memory' && (
          <div className="space-y-4 text-[12px]">
            {selectedBot && !creating ? (
              <div className="space-y-4">
                {selectedBot.kind !== 'repo' && selectedBot.sessionId && (
                  <div className="flex items-center justify-between gap-2 pb-1">
                    <span className={`text-[11px] ${muted}`}>Conversation</span>
                    <div className="flex items-center gap-3 shrink-0 text-[11px]">
                      <button
                        type="button"
                        disabled={compacting}
                        onClick={() => {
                          setCompacting(true);
                          void botsApi()
                            ?.CompactBotSession?.(selectedBot.id)
                            .finally(() => {
                              setCompacting(false);
                              onRefresh();
                            });
                        }}
                        className={`font-medium cursor-pointer disabled:opacity-40 ${fg} hover:opacity-75`}
                      >
                        {compacting ? 'Compacting…' : 'Compact'}
                      </button>
                      <button
                        type="button"
                        onClick={() =>
                          void botsApi()
                            ?.ResetBotSession?.(selectedBot.id)
                            .then(() => onRefresh())
                        }
                        className={`cursor-pointer ${muted} hover:text-white`}
                      >
                        Reset
                      </button>
                    </div>
                  </div>
                )}

                <div className="space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <span className={subtle}>Notes</span>
                    {memDirty && (
                      <button
                        type="button"
                        onClick={handleSaveMemory}
                        className={`text-[11px] font-medium cursor-pointer shrink-0 ${fg}`}
                      >
                        Save
                      </button>
                    )}
                  </div>
                  <textarea
                    rows={7}
                    value={memDraft}
                    onChange={(e) => {
                      setMemDraft(e.target.value);
                      setMemDirty(true);
                    }}
                    onKeyDown={(e) => {
                      if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                        e.preventDefault();
                        handleSaveMemory();
                      }
                    }}
                    placeholder="Notes this bot remembers across runs…"
                    className={`w-full p-2.5 rounded-[8px] text-[11.5px] leading-relaxed outline-none resize-none ${inputBg}`}
                  />
                </div>

                {(memoryEntries.length > 0 || pendingDeletes.length > 0) && (
                  <div className={`pt-3.5 border-t ${hairline} space-y-2`}>
                    <div className={`text-[11px] ${subtle}`}>Saved notes</div>
                    <div className="space-y-2">
                      {memoryEntries
                        .filter((ent) => !pendingDeletes.includes(ent.key))
                        .map((ent) => {
                          const title = formatMemoryEntryTitle(ent.key);
                          const preview = extractReadableMemoryNote(ent.valueJson);
                          const dateText = ent.updatedAt
                            ? new Date(ent.updatedAt).toLocaleDateString([], { month: 'short', day: 'numeric' })
                            : '';
                          return (
                            <div
                              key={ent.key}
                              className={`flex items-start justify-between gap-2 py-2 px-2.5 rounded-[9px] ${
                                isLight ? 'bg-black/[0.03]' : 'bg-white/[0.03]'
                              }`}
                            >
                              <div className="min-w-0 space-y-0.5">
                                <div className="flex items-center gap-2 min-w-0">
                                  <span className={`text-[11.5px] font-medium truncate ${fg}`}>{title}</span>
                                  {dateText && (
                                    <span className={`text-[10.5px] shrink-0 tabular-nums ${muted}`}>{dateText}</span>
                                  )}
                                </div>
                                {preview && (
                                  <div className={`text-[11px] leading-snug break-words ${muted}`}>{preview}</div>
                                )}
                              </div>
                              <button
                                type="button"
                                onClick={() => scheduleMemoryKeyDelete(ent.key)}
                                aria-label={`Delete ${title}`}
                                className={`shrink-0 mt-0.5 cursor-pointer ${muted} ${isLight ? 'hover:text-black' : 'hover:text-white'}`}
                              >
                                <X size={12} />
                              </button>
                            </div>
                          );
                        })}
                      {pendingDeletes.map((key) => (
                        <div key={key} className={`flex items-center justify-between gap-2 text-[11px] ${muted}`}>
                          <span className="truncate">{`Deleted ${formatMemoryEntryTitle(key)}`}</span>
                          <button
                            type="button"
                            onClick={() => undoMemoryKeyDelete(key)}
                            className={`shrink-0 font-medium cursor-pointer ${fg}`}
                          >
                            Undo
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            ) : (
              <div className={`text-[11.5px] ${muted}`}>Save this bot to edit notes.</div>
            )}
          </div>
        )}
      </ScrollArea>

      <div className={`px-5 py-3 border-t ${hairline} flex items-center justify-between gap-2`}>
        {!creating && selectedBot ? (
          <div className="flex items-center gap-2.5 min-w-0 text-[11.5px]">
            <button
              type="button"
              onClick={() => onDeleteBot(selectedBot.id)}
              className={`h-[30px] flex items-center gap-1 cursor-pointer transition-colors ${muted} ${
                isLight ? 'hover:text-black' : 'hover:text-white'
              }`}
            >
              <Trash2 size={13} />
              <span>Delete</span>
            </button>
            <button
              type="button"
              onClick={() => void onDuplicateBot?.(selectedBot.id)}
              className={`h-[30px] cursor-pointer transition-colors ${muted} ${
                isLight ? 'hover:text-black' : 'hover:text-white'
              }`}
            >
              Duplicate
            </button>
            <button
              type="button"
              onClick={handleClearClick}
              className={`h-[30px] cursor-pointer transition-colors ${
                confirmClear ? `${fg} font-medium` : `${muted} ${isLight ? 'hover:text-black' : 'hover:text-white'}`
              }`}
            >
              {confirmClear ? 'Clear?' : 'Clear'}
            </button>
          </div>
        ) : (
          <span />
        )}
        <button
          type="button"
          disabled={saving}
          onClick={onSaveBot}
          className={`h-[30px] px-3.5 rounded-[8px] text-[12px] font-medium cursor-pointer shrink-0 transition-opacity disabled:opacity-50 ${
            isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
          }`}
        >
          {saving ? 'Saving…' : creating ? 'Create' : 'Save'}
        </button>
      </div>
    </aside>
  );
};
