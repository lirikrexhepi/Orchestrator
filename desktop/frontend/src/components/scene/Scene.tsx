import { Button, GlassButton, GlassRoot, IconButton, OverContent } from '../../kit';
import React, { Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { motion, AnimatePresence, type Variants } from 'motion/react';
import { ChevronLeft, ChevronRight } from '../common/icons';
import { useWallpaper } from '../sidebar/useWallpaper';
import { useProjects } from '../orchestrator/useProjects';
import { useDevices } from '../orchestrator/useDevices';
import { useChatDefaults } from '../orchestrator/useChatDefaults';
import { useSpawner } from '../orchestrator/useSpawner';
import { useAttachments } from '../common/useAttachments';
import { useHistory } from '../history/useHistory';
import { useUsage } from '../sidebar/useUsage';
import { useServers } from '../sidebar/useServers';
import { useClaudeImport } from '../history/useClaudeImport';
import { useDefaultModels } from '../sidebar/useDefaultModels';
import { useAppUpdate } from '../sidebar/useAppUpdate';
import { useTheme } from '../../themes';
import { useOrchestratorStore } from '../orchestrator/useOrchestratorStore';
import { AgentWindow, AgentBrowserView, AgentCardMode } from '../agent-session';
import { FloatingBrowserPreview } from '../browser/FloatingBrowserPreview';
import { collectThreadChanges } from '../agent-session/threadChanges';
import { useGit } from '../git';
import { NavRail } from '../layout/NavRail';
import { ModeDockContext, type ModeDockState } from '../layout/ModeDock';
import { HomeStats } from '../layout/HomeStats';
import { GlassInput } from '../layout/GlassInput';
import { parseSwitchNotice } from '../agent-session/NoticeDivider';
import { DynamicIsland, DynamicIslandNotification, extractChatHistoryItems, renderChatIcon } from '../common/DynamicIsland';
import { TitleBar, WindowControls } from '../common/TitleBar';
import { useWebBookmarks, type WebBookmark } from '../agent-session/useWebBookmarks';
import { BookmarkModal } from '../agent-session/BookmarkModal';
import { ArtifactViewer } from '../overlay/ArtifactViewer';
import { openArtifact, useArtifactViewerStore } from '../overlay/artifactStore';
import { OnboardingOverlay, type OnboardingAction } from '../onboarding/OnboardingOverlay';
import { BrowserListTabs, GetUserPreference, GitWebURL, RespondToQuestion, SetUserPreference } from '../../../wailsjs/go/main/App';
import { EventsOn } from '../../../wailsjs/runtime/runtime';
import { playTaskComplete } from '../../sound';
import { domain } from '../../../wailsjs/go/models';

const SettingsWindow = React.lazy(() => import('../sidebar/SettingsWindow'));
const SkillsWindow = React.lazy(() => import('../sidebar/SkillsWindow'));
const McpServersWindow = React.lazy(() => import('../sidebar/McpServersWindow'));
const BotsView = React.lazy(() => import('../bots/BotsView'));
import { BotsErrorBoundary } from '../bots/BotsErrorBoundary';

function dataUrlToFile(dataUrl: string, filename: string): File {
  const normalized = dataUrl.startsWith('data:') ? dataUrl : `data:image/png;base64,${dataUrl}`;
  const commaIdx = normalized.indexOf(',');
  const header = commaIdx >= 0 ? normalized.slice(0, commaIdx) : 'data:image/png;base64';
  const base64 = commaIdx >= 0 ? normalized.slice(commaIdx + 1) : normalized;
  const mimeMatch = header.match(/data:([^;]+)/);
  const mime = mimeMatch ? mimeMatch[1] : 'image/png';
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return new File([bytes], filename, { type: mime });
}

const chatSlideVariants: Variants = {
  enter: (dir: number) => ({
    x: dir > 0 ? 80 : dir < 0 ? -80 : 0,
    opacity: 0,
    scale: 0.99,
    transition: {
      x: { type: 'spring' as const, stiffness: 380, damping: 30, mass: 0.8 },
      opacity: { duration: 0.2, ease: [0.16, 1, 0.3, 1] as const },
      scale: { duration: 0.2, ease: [0.16, 1, 0.3, 1] as const },
    },
  }),
  center: {
    x: 0,
    opacity: 1,
    scale: 1,
    transition: {
      x: { type: 'spring' as const, stiffness: 380, damping: 30, mass: 0.8 },
      opacity: { duration: 0.2, ease: [0.16, 1, 0.3, 1] as const },
      scale: { duration: 0.2, ease: [0.16, 1, 0.3, 1] as const },
    },
  },
  exit: (dir: number) => ({
    x: dir > 0 ? -80 : dir < 0 ? 80 : 0,
    opacity: 0,
    scale: 0.99,
    transition: {
      x: { duration: 0.14, ease: [0.32, 0.72, 0, 1] as const },
      opacity: { duration: 0.12, ease: 'easeOut' as const },
      scale: { duration: 0.14, ease: [0.32, 0.72, 0, 1] as const },
    },
  }),
};

export function normalizeDriverId(raw?: string): string {
  const clean = (raw || '').replace(/\s*\([^)]*\)\s*$/, '').trim().toLowerCase();
  if (!clean) return '';
  if (clean === 'claude code' || clean.startsWith('claude')) return 'claude';
  if (clean.startsWith('antigravity')) return 'antigravity';
  if (clean.startsWith('opencode')) return 'opencode';
  if (clean.startsWith('codex')) return 'codex';
  return clean;
}

export interface SceneProps {
  children?: React.ReactNode;
}

