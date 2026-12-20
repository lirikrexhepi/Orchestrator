import React from 'react';
import { motion } from 'framer-motion';
import {
  Blocks,
  Folder,
  GitBranch,
  Globe,
  House,
  MaterialIcon,
  Plus,
  Settings,
  Sparkles,
  Terminal,
} from '../common/icons';
import orchestratorLogo from '../../assets/logo/app-icons/blue-base.png';
import { BotAvatar } from '../bots/BotAvatar';
import type { AgentCardMode } from '../agent-session';
import { getFaviconUrl, type WebBookmark } from '../agent-session/useWebBookmarks';
import type { AppUpdateState } from '../sidebar/useAppUpdate';
import { NavRailUpdateButton } from './NavRailUpdateButton';

export interface NavRailProps {
  activeView: 'home' | 'chat';
  appMode?: 'agents' | 'bots';
  onAppModeChange?: (mode: 'agents' | 'bots') => void;
  hasActiveBots?: boolean;
  onHomeClick: () => void;
  onProjectsClick: () => void;
  onSettingsClick: () => void;
  isSettingsOpen?: boolean;
  onSkillsClick?: () => void;
  isSkillsOpen?: boolean;
  onMcpClick?: () => void;
  isMcpOpen?: boolean;
  hasAppUpdate?: boolean;
  appUpdateVersion?: string;
  appUpdate?: AppUpdateState;
  isLight?: boolean;
  // Card mode controls
  cardMode?: AgentCardMode;
  onModeSelect?: (mode: AgentCardMode) => void;
  onGitClick?: () => void;
  hasPreview?: boolean;
  hasServers?: boolean;
  hasChanges?: boolean;
  hasActiveBrowser?: boolean;
  // Bookmarks on sidepanel
  bookmarks?: WebBookmark[];
  currentBrowserUrl?: string;
  onBookmarkClick?: (bm: WebBookmark) => void;
  onBookmarkEdit?: (bm: WebBookmark) => void;
  onAddBookmark?: () => void;
}

