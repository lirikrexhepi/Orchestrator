import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildScopedModelOptions,
  isModelUnsupportedOnAccounts,
  reconcileModelForAccounts,
  resolveScopedModels,
} from '../src/components/bots/botModelScope.ts';
import type { ProviderOption } from '../src/components/bots/types';

const agProvider: ProviderOption = {
  driver: 'antigravity',
  label: 'Antigravity',
  models: [
    { id: 'gemini-helium', label: 'Gemini Helium' },
    { id: 'gemini-4-hydrogen', label: 'Gemini Hydrogen' },
    { id: 'gemini-pro-orchestrator-neon', label: 'Orchestrator (Neon)' },
  ],
  accounts: [
    {
      id: 'default',
      name: 'Personal',
      models: [
        { id: 'gemini-helium', label: 'Gemini Helium' },
        { id: 'gemini-4-hydrogen', label: 'Gemini Hydrogen' },
      ],
    },
    {
      id: 'neon-acc',
      name: 'Neon',
      models: [
        { id: 'gemini-helium', label: 'Gemini Helium' },
        { id: 'gemini-4-hydrogen', label: 'Gemini Hydrogen' },
        { id: 'gemini-pro-orchestrator-neon', label: 'Orchestrator (Neon)' },
        { id: 'gemini-pro-orchestrator', label: 'Orchestrator (Carbon)' },
      ],
    },
    {
      id: 'unloaded-acc',
      name: 'Unloaded',
    },
  ],
};

test('single account strictly scopes to account models without merging provider.models', () => {
  const scoped = resolveScopedModels(agProvider, ['default']);
  assert.equal(scoped.known, true);
  assert.deepEqual(
    scoped.models.map((m) => m.id),
    ['gemini-helium', 'gemini-4-hydrogen'],
  );
  assert.equal(scoped.supportedIds.has('gemini-pro-orchestrator-neon'), false);
});

test('non-default Antigravity account before catalog load never mirrors default models', () => {
  const scoped = resolveScopedModels(agProvider, ['unloaded-acc']);
  assert.equal(scoped.known, false);
  assert.deepEqual(scoped.models, []);
  assert.equal(isModelUnsupportedOnAccounts(agProvider, ['unloaded-acc'], 'gemini-pro-orchestrator-neon'), false);
});

test('empty account selection scopes to default account when present', () => {
  const scoped = resolveScopedModels(agProvider, []);
  assert.equal(scoped.known, true);
  assert.deepEqual(
    scoped.models.map((m) => m.id),
    ['gemini-helium', 'gemini-4-hydrogen'],
  );
  assert.equal(isModelUnsupportedOnAccounts(agProvider, [], 'gemini-pro-orchestrator-neon'), true);
});

test('multi-account rotation intersects models across loaded accounts', () => {
  const scoped = resolveScopedModels(agProvider, ['default', 'neon-acc']);
  assert.equal(scoped.known, true);
  assert.deepEqual(
    scoped.models.map((m) => m.id),
    ['gemini-helium', 'gemini-4-hydrogen'],
  );
  assert.equal(isModelUnsupportedOnAccounts(agProvider, ['default', 'neon-acc'], 'gemini-pro-orchestrator-neon'), true);
  assert.equal(isModelUnsupportedOnAccounts(agProvider, ['default', 'neon-acc'], 'gemini-4-hydrogen'), false);
});

test('reconcileModelForAccounts clears unsupported models on account switch and preserves supported ones', () => {
  assert.equal(reconcileModelForAccounts(agProvider, ['default'], 'gemini-pro-orchestrator-neon'), '');
  assert.equal(reconcileModelForAccounts(agProvider, ['neon-acc'], 'gemini-pro-orchestrator-neon'), 'gemini-pro-orchestrator-neon');
  assert.equal(reconcileModelForAccounts(agProvider, ['default'], 'gemini-helium'), 'gemini-helium');
  assert.equal(reconcileModelForAccounts(agProvider, ['default', 'neon-acc'], 'gemini-pro-orchestrator-neon'), '');
});

test('buildScopedModelOptions surfaces misconfigured existing model as unavailable', () => {
  const opts = buildScopedModelOptions(agProvider, ['default'], 'gemini-pro-orchestrator-neon', 'Default');
  assert.deepEqual(opts, [
    { value: '', label: 'Default' },
    { value: 'gemini-helium', label: 'Gemini Helium' },
    { value: 'gemini-4-hydrogen', label: 'Gemini Hydrogen' },
    { value: 'gemini-pro-orchestrator-neon', label: 'gemini-pro-orchestrator-neon (unavailable)' },
  ]);
});
