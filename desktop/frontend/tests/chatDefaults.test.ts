import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_CHAT_DEFAULTS,
  pickShownAccount,
  pickSpawnAccount,
  pickStartingProvider,
  planDeferredSettle,
  planDefaultsChange,
  sameChatDefaults,
  scopedAccount,
  scopedDriver,
  toChatDefaults,
} from '../src/components/orchestrator/chatDefaults.ts';

const work = { projectPath: 'C:\\work\\app', driver: 'claude', accounts: { claude: 'office', antigravity: 'neon' } };
const hobby = { projectPath: 'C:\\hobby\\game', driver: 'antigravity', accounts: { antigravity: 'neon' } };
const global = { projectPath: '', driver: 'antigravity', accounts: { antigravity: 'neon' } };
const providers = ['claude', 'antigravity', 'opencode'];

test('reads the backend payload and drops junk', () => {
  assert.deepEqual(toChatDefaults(null), EMPTY_CHAT_DEFAULTS);
  assert.deepEqual(toChatDefaults(undefined), EMPTY_CHAT_DEFAULTS);
  assert.deepEqual(
    toChatDefaults({
      project: { path: ' C:\\work\\app ' },
      resolved: { driver: 'claude', accounts: { claude: 'office', opencode: '', ' ': 'x', antigravity: 7 } },
    }),
    { projectPath: 'C:\\work\\app', driver: 'claude', accounts: { claude: 'office' } },
  );
  assert.deepEqual(toChatDefaults({ project: null, resolved: { accounts: null } }), EMPTY_CHAT_DEFAULTS);
});

test('compares defaults by value and folder', () => {
  assert.ok(sameChatDefaults(work, { ...work, projectPath: 'c:/work/app/', accounts: { antigravity: 'neon', claude: 'office' } }));
  assert.ok(!sameChatDefaults(work, { ...work, driver: 'antigravity' }));
  assert.ok(!sameChatDefaults(work, { ...work, accounts: { claude: 'office' } }));
  assert.ok(!sameChatDefaults(work, hobby));
});

test('shown account prefers the chat, then a manual pick, then the default', () => {
  const available = ['default', 'office', 'personal'];
  const base = { providerId: 'claude', available, defaults: work };
  assert.equal(pickShownAccount(base), 'office');
  assert.equal(pickShownAccount({ ...base, chosen: 'personal' }), 'personal');
  assert.equal(pickShownAccount({ ...base, chosen: 'personal', focused: { providerId: 'claude', account: '' } }), 'default');
  assert.equal(
    pickShownAccount({
      ...base,
      focused: { providerId: 'claude', account: 'personal' },
      pending: { providerId: 'claude', account: 'office' },
    }),
    'office',
  );
  assert.equal(pickShownAccount({ ...base, focused: { providerId: 'antigravity', account: 'neon' } }), 'office');
  assert.equal(pickShownAccount({ ...base, pending: { providerId: 'antigravity', account: 'neon' } }), 'office');
  assert.equal(pickShownAccount({ ...base, defaults: EMPTY_CHAT_DEFAULTS }), 'default');
});

test('shown account falls back to the main account when the default was removed', () => {
  assert.equal(pickShownAccount({ providerId: 'claude', available: ['default'], defaults: work }), 'default');
  assert.equal(
    pickShownAccount({ providerId: 'claude', available: ['default', 'office'], chosen: 'gone', defaults: work }),
    'default',
  );
});

test('starting CLI follows the default, then the pinned model, then claude', () => {
  assert.equal(pickStartingProvider({ providers, defaultDriver: 'antigravity', pinnedProvider: 'opencode' }), 'antigravity');
  assert.equal(pickStartingProvider({ providers, defaultDriver: 'codex', pinnedProvider: 'opencode' }), 'opencode');
  assert.equal(pickStartingProvider({ providers, defaultDriver: '' }), 'claude');
  assert.equal(pickStartingProvider({ providers: ['opencode', 'antigravity'], defaultDriver: '' }), 'opencode');
  assert.equal(pickStartingProvider({ providers: [], defaultDriver: 'claude' }), '');
});

test('first load switches to the default CLI', () => {
  const plan = planDefaultsChange({
    previous: EMPTY_CHAT_DEFAULTS,
    next: global,
    selectedProviderId: 'claude',
    providers,
    focused: false,
  });
  assert.deepEqual(plan, { resetChosen: false, switchProvider: 'antigravity' });
});

test('opening a work project switches to its CLI and clears manual picks', () => {
  const plan = planDefaultsChange({ previous: hobby, next: work, selectedProviderId: 'antigravity', providers, focused: false });
  assert.deepEqual(plan, { resetChosen: true, switchProvider: 'claude' });
});

test('going back to a hobby project returns to the global CLI', () => {
  const plan = planDefaultsChange({ previous: work, next: hobby, selectedProviderId: 'claude', providers, focused: false });
  assert.deepEqual(plan, { resetChosen: true, switchProvider: 'antigravity' });
});

test('an unrelated refresh never overrides a manual CLI pick', () => {
  const plan = planDefaultsChange({ previous: work, next: { ...work }, selectedProviderId: 'opencode', providers, focused: false });
  assert.deepEqual(plan, { resetChosen: false, switchProvider: '' });
});

