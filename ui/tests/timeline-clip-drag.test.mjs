import test from 'node:test';
import assert from 'node:assert/strict';
import {previewClipBounds} from '../src/features/timeline/clip-drag.ts';

const target = {id: 'cut', track_id: 'V1', start_frame: 29, duration_frames: 51};
const after = {id: 'next', track_id: 'V1', start_frame: 80, duration_frames: 40};
const drag = (mode, delta, ripple = true) => ({clipId: 'cut', trackId: 'V1', originalStart: 29, originalDuration: 51, mode, delta, ripple});
test('ripple head and tail shortening share the final fixed anchor and follower position', () => {
  for (const d of [drag('trim-left', 10), drag('trim-right', -10)]) {
    assert.deepEqual(previewClipBounds(target, d), {start: 29, duration: 41});
    assert.deepEqual(previewClipBounds(after, d), {start: 70, duration: 40});
  }
});
test('ripple extension moves every later same-track clip by net duration', () => {
  for (const d of [drag('trim-left', -10), drag('trim-right', 10)]) {
    assert.deepEqual(previewClipBounds(target, d), {start: 29, duration: 61});
    assert.deepEqual(previewClipBounds(after, d), {start: 90, duration: 40});
    assert.deepEqual(previewClipBounds({...after, id: 'later', start_frame: 200}, d), {start: 210, duration: 40});
  }
});
test('ordinary head trim moves its anchor without moving followers', () => {
  const d = drag('trim-left', 10, false);
  assert.deepEqual(previewClipBounds(target, d), {start: 39, duration: 41});
  assert.deepEqual(previewClipBounds(after, d), {start: 80, duration: 40});
});
test('ripple preview leaves earlier clips and every other track unchanged', () => {
  const d = drag('trim-right', -10);
  assert.deepEqual(previewClipBounds({...target, id: 'before', start_frame: 0, duration_frames: 29}, d), {start: 0, duration: 29});
  assert.deepEqual(previewClipBounds({...after, track_id: 'A1'}, d), {start: 80, duration: 40});
});
test('move clamps to timeline origin and does not ripple followers', () => {
  const d = drag('move', -50);
  assert.deepEqual(previewClipBounds(target, d), {start: 0, duration: 51});
  assert.deepEqual(previewClipBounds(after, d), {start: 80, duration: 40});
});
test('one drag delta previews both selected clips across tracks', () => {
  const audio = {...after, id: 'audio', track_id: 'A1'};
  const state = {...drag('move', 19), moveIds: new Set([target.id, audio.id])};
  assert.deepEqual(previewClipBounds(target, state), {start: 48, duration: 51});
  assert.deepEqual(previewClipBounds(audio, state), {start: 99, duration: 40});
  assert.deepEqual(previewClipBounds(after, state), {start: 80, duration: 40});
});
test('cleared drag restores saved bounds without mutating any document object', () => {
  const before = structuredClone([target, after]);
  previewClipBounds(target, drag('trim-left', 10));
  assert.deepEqual(previewClipBounds(target, null), {start: 29, duration: 51});
  assert.deepEqual([target, after], before);
});
