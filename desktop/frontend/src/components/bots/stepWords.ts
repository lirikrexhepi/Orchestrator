import type { RunEventModel } from './types';

const STEP_MAX = 60;

const SILENT_TOOLS = new Set([
  'todowrite',
  'taskcreate',
  'taskupdate',
  'taskget',
  'tasklist',
  'taskoutput',
  'taskstop',
  'exitplanmode',
  'toolsearch',
  'structuredoutput',
  'update_steps',
]);

function cut(text: string, max = STEP_MAX): string {
  const clean = text.replace(/\s+/g, ' ').trim();
  if (clean.length <= max) return clean;
  return `${clean.slice(0, max - 1).trimEnd()}…`;
}

function shortFileName(rawPath: string): string {
  const clean = rawPath.trim().replace(/\\/g, '/').replace(/\/+$/, '');
  const parts = clean.split('/').filter(Boolean);
  if (parts.length === 0) return '';
  const last = parts[parts.length - 1];
  const stem = last.split('.')[0]?.toLowerCase() || '';
  const generic = new Set(['index', 'main', 'mod', 'lib', 'page', 'types', 'utils', 'server']);
  if (parts.length >= 2 && generic.has(stem)) {
    return `${parts[parts.length - 2]}/${last}`;
  }
  return last;
}

/** Strips noisy shell wrappers (powershell -Command, bash -lc, cmd /c, leading cd ...) for clean UI display. */
export function readableCommand(raw: string): string {
  let cmd = raw.trim();
  if (!cmd) return '';
  const wrapperPatterns = [
    /^(?:powershell(?:\.exe)?|pwsh(?:\.exe)?)\s+(?:-[A-Za-z]+\s+)*-Command\s+["']?([\s\S]+?)["']?$/i,
    /^(?:cmd(?:\.exe)?)\s+\/c\s+["']?([\s\S]+?)["']?$/i,
    /^(?:\/bin\/)?(?:bash|zsh|sh)\s+-[a-z]*c\s+["']?([\s\S]+?)["']?$/i,
  ];
  for (const re of wrapperPatterns) {
    const m = cmd.match(re);
    if (m?.[1]) {
      cmd = m[1].trim();
      break;
    }
  }
  cmd = cmd.replace(/^cd\s+[^\s;&|]+\s*(?:&&|;)\s*/i, '').trim();
  return cmd;
}

function commandPhrase(raw: string): string {
  const cmd = readableCommand(raw);
  if (!cmd) return 'Running a command';
  const lower = cmd.toLowerCase();
  if (/^git\s+status\b/.test(lower)) return 'Checking git status';
  if (/^git\s+diff\b/.test(lower)) return 'Checking the diff';
  if (/^git\s+log\b/.test(lower)) return 'Reading git history';
  if (/^git\s+commit\b/.test(lower)) return 'Committing changes';
  if (/^git\s+push\b/.test(lower)) return 'Pushing branch';
  if (/^(go|npm|pnpm|yarn|bun|pytest|cargo|vitest|jest)\s+.*test\b/.test(lower)) return 'Running the tests';
  if (/^(npm|pnpm|yarn|bun|go|cargo)\s+.*build\b/.test(lower)) return 'Building the project';
  if (/^(go\s+vet|tsc|eslint|oxlint|ruff|clippy)\b/.test(lower)) return 'Running checks';
  return cut(`Running ${cmd}`);
}

/** Translates a raw bot tool call event into a concise, plain-English live typing step. */
export function stepWords(ev: RunEventModel): string | null {
  if (ev.kind !== 'tool_call') return null;
  const rawName = (ev.toolName || '').trim();
  const name = rawName.toLowerCase();
  if (!name || SILENT_TOOLS.has(name)) return null;
  const target = (ev.toolTarget || '').trim();

  if (name === 'bot_spawn_tasks') return 'Starting parallel tasks';
  if (name === 'bot_delegate') return target ? cut(`Asking ${target}`) : 'Delegating to a peer bot';
  if (name === 'bot_list_peers') return 'Checking peer bots';
  if (name === 'bot_list_tasks') return 'Checking task status';
  if (name === 'bot_remember') return 'Saving to memory';
  if (name === 'bot_get_config') return 'Checking settings';
  if (name === 'bot_update_config') return 'Updating settings';
  if (name === 'bot_exec_with_secrets') return commandPhrase(target);
  if (name === 'call_mcp_tool' || name.startsWith('mcp__')) {
    const serverMatch = target.match(/^([a-z0-9_-]+)[:/]/i) || rawName.match(/^mcp__([^_]+)__/i);
    if (serverMatch?.[1]) {
      const srv = serverMatch[1].replace(/[-_]+/g, ' ');
      const cap = srv.charAt(0).toUpperCase() + srv.slice(1);
      return cut(`Checking ${cap}`);
    }
    return 'Checking tools';
  }
  if (name === 'delegate_task') return target ? cut(`Starting task: ${target}`) : 'Starting a subagent task';
  if (name === 'list_threads' || name === 'search_threads') return 'Checking Orchestrator threads';
  if (name === 'read_thread') return 'Reading a thread';
  if (name === 'send_to_thread') return 'Messaging another thread';
  if (name === 'stop_thread') return 'Stopping another thread';
  if (name.startsWith('browser_')) {
    if (name === 'browser_open' || name === 'browser_navigate') return target ? cut(`Opening ${target}`) : 'Opening browser page';
    if (name === 'browser_screenshot') return 'Inspecting the page';
    if (name === 'browser_click' || name === 'browser_type') return 'Interacting with the page';
    return 'Using the browser';
  }

  if (/(^|_)(read|view|cat|get)_?file$|^read$/.test(name)) {
    const f = shortFileName(target);
    return f ? cut(`Reading ${f}`) : 'Reading a file';
  }
  if (/(^|_)(edit|write|patch|replace|create)_?file$|^edit$|^write$/.test(name)) {
    const f = shortFileName(target);
    return f ? cut(`Editing ${f}`) : 'Editing files';
  }
  if (/(grep|search|find|glob|ripgrep)/.test(name)) {
    return target ? cut(`Searching for “${target}”`) : 'Searching the codebase';
  }
  if (/(bash|shell|exec|command|terminal|powershell)/.test(name)) {
    return commandPhrase(target);
  }
  if (/(web|fetch|http)/.test(name)) {
    return target ? cut(`Fetching ${target}`) : 'Checking the web';
  }

  const label = rawName.replace(/^mcp__[^_]+__/, '').replace(/[_-]+/g, ' ').trim();
  return target ? cut(`${label}: ${target}`) : cut(`Running ${label}`);
}

/** Returns the newest plain-English step for a live run, or null when simply thinking. */
export function latestLiveStep(events: readonly RunEventModel[]): { step: string | null; toolCount: number } {
  let toolCount = 0;
  let step: string | null = null;
  for (const ev of events) {
    if (ev.kind === 'tool_call') {
      toolCount += 1;
      const phrase = stepWords(ev);
      if (phrase) step = phrase;
    }
  }
  return { step, toolCount };
}
