import {useEffect, useLayoutEffect, useRef, useState} from 'react';
import {canRestoreDraft, createLocalDraft, parseLocalDraft, revertLocalDraftWrite, type LocalDraft, type LocalDraftWrite} from '../utils/local-draft';

export function downloadLocalDraft<T>(draft: LocalDraft<T>) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(draft, null, 2)], {type: 'application/json'}));
  const link = document.createElement('a'); link.href = url; link.download = '未保存的创作草稿.json'; link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** A local safety copy, never a second saved version or an automatic remote write. */
export function useLocalDraft<T>({storageKey, base, ready, dirty, value}: {storageKey: string; base: string; ready: boolean; dirty: boolean; value: T | null}) {
  const [draft, setDraft] = useState<LocalDraft<T> | null>(null);
  const [error, setError] = useState('');
  const inspected = useRef('');
  const observedBase = useRef('');
  const ownWrite = useRef<LocalDraftWrite | null>(null);
  useEffect(() => {
    if (!ready || inspected.current === storageKey) return;
    inspected.current = storageKey;
    try { setDraft(parseLocalDraft<T>(localStorage.getItem(storageKey), storageKey)); }
    catch { setError('无法读取本机草稿，请先保存修改再关闭窗口。'); }
  }, [ready, storageKey]);
  useLayoutEffect(() => {
    const identity = JSON.stringify([storageKey, base]);
    if (observedBase.current !== identity) { observedBase.current = identity; return; }
    if (!ready || inspected.current !== storageKey || !dirty || !value) return;
    try {
      const before = localStorage.getItem(storageKey);
      const stored = parseLocalDraft<T>(before, storageKey);
      const pending = draft ?? (stored?.previous ? {...stored.previous} : null);
      const written = JSON.stringify(createLocalDraft(storageKey, base, value, pending));
      const previous = ownWrite.current?.key === storageKey && ownWrite.current.written === before ? ownWrite.current.previous : before;
      localStorage.setItem(storageKey, written);
      ownWrite.current = {key: storageKey, written, previous};
      setError('');
    } catch { setError('本机草稿备份失败，请保存修改后再关闭窗口。'); }
  }, [storageKey, base, ready, dirty, value, draft]);
  function clear() {
    try { localStorage.removeItem(storageKey); ownWrite.current = null; setDraft(null); setError(''); }
    catch { setError('无法清除本机草稿，请核对保存版本后重试。'); }
  }
  function revertEdits() {
    const write = ownWrite.current;
    if (!write || write.key !== storageKey) return;
    try {
      if (revertLocalDraftWrite(localStorage, write)) {
        setDraft(parseLocalDraft<T>(write.previous, storageKey));
        setError('');
      }
      ownWrite.current = null;
    } catch { setError('本机草稿未更新，请核对已保存版本后重试。'); }
  }
  return {draft: draft?.key === storageKey ? draft : null, error, compatible: Boolean(draft && canRestoreDraft(draft, base)), clear, revertEdits, dismiss: () => setDraft(null)};
}

export function LocalDraftRecovery<T>({recovery, onRestore, busy = false}: {recovery: ReturnType<typeof useLocalDraft<T>>; onRestore: (value: T) => void | boolean; busy?: boolean}) {
  const {draft, error, compatible} = recovery;
  if (!draft && !error) return null;
  return <section className="local-draft-recovery" aria-label="本机草稿恢复">
    {error ? <p role="alert">{error}</p> : null}
    {draft ? <details key={`${draft.key}:${draft.savedAt}`} className="local-draft-options"><summary>未保存草稿 · 恢复选项</summary><p>{new Date(draft.savedAt).toLocaleString('zh-CN')} · {compatible ? '恢复后仍需保存，才会成为项目版本。' : '已保存版本发生变化，请下载草稿核对后手动合并。'}</p><div className="local-draft-actions flex flex-wrap gap-2">
      <button type="button" className="btn" disabled={busy || !compatible} onClick={() => {if (onRestore(draft.value) !== false) recovery.dismiss();}}>恢复到编辑器</button>
      <button type="button" className="btn" onClick={() => downloadLocalDraft(draft)}>下载草稿</button>
      {draft.previous ? <button type="button" className="btn" onClick={() => downloadLocalDraft(draft.previous!)}>下载较早草稿</button> : null}
      <button type="button" className="btn" disabled={busy} onClick={recovery.clear}>使用已保存版本</button>
    </div></details> : null}
  </section>;
}
