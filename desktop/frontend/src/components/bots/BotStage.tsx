import React, { Suspense, useEffect, useState } from 'react';
import {
  Check,
  ChevronDown,
  ChevronRight,
  GitBranch,
  GitMerge,
  Play,
  Send,
  Square,
  Trash2,
  X,
} from 'lucide-react';
import { ScrollArea } from '../common/ScrollArea';
import { CleanDropdown } from '../common/CleanDropdown';
import { MarkdownText } from '../agent-session/MarkdownText';
import { openArtifact } from '../overlay/artifactStore';
import { BotAvatar, ProviderLogo } from './BotAvatar';

const AgentBrowserView = React.lazy(() =>
  import('../agent-session/AgentBrowserView').then((m) => ({ default: m.AgentBrowserView })),
);
import {
  BotModel,
  BotRunModel,
  BotsOverviewModel,
  ParsedBotSetupProposal,
  ParkedInputModel,
  ProviderOption,
  RunEventModel,
  WorktreeDiffModel,
  botsApi,
  parseBotSetupConfig,
} from './types';

export interface SetupChatMessage {
  id: string;
  role: 'user' | 'assistant';
  text: string;
}

interface BotStageProps {
  isLight: boolean;
  overview: BotsOverviewModel;
  selectedBot: BotModel | null;
  creating: boolean;
  draft: BotModel;
  providers: ProviderOption[];
  setupMessages: SetupChatMessage[];
  setupStreamingText: string;
  setupBusy: boolean;
  setupDriver: string;
  setupModel: string;
  setupProposal: ParsedBotSetupProposal | null;
  showSetupInspector: boolean;
  saving: boolean;
  onSetupDriverChange: (driver: string) => void;
  onSetupModelChange: (model: string) => void;
  onSendSetupMessage: (text: string) => void;
  onToggleSetupInspector: () => void;
  onCreateFromProposal: (proposal: ParsedBotSetupProposal) => void;
  runs: BotRunModel[];
  parkedInputs: ParkedInputModel[];
  liveEventsByRun: Record<string, RunEventModel[]>;
  promptInput: string;
  errorMsg: string | null;
  onDismissError: () => void;
  onPromptInputChange: (v: string) => void;
  onSelectBot: (botId: string) => void;
  onTriggerRun: (botId: string, prompt: string) => void;
  onCancelRun: (runId: string) => void;
  onResolveParked: (runId: string, requestId: string, decision: string, answers: string[]) => void;
  onResolveOfflineNeedsInput: (runId: string, approve: boolean) => void;
  onCancelQuotaResume: (id: string) => void;
  onRefresh: () => void;
}

const OPTION_LETTERS = ['A', 'B', 'C', 'D', 'E'];

