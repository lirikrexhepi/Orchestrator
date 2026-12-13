import React, { Suspense, useEffect, useRef, useState } from 'react';
import {
  ArrowRight,
  ArrowUp,
  Check,
  ChevronDown,
  ChevronRight,
  GitBranch,
  GitMerge,
  Play,
  Square,
  Trash2,
  X,
} from 'lucide-react';
import { ScrollArea } from '../common/ScrollArea';
import { MarkdownText } from '../agent-session/MarkdownText';
import { openArtifact } from '../overlay/artifactStore';
import { BotAvatar, ProviderLogo } from './BotAvatar';
import { BotApprovalCard } from './BotApprovalCard';
import { BotTaskPane } from './BotTaskPane';
import { buildBotThreadTurns, formatSeparatorTime } from './botThreadLogic';
import { latestLiveStep } from './stepWords';

const AgentBrowserView = React.lazy(() =>
  import('../agent-session/AgentBrowserView').then((m) => ({ default: m.AgentBrowserView })),
);
import {
  BotDelegationModel,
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
  setupAccount: string;
  setupProposal: ParsedBotSetupProposal | null;
  showSetupInspector: boolean;
  saving: boolean;
  onSetupDriverChange: (driver: string) => void;
  onSetupModelChange: (model: string) => void;
  onSetupAccountChange: (account: string) => void;
  onSendSetupMessage: (text: string) => void;
  onToggleSetupInspector: () => void;
  onCreateFromProposal: (proposal: ParsedBotSetupProposal) => void;
  runs: BotRunModel[];
  delegations?: BotDelegationModel[];
  parkedInputs: ParkedInputModel[];
  liveEventsByRun: Record<string, RunEventModel[]>;
  promptInput: string;
  errorMsg: string | null;
  onDismissError: () => void;
  onPromptInputChange: (v: string) => void;
  onSelectBot: (botId: string) => void;
  onTriggerRun: (botId: string, prompt: string) => void;
  onCancelRun: (runId: string) => void;
  onStopAllRuns?: (botId: string) => void;
  onResolveParked: (runId: string, requestId: string, decision: string, answers: string[]) => void;
  onAlwaysAllowRule?: (runId: string, requestId: string) => Promise<void> | void;
  onResolveOfflineNeedsInput: (runId: string, approve: boolean) => void;
  onCancelQuotaResume: (id: string) => void;
  onRefresh: () => void;
}

const OPTION_LETTERS = ['A', 'B', 'C', 'D', 'E'];

const SETUP_STARTERS = [
  'Monitor my repo issues and fix bugs in a worktree',
  'Run a daily code review on this repo',
  'Summarize recent commits every evening',
];

