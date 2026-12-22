import { AgentStreamBlock, EditToolBlockData } from './types';

export type FeedSegment =
  | { kind: 'block'; key: string; block: AgentStreamBlock }
  | { kind: 'run'; key: string; blocks: AgentStreamBlock[] }
  | { kind: 'worked'; key: string; blocks: AgentStreamBlock[]; seconds: number | null }
  | { kind: 'working'; key: string; startedAt: number }
  | { kind: 'changes'; key: string; edits: EditToolBlockData[] };

const WORK_TYPES = new Set<AgentStreamBlock['type']>(['thinking', 'tool_group', 'tool_bash', 'tool_search', 'tool_edit']);

export function isWorkBlock(block: AgentStreamBlock): boolean {
  return WORK_TYPES.has(block.type);
}

function isActive(block: AgentStreamBlock): boolean {
  switch (block.type) {
    case 'text':
      return Boolean(block.isStreaming);
    case 'thinking':
      return block.isThinking;
    case 'tool_bash':
    case 'tool_edit':
      return block.status === 'running';
    case 'tool_search':
      return Boolean(block.isSearching);
    case 'tool_group':
      return block.items.some((item) => item.status === 'running');
    default:
      return false;
  }
}

function isPinned(block: AgentStreamBlock): boolean {
  switch (block.type) {
    case 'tool_question':
      return !block.answered;
    case 'approval_request':
      return block.status === 'pending' || !block.status;
    case 'tool_todo':
    case 'tool_plan':
    case 'notice':
    case 'mcp_app':
    case 'browser_screenshot':
    case 'secret_request':
    case 'media':
      return true;
    case 'text':
      return Boolean(block.variant);
    default:
      return false;
  }
}

function pushRuns(segments: FeedSegment[], blocks: AgentStreamBlock[]) {
  let run: AgentStreamBlock[] = [];
  const flush = () => {
    if (run.length === 0) return;
    segments.push({ kind: 'run', key: `run-${run[0].id}`, blocks: run });
    run = [];
  };
  for (const block of blocks) {
    if (isWorkBlock(block)) {
      run.push(block);
      continue;
    }
    flush();
    segments.push({ kind: 'block', key: block.id, block });
  }
  flush();
}

export function normalizePathKey(filePath: string): string {
  let normalized = filePath.trim().replace(/\\/g, '/');
  if (/^\/[A-Za-z]:\//.test(normalized)) normalized = normalized.slice(1);
  return /^[A-Za-z]:\//.test(normalized) ? normalized.toLowerCase() : normalized;
}

export function groupEdits(edits: EditToolBlockData[]): EditToolBlockData[] {
  const byPath = new Map<string, EditToolBlockData>();
  for (const edit of edits) {
    if (edit.status === 'error') continue;
    const key = normalizePathKey(edit.filePath);
    const existing = byPath.get(key);
    if (!existing) {
      byPath.set(key, { ...edit, diffLines: edit.diffLines ? [...edit.diffLines] : [] });
      continue;
    }
    byPath.set(key, {
      ...existing,
      additions: (existing.additions ?? 0) + (edit.additions ?? 0),
      deletions: (existing.deletions ?? 0) + (edit.deletions ?? 0),
      diffLines: [...(existing.diffLines ?? []), ...(edit.diffLines ?? [])],
    });
  }
  return [...byPath.values()];
}

export function buildFeedSegments(
  blocks: AgentStreamBlock[],
  isWorking?: boolean,
): FeedSegment[] {
  const turns: { user?: AgentStreamBlock; body: AgentStreamBlock[] }[] = [];
  for (const block of blocks) {
    if (block.type === 'subagent') continue;
    if (block.type === 'user') {
      turns.push({ user: block, body: [] });
    } else if (turns.length === 0) {
      turns.push({ body: [block] });
    } else {
      turns[turns.length - 1].body.push(block);
    }
  }

  const segments: FeedSegment[] = [];
  turns.forEach((turn, index) => {
    const user = turn.user;
    if (user) segments.push({ kind: 'block', key: user.id, block: user });
    const body = turn.body;
    const last = index === turns.length - 1;
    const live = last && (isWorking ?? body.some(isActive));

    if (live) {
      if (isWorking && user?.type === 'user') {
        segments.push({ kind: 'working', key: `working-${user.id}`, startedAt: user.timestamp ?? Date.now() });
      }
      pushRuns(segments, body);
      return;
    }

    // Non-live turn: keep EVERY intermediate & final assistant text reply visible in
    // chronological order, folding only consecutive thought/tool runs between replies
    // into compact "Worked for Xs" groups.
    const edits: EditToolBlockData[] = [];
    let workRun: AgentStreamBlock[] = [];
    let segmentAnchorTime: number | undefined = user?.type === 'user' ? user.timestamp : undefined;

    const flushWorkRun = (endAnchorTime?: number) => {
      if (workRun.length === 0) return;
      const start = segmentAnchorTime;
      const end = endAnchorTime;
      const seconds = start && end && end >= start ? (end - start) / 1000 : null;
      segments.push({ kind: 'worked', key: `worked-${workRun[0].id}`, blocks: workRun, seconds });
      workRun = [];
    };

    for (const block of body) {
      if (block.type === 'tool_edit') {
        edits.push(block);
      }
      if (isWorkBlock(block) && !isPinned(block)) {
        workRun.push(block);
        continue;
      }
      if (block.type === 'text' && !block.variant) {
        if (!block.content.trim()) continue;
        flushWorkRun(block.timestamp);
        segments.push({ kind: 'block', key: block.id, block });
        if (block.timestamp) segmentAnchorTime = block.timestamp;
        continue;
      }
      flushWorkRun();
      segments.push({ kind: 'block', key: block.id, block });
    }

    if (workRun.length > 0) {
      pushRuns(segments, workRun);
    }
    const changed = groupEdits(edits);
    if (changed.length > 0) {
      const lastKey = body[body.length - 1]?.id ?? user?.id ?? String(index);
      segments.push({ kind: 'changes', key: `changes-${lastKey}`, edits: changed });
    }
  });
  return segments;
}
