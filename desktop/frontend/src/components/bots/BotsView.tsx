import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import type { session } from '../../../wailsjs/go/models';
import { BotRoster } from './BotRoster';
import { BotSidebar } from './BotSidebar';
import { BotStage, SetupChatMessage } from './BotStage';
import { BotRoomStage } from './BotRoomStage';
import { BotInspector } from './BotInspector';
import { buildBotSavePayload } from './botInspectorHelpers';
import { resolveFiveHourSinceUnix } from './botUsageHelpers';
import { reconcileModelForAccounts } from './botModelScope';
import {
  BOT_TEMPLATES,
  BotDelegationModel,
  BotFileRef,
  BotMemoryEntryModel,
  BotModel,
  BotRoomMessageModel,
  BotRoomModel,
  BotRunModel,
  BotSetupEvent,
  BotTemplate,
  BotTriggerModel,
  BotUsageSummary,
  BotWindowUsageModel,
  BotsOverviewModel,
  ParsedBotSetupProposal,
  ParkedInputModel,
  PresenceSlotModel,
  PresenceStatusModel,
  ProviderOption,
  RunEventModel,
  UsageDriverSnapshot,
  botsApi,
  normalizeBotsOverview,
  parseBotSetupConfig,
} from './types';

const BOT_SETUP_DRAFT_KEY = 'orchestrator:bot-setup-draft-v1';

const INITIAL_SETUP_GREETING: SetupChatMessage = {
  id: 'setup-greeting',
  role: 'assistant',
  text: "What should this bot do? Describe its goal in a sentence or two, and I'll ask a few quick questions one by one to set it up.",
};

interface PersistedSetupDraft {
  setupSessionId: string;
  setupMessages: SetupChatMessage[];
  setupProposal: ParsedBotSetupProposal | null;
  pendingSetupTrigger: ParsedBotSetupProposal['trigger'] | null;
  setupDraft: BotModel;
  setupDriver: string;
  setupModel: string;
  setupAccount: string;
  showSetupInspector: boolean;
}