export const BotStage: React.FC<BotStageProps> = ({
  isLight,
  overview,
  selectedBot,
  creating,
  draft,
  providers,
  setupMessages,
  setupStreamingText,
  setupBusy,
  setupDriver,
  setupModel,
  setupProposal,
  showSetupInspector,
  saving,
  onSetupDriverChange,
  onSetupModelChange,
  onSendSetupMessage,
  onToggleSetupInspector,
  onCreateFromProposal,
  runs,
  parkedInputs,
  liveEventsByRun,
  promptInput,
  errorMsg,
  onDismissError,
  onPromptInputChange,
  onSelectBot,
  onTriggerRun,
  onCancelRun,
  onResolveParked,
  onResolveOfflineNeedsInput,
  onCancelQuotaResume,
  onRefresh,
}) => {
  const [expandedRunId, setExpandedRunId] = useState<string | null>(null);
  const [loadedTranscripts, setLoadedTranscripts] = useState<Record<string, RunEventModel[]>>({});
  const [diffsByRun, setDiffsByRun] = useState<Record<string, WorktreeDiffModel>>({});
  const [worktreeActionBusy, setWorktreeActionBusy] = useState<string | null>(null);
  const [worktreeError, setWorktreeError] = useState<string | null>(null);
  const [stageTab, setStageTab] = useState<'runs' | 'browser'>('runs');
  const [setupInput, setSetupInput] = useState('');
  const setupScrollEndRef = React.useRef<HTMLDivElement>(null);

  useEffect(() => {
    setStageTab('runs');
  }, [selectedBot?.id]);

  useEffect(() => {
    if (creating) {
      setupScrollEndRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [creating, setupMessages.length, setupStreamingText]);

  const readyProviders = React.useMemo(() => {
    const ready = providers.filter((p) => !p.availability || p.availability === 'ready');
    return ready.length > 0 ? ready : providers;
  }, [providers]);

  const activeSetupProvider = React.useMemo(
    () => readyProviders.find((p) => p.driver === setupDriver) ?? readyProviders[0],
    [readyProviders, setupDriver],
  );

  const setupProviderOptions = React.useMemo(
    () =>
      (readyProviders.length > 0
        ? readyProviders
        : [
            { driver: 'antigravity', label: 'Antigravity', models: [] },
            { driver: 'claude', label: 'Claude', models: [] },
            { driver: 'opencode', label: 'OpenCode', models: [] },
            { driver: 'codex', label: 'Codex', models: [] },
          ]
      ).map((p) => ({ value: p.driver, label: p.label })),
    [readyProviders],
  );

  const setupModelOptions = React.useMemo(
    () => [
      { value: '', label: 'Default model' },
      ...(activeSetupProvider?.models || []).map((m) => ({ value: m.id, label: m.label || m.id })),
    ],
    [activeSetupProvider],
  );

  // Auto-load worktree diff for the latest repo run that still has an isolated worktree.
  useEffect(() => {
    const api = botsApi();
    if (!api?.GetBotRunDiff) return;
    const targetRuns = runs.filter((r) => r.worktreePath && r.status === 'completed').slice(0, 3);
    targetRuns.forEach((r) => {
      if (diffsByRun[r.id]) return;
      api
        .GetBotRunDiff?.(r.id)
        .then((diff) => {
          if (diff) setDiffsByRun((prev) => ({ ...prev, [r.id]: diff }));
        })
        .catch(() => {});
    });
  }, [runs, diffsByRun]);

  const toggleExpandRun = (runId: string) => {
    if (expandedRunId === runId) {
      setExpandedRunId(null);
      return;
    }
    setExpandedRunId(runId);
    if (!loadedTranscripts[runId]) {
      botsApi()
        ?.GetBotRunTranscript?.(runId)
        .then((evs) => {
          if (Array.isArray(evs)) {
            setLoadedTranscripts((prev) => ({ ...prev, [runId]: evs }));
          }
        })
        .catch(() => {});
    }
  };

  const handleMerge = async (run: BotRunModel, push: boolean) => {
    const api = botsApi();
    if (!api?.MergeBotRunWorktree) return;
    setWorktreeActionBusy(run.id);
    setWorktreeError(null);
    try {
      await api.MergeBotRunWorktree(run.id, `bot(${selectedBot?.name || 'bot'}): ${run.summary || 'apply changes'}`, push);
      setDiffsByRun((prev) => {
        const next = { ...prev };
        delete next[run.id];
        return next;
      });
      onRefresh();
    } catch (err) {
      setWorktreeError(err instanceof Error ? err.message : String(err));
    } finally {
      setWorktreeActionBusy(null);
    }
  };

  const handleDiscard = async (run: BotRunModel) => {
    const api = botsApi();
    if (!api?.DiscardBotRunWorktree) return;
    setWorktreeActionBusy(run.id);
    setWorktreeError(null);
    try {
      await api.DiscardBotRunWorktree(run.id);
      setDiffsByRun((prev) => {
        const next = { ...prev };
        delete next[run.id];
        return next;
      });
      onRefresh();
    } catch (err) {
      setWorktreeError(err instanceof Error ? err.message : String(err));
    } finally {
      setWorktreeActionBusy(null);
    }
  };

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const cardBg = isLight ? 'bg-black/[0.035]' : 'bg-white/[0.035]';

  const botParked = selectedBot
    ? parkedInputs.filter((p) => p.botId === selectedBot.id)
    : parkedInputs;

  return (
    <main className="flex-1 min-w-0 h-full flex flex-col relative">
      <ScrollArea className="flex-1 min-h-0">
        <div className="max-w-[720px] mx-auto px-7 py-6 space-y-6">
          {(errorMsg || worktreeError) && (
            <div className="flex items-center justify-between gap-2 text-[12px] text-white/85 bg-white/[0.06] px-3.5 py-2 rounded-[10px]">
              <span>{errorMsg || worktreeError}</span>
              <button
                type="button"
                onClick={() => {
                  onDismissError();
                  setWorktreeError(null);
                }}
                className="cursor-pointer opacity-60 hover:opacity-100"
              >
                <X size={13} />
              </button>
            </div>
          )}

          {/* DuskBot-style Inline Parked Approval / Question Cards */}
          {botParked.map((p) => (
            <div key={p.requestId} className={`p-4 rounded-[14px] space-y-3 ${cardBg}`}>
              <div>
                <div className={`text-[13px] font-medium ${fg}`}>{p.title}</div>
                {p.detail && <div className={`text-[12px] mt-1 font-mono break-all ${muted}`}>{p.detail}</div>}
              </div>
              <div className="space-y-1.5">
                {(p.options && p.options.length > 0 ? p.options : ['Approve', 'Deny']).map((opt, idx) => (
                  <button
                    key={opt}
                    type="button"
                    onClick={() => {
                      if (p.kind === 'question') {
                        onResolveParked(p.runId, p.requestId, 'allow', [opt]);
                      } else {
                        const decision = idx === 0 ? 'allow' : 'deny';
                        onResolveParked(p.runId, p.requestId, decision, []);
                      }
                    }}
                    className={`w-full px-3 py-2 rounded-[9px] flex items-center gap-2.5 text-left text-[12.5px] transition-colors cursor-pointer ${
                      isLight ? 'hover:bg-black/[0.06]' : 'hover:bg-white/[0.07]'
                    }`}
                  >
                    <span
                      className={`w-[20px] h-[20px] rounded-[6px] flex items-center justify-center text-[11px] font-medium shrink-0 ${
                        isLight ? 'bg-black/[0.08] text-black/75' : 'bg-white/[0.09] text-white/80'
                      }`}
                    >
                      {OPTION_LETTERS[idx] || idx + 1}
                    </span>
                    <span className={fg}>{opt}</span>
                  </button>
                ))}
              </div>
            </div>
          ))}

          {!selectedBot && !creating ? (
            <>
              {/* Minimal Digest Table (Bot | Did | Needs you) — only show headers once bots exist */}
              <div>
                {overview.digest.length > 0 && (
                  <div className={`grid grid-cols-[145px_1fr_130px] gap-4 pb-2 text-[11.5px] ${muted}`}>
                    <span>bot</span>
                    <span>did</span>
                    <span>needs you</span>
                  </div>
                )}
                <div className={`divide-y ${isLight ? 'divide-black/[0.05]' : 'divide-white/[0.05]'}`}>
                  {overview.digest.length === 0 ? (
                    <div className="py-14 flex flex-col items-center text-center space-y-3">
                      <div className="flex items-center gap-3">
                        <BotAvatar icon="cat" size={26} />
                        <BotAvatar icon="blob" size={26} />
                        <BotAvatar icon="star" size={26} />
                        <BotAvatar icon="ghost" size={26} />
                        <BotAvatar icon="crab" size={26} />
                      </div>
                      <div className={`text-[13.5px] font-medium ${fg}`}>your own team of bots</div>
                      <div className={`text-[12px] max-w-[340px] ${muted}`}>
                        click <span className={fg}>+</span> on the left to create your first bot.
                      </div>
                    </div>
                  ) : (
                    overview.digest.map((row) => (
                      <button
                        key={row.botId}
                        type="button"
                        onClick={() => onSelectBot(row.botId)}
                        className={`w-full grid grid-cols-[145px_1fr_130px] gap-4 py-2.5 text-left text-[12.5px] transition-colors cursor-pointer ${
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
                        className={`flex items-center justify-between gap-3 py-2 px-3 rounded-[10px] text-[12px] ${cardBg}`}
                      >
                        <span className={`truncate ${fg}`}>
                          {item.driver} · {item.targetKind === 'interactive_thread' ? 'Interactive chat' : 'Bot run'}
                        </span>
                        <div className="flex items-center gap-3 shrink-0">
                          <span className={`tabular-nums ${muted}`}>
                            {new Date(item.resumeAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                          </span>
                          <button
                            type="button"
                            onClick={() => onCancelQuotaResume(item.id)}
                            className={`cursor-pointer ${muted} hover:text-white`}
                            title="Cancel scheduled resume"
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
            <div className="space-y-6">
              {/* Conversational Setup Header */}
              <div className="flex items-center justify-between gap-4">
                <div className="flex items-center gap-3 min-w-0">
                  <BotAvatar icon={draft.icon} seed={draft.name || 'new-bot'} size={28} />
                  <div className="min-w-0">
                    <div className={`text-[15px] font-medium truncate ${fg}`}>
                      {draft.name || 'New bot'}
                    </div>
                    <div className={`text-[11.5px] truncate ${muted}`}>
                      Setup assistant — describe what you need and answer one question at a time
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={onToggleSetupInspector}
                  className={`text-[12px] cursor-pointer shrink-0 transition-colors ${
                    showSetupInspector
                      ? isLight
                        ? 'text-black font-medium'
                        : 'text-white font-medium'
                      : isLight
                        ? 'text-black/45 hover:text-black/75'
                        : 'text-white/40 hover:text-white/75'
                  }`}
                >
                  {showSetupInspector ? 'Hide manual config' : 'Manual config'}
                </button>
              </div>

              {/* Conversational Setup Messages */}
              <div className="space-y-4">
                {setupMessages.map((msg) => {
                  const parsed =
                    msg.role === 'assistant' ? parseBotSetupConfig(msg.text, draft.cwd) : null;
                  return (
                    <div key={msg.id} className="space-y-3">
                      {msg.role === 'user' ? (
                        <div className="flex justify-end">
                          <div
                            className={`max-w-[82%] px-3.5 py-2 rounded-[12px] text-[12.5px] leading-relaxed select-text ${
                              isLight ? 'bg-black/[0.06] text-black/90' : 'bg-white/[0.07] text-white/90'
                            }`}
                          >
                            {msg.text}
                          </div>
                        </div>
                      ) : (
                        <div className={`text-[13px] leading-relaxed select-text ${fg}`}>
                          <MarkdownText content={msg.text} />
                        </div>
                      )}

                      {parsed && (
                        <div className={`p-4 rounded-[12px] space-y-3 ${cardBg}`}>
                          <div className="flex items-center justify-between gap-3">
                            <div className="flex items-center gap-2.5 min-w-0">
                              <BotAvatar icon={parsed.bot.icon} seed={parsed.bot.name} size={22} />
                              <div className="min-w-0">
                                <div className={`text-[13px] font-medium truncate ${fg}`}>
                                  {parsed.bot.name}
                                </div>
                                {parsed.bot.description && (
                                  <div className={`text-[11.5px] truncate ${muted}`}>
                                    {parsed.bot.description}
                                  </div>
                                )}
                              </div>
                            </div>
                            <button
                              type="button"
                              disabled={saving}
                              onClick={() => onCreateFromProposal(parsed)}
                              className={`h-[28px] px-3.5 rounded-[8px] text-[12px] font-medium cursor-pointer shrink-0 transition-opacity disabled:opacity-50 ${
                                isLight
                                  ? 'bg-black text-white'
                                  : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                              }`}
                            >
                              {saving ? 'Creating…' : 'Create bot'}
                            </button>
                          </div>

                          <div className={`grid grid-cols-2 gap-x-4 gap-y-1.5 text-[11.5px] pt-1 border-t ${hairline}`}>
                            <div className="truncate">
                              <span className={muted}>Provider: </span>
                              <span className={subtle}>
                                {parsed.bot.driver}
                                {parsed.bot.model ? ` · ${parsed.bot.model}` : ''}
                              </span>
                            </div>
                            <div className="truncate">
                              <span className={muted}>Mode: </span>
                              <span className={subtle}>
                                {parsed.bot.kind} · {parsed.bot.approvalMode}
                              </span>
                            </div>
                            {parsed.bot.cwd && (
                              <div className="col-span-2 truncate font-mono text-[11px]">
                                <span className={`${muted} font-sans`}>Workspace: </span>
                                <span className={subtle}>{parsed.bot.cwd}</span>
                              </div>
                            )}
                            {parsed.bot.accountIds && parsed.bot.accountIds.length > 0 && (
                              <div className="col-span-2 truncate">
                                <span className={muted}>Accounts: </span>
                                <span className={subtle}>{parsed.bot.accountIds.join(', ')}</span>
                              </div>
                            )}
                            {parsed.trigger && (
                              <div className="col-span-2 truncate">
                                <span className={muted}>Trigger: </span>
                                <span className={subtle}>
                                  {parsed.trigger.label} ({parsed.trigger.kind})
                                </span>
                              </div>
                            )}
                          </div>

                          <div className="flex items-center justify-end gap-4 text-[11.5px]">
                            <button
                              type="button"
                              onClick={() => {
                                if (!showSetupInspector) onToggleSetupInspector();
                              }}
                              className={`cursor-pointer ${muted} hover:text-white`}
                            >
                              Tweak in inspector
                            </button>
                          </div>
                        </div>
                      )}
                    </div>
                  );
                })}

                {setupBusy && (
                  <div className={`text-[13px] leading-relaxed select-text ${fg}`}>
                    {setupStreamingText ? (
                      <MarkdownText content={setupStreamingText} />
                    ) : (
                      <span className={muted}>Thinking…</span>
                    )}
                  </div>
                )}

                {setupMessages.length <= 1 && !setupBusy && (
                  <div className="flex flex-wrap gap-3 pt-1 text-[12px]">
                    {[
                      'Watch my Falacy board and fix issues in a worktree',
                      'Run a daily code review on this repo',
                      'Build an autonomous content pipeline',
                    ].map((starter) => (
                      <button
                        key={starter}
                        type="button"
                        onClick={() => onSendSetupMessage(starter)}
                        className={`cursor-pointer text-left transition-colors ${muted} hover:text-white`}
                      >
                        → {starter}
                      </button>
                    ))}
                  </div>
                )}

                {setupProposal && !setupMessages.some((m) => m.role === 'assistant' && parseBotSetupConfig(m.text, draft.cwd)) && (
                  <div className={`text-[11.5px] ${muted}`}>Draft ready: {setupProposal.bot.name}</div>
                )}
                <div ref={setupScrollEndRef} />
              </div>
            </div>
          ) : (
            selectedBot && (
              <>
                <div className="flex items-center justify-between gap-4">
                  <div className="min-w-0 flex items-center gap-3">
                    <BotAvatar icon={selectedBot.icon} seed={selectedBot.id} size={28} />
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className={`text-[15px] font-medium truncate ${fg}`}>{selectedBot.name}</span>
                        <ProviderLogo driver={selectedBot.driver} isLight={isLight} size={13} />
                      </div>
                      <div className={`text-[12px] mt-0.5 truncate ${muted}`}>
                        {selectedBot.description || selectedBot.systemPrompt.slice(0, 100) || 'autonomous bot'}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-4 shrink-0">
                    {selectedBot.allowBrowser && (
                      <div className="flex items-center gap-3 text-[12px]">
                        <button
                          type="button"
                          onClick={() => setStageTab('runs')}
                          className={`cursor-pointer transition-colors ${
                            stageTab === 'runs'
                              ? isLight
                                ? 'text-black font-medium'
                                : 'text-white font-medium'
                              : isLight
                                ? 'text-black/40 hover:text-black/70'
                                : 'text-white/40 hover:text-white/70'
                          }`}
                        >
                          Runs
                        </button>
                        <button
                          type="button"
                          onClick={() => setStageTab('browser')}
                          className={`cursor-pointer transition-colors ${
                            stageTab === 'browser'
                              ? isLight
                                ? 'text-black font-medium'
                                : 'text-white font-medium'
                              : isLight
                                ? 'text-black/40 hover:text-black/70'
                                : 'text-white/40 hover:text-white/70'
                          }`}
                        >
                          Browser
                        </button>
                      </div>
                    )}
                    <button
                      type="button"
                      onClick={() => onTriggerRun(selectedBot.id, '')}
                      className={`h-[28px] px-3 rounded-[8px] flex items-center gap-1.5 text-[12px] font-medium cursor-pointer shrink-0 transition-colors ${
                        isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d] hover:bg-white/90'
                      }`}
                    >
                      <Play size={12} />
                      <span>Run now</span>
                    </button>
                  </div>
                </div>

                {stageTab === 'browser' && selectedBot.allowBrowser ? (
                  <div className="h-[540px] rounded-[12px] overflow-hidden border border-white/[0.06]">
                    <Suspense fallback={<div className={`p-6 text-[12px] ${muted}`}>Loading browser…</div>}>
                      <AgentBrowserView
                        threadId={runs[0]?.threadId || `bot-${selectedBot.id}`}
                        detectedServers={[]}
                        isFocused={true}
                        onFocusCard={() => {}}
                        onCloseBrowser={() => setStageTab('runs')}
                        projectName={selectedBot.name}
                        projectPath={selectedBot.cwd}
                        className="w-full h-full"
                      />
                    </Suspense>
                  </div>
                ) : (
                /* Run Timeline with Live Streaming & Worktree Diff/Merge */
                <div className="space-y-3">
                  {runs.length === 0 ? (
                    <div className={`py-8 text-[12.5px] ${muted}`}>
                      No runs yet. Click <span className={fg}>Run now</span> or send an instruction below.
                    </div>
                  ) : (
                    runs.map((run) => {
                      const isLive = run.status === 'running';
                      const liveEvs = liveEventsByRun[run.id] || loadedTranscripts[run.id] || [];
                      const isOpen = isLive || expandedRunId === run.id;
                      const diff = diffsByRun[run.id];
                      const liveReply = liveEvs
                        .filter((e) => e.kind === 'message')
                        .map((e) => e.text || '')
                        .join('');
                      const toolSteps = liveEvs.filter((e) => e.kind === 'tool_call' || e.kind === 'tool_result');

                      return (
                        <div key={run.id} className={`p-3.5 rounded-[12px] space-y-2.5 ${cardBg}`}>
                          <div className="flex items-center justify-between gap-2 text-[11.5px]">
                            <button
                              type="button"
                              onClick={() => toggleExpandRun(run.id)}
                              className={`flex items-center gap-1.5 font-medium cursor-pointer ${fg}`}
                            >
                              {isOpen ? <ChevronDown size={13} className={muted} /> : <ChevronRight size={13} className={muted} />}
                              <span>
                                {run.status === 'running'
                                  ? 'Running…'
                                  : run.status === 'waiting_quota'
                                    ? 'Waiting quota reset'
                                    : run.status === 'needs_input'
                                      ? 'Waiting for you'
                                      : run.outcome === 'merged'
                                        ? 'Merged'
                                        : run.status}
                              </span>
                              <span className={`font-normal ${muted}`}>· {run.origin}</span>
                            </button>

                            <div className="flex items-center gap-2.5 shrink-0">
                              {run.branchName && (
                                <span className={`inline-flex items-center gap-1 font-mono text-[10.5px] ${muted}`}>
                                  <GitBranch size={11} />
                                  {run.branchName}
                                </span>
                              )}
                              <span className={`tabular-nums ${muted}`}>
                                {new Date(run.createdAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                              </span>
                              {isLive && (
                                <button
                                  type="button"
                                  onClick={() => onCancelRun(run.id)}
                                  className="cursor-pointer text-white/50 hover:text-white"
                                  title="Stop run"
                                >
                                  <Square size={11} />
                                </button>
                              )}
                            </div>
                          </div>

                          {/* Summary or Live Streamed Output */}
                          {isOpen && liveReply ? (
                            <div className={`text-[12.5px] select-text ${fg}`}>
                              <MarkdownText content={liveReply} />
                            </div>
                          ) : (
                            (run.summary || run.errorText) && (
                              <div className={`text-[12.5px] leading-relaxed ${subtle}`}>
                                {run.summary || run.errorText}
                              </div>
                            )
                          )}

                          {/* Streamed Tool Activity */}
                          {isOpen && toolSteps.length > 0 && (
                            <div className={`pt-1.5 border-t ${hairline} space-y-1 text-[11px] font-mono ${muted}`}>
                              {toolSteps.slice(-8).map((st, idx) => (
                                <div key={idx} className="truncate">
                                  {st.kind === 'tool_call' ? '→' : '✓'} {st.toolName}
                                  {st.toolTarget ? ` · ${st.toolTarget}` : ''}
                                </div>
                              ))}
                            </div>
                          )}

                          {/* Isolated Git Worktree Diff & 1-Click Merge/Discard */}
                          {diff && diff.hasChanges && run.worktreePath && (
                            <div className={`pt-2.5 border-t ${hairline} space-y-2`}>
                              <div className="flex items-center justify-between text-[11.5px]">
                                <span className={fg}>
                                  {diff.files?.length || 0} files changed (+{diff.totalAdditions} / -{diff.totalDeletions})
                                </span>
                                <div className="flex items-center gap-2">
                                  <button
                                    type="button"
                                    disabled={worktreeActionBusy === run.id}
                                    onClick={() => void handleMerge(run, false)}
                                    className={`h-[24px] px-2.5 rounded-[7px] text-[11px] font-medium flex items-center gap-1 cursor-pointer disabled:opacity-40 ${
                                      isLight ? 'bg-black text-white' : 'bg-white text-black'
                                    }`}
                                  >
                                    <GitMerge size={11} />
                                    <span>Merge</span>
                                  </button>
                                  <button
                                    type="button"
                                    disabled={worktreeActionBusy === run.id}
                                    onClick={() => void handleMerge(run, true)}
                                    className={`h-[24px] px-2 rounded-[7px] text-[11px] cursor-pointer disabled:opacity-40 ${subtle} hover:text-white`}
                                  >
                                    Merge &amp; push
                                  </button>
                                  <button
                                    type="button"
                                    disabled={worktreeActionBusy === run.id}
                                    onClick={() => void handleDiscard(run)}
                                    className={`h-[24px] px-1.5 rounded-[7px] text-[11px] flex items-center gap-1 cursor-pointer disabled:opacity-40 ${muted} hover:text-white`}
                                    title="Discard branch & worktree"
                                  >
                                    <Trash2 size={11} />
                                  </button>
                                </div>
                              </div>
                              <div className="space-y-0.5">
                                {diff.files?.slice(0, 12).map((f) => (
                                  <button
                                    key={f.path}
                                    type="button"
                                    onClick={() =>
                                      openArtifact({
                                        path: `${run.worktreePath}/${f.path}`,
                                        title: f.path,
                                      })
                                    }
                                    className={`w-full flex items-center justify-between text-[11px] font-mono py-0.5 cursor-pointer text-left ${muted} hover:text-white`}
                                  >
                                    <span className="truncate">{f.path}</span>
                                    <span className="shrink-0 ml-2 tabular-nums">
                                      +{f.additions} -{f.deletions}
                                    </span>
                                  </button>
                                ))}
                              </div>
                            </div>
                          )}

                          {/* Clickable Artifacts */}
                          {run.artifacts && run.artifacts.length > 0 && (
                            <div className="flex flex-wrap gap-2.5 pt-1">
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

                          {/* Offline Needs-Input Approval */}
                          {run.status === 'needs_input' && !parkedInputs.some((p) => p.runId === run.id) && (
                            <div className="pt-1 flex items-center gap-2">
                              <button
                                type="button"
                                onClick={() => onResolveOfflineNeedsInput(run.id, true)}
                                className={`h-[26px] px-3 rounded-[7px] text-[11.5px] font-medium flex items-center gap-1 cursor-pointer ${
                                  isLight ? 'bg-black text-white' : 'bg-white text-black'
                                }`}
                              >
                                <Check size={12} />
                                <span>Approve</span>
                              </button>
                              <button
                                type="button"
                                onClick={() => onResolveOfflineNeedsInput(run.id, false)}
                                className={`h-[26px] px-3 rounded-[7px] text-[11.5px] cursor-pointer ${muted} hover:text-white`}
                              >
                                Skip
                              </button>
                            </div>
                          )}
                        </div>
                      );
                    })
                  )}
                </div>
                )}
              </>
            )
          )}
        </div>
      </ScrollArea>

      {/* Bottom Setup Chat Composer */}
      {creating && (
        <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto space-y-2">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <CleanDropdown
                value={setupDriver}
                options={setupProviderOptions}
                onChange={(v) => {
                  onSetupDriverChange(v);
                  onSetupModelChange('');
                }}
                className="w-[126px]"
              />
              <CleanDropdown
                value={setupModel}
                options={setupModelOptions}
                onChange={onSetupModelChange}
                className="w-[180px]"
              />
            </div>
            <span className={`text-[11px] ${muted}`}>setup interviewer</span>
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const text = setupInput.trim();
              if (!text || setupBusy) return;
              setSetupInput('');
              onSendSetupMessage(text);
            }}
            className={`h-[42px] rounded-[14px] px-3.5 flex items-center gap-2.5 border ${hairline} ${
              isLight ? 'bg-white/85' : 'bg-[#121215]/90'
            }`}
          >
            <input
              type="text"
              value={setupInput}
              onChange={(e) => setSetupInput(e.target.value)}
              disabled={setupBusy}
              placeholder={setupBusy ? 'Waiting for reply…' : 'Describe your bot or answer above…'}
              className={`flex-1 bg-transparent outline-none text-[12.5px] ${fg} placeholder:text-white/30`}
            />
            <button
              type="submit"
              disabled={!setupInput.trim() || setupBusy}
              className={`w-[26px] h-[26px] rounded-full flex items-center justify-center transition-opacity cursor-pointer disabled:opacity-30 ${
                isLight ? 'bg-black text-white' : 'bg-white text-black'
              }`}
            >
              <Send size={12} />
            </button>
          </form>
        </div>
      )}

      {/* Bottom Steer / Run Composer */}
      {selectedBot && !creating && (
        <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!promptInput.trim()) return;
              onTriggerRun(selectedBot.id, promptInput.trim());
            }}
            className={`h-[42px] rounded-[14px] px-3.5 flex items-center gap-2.5 border ${hairline} ${
              isLight ? 'bg-white/85' : 'bg-[#121215]/90'
            }`}
          >
            <input
              type="text"
              value={promptInput}
              onChange={(e) => onPromptInputChange(e.target.value)}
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
  );
};
