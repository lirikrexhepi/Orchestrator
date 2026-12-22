import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  DETACHED_VIEWPORT,
  pickReusableSession,
  shouldCloseSessionOnUnmount,
} from '../src/components/browser/browserSessionLifecycle.ts';

test('detached viewport payload hides without collapsing to 1x1', () => {
  assert.equal(DETACHED_VIEWPORT.visible, false);
  assert.equal(DETACHED_VIEWPORT.width, 0);
  assert.equal(DETACHED_VIEWPORT.height, 0);
  assert.notEqual(DETACHED_VIEWPORT.width, 1);
  assert.notEqual(DETACHED_VIEWPORT.height, 1);
  assert.deepEqual(DETACHED_VIEWPORT.holes, []);
});

test('surface unmount never closes the backend browser session', () => {
  assert.equal(shouldCloseSessionOnUnmount(), false);
});

test('reuses matching backend session across chat switches instead of duplicating', () => {
  const tabs = [
    { id: 'tab-1', threadId: 'th-a' },
    { id: 'tab-2', threadId: 'th-a:custom' },
    { id: 'tab-3', threadId: 'th-b' },
  ];
  assert.deepEqual(pickReusableSession(tabs, 'th-a', 'default'), tabs[0]);
  assert.deepEqual(pickReusableSession(tabs, 'th-a', 'custom'), tabs[1]);
  assert.equal(pickReusableSession(tabs, 'th-c', 'default'), null);
  assert.deepEqual(pickReusableSession([{ id: 'tab-4', threadId: 'th-a:agent' }], 'th-a', 'default'), {
    id: 'tab-4',
    threadId: 'th-a:agent',
  });
  assert.equal(pickReusableSession(tabs, '', 'default'), null);
});
