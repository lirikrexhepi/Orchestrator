export interface BotSchedulePolicy {
  smartIdle: boolean;
  onBoot: boolean;
  onQuotaReset: boolean;
  intervalMinutes: number;
  quotaReservePct: number;
  useItOrLoseItMins: number;
  yieldToInteractive: boolean;
}

export interface BotModel {
  id: string;
  name: string;
  description: string;
  icon: string;
  systemPrompt: string;
  kind: 'repo' | 'workspace' | 'general';
  cwd: string;
  driver: string;
  account: string;
  model: string;
  fallbackDriver: string;
  fallbackModel: string;
  sessionId?: string;
  sessionDriver?: string;
  sessionTokens?: number;
  compactionThreshold?: number;
  compactionSummary?: string;
  allowBrowser?: boolean;
  allowedSecrets?: string[];
  mcpServers: string[];
  approvalMode: 'review' | 'auto';
  schedule: BotSchedulePolicy;
  maxTurnsPerRun: number;
  maxRunsPerHour: number;
  maxConsecutiveFails: number;
  consecutiveFails: number;
  enabled: boolean;
}

export interface BotTriggerModel {
  id: string;
  botId: string;
  kind: 'cron' | 'interval' | 'on_boot' | 'quota_reset' | 'falacy_board' | 'shell_check' | 'file_watch' | 'smart_idle';
  label: string;
  configJson: string;
  lastStateHash: string;
  lastCheckedAt?: string;
  nextRunAt?: string;
  enabled: boolean;
  createdAt?: string;
}

export interface BotRunModel {
  id: string;
  botId: string;
  origin: string;
  status: string;
  outcome: string;
  threadId: string;
  worktreePath: string;
  branchName: string;
  resumeAt?: string;
  promptSnapshot: string;
  summary: string;
  needsInputMsg: string;
  artifacts?: string[];
  turnCount: number;
  tokensUsed: number;
  errorText: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
}

export interface BotDigestRow {
  botId: string;
  botName: string;
  botIcon: string;
  enabled: boolean;
  status: string;
  lastDid: string;
  needsYou: string;
  lastRunAt?: string;
  activeRunId?: string;
}

export interface ParkedInputModel {
  runId: string;
  botId: string;
  threadId: string;
  requestId: string;
  kind: 'approval' | 'question';
  title: string;
  detail?: string;
  options?: string[];
  at: number;
}

export interface RunEventModel {
  runId: string;
  botId: string;
  kind: 'message' | 'thought' | 'tool_call' | 'tool_result' | 'needs_input' | 'status' | 'error';
  text?: string;
  toolName?: string;
  toolTarget?: string;
  toolStatus?: string;
  delta?: boolean;
  at: number;
}

export interface DiffFileStatModel {
  path: string;
  status: string;
  additions: number;
  deletions: number;
}

export interface WorktreeDiffModel {
  worktreePath: string;
  branchName: string;
  files?: DiffFileStatModel[];
  totalAdditions: number;
  totalDeletions: number;
  hasChanges: boolean;
  patch: string;
}

export interface BotMemoryEntryModel {
  botId: string;
  key: string;
  valueJson: string;
  updatedAt: string;
}

export interface QuotaResumeItem {
  id: string;
  targetKind: string;
  targetId: string;
  driver: string;
  account: string;
  resumeAt: string;
  prompt: string;
  status: string;
}

export interface BotRoomModel {
  id: string;
  name: string;
  description: string;
  memberBotIds: string[];
  createdAt?: string;
  updatedAt?: string;
}

export interface BotRoomMessageModel {
  id: string;
  roomId: string;
  senderKind: 'person' | 'bot' | 'system';
  senderId: string;
  senderName: string;
  text: string;
  runId?: string;
  createdAt: string;
}

export interface BotsOverviewModel {
  globalPaused: boolean;
  bots: BotModel[];
  digest: BotDigestRow[];
  quotaQueue: QuotaResumeItem[];
  rooms: BotRoomModel[];
}

export interface PresenceSlotModel {
  weekday: number;
  hour: number;
  samples: number;
  pcOnlineEma: number;
  userActiveEma: number;
  interactiveAgentEma: number;
  botAgentEma: number;
  idleOpportunity: number;
}

export interface PresenceStatusModel {
  enabled: boolean;
  totalSamples: number;
  populatedSlots: number;
  currentScore: number;
  bestWindows?: PresenceSlotModel[];
}

