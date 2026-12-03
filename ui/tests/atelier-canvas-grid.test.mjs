import assert from 'node:assert/strict';
import test from 'node:test';
import {atelierCanvasGridStyle} from '../src/utils/atelier-canvas-grid.ts';

test('detail grid uses two restrained radial dot layers instead of engineering lines', () => {
  const style = atelierCanvasGridStyle(1, 12, 24, 'detail');
  assert.equal((style.backgroundImage.match(/radial-gradient/gu) || []).length, 2);
  assert.doesNotMatch(style.backgroundImage, /linear-gradient/u);
  assert.equal(style.backgroundSize, '24px 24px, 120px 120px');
  assert.equal(style.backgroundPosition, '12px 24px, 12px 24px');
});

test('map and overview reduce dot noise at low zoom', () => {
  const map = atelierCanvasGridStyle(.06, 0, 0, 'map');
  assert.equal((map.backgroundImage.match(/radial-gradient/gu) || []).length, 1);
  assert.equal(map.backgroundSize, '42px 42px');
  const overview = atelierCanvasGridStyle(.26, 0, 0, 'overview');
  assert.equal((overview.backgroundImage.match(/radial-gradient/gu) || []).length, 1);
  assert.equal(overview.backgroundSize, '42px 42px');
});

test('grid stays finite for invalid camera values', () => {
  const style = atelierCanvasGridStyle(Number.NaN, 0, 0, 'focus');
  assert.match(style.backgroundSize, /^\d+(?:\.\d+)?px /u);
  assert.match(style.backgroundImage, /radial-gradient/u);
});
