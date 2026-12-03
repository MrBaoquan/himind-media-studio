import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';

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
  assert.match(source, /width: GUTTER \+ duration \* pxPerFrame \+ 24/);
});