export interface ProviderOption {
  driver: string;
  label: string;
  models: Array<{ id: string; label?: string }>;
  accounts?: Array<{ id: string; name: string }>;
}

export interface UsageDriverSnapshot {
  driver: string;
  account?: string;
  limits?: Array<{ window: string; usedPercent?: number; resetsAt?: number }>;
}

export interface BotsBindings {
  GetBotsOverview?: () => Promise<BotsOverviewModel>;
  GetBotAllowedDrivers?: () => Promise<string[]>;
  SetBotAllowedDrivers?: (drivers: string[]) => Promise<string[]>;
  ResetBotSession?: (botId: string) => Promise<void>;
  CompactBotSession?: (botId: string) => Promise<string>;
  ListBotRooms?: () => Promise<BotRoomModel[]>;
  SaveBotRoom?: (room: BotRoomModel) => Promise<BotRoomModel>;
  DeleteBotRoom?: (id: string) => Promise<void>;
  ListBotRoomMessages?: (roomId: string, limit: number) => Promise<BotRoomMessageModel[]>;
  PostBotRoomMessage?: (roomId: string, text: string) => Promise<BotRoomMessageModel>;
  SaveBot?: (bot: BotModel) => Promise<BotModel>;
  DeleteBot?: (id: string) => Promise<void>;
  SetBotEnabled?: (id: string, enabled: boolean) => Promise<BotModel>;
  SetBotsGlobalPaused?: (paused: boolean) => Promise<boolean>;
  TriggerBotRun?: (botId: string, prompt: string) => Promise<BotRunModel>;
  CancelBotRun?: (runId: string) => Promise<void>;
  ResolveBotNeedsInput?: (runId: string, approve: boolean, note: string) => Promise<BotRunModel>;
  ListBotParkedInputs?: () => Promise<ParkedInputModel[]>;
  RespondBotParkedInput?: (runId: string, requestId: string, decision: string, answers: string[]) => Promise<void>;
  ListBotRuns?: (botId: string, limit: number) => Promise<BotRunModel[]>;
  GetBotRunTranscript?: (runId: string) => Promise<RunEventModel[]>;
  GetBotRunDiff?: (runId: string) => Promise<WorktreeDiffModel>;
  MergeBotRunWorktree?: (runId: string, commitMsg: string, push: boolean) => Promise<void>;
  DiscardBotRunWorktree?: (runId: string) => Promise<void>;
  SaveBotTrigger?: (trig: BotTriggerModel) => Promise<BotTriggerModel>;
  ListBotTriggers?: (botId: string) => Promise<BotTriggerModel[]>;
  DeleteBotTrigger?: (id: string) => Promise<void>;
  GetBotMemory?: (botId: string) => Promise<{ memoryFile: string; entries: BotMemoryEntryModel[] }>;
  SaveBotMemoryFile?: (botId: string, content: string) => Promise<void>;
  DeleteBotMemoryKey?: (botId: string, key: string) => Promise<void>;
  SetBotSecret?: (name: string, value: string) => Promise<void>;
  DeleteBotSecret?: (name: string) => Promise<void>;
  ListBotSecrets?: () => Promise<string[]>;
  QueueQuotaResume?: (targetKind: string, targetId: string, driver: string, account: string, resumeAtIso: string, prompt: string) => Promise<QuotaResumeItem>;
  CancelQuotaResume?: (id: string) => Promise<void>;
  GetPresenceStatus?: () => Promise<PresenceStatusModel>;
  GetPresenceSlots?: () => Promise<PresenceSlotModel[]>;
  SetPresenceEnabled?: (enabled: boolean) => Promise<PresenceStatusModel>;
  WipePresenceData?: () => Promise<PresenceStatusModel>;
  OpenDirectoryDialog?: () => Promise<string>;
  ListProviders?: (force: boolean) => Promise<Array<{ driver: string; label?: string; availability?: string; models?: Array<{ id: string; label?: string }>; accounts?: Array<{ id: string; name: string }> }>>;
  UsageReport?: () => Promise<{ drivers?: UsageDriverSnapshot[] }>;
}

export function botsApi(): BotsBindings | undefined {
  return (window as unknown as { go?: { main?: { App?: BotsBindings } } })?.go?.main?.App;
}