function extractLetteredOptions(text: string): Array<{ key: string; label: string }> {
  if (!text) return [];
  const stripped = text.replace(/```[\s\S]*?```/g, '');
  const found: Array<{ key: string; label: string }> = [];
  for (const line of stripped.split(/\r?\n/)) {
    const match = line.match(/^\s*(?:[-*]\s*)?(?:\*\*|\()?([A-E])(?:\*\*|\))?\s*[).:]\s+(.+)$/);
    if (!match) continue;
    const key = match[1].toUpperCase();
    const label = match[2].replace(/\*\*/g, '').trim();
    if (!label) continue;
    if (found.length === 0 && key !== 'A') continue;
    if (key === OPTION_LETTERS[found.length]) {
      found.push({ key, label });
    }
  }
  return found.length >= 2 && found.length <= 5 ? found : [];
}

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
  setupAccount,
  setupProposal,
  showSetupInspector,
  saving,
  onSetupDriverChange,
  onSetupModelChange,
  onSetupAccountChange,
  onSendSetupMessage,
  onToggleSetupInspector,
  onCreateFromProposal,
  runs,
  delegations = [],
  parkedInputs,
  liveEventsByRun,
  promptInput,
  errorMsg,
  onDismissError,
  onPromptInputChange,
  onSelectBot,
  onTriggerRun,
  onCancelRun,
  onStopAllRuns,
  onResolveParked,
  onAlwaysAllowRule,
  onResolveOfflineNeedsInput,
  onCancelQuotaResume,
  onRefresh,
}) => {
  const [inspectedRunId, setInspectedRunId] = useState<string | null>(null);
  const [openEarlierByRun, setOpenEarlierByRun] = useState<Record<string, boolean>>({});
  const [loadedTranscripts, setLoadedTranscripts] = useState<Record<string, RunEventModel[]>>({});
  const [diffsByRun, setDiffsByRun] = useState<Record<string, WorktreeDiffModel>>({});
  const [worktreeActionBusy, setWorktreeActionBusy] = useState<string | null>(null);
  const [worktreeError, setWorktreeError] = useState<string | null>(null);
  const [stageTab, setStageTab] = useState<'runs' | 'browser'>('runs');
  const [setupInput, setSetupInput] = useState('');
  const [openPopover, setOpenPopover] = useState<'model' | 'account' | null>(null);
  const setupScrollEndRef = useRef<HTMLDivElement>(null);
  const threadScrollEndRef = useRef<HTMLDivElement>(null);
  const setupTextareaRef = useRef<HTMLTextAreaElement>(null);
  const runTextareaRef = useRef<HTMLTextAreaElement>(null);
  const popoverContainerRef = useRef<HTMLDivElement>(null);

  const resizeTextarea = (el: HTMLTextAreaElement | null) => {
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  };

  useEffect(() => {
    if (!setupInput && setupTextareaRef.current) {
      setupTextareaRef.current.style.height = 'auto';
    }
  }, [setupInput]);

  useEffect(() => {
    if (!promptInput && runTextareaRef.current) {
      runTextareaRef.current.style.height = 'auto';
    }
  }, [promptInput]);

  useEffect(() => {
    if (!openPopover) return;
    const handlePointerDown = (e: MouseEvent) => {
      if (popoverContainerRef.current && !popoverContainerRef.current.contains(e.target as Node)) {
        setOpenPopover(null);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpenPopover(null);
    };
    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [openPopover]);

  useEffect(() => {
    setStageTab('runs');
    setOpenPopover(null);
    setInspectedRunId(null);
  }, [selectedBot?.id, creating]);

  // Preload recent settled run transcripts so messaging bubbles & folded interim updates render cleanly.
  useEffect(() => {
    const api = botsApi();
    if (!api?.GetBotRunTranscript || !selectedBot) return;
    const recent = runs.slice(0, 10);
    recent.forEach((r) => {
      if (r.status === 'running' || loadedTranscripts[r.id]) return;
      api
        .GetBotRunTranscript?.(r.id)
        .then((evs) => {
          if (Array.isArray(evs)) {
            setLoadedTranscripts((prev) => ({ ...prev, [r.id]: evs }));
          }
        })
        .catch(() => {});
    });
  }, [runs, selectedBot, loadedTranscripts]);

  useEffect(() => {
    if (selectedBot && !creating && stageTab === 'runs') {
      threadScrollEndRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [selectedBot?.id, creating, stageTab, runs.length, parkedInputs.length]);

  useEffect(() => {
    if (creating) {
      setupScrollEndRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [creating, setupMessages.length, setupStreamingText]);

  const readyProviders = React.useMemo(() => {
    const ready = providers.filter((p) => !p.availability || p.availability === 'ready');
    return ready.length > 0 ? ready : providers;
  }, [providers]);

  const availableProviders = React.useMemo(
    () =>
      readyProviders.length > 0
        ? readyProviders
        : [
            { driver: 'antigravity', label: 'Antigravity', models: [], accounts: [] },
            { driver: 'claude', label: 'Claude', models: [], accounts: [] },
            { driver: 'opencode', label: 'OpenCode', models: [], accounts: [] },
            { driver: 'codex', label: 'Codex', models: [], accounts: [] },
          ],
    [readyProviders],
  );

  const activeSetupProvider = React.useMemo(
    () => availableProviders.find((p) => p.driver === setupDriver) ?? availableProviders[0],
    [availableProviders, setupDriver],
  );

  const setupAccounts = activeSetupProvider?.accounts ?? [];
  const activeSetupModelLabel = React.useMemo(() => {
    if (!setupModel) {
      return `${activeSetupProvider?.label || setupDriver} · Default`;
    }
    const found = activeSetupProvider?.models?.find((m) => m.id === setupModel);
    return found?.label || setupModel;
  }, [activeSetupProvider, setupDriver, setupModel]);

  const activeSetupAccountLabel = React.useMemo(() => {
    if (!setupAccount) return 'Default account';
    const found = setupAccounts.find((a) => a.id === setupAccount);
    return found?.name || setupAccount;
  }, [setupAccount, setupAccounts]);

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

  const inspectRun = (runId: string) => {
    setInspectedRunId((cur) => (cur === runId ? null : runId));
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

  const toggleEarlier = (runId: string) => {
    setOpenEarlierByRun((prev) => ({ ...prev, [runId]: !prev[runId] }));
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

  const threadTurns = React.useMemo(() => {
    if (!selectedBot) return [];
    return buildBotThreadTurns({
      runs,
      delegations,
      liveEventsByRun,
      loadedTranscripts,
      botSystemPrompt: selectedBot.systemPrompt || '',
    });
  }, [selectedBot, runs, delegations, liveEventsByRun, loadedTranscripts]);

  const anyActiveRun = runs.some((r) => r.status === 'running' || r.status === 'needs_input');
  const inspectedRun = inspectedRunId ? runs.find((r) => r.id === inspectedRunId) ?? null : null;

  return (
    <div className="flex-1 min-w-0 h-full flex overflow-hidden">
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

          {/* Overview-level Parked Approvals (when no bot selected; selected-bot approvals sit inline at thread end) */}
          {!selectedBot &&
            botParked.map((p) => {
              const owner = overview.bots.find((b) => b.id === p.botId);
              return (
                <BotApprovalCard
                  key={p.requestId}
                  isLight={isLight}
                  botName={owner?.name || 'Bot'}
                  input={p}
                  onRespond={onResolveParked}
                  onAlwaysAllowRule={onAlwaysAllowRule}
                />
              );
            })}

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
            (() => {
              const isEmptySetup = setupMessages.length <= 1 && !setupBusy;
              const visibleMessages = setupMessages.filter((m) => m.id !== 'setup-greeting');
              const lastAssistantIdx = visibleMessages.reduce(
                (last, m, idx) => (m.role === 'assistant' ? idx : last),
                -1,
              );
              const manualConfigToggle = (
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
              );

              if (isEmptySetup) {
                return (
                  <div className="space-y-6">
                    <div className="flex justify-end">{manualConfigToggle}</div>
                    <div className="py-10 flex flex-col items-center text-center">
                      <div className="flex items-center justify-center gap-3 mb-5">
                        <BotAvatar icon="ghost" size={22} className="opacity-85" />
                        <BotAvatar icon="blob" size={24} className="opacity-90" />
                        <BotAvatar icon="cat" size={28} />
                        <BotAvatar icon="star" size={24} className="opacity-90" />
                        <BotAvatar icon="crab" size={22} className="opacity-85" />
                      </div>
                      <h2 className={`text-[18px] font-medium tracking-[-0.01em] ${fg}`}>
                        Create a bot
                      </h2>
                      <p className={`text-[13px] mt-1.5 max-w-[380px] leading-relaxed ${muted}`}>
                        Tell me what you want automated and I&apos;ll set it up one question at a time.
                      </p>
                      <div className="mt-7 w-full max-w-[420px] space-y-1">
                        {SETUP_STARTERS.map((starter) => (
                          <button
                            key={starter}
                            type="button"
                            onClick={() => onSendSetupMessage(starter)}
                            className={`group w-full px-3.5 py-2 rounded-[10px] flex items-center justify-between gap-3 text-left text-[12.5px] transition-colors cursor-pointer ${
                              isLight
                                ? 'text-black/60 hover:text-black hover:bg-black/[0.04]'
                                : 'text-white/55 hover:text-white/95 hover:bg-white/[0.04]'
                            }`}
                          >
                            <span className="truncate">{starter}</span>
                            <ArrowRight
                              size={13}
                              className="shrink-0 opacity-0 group-hover:opacity-60 transition-opacity"
                            />
                          </button>
                        ))}
                      </div>
                    </div>
                  </div>
                );
              }

              return (
                <div className="space-y-6">
                  {/* Conversational Setup Header */}
                  <div className="flex items-center justify-between gap-4">
                    <div className="flex items-center gap-3 min-w-0">
                      <BotAvatar icon={draft.icon} seed={draft.name || 'new-bot'} size={26} />
                      <div className="min-w-0">
                        <div className={`text-[14.5px] font-medium truncate ${fg}`}>
                          {draft.name || 'New bot'}
                        </div>
                        <div className={`text-[11.5px] truncate ${muted}`}>
                          Setup assistant — answering one question at a time
                        </div>
                      </div>
                    </div>
                    {manualConfigToggle}
                  </div>

                  {/* Conversational Setup Messages */}
                  <div className="space-y-5">
                    {visibleMessages.map((msg, idx) => {
                      const parsed =
                        msg.role === 'assistant' ? parseBotSetupConfig(msg.text, draft.cwd) : null;
                      const quickOptions =
                        msg.role === 'assistant' && !parsed && idx === lastAssistantIdx && !setupBusy
                          ? extractLetteredOptions(msg.text)
                          : [];
                      return (
                        <div key={msg.id} className="space-y-3">
                          {msg.role === 'user' ? (
                            <div className="flex justify-end">
                              <div
                                className={`max-w-[80%] px-3.5 py-2 rounded-[16px] text-[13px] leading-relaxed select-text whitespace-pre-wrap ${
                                  isLight ? 'bg-black/[0.06] text-black/90' : 'bg-white/[0.08] text-white/90'
                                }`}
                              >
                                {msg.text}
                              </div>
                            </div>
                          ) : (
                            <div className="flex items-start gap-3">
                              <div className="pt-0.5 shrink-0">
                                <BotAvatar icon={draft.icon} seed={draft.name || 'new-bot'} size={20} />
                              </div>
                              <div className="min-w-0 flex-1 space-y-2.5">
                                <div className={`text-[13px] leading-relaxed select-text ${fg}`}>
                                  <MarkdownText content={msg.text} />
                                </div>
                                {quickOptions.length > 0 && (
                                  <div className="flex flex-wrap gap-1.5 pt-0.5">
                                    {quickOptions.map((opt) => (
                                      <button
                                        key={opt.key}
                                        type="button"
                                        onClick={() => onSendSetupMessage(`${opt.key}) ${opt.label}`)}
                                        className={`px-2.5 py-1 rounded-[9px] text-[12px] flex items-center gap-1.5 transition-colors cursor-pointer ${
                                          isLight
                                            ? 'bg-black/[0.05] hover:bg-black/[0.09] text-black/80'
                                            : 'bg-white/[0.05] hover:bg-white/[0.1] text-white/80 hover:text-white'
                                        }`}
                                      >
                                        <span className={`text-[11px] font-medium ${muted}`}>{opt.key}</span>
                                        <span>{opt.label}</span>
                                      </button>
                                    ))}
                                  </div>
                                )}
                              </div>
                            </div>
                          )}

                          {parsed && (
                            <div className={`ml-8 p-4 rounded-[12px] space-y-3 ${cardBg}`}>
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
                      <div className="flex items-start gap-3">
                        <div className="pt-0.5 shrink-0">
                          <BotAvatar icon={draft.icon} seed={draft.name || 'new-bot'} size={20} status="running" />
                        </div>
                        <div className={`min-w-0 flex-1 text-[13px] leading-relaxed select-text ${fg}`}>
                          {setupStreamingText ? (
                            <MarkdownText content={setupStreamingText} />
                          ) : (
                            <span className={muted}>Thinking…</span>
                          )}
                        </div>
                      </div>
                    )}

                    {setupProposal && !setupMessages.some((m) => m.role === 'assistant' && parseBotSetupConfig(m.text, draft.cwd)) && (
                      <div className={`text-[11.5px] ${muted}`}>Draft ready: {setupProposal.bot.name}</div>
                    )}
                    <div ref={setupScrollEndRef} />
                  </div>
                </div>
              );
            })()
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
                    {anyActiveRun && onStopAllRuns && (
                      <button
                        type="button"
                        onClick={() => onStopAllRuns(selectedBot.id)}
                        className={`text-[12px] cursor-pointer transition-colors ${muted} hover:text-white`}
                      >
                        Stop all
                      </button>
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
                /* Messaging-Style Bot Thread: bubbles, folded interim updates, plain-English typing, inline Task & Approval cards */
                <div className="space-y-4">
                  {threadTurns.length === 0 ? (
                    <div className="py-12 flex flex-col items-center text-center space-y-2.5">
                      <BotAvatar icon={selectedBot.icon} seed={selectedBot.id} size={44} />
                      <div className={`text-[14px] font-medium ${fg}`}>{selectedBot.name}</div>
                      <div className={`text-[12.5px] max-w-[380px] ${muted}`}>
                        {selectedBot.description || `Message ${selectedBot.name} below or click Run now.`}
                      </div>
                    </div>
                  ) : (
                    threadTurns.map((turn) => {
                      const { run } = turn;
                      const diff = diffsByRun[run.id];
                      const earlierOpen = Boolean(openEarlierByRun[run.id]);
                      const hasInterim = turn.earlierSegments.length > 0;
                      const userBubbleBg = isLight
                        ? 'bg-black text-white'
                        : 'bg-white/[0.11] text-white/95';
                      const botBubbleBg = isLight
                        ? 'bg-black/[0.045] text-black/90'
                        : 'bg-white/[0.04] text-white/90';

                      return (
                        <div key={run.id} className="space-y-2.5">
                          {turn.showDateSeparator && (
                            <div className={`text-center text-[11px] py-1 ${muted}`}>
                              {formatSeparatorTime(run.createdAt)}
                            </div>
                          )}

                          {/* Right-aligned User Bubble */}
                          {turn.userPrompt ? (
                            <div className="flex justify-end">
                              <div
                                className={`max-w-[78%] px-3.5 py-2 rounded-[16px] rounded-br-[5px] text-[13px] leading-[1.42] whitespace-pre-wrap select-text ${userBubbleBg}`}
                              >
                                {turn.userPrompt}
                              </div>
                            </div>
                          ) : (
                            run.origin !== 'person' && (
                              <div className={`text-center text-[11px] ${muted}`}>
                                {run.taskTitle || `Triggered · ${run.origin.replace('_', ' ')}`}
                              </div>
                            )
                          )}

                          {/* Interim updates: shown live while running, folded into "N earlier messages" once settled */}
                          {hasInterim &&
                            (turn.isLive ? (
                              <div className="space-y-1.5">
                                {turn.earlierSegments.map((seg) => (
                                  <div key={seg.key} className="flex justify-start">
                                    <div
                                      className={`max-w-[82%] px-3.5 py-2 rounded-[16px] rounded-bl-[5px] text-[12.5px] leading-[1.45] select-text ${botBubbleBg}`}
                                    >
                                      <MarkdownText content={seg.text} />
                                    </div>
                                  </div>
                                ))}
                              </div>
                            ) : (
                              <div className="space-y-1.5">
                                <button
                                  type="button"
                                  onClick={() => toggleEarlier(run.id)}
                                  className={`inline-flex items-center gap-1 text-[11.5px] cursor-pointer transition-colors ${muted} hover:text-white`}
                                >
                                  {earlierOpen ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                                  <span>
                                    {turn.earlierSegments.length} earlier{' '}
                                    {turn.earlierSegments.length === 1 ? 'message' : 'messages'}
                                  </span>
                                </button>
                                {earlierOpen && (
                                  <div className="space-y-1.5 pl-2">
                                    {turn.earlierSegments.map((seg) => (
                                      <div key={seg.key} className="flex justify-start">
                                        <div
                                          className={`max-w-[82%] px-3.5 py-2 rounded-[15px] text-[12px] leading-[1.42] select-text ${botBubbleBg} opacity-80`}
                                        >
                                          <MarkdownText content={seg.text} />
                                        </div>
                                      </div>
                                    ))}
                                  </div>
                                )}
                              </div>
                            ))}

                          {/* Main Bot Reply Bubble */}
                          {turn.finalSegment && (
                            <div className="flex justify-start">
                              <div className="max-w-[84%] space-y-1">
                                <div
                                  className={`px-3.5 py-2.5 rounded-[16px] rounded-bl-[5px] text-[13px] leading-[1.48] select-text ${botBubbleBg}`}
                                >
                                  <MarkdownText content={turn.finalSegment.text} />
                                </div>
                                <div className={`flex items-center gap-2.5 px-1 text-[11px] ${muted}`}>
                                  {run.status === 'failed' && <span>Failed</span>}
                                  {run.status === 'cancelled' && <span>Stopped</span>}
                                  {run.status === 'waiting_quota' && <span>Paused at quota limit</span>}
                                  {turn.toolCount > 0 && (
                                    <button
                                      type="button"
                                      onClick={() => inspectRun(run.id)}
                                      className="cursor-pointer hover:text-white transition-colors"
                                    >
                                      {inspectedRunId === run.id ? 'Hide steps' : `${turn.toolCount} ${turn.toolCount === 1 ? 'step' : 'steps'}`}
                                    </button>
                                  )}
                                  {turn.ruleAllowedCount > 0 && (
                                    <span>· {turn.ruleAllowedCount} auto-allowed</span>
                                  )}
                                  {run.branchName && (
                                    <span className="inline-flex items-center gap-1 font-mono">
                                      <GitBranch size={10} />
                                      {run.branchName}
                                    </span>
                                  )}
                                </div>
                              </div>
                            </div>
                          )}

                          {/* Live Typing Row with plain-English step words (replaces raw tool spam) */}
                          {turn.isLive && !botParked.some((p) => p.runId === run.id) && (
                            <div className="flex items-center justify-between gap-3 px-1">
                              <div className={`flex items-center gap-2 text-[12px] ${muted}`}>
                                <span className="inline-flex items-center gap-1">
                                  <span className="w-1.5 h-1.5 rounded-full bg-current animate-pulse" />
                                  <span className="w-1.5 h-1.5 rounded-full bg-current animate-pulse [animation-delay:150ms]" />
                                  <span className="w-1.5 h-1.5 rounded-full bg-current animate-pulse [animation-delay:300ms]" />
                                </span>
                                <span className="truncate">
                                  {turn.liveStep || 'Thinking…'}
                                  {turn.toolCount > 0 ? ` · ${turn.toolCount} ${turn.toolCount === 1 ? 'step' : 'steps'}` : ''}
                                </span>
                              </div>
                              <div className="flex items-center gap-2.5 shrink-0 text-[11px]">
                                <button
                                  type="button"
                                  onClick={() => inspectRun(run.id)}
                                  className={`cursor-pointer ${muted} hover:text-white`}
                                >
                                  Inspect
                                </button>
                                <button
                                  type="button"
                                  onClick={() => onCancelRun(run.id)}
                                  className={`cursor-pointer ${muted} hover:text-white`}
                                  title="Stop run"
                                >
                                  <Square size={10} />
                                </button>
                              </div>
                            </div>
                          )}

                          {/* Inline Parallel Worktree Task Cards */}
                          {turn.childTasks.length > 0 && (
                            <div className="space-y-1.5 max-w-[86%]">
                              {turn.childTasks.map((task) => {
                                const taskEvs = liveEventsByRun[task.id] || loadedTranscripts[task.id] || [];
                                const taskLive = task.status === 'running' || task.status === 'needs_input';
                                const { step: taskStep, toolCount: taskSteps } = latestLiveStep(taskEvs);
                                const taskDiff = diffsByRun[task.id];
                                const active = inspectedRunId === task.id;
                                return (
                                  <div
                                    key={task.id}
                                    className={`px-3 py-2.5 rounded-[11px] space-y-1.5 transition-colors ${
                                      active
                                        ? isLight
                                          ? 'bg-black/[0.08]'
                                          : 'bg-white/[0.08]'
                                        : cardBg
                                    }`}
                                  >
                                    <div className="flex items-center justify-between gap-2">
                                      <button
                                        type="button"
                                        onClick={() => inspectRun(task.id)}
                                        className="min-w-0 flex items-center gap-2 text-left cursor-pointer"
                                      >
                                        <span className={`text-[12.5px] font-medium truncate ${fg}`}>
                                          {task.taskTitle || 'Worker task'}
                                        </span>
                                        <span className={`text-[11px] shrink-0 ${muted}`}>
                                          {task.status === 'running'
                                            ? 'Running'
                                            : task.status === 'needs_input'
                                              ? 'Waiting'
                                              : task.status === 'completed'
                                                ? 'Done'
                                                : task.status}
                                        </span>
                                      </button>
                                      <div className="flex items-center gap-2 shrink-0 text-[11px]">
                                        {taskLive && (
                                          <button
                                            type="button"
                                            onClick={() => onCancelRun(task.id)}
                                            className={`cursor-pointer ${muted} hover:text-white`}
                                          >
                                            Stop
                                          </button>
                                        )}
                                        <button
                                          type="button"
                                          onClick={() => inspectRun(task.id)}
                                          className={`inline-flex items-center gap-0.5 cursor-pointer ${subtle} hover:text-white`}
                                        >
                                          <span>Open</span>
                                          <ArrowRight size={11} />
                                        </button>
                                      </div>
                                    </div>

                                    <div className={`text-[11.5px] truncate ${muted}`}>
                                      {taskLive
                                        ? `${taskStep || 'Working in isolated worktree…'}${taskSteps > 0 ? ` · ${taskSteps} steps` : ''}`
                                        : task.summary || task.errorText || 'Finished'}
                                    </div>

                                    {(task.branchName || (taskDiff && taskDiff.hasChanges)) && (
                                      <div className={`flex items-center justify-between gap-2 text-[10.5px] font-mono ${muted}`}>
                                        <span className="inline-flex items-center gap-1 truncate">
                                          <GitBranch size={10} />
                                          {task.branchName}
                                        </span>
                                        {taskDiff && taskDiff.hasChanges && (
                                          <span className="shrink-0 tabular-nums">
                                            {taskDiff.files?.length || 0} files (+{taskDiff.totalAdditions} -{taskDiff.totalDeletions})
                                          </span>
                                        )}
                                      </div>
                                    )}
                                  </div>
                                );
                              })}
                            </div>
                          )}

                          {/* Quiet Inline Peer Delegation Lines */}
                          {turn.delegations.length > 0 && (
                            <div className="space-y-1">
                              {turn.delegations.map((del) => (
                                <div key={del.id} className={`flex items-center justify-between gap-2 text-[11.5px] px-1 ${muted}`}>
                                  <span className="truncate">
                                    → Asked <span className={fg}>{del.toBotName || del.toBotId}</span>: {del.brief}
                                  </span>
                                  <button
                                    type="button"
                                    onClick={() => onSelectBot(del.toBotId)}
                                    className="shrink-0 cursor-pointer hover:text-white"
                                  >
                                    {del.state} · Open
                                  </button>
                                </div>
                              ))}
                            </div>
                          )}

                          {/* Rollup summary once all spawned tasks settle */}
                          {turn.rollupText && (
                            <div className="flex justify-start">
                              <div
                                className={`max-w-[84%] px-3.5 py-2 rounded-[14px] text-[12px] leading-relaxed select-text ${botBubbleBg}`}
                              >
                                <MarkdownText content={turn.rollupText} />
                              </div>
                            </div>
                          )}

                          {/* Isolated Git Worktree Diff & 1-Click Merge/Discard */}
                          {diff && diff.hasChanges && run.worktreePath && (
                            <div className={`p-3 rounded-[11px] max-w-[86%] space-y-2 ${cardBg}`}>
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
                                      isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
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
                            <div className="flex flex-wrap gap-2.5 px-1">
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
                                  isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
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

                  {/* Inline Pending Approvals / Questions at the end of the bot's chat */}
                  {botParked
                    .filter((p) => p.runId !== inspectedRunId)
                    .map((p) => (
                      <div key={p.requestId} className="max-w-[88%]">
                        <BotApprovalCard
                          isLight={isLight}
                          botName={selectedBot.name}
                          input={p}
                          onRespond={onResolveParked}
                          onAlwaysAllowRule={onAlwaysAllowRule}
                        />
                      </div>
                    ))}
                  <div ref={threadScrollEndRef} />
                </div>
                )}
              </>
            )
          )}
        </div>
      </ScrollArea>

      {/* Bottom Setup Chat Composer */}
      {creating && (
        <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto" ref={popoverContainerRef}>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const text = setupInput.trim();
              if (!text || setupBusy) return;
              setSetupInput('');
              onSendSetupMessage(text);
            }}
            className={`relative rounded-[18px] px-4 pt-3 pb-2.5 backdrop-blur-xl border ${
              isLight
                ? 'bg-white/90 border-black/[0.08] shadow-[0_12px_36px_rgba(0,0,0,0.08)]'
                : 'bg-[#141518]/90 border-white/[0.08] shadow-[0_12px_36px_rgba(0,0,0,0.45)]'
            }`}
          >
            {/* Floating Provider + Model Popover */}
            {openPopover === 'model' && (
              <div
                className={`absolute bottom-full left-0 mb-2 w-[310px] rounded-[14px] backdrop-blur-2xl border shadow-2xl p-1.5 z-30 ${
                  isLight
                    ? 'bg-white/95 border-black/[0.09]'
                    : 'bg-[#141518]/95 border-white/[0.09]'
                }`}
              >
                <div className={`flex items-center gap-3 px-2 pt-1 pb-2 mb-1 border-b overflow-x-auto no-scrollbar ${hairline}`}>
                  {availableProviders.map((prov) => {
                    const active = prov.driver === (activeSetupProvider?.driver || setupDriver);
                    return (
                      <button
                        key={prov.driver}
                        type="button"
                        onClick={() => {
                          onSetupDriverChange(prov.driver);
                          onSetupModelChange('');
                          onSetupAccountChange('');
                        }}
                        className={`flex items-center gap-1.5 text-[11.5px] shrink-0 cursor-pointer transition-colors ${
                          active
                            ? isLight
                              ? 'text-black font-medium'
                              : 'text-white font-medium'
                            : isLight
                              ? 'text-black/40 hover:text-black/70'
                              : 'text-white/40 hover:text-white/70'
                        }`}
                      >
                        <ProviderLogo driver={prov.driver} isLight={isLight} size={13} />
                        <span>{prov.label}</span>
                      </button>
                    );
                  })}
                </div>
                <div className="max-h-[220px] overflow-y-auto space-y-0.5">
                  <button
                    type="button"
                    onClick={() => {
                      onSetupModelChange('');
                      setOpenPopover(null);
                    }}
                    className={`w-full px-2.5 py-1.5 rounded-[9px] flex items-center justify-between text-left text-[12px] cursor-pointer transition-colors ${
                      setupModel === ''
                        ? isLight
                          ? 'text-black font-medium bg-black/[0.05]'
                          : 'text-white font-medium bg-white/[0.06]'
                        : isLight
                          ? 'text-black/65 hover:text-black hover:bg-black/[0.04]'
                          : 'text-white/60 hover:text-white hover:bg-white/[0.05]'
                    }`}
                  >
                    <span>Default model</span>
                    {setupModel === '' && <Check size={12} />}
                  </button>
                  {(activeSetupProvider?.models || []).map((m) => {
                    const active = setupModel === m.id;
                    return (
                      <button
                        key={m.id}
                        type="button"
                        onClick={() => {
                          onSetupModelChange(m.id);
                          setOpenPopover(null);
                        }}
                        className={`w-full px-2.5 py-1.5 rounded-[9px] flex items-center justify-between gap-2 text-left text-[12px] cursor-pointer transition-colors ${
                          active
                            ? isLight
                              ? 'text-black font-medium bg-black/[0.05]'
                              : 'text-white font-medium bg-white/[0.06]'
                            : isLight
                              ? 'text-black/65 hover:text-black hover:bg-black/[0.04]'
                              : 'text-white/60 hover:text-white hover:bg-white/[0.05]'
                        }`}
                      >
                        <span className="truncate">{m.label || m.id}</span>
                        {active && <Check size={12} className="shrink-0" />}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            {/* Floating Account Selector Popover */}
            {openPopover === 'account' && setupAccounts.length > 0 && (
              <div
                className={`absolute bottom-full left-0 mb-2 min-w-[230px] max-w-[300px] rounded-[14px] backdrop-blur-2xl border shadow-2xl p-1.5 z-30 ${
                  isLight
                    ? 'bg-white/95 border-black/[0.09]'
                    : 'bg-[#141518]/95 border-white/[0.09]'
                }`}
              >
                <div className="max-h-[220px] overflow-y-auto space-y-0.5">
                  <button
                    type="button"
                    onClick={() => {
                      onSetupAccountChange('');
                      setOpenPopover(null);
                    }}
                    className={`w-full px-2.5 py-1.5 rounded-[9px] flex items-center justify-between gap-2 text-left text-[12px] cursor-pointer transition-colors ${
                      setupAccount === ''
                        ? isLight
                          ? 'text-black font-medium bg-black/[0.05]'
                          : 'text-white font-medium bg-white/[0.06]'
                        : isLight
                          ? 'text-black/65 hover:text-black hover:bg-black/[0.04]'
                          : 'text-white/60 hover:text-white hover:bg-white/[0.05]'
                    }`}
                  >
                    <span>Auto (default)</span>
                    {setupAccount === '' && <Check size={12} className="shrink-0" />}
                  </button>
                  {setupAccounts.map((acc) => {
                    const active = setupAccount === acc.id;
                    const accWithEmail = acc as { id: string; name: string; email?: string };
                    const secondary = accWithEmail.email || (acc.name && acc.id !== acc.name ? acc.id : '');
                    return (
                      <button
                        key={acc.id}
                        type="button"
                        onClick={() => {
                          onSetupAccountChange(acc.id);
                          setOpenPopover(null);
                        }}
                        className={`w-full px-2.5 py-1.5 rounded-[9px] flex items-center justify-between gap-3 text-left text-[12px] cursor-pointer transition-colors ${
                          active
                            ? isLight
                              ? 'text-black font-medium bg-black/[0.05]'
                              : 'text-white font-medium bg-white/[0.06]'
                            : isLight
                              ? 'text-black/65 hover:text-black hover:bg-black/[0.04]'
                              : 'text-white/60 hover:text-white hover:bg-white/[0.05]'
                        }`}
                      >
                        <span className="min-w-0">
                          <span className="block truncate">{acc.name || acc.id}</span>
                          {secondary && (
                            <span className={`block truncate text-[10.5px] font-normal ${muted}`}>
                              {secondary}
                            </span>
                          )}
                        </span>
                        {active && <Check size={12} className="shrink-0" />}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            <textarea
              ref={setupTextareaRef}
              rows={1}
              value={setupInput}
              disabled={setupBusy}
              onChange={(e) => {
                setSetupInput(e.target.value);
                resizeTextarea(e.currentTarget);
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  const text = setupInput.trim();
                  if (!text || setupBusy) return;
                  setSetupInput('');
                  onSendSetupMessage(text);
                }
              }}
              placeholder={setupBusy ? 'Waiting for reply…' : 'Describe your bot or answer above…'}
              className={`w-full max-h-[160px] overflow-y-auto bg-transparent outline-none resize-none text-[13px] leading-[1.45] ${fg} ${
                isLight ? 'placeholder:text-black/35' : 'placeholder:text-white/30'
              }`}
            />

            <div className="flex items-center justify-between gap-3 pt-2">
              <div className="flex items-center gap-1.5 min-w-0">
                <button
                  type="button"
                  onClick={() => setOpenPopover((p) => (p === 'model' ? null : 'model'))}
                  className={`flex items-center gap-1.5 text-[11.5px] cursor-pointer transition-colors truncate ${
                    openPopover === 'model'
                      ? fg
                      : isLight
                        ? 'text-black/55 hover:text-black/90'
                        : 'text-white/55 hover:text-white/90'
                  }`}
                >
                  <ProviderLogo driver={activeSetupProvider?.driver || setupDriver} isLight={isLight} size={14} />
                  <span className="truncate max-w-[190px]">{activeSetupModelLabel}</span>
                  <ChevronDown size={12} className="opacity-55 shrink-0" />
                </button>

                {setupAccounts.length > 0 && (
                  <>
                    <span className={`text-[11.5px] ${muted}`}>·</span>
                    <button
                      type="button"
                      onClick={() => setOpenPopover((p) => (p === 'account' ? null : 'account'))}
                      className={`flex items-center gap-1 text-[11.5px] cursor-pointer transition-colors truncate ${
                        openPopover === 'account'
                          ? fg
                          : isLight
                            ? 'text-black/55 hover:text-black/90'
                            : 'text-white/55 hover:text-white/90'
                      }`}
                    >
                      <span className="truncate max-w-[150px]">{activeSetupAccountLabel}</span>
                      <ChevronDown size={12} className="opacity-55 shrink-0" />
                    </button>
                  </>
                )}
              </div>

              <button
                type="submit"
                disabled={!setupInput.trim() || setupBusy}
                aria-label="Send message"
                className={`w-7 h-7 rounded-full flex items-center justify-center transition-opacity cursor-pointer shrink-0 disabled:opacity-25 ${
                  isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
                }`}
              >
                <ArrowUp size={14} strokeWidth={2.2} />
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Bottom Steer / Run Composer */}
      {selectedBot && !creating && (() => {
        const botProvider = providers.find((p) => p.driver === selectedBot.driver);
        const botModelLabel = selectedBot.model
          ? botProvider?.models?.find((m) => m.id === selectedBot.model)?.label || selectedBot.model
          : `${botProvider?.label || selectedBot.driver} · Default`;
        const botAccountIds =
          Array.isArray(selectedBot.accountIds) && selectedBot.accountIds.length > 0
            ? selectedBot.accountIds
            : selectedBot.account
              ? [selectedBot.account]
              : [];
        const botAccountLabel =
          botAccountIds.length > 1
            ? `${botAccountIds.length} accounts`
            : botAccountIds.length === 1
              ? botProvider?.accounts?.find((a) => a.id === botAccountIds[0])?.name || botAccountIds[0]
              : '';

        return (
          <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const text = promptInput.trim();
                if (!text) return;
                onTriggerRun(selectedBot.id, text);
              }}
              className={`rounded-[18px] px-4 pt-3 pb-2.5 backdrop-blur-xl border ${
                isLight
                  ? 'bg-white/90 border-black/[0.08] shadow-[0_12px_36px_rgba(0,0,0,0.08)]'
                  : 'bg-[#141518]/90 border-white/[0.08] shadow-[0_12px_36px_rgba(0,0,0,0.45)]'
              }`}
            >
              <textarea
                ref={runTextareaRef}
                rows={1}
                value={promptInput}
                onChange={(e) => {
                  onPromptInputChange(e.target.value);
                  resizeTextarea(e.currentTarget);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    const text = promptInput.trim();
                    if (!text) return;
                    onTriggerRun(selectedBot.id, text);
                  }
                }}
                placeholder={`Give ${selectedBot.name} a task…`}
                className={`w-full max-h-[160px] overflow-y-auto bg-transparent outline-none resize-none text-[13px] leading-[1.45] ${fg} ${
                  isLight ? 'placeholder:text-black/35' : 'placeholder:text-white/30'
                }`}
              />
              <div className="flex items-center justify-between gap-3 pt-2">
                <div className={`flex items-center gap-1.5 min-w-0 text-[11.5px] ${muted}`}>
                  <ProviderLogo driver={selectedBot.driver} isLight={isLight} size={13} />
                  <span className="truncate max-w-[200px]">{botModelLabel}</span>
                  {botAccountLabel && (
                    <>
                      <span>·</span>
                      <span className="truncate max-w-[150px]">{botAccountLabel}</span>
                    </>
                  )}
                </div>
                <button
                  type="submit"
                  disabled={!promptInput.trim()}
                  aria-label="Run task"
                  className={`w-7 h-7 rounded-full flex items-center justify-center transition-opacity cursor-pointer shrink-0 disabled:opacity-25 ${
                    isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
                  }`}
                >
                  <ArrowUp size={14} strokeWidth={2.2} />
                </button>
              </div>
            </form>
          </div>
        );
      })()}
    </main>

    {selectedBot && !creating && inspectedRun && (
      <BotTaskPane
        isLight={isLight}
        bot={selectedBot}
        run={inspectedRun}
        events={liveEventsByRun[inspectedRun.id] || loadedTranscripts[inspectedRun.id] || []}
        parkedInputs={parkedInputs}
        diff={diffsByRun[inspectedRun.id]}
        worktreeBusy={worktreeActionBusy === inspectedRun.id}
        onClose={() => setInspectedRunId(null)}
        onCancelRun={onCancelRun}
        onMerge={(r, push) => void handleMerge(r, push)}
        onDiscard={(r) => void handleDiscard(r)}
        onRespondParked={onResolveParked}
        onAlwaysAllowRule={onAlwaysAllowRule}
      />
    )}
    </div>
  );
};
