import test from 'node:test';
import assert from 'node:assert/strict';
import {fixedOverlayPoint} from '../src/utils/plugin-viewport.ts';

test('fixed overlays preserve client positions and clamp inside the plugin viewport', () => {
  const originalWindow = globalThis.window;
  const originalDocument = globalThis.document;
  try {
    globalThis.window = {innerWidth: 1100, innerHeight: 760};
    globalThis.document = {getElementById: () => null};
    assert.deepEqual(fixedOverlayPoint(200, 150, 300, 200), {left: 200, top: 150});
    globalThis.window.HiMindView = {};
    globalThis.document = {
      getElementById: () => ({}),
      body: {getBoundingClientRect: () => ({left: 0, top: 48, right: 1100, bottom: 760, width: 1100, height: 712})},
    };
    assert.deepEqual(fixedOverlayPoint(200, 150, 300, 200), {left: 200, top: 102});
    assert.deepEqual(fixedOverlayPoint(1099, 759, 300, 200), {left: 792, top: 504});
    assert.deepEqual(fixedOverlayPoint(-20, 20, 300, 200), {left: 8, top: 8});
  } finally {
    globalThis.window = originalWindow;
    globalThis.document = originalDocument;
  }
});
