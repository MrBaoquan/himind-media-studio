import assert from 'node:assert/strict';
import test from 'node:test';
import {CANVAS_MIN_ZOOM, canvasZoomMode, fittedCanvasViewport, focusCanvasViewport, globalCanvasViewport, keyboardPanCanvasViewport, minimapDragCanvasViewport, MAP_ZOOM_THRESHOLD, OVERVIEW_ZOOM_THRESHOLD} from '../src/utils/atelier-canvas-camera.ts';

const stage = {width: 1070, height: 556};

test('empty content returns a deterministic neutral camera', () => {
  assert.deepEqual(globalCanvasViewport([], stage), {x: 0, y: 0, zoom: 1});
});

test('global fitting centers all content without reserving the inspector', () => {
  const rects = [
    {x: -600, y: -120, width: 320, height: 180},
    {x: 640, y: 520, width: 280, height: 170},
  ];
  const viewport = globalCanvasViewport(rects, stage);
  const left = viewport.x - 600 * viewport.zoom;
  const top = viewport.y - 120 * viewport.zoom;
  const right = viewport.x + 920 * viewport.zoom;
  const bottom = viewport.y + 690 * viewport.zoom;
  assert.ok(viewport.zoom > CANVAS_MIN_ZOOM && viewport.zoom <= 1.25);
  assert.ok(Math.abs((left + right) / 2 - stage.width / 2) < 0.001);
  assert.ok(Math.abs((top + bottom) / 2 - stage.height / 2) < 0.001);
  assert.ok(left >= 69.99 && right <= stage.width - 69.99);
  assert.ok(top >= 69.99 && bottom <= stage.height - 69.99);
});

test('focus fitting reserves inspector space while global fitting does not', () => {
  const rects = [{x: 0, y: 0, width: 900, height: 400}];
  const global = globalCanvasViewport(rects, stage);
  const focused = focusCanvasViewport(rects, stage, true);
  assert.ok(focused.zoom < global.zoom);
  assert.ok(Math.abs((focused.x + 450 * focused.zoom) - (stage.width - 340) / 2) < 0.001);
});

test('tiny viewport still returns finite legal camera state', () => {
  const viewport = fittedCanvasViewport([{x: 10, y: 20, width: 300, height: 200}], {width: 1, height: 1}, {padding: 70});
  assert.ok(Number.isFinite(viewport.x));
  assert.ok(Number.isFinite(viewport.y));
  assert.ok(Number.isFinite(viewport.zoom));
  assert.ok(viewport.zoom >= CANVAS_MIN_ZOOM);
});

test('30-node overview stays in the readable overview band', () => {
  const rects = Array.from({length: 30}, (_, index) => ({
    x: (index % 6) * 360,
    y: Math.floor(index / 6) * 260,
    width: 280,
    height: 170,
  }));
  const viewport = globalCanvasViewport(rects, stage);
  assert.ok(viewport.zoom >= 0.12 && viewport.zoom < 0.42, `unexpected overview zoom ${viewport.zoom}`);
});

test('zoom modes keep readable fit in overview until the explicit detail threshold', () => {
  assert.equal(canvasZoomMode('story', .54), 'focus');
  assert.equal(canvasZoomMode('all', .119), 'map');
  assert.equal(canvasZoomMode('all', MAP_ZOOM_THRESHOLD), 'overview');
  assert.equal(canvasZoomMode('all', .54), 'overview');
  assert.equal(canvasZoomMode('all', OVERVIEW_ZOOM_THRESHOLD - .001), 'overview');
  assert.equal(canvasZoomMode('all', OVERVIEW_ZOOM_THRESHOLD), 'detail');
});

test('minimap keyboard panning moves by a predictable screen-space step', () => {
  const viewport = {x: 100, y: 50, zoom: .5};
  const size = {width: 1000, height: 600};
  assert.deepEqual(keyboardPanCanvasViewport(viewport, size, 'ArrowLeft', .2), {x: 300, y: 50, zoom: .5});
  assert.deepEqual(keyboardPanCanvasViewport(viewport, size, 'ArrowRight', .2), {x: -100, y: 50, zoom: .5});
  assert.deepEqual(keyboardPanCanvasViewport(viewport, size, 'ArrowUp', .2), {x: 100, y: 170, zoom: .5});
  assert.deepEqual(keyboardPanCanvasViewport(viewport, size, 'ArrowDown', .2), {x: 100, y: -70, zoom: .5});
  assert.equal(keyboardPanCanvasViewport(viewport, size, 'Home'), null);
});

test('minimap drag moves the viewport rectangle with the pointer and canvas content inversely', () => {
  const viewport = {x: 100, y: 50, zoom: .5};
  assert.deepEqual(minimapDragCanvasViewport(viewport, 120, 60), {x: -20, y: -10, zoom: .5});
  assert.deepEqual(minimapDragCanvasViewport(viewport, -40, -25), {x: 140, y: 75, zoom: .5});
  assert.deepEqual(minimapDragCanvasViewport({x: 0, y: 0, zoom: 0}, Number.NaN, 20), {x: 0, y: -20, zoom: 1});
});
test('narrow focus fitting can enforce a readable minimum zoom', () => {
  const viewport = focusCanvasViewport(
    [{x: 0, y: 0, width: 1800, height: 900}],
    {width: 302, height: 420},
    false,
    .9,
  );
  assert.equal(viewport.zoom, .9);
});
