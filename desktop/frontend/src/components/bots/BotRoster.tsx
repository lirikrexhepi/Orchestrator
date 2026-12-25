import { Button, IconButton, TextField } from '../../kit';
import React from 'react';
import { Blocks, ChevronRight, Hash, Pause, Play, Plus, Search, Settings } from '../common/icons';
import { BotAvatar } from './BotAvatar';
import { BotDigestRow, BotModel, BotRoomModel } from './types';

interface BotRosterProps {
  bots: BotModel[];
  digest: BotDigestRow[];
  rooms: BotRoomModel[];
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
  onOpenSettings?: () => void;
}

const DAY_MS = 86_400_000;

function listTime(iso?: string): string {
  const at = iso ? new Date(iso) : null;
  if (!at || Number.isNaN(at.getTime()) || at.getFullYear() < 2000) return '';
  const midnight = new Date().setHours(0, 0, 0, 0);
  if (at.getTime() >= midnight) return at.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  if (at.getTime() >= midnight - DAY_MS) return 'Yesterday';
  if (at.getTime() >= midnight - 6 * DAY_MS) return at.toLocaleDateString([], { weekday: 'long' });
  return at.toLocaleDateString([], { day: 'numeric', month: 'short' });
}

export function previewOf(row: BotDigestRow): string {
  if (row.status === 'needs_input') return `Waiting: ${row.needsYou}`;
  if (!row.enabled) return 'Paused';
  if (row.status === 'running' && ['', 'running', 'queued', 'Up next'].includes(row.lastDid || '')) return 'Working…';
  return row.lastDid;
}

interface ConversationRowProps {
  avatar: React.ReactNode;
  title: string;
  preview: string;
  time?: string;
  attention?: boolean;
  working?: boolean;
  action?: React.ReactNode;
  onOpen: () => void;
}

