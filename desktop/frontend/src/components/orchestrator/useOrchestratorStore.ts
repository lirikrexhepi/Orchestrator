import { create } from 'zustand';
import { AIModel, CLIProvider, ModelSettings, ThinkingEffort, ThinkingMode } from './types';
import { DEFAULT_MODELS, DEFAULT_PROVIDERS, hasConfigurableOptions, toModel, toProvider } from './orchestratorData';
import { GetAccountModels, ListProviders } from '../../../wailsjs/go/main/App';
import { domain } from '../../../wailsjs/go/models';
import { peerApp } from './peerBindings';
import {
  ChatDefaultsSnapshot,
  EMPTY_CHAT_DEFAULTS,
  pickShownAccount,
  pickSpawnAccount,
  pickStartingProvider,
  planDeferredSettle,
  planDefaultsChange,
  sameChatDefaults,
} from './chatDefaults';

export interface FocusedSession {
  threadId: string;
  providerId: string;
  account: string;
}

interface PendingAccount {
  providerId: string;
  account: string;
}

interface HostProviderCache {
  providers: CLIProvider[];
  models: AIModel[];
  accountModels: Record<string, AIModel[]>;
  fetchedAccountModels: Record<string, boolean>;
  preferredModels: Record<string, string>;
  preferredAccountModels: Record<string, string>;
  preferredAccountEfforts: Record<string, string>;
  selectedProviderId: string;
  selectedModelId: string;
}

interface OrchestratorStore {
  activeHostId: string;
  hostCaches: Record<string, HostProviderCache>;
  providers: CLIProvider[];
  models: AIModel[];
  selectedProviderId: string;
  selectedModelId: string;
  preferredModels: Record<string, string>;
  preferredAccountModels: Record<string, string>;
  preferredAccountEfforts: Record<string, string>;
  modelSettings: Record<string, ModelSettings>;
  messageText: string;
  isModelPickerOpen: boolean;
  isEffortPickerOpen: boolean;
  activeConfiguringModelId: string | null;
  activeConfiguringProviderId: string | null;
  isLoadingProviders: boolean;
  providersError: string | null;
  autoStartAgents: boolean;
  autoApprovePermissions: boolean;
  interfaceSounds: boolean;
  showProjectFavicons: boolean;
  chatsFullscreen: boolean;
  chosenAccounts: Record<string, string>;
  chatDefaults: ChatDefaultsSnapshot;
  deferredDefaults: ChatDefaultsSnapshot | null;
  accountModels: Record<string, AIModel[]>;
  fetchedAccountModels: Record<string, boolean>;
  focusedSession: FocusedSession | null;
  pendingAccounts: Record<string, PendingAccount>;
  isSubagentViewOpen: boolean;

  // Actions
  applyChatDefaults: (next: ChatDefaultsSnapshot) => void;
  selectAccount: (providerId: string, accountId: string, preserveModelId?: string) => void;
  loadAccountModels: (providerId: string, accountId: string) => Promise<AIModel[]>;
  /** Selects the account's pinned default model (loading that account's models first). */
  applyAccountDefault: (providerId: string, accountId: string, preserveModelId?: string) => Promise<void>;
  spawnAccount: (providerId: string, projectPath: string, explicit?: string) => string;
  shownAccount: (providerId: string) => string;
  focusSession: (session: FocusedSession | null) => void;
  pendingAccount: (threadId: string, providerId: string) => string;
  clearPendingAccount: (threadId: string) => void;
  setSubagentViewOpen: (open: boolean) => void;
  setAutoStartAgents: (enabled: boolean) => void;
  setAutoApprovePermissions: (enabled: boolean) => void;
  setInterfaceSounds: (enabled: boolean) => void;
  setShowProjectFavicons: (enabled: boolean) => void;
  setChatsFullscreen: (enabled: boolean) => void;
  loadProviders: (force?: boolean) => Promise<void>;
  setActiveHost: (hostId: string, force?: boolean) => Promise<void>;
  setProviders: (providers: CLIProvider[]) => void;
  setModels: (models: AIModel[]) => void;
  setPreferredModel: (providerId: string, modelId: string) => void;
  setPreferredAccountModel: (providerId: string, accountId: string, modelId: string, effortId?: string) => void;
  addProvider: (provider: CLIProvider) => void;
  addModel: (model: AIModel) => void;
  selectProvider: (providerId: string) => void;
  selectModel: (modelId: string, providerId?: string) => void;
  /** Selects without opening the effort picker, for changes the user did not
   *  make from the picker itself. */
  selectModelSilently: (modelId: string, providerId?: string) => void;
  setModelSettings: (modelId: string, settings: Partial<ModelSettings>, providerId?: string) => void;
  setMessageText: (text: string) => void;
  setModelPickerOpen: (open: boolean) => void;
  setEffortPickerOpen: (open: boolean) => void;
  toggleModelPicker: () => void;
  closeAllPickers: () => void;
  openEffortForModel: (modelId: string, providerId?: string) => void;

  // Selectors / Helpers
  findModel: (modelId: string, providerId?: string, accountId?: string) => AIModel | undefined;
  getSelectedModel: () => AIModel | undefined;
  getSelectedProvider: () => CLIProvider | undefined;
  getConfiguringModel: () => AIModel | undefined;
  getModelsForProvider: (providerId: string, accountId?: string) => AIModel[];
  getCurrentModelSettings: (modelId?: string, providerId?: string) => ModelSettings;
}

const initialSettings: Record<string, ModelSettings> = {};
const inFlightAccountLoads = new Map<string, Promise<AIModel[]>>();
let latestApplyAccountReq = 0;

