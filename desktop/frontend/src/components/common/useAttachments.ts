import { useCallback, useEffect, useState } from 'react';
import {
  ChooseAttachments,
  DiscardAttachment,
  SaveAttachment,
} from '../../../wailsjs/go/main/App';
import { attachments as models, domain } from '../../../wailsjs/go/models';
import { CHAT_REF_MIME, ChatDragPayload, chatRefPath } from './chatDrag';
import {
  createScopedAttachmentManager,
  inspectTransferForAttachments,
  type ComposerAttachment,
  type WaitReadyResult,
} from './attachmentLogic';

export type Attachment = ComposerAttachment;
export { inspectTransferForAttachments };

export interface AttachmentsState {
  items: Attachment[];
  error: string | null;
  isBusy: boolean;
  browse: () => Promise<void>;
  accept: (files: File[]) => Promise<void>;
  remove: (id: string) => void;
  clear: () => void;
  release: () => void;
  clearError: () => void;
  reportError: (message: string) => void;
  waitUntilReady: () => Promise<WaitReadyResult>;
  toRefs: () => domain.FileRef[];
  addChat: (chat: ChatDragPayload) => void;
}

function encode(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(reader.error ?? new Error('could not read file'));
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.readAsDataURL(file);
  });
}

const attachmentManager = createScopedAttachmentManager({
  save: async (file) => SaveAttachment(file.name, file.type, await encode(file)),
  discard: (id) => {
    void DiscardAttachment(id);
  },
  createPreviewUrl: (file) => {
    if (typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') return undefined;
    try {
      return URL.createObjectURL(file);
    } catch {
      return undefined;
    }
  },
  revokePreviewUrl: (url) => {
    if (typeof URL === 'undefined' || typeof URL.revokeObjectURL !== 'function') return;
    try {
      URL.revokeObjectURL(url);
    } catch {
      // ignore revoke errors
    }
  },
});

let anonymousScopeSeq = 0;

export function useAttachments(scopeKey?: string): AttachmentsState {
  const [fallbackScope] = useState(() => {
    anonymousScopeSeq += 1;
    return `__anon_${anonymousScopeSeq}`;
  });
  const scope = scopeKey || fallbackScope;

  const [, setVersion] = useState(0);

  useEffect(() => {
    return attachmentManager.subscribe((changedScope) => {
      if (changedScope === scope) {
        setVersion((v) => v + 1);
      }
    });
  }, [scope]);

  const items = attachmentManager.getItems(scope);
  const error = attachmentManager.getError(scope);
  const isBusy = attachmentManager.isBusy(scope);

  const accept = useCallback(
    async (files: File[]) => {
      if (files.length === 0) return;
      attachmentManager.setError(scope, null);
      await attachmentManager.accept(scope, files);
    },
    [scope],
  );

  const browse = useCallback(async () => {
    attachmentManager.bumpBusy(scope, 1);
    try {
      const chosen = await ChooseAttachments();
      if (chosen?.length) attachmentManager.appendItems(scope, chosen);
      attachmentManager.setError(scope, null);
    } catch (cause) {
      attachmentManager.setError(scope, cause instanceof Error ? cause.message : String(cause));
    } finally {
      attachmentManager.bumpBusy(scope, -1);
    }
  }, [scope]);

  const remove = useCallback(
    (id: string) => {
      attachmentManager.remove(scope, id);
    },
    [scope],
  );

  const addChat = useCallback(
    (chat: ChatDragPayload) => {
      const id = `chat:${chat.workspaceId}/${chat.threadId}`;
      attachmentManager.addItem(
        scope,
        models.Attachment.createFrom({
          id,
          name: chat.title,
          path: chatRefPath(chat),
          mime: CHAT_REF_MIME,
          size: 0,
        }),
      );
    },
    [scope],
  );

  const clear = useCallback(() => {
    attachmentManager.clear(scope);
  }, [scope]);

  const release = useCallback(() => {
    attachmentManager.release(scope);
  }, [scope]);

  const clearError = useCallback(() => {
    attachmentManager.setError(scope, null);
  }, [scope]);

  const reportError = useCallback(
    (message: string) => {
      attachmentManager.setError(scope, message);
    },
    [scope],
  );

  const waitUntilReady = useCallback(() => attachmentManager.waitUntilReady(scope), [scope]);

  const toRefs = useCallback(
    () =>
      attachmentManager
        .getItems(scope)
        .filter((item) => !item.pending)
        .map((item) => domain.FileRef.createFrom({ path: item.path, mime: item.mime })),
    [scope],
  );

  return {
    items,
    error,
    isBusy,
    browse,
    accept,
    remove,
    clear,
    release,
    clearError,
    reportError,
    waitUntilReady,
    toRefs,
    addChat,
  };
}

export function filesFromTransfer(data: DataTransfer | null): File[] {
  return inspectTransferForAttachments(data, 'paste').files;
}
