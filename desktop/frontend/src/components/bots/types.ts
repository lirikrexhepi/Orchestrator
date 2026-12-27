import type { MediaBatchData } from '../agent-session/media';

export interface BotSchedulePolicy {
  smartIdle: boolean;
  onBoot: boolean;
  onQuotaReset: boolean;
  intervalMinutes: number;
  quotaReservePct: number;
  useItOrLoseItMins: number;
  yieldToInteractive: boolean;
  interactiveCooldownMins?: number;
}

export interface BotApprovalRuleModel {
  botId: string;
  kind: 'command';
  command: string;
  createdAt: string;
}

export interface BotDelegationModel {
  id: string;
  parentRunId?: string;
  fromBotId: string;
  fromBotName?: string;
  toBotId: string;
  toBotName?: string;
  childRunId?: string;
  brief: string;
  depth: number;
  chain?: string[];
  humanRooted: boolean;
  state: 'sent' | 'running' | 'waiting' | 'completed' | 'failed' | 'cancelled';
  resultSummary?: string;
  createdAt: string;
  settledAt?: string;
}

export interface BotFileRef {
  path: string;
  mime?: string;
  name?: string;
}

export interface BotUsageEntry {
  botId: string;
  botName: string;
  botIcon: string;
  runsToday: number;
  runs7d: number;
  runsTotal: number;
  tokensToday: number;
  tokens7d: number;
  tokensTotal: number;
  inputTokens7d?: number;
  cacheRead7d?: number;
  inputTokensAll?: number;
  cacheReadTotal?: number;
  lastRunAt?: string;
}

export interface AccountUsageEntry {
  driver: string;
  account: string;
  runs7d: number;
  tokens7d: number;
  tokensTotal: number;
}

export interface BotUsageSummary {
  totalTokensToday: number;
  totalTokens7d: number;
  totalTokensAll: number;
  totalInputTokens7d?: number;
  totalCacheRead7d?: number;
  totalInputTokensAll?: number;
  totalCacheReadAll?: number;
  totalRunsToday: number;
  totalRuns7d: number;
  totalRunsAll: number;
  bots: BotUsageEntry[];
  accounts: AccountUsageEntry[];
}

export interface BotModel {
  id: string;
  name: string;
  description: string;
  icon: string;
  role?: string;
  talkingStyle?: 'warm' | 'casual' | 'crisp' | 'native' | '';
  systemPrompt: string;
  kind: 'repo' | 'workspace' | 'general';
  cwd: string;
  driver: string;
  account: string;
  accountIds?: string[];
  model: string;
  executorModel?: string;
  fallbackDriver: string;
  fallbackAccount?: string;
  fallbackModel: string;
  fallbackInstructions?: string;
  subagentDriver?: string;
  subagentModel?: string;
  subagentAccounts?: string[];
  sessionId?: string;
  sessionDriver?: string;
  sessionTokens?: number;
  compactionThreshold?: number;
  compactionSummary?: string;
  allowBrowser?: boolean;
  allowedSecrets?: string[];
  mcpServers: string[];
  approvalMode: 'review' | 'auto';
  controlWithoutAsking?: boolean;
  maxParallelTasks?: number;
  scopePaths?: string[];
  approvalRules?: BotApprovalRuleModel[];
  schedule: BotSchedulePolicy;
  maxTurnsPerRun: number;
  maxRunsPerHour: number;
  maxRunsPerDay?: number;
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
  roomId?: string;
  parentRunId?: string;
  mode?: 'direct' | 'coordinator' | 'worker' | 'quick_reply';
  taskTitle?: string;
  humanRooted?: boolean;
  usedFallback?: boolean;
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
  files?: BotFileRef[];
  turnCount: number;
  tokensUsed: number;
  inputTokens?: number;
  outputTokens?: number;
  cacheReadTokens?: number;
  contextTokens?: number;
  modelUsed?: string;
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
  toolName?: string;
  command?: string;
  ruleEligible?: boolean;
  options?: string[];
  at: number;
}

