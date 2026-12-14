import React from 'react';
import { Hash, Plus, Search } from 'lucide-react';
import { ScrollArea } from '../common/ScrollArea';
import { BotAvatar } from './BotAvatar';
import { BotDigestRow, BotModel, BotRoomModel } from './types';

interface BotRosterProps {
  isLight: boolean;
  bots: BotModel[];
  digest: BotDigestRow[];
  rooms: BotRoomModel[];
  totalBots: number;
  selectedBotId: string | null;
  selectedRoomId: string | null;
  creating: boolean;
  creatingRoom: boolean;
  setupDraft?: {
    active: boolean;
    name: string;
    icon?: string;
    busy?: boolean;
  };
  search: string;
  onSearchChange: (q: string) => void;
  onSelectOverview: () => void;
  onSelectBot: (botId: string) => void;
  onSelectRoom: (roomId: string) => void;
  onCreateRoom: () => void;
  onCreateBot: () => void;
}

export const BotRoster: React.FC<BotRosterProps> = ({
  isLight,
  bots,
  digest,
  rooms,
  totalBots,
  selectedBotId,
  selectedRoomId,
  creating,
  creatingRoom,
  setupDraft,
  search,
  onSearchChange,
  onSelectOverview,
  onSelectBot,
  onSelectRoom,
  onCreateRoom,
  onCreateBot,
}) => {
  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const panelBg = isLight ? 'bg-[#f4f4f7]/75' : 'bg-[#0b0b0e]/78';
  const inputBg = isLight ? 'bg-black/[0.04] text-black' : 'bg-white/[0.04] text-white/90';

  const botById = new Map(bots.map((b) => [b.id, b]));

  const needsCount = digest.filter((d) => d.status === 'needs_input').length;
  const teamPreview = digest.length > 0
    ? digest.slice(0, 4).map((d) => ({ icon: d.botIcon, seed: d.botId }))
    : [
        { icon: 'cat', seed: 't1' },
        { icon: 'blob', seed: 't2' },
        { icon: 'star', seed: 't3' },
        { icon: 'ghost', seed: 't4' },
      ];

  return (
    <aside className={`w-[244px] shrink-0 h-full flex flex-col border-r ${hairline} ${panelBg} relative`}>
      <div className="px-3.5 pt-3 pb-2.5 flex items-center gap-2 relative">
        <div className={`flex-1 h-[30px] rounded-[9px] px-2.5 flex items-center gap-2 ${inputBg}`}>
          <Search size={13} className={muted} />
          <input
            type="text"
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="Search bots"
            className="w-full bg-transparent outline-none text-[12px] placeholder:text-white/30"
          />
        </div>
        <button
          type="button"
          onClick={onCreateBot}
          title={setupDraft?.active ? 'Resume bot setup' : 'New bot'}
          className={`w-[30px] h-[30px] rounded-[9px] flex items-center justify-center cursor-pointer transition-colors relative ${
            creating
              ? isLight
                ? 'bg-black/[0.1] text-black'
                : 'bg-white/[0.12] text-white'
              : isLight
                ? 'text-black/70 hover:bg-black/[0.06]'
                : 'text-white/70 hover:text-white hover:bg-white/[0.07]'
          }`}
        >
          <Plus size={15} />
        </button>
      </div>

      <ScrollArea className="flex-1 min-h-0 px-2 pb-14">
        <button
          type="button"
          onClick={onSelectOverview}
          className={`w-full px-2.5 py-2 rounded-[10px] flex items-center gap-2.5 text-left transition-colors cursor-pointer mb-1 ${
            !selectedBotId && !selectedRoomId && !creating && !creatingRoom
              ? isLight
                ? 'bg-black/[0.07] text-black'
                : 'bg-white/[0.07] text-white'
              : isLight
                ? 'text-black/60 hover:bg-black/[0.04]'
                : 'text-white/55 hover:bg-white/[0.04]'
          }`}
        >
          <div className="w-[24px] h-[24px] shrink-0 grid grid-cols-2 gap-[2px] place-items-center">
            {teamPreview.map((item, idx) => (
              <BotAvatar key={idx} icon={item.icon} seed={item.seed} size={10} />
            ))}
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[12.5px] font-medium truncate">overview</span>
              {needsCount > 0 && (
                <span className={`text-[10.5px] tabular-nums ${fg}`}>{needsCount}</span>
              )}
            </div>
            <div className={`text-[11px] truncate ${muted}`}>
              {totalBots} {totalBots === 1 ? 'bot' : 'bots'}
            </div>
          </div>
        </button>

        {setupDraft?.active && (
          <button
            type="button"
            onClick={onCreateBot}
            className={`w-full px-2.5 py-2 rounded-[10px] flex items-center gap-2.5 text-left transition-colors cursor-pointer mb-0.5 ${
              creating && !creatingRoom
                ? isLight
                  ? 'bg-black/[0.07] text-black'
                  : 'bg-white/[0.07] text-white'
                : isLight
                  ? 'text-black/70 hover:bg-black/[0.04]'
                  : 'text-white/70 hover:bg-white/[0.04]'
            }`}
          >
            <div className="w-[26px] h-[26px] shrink-0 flex items-center justify-center">
              <BotAvatar
                icon={setupDraft.icon}
                seed={setupDraft.name || 'new-bot'}
                size={22}
                status={setupDraft.busy ? 'running' : undefined}
              />
            </div>
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[12.5px] font-medium truncate">
                  {setupDraft.name.trim() || 'New bot'}
                </span>
                <span
                  className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                    setupDraft.busy
                      ? isLight
                        ? 'bg-black animate-pulse'
                        : 'bg-white animate-pulse'
                      : isLight
                        ? 'bg-black/35'
                        : 'bg-white/40'
                  }`}
                />
              </div>
              <div className={`text-[11px] truncate ${muted}`}>
                {setupDraft.busy ? 'Setting up…' : 'Draft'}
              </div>
            </div>
          </button>
        )}

        {digest.map((row) => {
          const active = selectedBotId === row.botId && !creating && !selectedRoomId && !creatingRoom;
          return (
            <button
              key={row.botId}
              type="button"
              onClick={() => onSelectBot(row.botId)}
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
              <div className="w-[26px] h-[26px] shrink-0 flex items-center justify-center">
                <BotAvatar icon={row.botIcon} seed={row.botId} size={22} status={row.status} />
              </div>
              <div className="min-w-0 flex-1">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[12.5px] font-medium truncate">{row.botName}</span>
                  <span
                    className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                      row.status === 'running'
                        ? isLight
                          ? 'bg-black animate-pulse'
                          : 'bg-white animate-pulse'
                        : row.status === 'needs_input'
                          ? isLight
                            ? 'bg-black/75'
                            : 'bg-white/80'
                          : row.enabled
                            ? isLight
                              ? 'bg-black/20'
                              : 'bg-white/25'
                            : isLight
                              ? 'bg-black/10'
                              : 'bg-white/10'
                    }`}
                  />
                </div>
                <div className={`text-[11px] truncate ${muted}`}>
                  {row.status === 'needs_input' ? `Waiting: ${row.needsYou}` : row.lastDid}
                </div>
              </div>
            </button>
          );
        })}

        {/* Multi-Bot Rooms */}
        <div className="pt-3 mt-2 border-t border-white/[0.05]">
          <div className="px-2.5 pb-1 flex items-center justify-between">
            <span className={`text-[10.5px] uppercase tracking-wider ${muted}`}>Rooms</span>
            <button
              type="button"
              onClick={onCreateRoom}
              title="New multi-bot room"
              className={`cursor-pointer transition-colors ${muted} hover:text-white`}
            >
              <Plus size={12} />
            </button>
          </div>
          {rooms.map((room) => {
            const active = selectedRoomId === room.id && !creatingRoom;
            const memberBots = room.memberBotIds
              .map((id) => botById.get(id))
              .filter((b): b is BotModel => Boolean(b));
            return (
              <button
                key={room.id}
                type="button"
                onClick={() => onSelectRoom(room.id)}
                className={`w-full px-2.5 py-1.5 rounded-[9px] flex items-center gap-2.5 text-left transition-colors cursor-pointer mb-0.5 ${
                  active
                    ? isLight
                      ? 'bg-black/[0.07] text-black'
                      : 'bg-white/[0.07] text-white'
                    : isLight
                      ? 'text-black/65 hover:bg-black/[0.04]'
                      : 'text-white/60 hover:bg-white/[0.04]'
                }`}
              >
                <div className="w-[26px] h-[26px] shrink-0 flex items-center justify-center">
                  {memberBots.length === 0 ? (
                    <Hash size={13} className="opacity-55" />
                  ) : memberBots.length === 1 ? (
                    <BotAvatar icon={memberBots[0].icon} seed={memberBots[0].id} size={18} />
                  ) : memberBots.length === 2 ? (
                    <div className="w-[24px] h-[24px] flex items-center justify-center gap-[2px]">
                      {memberBots.map((b) => (
                        <BotAvatar key={b.id} icon={b.icon} seed={b.id} size={11} />
                      ))}
                    </div>
                  ) : (
                    <div className="w-[24px] h-[24px] grid grid-cols-2 gap-[2px] place-items-center">
                      {memberBots.slice(0, 4).map((b) => (
                        <BotAvatar key={b.id} icon={b.icon} seed={b.id} size={10} />
                      ))}
                    </div>
                  )}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="text-[12px] font-medium truncate">{room.name}</div>
                  <div className={`text-[10.5px] truncate ${muted}`}>
                    {room.memberBotIds.length} {room.memberBotIds.length === 1 ? 'bot' : 'bots'}
                  </div>
                </div>
              </button>
            );
          })}
        </div>
      </ScrollArea>
    </aside>
  );
};
