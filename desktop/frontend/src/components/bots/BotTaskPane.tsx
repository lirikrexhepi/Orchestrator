import React, { useEffect, useState } from 'react';
import { GitBranch, GitMerge, Square, Trash2, X } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { MarkdownText } from '../agent-session/MarkdownText';
import { openArtifact } from '../overlay/artifactStore';
import { BotApprovalCard } from './BotApprovalCard';
import {
  BotModel,
  BotRunModel,
  ParkedInputModel,
  RunEventModel,
  WorktreeDiffModel,
  botsApi,
} from './types';

interface BotTaskPaneProps {
  isLight: boolean;
  bot: BotModel;
  run: BotRunModel;
  events: RunEventModel[];
  parkedInputs: ParkedInputModel[];
  diff?: WorktreeDiffModel;
  worktreeBusy: boolean;
  onClose: () => void;
  onCancelRun: (runId: string) => void;
  onMerge: (run: BotRunModel, push: boolean) => void;
  onDiscard: (run: BotRunModel) => void;
  onRespondParked: (runId: string, requestId: string, decision: string, answers: string[]) => void;
  onAlwaysAllowRule?: (runId: string, requestId: string) => Promise<void> | void;
}

export const BotTaskPane: React.FC<BotTaskPaneProps> = ({
  isLight,
  bot,
  run,
  events,
  parkedInputs,
  diff,
  worktreeBusy,
  onClose,
  onCancelRun,
  onMerge,
  onDiscard,
  onRespondParked,
  onAlwaysAllowRule,
}) => {
  const [loaded, setLoaded] = useState<RunEventModel[] | null>(null);

  useEffect(() => {
    setLoaded(null);
    if (events.length > 0) return;
    botsApi()
      ?.GetBotRunTranscript?.(run.id)
      .then((evs) => {
        if (Array.isArray(evs)) setLoaded(evs);
      })
      .catch(() => {});
  }, [run.id, events.length]);

  const transcript = events.length > 0 ? events : loaded || [];
  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const panelBg = isLight ? 'bg-[#f4f4f7]/80' : 'bg-[#101012]/92';
  const isLive = run.status === 'running' || run.status === 'needs_input';

  const runParked = parkedInputs.filter((p) => p.runId === run.id);

  // Merge consecutive message deltas for clean inspection.
  const collapsed: RunEventModel[] = [];
  for (const ev of transcript) {
    if (
      ev.kind === 'message' &&
      collapsed.length > 0 &&
      collapsed[collapsed.length - 1].kind === 'message' &&
      collapsed[collapsed.length - 1].segment === ev.segment
    ) {
      const prev = collapsed[collapsed.length - 1];
      collapsed[collapsed.length - 1] = { ...prev, text: (prev.text || '') + (ev.text || '') };
    } else {
      collapsed.push(ev);
    }
  }

  return (
    <aside className={`w-[360px] shrink-0 h-full border-l flex flex-col ${hairline} ${panelBg}`}>
      <div className={`px-4 py-3 border-b flex items-start justify-between gap-2 ${hairline}`}>
        <div className="min-w-0">
          <div className={`text-[13px] font-medium truncate ${fg}`}>
            {run.taskTitle || run.summary || 'Task inspector'}
          </div>
          <div className={`text-[11px] mt-0.5 flex flex-wrap items-center gap-1.5 ${muted}`}>
            <span>{run.status}</span>
            {run.branchName && (
              <>
                <span>·</span>
                <span className="inline-flex items-center gap-1 font-mono">
                  <GitBranch size={10} />
                  {run.branchName}
                </span>
              </>
            )}
            {run.turnCount > 0 && (
              <>
                <span>·</span>
                <span>{run.turnCount} tools</span>
              </>
            )}
          </div>
        </div>
        <div className="flex items-center gap-1.5 shrink-0">
          {isLive && (
            <button
              type="button"
              onClick={() => onCancelRun(run.id)}
              title="Stop task"
              className={`w-6 h-6 rounded-[6px] flex items-center justify-center cursor-pointer ${muted} hover:text-white`}
            >
              <Square size={11} />
            </button>
          )}
          <button
            type="button"
            onClick={onClose}
            aria-label="Close task inspector"
            className={`w-6 h-6 rounded-[6px] flex items-center justify-center cursor-pointer ${muted} hover:text-white`}
          >
            <X size={13} />
          </button>
        </div>
      </div>

      <ScrollArea className="flex-1 min-h-0">
        <div className="p-4 space-y-4">
          {runParked.map((p) => (
            <BotApprovalCard
              key={p.requestId}
              isLight={isLight}
              botName={bot.name}
              input={p}
              onRespond={onRespondParked}
              onAlwaysAllowRule={onAlwaysAllowRule}
            />
          ))}

          {diff && diff.hasChanges && run.worktreePath && (
            <div className={`p-3 rounded-[10px] space-y-2 ${isLight ? 'bg-black/[0.035]' : 'bg-white/[0.035]'}`}>
              <div className="flex items-center justify-between gap-2 text-[11.5px]">
                <span className={fg}>
                  {diff.files?.length || 0} files (+{diff.totalAdditions} / -{diff.totalDeletions})
                </span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={worktreeBusy}
                    onClick={() => onMerge(run, false)}
                    className={`h-[23px] px-2 rounded-[6px] text-[11px] font-medium inline-flex items-center gap-1 cursor-pointer disabled:opacity-40 ${
                      isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
                    }`}
                  >
                    <GitMerge size={10} />
                    <span>Merge</span>
                  </button>
                  <button
                    type="button"
                    disabled={worktreeBusy}
                    onClick={() => onMerge(run, true)}
                    className={`h-[23px] px-1.5 rounded-[6px] text-[11px] cursor-pointer disabled:opacity-40 ${subtle} hover:text-white`}
                  >
                    Push
                  </button>
                  <button
                    type="button"
                    disabled={worktreeBusy}
                    onClick={() => onDiscard(run)}
                    title="Discard worktree"
                    className={`h-[23px] px-1 rounded-[6px] cursor-pointer disabled:opacity-40 ${muted} hover:text-white`}
                  >
                    <Trash2 size={11} />
                  </button>
                </div>
              </div>
              <div className="space-y-0.5">
                {diff.files?.slice(0, 15).map((f) => (
                  <button
                    key={f.path}
                    type="button"
                    onClick={() => openArtifact({ path: `${run.worktreePath}/${f.path}`, title: f.path })}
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

          <div className="space-y-2">
            {collapsed.length === 0 ? (
              <div className={`text-[12px] ${muted}`}>
                {run.summary || run.errorText || 'No transcript events recorded yet.'}
              </div>
            ) : (
              collapsed.map((ev, idx) => {
                if (ev.kind === 'message') {
                  return (
                    <div key={idx} className={`text-[12px] leading-relaxed select-text ${fg}`}>
                      <MarkdownText content={ev.text || ''} />
                    </div>
                  );
                }
                if (ev.kind === 'tool_call' || ev.kind === 'tool_result') {
                  return (
                    <div key={idx} className={`text-[11px] font-mono truncate ${muted}`}>
                      {ev.kind === 'tool_call' ? '→' : '✓'} {ev.toolName}
                      {ev.toolTarget ? ` · ${ev.toolTarget}` : ''}
                    </div>
                  );
                }
                if (ev.kind === 'rule_allowed') {
                  return (
                    <div key={idx} className={`text-[11px] font-mono truncate ${muted}`}>
                      ✓ Allowed by rule: {ev.text}
                    </div>
                  );
                }
                if (ev.kind === 'thought') {
                  return (
                    <div key={idx} className={`text-[11px] italic whitespace-pre-wrap ${muted}`}>
                      {ev.text}
                    </div>
                  );
                }
                if (ev.kind === 'error') {
                  return (
                    <div key={idx} className={`text-[11.5px] ${fg}`}>
                      Error: {ev.text}
                    </div>
                  );
                }
                return (
                  <div key={idx} className={`text-[11px] ${muted}`}>
                    {ev.text}
                  </div>
                );
              })
            )}
          </div>
        </div>
      </ScrollArea>
    </aside>
  );
};