export const Scene: React.FC<SceneProps> = () => {
  const wallpaper = useWallpaper();
  const projects = useProjects();
  const devices = useDevices();
  useChatDefaults(projects.active?.path ?? '');
  const spawner = useSpawner();
  const { currentTheme } = useTheme();
  const isLight = currentTheme.id === 'light' || currentTheme.id === 'white';

  // Panels & Triggers
  const [appMode, setAppMode] = useState<'agents' | 'bots'>('agents');
  const [botsMounted, setBotsMounted] = useState(false);
  const [hasActiveBots, setHasActiveBots] = useState(false);
  const [requestedBot, setRequestedBot] = useState<{ id: string; nonce: number } | null>(null);
  const [quotaBanner, setQuotaBanner] = useState<{
    threadId: string;
    driver: string;
    account: string;
    resetsAt: string;
    scheduled?: boolean;
  } | null>(null);
  const [isSettingsOpen, setIsSettingsOpen] = useState(false);
  const [settingsInitialSection, setSettingsInitialSection] = useState<
    'general' | 'providers' | 'bots' | 'instructions' | 'appearance' | 'remote' | undefined
  >(undefined);
  const [isOnboardingOpen, setIsOnboardingOpen] = useState(false);
  const onboardingCheckedRef = useRef(false);
  const [isSkillsOpen, setIsSkillsOpen] = useState(false);
  const [isMcpOpen, setIsMcpOpen] = useState(false);
  const [isIslandUsageOpen, setIsIslandUsageOpen] = useState(false);
  const [isBotUsageOpen, setIsBotUsageOpen] = useState(false);
  const [projectsTrigger, setProjectsTrigger] = useState(0);
  const [historyTrigger, setHistoryTrigger] = useState(0);
  const isSubagentViewOpen = useOrchestratorStore((s) => s.isSubagentViewOpen);
  const artifactTarget = useArtifactViewerStore((s) => s.target);
  const closeArtifact = useArtifactViewerStore((s) => s.closeArtifact);

  const defaultModels = useDefaultModels(isSettingsOpen);
  const appUpdate = useAppUpdate();
  const history = useHistory(true);
  const usage = useUsage(isIslandUsageOpen || isBotUsageOpen || isSettingsOpen);
  const runningServers = useServers(true);
  const claudeImport = useClaudeImport();
  const activeTasks = spawner.tasks;
  const workspaceRef = useRef<HTMLDivElement>(null);
  const [workspaceWidth, setWorkspaceWidth] = useState<number>(() =>
    typeof window !== 'undefined' ? Math.max(0, window.innerWidth - 52) : 1200,
  );

  useEffect(() => {
    const el = workspaceRef.current;
    if (!el) return;
    const measure = () => setWorkspaceWidth(el.clientWidth);
    measure();
    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', measure);
      return () => window.removeEventListener('resize', measure);
    }
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // View state: 'home' (blank chat screen) or 'chat' (active fullscreen chat)
  const [activeView, setActiveView] = useState<'home' | 'chat'>('home');
  const [activeCardIndex, setActiveCardIndex] = useState(0);
  const [direction, setDirection] = useState(0);
  const [cardMode, setCardMode] = useState<AgentCardMode>('chat');
  const [isBrowserSplit, setIsBrowserSplit] = useState(true);
  const [browserSplitRatio, setBrowserSplitRatio] = useState(0.38);
  const [browserTarget, setBrowserTarget] = useState<{ url: string; nonce: number } | null>(null);
  const [floatingBrowser, setFloatingBrowser] = useState<{
    threadId: string;
    sessionId?: string;
    url: string;
    title?: string;
    agentActive?: boolean;
  } | null>(null);
  const floatingActiveTimerRef = useRef<number | null>(null);
  const [hasActiveBrowser, setHasActiveBrowser] = useState(false);

  // Dynamic Island Notifications
  const [islandNotification, setIslandNotification] = useState<DynamicIslandNotification | null>(null);
  const notificationTimerRef = useRef<number | null>(null);

  // Active task object
  const activeTask = activeTasks[activeCardIndex] ?? null;
  const git = useGit(
    true,
    activeTask?.hostId ? activeTask.projectPath || '' : undefined,
    activeTask?.hostId || undefined,
  );
  const activeTaskThreadIdRef = useRef<string | undefined>(activeTask?.threadId);
  activeTaskThreadIdRef.current = activeTask?.threadId;
  const activeViewRef = useRef(activeView);
  activeViewRef.current = activeView;
  const appModeRef = useRef(appMode);
  appModeRef.current = appMode;
  const cardModeRef = useRef(cardMode);
  cardModeRef.current = cardMode;

  // Track active bot runs for the bottom-left mode switcher dot
  useEffect(() => {
    const refreshBotsIndicator = () => {
      const fn = (window as unknown as { go?: { main?: { App?: { GetBotsOverview?: () => Promise<{ digest?: Array<{ status: string }> }> } } } })?.go?.main?.App?.GetBotsOverview;
      if (!fn) return;
      fn()
        .then((ov) => {
          const active = Boolean(ov?.digest?.some((d) => d.status === 'running' || d.status === 'needs_input'));
          setHasActiveBots(active);
        })
        .catch(() => {});
    };
    refreshBotsIndicator();
    const off = EventsOn('bots:changed', refreshBotsIndicator);
    const offQuota = EventsOn(
      'quota:limit_hit',
      (payload: { threadId?: string; driver?: string; account?: string; resetsAt?: string }) => {
        if (!payload?.threadId || !payload?.resetsAt) return;
        setQuotaBanner({
          threadId: payload.threadId,
          driver: payload.driver || 'antigravity',
          account: payload.account || '',
          resetsAt: payload.resetsAt,
          scheduled: false,
        });
      },
    );
    return () => {
      if (typeof off === 'function') off();
      if (typeof offQuota === 'function') offQuota();
    };
  }, []);

  // Show first-install onboarding only on a truly empty install; silently mark
  // existing users as onboarded so updates never interrupt their workspace.
  useEffect(() => {
    if (!history.hasLoaded || !projects.hasLoaded || onboardingCheckedRef.current) return;
    onboardingCheckedRef.current = true;
    let cancelled = false;
    void (async () => {
      try {
        const done = await GetUserPreference('onboarding_completed');
        if (done === 'true' || cancelled) return;
      } catch {
        // treat missing preference as unset
      }
      let hasBots = false;
      try {
        const getBots = (
          window as unknown as {
            go?: { main?: { App?: { GetBotsOverview?: () => Promise<{ bots?: unknown[] }> } } };
          }
        )?.go?.main?.App?.GetBotsOverview;
        if (getBots) {
          const ov = await getBots();
          hasBots = Boolean(ov?.bots && ov.bots.length > 0);
        }
      } catch {
        // ignore bot check errors
      }
      if (cancelled) return;
      const hasExistingData =
        projects.projects.length > 0 ||
        history.entries.length > 0 ||
        activeTasks.length > 0 ||
        hasBots;
      if (hasExistingData) {
        void SetUserPreference('onboarding_completed', 'true');
        return;
      }
      setIsOnboardingOpen(true);
    })();
    return () => {
      cancelled = true;
    };
  }, [history.hasLoaded, projects.hasLoaded, projects.projects.length, history.entries.length, activeTasks.length]);

  const handleOnboardingComplete = useCallback((action?: OnboardingAction) => {
    setIsOnboardingOpen(false);
    void SetUserPreference('onboarding_completed', 'true');
    if (action === 'bots') {
      setBotsMounted(true);
      setAppMode('bots');
    } else if (action === 'apps') {
      setIsMcpOpen(true);
    } else if (action === 'providers') {
      setSettingsInitialSection('providers');
      setIsSettingsOpen(true);
    } else if (action === 'remote') {
      setSettingsInitialSection('remote');
      setIsSettingsOpen(true);
    }
  }, []);

  // Show floating mini browser preview when an agent opens/uses the browser while in chat,
  // or keep the docked sidebar browser updated if already open.
  useEffect(() => {
    const off = EventsOn(
      'browser:agent_tab_opened',
      (payload: { threadId?: string; tab?: { id?: string; url?: string; title?: string } }) => {
        const currentTid = activeTaskThreadIdRef.current;
        if (!payload?.threadId || !currentTid || payload.threadId !== currentTid) return;
        setHasActiveBrowser(true);
        if (appModeRef.current !== 'agents' || activeViewRef.current !== 'chat') return;
        if (cardModeRef.current === 'browser') {
          setIsBrowserSplit(true);
          closeArtifact();
          return;
        }
        setFloatingBrowser({
          threadId: payload.threadId,
          sessionId: payload.tab?.id,
          url: payload.tab?.url || 'about:blank',
          title: payload.tab?.title,
          agentActive: true,
        });
        if (floatingActiveTimerRef.current !== null) {
          window.clearTimeout(floatingActiveTimerRef.current);
        }
        floatingActiveTimerRef.current = window.setTimeout(() => {
          floatingActiveTimerRef.current = null;
          setFloatingBrowser((prev) => (prev ? { ...prev, agentActive: false } : prev));
        }, 8000);
      },
    );
    return () => {
      if (typeof off === 'function') off();
      if (floatingActiveTimerRef.current !== null) {
        window.clearTimeout(floatingActiveTimerRef.current);
        floatingActiveTimerRef.current = null;
      }
    };
  }, []);

  // Share the right-side split panel between Browser and Artifacts:
  // opening an artifact while in chat view switches from Browser -> Artifact so they never stack.
  useEffect(() => {
    if (artifactTarget && activeView === 'chat' && cardMode !== 'chat') {
      setCardMode('chat');
    }
  }, [artifactTarget, activeView]);

  // Switching the card mode away from chat (e.g. clicking Browser/Terminal/Git) closes the artifact side pane.
  const handleCardModeChange = useCallback(
    (mode: AgentCardMode) => {
      if (mode !== 'chat') {
        closeArtifact();
      }
      if (mode === 'browser') {
        setFloatingBrowser(null);
      }
      setCardMode(mode);
    },
    [closeArtifact],
  );
  useEffect(() => {
    const off = EventsOn(
      'artifact:agent_created',
      (payload: { threadId?: string; path?: string; title?: string }) => {
        const currentTid = activeTaskThreadIdRef.current;
        if (!payload?.path || !payload?.threadId || !currentTid || payload.threadId !== currentTid) return;
        if (appModeRef.current !== 'agents' || activeViewRef.current !== 'chat') return;
        setCardMode('chat');
        setActiveView('chat');
        openArtifact({
          path: payload.path,
          title: payload.title,
          projectCwd: projects.active?.path,
        });
      },
    );
    return () => {
      if (typeof off === 'function') off();
    };
  }, [projects.active?.path]);

  useEffect(() => {
    const tid = activeTask?.threadId;
    if (!tid) {
      setHasActiveBrowser(false);
      return;
    }
    let alive = true;
    const refresh = () => {
      BrowserListTabs(tid)
        .then((tabs) => {
          if (alive) setHasActiveBrowser(Array.isArray(tabs) && tabs.length > 0);
        })
        .catch(() => {});
    };
    refresh();
    const timer = window.setInterval(refresh, 5000);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, [activeTask?.threadId, cardMode]);
  const activeAttachmentScope = activeView === 'chat' && activeTask ? activeTask.threadId : '__home__';
  const attachments = useAttachments(activeAttachmentScope);

  // Web Bookmarks (Universal + Project scoped)
  const activeProjectName = activeTask?.projectName || projects.active?.name;
  const {
    visibleBookmarks,
    addBookmark,
    updateBookmark,
    deleteBookmark,
  } = useWebBookmarks(activeProjectName);

  const [isBookmarkModalOpen, setIsBookmarkModalOpen] = useState(false);
  const [editingBookmark, setEditingBookmark] = useState<WebBookmark | null>(null);

  const handleBookmarkClick = useCallback((bm: WebBookmark) => {
    setBrowserTarget({ url: bm.url, nonce: Date.now() });
    handleCardModeChange('browser');
    if (activeTasks.length > 0) {
      setActiveView('chat');
    }
  }, [activeTasks.length, handleCardModeChange]);

  const handleBookmarkEdit = useCallback((bm: WebBookmark) => {
    setEditingBookmark(bm);
    setIsBookmarkModalOpen(true);
  }, []);

  const handleAddBookmark = useCallback(() => {
    setEditingBookmark({
      id: '',
      title: '',
      url: browserTarget?.url && browserTarget.url !== 'about:blank' ? browserTarget.url : 'https://',
      project: activeProjectName || null,
      createdAt: 0,
    });
    setIsBookmarkModalOpen(true);
  }, [browserTarget?.url, activeProjectName]);

  const handleSaveBookmark = useCallback((data: { title: string; url: string; project?: string | null }) => {
    if (editingBookmark?.id) {
      updateBookmark(editingBookmark.id, data);
    } else {
      addBookmark(data);
    }
  }, [editingBookmark?.id, updateBookmark, addBookmark]);

  const handleDeleteBookmark = useCallback(() => {
    if (editingBookmark?.id) {
      deleteBookmark(editingBookmark.id);
    }
  }, [editingBookmark?.id, deleteBookmark]);

  const handleGitClick = useCallback(async () => {
    const targetPath = activeTask?.projectPath || projects.active?.path;
    if (targetPath) {
      try {
        const webUrl = await GitWebURL(targetPath);
        if (webUrl) {
          setBrowserTarget({ url: webUrl, nonce: Date.now() });
          setCardMode('browser');
          setActiveView('chat');
          return;
        }
      } catch (err) {
        console.warn('Could not resolve GitWebURL:', err);
      }
    }
    setCardMode('changes');
    setActiveView('chat');
  }, [activeTask?.projectPath, projects.active?.path]);

  // Map running dev servers back to an agent
  const getTaskServers = useCallback(
    (threadId?: string) => {
      if (!threadId) return [];
      const allGroups = runningServers.groups || [];
      const matching = allGroups.find((g) => g.threadId && g.threadId === threadId);
      if (matching && matching.servers && matching.servers.length > 0) {
        const valid = matching.servers.filter((s) => !s.agent && s.port > 0);
        if (valid.length > 0) return valid;
      }
      if (activeTasks.length !== 1) return [];
      return allGroups
        .filter((g) => !g.threadId)
        .flatMap((g) => g.servers || [])
        .filter((s) => !s.agent && s.port > 0);
    },
    [runningServers.groups, activeTasks.length],
  );

  // Mode availability for NavRail
  const streamBlocks = activeTask?.blocks ?? [];
  const currentTaskServers = getTaskServers(activeTask?.threadId);
  const hasServers = currentTaskServers.length > 0;
  const threadChanges = useMemo(() => collectThreadChanges(streamBlocks), [streamBlocks]);
  const hasChanges = threadChanges.length > 0;

  const handleAttachImage = useCallback(
    async (dataUrl: string, filename = `screenshot-${Date.now()}.png`) => {
      if (!dataUrl) return;
      const file = dataUrlToFile(dataUrl, filename);
      await attachments.accept([file]);
      setCardMode((prev) => (prev === 'browser' && !isBrowserSplit ? 'chat' : prev));
      setActiveView('chat');
    },
    [attachments, isBrowserSplit],
  );

  const activeTaskModel = useMemo(() => {
    if (!activeTask) return undefined;
    if (activeTask.blocks) {
      for (let i = activeTask.blocks.length - 1; i >= 0; i--) {
        const b = activeTask.blocks[i];
        if (b.type === 'notice' && b.label) {
          const parsed = parseSwitchNotice(b.label);
          if (parsed?.toModel) return parsed.toModel;
        }
        if ((b as any).model) {
          return (b as any).model;
        }
      }
    }
    const models = activeTask.models;
    if (models && models.length > 0) return models[models.length - 1];
    return activeTask.model;
  }, [activeTask]);

  const activeTaskAccount = useMemo(() => {
    if (!activeTask) return undefined;
    return activeTask.account;
  }, [activeTask]);

  const activeTaskDriver = useMemo(() => {
    if (!activeTask) return undefined;
    if (activeTask.blocks) {
      for (let i = activeTask.blocks.length - 1; i >= 0; i--) {
        const b = activeTask.blocks[i];
        if (b.type === 'notice' && b.label) {
          const parsed = parseSwitchNotice(b.label);
          if (parsed?.toDriver) return normalizeDriverId(parsed.toDriver) || parsed.toDriver;
        }
        if ((b as any).driver) {
          return normalizeDriverId((b as any).driver) || (b as any).driver;
        }
      }
    }
    const drivers = activeTask.drivers;
    if (drivers && drivers.length > 0) {
      const last = drivers[drivers.length - 1];
      return normalizeDriverId(last) || last;
    }
    return normalizeDriverId(activeTask.driver) || activeTask.driver;
  }, [activeTask]);

  // Keep the store's focused session synchronized with the visible chat so account
  // switches prompt for confirmation and set pendingAccounts[threadId] properly.
  useEffect(() => {
    const focus = useOrchestratorStore.getState().focusSession;
    if (activeView === 'chat' && activeTask && !activeTask.isDraft) {
      focus({
        threadId: activeTask.threadId,
        providerId: normalizeDriverId(activeTaskDriver || activeTask.driver),
        account: activeTaskAccount || activeTask.account || 'default',
      });
    } else {
      focus(null);
    }
  }, [
    activeView,
    activeTask?.threadId,
    activeTask?.isDraft,
    activeTaskDriver,
    activeTask?.driver,
    activeTaskAccount,
    activeTask?.account,
  ]);

  // Initial provider discovery and live listener
  useEffect(() => {
    void useOrchestratorStore.getState().loadProviders();
    const off = EventsOn('providers:changed', () => {
      void useOrchestratorStore.getState().loadProviders(false);
    });
    return () => {
      off();
    };
  }, []);

  // Play completion sound and surface notification in Dynamic Island
  useEffect(() => {
    const off = EventsOn(
      'session:notification',
      (notif: { type: string; title: string; message: string; threadId?: string }) => {
        if (notificationTimerRef.current) {
          window.clearTimeout(notificationTimerRef.current);
        }
        if (notif.type === 'success' && useOrchestratorStore.getState().interfaceSounds) {
          playTaskComplete();
        }
        setIslandNotification({
          id: `${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
          timestamp: Date.now(),
          title: notif.title || 'Completed',
          subtitle: notif.message,
          type: notif.type === 'alert' ? 'alert' : 'success',
          threadId: notif.threadId,
        });
        notificationTimerRef.current = window.setTimeout(() => {
          setIslandNotification(null);
        }, 5000);
      },
    );
    const offPaired = EventsOn(
      'device:paired',
      (ev: { deviceId?: string; name?: string; os?: string }) => {
        if (notificationTimerRef.current) {
          window.clearTimeout(notificationTimerRef.current);
        }
        if (useOrchestratorStore.getState().interfaceSounds) {
          playTaskComplete();
        }
        setIslandNotification({
          id: `pair-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
          timestamp: Date.now(),
          variant: 'device',
          type: 'success',
          title: 'Linked',
          subtitle: ev?.name || 'Computer',
        });
        notificationTimerRef.current = window.setTimeout(() => {
          setIslandNotification(null);
        }, 4000);
      },
    );
    return () => {
      off();
      if (typeof offPaired === 'function') offPaired();
    };
  }, []);

  // Startup restore of open chat tabs (when "Reopen open chats on startup" is enabled)
  const restoredOnBootRef = useRef(false);
  const isRestoringBootRef = useRef(false);
  const [bootRestoreDone, setBootRestoreDone] = useState(false);
  const bootRestoreDoneRef = useRef(false);
  bootRestoreDoneRef.current = bootRestoreDone;

  useEffect(() => {
    if (restoredOnBootRef.current || !history.hasLoaded) return;
    restoredOnBootRef.current = true;
    void (async () => {
      isRestoringBootRef.current = true;
      try {
        const enabled = await GetUserPreference('restore_open_chats');
        if (enabled !== 'true') return;
        const raw = await GetUserPreference('open_chats_state');
        if (!raw) return;
        const parsed = JSON.parse(raw) as {
          version?: number;
          activeView?: 'home' | 'chat';
          activeThreadId?: string;
          tabs?: Array<{ workspaceId: string; threadId: string }>;
        };
        if (!parsed || parsed.version !== 1 || !Array.isArray(parsed.tabs) || parsed.tabs.length === 0) {
          return;
        }
        const validItems = extractChatHistoryItems(history.entries, undefined, { archived: 'exclude' });
        const validSet = new Set(validItems.map((item) => `${item.workspaceId}::${item.threadId}`));
        const validTabs = parsed.tabs.filter(
          (tab) => tab?.workspaceId && tab?.threadId && validSet.has(`${tab.workspaceId}::${tab.threadId}`),
        );
        if (validTabs.length === 0) return;

        let targetIndex = -1;
        for (const tab of validTabs) {
          const idx = await spawner.openHistorySession(tab.workspaceId, tab.threadId);
          if (idx >= 0 && tab.threadId === parsed.activeThreadId) {
            targetIndex = idx;
          }
        }
        setActiveCardIndex(targetIndex >= 0 ? targetIndex : 0);
        setActiveView(parsed.activeView === 'chat' ? 'chat' : 'home');
      } catch {
        // Ignore malformed saved state
      } finally {
        isRestoringBootRef.current = false;
        setBootRestoreDone(true);
      }
    })();
  }, [history.hasLoaded, history.entries, spawner.openHistorySession]);

  const openChatsStateJson = useMemo(
    () =>
      JSON.stringify({
        version: 1,
        activeView,
        activeThreadId: activeTask?.threadId || '',
        tabs: activeTasks
          .filter((t) => !t.isDraft && t.workspaceId)
          .map((t) => ({ workspaceId: t.workspaceId, threadId: t.threadId })),
      }),
    [activeView, activeTask?.threadId, activeTasks],
  );
  const latestOpenChatsJsonRef = useRef(openChatsStateJson);
  latestOpenChatsJsonRef.current = openChatsStateJson;

  useEffect(() => {
    if (!bootRestoreDone) return;
    const timer = window.setTimeout(() => {
      void SetUserPreference('open_chats_state', latestOpenChatsJsonRef.current);
    }, 400);
    return () => window.clearTimeout(timer);
  }, [bootRestoreDone, openChatsStateJson]);

  useEffect(() => {
    const flush = () => {
      if (!bootRestoreDoneRef.current) return;
      void SetUserPreference('open_chats_state', latestOpenChatsJsonRef.current);
    };
    window.addEventListener('beforeunload', flush);
    return () => window.removeEventListener('beforeunload', flush);
  }, []);

  // When a new agent is spawned, automatically navigate to it in full-bleed chat
  const spawnedCount = activeTasks.length;
  const prevSpawnedCount = useRef(spawnedCount);
  useEffect(() => {
    if (!isRestoringBootRef.current && spawnedCount > prevSpawnedCount.current) {
      setActiveCardIndex(spawnedCount - 1);
      setActiveView('chat');
    }
    prevSpawnedCount.current = spawnedCount;
  }, [spawnedCount]);

  // Keyboard navigation:
  // - Ctrl + ArrowLeft: previous agent session (or return to home)
  // - Ctrl + ArrowRight: next agent session (or enter active chat from home)
  // - Ctrl + N: new blank chat / home
  // - Escape: close settings
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && (e.key === 'n' || e.key === 'N')) {
        e.preventDefault();
        setDirection(-1);
        setActiveView('home');
        return;
      }

      if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key === 'ArrowRight') {
        e.preventDefault();
        if (activeView === 'chat' && activeTask && activeCardIndex < activeTasks.length - 1) {
          spawner.moveTask(activeTask.threadId, activeCardIndex + 1);
          setActiveCardIndex((prev) => Math.min(activeTasks.length - 1, prev + 1));
        }
        return;
      }

      if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key === 'ArrowLeft') {
        e.preventDefault();
        if (activeView === 'chat' && activeTask && activeCardIndex > 0) {
          spawner.moveTask(activeTask.threadId, activeCardIndex - 1);
          setActiveCardIndex((prev) => Math.max(0, prev - 1));
        }
        return;
      }

      if ((e.ctrlKey || e.metaKey) && e.key === 'ArrowRight') {
        e.preventDefault();
        if (activeView === 'home' && activeTasks.length > 0) {
          setDirection(1);
          setActiveView('chat');
        } else if (activeView === 'chat' && activeCardIndex < activeTasks.length - 1) {
          setDirection(1);
          setActiveCardIndex((prev) => prev + 1);
        }
        return;
      }

      if ((e.ctrlKey || e.metaKey) && e.key === 'ArrowLeft') {
        e.preventDefault();
        if (activeView === 'chat' && activeCardIndex > 0) {
          setDirection(-1);
          setActiveCardIndex((prev) => prev - 1);
        }
        return;
      }

      if (e.key === 'Escape') {
        if (isSettingsOpen) {
          setIsSettingsOpen(false);
          return;
        }
        if (activeView === 'home' && activeTasks.length > 0) {
          setDirection(1);
          setActiveView('chat');
          return;
        }
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [activeTasks.length, activeCardIndex, activeView, activeTask, spawner.moveTask, isSettingsOpen]);

  // Account label helper
  const providers = useOrchestratorStore((state) => state.providers);
  const accountLabel = useCallback(
    (driver?: string, account?: string) => {
      const accounts = providers.find((p) => p.id === driver)?.accounts ?? [];
      if (accounts.length < 2) return undefined;
      return accounts.find((entry) => entry.id === (account || 'default'))?.name;
    },
    [providers],
  );

  // Keep provider catalog synced to the focused chat's owning host or Home's selected host.
  const desiredStoreHost = activeView === 'chat' && activeTask ? (activeTask.hostId || '') : devices.selectedHostId;
  useEffect(() => {
    void useOrchestratorStore.getState().setActiveHost(desiredStoreHost);
  }, [desiredStoreHost]);

  const activeTaskHostOnline = useMemo(() => {
    if (!activeTask?.hostId) return true;
    const found = devices.devices.find((d) => d.id === activeTask.hostId);
    return found ? found.online : false;
  }, [activeTask?.hostId, devices.devices]);

  // Submit prompt from GlassInput (Home view or Chat view)
  const handleSubmitPrompt = async (
    promptText: string,
    modelId?: string,
    providerId?: string,
    accountId?: string,
    readyAttachments?: Array<{ path: string; mime?: string }>,
  ) => {
    const trimmed = promptText.trim();
    const refs = readyAttachments
      ? readyAttachments.map((item) => domain.FileRef.createFrom({ path: item.path, mime: item.mime }))
      : attachments.toRefs();
    if (!trimmed && refs.length === 0) return;

    if (activeView === 'chat' && activeTask) {
      attachments.release();
      await spawner.sendWithModel(activeTask.threadId, trimmed, refs, modelId, providerId, accountId);
      return;
    }

    const prevCount = activeTasks.length;
    const remoteHostId = devices.selectedHostId;
    const targetProject = remoteHostId
      ? (devices.selectedRemoteProject ? { name: devices.selectedRemoteProject.name, path: devices.selectedRemoteProject.path } : undefined)
      : (projects.active ? { name: projects.active.name, path: projects.active.path } : undefined);
    const targetHost = remoteHostId
      ? { id: remoteHostId, name: devices.selectedDevice?.name || 'Remote device' }
      : undefined;
    const threadId = await spawner.spawnAgent(
      trimmed,
      undefined,
      modelId,
      targetProject,
      refs,
      undefined,
      providerId,
      accountId,
      targetHost,
    );
    attachments.release();
    if (threadId) {
      setDirection(1);
      setActiveCardIndex(prevCount);
      setActiveView('chat');
    }
  };

  const handleCloseTask = (threadId: string) => {
    spawner.close(threadId);
    if (activeTasks.length <= 1) {
      setDirection(-1);
      setActiveView('home');
      setActiveCardIndex(0);
    } else if (activeCardIndex >= activeTasks.length - 1) {
      setDirection(-1);
      setActiveCardIndex(Math.max(0, activeCardIndex - 1));
    }
  };

  const handleOpenHistorySession = async (workspaceId: string, threadId?: string) => {
    const targetIndex = await spawner.openHistorySession(workspaceId, threadId);
    if (targetIndex >= 0) {
      setDirection(targetIndex >= activeCardIndex ? 1 : -1);
      setActiveCardIndex(targetIndex);
      setActiveView('chat');
    }
  };

  const isTaskWorking = useCallback((task?: (typeof activeTasks)[0] | null) => {
    if (!task) return false;
    if (task.isBusy !== undefined) return task.isBusy;
    return Boolean(
      task.blocks?.some(
        (b) =>
          (b.type === 'thinking' && b.isThinking) ||
          (b.type === 'tool_bash' && b.status === 'running') ||
          (b.type === 'tool_search' && b.isSearching) ||
          (b.type === 'tool_edit' && (b as any).status === 'running'),
      ),
    );
  }, []);

  const activeTaskWorking = isTaskWorking(activeTask);

  const getTaskDriverAndModel = useCallback((task?: (typeof activeTasks)[0] | null) => {
    if (!task) return { driver: undefined, model: undefined };
    let driver = task.driver;
    let model = task.model;
    if (task.drivers && task.drivers.length > 0) driver = task.drivers[task.drivers.length - 1];
    if (task.models && task.models.length > 0) model = task.models[task.models.length - 1];
    if (task.blocks) {
      for (let i = task.blocks.length - 1; i >= 0; i--) {
        const b = task.blocks[i];
        if (b.type === 'notice' && b.label) {
          const parsed = parseSwitchNotice(b.label);
          if (parsed?.toDriver) driver = parsed.toDriver;
          if (parsed?.toModel) model = parsed.toModel;
          if (parsed?.toDriver || parsed?.toModel) break;
        }
      }
    }
    return { driver, model };
  }, []);

  const leftTarget = useMemo(() => {
    if (activeView === 'chat' && activeCardIndex > 0) {
      const neighbor = activeTasks[activeCardIndex - 1];
      const { driver, model } = getTaskDriverAndModel(neighbor);
      return {
        title: neighbor?.title || 'Agent',
        driver,
        model,
        isBusy: isTaskWorking(neighbor),
        subtitle: 'Ctrl + ←',
        onClick: () => {
          setDirection(-1);
          setActiveCardIndex((prev) => Math.max(0, prev - 1));
        },
      };
    }
    return null;
  }, [activeView, activeCardIndex, activeTasks, isTaskWorking, getTaskDriverAndModel]);

  const rightTarget = useMemo(() => {
    if (activeView === 'home' && activeTasks.length > 0) {
      const neighbor = activeTasks[activeCardIndex] || activeTasks[0];
      const { driver, model } = getTaskDriverAndModel(neighbor);
      return {
        title: neighbor?.title || 'Back to Chat',
        driver,
        model,
        isBusy: isTaskWorking(neighbor),
        subtitle: 'Ctrl + →',
        onClick: () => {
          setDirection(1);
          setActiveView('chat');
        },
      };
    } else if (activeView === 'chat' && activeCardIndex < activeTasks.length - 1) {
      const neighbor = activeTasks[activeCardIndex + 1];
      const { driver, model } = getTaskDriverAndModel(neighbor);
      return {
        title: neighbor?.title || 'Agent',
        driver,
        model,
        isBusy: isTaskWorking(neighbor),
        subtitle: 'Ctrl + →',
        onClick: () => {
          setDirection(1);
          setActiveCardIndex((prev) => Math.min(activeTasks.length - 1, prev + 1));
        },
      };
    }
    return null;
  }, [activeView, activeCardIndex, activeTasks, isTaskWorking, getTaskDriverAndModel]);

  const overView = cardMode !== 'chat' && (activeView === 'chat' || cardMode === 'browser');
  const isSplitComposer =
    activeView === 'chat' &&
    ((cardMode === 'browser' && isBrowserSplit) || (cardMode === 'chat' && Boolean(artifactTarget)));
  const composerVisualWidth = Math.min(608, Math.max(0, workspaceWidth - 32));
  const composerSideSpace = isSplitComposer
    ? 0
    : Math.floor((workspaceWidth - composerVisualWidth) / 2);
  // Full 260px session pill + 24px margin + 12px clearance requires >= 296px on each side.
  // On narrower windows (>= 52px side clearance), switch to compact 32px edge chevrons so they never collide with the composer.
  const sidePillMode: 'full' | 'compact' | 'hidden' =
    composerSideSpace >= 296 ? 'full' : composerSideSpace >= 52 ? 'compact' : 'hidden';

  const renderSessionSwitcher = (
    side: 'left' | 'right',
    target: typeof leftTarget,
  ) => {
    if (!target || sidePillMode === 'hidden') return null;
    if (sidePillMode === 'compact') {
      return (
        <GlassButton
          key={`compact-${side}`}
          onClick={target.onClick}
          title={`${target.title} (${target.subtitle})`}
          aria-label={`${target.title} (${target.subtitle})`}
          tone="muted"
          radius={16}
          className={`fixed bottom-[34px] ${side === 'left' ? 'left-[60px]' : 'right-4'} z-30 pointer-events-auto w-[32px] h-[32px] flex items-center justify-center`}
        >
          {side === 'left' ? (
            <ChevronLeft size={15} strokeWidth={1.8} />
          ) : (
            <ChevronRight size={15} strokeWidth={1.8} />
          )}
        </GlassButton>
      );
    }

    return (
      <GlassButton
        key={`full-${side}`}
        onClick={target.onClick}
        title={target.title}
        aria-label={target.title}
        radius={23}
        className={`fixed bottom-7 ${side === 'left' ? 'left-[64px]' : 'right-6'} z-30 pointer-events-auto group inline-flex items-center gap-2.5 px-3.5 py-2 min-h-[46px] w-fit max-w-[260px]`}
      >
          <div className="shrink-0 flex items-center justify-center w-[18px] h-[18px]">
            {renderChatIcon(target.driver, target.model, isLight, 'w-[15px] h-[15px]')}
          </div>
          <div className="flex flex-col min-w-0 text-left">
            <span
              className={`truncate text-[12.5px] font-medium leading-tight transition-colors ${
                isLight ? 'text-black/85 group-hover:text-black' : 'text-white/90 group-hover:text-white'
              }`}
            >
              {target.title}
            </span>
            <span
              className={`flex items-center gap-2 text-[10.5px] leading-tight mt-1 ${
                isLight ? 'text-black/50' : 'text-white/50'
              }`}
            >
              {side === 'right' && <span>{target.subtitle}</span>}
              {target.isBusy !== undefined && (
                <span
                  className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                    target.isBusy
                      ? 'bg-emerald-400 animate-pulse shadow-[0_0_6px_rgba(52,211,153,0.8)]'
                      : isLight
                        ? 'bg-black/25'
                        : 'bg-white/30'
                  }`}
                />
              )}
              {side === 'left' && <span>{target.subtitle}</span>}
            </span>
          </div>
      </GlassButton>
    );
  };

  const modeDock = useMemo<ModeDockState>(
    () => ({
      mode: appMode,
      busy: hasActiveBots,
      onChange: (next) => {
        closeArtifact();
        if (next === 'bots') setBotsMounted(true);
        setAppMode(next);
      },
    }),
    [appMode, hasActiveBots, closeArtifact],
  );

  const handleOpenBot = useCallback(
    (botId: string) => {
      closeArtifact();
      setBotsMounted(true);
      setRequestedBot({ id: botId, nonce: Date.now() });
      setAppMode('bots');
    },
    [closeArtifact],
  );

  return (
    <div
      className={`relative w-screen h-screen overflow-hidden flex select-none ${
        isLight ? 'bg-[#f4f4f7] text-black' : 'bg-[#070709] text-white'
      }`}
      style={{
        backgroundColor: isLight ? '#f4f4f7' : '#070709',
      }}
    >
      <ModeDockContext.Provider value={modeDock}>
      <GlassRoot theme={currentTheme} wallpaper={wallpaper.selected?.url} dim={wallpaper.dim}>
      {appMode === 'agents' && (
      <OverContent on={false}>
        <NavRail
          activeView={activeView}
          onHomeClick={() => {
            if (appMode !== 'agents') {
              closeArtifact();
            }
            setAppMode('agents');
            setDirection(-1);
            setCardMode('chat');
            setActiveView('home');
          }}
          onProjectsClick={() => setProjectsTrigger((p) => p + 1)}
          onSettingsClick={() => setIsSettingsOpen((prev) => !prev)}
          isSettingsOpen={isSettingsOpen}
          onSkillsClick={() => setIsSkillsOpen((prev) => !prev)}
          isSkillsOpen={isSkillsOpen}
          onMcpClick={() => setIsMcpOpen((prev) => !prev)}
          isMcpOpen={isMcpOpen}
          hasAppUpdate={Boolean(appUpdate.status?.available)}
          appUpdateVersion={appUpdate.status?.latestVersion}
          appUpdate={appUpdate}
          isLight={isLight}
          cardMode={cardMode}
          onModeSelect={(mode) => {
            if (appMode !== 'agents') {
              closeArtifact();
            }
            setAppMode('agents');
            handleCardModeChange(mode);
            if (mode === 'chat') {
              if (activeTasks.length > 0) {
                setActiveView('chat');
              } else {
                setActiveView('home');
              }
            } else if (activeTasks.length > 0) {
              setActiveView('chat');
            }
          }}
          onGitClick={handleGitClick}
          hasPreview={true}
          hasServers={hasServers}
          hasChanges={hasChanges}
          hasActiveBrowser={hasActiveBrowser}
          bookmarks={visibleBookmarks}
          currentBrowserUrl={browserTarget?.url}
          onBookmarkClick={handleBookmarkClick}
          onBookmarkEdit={handleBookmarkEdit}
          onAddBookmark={handleAddBookmark}
        />
      </OverContent>
      )}

      {/* Main Workspace Area */}
      <div ref={workspaceRef} className="relative flex-1 h-full overflow-hidden flex flex-col z-10">
        {/* Top Window TitleBar with Drag Handle & Traffic Lights (Minimise / Maximise / Close) */}
        <TitleBar>
          {appMode === 'agents' && (
          <OverContent on={cardMode === 'terminal' || cardMode === 'browser' || (activeView === 'chat' && Boolean(artifactTarget))}>
            <DynamicIsland
              cardMode={activeView === 'chat' || cardMode === 'browser' ? cardMode : 'chat'}
              projects={projects}
              activeTaskProjectName={activeTask?.projectName}
              activeTaskBranch={activeTask?.branch}
              usageReport={usage.report}
              usageError={usage.error}
              activeTasks={spawner.allActiveTasks}
              openTasks={activeTasks}
              activeThreadId={activeView === 'chat' ? activeTask?.threadId : undefined}
              onSelectOpenTask={(threadId) => {
                const idx = activeTasks.findIndex((t) => t.threadId === threadId);
                if (idx >= 0) {
                  setDirection(idx >= activeCardIndex ? 1 : -1);
                  setActiveCardIndex(idx);
                  setActiveView('chat');
                  setCardMode('chat');
                }
              }}
              onReorderOpenTasks={(orderedIds) => {
                const curId = activeTask?.threadId;
                spawner.reorderTasks(orderedIds);
                if (curId) {
                  const nextIdx = orderedIds.indexOf(curId);
                  if (nextIdx >= 0) setActiveCardIndex(nextIdx);
                }
              }}
              onCloseOpenTask={handleCloseTask}
              notification={islandNotification}
              onDismissNotification={() => {
                setIslandNotification(null);
              }}
              historyEntries={history.entries}
              activeWorkspaceId={spawner.workspaceId}
              onOpenHistory={handleOpenHistorySession}
              onDeleteHistory={history.remove}
              onSetChatArchived={(wsId, tId, arch) => {
                void history.setArchived(wsId, tId, arch);
              }}
              onMoveChat={(payload, proj) => {
                void spawner.moveChat(payload, proj).then(() => history.refresh());
              }}
              onRenameChat={(threadId, title) =>
                spawner.renameChat(threadId, title).then(() => history.refresh())
              }
              onRefreshHistory={history.refresh}
              onUsageOpenChange={setIsIslandUsageOpen}
              openProjectsTrigger={projectsTrigger}
              openHistoryTrigger={historyTrigger}
              claudeSessions={claudeImport.sessions}
              claudeLoading={claudeImport.isLoading}
              claudeLoadingMore={claudeImport.isLoadingMore}
              claudeExhausted={claudeImport.exhausted}
              claudeImporting={claudeImport.importingPath}
              claudeError={claudeImport.error}
              onRefreshClaude={claudeImport.list}
              onLoadMoreClaude={claudeImport.loadMore}
              devices={devices}
              onOpenRemoteThread={async (summary, hostName) => {
                const idx = await spawner.openRemoteThread(summary, hostName);
                if (idx >= 0) {
                  setDirection(idx >= activeCardIndex ? 1 : -1);
                  setActiveCardIndex(idx);
                  setActiveView('chat');
                  setCardMode('chat');
                }
              }}
              onImportClaudeSession={async (filePath) => {
                const imported = await claudeImport.importOne(filePath);
                if (!imported?.workspaceId) return;
                const targetIdx = await spawner.openHistorySession(imported.workspaceId, imported.threadId);
                if (targetIdx >= 0) {
                  setDirection(targetIdx >= activeCardIndex ? 1 : -1);
                  setActiveCardIndex(targetIdx);
                  setActiveView('chat');
                }
                void history.refresh();
              }}
            />
          </OverContent>
          )}
        </TitleBar>

        {/* View Content */}
        <div className="relative flex-1 w-full h-full overflow-hidden">
          {(botsMounted || appMode === 'bots') && (
            <div
              className={
                appMode === 'bots'
                  ? 'absolute inset-0 flex flex-col overflow-hidden'
                  : 'hidden'
              }
            >
              <BotsErrorBoundary isLight={isLight} onExitBots={() => setAppMode('agents')}>
                <Suspense fallback={null}>
                  <OverContent>
                  <BotsView
                    isLight={isLight}
                    active={appMode === 'bots'}
                    defaultProjectPath={projects.active?.path}
                    usageReport={usage.report}
                    usageError={usage.error}
                    onUsageOpenChange={setIsBotUsageOpen}
                    onOpenApps={() => setIsMcpOpen(true)}
                    onOpenSettings={() => setIsSettingsOpen(true)}
                    requestedBot={requestedBot}
                  />
                  </OverContent>
                </Suspense>
              </BotsErrorBoundary>
            </div>
          )}
          <AnimatePresence mode="wait" custom={direction} initial={false}>
            {appMode === 'bots' ? null : cardMode === 'browser' && (!activeTask || activeView === 'home') ? (
              /* Standalone Browser View (works with 0 chats or from home) */
              <motion.div
                key="standalone-browser"
                custom={direction}
                variants={chatSlideVariants}
                initial="enter"
                animate="center"
                exit="exit"
                className="relative w-full h-full overflow-hidden"
              >
                <Suspense fallback={null}>
                  <AgentBrowserView
                    threadId="global"
                    detectedServers={runningServers.groups?.flatMap((g) => g.servers || []).filter((s) => !s.agent && s.port > 0) || []}
                    isFocused={true}
                    onFocusCard={() => {}}
                    onCloseBrowser={() => {
                      setCardMode('chat');
                      setActiveView('home');
                    }}
                    onAttachImage={handleAttachImage}
                    targetUrl={browserTarget?.url}
                    targetUrlNonce={browserTarget?.nonce}
                    projectName={activeProjectName}
                    projectPath={projects.active?.path}
                    className="w-full h-full"
                  />
                </Suspense>
              </motion.div>
            ) : activeView === 'home' || !activeTask ? (
              /* Blank Chat / Home View */
              <motion.div
                key="home-view"
                custom={direction}
                variants={chatSlideVariants}
                initial="enter"
                animate="center"
                exit="exit"
                className="relative w-full h-full flex flex-col items-center justify-center pb-28 px-6 overflow-y-auto"
              >
                {/* Centered Stats & Activity Heatmap */}
                <HomeStats isLight={isLight} onOpenBot={handleOpenBot} />
              </motion.div>
            ) : (
              /* Fullscreen Active Chat View */
              <motion.div
                key={activeTask.threadId}
                custom={direction}
                variants={chatSlideVariants}
                initial="enter"
                animate="center"
                exit="exit"
                className="relative w-full h-full overflow-hidden"
              >
                <Suspense fallback={null}>
                  <AgentWindow
                    key={activeTask.threadId}
                    id={activeTask.threadId}
                    title={activeTask.title}
                    subtitle={activeTask.branch}
                    modelId={activeTask.model}
                    driver={activeTask.driver}
                    status={activeTaskWorking ? 'working' : 'idle'}
                    workStartedAt={activeTask.workStartedAt}
                    lastTurnMs={activeTask.lastTurnMs}
                    contextUsage={activeTask.context}
                    cardMode={cardMode}
                    onCardModeChange={handleCardModeChange}
                    isBrowserSplit={isBrowserSplit}
                    onBrowserSplitChange={setIsBrowserSplit}
                    onFloatBrowser={(info) => {
                      setIsBrowserSplit(false);
                      setCardMode('chat');
                      setFloatingBrowser({
                        threadId: activeTask.threadId,
                        sessionId: info.sessionId,
                        url: info.url || 'about:blank',
                        title: info.title,
                      });
                    }}
                    browserSplitRatio={browserSplitRatio}
                    onBrowserSplitRatioChange={setBrowserSplitRatio}
                    detectedServers={currentTaskServers}
                    onStopServer={runningServers.stop}
                    git={git}
                    streamBlocks={activeTask.blocks}
                    hasEarlier={Boolean(activeTask.hasEarlier)}
                    loadingEarlier={Boolean(activeTask.loadingEarlier)}
                    onLoadEarlier={() => spawner.loadEarlier(activeTask.threadId)}
                    onSendMessage={(msg: string, mId: string, files?: domain.FileRef[]) =>
                      spawner.sendWithModel(activeTask.threadId, msg, files, mId)
                    }
                    onInterrupt={() => spawner.interrupt(activeTask.threadId)}
                    onRename={(title) => spawner.renameChat(activeTask.threadId, title)}
                    onAttachImage={handleAttachImage}
                    onAnswerQuestion={async (blockId, answers) => {
                      const qId = blockId.replace(/^question-/, '');
                      await RespondToQuestion(activeTask.threadId, qId, answers);
                    }}
                    onSkipQuestion={async (blockId) => {
                      const qId = blockId.replace(/^question-/, '');
                      await RespondToQuestion(activeTask.threadId, qId, []);
                    }}
                    onDeleteTurn={(turnId) => spawner.deleteTurn(activeTask.threadId, turnId)}
                    onClose={() => handleCloseTask(activeTask.threadId)}
                    projectName={activeTask.projectName}
                    projectPath={activeTask.projectPath}
                    hostId={activeTask.hostId}
                    hostName={activeTask.hostName}
                    hostOnline={activeTaskHostOnline}
                    isPreviousChat={Boolean(activeTask.isHistory || activeTask.isLive === false)}
                    accountName={accountLabel(activeTask.driver, activeTask.account)}
                    browserTargetUrl={browserTarget?.url}
                    browserTargetNonce={browserTarget?.nonce}
                    isFullscreen={true}
                    isFocused={true}
                    className="w-full h-full"
                  />
                </Suspense>
              </motion.div>
            )}
          </AnimatePresence>
        </div>

        {/* Bottom Left & Right Session Switcher Indicators (responsive to composer width) */}
        {appMode === 'agents' &&
          cardMode !== 'browser' &&
          cardMode !== 'terminal' && (
            <OverContent on={overView}>
              {renderSessionSwitcher('left', leftTarget)}
              {!(activeView === 'chat' && cardMode === 'chat' && Boolean(artifactTarget)) &&
                renderSessionSwitcher('right', rightTarget)}
            </OverContent>
          )}

        {/* Floating Bottom Liquid Glass Input (Home and Chat, or Split Browser left pane) */}
        {appMode === 'agents' && (cardMode !== 'browser' || (activeView === 'chat' && isBrowserSplit)) && cardMode !== 'terminal' && !isSubagentViewOpen && (
          <div
            data-floating-composer-avoid="true"
            className="absolute bottom-6 left-1/2 -translate-x-1/2 w-full max-w-[640px] px-4 z-40 pointer-events-auto"
            style={{
              transition: 'left 260ms cubic-bezier(0.32, 0.72, 0, 1), max-width 260ms cubic-bezier(0.32, 0.72, 0, 1)',
              ...(activeView === 'chat' &&
              ((cardMode === 'browser' && isBrowserSplit) || (cardMode === 'chat' && Boolean(artifactTarget)))
                ? {
                    left: `${browserSplitRatio * 50}%`,
                    maxWidth: `min(640px, calc(${browserSplitRatio * 100}% - 24px))`,
                  }
                : {}),
            }}
          >
            {/* Interactive "Resume at reset" banner when current chat hits a usage limit */}
            {activeView === 'chat' &&
              activeTask &&
              quotaBanner &&
              quotaBanner.threadId === activeTask.threadId && (
                <div
                  className={`lg-frost mb-2 px-[15px] py-[9px] rounded-[12px] flex items-center justify-between gap-3 text-[12px] ${
                    isLight ? 'text-black/85' : 'text-white/85'
                  }`}
                  data-size="small"
                >
                  <span className="truncate">
                    {quotaBanner.scheduled ? 'Scheduled to resume' : 'Usage limit reached'} · Resets{' '}
                    <span className="tabular-nums opacity-65">
                      {new Date(quotaBanner.resetsAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                    </span>
                  </span>
                  <div className="flex items-center gap-3 shrink-0">
                    {!quotaBanner.scheduled && (
                      <Button
                        onClick={() => {
                          const fn = (
                            window as unknown as {
                              go?: {
                                main?: {
                                  App?: {
                                    QueueQuotaResume?: (
                                      k: string,
                                      t: string,
                                      d: string,
                                      a: string,
                                      r: string,
                                      p: string,
                                    ) => Promise<unknown>;
                                  };
                                };
                              };
                            }
                          )?.go?.main?.App?.QueueQuotaResume;
                          if (!fn) return;
                          void fn(
                            'interactive_thread',
                            quotaBanner.threadId,
                            quotaBanner.driver,
                            quotaBanner.account,
                            quotaBanner.resetsAt,
                            '',
                          ).then(() => {
                            setQuotaBanner((prev) => (prev ? { ...prev, scheduled: true } : null));
                          });
                        }}
                        tone="strong"
                        className="font-medium hover:opacity-80"
                      >
                        Resume at reset
                      </Button>
                    )}
                    <Button
                      onClick={() => setQuotaBanner(null)}
                      tone="faint"
                    >
                      Dismiss
                    </Button>
                  </div>
                </div>
              )}
            <OverContent on={overView}>
              <GlassInput
                onSubmit={handleSubmitPrompt}
                onInterrupt={
                  activeView === 'chat' && activeTaskWorking
                    ? () => spawner.interrupt(activeTask.threadId)
                    : undefined
                }
                onNewChat={
                  activeView === 'chat'
                    ? () => {
                        setDirection(-1);
                        setActiveView('home');
                      }
                    : undefined
                }
                isBusy={activeView === 'chat' && activeTaskWorking}
                attachments={attachments}
                isLight={isLight}
                projects={activeView === 'home' ? projects : undefined}
                devices={activeView === 'home' ? devices : undefined}
                remoteBlockedReason={
                  activeView === 'chat' && activeTask?.hostId && !activeTaskHostOnline
                    ? `${activeTask.hostName || 'Remote device'} is offline`
                    : undefined
                }
                onSwitchToLocal={activeView === 'home' ? () => devices.selectHost('') : undefined}
                activeChatKey={activeView === 'chat' ? (activeTask?.threadId || String(activeCardIndex)) : '__home__'}
                activeChatModel={activeView === 'chat' ? activeTaskModel : undefined}
                activeChatDriver={activeView === 'chat' ? activeTaskDriver : undefined}
                activeChatAccount={activeView === 'chat' ? activeTaskAccount : undefined}
              />
            </OverContent>
          </div>
        )}

        {/* Resizable, movable floating mini browser preview over chat */}
        {appMode === 'agents' &&
          activeView === 'chat' &&
          cardMode !== 'browser' &&
          cardMode !== 'terminal' &&
          !isSubagentViewOpen &&
          activeTask &&
          floatingBrowser &&
          floatingBrowser.threadId === activeTask.threadId && (
            <FloatingBrowserPreview
              threadId={floatingBrowser.threadId}
              sessionId={floatingBrowser.sessionId}
              url={floatingBrowser.url}
              title={floatingBrowser.title}
              agentActive={Boolean(floatingBrowser.agentActive)}
              onDockToSidebar={() => {
                setFloatingBrowser(null);
                closeArtifact();
                setIsBrowserSplit(true);
                setCardMode('browser');
              }}
              onClose={() => setFloatingBrowser(null)}
            />
          )}
      </div>

      {/* Window controls stay outside workspaceRef (z-10) so NavRail (z-30) and BotSidebar cannot block clicks */}
      <WindowControls />

      {/* Web Bookmark Modal */}
      {isBookmarkModalOpen && (
        <BookmarkModal
          key={editingBookmark?.id || 'new-bookmark'}
          isOpen={isBookmarkModalOpen}
          onClose={() => {
            setIsBookmarkModalOpen(false);
            setEditingBookmark(null);
          }}
          onSave={handleSaveBookmark}
          onDelete={editingBookmark?.id ? handleDeleteBookmark : undefined}
          initialData={editingBookmark || undefined}
          currentProjectName={activeProjectName}
          availableProjects={projects.projects.map((p) => p.name).filter(Boolean)}
          isEditing={Boolean(editingBookmark?.id)}
        />
      )}

      {/* Settings Modal (Direct Full Center Modal) */}
      {isSettingsOpen && (
        <Suspense fallback={null}>
          <SettingsWindow
            open={isSettingsOpen}
            onClose={() => {
              setIsSettingsOpen(false);
              setSettingsInitialSection(undefined);
            }}
            wallpaper={wallpaper}
            defaultModels={defaultModels}
            appUpdate={appUpdate}
            initialSection={settingsInitialSection}
            onOpenOnboarding={() => {
              setIsSettingsOpen(false);
              setSettingsInitialSection(undefined);
              setIsOnboardingOpen(true);
            }}
          />
        </Suspense>
      )}

      {/* First-Install Onboarding Walkthrough */}
      <OnboardingOverlay
        open={isOnboardingOpen}
        isLight={isLight}
        onComplete={handleOnboardingComplete}
      />

      {/* Skills Modal */}
      {isSkillsOpen && (
        <Suspense fallback={null}>
          <SkillsWindow
            open={isSkillsOpen}
            onClose={() => setIsSkillsOpen(false)}
            projectCwd={activeTask?.projectPath || projects.active?.path || ''}
          />
        </Suspense>
      )}

      {/* MCP Servers Modal */}
      {isMcpOpen && (
        <Suspense fallback={null}>
          <McpServersWindow
            open={isMcpOpen}
            onClose={() => setIsMcpOpen(false)}
            projectCwd={activeTask?.projectPath || projects.active?.path || ''}
          />
        </Suspense>
      )}

      {/* Fallback Artifact Drawer only when not in docked chat split view */}
      {(appMode === 'bots' || activeView !== 'chat') && <ArtifactViewer />}
      </GlassRoot>
      </ModeDockContext.Provider>
    </div>
  );
};
