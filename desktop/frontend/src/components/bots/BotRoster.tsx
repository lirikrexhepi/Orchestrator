import React, { useState } from 'react';
import { Bot as BotIcon, Hash, Pause, Play, Plus, Search } from 'lucide-react';
import { ScrollArea } from '../common/ScrollArea';
import { BOT_TEMPLATES, BotDigestRow, BotRoomModel, BotTemplate } from './types';

interface BotRosterProps {
  isLight: boolean;
  digest: BotDigestRow[];
  rooms: BotRoomModel[];
  totalBots: number;
  globalPaused: boolean;
  selectedBotId: string | null;
  selectedRoomId: string | null;
  creating: boolean;
  creatingRoom: boolean;
  search: string;
  onSearchChange: (q: string) => void;
  onSelectOverview: () => void;
  onSelectBot: (botId: string) => void;
  onSelectRoom: (roomId: string) => void;
  onCreateRoom: () => void;
  onCreateFromTemplate: (tpl: BotTemplate) => void;
  onToggleGlobalPause: () => void;
}

export const BotRoster: React.FC<BotRosterProps> = ({
  isLight,
  digest,
  rooms,
  totalBots,
  globalPaused,
  selectedBotId,
  selectedRoomId,
  creating,
  creatingRoom,
  search,
  onSearchChange,
  onSelectOverview,
  onSelectBot,
  onSelectRoom,
  onCreateRoom,
  onCreateFromTemplate,
  onToggleGlobalPause,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);

  const fg = isLight ? 'text-black/90' : 'text-white/90';
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const subtle = isLight ? 'text-black/65' : 'text-white/60';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const panelBg = isLight ? 'bg-[#f4f4f7]/75' : 'bg-[#0b0b0e]/78';
  const inputBg = isLight ? 'bg-black/[0.04] text-black' : 'bg-white/[0.04] text-white/90';

  const needsCount = digest.filter((d) => d.status === 'needs_input').length;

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
          onClick={() => setMenuOpen((v) => !v)}
          title="New bot"
          className={`w-[30px] h-[30px] rounded-[9px] flex items-center justify-center cursor-pointer transition-colors ${
            menuOpen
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

        {menuOpen && (
          <div
            className={`absolute right-3 top-[44px] z-40 w-[216px] rounded-[12px] p-1.5 border shadow-2xl ${
              isLight
                ? 'bg-white/95 border-black/10'
                : 'bg-[#141518]/96 border-white/[0.09]'
            }`}
            style={{ backdropFilter: 'blur(18px)' }}
          >
            {BOT_TEMPLATES.map((tpl) => (
              <button
                key={tpl.id}
                type="button"
                onClick={() => {
                  setMenuOpen(false);
                  onCreateFromTemplate(tpl);
                }}
                className={`w-full text-left px-2.5 py-2 rounded-[8px] transition-colors cursor-pointer ${
                  isLight ? 'hover:bg-black/[0.05]' : 'hover:bg-white/[0.06]'
                }`}
              >
                <div className={`text-[12px] font-medium ${fg}`}>{tpl.label}</div>
                <div className={`text-[10.5px] leading-snug mt-0.5 ${muted}`}>{tpl.hint}</div>
              </button>
            ))}
          </div>
        )}
      </div>

      <ScrollArea className="flex-1 min-h-0 px-2 pb-2">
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
          <BotIcon size={15} className="shrink-0 opacity-75" />
          <div className="min-w-0 flex-1">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[12.5px] font-medium truncate">Overview</span>
              {needsCount > 0 && (
                <span className={`text-[10.5px] tabular-nums ${fg}`}>{needsCount}</span>
              )}
            </div>
            <div className={`text-[11px] truncate ${muted}`}>
              {totalBots} {totalBots === 1 ? 'bot' : 'bots'}
            </div>
          </div>
        </button>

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
              <div
                className={`w-[26px] h-[26px] rounded-[8px] shrink-0 flex items-center justify-center text-[10.5px] font-medium ${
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
            return (
              <button
                key={room.id}
                type="button"
                onClick={() => onSelectRoom(room.id)}
                className={`w-full px-2.5 py-1.5 rounded-[9px] flex items-center gap-2 text-left transition-colors cursor-pointer mb-0.5 ${
                  active
                    ? isLight
                      ? 'bg-black/[0.07] text-black'
                      : 'bg-white/[0.07] text-white'
                    : isLight
                      ? 'text-black/65 hover:bg-black/[0.04]'
                      : 'text-white/60 hover:bg-white/[0.04]'
                }`}
              >
                <Hash size={13} className="shrink-0 opacity-65" />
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

      <div className={`px-3.5 py-2.5 border-t ${hairline} flex items-center justify-between text-[11.5px]`}>
        <span className={subtle}>{globalPaused ? 'All bots paused' : 'Bots active'}</span>
        <button
          type="button"
          onClick={onToggleGlobalPause}
          className={`flex items-center gap-1 cursor-pointer transition-colors ${
            isLight ? 'text-black/65 hover:text-black' : 'text-white/55 hover:text-white'
          }`}
        >
          {globalPaused ? <Play size={12} /> : <Pause size={12} />}
          <span>{globalPaused ? 'Resume' : 'Pause'}</span>
        </button>
      </div>
    </aside>
  );
};
