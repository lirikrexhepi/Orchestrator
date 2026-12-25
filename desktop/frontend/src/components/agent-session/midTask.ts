import type { AgentStreamBlock } from './types';

const WORK = new Set<AgentStreamBlock['type']>(['thinking', 'tool_group', 'tool_bash', 'tool_search', 'tool_edit']);
const PASSIVE = new Set<AgentStreamBlock['type']>(['notice', 'subagent', 'media', 'tool_todo', 'tool_plan']);

export function midTaskReplyIds(blocks: AgentStreamBlock[]): Set<string> {
  const replies = new Set<string>();
  let working = false;
  let awaiting = false;
  for (const block of blocks) {
    if (block.type === 'user') {
      awaiting = awaiting || working;
      working = false;
    } else if (WORK.has(block.type)) {
      working = true;
    } else if (block.type === 'text') {
      if (awaiting && !block.variant) replies.add(block.id);
      awaiting = false;
      working = Boolean(block.isStreaming);
    } else if (!PASSIVE.has(block.type)) {
      working = false;
    }
  }
  return replies;
}
