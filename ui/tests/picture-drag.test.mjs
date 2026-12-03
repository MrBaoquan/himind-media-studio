import test from 'node:test';
import assert from 'node:assert/strict';
import {dragPicturePosition} from '../src/features/timeline/picture-drag.ts';
const bounds = {width: 800, height: 450, pictureWidth: 160, pictureHeight: 90};
test('picture drag uses centered canvas offsets and permits intentional off-canvas movement', () => {
  const origin = {x: .25, y: -.2};
  const moved = dragPicturePosition(origin, {x: -80, y: 90}, bounds, true);
  assert.equal(moved.x, .15); assert.equal(moved.y, 0);
  assert.deepEqual(origin, {x: .25, y: -.2});
  assert.equal(dragPicturePosition(origin, {x: 800, y: 0}, bounds, true).x, 1.25);
});
test('center and rotated bounding edges snap within five CSS pixels; Alt bypasses snapping', () => {
  const center = dragPicturePosition({x: .2, y: .2}, {x: -157, y: -88}, bounds);
  assert.equal(center.x, 0); assert.equal(center.y, 0); assert.equal(center.guideX, .5);
  const edge = dragPicturePosition({x: 0, y: 0}, {x: 318, y: -178}, bounds);
  assert.equal(edge.x, .4); assert.equal(edge.y, -.4); assert.equal(edge.guideX, 1); assert.equal(edge.guideY, 0);
  const free = dragPicturePosition({x: 0, y: 0}, {x: 318, y: -178}, bounds, true);
  assert.equal(free.guideX, null); assert.notEqual(free.x, .4);
  const rotated = dragPicturePosition({x: 0, y: 0}, {x: 356, y: 0}, {...bounds, pictureWidth: 90, pictureHeight: 160});
  assert.equal(rotated.x, .44375);
});
test('invalid stage geometry cannot introduce invalid saved positions', () => {
  const result = dragPicturePosition({x: .3, y: -.1}, {x: 20, y: 20}, {...bounds, width: 0, height: NaN});
  assert.equal(result.x, .3); assert.equal(result.y, -.1);
});
