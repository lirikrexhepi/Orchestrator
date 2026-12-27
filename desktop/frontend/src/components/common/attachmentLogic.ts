export interface ComposerAttachment {
  id: string;
  name: string;
  path: string;
  mime?: string;
  size: number;
  temporary?: boolean;
  pending?: boolean;
  previewUrl?: string;
}

export interface TransferItemLike {
  kind: string;
  getAsFile: () => File | null;
}

export interface TransferLike {
  items?: ArrayLike<TransferItemLike> | null;
  files?: ArrayLike<File> | null;
  types?: ArrayLike<string> | null;
  getData?: (format: string) => string;
}

export interface TransferInspection {
  files: File[];
  unusableReason: string | null;
}

export interface WaitReadyResult {
  items: ComposerAttachment[];
  hadFailures: boolean;
  error: string | null;
}

export interface AcceptResult {
  saved: ComposerAttachment[];
  failed: string[];
}

export interface ScopedAttachmentManagerDeps {
  save: (file: File) => Promise<ComposerAttachment>;
  discard: (id: string) => void;
  createPreviewUrl?: (file: File) => string | undefined;
  revokePreviewUrl?: (url: string) => void;
}

export function formatAttachmentError(name: string, cause: unknown): string {
  const label = name.trim() || 'file';
  const raw = cause instanceof Error ? cause.message : String(cause ?? '');
  const lower = raw.toLowerCase();
  if (lower.includes('too large')) {
    return `${label} is too large (max 24 MB)`;
  }
  if (lower.includes('empty')) {
    return `${label} is empty`;
  }
  return raw ? `${label}: ${raw}` : `Couldn't attach ${label}`;
}

export function inspectTransferForAttachments(
  data: TransferLike | null,
  kind: 'paste' | 'drop',
): TransferInspection {
  if (!data) return { files: [], unusableReason: null };

  const files: File[] = [];
  if (data.items) {
    for (let i = 0; i < data.items.length; i += 1) {
      const item = data.items[i];
      if (!item || item.kind !== 'file') continue;
      const file = item.getAsFile();
      if (file) files.push(file);
    }
  }
  if (files.length === 0 && data.files) {
    for (let i = 0; i < data.files.length; i += 1) {
      const file = data.files[i];
      if (file) files.push(file);
    }
  }
  if (files.length > 0) {
    return { files, unusableReason: null };
  }

  const types = new Set<string>();
  if (data.types) {
    for (let i = 0; i < data.types.length; i += 1) {
      types.add(String(data.types[i]));
    }
  }
  const readData = (format: string): string => {
    try {
      return data.getData ? data.getData(format) || '' : '';
    } catch {
      return '';
    }
  };
  const html = readData('text/html');
  const plain = readData('text/plain').trim();
  const hasImgHtml = /<img\b/i.test(html);
  const hasFilesType = types.has('Files');
  const hasUriList = types.has('text/uri-list');

  if (kind === 'drop') {
    if (hasFilesType || hasUriList || hasImgHtml) {
      return {
        files: [],
        unusableReason: "Couldn't attach image from that web page. Copy the image or save it first.",
      };
    }
    return { files: [], unusableReason: null };
  }

  if (hasFilesType || (hasImgHtml && !plain)) {
    return {
      files: [],
      unusableReason: 'Clipboard has no usable image file. Copy the image directly or save it first.',
    };
  }
  return { files: [], unusableReason: null };
}

