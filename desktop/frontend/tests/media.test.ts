import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  formatMediaSize,
  isVideoMedia,
  normalizeMediaBatch,
} from '../src/components/agent-session/media.ts';

test('normalizeMediaBatch keeps valid image and video items and deduplicates ids', () => {
  const batch = normalizeMediaBatch({
    caption: '  Preview shots  ',
    items: [
      { id: 'm1', path: 'C:\\a\\shot.png', name: 'shot.png', kind: 'image', mimeType: 'image/png', size: 1024 },
      { id: 'm1', path: 'C:\\a\\dup.png', name: 'dup.png', kind: 'image', mimeType: 'image/png', size: 1024 },
      { id: 'm2', path: 'C:\\a\\demo.mp4', name: 'demo.mp4', kind: 'video', mimeType: 'video/mp4', size: 2048 },
      { id: '', path: 'C:\\a\\bad.png', name: 'bad.png', kind: 'image', mimeType: 'image/png', size: 10 },
      { id: 'm3', path: 'C:\\a\\notes.txt', name: 'notes.txt', kind: 'text', mimeType: 'text/plain', size: 10 },
    ],
  });
  assert.ok(batch);
  assert.equal(batch.caption, 'Preview shots');
  assert.equal(batch.items.length, 2);
  assert.equal(batch.items[0].id, 'm1');
  assert.equal(batch.items[1].id, 'm2');
});

test('normalizeMediaBatch returns null when no valid items remain', () => {
  assert.equal(normalizeMediaBatch(undefined), null);
  assert.equal(normalizeMediaBatch({ items: [] }), null);
  assert.equal(
    normalizeMediaBatch({ items: [{ id: 'm1', path: '/a.txt', name: 'a.txt', kind: 'other', mimeType: 'text/plain', size: 1 }] }),
    null,
  );
});

test('isVideoMedia distinguishes videos from images', () => {
  assert.equal(isVideoMedia({ kind: 'video', mimeType: 'video/mp4', name: 'a.mp4' }), true);
  assert.equal(isVideoMedia({ kind: 'image', mimeType: 'video/webm', name: 'a.webm' }), true);
  assert.equal(isVideoMedia({ kind: 'image', mimeType: 'image/png', name: 'a.png' }), false);
});

test('formatMediaSize formats bytes, kilobytes, and megabytes', () => {
  assert.equal(formatMediaSize(0), '');
  assert.equal(formatMediaSize(512), '512 B');
  assert.equal(formatMediaSize(2048), '2.0 KB');
  assert.equal(formatMediaSize(3 * 1024 * 1024), '3.0 MB');
});
