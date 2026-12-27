import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  createScopedAttachmentManager,
  formatAttachmentError,
  inspectTransferForAttachments,
  type ComposerAttachment,
} from '../src/components/common/attachmentLogic.ts';

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function makeFile(name: string, type = 'image/png', size = 1024): File {
  return new File([new Uint8Array(size)], name, { type });
}

test('waitUntilReady waits for multiple slow images and delivers all in order', async () => {
  const saves = new Map<string, ReturnType<typeof deferred<ComposerAttachment>>>();
  const mgr = createScopedAttachmentManager({
    save: async (file) => {
      const d = deferred<ComposerAttachment>();
      saves.set(file.name, d);
      return d.promise;
    },
    discard: () => {},
    createPreviewUrl: (file) => `blob:${file.name}`,
  });

  const acceptPromise = mgr.accept('chat:a', [
    makeFile('first.png'),
    makeFile('second.png'),
  ]);

  const initial = mgr.getItems('chat:a');
  assert.equal(initial.length, 2);
  assert.equal(initial[0].pending, true);
  assert.equal(initial[0].previewUrl, 'blob:first.png');
  assert.equal(mgr.isBusy('chat:a'), true);

  const readyPromise = mgr.waitUntilReady('chat:a');
  // Resolve second before first to verify slot ordering is preserved.
  saves.get('second.png')!.resolve({ id: 'att-2', name: 'second.png', path: '/tmp/2.png', mime: 'image/png', size: 1024 });
  await Promise.resolve();
  assert.equal(mgr.isBusy('chat:a'), true);

  saves.get('first.png')!.resolve({ id: 'att-1', name: 'first.png', path: '/tmp/1.png', mime: 'image/png', size: 1024 });
  const ready = await readyPromise;
  await acceptPromise;

  assert.equal(ready.hadFailures, false);
  assert.equal(ready.error, null);
  assert.deepEqual(ready.items.map((item) => item.id), ['att-1', 'att-2']);
  assert.equal(mgr.isBusy('chat:a'), false);
});

test('removing a pending placeholder mid-save discards the saved file when it completes', async () => {
  const d = deferred<ComposerAttachment>();
  const discarded: string[] = [];
  const revoked: string[] = [];
  const mgr = createScopedAttachmentManager({
    save: () => d.promise,
    discard: (id) => discarded.push(id),
    createPreviewUrl: () => 'blob:temp',
    revokePreviewUrl: (url) => revoked.push(url),
  });

  const acceptPromise = mgr.accept('chat:b', [makeFile('cancel.png')]);
  const pendingId = mgr.getItems('chat:b')[0].id;
  mgr.remove('chat:b', pendingId);
  assert.equal(mgr.getItems('chat:b').length, 0);

  d.resolve({ id: 'att-cancel', name: 'cancel.png', path: '/tmp/c.png', mime: 'image/png', size: 128 });
  const ready = await mgr.waitUntilReady('chat:b');
  await acceptPromise;

  assert.equal(ready.items.length, 0);
  assert.deepEqual(discarded, ['att-cancel']);
  assert.deepEqual(revoked, ['blob:temp']);
});

test('oversized failure removes placeholder, records clear error, and keeps valid sibling', async () => {
  const mgr = createScopedAttachmentManager({
    save: async (file) => {
      if (file.name === 'huge.png') {
        throw new Error('attachment is too large');
      }
      return { id: 'att-ok', name: file.name, path: `/tmp/${file.name}`, mime: file.type, size: file.size };
    },
    discard: () => {},
  });

  await mgr.accept('chat:c', [makeFile('huge.png'), makeFile('ok.png')]);
  const ready = await mgr.waitUntilReady('chat:c');

  assert.equal(ready.items.length, 1);
  assert.equal(ready.items[0].id, 'att-ok');
  assert.match(mgr.getError('chat:c') || '', /huge\.png is too large \(max 24 MB\)/);
  assert.equal(formatAttachmentError('empty.png', new Error('attachment is empty')), 'empty.png is empty');

  const d = deferred<ComposerAttachment>();
  const mgr2 = createScopedAttachmentManager({
    save: async () => d.promise,
    discard: () => {},
  });
  void mgr2.accept('chat:fail', [makeFile('too-big.png')]);
  const waitFail = mgr2.waitUntilReady('chat:fail');
  d.reject(new Error('attachment is too large'));
  const failResult = await waitFail;
  assert.equal(failResult.hadFailures, true);
  assert.match(failResult.error || '', /too-big\.png is too large \(max 24 MB\)/);
});

test('switching scope mid-save keeps saved attachment on original scope', async () => {
  const d = deferred<ComposerAttachment>();
  const mgr = createScopedAttachmentManager({
    save: () => d.promise,
    discard: () => {},
  });

  const p = mgr.accept('chat:one', [makeFile('shot.png')]);
  assert.equal(mgr.getItems('chat:two').length, 0);

  d.resolve({ id: 'att-one', name: 'shot.png', path: '/tmp/shot.png', mime: 'image/png', size: 512 });
  await p;

  assert.equal(mgr.getItems('chat:one').length, 1);
  assert.equal(mgr.getItems('chat:one')[0].id, 'att-one');
  assert.equal(mgr.getItems('chat:two').length, 0);
});

test('inspectTransferForAttachments explains web image drops without flagging plain text pastes', () => {
  const webDrop = inspectTransferForAttachments(
    {
      items: [],
      files: [],
      types: ['text/html', 'text/uri-list'],
      getData: (fmt) => {
        if (fmt === 'text/html') return '<img src="https://example.com/a.png">';
        if (fmt === 'text/uri-list') return 'https://example.com/a.png';
        return '';
      },
    },
    'drop',
  );
  assert.equal(webDrop.files.length, 0);
  assert.ok(webDrop.unusableReason);

  const plainPaste = inspectTransferForAttachments(
    {
      items: [],
      files: [],
      types: ['text/plain'],
      getData: (fmt) => (fmt === 'text/plain' ? 'hello world' : ''),
    },
    'paste',
  );
  assert.equal(plainPaste.files.length, 0);
  assert.equal(plainPaste.unusableReason, null);

  const htmlImgOnlyPaste = inspectTransferForAttachments(
    {
      items: [],
      files: [],
      types: ['text/html'],
      getData: (fmt) => (fmt === 'text/html' ? '<img src="https://example.com/a.png">' : ''),
    },
    'paste',
  );
  assert.ok(htmlImgOnlyPaste.unusableReason);
});
