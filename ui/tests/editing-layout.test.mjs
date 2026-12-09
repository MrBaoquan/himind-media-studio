import assert from 'node:assert/strict';
import test from 'node:test';
import {clampLayout, dockedEditingLayout} from '../src/features/timeline/editing-layout.ts';

test('the default editor docks one side and keeps enough room for transport and track tools', () => {
  const layout = dockedEditingLayout(1090, true, false, 395, 360);
  assert.equal(layout.docked, true);
  assert.equal(layout.left, 395);
  assert.equal(layout.leftMax, 420);
});

test('two docks fit together by protecting the central edit area', () => {
  const layout = dockedEditingLayout(1274, true, true, 395, 360);
  assert.deepEqual(layout, {docked: true, left: 274, right: 360, leftMax: 274, rightMax: 360});
  assert.equal(1274 - layout.left - layout.right, 640);
});

test('the same preferences restore after switching to drawers and back', () => {
  const args = [true, true, 395, 360];
  const wide = dockedEditingLayout(1500, ...args);
  const narrow = dockedEditingLayout(1090, ...args);
  assert.deepEqual([narrow.docked, narrow.left, narrow.right], [false, 0, 0]);
  assert.deepEqual(dockedEditingLayout(1500, ...args), wide);
  assert.equal(clampLayout(NaN, 152, 360), 152);
});