export const NavRail: React.FC<NavRailProps> = ({
  activeView,
  appMode = 'agents',
  onAppModeChange,
  hasActiveBots = false,
  onHomeClick,
  onProjectsClick,
  onSettingsClick,
  isSettingsOpen = false,
  onSkillsClick,
  isSkillsOpen = false,
  onMcpClick,
  isMcpOpen = false,
  hasAppUpdate = false,
  appUpdateVersion,
  appUpdate,
  isLight = false,
  cardMode = 'chat',
  onModeSelect,
  onGitClick,
  hasActiveBrowser = false,
  bookmarks = [],
  currentBrowserUrl,
  onBookmarkClick,
  onBookmarkEdit,
  onAddBookmark,
}) => {
  const iconBase =
    'w-[34px] h-[34px] rounded-[10px] flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90';

  const getIconClass = (isActive: boolean) => {
    if (isLight) {
      return `${iconBase} ${
        isActive
          ? 'text-black bg-black/[0.09]'
          : 'text-black/45 hover:text-black/85 hover:bg-black/[0.05]'
      }`;
    }
    return `${iconBase} ${
      isActive
        ? 'text-white bg-white/[0.11]'
        : 'text-white/45 hover:text-white/90 hover:bg-white/[0.06]'
    }`;
  };

  const dividerClass = `w-3.5 h-[1px] my-0.5 ${isLight ? 'bg-black/[0.08]' : 'bg-white/[0.08]'}`;

  const isBots = appMode === 'bots';
  const toggleAppMode = () => onAppModeChange?.(isBots ? 'agents' : 'bots');

  const renderModeToggle = (orientation: 'vertical' | 'horizontal') => {
    if (!onAppModeChange) return null;
    const isHoriz = orientation === 'horizontal';
    return (
      <button
        type="button"
        role="switch"
        aria-checked={isBots}
        aria-label={isBots ? 'Switch to Agent Mode' : 'Switch to Bot Mode'}
        title={isBots ? 'Switch to Agent Mode' : 'Switch to Bot Mode'}
        onClick={toggleAppMode}
        className={`relative cursor-pointer select-none backdrop-blur-xl border transition-transform duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] active:scale-[0.95] ${
          isHoriz
            ? 'h-[36px] w-[68px] rounded-[15px] p-[3px] flex flex-row items-center'
            : 'w-[44px] h-[80px] rounded-[20px] p-[4px] flex flex-col items-center'
        } ${
          isLight
            ? 'bg-white/84 border-black/[0.08] shadow-[0_12px_32px_rgba(0,0,0,0.12)]'
            : 'bg-[#121215]/82 border-white/[0.08] shadow-[0_12px_32px_rgba(0,0,0,0.52)]'
        }`}
      >
        {/* Sliding spring thumb (Emil Kowalski: crisp, fast, zero sloppy bounce, transform-only) */}
        <motion.span
          aria-hidden="true"
          initial={false}
          animate={
            isHoriz
              ? { x: isBots ? 30 : 0, y: 0 }
              : { x: 0, y: isBots ? 36 : 0 }
          }
          transition={{ type: 'spring', stiffness: 540, damping: 36, mass: 0.7 }}
          className={`pointer-events-none absolute ${
            isHoriz
              ? 'top-[3px] left-[3px] w-[30px] h-[30px] rounded-[12px]'
              : 'top-[4px] left-[4px] w-[36px] h-[36px] rounded-[14px]'
          } ${
            isLight
              ? 'bg-black/[0.08] shadow-[inset_0_1px_0_rgba(255,255,255,0.6)]'
              : 'bg-white/[0.11] shadow-[inset_0_1px_0_rgba(255,255,255,0.08)]'
          }`}
        />

        {/* Agents slot */}
        <span
          className={`relative z-10 ${
            isHoriz ? 'w-[30px] h-[30px]' : 'w-[36px] h-[36px]'
          } flex items-center justify-center transition-[transform,opacity] duration-200 ease-[cubic-bezier(0.23,1,0.32,1)] ${
            !isBots ? 'scale-100 opacity-100' : 'scale-[0.86] opacity-55'
          }`}
        >
          <img
            src={orchestratorLogo}
            alt="Orchestrator Agents"
            width={isHoriz ? 18 : 21}
            height={isHoriz ? 18 : 21}
            className="object-contain rounded-[5px]"
            draggable={false}
          />
        </span>

        {/* Bots slot (multi-bot group cluster) */}
        <span
          className={`relative z-10 ${
            isHoriz ? 'w-[30px] h-[30px]' : 'w-[36px] h-[36px]'
          } flex items-center justify-center transition-[transform,opacity] duration-200 ease-[cubic-bezier(0.23,1,0.32,1)] ${
            isBots ? 'scale-100 opacity-100' : 'scale-[0.86] opacity-75'
          }`}
        >
          <span
            className={`relative shrink-0 ${isHoriz ? 'w-[20px] h-[18px]' : 'w-[28px] h-[26px]'}`}
            aria-hidden="true"
          >
            <BotAvatar
              icon="ghost"
              size={isHoriz ? 9 : 13}
              className="absolute top-0 left-0 opacity-90"
            />
            <BotAvatar
              icon="blob"
              size={isHoriz ? 9 : 13}
              className="absolute top-0 right-0 opacity-90"
            />
            <BotAvatar
              icon="cat"
              size={isHoriz ? 11 : 16}
              className="absolute bottom-0 left-1/2 -translate-x-1/2 drop-shadow-[0_1px_2px_rgba(0,0,0,0.6)]"
            />
          </span>
          {hasActiveBots && (
            <span
              className={`absolute top-1 right-1 z-10 w-1.5 h-1.5 rounded-full ${
                isLight ? 'bg-black/80' : 'bg-white/85 animate-pulse'
              }`}
            />
          )}
        </span>
      </button>
    );
  };

  const modeSwitcher = renderModeToggle('vertical');

  if (appMode === 'bots') {
    return onAppModeChange ? (
      <div className="fixed left-[8px] bottom-3 z-40 select-none">
        {modeSwitcher}
      </div>
    ) : null;
  }

  return (
    <aside
      className="w-[60px] h-full shrink-0 flex flex-col items-center justify-between pl-2 pt-3 pb-3 select-none z-30"
    >
      <div
        className={`w-[46px] max-h-[calc(100vh-110px)] rounded-[20px] py-2 px-1 flex flex-col items-center gap-1.5 backdrop-blur-xl border overflow-y-auto no-scrollbar ${
          isLight
            ? 'bg-white/82 border-black/[0.08] shadow-[0_14px_36px_rgba(0,0,0,0.12)]'
            : 'bg-[#121215]/78 border-white/[0.08] shadow-[0_14px_36px_rgba(0,0,0,0.55)]'
        }`}
      >
        {/* Home / New Chat icon */}
        <button
          type="button"
          onClick={onHomeClick}
          className={getIconClass(activeView === 'home' && cardMode === 'chat')}
          title="Home / New Chat (Ctrl+N)"
          aria-label="Home / New Chat"
        >
          <House size={18} strokeWidth={1.75} />
        </button>

        {/* Workspaces / Folder icon -> triggers Dynamic Island projects view */}
        <button
          type="button"
          onClick={onProjectsClick}
          className={getIconClass(false)}
          title="Projects"
          aria-label="Projects"
        >
          <Folder size={18} strokeWidth={1.75} />
        </button>

        <div className={dividerClass} />

        {/* Chat view icon */}
        <button
          type="button"
          onClick={() => onModeSelect?.('chat')}
          className={getIconClass(cardMode === 'chat' && activeView === 'chat')}
          title="Chat"
          aria-label="Chat"
        >
          <MaterialIcon name="chat" size={18} strokeWidth={1.75} />
        </button>

        {/* Preview / Browser view icon */}
        <button
          type="button"
          onClick={() => onModeSelect?.('browser')}
          className={`relative ${getIconClass(cardMode === 'browser')}`}
          title={hasActiveBrowser ? 'Web Browser (active session)' : 'Web Browser'}
          aria-label="Web Browser"
        >
          <Globe size={18} strokeWidth={1.75} />
          {hasActiveBrowser && cardMode !== 'browser' && (
            <span className={`absolute top-1.5 right-1.5 w-1.5 h-1.5 rounded-full ${isLight ? 'bg-black/75' : 'bg-white/85'}`} />
          )}
        </button>

        {/* Terminal view icon */}
        <button
          type="button"
          onClick={() => onModeSelect?.('terminal')}
          className={getIconClass(cardMode === 'terminal')}
          title="Terminal"
          aria-label="Terminal"
        >
          <Terminal size={18} strokeWidth={1.75} />
        </button>

        {/* Changes / Git icon */}
        <button
          type="button"
          onClick={() => {
            if (onGitClick) {
              onGitClick();
            } else {
              onModeSelect?.('changes');
            }
          }}
          className={getIconClass(cardMode === 'changes')}
          title="Git Repository"
          aria-label="Git Repository"
        >
          <GitBranch size={18} strokeWidth={1.75} />
        </button>

        <div className={dividerClass} />

        {/* Skills modal trigger */}
        <button
          type="button"
          onClick={onSkillsClick}
          className={getIconClass(isSkillsOpen)}
          title="Skills"
          aria-label="Skills"
        >
          <Sparkles size={18} strokeWidth={1.75} />
        </button>

        {/* MCP Servers modal trigger */}
        <button
          type="button"
          onClick={onMcpClick}
          className={getIconClass(isMcpOpen)}
          title="MCP Servers"
          aria-label="MCP Servers"
        >
          <Blocks size={18} strokeWidth={1.75} />
        </button>

        {/* Bookmarks Section */}
        {((bookmarks && bookmarks.length > 0) || onAddBookmark) && (
          <div className="flex flex-col items-center w-full">
            <div className={`${dividerClass} mx-auto my-1`} />

            <div className="flex flex-col items-center gap-1 w-full max-h-[180px] overflow-y-auto no-scrollbar py-0.5">
              {bookmarks.map((bm) => {
                const isCurrent =
                  currentBrowserUrl &&
                  currentBrowserUrl.replace(/\/+$/, '').toLowerCase() ===
                    bm.url.replace(/\/+$/, '').toLowerCase();
                return (
                  <button
                    key={bm.id}
                    type="button"
                    onClick={() => onBookmarkClick?.(bm)}
                    onContextMenu={(e) => {
                      e.preventDefault();
                      onBookmarkEdit?.(bm);
                    }}
                    title={`${bm.title}\n${bm.url}${bm.project ? `\n(Project: ${bm.project})` : '\n(Universal)'}\nRight-click to edit`}
                    className={`w-[34px] h-[34px] rounded-[10px] flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90 relative group ${
                      isCurrent
                        ? isLight
                          ? 'bg-black/15'
                          : 'bg-white/18'
                        : isLight
                        ? 'hover:bg-black/[0.06]'
                        : 'hover:bg-white/[0.08]'
                    }`}
                  >
                    <img
                      src={getFaviconUrl(bm.url, bm.favicon)}
                      alt={bm.title}
                      className="w-[17px] h-[17px] object-contain rounded-xs pointer-events-none"
                      onError={(e) => {
                        (e.currentTarget as HTMLElement).style.display = 'none';
                      }}
                    />
                    {bm.project && (
                      <span
                        title={`Project: ${bm.project}`}
                        className={`absolute top-1 right-1 w-1 h-1 rounded-full ${
                          isLight ? 'bg-black/60' : 'bg-white/75'
                        }`}
                      />
                    )}
                  </button>
                );
              })}

              {onAddBookmark && (
                <button
                  type="button"
                  onClick={onAddBookmark}
                  title="Add Web Bookmark"
                  aria-label="Add Web Bookmark"
                  className={getIconClass(false)}
                >
                  <Plus size={18} strokeWidth={1.75} />
                </button>
              )}
            </div>
          </div>
        )}

        <div className={dividerClass} />

        {/* Update & Settings */}
        <NavRailUpdateButton
          appUpdate={appUpdate}
          isLight={isLight}
          fallbackVersion={appUpdateVersion}
        />
        <button
          type="button"
          onClick={onSettingsClick}
          className={`relative ${getIconClass(isSettingsOpen)}`}
          title={hasAppUpdate && appUpdateVersion ? `Settings · Update v${appUpdateVersion} available` : 'Settings'}
          aria-label="Settings"
        >
          <Settings size={18} strokeWidth={1.75} />
          {hasAppUpdate && !appUpdate?.status?.available && (
            <span className={`absolute top-1.5 right-1.5 w-1.5 h-1.5 rounded-full ${isLight ? 'bg-black/80' : 'bg-white/85'}`} />
          )}
        </button>
      </div>

      {/* Bottom-Left Agent ↔ Bot Mode Switcher */}
      {modeSwitcher}
    </aside>
  );
};
