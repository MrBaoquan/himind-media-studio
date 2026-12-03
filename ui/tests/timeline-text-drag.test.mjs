import test from 'node:test';
import assert from 'node:assert/strict';
import {dragTextPosition} from '../src/features/timeline/text-drag.ts';

const bounds = {width: 800, height: 450, textWidth: 160, textHeight: 45};
test('text uses the actual picture geometry and keeps its bounds inside the frame', () => {
  const origin = {x: .5, y: .5};
  const moved = dragTextPosition(origin, {x: 80, y: -45}, bounds, true);
  assert.equal(moved.x, .6); assert.equal(moved.y, .4);
  const outside = dragTextPosition(origin, {x: 2000, y: -1000}, bounds);
  assert.equal(outside.x, .9); assert.equal(outside.y, .05);
  assert.deepEqual(origin, {x: .5, y: .5});
});
test('center and text edges snap in pixels and Alt bypasses guides', () => {
  const origin = {x: .3, y: .3};
  const center = dragTextPosition(origin, {x: 158, y: 89}, bounds);
  assert.equal(center.x, .5); assert.equal(center.y, .5);
  assert.equal(center.guideX, .5); assert.equal(center.guideY, .5);
  const free = dragTextPosition(origin, {x: 158, y: 89}, bounds, true);
  assert.notEqual(free.x, .5); assert.equal(free.guideX, null);
  // Text's left edge aligns to the 10% safety boundary.
  const safe = dragTextPosition(origin, {x: -78, y: 0}, bounds);
  assert.equal(safe.x, .2);
});
test('oversized text remains centered without invalid normalized values', () => {
  const moved = dragTextPosition({x: .5, y: .5}, {x: 100, y: 100}, {...bounds, textWidth: 2000});
  assert.equal(moved.x, .5); assert.ok(moved.y >= 0 && moved.y <= 1);
});
