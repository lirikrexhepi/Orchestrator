import React, { useState, useRef, useEffect } from 'react';
import { GlassSquircle } from '../../ui/glass/GlassSquircle';
import { Paperclip, Square, ChevronDown, Plus, MaterialIcon } from '../common/icons';
import { useOrchestratorStore } from '../orchestrator/useOrchestratorStore';
import { providerIcon } from '../orchestrator/providerIcons';
import { ModelPicker } from '../orchestrator/ModelPicker';
import { EffortPicker } from '../orchestrator/EffortPicker';
import { AttachmentsState, filesFromTransfer } from '../common/useAttachments';
import { AttachmentStrip } from '../common/AttachmentStrip';
import { ProjectsState } from '../orchestrator/useProjects';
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
  onSubmit: (prompt: string, modelId?: string, providerId?: string, accountId?: string) => void;
  onInterrupt?: () => void;
  onNewChat?: () => void;
  isBusy?: boolean;
  attachments?: AttachmentsState;
  isLight?: boolean;
  projects?: ProjectsState;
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
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const modelPickerRef = useRef<HTMLDivElement>(null);
  const projectPickerRef = useRef<HTMLDivElement>(null);
  const projectButtonRef = useRef<HTMLButtonElement>(null);

  // Close popups on outside click or Escape
  useEffect(() => {
    if (!isModelPickerOpen && !isProjectPickerOpen) return;
    const handleDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (modelPickerRef.current && !modelPickerRef.current.contains(target)) {
        setIsModelPickerOpen(false);
        store.setEffortPickerOpen(false);
      }
      if (
        projectPickerRef.current &&
        !projectPickerRef.current.contains(target) &&
        !projectButtonRef.current?.contains(target)
      ) {
        setIsProjectPickerOpen(false);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setIsModelPickerOpen(false);
        store.setEffortPickerOpen(false);
        setIsProjectPickerOpen(false);
      }
    };
    document.addEventListener('mousedown', handleDown);
    document.addEventListener('keydown', handleKey, true);
    return () => {
      document.removeEventListener('mousedown', handleDown);
      document.removeEventListener('keydown', handleKey, true);
    };
  }, [isModelPickerOpen, isProjectPickerOpen]);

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
    const files = filesFromTransfer(e.clipboardData);
    if (files.length === 0) return;
    e.preventDefault();
    void attachments.accept(files);
  };

  const handleDragOver = (e: React.DragEvent) => {
    if (isChatDrag(e.dataTransfer)) {
      markChatContextTarget(e);
      return;
    }
    if (e.dataTransfer.types.includes('Files')) {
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
    const files = filesFromTransfer(e.dataTransfer);
    if (files.length === 0) return;
    e.preventDefault();
    void attachments.accept(files);
  };

  const handleSend = () => {
    const trimmed = text.trim();
    if (!trimmed && (!attachments || attachments.items.length === 0)) return;
    const activeProvider = selectedModel?.providerId || store.selectedProviderId || undefined;
    const activeAccount = activeProvider ? store.shownAccount(activeProvider) : undefined;
    onSubmit(trimmed, selectedModelId, activeProvider, activeAccount);
    setText('');
    if (textareaRef.current) {
      textareaRef.current.style.height = 'auto';
    }
  };

  const canSubmit = text.trim().length > 0 || (attachments && attachments.items.length > 0);
  const inlineCompact = compact && hideModelPicker && !projects && !onNewChat;

  const renderRightActions = () => (
    <div className="flex items-center gap-1.5 shrink-0">
      {attachments && (
        <button
          type="button"
          onClick={() => attachments.browse()}
          className={`w-[28px] h-[28px] rounded-full flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90 ${
            isLight
              ? 'text-black/40 hover:text-black hover:bg-black/[0.05]'
              : 'text-white/35 hover:text-white hover:bg-white/[0.06]'
          }`}
          title="Attach files"
          aria-label="Attach files"
        >
          <Paperclip size={compact ? 15 : 16} />
        </button>
      )}

      {isBusy ? (
        <button
          type="button"
          onClick={onInterrupt}
          className={`${compact ? 'w-[28px] h-[28px]' : 'w-[32px] h-[32px]'} rounded-full flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90 ${
            isLight
              ? 'bg-black/10 hover:bg-black/15 text-black'
              : 'bg-white/[0.14] hover:bg-white/[0.22] text-white'
          }`}
          title="Stop agent"
          aria-label="Stop"
        >
          <Square size={compact ? 10 : 11} className="fill-current" />
        </button>
      ) : (
        <button
          type="button"
          disabled={!canSubmit}
          onClick={handleSend}
          className={`${compact ? 'w-[28px] h-[28px]' : 'w-[32px] h-[32px]'} rounded-full flex items-center justify-center transition-all duration-150 active:scale-90 ${
            canSubmit
              ? isLight
                ? 'bg-black text-white hover:bg-black/85 cursor-pointer'
                : 'bg-white text-[#0b0b0d] hover:bg-white/90 cursor-pointer'
              : isLight
                ? 'bg-black/[0.08] text-black/30 cursor-default'
                : 'bg-white/[0.08] text-white/30 cursor-default'
          }`}
          title="Send task (Enter)"
          aria-label="Send"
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
        </button>
      )}
    </div>
  );

  return (
    <div
      className="relative w-full max-w-[640px] mx-auto select-none font-(family-name:--app-font)"
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      {/* @mention Autocomplete Popup */}
      {mentionMatch && mentionMatch.candidates.length > 0 && (
        <div className="absolute bottom-[calc(100%+8px)] left-2 z-50 w-[230px]">
          <GlassSquircle
            radius={14}
            fill={isLight ? 'rgba(255, 255, 255, 0.96)' : 'linear-gradient(135deg, #11100F 0%, #1D1A1A 100%)'}
            frost={20}
            border={{
              strokeWidth: 1,
              align: 'inside',
              gradient: isLight
                ? 'linear-gradient(135deg, rgba(0, 0, 0, 0.2) 0%, rgba(0, 0, 0, 0.05) 50%, rgba(0, 0, 0, 0.15) 100%)'
                : 'linear-gradient(135deg, rgba(255, 255, 255, 0.35) 0%, rgba(255, 255, 255, 0.05) 50%, rgba(255, 255, 255, 0.2) 100%)',
            }}
            style={{
              borderRadius: 14,
              boxShadow: isLight ? '0 10px 30px rgba(0,0,0,0.12)' : '0 12px 36px rgba(0,0,0,0.6)',
              overflow: 'hidden',
            }}
            className="flex flex-col p-1.5 text-[12px]"
          >
            <div className="max-h-[200px] overflow-y-auto custom-scrollbar flex flex-col gap-0.5">
              {mentionMatch.candidates.map((opt, idx) => {
                const active = idx === mentionIdx;
                return (
                  <button
                    key={opt.id}
                    type="button"
                    onMouseDown={(e) => {
                      e.preventDefault();
                      applyMention(opt);
                    }}
                    className={`flex items-center justify-between gap-2 px-2 py-1.5 rounded-[8px] text-left transition-colors cursor-pointer ${
                      active
                        ? isLight
                          ? 'bg-black/[0.08] font-medium text-black'
                          : 'bg-white/[0.12] font-medium text-white'
                        : isLight
                          ? 'hover:bg-black/[0.04] text-black/80'
                          : 'hover:bg-white/[0.06] text-white/80'
                    }`}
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
                  </button>
                );
              })}
            </div>
          </GlassSquircle>
        </div>
      )}

      {/* Model Picker & Effort Picker Popups */}
      {!hideModelPicker && isModelPickerOpen && (
        <div
          ref={modelPickerRef}
          className="absolute bottom-[calc(100%+10px)] left-0 z-50 flex items-end gap-2.5 animate-scale-in"
          onClick={(e) => e.stopPropagation()}
        >
          <ModelPicker
            selectedModelId={selectedModelId}
            onSelectModel={(id, providerId) => {
              store.selectModel(id, providerId);
            }}
            isFloatingPopup
          />
          {store.isEffortPickerOpen && (
            <div className="animate-scale-in">
              <EffortPicker isFloatingPopup />
            </div>
          )}
        </div>
      )}

      {/* Main Glass Input Squircle */}
      <GlassSquircle
        radius={22}
        fill={isLight ? 'rgba(255, 255, 255, 0.90)' : 'linear-gradient(135deg, #0B0A09 0%, #191616 100%)'}
        frost={16}
        border={{
          strokeWidth: 1,
          align: 'inside',
          gradient: isLight
            ? 'linear-gradient(135deg, rgba(0, 0, 0, 0.25) 0%, rgba(0, 0, 0, 0.06) 25%, rgba(0, 0, 0, 0) 45%, rgba(0, 0, 0, 0) 55%, rgba(0, 0, 0, 0.04) 75%, rgba(0, 0, 0, 0.18) 100%)'
            : 'linear-gradient(135deg, rgba(255, 255, 255, 0.45) 0%, rgba(255, 255, 255, 0.10) 25%, rgba(255, 255, 255, 0) 45%, rgba(255, 255, 255, 0) 55%, rgba(255, 255, 255, 0.08) 75%, rgba(255, 255, 255, 0.32) 100%)',
        }}
        style={{
          borderRadius: 22,
          padding: inlineCompact ? '8px 10px 8px 16px' : compact ? '10px 14px' : '14px 18px 12px',
          display: 'flex',
          flexDirection: 'column',
          gap: compact ? 6 : 10,
          boxShadow: isLight
            ? '0 12px 32px rgba(0, 0, 0, 0.06)'
            : '0 14px 40px rgba(0, 0, 0, 0.55)',
        }}
      >
        {/* Top: Project Selector (Visible only when projects prop is provided, e.g. Home view before sending first chat) */}
        {projects && (
          <div className="relative flex items-center -mt-1 -mb-0.5">
            <button
              ref={projectButtonRef}
              type="button"
              onClick={() => setIsProjectPickerOpen((prev) => !prev)}
              title="Select Project (Ctrl+;)"
              className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-[8px] text-[12px] font-medium transition-colors cursor-pointer ${
                isLight
                  ? 'text-black/60 hover:text-black hover:bg-black/[0.05]'
                  : 'text-white/60 hover:text-white hover:bg-white/[0.06]'
              }`}
            >
              <MaterialIcon name={projects.active?.missing ? 'folder_off' : 'folder'} size={14} className="opacity-70" />
              <span className={`truncate max-w-[200px] ${projects.active?.missing ? 'opacity-65' : ''}`}>
                {projects.active?.name || 'No Project'}
              </span>
              <ChevronDown size={12} className="opacity-60" />
            </button>
            {projects.active?.missing && (
              <button
                type="button"
                onClick={() => void projects.relocate(projects.active!.id)}
                title={`Folder not found: ${projects.active.path}`}
                className={`ml-2 text-[11px] font-medium underline underline-offset-2 transition-colors cursor-pointer ${
                  isLight ? 'text-black/60 hover:text-black' : 'text-white/60 hover:text-white'
                }`}
              >
                Folder moved · Locate…
              </button>
            )}

            {/* Floating Glass Project Picker Menu (opens upwards) */}
            {isProjectPickerOpen && (
              <div
                ref={projectPickerRef}
                className="absolute bottom-[calc(100%+8px)] left-0 z-50 w-[210px]"
              >
                <GlassSquircle
                  radius={14}
                  fill={isLight ? 'rgba(255, 255, 255, 0.95)' : 'linear-gradient(135deg, #11100F 0%, #1D1A1A 100%)'}
                  frost={20}
                  border={{
                    strokeWidth: 1,
                    align: 'inside',
                    gradient: isLight
                      ? 'linear-gradient(135deg, rgba(0, 0, 0, 0.2) 0%, rgba(0, 0, 0, 0.05) 50%, rgba(0, 0, 0, 0.15) 100%)'
                      : 'linear-gradient(135deg, rgba(255, 255, 255, 0.35) 0%, rgba(255, 255, 255, 0.05) 50%, rgba(255, 255, 255, 0.2) 100%)',
                  }}
                  style={{
                    borderRadius: 14,
                    boxShadow: isLight
                      ? '0 10px 30px rgba(0,0,0,0.12)'
                      : '0 12px 36px rgba(0,0,0,0.6)',
                    overflow: 'hidden',
                  }}
                  className="flex flex-col p-1.5 text-[12px]"
                >
                  <div className="px-2 py-1 text-[10.5px] uppercase tracking-wider font-semibold opacity-40">
                    Projects
                  </div>
                  <div className="max-h-[220px] overflow-y-auto custom-scrollbar flex flex-col gap-0.5">
                    <button
                      type="button"
                      onClick={() => {
                        void projects.clear();
                        setIsProjectPickerOpen(false);
                      }}
                      className={`flex items-center justify-between gap-2 px-2 py-1.5 rounded-[8px] text-left transition-colors cursor-pointer ${
                        !projects.active
                          ? isLight
                            ? 'bg-black/[0.08] font-semibold text-black'
                            : 'bg-white/15 font-semibold text-white'
                          : isLight
                            ? 'hover:bg-black/[0.05] text-black/80'
                            : 'hover:bg-white/[0.07] text-white/80'
                      }`}
                    >
                      <span className="flex items-center gap-2 truncate">
                        <MaterialIcon name="chat" size={14} className="opacity-70 shrink-0" />
                        <span className="truncate">No project</span>
                      </span>
                      {!projects.active && (
                        <MaterialIcon name="check" size={14} className={isLight ? 'text-black/75 shrink-0' : 'text-white/80 shrink-0'} />
                      )}
                    </button>
                    {projects.projects.length === 0 ? (
                      <div className="px-2 py-1.5 text-[11.5px] opacity-50">
                        No projects yet
                      </div>
                    ) : (
                      projects.projects.map((p) => {
                        const isCurrent = projects.active?.id === p.id;
                        return (
                          <button
                            key={p.id}
                            type="button"
                            onClick={() => {
                              void projects.select(p.id);
                              setIsProjectPickerOpen(false);
                            }}
                            className={`flex items-center justify-between gap-2 px-2 py-1.5 rounded-[8px] text-left transition-colors cursor-pointer ${
                              isCurrent
                                ? isLight
                                  ? 'bg-black/[0.08] font-semibold text-black'
                                  : 'bg-white/15 font-semibold text-white'
                                : isLight
                                  ? 'hover:bg-black/[0.05] text-black/80'
                                  : 'hover:bg-white/[0.07] text-white/80'
                            }`}
                          >
                            <span className="flex items-center gap-2 truncate">
                              <MaterialIcon name={p.missing ? 'folder_off' : 'folder'} size={14} className="opacity-70 shrink-0" />
                              <span className={`truncate ${p.missing ? 'opacity-60' : ''}`}>{p.name}</span>
                            </span>
                            {p.missing ? (
                              <span className="text-[10px] opacity-45 shrink-0">moved</span>
                            ) : isCurrent ? (
                              <MaterialIcon name="check" size={14} className={isLight ? 'text-black/75 shrink-0' : 'text-white/80 shrink-0'} />
                            ) : null}
                          </button>
                        );
                      })
                    )}
                  </div>
                  <div className="my-1 border-t border-white/10" />
                  <button
                    type="button"
                    onClick={async () => {
                      setIsProjectPickerOpen(false);
                      await projects.choose();
                    }}
                    className={`flex items-center gap-2 px-2 py-1.5 rounded-[8px] text-left transition-colors cursor-pointer ${
                      isLight
                        ? 'hover:bg-black/[0.05] text-black/80'
                        : 'hover:bg-white/[0.07] text-white/80'
                    }`}
                  >
                    <Plus size={14} className="opacity-70 shrink-0" />
                    <span>Open Folder…</span>
                  </button>
                </GlassSquircle>
              </div>
            )}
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
            <textarea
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
              className={`flex-1 min-w-0 bg-transparent border-0 outline-none resize-none text-[13.5px] leading-[22px] tracking-tight ${
                isLight
                  ? 'text-black placeholder:text-black/35'
                  : 'text-white/90 placeholder:text-white/35'
              }`}
              style={{ minHeight: '22px', maxHeight: '120px' }}
            />
            {renderRightActions()}
          </div>
        ) : (
          <>
            <textarea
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
              className={`w-full bg-transparent border-0 outline-none resize-none text-[14px] leading-relaxed tracking-tight ${
                isLight
                  ? 'text-black placeholder:text-black/35'
                  : 'text-white/90 placeholder:text-white/35'
              }`}
              style={{ minHeight: compact ? '24px' : '34px', maxHeight: compact ? '120px' : '180px' }}
            />

            {/* Bottom Action Bar */}
            <div className="flex items-center justify-between pt-0.5">
              {/* Left: Model Pill & + Button */}
              <div className="flex items-center gap-1.5">
                {!hideModelPicker && (
                <button
                  type="button"
                  onClick={() => {
                    const next = !isModelPickerOpen;
                    setIsModelPickerOpen(next);
                    if (!next) store.setEffortPickerOpen(false);
                  }}
                  className={`flex items-center gap-1.5 h-[26px] px-2.5 rounded-full transition-all duration-150 cursor-pointer active:scale-95 ${
                    isLight
                      ? 'hover:bg-black/[0.05] text-black/80'
                      : 'hover:bg-white/[0.06] text-white/85'
                  }`}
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
                </button>
                )}

                {/* + Button to open new chat */}
                {onNewChat && (
                  <button
                    type="button"
                    onClick={onNewChat}
                    className={`w-[24px] h-[24px] rounded-full flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90 ${
                      isLight
                        ? 'text-black/50 hover:text-black hover:bg-black/[0.06]'
                        : 'text-white/50 hover:text-white hover:bg-white/[0.08]'
                    }`}
                    title="New Chat (Ctrl+N)"
                    aria-label="New Chat"
                  >
                    <Plus size={13} strokeWidth={2.2} />
                  </button>
                )}
              </div>

              {renderRightActions()}
            </div>
          </>
        )}
      </GlassSquircle>
    </div>
  );
};
