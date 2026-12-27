import { Button, IconButton, Pane, Popover, TextArea } from '../../kit';
import React, { useState, useRef, useEffect } from 'react';
import { Paperclip, Square, ChevronDown, Plus, MaterialIcon, Monitor, Check } from '../common/icons';
import { useOrchestratorStore } from '../orchestrator/useOrchestratorStore';
import { providerIcon } from '../orchestrator/providerIcons';
import { ScrollArea } from '../common/ScrollArea';
import { useModeDock } from './ModeDock';
import { ModelPicker } from '../orchestrator/ModelPicker';
import { AttachmentsState, Attachment, inspectTransferForAttachments } from '../common/useAttachments';
import { AttachmentStrip } from '../common/AttachmentStrip';
import { ProjectsState } from '../orchestrator/useProjects';
import type { DevicesState } from '../orchestrator/useDevices';
import {
  formatLastSeen,
  getSendBlockReason,
  isDeviceSelectable,
  sortDevicesForMenu,
} from '../orchestrator/deviceRouting';
import { peerApp } from '../orchestrator/peerBindings';
import { readChatDrag, isChatDrag } from '../common/chatDrag';
import { markChatContextTarget, leaveChatContextTarget } from '../common/ChatDragLayer';
import { AIModel } from '../orchestrator/types';
import { BotAvatar } from '../bots/BotAvatar';

export interface GlassMentionOption {
  id: string;
  label: string;
  token: string;
  icon?: string;
  subtitle?: string;
}

// Persist the last synced chat key and unsent draft text across GlassInput
// unmounts (e.g. switching to full-page Web, Terminal, or Servers and coming
// back) so neither the selected model nor typed prompt text is ever lost.
let lastSyncedChatKey: string | null = null;
const draftTextByChat = new Map<string, string>();

export function resolveMatchingModel(
  models: AIModel[],
  taskModel?: string,
  taskDriver?: string,
): AIModel | undefined {
  if (!models || models.length === 0 || (!taskModel && !taskDriver)) return undefined;

  const raw = (taskModel || '').trim();
  const lower = raw.toLowerCase();
  const driverLower = (taskDriver || '').toLowerCase();
  const strip = (s: string) => s.replace(/^(opencode|anthropic|openai|google)[\/:]/, '').toLowerCase();

  const providerModels = driverLower
    ? models.filter((m) => m.providerId.toLowerCase() === driverLower)
    : [];
  const pools = driverLower ? [providerModels] : [models];

  const isLegacyOrchestrator =
    lower === 'gemini-pro-orchestrator' ||
    lower.startsWith('gemini-pro-orchestrator-') ||
    lower === 'orchestrator' ||
    lower.startsWith('orchestrator (');

  // 1-3. Exact ID, case-insensitive ID, display name, or legacy orchestrator mapping (strictly driver-scoped when taskDriver is set)
  if (raw) {
    for (const pool of pools) {
      const exact = pool.find((m) => m.id === raw || strip(m.id) === strip(raw));
      if (exact) return exact;

      const caseInsensitive = pool.find((m) => m.id.toLowerCase() === lower || strip(m.id) === strip(lower));
      if (caseInsensitive) return caseInsensitive;

      const nameMatch = pool.find((m) => m.name.toLowerCase() === lower);
      if (nameMatch) return nameMatch;

      if (isLegacyOrchestrator) {
        const orch = pool.find((m) => m.id === 'gemini-pro-orchestrator');
        if (orch) return orch;
      }
    }
  }

  const candidatePool = driverLower ? providerModels : models;

  // Check specific keywords (neon, carbon, argon, hydrogen, opus, sonnet, haiku, flash, pro, gpt-4o, o3-mini, o1, muse)
  if (lower && candidatePool.length > 0) {
    const keywords = [
      'neon',
      'carbon',
      'argon',
      'hydrogen',
      'opus',
      'sonnet',
      'haiku',
      'flash',
      'pro',
      'gpt-4o',
      'o3-mini',
      'o1',
      'muse',
    ];
    for (const kw of keywords) {
      if (lower.includes(kw)) {
        const match = candidatePool.find(
          (m) => m.id.toLowerCase().includes(kw) || m.name.toLowerCase().includes(kw),
        );
        if (match) return match;
      }
    }

    // 5. Contains match on id or name (inside candidatePool only — never cross-provider when taskDriver is specified)
    const containsMatch =
      candidatePool.find((m) => m.id.toLowerCase().includes(lower) || lower.includes(m.id.toLowerCase())) ||
      candidatePool.find((m) => m.name.toLowerCase().includes(lower) || lower.includes(m.name.toLowerCase()));

    if (containsMatch) return containsMatch;
  }

  // 6. If provider matched, fallback to first model of that provider ONLY if no specific model was requested
  if (!raw && providerModels.length > 0) return providerModels[0];

  return undefined;
}