export const modelSettingsKey = (providerId: string | undefined, modelId: string): string =>
  providerId ? `${providerId}:${modelId}` : modelId;

function defaultModelSettings(model?: AIModel, savedOpts?: Record<string, unknown>): ModelSettings {
  const savedEffortId = typeof savedOpts?.['effort'] === 'string' ? savedOpts['effort'] : '';
  const savedEffortLabel = savedEffortId
    ? model?.options
        ?.find((option) => option.id === 'effort')
        ?.choices?.find((choice) => choice.id === savedEffortId)?.label
    : undefined;
  const extraOpts: Record<string, string | boolean> = {};
  for (const opt of model?.options ?? []) {
    if (opt.id === 'effort' || opt.id === 'thinking') continue;
    if (opt.type === 'boolean') {
      const savedBool = savedOpts?.[opt.id];
      if (typeof savedBool === 'boolean') {
        extraOpts[opt.id] = savedBool;
      } else if (typeof opt.default === 'boolean') {
        extraOpts[opt.id] = opt.default;
      }
      continue;
    }
    const savedVal = typeof savedOpts?.[opt.id] === 'string' ? (savedOpts[opt.id] as string) : '';
    const matched = savedVal
      ? opt.choices?.find((c) => c.id === savedVal || c.label === savedVal)
      : undefined;
    const def = matched ?? opt.choices?.find((c) => c.default) ?? opt.choices?.[0];
    if (def) extraOpts[opt.id] = def.id;
  }
  return {
    effort: savedEffortLabel || model?.defaultEffort || model?.effortLevels?.[0] || 'Medium',
    mode: model?.defaultMode || 'normal',
    ...(Object.keys(extraOpts).length > 0 ? { options: extraOpts } : {}),
  };
}

function legacyPlannerFromModelId(id?: string): string | undefined {
  const lower = (id || '').trim().toLowerCase();
  if (lower === 'gemini-pro-orchestrator-neon') return 'neon';
  if (lower === 'gemini-pro-orchestrator-argon') return 'argon';
  return undefined;
}

function findAccountModelMatch(list: AIModel[], rawTarget: string): AIModel | undefined {
  const target = rawTarget.trim();
  const targetLower = target.toLowerCase();
  const exact = list.find((m) => m.id === target);
  if (exact) return exact;
  const ci = list.find((m) => m.id.toLowerCase() === targetLower || m.name.toLowerCase() === targetLower);
  if (ci) return ci;
  if (targetLower === 'gemini-pro-orchestrator' || targetLower.startsWith('gemini-pro-orchestrator-')) {
    const orch = list.find((m) => m.id === 'gemini-pro-orchestrator');
    if (orch) return orch;
  }
  return list.find(
    (m) =>
      m.id.toLowerCase().includes(targetLower) ||
      targetLower.includes(m.id.toLowerCase()) ||
      m.name.toLowerCase().includes(targetLower) ||
      targetLower.includes(m.name.toLowerCase()),
  );
}

