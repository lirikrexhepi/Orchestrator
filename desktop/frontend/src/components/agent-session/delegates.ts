import type { SubagentBlockData } from './types';

type DelegateState = Pick<SubagentBlockData, 'status' | 'isDelegate' | 'childThreadId' | 'endedAt'>;

export function runsInOwnThread(agent: DelegateState): boolean {
  return Boolean(agent.isDelegate && agent.childThreadId);
}

export function outlivesParentTurn(agent: DelegateState, eventKind: string): boolean {
  return eventKind !== 'session.stopped' && agent.status === 'running' && runsInOwnThread(agent);
}

export function onActivity(agent: DelegateState): Pick<SubagentBlockData, 'status' | 'endedAt'> {
  const wakes = agent.status === 'completed' || (agent.status === 'stopped' && runsInOwnThread(agent));
  return wakes ? { status: 'running', endedAt: undefined } : { status: agent.status, endedAt: agent.endedAt };
}
