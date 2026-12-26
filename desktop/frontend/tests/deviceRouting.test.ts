import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  findMatchingProject,
  formatLastSeen,
  getSendBlockReason,
  hasLinkedPeers,
  isDeviceSelectable,
  normalizeGitRemote,
  projectCorrelationKey,
  resolveInitialHostId,
  sortDevicesForMenu,
  splitDevicesForStrip,
  type DeviceView,
} from '../src/components/orchestrator/deviceRouting.ts';

const self: DeviceView = {
  id: 'self',
  name: 'Laptop',
  os: 'windows',
  isSelf: true,
  online: true,
  scope: 'full',
  acceptingDelegations: true,
  activeAgents: 0,
  providers: [],
};

const pcOnline: DeviceView = {
  id: 'pc-1',
  name: 'Desktop PC',
  os: 'windows',
  isSelf: false,
  online: true,
  scope: 'full',
  acceptingDelegations: true,
  activeAgents: 2,
  lastSeenAt: 3000,
  providers: [{ driver: 'claude', availability: 'ready' }],
};

const macOnline: DeviceView = {
  id: 'mac-1',
  name: 'Studio Mac',
  os: 'darwin',
  isSelf: false,
  online: true,
  scope: 'full',
  acceptingDelegations: true,
  activeAgents: 0,
  lastSeenAt: 2000,
  providers: [{ driver: 'codex', availability: 'ready' }],
};

const serverOffline: DeviceView = {
  id: 'srv-1',
  name: 'Home Server',
  os: 'linux',
  isSelf: false,
  online: false,
  scope: 'full',
  acceptingDelegations: true,
  activeAgents: 0,
  lastSeenAt: 5000,
};

const boxOnline: DeviceView = {
  id: 'box-1',
  name: 'Linux Box',
  os: 'linux',
  isSelf: false,
  online: true,
  scope: 'full',
  acceptingDelegations: true,
  activeAgents: 1,
  lastSeenAt: 1000,
};

test('sortDevicesForMenu puts self first, then online peers, then offline peers', () => {
  const ordered = sortDevicesForMenu([serverOffline, boxOnline, pcOnline, self, macOnline]);
  assert.deepEqual(
    ordered.map((d) => d.id),
    ['self', 'pc-1', 'mac-1', 'box-1', 'srv-1'],
  );
});

test('hasLinkedPeers stays false with zero remote peers', () => {
  assert.equal(hasLinkedPeers([]), false);
  assert.equal(hasLinkedPeers([self]), false);
  assert.equal(hasLinkedPeers([self, serverOffline]), true);
});

test('splitDevicesForStrip hides when no peers exist and orders online first', () => {
  const empty = splitDevicesForStrip([self], '');
  assert.equal(empty.visible, false);
  assert.deepEqual(empty.inline, []);
  assert.deepEqual(empty.overflow, []);

  const strip = splitDevicesForStrip([self, serverOffline, boxOnline, pcOnline, macOnline], '');
  assert.equal(strip.visible, true);
  assert.deepEqual(
    strip.inline.map((d) => d.id),
    ['self', 'pc-1', 'mac-1'],
  );
  assert.deepEqual(
    strip.overflow.map((d) => d.id),
    ['box-1', 'srv-1'],
  );
});

test('splitDevicesForStrip keeps selected online peer visible inline', () => {
  const strip = splitDevicesForStrip([self, pcOnline, macOnline, boxOnline], 'box-1');
  assert.equal(strip.visible, true);
  assert.ok(strip.inline.some((d) => d.id === 'box-1'));
  assert.equal(strip.inline[0].id, 'self');
  assert.equal(strip.inline.length, 3);
  assert.equal(strip.overflow.length, 1);
});

test('isDeviceSelectable allows self and online peers only', () => {
  assert.equal(isDeviceSelectable(self), true);
  assert.equal(isDeviceSelectable(pcOnline), true);
  assert.equal(isDeviceSelectable(serverOffline), false);
});

test('resolveInitialHostId only auto-picks a ready online peer on thin laptops', () => {
  assert.equal(resolveInitialHostId([self, pcOnline], 1, ''), '');
  assert.equal(resolveInitialHostId([self, pcOnline], 0, ''), 'pc-1');
  assert.equal(resolveInitialHostId([self, serverOffline], 0, ''), '');
  assert.equal(resolveInitialHostId([self, pcOnline], 0, 'mac-1'), 'mac-1');
  assert.equal(
    resolveInitialHostId([self, { ...pcOnline, providers: [{ driver: 'claude', availability: 'missing' }] }], 0, ''),
    '',
  );
});

test('getSendBlockReason blocks offline or vanished remote peers without local fallback', () => {
  assert.deepEqual(getSendBlockReason([self, pcOnline], ''), { blocked: false });
  assert.deepEqual(getSendBlockReason([self, pcOnline], 'pc-1'), {
    blocked: false,
    hostName: 'Desktop PC',
  });
  assert.deepEqual(getSendBlockReason([self, serverOffline], 'srv-1'), {
    blocked: true,
    hostName: 'Home Server',
    reason: 'Home Server is offline',
  });
  assert.deepEqual(getSendBlockReason([self, pcOnline], 'deleted-id'), {
    blocked: true,
    hostName: 'Remote device',
    reason: 'Selected device is unavailable',
  });
});

test('normalizeGitRemote matches SSH, HTTPS, www, and .git variants', () => {
  assert.equal(normalizeGitRemote('git@github.com:Acme/Repo.git'), 'github.com/acme/repo');
  assert.equal(normalizeGitRemote('https://www.github.com/Acme/Repo.git/'), 'github.com/acme/repo');
  assert.equal(normalizeGitRemote('ssh://git@github.com/Acme/Repo'), 'github.com/acme/repo');
  assert.equal(normalizeGitRemote(''), '');
});

test('findMatchingProject and projectCorrelationKey match by normalized git remote', () => {
  const candidates = [
    { id: '1', name: 'local-only', path: '/Users/me/notes' },
    { id: '2', name: 'orchestrator', path: '/Users/me/orchestrator', gitRemote: 'git@github.com:Lirik/Orchestrator.git' },
  ];
  const matched = findMatchingProject(
    { path: 'C:\\Projects\\orchestrator', gitRemote: 'https://github.com/lirik/orchestrator' },
    candidates,
  );
  assert.equal(matched?.id, '2');
  assert.equal(
    findMatchingProject({ path: 'C:\\Users\\me\\notes' }, candidates),
    undefined,
  );
  assert.equal(
    projectCorrelationKey('pc-1', { path: 'C:\\Projects\\orchestrator', gitRemote: 'git@github.com:Lirik/Orchestrator.git' }),
    projectCorrelationKey('mac-1', { path: '/Users/me/orchestrator', gitRemote: 'https://github.com/lirik/orchestrator' }),
  );
  assert.notEqual(
    projectCorrelationKey('pc-1', { path: '/Users/me/notes' }),
    projectCorrelationKey('mac-1', { path: '/Users/me/notes' }),
  );
});

test('formatLastSeen produces clean relative labels', () => {
  assert.equal(formatLastSeen(undefined), 'Offline');
  assert.equal(formatLastSeen(Date.now() - 15_000), 'Last seen just now');
  assert.equal(formatLastSeen(Date.now() - 5 * 60_000), 'Last seen 5m ago');
  assert.equal(formatLastSeen(Date.now() - 3 * 3600_000), 'Last seen 3h ago');
  assert.equal(formatLastSeen(Date.now() - 2 * 86400_000), 'Last seen 2d ago');
});
