import React, { Suspense, useEffect, useRef, useState } from 'react';
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronRight,
  GitBranch,
  GitMerge,
  Square,
  Trash2,
  X,
} from '../common/icons';
import type { session } from '../../../wailsjs/go/models';
import { NotchMorphPill, UsageDriverName } from '../common/NotchUsageRing';
import { ScrollArea } from '../common/ScrollArea';
import { GlassInput } from '../layout/GlassInput';
import { useAttachments } from '../common/useAttachments';
import { MarkdownText } from '../agent-session/MarkdownText';
import { MediaBlock } from '../agent-session/MediaBlock';
import { openArtifact } from '../overlay/artifactStore';
import { BotAvatar } from './BotAvatar';
import { BotApprovalCard } from './BotApprovalCard';
import { BotFileChips } from './BotFileChips';
import { BotTaskPane } from './BotTaskPane';
import { buildBotThreadTurns, formatSeparatorTime, matchesQuickReply } from './botThreadLogic';
import { friendlyLiveStatus } from './stepWords';

const AgentBrowserView = React.lazy(() =>
  import('../agent-session/AgentBrowserView').then((m) => ({ default: m.AgentBrowserView })),
);
import {
  BotDelegationModel,
  BotFileRef,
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
  at?: string;
}

function formatShortTime(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function stripBotConfigJson(text: string, streaming = false): string {
  let out = text.replace(/```(?:json|bot-config)?\s*\{[\s\S]*?\}\s*```/gi, '');
  if (streaming) {
    out = out.replace(/```(?:json|bot-config)?\s*(?:\{[\s\S]*)?$/gi, '');
  }
  return out.trim();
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
  setupStatus?: string;
  setupBusy: boolean;
  setupDriver: string;
  setupModel: string;
  setupAccount: string;
  setupProposal: ParsedBotSetupProposal | null;
  showSetupInspector: boolean;
  showBotInspector?: boolean;
  saving: boolean;
  usageReport?: session.UsageReport | null;
  usageError?: string | null;
  onUsageOpenChange?: (open: boolean) => void;
  onSetupDriverChange: (driver: string) => void;
  onSetupModelChange: (model: string) => void;
  onSetupAccountChange: (account: string) => void;
  onSendSetupMessage: (text: string, override?: { driver?: string; model?: string; account?: string }) => void;
  onToggleSetupInspector: () => void;
  onToggleBotInspector?: () => void;
  onCreateFromProposal: (proposal: ParsedBotSetupProposal) => void;
  onResetSetup?: () => void;
  runs: BotRunModel[];
  delegations?: BotDelegationModel[];
  parkedInputs: ParkedInputModel[];
  liveEventsByRun: Record<string, RunEventModel[]>;
  promptInput: string;
  errorMsg: string | null;
  onDismissError: () => void;
  onPromptInputChange: (v: string) => void;
  onSelectBot: (botId: string) => void;
  onToggleBotEnabled?: (botId: string, enabled: boolean) => void;
  onToggleGlobalPause?: () => void;
  onTriggerRun: (botId: string, prompt: string, files?: BotFileRef[]) => Promise<boolean> | void;
  onCancelRun: (runId: string) => void;
  onStopAllRuns?: (botId: string) => void;
  onResolveParked: (runId: string, requestId: string, decision: string, answers: string[]) => void;
  onAlwaysAllowRule?: (runId: string, requestId: string) => Promise<void> | void;
  onResolveOfflineNeedsInput: (runId: string, approve: boolean) => void;
  onCancelQuotaResume: (id: string) => void;
  onSteerQueuedRun?: (runId: string) => void;
  onCompactSession?: (botId: string) => void;
  onResetSession?: (botId: string) => void;
  onRefresh: () => void;
}

const STATUS_HOLD_MS = 6000;
const LONG_TURN_MS = 15_000;
const ROTATE_MS = 8000;

function seedHash(text: string): number {
  let h = 2166136261;
  for (let i = 0; i < text.length; i++) {
    h = Math.imul(h ^ text.charCodeAt(i), 16777619);
  }
  return h >>> 0;
}

const SmoothedShimmerStatus: React.FC<{
  label?: string;
  group?: string;
  phrases?: readonly string[];
  customLabel?: string | null;
  seed?: string;
  startedAt?: number;
  lastEventAt?: number;
  isLight: boolean;
  className?: string;
}> = ({
  label,
  group = 'thinking',
  phrases,
  customLabel,
  seed = 'status',
  startedAt,
  lastEventAt,
  isLight,
  className,
}) => {
  const pool = phrases && phrases.length > 0 ? phrases : [label || 'Thinking'];
  const effectiveGroup = customLabel ? 'custom' : label !== undefined ? `label:${label}` : group;
  const initialText = customLabel || label || pool[0] || 'Thinking';

  const [shown, setShown] = useState<{ group: string; text: string; step: number }>({
    group: effectiveGroup,
    text: initialText,
    step: 0,
  });
  const shownAtRef = useRef(Date.now());
  const mountAtRef = useRef(startedAt || Date.now());
  const [, setTick] = useState(0);

  useEffect(() => {
    if (startedAt) mountAtRef.current = startedAt;
  }, [startedAt]);

  useEffect(() => {
    const targetText = customLabel || label || pool[0] || 'Thinking';
    const isSameGroup = effectiveGroup === shown.group;
    // Never flicker text while staying inside the same coarse activity group.
    if (isSameGroup && !customLabel && label === undefined) return;
    if (isSameGroup && targetText === shown.text) return;

    const now = Date.now();
    const elapsedSinceShown = now - shownAtRef.current;
    const isLeavingPlain = shown.group === 'thinking' && effectiveGroup !== 'thinking';
    const hold = isLeavingPlain ? 900 : STATUS_HOLD_MS;
    const remaining = Math.max(0, hold - elapsedSinceShown);

    const timer = window.setTimeout(() => {
      shownAtRef.current = Date.now();
      setShown({ group: effectiveGroup, text: targetText, step: 0 });
    }, remaining);
    return () => window.clearTimeout(timer);
  }, [effectiveGroup, customLabel, label, pool, shown.group, shown.text]);

  useEffect(() => {
    if (customLabel || label !== undefined || pool.length < 2) return;
    const now = Date.now();
    const turnElapsed = now - mountAtRef.current;
    const nextAt = Math.max(
      mountAtRef.current + LONG_TURN_MS,
      shownAtRef.current + ROTATE_MS,
    );
    const delay = Math.max(250, nextAt - now);
    const timer = window.setTimeout(() => {
      const nextStep = shown.step + 1;
      const idx = (seedHash(`${seed}|${effectiveGroup}`) + nextStep) % pool.length;
      const candidate = pool[idx] === shown.text ? pool[(idx + 1) % pool.length] : pool[idx];
      if (candidate && candidate !== shown.text) {
        shownAtRef.current = Date.now();
        setShown({ group: effectiveGroup, text: candidate, step: nextStep });
      }
    }, turnElapsed >= LONG_TURN_MS ? ROTATE_MS : delay);
    return () => window.clearTimeout(timer);
  }, [customLabel, label, pool, seed, effectiveGroup, shown.step, shown.text]);

  useEffect(() => {
    if (!lastEventAt) return;
    const id = window.setInterval(() => setTick((t) => t + 1), 30_000);
    return () => window.clearInterval(id);
  }, [lastEventAt]);

  const quietMins =
    lastEventAt && Date.now() - lastEventAt > 60_000
      ? Math.floor((Date.now() - lastEventAt) / 60_000)
      : 0;
  const muted = isLight ? 'text-black/45' : 'text-white/40';

  return (
    <span className={`inline-flex items-center text-[12px] min-w-0 ${muted} ${className || ''}`}>
      <span className="truncate bot-shimmer-text">{shown.text}</span>
      {quietMins > 0 && (
        <span className="shrink-0 opacity-75"> · quiet {quietMins}m</span>
      )}
    </span>
  );
};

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
  setupStatus = '',
  setupBusy,
  setupDriver,
  setupModel,
  setupAccount,
  setupProposal,
  showSetupInspector: _showSetupInspector,
  showBotInspector: _showBotInspector = false,
  saving,
  usageReport = null,
  usageError = null,
  onUsageOpenChange,
  onSetupDriverChange,
  onSetupModelChange,
  onSetupAccountChange,
  onSendSetupMessage,
  onToggleSetupInspector: _onToggleSetupInspector,
  onToggleBotInspector,
  onCreateFromProposal,
  onResetSetup,
  runs,
  delegations = [],
  parkedInputs,
  liveEventsByRun,
  promptInput,
  errorMsg,
  onDismissError,
  onPromptInputChange,
  onSelectBot,
  onToggleBotEnabled,
  onToggleGlobalPause,
  onTriggerRun,
  onCancelRun,
  onStopAllRuns: _onStopAllRuns,
  onResolveParked,
  onAlwaysAllowRule,
  onResolveOfflineNeedsInput,
  onCancelQuotaResume,
  onSteerQueuedRun,
  onCompactSession,
  onResetSession,
  onRefresh,
}) => {
  const [inspectedRunId, setInspectedRunId] = useState<string | null>(null);
  const [parkedIdx, setParkedIdx] = useState(0);
  const [openEarlierByRun, setOpenEarlierByRun] = useState<Record<string, boolean>>({});
  const [openArtifactsByRun, setOpenArtifactsByRun] = useState<Record<string, boolean>>({});
  const [loadedTranscripts, setLoadedTranscripts] = useState<Record<string, RunEventModel[]>>({});
  const [diffsByRun, setDiffsByRun] = useState<Record<string, WorktreeDiffModel>>({});
  const [worktreeActionBusy, setWorktreeActionBusy] = useState<string | null>(null);
  const [worktreeError, setWorktreeError] = useState<string | null>(null);
  const [stageTab, setStageTab] = useState<'runs' | 'browser'>('runs');
  const setupScrollEndRef = useRef<HTMLDivElement>(null);
  const threadScrollEndRef = useRef<HTMLDivElement>(null);
  const composerWrapRef = useRef<HTMLDivElement>(null);

  const handleResolveParked = (
    runId: string,
    requestId: string,
    decision: string,
    answers: string[],
  ) => {
    onResolveParked(runId, requestId, decision, answers);
    setTimeout(() => {
      composerWrapRef.current?.querySelector('textarea')?.focus();
    }, 0);
  };

  useEffect(() => {
    setStageTab('runs');
    setInspectedRunId(null);
    setParkedIdx(0);
  }, [selectedBot?.id, creating]);

  // Preload recent settled run transcripts so messaging bubbles & folded interim updates render cleanly.
  useEffect(() => {
    const api = botsApi();
    if (!api?.GetBotRunTranscript || !selectedBot) return;
    const recent = runs.slice(0, 12);
    recent.forEach((r) => {
      if (r.status === 'running' || (loadedTranscripts[r.id] && loadedTranscripts[r.id].length > 0)) return;
      api
        .GetBotRunTranscript?.(r.id)
        .then((evs) => {
          if (Array.isArray(evs) && evs.length > 0) {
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

  // Auto-load worktree diff for the latest repo run that still has an isolated worktree.
  useEffect(() => {
    const api = botsApi();
    if (!api?.GetBotRunDiff) return;
    const targetRuns = runs.filter((r) => r.worktreePath && r.status === 'completed').slice(0, 1);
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
  const dockedParked = selectedBot
    ? botParked.filter((p) => p.runId !== inspectedRunId)
    : [];
  const safeParkedIdx =
    dockedParked.length > 0 ? Math.min(parkedIdx, dockedParked.length - 1) : 0;
  const activeDockedParked = dockedParked[safeParkedIdx] ?? null;
  const queuedPersonRuns = runs
    .filter((r) => r.status === 'queued' && r.origin === 'person' && r.mode !== 'quick_reply' && !r.parentRunId)
    .slice()
    .sort((a, b) => Date.parse(a.createdAt) - Date.parse(b.createdAt));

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
  const botAttachments = useAttachments(`bot:${selectedBot?.id || 'none'}`);
  const selectedDigestStatus = selectedBot
    ? overview.digest.find((r) => r.botId === selectedBot.id)?.status
    : undefined;
  const headerAvatarStatus = anyActiveRun ? 'running' : selectedDigestStatus;

  return (
    <div className="flex-1 min-w-0 h-full flex overflow-hidden">
    <main className="flex-1 min-w-0 h-full flex flex-col relative">
      {selectedBot && !creating && (
        <>
          {selectedBot.allowBrowser && (
            <div
              className="absolute top-[19px] left-7 z-[70] flex items-center gap-3 text-[12px]"
              style={{ ['--wails-draggable' as string]: 'no-drag' }}
            >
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
                Chat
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

          <div
            className="absolute top-3 left-1/2 -translate-x-1/2 z-[70] pointer-events-auto"
            style={{ ['--wails-draggable' as string]: 'no-drag' }}
          >
            <NotchMorphPill
              isLight={isLight}
              usageReport={usageReport}
              usageError={usageError}
              defaultDriver={(selectedBot.driver || 'antigravity') as UsageDriverName}
              defaultAccount={selectedBot.accountIds?.[0] || selectedBot.account || 'default'}
              onOpenChange={onUsageOpenChange}
            >
              <button
                type="button"
                onClick={onToggleBotInspector}
                title="Bot settings"
                className="inline-flex items-center gap-2 pl-0.5 pr-1 h-[28px] rounded-full cursor-pointer min-w-0"
              >
                <BotAvatar
                  icon={selectedBot.icon}
                  seed={selectedBot.id}
                  size={20}
                  status={headerAvatarStatus}
                  showStateBadge
                />
                <span className={`text-[13.5px] font-medium truncate max-w-[190px] ${fg}`}>
                  {selectedBot.name}
                </span>
              </button>
            </NotchMorphPill>
          </div>
        </>
      )}
      <ScrollArea className="flex-1 min-h-0">
        <div className={`max-w-[720px] mx-auto px-7 space-y-6 ${selectedBot && !creating ? 'pt-[60px] pb-6' : 'pt-14 pb-6'}`}>
          {!selectedBot && !creating && (errorMsg || worktreeError) && (
            <div className={`flex items-center justify-between gap-2 text-[12px] px-1 py-1 ${isLight ? 'text-black/75' : 'text-white/75'}`}>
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
                  <div className={`grid grid-cols-[145px_1fr_110px_64px] gap-4 pb-2 text-[11.5px] items-center ${muted}`}>
                    <span>bot</span>
                    <span>did</span>
                    <span>needs you</span>
                    <span className="text-right">
                      {onToggleGlobalPause && (
                        <button
                          type="button"
                          onClick={onToggleGlobalPause}
                          className={`cursor-pointer transition-colors ${
                            overview.globalPaused
                              ? isLight
                                ? 'text-black font-medium'
                                : 'text-white font-medium'
                              : isLight
                                ? 'text-black/40 hover:text-black/75'
                                : 'text-white/40 hover:text-white/75'
                          }`}
                        >
                          {overview.globalPaused ? 'Resume routines' : 'Pause routines'}
                        </button>
                      )}
                    </span>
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
                      <div
                        key={row.botId}
                        className={`group w-full grid grid-cols-[145px_1fr_110px_64px] gap-4 py-2.5 items-center text-left text-[12.5px] transition-colors ${
                          isLight ? 'hover:bg-black/[0.03]' : 'hover:bg-white/[0.03]'
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => onSelectBot(row.botId)}
                          className={`font-medium truncate text-left cursor-pointer ${fg}`}
                        >
                          {row.botName}
                        </button>
                        <button
                          type="button"
                          onClick={() => onSelectBot(row.botId)}
                          className={`truncate text-left cursor-pointer ${subtle}`}
                        >
                          {!row.enabled ? 'Paused' : row.lastDid}
                        </button>
                        <button
                          type="button"
                          onClick={() => onSelectBot(row.botId)}
                          className={`truncate text-left cursor-pointer ${row.needsYou !== 'No' ? fg : muted}`}
                        >
                          {row.needsYou}
                        </button>
                        <div className="text-right">
                          {onToggleBotEnabled && (
                            <button
                              type="button"
                              onClick={() => onToggleBotEnabled(row.botId, !row.enabled)}
                              className={`text-[11.5px] cursor-pointer transition-opacity ${
                                !row.enabled
                                  ? isLight
                                    ? 'text-black font-medium opacity-100'
                                    : 'text-white font-medium opacity-100'
                                  : isLight
                                    ? 'text-black/40 hover:text-black opacity-0 group-hover:opacity-100'
                                    : 'text-white/40 hover:text-white opacity-0 group-hover:opacity-100'
                              }`}
                            >
                              {row.enabled ? 'Pause' : 'Resume'}
                            </button>
                          )}
                        </div>
                      </div>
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
              if (isEmptySetup) {
                return (
                  <div className="space-y-6">
                    <div className="py-14 flex flex-col items-center text-center">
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
                      <div className="mt-6 w-full max-w-[420px] space-y-1">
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
                      </div>
                    </div>
                    {onResetSetup && (visibleMessages.length > 0 || setupProposal !== null || setupBusy) && (
                      <button
                        type="button"
                        onClick={onResetSetup}
                        className={`text-[12px] cursor-pointer transition-colors shrink-0 ${
                          isLight
                            ? 'text-black/40 hover:text-black/75'
                            : 'text-white/40 hover:text-white/75'
                        }`}
                      >
                        Start over
                      </button>
                    )}
                  </div>

                  {/* Conversational Setup Messages */}
                  <div className="space-y-5">
                    {visibleMessages.map((msg, idx) => {
                      const parsed =
                        msg.role === 'assistant' ? parseBotSetupConfig(msg.text, draft.cwd) : null;
                      const displayText = parsed ? stripBotConfigJson(msg.text) : msg.text;
                      const quickOptions =
                        msg.role === 'assistant' && !parsed && idx === lastAssistantIdx && !setupBusy
                          ? extractLetteredOptions(msg.text)
                          : [];
                      const timeLabel = formatShortTime(msg.at);
                      return (
                        <div key={msg.id} className="space-y-3">
                          {msg.role === 'user' ? (
                            <div className="flex flex-col items-end gap-1">
                              <div
                                className={`max-w-[80%] min-w-0 px-3.5 py-2 rounded-[16px] text-[13px] leading-relaxed select-text whitespace-pre-wrap [overflow-wrap:anywhere] ${
                                  isLight ? 'bg-black/[0.06] text-black/90' : 'bg-white/[0.08] text-white/90'
                                }`}
                              >
                                {msg.text}
                              </div>
                              {timeLabel && (
                                <span className={`text-[10px] px-1 tabular-nums ${muted}`}>{timeLabel}</span>
                              )}
                            </div>
                          ) : (
                            <div className="flex items-start gap-3">
                              <div className="pt-0.5 shrink-0">
                                <BotAvatar icon={draft.icon} seed={draft.name || 'new-bot'} size={20} />
                              </div>
                              <div className="min-w-0 flex-1 space-y-2">
                                {displayText && (
                                  <div className={`text-[13px] leading-relaxed select-text min-w-0 [overflow-wrap:anywhere] ${fg}`}>
                                    <MarkdownText content={displayText} />
                                  </div>
                                )}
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
                                {timeLabel && (
                                  <div className={`text-[10px] tabular-nums ${muted}`}>{timeLabel}</div>
                                )}
                              </div>
                            </div>
                          )}

                          {parsed && (
                            <div className={`ml-8 px-4 py-3 rounded-[12px] flex items-center justify-between gap-3 ${cardBg}`}>
                              <div className="flex items-center gap-2.5 min-w-0">
                                <BotAvatar icon={parsed.bot.icon} seed={parsed.bot.name} size={22} />
                                <div className="min-w-0">
                                  <div className={`text-[13px] font-medium truncate ${fg}`}>
                                    {parsed.bot.name}
                                  </div>
                                  <div className={`text-[11px] truncate ${muted}`}>
                                    {parsed.bot.driver}
                                    {parsed.bot.model ? ` · ${parsed.bot.model}` : ''}
                                    {parsed.trigger?.label ? ` · ${parsed.trigger.label}` : ''}
                                  </div>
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
                          )}
                        </div>
                      );
                    })}

                    {setupBusy && (() => {
                      const streamingDisplay = setupStreamingText
                        ? stripBotConfigJson(setupStreamingText, true)
                        : '';
                      return (
                        <div className="flex items-start gap-3">
                          <div className="pt-0.5 shrink-0">
                            <BotAvatar icon={draft.icon} seed={draft.name || 'new-bot'} size={20} status="running" />
                          </div>
                          <div className={`min-w-0 flex-1 text-[13px] leading-relaxed select-text [overflow-wrap:anywhere] ${fg}`}>
                            {streamingDisplay ? (
                              <MarkdownText content={streamingDisplay} />
                            ) : (
                              <SmoothedShimmerStatus
                                label={setupStatus || (setupStreamingText ? 'Preparing bot…' : 'Thinking…')}
                                isLight={isLight}
                              />
                            )}
                          </div>
                        </div>
                      );
                    })()}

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
                    <div className="py-16" />
                  ) : (
                    threadTurns.map((turn) => {
                      const { run } = turn;
                      const diff = diffsByRun[run.id];
                      const earlierOpen = Boolean(openEarlierByRun[run.id]);
                      const hasInterim = turn.earlierSegments.length > 0;
                      const userBubbleBg = isLight
                        ? 'bg-black text-white'
                        : 'bg-white/[0.12] text-white/95';
                      const botBubbleBg = isLight
                        ? 'bg-black/[0.055] text-black/90'
                        : 'bg-[#1c1c1f] text-white/90 shadow-[inset_0_1px_0_rgba(255,255,255,0.04)]';

                      return (
                        <div key={run.id} className="space-y-3">
                          {turn.showDateSeparator && (
                            <div className={`text-center text-[11px] py-1.5 ${muted}`}>
                              {formatSeparatorTime(run.createdAt)}
                            </div>
                          )}

                          {/* Right-aligned User Bubble */}
                          {(turn.userPrompt || turn.userFiles.length > 0) ? (
                            <div className="group flex flex-col items-end gap-1">
                              <BotFileChips files={turn.userFiles} isLight={isLight} align="end" />
                              {turn.userPrompt && (
                                <div
                                  className={`max-w-[min(560px,78%)] min-w-0 px-3.5 py-2 rounded-[18px] text-[14px] leading-[1.42] whitespace-pre-wrap select-text [overflow-wrap:anywhere] ${userBubbleBg}`}
                                >
                                  {turn.userPrompt}
                                </div>
                              )}
                              {turn.reactions && turn.reactions.length > 0 && (
                                <div className="flex items-center gap-1 -mt-0.5 px-1">
                                  {turn.reactions.map((emoji, rIdx) => (
                                    <span
                                      key={`${emoji}-${rIdx}`}
                                      className={`text-[12px] leading-none px-1.5 py-0.5 rounded-full ${
                                        isLight ? 'bg-black/[0.06]' : 'bg-white/[0.06]'
                                      }`}
                                    >
                                      {emoji}
                                    </span>
                                  ))}
                                </div>
                              )}
                            </div>
                          ) : null}

                          {/* Folded overflow updates (only shown when a long run produced >4 bubbles) */}
                          {hasInterim && (
                            <div className="space-y-1">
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
                                <div className="space-y-1">
                                  {turn.earlierSegments.map((seg) => (
                                    <div key={seg.key} className="flex justify-start">
                                      <div
                                        className={`max-w-[min(560px,78%)] min-w-0 px-3.5 py-2 rounded-[18px] text-[13px] leading-[1.42] select-text [overflow-wrap:anywhere] ${botBubbleBg} opacity-80`}
                                      >
                                        <MarkdownText content={seg.text} />
                                      </div>
                                    </div>
                                  ))}
                                </div>
                              )}
                            </div>
                          )}

                          {/* Stacked DuskBot-style Reply Bubbles */}
                          {(turn.visibleBubbles.length > 0 || turn.mediaBatches.length > 0 || run.status === 'failed' || run.status === 'cancelled' || run.status === 'waiting_quota' || run.status === 'queued') && (
                            <div className="group flex flex-col items-start gap-1 min-w-0">
                              {turn.visibleBubbles.map((seg, bIdx) => {
                                const isLast = bIdx === turn.visibleBubbles.length - 1;
                                const cornerClass = isLast ? 'rounded-[18px] rounded-bl-[6px]' : 'rounded-[18px]';
                                return (
                                  <div
                                    key={seg.key}
                                    className={`max-w-[min(560px,78%)] min-w-0 px-3.5 py-[7px] ${cornerClass} text-[14px] leading-[1.42] select-text [overflow-wrap:anywhere] ${botBubbleBg}`}
                                  >
                                    <MarkdownText content={seg.text} />
                                  </div>
                                );
                              })}
                              {turn.mediaBatches.map((batch, mIdx) => (
                                <MediaBlock
                                  key={`${run.id}-media-${mIdx}`}
                                  threadId={run.threadId}
                                  items={batch.items}
                                  caption={batch.caption}
                                />
                              ))}
                              {run.status === 'failed' && (
                                <div
                                  className={`max-w-[min(560px,78%)] min-w-0 px-3.5 py-2 rounded-[14px] text-[12.5px] leading-snug select-text [overflow-wrap:anywhere] ${
                                    isLight ? 'bg-black/[0.06] text-black/80' : 'bg-white/[0.05] text-white/75'
                                  }`}
                                >
                                  {run.errorText || run.summary || 'Run ended unexpectedly'}
                                </div>
                              )}
                              {(run.status === 'queued' || run.status === 'failed' || run.status === 'cancelled' || run.status === 'waiting_quota' || turn.toolCount > 0) && (
                                <div
                                  className={`flex items-center gap-2.5 px-1 text-[10.5px] transition-opacity ${muted} ${
                                    run.status === 'queued' || run.status === 'failed' || run.status === 'cancelled' || run.status === 'waiting_quota' || inspectedRunId === run.id
                                      ? 'opacity-100'
                                      : 'opacity-0 group-hover:opacity-100'
                                  }`}
                                >
                                  {run.status === 'queued' && <span>Up next</span>}
                                  {run.status === 'cancelled' && <span>Stopped</span>}
                                  {run.status === 'waiting_quota' && <span>Paused at quota limit</span>}
                                  {(run.status === 'cancelled' || run.status === 'failed') &&
                                    (turn.userPrompt || run.promptSnapshot || '').trim() && (
                                      <button
                                        type="button"
                                        onClick={() =>
                                          onTriggerRun(selectedBot.id, (turn.userPrompt || run.promptSnapshot).trim())
                                        }
                                        className={`cursor-pointer transition-colors ${
                                          isLight ? 'hover:text-black' : 'hover:text-white'
                                        }`}
                                      >
                                        Retry
                                      </button>
                                    )}
                                  {turn.toolCount > 0 && (
                                    <button
                                      type="button"
                                      onClick={() => inspectRun(run.id)}
                                      className={`cursor-pointer transition-colors ${
                                        isLight ? 'hover:text-black' : 'hover:text-white'
                                      }`}
                                    >
                                      {inspectedRunId === run.id ? 'Hide details' : 'Details'}
                                    </button>
                                  )}
                                </div>
                              )}
                            </div>
                          )}

                          {/* Live Typing Row with DuskBot-style stable shimmer status */}
                          {turn.isLive && !botParked.some((p) => p.runId === run.id) && (
                            <div className="flex items-center justify-between gap-3 px-1">
                              <SmoothedShimmerStatus
                                group={turn.liveActivity.group}
                                phrases={turn.liveActivity.phrases}
                                customLabel={turn.liveActivity.customLabel}
                                seed={run.id}
                                startedAt={Date.parse(run.startedAt || run.createdAt) || undefined}
                                lastEventAt={turn.lastEventAt}
                                isLight={isLight}
                              />
                              <button
                                type="button"
                                onClick={() => onCancelRun(run.id)}
                                className={`cursor-pointer shrink-0 ${muted} hover:text-white`}
                                title="Stop"
                              >
                                <Square size={10} />
                              </button>
                            </div>
                          )}

                          {/* Inline Parallel Worktree Task Cards */}
                          {turn.childTasks.length > 0 && (
                            <div className="space-y-1.5 max-w-[86%]">
                              {turn.childTasks.map((task) => {
                                const taskEvs = liveEventsByRun[task.id] || loadedTranscripts[task.id] || [];
                                const taskLive = task.status === 'running' || task.status === 'needs_input';
                                const taskActivity = friendlyLiveStatus(taskEvs);
                                const taskStep = taskActivity.customLabel || (taskActivity.toolCount > 0 ? taskActivity.phrases[0] : null);
                                const taskSteps = taskActivity.toolCount;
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
                                        ? `${taskStep || 'Working in worktree'}${taskSteps > 0 ? ` · ${taskSteps} steps` : ''}`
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
                                className={`max-w-[84%] min-w-0 px-3.5 py-2 rounded-[14px] text-[12px] leading-relaxed select-text [overflow-wrap:anywhere] ${botBubbleBg}`}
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

                          {/* Touched Files (compact disclosure instead of a wall of inline links) */}
                          {run.artifacts && run.artifacts.length > 0 && (() => {
                            const artifactsOpen = Boolean(openArtifactsByRun[run.id]);
                            if (run.artifacts.length <= 2) {
                              return (
                                <div className="flex flex-wrap gap-2 px-1">
                                  {run.artifacts.map((art) => (
                                    <button
                                      key={art}
                                      type="button"
                                      onClick={() => openArtifact({ path: art })}
                                      className={`text-[11.5px] cursor-pointer transition-colors ${muted} hover:text-white`}
                                    >
                                      {art.split(/[/\\]/).pop()}
                                    </button>
                                  ))}
                                </div>
                              );
                            }
                            return (
                              <div className="px-1 space-y-1">
                                <button
                                  type="button"
                                  onClick={() =>
                                    setOpenArtifactsByRun((prev) => ({ ...prev, [run.id]: !prev[run.id] }))
                                  }
                                  className={`inline-flex items-center gap-1 text-[11.5px] cursor-pointer transition-colors ${muted} hover:text-white`}
                                >
                                  {artifactsOpen ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                                  <span>{run.artifacts.length} files edited</span>
                                </button>
                                {artifactsOpen && (
                                  <div className="flex flex-wrap gap-x-2.5 gap-y-1 pl-4 max-w-[min(560px,80%)]">
                                    {run.artifacts.map((art) => (
                                      <button
                                        key={art}
                                        type="button"
                                        onClick={() => openArtifact({ path: art })}
                                        className={`text-[11px] font-mono cursor-pointer transition-colors ${muted} hover:text-white`}
                                      >
                                        {art.split(/[/\\]/).pop()}
                                      </button>
                                    ))}
                                  </div>
                                )}
                              </div>
                            );
                          })()}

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

                  <div ref={threadScrollEndRef} />
                </div>
                )}
              </>
            )
          )}
        </div>
      </ScrollArea>

      {/* Bottom Setup Chat Composer (shared GlassInput) */}
      {creating && (
        <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto space-y-2">
          {(errorMsg || worktreeError) && (
            <div className={`flex items-center justify-between gap-2 text-[12px] px-1 ${isLight ? 'text-black/75' : 'text-white/75'}`}>
              <span className="min-w-0 truncate">{errorMsg || worktreeError}</span>
              <button
                type="button"
                onClick={() => {
                  onDismissError();
                  setWorktreeError(null);
                }}
                className="cursor-pointer shrink-0 opacity-60 hover:opacity-100"
                aria-label="Dismiss error"
              >
                <X size={13} />
              </button>
            </div>
          )}
          <GlassInput
            isLight={isLight}
            compact
            isBusy={setupBusy}
            activeChatKey="bot-setup"
            activeChatDriver={setupDriver}
            activeChatModel={setupModel}
            activeChatAccount={setupAccount}
            placeholder={setupBusy ? 'Waiting for reply…' : 'Describe your bot…'}
            onSubmit={(prompt, modelId, providerId, accountId) => {
              const text = prompt.trim();
              if (!text || setupBusy) return;
              if (providerId && providerId !== setupDriver) onSetupDriverChange(providerId);
              if (modelId !== undefined && modelId !== setupModel) onSetupModelChange(modelId);
              if (accountId !== undefined && accountId !== setupAccount) onSetupAccountChange(accountId);
              onSendSetupMessage(text, {
                driver: providerId || setupDriver,
                model: modelId ?? setupModel,
                account: accountId ?? setupAccount,
              });
            }}
          />
        </div>
      )}

      {/* Bottom Bot Chat Composer (always open for mid-chat quick questions without interrupting active work) */}
      {selectedBot && !creating && (
        <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto space-y-2">
          {activeDockedParked && (
            <div className="space-y-1">
              {dockedParked.length > 1 && (
                <div className={`flex items-center justify-end gap-2 px-1 text-[11px] tabular-nums ${muted}`}>
                  <button
                    type="button"
                    onClick={() =>
                      setParkedIdx((i) => (i - 1 + dockedParked.length) % dockedParked.length)
                    }
                    className={`cursor-pointer transition-colors px-1 ${
                      isLight ? 'hover:text-black' : 'hover:text-white'
                    }`}
                    aria-label="Previous approval"
                  >
                    ‹
                  </button>
                  <span>
                    {safeParkedIdx + 1} / {dockedParked.length}
                  </span>
                  <button
                    type="button"
                    onClick={() => setParkedIdx((i) => (i + 1) % dockedParked.length)}
                    className={`cursor-pointer transition-colors px-1 ${
                      isLight ? 'hover:text-black' : 'hover:text-white'
                    }`}
                    aria-label="Next approval"
                  >
                    ›
                  </button>
                </div>
              )}
              <BotApprovalCard
                key={activeDockedParked.requestId}
                isLight={isLight}
                botName={selectedBot.name}
                input={activeDockedParked}
                onRespond={handleResolveParked}
                onAlwaysAllowRule={onAlwaysAllowRule}
              />
            </div>
          )}

          {queuedPersonRuns.length > 0 && (
            <div className="space-y-1 px-1">
              {queuedPersonRuns.map((r) => {
                const alreadySent = runs.some((qr) => matchesQuickReply(r, qr));
                const previewText =
                  r.promptSnapshot || (r.files?.length ? 'Attached file' : 'Queued message');
                return (
                  <div
                    key={r.id}
                    className={`flex items-center justify-between gap-3 py-0.5 text-[11.5px] ${muted}`}
                  >
                    <span className={`truncate min-w-0 ${subtle}`}>
                      {alreadySent && <span className={`${muted} mr-1.5`}>Up next ·</span>}
                      {previewText}
                    </span>
                    <div className="flex items-center gap-2.5 shrink-0">
                      {onSteerQueuedRun && (
                        <button
                          type="button"
                          onClick={() => onSteerQueuedRun(r.id)}
                          className={`cursor-pointer transition-colors ${
                            isLight ? 'hover:text-black' : 'hover:text-white'
                          }`}
                        >
                          {anyActiveRun ? 'Steer' : 'Run now'}
                        </button>
                      )}
                      {!alreadySent && (
                        <button
                          type="button"
                          onClick={() => {
                            onCancelRun(r.id);
                            window.dispatchEvent(
                              new CustomEvent('orchestrator:insert-composer-text', {
                                detail: { text: r.promptSnapshot },
                              }),
                            );
                          }}
                          className={`cursor-pointer transition-colors ${
                            isLight ? 'hover:text-black' : 'hover:text-white'
                          }`}
                        >
                          Edit
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => onCancelRun(r.id)}
                        aria-label="Remove queued message"
                        className={`cursor-pointer transition-colors text-[13px] leading-none ${
                          isLight ? 'hover:text-black' : 'hover:text-white'
                        }`}
                      >
                        ×
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          <div ref={composerWrapRef} className="space-y-2">
            {(errorMsg || worktreeError) && (
              <div className={`flex items-center justify-between gap-2 text-[12px] px-1 ${isLight ? 'text-black/75' : 'text-white/75'}`}>
                <span className="min-w-0 truncate">{errorMsg || worktreeError}</span>
                <button
                  type="button"
                  onClick={() => {
                    onDismissError();
                    setWorktreeError(null);
                  }}
                  className="cursor-pointer shrink-0 opacity-60 hover:opacity-100"
                  aria-label="Dismiss error"
                >
                  <X size={13} />
                </button>
              </div>
            )}
            <GlassInput
              isLight={isLight}
              compact
              isBusy={false}
              activeChatKey={`bot:${selectedBot.id}`}
              hideModelPicker
              attachments={botAttachments}
              placeholder={
                dockedParked.length > 0
                  ? 'Answer the question above…'
                  : anyActiveRun
                    ? `Ask ${selectedBot.name} while it works…`
                    : `Message ${selectedBot.name}…`
              }
              onSubmit={async (prompt) => {
                const text = prompt.trim();
                const files = botAttachments.items.map((a) => ({
                  path: a.path,
                  mime: a.mime,
                  name: a.name,
                }));
                if (!text && files.length === 0) return;
                if (text === '/compact' && files.length === 0) {
                  onCompactSession?.(selectedBot.id);
                  return;
                }
                if (text === '/new' && files.length === 0) {
                  onResetSession?.(selectedBot.id);
                  return;
                }
                const ok = await onTriggerRun(selectedBot.id, text, files.length > 0 ? files : undefined);
                if (ok !== false) {
                  if (files.length > 0) botAttachments.release();
                } else if (text) {
                  window.dispatchEvent(
                    new CustomEvent('orchestrator:insert-composer-text', {
                      detail: { text, chatKey: `bot:${selectedBot.id}` },
                    }),
                  );
                }
              }}
            />
          </div>
        </div>
      )}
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
        onRespondParked={handleResolveParked}
        onAlwaysAllowRule={onAlwaysAllowRule}
      />
    )}
    </div>
  );
};
