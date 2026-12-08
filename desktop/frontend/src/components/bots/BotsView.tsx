import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { BotRoster } from './BotRoster';
import { BotStage } from './BotStage';
import { BotInspector } from './BotInspector';
import {
  BOT_TEMPLATES,
  BotMemoryEntryModel,
  BotModel,
  BotRunModel,
  BotTemplate,
  BotTriggerModel,
  BotsOverviewModel,
  ParkedInputModel,
  PresenceSlotModel,
  PresenceStatusModel,
  ProviderOption,
  RunEventModel,
  UsageDriverSnapshot,
  botsApi,
  normalizeBotsOverview,
} from './types';

export interface BotsViewProps {
  isLight: boolean;
  defaultProjectPath?: string;
}

export const BotsView: React.FC<BotsViewProps> = ({ isLight, defaultProjectPath = '' }) => {
  const [overview, setOverview] = useState<BotsOverviewModel>({
    globalPaused: false,
    bots: [],
    digest: [],
    quotaQueue: [],
  });
  const [presence, setPresence] = useState<PresenceStatusModel>({
    enabled: false,
    totalSamples: 0,
    populatedSlots: 0,
    currentScore: 0.5,
  });
  const [presenceSlots, setPresenceSlots] = useState<PresenceSlotModel[]>([]);
  const [providers, setProviders] = useState<ProviderOption[]>([]);
  const [usageDrivers, setUsageDrivers] = useState<UsageDriverSnapshot[]>([]);
  const [parkedInputs, setParkedInputs] = useState<ParkedInputModel[]>([]);
  const [secretNames, setSecretNames] = useState<string[]>([]);

  const [selectedBotId, setSelectedBotId] = useState<string | null>(null);
  const [runs, setRuns] = useState<BotRunModel[]>([]);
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

  const refreshGlobal = useCallback(async () => {
    const api = botsApi();
    if (!api) return;
    try {
      const [ov, pr, slots, parked, secrets, provs, usage] = await Promise.all([
        api.GetBotsOverview?.(),
        api.GetPresenceStatus?.(),
        api.GetPresenceSlots?.(),
        api.ListBotParkedInputs?.(),
        api.ListBotSecrets?.(),
        api.ListProviders?.(false),
        api.UsageReport?.(),
      ]);
      if (ov) setOverview(normalizeBotsOverview(ov));
      if (pr) setPresence(pr);
      if (Array.isArray(slots)) setPresenceSlots(slots);
      if (Array.isArray(parked)) setParkedInputs(parked);
      if (Array.isArray(secrets)) setSecretNames(secrets);
      if (Array.isArray(provs)) {
        setProviders(
          provs.map((p) => ({
            driver: p.driver,
            label: p.label || p.driver,
            models: Array.isArray(p.models) ? p.models : [],
            accounts: Array.isArray(p.accounts) ? p.accounts : [],
          })),
        );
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
      setTriggers([]);
      setMemoryFile('');
      setMemoryEntries([]);
      return;
    }
    try {
      const [r, trigs, mem] = await Promise.all([
        api.ListBotRuns?.(botId, 30),
        api.ListBotTriggers?.(botId),
        api.GetBotMemory?.(botId),
      ]);
      setRuns(Array.isArray(r) ? r : []);
      setTriggers(Array.isArray(trigs) ? trigs : []);
      setMemoryFile(mem?.memoryFile || '');
      setMemoryEntries(Array.isArray(mem?.entries) ? mem.entries : []);
    } catch {
      // ignore
    }
  }, []);

  const refreshAll = useCallback(() => {
    void refreshGlobal();
    if (selectedBotId) void refreshSelected(selectedBotId);
  }, [refreshGlobal, refreshSelected, selectedBotId]);

  useEffect(() => {
    void refreshGlobal();
    const offChanged = EventsOn('bots:changed', () => {
      void refreshGlobal();
      if (selectedBotId) void refreshSelected(selectedBotId);
    });
    const offRunEv = EventsOn('bots:run_event', (ev: RunEventModel) => {
      if (!ev?.runId) return;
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
        return { ...prev, [ev.runId]: [...list.slice(-240), ev] };
      });
    });
    return () => {
      if (typeof offChanged === 'function') offChanged();
      if (typeof offRunEv === 'function') offRunEv();
    };
  }, [refreshGlobal, refreshSelected, selectedBotId]);

  useEffect(() => {
    void refreshSelected(selectedBotId);
  }, [selectedBotId, refreshSelected]);

  const selectedBot = useMemo(
    () => overview.bots.find((b) => b.id === selectedBotId) ?? null,
    [overview.bots, selectedBotId],
  );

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

  const handleCreateFromTemplate = (tpl: BotTemplate) => {
    setCreating(true);
    setPendingTemplate(tpl);
    setSelectedBotId(null);
    setDraft(tpl.build(defaultProjectPath));
    setErrorMsg(null);
  };

  const handleSaveBot = async () => {
    const api = botsApi();
    if (!api?.SaveBot) return;
    if (!draft.name.trim()) {
      setErrorMsg('Give this bot a name.');
      return;
    }
    setSaving(true);
    setErrorMsg(null);
    try {
      const saved = await api.SaveBot(draft);
      if (creating && pendingTemplate?.defaultTrigger && api.SaveBotTrigger) {
        await api.SaveBotTrigger({
          ...pendingTemplate.defaultTrigger,
          id: '',
          botId: saved.id,
          lastStateHash: '',
        });
      }
      setCreating(false);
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
    <div className="flex-1 min-h-0 flex pt-[48px] overflow-hidden font-(family-name:--app-font)">
      <BotRoster
        isLight={isLight}
        digest={filteredDigest}
        totalBots={overview.bots.length}
        globalPaused={overview.globalPaused}
        selectedBotId={selectedBotId}
        creating={creating}
        search={search}
        onSearchChange={setSearch}
        onSelectOverview={() => {
          setCreating(false);
          setPendingTemplate(null);
          setSelectedBotId(null);
        }}
        onSelectBot={(id) => {
          setCreating(false);
          setPendingTemplate(null);
          setSelectedBotId(id);
        }}
        onCreateFromTemplate={handleCreateFromTemplate}
        onToggleGlobalPause={() => void botsApi()?.SetBotsGlobalPaused?.(!overview.globalPaused).then(refreshGlobal)}
      />

      <BotStage
        isLight={isLight}
        overview={overview}
        selectedBot={selectedBot}
        creating={creating}
        runs={runs}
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
        onTriggerRun={(id, prompt) => void handleTriggerRun(id, prompt)}
        onCancelRun={(runId) => void botsApi()?.CancelBotRun?.(runId).then(refreshAll)}
        onResolveParked={(runId, requestId, decision, answers) =>
          void botsApi()?.RespondBotParkedInput?.(runId, requestId, decision, answers).then(refreshAll)
        }
        onResolveOfflineNeedsInput={(runId, approve) =>
          void botsApi()?.ResolveBotNeedsInput?.(runId, approve, '').then(refreshAll)
        }
        onCancelQuotaResume={(id) => void botsApi()?.CancelQuotaResume?.(id).then(refreshGlobal)}
        onRefresh={refreshAll}
      />

      <BotInspector
        isLight={isLight}
        creating={creating}
        selectedBot={selectedBot}
        draft={draft}
        onDraftChange={setDraft}
        providers={providers}
        usageDrivers={usageDrivers}
        triggers={triggers}
        memoryFile={memoryFile}
        memoryEntries={memoryEntries}
        secretNames={secretNames}
        presence={presence}
        presenceSlots={presenceSlots}
        saving={saving}
        onSaveBot={() => void handleSaveBot()}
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
    </div>
  );
};

export default BotsView;
