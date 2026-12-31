export namespace activity {
	
	export class Day {
	    date: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new Day(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.count = source["count"];
	    }
	}
	export class Project {
	    path: string;
	    name: string;
	    messages: number;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.messages = source["messages"];
	    }
	}
	export class Share {
	    driver: string;
	    model?: string;
	    messages: number;
	    tokens: number;
	
	    static createFrom(source: any = {}) {
	        return new Share(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.model = source["model"];
	        this.messages = source["messages"];
	        this.tokens = source["tokens"];
	    }
	}
	export class Totals {
	    messages: number;
	    sessions: number;
	    agents: number;
	    workingMs: number;
	    toolCalls: number;
	    tokens: number;
	
	    static createFrom(source: any = {}) {
	        return new Totals(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.messages = source["messages"];
	        this.sessions = source["sessions"];
	        this.agents = source["agents"];
	        this.workingMs = source["workingMs"];
	        this.toolCalls = source["toolCalls"];
	        this.tokens = source["tokens"];
	    }
	}
	export class Overview {
	    period: string;
	    project: string;
	    userName?: string;
	    activeProjects: number;
	    current: Totals;
	    previous: Totals;
	    days: Day[];
	    yearMessages: number;
	    activeDays: number;
	    currentStreak: number;
	    longestStreak: number;
	    busiestMonth: string;
	    busiestMonthMessages: number;
	    busiestWeekday: string;
	    busiestWeekdayMessages: number;
	    providers: Share[];
	    models: Share[];
	    projects: Project[];
	
	    static createFrom(source: any = {}) {
	        return new Overview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.period = source["period"];
	        this.project = source["project"];
	        this.userName = source["userName"];
	        this.activeProjects = source["activeProjects"];
	        this.current = this.convertValues(source["current"], Totals);
	        this.previous = this.convertValues(source["previous"], Totals);
	        this.days = this.convertValues(source["days"], Day);
	        this.yearMessages = source["yearMessages"];
	        this.activeDays = source["activeDays"];
	        this.currentStreak = source["currentStreak"];
	        this.longestStreak = source["longestStreak"];
	        this.busiestMonth = source["busiestMonth"];
	        this.busiestMonthMessages = source["busiestMonthMessages"];
	        this.busiestWeekday = source["busiestWeekday"];
	        this.busiestWeekdayMessages = source["busiestWeekdayMessages"];
	        this.providers = this.convertValues(source["providers"], Share);
	        this.models = this.convertValues(source["models"], Share);
	        this.projects = this.convertValues(source["projects"], Project);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	

}

export namespace attachments {
	
	export class Attachment {
	    id: string;
	    name: string;
	    path: string;
	    mime?: string;
	    size: number;
	    temporary?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Attachment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.mime = source["mime"];
	        this.size = source["size"];
	        this.temporary = source["temporary"];
	    }
	}

}

export namespace bots {
	
	export class AccountUsageEntry {
	    driver: string;
	    account: string;
	    runs7d: number;
	    tokens7d: number;
	    tokensTotal: number;
	
	    static createFrom(source: any = {}) {
	        return new AccountUsageEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.runs7d = source["runs7d"];
	        this.tokens7d = source["tokens7d"];
	        this.tokensTotal = source["tokensTotal"];
	    }
	}
	export class ApprovalRule {
	    botId: string;
	    kind: string;
	    command: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new ApprovalRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.botId = source["botId"];
	        this.kind = source["kind"];
	        this.command = source["command"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SchedulePolicy {
	    smartIdle: boolean;
	    onBoot: boolean;
	    onQuotaReset: boolean;
	    intervalMinutes: number;
	    quotaReservePct: number;
	    useItOrLoseItMins: number;
	    yieldToInteractive: boolean;
	    interactiveCooldownMins?: number;
	
	    static createFrom(source: any = {}) {
	        return new SchedulePolicy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.smartIdle = source["smartIdle"];
	        this.onBoot = source["onBoot"];
	        this.onQuotaReset = source["onQuotaReset"];
	        this.intervalMinutes = source["intervalMinutes"];
	        this.quotaReservePct = source["quotaReservePct"];
	        this.useItOrLoseItMins = source["useItOrLoseItMins"];
	        this.yieldToInteractive = source["yieldToInteractive"];
	        this.interactiveCooldownMins = source["interactiveCooldownMins"];
	    }
	}
	export class Bot {
	    id: string;
	    name: string;
	    role?: string;
	    description: string;
	    icon: string;
	    talkingStyle?: string;
	    systemPrompt: string;
	    kind: string;
	    cwd: string;
	    driver: string;
	    account: string;
	    accountIds?: string[];
	    model: string;
	    executorModel?: string;
	    fallbackDriver: string;
	    fallbackAccount: string;
	    fallbackModel: string;
	    fallbackInstructions: string;
	    subagentDriver?: string;
	    subagentModel?: string;
	    subagentAccounts?: string[];
	    sessionId: string;
	    sessionDriver: string;
	    sessionTokens: number;
	    compactionThreshold: number;
	    compactionSummary: string;
	    allowBrowser: boolean;
	    allowedSecrets: string[];
	    mcpServers: string[];
	    approvalMode: string;
	    controlWithoutAsking: boolean;
	    maxParallelTasks: number;
	    scopePaths: string[];
	    approvalRules?: ApprovalRule[];
	    schedule: SchedulePolicy;
	    maxTurnsPerRun: number;
	    maxRunsPerHour: number;
	    maxRunsPerDay: number;
	    maxConsecutiveFails: number;
	    consecutiveFails: number;
	    enabled: boolean;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Bot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.role = source["role"];
	        this.description = source["description"];
	        this.icon = source["icon"];
	        this.talkingStyle = source["talkingStyle"];
	        this.systemPrompt = source["systemPrompt"];
	        this.kind = source["kind"];
	        this.cwd = source["cwd"];
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.accountIds = source["accountIds"];
	        this.model = source["model"];
	        this.executorModel = source["executorModel"];
	        this.fallbackDriver = source["fallbackDriver"];
	        this.fallbackAccount = source["fallbackAccount"];
	        this.fallbackModel = source["fallbackModel"];
	        this.fallbackInstructions = source["fallbackInstructions"];
	        this.subagentDriver = source["subagentDriver"];
	        this.subagentModel = source["subagentModel"];
	        this.subagentAccounts = source["subagentAccounts"];
	        this.sessionId = source["sessionId"];
	        this.sessionDriver = source["sessionDriver"];
	        this.sessionTokens = source["sessionTokens"];
	        this.compactionThreshold = source["compactionThreshold"];
	        this.compactionSummary = source["compactionSummary"];
	        this.allowBrowser = source["allowBrowser"];
	        this.allowedSecrets = source["allowedSecrets"];
	        this.mcpServers = source["mcpServers"];
	        this.approvalMode = source["approvalMode"];
	        this.controlWithoutAsking = source["controlWithoutAsking"];
	        this.maxParallelTasks = source["maxParallelTasks"];
	        this.scopePaths = source["scopePaths"];
	        this.approvalRules = this.convertValues(source["approvalRules"], ApprovalRule);
	        this.schedule = this.convertValues(source["schedule"], SchedulePolicy);
	        this.maxTurnsPerRun = source["maxTurnsPerRun"];
	        this.maxRunsPerHour = source["maxRunsPerHour"];
	        this.maxRunsPerDay = source["maxRunsPerDay"];
	        this.maxConsecutiveFails = source["maxConsecutiveFails"];
	        this.consecutiveFails = source["consecutiveFails"];
	        this.enabled = source["enabled"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DelegationError {
	    code: string;
	    message: string;
	    retryable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DelegationError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.retryable = source["retryable"];
	    }
	}
	export class BotDelegation {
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
	    state: string;
	    resultSummary?: string;
	    error?: DelegationError;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    settledAt?: any;
	
	    static createFrom(source: any = {}) {
	        return new BotDelegation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.parentRunId = source["parentRunId"];
	        this.fromBotId = source["fromBotId"];
	        this.fromBotName = source["fromBotName"];
	        this.toBotId = source["toBotId"];
	        this.toBotName = source["toBotName"];
	        this.childRunId = source["childRunId"];
	        this.brief = source["brief"];
	        this.depth = source["depth"];
	        this.chain = source["chain"];
	        this.humanRooted = source["humanRooted"];
	        this.state = source["state"];
	        this.resultSummary = source["resultSummary"];
	        this.error = this.convertValues(source["error"], DelegationError);
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.settledAt = this.convertValues(source["settledAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotFileRef {
	    path: string;
	    mime?: string;
	    name?: string;
	
	    static createFrom(source: any = {}) {
	        return new BotFileRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.mime = source["mime"];
	        this.name = source["name"];
	    }
	}
	export class BotRoom {
	    id: string;
	    name: string;
	    description: string;
	    memberBotIds: string[];
	    responderMode?: string;
	    leadBotId?: string;
	    instructions?: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new BotRoom(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.memberBotIds = source["memberBotIds"];
	        this.responderMode = source["responderMode"];
	        this.leadBotId = source["leadBotId"];
	        this.instructions = source["instructions"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotRoomMessage {
	    id: string;
	    roomId: string;
	    senderKind: string;
	    senderId: string;
	    senderName: string;
	    text: string;
	    files?: BotFileRef[];
	    runId?: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new BotRoomMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.roomId = source["roomId"];
	        this.senderKind = source["senderKind"];
	        this.senderId = source["senderId"];
	        this.senderName = source["senderName"];
	        this.text = source["text"];
	        this.files = this.convertValues(source["files"], BotFileRef);
	        this.runId = source["runId"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotRun {
	    id: string;
	    botId: string;
	    roomId?: string;
	    parentRunId?: string;
	    mode?: string;
	    taskTitle?: string;
	    humanRooted?: boolean;
	    usedFallback?: boolean;
	    origin: string;
	    status: string;
	    outcome: string;
	    threadId: string;
	    worktreePath: string;
	    branchName: string;
	    sessionId?: string;
	    sessionDriver?: string;
	    sessionAccount?: string;
	    // Go type: time
	    resumeAt?: any;
	    promptSnapshot: string;
	    summary: string;
	    needsInputMsg: string;
	    artifacts: string[];
	    files?: BotFileRef[];
	    turnCount: number;
	    tokensUsed: number;
	    inputTokens?: number;
	    outputTokens?: number;
	    cacheReadTokens?: number;
	    contextTokens?: number;
	    modelUsed?: string;
	    errorText: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    startedAt?: any;
	    // Go type: time
	    finishedAt?: any;
	
	    static createFrom(source: any = {}) {
	        return new BotRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.botId = source["botId"];
	        this.roomId = source["roomId"];
	        this.parentRunId = source["parentRunId"];
	        this.mode = source["mode"];
	        this.taskTitle = source["taskTitle"];
	        this.humanRooted = source["humanRooted"];
	        this.usedFallback = source["usedFallback"];
	        this.origin = source["origin"];
	        this.status = source["status"];
	        this.outcome = source["outcome"];
	        this.threadId = source["threadId"];
	        this.worktreePath = source["worktreePath"];
	        this.branchName = source["branchName"];
	        this.sessionId = source["sessionId"];
	        this.sessionDriver = source["sessionDriver"];
	        this.sessionAccount = source["sessionAccount"];
	        this.resumeAt = this.convertValues(source["resumeAt"], null);
	        this.promptSnapshot = source["promptSnapshot"];
	        this.summary = source["summary"];
	        this.needsInputMsg = source["needsInputMsg"];
	        this.artifacts = source["artifacts"];
	        this.files = this.convertValues(source["files"], BotFileRef);
	        this.turnCount = source["turnCount"];
	        this.tokensUsed = source["tokensUsed"];
	        this.inputTokens = source["inputTokens"];
	        this.outputTokens = source["outputTokens"];
	        this.cacheReadTokens = source["cacheReadTokens"];
	        this.contextTokens = source["contextTokens"];
	        this.modelUsed = source["modelUsed"];
	        this.errorText = source["errorText"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.finishedAt = this.convertValues(source["finishedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotTrigger {
	    id: string;
	    botId: string;
	    kind: string;
	    label: string;
	    configJson: string;
	    lastStateHash: string;
	    // Go type: time
	    lastCheckedAt?: any;
	    // Go type: time
	    nextRunAt?: any;
	    enabled: boolean;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new BotTrigger(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.botId = source["botId"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.configJson = source["configJson"];
	        this.lastStateHash = source["lastStateHash"];
	        this.lastCheckedAt = this.convertValues(source["lastCheckedAt"], null);
	        this.nextRunAt = this.convertValues(source["nextRunAt"], null);
	        this.enabled = source["enabled"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotUsageEntry {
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
	    // Go type: time
	    lastRunAt?: any;
	
	    static createFrom(source: any = {}) {
	        return new BotUsageEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.botId = source["botId"];
	        this.botName = source["botName"];
	        this.botIcon = source["botIcon"];
	        this.runsToday = source["runsToday"];
	        this.runs7d = source["runs7d"];
	        this.runsTotal = source["runsTotal"];
	        this.tokensToday = source["tokensToday"];
	        this.tokens7d = source["tokens7d"];
	        this.tokensTotal = source["tokensTotal"];
	        this.inputTokens7d = source["inputTokens7d"];
	        this.cacheRead7d = source["cacheRead7d"];
	        this.inputTokensAll = source["inputTokensAll"];
	        this.cacheReadTotal = source["cacheReadTotal"];
	        this.lastRunAt = this.convertValues(source["lastRunAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotUsageSummary {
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
	
	    static createFrom(source: any = {}) {
	        return new BotUsageSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalTokensToday = source["totalTokensToday"];
	        this.totalTokens7d = source["totalTokens7d"];
	        this.totalTokensAll = source["totalTokensAll"];
	        this.totalInputTokens7d = source["totalInputTokens7d"];
	        this.totalCacheRead7d = source["totalCacheRead7d"];
	        this.totalInputTokensAll = source["totalInputTokensAll"];
	        this.totalCacheReadAll = source["totalCacheReadAll"];
	        this.totalRunsToday = source["totalRunsToday"];
	        this.totalRuns7d = source["totalRuns7d"];
	        this.totalRunsAll = source["totalRunsAll"];
	        this.bots = this.convertValues(source["bots"], BotUsageEntry);
	        this.accounts = this.convertValues(source["accounts"], AccountUsageEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BotWindowUsage {
	    botId: string;
	    botName: string;
	    botIcon: string;
	    runs: number;
	    activeRuns?: number;
	    tokens: number;
	    inputTokens?: number;
	    outputTokens?: number;
	    cacheReadTokens?: number;
	
	    static createFrom(source: any = {}) {
	        return new BotWindowUsage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.botId = source["botId"];
	        this.botName = source["botName"];
	        this.botIcon = source["botIcon"];
	        this.runs = source["runs"];
	        this.activeRuns = source["activeRuns"];
	        this.tokens = source["tokens"];
	        this.inputTokens = source["inputTokens"];
	        this.outputTokens = source["outputTokens"];
	        this.cacheReadTokens = source["cacheReadTokens"];
	    }
	}
	
	export class DiffFileStat {
	    path: string;
	    status: string;
	    additions: number;
	    deletions: number;
	
	    static createFrom(source: any = {}) {
	        return new DiffFileStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.status = source["status"];
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	    }
	}
	export class DigestRow {
	    botId: string;
	    botName: string;
	    botIcon: string;
	    enabled: boolean;
	    status: string;
	    lastDid: string;
	    needsYou: string;
	    // Go type: time
	    lastRunAt?: any;
	    activeRunId?: string;
	
	    static createFrom(source: any = {}) {
	        return new DigestRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.botId = source["botId"];
	        this.botName = source["botName"];
	        this.botIcon = source["botIcon"];
	        this.enabled = source["enabled"];
	        this.status = source["status"];
	        this.lastDid = source["lastDid"];
	        this.needsYou = source["needsYou"];
	        this.lastRunAt = this.convertValues(source["lastRunAt"], null);
	        this.activeRunId = source["activeRunId"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class QuotaResumeItem {
	    id: string;
	    targetKind: string;
	    targetId: string;
	    driver: string;
	    account: string;
	    // Go type: time
	    resumeAt: any;
	    prompt: string;
	    status: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new QuotaResumeItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.targetKind = source["targetKind"];
	        this.targetId = source["targetId"];
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.resumeAt = this.convertValues(source["resumeAt"], null);
	        this.prompt = source["prompt"];
	        this.status = source["status"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Overview {
	    globalPaused: boolean;
	    bots: Bot[];
	    digest: DigestRow[];
	    quotaQueue: QuotaResumeItem[];
	    rooms: BotRoom[];
	
	    static createFrom(source: any = {}) {
	        return new Overview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.globalPaused = source["globalPaused"];
	        this.bots = this.convertValues(source["bots"], Bot);
	        this.digest = this.convertValues(source["digest"], DigestRow);
	        this.quotaQueue = this.convertValues(source["quotaQueue"], QuotaResumeItem);
	        this.rooms = this.convertValues(source["rooms"], BotRoom);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ParkedInput {
	    runId: string;
	    botId: string;
	    threadId: string;
	    requestId: string;
	    kind: string;
	    title: string;
	    detail?: string;
	    toolName?: string;
	    command?: string;
	    ruleEligible?: boolean;
	    options?: string[];
	    at: number;
	
	    static createFrom(source: any = {}) {
	        return new ParkedInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runId = source["runId"];
	        this.botId = source["botId"];
	        this.threadId = source["threadId"];
	        this.requestId = source["requestId"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.toolName = source["toolName"];
	        this.command = source["command"];
	        this.ruleEligible = source["ruleEligible"];
	        this.options = source["options"];
	        this.at = source["at"];
	    }
	}
	
	export class RunEvent {
	    runId: string;
	    botId: string;
	    roomId?: string;
	    kind: string;
	    text?: string;
	    toolName?: string;
	    toolTarget?: string;
	    toolStatus?: string;
	    segment?: number;
	    delegationId?: string;
	    childRunId?: string;
	    delta?: boolean;
	    at: number;
	
	    static createFrom(source: any = {}) {
	        return new RunEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runId = source["runId"];
	        this.botId = source["botId"];
	        this.roomId = source["roomId"];
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.toolName = source["toolName"];
	        this.toolTarget = source["toolTarget"];
	        this.toolStatus = source["toolStatus"];
	        this.segment = source["segment"];
	        this.delegationId = source["delegationId"];
	        this.childRunId = source["childRunId"];
	        this.delta = source["delta"];
	        this.at = source["at"];
	    }
	}
	
	export class WorktreeDiff {
	    worktreePath: string;
	    branchName: string;
	    files: DiffFileStat[];
	    totalAdditions: number;
	    totalDeletions: number;
	    hasChanges: boolean;
	    patch: string;
	
	    static createFrom(source: any = {}) {
	        return new WorktreeDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.worktreePath = source["worktreePath"];
	        this.branchName = source["branchName"];
	        this.files = this.convertValues(source["files"], DiffFileStat);
	        this.totalAdditions = source["totalAdditions"];
	        this.totalDeletions = source["totalDeletions"];
	        this.hasChanges = source["hasChanges"];
	        this.patch = source["patch"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace botsmcp {
	
	export class EndpointInfo {
	    url: string;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new EndpointInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.token = source["token"];
	    }
	}

}

export namespace browser {
	
	export class InspectedElement {
	    tag: string;
	    id?: string;
	    className?: string;
	    label: string;
	    selector: string;
	    text?: string;
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new InspectedElement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tag = source["tag"];
	        this.id = source["id"];
	        this.className = source["className"];
	        this.label = source["label"];
	        this.selector = source["selector"];
	        this.text = source["text"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class NativeRect {
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	    r: number;
	
	    static createFrom(source: any = {}) {
	        return new NativeRect(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	        this.r = source["r"];
	    }
	}
	export class SessionInfo {
	    id: string;
	    threadId: string;
	    url: string;
	    title: string;
	    favicon?: string;
	    cursor?: string;
	    loading: boolean;
	    canGoBack: boolean;
	    canGoForward: boolean;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new SessionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.threadId = source["threadId"];
	        this.url = source["url"];
	        this.title = source["title"];
	        this.favicon = source["favicon"];
	        this.cursor = source["cursor"];
	        this.loading = source["loading"];
	        this.canGoBack = source["canGoBack"];
	        this.canGoForward = source["canGoForward"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class UserMark {
	    kind: string;
	    x: number;
	    y: number;
	    w?: number;
	    h?: number;
	    label?: string;
	    index: number;
	    at: number;
	
	    static createFrom(source: any = {}) {
	        return new UserMark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	        this.label = source["label"];
	        this.index = source["index"];
	        this.at = source["at"];
	    }
	}

}

export namespace claudeimport {
	
	export class ExternalSession {
	    id: string;
	    title: string;
	    cwd: string;
	    model?: string;
	    preview?: string;
	    filePath: string;
	    messageCount: number;
	    startedAt: number;
	    updatedAt: number;
	    agentRun: boolean;
	    entrypoint?: string;
	    provider?: string;
	
	    static createFrom(source: any = {}) {
	        return new ExternalSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.cwd = source["cwd"];
	        this.model = source["model"];
	        this.preview = source["preview"];
	        this.filePath = source["filePath"];
	        this.messageCount = source["messageCount"];
	        this.startedAt = source["startedAt"];
	        this.updatedAt = source["updatedAt"];
	        this.agentRun = source["agentRun"];
	        this.entrypoint = source["entrypoint"];
	        this.provider = source["provider"];
	    }
	}
	export class Page {
	    sessions: ExternalSession[];
	    next: number;
	
	    static createFrom(source: any = {}) {
	        return new Page(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessions = this.convertValues(source["sessions"], ExternalSession);
	        this.next = source["next"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace cliupdate {
	
	export class UpdateResult {
	    driver: string;
	    updated: boolean;
	    installed: string;
	    latest: string;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.updated = source["updated"];
	        this.installed = source["installed"];
	        this.latest = source["latest"];
	        this.output = source["output"];
	    }
	}

}

export namespace devserver {
	
	export class Snapshot {
	    id: string;
	    label: string;
	    command: string;
	    cwd: string;
	    pid: number;
	    port?: number;
	    url?: string;
	    status: string;
	    exitCode?: number;
	    ownerThreadId?: string;
	    startedAt: number;
	    managed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.command = source["command"];
	        this.cwd = source["cwd"];
	        this.pid = source["pid"];
	        this.port = source["port"];
	        this.url = source["url"];
	        this.status = source["status"];
	        this.exitCode = source["exitCode"];
	        this.ownerThreadId = source["ownerThreadId"];
	        this.startedAt = source["startedAt"];
	        this.managed = source["managed"];
	    }
	}
	export class Spec {
	    label?: string;
	    command: string;
	    args?: string[];
	    cwd: string;
	    env?: Record<string, string>;
	    ownerThreadId?: string;
	
	    static createFrom(source: any = {}) {
	        return new Spec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.cwd = source["cwd"];
	        this.env = source["env"];
	        this.ownerThreadId = source["ownerThreadId"];
	    }
	}

}

export namespace domain {
	
	export class OptionChoice {
	    id: string;
	    label: string;
	    default?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OptionChoice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.default = source["default"];
	    }
	}
	export class OptionDescriptor {
	    id: string;
	    label: string;
	    type: string;
	    choices?: OptionChoice[];
	    default?: any;
	
	    static createFrom(source: any = {}) {
	        return new OptionDescriptor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.type = source["type"];
	        this.choices = this.convertValues(source["choices"], OptionChoice);
	        this.default = source["default"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Model {
	    id: string;
	    displayName: string;
	    default?: boolean;
	    options?: OptionDescriptor[];
	
	    static createFrom(source: any = {}) {
	        return new Model(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.displayName = source["displayName"];
	        this.default = source["default"];
	        this.options = this.convertValues(source["options"], OptionDescriptor);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Account {
	    id: string;
	    name: string;
	    configDir?: string;
	    authMode?: string;
	    models?: Model[];
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.configDir = source["configDir"];
	        this.authMode = source["authMode"];
	        this.models = this.convertValues(source["models"], Model);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AccountModelDefault {
	    model?: string;
	    options?: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new AccountModelDefault(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.options = source["options"];
	    }
	}
	export class ApprovalOption {
	    id: string;
	    name: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new ApprovalOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	    }
	}
	export class FileDiff {
	    path: string;
	    oldText?: string;
	    newText?: string;
	
	    static createFrom(source: any = {}) {
	        return new FileDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldText = source["oldText"];
	        this.newText = source["newText"];
	    }
	}
	export class ToolCall {
	    id: string;
	    name: string;
	    kind?: string;
	    category?: string;
	    target?: string;
	    summary?: string;
	    status: string;
	    input?: Record<string, any>;
	    output?: string;
	    diffs?: FileDiff[];
	    durationMs?: number;
	    toolCount?: number;
	    tokens?: number;
	    async?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ToolCall(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.category = source["category"];
	        this.target = source["target"];
	        this.summary = source["summary"];
	        this.status = source["status"];
	        this.input = source["input"];
	        this.output = source["output"];
	        this.diffs = this.convertValues(source["diffs"], FileDiff);
	        this.durationMs = source["durationMs"];
	        this.toolCount = source["toolCount"];
	        this.tokens = source["tokens"];
	        this.async = source["async"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ApprovalRequest {
	    requestId: string;
	    title: string;
	    detail?: string;
	    tool?: ToolCall;
	    options?: ApprovalOption[];
	
	    static createFrom(source: any = {}) {
	        return new ApprovalRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.tool = this.convertValues(source["tool"], ToolCall);
	        this.options = this.convertValues(source["options"], ApprovalOption);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BranchInfo {
	    name: string;
	    current: boolean;
	    remote: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BranchInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.current = source["current"];
	        this.remote = source["remote"];
	    }
	}
	export class Commit {
	    sha: string;
	    short: string;
	    subject: string;
	    author: string;
	    at: number;
	    onBase: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Commit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sha = source["sha"];
	        this.short = source["short"];
	        this.subject = source["subject"];
	        this.author = source["author"];
	        this.at = source["at"];
	        this.onBase = source["onBase"];
	    }
	}
	export class DiffLine {
	    kind: string;
	    old?: number;
	    new?: number;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new DiffLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.old = source["old"];
	        this.new = source["new"];
	        this.content = source["content"];
	    }
	}
	export class DiffHunk {
	    header: string;
	    lines: DiffLine[];
	
	    static createFrom(source: any = {}) {
	        return new DiffHunk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.header = source["header"];
	        this.lines = this.convertValues(source["lines"], DiffLine);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DiffFile {
	    path: string;
	    oldPath?: string;
	    hunks: DiffHunk[];
	    insertions: number;
	    deletions: number;
	    binary: boolean;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiffFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	        this.hunks = this.convertValues(source["hunks"], DiffHunk);
	        this.insertions = source["insertions"];
	        this.deletions = source["deletions"];
	        this.binary = source["binary"];
	        this.truncated = source["truncated"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class FileChange {
	    path: string;
	    oldPath?: string;
	    status: string;
	    staged: boolean;
	    insertions: number;
	    deletions: number;
	    binary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	        this.status = source["status"];
	        this.staged = source["staged"];
	        this.insertions = source["insertions"];
	        this.deletions = source["deletions"];
	        this.binary = source["binary"];
	    }
	}
	
	export class FileRef {
	    path: string;
	    mime?: string;
	
	    static createFrom(source: any = {}) {
	        return new FileRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.mime = source["mime"];
	    }
	}
	export class FileStat {
	    path: string;
	    insertions: number;
	    deletions: number;
	    binary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.insertions = source["insertions"];
	        this.deletions = source["deletions"];
	        this.binary = source["binary"];
	    }
	}
	export class MCPConfig {
	
	
	    static createFrom(source: any = {}) {
	        return new MCPConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	
	    }
	}
	
	
	
	export class PlanEntry {
	    content: string;
	    status: string;
	    priority?: string;
	
	    static createFrom(source: any = {}) {
	        return new PlanEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.status = source["status"];
	        this.priority = source["priority"];
	    }
	}
	export class ProviderSettings {
	    binaryPath?: string;
	    launchArgs?: string;
	    env?: Record<string, string>;
	    serverUrl?: string;
	    apiEndpoint?: string;
	    model?: string;
	    options?: Record<string, any>;
	    accountDefaults?: Record<string, AccountModelDefault>;
	    printTimeout?: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProviderSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.binaryPath = source["binaryPath"];
	        this.launchArgs = source["launchArgs"];
	        this.env = source["env"];
	        this.serverUrl = source["serverUrl"];
	        this.apiEndpoint = source["apiEndpoint"];
	        this.model = source["model"];
	        this.options = source["options"];
	        this.accountDefaults = this.convertValues(source["accountDefaults"], AccountModelDefault, true);
	        this.printTimeout = source["printTimeout"];
	        this.enabled = source["enabled"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProviderUpdate {
	    installed: string;
	    latest: string;
	    available: boolean;
	    checkedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new ProviderUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.latest = source["latest"];
	        this.available = source["available"];
	        this.checkedAt = source["checkedAt"];
	    }
	}
	export class ProviderSnapshot {
	    instanceId: string;
	    driver: string;
	    displayName: string;
	    availability: string;
	    version?: string;
	    commandPath?: string;
	    message?: string;
	    models?: Model[];
	    checkedAt: number;
	    settings: ProviderSettings;
	    accounts?: Account[];
	    update?: ProviderUpdate;
	
	    static createFrom(source: any = {}) {
	        return new ProviderSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.instanceId = source["instanceId"];
	        this.driver = source["driver"];
	        this.displayName = source["displayName"];
	        this.availability = source["availability"];
	        this.version = source["version"];
	        this.commandPath = source["commandPath"];
	        this.message = source["message"];
	        this.models = this.convertValues(source["models"], Model);
	        this.checkedAt = source["checkedAt"];
	        this.settings = this.convertValues(source["settings"], ProviderSettings);
	        this.accounts = this.convertValues(source["accounts"], Account);
	        this.update = this.convertValues(source["update"], ProviderUpdate);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class QuestionItem {
	    question: string;
	    options?: string[];
	    isMultiSelect?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new QuestionItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.question = source["question"];
	        this.options = source["options"];
	        this.isMultiSelect = source["isMultiSelect"];
	    }
	}
	export class QuestionRequest {
	    requestId: string;
	    questions: QuestionItem[];
	
	    static createFrom(source: any = {}) {
	        return new QuestionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.questions = this.convertValues(source["questions"], QuestionItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RateLimit {
	    window: string;
	    status?: string;
	    usedPercent?: number;
	    resetsAt?: number;
	
	    static createFrom(source: any = {}) {
	        return new RateLimit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.window = source["window"];
	        this.status = source["status"];
	        this.usedPercent = source["usedPercent"];
	        this.resetsAt = source["resetsAt"];
	    }
	}
	export class Usage {
	    inputTokens?: number;
	    outputTokens?: number;
	    cacheReadTokens?: number;
	    cacheWriteTokens?: number;
	    contextWindow?: number;
	    contextTokens?: number;
	    costUsd?: number;
	
	    static createFrom(source: any = {}) {
	        return new Usage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputTokens = source["inputTokens"];
	        this.outputTokens = source["outputTokens"];
	        this.cacheReadTokens = source["cacheReadTokens"];
	        this.cacheWriteTokens = source["cacheWriteTokens"];
	        this.contextWindow = source["contextWindow"];
	        this.contextTokens = source["contextTokens"];
	        this.costUsd = source["costUsd"];
	    }
	}
	export class SecretRequest {
	    requestId: string;
	    name: string;
	    description?: string;
	    placeholder?: string;
	    envVar?: string;
	    status?: string;
	
	    static createFrom(source: any = {}) {
	        return new SecretRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.placeholder = source["placeholder"];
	        this.envVar = source["envVar"];
	        this.status = source["status"];
	    }
	}
	export class RuntimeEvent {
	    kind: string;
	    threadId: string;
	    turnId?: string;
	    instanceId?: string;
	    driver?: string;
	    model?: string;
	    account?: string;
	    seq: number;
	    itemId?: string;
	    parentToolId?: string;
	    at: number;
	    text?: string;
	    delta?: boolean;
	    icon?: string;
	    files?: FileRef[];
	    tool?: ToolCall;
	    plan?: PlanEntry[];
	    approval?: ApprovalRequest;
	    question?: QuestionRequest;
	    secret?: SecretRequest;
	    usage?: Usage;
	    rateLimits?: RateLimit[];
	    stopReason?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new RuntimeEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.threadId = source["threadId"];
	        this.turnId = source["turnId"];
	        this.instanceId = source["instanceId"];
	        this.driver = source["driver"];
	        this.model = source["model"];
	        this.account = source["account"];
	        this.seq = source["seq"];
	        this.itemId = source["itemId"];
	        this.parentToolId = source["parentToolId"];
	        this.at = source["at"];
	        this.text = source["text"];
	        this.delta = source["delta"];
	        this.icon = source["icon"];
	        this.files = this.convertValues(source["files"], FileRef);
	        this.tool = this.convertValues(source["tool"], ToolCall);
	        this.plan = this.convertValues(source["plan"], PlanEntry);
	        this.approval = this.convertValues(source["approval"], ApprovalRequest);
	        this.question = this.convertValues(source["question"], QuestionRequest);
	        this.secret = this.convertValues(source["secret"], SecretRequest);
	        this.usage = this.convertValues(source["usage"], Usage);
	        this.rateLimits = this.convertValues(source["rateLimits"], RateLimit);
	        this.stopReason = source["stopReason"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SendTurnInput {
	    threadId: string;
	    turnId: string;
	    text: string;
	    files?: FileRef[];
	
	    static createFrom(source: any = {}) {
	        return new SendTurnInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.turnId = source["turnId"];
	        this.text = source["text"];
	        this.files = this.convertValues(source["files"], FileRef);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Session {
	    threadId: string;
	    instanceId: string;
	    driver: string;
	    account?: string;
	    providerSessionId?: string;
	    cwd: string;
	    model?: string;
	    startedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.instanceId = source["instanceId"];
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.providerSessionId = source["providerSessionId"];
	        this.cwd = source["cwd"];
	        this.model = source["model"];
	        this.startedAt = source["startedAt"];
	    }
	}
	export class SessionRecord {
	    id: string;
	    workspaceId?: string;
	    title: string;
	    customName?: string;
	    projectPath: string;
	    branch?: string;
	    driver: string;
	    model: string;
	    cliSessionId?: string;
	    status: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new SessionRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.workspaceId = source["workspaceId"];
	        this.title = source["title"];
	        this.customName = source["customName"];
	        this.projectPath = source["projectPath"];
	        this.branch = source["branch"];
	        this.driver = source["driver"];
	        this.model = source["model"];
	        this.cliSessionId = source["cliSessionId"];
	        this.status = source["status"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SkillRef {
	    name: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new SkillRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	    }
	}
	export class SkillPolicy {
	    mode: string;
	    skills?: SkillRef[];
	    denied?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SkillPolicy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.skills = this.convertValues(source["skills"], SkillRef);
	        this.denied = source["denied"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SessionStartInput {
	    threadId: string;
	    instanceId: string;
	    account?: string;
	    cwd: string;
	    model?: string;
	    permissionMode?: string;
	    resume?: string;
	    fork?: boolean;
	    options?: Record<string, any>;
	    planOnly?: boolean;
	    skills?: SkillPolicy;
	    isSubagent?: boolean;
	    lowPriority?: boolean;
	    skipDefaultCustomizations?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SessionStartInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.instanceId = source["instanceId"];
	        this.account = source["account"];
	        this.cwd = source["cwd"];
	        this.model = source["model"];
	        this.permissionMode = source["permissionMode"];
	        this.resume = source["resume"];
	        this.fork = source["fork"];
	        this.options = source["options"];
	        this.planOnly = source["planOnly"];
	        this.skills = this.convertValues(source["skills"], SkillPolicy);
	        this.isSubagent = source["isSubagent"];
	        this.lowPriority = source["lowPriority"];
	        this.skipDefaultCustomizations = source["skipDefaultCustomizations"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Worktree {
	    path: string;
	    branch: string;
	    baseBranch: string;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Worktree(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.branch = source["branch"];
	        this.baseBranch = source["baseBranch"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class Task {
	    id: string;
	    workspaceId: string;
	    threadId: string;
	    title: string;
	    prompt: string;
	    driver: string;
	    drivers?: string[];
	    account?: string;
	    model?: string;
	    models?: string[];
	    options?: Record<string, any>;
	    state: string;
	    permission?: string;
	    archived?: boolean;
	    titleSource?: string;
	    titleTurn?: number;
	    userTurns?: number;
	    worktree?: Worktree;
	    cwd?: string;
	    summary?: string;
	    createdAt: number;
	    updatedAt: number;
	    subagent?: boolean;
	    parentThreadId?: string;
	    hidden?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.workspaceId = source["workspaceId"];
	        this.threadId = source["threadId"];
	        this.title = source["title"];
	        this.prompt = source["prompt"];
	        this.driver = source["driver"];
	        this.drivers = source["drivers"];
	        this.account = source["account"];
	        this.model = source["model"];
	        this.models = source["models"];
	        this.options = source["options"];
	        this.state = source["state"];
	        this.permission = source["permission"];
	        this.archived = source["archived"];
	        this.titleSource = source["titleSource"];
	        this.titleTurn = source["titleTurn"];
	        this.userTurns = source["userTurns"];
	        this.worktree = this.convertValues(source["worktree"], Worktree);
	        this.cwd = source["cwd"];
	        this.summary = source["summary"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.subagent = source["subagent"];
	        this.parentThreadId = source["parentThreadId"];
	        this.hidden = source["hidden"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TaskHandoff {
	    taskId: string;
	    branch: string;
	    filesChanged: number;
	    insertions: number;
	    deletions: number;
	    commits: number;
	    conflicts?: string[];
	    cleanMerge: boolean;
	    summary?: string;
	
	    static createFrom(source: any = {}) {
	        return new TaskHandoff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.taskId = source["taskId"];
	        this.branch = source["branch"];
	        this.filesChanged = source["filesChanged"];
	        this.insertions = source["insertions"];
	        this.deletions = source["deletions"];
	        this.commits = source["commits"];
	        this.conflicts = source["conflicts"];
	        this.cleanMerge = source["cleanMerge"];
	        this.summary = source["summary"];
	    }
	}
	export class TaskRecord {
	    id: number;
	    sessionId?: string;
	    content: string;
	    status: string;
	    priority: string;
	    orderIndex: number;
	    source: string;
	    // Go type: time
	    scheduledAt?: any;
	    // Go type: time
	    startedAt?: any;
	    // Go type: time
	    completedAt?: any;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new TaskRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sessionId = source["sessionId"];
	        this.content = source["content"];
	        this.status = source["status"];
	        this.priority = source["priority"];
	        this.orderIndex = source["orderIndex"];
	        this.source = source["source"];
	        this.scheduledAt = this.convertValues(source["scheduledAt"], null);
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.completedAt = this.convertValues(source["completedAt"], null);
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Workspace {
	    id: string;
	    title: string;
	    prompt: string;
	    cwd: string;
	    createdAt: number;
	    updatedAt: number;
	    archived?: boolean;
	    importedFrom?: string;
	    importedSession?: string;
	    subagent?: boolean;
	    parentThreadId?: string;
	    hidden?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Workspace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.prompt = source["prompt"];
	        this.cwd = source["cwd"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.archived = source["archived"];
	        this.importedFrom = source["importedFrom"];
	        this.importedSession = source["importedSession"];
	        this.subagent = source["subagent"];
	        this.parentThreadId = source["parentThreadId"];
	        this.hidden = source["hidden"];
	    }
	}
	
	export class WorktreeChanges {
	    threadId?: string;
	    title: string;
	    path: string;
	    branch: string;
	    base?: string;
	    isMain: boolean;
	    orphaned: boolean;
	    files: FileChange[];
	    commits: Commit[];
	    ahead: number;
	    upstream?: string;
	    unpushed: number;
	    unpulled: number;
	    branchBase?: string;
	    branchFiles: FileStat[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new WorktreeChanges(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.title = source["title"];
	        this.path = source["path"];
	        this.branch = source["branch"];
	        this.base = source["base"];
	        this.isMain = source["isMain"];
	        this.orphaned = source["orphaned"];
	        this.files = this.convertValues(source["files"], FileChange);
	        this.commits = this.convertValues(source["commits"], Commit);
	        this.ahead = source["ahead"];
	        this.upstream = source["upstream"];
	        this.unpushed = source["unpushed"];
	        this.unpulled = source["unpulled"];
	        this.branchBase = source["branchBase"];
	        this.branchFiles = this.convertValues(source["branchFiles"], FileStat);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace files {
	
	export class Content {
	    path: string;
	    size: number;
	    binary: boolean;
	    text?: string;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Content(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.binary = source["binary"];
	        this.text = source["text"];
	        this.truncated = source["truncated"];
	    }
	}
	export class Entry {
	    name: string;
	    path: string;
	    dir: boolean;
	    size?: number;
	    symlink?: boolean;
	    ignored?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.symlink = source["symlink"];
	        this.ignored = source["ignored"];
	    }
	}
	export class TreeStatus {
	    isGit: boolean;
	    repoRoot?: string;
	    prefix?: string;
	    files: Record<string, string>;
	    staged?: Record<string, boolean>;
	    dirs: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new TreeStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.isGit = source["isGit"];
	        this.repoRoot = source["repoRoot"];
	        this.prefix = source["prefix"];
	        this.files = source["files"];
	        this.staged = source["staged"];
	        this.dirs = source["dirs"];
	    }
	}

}

export namespace history {
	
	export class Meta {
	    workspace: domain.Workspace;
	    tasks: domain.Task[];
	    coordinatorThreadId?: string;
	    resume?: Record<string, string>;
	    version: number;
	
	    static createFrom(source: any = {}) {
	        return new Meta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.workspace = this.convertValues(source["workspace"], domain.Workspace);
	        this.tasks = this.convertValues(source["tasks"], domain.Task);
	        this.coordinatorThreadId = source["coordinatorThreadId"];
	        this.resume = source["resume"];
	        this.version = source["version"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Session {
	    meta: Meta;
	    transcripts: Record<string, Array<domain.RuntimeEvent>>;
	    truncated?: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.meta = this.convertValues(source["meta"], Meta);
	        this.transcripts = this.convertValues(source["transcripts"], Array<domain.RuntimeEvent>, true);
	        this.truncated = source["truncated"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace instructions {
	
	export class File {
	    id: string;
	    group: string;
	    label: string;
	    path?: string;
	    account?: string;
	    exists: boolean;
	    content?: string;
	    size: number;
	    modified?: number;
	    note?: string;
	    warning?: boolean;
	    truncated?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new File(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.group = source["group"];
	        this.label = source["label"];
	        this.path = source["path"];
	        this.account = source["account"];
	        this.exists = source["exists"];
	        this.content = source["content"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	        this.note = source["note"];
	        this.warning = source["warning"];
	        this.truncated = source["truncated"];
	    }
	}
	export class Source {
	    driver: string;
	    name: string;
	    files: File[];
	
	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.name = source["name"];
	        this.files = this.convertValues(source["files"], File);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class AccountAdded {
	    account: domain.Account;
	    copied?: string[];
	    warning?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountAdded(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account = this.convertValues(source["account"], domain.Account);
	        this.copied = source["copied"];
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActiveWorkStatus {
	    hasActive: boolean;
	    activeBots: number;
	    activeAgents: number;
	    activeOps: number;
	    summary?: string;
	
	    static createFrom(source: any = {}) {
	        return new ActiveWorkStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasActive = source["hasActive"];
	        this.activeBots = source["activeBots"];
	        this.activeAgents = source["activeAgents"];
	        this.activeOps = source["activeOps"];
	        this.summary = source["summary"];
	    }
	}
	export class AppUpdateRequestResult {
	    state: string;
	    version?: string;
	    activeWork?: ActiveWorkStatus;
	
	    static createFrom(source: any = {}) {
	        return new AppUpdateRequestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.version = source["version"];
	        this.activeWork = this.convertValues(source["activeWork"], ActiveWorkStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ArtifactEndpointInfo {
	    baseUrl: string;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new ArtifactEndpointInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baseUrl = source["baseUrl"];
	        this.token = source["token"];
	    }
	}
	export class ArtifactInfo {
	    kind: string;
	    absPath: string;
	    fileName: string;
	    ext: string;
	    size: number;
	    mimeType: string;
	    language?: string;
	    mediaUrl: string;
	    content?: string;
	
	    static createFrom(source: any = {}) {
	        return new ArtifactInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.absPath = source["absPath"];
	        this.fileName = source["fileName"];
	        this.ext = source["ext"];
	        this.size = source["size"];
	        this.mimeType = source["mimeType"];
	        this.language = source["language"];
	        this.mediaUrl = source["mediaUrl"];
	        this.content = source["content"];
	    }
	}
	export class BackgroundSettings {
	    startMode: string;
	    keepRunningOnClose: boolean;
	    supported: boolean;
	    exePath: string;
	
	    static createFrom(source: any = {}) {
	        return new BackgroundSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startMode = source["startMode"];
	        this.keepRunningOnClose = source["keepRunningOnClose"];
	        this.supported = source["supported"];
	        this.exePath = source["exePath"];
	    }
	}
	export class BotSetupTurnResult {
	    setupId: string;
	    reply: string;
	
	    static createFrom(source: any = {}) {
	        return new BotSetupTurnResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.setupId = source["setupId"];
	        this.reply = source["reply"];
	    }
	}
	export class BrowserEndpointInfo {
	    wsUrl: string;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new BrowserEndpointInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.wsUrl = source["wsUrl"];
	        this.token = source["token"];
	    }
	}
	export class ChatDefaults {
	    global: projects.Defaults;
	    project?: projects.Project;
	    resolved: projects.Resolved;
	
	    static createFrom(source: any = {}) {
	        return new ChatDefaults(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.global = this.convertValues(source["global"], projects.Defaults);
	        this.project = this.convertValues(source["project"], projects.Project);
	        this.resolved = this.convertValues(source["resolved"], projects.Resolved);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConnectAppInput {
	    name: string;
	    transport: string;
	    url?: string;
	    command?: string;
	    args?: string[];
	    env?: Record<string, string>;
	    headers?: Record<string, string>;
	    targets?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ConnectAppInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.transport = source["transport"];
	        this.url = source["url"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.env = source["env"];
	        this.headers = source["headers"];
	        this.targets = source["targets"];
	    }
	}
	export class ConnectAppResult {
	    name: string;
	    updatedTargets: string[];
	    errors?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ConnectAppResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.updatedTargets = source["updatedTargets"];
	        this.errors = source["errors"];
	    }
	}
	export class InstalledMCPServer {
	    id: string;
	    name: string;
	    source: string;
	    sourcePath: string;
	    transport: string;
	    command?: string;
	    args?: string[];
	    url?: string;
	    envKeys?: string[];
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new InstalledMCPServer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.sourcePath = source["sourcePath"];
	        this.transport = source["transport"];
	        this.command = source["command"];
	        this.args = source["args"];
	        this.url = source["url"];
	        this.envKeys = source["envKeys"];
	        this.enabled = source["enabled"];
	    }
	}
	export class CustomWallpaper {
	    id: string;
	    label: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomWallpaper(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.url = source["url"];
	    }
	}
	export class PickedFontFile {
	    name: string;
	    dataBase64: string;
	
	    static createFrom(source: any = {}) {
	        return new PickedFontFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dataBase64 = source["dataBase64"];
	    }
	}
	export class TerminalEndpointInfo {
	    wsUrl: string;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new TerminalEndpointInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.wsUrl = source["wsUrl"];
	        this.token = source["token"];
	    }
	}
	export class WallpaperConfig {
	    custom: CustomWallpaper[];
	    selectedId: string;
	    dim: number;
	    hasDim: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WallpaperConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.custom = this.convertValues(source["custom"], CustomWallpaper);
	        this.selectedId = source["selectedId"];
	        this.dim = source["dim"];
	        this.hasDim = source["hasDim"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace presence {
	
	export class Slot {
	    weekday: number;
	    hour: number;
	    samples: number;
	    pcOnlineEma: number;
	    userActiveEma: number;
	    interactiveAgentEma: number;
	    botAgentEma: number;
	    idleOpportunity: number;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Slot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.weekday = source["weekday"];
	        this.hour = source["hour"];
	        this.samples = source["samples"];
	        this.pcOnlineEma = source["pcOnlineEma"];
	        this.userActiveEma = source["userActiveEma"];
	        this.interactiveAgentEma = source["interactiveAgentEma"];
	        this.botAgentEma = source["botAgentEma"];
	        this.idleOpportunity = source["idleOpportunity"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Status {
	    enabled: boolean;
	    totalSamples: number;
	    populatedSlots: number;
	    currentScore: number;
	    bestWindows: Slot[];
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.totalSamples = source["totalSamples"];
	        this.populatedSlots = source["populatedSlots"];
	        this.currentScore = source["currentScore"];
	        this.bestWindows = this.convertValues(source["bestWindows"], Slot);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace projects {
	
	export class Defaults {
	    driver?: string;
	    accounts?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Defaults(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.accounts = source["accounts"];
	    }
	}
	export class Project {
	    id: string;
	    name: string;
	    path: string;
	    isGit: boolean;
	    addedAt: number;
	    usedAt?: number;
	    order?: number;
	    missing?: boolean;
	    accounts?: Record<string, string>;
	    driver?: string;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isGit = source["isGit"];
	        this.addedAt = source["addedAt"];
	        this.usedAt = source["usedAt"];
	        this.order = source["order"];
	        this.missing = source["missing"];
	        this.accounts = source["accounts"];
	        this.driver = source["driver"];
	    }
	}
	export class Resolved {
	    projectId?: string;
	    projectPath?: string;
	    driver?: string;
	    driverSource?: string;
	    accounts: Record<string, string>;
	    accountSources: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Resolved(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.projectPath = source["projectPath"];
	        this.driver = source["driver"];
	        this.driverSource = source["driverSource"];
	        this.accounts = source["accounts"];
	        this.accountSources = source["accountSources"];
	    }
	}

}

export namespace provider {
	
	export class AccountStatus {
	    signedIn: boolean;
	    known: boolean;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.signedIn = source["signedIn"];
	        this.known = source["known"];
	        this.detail = source["detail"];
	    }
	}

}

export namespace remote {
	
	export class RemoteInfo {
	    enabled: boolean;
	    port: number;
	    token: string;
	    pin: string;
	    localUrl?: string;
	    tailscaleUrl?: string;
	    publicUrl?: string;
	    bestUrl: string;
	    qrCodeSvg: string;
	    activeClients: number;
	    hostname: string;
	    lanIps?: string[];
	    connecting: boolean;
	    downloading: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new RemoteInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.port = source["port"];
	        this.token = source["token"];
	        this.pin = source["pin"];
	        this.localUrl = source["localUrl"];
	        this.tailscaleUrl = source["tailscaleUrl"];
	        this.publicUrl = source["publicUrl"];
	        this.bestUrl = source["bestUrl"];
	        this.qrCodeSvg = source["qrCodeSvg"];
	        this.activeClients = source["activeClients"];
	        this.hostname = source["hostname"];
	        this.lanIps = source["lanIps"];
	        this.connecting = source["connecting"];
	        this.downloading = source["downloading"];
	        this.error = source["error"];
	    }
	}

}

export namespace servers {
	
	export class Server {
	    pid: number;
	    port: number;
	    address: string;
	    name: string;
	    command: string;
	    kind: string;
	    ownerThreadId?: string;
	    ours: boolean;
	    agent?: boolean;
	    cwd?: string;
	    id?: string;
	    managed?: boolean;
	    status?: string;
	
	    static createFrom(source: any = {}) {
	        return new Server(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.port = source["port"];
	        this.address = source["address"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.kind = source["kind"];
	        this.ownerThreadId = source["ownerThreadId"];
	        this.ours = source["ours"];
	        this.agent = source["agent"];
	        this.cwd = source["cwd"];
	        this.id = source["id"];
	        this.managed = source["managed"];
	        this.status = source["status"];
	    }
	}
	export class Group {
	    threadId?: string;
	    title: string;
	    servers: Server[];
	
	    static createFrom(source: any = {}) {
	        return new Group(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.title = source["title"];
	        this.servers = this.convertValues(source["servers"], Server);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace session {
	
	export class AgentView {
	    threadId: string;
	    title: string;
	    driver: string;
	    account?: string;
	    model?: string;
	    state: string;
	    cwd: string;
	    projectCwd?: string;
	    workspaceId: string;
	    branch?: string;
	    summary?: string;
	    live: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AgentView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.title = source["title"];
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.model = source["model"];
	        this.state = source["state"];
	        this.cwd = source["cwd"];
	        this.projectCwd = source["projectCwd"];
	        this.workspaceId = source["workspaceId"];
	        this.branch = source["branch"];
	        this.summary = source["summary"];
	        this.live = source["live"];
	    }
	}
	export class Config {
	    driver: string;
	    account?: string;
	    model?: string;
	    options?: Record<string, any>;
	    cwd?: string;
	    permissionMode?: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.model = source["model"];
	        this.options = source["options"];
	        this.cwd = source["cwd"];
	        this.permissionMode = source["permissionMode"];
	    }
	}
	export class DriverUsage {
	    driver: string;
	    account?: string;
	    accountName?: string;
	    inputTokens: number;
	    outputTokens: number;
	    cacheReadTokens: number;
	    cacheWriteTokens: number;
	    costUsd: number;
	    turns: number;
	    sessions: number;
	    lastActiveAt?: number;
	    limits?: domain.RateLimit[];
	    limitsFetchedAt?: number;
	    limitsError?: string;
	
	    static createFrom(source: any = {}) {
	        return new DriverUsage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.accountName = source["accountName"];
	        this.inputTokens = source["inputTokens"];
	        this.outputTokens = source["outputTokens"];
	        this.cacheReadTokens = source["cacheReadTokens"];
	        this.cacheWriteTokens = source["cacheWriteTokens"];
	        this.costUsd = source["costUsd"];
	        this.turns = source["turns"];
	        this.sessions = source["sessions"];
	        this.lastActiveAt = source["lastActiveAt"];
	        this.limits = this.convertValues(source["limits"], domain.RateLimit);
	        this.limitsFetchedAt = source["limitsFetchedAt"];
	        this.limitsError = source["limitsError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TaskRequest {
	    action?: string;
	    targetThreadId?: string;
	    title: string;
	    prompt: string;
	    cwd?: string;
	
	    static createFrom(source: any = {}) {
	        return new TaskRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.targetThreadId = source["targetThreadId"];
	        this.title = source["title"];
	        this.prompt = source["prompt"];
	        this.cwd = source["cwd"];
	    }
	}
	export class LatestPlan {
	    turnId: string;
	    tasks: TaskRequest[];
	    workspaceId?: string;
	    executed: boolean;
	    at: number;
	
	    static createFrom(source: any = {}) {
	        return new LatestPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.turnId = source["turnId"];
	        this.tasks = this.convertValues(source["tasks"], TaskRequest);
	        this.workspaceId = source["workspaceId"];
	        this.executed = source["executed"];
	        this.at = source["at"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResumeOutcome {
	    threadId: string;
	    live: boolean;
	    continued: boolean;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new ResumeOutcome(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.live = source["live"];
	        this.continued = source["continued"];
	        this.reason = source["reason"];
	    }
	}
	export class ResumeResult {
	    workspaceId: string;
	    outcomes: ResumeOutcome[];
	
	    static createFrom(source: any = {}) {
	        return new ResumeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.workspaceId = source["workspaceId"];
	        this.outcomes = this.convertValues(source["outcomes"], ResumeOutcome);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SpawnOptions {
	    driver: string;
	    account?: string;
	    model?: string;
	    options?: Record<string, any>;
	    cwd: string;
	    useWorktree: boolean;
	    workspaceId?: string;
	    title?: string;
	    prompt?: string;
	    permissionMode?: string;
	    subagent?: boolean;
	    parentThreadId?: string;
	    hidden?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SpawnOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.model = source["model"];
	        this.options = source["options"];
	        this.cwd = source["cwd"];
	        this.useWorktree = source["useWorktree"];
	        this.workspaceId = source["workspaceId"];
	        this.title = source["title"];
	        this.prompt = source["prompt"];
	        this.permissionMode = source["permissionMode"];
	        this.subagent = source["subagent"];
	        this.parentThreadId = source["parentThreadId"];
	        this.hidden = source["hidden"];
	    }
	}
	export class SpawnRequest {
	    threadId?: string;
	    title: string;
	    prompt: string;
	    driver?: string;
	    account?: string;
	    model?: string;
	    options?: Record<string, any>;
	    cwd?: string;
	    preamble?: string;
	    skills?: domain.SkillPolicy;
	    files?: domain.FileRef[];
	    permissionMode?: string;
	    isSubagent?: boolean;
	    subagent?: boolean;
	    parentThreadId?: string;
	    hidden?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SpawnRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadId = source["threadId"];
	        this.title = source["title"];
	        this.prompt = source["prompt"];
	        this.driver = source["driver"];
	        this.account = source["account"];
	        this.model = source["model"];
	        this.options = source["options"];
	        this.cwd = source["cwd"];
	        this.preamble = source["preamble"];
	        this.skills = this.convertValues(source["skills"], domain.SkillPolicy);
	        this.files = this.convertValues(source["files"], domain.FileRef);
	        this.permissionMode = source["permissionMode"];
	        this.isSubagent = source["isSubagent"];
	        this.subagent = source["subagent"];
	        this.parentThreadId = source["parentThreadId"];
	        this.hidden = source["hidden"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SpawnResult {
	    workspace: domain.Workspace;
	    tasks: domain.Task[];
	    errors?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SpawnResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.workspace = this.convertValues(source["workspace"], domain.Workspace);
	        this.tasks = this.convertValues(source["tasks"], domain.Task);
	        this.errors = source["errors"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class UsageReport {
	    drivers: DriverUsage[];
	    totals: DriverUsage;
	    startedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new UsageReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.drivers = this.convertValues(source["drivers"], DriverUsage);
	        this.totals = this.convertValues(source["totals"], DriverUsage);
	        this.startedAt = source["startedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace skills {
	
	export class Info {
	    name: string;
	    description: string;
	    source: string;
	    path: string;
	    filePath: string;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.source = source["source"];
	        this.path = source["path"];
	        this.filePath = source["filePath"];
	    }
	}

}

export namespace slashcmd {
	
	export class Command {
	    name: string;
	    description: string;
	    source: string;
	    kind: string;
	    prompt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Command(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.source = source["source"];
	        this.kind = source["kind"];
	        this.prompt = source["prompt"];
	    }
	}

}

export namespace terminal {
	
	export class SessionInfo {
	    id: string;
	    threadId: string;
	    title: string;
	    cwd: string;
	    shell: string;
	    cols: number;
	    rows: number;
	    running: boolean;
	    exitCode?: number;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new SessionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.threadId = source["threadId"];
	        this.title = source["title"];
	        this.cwd = source["cwd"];
	        this.shell = source["shell"];
	        this.cols = source["cols"];
	        this.rows = source["rows"];
	        this.running = source["running"];
	        this.exitCode = source["exitCode"];
	        this.createdAt = source["createdAt"];
	    }
	}

}

export namespace updater {
	
	export class Status {
	    currentVersion: string;
	    latestVersion?: string;
	    releaseNotes?: string;
	    publishedAt?: string;
	    downloadUrl?: string;
	    sha256?: string;
	    available: boolean;
	    isDevBuild: boolean;
	    supported: boolean;
	    checkedAt: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseNotes = source["releaseNotes"];
	        this.publishedAt = source["publishedAt"];
	        this.downloadUrl = source["downloadUrl"];
	        this.sha256 = source["sha256"];
	        this.available = source["available"];
	        this.isDevBuild = source["isDevBuild"];
	        this.supported = source["supported"];
	        this.checkedAt = source["checkedAt"];
	        this.error = source["error"];
	    }
	}

}