const ConversationRow: React.FC<ConversationRowProps> = ({ avatar, title, preview, time, attention, working, action, onOpen }) => (
  <div className="k-chat-row group relative flex items-center">
    <span
      className={`absolute left-0.5 h-2 w-2 rounded-full ${attention ? 'bg-[#0a84ff]' : working ? 'bg-white/70 status-dot-working' : 'opacity-0'}`}
    />
    <Button onClick={onOpen} className="flex min-w-0 flex-1 items-center gap-3 pl-4 text-left">
      <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[#1c1c1e]">{avatar}</span>
      <span className="k-chat-cell flex h-[66px] min-w-0 flex-1 flex-col justify-center pr-2">
        <span className="flex items-center gap-2">
          <span className="min-w-0 flex-1 truncate text-[15px] font-semibold tracking-[-0.01em] text-white">{title}</span>
          <span className="shrink-0 text-[12.5px] tabular-nums text-white/45">{time}</span>
          <ChevronRight size={13} className="shrink-0 text-white/25" />
        </span>
        <span className="truncate text-[13.5px] leading-[1.4] text-white/50">{preview}</span>
      </span>
    </Button>
    {action && <span className="absolute bottom-2.5 right-1.5">{action}</span>}
  </div>
);

export const BotRoster: React.FC<BotRosterProps> = ({
  bots,
  digest,
  rooms,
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
  onOpenSettings,
}) => {
  const botById = new Map(bots.map((b) => [b.id, b]));
  const empty = bots.length === 0 && rooms.length === 0 && !setupDraft?.active;
  const query = search.trim().toLowerCase();
  const shownRooms = query ? rooms.filter((room) => room.name.toLowerCase().includes(query)) : rooms;

  return (
    <div>
      <div className="flex items-center gap-1 pb-3">
        <h1 className="flex-1 text-[30px] font-bold leading-tight tracking-[-0.022em] text-white">Bots</h1>
        {onToggleGlobalPause && bots.length > 0 && (
          <IconButton
            onClick={onToggleGlobalPause}
            size={32}
            selected={globalPaused}
            title={globalPaused ? 'Resume routines' : 'Pause routines (direct messages still run)'}
            aria-label={globalPaused ? 'Resume routines' : 'Pause routines'}
          >
            {globalPaused ? <Play size={15} /> : <Pause size={15} />}
          </IconButton>
        )}
        {onOpenApps && (
          <IconButton onClick={onOpenApps} size={32} title="Connect apps" aria-label="Connect apps">
            <Blocks size={16} />
          </IconButton>
        )}
        {onOpenSettings && (
          <IconButton onClick={onOpenSettings} size={32} title="Settings" aria-label="Settings">
            <Settings size={16} />
          </IconButton>
        )}
        <IconButton onClick={onCreateRoom} size={32} title="New multi-bot room" aria-label="New multi-bot room">
          <Hash size={16} />
        </IconButton>
        <IconButton
          onClick={onCreateBot}
          size={32}
          title={setupDraft?.active ? 'Resume bot setup' : 'New bot'}
          aria-label={setupDraft?.active ? 'Resume bot setup' : 'New bot'}
          tone="strong"
        >
          <Plus size={18} />
        </IconButton>
      </div>

      {empty ? (
        <div className="flex flex-col items-center gap-5 pt-[14vh] text-center">
          <div className="flex items-center gap-3">
            {['cat', 'blob', 'star', 'ghost', 'crab'].map((icon) => (
              <BotAvatar key={icon} icon={icon} size={28} />
            ))}
          </div>
          <div className="text-[17px] font-semibold tracking-[-0.01em] text-white">No bots yet</div>
          <Button
            onClick={onCreateBot}
            className="k-ios-action h-[38px] rounded-full px-5 text-[14px] font-semibold"
          >
            Create a bot
          </Button>
        </div>
      ) : (
        <>
          <label className="mb-2 flex h-[36px] items-center gap-2 rounded-[12px] bg-[#1c1c1e] px-3">
            <Search size={14} className="shrink-0 text-white/45" />
            <TextField
              type="text"
              value={search}
              onChange={(e) => onSearchChange(e.target.value)}
              placeholder="Search"
              aria-label="Search bots"
              variant="plain"
              className="w-full text-[14px]"
            />
          </label>

          {setupDraft?.active && (
            <ConversationRow
              avatar={
                <BotAvatar
                  icon={setupDraft.icon}
                  seed={setupDraft.name || 'new-bot'}
                  size={26}
                  status={setupDraft.busy ? 'running' : undefined}
                />
              }
              title={setupDraft.name.trim() || 'New bot'}
              preview={setupDraft.busy ? 'Setting up…' : 'Draft'}
              working={setupDraft.busy}
              onOpen={onCreateBot}
            />
          )}

          {digest.map((row) => (
            <ConversationRow
              key={row.botId}
              avatar={<BotAvatar icon={row.botIcon} seed={row.botId} size={26} status={row.status} showStateBadge />}
              title={row.botName}
              preview={previewOf(row)}
              time={listTime(row.lastRunAt)}
              attention={row.status === 'needs_input'}
              working={row.status === 'running'}
              onOpen={() => onSelectBot(row.botId)}
              action={
                onToggleBotEnabled && (
                  <IconButton
                    onClick={() => onToggleBotEnabled(row.botId, !row.enabled)}
                    title={row.enabled ? 'Pause bot' : 'Resume bot'}
                    aria-label={row.enabled ? `Pause ${row.botName}` : `Resume ${row.botName}`}
                    size={24}
                    variant="plain"
                    tone="faint"
                    selected={!row.enabled}
                    className={row.enabled ? 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100' : ''}
                  >
                    {row.enabled ? <Pause size={12} /> : <Play size={12} />}
                  </IconButton>
                )
              }
            />
          ))}

          {shownRooms.map((room) => {
            const members = room.memberBotIds.map((id) => botById.get(id)).filter((b): b is BotModel => Boolean(b));
            return (
              <ConversationRow
                key={room.id}
                avatar={
                  members.length === 0 ? (
                    <Hash size={17} className="text-white/55" />
                  ) : (
                    <span className="flex max-w-[30px] flex-wrap items-center justify-center gap-[3px]">
                      {members.slice(0, 4).map((b) => (
                        <BotAvatar key={b.id} icon={b.icon} seed={b.id} size={members.length === 1 ? 24 : 13} />
                      ))}
                    </span>
                  )
                }
                title={room.name}
                preview={members.map((b) => b.name).join(', ') || 'No bots'}
                time={listTime(room.updatedAt)}
                onOpen={() => onSelectRoom(room.id)}
              />
            );
          })}
        </>
      )}
    </div>
  );
};
