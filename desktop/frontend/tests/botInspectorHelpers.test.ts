import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  INSPECTOR_TABS,
  buildBotSavePayload,
  patchBotDraft,
} from '../src/components/bots/botInspectorHelpers.ts';
import type { BotModel } from '../src/components/bots/types';

const sampleBot: BotModel = {
  id: 'bot-1',
  name: 'Falacy Bot',
  description: 'Fixes bugs',
  icon: 'cat',
  role: 'Bug fixer',
  talkingStyle: 'crisp',
  systemPrompt: 'Fix issues cleanly.',
  kind: 'repo',
  cwd: 'C:\\repo',
  driver: 'antigravity',
  account: 'default',
  accountIds: ['default', 'work'],
  model: 'gemini-helium',
  executorModel: 'hydrogen',
  fallbackDriver: 'claude',
  fallbackAccount: 'main',
  fallbackModel: 'claude-sonnet-5-5',
  fallbackInstructions: 'Keep diffs tiny.',
  subagentDriver: 'claude',
  subagentModel: 'claude-sonnet-5-5',
  subagentAccounts: ['main', 'backup'],
  sessionId: 'sess-1',
  sessionDriver: 'antigravity',
  sessionTokens: 19000,
  compactionThreshold: 60000,
  compactionSummary: 'Prior summary',
  allowBrowser: true,
  allowedSecrets: ['FALACY_API_KEY'],
  mcpServers: ['falacy'],
  approvalMode: 'review',
  controlWithoutAsking: false,
  maxParallelTasks: 3,
  scopePaths: ['desktop/frontend/**'],
  approvalRules: [{ botId: 'bot-1', kind: 'command', command: 'npm test', createdAt: '2026-12-20T00:00:00Z' }],
  schedule: {
    smartIdle: true,
    onBoot: true,
    onQuotaReset: true,
    intervalMinutes: 30,
    quotaReservePct: 25,
    useItOrLoseItMins: 90,
    yieldToInteractive: true,
  },
  maxTurnsPerRun: 25,
  maxRunsPerHour: 4,
  maxRunsPerDay: 20,
  maxConsecutiveFails: 3,
  consecutiveFails: 1,
  enabled: true,
};

test('inspector exposes the four plain-language tabs in order', () => {
  assert.deepEqual(
    INSPECTOR_TABS.map((t) => t.label),
    ['Identity', 'Abilities', 'Schedule', 'Memory'],
  );
});

test('patchBotDraft and buildBotSavePayload preserve every saved field including advanced fields', () => {
  const edited = patchBotDraft(sampleBot, { name: 'Falacy Fixer', controlWithoutAsking: true });
  const saved = buildBotSavePayload(edited, sampleBot);
  assert.equal(saved.name, 'Falacy Fixer');
  assert.equal(saved.controlWithoutAsking, true);
  assert.equal(saved.role, 'Bug fixer');
  assert.equal(saved.talkingStyle, 'crisp');
  assert.equal(saved.executorModel, 'hydrogen');
  assert.equal(saved.fallbackDriver, 'claude');
  assert.equal(saved.fallbackAccount, 'main');
  assert.equal(saved.fallbackModel, 'claude-sonnet-5-5');
  assert.equal(saved.fallbackInstructions, 'Keep diffs tiny.');
  assert.equal(saved.subagentDriver, 'claude');
  assert.equal(saved.subagentModel, 'claude-sonnet-5-5');
  assert.deepEqual(saved.subagentAccounts, ['main', 'backup']);
  assert.deepEqual(saved.accountIds, ['default', 'work']);
  assert.equal(saved.allowBrowser, true);
  assert.deepEqual(saved.allowedSecrets, ['FALACY_API_KEY']);
  assert.deepEqual(saved.scopePaths, ['desktop/frontend/**']);
  assert.equal(saved.maxParallelTasks, 3);
  assert.equal(saved.maxTurnsPerRun, 25);
  assert.equal(saved.maxRunsPerHour, 4);
  assert.equal(saved.maxRunsPerDay, 20);
  assert.equal(saved.maxConsecutiveFails, 3);
  assert.equal(saved.consecutiveFails, 1);
  assert.deepEqual(saved.schedule, sampleBot.schedule);
  assert.deepEqual(saved.approvalRules, sampleBot.approvalRules);
  assert.deepEqual(saved.mcpServers, ['falacy']);
  assert.equal(saved.sessionId, 'sess-1');
  assert.equal(saved.compactionSummary, 'Prior summary');
});

test('patchBotDraft merges partial schedule updates without clearing sibling schedule flags', () => {
  const edited = patchBotDraft(sampleBot, {
    schedule: { ...sampleBot.schedule, quotaReservePct: 40 },
  });
  assert.equal(edited.schedule.quotaReservePct, 40);
  assert.equal(edited.schedule.onBoot, true);
  assert.equal(edited.schedule.intervalMinutes, 30);
  assert.equal(edited.schedule.useItOrLoseItMins, 90);
});
