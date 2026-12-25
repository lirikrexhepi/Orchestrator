import { Button } from '../../kit';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ChevronLeft, Hash, Square, X } from '../common/icons';
import type { session } from '../../../wailsjs/go/models';
import { NotchMorphPill, UsageDriverName } from '../common/NotchUsageRing';
import { ScrollArea } from '../common/ScrollArea';
import { GlassInput, GlassMentionOption } from '../layout/GlassInput';
import { ModeDockBar } from '../layout/ModeDock';
import { useAttachments } from '../common/useAttachments';
import { MarkdownText } from '../agent-session/MarkdownText';
import { MediaBlock } from '../agent-session/MediaBlock';
import { normalizeMediaBatch, type MediaBatchData } from '../agent-session/media';
import { BotAvatar } from './BotAvatar';
import { BotFileChips } from './BotFileChips';
import { formatSeparatorTime, splitConversationalBubbles } from './botThreadLogic';
import { friendlyLiveStatus } from './stepWords';
import {
  BotFileRef,
  BotModel,
  BotRoomMessageModel,
  BotRoomModel,
  BotRunModel,
  RunEventModel,
  botsApi,
} from './types';

interface BotRoomStageProps {
  onBack: () => void;
  isLight: boolean;
  room: BotRoomModel | null;
  creatingRoom: boolean;
  bots: BotModel[];
  messages: BotRoomMessageModel[];
  roomRuns: BotRunModel[];
  liveEventsByRun: Record<string, RunEventModel[]>;
  showInspector: boolean;
  onToggleInspector: () => void;
  usageReport?: session.UsageReport | null;
  usageError?: string | null;
  onUsageOpenChange?: (open: boolean) => void;
  errorMsg?: string | null;
  onDismissError?: () => void;
  onSendMessage: (roomId: string, text: string, files?: BotFileRef[]) => Promise<boolean | void>;
  onCancelRun: (runId: string) => void;
}

const SEPARATOR_GAP_MS = 15 * 60 * 1000;

