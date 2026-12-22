import React, { useRef, useEffect, useState, useMemo, useCallback } from 'react';
import { createPortal } from 'react-dom';
import { motion, AnimatePresence, useReducedMotion } from 'motion/react';
import { LiquidGlass } from '../../liquid-glass';
import { useTheme } from '../../themes';
import { ActivityOverview } from '../activity/ActivityOverview';
import { AgentSessionFeed, VirtualFeedOptions } from './AgentSessionFeed';
import { AgentBrowserView } from './AgentBrowserView';
import { AgentGitView } from './AgentGitView';
import { ArtifactPane } from '../overlay/ArtifactViewer';
import { useArtifactViewerStore } from '../overlay/artifactStore';
import { AgentServersView } from './AgentServersView';
import { domain, servers } from '../../../wailsjs/go/models';
import { GitState, useGit } from '../git';
import { X, Square, Folder } from '../common/icons';
import { OrbitLoader } from './OrbitLoader';
import { TextShimmer } from './TextShimmer';
import { AgentStreamBlock, SubagentBlockData } from './types';
import { SubagentMenu } from './SubagentMenu';
import { SubagentFullView, WorkspaceSection } from './WorkspacePanel';
import { AgentTerminalView } from './AgentTerminalView';
import { useSmoothScroll } from '../common/useSmoothScroll';
import { usePinnedScroll } from '../common/usePinnedScroll';
import { ChatTitle } from './ChatTitle';
import { ContextRing } from './ContextRing';
import type { ContextUsage } from './contextUsage';
import { collectThreadChanges } from './threadChanges';
import {
  extractSessionChecks,
  extractMcpUsage,
  FileRepoScope,
  groupChangesByRepo,
  normalizeRepoPath,
  RepoChangeGroup,
} from './sessionInspector';
import { SessionInspectorSections } from './SessionInspectorSections';
import { ResolveFileRepos } from '../../../wailsjs/go/main/App';
import { useOrchestratorStore } from '../orchestrator/useOrchestratorStore';
import { parseSwitchNotice } from './NoticeDivider';
import { formatModelBadge, renderChatIcon } from '../common/DynamicIsland';

export type AgentSessionStatus = 'working' | 'finished' | 'idle' | 'error';

export type AgentCardMode = 'chat' | 'browser' | 'terminal' | 'servers' | 'changes';

export interface AgentWindowProps {
  id?: string;
  title?: string;
  subtitle?: string;
  status?: AgentSessionStatus;
  /** Server timestamp of the running turn's start; shows a live timer while working. */
  workStartedAt?: number;
  /** Duration of the most recent finished turn in ms; shown when idle. */
  lastTurnMs?: number;
  contextUsage?: ContextUsage;
  /** Retained for backward compatibility */
  initialPosition?: { x: number; y: number };
  initialSize?: { width: number; height: number };
  minSize?: { width: number; height: number };
  maxSize?: { width: number; height: number };
  modelId?: string;
  driver?: string;
  drivers?: string[];
  models?: string[];
  streamBlocks: AgentStreamBlock[];
  onLoadEarlier?: () => void;
  hasEarlier?: boolean;
  loadingEarlier?: boolean;
  isDraft?: boolean;
  isFocused?: boolean;
  isAnimating?: boolean;
  mode?: 'deck' | 'grid';
  cardMode?: AgentCardMode;
  onCardModeChange?: (mode: AgentCardMode) => void;
  detectedServers?: servers.Server[];
  onStopServer?: (pid: number) => void;
  git?: GitState;
  onFocus?: () => void;
  onSendMessage?: (msg: string, modelId: string, files?: domain.FileRef[]) => void;
  onInterrupt?: () => void;
  onRename?: (title: string) => void | Promise<void>;
  onApprovePlan?: (blockId: string) => void;
  onAnswerQuestion?: (blockId: string, answers: string[]) => void;
  onSkipQuestion?: (blockId: string) => void;
  onDeleteTurn?: (turnId: string) => Promise<void> | void;
  onClose?: () => void;
  onResize?: (width: number, height: number) => void;
  onResizeStart?: () => void;
  onResizeEnd?: () => void;
  projectName?: string;
  projectPath?: string;
  accountName?: string;
  isPreviousChat?: boolean;
  isFullscreen?: boolean;
  onEnterFullscreen?: () => void;
  onExitFullscreen?: () => void;
  isBrowserImmersive?: boolean;
  onBrowserImmersiveChange?: (immersive: boolean) => void;
  isBrowserSplit?: boolean;
  onBrowserSplitChange?: (split: boolean) => void;
  onFloatBrowser?: (info: { sessionId?: string; url: string; title?: string }) => void;
  browserSplitRatio?: number;
  onBrowserSplitRatioChange?: (ratio: number) => void;
  cardWidth?: number;
  cardHeight?: number;
  browserTargetUrl?: string;
  browserTargetNonce?: number;
  onInjectChatText?: (text: string) => void;
  onAttachImage?: (dataUrl: string, filename: string) => void | Promise<void>;
  className?: string;
  style?: React.CSSProperties;
}

const PANEL_STYLE: React.CSSProperties = {
  boxShadow:
    '0 28px 64px -12px rgba(0, 0, 0, 0.65), 0 4px 16px rgba(0, 0, 0, 0.35), inset 0 0.5px 0.5px rgba(255, 255, 255, 0.22)',
};

const FEED_SCROLL_STYLE: React.CSSProperties = {
  overscrollBehavior: 'contain',
};

/** Compact duration label: 9s, 3m 04s, 1h 02m. */
function formatDuration(ms: number): string {
  const totalSeconds = Math.max(0, Math.round(ms / 1000));
  if (totalSeconds < 60) return `${totalSeconds}s`;
  const minutes = Math.floor(totalSeconds / 60);
  if (minutes < 60) return `${minutes}m ${String(totalSeconds % 60).padStart(2, '0')}s`;
  return `${Math.floor(minutes / 60)}h ${String(minutes % 60).padStart(2, '0')}m`;
}

/**
 * AgentWindow Component
 * Sleek, non-draggable physical card matching Felix Haas (Lovable) design.
 * Adapts to Deck (focused carousel) and Grid (Exposé overview) modes.
 */
function lanePathKey(path: string): string {
  return path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();
}

