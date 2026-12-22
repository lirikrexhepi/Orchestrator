import React from 'react';
import { Blocks, Hash, Pause, Play, Plus, Search } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { BotAvatar } from './BotAvatar';
import { BotDigestRow, BotModel, BotRoomModel } from './types';

interface BotRosterProps {
  isLight: boolean;
  bots: BotModel[];
  digest: BotDigestRow[];
  rooms: BotRoomModel[];
  selectedBotId: string | null;
  selectedRoomId: string | null;
  creating: boolean;
  creatingRoom: boolean;
  globalPaused?: boolean;
  setupDraft?: {
    active: boolean;
    name: string;
    icon?: string;
    busy?: boolean;
  };
  search: string;
  onSearchChange: (q: string) => void;
  onToggleGlobalPause?: () => void;
  onToggleBotEnabled?: (botId: string, enabled: boolean) => void;
  onSelectBot: (botId: string) => void;
  onSelectRoom: (roomId: string) => void;
  onCreateRoom: () => void;
  onCreateBot: () => void;
  onOpenApps?: () => void;
}

export const BotRoster: React.FC<BotRosterProps> = ({
  isLight,
  bots,
  digest,
  rooms,
  selectedBotId,
  selectedRoomId,
  creating,
  creatingRoom,
  globalPaused = false,
  setupDraft,
  search,
  onSearchChange,
  onToggleGlobalPause,
  onToggleBotEnabled,
  onSelectBot,
  onSelectRoom,
  onCreateRoom,
  onCreateBot,
  onOpenApps,
}) => {
  const muted = isLight ? 'text-black/45' : 'text-white/40';
  const hairline = isLight ? 'border-black/[0.07]' : 'border-white/[0.06]';
  const panelBg = isLight ? 'bg-[#f4f4f7]/75' : 'bg-[#0b0b0e]/78';
  const inputBg = isLight ? 'bg-black/[0.04] text-black' : 'bg-white/[0.04] text-white/90';

  const botById = new Map(bots.map((b) => [b.id, b]));

  return (
    <aside className={`w-[244px] shrink-0 h-full flex flex-col border-r ${hairline} ${panelBg} relative`}>
      <div
        className="px-3.5 pt-3 pb-2.5 flex items-center gap-1.5 relative z-[70]"
        style={{ ['--wails-draggable' as string]: 'no-drag' }}
      >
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
          className={`w-[28px] h-[30px] rounded-[9px] flex items-center justify-center cursor-pointer transition-colors relative ${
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
        {onToggleGlobalPause && (
          <div className="relative group/pause shrink-0">
            <button
              type="button"
              onClick={onToggleGlobalPause}
              aria-label={globalPaused ? 'Resume routines' : 'Pause routines'}
              aria-describedby="bot-global-pause-tooltip"
              aria-pressed={globalPaused}
              className={`w-[28px] h-[30px] rounded-[9px] flex items-center justify-center cursor-pointer transition-colors relative ${
                globalPaused
                  ? isLight
                    ? 'bg-black/[0.1] text-black'
                    : 'bg-white/[0.14] text-white'
                  : isLight
                    ? 'text-black/55 hover:bg-black/[0.06]'
                    : 'text-white/55 hover:text-white hover:bg-white/[0.07]'
              }`}
            >
              {globalPaused ? <Play size={12} /> : <Pause size={12} />}
            </button>
            <div
              id="bot-global-pause-tooltip"
              role="tooltip"
              className={`pointer-events-none opacity-0 group-hover/pause:opacity-100 group-focus-within/pause:opacity-100 transition-opacity duration-150 absolute top-full right-0 mt-1.5 w-[212px] rounded-[9px] px-2.5 py-2 text-left text-[11px] leading-snug z-[80] ${
                isLight
                  ? 'bg-[#ffffff] text-black/85 shadow-[0_8px_24px_rgba(0,0,0,0.12)]'
                  : 'bg-[#18181b] text-white/90 shadow-[0_10px_28px_rgba(0,0,0,0.55)]'
              }`}
            >
              <div className="font-medium">
                {globalPaused ? 'Routines paused' : 'Pause routines'}
              </div>
              <div className={`mt-0.5 ${muted}`}>
                {globalPaused
                  ? 'Schedules and triggers are stopped. Direct messages still run.'
                  : 'Stops routines, triggers, and schedules only. Direct messages still run.'}
              </div>
            </div>
          </div>
        )}
      </div>

      <ScrollArea className="flex-1 min-h-0 px-2 pb-14">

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
          const isPaused = !row.enabled || row.status === 'paused';
          const rawSubtitle =
            row.status === 'needs_input'
              ? `Waiting: ${row.needsYou}`
              : row.status === 'running' && (!row.lastDid || row.lastDid === 'running' || row.lastDid === 'queued' || row.lastDid === 'Up next')
                ? 'Working…'
                : !row.enabled
                  ? 'Paused'
                  : row.lastDid;
          const subtitle =
            row.status === 'running' && rawSubtitle && rawSubtitle.length > 24
              ? `${rawSubtitle.slice(0, 23).trimEnd()}…`
              : rawSubtitle;
          return (
            <div
              key={row.botId}
              className={`group w-full px-2.5 py-2 rounded-[10px] flex items-center gap-1.5 transition-colors mb-0.5 ${
                active
                  ? isLight
                    ? 'bg-black/[0.07] text-black'
                    : 'bg-white/[0.07] text-white'
                  : isLight
                    ? 'text-black/70 hover:bg-black/[0.04]'
                    : 'text-white/70 hover:bg-white/[0.04]'
              }`}
            >
              <button
                type="button"
                onClick={() => onSelectBot(row.botId)}
                className="flex-1 min-w-0 flex items-center gap-2.5 text-left cursor-pointer"
              >
                <div className="w-[26px] h-[26px] shrink-0 flex items-center justify-center">
                  <BotAvatar icon={row.botIcon} seed={row.botId} size={22} status={row.status} showStateBadge />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[12.5px] font-medium truncate">{row.botName}</span>
                    <span
                      className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                        row.status === 'running'
                          ? isLight
                            ? 'bg-black status-dot-working'
                            : 'bg-white status-dot-working'
                          : row.status === 'needs_input'
                            ? isLight
                              ? 'bg-black/75'
                              : 'bg-white/80'
                            : !isPaused
                              ? isLight
                                ? 'bg-black/20'
                                : 'bg-white/25'
                              : isLight
                                ? 'bg-black/10'
                                : 'bg-white/10'
                      }`}
                    />
                  </div>
                  <div className={`text-[11px] truncate ${muted}`}>{subtitle}</div>
                </div>
              </button>
              {onToggleBotEnabled && (
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onToggleBotEnabled(row.botId, !row.enabled);
                  }}
                  title={row.enabled ? 'Pause bot' : 'Resume bot'}
                  aria-label={row.enabled ? `Pause ${row.botName}` : `Resume ${row.botName}`}
                  className={`w-[22px] h-[22px] rounded-[6px] shrink-0 flex items-center justify-center cursor-pointer transition-opacity ${
                    !row.enabled
                      ? isLight
                        ? 'opacity-70 hover:opacity-100 text-black'
                        : 'opacity-75 hover:opacity-100 text-white'
                      : isLight
                        ? 'opacity-0 group-hover:opacity-100 text-black/45 hover:text-black'
                        : 'opacity-0 group-hover:opacity-100 text-white/40 hover:text-white'
                  }`}
                >
                  {row.enabled ? <Pause size={11} /> : <Play size={11} />}
                </button>
              )}
            </div>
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

      {onOpenApps && (
        <div
          className={`shrink-0 px-3 py-2.5 pl-[58px] border-t flex items-center ${hairline}`}
        >
          <button
            type="button"
            onClick={onOpenApps}
            className={`w-full h-[30px] px-2.5 rounded-[9px] flex items-center gap-2 text-[12px] cursor-pointer transition-colors ${
              isLight
                ? 'text-black/60 hover:text-black hover:bg-black/[0.05]'
                : 'text-white/55 hover:text-white hover:bg-white/[0.05]'
            }`}
          >
            <Blocks size={13} className="shrink-0 opacity-75" />
            <span className="truncate">Connect apps</span>
          </button>
        </div>
      )}
    </aside>
  );
};