function formatShortTime(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function localDayKey(ms: number): number {
  const d = new Date(ms);
  return d.getFullYear() * 10000 + d.getMonth() * 100 + d.getDate();
}

export const BotRoomStage: React.FC<BotRoomStageProps> = ({
  onBack,
  isLight,
  room,
  creatingRoom,
  bots,
  messages,
  roomRuns,
  liveEventsByRun,
  showInspector: _showInspector,
  onToggleInspector,
  usageReport = null,
  usageError = null,
  onUsageOpenChange,
  errorMsg = null,
  onDismissError,
  onSendMessage,
  onCancelRun,
}) => {
  const scrollEndRef = useRef<HTMLDivElement>(null);
  const [loadedRoomTranscripts, setLoadedRoomTranscripts] = useState<Record<string, RunEventModel[]>>({});
  const fetchedRoomRunsRef = useRef<Set<string>>(new Set());

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const userBubbleBg = isLight ? 'bg-black text-white' : 'bg-[#0a84ff] text-white';
  const botBubbleBg = isLight ? 'bg-black/[0.045] text-black/90' : 'bg-[#26262a] text-white';

  const activeRuns = roomRuns.filter((r) => r.status === 'running' || r.status === 'needs_input');
  const activeBotIds = new Set(activeRuns.map((r) => r.botId));

  useEffect(() => {
    const api = botsApi();
    if (!api?.GetBotRunTranscript || !room) return;
    const missing = messages
      .map((m) => m.runId || '')
      .filter((rid) => rid && !liveEventsByRun[rid] && !fetchedRoomRunsRef.current.has(rid));
    if (missing.length === 0) return;
    const unique = Array.from(new Set(missing));
    for (const rid of unique) fetchedRoomRunsRef.current.add(rid);
    Promise.all(
      unique.map((rid) =>
        api
          .GetBotRunTranscript!(rid)
          .then((evs) => ({ rid, evs: Array.isArray(evs) ? evs : [] }))
          .catch(() => ({ rid, evs: [] as RunEventModel[] })),
      ),
    ).then((pairs) => {
      setLoadedRoomTranscripts((prev) => {
        const next = { ...prev };
        for (const p of pairs) next[p.rid] = p.evs;
        return next;
      });
    });
  }, [room?.id, messages, liveEventsByRun]);

  useEffect(() => {
    if (room && !creatingRoom) {
      scrollEndRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [room?.id, creatingRoom, messages.length, activeRuns.length]);

  const back = (
      <Button
        onClick={onBack}
        title="Back to bots"
        aria-label="Back to bots"
        className="k-ios-link absolute left-[84px] top-[5px] z-[70] flex h-[32px] items-center gap-0.5 rounded-full pr-2 text-[15px]"
        style={{ ['--wails-draggable' as string]: 'no-drag' }}
      >
        <ChevronLeft size={20} />
        Bots
      </Button>
  );

  if (creatingRoom || !room) {
    return (
      <main className="k-push flex-1 min-w-0 h-full flex flex-col relative">
        {back}
        <div className="flex-1 flex flex-col items-center justify-center gap-2 p-8 text-center">
          <div className="flex items-center justify-center mb-2">
            <Hash size={22} className={muted} />
          </div>
          <div className={`text-[15px] font-medium ${fg}`}>New room</div>
          <div className={`text-[12px] ${muted}`}>
            Name the room and pick member bots on the right.
          </div>
        </div>
        <ModeDockBar />
      </main>
    );
  }

  const memberBots = bots.filter((b) => room.memberBotIds.includes(b.id));
  const botById = new Map(bots.map((b) => [b.id, b]));
  const firstBotMention = memberBots[0]?.name.split(' ')[0] || 'Bot';
  const roomAttachments = useAttachments(`room:${room.id}`);

  const roomMentions = useMemo<GlassMentionOption[]>(() => {
    const firstWordCounts = new Map<string, number>();
    for (const b of memberBots) {
      const first = b.name.trim().split(/\s+/)[0]?.toLowerCase() || '';
      if (first) firstWordCounts.set(first, (firstWordCounts.get(first) || 0) + 1);
    }
    const items: GlassMentionOption[] = memberBots.map((b) => {
      const trimmed = b.name.trim();
      const first = trimmed.split(/\s+/)[0] || '';
      const token =
        first && (firstWordCounts.get(first.toLowerCase()) || 0) === 1
          ? first
          : trimmed.replace(/\s+/g, '-');
      return {
        id: b.id,
        label: b.name,
        token,
        icon: b.icon,
        subtitle: b.driver,
      };
    });
    if (memberBots.length >= 2) {
      items.push({
        id: 'all',
        label: 'all',
        token: 'all',
        subtitle: 'everyone',
      });
    }
    return items;
  }, [memberBots]);

  return (
    <main className="k-push flex-1 min-w-0 h-full flex flex-col relative">
      {back}
      <div
        className="absolute top-3 left-1/2 -translate-x-1/2 z-[70] pointer-events-auto"
        style={{ ['--wails-draggable' as string]: 'no-drag' }}
      >
        <NotchMorphPill
          isLight={isLight}
          usageReport={usageReport}
          usageError={usageError}
          defaultDriver={(memberBots[0]?.driver || 'antigravity') as UsageDriverName}
          defaultAccount={memberBots[0]?.accountIds?.[0] || memberBots[0]?.account || 'default'}
          onOpenChange={onUsageOpenChange}
        >
          <Button
            onClick={onToggleInspector}
            title="Room settings"
            className="inline-flex items-center gap-2 pl-0.5 pr-1 h-[28px] rounded-full min-w-0"
          >
            {memberBots.length > 0 ? (
              <div className="flex items-center -space-x-1.5 shrink-0">
                {memberBots.slice(0, 3).map((b) => (
                  <BotAvatar
                    key={b.id}
                    icon={b.icon}
                    seed={b.id}
                    size={20}
                    status={activeBotIds.has(b.id) ? 'running' : undefined}
                  />
                ))}
              </div>
            ) : (
              <Hash size={15} className={muted} />
            )}
            <span className={`text-[13.5px] font-medium truncate max-w-[190px] ${fg}`}>
              {room.name}
            </span>
          </Button>
        </NotchMorphPill>
      </div>

      <ScrollArea className="flex-1 min-h-0">
        <div className="max-w-[720px] mx-auto px-7 pt-[60px] pb-6 space-y-6">

          {/* Messaging-style room conversation */}
          <div className="space-y-4">
            {messages.length === 0 && activeRuns.length === 0 ? (
              <div className={`py-14 text-center text-[12.5px] ${muted}`}>
                Mention <span className={`font-mono ${subtle}`}>@{firstBotMention}</span> to direct a bot, or message everyone.
              </div>
            ) : (
              messages.map((m, idx) => {
                const createdMs = Date.parse(m.createdAt) || 0;
                const prevMs = idx > 0 ? Date.parse(messages[idx - 1].createdAt) || 0 : 0;
                const showDateSeparator =
                  idx === 0 ||
                  createdMs - prevMs >= SEPARATOR_GAP_MS ||
                  localDayKey(createdMs) !== localDayKey(prevMs);
                const senderBot = m.senderKind === 'bot' ? botById.get(m.senderId) : undefined;
                const timeLabel = formatShortTime(m.createdAt);

                return (
                  <div key={m.id} className="space-y-2.5">
                    {showDateSeparator && (
                      <div className={`text-center text-[11px] py-1 ${muted}`}>
                        {formatSeparatorTime(m.createdAt)}
                      </div>
                    )}

                    {m.senderKind === 'person' ? (
                      <div className="flex flex-col items-end gap-1.5">
                        <BotFileChips files={m.files} isLight={isLight} align="end" />
                        {m.text && (
                          <div
                            className={`max-w-[78%] min-w-0 px-3.5 py-[7px] rounded-[18px] rounded-br-[6px] text-[14px] leading-[1.42] whitespace-pre-wrap select-text [overflow-wrap:anywhere] ${userBubbleBg}`}
                          >
                            {m.text}
                          </div>
                        )}
                        {timeLabel && (
                          <span className={`text-[10px] px-1 tabular-nums ${muted}`}>{timeLabel}</span>
                        )}
                      </div>
                    ) : m.senderKind === 'system' ? (
                      <div className={`text-[12px] px-1 select-text [overflow-wrap:anywhere] ${muted}`}>{m.text}</div>
                    ) : (() => {
                      const bubbles = splitConversationalBubbles({
                        key: m.id,
                        text: m.text,
                        at: createdMs,
                      });
                      const runEvents = m.runId ? liveEventsByRun[m.runId] || loadedRoomTranscripts[m.runId] || [] : [];
                      const mediaBatches: MediaBatchData[] = [];
                      const seenMediaIds = new Set<string>();
                      for (const ev of runEvents) {
                        if (ev.kind !== 'media' || !ev.media) continue;
                        const batch = normalizeMediaBatch(ev.media);
                        if (!batch) continue;
                        const fresh = batch.items.filter((item) => {
                          if (seenMediaIds.has(item.id)) return false;
                          seenMediaIds.add(item.id);
                          return true;
                        });
                        if (fresh.length > 0) {
                          mediaBatches.push(batch.caption ? { items: fresh, caption: batch.caption } : { items: fresh });
                        }
                      }
                      const roomRun = m.runId ? roomRuns.find((r) => r.id === m.runId) : undefined;
                      const mediaThreadId = roomRun?.threadId || (m.runId ? `bot-${m.runId}` : '');
                      if (bubbles.length === 0 && mediaBatches.length === 0) return null;
                      return (
                        <div className="flex justify-start">
                          <div className="max-w-[84%] space-y-1.5 min-w-0">
                            <div className="flex items-center gap-2 px-1">
                              <BotAvatar
                                icon={senderBot?.icon || 'bot'}
                                seed={senderBot?.id || m.senderId}
                                size={16}
                              />
                              <span className={`text-[11.5px] font-medium leading-none ${subtle}`}>
                                {m.senderName}
                              </span>
                            </div>
                            <div className="flex flex-col items-start gap-1 min-w-0 max-w-full">
                              {bubbles.map((seg, bIdx) => {
                                const isLast = bIdx === bubbles.length - 1;
                                const cornerClass = isLast ? 'rounded-[18px] rounded-bl-[6px]' : 'rounded-[18px]';
                                return (
                                  <div
                                    key={seg.key}
                                    className={`max-w-full min-w-0 px-3.5 py-[7px] ${cornerClass} text-[14px] leading-[1.42] select-text [overflow-wrap:anywhere] ${botBubbleBg}`}
                                  >
                                    <MarkdownText content={seg.text} />
                                  </div>
                                );
                              })}
                              {mediaBatches.map((batch, mIdx) => (
                                <MediaBlock
                                  key={`${m.id}-media-${mIdx}`}
                                  threadId={mediaThreadId}
                                  items={batch.items}
                                  caption={batch.caption}
                                />
                              ))}
                            </div>
                            {timeLabel && (
                              <div className={`text-[10.5px] px-1 tabular-nums ${muted}`}>
                                {timeLabel}
                              </div>
                            )}
                          </div>
                        </div>
                      );
                    })()}
                  </div>
                );
              })
            )}

            {/* Live typing indicator for active room bot turns */}
            {activeRuns.map((run) => {
              const bot = botById.get(run.botId);
              const activity = friendlyLiveStatus(liveEventsByRun[run.id] || []);
              const label = activity.customLabel || activity.phrases[0] || 'Thinking';
              return (
                <div key={run.id} className="flex items-center justify-between gap-3 px-1">
                  <div className={`flex items-center gap-2 text-[12px] min-w-0 ${muted}`}>
                    {bot && <BotAvatar icon={bot.icon} seed={bot.id} size={16} status="running" />}
                    <span className="truncate bot-shimmer-text">
                      {bot?.name || 'Bot'} · {label}
                    </span>
                  </div>
                  <Button
                    onClick={() => onCancelRun(run.id)}
                    tone="faint"
                    className="shrink-0"
                    title="Stop"
                  >
                    <Square size={10} />
                  </Button>
                </div>
              );
            })}
            <div ref={scrollEndRef} />
          </div>
        </div>
      </ScrollArea>

      {/* Shared GlassInput composer matching BotStage */}
      <div className="px-7 pb-6 pt-2 max-w-[720px] w-full mx-auto space-y-2">
        {errorMsg && (
          <div className={`flex items-center justify-between gap-2 text-[12px] px-1 ${isLight ? 'text-black/75' : 'text-white/75'}`}>
            <span className="min-w-0 truncate">{errorMsg}</span>
            <Button
              onClick={() => onDismissError?.()}
              className="shrink-0 opacity-60 hover:opacity-100"
              aria-label="Dismiss error"
            >
              <X size={13} />
            </Button>
          </div>
        )}
        <GlassInput
          isLight={isLight}
          compact
          isBusy={activeRuns.length > 0}
          onInterrupt={
            activeRuns.length > 0 ? () => activeRuns.forEach((r) => onCancelRun(r.id)) : undefined
          }
          activeChatKey={`room:${room.id}`}
          hideModelPicker
          attachments={roomAttachments}
          mentions={roomMentions}
          placeholder={`Message ${room.name}… (@ to mention)`}
          onSubmit={async (prompt) => {
            const text = prompt.trim();
            const files = roomAttachments.items.map((a) => ({
              path: a.path,
              mime: a.mime,
              name: a.name,
            }));
            if (!text && files.length === 0) return;
            const ok = await onSendMessage(room.id, text, files.length > 0 ? files : undefined);
            if (ok !== false) {
              if (files.length > 0) roomAttachments.release();
            } else if (text) {
              window.dispatchEvent(
                new CustomEvent('orchestrator:insert-composer-text', {
                  detail: { text, chatKey: `room:${room.id}` },
                }),
              );
            }
          }}
        />
      </div>
    </main>
  );
};
