import {useCallback, useEffect, useRef, useState} from 'react';

// Fullscreen the document so body portals (menus, confirmations and tool dialogs)
// stay in the same top layer. The editor expands in place; its state is retained.
export function useEditorFullscreen(active: boolean) {
  const [expanded, setExpanded] = useState(false);
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState('');
  const triggerRef = useRef<HTMLButtonElement>(null);
  const ownsNative = useRef(false);
  const previousFocus = useRef<HTMLElement | null>(null);

  const restoreFocus = useCallback(() => {
    const target = previousFocus.current;
    if (target?.isConnected) target.focus({preventScroll: true});
    else triggerRef.current?.focus({preventScroll: true});
  }, []);

  const exit = useCallback(async () => {
    setPending(true);
    try {
      if (ownsNative.current && document.fullscreenElement) await document.exitFullscreen();
      ownsNative.current = false;
      setExpanded(false);
      setMessage('');
      restoreFocus();
    } catch {
      setMessage('未能退出系统全屏，请按 Esc 重试。');
    } finally { setPending(false); }
  }, [restoreFocus]);

  async function toggle() {
    if (pending) return;
    if (expanded) { await exit(); return; }
    previousFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setMessage('');
    setExpanded(true);
    setPending(true);
    try {
      if (!document.fullscreenEnabled) throw new Error('fullscreen unavailable');
      await document.documentElement.requestFullscreen();
      ownsNative.current = true;
    } catch {
      setMessage('系统全屏暂不可用，已展开剪辑工作区。按 Esc 或点击“退出全屏剪辑”返回。');
    } finally { setPending(false); }
  }

  useEffect(() => {
    const sync = () => {
      if (ownsNative.current && !document.fullscreenElement) {
        ownsNative.current = false;
        setExpanded(false);
        setMessage('');
        restoreFocus();
      }
    };
    document.addEventListener('fullscreenchange', sync);
    return () => {
      document.removeEventListener('fullscreenchange', sync);
      if (ownsNative.current && document.fullscreenElement) void document.exitFullscreen().catch(() => {});
    };
  }, [restoreFocus]);

  useEffect(() => {
    if (!active && expanded) void exit();
  }, [active, expanded, exit]);

  useEffect(() => {
    if (!expanded) return;
    const overflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing) return;
      // The active pointer gesture owns Escape regardless of listener mount order.
      if (document.querySelector('[data-editor-gesture]')) return;
      if (event.target instanceof HTMLElement && event.target.closest('[data-inspector-input]')) return;
      // Let a picture fullscreen, modal or menu handle its own Escape first.
      if (document.fullscreenElement && document.fullscreenElement !== document.documentElement) return;
      if (document.querySelector('dialog[open], [role="dialog"], [role="alertdialog"], [role="menu"]')) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      void exit();
    };
    window.addEventListener('keydown', escape, true);
    return () => {
      document.body.style.overflow = overflow;
      window.removeEventListener('keydown', escape, true);
    };
  }, [expanded, exit]);

  return {expanded, pending, message, triggerRef, toggle};
}
