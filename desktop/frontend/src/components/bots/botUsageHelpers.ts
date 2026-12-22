import type { BotUsageSummary, UsageDriverSnapshot } from './types';

export function computeCacheHitPct7d(summary: BotUsageSummary | null | undefined): number | null {
  if (!summary) return null;
  const cacheRead = summary.totalCacheRead7d ?? 0;
  const input = summary.totalInputTokens7d ?? 0;
  const total = cacheRead + input;
  if (cacheRead <= 0 || total <= 0) return null;
  return Math.round((cacheRead / total) * 100);
}

export function formatApproxUsage(tokens: number): string {
  if (!tokens || tokens <= 0) return '0';
  if (tokens < 1_000_000) {
    return `~${Math.max(1, Math.round(tokens / 1_000))}K`;
  }
  const millions = tokens / 1_000_000;
  if (millions >= 10) return `~${Math.round(millions)}M`;
  return `~${millions.toFixed(1).replace(/\.0$/, '')}M`;
}

export function formatBotUsagePair(tokens5h: number, tokens7d: number): string {
  const has5h = tokens5h > 0;
  const has7d = tokens7d > 0;
  if (has5h && has7d) return `5h ${formatApproxUsage(tokens5h)} · 7d ${formatApproxUsage(tokens7d)}`;
  if (has7d) return `7d ${formatApproxUsage(tokens7d)}`;
  if (has5h) return `5h ${formatApproxUsage(tokens5h)}`;
  return 'No recent usage';
}

export function resolveFiveHourSinceUnix(
  usageDrivers: ReadonlyArray<UsageDriverSnapshot>,
  driver: string,
  account: string,
  nowSec = Math.floor(Date.now() / 1000),
): number {
  const drvLow = (driver || '').toLowerCase();
  const accLow = (account || 'default').toLowerCase();
  const match =
    usageDrivers.find(
      (d) =>
        d.driver.toLowerCase() === drvLow &&
        (d.account || 'default').toLowerCase() === accLow,
    ) ?? usageDrivers.find((d) => d.driver.toLowerCase() === drvLow);
  const limits = match?.limits || [];
  const fiveH =
    limits.find((l) => l.window === 'five_hour') ??
    limits.find((l) => (l.window || '').startsWith('Gemini ·') && (l.window || '').toLowerCase().includes('5h')) ??
    limits.find((l) => (l.window || '').toLowerCase().includes('5h'));
  if (fiveH?.resetsAt && fiveH.resetsAt > 0) {
    const resetsSec = fiveH.resetsAt > 1e12 ? Math.floor(fiveH.resetsAt / 1000) : Math.floor(fiveH.resetsAt);
    const start = resetsSec - 5 * 3600;
    if (resetsSec > nowSec && start <= nowSec) {
      return start;
    }
  }
  return nowSec - 5 * 3600;
}

export function formatMemoryEntryTitle(key: string): string {
  const cleaned = (key || '')
    .trim()
    .replace(/([a-zA-Z]{3,})(\d{1,2})(?=[\s_-]|$)/g, '$1 $2')
    .replace(/[_-]+/g, ' ')
    .replace(/\s+/g, ' ');
  if (!cleaned) return 'Note';
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
}

export function extractReadableMemoryNote(valueJson: string): string {
  const raw = (valueJson || '').trim();
  if (!raw) return '';
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed === 'string') return parsed.trim();
    if (typeof parsed === 'number' || typeof parsed === 'boolean') return String(parsed);
    if (Array.isArray(parsed)) {
      return parsed
        .map((item) => (typeof item === 'string' ? item.trim() : JSON.stringify(item)))
        .filter(Boolean)
        .join(' · ');
    }
    if (parsed && typeof parsed === 'object') {
      const obj = parsed as Record<string, unknown>;
      for (const field of ['note', 'summary', 'text', 'content', 'message', 'value']) {
        if (typeof obj[field] === 'string' && (obj[field] as string).trim()) {
          return (obj[field] as string).trim();
        }
      }
      const pairs = Object.entries(obj)
        .filter(([, v]) => v !== null && v !== undefined && v !== '')
        .slice(0, 3)
        .map(([k, v]) => `${k}: ${typeof v === 'object' ? JSON.stringify(v) : String(v)}`);
      return pairs.join(' · ');
    }
  } catch {
    return raw;
  }
  return '';
}
