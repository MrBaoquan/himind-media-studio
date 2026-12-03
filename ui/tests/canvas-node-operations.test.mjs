import assert from 'node:assert/strict';
import test from 'node:test';
import {
  alignCanvasRects,
  autoArrangeCanvasRects,
  canvasFrameRect,
  distributeCanvasRects,
  resizeCanvasRect,
} from '../src/features/canvas-node-operations.ts';

const rect = (id, x, y, width = 100, height = 80, locked = false) => ({id, x, y, width, height, locked});

test('resize keeps minimum size and anchors the opposite edge', () => {
  const west = resizeCanvasRect(rect('a', 100, 80, 200, 120), 'w', 150, 0, 120, 80);
  assert.deepEqual({x: west.x, width: west.width}, {x: 180, width: 120});
  const north = resizeCanvasRect(rect('a', 100, 80, 200, 120), 'n', 0, 200, 120, 80);
  assert.deepEqual({y: north.y, height: north.height}, {y: 120, height: 80});
  const southEast = resizeCanvasRect(rect('a', 100, 80, 200, 120), 'se', 50, 30);
  assert.deepEqual({width: southEast.width, height: southEast.height}, {width: 250, height: 150});
});

test('alignment uses the unlocked selection bounds and ignores locked nodes', () => {
  const aligned = alignCanvasRects([rect('a', 10, 20, 100, 80), rect('b', 200, 100, 60, 40), rect('c', 500, 300, 40, 20, true)], 'left');
  assert.deepEqual(aligned, {a: {x: 10, y: 20}, b: {x: 10, y: 100}});
  const centered = alignCanvasRects([rect('a', 0, 0, 100, 80), rect('b', 200, 50, 50, 40)], 'middle');
  assert.equal(centered.b.y, 25);
});

test('distribution preserves ends and evens center spacing', () => {
  const result = distributeCanvasRects([rect('a', 0, 0, 100, 80), rect('b', 150, 20, 100, 80), rect('c', 400, 40, 100, 80)], 'horizontal');
  assert.deepEqual(result, {a: {x: 0, y: 0}, b: {x: 200, y: 20}, c: {x: 400, y: 40}});
});

test('auto arrange produces a deterministic compact grid', () => {
  const result = autoArrangeCanvasRects([rect('a', 300, 100, 120, 80), rect('b', 50, 200, 80, 100), rect('c', 900, 400, 160, 60)], {columns: 2, gapX: 20, gapY: 20});
  assert.deepEqual(result, {
    a: {x: 50, y: 100},
    b: {x: 230, y: 100},
    c: {x: 50, y: 220},
  });
});

test('frame bounds reserve header and padding around the selection', () => {
  const frame = canvasFrameRect([rect('a', 100, 80, 200, 120), rect('b', 350, 220, 100, 80)]);
  assert.deepEqual({x: frame.x, y: frame.y, width: frame.width, height: frame.height}, {x: 64, y: 12, width: 422, height: 324});
});
