import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  computeCacheHitPct7d,
  formatApproxUsage,
  formatBotUsagePair,
  formatMemoryEntryTitle,
  extractReadableMemoryNote,
} from '../src/components/bots/botUsageHelpers.ts';
import type { BotUsageSummary } from '../src/components/bots/types';

test('computeCacheHitPct7d reads Go wire field names totalCacheRead7d and totalInputTokens7d', () => {
  const summary: BotUsageSummary = {
    totalTokensToday: 2_545_000,
    totalTokens7d: 8_900_000,
    totalTokensAll: 14_200_000,
    totalInputTokens7d: 2_100_000,
    totalCacheRead7d: 6_300_000,
    totalRunsToday: 9,
    totalRuns7d: 31,
    totalRunsAll: 58,
    bots: [],
    accounts: [],
  };
  assert.equal(computeCacheHitPct7d(summary), 75);
});

test('computeCacheHitPct7d returns null when cache read or denominator is zero', () => {
  const empty: BotUsageSummary = {
    totalTokensToday: 0,
    totalTokens7d: 0,
    totalTokensAll: 0,
    totalRunsToday: 0,
    totalRuns7d: 0,
    totalRunsAll: 0,
    bots: [],
    accounts: [],
  };
  assert.equal(computeCacheHitPct7d(empty), null);
  assert.equal(computeCacheHitPct7d(null), null);
});

test('formatApproxUsage renders compact rounded approximate spend without raw counts', () => {
  assert.equal(formatApproxUsage(0), '0');
  assert.equal(formatApproxUsage(850), '~1K');
  assert.equal(formatApproxUsage(645_000), '~645K');
  assert.equal(formatApproxUsage(1_920_000), '~1.9M');
  assert.equal(formatApproxUsage(12_400_000), '~12M');
});

test('formatBotUsagePair shows 5h and 7d approximate usage for side-by-side comparison', () => {
  assert.equal(formatBotUsagePair(1_900_000, 6_200_000), '5h ~1.9M · 7d ~6.2M');
  assert.equal(formatBotUsagePair(0, 645_000), '7d ~645K');
  assert.equal(formatBotUsagePair(120_000, 0), '5h ~120K');
  assert.equal(formatBotUsagePair(0, 0), 'No recent usage');
});

test('formatMemoryEntryTitle and extractReadableMemoryNote turn ledger keys and JSON into readable notes', () => {
  assert.equal(formatMemoryEntryTitle('dec19-queue-and-analytics'), 'Dec 19 queue and analytics');
  assert.equal(formatMemoryEntryTitle('release_checks_v2'), 'Release checks v2');
  assert.equal(
    extractReadableMemoryNote(JSON.stringify({ note: 'Queued 4 shorts for morning slot.' })),
    'Queued 4 shorts for morning slot.',
  );
  assert.equal(
    extractReadableMemoryNote(JSON.stringify({ summary: 'All checks green.' })),
    'All checks green.',
  );
  assert.equal(extractReadableMemoryNote('"Plain text note"'), 'Plain text note');
  assert.equal(extractReadableMemoryNote('Raw fallback text'), 'Raw fallback text');
  assert.equal(extractReadableMemoryNote(JSON.stringify({ count: 3, ok: true })), 'count: 3 · ok: true');
});