const AgentWindowImpl: React.FC<AgentWindowProps> = ({
  id,
  title = 'Agent',
  subtitle,
  status,
  workStartedAt,
  lastTurnMs,
  contextUsage,
  modelId,
  driver,
  drivers,
  models,
  streamBlocks,
  onLoadEarlier,
  hasEarlier,
  loadingEarlier,
  isDraft = false,
  isFocused = false,
  isAnimating = false,
  mode = 'deck',
  cardMode,
  onCardModeChange,
  detectedServers = [],
  onStopServer,
  git,
  onFocus,
  onSendMessage,
  onInterrupt,
  onRename,
  onApprovePlan,
  onAnswerQuestion,
  onSkipQuestion,
  onDeleteTurn,
  onClose,
  onResize,
  onResizeStart,
  onResizeEnd,
  projectName,
  projectPath,
  accountName,
  isPreviousChat = false,
  isFullscreen = false,
  onEnterFullscreen,
  onExitFullscreen,
  isBrowserImmersive = false,
  onBrowserImmersiveChange,
  isBrowserSplit,
  onBrowserSplitChange,
  onFloatBrowser,
  browserSplitRatio,
  onBrowserSplitRatioChange,
  cardWidth,
  cardHeight,
  browserTargetUrl,
  browserTargetNonce,
  onInjectChatText,
  onAttachImage,
  className = '',
  style,
}) => {
  const cardContainerRef = useRef<HTMLDivElement>(null);
  const feedScrollRef = useRef<HTMLDivElement | null>(null);
  const [feedScrollEl, setFeedScrollEl] = useState<HTMLElement | null>(null);
  const attachFeedScroll = useCallback((element: HTMLElement | null) => {
    feedScrollRef.current = element as HTMLDivElement | null;
    setFeedScrollEl(element);
  }, []);
  const [internalMode, setInternalMode] = useState<AgentCardMode>('chat');
  const activeMode = cardMode !== undefined ? cardMode : internalMode;
  const [internalSplitBrowser, setInternalSplitBrowser] = useState(true);
  const [internalSplitRatio, setInternalSplitRatio] = useState(0.38);
  const splitBrowser = isBrowserSplit !== undefined ? isBrowserSplit : internalSplitBrowser;
  const splitRatio = browserSplitRatio !== undefined ? browserSplitRatio : internalSplitRatio;
  const setSplitBrowser = useCallback(
    (next: boolean | ((prev: boolean) => boolean)) => {
      const resolved = typeof next === 'function' ? next(splitBrowser) : next;
      if (onBrowserSplitChange) onBrowserSplitChange(resolved);
      else setInternalSplitBrowser(resolved);
    },
    [onBrowserSplitChange, splitBrowser],
  );
  const setSplitRatio = useCallback(
    (next: number) => {
      if (onBrowserSplitRatioChange) onBrowserSplitRatioChange(next);
      else setInternalSplitRatio(next);
    },
    [onBrowserSplitRatioChange],
  );
  const bodyContainerRef = useRef<HTMLDivElement>(null);
  const artifactTarget = useArtifactViewerStore((s) => s.target);
  const isSplitArtifact = Boolean(artifactTarget) && activeMode === 'chat' && mode !== 'grid';
  const browserHeader = activeMode === 'browser';
  const hideChatChrome = activeMode === 'browser' || activeMode === 'terminal' || activeMode === 'changes' || isSplitArtifact;
  const immersive = isBrowserImmersive && isFullscreen && browserHeader;
  const isSplitBrowser = splitBrowser && activeMode === 'browser' && mode !== 'grid';
  const isSplitChat = isSplitBrowser || isSplitArtifact;
  const [isDraggingSplit, setIsDraggingSplit] = useState(false);
  const [splitAnimating, setSplitAnimating] = useState(false);
  useEffect(() => {
    setSplitAnimating(true);
    const timer = window.setTimeout(() => setSplitAnimating(false), 280);
    return () => window.clearTimeout(timer);
  }, [activeMode, isSplitBrowser]);

  const driverProgression = useMemo(() => {
    const steps: Array<{ driver: string; model?: string }> = [];

    // 1. Scan streamBlocks for notice switches
    for (const b of streamBlocks) {
      if (b.type === 'notice' && b.label) {
        const parsed = parseSwitchNotice(b.label);
        if (parsed) {
          if (parsed.fromDriver && steps.length === 0) {
            steps.push({ driver: parsed.fromDriver, model: parsed.fromModel });
          }
          if (parsed.toDriver) {
            const prev = steps[steps.length - 1];
            if (!prev || prev.driver.toLowerCase() !== parsed.toDriver.toLowerCase() || (parsed.toModel && prev.model !== parsed.toModel)) {
              steps.push({ driver: parsed.toDriver, model: parsed.toModel });
            }
          }
        }
      }
    }

    // 2. Fallback to passed drivers/models array if available and multiple
    if (steps.length === 0 && Array.isArray(drivers) && drivers.length > 1) {
      for (let i = 0; i < drivers.length; i++) {
        const d = drivers[i];
        if (d && !steps.some((s) => s.driver.toLowerCase() === d.toLowerCase())) {
          steps.push({ driver: d, model: models?.[i] });
        }
      }
    }

    // 3. If there is a current driver that is different from the first step
    if (steps.length === 1 && driver && driver.toLowerCase() !== steps[0].driver.toLowerCase()) {
      steps.push({ driver, model: modelId });
    }

    return steps;
  }, [streamBlocks, drivers, models, driver, modelId]);

  const activeDriver = useMemo(() => {
    if (driverProgression.length > 0) {
      return driverProgression[driverProgression.length - 1].driver;
    }
    return driver || '';
  }, [driverProgression, driver]);

  const activeModel = useMemo(() => {
    if (driverProgression.length > 0) {
      return driverProgression[driverProgression.length - 1].model || modelId;
    }
    return modelId;
  }, [driverProgression, modelId]);
  // Secondary tabs (browser iframe, git, servers) mount on first visit only,
  // instead of every card running all five views at once.
  const [visited, setVisited] = useState<ReadonlySet<AgentCardMode>>(() => new Set<AgentCardMode>(['chat']));
  useEffect(() => {
    setVisited((prev) => (prev.has(activeMode) ? prev : new Set([...prev, activeMode])));
  }, [activeMode]);

  const OVERSHOOT_PX = 16;
  const WIDE_LOCK_PX = 18;
  const WIDE_RELEASE_PX = 70;
  const WIDE_HOLD_MS = 380;
  const OVERSHOOT_HOLD_MS = 1000;
  const [isPulsing, setIsPulsing] = useState(false);
  const [isDraggingResize, setIsDraggingResize] = useState(false);

  const [liveSize, setLiveSize] = useState({
    width: cardWidth || 680,
    height: cardHeight || 690,
  });

  useEffect(() => {
    if (!isDraggingResize) {
      setLiveSize({
        width: cardWidth || 680,
        height: cardHeight || 690,
      });
    }
  }, [cardWidth, cardHeight, isDraggingResize]);

  const handleGrabPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (mode === 'grid' || !onResize || isFullscreen) return;
    e.preventDefault();
    e.stopPropagation();

    const startX = e.clientX;
    const startY = e.clientY;
    const rect = cardContainerRef.current?.getBoundingClientRect();
    const startW = rect ? Math.round(rect.width) : (cardWidth || 680);
    const startH = rect ? Math.round(rect.height) : (cardHeight || 690);

    let lastW = startW;
    let lastH = startH;
    let overshootTimer = 0;

    const isBrowserResize = activeMode === 'browser';
    const viewportRect = isBrowserResize
      ? cardContainerRef.current?.querySelector('[data-browser-viewport]')?.getBoundingClientRect()
      : undefined;
    const overheadW = viewportRect && rect ? rect.width - viewportRect.width : 0;
    const overheadH = viewportRect && rect ? rect.height - viewportRect.height : 0;
    let lockedUntil = 0;
    let isLocked = false;

    setIsDraggingResize(true);
    onResizeStart?.();

    const handlePointerMove = (moveEvent: PointerEvent) => {
      const deltaX = moveEvent.clientX - startX;
      const deltaY = startY - moveEvent.clientY; // dragging up increases height

      // Symmetrical expansion: dragging right increases width symmetrically
      const rawW = startW + deltaX * 2;
      const rawH = startH + deltaY;

      const STEP = 25;
      const snappedW = Math.round(rawW / STEP) * STEP;
      const snappedH = Math.round(rawH / STEP) * STEP;

      const minW = 650;
      const maxW = Math.min(isBrowserResize ? 1900 : 1350, Math.floor((window.innerWidth - 60) / STEP) * STEP);
      const minH = 450;
      const maxH = Math.min(isBrowserResize ? 1000 : 880, Math.floor((window.innerHeight - 190) / STEP) * STEP);

      const clampedW = Math.max(minW, Math.min(maxW, snappedW));
      let clampedH = Math.max(minH, Math.min(maxH, snappedH));

      if (isBrowserResize && viewportRect) {
        const wideH = Math.round(((clampedW - overheadW) * 9) / 16 + overheadH);
        if (wideH >= minH && wideH <= maxH) {
          const gap = Math.abs(clampedH - wideH);
          const now = performance.now();
          if (isLocked) {
            if (gap > WIDE_RELEASE_PX || (now > lockedUntil && gap > WIDE_LOCK_PX)) {
              isLocked = false;
            }
          } else if (gap <= WIDE_LOCK_PX) {
            isLocked = true;
            lockedUntil = now + WIDE_HOLD_MS;
          }
          if (isLocked) clampedH = wideH;
        } else {
          isLocked = false;
        }
      }

      const overshoot = rawH - maxH > OVERSHOOT_PX || rawW - maxW > OVERSHOOT_PX * 2;
      if (overshoot && !overshootTimer && onEnterFullscreen) {
        setIsPulsing(true);
        overshootTimer = window.setTimeout(() => {
          setIsPulsing(false);
          stopDrag();
          onEnterFullscreen();
        }, OVERSHOOT_HOLD_MS);
      } else if (!overshoot && overshootTimer) {
        window.clearTimeout(overshootTimer);
        overshootTimer = 0;
        setIsPulsing(false);
      }

      if (clampedW !== lastW || clampedH !== lastH) {
        lastW = clampedW;
        lastH = clampedH;
        setLiveSize({ width: clampedW, height: clampedH });
        onResize(clampedW, clampedH);
      }
    };

    const stopDrag = () => {
      window.clearTimeout(overshootTimer);
      overshootTimer = 0;
      setIsPulsing(false);
      setIsDraggingResize(false);
      onResizeEnd?.();
      window.removeEventListener('pointermove', handlePointerMove);
      window.removeEventListener('pointerup', stopDrag);
      window.removeEventListener('pointercancel', stopDrag);
    };

    window.addEventListener('pointermove', handlePointerMove);
    window.addEventListener('pointerup', stopDrag);
    window.addEventListener('pointercancel', stopDrag);
  };

  const setMode = (m: AgentCardMode) => {
    if (onCardModeChange) onCardModeChange(m);
    else setInternalMode(m);
  };

  const handleSendTerminalToChat = (snippet: string) => {
    if (onInjectChatText) {
      onInjectChatText(snippet);
    } else {
      window.dispatchEvent(
        new CustomEvent('orchestrator:inject-chat-text', {
          detail: { text: snippet, threadId: id },
        })
      );
    }
    setMode('chat');
  };

  const handleAttachBrowserImage = useCallback(
    (dataUrl: string, filename: string) => {
      if (onAttachImage) {
        void onAttachImage(dataUrl, filename);
      } else {
        window.dispatchEvent(
          new CustomEvent('orchestrator:attach-image', {
            detail: { dataUrl, filename, threadId: id },
          }),
        );
      }
      if (!isSplitBrowser) {
        setMode('chat');
      }
    },
    [onAttachImage, id, isSplitBrowser],
  );

  const handleSplitDividerPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    const container = bodyContainerRef.current;
    if (!container) return;
    setIsDraggingSplit(true);
    const onMove = (ev: PointerEvent) => {
      const rect = container.getBoundingClientRect();
      if (rect.width <= 0) return;
      const ratio = Math.max(0.25, Math.min(0.75, (ev.clientX - rect.left) / rect.width));
      setSplitRatio(ratio);
    };
    const onUp = () => {
      setIsDraggingSplit(false);
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onUp);
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onUp);
  };

  const smoothScroll = useSmoothScroll(feedScrollRef, {
    speed: 1.0,
    enabled: (activeMode === 'chat' || isSplitBrowser) && mode !== 'grid',
  });

  const [openSubagentId, setOpenSubagentId] = useState<string | null>(null);
  const closeSubagent = useCallback(() => setOpenSubagentId(null), []);
  const setSubagentViewOpen = useOrchestratorStore((s) => s.setSubagentViewOpen);
  useEffect(() => {
    setSubagentViewOpen(Boolean(openSubagentId && isFocused));
    return () => setSubagentViewOpen(false);
  }, [openSubagentId, isFocused, setSubagentViewOpen]);
  const subagents = useMemo(
    () => streamBlocks.filter((block): block is SubagentBlockData => block.type === 'subagent'),
    [streamBlocks],
  );

  const [activeGitPath, setActiveGitPath] = useState<string | undefined>(undefined);
  const [focusedGitFile, setFocusedGitFile] = useState<{ path: string; nonce: number } | null>(null);

  useEffect(() => {
    setActiveGitPath(undefined);
    setFocusedGitFile(null);
  }, [projectPath, id]);

  const effectiveGitRoot = activeGitPath || projectPath;
  const threadGit = useGit(
    Boolean(effectiveGitRoot) && ((isFullscreen && isFocused) || activeMode === 'changes'),
    effectiveGitRoot,
  );
  const laneGit = effectiveGitRoot ? threadGit : git;
  const projectKey = effectiveGitRoot ? lanePathKey(effectiveGitRoot) : '';
  const matchingLane =
    laneGit?.lanes.find(
      (l) =>
        (id && l.threadId === id) ||
        (subtitle && l.branch === subtitle) ||
        (l.title && id && l.title.includes(id)),
    ) ||
    (projectKey ? laneGit?.lanes.find((l) => lanePathKey(l.path) === projectKey) : undefined) ||
    laneGit?.lanes.find((l) => l.isMain);

  const threadChanges = useMemo(() => collectThreadChanges(streamBlocks, projectPath), [streamBlocks, projectPath]);

  const isWorking =
    status === 'working' ||
    (status === undefined &&
      streamBlocks.some(
        (b) =>
          (b.type === 'thinking' && b.isThinking) ||
          (b.type === 'tool_bash' && b.status === 'running') ||
          (b.type === 'tool_search' && b.isSearching),
      ));

  const hasLiveIndicator = streamBlocks.some(
    (block) =>
      (block.type === 'thinking' && block.isThinking) ||
      (block.type === 'text' && block.isStreaming) ||
      (block.type === 'tool_bash' && block.status === 'running') ||
      (block.type === 'tool_search' && block.isSearching) ||
      (block.type === 'tool_edit' && (block as any).status === 'running') ||
      (block.type === 'tool_group' && block.items?.some((i) => i.status === 'running')),
  );

  // Sync Lenis if LegendList MVCP or prepend compensation shifts scrollTop while a smooth glide is active.
  useEffect(() => {
    if (!feedScrollEl) return;
    const syncLenisOnExternalShift = () => {
      const lenis = smoothScroll.lenis.current;
      if (!lenis || !lenis.isSmooth) return;
      if (Math.abs(feedScrollEl.scrollTop - lenis.scroll) > 4) {
        lenis.dimensions.resize();
        smoothScroll.stopGlide();
      }
    };
    feedScrollEl.addEventListener('scroll', syncLenisOnExternalShift, { passive: true });
    return () => {
      feedScrollEl.removeEventListener('scroll', syncLenisOnExternalShift);
    };
  }, [feedScrollEl, smoothScroll.lenis, smoothScroll.stopGlide]);

  usePinnedScroll(feedScrollRef, [streamBlocks, isWorking], {
    scroll: (el, top) => {
      const lenis = smoothScroll.lenis.current;
      if (lenis) {
        lenis.scrollTo(top, { duration: 0.32, easing: (t: number) => 1 - Math.pow(2, -10 * t) });
      } else {
        el.scrollTop = top;
      }
    },
    snap: (el, top) => {
      const lenis = smoothScroll.lenis.current;
      if (lenis) {
        lenis.dimensions.resize();
        lenis.scrollTo(top, { immediate: true });
        if (Math.abs(el.scrollTop - top) > 1) {
          el.scrollTop = top;
          lenis.resize();
        }
      } else {
        el.scrollTop = top;
      }
    },
    onUnpin: () => smoothScroll.stopGlide(),
    element: feedScrollEl,
  });

  const isGrid = mode === 'grid';
  const openSubagent = useMemo(
    () => (openSubagentId ? subagents.find((agent) => agent.id === openSubagentId) ?? null : null),
    [openSubagentId, subagents],
  );
  const openChanges = useCallback(
    (group?: RepoChangeGroup) => {
      setOpenSubagentId(null);
      if (group?.isGit && group.root) {
        setActiveGitPath(group.root);
      } else if (!group) {
        setActiveGitPath(undefined);
      }
      if (onCardModeChange) onCardModeChange('changes');
      else setInternalMode('changes');
    },
    [onCardModeChange],
  );

  const openFileInChanges = useCallback(
    (filePath: string, group?: RepoChangeGroup) => {
      setOpenSubagentId(null);
      if (group?.isGit && group.root) {
        setActiveGitPath(group.root);
      }
      setFocusedGitFile({ path: filePath, nonce: Date.now() });
      if (onCardModeChange) onCardModeChange('changes');
      else setInternalMode('changes');
    },
    [onCardModeChange],
  );

  const checks = useMemo(() => extractSessionChecks(streamBlocks), [streamBlocks]);
  const mcps = useMemo(() => extractMcpUsage(streamBlocks), [streamBlocks]);

  const [repoScopes, setRepoScopes] = useState<Record<string, FileRepoScope>>({});
  const resolvedPathsRef = useRef<Record<string, FileRepoScope>>({});

  const uniqueDirsKey = useMemo(() => {
    const dirs = new Set<string>();
    if (projectPath) dirs.add(projectPath.trim());
    for (const change of threadChanges) {
      if (change.path) {
        dirs.add(change.path);
        const lastSlash = Math.max(change.path.lastIndexOf('/'), change.path.lastIndexOf('\\'));
        if (lastSlash > 0) {
          dirs.add(change.path.slice(0, lastSlash));
        }
      }
    }
    return Array.from(dirs).sort().join('||');
  }, [threadChanges, projectPath]);

  useEffect(() => {
    if (!uniqueDirsKey) return;
    const paths = uniqueDirsKey.split('||').filter(Boolean);
    const needed = paths.filter((p) => !resolvedPathsRef.current[p]);
    if (needed.length === 0) {
      setRepoScopes({ ...resolvedPathsRef.current });
      return;
    }
    let cancelled = false;
    ResolveFileRepos(needed)
      .then((resolved) => {
        if (cancelled || !resolved) return;
        Object.assign(resolvedPathsRef.current, resolved);
        setRepoScopes({ ...resolvedPathsRef.current });
      })
      .catch((err) => {
        console.warn('ResolveFileRepos error:', err);
      });
    return () => {
      cancelled = true;
    };
  }, [uniqueDirsKey]);
  const showOverview = isDraft && streamBlocks.length === 0;
  const reduceMotion = useReducedMotion();
  const chatCrossfade = reduceMotion
    ? { duration: 0.15 }
    : { duration: 0.35, ease: [0.32, 0.72, 0, 1] as const };

  const MODE_INDEX: Record<AgentCardMode, number> = {
    chat: 0,
    browser: 1,
    terminal: 2,
    servers: 3,
    changes: 4,
  };

  const insetForDock = (base: React.CSSProperties): React.CSSProperties =>
    immersive || hideChatChrome ? { ...base, top: 0, right: 0, bottom: 0, left: 0 } : isFullscreen ? { ...base, bottom: 0, left: 0 } : base;

  const getTabStyle = (modeKey: AgentCardMode): React.CSSProperties => {
    const diff = MODE_INDEX[modeKey] - MODE_INDEX[activeMode];
    const isActive = diff === 0;
    if (reduceMotion) {
      return {
        transform: 'none',
        opacity: isActive ? 1 : 0,
        visibility: isActive ? 'visible' : 'hidden',
        pointerEvents: isActive && !isGrid ? 'auto' : 'none',
        zIndex: isActive ? 10 : 1,
        transition: 'opacity 140ms cubic-bezier(0.23, 1, 0.32, 1)',
      };
    }
    return {
      transform: isActive
        ? 'translate3d(0, 0, 0) scale(1)'
        : `translate3d(${diff > 0 ? '44px' : '-44px'}, 0, 0) scale(0.99)`,
      opacity: isActive ? 1 : 0,
      visibility: isActive ? 'visible' : 'hidden',
      pointerEvents: isActive && !isGrid ? 'auto' : 'none',
      zIndex: isActive ? 10 : 1,
      transition: isActive
        ? 'transform 260ms cubic-bezier(0.32, 0.72, 0, 1), opacity 220ms cubic-bezier(0.23, 1, 0.32, 1), visibility 0ms linear 0ms'
        : 'transform 180ms cubic-bezier(0.23, 1, 0.32, 1), opacity 150ms cubic-bezier(0.23, 1, 0.32, 1), visibility 0ms linear 180ms',
      willChange: isActive ? 'auto' : 'transform, opacity',
    };
  };

  const feedVirtual = useMemo<VirtualFeedOptions>(
    () => ({
      className: `absolute inset-0 overflow-y-auto overflow-x-hidden custom-scrollbar ${
        isSplitChat
          ? 'pt-[58px] pb-[150px] px-4'
          : isFullscreen
            ? 'pt-4 pb-[180px] px-4'
            : 'py-2.5 pr-2'
      } ${
        isGrid ? 'pointer-events-none select-none' : ''
      }`,
      style: { ...FEED_SCROLL_STYLE },
      itemClassName: `w-full min-w-0 flex flex-col ${isFullscreen && !isSplitChat ? 'max-w-[880px] mx-auto' : ''}`,
      onScrollElement: attachFeedScroll,
      footer:
        isWorking && !hasLiveIndicator ? (
          <div className="flex items-center gap-2 pt-3 pl-0.5">
            <OrbitLoader size={13} />
            <TextShimmer
              duration={1.5}
              className="text-[12px] font-medium font-(family-name:--app-font) tracking-tight"
            >
              Thinking
            </TextShimmer>
          </div>
        ) : undefined,
    }),
    [isSplitChat, isFullscreen, isGrid, isWorking, hasLiveIndicator, attachFeedScroll],
  );

  const repoGroups = useMemo(
    () => groupChangesByRepo(threadChanges, repoScopes, projectPath),
    [threadChanges, repoScopes, projectPath],
  );
  const normProjPath = projectPath ? normalizeRepoPath(projectPath).toLowerCase() : '';
  const hasMultiRepoChanges =
    repoGroups.length > 1 ||
    (Boolean(normProjPath) &&
      repoGroups.some((g) => g.isGit && normalizeRepoPath(g.root).toLowerCase() !== normProjPath));

  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';
  const effectiveProjectName =
    projectName ||
    (projectPath ? projectPath.replace(/\\/g, '/').split('/').filter(Boolean).pop() : undefined) ||
    (matchingLane?.path ? matchingLane.path.replace(/\\/g, '/').split('/').filter(Boolean).pop() : undefined);
  const shouldShowProject = Boolean(isPreviousChat && effectiveProjectName);

  const workspaceSection = useMemo(
    () => (
      <WorkspaceSection
        isLight={isLight}
        projectName={effectiveProjectName}
        path={projectPath}
        lane={matchingLane ?? null}
        hideBranchHeader={hasMultiRepoChanges}
        onOpenChanges={() => openChanges()}
        onClose={onClose}
      />
    ),
    [isLight, effectiveProjectName, projectPath, matchingLane, hasMultiRepoChanges, openChanges, onClose],
  );

  const inspectorSection = useMemo(
    () => (
      <SessionInspectorSections
        isLight={isLight}
        changes={threadChanges}
        repoScopes={repoScopes}
        checks={checks}
        contextUsage={contextUsage}
        mcps={mcps}
        workspaceCwd={projectPath}
        onOpenChanges={openChanges}
        onOpenFile={openFileInChanges}
      />
    ),
    [isLight, threadChanges, repoScopes, checks, contextUsage, mcps, projectPath, openChanges, openFileInChanges],
  );

  const projectMeta = (
    <>
      {shouldShowProject && (
        <span className={'inline-flex items-center gap-1 shrink-0 font-medium font-(family-name:--app-font) tracking-tight ' + (isFullscreen ? 'text-[13px] gap-1.5 ' : 'text-[11px] ') + (isLight ? 'text-black/55' : 'text-white/50')} title={'Project: ' + effectiveProjectName}>
          <Folder size={isFullscreen ? 15 : 12} strokeWidth={1.75} />
          {effectiveProjectName}
        </span>
      )}
      {accountName && (
        <span
          className={'inline-flex items-center shrink-0 rounded-full border font-medium font-(family-name:--app-font) tracking-tight ' + (isFullscreen ? 'h-[20px] px-2 text-[12px] ' : 'h-[16px] px-1.5 text-[10px] ') + (isLight ? 'border-black/10 bg-black/[0.04] text-black/60' : 'border-white/10 bg-white/[0.06] text-white/60')}
          title={'Account: ' + accountName}
        >
          {accountName}
        </span>
      )}
      {subtitle && (
        <span className={`font-medium font-(family-name:--app-font) tracking-tight truncate hidden sm:inline ${isFullscreen ? 'text-[13px]' : 'text-[11px]'} ${isLight ? 'text-black/45' : 'text-white/40'}`}>
          · {subtitle}
        </span>
      )}
    </>
  );

  return (
    <div
      ref={cardContainerRef}
      data-agent-card
      onClick={onFocus}
      className={`select-none transition-opacity duration-300 ease-[cubic-bezier(0.32,0.72,0,1)] ${isPulsing ? 'animate-size-pulse' : ''} ${
        isGrid
          ? 'cursor-pointer group/card active:scale-[0.985] transition-transform duration-150 ease-out'
          : 'pointer-events-auto'
      } ${className}`}
      style={style}
    >
      <LiquidGlass
        variant="panel"
        surface="squircle"
        radius={isFullscreen ? 0 : 24}
        bezelWidth={18}
        glassThickness={24}
        refractionScale={0.8}
        blur={0.55}
        disableRefraction={isGrid || isFullscreen || currentTheme.glass.mode === 'stealth'}
        specularOpacity={isLight ? 0.3 : 0.65}
        specularSaturation={6}
        lightAngle={-45}
        tint={isFullscreen ? 'transparent' : 'var(--theme-panel-bg)'}
        shadow={isLight ? 'subtle' : 'apple'}
        border={
          isLight
            ? (isFullscreen ? 'none' : '1px solid var(--theme-panel-border, rgba(0, 0, 0, 0.08))')
            : (isFullscreen ? 'none' : '1px solid var(--theme-panel-border, rgba(255, 255, 255, 0.12))')
        }
        className={`w-full h-full ${immersive || hideChatChrome ? 'p-0' : isFullscreen ? 'p-4 pt-[60px]' : 'p-4'} ${isLight ? 'text-[#030303]' : 'text-white'} shadow-2xl relative box-border transition-all duration-200 ease-out ${
          isGrid
            ? (isLight
                ? 'group-hover/card:border-black/25 group-hover/card:shadow-[0_20px_48px_-12px_rgba(0,0,0,0.2),0_0_0_1px_rgba(0,0,0,0.1)]'
                : 'group-hover/card:border-white/35 group-hover/card:shadow-[0_28px_64px_-12px_rgba(0,0,0,0.8),0_0_0_1px_rgba(255,255,255,0.15)]')
            : ''
        }`}
        style={isFullscreen ? { boxShadow: 'none' } : isLight ? {
          boxShadow: '0 20px 48px -12px rgba(0, 0, 0, 0.12), 0 4px 16px rgba(0, 0, 0, 0.06), inset 0 0.5px 0.5px rgba(255, 255, 255, 0.9)',
        } : PANEL_STYLE}
      >
        <div className="flex flex-col h-full w-full min-h-0 overflow-hidden">
          {/* Top Grab Accent Handle (signature Lovable pill) - Draggable to resize card with stepped jumping */}
          <div
            onPointerDown={handleGrabPointerDown}
            title={mode !== 'grid' ? "Drag to resize card (25px steps)" : undefined}
            className={`relative -mt-1 mb-1.5 py-1 px-8 mx-auto shrink-0 flex items-center justify-center select-none group/handle z-30 ${isFullscreen ? 'hidden' : ''} ${
              mode !== 'grid' ? 'cursor-ns-resize' : ''
            }`}
          >
            <div
              className={`w-12 h-1.5 rounded-full transition-all duration-150 ${
                isDraggingResize
                  ? (isLight ? 'bg-black/65 scale-x-125 ring-2 ring-black/20' : 'bg-white/80 scale-x-125 ring-2 ring-white/30')
                  : (isLight ? 'bg-black/20 group-hover/handle:bg-black/45 group-hover/handle:scale-x-115' : 'bg-white/20 group-hover/handle:bg-white/55 group-hover/handle:scale-x-115')
              }`}
            />

            {/* Floating dimensions pill during resize */}
            {isDraggingResize && (
              <div
                className={`absolute -top-7 px-2.5 py-0.5 rounded-full text-[10.5px] font-mono font-medium tracking-tight shadow-xl border backdrop-blur-md pointer-events-none whitespace-nowrap animate-in fade-in duration-100 ${
                  isLight
                    ? 'bg-black/85 text-white border-black/10'
                    : 'bg-[#18181b]/95 text-white/95 border-white/20 shadow-[0_4px_16px_rgba(0,0,0,0.6)]'
                }`}
              >
                {liveSize.width} × {liveSize.height}
              </div>
            )}
          </div>

          {/* Card Header (Reinvented: seamless, borderless, organic glass) */}
          <div className={`items-center justify-between shrink-0 pt-0.5 pb-2 px-1 ${immersive || hideChatChrome ? 'hidden' : 'flex'}`}>
            <div className={browserHeader ? 'flex items-center gap-2 min-w-0 pr-2 flex-1' : isFullscreen ? 'flex flex-col items-start gap-1.5 min-w-0 pr-2 flex-1' : 'flex items-center gap-2 min-w-0 pr-2'}>
              <div className="flex items-center gap-3 min-w-0">
                <div
                  className={'relative flex items-center gap-1.5 shrink-0 '}
                  title={
                    driverProgression.length > 1
                      ? 'CLI transition: ' + driverProgression.map((step) => step.driver + (step.model ? ' (' + formatModelBadge(step.model, step.driver) + ')' : '')).join(' → ')
                      : 'Active CLI: ' + activeDriver + (activeModel ? ' (' + formatModelBadge(activeModel, activeDriver) + ')' : '')
                  }
                >
                  {driverProgression.length > 1
                    ? (
                        <>
                          {driverProgression.length > 3 && (
                            <span className={'inline-flex items-center justify-center h-[16px] min-w-[16px] px-1 rounded-full text-[9.5px] font-semibold leading-none ' + (isLight ? 'bg-black/[0.07] text-black/55' : 'bg-white/10 text-white/55')}>
                              +{driverProgression.length - 3}
                            </span>
                          )}
                          {driverProgression.slice(-3).map((step, idx) => (
                            <React.Fragment key={driverProgression.length + idx}>
                              {(idx > 0 || driverProgression.length > 3) && (
                                <span className={'text-[10px] leading-none ' + (isLight ? 'text-black/35' : 'text-white/35')}>→</span>
                              )}
                              <span className="inline-flex items-center justify-center shrink-0">
                                {renderChatIcon(step.driver, step.model, isLight, 'w-[15px] h-[15px]')}
                              </span>
                            </React.Fragment>
                          ))}
                        </>
                      )
                    :renderChatIcon(activeDriver, activeModel, isLight, 'w-[15px] h-[15px]')}
                  {isWorking && (
                    <span className="absolute -bottom-0.5 -right-0.5 w-2 h-2 rounded-full bg-emerald-400 ring-1 ring-black/40 shadow-[0_0_6px_rgba(52,211,153,0.9)] animate-pulse" />
                  )}
                </div>
                {isFullscreen && !hideChatChrome && (
                  <>
                    {projectMeta}
                    <ContextRing usage={contextUsage} isLight={isLight} large />
                  </>
                )}
              </div>

              {!hideChatChrome && (
                <div className="flex items-center gap-2 min-w-0 max-w-full">
                  <ChatTitle
                    title={title}
                    onRename={isDraft ? undefined : onRename}
                    className={`${isFullscreen ? 'text-[20px] leading-[26px]' : 'text-[13px]'} font-semibold font-(family-name:--app-font) tracking-tight ${isLight ? 'text-[#030303]' : 'text-white'}`}
                  />
                  {!isFullscreen && projectMeta}
                </div>
              )}

              {!hideChatChrome && !isFullscreen && <ContextRing usage={contextUsage} isLight={isLight} />}
            </div>

            <div className="flex items-center gap-2 shrink-0">
              {/* Grid Mode: Expanded Dimensions Badge */}
              {isGrid && ((cardWidth && cardWidth !== 680) || (cardHeight && cardHeight !== 690)) && (
                <div
                  title={`Expanded tab size: ${cardWidth || 680}px × ${cardHeight || 690}px`}
                  className={`flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[10.5px] font-mono font-medium tracking-tight border backdrop-blur-md shrink-0 shadow-sm ${
                    isLight
                      ? 'bg-black/[0.06] text-black/75 border-black/10'
                      : 'bg-white/[0.12] text-white/85 border-white/15'
                  }`}
                >
                  <span className="text-[11px] opacity-60">⤢</span>
                  <span>{cardWidth || 680} × {cardHeight || 690}</span>
                </div>
              )}

              {!isGrid && !hideChatChrome && (subagents.length > 0 || isFocused || isFullscreen) && (
                <SubagentMenu
                  agents={subagents}
                  isLight={isLight}
                  driver={activeDriver}
                  modelId={activeModel}
                  dockable={isFullscreen && isFocused}
                  workspace={workspaceSection}
                  inspector={inspectorSection}
                  onOpenAgent={setOpenSubagentId}
                />
              )}

              {/* Minimalist Close Button for Fullscreen: Fixed directly above the docked workspace card */}
              {onClose && isFullscreen && !hideChatChrome && createPortal(
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onClose();
                  }}
                  title="Close chat"
                  aria-label="Close chat"
                  className={`fixed right-6 top-[48px] z-50 w-[28px] h-[28px] rounded-full flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90 pointer-events-auto shadow-sm backdrop-blur-md ${
                    isLight
                      ? 'bg-black/[0.06] text-black/60 hover:bg-black/[0.12] hover:text-black border border-black/10'
                      : 'bg-white/10 text-white/60 hover:bg-white/20 hover:text-white border border-white/15'
                  }`}
                >
                  <X size={14} strokeWidth={2} />
                </button>,
                document.body
              )}

              {/* Minimalist Borderless Close Button for Grid/Cards */}
              {onClose && !isFullscreen && (
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onClose();
                  }}
                  title="Close chat"
                  aria-label="Close chat"
                  className={`w-[28px] h-[28px] rounded-full flex items-center justify-center transition-all duration-150 cursor-pointer active:scale-90 pointer-events-auto ${
                    isLight
                      ? 'bg-black/[0.06] text-black/60 hover:bg-black/[0.12] hover:text-black'
                      : 'bg-white/10 text-white/60 hover:bg-white/20 hover:text-white'
                  }`}
                >
                  <X size={14} strokeWidth={2} />
                </button>
              )}
            </div>
          </div>

          {/* Card Body: Chat Feed, Embedded Browser (with optional Split), Terminal, Servers, and Git View */}
          <div ref={bodyContainerRef} className="flex-1 min-h-0 h-0 relative overflow-hidden">
            <div
              className={`absolute inset-0 flex flex-col pt-1 ${
                isGrid ? 'pointer-events-none select-none' : ''
              }`}
              style={{
                ...(isSplitChat
                  ? {
                      top: 0,
                      bottom: 0,
                      left: 0,
                      right: 'auto',
                      width: `${splitRatio * 100}%`,
                      transform: 'none',
                      opacity: 1,
                      visibility: 'visible' as const,
                      pointerEvents: 'auto' as const,
                      zIndex: 10,
                      transition:
                        isDraggingSplit || reduceMotion
                          ? 'none'
                          : 'width 260ms cubic-bezier(0.32, 0.72, 0, 1), opacity 220ms cubic-bezier(0.23, 1, 0.32, 1)',
                    }
                  : insetForDock(getTabStyle('chat'))),
                ...(isFullscreen
                  ? {
                      maskImage:
                        'linear-gradient(to bottom, transparent 0%, rgba(0, 0, 0, 0.4) 20px, black 80px, black calc(100% - 130px), rgba(0, 0, 0, 0.3) calc(100% - 40px), transparent 100%)',
                      WebkitMaskImage:
                        'linear-gradient(to bottom, transparent 0%, rgba(0, 0, 0, 0.4) 20px, black 80px, black calc(100% - 130px), rgba(0, 0, 0, 0.3) calc(100% - 40px), transparent 100%)',
                    }
                  : {}),
              }}
            >
              <div className="relative flex-1 min-h-0">
                <AnimatePresence initial={false}>
                  {showOverview ? (
                    <motion.div
                      key="overview"
                      className="absolute inset-0"
                      style={{ zIndex: 1 }}
                      initial={false}
                      animate={{ opacity: 1, y: 0, scale: 1, filter: 'blur(0px)' }}
                      exit={reduceMotion ? { opacity: 0 } : { opacity: 0, y: -12, scale: 0.98, filter: 'blur(4px)' }}
                      transition={chatCrossfade}
                    >
                      <ActivityOverview isLight={isLight} fullscreen={isFullscreen} />
                    </motion.div>
                  ) : (
                    <motion.div
                      key="feed"
                      className="absolute inset-0"
                      style={{ zIndex: 2 }}
                      initial={reduceMotion ? { opacity: 0 } : { opacity: 0, y: 12, scale: 0.99, filter: 'blur(4px)' }}
                      animate={{ opacity: 1, y: 0, scale: 1, filter: 'blur(0px)' }}
                      exit={reduceMotion ? { opacity: 0 } : { opacity: 0, y: 8, scale: 0.99, filter: 'blur(4px)' }}
                      transition={chatCrossfade}
                    >
                      <AgentSessionFeed
                        blocks={streamBlocks}
                        threadId={id}
                        workspaceCwd={projectPath}
                        modelId={activeModel}
                        driver={activeDriver}
                        isWorking={isWorking}
                        onApprovePlan={onApprovePlan}
                        onAnswerQuestion={onAnswerQuestion}
                        onSkipQuestion={onSkipQuestion}
                        onDeleteTurn={isWorking ? undefined : onDeleteTurn}
                        onLoadEarlier={onLoadEarlier}
                        hasEarlier={hasEarlier}
                        loadingEarlier={loadingEarlier}
                        onOpenSubagent={setOpenSubagentId}
                        virtual={feedVirtual}
                      />
                    </motion.div>
                  )}
                </AnimatePresence>
                <AnimatePresence>
                  {openSubagent && (
                    <SubagentFullView
                      key={openSubagent.id}
                      agent={openSubagent}
                      isLight={isLight}
                      parentTitle={title}
                      projectName={projectName}
                      driver={activeDriver}
                      modelId={activeModel}
                      onBack={closeSubagent}
                    />
                  )}
                </AnimatePresence>
              </div>
            </div>

            {isSplitChat && (
              <div
                role="separator"
                aria-orientation="vertical"
                onPointerDown={handleSplitDividerPointerDown}
                style={{ left: `${splitRatio * 100}%` }}
                className="absolute top-0 bottom-0 -translate-x-1/2 w-2 z-20 cursor-col-resize flex items-center justify-center group"
              >
                <div className="w-px h-full bg-white/10 group-hover:bg-white/30 transition-colors" />
              </div>
            )}

            {/* Docked Side-by-Side Artifact Pane (reuses the same right-side split panel as Browser) */}
            <AnimatePresence>
              {isSplitArtifact && (
                <motion.div
                  key="artifact-side-pane"
                  initial={reduceMotion ? { opacity: 0 } : { x: 48, opacity: 0 }}
                  animate={{ x: 0, opacity: 1 }}
                  exit={
                    reduceMotion
                      ? { opacity: 0, transition: { duration: 0.12 } }
                      : { x: 32, opacity: 0, transition: { duration: 0.16, ease: [0.23, 1, 0.32, 1] } }
                  }
                  transition={
                    reduceMotion
                      ? { duration: 0.14 }
                      : { duration: 0.26, ease: [0.32, 0.72, 0, 1] }
                  }
                  className="absolute top-0 bottom-0 right-0 flex flex-col pt-1 z-10 overflow-hidden"
                  style={{
                    left: 'auto',
                    width: `calc(${(1 - splitRatio) * 100}% - 1px)`,
                  }}
                >
                  <ArtifactPane />
                </motion.div>
              )}
            </AnimatePresence>

            {/* Embedded Browser / Web Preview View */}
            <div
              className={`absolute inset-0 flex flex-col pt-1 ${
                isGrid ? 'pointer-events-none select-none' : ''
              }`}
              style={
                isSplitBrowser
                  ? {
                      top: 0,
                      bottom: 0,
                      right: 0,
                      left: 'auto',
                      width: `calc(${(1 - splitRatio) * 100}% - 1px)`,
                      transform: 'translate3d(0, 0, 0) scale(1)',
                      opacity: 1,
                      visibility: 'visible' as const,
                      pointerEvents: 'auto' as const,
                      zIndex: 10,
                      transition:
                        isDraggingSplit || reduceMotion
                          ? 'none'
                          : 'transform 260ms cubic-bezier(0.32, 0.72, 0, 1), opacity 220ms cubic-bezier(0.23, 1, 0.32, 1), width 260ms cubic-bezier(0.32, 0.72, 0, 1)',
                    }
                  : insetForDock(getTabStyle('browser'))
              }
            >
              {visited.has('browser') && (
                <AgentBrowserView
                  threadId={id}
                  detectedServers={detectedServers}
                  isFocused={isFocused && (activeMode === 'browser' || isSplitBrowser) && !isGrid}
                  isAnimating={isAnimating || splitAnimating}
                  onFocusCard={onFocus}
                  immersive={immersive}
                  isSplit={isSplitBrowser}
                  onToggleSplit={() => setSplitBrowser((v) => !v)}
                  onFloatBrowser={onFloatBrowser}
                  onCloseBrowser={() => {
                    setSplitBrowser(false);
                    setMode('chat');
                  }}
                  onAttachImage={handleAttachBrowserImage}
                  targetUrl={browserTargetUrl}
                  targetUrlNonce={browserTargetNonce}
                  projectName={projectName}
                  projectPath={projectPath}
                  agentDriver={activeDriver}
                  onEnterImmersive={
                    onBrowserImmersiveChange && onEnterFullscreen && !isGrid
                      ? () => onBrowserImmersiveChange(true)
                      : undefined
                  }
                />
              )}
            </div>

            {/* Embedded Terminal View */}
            <div
              className={`absolute inset-0 flex flex-col pt-1 ${
                isGrid ? 'pointer-events-none select-none' : ''
              }`}
              style={insetForDock(getTabStyle('terminal'))}
            >
              {visited.has('terminal') && (
                <AgentTerminalView
                  threadId={id ?? ''}
                  projectPath={projectPath}
                  isFocused={isFocused && activeMode === 'terminal' && !isGrid}
                  isLight={isLight}
                  onSendToChat={handleSendTerminalToChat}
                />
              )}
            </div>

            {/* Embedded Servers View */}
            <div
              className={`absolute inset-0 flex flex-col pt-1 ${
                isGrid ? 'pointer-events-none select-none' : ''
              }`}
              style={insetForDock(getTabStyle('servers'))}
            >
              {visited.has('servers') && (
                <AgentServersView
                  threadId={id}
                  servers={detectedServers}
                  onStopServer={onStopServer}
                  onPreview={() => setMode('browser')}
                />
              )}
            </div>

            {/* Embedded Git Changes View */}
            <div
              className={`absolute inset-0 flex flex-col pt-1 ${
                isGrid ? 'pointer-events-none select-none' : ''
              }`}
              style={insetForDock(getTabStyle('changes'))}
            >
              {visited.has('changes') && (
                <AgentGitView
                  threadId={id}
                  branch={subtitle}
                  git={laneGit}
                  threadChanges={threadChanges}
                  targetRepoPath={activeGitPath}
                  targetFile={focusedGitFile}
                />
              )}
            </div>

            {/* In Grid / Exposé mode, full shield prevents iframe/feed stealing click so card zooms smoothly */}
            {isGrid && <div className="absolute inset-0 z-30 cursor-pointer" />}
          </div>

        </div>
      </LiquidGlass>
    </div>
  );
};

