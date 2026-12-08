import React, { useState } from 'react';
import { Send } from 'lucide-react';
import { ScrollArea } from '../common/ScrollArea';
import { MarkdownText } from '../agent-session/MarkdownText';
import { BotModel, BotRoomMessageModel, BotRoomModel } from './types';

interface BotRoomStageProps {
  isLight: boolean;
  room: BotRoomModel | null;
  creatingRoom: boolean;
  bots: BotModel[];
  messages: BotRoomMessageModel[];
  onSendMessage: (roomId: string, text: string) => Promise<void>;
}

export const BotRoomStage: React.FC<BotRoomStageProps> = ({
  isLight,
  room,
  creatingRoom,
  bots,
  messages,
  onSendMessage,
}) => {
  const [input, setInput] = useState('');
  const [sending, setSending] = useState(false);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const cardBg = isLight ? 'bg-black/[0.03]' : 'bg-white/[0.03]';
  const inputBg = isLight
    ? 'bg-black/[0.04] text-black placeholder:text-black/35'
    : 'bg-white/[0.04] text-white/90 placeholder:text-white/30';

  if (creatingRoom || !room) {
    return (
      <main className="flex-1 min-w-0 h-full flex items-center justify-center p-8">
        <div className="text-center space-y-1.5 max-w-[380px]">
          <div className={`text-[14px] font-medium ${fg}`}>Create a Multi-Bot Room</div>
          <div className={`text-[12px] ${muted}`}>
            Pick member bots in the right inspector. Mention <span className="font-mono">@BotName</span> to route or let bots hand work off to each other.
          </div>
        </div>
      </main>
    );
  }

  const memberBots = bots.filter((b) => room.memberBotIds.includes(b.id));

  const submit = async () => {
    const trimmed = input.trim();
    if (!trimmed || sending) return;
    setSending(true);
    try {
      await onSendMessage(room.id, trimmed);
      setInput('');
    } finally {
      setSending(false);
    }
  };

  return (
    <main className="flex-1 min-w-0 h-full flex flex-col overflow-hidden">
      <div className={`px-7 py-4 border-b ${hairline} flex items-center justify-between gap-4`}>
        <div className="min-w-0">
          <div className={`text-[15px] font-medium truncate ${fg}`}>{room.name}</div>
          <div className={`text-[12px] truncate ${muted}`}>
            {memberBots.length > 0
              ? memberBots.map((b) => b.name).join(' · ')
              : 'No member bots selected yet'}
          </div>
        </div>
        <div className={`text-[11px] shrink-0 ${muted}`}>
          {memberBots.length} {memberBots.length === 1 ? 'member' : 'members'}
        </div>
      </div>

      <ScrollArea className="flex-1 min-h-0">
        <div className="max-w-[740px] mx-auto px-7 py-6 space-y-3">
          {messages.length === 0 ? (
            <div className={`py-10 text-[12.5px] ${muted}`}>
              No messages yet. Post a message below — mention <span className={`font-mono ${subtle}`}>@{memberBots[0]?.name.split(' ')[0] || 'Bot'}</span> to direct a specific bot, or message everyone.
            </div>
          ) : (
            messages.map((m) => (
              <div
                key={m.id}
                className={`px-3.5 py-2.5 rounded-[12px] space-y-1 ${
                  m.senderKind === 'person'
                    ? isLight
                      ? 'bg-black/[0.06]'
                      : 'bg-white/[0.06]'
                    : cardBg
                }`}
              >
                <div className="flex items-center justify-between gap-2 text-[11px]">
                  <span className={`font-medium ${m.senderKind === 'system' ? muted : fg}`}>
                    {m.senderName}
                  </span>
                  <span className={`tabular-nums ${muted}`}>
                    {new Date(m.createdAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                  </span>
                </div>
                <div className={`text-[12.5px] leading-relaxed select-text ${subtle}`}>
                  <MarkdownText content={m.text} />
                </div>
              </div>
            ))
          )}
        </div>
      </ScrollArea>

      <div className={`px-7 py-3.5 border-t ${hairline}`}>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
          className="max-w-[740px] mx-auto flex items-center gap-2"
        >
          <input
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder={`Message ${room.name} (use @BotName to route)...`}
            className={`flex-1 h-[36px] px-3.5 rounded-[10px] text-[12.5px] outline-none ${inputBg}`}
          />
          <button
            type="submit"
            disabled={!input.trim() || sending}
            className={`w-[36px] h-[36px] rounded-[10px] flex items-center justify-center cursor-pointer transition-opacity disabled:opacity-35 ${
              isLight ? 'bg-black text-white' : 'bg-white text-[#0b0b0d]'
            }`}
            title="Send to room"
          >
            <Send size={14} />
          </button>
        </form>
      </div>
    </main>
  );
};
