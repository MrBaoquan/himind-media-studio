import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {snapTimelineDelta, timelineViewportCoordinates} from '../src/features/timeline/viewport-coordinates.ts';

test('timeline clips are positioned relative to their already-offset lane', async () => {
  const source = await readFile(new URL('../src/features/timeline/canvas.tsx', import.meta.url), 'utf8');
  const clipLeft = source.match(/const left = (.+);/);
  const laneLeft = source.match(/className="timeline-canvas-lane" style=\{\{left: ([^,]+), width:/);
  const keyframeLeft = source.match(/className="timeline-keyframe-lane" style=\{\{left: ([^,]+), width:/);
  assert.ok(clipLeft, 'clip left calculation must exist');
  assert.ok(laneLeft, 'lane left calculation must exist');
  assert.ok(keyframeLeft, 'keyframe lane left calculation must exist');
  assert.equal(laneLeft[1].trim(), 'GUTTER');
  assert.equal(clipLeft[1].trim(), 'start * pxPerFrame');
  assert.equal(keyframeLeft[1].trim(), 'clip.start_frame * pxPerFrame');
  assert.doesNotMatch(clipLeft[1], /GUTTER/);
  assert.doesNotMatch(keyframeLeft[1], /GUTTER/);
});

test('ruler and playhead retain the global gutter coordinate', async () => {
  const source = await readFile(new URL('../src/features/timeline/canvas.tsx', import.meta.url), 'utf8');
  assert.match(source, /const topLine = GUTTER \+ playhead \* pxPerFrame;/);
  assert.match(source, /width: geometry\.contentWidth/);
  assert.match(source, /className="timeline-canvas-ruler" style=\{\{width: laneWidth\}\}/);
  assert.match(source, /className="timeline-canvas-lane" style=\{\{left: GUTTER, width: laneWidth\}\}/);
});

test('full-project fit uses the measured viewport at 30 and 60 minutes', () => {
  for (const width of [900, 620, 413]) for (const duration of [54000, 108000]) {
    const fit = timelineViewportCoordinates(width, 184, duration, null);
    assert.ok(Math.abs(fit.contentWidth - width) < 0.01);
    assert.equal(fit.scrollFor(duration, 0), 0);
    assert.ok(Math.abs(fit.frameAt(fit.laneWidth) - duration) < 0.01);
  }
});

test('zoom retains the screen position of the playhead or a fractional pointer frame', () => {
  const width = 900, gutter = 184, duration = 54000;
  const base = timelineViewportCoordinates(width, gutter, duration, null);
  const zoomed = timelineViewportCoordinates(width, gutter, duration, base.pxPerFrame * 1.25);
  for (const pixel of [290, 451.25]) {
    const frame = base.frameAt(pixel);
    assert.ok(Math.abs(frame * zoomed.pxPerFrame - zoomed.scrollFor(frame, pixel) - pixel) < 0.01);
  }
  const scrollAtEnd = zoomed.scrollFor(duration, zoomed.viewportWidth / 2);
  assert.ok(Math.abs(duration * zoomed.pxPerFrame - scrollAtEnd - (zoomed.viewportWidth - 24)) < 0.01);
});

test('insert and move use the same screen-pixel snap range at every scale', () => {
  for (const scale of [0.01, 0.25, 1, 4]) {
    for (const edge of [0, 300]) {
      const aligned = 1200 - edge;
      assert.equal(snapTimelineDelta(aligned - 7 / scale, scale, [edge], [1200], 0), aligned);
      const outside = aligned - 9 / scale;
      assert.equal(snapTimelineDelta(outside, scale, [edge], [1200], 0), Math.round(outside));
    }
  }
});

test('moves snap the closest edge and respect the earliest selected clip', () => {
  assert.equal(snapTimelineDelta(47.75, 2, [100, 140], [151, 190], -20), 50);
  assert.equal(snapTimelineDelta(-22, 2, [100, 140], [76], -20), -20);
  assert.equal(snapTimelineDelta(47.75, 2, [100, 140], [], -20), 48);
});
