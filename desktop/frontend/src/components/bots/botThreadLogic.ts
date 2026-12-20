import type { BotDelegationModel, BotRunModel, RunEventModel } from './types';
import { latestLiveStep } from './stepWords';

export interface BotMessageSegment {
  key: string;
  text: string;
  at: number;
}

export interface BotThreadTurn {
  run: BotRunModel;
  showDateSeparator: boolean;
  userPrompt: string | null;
  earlierSegments: BotMessageSegment[];
  visibleBubbles: BotMessageSegment[];
  finalSegment: BotMessageSegment | null;
  isLive: boolean;
  liveStep: string | null;
  toolCount: number;
  ruleAllowedCount: number;
  rollupText: string | null;
  childTasks: BotRunModel[];
  delegations: BotDelegationModel[];
  allEvents: RunEventModel[];
  reactions: string[];
  lastEventAt: number;
}

const SEPARATOR_GAP_MS = 15 * 60 * 1000;

export function stripBotControlMarkers(text: string): string {
  return text
    .replace(/\[QUEUE_FOLLOWUP\]/g, '')
    .replace(/^\s*\(pass\)\s*$/gim, '')
    .trim();
}

/**
 * Splits a bot reply into distinct chat bubbles:
 * 1. Explicit DuskBot-style `---` standalone separator lines always split bubbles.
 * 2. Otherwise, casual multi-paragraph text (no code fences, headings, tables, or lists)
 *    splits on blank lines so bots text in natural consecutive bubbles.
 */
export function splitConversationalBubbles(seg: BotMessageSegment): BotMessageSegment[] {
  const cleaned = stripBotControlMarkers(seg.text);
  if (!cleaned) return [];

  // 1. Explicit `---` line splits (only outside fenced code blocks).
  if (!cleaned.includes('```') && /\r?\n\s*---\s*\r?\n/.test(cleaned)) {
    const explicit = cleaned
      .split(/\r?\n\s*---\s*\r?\n/)
      .map((p) => stripBotControlMarkers(p))
      .filter(Boolean);
    if (explicit.length > 1) {
      return explicit.map((part, idx) => ({
        key: `${seg.key}-hr${idx}`,
        text: part,
        at: seg.at,
      }));
    }
  }

  if (
    cleaned.includes('```') ||
    /^#{1,6}\s/m.test(cleaned) ||
    /^\s*\|.+\|\s*$/m.test(cleaned) ||
    /^\s*[-*+]\s+/m.test(cleaned) ||
    /^\s*\d+[.)]\s+/m.test(cleaned)
  ) {
    return [{ ...seg, text: cleaned }];
  }
  const parts = cleaned
    .split(/\n{2,}/)
    .map((p) => p.trim())
    .filter(Boolean);
  if (parts.length <= 1 || parts.length > 5) {
    return [{ ...seg, text: cleaned }];
  }
  return parts.map((part, idx) => ({
    key: `${seg.key}-p${idx}`,
    text: part,
    at: seg.at,
  }));
}

function localDayKey(ms: number): number {
  const d = new Date(ms);
  return d.getFullYear() * 10000 + d.getMonth() * 100 + d.getDate();
}

/**
 * Splits assistant message events into distinct segments separated by tool calls (or explicit
 * server `segment` numbers). While a run is active every segment stays visible; once settled,
 * earlier interim segments fold into an expandable "N earlier messages" disclosure so only the
 * concise final answer stands in view.
 */
export function extractMessageSegments(events: readonly RunEventModel[]): BotMessageSegment[] {
  const segments: BotMessageSegment[] = [];
  let currentText = '';
  let currentAt = 0;
  let currentSeg: number | undefined = undefined;

  const flush = () => {
    const trimmed = currentText.trim();
    if (trimmed) {
      segments.push({
        key: `seg-${segments.length}-${currentAt}`,
        text: trimmed,
        at: currentAt,
      });
    }
    currentText = '';
    currentAt = 0;
  };

  for (const ev of events) {
    if (ev.kind === 'tool_call') {
      if (currentText.trim()) {
        flush();
      }
      currentSeg = undefined;
      continue;
    }
    if (ev.kind !== 'message') continue;
    const chunk = ev.text || '';
    if (!chunk) continue;
    if (typeof ev.segment === 'number' && currentSeg !== undefined && ev.segment !== currentSeg) {
      flush();
    }
    if (!currentText) {
      currentAt = ev.at || Date.now();
    }
    currentSeg = typeof ev.segment === 'number' ? ev.segment : currentSeg;
    currentText += chunk;
  }
  flush();
  return segments;
}

