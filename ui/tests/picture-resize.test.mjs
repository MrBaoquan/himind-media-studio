import test from 'node:test';
import assert from 'node:assert/strict';
import {resizePictureTransform} from '../src/features/timeline/picture-resize.ts';
import {monitorOverlaySize} from '../src/features/timeline/monitor-framing.ts';
const bounds = {width: 800, height: 450, source: {width: 320, height: 180}, canvas: {width: 800, height: 450}};
const near = (a, b) => assert.ok(Math.abs(a - b) < 1e-10, `${a} != ${b}`);

test('corner resizing preserves the opposite anchor, aspect and unrelated transform data', () => {
  const origin = {scale: .5, position_x: .2, position_y: -.1, rotation: 0, fit: 'contain'};
  const next = resizePictureTransform(origin, {x: 160, y: 90}, bounds, 'se');
  near(next.scale, 1); near(next.position_x, .3); near(next.position_y, 0);
  near(next.position_x * 800 - 320 / 2, origin.position_x * 800 - 160 / 2);
  near(next.position_y * 450 - 180 / 2, origin.position_y * 450 - 90 / 2);
  assert.equal(next.fit, 'contain'); assert.equal(origin.scale, .5);
  const northwest = resizePictureTransform(origin, {x: -160, y: -90}, bounds, 'nw');
  near(northwest.scale, 1); near(northwest.position_x, .1); near(northwest.position_y, -.2);
});
test('all corners and clockwise rotation use the rotated diagonal', () => {
  for (const corner of ['nw', 'ne', 'sw', 'se']) {
    const x = corner.endsWith('e') ? 160 : -160, y = corner.startsWith('s') ? 90 : -90;
    const next = resizePictureTransform({scale: .5, rotation: 90}, {x: -y, y: x}, bounds, corner);
    near(next.scale, 1); near(next.position_x, -y / 1600); near(next.position_y, x / 900);
    assert.equal(next.rotation, 90);
  }
});
test('Alt scales around the center and perpendicular pointer motion does not distort aspect', () => {
  const origin = {scale: .5, position_x: .2, position_y: -.1};
  const centered = resizePictureTransform(origin, {x: 80, y: 45}, bounds, 'se', true);
  near(centered.scale, 1); near(centered.position_x, .2); near(centered.position_y, -.1);
  near(resizePictureTransform(origin, {x: -90, y: 160}, bounds, 'se').scale, .5);
});
test('bounds prevent flips and clamp scale without moving the opposite corner incorrectly', () => {
  const small = resizePictureTransform({scale: .5}, {x: -10000, y: -10000}, bounds, 'se');
  near(small.scale, .001);
  near(small.position_x * 800 - monitorOverlaySize(bounds.source, small).width / 2, -80);
  const large = resizePictureTransform({scale: .5}, {x: 10000, y: 10000}, bounds, 'se');
  near(large.scale, 4);
  near(large.position_x * 800 - monitorOverlaySize(bounds.source, large).width / 2, -80);
  const invalid = {scale: .5, rotation: 35};
  assert.deepEqual(resizePictureTransform(invalid, {x: NaN, y: 0}, bounds, 'ne'), invalid);
  assert.deepEqual(resizePictureTransform(invalid, {x: 5, y: 4}, {...bounds, height: 0}, 'ne'), invalid);
});
test('even-pixel quantization retains the exact rotated anchor for noninteger source scales', () => {
  const origin = {scale: .16, position_x: .30375, position_y: -.30444444444444446, rotation: 35};
  const geometry = {...bounds, width: 517, height: 290.8125, canvas: {width: 160, height: 90}};
  const fixed = transform => {
    const size = monitorOverlaySize(bounds.source, transform), a = origin.rotation * Math.PI / 180;
    return {x: (transform.position_x ?? 0) * 160 - (size.width * Math.cos(a) - size.height * Math.sin(a)) / 2,
      y: (transform.position_y ?? 0) * 90 - (size.width * Math.sin(a) + size.height * Math.cos(a)) / 2};
  };
  const next = resizePictureTransform(origin, {x: 53, y: 77}, geometry, 'se');
  near(fixed(next).x, fixed(origin).x); near(fixed(next).y, fixed(origin).y);
});
