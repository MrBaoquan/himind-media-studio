import {useEffect, useRef} from 'react';

export function useShotEditorModal(open: boolean, onClose: () => void, returnFocus?: () => HTMLElement | null) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef(onClose);
  const returnFocusRef = useRef(returnFocus);
  closeRef.current = onClose;
  returnFocusRef.current = returnFocus;
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!open || !dialog) return;
    // Closing the task center can leave BODY active before this editor mounts.
    const active = document.activeElement;
    const trigger = active instanceof HTMLElement && active !== document.body && active.tabIndex >= 0
      ? active : null;
    const background: Array<{element: HTMLElement; inert: boolean}> = [];
    for (let branch = dialog.parentElement; branch?.parentElement; branch = branch.parentElement) {
      for (const sibling of branch.parentElement.children) {
        if (sibling !== branch && sibling instanceof HTMLElement) {
          background.push({element: sibling, inert: sibling.inert});
          sibling.inert = true;
        }
      }
      if (branch.parentElement === document.body) break;
    }
    const frame = requestAnimationFrame(() => dialog.querySelector<HTMLElement>('[aria-label="关闭镜头编辑"]')?.focus());
    const keys = (event: KeyboardEvent) => {
      // A confirmation opened over the editor owns its own keyboard scope.
      if (event.isComposing || [...document.querySelectorAll('[aria-modal="true"]')].at(-1) !== dialog) return;
      if (event.key === 'Escape') {
        // The first Escape belongs to fullscreen; a later one closes the editor.
        if (document.fullscreenElement && dialog.contains(document.fullscreenElement)) return;
        event.preventDefault();
        event.stopPropagation();
        closeRef.current();
      } else if (event.key === 'Tab') {
        const scope = document.fullscreenElement instanceof HTMLElement && dialog.contains(document.fullscreenElement) ? document.fullscreenElement : dialog;
        const items = [...scope.querySelectorAll<HTMLElement>('button:not(:disabled),a[href],input:not(:disabled),select:not(:disabled),textarea:not(:disabled),summary,[tabindex]:not([tabindex="-1"])')]
          .filter(item => item.getClientRects().length && !item.closest('[inert]'));
        const first = items[0], last = items.at(-1);
        if (!first || !last) return;
        if (!scope.contains(document.activeElement) || (event.shiftKey && document.activeElement === first)) {
          event.preventDefault();
          (event.shiftKey ? last : first).focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      }
    };
    document.addEventListener('keydown', keys, true);
    return () => {
      cancelAnimationFrame(frame);
      document.removeEventListener('keydown', keys, true);
      for (const {element, inert} of background) element.inert = inert;
      requestAnimationFrame(() => {
        const origin = returnFocusRef.current?.() ?? trigger;
        const target = origin?.isConnected && origin.getClientRects().length && !origin.closest('[inert]') && !origin.matches(':disabled')
          ? origin : document.querySelector<HTMLElement>('button[title="任务中心"]');
        target?.focus();
        if (document.activeElement !== target) {
          document.querySelector<HTMLElement>('button[title="任务中心"]')?.focus();
        }
      });
    };
  }, [open]);
  return dialogRef;
}

/** Keep a recovery action visible while late images and preflight results expand above it. */
export function keepTaskActionVisible(target: HTMLElement, container: HTMLElement): () => void {
  let stopped = false, frame = 0;
  const ensureVisible = () => {
    frame = 0;
    if (stopped) return;
    if (!target.isConnected || document.activeElement !== target) { stop(); return; }
    const box = target.getBoundingClientRect(), bounds = container.getBoundingClientRect();
    if (box.top < bounds.top + 8 || box.bottom > bounds.bottom - 8) {
      target.scrollIntoView({block: 'center', behavior: 'instant'});
    }
  };
  const schedule = () => { if (!stopped && !frame) frame = requestAnimationFrame(ensureVisible); };
  const changes = new MutationObserver(schedule);
  const resize = new ResizeObserver(schedule);
  const keys = (event: KeyboardEvent) => {
    if (['Tab', 'Escape', 'ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End'].includes(event.key)) stop();
  };
  function stop() {
    if (stopped) return;
    stopped = true;
    cancelAnimationFrame(frame);
    changes.disconnect();
    resize.disconnect();
    container.removeEventListener('load', schedule, true);
    container.removeEventListener('wheel', stop);
    container.removeEventListener('pointerdown', stop, true);
    target.removeEventListener('blur', stop);
    document.removeEventListener('keydown', keys, true);
    target.removeAttribute('data-task-action-focused');
  }
  changes.observe(container, {childList: true, subtree: true, characterData: true});
  resize.observe(container);
  container.addEventListener('load', schedule, true);
  container.addEventListener('wheel', stop, {passive: true});
  container.addEventListener('pointerdown', stop, true);
  target.addEventListener('blur', stop);
  document.addEventListener('keydown', keys, true);
  schedule();
  return stop;
}
