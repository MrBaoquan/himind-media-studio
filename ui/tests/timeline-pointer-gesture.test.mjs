import test from 'node:test';
import assert from 'node:assert/strict';
import {bindPointerGesture} from '../src/features/timeline/pointer-gesture.ts';
function fixture() {
  const events = new EventTarget(), documentEvents = new EventTarget(), target = new EventTarget();
  let captured = false;Object.assign(target, {dataset: {}, setPointerCapture() {captured = true;}, hasPointerCapture() {return captured;}, releasePointerCapture() {captured = false;target.dispatchEvent(new Event('lostpointercapture'));}});
  const calls = {move: 0, commit: 0, cancel: 0};
  const dispose = bindPointerGesture({target, pointerId: 1, kind: 'test', move: () => calls.move++, commit: () => calls.commit++, cancel: () => calls.cancel++}, events, documentEvents);
  const send = (type, data = {}, source = events) => { const event = Object.assign(new Event(type, {cancelable: true}), {pointerId: 1, buttons: 1, ...data});source.dispatchEvent(event);return event; };
  return {events, documentEvents, target, calls, dispose, send};
}
test('matching pointer commits once, releases capture and removes gesture marker', () => {
  const f = fixture();f.send('pointermove', {pointerId: 2});f.send('pointerup', {pointerId: 2});assert.equal(f.target.dataset.editorGesture, 'test');
  f.send('pointermove');f.send('pointerup');f.send('pointerup');f.send('pointermove');
  assert.deepEqual(f.calls, {move: 1, commit: 1, cancel: 0});assert.equal(f.target.hasPointerCapture(), false);assert.equal(f.target.dataset.editorGesture, undefined);
});
test('Escape cancels exactly once and subsequent release cannot commit', () => {
  const f = fixture();const e = f.send('keydown', {key: 'Escape'});f.send('pointerup');f.send('pointercancel');assert.ok(e.defaultPrevented);assert.deepEqual(f.calls, {move: 0, commit: 0, cancel: 1});
});
test('pointercancel only cancels its own pointer', () => {
  const f = fixture();f.send('pointercancel', {pointerId: 2});assert.equal(f.calls.cancel, 0);f.send('pointercancel');f.send('pointerup');assert.equal(f.calls.cancel, 1);assert.equal(f.calls.commit, 0);
});
test('blur resize fullscreen change and capture loss cancel without a commit', () => {
  for (const reason of ['blur', 'resize', 'fullscreenchange', 'lostpointercapture']) {
    const f = fixture();f.send(reason, {}, reason === 'fullscreenchange' ? f.documentEvents : reason === 'lostpointercapture' ? f.target : f.events);f.send('pointerup');assert.deepEqual(f.calls, {move: 0, commit: 0, cancel: 1}, reason);
  }
});
test('lost mouse button cancels rather than applying an unobserved release', () => {
  const f = fixture();f.send('pointermove', {buttons: 0});f.send('pointerup');assert.deepEqual(f.calls, {move: 0, commit: 0, cancel: 1});
});
test('dispose on unmount removes all listeners without callbacks', () => {
  const f = fixture();f.dispose();f.send('pointerup');f.send('blur');f.send('fullscreenchange', {}, f.documentEvents);assert.deepEqual(f.calls, {move: 0, commit: 0, cancel: 0});assert.equal(f.target.dataset.editorGesture, undefined);
});
test('edit keys are isolated while the explicit diagnostic shortcut remains available', () => {
  const f = fixture();assert.ok(f.send('keydown', {key: 'Delete'}).defaultPrevented);assert.equal(f.send('keydown', {code: 'KeyD', ctrlKey: true, altKey: true, shiftKey: true}).defaultPrevented, false);f.dispose();assert.equal(f.send('keydown', {key: 'Delete'}).defaultPrevented, false);
});
