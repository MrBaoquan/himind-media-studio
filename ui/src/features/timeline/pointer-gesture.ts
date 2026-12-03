type Gesture = {
  target: HTMLElement; pointerId: number; kind: string;
  move: (event: PointerEvent) => void; commit: () => void; cancel: () => void;
};

/** One pointer, one outcome. Disposing on unmount only releases resources. */
export function bindPointerGesture(gesture: Gesture, events: EventTarget = window, documentEvents: EventTarget = document) {
  const {target, pointerId} = gesture;
  let active = true;
  const listeners: Array<[EventTarget, string, EventListener, boolean]> = [];
  const listen = (source: EventTarget, name: string, listener: EventListener, capture = false) => {
    source.addEventListener(name, listener, {capture}); listeners.push([source, name, listener, capture]);
  };
  const dispose = () => {
    active = false;
    for (const [source, name, listener, capture] of listeners) source.removeEventListener(name, listener, {capture});
    delete target.dataset.editorGesture;
    try { if (target.hasPointerCapture(pointerId)) target.releasePointerCapture(pointerId); } catch {}
  };
  const finish = (commit: boolean) => {
    if (!active) return;
    dispose();
    if (commit) gesture.commit(); else gesture.cancel();
  };
  const cancel = () => finish(false);
  listen(events, 'pointermove', event => {
    const pointer = event as PointerEvent;
    if (!active || pointer.pointerId !== pointerId) return;
    if (!(pointer.buttons & 1)) cancel(); else gesture.move(pointer);
  });
  listen(events, 'pointerup', event => { if ((event as PointerEvent).pointerId === pointerId) finish(true); });
  listen(events, 'pointercancel', event => { if ((event as PointerEvent).pointerId === pointerId) cancel(); });
  listen(events, 'keydown', event => {
    if (!active) return;
    const key = event as KeyboardEvent;
    if (key.ctrlKey && key.altKey && key.shiftKey && key.code === 'KeyD') return;
    key.preventDefault(); key.stopImmediatePropagation();
    if (key.key === 'Escape') cancel();
  }, true);
  listen(events, 'blur', cancel);
  listen(events, 'resize', cancel);
  listen(documentEvents, 'fullscreenchange', cancel, true);
  listen(target, 'lostpointercapture', cancel);
  target.dataset.editorGesture = gesture.kind;
  try { target.setPointerCapture(pointerId); } catch {}
  return dispose;
}