function sameServers(a?: servers.Server[], b?: servers.Server[]) {
  if (a === b) return true;
  if (!a || !b || a.length !== b.length) return false;
  return a.every((server, i) => server.pid === b[i].pid && server.port === b[i].port);
}

function sameProps(prev: AgentWindowProps, next: AgentWindowProps) {
  const keys = new Set([...Object.keys(prev), ...Object.keys(next)]) as Set<keyof AgentWindowProps>;
  for (const key of keys) {
    const a = prev[key];
    const b = next[key];
    if (typeof a === 'function' && typeof b === 'function') continue;
    if (key === 'detectedServers') {
      if (!sameServers(a as servers.Server[] | undefined, b as servers.Server[] | undefined)) return false;
      continue;
    }
    if (!Object.is(a, b)) return false;
  }
  return true;
}

const MemoAgentWindow = React.memo(AgentWindowImpl, sameProps);

export const AgentWindow: React.FC<AgentWindowProps> = (props) => {
  const latest = React.useRef(props);
  latest.current = props;
  const proxies = React.useRef(new Map<string, (...args: unknown[]) => unknown>());
  const stable = {} as Record<string, unknown>;
  for (const [key, value] of Object.entries(props)) {
    if (typeof value !== 'function') {
      stable[key] = value;
      continue;
    }
    let proxy = proxies.current.get(key);
    if (!proxy) {
      proxy = (...args: unknown[]) => (latest.current as unknown as Record<string, (...a: unknown[]) => unknown>)[key]?.(...args);
      proxies.current.set(key, proxy);
    }
    stable[key] = proxy;
  }
  return <MemoAgentWindow {...(stable as unknown as AgentWindowProps)} />;
};

export default AgentWindow;