export interface GlassInputProps {
  onSubmit: (
    prompt: string,
    modelId?: string,
    providerId?: string,
    accountId?: string,
    readyAttachments?: Attachment[],
  ) => void | Promise<void>;
  onInterrupt?: () => void;
  onNewChat?: () => void;
  isBusy?: boolean;
  attachments?: AttachmentsState;
  isLight?: boolean;
  projects?: ProjectsState;
  devices?: DevicesState;
  remoteBlockedReason?: string;
  onSwitchToLocal?: () => void;
  activeChatKey?: string;
  activeChatModel?: string;
  activeChatDriver?: string;
  activeChatAccount?: string;
  placeholder?: string;
  hideModelPicker?: boolean;
  compact?: boolean;
  mentions?: GlassMentionOption[];
}

export const GlassInput: React.FC<GlassInputProps> = ({
  onSubmit,
  onInterrupt,
  onNewChat,
  isBusy = false,
  attachments,
  isLight = false,
  projects,
  devices,
  remoteBlockedReason,
  onSwitchToLocal,
  activeChatKey,
  activeChatModel,
  activeChatDriver,
  activeChatAccount,
  placeholder = 'Write a task, or have an agent handle something for you',
  hideModelPicker = false,
  compact = false,
  mentions,
}) => {
  const draftKey = activeChatKey || '__home__';
  const [text, setTextState] = useState(() => draftTextByChat.get(draftKey) ?? '');
  const setText = React.useCallback(
    (next: string | ((prev: string) => string)) => {
      setTextState((prev) => {
        const resolved = typeof next === 'function' ? next(prev) : next;
        if (resolved) {
          draftTextByChat.set(draftKey, resolved);
        } else {
          draftTextByChat.delete(draftKey);
        }
        return resolved;
      });
    },
    [draftKey],
  );

  // Restore the draft belonging to whichever chat is now active
  useEffect(() => {
    setTextState(draftTextByChat.get(draftKey) ?? '');
  }, [draftKey]);

  useEffect(() => {
    const onInsert = (event: Event) => {
      const detail = (event as CustomEvent<{ text?: string; chatKey?: string }>).detail;
      if (detail?.chatKey && detail.chatKey !== draftKey) return;
      const value = detail?.text?.trim();
      if (!value) return;
      setText((prev) => (prev.trim() ? `${prev.replace(/\s+$/, '')}\n${value}` : value));
    };
    window.addEventListener('orchestrator:insert-composer-text', onInsert);
    return () => window.removeEventListener('orchestrator:insert-composer-text', onInsert);
  }, [setText, draftKey]);
  const [isModelPickerOpen, setIsModelPickerOpen] = useState(false);
  const [isProjectPickerOpen, setIsProjectPickerOpen] = useState(false);
  const [isDevicePickerOpen, setIsDevicePickerOpen] = useState(false);
  const [isWaitingToSend, setIsWaitingToSend] = useState(false);
  const sendingRef = useRef(false);
  const [devicePopoverLeft, setDevicePopoverLeft] = useState(0);
  const [remoteBrowseOpen, setRemoteBrowseOpen] = useState(false);
  const [remoteBrowsePath, setRemoteBrowsePath] = useState('');
  const [remoteBrowseParent, setRemoteBrowseParent] = useState<string | undefined>(undefined);
  const [remoteBrowseEntries, setRemoteBrowseEntries] = useState<Array<{ name: string; path: string }>>([]);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const modelPickerRef = useRef<HTMLDivElement>(null);
  const modelButtonRef = useRef<HTMLButtonElement>(null);
  const paneRef = useRef<HTMLElement>(null);
  const { dock, lift } = useModeDock();
  const projectPickerRef = useRef<HTMLDivElement>(null);
  const projectButtonRef = useRef<HTMLButtonElement>(null);
  const devicePickerRef = useRef<HTMLDivElement>(null);
  const deviceButtonRef = useRef<HTMLButtonElement>(null);

  const isRemoteSelected = Boolean(devices?.selectedHostId);
  const homeBlock = devices && devices.selectedHostId ? getSendBlockReason(devices.devices, devices.selectedHostId) : { blocked: false };
  const blockedMessage = remoteBlockedReason || (homeBlock.blocked ? homeBlock.reason : undefined);
  const sortedDevices = devices ? sortDevicesForMenu(devices.devices) : [];
  const showDevicePicker = Boolean(devices && devices.hasPeers && sortedDevices.length > 0);
  const currentDeviceLabel = devices?.selectedDevice?.name || devices?.self?.name || 'This device';

  const loadRemoteDir = React.useCallback(async (dir: string) => {
    if (!devices?.selectedHostId) return;
    const fn = peerApp().BrowseRemoteFolders;
    if (!fn) return;
    try {
      const res = await fn(devices.selectedHostId, dir);
      if (res?.places && !dir) {
        setRemoteBrowsePath('');
        setRemoteBrowseParent(undefined);
        setRemoteBrowseEntries(res.places);
      } else if (res?.folder) {
        setRemoteBrowsePath(res.folder.path);
        setRemoteBrowseParent(res.folder.parent);
        setRemoteBrowseEntries(res.folder.entries ?? []);
      }
    } catch {
      // ignore unreachable browse errors
    }
  }, [devices?.selectedHostId]);

  useEffect(() => {
    const el = paneRef.current;
    if (!el) return;
    const root = document.documentElement.style;
    const observer = new ResizeObserver(() => root.setProperty('--composer', `${el.offsetHeight + 24}px`));
    observer.observe(el);
    return () => {
      observer.disconnect();
      root.removeProperty('--composer');
    };
  }, []);

  useEffect(() => {
    if (!isModelPickerOpen && !isProjectPickerOpen && !isDevicePickerOpen) return;
    const handleDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (modelPickerRef.current && !modelPickerRef.current.contains(target) && !modelButtonRef.current?.contains(target)) {
        setIsModelPickerOpen(false);
      }
      if (
        projectPickerRef.current &&
        !projectPickerRef.current.contains(target) &&
        !projectButtonRef.current?.contains(target)
      ) {
        setIsProjectPickerOpen(false);
        setRemoteBrowseOpen(false);
      }
      if (
        devicePickerRef.current &&
        !devicePickerRef.current.contains(target) &&
        !deviceButtonRef.current?.contains(target)
      ) {
        setIsDevicePickerOpen(false);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setIsModelPickerOpen(false);
        setIsProjectPickerOpen(false);
        setRemoteBrowseOpen(false);
        setIsDevicePickerOpen(false);
      }
    };
    document.addEventListener('mousedown', handleDown);
    document.addEventListener('keydown', handleKey, true);
    return () => {
      document.removeEventListener('mousedown', handleDown);
      document.removeEventListener('keydown', handleKey, true);
    };
  }, [isModelPickerOpen, isProjectPickerOpen, isDevicePickerOpen]);

  const store = useOrchestratorStore();
  const selectedModel = store.getSelectedModel();
  const selectedModelId = selectedModel?.id;
  const provider = selectedModel?.providerId || store.selectedProviderId || '';
  const icon = provider ? providerIcon(provider, isLight) : undefined;
  const selectedSettings = selectedModel ? store.getCurrentModelSettings(selectedModel.id, provider) : undefined;
  const variantLabel = (() => {
    const opts = (selectedModel?.options ?? []).filter(
      (o) => o.id !== 'effort' && o.type === 'select' && (o.choices?.length ?? 0) > 1,
    );
    return opts
      .map((opt) => {
        const chosenId = selectedSettings?.options?.[opt.id];
        const choice =
          (typeof chosenId === 'string'
            ? opt.choices!.find((c) => c.id === chosenId || c.label === chosenId)
            : undefined) ??
          opt.choices!.find((c) => c.default) ??
          opt.choices![0];
        return choice?.label || '';
      })
      .filter(Boolean)
      .join(' / ');
  })();
  const accountName = useOrchestratorStore((state) => {
    const p = state.providers.find((item) => item.id === provider);
    if (!p?.accounts || p.accounts.length < 2) return '';
    const shown = state.shownAccount(p.id);
    return p.accounts.find((account) => account.id === shown)?.name ?? '';
  });

  // Listen for chat context/snippet injections (e.g. from Terminal "Send to chat")
  useEffect(() => {
    const handleInject = (e: Event) => {
      const custom = e as CustomEvent<{ text: string; threadId?: string }>;
      if (!custom.detail?.text) return;
      if (
        custom.detail.threadId &&
        activeChatKey &&
        activeChatKey !== '__home__' &&
        custom.detail.threadId !== activeChatKey
      ) {
        return;
      }
      setText((prev) => {
        const trimmed = prev.trim();
        return trimmed ? `${trimmed}\n\n${custom.detail.text}` : custom.detail.text;
      });
      setTimeout(() => {
        textareaRef.current?.focus();
        if (textareaRef.current) {
          textareaRef.current.selectionStart = textareaRef.current.value.length;
          textareaRef.current.selectionEnd = textareaRef.current.value.length;
        }
      }, 50);
    };

    window.addEventListener('orchestrator:inject-chat-text', handleInject);
    return () => {
      window.removeEventListener('orchestrator:inject-chat-text', handleInject);
    };
  }, [activeChatKey]);

  // Sync selected model to current chat ONLY when switching to a DIFFERENT chat tab.
  // Passive tab sync never calls selectAccount(); Scene.tsx focusSession drives shownAccount.
  useEffect(() => {
    if (hideModelPicker) return;
    if (!activeChatKey || activeChatKey === '__home__') {
      lastSyncedChatKey = activeChatKey ?? null;
      return;
    }

    const driverId = activeChatDriver || store.selectedProviderId;
    const pool = driverId
      ? store.getModelsForProvider(driverId, activeChatAccount || undefined)
      : store.models;
    if (pool.length === 0) {
      if (driverId && !store.fetchedAccountModels[`${driverId}:${activeChatAccount || 'default'}`]) {
        void store.loadAccountModels(driverId, activeChatAccount || 'default');
      }
      return;
    }

    const target = resolveMatchingModel(pool, activeChatModel, driverId);
    const targetProviderId = target?.providerId || driverId || store.selectedProviderId;
    const targetModelId = target?.id || activeChatModel;

    // If a specific chat model was requested for an account whose models aren't fetched yet,
    // trigger loading and do NOT lock lastSyncedChatKey yet so it can sync once models arrive.
    if (activeChatModel && !target) {
      const targetAccount = activeChatAccount || 'default';
      if (targetProviderId && !store.fetchedAccountModels[`${targetProviderId}:${targetAccount}`]) {
        void store.loadAccountModels(targetProviderId, targetAccount);
        return;
      }
    }

    // Crucial: Only sync once on chat tab switch.
    // NEVER re-sync while staying on the same chat, otherwise the user's manual picker clicks get overwritten!
    if (lastSyncedChatKey === activeChatKey) {
      return;
    }
    lastSyncedChatKey = activeChatKey;

    if (targetModelId) {
      store.selectModelSilently(targetModelId, targetProviderId);
      const rawLower = (activeChatModel || '').trim().toLowerCase();
      if (target?.id === 'gemini-pro-orchestrator') {
        const legacyPlanner =
          rawLower === 'gemini-pro-orchestrator-neon'
            ? 'neon'
            : rawLower === 'gemini-pro-orchestrator-argon'
              ? 'argon'
              : undefined;
        if (legacyPlanner) {
          store.setModelSettings(target.id, { options: { plannerModel: legacyPlanner } }, targetProviderId);
        }
      }
    }
  }, [activeChatKey, activeChatModel, activeChatDriver, activeChatAccount, store.models, store.accountModels, store.fetchedAccountModels]);

  // Auto-resize textarea
  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, compact ? 120 : 200)}px`;
  }, [text, compact]);

  // @mention autocomplete state
  const [cursorPos, setCursorPos] = useState(0);
  const [mentionIdx, setMentionIdx] = useState(0);
  const [mentionDismissed, setMentionDismissed] = useState(false);

  const mentionMatch = React.useMemo(() => {
    if (!mentions || mentions.length === 0 || mentionDismissed) return null;
    const before = text.slice(0, cursorPos);
    const m = before.match(/(?:^|\s)@([^\s@]*)$/);
    if (!m) return null;
    const query = m[1].toLowerCase();
    const atOffset = before.lastIndexOf('@');
    const candidates = mentions.filter(
      (opt) =>
        opt.label.toLowerCase().includes(query) ||
        opt.token.toLowerCase().includes(query),
    );
    if (candidates.length === 0) return null;
    return { atOffset, endOffset: cursorPos, candidates };
  }, [mentions, text, cursorPos, mentionDismissed]);

  useEffect(() => {
    setMentionIdx(0);
  }, [mentionMatch?.candidates.length, mentionMatch?.atOffset]);

  const applyMention = (opt: GlassMentionOption) => {
    if (!mentionMatch) return;
    const before = text.slice(0, mentionMatch.atOffset);
    const after = text.slice(mentionMatch.endOffset);
    const insertion = `@${opt.token} `;
    const nextText = before + insertion + after;
    const nextCursor = before.length + insertion.length;
    setText(nextText);
    setCursorPos(nextCursor);
    setMentionDismissed(false);
    window.requestAnimationFrame(() => {
      const el = textareaRef.current;
      if (el) {
        el.focus();
        el.setSelectionRange(nextCursor, nextCursor);
      }
    });
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (mentionMatch && mentionMatch.candidates.length > 0) {
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        setMentionIdx((i) => (i + 1) % mentionMatch.candidates.length);
        return;
      }
      if (e.key === 'ArrowUp') {
        e.preventDefault();
        setMentionIdx((i) => (i - 1 + mentionMatch.candidates.length) % mentionMatch.candidates.length);
        return;
      }
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setMentionDismissed(true);
        return;
      }
      if ((e.key === 'Enter' && !e.shiftKey) || e.key === 'Tab') {
        e.preventDefault();
        const chosen = mentionMatch.candidates[mentionIdx] || mentionMatch.candidates[0];
        if (chosen) applyMention(chosen);
        return;
      }
    }
    if ((e.ctrlKey || e.metaKey) && (e.key === ';' || e.key === 'p')) {
      if (projects) {
        e.preventDefault();
        setIsProjectPickerOpen((prev) => !prev);
        return;
      }
    }
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      handleSend();
    }
  };

  const handlePaste = (e: React.ClipboardEvent) => {
    if (!attachments) return;
    const { files, unusableReason } = inspectTransferForAttachments(e.clipboardData, 'paste');
    if (files.length > 0) {
      e.preventDefault();
      attachments.clearError();
      void attachments.accept(files);
      return;
    }
    if (unusableReason) {
      attachments.reportError(unusableReason);
    }
  };

  const handleDragOver = (e: React.DragEvent) => {
    if (isChatDrag(e.dataTransfer)) {
      markChatContextTarget(e);
      return;
    }
    if (e.dataTransfer.types.includes('Files') || e.dataTransfer.types.includes('text/uri-list')) {
      e.preventDefault();
      e.dataTransfer.dropEffect = 'copy';
    }
  };

  const handleDragLeave = (e: React.DragEvent) => {
    leaveChatContextTarget(e);
  };

  const handleDrop = (e: React.DragEvent) => {
    leaveChatContextTarget(e);
    if (!attachments) return;
    const chat = readChatDrag(e.dataTransfer);
    if (chat) {
      e.preventDefault();
      attachments.addChat(chat);
      return;
    }
    const { files, unusableReason } = inspectTransferForAttachments(e.dataTransfer, 'drop');
    if (files.length > 0) {
      e.preventDefault();
      attachments.clearError();
      void attachments.accept(files);
      return;
    }
    if (unusableReason) {
      e.preventDefault();
      attachments.reportError(unusableReason);
    }
  };

  const handleSend = async () => {
    if (blockedMessage || sendingRef.current) return;
    const trimmed = text.trim();
    const hasPendingOrItems = Boolean(attachments && (attachments.items.length > 0 || attachments.isBusy));
    if (!trimmed && !hasPendingOrItems) return;

    let readyItems: Attachment[] = [];
    if (attachments) {
      if (attachments.isBusy || attachments.items.some((a) => a.pending)) {
        sendingRef.current = true;
        setIsWaitingToSend(true);
        try {
          const result = await attachments.waitUntilReady();
          if (result.hadFailures) {
            return;
          }
          readyItems = result.items;
        } finally {
          sendingRef.current = false;
          setIsWaitingToSend(false);
        }
      } else {
        readyItems = attachments.items.filter((a) => !a.pending);
      }
    }

    if (!trimmed && readyItems.length === 0) return;
    const activeProvider = selectedModel?.providerId || store.selectedProviderId || undefined;
    const activeAccount = activeProvider ? store.shownAccount(activeProvider) : undefined;
    setText('');
    if (textareaRef.current) {
      textareaRef.current.style.height = 'auto';
    }
    await onSubmit(trimmed, selectedModelId, activeProvider, activeAccount, readyItems);
  };

  const canSubmit =
    !blockedMessage &&
    !isWaitingToSend &&
    (text.trim().length > 0 || Boolean(attachments && (attachments.items.length > 0 || attachments.isBusy)));
  const inlineCompact = compact && hideModelPicker && !projects && !onNewChat;

  const renderRightActions = () => (
    <div className="flex items-center gap-1.5 shrink-0">
      {attachments && (
        <IconButton
          onClick={() => attachments.browse()}
          size={28}
          tone="faint"
          title="Attach files"
          aria-label="Attach files"
        >
          <Paperclip size={compact ? 15 : 16} />
        </IconButton>
      )}

      {isBusy ? (
        <Button
          onClick={onInterrupt}
          variant="soft"
          tone="strong"
          className={`rounded-full flex items-center justify-center ${compact ? 'w-[28px] h-[28px]' : 'w-[32px] h-[32px]'}`}
          title="Stop agent"
          aria-label="Stop"
        >
          <Square size={compact ? 10 : 11} className="fill-current" />
        </Button>
      ) : (
        <Button
          disabled={!canSubmit}
          onClick={() => {
            void handleSend();
          }}
          variant={compact ? (canSubmit ? 'solid' : 'soft') : canSubmit ? 'solid' : 'soft'}
          tone={compact ? (canSubmit ? 'inherit' : 'faint') : canSubmit ? 'inherit' : 'faint'}
          className={`rounded-full flex items-center justify-center ${compact ? 'w-[28px] h-[28px]' : 'w-[32px] h-[32px]'}`}
          title={isWaitingToSend ? 'Finishing attachments…' : 'Send task (Enter)'}
          aria-label={isWaitingToSend ? 'Finishing attachments' : 'Send'}
        >
          <svg
            width={compact ? 14 : 16}
            height={compact ? 14 : 16}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="3.2"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M7 17v-2a3 3 0 0 1 3-3h7" />
            <polyline points="13 7 18 12 13 17" />
          </svg>
        </Button>
      )}
    </div>
  );

  return (
    <div
      className="relative w-full max-w-[640px] mx-auto select-none font-(family-name:--app-font) transition-[margin] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)]"
      style={{ marginBottom: lift }}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      {/* @mention Autocomplete Popup */}
      <Popover
        open={Boolean(mentionMatch && mentionMatch.candidates.length > 0)}
        origin={[0, 1]}
        className="absolute bottom-[calc(100%+8px)] left-2 z-50 w-[230px]"
        bodyClassName="flex flex-col p-1.5 text-[12px]"
      >
            <div className="max-h-[200px] overflow-y-auto custom-scrollbar flex flex-col gap-0.5">
              {mentionMatch?.candidates.map((opt, idx) => {
                const active = idx === mentionIdx;
                return (
                  <Button
                    key={opt.id}
                    onMouseDown={(e) => {
                      e.preventDefault();
                      applyMention(opt);
                    }}
                    variant="ghost"
                    tone="normal"
                    selected={active}
                    className={`flex items-center justify-between gap-2 px-2 py-1.5 rounded-full text-left ${active ? 'font-medium' : ''}`}
                  >
                    <span className="flex items-center gap-2 min-w-0">
                      {opt.icon ? (
                        <BotAvatar icon={opt.icon} seed={opt.id} size={15} />
                      ) : (
                        <span className="text-[11px] font-mono opacity-60">@</span>
                      )}
                      <span className="truncate">{opt.label}</span>
                    </span>
                    <span className="text-[10.5px] font-mono opacity-45 shrink-0">@{opt.token}</span>
                  </Button>
                );
              })}
            </div>
      </Popover>

      {!hideModelPicker && (
        <div
          ref={modelPickerRef}
          className="absolute bottom-[calc(100%+10px)] left-0 z-50"
          onClick={(e) => e.stopPropagation()}
        >
          <Popover open={isModelPickerOpen} trigger={modelButtonRef} radius={24}>
            <ModelPicker
              selectedModelId={selectedModelId}
              onSelectModel={(id, providerId) => {
                store.selectModel(id, providerId);
              }}
            />
          </Popover>
        </div>
      )}

      {projects && (
        <Popover
          ref={projectPickerRef}
          open={isProjectPickerOpen}
          trigger={projectButtonRef}
          radius={24}
          role="menu"
          aria-label="Projects"
          className="absolute bottom-[calc(100%+10px)] left-0 z-50 w-[264px]"
          bodyClassName="flex flex-col p-[6px] gap-[2px]"
        >
          {isRemoteSelected && remoteBrowseOpen ? (
            <>
              <div className="flex items-center justify-between gap-2 px-2 py-1 text-[11px] opacity-60">
                <Button
                  variant="ghost"
                  tone="muted"
                  onClick={() => (remoteBrowseParent ? void loadRemoteDir(remoteBrowseParent) : setRemoteBrowseOpen(false))}
                  className="px-1.5 py-0.5 rounded-full text-[11px]"
                >
                  ← Back
                </Button>
                <span className="truncate max-w-[160px]" title={remoteBrowsePath}>
                  {remoteBrowsePath || devices?.selectedDevice?.name}
                </span>
              </div>
              <ScrollArea maxHeight={204} className="flex flex-col gap-[2px]">
                {remoteBrowseEntries.map((entry) => (
                  <ProjectRow
                    key={entry.path}
                    icon="folder"
                    label={entry.name}
                    onPick={() => void loadRemoteDir(entry.path)}
                  />
                ))}
              </ScrollArea>
              {remoteBrowsePath && (
                <>
                  <div className="mx-3 my-1 h-px shrink-0" style={{ background: 'rgba(var(--ink), 0.08)' }} />
                  <ProjectRow
                    icon="check"
                    label="Select this folder"
                    onPick={async () => {
                      if (devices?.selectedHostId) {
                        await devices.addRemoteProject(devices.selectedHostId, remoteBrowsePath);
                      }
                      setRemoteBrowseOpen(false);
                      setIsProjectPickerOpen(false);
                    }}
                  />
                </>
              )}
            </>
          ) : isRemoteSelected && devices ? (
            <>
              {devices.selectedDevice?.name && (
                <div className="px-3 py-1 text-[11px] font-medium opacity-45 truncate">
                  {devices.selectedDevice.name}
                </div>
              )}
              <ScrollArea maxHeight={204} className="flex flex-col gap-[2px]">
                <ProjectRow
                  icon="chat"
                  label="No project"
                  selected={!devices.selectedRemoteProject}
                  onPick={() => {
                    devices.selectRemoteProject(null);
                    setIsProjectPickerOpen(false);
                  }}
                />
                {devices.remoteProjects.map((project) => (
                  <ProjectRow
                    key={project.id || project.path}
                    icon="folder"
                    label={project.name}
                    selected={devices.selectedRemoteProject?.path === project.path}
                    onPick={() => {
                      devices.selectRemoteProject(project);
                      setIsProjectPickerOpen(false);
                    }}
                  />
                ))}
              </ScrollArea>
              <div className="mx-3 my-1 h-px shrink-0" style={{ background: 'rgba(var(--ink), 0.08)' }} />
              <ProjectRow
                icon="add"
                label="Browse folder…"
                onPick={() => {
                  setRemoteBrowseOpen(true);
                  void loadRemoteDir('');
                }}
              />
            </>
          ) : (
            <>
              <ScrollArea maxHeight={204} className="flex flex-col gap-[2px]">
                <ProjectRow
                  icon="chat"
                  label="No project"
                  selected={!projects.active}
                  onPick={() => {
                    void projects.clear();
                    setIsProjectPickerOpen(false);
                  }}
                />
                {projects.projects.map((project) => (
                  <ProjectRow
                    key={project.id}
                    icon={project.missing ? 'folder_off' : 'folder'}
                    label={project.name}
                    note={project.missing ? 'Moved' : undefined}
                    selected={projects.active?.id === project.id}
                    onPick={() => {
                      void projects.select(project.id);
                      setIsProjectPickerOpen(false);
                    }}
                  />
                ))}
              </ScrollArea>
              <div className="mx-3 my-1 h-px shrink-0" style={{ background: 'rgba(var(--ink), 0.08)' }} />
              <ProjectRow
                icon="add"
                label="Open Folder…"
                onPick={async () => {
                  setIsProjectPickerOpen(false);
                  await projects.choose();
                }}
              />
            </>
          )}
        </Popover>
      )}

      {showDevicePicker && devices && (
        <Popover
          ref={devicePickerRef}
          open={isDevicePickerOpen}
          trigger={deviceButtonRef}
          radius={24}
          role="menu"
          aria-label="Devices"
          className="absolute bottom-[calc(100%+10px)] z-50 w-[236px]"
          style={{ left: devicePopoverLeft }}
          bodyClassName="flex flex-col p-[6px] gap-[2px]"
        >
          <ScrollArea maxHeight={204} className="flex flex-col gap-[2px]">
            {sortedDevices.map((dev) => {
              const selected = dev.isSelf
                ? devices.selectedHostId === ''
                : devices.selectedHostId === dev.id;
              const selectable = isDeviceSelectable(dev);
              return (
                <Button
                  key={dev.id}
                  disabled={!selectable}
                  onClick={() => {
                    devices.selectHost(dev.isSelf ? '' : dev.id);
                    setIsDevicePickerOpen(false);
                  }}
                  role="menuitem"
                  variant="ghost"
                  tone={selected ? 'strong' : 'normal'}
                  selected={selected}
                  title={
                    dev.isSelf
                      ? `${dev.name} (this device)`
                      : selectable
                        ? dev.name
                        : `${dev.name} · ${formatLastSeen(dev.lastSeenAt)}`
                  }
                  className={`h-[36px] w-full shrink-0 rounded-full px-3 flex items-center gap-2.5 text-left text-[13px] font-medium tracking-tight ${
                    !selectable ? 'opacity-35 cursor-not-allowed' : ''
                  }`}
                >
                  <Monitor size={15} className="shrink-0 opacity-70" />
                  <span className="min-w-0 flex-1 truncate">{dev.name}</span>
                  {!dev.isSelf && !dev.online && (
                    <span className="shrink-0 text-[11px] opacity-60">Offline</span>
                  )}
                  {selected && <Check size={14} className="shrink-0" />}
                </Button>
              );
            })}
          </ScrollArea>
        </Popover>
      )}

      {dock}

      <Pane
        ref={paneRef}
        radius={26}
        className="flex flex-col"
        style={{
          padding: inlineCompact ? '8px 9px 8px 20px' : compact ? '12px 14px 10px 20px' : '14px 18px 12px',
          gap: compact ? 6 : 10,
        }}
      >
        {/* Top: Project Selector + Device Dropdown (only visible when peers are linked) */}
        {(projects || showDevicePicker) && (
          <div className="relative flex items-center justify-between gap-3 -mt-1 -mb-0.5">
            <div className="flex items-center gap-1 min-w-0">
              {projects && (
                <Button
                  ref={projectButtonRef}
                  onClick={() => {
                    setIsDevicePickerOpen(false);
                    setIsProjectPickerOpen((prev) => {
                      if (prev) setRemoteBrowseOpen(false);
                      return !prev;
                    });
                  }}
                  title="Select Project (Ctrl+;)"
                  variant="ghost"
                  tone="muted"
                  className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[12px] font-medium shrink-0"
                >
                  <MaterialIcon name={!isRemoteSelected && projects.active?.missing ? 'folder_off' : 'folder'} size={14} className="opacity-70" />
                  <span className={`truncate max-w-[180px] ${!isRemoteSelected && projects.active?.missing ? 'opacity-65' : ''}`}>
                    {isRemoteSelected
                      ? (devices?.selectedRemoteProject?.name || 'No Project')
                      : (projects.active?.name || 'No Project')}
                  </span>
                  <ChevronDown size={12} className="opacity-60" />
                </Button>
              )}

              {/* Device dropdown matching the project selector */}
              {showDevicePicker && devices && (
                <Button
                  ref={deviceButtonRef}
                  onClick={() => {
                    setIsProjectPickerOpen(false);
                    setRemoteBrowseOpen(false);
                    const btn = deviceButtonRef.current;
                    const pane = paneRef.current;
                    if (btn && pane) {
                      const left = Math.max(0, btn.getBoundingClientRect().left - pane.getBoundingClientRect().left);
                      setDevicePopoverLeft(left);
                    }
                    setIsDevicePickerOpen((prev) => !prev);
                  }}
                  title="Select Device"
                  variant="ghost"
                  tone="muted"
                  className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[12px] font-medium shrink-0"
                >
                  <Monitor size={13} className="opacity-70 shrink-0" />
                  <span className="truncate max-w-[140px]">{currentDeviceLabel}</span>
                  <ChevronDown size={12} className="opacity-60 shrink-0" />
                </Button>
              )}

              {!isRemoteSelected && projects?.active?.missing && (
                <Button
                  onClick={() => void projects.relocate(projects.active!.id)}
                  title={`Folder not found: ${projects.active.path}`}
                  tone="muted"
                  className="ml-2 text-[11px] font-medium underline underline-offset-2 shrink-0"
                >
                  Folder moved · Locate…
                </Button>
              )}
            </div>
          </div>
        )}

        {blockedMessage && (
          <div className={`flex items-center justify-between gap-2 text-[11.5px] ${isLight ? 'text-black/50' : 'text-white/45'}`}>
            <span className="truncate">{blockedMessage}</span>
            {onSwitchToLocal && (
              <button
                type="button"
                onClick={onSwitchToLocal}
                className={`shrink-0 font-medium cursor-pointer transition-opacity hover:opacity-80 ${
                  isLight ? 'text-black' : 'text-white'
                }`}
              >
                Switch to {devices?.self?.name || 'this device'}
              </button>
            )}
          </div>
        )}

        {attachments?.error && (
          <div
            role="alert"
            className={`flex items-start justify-between gap-2 text-[11.5px] leading-[16px] whitespace-pre-line ${
              isLight ? 'text-rose-600' : 'text-rose-400'
            }`}
          >
            <span className="min-w-0 flex-1">{attachments.error}</span>
            <button
              type="button"
              onClick={() => attachments.clearError()}
              aria-label="Dismiss attachment error"
              className="shrink-0 opacity-70 hover:opacity-100 cursor-pointer"
            >
              ×
            </button>
          </div>
        )}

        {/* Attachments (Horizontal row of uniform 52px square tiles) */}
        {attachments && attachments.items.length > 0 && (
          <div className="flex items-center gap-2 overflow-x-auto custom-scrollbar py-0.5 -mt-1">
            <AttachmentStrip
              items={attachments.items}
              onRemove={attachments.remove}
              compact
              asSquares
            />
          </div>
        )}

        {/* Text Area (+ inline right actions when compact & single-row) */}
        {inlineCompact ? (
          <div className="flex items-center gap-2">
            <TextArea
              ref={textareaRef}
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                setCursorPos(e.target.selectionStart ?? e.target.value.length);
                setMentionDismissed(false);
              }}
              onClick={(e) => setCursorPos(e.currentTarget.selectionStart ?? text.length)}
              onKeyUp={(e) => setCursorPos(e.currentTarget.selectionStart ?? text.length)}
              onKeyDown={handleKeyDown}
              onPaste={handlePaste}
              placeholder={placeholder}
              rows={1}
              variant="plain" className="flex-1 min-w-0 resize-none text-[13.5px] leading-[22px] tracking-tight"
              style={{ minHeight: '22px', maxHeight: '120px' }}
            />
            {renderRightActions()}
          </div>
        ) : (
          <>
            <TextArea
              ref={textareaRef}
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                setCursorPos(e.target.selectionStart ?? e.target.value.length);
                setMentionDismissed(false);
              }}
              onClick={(e) => setCursorPos(e.currentTarget.selectionStart ?? text.length)}
              onKeyUp={(e) => setCursorPos(e.currentTarget.selectionStart ?? text.length)}
              onKeyDown={handleKeyDown}
              onPaste={handlePaste}
              placeholder={placeholder}
              rows={1}
              variant="plain" className="w-full resize-none text-[14px] leading-relaxed tracking-tight"
              style={{ minHeight: compact ? '24px' : '34px', maxHeight: compact ? '120px' : '180px' }}
            />

            {/* Bottom Action Bar */}
            <div className="flex items-center justify-between pt-0.5">
              {/* Left: Model Pill & + Button */}
              <div className="flex items-center gap-1.5">
                {!hideModelPicker && (
                <Button
                  ref={modelButtonRef}
                  onClick={() => {
                    const next = !isModelPickerOpen;
                    setIsModelPickerOpen(next);
                  }}
                  variant="ghost"
                  tone="normal"
                  className="flex items-center gap-1.5 h-[26px] px-2.5 rounded-full"
                  title="Select AI Model"
                >
                  {icon ? (
                    <img
                      src={icon}
                      alt={provider}
                      className="w-3.5 h-3.5 object-contain rounded-sm"
                    />
                  ) : (
                    <div className={`w-2.5 h-2.5 rounded-full ${isLight ? 'bg-black/25' : 'bg-white/30'}`} />
                  )}
                  <span className="text-[12px] font-medium tracking-tight">
                    {selectedModel?.name ?? (store.isLoadingProviders ? 'Loading models…' : 'Select model')}
                    {variantLabel ? ` · ${variantLabel}` : ''}
                  </span>
                  {accountName && (
                    <span className="text-[11px] font-medium tracking-tight opacity-50 truncate max-w-[100px]">
                      · {accountName}
                    </span>
                  )}
                  <ChevronDown size={11} className="opacity-60 shrink-0 ml-0.5" />
                </Button>
                )}

                {/* + Button to open new chat */}
                {onNewChat && (
                  <IconButton
                    onClick={onNewChat}
                    size={24}
                    title="New Chat (Ctrl+N)"
                    aria-label="New Chat"
                  >
                    <Plus size={13} strokeWidth={2.2} />
                  </IconButton>
                )}
              </div>

              {renderRightActions()}
            </div>
          </>
        )}
      </Pane>
    </div>
  );
};

interface ProjectRowProps {
  icon: string;
  label: string;
  note?: string;
  selected?: boolean;
  onPick: () => void;
}

const ProjectRow: React.FC<ProjectRowProps> = ({ icon, label, note, selected = false, onPick }) => (
  <Button
    onClick={onPick}
    role="menuitem"
    variant="ghost"
    tone={selected ? 'strong' : 'normal'}
    selected={selected}
    className="h-[36px] w-full shrink-0 rounded-full px-3 flex items-center gap-2.5 text-left text-[13px] font-medium tracking-tight"
  >
    <MaterialIcon name={icon} size={16} className="shrink-0 opacity-70" />
    <span className={`min-w-0 flex-1 truncate ${note ? 'opacity-60' : ''}`}>{label}</span>
    {note && <span className="shrink-0 text-[11px] opacity-50">{note}</span>}
    {selected && <MaterialIcon name="check" size={14} className="shrink-0" />}
  </Button>
);
