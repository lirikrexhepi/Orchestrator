import { test } from 'node:test';
import assert from 'node:assert/strict';
import { onActivity, outlivesParentTurn } from '../src/components/agent-session/delegates.ts';

const delegate = { status: 'running', isDelegate: true, childThreadId: 'task-2' } as const;

test('a delegated thread keeps running when its parent gets a new message', () => {
  assert.equal(outlivesParentTurn(delegate, 'turn.completed'), true);
  assert.equal(outlivesParentTurn(delegate, 'turn.failed'), true);
  assert.equal(outlivesParentTurn(delegate, 'session.stopped'), false);
});

test('an in-process subagent still stops with its parent', () => {
  assert.equal(outlivesParentTurn({ status: 'running' }, 'turn.completed'), false);
});

test('activity wakes a delegate that was marked stopped, but not a stopped subagent', () => {
  assert.deepEqual(onActivity({ ...delegate, status: 'stopped', endedAt: 5 }), { status: 'running', endedAt: undefined });
  assert.deepEqual(onActivity({ status: 'stopped', endedAt: 5 }), { status: 'stopped', endedAt: 5 });
  assert.deepEqual(onActivity({ status: 'completed', endedAt: 5 }), { status: 'running', endedAt: undefined });
});