export function normalizeBotsOverview(raw: Partial<BotsOverviewModel> | null | undefined): BotsOverviewModel {
  return {
    globalPaused: Boolean(raw?.globalPaused),
    bots: Array.isArray(raw?.bots)
      ? raw.bots.map((b) => ({
          ...b,
          mcpServers: Array.isArray(b.mcpServers) ? b.mcpServers : [],
          allowedSecrets: Array.isArray(b.allowedSecrets) ? b.allowedSecrets : [],
          allowBrowser: Boolean(b.allowBrowser),
          sessionTokens: typeof b.sessionTokens === 'number' ? b.sessionTokens : 0,
          compactionThreshold: typeof b.compactionThreshold === 'number' && b.compactionThreshold > 0 ? b.compactionThreshold : 120000,
        }))
      : [],
    digest: Array.isArray(raw?.digest) ? raw.digest : [],
    quotaQueue: Array.isArray(raw?.quotaQueue) ? raw.quotaQueue : [],
    rooms: Array.isArray(raw?.rooms)
      ? raw.rooms.map((r) => ({
          ...r,
          memberBotIds: Array.isArray(r.memberBotIds) ? r.memberBotIds : [],
        }))
      : [],
  };
}

export const DEFAULT_SCHEDULE: BotSchedulePolicy = {
  smartIdle: true,
  onBoot: false,
  onQuotaReset: true,
  intervalMinutes: 0,
  quotaReservePct: 25,
  useItOrLoseItMins: 90,
  yieldToInteractive: true,
};

export interface BotTemplate {
  id: string;
  label: string;
  hint: string;
  build: (defaultCwd: string) => BotModel;
  defaultTrigger?: Omit<BotTriggerModel, 'id' | 'botId' | 'lastStateHash'>;
}

export const BOT_TEMPLATES: BotTemplate[] = [
  {
    id: 'falacy',
    label: 'Falacy Fixer',
    hint: 'Polls a board (0 tokens) & fixes bugs in an isolated branch',
    build: (cwd) => ({
      id: '',
      name: 'Falacy Fixer',
      description: 'Fixes new items from your Falacy board in isolated git worktrees',
      icon: 'bot',
      systemPrompt:
        'Inspect the new/updated items reported from the Falacy board, implement clean fixes with tests in this isolated worktree, update your isolated memory.md with handled item IDs so you never duplicate work, and summarize what changed.',
      kind: 'repo',
      cwd,
      driver: 'antigravity',
      account: '',
      model: '',
      fallbackDriver: '',
      fallbackModel: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { ...DEFAULT_SCHEDULE },
      maxTurnsPerRun: 30,
      maxRunsPerHour: 4,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    }),
    defaultTrigger: {
      kind: 'falacy_board',
      label: 'Watch Falacy board',
      configJson: JSON.stringify({ boardName: 'falacy', intervalMinutes: 15, secretKey: 'FALACY_API_KEY' }),
      enabled: true,
    },
  },
  {
    id: 'media',
    label: 'Content Pipeline',
    hint: 'Dedicated folder for automated YouTube/TikTok generation',
    build: () => ({
      id: '',
      name: 'Content Pipeline',
      description: 'Produces scripts, edits, and assets in an isolated workspace',
      icon: 'bot',
      systemPrompt:
        'Check your isolated workspace and memory.md for the next scheduled video concept. Generate scripts, assets, and render outputs cleanly, track completed IDs in memory.md, and ask for approval before publishing.',
      kind: 'workspace',
      cwd: '',
      driver: 'antigravity',
      account: '',
      model: '',
      fallbackDriver: '',
      fallbackModel: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { ...DEFAULT_SCHEDULE },
      maxTurnsPerRun: 30,
      maxRunsPerHour: 4,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    }),
    defaultTrigger: {
      kind: 'cron',
      label: 'Daily content batch',
      configJson: JSON.stringify({ cron: '0 9 * * *' }),
      enabled: true,
    },
  },
  {
    id: 'blank',
    label: 'Custom Bot',
    hint: 'Start clean with custom instructions & routines',
    build: (cwd) => ({
      id: '',
      name: '',
      description: '',
      icon: 'bot',
      systemPrompt: '',
      kind: cwd ? 'repo' : 'general',
      cwd,
      driver: 'antigravity',
      account: '',
      model: '',
      fallbackDriver: '',
      fallbackModel: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { ...DEFAULT_SCHEDULE },
      maxTurnsPerRun: 25,
      maxRunsPerHour: 6,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    }),
  },
];