export function buildBotThreadTurns(input: {
  runs: readonly BotRunModel[];
  delegations: readonly BotDelegationModel[];
  liveEventsByRun: Record<string, RunEventModel[]>;
  loadedTranscripts: Record<string, RunEventModel[]>;
  botSystemPrompt: string;
}): BotThreadTurn[] {
  const { runs, delegations, liveEventsByRun, loadedTranscripts, botSystemPrompt } = input;
  const childrenByParent = new Map<string, BotRunModel[]>();
  const topRuns: BotRunModel[] = [];

  for (const r of runs) {
    if (r.parentRunId && r.mode === 'worker') {
      const list = childrenByParent.get(r.parentRunId) || [];
      list.push(r);
      childrenByParent.set(r.parentRunId, list);
    } else if (
      r.status === 'cancelled' &&
      (r.outcome === 'deduplicated' || (r.summary || '').startsWith('Cleaned stacked'))
    ) {
      continue;
    } else {
      topRuns.push(r);
    }
  }

  // Chronological order (oldest → newest) like a messaging conversation.
  topRuns.sort((a, b) => Date.parse(a.createdAt) - Date.parse(b.createdAt));

  const delegationsByParent = new Map<string, BotDelegationModel[]>();
  for (const d of delegations) {
    if (!d.parentRunId) continue;
    const list = delegationsByParent.get(d.parentRunId) || [];
    list.push(d);
    delegationsByParent.set(d.parentRunId, list);
  }

  let prevMs = 0;
  return topRuns.map((run, idx) => {
    const createdMs = Date.parse(run.createdAt) || 0;
    const showDateSeparator =
      prevMs === 0 ||
      createdMs - prevMs >= SEPARATOR_GAP_MS ||
      localDayKey(createdMs) !== localDayKey(prevMs);
    prevMs = createdMs;

    const events = liveEventsByRun[run.id] || loadedTranscripts[run.id] || [];
    const isLive = run.status === 'running' || run.status === 'needs_input';
    const segments = extractMessageSegments(events);
    const { step: liveStep, toolCount } = latestLiveStep(events);
    const ruleAllowedCount = events.filter((e) => e.kind === 'rule_allowed').length;
    const rollupEv = [...events].reverse().find((e) => e.kind === 'rollup');

    let earlierSegments: BotMessageSegment[] = [];
    let visibleBubbles: BotMessageSegment[] = [];
    let finalSegment: BotMessageSegment | null = null;
    if (segments.length > 0) {
      const expanded = segments.flatMap(splitConversationalBubbles);
      // Keep up to 4 bubbles visible directly in the conversation (e.g. quick ack + short results),
      // folding only excess intermediate chatter from long autonomous runs.
      const MAX_VISIBLE_BUBBLES = 4;
      if (expanded.length > MAX_VISIBLE_BUBBLES) {
        earlierSegments = expanded.slice(0, expanded.length - MAX_VISIBLE_BUBBLES);
        visibleBubbles = expanded.slice(expanded.length - MAX_VISIBLE_BUBBLES);
      } else {
        visibleBubbles = expanded;
      }
      finalSegment = visibleBubbles[visibleBubbles.length - 1] ?? null;
    } else if (!isLive) {
      const rawSummary = (run.summary || '').trim();
      const hidePlaceholderSummary =
        run.status === 'queued' &&
        (rawSummary === 'Queued behind active run' || rawSummary === 'Up next');
      const fallbackText =
        run.status === 'failed'
          ? rawSummary && rawSummary !== run.errorText
            ? rawSummary
            : ''
          : hidePlaceholderSummary
            ? ''
            : rawSummary || run.errorText;
      if (fallbackText) {
        const baseSeg: BotMessageSegment = {
          key: `summary-${run.id}`,
          text: fallbackText,
          at: Date.parse(run.finishedAt || run.createdAt) || createdMs,
        };
        visibleBubbles = splitConversationalBubbles(baseSeg);
        finalSegment = visibleBubbles[visibleBubbles.length - 1] ?? baseSeg;
      }
    }

    const promptText = (run.promptSnapshot || '').trim();
    const prevRun = idx > 0 ? topRuns[idx - 1] : null;
    const isDuplicateFollowup =
      run.mode !== 'quick_reply' &&
      Boolean(prevRun) &&
      prevRun!.mode === 'quick_reply' &&
      (prevRun!.promptSnapshot || '').trim() === promptText;
    const isCustomUserPrompt =
      !isDuplicateFollowup &&
      run.origin === 'person' &&
      promptText.length > 0 &&
      promptText !== (botSystemPrompt || '').trim();

    const childTasks = (childrenByParent.get(run.id) || []).slice().sort(
      (a, b) => Date.parse(a.createdAt) - Date.parse(b.createdAt),
    );

    const reactions: string[] = [];
    const seenReactions = new Set<string>();
    let lastEventAt = 0;
    for (const ev of events) {
      if (typeof ev.at === 'number' && ev.at > lastEventAt) {
        lastEventAt = ev.at;
      }
      if (ev.kind === 'reaction') {
        const val = (ev.text || '').trim();
        if (val && !seenReactions.has(val)) {
          seenReactions.add(val);
          reactions.push(val);
        }
      }
    }
    if (!lastEventAt) {
      lastEventAt = Date.parse(run.startedAt || run.createdAt) || createdMs;
    }

    return {
      run,
      showDateSeparator,
      userPrompt: isCustomUserPrompt ? promptText : null,
      earlierSegments,
      visibleBubbles,
      finalSegment,
      isLive,
      liveStep,
      toolCount,
      ruleAllowedCount,
      rollupText: rollupEv?.text || null,
      childTasks,
      delegations: delegationsByParent.get(run.id) || [],
      allEvents: events,
      reactions,
      lastEventAt,
    };
  });
}

export function formatSeparatorTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return '';
  const now = new Date();
  const time = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  if (localDayKey(date.getTime()) === localDayKey(now.getTime())) {
    return `Today ${time}`;
  }
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  if (localDayKey(date.getTime()) === localDayKey(yesterday.getTime())) {
    return `Yesterday ${time}`;
  }
  return `${date.toLocaleDateString([], { month: 'short', day: 'numeric' })} · ${time}`;
}
