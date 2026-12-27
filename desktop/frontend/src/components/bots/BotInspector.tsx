import { Button, IconButton, Select, Switch, TextArea, TextField } from '../../kit';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowDown, ArrowUp, Check, ChevronDown, ChevronRight, Folder, Hash, KeyRound, Plus, Trash2, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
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
  const panelBg = isLight ? 'bg-[#f4f4f7]/75' : 'bg-[#0d0d0f]';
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
        <Switch size="medium"
          checked={presence.enabled}
          onChange={(v) => void botsApi()?.SetPresenceEnabled?.(v).then(() => onRefresh())}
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
            <Button
              onClick={() => void botsApi()?.WipePresenceData?.().then(() => onRefresh())}
              tone="faint"
            >
              wipe data
            </Button>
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
            <Button
              onClick={onClose}
              title="Close details"
              tone="faint"
              className="absolute top-[38px] right-4 p-1 rounded-full"
            >
              <X size={14} />
            </Button>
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
              <TextField
                type="text"
                value={roomDraft.name}
                onChange={(e) => onRoomDraftChange((r) => ({ ...r, name: e.target.value }))}
                placeholder="Core Team"
                className="w-full h-[30px] px-3 rounded-full"
              />
            </div>
            <div>
              <label className={`block mb-1 text-[11px] ${muted}`}>Who responds</label>
              <Select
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
                <Select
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
              <TextArea
                rows={3}
                value={roomDraft.instructions || ''}
                onChange={(e) => onRoomDraftChange((r) => ({ ...r, instructions: e.target.value }))}
                placeholder="Shared room instructions…"
                className="w-full p-2.5 rounded-[8px] resize-none leading-relaxed"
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
                      <Button
                        key={b.id}
                        onClick={() => toggleMember(b.id)}
                        variant="ghost"
                        className="w-full flex items-center justify-between gap-2 py-1 px-1.5 -mx-1.5 rounded-full text-left"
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
                      </Button>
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
              <Button
                onClick={() => onDeleteRoom(selectedRoom.id)}
                tone="faint"
                className="h-[30px] px-1 rounded-full flex items-center gap-1 text-[11.5px]"
              >
                <Trash2 size={13} />
                <span>Delete</span>
              </Button>
              <Button
                onClick={handleCopyTranscript}
                tone="faint"
                className="h-[30px] text-[11.5px] shrink-0"
              >
                {copiedTranscript ? 'Copied' : 'Copy transcript'}
              </Button>
            </div>
          ) : (
            <span />
          )}
          <Button
            disabled={saving || !roomDraft.name.trim()}
            onClick={onSaveRoom}
            variant="solid"
            className="h-[30px] px-4 rounded-full text-[12px] font-medium"
          >
            {saving ? 'Saving…' : creatingRoom ? 'Create' : 'Save'}
          </Button>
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
          <Switch size="medium"
            checked={!globalPaused}
            onChange={() => onToggleGlobalPause()}
          />
        </div>

        <div className={`pt-4 border-t ${hairline} space-y-2 text-[12px]`}>
          <div className="flex items-center justify-between gap-2">
            <span className={fg}>About you</span>
            <div className="flex items-center gap-2.5 text-[11px]">
              <span className={`tabular-nums ${muted}`}>{aboutDraft.length} chars</span>
              {aboutDirty && onSaveAboutMe && (
                <Button
                  disabled={savingAbout}
                  onClick={() => void handleSaveAboutMe()}
                  tone="normal"
                  className="font-medium disabled:opacity-40"
                >
                  {savingAbout ? 'Saving…' : 'Save'}
                </Button>
              )}
            </div>
          </div>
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
            placeholder="Shared context for all bots…"
            className="w-full p-2.5 rounded-[8px] resize-none leading-relaxed text-[11.5px]"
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
                  <Button
                    key={w.id}
                    onClick={() => setUsageWindow(w.id)}
                    tone="faint"
                    selected={usageWindow === w.id}
                    className={`${usageWindow === w.id ? 'font-medium' : ''}`}
                  >
                    {w.label}
                  </Button>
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
                  <Switch size="medium"
                    checked={isAllowed}
                    onChange={() => onToggleAllowedDriver(p.driver)}
                  />
                </div>
              );
            })}
          </div>
        </div>

        <div className={`pt-4 border-t ${hairline} space-y-2.5 text-[12px]`}>
          <div className="flex items-center justify-between">
            <span className={fg}>Bot secret vault</span>
            <Button
              onClick={() => setAddingSecret((v) => !v)}
              tone="faint"
              className="text-[11px]"
            >
              {addingSecret ? 'Cancel' : '+ Add key'}
            </Button>
          </div>
          {addingSecret && (
            <div className="space-y-1.5">
              <TextField
                type="text"
                value={secretName}
                onChange={(e) => setSecretName(e.target.value)}
                placeholder="FALACY_API_KEY"
                className="w-full h-[28px] px-3 rounded-full font-mono text-[11px]"
              />
              <TextField
                type="password"
                value={secretValue}
                onChange={(e) => setSecretValue(e.target.value)}
                placeholder="Secret value"
                className="w-full h-[28px] px-3 rounded-full font-mono text-[11px]"
              />
              <Button
                onClick={() => void handleSaveSecret()}
                variant="solid"
                className="h-[26px] px-3 rounded-full text-[11px] font-medium"
              >
                Store encrypted
              </Button>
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
                  <Button
                    onClick={() => void botsApi()?.DeleteBotSecret?.(k).then(() => onRefresh())}
                    tone="faint"
                  >
                    <X size={12} />
                  </Button>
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
          <Button
            onClick={onClose}
            title="Close"
            style={{ ['--wails-draggable' as string]: 'no-drag' }}
            tone="faint"
            className="absolute top-[38px] right-4 z-[70] p-1 rounded-full"
          >
            <X size={14} />
          </Button>
        )}
        <IconButton
          onClick={() => setPickingAvatar((v) => !v)}
          title="Change avatar"
          size={48}
          tone="inherit"
          selected={pickingAvatar}
          className="group relative mb-2"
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
        </IconButton>
        {editingName ? (
          <TextField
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
            variant="plain" className="w-full max-w-[220px] text-[13.5px] font-medium text-center"
          />
        ) : (
          <Button
            onClick={() => {
              setNameDraft(draft.name || '');
              setEditingName(true);
            }}
            title="Click to rename"
            tone="normal"
            className="text-[13.5px] font-medium truncate max-w-full hover:opacity-80"
          >
            {draft.name || 'new bot'}
          </Button>
        )}
        {pickingAvatar && (
          <div className="flex flex-wrap items-center justify-center gap-1.5 mt-2.5 max-w-[230px]">
            {PIXEL_MASCOTS.map((m) => {
              const active = draft.icon === m.id;
              return (
                <Button
                  key={m.id}
                  onClick={() => {
                    onDraftChange((d) => ({ ...d, icon: m.id }));
                    setPickingAvatar(false);
                  }}
                  title={m.label}
                  variant="ghost"
                  selected={active}
                  className={`p-1.5 rounded-full ${active ? 'scale-105' : 'opacity-55 hover:opacity-100'}`}
                >
                  <BotAvatar icon={m.id} size={18} />
                </Button>
              );
            })}
          </div>
        )}

        <div className="flex items-center gap-4 mt-3.5 text-[12px]">
          {INSPECTOR_TABS.map((t) => (
            <Button
              key={t.id}
              onClick={() => setTab(t.id)}
              tone="faint"
              selected={tab === t.id}
              className={`${tab === t.id ? 'font-medium' : ''}`}
            >
              {t.label}
            </Button>
          ))}
        </div>
      </div>

      <ScrollArea className="flex-1 min-h-0 px-5 pb-4">
        {tab === 'identity' && (
          <div className="space-y-4 text-[12px]">
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <span className={subtle}>Enabled</span>
                <Switch size="medium"
                  checked={draft.enabled}
                  onChange={(v) => onDraftChange((d) => ({ ...d, enabled: v }))}
                />
              </div>

              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Name</label>
                <TextField
                  type="text"
                  value={draft.name}
                  onChange={(e) => onDraftChange((d) => ({ ...d, name: e.target.value }))}
                  placeholder="Falacy Fixer"
                  className="w-full h-[30px] px-3 rounded-full"
                />
              </div>

              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Role</label>
                <TextField
                  type="text"
                  value={draft.role || ''}
                  onChange={(e) => onDraftChange((d) => ({ ...d, role: e.target.value }))}
                  placeholder="e.g. Bug fixer, Release manager"
                  className="w-full h-[30px] px-3 rounded-full"
                />
              </div>

              <div>
                <div className={`mb-1 text-[11px] ${muted}`}>Talking style</div>
                <div className="flex items-center gap-3.5 text-[12px]">
                  {TALKING_STYLES.map((style) => {
                    const active = (draft.talkingStyle || '') === style.id;
                    return (
                      <Button
                        key={style.id}
                        onClick={() =>
                          onDraftChange((d) => ({
                            ...d,
                            talkingStyle: (d.talkingStyle || '') === style.id ? '' : style.id,
                          }))
                        }
                        tone="faint"
                        selected={active}
                        className={`${active ? 'font-medium' : ''}`}
                      >
                        {style.label}
                      </Button>
                    );
                  })}
                </div>
              </div>

              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Instructions</label>
                <TextArea
                  rows={4}
                  value={draft.systemPrompt}
                  onChange={(e) => onDraftChange((d) => ({ ...d, systemPrompt: e.target.value }))}
                  placeholder="Describe this bot's job..."
                  className="w-full p-2.5 rounded-[8px] resize-none leading-relaxed"
                />
              </div>
            </div>

            <div className={`pt-3.5 border-t ${hairline} space-y-3`}>
              <div className={`text-[11px] font-medium ${subtle}`}>Runs on</div>

              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className={`block mb-1 text-[11px] ${muted}`}>Provider</label>
                  <Select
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
                  <Select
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
                      <Button
                        onClick={toggleAllAccounts}
                        tone="faint"
                        selected={activeAccounts.every((a) => selectedAccountIds.includes(a.id))}
                        className={`text-[11px] ${activeAccounts.every((a) => selectedAccountIds.includes(a.id)) ? 'font-medium' : ''}`}
                      >
                        All accounts
                      </Button>
                    )}
                  </div>
                  <div className="space-y-0.5">
                    {activeAccounts.map((acc) => {
                      const checked = selectedAccountIds.includes(acc.id);
                      const label = acc.name || acc.id;
                      const secondary = acc.name && acc.id && acc.id !== acc.name ? acc.id : '';
                      return (
                        <Button
                          key={acc.id}
                          onClick={() => toggleAccountId(acc.id)}
                          variant="ghost"
                          className="w-full flex items-center justify-between gap-2 py-1 px-1.5 -mx-1.5 rounded-full text-left"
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
                        </Button>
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
                const entry = botUsageStats.bots?.find((b) => b.botId === selectedBot.id);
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
              <Button
                aria-expanded={advancedOpen}
                onClick={() => setAdvancedOpen((v) => !v)}
                tone="muted"
                className="w-full flex items-center justify-between py-0.5"
              >
                <span className="text-[11.5px] font-medium">Advanced</span>
                {advancedOpen ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
              </Button>

              {advancedOpen && (
                <div className="space-y-4 pt-3">
                  {draft.driver === 'antigravity' && (draft.model || '').startsWith('gemini-pro-orchestrator') && (
                    <div>
                      <label className={`block mb-1 text-[11px] ${muted}`}>Executor</label>
                      <Select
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
                      <Select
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
                                <Select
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
                                <Select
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
                          <TextArea
                            rows={3}
                            value={draft.fallbackInstructions || ''}
                            onChange={(e) =>
                              onDraftChange((d) => ({ ...d, fallbackInstructions: e.target.value }))
                            }
                            placeholder="Optional instructions when using backup…"
                            className="w-full p-2.5 rounded-[8px] resize-none leading-relaxed"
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
                        <Select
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
                        <Select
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
                                <Button
                                  onClick={() => toggleSubagentAccount(acc.id)}
                                  tone={checked ? 'normal' : 'faint'}
                                  className="flex items-center gap-1.5 min-w-0"
                                >
                                  <Check size={11} className={checked ? 'opacity-90' : 'opacity-0'} />
                                  {checked && <span className={`tabular-nums ${muted}`}>{selIdx + 1}.</span>}
                                  <span className="truncate">{acc.name || acc.id}</span>
                                </Button>
                                {checked && selectedSubagentAccounts.length > 1 && (
                                  <span className="flex items-center gap-1 shrink-0">
                                    <Button
                                      disabled={selIdx === 0}
                                      onClick={() => moveSubagentAccount(selIdx, -1)}
                                      tone="faint"
                                      className="disabled:opacity-20"
                                      title="Move up"
                                    >
                                      <ArrowUp size={11} />
                                    </Button>
                                    <Button
                                      disabled={selIdx === selectedSubagentAccounts.length - 1}
                                      onClick={() => moveSubagentAccount(selIdx, 1)}
                                      tone="faint"
                                      className="disabled:opacity-20"
                                      title="Move down"
                                    >
                                      <ArrowDown size={11} />
                                    </Button>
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
                        <TextField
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
                          className="w-full h-[28px] px-3 rounded-full tabular-nums"
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Max turns</label>
                        <TextField
                          type="number"
                          min={0}
                          max={500}
                          placeholder="∞"
                          value={draft.maxTurnsPerRun}
                          onChange={(e) => onDraftChange((d) => ({ ...d, maxTurnsPerRun: Math.max(0, Number(e.target.value) || 0) }))}
                          className="w-full h-[28px] px-3 rounded-full tabular-nums"
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Runs / hr</label>
                        <TextField
                          type="number"
                          min={1}
                          max={60}
                          value={draft.maxRunsPerHour}
                          onChange={(e) => onDraftChange((d) => ({ ...d, maxRunsPerHour: Number(e.target.value) || 6 }))}
                          className="w-full h-[28px] px-3 rounded-full tabular-nums"
                        />
                      </div>
                      <div>
                        <label className={`block mb-1 text-[11px] ${muted}`}>Runs / day</label>
                        <TextField
                          type="number"
                          min={0}
                          max={200}
                          placeholder="∞"
                          value={draft.maxRunsPerDay ?? 0}
                          onChange={(e) => onDraftChange((d) => ({ ...d, maxRunsPerDay: Math.max(0, Number(e.target.value) || 0) }))}
                          className="w-full h-[28px] px-3 rounded-full tabular-nums"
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
                <Select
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
                <Switch size="medium"
                  checked={draft.controlWithoutAsking !== false}
                  onChange={(v) => onDraftChange((d) => ({ ...d, controlWithoutAsking: v }))}
                />
              </div>

              <div className="flex items-center justify-between gap-3">
                <span className={fg}>Browser access</span>
                <Switch size="medium"
                  checked={Boolean(draft.allowBrowser)}
                  onChange={(v) => onDraftChange((d) => ({ ...d, allowBrowser: v }))}
                />
              </div>
            </div>

            <div className={`pt-3.5 border-t ${hairline} space-y-3`}>
              <div className={`text-[11px] font-medium ${subtle}`}>Workspace</div>
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Mode</label>
                <Select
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
                  <TextField
                    type="text"
                    value={draft.cwd}
                    onChange={(e) => onDraftChange((d) => ({ ...d, cwd: e.target.value }))}
                    placeholder="C:\Users\..."
                    className="flex-1 h-[30px] px-3 rounded-full font-mono text-[11px]"
                  />
                  <IconButton
                    onClick={() => void handleBrowse((p) => onDraftChange((d) => ({ ...d, cwd: p })))}
                    size={30}
                    variant="soft"
                    tone="normal"
                  >
                    <Folder size={13} />
                  </IconButton>
                </div>
              </div>
              <div>
                <label className={`block mb-1 text-[11px] ${muted}`}>Allowed paths</label>
                <TextField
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
                  className="w-full h-[28px] px-3 rounded-full font-mono text-[11px]"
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
                      <Button
                        key={name}
                        onClick={() =>
                          onDraftChange((d) => {
                            const cur = d.allowedSecrets || [];
                            return {
                              ...d,
                              allowedSecrets: allowed ? cur.filter((s) => s !== name) : [...cur, name],
                            };
                          })
                        }
                        className="w-full flex items-center justify-between py-1 text-left"
                      >
                        <span className={`font-mono text-[11px] ${allowed ? fg : muted}`}>{name}</span>
                        <span className={`text-[11px] ${allowed ? `${fg} font-medium` : muted}`}>
                          {allowed ? 'Allowed' : 'Off'}
                        </span>
                      </Button>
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
                        <Button
                          onClick={() => void onRemoveApprovalRule(selectedBot.id, rule.command)}
                          title="Remove"
                          tone="faint"
                          className="shrink-0"
                        >
                          <X size={12} />
                        </Button>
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
                  <Button
                    onClick={() => setAddingRoutine((v) => !v)}
                    tone="normal"
                    className="flex items-center gap-1 text-[11px]"
                  >
                    <Plus size={12} />
                    <span>Add</span>
                  </Button>
                </div>

                {addingRoutine && (
                  <div className={`p-3 rounded-[10px] space-y-2 ${isLight ? 'bg-black/[0.04]' : 'bg-white/[0.04]'}`}>
                    <Select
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

                    <TextField
                      type="text"
                      value={routineLabel}
                      onChange={(e) => setRoutineLabel(e.target.value)}
                      placeholder="Label (e.g. Morning brief)"
                      className="w-full h-[28px] px-3 rounded-full"
                    />

                    {routineKind === 'cron' && (
                      <TextField
                        type="text"
                        value={routineCron}
                        onChange={(e) => setRoutineCron(e.target.value)}
                        placeholder="0 8 * * 1-5"
                        className="w-full h-[28px] px-3 rounded-full font-mono text-[11px]"
                      />
                    )}
                    {routineKind === 'falacy_board' && (
                      <TextField
                        type="text"
                        value={routineBoard}
                        onChange={(e) => setRoutineBoard(e.target.value)}
                        placeholder="Board name (e.g. falacy)"
                        className="w-full h-[28px] px-3 rounded-full"
                      />
                    )}
                    {routineKind === 'shell_check' && (
                      <TextField
                        type="text"
                        value={routineCmd}
                        onChange={(e) => setRoutineCmd(e.target.value)}
                        placeholder="Command returning output when work exists"
                        className="w-full h-[28px] px-3 rounded-full font-mono text-[11px]"
                      />
                    )}
                    {routineKind === 'file_watch' && (
                      <div className="flex gap-1">
                        <TextField
                          type="text"
                          value={routineDir}
                          onChange={(e) => setRoutineDir(e.target.value)}
                          placeholder="Folder to watch"
                          className="flex-1 h-[28px] px-3 rounded-full font-mono text-[11px]"
                        />
                        <IconButton
                          onClick={() => void handleBrowse(setRoutineDir)}
                          size={28}
                          variant="soft"
                          tone="normal"
                        >
                          <Folder size={12} />
                        </IconButton>
                      </div>
                    )}
                    {(routineKind === 'falacy_board' || routineKind === 'shell_check' || routineKind === 'file_watch' || routineKind === 'interval') && (
                      <div className="flex items-center justify-between text-[11px]">
                        <span className={muted}>Check every (mins)</span>
                        <TextField
                          type="number"
                          min={1}
                          max={1440}
                          value={routineMins}
                          onChange={(e) => setRoutineMins(Number(e.target.value) || 15)}
                          className="w-[64px] h-[26px] px-3 rounded-full tabular-nums"
                        />
                      </div>
                    )}
                    <div className="flex justify-end gap-2 pt-1">
                      <Button
                        onClick={() => setAddingRoutine(false)}
                        tone="faint"
                        className="text-[11px]"
                      >
                        Cancel
                      </Button>
                      <Button
                        onClick={() => void handleAddRoutine()}
                        variant="solid"
                        className="h-[26px] px-3 rounded-full text-[11px] font-medium"
                      >
                        Add routine
                      </Button>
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
                          <Switch size="medium"
                            checked={tr.enabled}
                            onChange={(v) =>
                              void botsApi()
                                ?.SaveBotTrigger?.({ ...tr, enabled: v })
                                .then(() => onRefresh())
                            }
                          />
                          <Button
                            onClick={() => void botsApi()?.DeleteBotTrigger?.(tr.id).then(() => onRefresh())}
                            tone="faint"
                          >
                            <X size={12} />
                          </Button>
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
                <Switch size="medium"
                  checked={draft.schedule.smartIdle}
                  onChange={(v) => onDraftChange((d) => ({ ...d, schedule: { ...d.schedule, smartIdle: v } }))}
                />
              </div>
              <div className="flex items-center justify-between">
                <div className={fg}>Resume after reset</div>
                <Switch size="medium"
                  checked={draft.schedule.onQuotaReset}
                  onChange={(v) => onDraftChange((d) => ({ ...d, schedule: { ...d.schedule, onQuotaReset: v } }))}
                />
              </div>
              <div className="flex items-center justify-between">
                <div className={fg}>Pause while I chat</div>
                <Switch size="medium"
                  checked={draft.schedule.yieldToInteractive}
                  onChange={(v) =>
                    onDraftChange((d) => ({ ...d, schedule: { ...d.schedule, yieldToInteractive: v } }))
                  }
                />
              </div>
              {draft.schedule.yieldToInteractive && (
                <div className="flex items-center justify-between">
                  <span className={muted}>Idle cooldown</span>
                  <div className="flex items-center gap-2.5 text-[11px] tabular-nums">
                    {[
                      { label: '15m', value: 15 },
                      { label: '30m', value: 30 },
                      { label: '60m', value: 60 },
                      { label: 'Off', value: -1 },
                    ].map((opt) => {
                      const current =
                        !draft.schedule.interactiveCooldownMins || draft.schedule.interactiveCooldownMins === 0
                          ? 30
                          : draft.schedule.interactiveCooldownMins;
                      const active = current === opt.value;
                      return (
                        <button
                          key={opt.value}
                          type="button"
                          onClick={() =>
                            onDraftChange((d) => ({
                              ...d,
                              schedule: { ...d.schedule, interactiveCooldownMins: opt.value },
                            }))
                          }
                          className={`cursor-pointer transition-colors ${
                            active ? `${fg} font-medium` : `${muted} hover:opacity-80`
                          }`}
                        >
                          {opt.label}
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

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
                      <Button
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
                        tone="normal"
                        className="font-medium disabled:opacity-40 hover:opacity-75"
                      >
                        {compacting ? 'Compacting…' : 'Compact'}
                      </Button>
                      <Button
                        onClick={() =>
                          void botsApi()
                            ?.ResetBotSession?.(selectedBot.id)
                            .then(() => onRefresh())
                        }
                        tone="faint"
                      >
                        Reset
                      </Button>
                    </div>
                  </div>
                )}

                <div className="space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <span className={subtle}>Notes</span>
                    {memDirty && (
                      <Button
                        onClick={handleSaveMemory}
                        tone="normal"
                        className="text-[11px] font-medium shrink-0"
                      >
                        Save
                      </Button>
                    )}
                  </div>
                  <TextArea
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
                    className="w-full p-2.5 rounded-[8px] text-[11.5px] leading-relaxed resize-none"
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
                              <Button
                                onClick={() => scheduleMemoryKeyDelete(ent.key)}
                                aria-label={`Delete ${title}`}
                                tone="faint"
                                className="shrink-0 mt-0.5"
                              >
                                <X size={12} />
                              </Button>
                            </div>
                          );
                        })}
                      {pendingDeletes.map((key) => (
                        <div key={key} className={`flex items-center justify-between gap-2 text-[11px] ${muted}`}>
                          <span className="truncate">{`Deleted ${formatMemoryEntryTitle(key)}`}</span>
                          <Button
                            onClick={() => undoMemoryKeyDelete(key)}
                            tone="normal"
                            className="shrink-0 font-medium"
                          >
                            Undo
                          </Button>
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
            <Button
              onClick={() => onDeleteBot(selectedBot.id)}
              tone="faint"
              className="h-[30px] flex items-center gap-1"
            >
              <Trash2 size={13} />
              <span>Delete</span>
            </Button>
            <Button
              onClick={() => void onDuplicateBot?.(selectedBot.id)}
              tone="faint"
              className="h-[30px]"
            >
              Duplicate
            </Button>
            <Button
              onClick={handleClearClick}
              tone={confirmClear ? 'normal' : 'faint'}
              className={`h-[30px] ${confirmClear ? 'font-medium' : ''}`}
            >
              {confirmClear ? 'Clear?' : 'Clear'}
            </Button>
          </div>
        ) : (
          <span />
        )}
        <Button
          disabled={saving}
          onClick={onSaveBot}
          variant="solid"
          className="h-[30px] px-3.5 rounded-full text-[12px] font-medium shrink-0"
        >
          {saving ? 'Saving…' : creating ? 'Create' : 'Save'}
        </Button>
      </div>
    </aside>
  );
};
