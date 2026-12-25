import type { AgentStreamBlock } from './types';

const VIEWABLE = /^[^\n"'<>|*?]{1,400}\.(?:mp4|webm|mov|png|jpe?g|gif|webp|svg|pdf|html?)$/i;
const ABSOLUTE = /^(?:[A-Za-z]:[\\/]|\/)/;

export function viewableFile(code: string): string | null {
  const text = code.trim();
  if (!VIEWABLE.test(text) || /^[a-z][a-z0-9+.-]+:\/\//i.test(text)) return null;
  if (/^\.[a-z0-9]+$/i.test(text) || (/\s/.test(text) && !ABSOLUTE.test(text))) return null;
  return text;
}

export function nativePath(path: string): string {
  const drive = path.match(/^\/([A-Za-z])\/(.*)$/);
  return drive ? `${drive[1].toUpperCase()}:\\${drive[2].replace(/\//g, '\\')}` : path;
}

function mentions(block: AgentStreamBlock): string[] {
  switch (block.type) {
    case 'text':
      return [block.content];
    case 'tool_bash':
      return [block.command, block.output ?? ''];
    case 'tool_edit':
      return [block.filePath];
    case 'tool_group':
      return block.items.flatMap((item) => [item.target, item.details ?? '']);
    case 'media':
      return block.items.map((item) => item.path);
    default:
      return [];
  }
}

export function locateFile(blocks: AgentStreamBlock[], file: string): string {
  if (ABSOLUTE.test(file)) return nativePath(file);
  const tail = file
    .replace(/^\.[\\/]/, '')
    .split(/[\\/]+/)
    .map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
    .join('[\\\\/]+');
  const pattern = new RegExp(`(?:[A-Za-z]:[\\\\/]|/[A-Za-z]/)(?:[^\\n"'\`<>|*?:;]*[\\\\/])?${tail}(?![\\w.-])`, 'gi');
  for (let index = blocks.length - 1; index >= 0; index--) {
    for (const text of mentions(blocks[index])) {
      const found = text.match(pattern);
      if (found) return nativePath(found[found.length - 1]).replace(/\\{2,}/g, '\\');
    }
  }
  return file;
}
