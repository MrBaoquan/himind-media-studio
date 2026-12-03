import test from 'node:test';
import assert from 'node:assert/strict';
import {colorAtFrame, colorKeyframes, setColorKeyframe, removeColorKeyframe, clearColorKeyframes} from '../src/features/timeline/color-keyframes.ts';

const fixture = () => ({lut: 'looks/a.cube', brightness: 0, keyframes: [{frame: 30, brightness: 0.1, contrast: 1, saturation: 1, gamma: 1}, {frame: 90, brightness: 0.5, contrast: 2, saturation: 1.5, gamma: 1.2}]});
test('scrubbing holds first/last keys and interpolates all color channels in local timeline frames', () => {
  const color = fixture();
  assert.deepEqual(colorAtFrame(color, 0), colorAtFrame(color, 30));
  assert.equal(colorAtFrame(color, 60).brightness, 0.3);
  assert.equal(colorAtFrame(color, 60).contrast, 1.5);
  assert.equal(colorAtFrame(color, 60).saturation, 1.25);
  assert.equal(colorAtFrame(color, 60).gamma, 1.1);
  assert.deepEqual(colorAtFrame(color, 120), colorAtFrame(color, 90));
});
test('parameter change between keys inserts a complete point and preserves adjacent animation and LUT', () => {
  const color = fixture(), before = structuredClone(color), next = setColorKeyframe(color, 60, {brightness: 0.2});
  assert.deepEqual(color, before);assert.deepEqual(next.keyframes.map(k => k.frame), [30, 60, 90]);
  assert.deepEqual(next.keyframes[1], {frame: 60, brightness: 0.2, contrast: 1.5, saturation: 1.25, gamma: 1.1});
  assert.equal(next.lut, color.lut);assert.deepEqual(next.keyframes[0], color.keyframes[0]);
  assert.equal(setColorKeyframe(next, 60, {contrast: 1.2}).keyframes.length, 3);
});
test('deleting final key or removing animation keeps evaluated appearance instead of jumping to old base values', () => {
  const color = fixture(), staticColor = clearColorKeyframes(color, 60);
  assert.deepEqual(colorAtFrame(staticColor, 0), colorAtFrame(color, 60));assert.equal(staticColor.lut, color.lut);
  const single = removeColorKeyframe(color, 30), removed = removeColorKeyframe(single, 90);
  assert.equal(removed.keyframes, undefined);assert.equal(removed.brightness, 0.5);assert.equal(removed.contrast, 2);
});
test('legacy duplicate points retain the last value and subsequent curve without mutating source', () => {
  const color = fixture();color.keyframes.splice(1, 0, {frame: 30, brightness: 0.2});
  assert.equal(colorKeyframes(color).length, 2);assert.equal(colorAtFrame(color, 30).brightness, 0.2);
  assert.equal(colorAtFrame(color, 60).brightness, 0.35);assert.equal(color.keyframes.length, 3);
});
