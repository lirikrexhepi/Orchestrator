import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Bot as BotIcon,
  Check,
  Folder,
  Pause,
  Play,
  Plus,
  Search,
  Send,
  Square,
  Trash2,
  X,
} from 'lucide-react';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { ScrollArea } from '../common/ScrollArea';
import { openArtifact } from '../overlay/artifactStore';

export interface BotSchedulePolicy {
  smartIdle: boolean;
  onBoot: boolean;
  onQuotaReset: boolean;
  intervalMinutes: number;
  quotaReservePct: number;
  useItOrLoseItMins: number;
  yieldToInteractive: boolean;
}

export interface BotModel {
  id: string;
  name: string;
  description: string;
  icon: string;
  systemPrompt: string;
  kind: 'repo' | 'workspace' | 'general';
  cwd: string;
  driver: string;
  account: string;
  model: string;
  fallbackDriver: string;
  fallbackModel: string;
  mcpServers: string[];
  approvalMode: 'review' | 'auto';
  schedule: BotSchedulePolicy;
  maxTurnsPerRun: number;
  maxRunsPerHour: number;
  maxConsecutiveFails: number;
  consecutiveFails: number;
  enabled: boolean;
}

export interface BotRunModel {
  id: string;
  botId: string;
  origin: string;
  status: string;
  outcome: string;
  threadId: string;
  worktreePath: string;
  branchName: string;
  resumeAt?: string;
  promptSnapshot: string;
  summary: string;
  needsInputMsg: string;
  artifacts?: string[];
  turnCount: number;
  tokensUsed: number;
  errorText: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
}

export interface BotDigestRow {
  botId: string;
  botName: string;
  botIcon: string;
  enabled: boolean;
  status: string;
  lastDid: string;
  needsYou: string;
  lastRunAt?: string;
  activeRunId?: string;
}

export interface QuotaResumeItem {
  id: string;
  targetKind: string;
  targetId: string;
  driver: string;
  account: string;
  resumeAt: string;
  prompt: string;
  status: string;
}

export interface BotsOverviewModel {
  globalPaused: boolean;
  bots: BotModel[];
  digest: BotDigestRow[];
  quotaQueue: QuotaResumeItem[];
}

export interface PresenceStatusModel {
  enabled: boolean;
  totalSamples: number;
  populatedSlots: number;
  currentScore: number;
}

interface BotsBindings {
  GetBotsOverview?: () => Promise<BotsOverviewModel>;
  SaveBot?: (bot: BotModel) => Promise<BotModel>;
  DeleteBot?: (id: string) => Promise<void>;
  SetBotEnabled?: (id: string, enabled: boolean) => Promise<BotModel>;
  SetBotsGlobalPaused?: (paused: boolean) => Promise<boolean>;
  TriggerBotRun?: (botId: string, prompt: string) => Promise<BotRunModel>;
  CancelBotRun?: (runId: string) => Promise<void>;
  ResolveBotNeedsInput?: (runId: string, approve: boolean, note: string) => Promise<BotRunModel>;
  ListBotRuns?: (botId: string, limit: number) => Promise<BotRunModel[]>;
  GetBotMemory?: (botId: string) => Promise<{ memoryFile: string }>;
  CancelQuotaResume?: (id: string) => Promise<void>;
  GetPresenceStatus?: () => Promise<PresenceStatusModel>;
  SetPresenceEnabled?: (enabled: boolean) => Promise<PresenceStatusModel>;
  WipePresenceData?: () => Promise<PresenceStatusModel>;
  OpenDirectoryDialog?: () => Promise<string>;
}

function botsApi(): BotsBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: BotsBindings } } })?.go?.main?.App;
}

const DEFAULT_SCHEDULE: BotSchedulePolicy = {
  smartIdle: true,
  onBoot: false,
  onQuotaReset: true,
  intervalMinutes: 0,
  quotaReservePct: 25,
  useItOrLoseItMins: 90,
  yieldToInteractive: true,
};