export interface RunEventModel {
  runId: string;
  botId: string;
  roomId?: string;
  kind:
    | 'message'
    | 'thought'
    | 'tool_call'
    | 'tool_result'
    | 'needs_input'
    | 'rule_allowed'
    | 'task_spawned'
    | 'delegation'
    | 'rollup'
    | 'status'
    | 'reaction'
    | 'media'
    | 'error';
  text?: string;
  toolName?: string;
  toolTarget?: string;
  toolStatus?: string;
  media?: MediaBatchData;
  segment?: number;
  delegationId?: string;
  childRunId?: string;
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
  responderMode?: 'auto' | 'lead' | 'everyone' | 'mentions' | '';
  leadBotId?: string;
  instructions?: string;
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
  files?: BotFileRef[];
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
  availability?: string;
  models: Array<{ id: string; label?: string }>;
  accounts?: Array<{ id: string; name: string; models?: Array<{ id: string; label?: string }> }>;
}

export interface UsageDriverSnapshot {
  driver: string;
  account?: string;
  limits?: Array<{ window: string; usedPercent?: number; resetsAt?: number }>;
}

export interface BotSetupTurnResult {
  setupId: string;
  reply: string;
}

export interface BotSetupEvent {
  setupId: string;
  kind: 'delta' | 'done' | 'error' | 'status';
  text?: string;
}

