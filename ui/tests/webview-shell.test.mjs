import assert from 'node:assert/strict';
import test from 'node:test';
import {suppressNativeContextMenu} from '../src/utils/webview-shell.ts';

test('native context menu default is suppressed without stopping custom handlers', () => {
  const target = new EventTarget();
  let productHandlerCalled = false;
  target.addEventListener('contextmenu', () => { productHandlerCalled = true; });
  const cleanup = suppressNativeContextMenu(target);
  const event = new Event('contextmenu', {bubbles: true, cancelable: true});
  target.dispatchEvent(event);
  assert.equal(event.defaultPrevented, true);
  assert.equal(productHandlerCalled, true);
  cleanup();
});

test('context menu suppression can be removed cleanly', () => {
  const target = new EventTarget();
  const cleanup = suppressNativeContextMenu(target);
  cleanup();
  const event = new Event('contextmenu', {bubbles: true, cancelable: true});
  target.dispatchEvent(event);
  assert.equal(event.defaultPrevented, false);
});
