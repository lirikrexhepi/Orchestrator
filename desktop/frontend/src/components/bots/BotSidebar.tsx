import React from 'react';
import { Button, IconButton } from '../../kit';
import { ChevronLeft, Hash, Plus } from '../common/icons';
import { ScrollArea } from '../common/ScrollArea';
import { BotAvatar } from './BotAvatar';
import { previewOf } from './BotRoster';
import { BotDigestRow, BotRoomModel } from './types';

interface BotSidebarProps {
  digest: BotDigestRow[];
  rooms: BotRoomModel[];
  setupDraft: { active: boolean; name: string; icon?: string; busy?: boolean };
  selected: string;
  onBack: () => void;
  onCreateBot: () => void;
  onSelectBot: (botId: string) => void;
  onSelectRoom: (roomId: string) => void;
}

interface SideRowProps {
  avatar: React.ReactNode;
  title: string;
  preview: string;
  selected: boolean;
  attention?: boolean;
  working?: boolean;
  onOpen: () => void;
}

const SideRow: React.FC<SideRowProps> = ({ avatar, title, preview, selected, attention, working, onOpen }) => (
  <Button
    onClick={onOpen}
    title={title}
    aria-current={selected ? 'true' : undefined}
    className={`k-side-row flex h-[50px] w-full shrink-0 items-center gap-2.5 rounded-[14px] px-2.5 text-left ${selected ? 'k-side-row-on' : ''}`}
  >
    <span className="flex h-8 w-8 shrink-0 items-center justify-center">{avatar}</span>
    <span className="flex min-w-0 flex-1 flex-col">
      <span className="truncate text-[13.5px] font-medium leading-[1.35] tracking-[-0.005em] text-white">{title}</span>
      <span className="truncate text-[12px] leading-[1.35] text-white/45">{preview}</span>
    </span>
    {(attention || working) && (
      <span className={`h-[7px] w-[7px] shrink-0 rounded-full ${attention ? 'bg-[#0a84ff]' : 'bg-white/60 status-dot-working'}`} />
    )}
  </Button>
);

export const BotSidebar: React.FC<BotSidebarProps> = ({
  digest,
  rooms,
  setupDraft,
  selected,
  onBack,
  onCreateBot,
  onSelectBot,
  onSelectRoom,
}) => (
  <nav aria-label="Bots" className="k-side flex h-full w-[236px] shrink-0 flex-col">
    <div
      className="relative z-[70] flex h-[44px] shrink-0 items-start justify-between pl-[84px] pr-2.5 pt-[5px]"
      style={{ ['--wails-draggable' as string]: 'no-drag' }}
    >
      <Button
        onClick={onBack}
        title="All bots"
        aria-label="All bots"
        className="k-ios-link flex h-[32px] items-center gap-0.5 rounded-full pr-2 text-[15px]"
      >
        <ChevronLeft size={20} />
        Bots
      </Button>
      <IconButton
        onClick={onCreateBot}
        size={32}
        title={setupDraft.active ? 'Resume bot setup' : 'New bot'}
        aria-label={setupDraft.active ? 'Resume bot setup' : 'New bot'}
        tone="strong"
      >
        <Plus size={18} />
      </IconButton>
    </div>
    <ScrollArea className="min-h-0 flex-1">
      <div className="flex flex-col gap-0.5 px-2.5 pb-4 pt-1">
        {(setupDraft.active || selected === 'setup') && (
          <SideRow
            avatar={<BotAvatar icon={setupDraft.icon} seed={setupDraft.name || 'new-bot'} size={24} />}
            title={setupDraft.name.trim() || 'New bot'}
            preview={setupDraft.busy ? 'Setting up…' : 'Draft'}
            working={setupDraft.busy}
            selected={selected === 'setup'}
            onOpen={onCreateBot}
          />
        )}
        {digest.map((row) => (
          <SideRow
            key={row.botId}
            avatar={<BotAvatar icon={row.botIcon} seed={row.botId} size={24} />}
            title={row.botName}
            preview={previewOf(row)}
            attention={row.status === 'needs_input'}
            working={row.status === 'running'}
            selected={selected === row.botId}
            onOpen={() => onSelectBot(row.botId)}
          />
        ))}
        {rooms.map((room) => (
          <SideRow
            key={room.id}
            avatar={<Hash size={16} className="text-white/55" />}
            title={room.name}
            preview={`${room.memberBotIds.length} ${room.memberBotIds.length === 1 ? 'bot' : 'bots'}`}
            selected={selected === room.id}
            onOpen={() => onSelectRoom(room.id)}
          />
        ))}
      </div>
    </ScrollArea>
  </nav>
);
