import assert from 'node:assert/strict';
import test from 'node:test';
import {placeCanvasNodeWithoutOverlap} from '../src/utils/canvas-placement.ts';

test('canvas placement keeps a free requested position', () => {
  assert.deepEqual(placeCanvasNodeWithoutOverlap({x: 40, y: 60}, {width: 300, height: 220}, []), {x: 40, y: 60});
});

test('canvas placement offsets a new node when quick-create positions collide', () => {
  const placed = placeCanvasNodeWithoutOverlap(
    {x: 100, y: 100},
    {width: 300, height: 220},
    [{x: 100, y: 100, width: 300, height: 220}],
  );
  assert.notDeepEqual(placed, {x: 100, y: 100});
  assert.ok(placed.x >= 424 || placed.x <= -224 || placed.y >= 344 || placed.y <= -144);
});