/**
 * WebView2's native context menu exposes browser chrome that does not belong
 * to the workbench. Suppress its default action without stopping propagation,
 * so product-owned context menus can still handle the same event.
 */
export function suppressNativeContextMenu(target: EventTarget): () => void {
  const handler = (event: Event) => event.preventDefault();
  target.addEventListener('contextmenu', handler, {capture: true});
  return () => target.removeEventListener('contextmenu', handler, {capture: true});
}
