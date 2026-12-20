import React, { useEffect, useMemo, useRef } from 'react';
import { Hash, SlidersHorizontal, Square } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { GlassInput, GlassMentionOption } from '../layout/GlassInput';
import { useAttachments } from '../common/useAttachments';
import { MarkdownText } from '../agent-session/MarkdownText';
import { BotAvatar } from './BotAvatar';
import { BotFileChips } from './BotFileChips';
import { formatSeparatorTime, splitConversationalBubbles } from './botThreadLogic';
import { latestLiveStep } from './stepWords';
import {
  BotFileRef,
  BotModel,
  BotRoomMessageModel,
  BotRoomModel,
  BotRunModel,
  RunEventModel,
} from './types';

interface BotRoomStageProps {
  isLight: boolean;
  room: BotRoomModel | null;
  creatingRoom: boolean;
  bots: BotModel[];
  messages: BotRoomMessageModel[];
  roomRuns: BotRunModel[];
  liveEventsByRun: Record<string, RunEventModel[]>;
  showInspector: boolean;
  onToggleInspector: () => void;
  onSendMessage: (roomId: string, text: string, files?: BotFileRef[]) => Promise<void>;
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
  isLight,
  room,
  creatingRoom,
  bots,
  messages,
  roomRuns,
  liveEventsByRun,
  showInspector,
  onToggleInspector,
  onSendMessage,
  onCancelRun,
}) => {
  const scrollEndRef = useRef<HTMLDivElement>(null);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const userBubbleBg = isLight ? 'bg-black text-white' : 'bg-white/[0.11] text-white/95';
  const botBubbleBg = isLight ? 'bg-black/[0.045] text-black/90' : 'bg-white/[0.04] text-white/90';

  const activeRuns = roomRuns.filter((r) => r.status === 'running' || r.status === 'needs_input');
  const activeBotIds = new Set(activeRuns.map((r) => r.botId));

  useEffect(() => {
    if (room && !creatingRoom) {
      scrollEndRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
    }
  }, [room?.id, creatingRoom, messages.length, activeRuns.length]);

  if (creatingRoom || !room) {
    return (
      <main className="flex-1 min-w-0 h-full flex flex-col items-center justify-center p-8 text-center">
        <div className="max-w-[340px] space-y-2">
          <div className="flex items-center justify-center mb-2">
            <Hash size={22} className={muted} />
          </div>
          <div className={`text-[15px] font-medium ${fg}`}>New room</div>
          <div className={`text-[12px] ${muted}`}>
            Name the room and pick member bots on the right.
          </div>
        </div>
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
    <main className="flex-1 min-w-0 h-full flex flex-col relative">
      {/* Sticky/fixed borderless header matching BotStage */}
      <div className="shrink-0">
        <div className="max-w-[720px] mx-auto px-7 pt-5 pb-3 flex items-center justify-between gap-4">
          <div className="min-w-0 flex items-center gap-3">
            {memberBots.length > 0 ? (
              <div className="flex items-center -space-x-1.5 shrink-0">
                {memberBots.slice(0, 3).map((b) => (
                  <BotAvatar
                    key={b.id}
                    icon={b.icon}
                    seed={b.id}
                    size={22}
                    status={activeBotIds.has(b.id) ? 'running' : undefined}
                  />
                ))}
              </div>
            ) : (
              <Hash size={18} className={muted} />
            )}
            <div className="min-w-0 flex items-center gap-2">
              <span className={`text-[15px] font-medium truncate ${fg}`}>{room.name}</span>
              {memberBots.length > 0 && (
                <span className={`text-[12px] truncate ${muted}`}>
                  · {memberBots.map((b) => b.name).join(', ')}
                </span>
              )}
            </div>
          </div>
          <div className="flex items-center gap-4 shrink-0">
            {activeRuns.length > 0 && (
              <button
                type="button"
                onClick={() => activeRuns.forEach((r) => onCancelRun(r.id))}
                className={`text-[12px] cursor-pointer transition-colors ${muted} hover:text-white`}
              >
                Stop
              </button>
            )}
            <button
              type="button"
              onClick={onToggleInspector}
              title="Room settings"
              className={`cursor-pointer transition-colors ${
                showInspector
                  ? isLight
                    ? 'text-black'
                    : 'text-white'
                  : isLight
                    ? 'text-black/40 hover:text-black/75'
                    : 'text-white/40 hover:text-white/80'
              }`}
            >
              <SlidersHorizontal size={14} />
            </button>
          </div>
        </div>
      </div>

      <ScrollArea className="flex-1 min-h-0">
        <div className="max-w-[720px] mx-auto px-7 pt-2 pb-6 space-y-6">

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
                            className={`max-w-[78%] px-3.5 py-2 rounded-[16px] rounded-br-[5px] text-[13px] leading-[1.42] whitespace-pre-wrap select-text ${userBubbleBg}`}
                          >
                            {m.text}
                          </div>
                        )}
                        {timeLabel && (
                          <span className={`text-[10px] px-1 tabular-nums ${muted}`}>{timeLabel}</span>
                        )}
                      </div>
                    ) : m.senderKind === 'system' ? (
                      <div className={`text-[12px] px-1 select-text ${muted}`}>{m.text}</div>
                    ) : (() => {
                      const bubbles = splitConversationalBubbles({
                        key: m.id,
                        text: m.text,
                        at: createdMs,
                      });
                      if (bubbles.length === 0) return null;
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
                            <div className="flex flex-col items-start gap-1">
                              {bubbles.map((seg, bIdx) => {
                                const isLast = bIdx === bubbles.length - 1;
                                const cornerClass = isLast ? 'rounded-[18px] rounded-bl-[6px]' : 'rounded-[18px]';
                                return (
                                  <div
                                    key={seg.key}
                                    className={`px-3.5 py-[7px] ${cornerClass} text-[13px] leading-[1.48] select-text ${botBubbleBg}`}
                                  >
                                    <MarkdownText content={seg.text} />
                                  </div>
                                );
                              })}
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
              const { step } = latestLiveStep(liveEventsByRun[run.id] || []);
              return (
                <div key={run.id} className="flex items-center justify-between gap-3 px-1">
                  <div className={`flex items-center gap-2 text-[12px] min-w-0 ${muted}`}>
                    {bot && <BotAvatar icon={bot.icon} seed={bot.id} size={16} status="running" />}
                    <span className="truncate bot-shimmer-text">
                      {bot?.name || 'Bot'}: {step ? `${step}…` : 'Thinking…'}
                    </span>
                  </div>
                  <button
                    type="button"
                    onClick={() => onCancelRun(run.id)}
                    className={`cursor-pointer shrink-0 ${muted} hover:text-white`}
                    title="Stop"
                  >
                    <Square size={10} />
                  </button>
                </div>
              );
            })}
            <div ref={scrollEndRef} />
          </div>
        </div>
      </ScrollArea>

      {/* Shared GlassInput composer matching BotStage */}
      <div className="px-7 pb-5 pt-2 max-w-[720px] w-full mx-auto">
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
          onSubmit={(prompt) => {
            const text = prompt.trim();
            const files = roomAttachments.items.map((a) => ({
              path: a.path,
              mime: a.mime,
              name: a.name,
            }));
            if (!text && files.length === 0) return;
            if (files.length > 0) roomAttachments.release();
            void onSendMessage(room.id, text, files.length > 0 ? files : undefined);
          }}
        />
      </div>
    </main>
  );
};
