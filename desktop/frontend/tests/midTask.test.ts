import { test } from 'node:test';
import assert from 'node:assert/strict';
import { midTaskReplyIds } from '../src/components/agent-session/midTask.ts';
import type { AgentStreamBlock } from '../src/components/agent-session/types.ts';

const user = (id: string) => ({ type: 'user', id, content: 'q' }) as AgentStreamBlock;
const text = (id: string) => ({ type: 'text', id, content: 'a' }) as AgentStreamBlock;
const work = (id: string) => ({ type: 'thinking', id, isThinking: false, thoughtText: 't' }) as AgentStreamBlock;

test('marks only the first reply after a message sent mid-task', () => {
  const ids = midTaskReplyIds([user('u1'), work('w1'), user('u2'), work('w2'), text('a1'), work('w3'), text('a2')]);
  assert.deepEqual([...ids], ['a1']);
});

test('leaves normal back and forth alone', () => {
  assert.equal(midTaskReplyIds([user('u1'), work('w1'), text('a1'), user('u2'), text('a2')]).size, 0);
});

test('two quick mid-task messages share one reply', () => {
  assert.deepEqual([...midTaskReplyIds([user('u1'), work('w1'), user('u2'), user('u3'), text('a1')])], ['a1']);
});