function newDraftBot(defaultCwd: string): BotModel {
  return {
    id: '',
    name: '',
    description: '',
    icon: 'bot',
    systemPrompt: '',
    kind: defaultCwd ? 'repo' : 'general',
    cwd: defaultCwd,
    driver: 'antigravity',
    account: '',
    model: '',
    fallbackDriver: '',
    fallbackModel: '',
    mcpServers: [],
    approvalMode: 'review',
    schedule: { ...DEFAULT_SCHEDULE },
    maxTurnsPerRun: 25,
    maxRunsPerHour: 6,
    maxConsecutiveFails: 3,
    consecutiveFails: 0,
    enabled: true,
  };
}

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
  const [selectedBotId, setSelectedBotId] = useState<string | null>(null);
  const [runs, setRuns] = useState<BotRunModel[]>([]);
  const [memoryText, setMemoryText] = useState('');
  const [search, setSearch] = useState('');
  const [inspectorTab, setInspectorTab] = useState<'details' | 'workspace' | 'schedule'>('details');
  const [promptInput, setPromptInput] = useState('');
  const [creating, setCreating] = useState(false);
  const [draft, setDraft] = useState<BotModel>(() => newDraftBot(defaultProjectPath));
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    const api = botsApi();
    if (!api) return;
    try {
      const [ov, pr] = await Promise.all([
        api.GetBotsOverview?.(),
        api.GetPresenceStatus?.(),
      ]);
      if (ov) setOverview(ov);
      if (pr) setPresence(pr);
    } catch {
      // ignore
    }
  }, []);

  const refreshRuns = useCallback(async (botId: string | null) => {
    const api = botsApi();
    if (!api || !botId) {
      setRuns([]);
      setMemoryText('');
      return;
    }
    try {
      const [r, mem] = await Promise.all([
        api.ListBotRuns?.(botId, 30),
        api.GetBotMemory?.(botId),
      ]);
      setRuns(Array.isArray(r) ? r : []);
      setMemoryText(mem?.memoryFile || '');
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void refresh();
    const off = EventsOn('bots:changed', () => {
      void refresh();
      if (selectedBotId) void refreshRuns(selectedBotId);
    });
    return () => {
      if (typeof off === 'function') off();
    };
  }, [refresh, refreshRuns, selectedBotId]);

  useEffect(() => {
    void refreshRuns(selectedBotId);
  }, [selectedBotId, refreshRuns]);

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

  const handleSave = async () => {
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
      setCreating(false);
      setSelectedBotId(saved.id);
      await refresh();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleTrigger = async (botId: string, customPrompt: string) => {
    const api = botsApi();
    if (!api?.TriggerBotRun) return;
    setErrorMsg(null);
    try {
      await api.TriggerBotRun(botId, customPrompt);
      setPromptInput('');
      await refresh();
      await refreshRuns(botId);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    }
  };

  const handleBrowseCwd = async () => {
    const api = botsApi();
    if (!api?.OpenDirectoryDialog) return;
    try {
      const picked = await api.OpenDirectoryDialog();
      if (picked) setDraft((d) => ({ ...d, cwd: picked }));
    } catch {
      // ignore
    }
  };

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const panelBg = isLight ? 'bg-[#f4f4f7]/70' : 'bg-[#0b0b0e]/75';
  const inputBg = isLight ? 'bg-black/[0.04] text-black' : 'bg-white/[0.04] text-white/90';

  const activeBotForInspector = creating ? draft : selectedBot;

  return (
    <div className="flex-1 min-h-0 flex pt-[48px] overflow-hidden font-(family-name:--app-font)">
      {/* Left Column: Bot Roster */}
      <aside className={`w-[244px] shrink-0 h-full flex flex-col border-r ${hairline} ${panelBg}`}>
        <div className="px-3.5 pt-3 pb-2.5 flex items-center gap-2">
          <div className={`flex-1 h-[30px] rounded-[9px] px-2.5 flex items-center gap-2 ${inputBg}`}>
            <Search size={13} className={muted} />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search bots"
              className="w-full bg-transparent outline-none text-[12px] placeholder:text-white/30"
            />
          </div>
          <button
            type="button"
            onClick={() => {
              setCreating(true);
              setSelectedBotId(null);
              setDraft(newDraftBot(defaultProjectPath));
              setInspectorTab('details');
            }}
            title="New bot"
            className={`w-[30px] h-[30px] rounded-[9px] flex items-center justify-center cursor-pointer transition-colors ${
              isLight ? 'text-black/70 hover:bg-black/[0.06]' : 'text-white/70 hover:text-white hover:bg-white/[0.07]'
            }`}
          >
            <Plus size={15} />
          </button>
        </div>

        <ScrollArea className="flex-1 min-h-0 px-2 pb-2">
          <button
            type="button"
            onClick={() => {
              setCreating(false);
              setSelectedBotId(null);
            }}
            className={`w-full px-2.5 py-2 rounded-[10px] flex items-center gap-2.5 text-left transition-colors cursor-pointer mb-1 ${
              !selectedBotId && !creating
                ? isLight
                  ? 'bg-black/[0.07] text-black'
                  : 'bg-white/[0.07] text-white'
                : isLight
                  ? 'text-black/60 hover:bg-black/[0.04]'
                  : 'text-white/55 hover:bg-white/[0.04]'
            }`}
          >
            <BotIcon size={15} className="shrink-0 opacity-75" />
            <div className="min-w-0 flex-1">
              <div className="text-[12.5px] font-medium truncate">Overview</div>
              <div className={`text-[11px] truncate ${muted}`}>
                {overview.bots.length} {overview.bots.length === 1 ? 'bot' : 'bots'}
              </div>
            </div>
          </button>

          {filteredDigest.map((row) => {
            const active = selectedBotId === row.botId && !creating;
            return (
              <button
                key={row.botId}
                type="button"
                onClick={() => {
                  setCreating(false);
                  setSelectedBotId(row.botId);
                }}
                className={`w-full px-2.5 py-2 rounded-[10px] flex items-center gap-2.5 text-left transition-colors cursor-pointer mb-0.5 ${
                  active
                    ? isLight
                      ? 'bg-black/[0.07] text-black'
                      : 'bg-white/[0.07] text-white'
                    : isLight
                      ? 'text-black/70 hover:bg-black/[0.04]'
                      : 'text-white/70 hover:bg-white/[0.04]'
                }`}
              >
                <div
                  className={`w-[26px] h-[26px] rounded-[8px] shrink-0 flex items-center justify-center text-[11px] font-medium ${
                    isLight ? 'bg-black/[0.06] text-black/75' : 'bg-white/[0.07] text-white/80'
                  }`}
                >
                  {row.botName.slice(0, 2).toUpperCase()}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[12.5px] font-medium truncate">{row.botName}</span>
                    <span
                      className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                        row.status === 'running'
                          ? 'bg-white animate-pulse'
                          : row.status === 'needs_input'
                            ? 'bg-white/75'
                            : row.enabled
                              ? 'bg-white/25'
                              : 'bg-white/10'
                      }`}
                    />
                  </div>
                  <div className={`text-[11px] truncate ${muted}`}>{row.lastDid}</div>
                </div>
              </button>
            );
          })}
        </ScrollArea>

        {/* Master Pause Footer */}
        <div className={`px-3.5 py-2.5 border-t ${hairline} flex items-center justify-between text-[11.5px]`}>
          <span className={subtle}>{overview.globalPaused ? 'All bots paused' : 'Bots active'}</span>
          <button
            type="button"
            onClick={() => void botsApi()?.SetBotsGlobalPaused?.(!overview.globalPaused).then(refresh)}
            className={`flex items-center gap-1 cursor-pointer transition-colors ${
              isLight ? 'text-black/65 hover:text-black' : 'text-white/55 hover:text-white'
            }`}
          >
            {overview.globalPaused ? <Play size={12} /> : <Pause size={12} />}
            <span>{overview.globalPaused ? 'Resume' : 'Pause'}</span>
          </button>
        </div>
      </aside>

      {/* Center Column: Minimal Digest / Selected Bot Feed */}
      <main className="flex-1 min-w-0 h-full flex flex-col relative">
        <ScrollArea className="flex-1 min-h-0">
          <div className="max-w-[700px] mx-auto px-7 py-6 space-y-6">
            {errorMsg && (
              <div className="flex items-center justify-between gap-2 text-[12px] text-white/80 bg-white/[0.06] px-3 py-2 rounded-[10px]">
                <span>{errorMsg}</span>
                <button type="button" onClick={() => setErrorMsg(null)} className="cursor-pointer opacity-60 hover:opacity-100">
                  <X size={13} />
                </button>
              </div>
            )}

            {!selectedBot && !creating ? (
              <>
                {/* Minimal Digest Table (DuskBot-inspired, monochromatic) */}
                <div>
                  <div className={`grid grid-cols-[140px_1fr_130px] gap-4 pb-2 text-[11.5px] ${muted}`}>
                    <span>Bot</span>
                    <span>Did</span>
                    <span>Needs you</span>
                  </div>
                  <div className={`divide-y ${isLight ? 'divide-black/[0.05]' : 'divide-white/[0.05]'}`}>
                    {overview.digest.length === 0 ? (
                      <div className={`py-10 text-[12.5px] ${muted}`}>
                        No bots yet. Click <span className={fg}>+</span> on the left to create your first proactive bot.
                      </div>
                    ) : (
                      overview.digest.map((row) => (
                        <button
                          key={row.botId}
                          type="button"
                          onClick={() => setSelectedBotId(row.botId)}
                          className={`w-full grid grid-cols-[140px_1fr_130px] gap-4 py-2.5 text-left text-[12.5px] transition-colors cursor-pointer ${
                            isLight ? 'hover:bg-black/[0.03]' : 'hover:bg-white/[0.03]'
                          }`}
                        >
                          <span className={`font-medium truncate ${fg}`}>{row.botName}</span>
                          <span className={`truncate ${subtle}`}>{row.lastDid}</span>
                          <span className={`truncate ${row.needsYou !== 'No' ? fg : muted}`}>{row.needsYou}</span>
                        </button>
                      ))
                    )}
                  </div>
                </div>

                {/* Quota-Reset Auto-Resume Queue */}
                {overview.quotaQueue.length > 0 && (
                  <div className="pt-2">
                    <div className={`text-[11.5px] mb-2 ${muted}`}>Scheduled to resume at quota reset</div>
                    <div className="space-y-1.5">
                      {overview.quotaQueue.map((item) => (
                        <div
                          key={item.id}
                          className={`flex items-center justify-between gap-3 py-2 px-3 rounded-[10px] text-[12px] ${
                            isLight ? 'bg-black/[0.03]' : 'bg-white/[0.03]'
                          }`}
                        >
                          <span className={`truncate ${fg}`}>
                            {item.driver} · {item.targetKind === 'interactive_thread' ? 'Chat thread' : 'Bot run'}
                          </span>
                          <div className="flex items-center gap-3 shrink-0">
                            <span className={`tabular-nums ${muted}`}>
                              {new Date(item.resumeAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                            </span>
                            <button
                              type="button"
                              onClick={() => void botsApi()?.CancelQuotaResume?.(item.id).then(refresh)}
                              className={`cursor-pointer ${muted} hover:text-white`}
                            >
                              <X size={13} />
                            </button>
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </>
            ) : creating ? (
              <div className="py-12 text-center">
                <div className={`text-[14px] font-medium ${fg}`}>New Bot</div>
                <div className={`text-[12px] mt-1 ${muted}`}>
                  Configure its name, job, workspace, and schedule on the right.
                </div>
              </div>
            ) : (
              selectedBot && (
                <>
                  <div className="flex items-center justify-between">
                    <div>
                      <div className={`text-[15px] font-medium ${fg}`}>{selectedBot.name}</div>
                      <div className={`text-[12px] mt-0.5 ${muted}`}>
                        {selectedBot.description || selectedBot.systemPrompt.slice(0, 90) || 'Proactive bot'}
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => void handleTrigger(selectedBot.id, '')}
                      className={`h-[28px] px-3 rounded-[8px] flex items-center gap-1.5 text-[12px] font-medium cursor-pointer transition-colors ${
                        isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                      }`}
                    >
                      <Play size={12} />
                      <span>Run now</span>
                    </button>
                  </div>

                  {/* Run Timeline */}
                  <div className="space-y-3">
                    {runs.length === 0 ? (
                      <div className={`py-8 text-[12.5px] ${muted}`}>No runs yet. Trigger it above or send an instruction below.</div>
                    ) : (
                      runs.map((run) => (
                        <div
                          key={run.id}
                          className={`p-3.5 rounded-[12px] space-y-2 ${
                            isLight ? 'bg-black/[0.035]' : 'bg-white/[0.035]'
                          }`}
                        >
                          <div className="flex items-center justify-between gap-2 text-[11.5px]">
                            <span className={`font-medium ${fg}`}>
                              {run.status === 'running'
                                ? 'Running…'
                                : run.status === 'waiting_quota'
                                  ? 'Waiting quota reset'
                                  : run.status === 'needs_input'
                                    ? 'Needs your approval'
                                    : run.status}
                            </span>
                            <div className="flex items-center gap-2">
                              {run.branchName && (
                                <span className={`font-mono text-[10.5px] ${muted}`}>{run.branchName}</span>
                              )}
                              <span className={muted}>
                                {new Date(run.createdAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                              </span>
                              {run.status === 'running' && (
                                <button
                                  type="button"
                                  onClick={() => void botsApi()?.CancelBotRun?.(run.id).then(() => refreshRuns(selectedBot.id))}
                                  className="cursor-pointer text-white/50 hover:text-white"
                                  title="Stop run"
                                >
                                  <Square size={11} />
                                </button>
                              )}
                            </div>
                          </div>

                          {(run.summary || run.errorText) && (
                            <div className={`text-[12.5px] leading-relaxed ${subtle}`}>
                              {run.summary || run.errorText}
                            </div>
                          )}

                          {run.artifacts && run.artifacts.length > 0 && (
                            <div className="flex flex-wrap gap-2 pt-1">
                              {run.artifacts.map((art) => (
                                <button
                                  key={art}
                                  type="button"
                                  onClick={() => openArtifact({ path: art })}
                                  className={`text-[11.5px] underline underline-offset-2 cursor-pointer ${fg}`}
                                >
                                  {art.split(/[/\\]/).pop()}
                                </button>
                              ))}
                            </div>
                          )}

                          {run.status === 'needs_input' && (
                            <div className="pt-1 flex items-center gap-2">
                              <button
                                type="button"
                                onClick={() =>
                                  void botsApi()
                                    ?.ResolveBotNeedsInput?.(run.id, true, '')
                                    .then(() => refreshRuns(selectedBot.id))
                                }
                                className={`h-[26px] px-3 rounded-[7px] text-[11.5px] font-medium flex items-center gap-1 cursor-pointer ${
                                  isLight ? 'bg-black text-white' : 'bg-white text-black'
                                }`}
                              >
                                <Check size={12} />
                                <span>Approve</span>
                              </button>
                              <button
                                type="button"
                                onClick={() =>
                                  void botsApi()
                                    ?.ResolveBotNeedsInput?.(run.id, false, '')
                                    .then(() => refreshRuns(selectedBot.id))
                                }
                                className={`h-[26px] px-3 rounded-[7px] text-[11.5px] cursor-pointer ${muted} hover:text-white`}
                              >
                                Skip
                              </button>
                            </div>
                          )}
                        </div>
                      ))
                    )}
                  </div>
                </>
              )
            )}
          </div>
        </ScrollArea>

        {/* Bottom Steer / Run Input for Selected Bot */}
        {selectedBot && !creating && (
          <div className="px-7 pb-5 pt-2 max-w-[700px] w-full mx-auto">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!promptInput.trim()) return;
                void handleTrigger(selectedBot.id, promptInput.trim());
              }}
              className={`h-[42px] rounded-[14px] px-3.5 flex items-center gap-2.5 border ${hairline} ${
                isLight ? 'bg-white/85' : 'bg-[#121215]/90'
              }`}
            >
              <input
                type="text"
                value={promptInput}
                onChange={(e) => setPromptInput(e.target.value)}
                placeholder={`Give ${selectedBot.name} a task…`}
                className={`flex-1 bg-transparent outline-none text-[12.5px] ${fg} placeholder:text-white/30`}
              />
              <button
                type="submit"
                disabled={!promptInput.trim()}
                className={`w-[26px] h-[26px] rounded-full flex items-center justify-center transition-opacity cursor-pointer disabled:opacity-30 ${
                  isLight ? 'bg-black text-white' : 'bg-white text-black'
                }`}
              >
                <Send size={12} />
              </button>
            </form>
          </div>
        )}
      </main>

      {/* Right Column: Clean Bot Inspector */}
      <aside className={`w-[288px] shrink-0 h-full flex flex-col border-l ${hairline} ${panelBg}`}>
        {activeBotForInspector ? (
          <>
            <div className="px-5 pt-5 pb-3 flex flex-col items-center text-center">
              <div
                className={`w-[42px] h-[42px] rounded-[12px] flex items-center justify-center text-[14px] font-medium mb-2 ${
                  isLight ? 'bg-black/[0.07] text-black/80' : 'bg-white/[0.07] text-white/85'
                }`}
              >
                {(draft.name || 'NB').slice(0, 2).toUpperCase()}
              </div>
              <div className={`text-[13.5px] font-medium truncate max-w-full ${fg}`}>
                {draft.name || 'New bot'}
              </div>

              {/* Typography-driven tabs (no pill boxes or borders) */}
              <div className="flex items-center gap-5 mt-3.5 text-[12px]">
                {(['details', 'workspace', 'schedule'] as const).map((tab) => (
                  <button
                    key={tab}
                    type="button"
                    onClick={() => setInspectorTab(tab)}
                    className={`capitalize cursor-pointer transition-colors ${
                      inspectorTab === tab
                        ? isLight
                          ? 'text-black font-medium'
                          : 'text-white font-medium'
                        : isLight
                          ? 'text-black/40 hover:text-black/70'
                          : 'text-white/40 hover:text-white/70'
                    }`}
                  >
                    {tab}
                  </button>
                ))}
              </div>
            </div>

            <ScrollArea className="flex-1 min-h-0 px-5 pb-4">
              {inspectorTab === 'details' && (
                <div className="space-y-3.5 text-[12px]">
                  <div className="flex items-center justify-between">
                    <span className={subtle}>Enabled</span>
                    <ToggleSwitch
                      checked={draft.enabled}
                      onChange={(v) => setDraft((d) => ({ ...d, enabled: v }))}
                      isLight={isLight}
                    />
                  </div>
                  <div>
                    <label className={`block mb-1 text-[11px] ${muted}`}>Name</label>
                    <input
                      type="text"
                      value={draft.name}
                      onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))}
                      placeholder="Falacy Fixer"
                      className={`w-full h-[32px] px-2.5 rounded-[8px] outline-none ${inputBg}`}
                    />
                  </div>
                  <div>
                    <label className={`block mb-1 text-[11px] ${muted}`}>Job instructions</label>
                    <textarea
                      rows={5}
                      value={draft.systemPrompt}
                      onChange={(e) => setDraft((d) => ({ ...d, systemPrompt: e.target.value }))}
                      placeholder="Check the falacy board for new bug items and fix them in an isolated branch..."
                      className={`w-full p-2.5 rounded-[8px] outline-none resize-none leading-relaxed ${inputBg}`}
                    />
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label className={`block mb-1 text-[11px] ${muted}`}>Provider</label>
                      <select
                        value={draft.driver}
                        onChange={(e) => setDraft((d) => ({ ...d, driver: e.target.value }))}
                        className={`w-full h-[30px] px-2 rounded-[8px] outline-none ${inputBg}`}
                      >
                        <option value="antigravity" className="bg-[#121215]">Antigravity</option>
                        <option value="claude" className="bg-[#121215]">Claude</option>
                        <option value="opencode" className="bg-[#121215]">OpenCode</option>
                        <option value="codex" className="bg-[#121215]">Codex</option>
                      </select>
                    </div>
                    <div>
                      <label className={`block mb-1 text-[11px] ${muted}`}>Approval</label>
                      <select
                        value={draft.approvalMode}
                        onChange={(e) =>
                          setDraft((d) => ({ ...d, approvalMode: e.target.value as 'review' | 'auto' }))
                        }
                        className={`w-full h-[30px] px-2 rounded-[8px] outline-none ${inputBg}`}
                      >
                        <option value="review" className="bg-[#121215]">Review first</option>
                        <option value="auto" className="bg-[#121215]">Autonomous</option>
                      </select>
                    </div>
                  </div>
                  {memoryText && (
                    <div>
                      <div className={`mb-1 text-[11px] ${muted}`}>Isolated memory</div>
                      <pre className={`p-2.5 rounded-[8px] text-[11px] font-mono max-h-[120px] overflow-auto whitespace-pre-wrap ${inputBg}`}>
                        {memoryText}
                      </pre>
                    </div>
                  )}
                </div>
              )}

              {inspectorTab === 'workspace' && (
                <div className="space-y-3.5 text-[12px]">
                  <div>
                    <label className={`block mb-1 text-[11px] ${muted}`}>Isolation mode</label>
                    <select
                      value={draft.kind}
                      onChange={(e) =>
                        setDraft((d) => ({ ...d, kind: e.target.value as 'repo' | 'workspace' | 'general' }))
                      }
                      className={`w-full h-[32px] px-2.5 rounded-[8px] outline-none ${inputBg}`}
                    >
                      <option value="repo" className="bg-[#121215]">Repo (isolated git worktree)</option>
                      <option value="workspace" className="bg-[#121215]">Workspace (dedicated folder)</option>
                      <option value="general" className="bg-[#121215]">General</option>
                    </select>
                  </div>
                  <div>
                    <label className={`block mb-1 text-[11px] ${muted}`}>Folder</label>
                    <div className="flex items-center gap-1.5">
                      <input
                        type="text"
                        value={draft.cwd}
                        onChange={(e) => setDraft((d) => ({ ...d, cwd: e.target.value }))}
                        placeholder="C:\Users\..."
                        className={`flex-1 h-[32px] px-2.5 rounded-[8px] outline-none font-mono text-[11px] ${inputBg}`}
                      />
                      <button
                        type="button"
                        onClick={() => void handleBrowseCwd()}
                        className={`w-[32px] h-[32px] rounded-[8px] flex items-center justify-center cursor-pointer ${inputBg}`}
                      >
                        <Folder size={13} />
                      </button>
                    </div>
                  </div>
                  <div className={`text-[11px] leading-relaxed ${muted}`}>
                    Repo bots run in an isolated git worktree under <code className="font-mono">bots/{draft.id || '...'}</code> so your live working tree and agent memory are never touched.
                  </div>
                </div>
              )}

              {inspectorTab === 'schedule' && (
                <div className="space-y-3.5 text-[12px]">
                  <div className="flex items-center justify-between">
                    <div>
                      <div className={fg}>Smart idle windows</div>
                      <div className={`text-[11px] ${muted}`}>Run when PC is on & agents are idle</div>
                    </div>
                    <ToggleSwitch
                      checked={draft.schedule.smartIdle}
                      onChange={(v) => setDraft((d) => ({ ...d, schedule: { ...d.schedule, smartIdle: v } }))}
                      isLight={isLight}
                    />
                  </div>

                  <div className="flex items-center justify-between">
                    <div>
                      <div className={fg}>Resume at quota reset</div>
                      <div className={`text-[11px] ${muted}`}>Auto-continue after usage limit resets</div>
                    </div>
                    <ToggleSwitch
                      checked={draft.schedule.onQuotaReset}
                      onChange={(v) => setDraft((d) => ({ ...d, schedule: { ...d.schedule, onQuotaReset: v } }))}
                      isLight={isLight}
                    />
                  </div>

                  <div className="flex items-center justify-between">
                    <div>
                      <div className={fg}>Run on PC startup</div>
                      <div className={`text-[11px] ${muted}`}>Check for work when Orchestrator starts</div>
                    </div>
                    <ToggleSwitch
                      checked={draft.schedule.onBoot}
                      onChange={(v) => setDraft((d) => ({ ...d, schedule: { ...d.schedule, onBoot: v } }))}
                      isLight={isLight}
                    />
                  </div>

                  <div className="flex items-center justify-between">
                    <div>
                      <div className={fg}>Yield while chatting</div>
                      <div className={`text-[11px] ${muted}`}>Avoid starting when you use agents</div>
                    </div>
                    <ToggleSwitch
                      checked={draft.schedule.yieldToInteractive}
                      onChange={(v) =>
                        setDraft((d) => ({ ...d, schedule: { ...d.schedule, yieldToInteractive: v } }))
                      }
                      isLight={isLight}
                    />
                  </div>

                  <div>
                    <div className="flex items-center justify-between mb-1">
                      <span className={muted}>Quota reserve floor</span>
                      <span className={`tabular-nums ${fg}`}>{draft.schedule.quotaReservePct}%</span>
                    </div>
                    <input
                      type="range"
                      min={0}
                      max={60}
                      step={5}
                      value={draft.schedule.quotaReservePct}
                      onChange={(e) =>
                        setDraft((d) => ({
                          ...d,
                          schedule: { ...d.schedule, quotaReservePct: Number(e.target.value) },
                        }))
                      }
                      className="w-full accent-white cursor-pointer"
                    />
                  </div>

                  {/* Opt-In Local Presence Profile */}
                  <div className={`pt-3 mt-2 border-t ${hairline} space-y-2`}>
                    <div className="flex items-center justify-between">
                      <div>
                        <div className={fg}>Local activity learning</div>
                        <div className={`text-[10.5px] ${muted}`}>Opt-in · 100% local · 168-row cap</div>
                      </div>
                      <ToggleSwitch
                        checked={presence.enabled}
                        onChange={(v) => void botsApi()?.SetPresenceEnabled?.(v).then((st) => st && setPresence(st))}
                        isLight={isLight}
                      />
                    </div>
                    {presence.populatedSlots > 0 && (
                      <div className="flex items-center justify-between text-[11px]">
                        <span className={muted}>{presence.populatedSlots}/168 hours learned</span>
                        <button
                          type="button"
                          onClick={() => void botsApi()?.WipePresenceData?.().then((st) => st && setPresence(st))}
                          className={`cursor-pointer ${muted} hover:text-white`}
                        >
                          Wipe data
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              )}
            </ScrollArea>

            {/* Footer Save / Delete */}
            <div className={`px-5 py-3 border-t ${hairline} flex items-center justify-between gap-2`}>
              {!creating && selectedBot ? (
                <button
                  type="button"
                  onClick={() =>
                    void botsApi()
                      ?.DeleteBot?.(selectedBot.id)
                      .then(() => {
                        setSelectedBotId(null);
                        return refresh();
                      })
                  }
                  className={`h-[30px] px-2 rounded-[8px] flex items-center gap-1 text-[11.5px] cursor-pointer ${muted} hover:text-white`}
                >
                  <Trash2 size={13} />
                  <span>Delete</span>
                </button>
              ) : (
                <span />
              )}
              <button
                type="button"
                disabled={saving}
                onClick={() => void handleSave()}
                className={`h-[30px] px-4 rounded-[8px] text-[12px] font-medium cursor-pointer transition-opacity disabled:opacity-50 ${
                  isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                }`}
              >
                {saving ? 'Saving…' : creating ? 'Create' : 'Save'}
              </button>
            </div>
          </>
        ) : (
          <div className="flex-1 flex flex-col justify-between p-5">
            <div className="space-y-4 text-[12px]">
              <div className={`text-[13px] font-medium ${fg}`}>Smart scheduling</div>
              <div className="flex items-center justify-between">
                <div>
                  <div className={fg}>Local activity learning</div>
                  <div className={`text-[11px] ${muted}`}>Opt-in · 100% local · &lt; 20 KB</div>
                </div>
                <ToggleSwitch
                  checked={presence.enabled}
                  onChange={(v) => void botsApi()?.SetPresenceEnabled?.(v).then((st) => st && setPresence(st))}
                  isLight={isLight}
                />
              </div>
              <div className={`text-[11px] leading-relaxed ${muted}`}>
                Learns which hours your PC is typically online without active agents so bots squeeze idle subscription value. Never records apps, titles, or keystrokes.
              </div>
              {presence.populatedSlots > 0 && (
                <div className="flex items-center justify-between text-[11px]">
                  <span className={muted}>{presence.populatedSlots}/168 hours learned</span>
                  <button
                    type="button"
                    onClick={() => void botsApi()?.WipePresenceData?.().then((st) => st && setPresence(st))}
                    className={`cursor-pointer ${muted} hover:text-white`}
                  >
                    Wipe
                  </button>
                </div>
              )}
            </div>
          </div>
        )}
      </aside>
    </div>
  );
};

export default BotsView;
