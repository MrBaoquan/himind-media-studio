import {createContext, useCallback, useContext, useEffect, useId, useRef, useState} from 'react';
import type {ReactNode} from 'react';
import {createPortal} from 'react-dom';
import {AlertTriangle, X} from 'lucide-react';
import {resolveEditorLeave, type EditorSession, type LeaveChoice} from '../utils/navigation-decision';

type SessionHandle = {current: EditorSession};
type GuardContext = {
  register: (session: SessionHandle) => () => void;
  navigate: (action: () => void | Promise<void>) => Promise<boolean>;
};
const NavigationContext = createContext<GuardContext | null>(null);

export function useNavigationGuard() {
  const guard = useContext(NavigationContext);
  if (!guard) throw new Error('NavigationGuardProvider is required');
  return guard;
}

export function useEditorNavigationGuard(session: EditorSession) {
  const {register} = useNavigationGuard();
  const source = useId();
  const protectedEdit = Boolean(session.dirty || session.busy);
  useEffect(() => {
    void window.HiMindView?.setDirty?.(protectedEdit, source).catch(console.error);
  }, [protectedEdit, source]);
  useEffect(() => () => {
    void window.HiMindView?.setDirty?.(false, source).catch(console.error);
  }, [source]);
  const handle = useRef(session);
  handle.current = session;
  useEffect(() => register(handle), [register]);
}

export function NavigationGuardProvider({children}: {children: ReactNode}) {
  const editorRef = useRef<SessionHandle | null>(null);
  const pendingRef = useRef<{session: SessionHandle; action: () => void | Promise<void>; resolve: (result: boolean) => void} | null>(null);
  const [label, setLabel] = useState('');
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [error, setError] = useState('');
  const dialogRef = useRef<HTMLElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const returnFocusRef = useRef<HTMLElement | null>(null);
  const titleId = useId();
  const messageId = useId();
  const register = useCallback((session: SessionHandle) => {
    editorRef.current = session;
    return () => { if (editorRef.current === session) editorRef.current = null; };
  }, []);
  const navigate = useCallback(async (action: () => void | Promise<void>) => {
    if (pendingRef.current) return false;
    const session = editorRef.current;
    if (!session?.current.dirty && !session?.current.busy) { await action(); return true; }
    returnFocusRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setError('');
    setLabel(session.current.label);
    return new Promise<boolean>((resolve) => { pendingRef.current = {session, action, resolve}; });
  }, []);
  async function choose(choice: LeaveChoice) {
    if (savingRef.current || !pendingRef.current) return;
    const request = pendingRef.current;
    if (choice === 'cancel') {
      pendingRef.current = null;
      setLabel('');
      request.resolve(false);
      requestAnimationFrame(() => returnFocusRef.current?.focus());
      return;
    }
    if (request.session.current.busy) { setError('当前操作尚未结束，请稍后再继续。'); return; }
    savingRef.current = true;
    setSaving(true);
    dialogRef.current?.focus();
    setError('');
    try {
      if (!await resolveEditorLeave(request.session.current, choice)) {
        setError('保存没有完成。修改仍保留在当前页，请重试或留在当前页处理。');
        return;
      }
      pendingRef.current = null;
      setLabel('');
      try { await request.action(); request.resolve(true); }
      catch { request.resolve(false); }
    } catch {
      setError('保存没有完成。修改仍保留在当前页，请重试。');
    } finally { savingRef.current = false; setSaving(false); }
  }
  const chooseRef = useRef(choose);
  chooseRef.current = choose;
  useEffect(() => {
    const beforeUnload = (event: BeforeUnloadEvent) => {
      if (!editorRef.current?.current.dirty && !editorRef.current?.current.busy) return;
      event.preventDefault();
      event.returnValue = '';
    };
    window.addEventListener('beforeunload', beforeUnload);
    return () => { window.removeEventListener('beforeunload', beforeUnload); pendingRef.current?.resolve(false); pendingRef.current = null; };
  }, []);
  useEffect(() => {
    if (!label) return;
    const frame = requestAnimationFrame(() => cancelRef.current?.focus());
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); void chooseRef.current('cancel'); return; }
      if (event.key !== 'Tab') return;
      const buttons = [...(dialogRef.current?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? [])];
      const first = buttons[0], last = buttons.at(-1);
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
    };
    document.addEventListener('keydown', onKey, true);
    return () => { cancelAnimationFrame(frame); document.removeEventListener('keydown', onKey, true); };
  }, [label]);
  return <NavigationContext.Provider value={{register, navigate}}>
    <div className="navigation-guard-content" inert={Boolean(label)}>{children}</div>
    {label ? createPortal(<div className="confirm-dialog-backdrop">
      <section ref={dialogRef} tabIndex={-1} className="confirm-dialog" role="alertdialog" aria-modal="true" aria-labelledby={titleId} aria-describedby={messageId} aria-busy={saving} data-testid="unsaved-changes-dialog">
        <div className="confirm-dialog-header">
          <span className="confirm-dialog-icon"><AlertTriangle size={18} /></span>
          <div className="confirm-dialog-copy"><h2 id={titleId} className="confirm-dialog-title">保存修改后离开？</h2><p id={messageId} className="confirm-dialog-message">{label}有未保存修改或正在处理的操作。</p></div>
          <button type="button" className="confirm-dialog-close" aria-label="留在当前页" disabled={saving} onClick={() => void choose('cancel')}><X size={14} /></button>
        </div>
        {error ? <div className="confirm-dialog-details" role="alert">{error}</div> : null}
        {saving ? <p className="confirm-dialog-details" role="status">正在保存，完成后继续。</p> : null}
        <footer className="confirm-dialog-actions navigation-guard-actions">
          <button ref={cancelRef} type="button" className="btn" disabled={saving} onClick={() => void choose('cancel')}>留在当前页</button>
          <button type="button" className="btn" disabled={saving} onClick={() => void choose('discard')}>放弃修改</button>
          <button type="button" className="btn btn-primary" disabled={saving} onClick={() => void choose('save')}>{saving ? '保存中…' : '保存并继续'}</button>
        </footer>
      </section>
    </div>, document.body) : null}
  </NavigationContext.Provider>;
}