export const useOrchestratorStore = create<OrchestratorStore>((set, get) => ({
  activeHostId: '',
  hostCaches: {},
  providers: DEFAULT_PROVIDERS,
  models: DEFAULT_MODELS,
  selectedProviderId: '',
  selectedModelId: '',
  preferredModels: {},
  preferredAccountModels: {},
  preferredAccountEfforts: {},
  modelSettings: initialSettings,
  messageText: '',
  isModelPickerOpen: false,
  isEffortPickerOpen: false,
  activeConfiguringModelId: null,
  activeConfiguringProviderId: null,
  isLoadingProviders: false,
  providersError: null,
  autoStartAgents:
    typeof window !== 'undefined'
      ? localStorage.getItem('orchestrator_auto_start_agents') === 'true'
      : false,
  autoApprovePermissions:
    typeof window !== 'undefined'
      ? localStorage.getItem('orchestrator_auto_approve_permissions') !== 'false'
      : true,
  interfaceSounds:
    typeof window !== 'undefined'
      ? localStorage.getItem('orchestrator_interface_sounds') !== 'false'
      : true,
  showProjectFavicons:
    typeof window !== 'undefined'
      ? localStorage.getItem('orchestrator_show_project_favicons') === 'true'
      : false,
  chatsFullscreen:
    typeof window !== 'undefined'
      ? localStorage.getItem('orchestrator_chats_fullscreen') === 'true'
      : false,
  chosenAccounts: {},
  chatDefaults: EMPTY_CHAT_DEFAULTS,
  deferredDefaults: null,
  accountModels: {},
  fetchedAccountModels: {},
  focusedSession: null,
  pendingAccounts: {},
  isSubagentViewOpen: false,

  applyChatDefaults: (next) => {
    const state = get();
    const previous = state.chatDefaults;
    if (sameChatDefaults(previous, next)) return;
    const providerId = state.selectedProviderId;
    const focused = Boolean(state.focusedSession);
    const before = providerId ? state.shownAccount(providerId) : '';
    const plan = planDefaultsChange({
      previous,
      next,
      selectedProviderId: providerId,
      providers: state.providers.map((provider) => provider.id),
      focused,
    });
    set({
      chatDefaults: next,
      chosenAccounts: plan.resetChosen ? {} : state.chosenAccounts,
      deferredDefaults: focused ? (state.deferredDefaults ?? previous) : null,
    });
    if (focused) return;
    if (plan.switchProvider) {
      get().selectProvider(plan.switchProvider);
      return;
    }
    if (!providerId) return;
    const after = get().shownAccount(providerId);
    const pool = get().getModelsForProvider(providerId, after);
    const currentValid = Boolean(get().selectedModelId && pool.some((m) => m.id === get().selectedModelId));
    if (after !== before || !currentValid) {
      void get().applyAccountDefault(providerId, after);
    }
  },

  selectAccount: (providerId, accountId, preserveModelId) => {
    const focused = get().focusedSession;
    const nextChosen = { ...get().chosenAccounts, [providerId]: accountId };
    if (!focused) {
      set({ chosenAccounts: nextChosen });
    } else if (focused.providerId === providerId && (focused.account || 'default') === accountId) {
      const nextPending = { ...get().pendingAccounts };
      delete nextPending[focused.threadId];
      set({ chosenAccounts: nextChosen, pendingAccounts: nextPending });
    } else {
      set({
        chosenAccounts: nextChosen,
        pendingAccounts: { ...get().pendingAccounts, [focused.threadId]: { providerId, account: accountId } },
      });
    }
    void get().applyAccountDefault(providerId, accountId, preserveModelId);
  },

  applyAccountDefault: async (providerId, accountId, preserveModelId) => {
    const reqId = ++latestApplyAccountReq;
    const key = `${providerId}:${accountId}`;
    const pick = (list: AIModel[]) => {
      if (preserveModelId) {
        const preserved = findAccountModelMatch(list, preserveModelId);
        if (preserved) return preserved;
      }
      const { preferredAccountModels, preferredModels } = get();
      const ids = [preferredAccountModels[key], preferredModels[providerId]].filter(Boolean);
      for (const id of ids) {
        const match = findAccountModelMatch(list, id);
        if (match) return match;
      }
      return undefined;
    };
    const stillShown = () =>
      reqId === latestApplyAccountReq &&
      get().selectedProviderId === providerId &&
      get().shownAccount(providerId) === accountId;
    const select = (model: AIModel) => {
      set({
        selectedModelId: model.id,
        activeConfiguringModelId: model.id,
        activeConfiguringProviderId: providerId,
      });
      const legacyPlanner = legacyPlannerFromModelId(preserveModelId);
      if (legacyPlanner && model.id === 'gemini-pro-orchestrator') {
        get().setModelSettings(model.id, { options: { plannerModel: legacyPlanner } }, providerId);
      }
      const effortId = get().preferredAccountEfforts[key];
      if (!effortId) return;
      const label = model.options
        ?.find((opt) => opt.id === 'effort')
        ?.choices?.find((choice) => choice.id === effortId)?.label;
      if (label) get().setModelSettings(model.id, { effort: label }, providerId);
    };

    const cachedList = get().accountModels[key];
    const snapshotAccModels = get()
      .providers.find((p) => p.id === providerId)
      ?.accounts?.find((a) => a.id === accountId)?.models;
    const knownList =
      cachedList && cachedList.length > 0
        ? cachedList
        : snapshotAccModels && snapshotAccModels.length > 0
          ? snapshotAccModels
          : get().getModelsForProvider(providerId, accountId);

    if ((!cachedList || cachedList.length === 0) && snapshotAccModels && snapshotAccModels.length > 0) {
      set((state) => ({
        accountModels: { ...state.accountModels, [key]: snapshotAccModels },
        fetchedAccountModels: { ...state.fetchedAccountModels, [key]: true },
      }));
    }

    // Apply right away when the account's list is already known, so the
    // switch does not flash a mismatched account's model.
    if (knownList.length > 0 && stillShown()) {
      const known = pick(knownList);
      if (known) {
        select(known);
      } else {
        const keepCurrent = get().selectedModelId
          ? findAccountModelMatch(knownList, get().selectedModelId)
          : undefined;
        select(keepCurrent ?? knownList[0]);
      }
    }

    // If this account's models are already fetched/cached in memory, don't block or thrash the backend.
    if ((cachedList && cachedList.length > 0) || (snapshotAccModels && snapshotAccModels.length > 0) || get().fetchedAccountModels[key]) {
      return;
    }

    const loaded = await get().loadAccountModels(providerId, accountId);
    if (!stillShown() || loaded.length === 0) return;
    const preferred = pick(loaded);
    if (preserveModelId) {
      const preserved = findAccountModelMatch(loaded, preserveModelId);
      if (preserved) {
        select(preserved);
        return;
      }
    }
    // Account preferred default model must always take precedence over the previously selected model!
    if (preferred) {
      select(preferred);
    } else if (get().selectedModelId && loaded.some((m) => m.id === get().selectedModelId)) {
      const current = loaded.find((m) => m.id === get().selectedModelId);
      if (current) select(current);
    } else if (loaded.length > 0) {
      select(loaded[0]);
    }
  },

  loadAccountModels: async (providerId: string, accountId: string) => {
    const startHost = get().activeHostId;
    const key = `${providerId}:${accountId}`;
    const cached = get().accountModels[key];
    // Remote hosts supply their full model catalog via ListProvidersForHost;
    // never overwrite a remote host's models with the local machine's CLIs.
    if (startHost !== '') {
      return cached ?? [];
    }
    const inflight = inFlightAccountLoads.get(key);
    if (inflight) return inflight;

    const req = (async () => {
      try {
        const raw = await GetAccountModels(providerId, accountId);
        if (get().activeHostId !== startHost) {
          return cached ?? [];
        }
        if (raw && raw.length > 0) {
          const dummySnapshot = { driver: providerId } as domain.ProviderSnapshot;
          const parsed = raw.map((m) => toModel(dummySnapshot, m));
          const uniqueParsed = parsed.filter((m, i, arr) => arr.findIndex((x) => x.id === m.id) === i);
          set((state) => {
            const nextSettings = { ...state.modelSettings };
            for (const m of uniqueParsed) {
              const sKey = modelSettingsKey(providerId, m.id);
              if (!nextSettings[sKey]) {
                nextSettings[sKey] = defaultModelSettings(m);
              }
            }
            return {
              accountModels: { ...state.accountModels, [key]: uniqueParsed },
              fetchedAccountModels: { ...state.fetchedAccountModels, [key]: true },
              modelSettings: nextSettings,
              // Only replace this provider's entries: Antigravity also lists
              // Claude/GPT models, and dropping same-id models from other
              // providers emptied Claude's own list.
              models: [
                ...state.models.filter(
                  (m) => !(m.providerId === providerId && uniqueParsed.some((p) => p.id === m.id)),
                ),
                ...uniqueParsed,
              ],
            };
          });
          return uniqueParsed;
        }
        set((state) => ({
          accountModels: state.accountModels[key] ? state.accountModels : { ...state.accountModels, [key]: [] },
          fetchedAccountModels: { ...state.fetchedAccountModels, [key]: true },
        }));
        return [];
      } catch (err) {
        if (get().activeHostId === startHost) {
          console.warn(`Failed to load models for ${providerId}:${accountId}`, err);
          set((state) => ({
            fetchedAccountModels: { ...state.fetchedAccountModels, [key]: true },
          }));
        }
      }
      return cached ?? [];
    })().finally(() => {
      inFlightAccountLoads.delete(key);
    });
    inFlightAccountLoads.set(key, req);
    return req;
  },

  spawnAccount: (providerId, projectPath, explicit) =>
    pickSpawnAccount({
      explicit,
      chosen: get().chosenAccounts[providerId],
      shown: get().shownAccount(providerId),
      defaultsProject: get().chatDefaults.projectPath,
      spawnProject: projectPath,
    }),

  shownAccount: (providerId) => {
    const { chosenAccounts, chatDefaults, providers, focusedSession, pendingAccounts } = get();
    return pickShownAccount({
      providerId,
      available: (providers.find((p) => p.id === providerId)?.accounts ?? []).map((account) => account.id),
      pending: focusedSession ? pendingAccounts[focusedSession.threadId] : undefined,
      focused: focusedSession,
      chosen: chosenAccounts[providerId],
      defaults: chatDefaults,
    });
  },

  focusSession: (session) => {
    const current = get().focusedSession;
    if (
      current?.threadId === session?.threadId &&
      current?.providerId === session?.providerId &&
      current?.account === session?.account
    ) {
      return;
    }
    set({ focusedSession: session });
    const from = get().deferredDefaults;
    if (session || !current || !from) return;
    set({ deferredDefaults: null });
    const { chatDefaults, providers, selectedProviderId } = get();
    const plan = planDeferredSettle({
      from,
      now: chatDefaults,
      selectedProviderId,
      providers: providers.map((provider) => provider.id),
    });
    if (plan.switchProvider) {
      get().selectProvider(plan.switchProvider);
      return;
    }
    if (!selectedProviderId) return;
    const shown = get().shownAccount(selectedProviderId);
    const pool = get().getModelsForProvider(selectedProviderId, shown);
    const currentValid = Boolean(get().selectedModelId && pool.some((m) => m.id === get().selectedModelId));
    if (plan.reapplyAccount || !currentValid) {
      void get().applyAccountDefault(selectedProviderId, shown);
    }
  },

  pendingAccount: (threadId, providerId) => {
    const pending = get().pendingAccounts[threadId];
    return pending?.providerId === providerId ? pending.account : '';
  },

  clearPendingAccount: (threadId) =>
    set((state) => {
      if (!state.pendingAccounts[threadId]) return state;
      const next = { ...state.pendingAccounts };
      delete next[threadId];
      return { pendingAccounts: next };
    }),

  setSubagentViewOpen: (open) => set({ isSubagentViewOpen: open }),

  setAutoStartAgents: (autoStartAgents: boolean) => {
    if (typeof window !== 'undefined') {
      localStorage.setItem('orchestrator_auto_start_agents', autoStartAgents ? 'true' : 'false');
    }
    set({ autoStartAgents });
  },

  setAutoApprovePermissions: (autoApprovePermissions: boolean) => {
    if (typeof window !== 'undefined') {
      localStorage.setItem('orchestrator_auto_approve_permissions', autoApprovePermissions ? 'true' : 'false');
    }
    set({ autoApprovePermissions });
  },

  setInterfaceSounds: (interfaceSounds: boolean) => {
    if (typeof window !== 'undefined') {
      localStorage.setItem('orchestrator_interface_sounds', interfaceSounds ? 'true' : 'false');
    }
    set({ interfaceSounds });
  },

  setChatsFullscreen: (chatsFullscreen: boolean) => {
    if (typeof window !== 'undefined') {
      localStorage.setItem('orchestrator_chats_fullscreen', chatsFullscreen ? 'true' : 'false');
    }
    set({ chatsFullscreen });
  },

  setShowProjectFavicons: (showProjectFavicons: boolean) => {
    if (typeof window !== 'undefined') {
      localStorage.setItem('orchestrator_show_project_favicons', showProjectFavicons ? 'true' : 'false');
    }
    set({ showProjectFavicons });
  },

  // Discovers installed CLIs and their models. Only ready providers are
  // selectable; the current selection is preserved across refreshes when it
  // still exists.
  loadProviders: async (force = false) => {
    set({ isLoadingProviders: true });
    try {
      const snapshots = await ListProviders(force);
      const ready = snapshots.filter(
        (snapshot) => snapshot.availability === 'ready' && snapshot.settings?.enabled,
      );
      // If no providers are explicitly enabled, default to all ready/detected providers
      const effectiveReady =
        ready.length > 0
          ? ready
          : snapshots.filter((snapshot) => snapshot.availability === 'ready');

      const providers = effectiveReady.map(toProvider);
      const nextAccountModels: Record<string, AIModel[]> = force ? {} : { ...get().accountModels };
      const nextFetchedAccountModels: Record<string, boolean> = force ? {} : { ...get().fetchedAccountModels };
      for (const snapshot of effectiveReady) {
        for (const acc of snapshot.accounts ?? []) {
          if (acc.models && acc.models.length > 0) {
            const accModels = acc.models
              .map((m) => toModel(snapshot, m))
              .filter((m, i, arr) => arr.findIndex((x) => x.id === m.id) === i);
            const accKey = `${snapshot.driver}:${acc.id}`;
            nextAccountModels[accKey] = accModels;
            nextFetchedAccountModels[accKey] = true;
          }
        }
      }

      const combinedModels: AIModel[] = effectiveReady.flatMap((snapshot) =>
        (snapshot.models ?? []).map((model) => toModel(snapshot, model)),
      );
      const seenPair = new Set(combinedModels.map((m) => `${m.providerId}:${m.id}`));
      for (const accList of Object.values(nextAccountModels)) {
        for (const m of accList) {
          const pk = `${m.providerId}:${m.id}`;
          if (!seenPair.has(pk)) {
            seenPair.add(pk);
            combinedModels.push(m);
          }
        }
      }
      const models = combinedModels;

      const settings = { ...get().modelSettings };
      const savedOptsByProviderModel = new Map<string, Record<string, unknown>>();
      for (const snapshot of effectiveReady) {
        const savedModel = snapshot.settings?.model;
        const savedOpts = (snapshot.settings as unknown as { options?: Record<string, unknown> })?.options;
        if (typeof savedModel === 'string' && savedModel !== '' && savedOpts) {
          savedOptsByProviderModel.set(modelSettingsKey(snapshot.driver, savedModel), savedOpts);
          if (savedModel.startsWith('gemini-pro-orchestrator-')) {
            savedOptsByProviderModel.set(modelSettingsKey(snapshot.driver, 'gemini-pro-orchestrator'), savedOpts);
          }
        }
      }
      for (const model of models) {
        const sKey = modelSettingsKey(model.providerId, model.id);
        if (!settings[sKey]) {
          settings[sKey] = defaultModelSettings(model, savedOptsByProviderModel.get(sKey));
        }
      }

      const previousProvider = get().selectedProviderId;
      const previous = get().selectedModelId;
      const prevProviderStillReady = Boolean(
        previousProvider && providers.some((p) => p.id === previousProvider),
      );
      const prevAccountKey = previousProvider
        ? `${previousProvider}:${get().shownAccount(previousProvider)}`
        : '';
      const prevAccountPool = prevAccountKey ? (nextAccountModels[prevAccountKey] ?? []) : [];
      const keep = previousProvider
        ? prevAccountPool.find((m) => m.id === previous) ||
          models.find((m) => m.id === previous && m.providerId === previousProvider) ||
          (prevProviderStillReady
            ? prevAccountPool[0] || models.find((m) => m.providerId === previousProvider)
            : models.find((m) => m.id === previous))
        : models.find((m) => m.id === previous);

      const preferredModels: Record<string, string> = {};
      const preferredAccountModels: Record<string, string> = {};
      const preferredAccountEfforts: Record<string, string> = {};
      for (const snapshot of effectiveReady) {
        if (snapshot.settings?.model) {
          preferredModels[snapshot.driver] = snapshot.settings.model;
        }
        const accDefaults = snapshot.settings?.accountDefaults ?? {};
        for (const [accId, def] of Object.entries(accDefaults)) {
          if (def?.model) {
            preferredAccountModels[`${snapshot.driver}:${accId}`] = def.model;
          }
          const eff = def?.options?.['effort'];
          if (typeof eff === 'string' && eff !== '') {
            preferredAccountEfforts[`${snapshot.driver}:${accId}`] = eff;
          }
        }
      }

      // A model the user pinned in Settings wins the initial choice, strictly scoped to its provider.
      const preferred = effectiveReady
        .map((snapshot) => {
          const id = snapshot.settings?.model;
          if (!id) return undefined;
          return (
            models.find((model) => model.providerId === snapshot.driver && model.id === id) ||
            findAccountModelMatch(
              models.filter((model) => model.providerId === snapshot.driver),
              id,
            )
          );
        })
        .find((model): model is typeof models[number] => !!model);

      const startProvider = keep
        ? keep.providerId
        : pickStartingProvider({
            providers: providers.map((provider) => provider.id),
            defaultDriver: get().chatDefaults.driver,
            pinnedProvider: preferred?.providerId,
          });
      const selected =
        keep ||
        (preferred?.providerId === startProvider ? preferred : undefined) ||
        models.find((model) => model.providerId === startProvider);

      const nextLocalCache: HostProviderCache = {
        providers,
        models,
        accountModels: nextAccountModels,
        fetchedAccountModels: nextFetchedAccountModels,
        preferredModels,
        preferredAccountModels,
        preferredAccountEfforts,
        selectedProviderId: selected?.providerId || startProvider || providers[0]?.id || '',
        selectedModelId: selected?.id || '',
      };
      const onLocal = get().activeHostId === '';
      set((state) => ({
        hostCaches: { ...state.hostCaches, '': nextLocalCache },
        ...(onLocal
          ? {
              providers,
              models,
              accountModels: nextAccountModels,
              fetchedAccountModels: nextFetchedAccountModels,
              preferredModels,
              preferredAccountModels,
              preferredAccountEfforts,
              modelSettings: settings,
              selectedModelId: nextLocalCache.selectedModelId,
              selectedProviderId: nextLocalCache.selectedProviderId,
              isLoadingProviders: false,
              providersError: snapshots.length === 0 ? 'No agent CLIs detected' : null,
            }
          : { isLoadingProviders: false }),
      }));
      // First load or forced refresh: honour the shown account's pinned default
      // and refresh account-scoped models (e.g. Antigravity accounts).
      if (onLocal) {
        const initialProvider = get().selectedProviderId;
        if (initialProvider) {
          const initialAccount = get().shownAccount(initialProvider);
          const preferredId =
            get().preferredAccountModels[`${initialProvider}:${initialAccount}`] ||
            get().preferredModels[initialProvider];
          void get().applyAccountDefault(initialProvider, initialAccount, preferredId || undefined);
        }
      }
    } catch (cause) {
      set({
        isLoadingProviders: false,
        providersError: cause instanceof Error ? cause.message : String(cause),
      });
    }
  },

  setActiveHost: async (hostId, force = false) => {
    const prevHostId = get().activeHostId;
    if (prevHostId !== hostId) {
      const snap = get();
      const prevCache: HostProviderCache = {
        providers: snap.providers,
        models: snap.models,
        accountModels: snap.accountModels,
        fetchedAccountModels: snap.fetchedAccountModels,
        preferredModels: snap.preferredModels,
        preferredAccountModels: snap.preferredAccountModels,
        preferredAccountEfforts: snap.preferredAccountEfforts,
        selectedProviderId: snap.selectedProviderId,
        selectedModelId: snap.selectedModelId,
      };
      set((state) => ({
        activeHostId: hostId,
        hostCaches: { ...state.hostCaches, [prevHostId]: prevCache },
      }));
    }

    if (hostId === '') {
      const cached = get().hostCaches[''];
      if (cached && !force) {
        set({
          providers: cached.providers,
          models: cached.models,
          accountModels: cached.accountModels,
          fetchedAccountModels: cached.fetchedAccountModels,
          preferredModels: cached.preferredModels,
          preferredAccountModels: cached.preferredAccountModels,
          preferredAccountEfforts: cached.preferredAccountEfforts,
          selectedProviderId: cached.selectedProviderId,
          selectedModelId: cached.selectedModelId,
          providersError: cached.providers.length === 0 ? 'No agent CLIs detected' : null,
          isLoadingProviders: false,
        });
      } else {
        await get().loadProviders(force);
      }
      return;
    }

    const existing = get().hostCaches[hostId];
    if (existing && !force) {
      set({
        providers: existing.providers,
        models: existing.models,
        accountModels: existing.accountModels,
        fetchedAccountModels: existing.fetchedAccountModels,
        preferredModels: existing.preferredModels,
        preferredAccountModels: existing.preferredAccountModels,
        preferredAccountEfforts: existing.preferredAccountEfforts,
        selectedProviderId: existing.selectedProviderId,
        selectedModelId: existing.selectedModelId,
        providersError: existing.providers.length === 0 ? 'No providers ready on remote device' : null,
        isLoadingProviders: false,
      });
      return;
    }

    const fn = peerApp().ListProvidersForHost;
    if (!fn) return;
    set({ isLoadingProviders: true, providersError: null });
    try {
      const snapshots = (await fn(hostId, force)) ?? [];
      if (get().activeHostId !== hostId) return;
      const ready = snapshots.filter((s) => s.availability === 'ready' || !s.availability);
      const providers = ready.map(toProvider);
      const nextAccountModels: Record<string, AIModel[]> = {};
      const nextFetched: Record<string, boolean> = {};
      for (const s of ready) {
        for (const acc of s.accounts ?? []) {
          if (acc.models && acc.models.length > 0) {
            const key = `${s.driver}:${acc.id}`;
            nextAccountModels[key] = acc.models
              .map((m) => toModel(s, m))
              .filter((m, i, arr) => arr.findIndex((x) => x.id === m.id) === i);
            nextFetched[key] = true;
          }
        }
      }
      const models: AIModel[] = ready.flatMap((s) => (s.models ?? []).map((m) => toModel(s, m)));
      const seen = new Set(models.map((m) => `${m.providerId}:${m.id}`));
      for (const list of Object.values(nextAccountModels)) {
        for (const m of list) {
          const pk = `${m.providerId}:${m.id}`;
          if (!seen.has(pk)) {
            seen.add(pk);
            models.push(m);
          }
        }
      }
      const nextSettings = { ...get().modelSettings };
      for (const m of models) {
        const sKey = modelSettingsKey(m.providerId, m.id);
        if (!nextSettings[sKey]) nextSettings[sKey] = defaultModelSettings(m);
      }
      const firstProvider = providers[0]?.id || '';
      const firstModel = models.find((m) => m.providerId === firstProvider)?.id || models[0]?.id || '';
      const cache: HostProviderCache = {
        providers,
        models,
        accountModels: nextAccountModels,
        fetchedAccountModels: nextFetched,
        preferredModels: {},
        preferredAccountModels: {},
        preferredAccountEfforts: {},
        selectedProviderId: firstProvider,
        selectedModelId: firstModel,
      };
      set((state) => ({
        hostCaches: { ...state.hostCaches, [hostId]: cache },
        providers,
        models,
        accountModels: nextAccountModels,
        fetchedAccountModels: nextFetched,
        preferredModels: {},
        preferredAccountModels: {},
        preferredAccountEfforts: {},
        modelSettings: nextSettings,
        selectedProviderId: firstProvider,
        selectedModelId: firstModel,
        isLoadingProviders: false,
        providersError: providers.length === 0 ? 'No providers ready on remote device' : null,
      }));
    } catch (cause) {
      if (get().activeHostId !== hostId) return;
      set({
        isLoadingProviders: false,
        providers: [],
        models: [],
        selectedProviderId: '',
        selectedModelId: '',
        providersError: cause instanceof Error ? cause.message : String(cause),
      });
    }
  },

  setProviders: (providers) => set({ providers }),
  setModels: (models) => set({ models }),
  setPreferredModel: (providerId, modelId) =>
    set((state) => ({
      preferredModels: { ...state.preferredModels, [providerId]: modelId },
    })),

  setPreferredAccountModel: (providerId, accountId, modelId, effortId) =>
    set((state) => {
      const key = `${providerId}:${accountId}`;
      return {
        preferredAccountModels: { ...state.preferredAccountModels, [key]: modelId },
        ...(effortId !== undefined
          ? { preferredAccountEfforts: { ...state.preferredAccountEfforts, [key]: effortId } }
          : {}),
      };
    }),

  addProvider: (provider) =>
    set((state) => ({
      providers: [...state.providers.filter((p) => p.id !== provider.id), provider],
    })),

  addModel: (model) =>
    set((state) => {
      const exists = state.models.some((m) => m.id === model.id && m.providerId === model.providerId);
      const sKey = modelSettingsKey(model.providerId, model.id);
      return {
        models: exists
          ? state.models.map((m) => (m.id === model.id && m.providerId === model.providerId ? model : m))
          : [...state.models, model],
        modelSettings: {
          ...state.modelSettings,
          [sKey]: state.modelSettings[sKey] || defaultModelSettings(model),
        },
      };
    }),

  selectProvider: (providerId) => {
    const accountId = get().shownAccount(providerId);
    const providerModels = get().getModelsForProvider(providerId, accountId);
    const preferredId =
      get().preferredAccountModels[`${providerId}:${accountId}`] || get().preferredModels[providerId];
    const preferredModel = preferredId ? findAccountModelMatch(providerModels, preferredId) : undefined;
    const newSelectedModelId = preferredModel?.id || providerModels[0]?.id || '';
    set({
      selectedProviderId: providerId,
      selectedModelId: newSelectedModelId,
      activeConfiguringModelId: newSelectedModelId || null,
      activeConfiguringProviderId: providerId,
      isEffortPickerOpen: false,
    });
    void get().applyAccountDefault(providerId, accountId);
  },

  selectModel: (modelId, providerId) => {
    const targetProvider = providerId || get().selectedProviderId;
    const currentAccount = get().shownAccount(targetProvider);
    const model = get().findModel(modelId, targetProvider, currentAccount);
    if (!model) return;
    const { selectedModelId, selectedProviderId, isEffortPickerOpen } = get();
    const hasOptions = hasConfigurableOptions(model);

    // Toggle effort/options modal: if clicking the active model on the same provider and modal is open, close it
    if (selectedModelId === model.id && selectedProviderId === model.providerId && isEffortPickerOpen) {
      set({ isEffortPickerOpen: false });
    } else {
      set({
        selectedModelId: model.id,
        selectedProviderId: model.providerId,
        activeConfiguringModelId: model.id,
        activeConfiguringProviderId: model.providerId,
        isEffortPickerOpen: hasOptions,
      });
    }
  },

  selectModelSilently: (modelId, providerId) => {
    const targetProvider = providerId || get().selectedProviderId;
    const currentAccount = get().shownAccount(targetProvider);
    const model = get().findModel(modelId, targetProvider, currentAccount);
    if (!model) return;
    set({
      selectedModelId: model.id,
      selectedProviderId: model.providerId,
      activeConfiguringModelId: model.id,
      activeConfiguringProviderId: model.providerId,
    });
  },

  openEffortForModel: (modelId, providerId) => {
    const targetProvider = providerId || get().selectedProviderId;
    const model = get().findModel(modelId, targetProvider);
    if (!hasConfigurableOptions(model)) return;
    set({
      activeConfiguringModelId: model!.id,
      activeConfiguringProviderId: model!.providerId,
      isEffortPickerOpen: true,
    });
  },

  setModelSettings: (modelId, newSettings, providerId) => {
    const resolvedProvider =
      providerId || get().findModel(modelId, get().selectedProviderId)?.providerId || get().selectedProviderId;
    const sKey = modelSettingsKey(resolvedProvider, modelId);
    set((state) => {
      const prev = state.modelSettings[sKey] || state.modelSettings[modelId] || { effort: 'Medium', mode: 'normal' };
      const mergedOptions =
        prev.options || newSettings.options
          ? { ...(prev.options ?? {}), ...(newSettings.options ?? {}) }
          : undefined;
      return {
        modelSettings: {
          ...state.modelSettings,
          [sKey]: {
            ...prev,
            ...newSettings,
            ...(mergedOptions ? { options: mergedOptions } : {}),
          },
        },
      };
    });
  },

  setMessageText: (messageText) => set({ messageText }),

  setModelPickerOpen: (isModelPickerOpen) =>
    set((state) => ({
      isModelPickerOpen,
      isEffortPickerOpen: isModelPickerOpen ? state.isEffortPickerOpen : false,
    })),

  setEffortPickerOpen: (isEffortPickerOpen) => {
    if (isEffortPickerOpen) {
      const activeId = get().activeConfiguringModelId || get().selectedModelId;
      const activeProvider = get().activeConfiguringProviderId || get().selectedProviderId;
      const model = activeId ? get().findModel(activeId, activeProvider) : undefined;
      if (!hasConfigurableOptions(model)) {
        set({ isEffortPickerOpen: false });
        return;
      }
    }
    set({ isEffortPickerOpen });
  },

  toggleModelPicker: () =>
    set((state) => {
      const nextOpen = !state.isModelPickerOpen;
      return {
        isModelPickerOpen: nextOpen,
        isEffortPickerOpen: false,
        activeConfiguringModelId: nextOpen ? state.selectedModelId : null,
        activeConfiguringProviderId: nextOpen ? state.selectedProviderId : null,
      };
    }),

  closeAllPickers: () =>
    set({
      isModelPickerOpen: false,
      isEffortPickerOpen: false,
    }),

  findModel: (modelId, providerId, accountId) => {
    if (!modelId) return undefined;
    const { models, selectedProviderId, shownAccount, getModelsForProvider, fetchedAccountModels } = get();
    const matchIn = (list: AIModel[]) =>
      list.find((m) => m.id === modelId) ||
      (modelId.toLowerCase().startsWith('gemini-pro-orchestrator-')
        ? list.find((m) => m.id === 'gemini-pro-orchestrator')
        : undefined);

    if (providerId) {
      const acct = accountId || shownAccount(providerId);
      const acctModels = getModelsForProvider(providerId, acct);
      const inAcct = matchIn(acctModels);
      if (inAcct) return inAcct;
      // Strict per-account/per-provider isolation: never leak across providers, and never
      // fall back to default Antigravity models when a non-default account's catalog was loaded.
      if (providerId === 'antigravity' && acct !== 'default' && fetchedAccountModels[`${providerId}:${acct}`]) {
        return undefined;
      }
      return matchIn(models.filter((m) => m.providerId === providerId));
    }

    if (selectedProviderId) {
      const acct = accountId || shownAccount(selectedProviderId);
      const acctModels = getModelsForProvider(selectedProviderId, acct);
      const inAcct = matchIn(acctModels);
      if (inAcct) return inAcct;
      if (!(selectedProviderId === 'antigravity' && acct !== 'default')) {
        const inSelected = matchIn(models.filter((m) => m.providerId === selectedProviderId));
        if (inSelected) return inSelected;
      }
    }
    return matchIn(models);
  },

  getSelectedModel: () => {
    const { models, selectedModelId, selectedProviderId, shownAccount, getModelsForProvider } = get();
    if (selectedProviderId) {
      const effectiveAccount = shownAccount(selectedProviderId);
      const accountSpecific = getModelsForProvider(selectedProviderId, effectiveAccount);
      const matched = accountSpecific.find((m) => m.id === selectedModelId);
      if (matched) return matched;
      if (accountSpecific.length > 0) return accountSpecific[0];
      if (selectedProviderId === 'antigravity' && effectiveAccount !== 'default') {
        return undefined;
      }
      return (
        models.find((m) => m.id === selectedModelId && m.providerId === selectedProviderId) ||
        models.find((m) => m.providerId === selectedProviderId)
      );
    }
    return models.find((m) => m.id === selectedModelId) || models[0];
  },

  getSelectedProvider: () => {
    const { providers, selectedProviderId } = get();
    return providers.find((p) => p.id === selectedProviderId) || providers[0];
  },

  getConfiguringModel: () => {
    const {
      activeConfiguringModelId,
      activeConfiguringProviderId,
      selectedModelId,
      selectedProviderId,
      findModel,
      getSelectedModel,
    } = get();
    const id = activeConfiguringModelId || selectedModelId;
    const provider = activeConfiguringProviderId || selectedProviderId;
    return (id ? findModel(id, provider) : undefined) || getSelectedModel();
  },

  getModelsForProvider: (providerId, accountId) => {
    const { providers, models, shownAccount, accountModels } = get();
    const effectiveAccount = accountId || shownAccount(providerId);
    const key = `${providerId}:${effectiveAccount}`;
    let list: AIModel[] = [];
    if (accountModels[key] !== undefined) {
      list = accountModels[key];
    } else {
      const provider = providers.find((p) => p.id === providerId);
      const account = provider?.accounts?.find((a) => a.id === effectiveAccount);
      if (account?.models && account.models.length > 0) {
        list = account.models;
      } else if (providerId === 'antigravity' && effectiveAccount !== 'default') {
        // Strict account isolation: do not mirror the default account's models into another account.
        list = [];
      } else {
        list = models.filter((m) => m.providerId === providerId);
      }
    }
    return list.filter((m, i, arr) => arr.findIndex((x) => x.id === m.id) === i);
  },

  getCurrentModelSettings: (modelId, providerId) => {
    const id = modelId || get().selectedModelId;
    const targetProvider = providerId || get().selectedProviderId;
    const model = id ? get().findModel(id, targetProvider) : undefined;
    const resolvedProvider = providerId || model?.providerId || targetProvider;
    const sKey = modelSettingsKey(resolvedProvider, id);
    const existing = get().modelSettings[sKey] || (!providerId ? get().modelSettings[id] : undefined);
    if (existing) {
      const defaults = defaultModelSettings(model);
      if (defaults.options && !existing.options) {
        return { ...existing, options: defaults.options };
      }
      return existing;
    }
    return defaultModelSettings(model);
  },
}));
