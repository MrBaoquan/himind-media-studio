import {createContext, useCallback, useContext, useEffect, useId, useRef, useState} from 'react';
import type {ReactNode} from 'react';
import {createPortal} from 'react-dom';
import {AlertTriangle, Info, ShieldAlert, X} from 'lucide-react';

export type ConfirmTone = 'default' | 'warning' | 'danger';

export type ConfirmOptions = {
  title: string;
  message?: string;
  details?: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  tone?: ConfirmTone;
};

type ConfirmRequest = {
  id: number;
  options: ConfirmOptions;
};

type ConfirmHandler = (options: ConfirmOptions) => Promise<boolean>;

const ConfirmDialogContext = createContext<ConfirmHandler | null>(null);

export function useConfirm(): ConfirmHandler {
  const confirm = useContext(ConfirmDialogContext);
  if (!confirm) throw new Error('useConfirm must be used inside ConfirmDialogProvider');
  return confirm;
}

export function ConfirmDialogProvider({children}: {children: ReactNode}) {
  const [request, setRequest] = useState<ConfirmRequest | null>(null);
  const resolverRef = useRef<((accepted: boolean) => void) | null>(null);
  const dialogRef = useRef<HTMLElement | null>(null);
  const confirmRef = useRef<HTMLButtonElement | null>(null);
  const cancelRef = useRef<HTMLButtonElement | null>(null);
  const titleID = useId();
  const descriptionID = useId();
  const detailsID = useId();

  const confirm = useCallback<ConfirmHandler>((options) => {
    resolverRef.current?.(false);
    return new Promise<boolean>((resolve) => {
      resolverRef.current = resolve;
      setRequest({id: Date.now(), options});
    });
  }, []);

  const settle = useCallback((accepted: boolean) => {
    const resolve = resolverRef.current;
    resolverRef.current = null;
    setRequest(null);
    resolve?.(accepted);
  }, []);

  useEffect(() => () => {
    resolverRef.current?.(false);
    resolverRef.current = null;
  }, []);

  useEffect(() => {
    if (!request) return;
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const tone = request.options.tone ?? 'default';
    const focusFrame = window.requestAnimationFrame(() => {
      (tone === 'danger' || tone === 'warning' ? cancelRef.current : confirmRef.current)?.focus();
    });
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        settle(false);
        return;
      }
      if (event.key !== 'Tab') return;
      const focusable = [...(dialogRef.current?.querySelectorAll<HTMLElement>('button:not(:disabled), [href], input:not(:disabled), [tabindex]:not([tabindex="-1"])') ?? [])]
        .filter((item) => item.offsetParent !== null);
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      window.cancelAnimationFrame(focusFrame);
      document.removeEventListener('keydown', onKeyDown, true);
      document.body.style.overflow = previousOverflow;
      previousFocus?.focus();
    };
  }, [request, settle]);

  const options = request?.options;
  const tone = options?.tone ?? 'default';
  const icon = tone === 'default' ? <Info size={18} /> : tone === 'danger' ? <ShieldAlert size={18} /> : <AlertTriangle size={18} />;

  return (
    <ConfirmDialogContext.Provider value={confirm}>
      {children}
      {request && options ? createPortal(
        <div
          className="confirm-dialog-backdrop"
          data-confirm-dialog-backdrop
          onPointerDown={(event) => {
            if (event.target === event.currentTarget) settle(false);
          }}
        >
          <section
            ref={dialogRef}
            className="confirm-dialog"
            data-confirm-dialog
            data-tone={tone}
            role="alertdialog"
            aria-modal="true"
            aria-labelledby={titleID}
            aria-describedby={[options.message ? descriptionID : '', options.details ? detailsID : ''].filter(Boolean).join(' ') || undefined}
          >
            <div className="confirm-dialog-header">
              <span className="confirm-dialog-icon" aria-hidden="true">{icon}</span>
              <div className="confirm-dialog-copy">
                <h2 id={titleID} className="confirm-dialog-title">{options.title}</h2>
                {options.message ? <p id={descriptionID} className="confirm-dialog-message">{options.message}</p> : null}
              </div>
              <button type="button" className="confirm-dialog-close" aria-label="关闭确认窗口" onClick={() => settle(false)}>
                <X size={14} />
              </button>
            </div>
            {options.details ? <div id={detailsID} className="confirm-dialog-details">{options.details}</div> : null}
            <footer className="confirm-dialog-actions">
              <button ref={cancelRef} type="button" className="btn" onClick={() => settle(false)}>
                {options.cancelLabel ?? '取消'}
              </button>
              <button ref={confirmRef} type="button" className={tone === 'danger' ? 'btn confirm-dialog-danger' : 'btn btn-primary'} onClick={() => settle(true)}>
                {options.confirmLabel ?? '确认'}
              </button>
            </footer>
          </section>
        </div>,
        document.body,
      ) : null}
    </ConfirmDialogContext.Provider>
  );
}