export function createScopedAttachmentManager(deps: ScopedAttachmentManagerDeps) {
  let seq = 0;
  const itemsByScope = new Map<string, ComposerAttachment[]>();
  const errorsByScope = new Map<string, string | null>();
  const pendingPromises = new Map<string, Set<Promise<void>>>();
  const busyCounts = new Map<string, number>();
  const removedPendingIds = new Set<string>();
  const failedDuringBatch = new Map<string, boolean>();
  const listeners = new Set<(scope: string) => void>();

  const emit = (scope: string) => {
    for (const listener of listeners) {
      listener(scope);
    }
  };

  const getItems = (scope: string): ComposerAttachment[] => itemsByScope.get(scope) ?? [];

  const setItems = (scope: string, next: ComposerAttachment[]) => {
    if (next.length > 0) {
      itemsByScope.set(scope, next);
    } else {
      itemsByScope.delete(scope);
    }
    emit(scope);
  };

  const getError = (scope: string): string | null => errorsByScope.get(scope) ?? null;

  const setError = (scope: string, message: string | null) => {
    if (message) {
      errorsByScope.set(scope, message);
    } else {
      errorsByScope.delete(scope);
    }
    emit(scope);
  };

  const isBusy = (scope: string): boolean => {
    const count = busyCounts.get(scope) ?? 0;
    const promises = pendingPromises.get(scope);
    return count > 0 || Boolean(promises && promises.size > 0);
  };

  const bumpBusy = (scope: string, delta: number) => {
    const next = Math.max(0, (busyCounts.get(scope) ?? 0) + delta);
    if (next === 0) {
      busyCounts.delete(scope);
    } else {
      busyCounts.set(scope, next);
    }
    emit(scope);
  };

  const revokeIfNeeded = (item?: ComposerAttachment) => {
    if (item?.previewUrl && deps.revokePreviewUrl) {
      deps.revokePreviewUrl(item.previewUrl);
    }
  };

  const subscribe = (listener: (scope: string) => void): (() => void) => {
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  };

  const accept = (scope: string, files: File[]): Promise<AcceptResult> => {
    if (files.length === 0) {
      return Promise.resolve({ saved: [], failed: [] });
    }

    const placeholders: Array<{ id: string; file: File; previewUrl?: string }> = files.map((file) => {
      seq += 1;
      const id = `pending-${seq}`;
      const previewUrl =
        file.type?.startsWith('image/') && deps.createPreviewUrl ? deps.createPreviewUrl(file) : undefined;
      return { id, file, previewUrl };
    });

    const initialItems: ComposerAttachment[] = placeholders.map((p) => ({
      id: p.id,
      name: p.file.name || 'file',
      path: '',
      mime: p.file.type || undefined,
      size: p.file.size || 0,
      pending: true,
      previewUrl: p.previewUrl,
    }));

    setItems(scope, [...getItems(scope), ...initialItems]);
    bumpBusy(scope, 1);

    let set = pendingPromises.get(scope);
    if (!set) {
      set = new Set();
      pendingPromises.set(scope, set);
    }

    const saved: ComposerAttachment[] = [];
    const failed: string[] = [];
    let donePromise: Promise<void> | undefined;

    const work = (async () => {
      try {
        await Promise.all(
          placeholders.map(async (placeholder) => {
            try {
              const result = await deps.save(placeholder.file);
              if (removedPendingIds.has(placeholder.id)) {
                removedPendingIds.delete(placeholder.id);
                deps.discard(result.id);
                return;
              }
              const current = getItems(scope);
              const idx = current.findIndex((item) => item.id === placeholder.id);
              if (idx >= 0) {
                revokeIfNeeded(current[idx]);
                const updated = current.slice();
                updated[idx] = { ...result, pending: false };
                setItems(scope, updated);
              } else {
                revokeIfNeeded({
                  id: placeholder.id,
                  name: placeholder.file.name,
                  path: '',
                  size: 0,
                  previewUrl: placeholder.previewUrl,
                });
                deps.discard(result.id);
                return;
              }
              saved.push(result);
            } catch (cause) {
              if (removedPendingIds.has(placeholder.id)) {
                removedPendingIds.delete(placeholder.id);
                return;
              }
              const current = getItems(scope);
              const target = current.find((item) => item.id === placeholder.id);
              revokeIfNeeded(target ?? {
                id: placeholder.id,
                name: placeholder.file.name,
                path: '',
                size: 0,
                previewUrl: placeholder.previewUrl,
              });
              setItems(
                scope,
                current.filter((item) => item.id !== placeholder.id),
              );
              failed.push(formatAttachmentError(placeholder.file.name, cause));
            }
          }),
        );

        if (failed.length > 0) {
          failedDuringBatch.set(scope, true);
          const existing = getError(scope);
          const merged = existing ? `${existing}\n${failed.join('\n')}` : failed.join('\n');
          setError(scope, merged);
        }
      } finally {
        const scopeSet = pendingPromises.get(scope);
        if (scopeSet && donePromise) {
          scopeSet.delete(donePromise);
          if (scopeSet.size === 0) {
            pendingPromises.delete(scope);
          }
        }
        bumpBusy(scope, -1);
      }
    })();

    donePromise = work.then(() => undefined);
    set.add(donePromise);

    return work.then(() => ({ saved, failed }));
  };

  const waitUntilReady = async (scope: string): Promise<WaitReadyResult> => {
    failedDuringBatch.delete(scope);
    while (true) {
      const scopeSet = pendingPromises.get(scope);
      if (!scopeSet || scopeSet.size === 0) break;
      await Promise.all(Array.from(scopeSet));
    }
    const hadFailures = Boolean(failedDuringBatch.get(scope));
    failedDuringBatch.delete(scope);
    return {
      items: getItems(scope).filter((item) => !item.pending),
      hadFailures,
      error: getError(scope),
    };
  };

  const remove = (scope: string, id: string) => {
    const current = getItems(scope);
    const target = current.find((item) => item.id === id);
    if (target?.pending) {
      removedPendingIds.add(id);
    }
    revokeIfNeeded(target);
    setItems(
      scope,
      current.filter((item) => item.id !== id),
    );
    if (!target?.pending && !id.startsWith('chat:')) {
      deps.discard(id);
    }
  };

  const addItem = (scope: string, item: ComposerAttachment) => {
    const current = getItems(scope);
    if (current.some((existing) => existing.id === item.id)) return;
    setItems(scope, [...current, item]);
  };

  const appendItems = (scope: string, nextItems: ComposerAttachment[]) => {
    if (nextItems.length === 0) return;
    setItems(scope, [...getItems(scope), ...nextItems]);
  };

  const clear = (scope: string) => {
    const current = getItems(scope);
    for (const item of current) {
      if (item.pending) {
        removedPendingIds.add(item.id);
      } else if (!item.id.startsWith('chat:')) {
        deps.discard(item.id);
      }
      revokeIfNeeded(item);
    }
    setItems(scope, []);
    setError(scope, null);
    failedDuringBatch.delete(scope);
  };

  const release = (scope: string) => {
    const current = getItems(scope);
    for (const item of current) {
      if (item.pending) {
        removedPendingIds.add(item.id);
      }
      revokeIfNeeded(item);
    }
    setItems(scope, []);
    setError(scope, null);
    failedDuringBatch.delete(scope);
  };

  return {
    getItems,
    getError,
    isBusy,
    bumpBusy,
    setError,
    subscribe,
    accept,
    waitUntilReady,
    remove,
    addItem,
    appendItems,
    clear,
    release,
  };
}
