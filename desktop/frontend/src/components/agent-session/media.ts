export interface MediaItemData {
  id: string;
  path: string;
  name: string;
  kind: 'image' | 'video';
  mimeType: string;
  size: number;
}

export interface MediaBatchData {
  items: MediaItemData[];
  caption?: string;
}

export function normalizeMediaBatch(raw: unknown): MediaBatchData | null {
  if (!raw || typeof raw !== 'object') return null;
  const obj = raw as { items?: unknown; caption?: unknown };
  if (!Array.isArray(obj.items)) return null;
  const seen = new Set<string>();
  const items: MediaItemData[] = [];
  for (const entry of obj.items) {
    if (!entry || typeof entry !== 'object') continue;
    const item = entry as Record<string, unknown>;
    const id = typeof item.id === 'string' ? item.id.trim() : '';
    const path = typeof item.path === 'string' ? item.path.trim() : '';
    const name = typeof item.name === 'string' && item.name.trim() ? item.name.trim() : path.split(/[/\\]/).pop() || '';
    const kind = item.kind === 'video' ? 'video' : item.kind === 'image' ? 'image' : '';
    const mimeType = typeof item.mimeType === 'string' ? item.mimeType.trim() : '';
    const size = typeof item.size === 'number' && Number.isFinite(item.size) && item.size >= 0 ? item.size : 0;
    if (!id || !path || !name || !kind || seen.has(id)) continue;
    seen.add(id);
    items.push({ id, path, name, kind, mimeType, size });
  }
  if (items.length === 0) return null;
  const caption = typeof obj.caption === 'string' ? obj.caption.trim() : '';
  return caption ? { items, caption } : { items };
}

export function isVideoMedia(item: { kind?: string; mimeType?: string; name?: string }): boolean {
  if (item.kind === 'video') return true;
  if (item.mimeType && item.mimeType.toLowerCase().startsWith('video/')) return true;
  return /\.(?:mp4|webm|mov)$/i.test(item.name || '');
}

export function formatMediaSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
