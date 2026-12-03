type DraftSnapshot<T> = {schema: 'himind.local-draft.v1'; key: string; base: string; savedAt: string; value: T};
export type LocalDraft<T = unknown> = DraftSnapshot<T> & {previous?: DraftSnapshot<T>};

/** Keep the latest edit and one displaced recovery copy; never grow a history per keystroke. */
export function createLocalDraft<T>(key: string, base: string, value: T, pending: LocalDraft<T> | null, savedAt = new Date().toISOString()): LocalDraft<T> {
  const result: LocalDraft<T> = {schema: 'himind.local-draft.v1', key, base, savedAt, value};
  const previous = pending?.previous ?? pending;
  if (previous?.key === key && previous.value && typeof previous.value === 'object') {
    result.previous = {schema: previous.schema, key, base: previous.base, savedAt: previous.savedAt, value: previous.value};
  }
  return result;
}

export function draftStorageKey(workspace: string, object: string, section: string) {
  return `himind.local-draft:${JSON.stringify([workspace.replace(/\\/g, '/').toLowerCase(), object, section])}`;
}

export function parseLocalDraft<T>(raw: string | null, key: string): LocalDraft<T> | null {
  if (!raw) return null;
  try {
    const item = JSON.parse(raw);
    return item?.schema === 'himind.local-draft.v1' && item.key === key && typeof item.base === 'string' && typeof item.savedAt === 'string' && item.value && typeof item.value === 'object' ? item : null;
  } catch { return null; }
}

export function canRestoreDraft(draft: LocalDraft, base: string) { return draft.base === base; }

export type LocalDraftWrite = {key: string; written: string; previous: string | null};

/** Undo only this editor's safety copy, preserving a prior draft and concurrent writes. */
export function revertLocalDraftWrite(storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>, write: LocalDraftWrite) {
  if (storage.getItem(write.key) !== write.written) return false;
  if (write.previous === null) storage.removeItem(write.key);
  else storage.setItem(write.key, write.previous);
  return true;
}