function loadSavedSetupDraft(defaultProjectPath: string): PersistedSetupDraft | null {
  try {
    const raw = window.localStorage.getItem(BOT_SETUP_DRAFT_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PersistedSetupDraft>;
    if (!parsed || typeof parsed !== 'object') return null;
    const messages = Array.isArray(parsed.setupMessages) ? parsed.setupMessages : [];
    const fallbackDraft = BOT_TEMPLATES[2].build(defaultProjectPath);
    const setupDraft = parsed.setupDraft && typeof parsed.setupDraft === 'object'
      ? { ...fallbackDraft, ...parsed.setupDraft }
      : fallbackDraft;
    return {
      setupSessionId: typeof parsed.setupSessionId === 'string' && parsed.setupSessionId
        ? parsed.setupSessionId
        : `setup-${Date.now()}`,
      setupMessages: messages,
      setupProposal: parsed.setupProposal ?? null,
      pendingSetupTrigger: parsed.pendingSetupTrigger ?? null,
      setupDraft,
      setupDriver: typeof parsed.setupDriver === 'string' && parsed.setupDriver ? parsed.setupDriver : 'antigravity',
      setupModel: typeof parsed.setupModel === 'string' ? parsed.setupModel : '',
      setupAccount: typeof parsed.setupAccount === 'string' ? parsed.setupAccount : '',
      showSetupInspector: Boolean(parsed.showSetupInspector),
    };
  } catch {
    return null;
  }
}

export interface BotsViewProps {
  isLight: boolean;
  active?: boolean;
  defaultProjectPath?: string;
  usageReport?: session.UsageReport | null;
  usageError?: string | null;
  onUsageOpenChange?: (open: boolean) => void;
  onOpenApps?: () => void;
  onOpenSettings?: () => void;
  requestedBot?: { id: string; nonce: number } | null;
}

export const BotsView: React.FC<BotsViewProps> = ({
  isLight,
  active = true,
  defaultProjectPath = '',
  usageReport = null,
  usageError = null,
  onUsageOpenChange,
  onOpenApps,
  onOpenSettings,
  requestedBot = null,
}) => {
  const activeRef = React.useRef(active);
  activeRef.current = active;
  const dirtyWhileHiddenRef = React.useRef(false);
  const [overview, setOverview] = useState<BotsOverviewModel>({
    globalPaused: false,
    bots: [],
    digest: [],
    quotaQueue: [],
    rooms: [],
  });
  const [presence, setPresence] = useState<PresenceStatusModel>({
    enabled: false,
    totalSamples: 0,
    populatedSlots: 0,
    currentScore: 0.5,
  });
  const [presenceSlots, setPresenceSlots] = useState<PresenceSlotModel[]>([]);
  const [providers, setProviders] = useState<ProviderOption[]>([]);
  const [allowedDrivers, setAllowedDrivers] = useState<string[]>([]);
  const [usageDrivers, setUsageDrivers] = useState<UsageDriverSnapshot[]>([]);
  const [botUsageStats, setBotUsageStats] = useState<BotUsageSummary | null>(null);
  const [botWindowUsageByBotId, setBotWindowUsageByBotId] = useState<Record<string, number>>({});
  const [parkedInputs, setParkedInputs] = useState<ParkedInputModel[]>([]);
  const [secretNames, setSecretNames] = useState<string[]>([]);
  const [aboutMe, setAboutMe] = useState('');

  const [selectedBotId, setSelectedBotId] = useState<string | null>(null);
  const [selectedRoomId, setSelectedRoomId] = useState<string | null>(null);
  const [creatingRoom, setCreatingRoom] = useState(false);
  const [roomDraft, setRoomDraft] = useState<BotRoomModel>({
    id: '',
    name: '',
    description: '',
    memberBotIds: [],
    responderMode: 'auto',
    leadBotId: '',
    instructions: '',
  });
  const [roomMessages, setRoomMessages] = useState<BotRoomMessageModel[]>([]);
  const [roomRuns, setRoomRuns] = useState<BotRunModel[]>([]);
  const [runs, setRuns] = useState<BotRunModel[]>([]);
  const [delegations, setDelegations] = useState<BotDelegationModel[]>([]);
  const [triggers, setTriggers] = useState<BotTriggerModel[]>([]);
  const [memoryFile, setMemoryFile] = useState('');
  const [memoryEntries, setMemoryEntries] = useState<BotMemoryEntryModel[]>([]);
  const [liveEventsByRun, setLiveEventsByRun] = useState<Record<string, RunEventModel[]>>({});

  const [search, setSearch] = useState('');
  const [promptInput, setPromptInput] = useState('');
  const [creating, setCreating] = useState(false);
  const [pendingTemplate, setPendingTemplate] = useState<BotTemplate | null>(null);
  const savedSetupRef = React.useRef<PersistedSetupDraft | null | undefined>(undefined);
  if (savedSetupRef.current === undefined) {
    savedSetupRef.current = loadSavedSetupDraft(defaultProjectPath);
  }
  const restoredSetupHistoryRef = React.useRef(
    Boolean(savedSetupRef.current?.setupMessages.some((m) => m.id !== 'setup-greeting')),
  );
  const [setupDraft, setSetupDraft] = useState<BotModel>(
    () => savedSetupRef.current?.setupDraft ?? BOT_TEMPLATES[2].build(defaultProjectPath),
  );
  const [draft, setDraft] = useState<BotModel>(() => BOT_TEMPLATES[2].build(defaultProjectPath));
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [setupSessionId, setSetupSessionId] = useState(
    () => savedSetupRef.current?.setupSessionId ?? `setup-${Date.now()}`,
  );
  const setupSessionIdRef = React.useRef(setupSessionId);
  setupSessionIdRef.current = setupSessionId;
  const [setupMessages, setSetupMessages] = useState<SetupChatMessage[]>(
    () => savedSetupRef.current?.setupMessages ?? [],
  );
  const [setupStreamingText, setSetupStreamingText] = useState('');
  const [setupStatus, setSetupStatus] = useState('');
  const [setupBusy, setSetupBusy] = useState(false);
  const [setupDriver, setSetupDriver] = useState(() => savedSetupRef.current?.setupDriver ?? 'antigravity');
  const [setupModel, setSetupModel] = useState(() => savedSetupRef.current?.setupModel ?? '');
  const [setupAccount, setSetupAccount] = useState(() => savedSetupRef.current?.setupAccount ?? '');
  const [setupProposal, setSetupProposal] = useState<ParsedBotSetupProposal | null>(
    () => savedSetupRef.current?.setupProposal ?? null,
  );
  const [pendingSetupTrigger, setPendingSetupTrigger] = useState<ParsedBotSetupProposal['trigger'] | null>(
    () => savedSetupRef.current?.pendingSetupTrigger ?? null,
  );
  const [showSetupInspector, setShowSetupInspector] = useState(
    () => savedSetupRef.current?.showSetupInspector ?? false,
  );
  const [showBotInspector, setShowBotInspector] = useState(false);
  const [showRoomInspector, setShowRoomInspector] = useState(false);

  const hasSetupDraft =
    setupMessages.some((m) => m.id !== 'setup-greeting') ||
    setupBusy ||
    setupProposal !== null ||
    Boolean(setupDraft.name.trim()) ||
    Boolean(setupDraft.systemPrompt.trim());

  useEffect(() => {
    try {
      if (!hasSetupDraft) {
        window.localStorage.removeItem(BOT_SETUP_DRAFT_KEY);
        return;
      }
      const payload: PersistedSetupDraft = {
        setupSessionId,
        setupMessages,
        setupProposal,
        pendingSetupTrigger,
        setupDraft,
        setupDriver,
        setupModel,
        setupAccount,
        showSetupInspector,
      };
      window.localStorage.setItem(BOT_SETUP_DRAFT_KEY, JSON.stringify(payload));
    } catch {
      // ignore storage errors
    }
  }, [
    hasSetupDraft,
    setupSessionId,
    setupMessages,
    setupProposal,
    pendingSetupTrigger,
    setupDraft,
    setupDriver,
    setupModel,
    setupAccount,
    showSetupInspector,
  ]);

  const refreshGlobal = useCallback(async () => {
    const api = botsApi();
    if (!api) return;
    try {
      const [ov, pr, slots, parked, secrets, provs, allowedDrv, usage, botUsage, about] = await Promise.all([
        api.GetBotsOverview?.(),
        api.GetPresenceStatus?.(),
        api.GetPresenceSlots?.(),
        api.ListBotParkedInputs?.(),
        api.ListBotSecrets?.(),
        api.ListProviders?.(false),
        api.GetBotAllowedDrivers?.(),
        api.UsageReport?.(),
        api.GetBotUsageStats?.(),
        api.GetBotAboutMe?.(),
      ]);
      if (ov) setOverview(normalizeBotsOverview(ov));
      if (pr) setPresence(pr);
      if (Array.isArray(slots)) setPresenceSlots(slots);
      if (Array.isArray(parked)) setParkedInputs(parked);
      if (Array.isArray(secrets)) setSecretNames(secrets);
      if (Array.isArray(allowedDrv)) setAllowedDrivers(allowedDrv.map((d) => d.toLowerCase()));
      if (botUsage) setBotUsageStats(botUsage);
      if (typeof about === 'string') setAboutMe(about);
      if (Array.isArray(provs)) {
        const expandModels = (
          list?: Array<{
            id: string;
            label?: string;
            displayName?: string;
            options?: Array<{ id: string; choices?: Array<{ id: string; label?: string }> }>;
          }>,
        ): Array<{ id: string; label: string }> => {
          if (!Array.isArray(list)) return [];
          const out: Array<{ id: string; label: string }> = [];
          for (const m of list) {
            const plannerOpt = Array.isArray(m.options)
              ? m.options.find((o) => o.id === 'plannerModel' && Array.isArray(o.choices) && o.choices.length > 0)
              : undefined;
            if (m.id === 'gemini-pro-orchestrator' && plannerOpt?.choices) {
              for (const choice of plannerOpt.choices) {
                const cid = choice.id === 'carbon' ? 'gemini-pro-orchestrator' : `gemini-pro-orchestrator-${choice.id}`;
                const clabel = choice.label || choice.id;
                out.push({ id: cid, label: `Orchestrator (${clabel})` });
              }
              continue;
            }
            out.push({ id: m.id, label: m.displayName || m.label || m.id });
          }
          return out;
        };
        const mapped = provs.map((p) => {
          const rawProv = p as { displayName?: string };
          return {
            driver: p.driver,
            label: rawProv.displayName || p.label || p.driver,
            availability: p.availability,
            models: expandModels(p.models as Parameters<typeof expandModels>[0]),
            accounts: Array.isArray(p.accounts)
              ? p.accounts.map((acc) => {
                  const rawAcc = acc as { id: string; name: string; models?: Parameters<typeof expandModels>[0] };
                  return {
                    id: rawAcc.id,
                    name: rawAcc.name,
                    models: Array.isArray(rawAcc.models) ? expandModels(rawAcc.models) : undefined,
                  };
                })
              : [],
          };
        });
        setProviders(mapped);
        const ready = mapped.filter((p) => !p.availability || p.availability === 'ready');
        if (ready.length > 0) {
          setSetupDriver((cur) => {
            if (ready.some((p) => p.driver === cur)) return cur;
            setSetupModel('');
            setSetupAccount('');
            return ready[0].driver;
          });
        }
      }
      if (usage?.drivers) setUsageDrivers(usage.drivers);
      if (api.GetBotWindowUsage && ov && Array.isArray(ov.bots) && ov.bots.length > 0) {
        const drvSnapshots = Array.isArray(usage?.drivers) ? usage.drivers : [];
        const seen = new Set<string>();
        const targets: Array<{ driver: string; account: string }> = [];
        for (const b of ov.bots) {
          const drv = (b.driver || '').trim();
          if (!drv) continue;
          const acc = (Array.isArray(b.accountIds) && b.accountIds[0]) || b.account || 'default';
          const key = `${drv.toLowerCase()}\0${acc.toLowerCase()}`;
          if (!seen.has(key)) {
            seen.add(key);
            targets.push({ driver: drv, account: acc });
          }
        }
        const results = await Promise.all(
          targets.map((t) =>
            api
              .GetBotWindowUsage!(
                t.driver,
                t.account,
                resolveFiveHourSinceUnix(drvSnapshots, t.driver, t.account),
              )
              .catch(() => [] as BotWindowUsageModel[]),
          ),
        );
        const byBot: Record<string, number> = {};
        for (const list of results) {
          if (!Array.isArray(list)) continue;
          for (const item of list) {
            if (!item?.botId) continue;
            byBot[item.botId] = (byBot[item.botId] || 0) + (item.tokens || 0);
          }
        }
        setBotWindowUsageByBotId(byBot);
      } else {
        setBotWindowUsageByBotId({});
      }
    } catch {
      // ignore
    }
  }, []);

  const refreshSelected = useCallback(async (botId: string | null) => {
    const api = botsApi();
    if (!api || !botId) {
      setRuns([]);
      setDelegations([]);
      setTriggers([]);
      setMemoryFile('');
      setMemoryEntries([]);
      return;
    }
    try {
      const [r, dels, trigs, mem] = await Promise.all([
        api.ListBotRuns?.(botId, 40),
        api.ListBotDelegations?.(botId, 30),
        api.ListBotTriggers?.(botId),
        api.GetBotMemory?.(botId),
      ]);
      setRuns(Array.isArray(r) ? r : []);
      setDelegations(Array.isArray(dels) ? dels : []);
      setTriggers(Array.isArray(trigs) ? trigs : []);
      setMemoryFile(mem?.memoryFile || '');
      setMemoryEntries(Array.isArray(mem?.entries) ? mem.entries : []);
    } catch {
      // ignore
    }
  }, []);

  const refreshRoomMessages = useCallback(async (roomId: string | null) => {
    const api = botsApi();
    if (!api || !roomId) {
      setRoomMessages([]);
      setRoomRuns([]);
      return;
    }
    try {
      const [msgs, rRuns] = await Promise.all([
        api.ListBotRoomMessages?.(roomId, 100),
        api.ListBotRoomRuns?.(roomId, 20),
      ]);
      setRoomMessages(Array.isArray(msgs) ? msgs : []);
      setRoomRuns(Array.isArray(rRuns) ? rRuns : []);
    } catch {
      // ignore
    }
  }, []);

  const refreshAll = useCallback(() => {
    void refreshGlobal();
    if (selectedBotId) void refreshSelected(selectedBotId);
    if (selectedRoomId) void refreshRoomMessages(selectedRoomId);
  }, [refreshGlobal, refreshSelected, refreshRoomMessages, selectedBotId, selectedRoomId]);

  useEffect(() => {
    void refreshGlobal();
    const offChanged = EventsOn('bots:changed', () => {
      if (!activeRef.current) {
        dirtyWhileHiddenRef.current = true;
        return;
      }
      void refreshGlobal();
      if (selectedBotId) void refreshSelected(selectedBotId);
      if (selectedRoomId) void refreshRoomMessages(selectedRoomId);
    });
    const offRunEv = EventsOn('bots:run_event', (ev: RunEventModel) => {
      if (!ev?.runId) return;
      if (!activeRef.current) {
        dirtyWhileHiddenRef.current = true;
        return;
      }
      setLiveEventsByRun((prev) => {
        const list = prev[ev.runId] || [];
        if (ev.delta && list.length > 0 && list[list.length - 1].kind === ev.kind && list[list.length - 1].delta) {
          const updated = [...list];
          updated[updated.length - 1] = {
            ...updated[updated.length - 1],
            text: (updated[updated.length - 1].text || '') + (ev.text || ''),
            at: ev.at,
          };
          return { ...prev, [ev.runId]: updated };
        }
        return { ...prev, [ev.runId]: [...list.slice(-160), ev] };
      });
    });
    const offSetupEv = EventsOn('bots:setup_event', (ev: BotSetupEvent) => {
      if (!ev?.setupId || ev.setupId !== setupSessionIdRef.current) return;
      if (ev.kind === 'status') {
        setSetupStatus(ev.text || 'Thinking…');
      } else if (ev.kind === 'delta') {
        setSetupStatus('');
        setSetupStreamingText(ev.text || '');
      } else if (ev.kind === 'done' || ev.kind === 'error') {
        setSetupStatus('');
        setSetupStreamingText('');
      }
    });
    const offProviders = EventsOn('providers:changed', () => {
      if (!activeRef.current) {
        dirtyWhileHiddenRef.current = true;
        return;
      }
      void refreshGlobal();
    });
    return () => {
      if (typeof offChanged === 'function') offChanged();
      if (typeof offRunEv === 'function') offRunEv();
      if (typeof offSetupEv === 'function') offSetupEv();
      if (typeof offProviders === 'function') offProviders();
    };
  }, [refreshGlobal, refreshSelected, refreshRoomMessages, selectedBotId, selectedRoomId]);

  useEffect(() => {
    return () => {
      void botsApi()?.StopBotSetupChat?.(setupSessionIdRef.current);
    };
  }, []);

  useEffect(() => {
    if (active && dirtyWhileHiddenRef.current) {
      dirtyWhileHiddenRef.current = false;
      refreshAll();
    }
  }, [active, refreshAll]);

  // Free live event buffers for settled runs so React state stays lean.
  useEffect(() => {
    if (runs.length === 0 && roomRuns.length === 0) return;
    const activeRunIds = new Set(
      [...runs, ...roomRuns]
        .filter((r) => r.status === 'running' || r.status === 'needs_input')
        .map((r) => r.id),
    );
    setLiveEventsByRun((prev) => {
      let changed = false;
      const next: Record<string, RunEventModel[]> = {};
      for (const [id, evs] of Object.entries(prev)) {
        if (activeRunIds.has(id)) {
          next[id] = evs;
        } else {
          changed = true;
        }
      }
      return changed ? next : prev;
    });
  }, [runs, roomRuns]);

  useEffect(() => {
    void refreshSelected(selectedBotId);
  }, [selectedBotId, refreshSelected]);

  useEffect(() => {
    void refreshRoomMessages(selectedRoomId);
  }, [selectedRoomId, refreshRoomMessages]);

  useEffect(() => {
    if (!setupAccount) return;
    const prov = providers.find((p) => p.driver === setupDriver);
    const hasAccount = (prov?.accounts || []).some((a) => a.id === setupAccount);
    if (!hasAccount) {
      setSetupAccount('');
    }
  }, [providers, setupDriver, setupAccount]);

  const selectedBot = useMemo(
    () => overview.bots.find((b) => b.id === selectedBotId) ?? null,
    [overview.bots, selectedBotId],
  );

  const selectedRoom = useMemo(
    () => overview.rooms.find((r) => r.id === selectedRoomId) ?? null,
    [overview.rooms, selectedRoomId],
  );

  useEffect(() => {
    if (selectedRoom && !creatingRoom) {
      setRoomDraft(selectedRoom);
    }
  }, [selectedRoom, creatingRoom]);

  useEffect(() => {
    if (selectedBot && !creating) {
      setDraft(selectedBot);
    }
  }, [selectedBot, creating]);

  useEffect(() => {
    if (!requestedBot?.id) return;
    setCreating(false);
    setCreatingRoom(false);
    setPendingTemplate(null);
    setSelectedRoomId(null);
    setSelectedBotId(requestedBot.id);
    setErrorMsg(null);
  }, [requestedBot?.id, requestedBot?.nonce]);

  const filteredDigest = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return overview.digest;
    return overview.digest.filter(
      (row) => row.botName.toLowerCase().includes(q) || row.lastDid.toLowerCase().includes(q),
    );
  }, [overview.digest, search]);

  const stopActiveSetupSession = useCallback(() => {
    void botsApi()?.StopBotSetupChat?.(setupSessionIdRef.current);
  }, []);

  const resetSetupState = useCallback(
    (keepOpen: boolean) => {
      stopActiveSetupSession();
      restoredSetupHistoryRef.current = false;
      setSetupSessionId(`setup-${Date.now()}`);
      setSetupMessages(keepOpen ? [INITIAL_SETUP_GREETING] : []);
      setSetupStreamingText('');
      setSetupStatus('');
      setSetupBusy(false);
      setSetupProposal(null);
      setPendingSetupTrigger(null);
      setShowSetupInspector(false);
      setPendingTemplate(null);
      setSetupDraft(BOT_TEMPLATES[2].build(defaultProjectPath));
      setErrorMsg(null);
      try {
        window.localStorage.removeItem(BOT_SETUP_DRAFT_KEY);
      } catch {
        // ignore
      }
    },
    [defaultProjectPath, stopActiveSetupSession],
  );

  const handleCreateBot = () => {
    if (hasSetupDraft) {
      if (setupMessages.length === 0) {
        setSetupMessages([INITIAL_SETUP_GREETING]);
      }
      setCreating(true);
      setCreatingRoom(false);
      setSelectedRoomId(null);
      setSelectedBotId(null);
      setErrorMsg(null);
      return;
    }
    resetSetupState(true);
    setCreating(true);
    setCreatingRoom(false);
    setSelectedRoomId(null);
    setSelectedBotId(null);
  };

  const handleSendSetupMessage = async (
    text: string,
    override?: { driver?: string; model?: string; account?: string },
  ) => {
    const api = botsApi();
    if (!api?.BotSetupChatTurn) {
      setErrorMsg('Setup chat backend is unavailable.');
      return;
    }
    const trimmed = text.trim();
    if (!trimmed || setupBusy) return;
    const activeSetupId = setupSessionIdRef.current;
    const useDriver = override?.driver ?? setupDriver;
    const useModel = override?.model ?? setupModel;
    const useAccount = override?.account ?? setupAccount;

    const priorTurns = restoredSetupHistoryRef.current
      ? setupMessages
          .filter((m) => m.id !== 'setup-greeting')
          .map((m) => `${m.role === 'user' ? 'User' : 'Assistant'}: ${m.text}`)
      : [];
    const wireMessage =
      priorTurns.length > 0
        ? `Prior setup conversation (resumed after restart):\n${priorTurns.join('\n')}\n\nLatest user message: ${trimmed}`
        : trimmed;

    setErrorMsg(null);
    setSetupMessages((prev) => [
      ...prev,
      { id: `u-${Date.now()}`, role: 'user', text: trimmed, at: new Date().toISOString() },
    ]);
    setSetupStreamingText('');
    setSetupStatus('Thinking…');
    setSetupBusy(true);

    try {
      const res = await api.BotSetupChatTurn(
        activeSetupId,
        useDriver,
        useModel,
        useAccount,
        defaultProjectPath,
        wireMessage,
      );
      if (setupSessionIdRef.current !== activeSetupId) return;
      restoredSetupHistoryRef.current = false;
      const replyText = (res?.reply || '').trim();
      if (replyText) {
        setSetupMessages((prev) => [
          ...prev,
          { id: `a-${Date.now()}`, role: 'assistant', text: replyText, at: new Date().toISOString() },
        ]);
        const parsed = parseBotSetupConfig(replyText, defaultProjectPath);
        if (parsed) {
          const shouldAttachAccount =
            setupAccount &&
            (!parsed.bot.accountIds || parsed.bot.accountIds.length === 0) &&
            !parsed.bot.account &&
            parsed.bot.driver.toLowerCase() === setupDriver.toLowerCase();
          const hydratedBot = shouldAttachAccount
            ? { ...parsed.bot, accountIds: [setupAccount], account: setupAccount }
            : parsed.bot;
          setSetupProposal({ ...parsed, bot: hydratedBot });
          setSetupDraft(hydratedBot);
          setPendingSetupTrigger(parsed.trigger ?? null);
        }
      }
    } catch (err) {
      if (setupSessionIdRef.current === activeSetupId) {
        setErrorMsg(err instanceof Error ? err.message : String(err));
      }
    } finally {
      if (setupSessionIdRef.current === activeSetupId) {
        setSetupStreamingText('');
        setSetupStatus('');
        setSetupBusy(false);
      }
    }
  };

  const handleToggleAllowedDriver = (driver: string) => {
    const api = botsApi();
    if (!api?.SetBotAllowedDrivers) return;
    const key = driver.toLowerCase();
    const allKeys = providers.map((p) => p.driver.toLowerCase());
    const current = allowedDrivers.length === 0 ? allKeys : allowedDrivers;
    const next = current.includes(key)
      ? current.filter((d) => d !== key)
      : [...current, key];
    // Prevent locking out every single provider accidentally.
    if (next.length === 0) return;
    const payload = next.length >= allKeys.length ? [] : next;
    void api.SetBotAllowedDrivers(payload).then((saved) => {
      if (Array.isArray(saved)) setAllowedDrivers(saved.map((d) => d.toLowerCase()));
    });
  };

  const handleSaveRoom = async () => {
    const api = botsApi();
    if (!api?.SaveBotRoom || !roomDraft.name.trim()) return;
    setSaving(true);
    try {
      const saved = await api.SaveBotRoom(roomDraft);
      setCreatingRoom(false);
      setShowRoomInspector(false);
      setSelectedRoomId(saved.id);
      await refreshGlobal();
      await refreshRoomMessages(saved.id);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleSaveBot = async (override?: ParsedBotSetupProposal) => {
    const api = botsApi();
    if (!api?.SaveBot) return;
    let botToSave = buildBotSavePayload(
      override?.bot ?? (creating ? setupDraft : draft),
      creating ? null : selectedBot,
    );
    if (
      creating &&
      setupAccount &&
      (!botToSave.accountIds || botToSave.accountIds.length === 0) &&
      !botToSave.account &&
      botToSave.driver.toLowerCase() === setupDriver.toLowerCase()
    ) {
      botToSave = {
        ...botToSave,
        accountIds: [setupAccount],
        account: setupAccount,
      };
    }
    const triggerToSave = override?.trigger ?? pendingSetupTrigger ?? pendingTemplate?.defaultTrigger;
    if (!botToSave.name.trim()) {
      setErrorMsg('Give this bot a name.');
      return;
    }
    setSaving(true);
    setErrorMsg(null);
    try {
      const saved = await api.SaveBot(botToSave);
      if (creating && triggerToSave && api.SaveBotTrigger) {
        await api.SaveBotTrigger({
          ...triggerToSave,
          id: '',
          botId: saved.id,
          lastStateHash: '',
        });
      }
      if (creating) {
        resetSetupState(false);
      }
      setCreating(false);
      setSelectedBotId(saved.id);
      await refreshGlobal();
      await refreshSelected(saved.id);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleTriggerRun = async (botId: string, prompt: string, files?: BotFileRef[]): Promise<boolean> => {
    const api = botsApi();
    if (!api?.TriggerBotRun && !api?.TriggerBotRunWithFiles) {
      setErrorMsg('Bot backend is unavailable.');
      return false;
    }
    setErrorMsg(null);
    try {
      let created: BotRunModel | undefined;
      if (files && files.length > 0 && api.TriggerBotRunWithFiles) {
        created = await api.TriggerBotRunWithFiles(botId, prompt, files);
      } else if (api.TriggerBotRun) {
        created = await api.TriggerBotRun(botId, prompt);
      }
      if (created?.id && botId === selectedBotId) {
        setRuns((prev) => (prev.some((r) => r.id === created!.id) ? prev : [created!, ...prev]));
      }
      setPromptInput('');
      await refreshGlobal();
      await refreshSelected(botId);
      return true;
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
      return false;
    }
  };

  const activeDraft = creating ? setupDraft : draft;
  const handleActiveDraftChange: React.Dispatch<React.SetStateAction<BotModel>> = useCallback(
    (next) => {
      if (creating) {
        setSetupDraft(next);
      } else {
        setDraft(next);
      }
    },
    [creating],
  );

  const handleToggleBotEnabled = useCallback(
    async (botId: string, enabled: boolean) => {
      const api = botsApi();
      if (!api?.SetBotEnabled) return;
      try {
        await api.SetBotEnabled(botId, enabled);
        if (selectedBotId === botId) {
          setDraft((prev) => ({ ...prev, enabled }));
        }
        await refreshGlobal();
      } catch (err) {
        setErrorMsg(err instanceof Error ? err.message : String(err));
      }
    },
    [refreshGlobal, selectedBotId],
  );

  const handleSaveAboutMe = useCallback(async (content: string) => {
    const api = botsApi();
    await api?.SaveBotAboutMe?.(content);
    setAboutMe(content);
  }, []);

  const handleToggleGlobalPause = useCallback(async () => {
    const api = botsApi();
    if (!api?.SetBotsGlobalPaused) return;
    try {
      await api.SetBotsGlobalPaused(!overview.globalPaused);
      await refreshGlobal();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    }
  }, [overview.globalPaused, refreshGlobal]);

  const goHome = () => {
    setCreating(false);
    setCreatingRoom(false);
    setShowRoomInspector(false);
    setPendingTemplate(null);
    setSelectedRoomId(null);
    setSelectedBotId(null);
    setErrorMsg(null);
  };

  const openBot = (id: string) => {
    setCreating(false);
    setCreatingRoom(false);
    setPendingTemplate(null);
    setSelectedRoomId(null);
    setSelectedBotId(id);
  };

  const openRoom = (id: string) => {
    setCreating(false);
    setCreatingRoom(false);
    setShowRoomInspector(false);
    setPendingTemplate(null);
    setSelectedBotId(null);
    setSelectedRoomId(id);
  };

  const draftRow = {
    active: hasSetupDraft,
    name: setupDraft.name,
    icon: setupDraft.icon,
    busy: setupBusy,
  };
  const inChat = creating || creatingRoom || Boolean(selectedRoom) || Boolean(selectedBot);
  const wasInChat = useRef<boolean | null>(null);
  const entering = wasInChat.current !== null && wasInChat.current !== inChat;
  useEffect(() => {
    wasInChat.current = inChat;
  }, [inChat]);

  const home = (
      <BotRoster
        bots={overview.bots}
        digest={filteredDigest}
        rooms={overview.rooms}
        globalPaused={overview.globalPaused}
        setupDraft={draftRow}
        search={search}
        onSearchChange={setSearch}
        onToggleGlobalPause={() => void handleToggleGlobalPause()}
        onToggleBotEnabled={(id, enabled) => void handleToggleBotEnabled(id, enabled)}
        onSelectBot={openBot}
        onSelectRoom={openRoom}
        onCreateRoom={() => {
          setCreating(false);
          setSelectedBotId(null);
          setSelectedRoomId(null);
          setCreatingRoom(true);
          setShowRoomInspector(true);
          setRoomDraft({
            id: '',
            name: '',
            description: '',
            memberBotIds: overview.bots.slice(0, 2).map((b) => b.id),
            responderMode: 'auto',
            leadBotId: '',
            instructions: '',
          });
        }}
        onCreateBot={handleCreateBot}
        onOpenApps={onOpenApps}
        onOpenSettings={onOpenSettings}
      />
  );

  return (
    <div className="k-flat flex-1 min-h-0 flex overflow-hidden font-(family-name:--app-font)">
      {inChat && (
        <BotSidebar
          digest={overview.digest}
          rooms={overview.rooms}
          setupDraft={draftRow}
          selected={creating ? 'setup' : (selectedRoom?.id ?? selectedBot?.id ?? '')}
          onBack={goHome}
          onCreateBot={handleCreateBot}
          onSelectBot={openBot}
          onSelectRoom={openRoom}
        />
      )}
      {creatingRoom || selectedRoom ? (
        <BotRoomStage
          key={selectedRoom?.id ?? 'new-room'}
          entering={entering}
          isLight={isLight}
          room={selectedRoom}
          creatingRoom={creatingRoom}
          bots={overview.bots}
          messages={roomMessages}
          roomRuns={roomRuns}
          liveEventsByRun={liveEventsByRun}
          showInspector={creatingRoom || showRoomInspector}
          onToggleInspector={() => setShowRoomInspector((v) => !v)}
          usageReport={usageReport}
          usageError={usageError}
          onUsageOpenChange={onUsageOpenChange}
          errorMsg={errorMsg}
          onDismissError={() => setErrorMsg(null)}
          onSendMessage={async (roomId, text, files) => {
            const api = botsApi();
            if (!api?.PostBotRoomMessage && !api?.PostBotRoomMessageWithFiles) {
              setErrorMsg('Room backend is unavailable.');
              return false;
            }
            setErrorMsg(null);
            try {
              if (files && files.length > 0 && api.PostBotRoomMessageWithFiles) {
                await api.PostBotRoomMessageWithFiles(roomId, text, files);
              } else {
                await api.PostBotRoomMessage?.(roomId, text);
              }
              await refreshRoomMessages(roomId);
              return true;
            } catch (err) {
              setErrorMsg(err instanceof Error ? err.message : String(err));
              return false;
            }
          }}
          onCancelRun={(runId) => void botsApi()?.CancelBotRun?.(runId).then(refreshAll)}
        />
      ) : (
        <BotStage
          key={creating ? 'setup' : (selectedBot?.id ?? 'home')}
          home={home}
          entering={entering}
          isLight={isLight}
          overview={overview}
          selectedBot={selectedBot}
          creating={creating}
          draft={activeDraft}
          providers={providers}
          setupMessages={setupMessages}
          setupStreamingText={setupStreamingText}
          setupStatus={setupStatus}
          setupBusy={setupBusy}
          setupDriver={setupDriver}
          setupModel={setupModel}
          setupAccount={setupAccount}
          setupProposal={setupProposal}
          showSetupInspector={showSetupInspector}
          showBotInspector={showBotInspector}
          saving={saving}
          usageReport={usageReport}
          usageError={usageError}
          onUsageOpenChange={onUsageOpenChange}
          onSetupDriverChange={setSetupDriver}
          onSetupModelChange={setSetupModel}
          onSetupAccountChange={(nextAccount) => {
            setSetupAccount(nextAccount);
            const prov = providers.find((p) => p.driver === setupDriver);
            setSetupModel((cur) => reconcileModelForAccounts(prov, nextAccount ? [nextAccount] : [], cur));
          }}
          onSendSetupMessage={(text, override) => void handleSendSetupMessage(text, override)}
          onToggleSetupInspector={() => setShowSetupInspector((v) => !v)}
          onToggleBotInspector={() => setShowBotInspector((v) => !v)}
          onCreateFromProposal={(proposal) => void handleSaveBot(proposal)}
          onResetSetup={() => resetSetupState(true)}
          runs={runs}
          delegations={delegations}
          parkedInputs={parkedInputs}
          liveEventsByRun={liveEventsByRun}
          promptInput={promptInput}
          errorMsg={errorMsg}
          onDismissError={() => setErrorMsg(null)}
          onPromptInputChange={setPromptInput}
          onSelectBot={(id) => {
            setCreating(false);
            setSelectedBotId(id);
          }}
          onToggleBotEnabled={(id, enabled) => void handleToggleBotEnabled(id, enabled)}
          onToggleGlobalPause={() => void handleToggleGlobalPause()}
          onTriggerRun={(id, prompt, files) => handleTriggerRun(id, prompt, files)}
          onCancelRun={(runId) => void botsApi()?.CancelBotRun?.(runId).then(refreshAll)}
          onStopAllRuns={(botId) => void botsApi()?.StopAllBotRuns?.(botId).then(refreshAll)}
          onResolveParked={(runId, requestId, decision, answers) =>
            void botsApi()?.RespondBotParkedInput?.(runId, requestId, decision, answers).then(refreshAll)
          }
          onAlwaysAllowRule={async (runId, requestId) => {
            await botsApi()?.AddBotApprovalRule?.(runId, requestId);
            refreshAll();
          }}
          onResolveOfflineNeedsInput={(runId, approve) =>
            void botsApi()?.ResolveBotNeedsInput?.(runId, approve, '').then(refreshAll)
          }
          onCancelQuotaResume={(id) => void botsApi()?.CancelQuotaResume?.(id).then(refreshGlobal)}
          onSteerQueuedRun={(runId) => void botsApi()?.SteerQueuedBotRun?.(runId).then(refreshAll)}
          onCompactSession={(botId) => void botsApi()?.CompactBotSession?.(botId).then(refreshAll)}
          onResetSession={(botId) => void botsApi()?.ResetBotSession?.(botId).then(refreshAll)}
          onRefresh={refreshAll}
        />
      )}

      {(creatingRoom ||
        (Boolean(selectedRoom) && showRoomInspector) ||
        (creating && showSetupInspector) ||
        (Boolean(selectedBot) && !creating && showBotInspector)) && (
      <BotInspector
        isLight={isLight}
        creating={creating}
        selectedBot={selectedBot}
        onClose={
          selectedBot && !creating && showBotInspector
            ? () => setShowBotInspector(false)
            : selectedRoom && showRoomInspector
              ? () => setShowRoomInspector(false)
              : undefined
        }
        draft={activeDraft}
        onDraftChange={handleActiveDraftChange}
        allBots={overview.bots}
        selectedRoom={selectedRoom}
        creatingRoom={creatingRoom}
        roomDraft={roomDraft}
        onRoomDraftChange={setRoomDraft}
        onSaveRoom={() => void handleSaveRoom()}
        onDeleteRoom={(id) =>
          void botsApi()
            ?.DeleteBotRoom?.(id)
            .then(() => {
              setSelectedRoomId(null);
              setCreatingRoom(false);
              return refreshGlobal();
            })
        }
        providers={providers}
        allowedDrivers={allowedDrivers}
        onToggleAllowedDriver={handleToggleAllowedDriver}
        globalPaused={overview.globalPaused}
        onToggleGlobalPause={() => void botsApi()?.SetBotsGlobalPaused?.(!overview.globalPaused).then(refreshGlobal)}
        usageDrivers={usageDrivers}
        botUsageStats={botUsageStats}
        botWindowUsageByBotId={botWindowUsageByBotId}
        triggers={triggers}
        memoryFile={memoryFile}
        memoryEntries={memoryEntries}
        secretNames={secretNames}
        presence={presence}
        presenceSlots={presenceSlots}
        saving={saving}
        onSaveBot={() => void handleSaveBot()}
        onRemoveApprovalRule={async (botId, command) => {
          await botsApi()?.RemoveBotApprovalRule?.(botId, command);
          refreshAll();
        }}
        onDeleteBot={(id) =>
          void botsApi()
            ?.DeleteBot?.(id)
            .then(() => {
              setSelectedBotId(null);
              return refreshGlobal();
            })
        }
        aboutMe={aboutMe}
        onSaveAboutMe={handleSaveAboutMe}
        onDuplicateBot={async (botId) => {
          const cloned = await botsApi()?.DuplicateBot?.(botId);
          await refreshGlobal();
          if (cloned?.id) {
            setCreating(false);
            setSelectedRoomId(null);
            setSelectedBotId(cloned.id);
          }
        }}
        onClearBotRuns={async (botId) => {
          await botsApi()?.ClearBotRuns?.(botId);
          refreshAll();
        }}
        roomMessages={roomMessages}
        onRefresh={refreshAll}
      />
      )}
    </div>
  );
};

export default BotsView;