export interface BotWindowUsageModel {
  botId: string;
  botName: string;
  botIcon: string;
  runs: number;
  activeRuns?: number;
  tokens: number;
  inputTokens?: number;
  outputTokens?: number;
  cacheReadTokens?: number;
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
  ListBotRoomRuns?: (roomId: string, limit: number) => Promise<BotRunModel[]>;
  PostBotRoomMessage?: (roomId: string, text: string) => Promise<BotRoomMessageModel>;
  PostBotRoomMessageWithFiles?: (roomId: string, text: string, files: BotFileRef[]) => Promise<BotRoomMessageModel>;
  SaveBot?: (bot: BotModel) => Promise<BotModel>;
  DeleteBot?: (id: string) => Promise<void>;
  SetBotEnabled?: (id: string, enabled: boolean) => Promise<BotModel>;
  SetBotsGlobalPaused?: (paused: boolean) => Promise<boolean>;
  TriggerBotRun?: (botId: string, prompt: string) => Promise<BotRunModel>;
  TriggerBotRunWithFiles?: (botId: string, prompt: string, files: BotFileRef[]) => Promise<BotRunModel>;
  GetBotUsageStats?: () => Promise<BotUsageSummary>;
  GetBotWindowUsage?: (driver: string, account: string, sinceUnix: number) => Promise<BotWindowUsageModel[]>;
  CancelBotRun?: (runId: string) => Promise<void>;
  ResolveBotNeedsInput?: (runId: string, approve: boolean, note: string) => Promise<BotRunModel>;
  ListBotParkedInputs?: () => Promise<ParkedInputModel[]>;
  RespondBotParkedInput?: (runId: string, requestId: string, decision: string, answers: string[]) => Promise<void>;
  AddBotApprovalRule?: (runId: string, requestId: string) => Promise<BotModel>;
  RemoveBotApprovalRule?: (botId: string, command: string) => Promise<BotModel>;
  ListBotApprovalRules?: (botId: string) => Promise<BotApprovalRuleModel[]>;
  ListBotDelegations?: (botId: string, limit: number) => Promise<BotDelegationModel[]>;
  StopAllBotRuns?: (botId: string) => Promise<number>;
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
  ListAccounts?: (driver: string) => Promise<Array<{ id: string; name: string; isDefault?: boolean }>>;
  ListProviders?: (force: boolean) => Promise<Array<{ driver: string; label?: string; availability?: string; models?: Array<{ id: string; label?: string }>; accounts?: Array<{ id: string; name: string }> }>>;
  UsageReport?: () => Promise<{ drivers?: UsageDriverSnapshot[] }>;
  BotSetupChatTurn?: (setupId: string, driver: string, model: string, account: string, cwd: string, userMessage: string) => Promise<BotSetupTurnResult>;
  StopBotSetupChat?: (setupId: string) => Promise<void>;
  GetBotAboutMe?: () => Promise<string>;
  SaveBotAboutMe?: (content: string) => Promise<void>;
  DuplicateBot?: (botID: string) => Promise<BotModel>;
  ClearBotRuns?: (botID: string) => Promise<void>;
  SteerQueuedBotRun?: (runID: string) => Promise<void>;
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
          accountIds:
            Array.isArray(b.accountIds) && b.accountIds.length > 0
              ? b.accountIds
              : b.account
                ? [b.account]
                : [],
          mcpServers: Array.isArray(b.mcpServers) ? b.mcpServers : [],
          allowedSecrets: Array.isArray(b.allowedSecrets) ? b.allowedSecrets : [],
          scopePaths: Array.isArray(b.scopePaths) ? b.scopePaths : [],
          subagentAccounts: Array.isArray(b.subagentAccounts) ? b.subagentAccounts : [],
          approvalRules: Array.isArray(b.approvalRules) ? b.approvalRules : [],
          controlWithoutAsking: b.controlWithoutAsking !== false,
          maxParallelTasks: typeof b.maxParallelTasks === 'number' && b.maxParallelTasks > 0 ? b.maxParallelTasks : 4,
          allowBrowser: Boolean(b.allowBrowser),
          sessionTokens: typeof b.sessionTokens === 'number' ? b.sessionTokens : 0,
          compactionThreshold: typeof b.compactionThreshold === 'number' && b.compactionThreshold > 0 ? b.compactionThreshold : 60000,
          maxRunsPerDay: typeof b.maxRunsPerDay === 'number' && b.maxRunsPerDay >= 0 ? b.maxRunsPerDay : 0,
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
  interactiveCooldownMins: 30,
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
      accountIds: [],
      model: '',
      fallbackDriver: '',
      fallbackAccount: '',
      fallbackModel: '',
      fallbackInstructions: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { ...DEFAULT_SCHEDULE },
      maxTurnsPerRun: 0,
      maxRunsPerHour: 4,
      maxRunsPerDay: 0,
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
      accountIds: [],
      model: '',
      fallbackDriver: '',
      fallbackAccount: '',
      fallbackModel: '',
      fallbackInstructions: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { ...DEFAULT_SCHEDULE },
      maxTurnsPerRun: 0,
      maxRunsPerHour: 4,
      maxRunsPerDay: 0,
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
      accountIds: [],
      model: '',
      fallbackDriver: '',
      fallbackAccount: '',
      fallbackModel: '',
      fallbackInstructions: '',
      mcpServers: [],
      approvalMode: 'review',
      schedule: { ...DEFAULT_SCHEDULE },
      maxTurnsPerRun: 0,
      maxRunsPerHour: 6,
      maxRunsPerDay: 0,
      maxConsecutiveFails: 3,
      consecutiveFails: 0,
      enabled: true,
    }),
  },
];

export interface ParsedBotSetupProposal {
  bot: BotModel;
  trigger?: Omit<BotTriggerModel, 'id' | 'botId' | 'lastStateHash'>;
}

