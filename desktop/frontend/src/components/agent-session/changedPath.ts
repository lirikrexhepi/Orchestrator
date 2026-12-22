export interface ChangedPathDisplay {
  dir: string;
  base: string;
  full: string;
}

const AGENT_DIR = /(?:^|\/)(\.(?:claude|gemini|codex|agents|antigravity|opencode|cursor))\/(.+)$/i;
const SLUGGED_DIR = /^[A-Za-z]--[^/]+\/(.+)$/;

function slashed(path: string): string {
  let out = path.trim().replace(/\\/g, '/');
  if (/^\/[A-Za-z]:\//.test(out)) out = out.slice(1);
  return out;
}

function trimTrailing(path: string): string {
  return path.length > 3 ? path.replace(/\/+$/, '') : path;
}

function relativeToWorkspace(path: string, cwd?: string): string | null {
  if (!cwd) return null;
  const root = trimTrailing(slashed(cwd));
  if (!root) return null;
  const windows = /^[A-Za-z]:/.test(root);
  const a = windows ? path.toLowerCase() : path;
  const b = windows ? root.toLowerCase() : root;
  const prefix = b.endsWith('/') ? b : `${b}/`;
  if (!a.startsWith(prefix)) return null;
  return path.slice(prefix.length);
}

function split(path: string): { dir: string; base: string } {
  const idx = path.lastIndexOf('/');
  if (idx < 0) return { dir: '', base: path };
  return { dir: path.slice(0, idx + 1), base: path.slice(idx + 1) };
}

export function formatChangedPath(filePath: string, workspaceCwd?: string): ChangedPathDisplay {
  const full = filePath;
  const path = slashed(filePath);
  const relative = relativeToWorkspace(path, workspaceCwd);
  if (relative) return { ...split(relative), full };
  const isAbsolute = /^(?:[A-Za-z]:\/|\/)/.test(path);
  if (!isAbsolute) {
    const slugged = SLUGGED_DIR.exec(path);
    if (slugged) {
      const rest = slugged[1].split('/').filter(Boolean);
      const base = rest[rest.length - 1] ?? '';
      const tail = rest.length > 1 ? rest.slice(-2, -1)[0] : '';
      return { dir: tail ? `…/${tail}/` : '…/', base, full };
    }
    return { ...split(path), full };
  }
  const agent = AGENT_DIR.exec(path);
  if (agent) {
    const rest = agent[2].split('/').filter(Boolean);
    const tail = rest.length > 2 ? `…/${rest.slice(-2, -1)[0]}` : rest.slice(0, -1).join('/');
    const base = rest[rest.length - 1] ?? '';
    const middle = tail ? `${tail}/` : '';
    return { dir: `~/${agent[1]}/${middle}`, base, full };
  }
  return { dir: '', base: split(path).base, full };
}
