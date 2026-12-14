import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { BotRoster } from './BotRoster';
import { BotStage, SetupChatMessage } from './BotStage';
import { BotRoomStage } from './BotRoomStage';
import { BotInspector } from './BotInspector';
import {
  BOT_TEMPLATES,
  BotDelegationModel,
  BotMemoryEntryModel,
  BotModel,
  BotRoomMessageModel,
  BotRoomModel,
  BotRunModel,
  BotSetupEvent,
  BotTemplate,
  BotTriggerModel,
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

export interface BotsViewProps {
  isLight: boolean;
  active?: boolean;
  defaultProjectPath?: string;
}

export const BotsView: React.FC<BotsViewProps> = ({ isLight, active = true, defaultProjectPath = '' }) => {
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
  const [parkedInputs, setParkedInputs] = useState<ParkedInputModel[]>([]);
  const [secretNames, setSecretNames] = useState<string[]>([]);

  const [selectedBotId, setSelectedBotId] = useState<string | null>(null);
  const [selectedRoomId, setSelectedRoomId] = useState<string | null>(null);
  const [creatingRoom, setCreatingRoom] = useState(false);
  const [roomDraft, setRoomDraft] = useState<BotRoomModel>({ id: '', name: '', description: '', memberBotIds: [] });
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
  const [draft, setDraft] = useState<BotModel>(() => BOT_TEMPLATES[2].build(defaultProjectPath));
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [setupSessionId, setSetupSessionId] = useState(() => `setup-${Date.now()}`);
  const setupSessionIdRef = React.useRef(setupSessionId);
  setupSessionIdRef.current = setupSessionId;
  const [setupMessages, setSetupMessages] = useState<SetupChatMessage[]>([]);
  const [setupStreamingText, setSetupStreamingText] = useState('');
  const [setupStatus, setSetupStatus] = useState('');
  const [setupBusy, setSetupBusy] = useState(false);
  const [setupDriver, setSetupDriver] = useState('antigravity');
  const [setupModel, setSetupModel] = useState('');
  const [setupAccount, setSetupAccount] = useState('');
  const [setupProposal, setSetupProposal] = useState<ParsedBotSetupProposal | null>(null);
  const [pendingSetupTrigger, setPendingSetupTrigger] = useState<ParsedBotSetupProposal['trigger'] | null>(null);
  const [showSetupInspector, setShowSetupInspector] = useState(false);
  const [showBotInspector, setShowBotInspector] = useState(false);
  const [showRoomInspector, setShowRoomInspector] = useState(false);

  const refreshGlobal = useCallback(async () => {
    const api = botsApi();
    if (!api) return;
    try {
      const [ov, pr, slots, parked, secrets, provs, allowedDrv, usage] = await Promise.all([
        api.GetBotsOverview?.(),
        api.GetPresenceStatus?.(),
        api.GetPresenceSlots?.(),
        api.ListBotParkedInputs?.(),
        api.ListBotSecrets?.(),
        api.ListProviders?.(false),
        api.GetBotAllowedDrivers?.(),
        api.UsageReport?.(),
      ]);
      if (ov) setOverview(normalizeBotsOverview(ov));
      if (pr) setPresence(pr);
      if (Array.isArray(slots)) setPresenceSlots(slots);
      if (Array.isArray(parked)) setParkedInputs(parked);
      if (Array.isArray(secrets)) setSecretNames(secrets);
      if (Array.isArray(allowedDrv)) setAllowedDrivers(allowedDrv.map((d) => d.toLowerCase()));
      if (Array.isArray(provs)) {
        const mapped = provs.map((p) => {
          const rawProv = p as { displayName?: string };
          return {
            driver: p.driver,
            label: rawProv.displayName || p.label || p.driver,
            availability: p.availability,
            models: Array.isArray(p.models)
              ? p.models.map((m) => {
                  const rawModel = m as { displayName?: string };
                  return {
                    id: m.id,
                    label: rawModel.displayName || m.label || m.id,
                  };
                })
              : [],
            accounts: Array.isArray(p.accounts)
              ? p.accounts.map((acc) => {
                  const rawAcc = acc as { id: string; name: string; models?: Array<{ id: string; label?: string; displayName?: string }> };
                  return {
                    id: rawAcc.id,
                    name: rawAcc.name,
                    models: Array.isArray(rawAcc.models)
                      ? rawAcc.models.map((m) => ({
                          id: m.id,
                          label: m.displayName || m.label || m.id,
                        }))
                      : undefined,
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
    return () => {
      if (typeof offChanged === 'function') offChanged();
      if (typeof offRunEv === 'function') offRunEv();
      if (typeof offSetupEv === 'function') offSetupEv();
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

  const handleCreateBot = () => {
    stopActiveSetupSession();
    const nextSetupId = `setup-${Date.now()}`;
    setSetupSessionId(nextSetupId);
    setSetupMessages([
      {
        id: 'setup-greeting',
        role: 'assistant',
        text: "What should this bot do? Describe its goal in a sentence or two, and I'll ask a few quick questions one by one to set it up.",
      },
    ]);
    setSetupStreamingText('');
    setSetupBusy(false);
    setSetupProposal(null);
    setPendingSetupTrigger(null);
    setShowSetupInspector(false);
    setCreating(true);
    setCreatingRoom(false);
    setSelectedRoomId(null);
    setPendingTemplate(null);
    setSelectedBotId(null);
    setDraft(BOT_TEMPLATES[2].build(defaultProjectPath));
    setErrorMsg(null);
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
        trimmed,
      );
      if (setupSessionIdRef.current !== activeSetupId) return;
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
          setDraft(hydratedBot);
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
    let botToSave = override?.bot ?? draft;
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
      stopActiveSetupSession();
      setCreating(false);
      setShowSetupInspector(false);
      setSetupProposal(null);
      setPendingSetupTrigger(null);
      setPendingTemplate(null);
      setSelectedBotId(saved.id);
      await refreshGlobal();
      await refreshSelected(saved.id);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleTriggerRun = async (botId: string, prompt: string) => {
    const api = botsApi();
    if (!api?.TriggerBotRun) return;
    setErrorMsg(null);
    try {
      await api.TriggerBotRun(botId, prompt);
      setPromptInput('');
      await refreshGlobal();
      await refreshSelected(botId);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <div className="flex-1 min-h-0 flex pt-[34px] overflow-hidden font-(family-name:--app-font)">
      <BotRoster
        isLight={isLight}
        digest={filteredDigest}
        rooms={overview.rooms}
        totalBots={overview.bots.length}
        selectedBotId={selectedBotId}
        selectedRoomId={selectedRoomId}
        creating={creating}
        creatingRoom={creatingRoom}
        search={search}
        onSearchChange={setSearch}
        onSelectOverview={() => {
          stopActiveSetupSession();
          setCreating(false);
          setCreatingRoom(false);
          setPendingTemplate(null);
          setSelectedBotId(null);
          setSelectedRoomId(null);
        }}
        onSelectBot={(id) => {
          stopActiveSetupSession();
          setCreating(false);
          setCreatingRoom(false);
          setPendingTemplate(null);
          setSelectedRoomId(null);
          setSelectedBotId(id);
        }}
        onSelectRoom={(id) => {
          stopActiveSetupSession();
          setCreating(false);
          setCreatingRoom(false);
          setShowRoomInspector(false);
          setPendingTemplate(null);
          setSelectedBotId(null);
          setSelectedRoomId(id);
        }}
        onCreateRoom={() => {
          stopActiveSetupSession();
          setCreating(false);
          setSelectedBotId(null);
          setSelectedRoomId(null);
          setCreatingRoom(true);
          setShowRoomInspector(true);
          setRoomDraft({ id: '', name: '', description: '', memberBotIds: overview.bots.slice(0, 2).map((b) => b.id) });
        }}
        onCreateBot={handleCreateBot}
      />

      {creatingRoom || selectedRoom ? (
        <BotRoomStage
          isLight={isLight}
          room={selectedRoom}
          creatingRoom={creatingRoom}
          bots={overview.bots}
          messages={roomMessages}
          roomRuns={roomRuns}
          liveEventsByRun={liveEventsByRun}
          showInspector={creatingRoom || showRoomInspector}
          onToggleInspector={() => setShowRoomInspector((v) => !v)}
          onSendMessage={async (roomId, text) => {
            await botsApi()?.PostBotRoomMessage?.(roomId, text);
            await refreshRoomMessages(roomId);
          }}
          onCancelRun={(runId) => void botsApi()?.CancelBotRun?.(runId).then(refreshAll)}
        />
      ) : (
        <BotStage
          isLight={isLight}
          overview={overview}
          selectedBot={selectedBot}
          creating={creating}
          draft={draft}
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
          onSetupDriverChange={setSetupDriver}
          onSetupModelChange={setSetupModel}
          onSetupAccountChange={setSetupAccount}
          onSendSetupMessage={(text, override) => void handleSendSetupMessage(text, override)}
          onToggleSetupInspector={() => setShowSetupInspector((v) => !v)}
          onToggleBotInspector={() => setShowBotInspector((v) => !v)}
          onCreateFromProposal={(proposal) => void handleSaveBot(proposal)}
          runs={runs}
          delegations={delegations}
          parkedInputs={parkedInputs}
          liveEventsByRun={liveEventsByRun}
          promptInput={promptInput}
          errorMsg={errorMsg}
          onDismissError={() => setErrorMsg(null)}
          onPromptInputChange={setPromptInput}
          onSelectBot={(id) => {
            stopActiveSetupSession();
            setCreating(false);
            setSelectedBotId(id);
          }}
          onTriggerRun={(id, prompt) => void handleTriggerRun(id, prompt)}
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
          onRefresh={refreshAll}
        />
      )}

      {((!creating && !selectedBot && !creatingRoom && !selectedRoom) ||
        creatingRoom ||
        (Boolean(selectedRoom) && showRoomInspector) ||
        (creating && showSetupInspector) ||
        (Boolean(selectedBot) && !creating && showBotInspector)) && (
      <BotInspector
        isLight={isLight}
        creating={creating}
        selectedBot={selectedBot}
        draft={draft}
        onDraftChange={setDraft}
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
        onRefresh={refreshAll}
      />
      )}
    </div>
  );
};

export default BotsView;