export function parseBotSetupConfig(text: string, defaultCwd: string): ParsedBotSetupProposal | null {
  if (!text) return null;
  const blocks: string[] = [];
  const fencedRegex = /```(?:json)?\s*([\s\S]*?)```/gi;
  let match: RegExpExecArray | null;
  while ((match = fencedRegex.exec(text)) !== null) {
    if (match[1]) blocks.push(match[1].trim());
  }
  for (let i = blocks.length - 1; i >= 0; i--) {
    try {
      const raw = JSON.parse(blocks[i]) as Record<string, unknown>;
      if (!raw || typeof raw !== 'object' || Array.isArray(raw)) continue;
      const name = typeof raw.name === 'string' ? raw.name.trim() : '';
      const systemPrompt =
        typeof raw.systemPrompt === 'string'
          ? raw.systemPrompt.trim()
          : typeof raw.instructions === 'string'
            ? raw.instructions.trim()
            : '';
      if (!name && !systemPrompt) continue;

      const cwd = typeof raw.cwd === 'string' ? raw.cwd.trim() : defaultCwd;
      const rawKind = typeof raw.kind === 'string' ? raw.kind.trim().toLowerCase() : '';
      const kind: BotModel['kind'] =
        rawKind === 'repo' || rawKind === 'workspace' || rawKind === 'general'
          ? rawKind
          : cwd
            ? 'repo'
            : 'general';
      const driverRaw =
        typeof raw.driver === 'string'
          ? raw.driver
          : typeof raw.provider === 'string'
            ? raw.provider
            : 'antigravity';
      const driver = driverRaw.trim().toLowerCase() || 'antigravity';
      const model = typeof raw.model === 'string' ? raw.model.trim() : '';
      const fallbackDriver = typeof raw.fallbackDriver === 'string' ? raw.fallbackDriver.trim().toLowerCase() : '';
      const fallbackAccount = typeof raw.fallbackAccount === 'string' ? raw.fallbackAccount.trim() : '';
      const fallbackModel = typeof raw.fallbackModel === 'string' ? raw.fallbackModel.trim() : '';
      const fallbackInstructions = typeof raw.fallbackInstructions === 'string' ? raw.fallbackInstructions.trim() : '';

      let accountIds: string[] = [];
      if (Array.isArray(raw.accountIds)) {
        accountIds = raw.accountIds
          .filter((a): a is string => typeof a === 'string' && a.trim() !== '')
          .map((a) => a.trim());
      } else if (typeof raw.account === 'string' && raw.account.trim() !== '') {
        accountIds = [raw.account.trim()];
      }

      const approvalMode: BotModel['approvalMode'] =
        raw.approvalMode === 'auto' ? 'auto' : 'review';

      const schedRaw =
        raw.schedule && typeof raw.schedule === 'object' && !Array.isArray(raw.schedule)
          ? (raw.schedule as Partial<BotSchedulePolicy>)
          : {};

      const base = BOT_TEMPLATES[2].build(defaultCwd);
      const bot: BotModel = {
        ...base,
        name: name || 'New Bot',
        description: typeof raw.description === 'string' ? raw.description.trim() : '',
        systemPrompt,
        kind,
        cwd,
        driver,
        account: accountIds[0] || '',
        accountIds,
        model,
        fallbackDriver: fallbackDriver || (fallbackAccount ? driver : ''),
        fallbackAccount,
        fallbackModel,
        fallbackInstructions,
        approvalMode,
        allowBrowser: Boolean(raw.allowBrowser),
        maxRunsPerDay: typeof raw.maxRunsPerDay === 'number' && raw.maxRunsPerDay >= 0 ? raw.maxRunsPerDay : 0,
        schedule: {
          ...DEFAULT_SCHEDULE,
          ...schedRaw,
        },
        enabled: raw.enabled !== false,
      };

      let trigger: Omit<BotTriggerModel, 'id' | 'botId' | 'lastStateHash'> | undefined;
      if (raw.trigger && typeof raw.trigger === 'object' && !Array.isArray(raw.trigger)) {
        const tRaw = raw.trigger as Record<string, unknown>;
        const tKind = typeof tRaw.kind === 'string' ? tRaw.kind.trim() : '';
        if (
          tKind === 'cron' ||
          tKind === 'interval' ||
          tKind === 'on_boot' ||
          tKind === 'quota_reset' ||
          tKind === 'falacy_board' ||
          tKind === 'shell_check' ||
          tKind === 'file_watch' ||
          tKind === 'smart_idle'
        ) {
          const cfgObj =
            tRaw.config && typeof tRaw.config === 'object' && !Array.isArray(tRaw.config)
              ? tRaw.config
              : {};
          trigger = {
            kind: tKind,
            label: typeof tRaw.label === 'string' && tRaw.label.trim() ? tRaw.label.trim() : tKind,
            configJson: typeof tRaw.configJson === 'string' ? tRaw.configJson : JSON.stringify(cfgObj),
            enabled: tRaw.enabled !== false,
          };
        }
      }

      return { bot, trigger };
    } catch {
      // ignore non-JSON fenced blocks
    }
  }
  return null;
}