test('changing only an account keeps the CLI the user is on', () => {
  const next = { ...work, accounts: { ...work.accounts, claude: 'personal' } };
  const plan = planDefaultsChange({ previous: work, next, selectedProviderId: 'opencode', providers, focused: false });
  assert.deepEqual(plan, { resetChosen: false, switchProvider: '' });
});

test('a default CLI that is not installed is ignored', () => {
  const plan = planDefaultsChange({
    previous: EMPTY_CHAT_DEFAULTS,
    next: { ...global, driver: 'codex' },
    selectedProviderId: 'claude',
    providers,
    focused: false,
  });
  assert.equal(plan.switchProvider, '');
});

test('changes while a chat is open never move the picker', () => {
  const plan = planDefaultsChange({ previous: hobby, next: work, selectedProviderId: 'antigravity', providers, focused: true });
  assert.deepEqual(plan, { resetChosen: true, switchProvider: '' });
});

test('leaving a chat applies what changed while it was open', () => {
  assert.deepEqual(planDeferredSettle({ from: hobby, now: work, selectedProviderId: 'antigravity', providers }), {
    switchProvider: 'claude',
    reapplyAccount: false,
  });
  assert.deepEqual(planDeferredSettle({ from: hobby, now: work, selectedProviderId: 'claude', providers }), {
    switchProvider: '',
    reapplyAccount: true,
  });
  const claudeAccount = { ...work, accounts: { ...work.accounts, claude: 'personal' } };
  assert.deepEqual(planDeferredSettle({ from: work, now: claudeAccount, selectedProviderId: 'claude', providers }), {
    switchProvider: '',
    reapplyAccount: true,
  });
});

test('leaving a chat keeps the picker when nothing relevant changed', () => {
  assert.deepEqual(planDeferredSettle({ from: work, now: { ...work }, selectedProviderId: 'opencode', providers }), {
    switchProvider: '',
    reapplyAccount: false,
  });
  const otherAccount = { ...work, accounts: { ...work.accounts, antigravity: 'other' } };
  assert.deepEqual(planDeferredSettle({ from: work, now: otherAccount, selectedProviderId: 'claude', providers }), {
    switchProvider: '',
    reapplyAccount: false,
  });
  assert.deepEqual(planDeferredSettle({ from: work, now: otherAccount, selectedProviderId: '', providers }), {
    switchProvider: '',
    reapplyAccount: false,
  });
});

test('new chats use the shown account, or let the backend decide for another folder', () => {
  assert.equal(pickSpawnAccount({ explicit: 'office', shown: 'neon', defaultsProject: 'a', spawnProject: 'b' }), 'office');
  assert.equal(pickSpawnAccount({ shown: 'office', defaultsProject: 'C:\\work\\app\\', spawnProject: 'c:/work/app' }), 'office');
  assert.equal(pickSpawnAccount({ chosen: 'personal', shown: 'office', defaultsProject: 'C:\\work', spawnProject: 'C:\\work' }), 'personal');
  assert.equal(pickSpawnAccount({ chosen: 'personal', shown: 'office', defaultsProject: 'C:\\work', spawnProject: 'C:\\hobby' }), '');
  assert.equal(pickSpawnAccount({ shown: 'neon', defaultsProject: '', spawnProject: 'C:\\work' }), '');
  assert.equal(pickSpawnAccount({ shown: 'neon', defaultsProject: '', spawnProject: '' }), 'neon');
});

const payload = {
  global: { driver: 'antigravity', accounts: { antigravity: 'neon' } },
  project: { driver: 'claude', accounts: { claude: 'office' } },
  resolved: { driver: 'claude', accounts: { claude: 'office', antigravity: 'neon' } },
};

test('settings show the global defaults when editing everywhere', () => {
  assert.deepEqual(scopedDriver(payload, 'global'), { driver: 'antigravity', overridden: false });
  assert.deepEqual(scopedAccount(payload, 'global', 'antigravity', ['default', 'neon']), { account: 'neon', overridden: false });
  assert.deepEqual(scopedAccount(payload, 'global', 'claude', ['default', 'office']), { account: 'default', overridden: false });
});

test('settings show what the project actually uses and whether it overrides', () => {
  assert.deepEqual(scopedDriver(payload, 'project'), { driver: 'claude', overridden: true });
  assert.deepEqual(scopedAccount(payload, 'project', 'claude', ['default', 'office']), { account: 'office', overridden: true });
  assert.deepEqual(scopedAccount(payload, 'project', 'antigravity', ['default', 'neon']), { account: 'neon', overridden: false });
  const inheriting = { ...payload, project: { accounts: {} }, resolved: { driver: 'antigravity', accounts: { antigravity: 'neon' } } };
  assert.deepEqual(scopedDriver(inheriting, 'project'), { driver: 'antigravity', overridden: false });
});

test('settings fall back safely without a project or with a removed account', () => {
  const noProject = { ...payload, project: null };
  assert.deepEqual(scopedDriver(noProject, 'project'), { driver: 'antigravity', overridden: false });
  assert.deepEqual(scopedAccount(noProject, 'project', 'antigravity', ['default', 'neon']), { account: 'neon', overridden: false });
  assert.deepEqual(scopedAccount(payload, 'project', 'claude', ['default']), { account: 'default', overridden: true });
  assert.deepEqual(scopedDriver(null, 'global'), { driver: '', overridden: false });
  assert.deepEqual(scopedAccount(undefined, 'project', 'claude', ['default']), { account: 'default', overridden: false });
});
