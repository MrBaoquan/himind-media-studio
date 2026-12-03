import test from 'node:test';
import assert from 'node:assert/strict';
import {planClipTrim, planClipDurationStep, trimShortcut} from '../src/features/timeline/trim-command.ts';

const fixture = (num = 30, den = 1) => ({timebase: {num, den}, tracks: [{id: 'V1', clips: [{id: 'a', start_frame: 29, duration_frames: 51}, {id: 'b', start_frame: 80, duration_frames: 40}]}, {id: 'A1', locked: true, clips: [{id: 'music', start_frame: 0, duration_frames: 312}]}]});
test('left and right playhead trims use explicit frame deltas and preserve input', () => {
  const doc = fixture(), before = structuredClone(doc);
  for (const ripple of [false, true]) {
    assert.deepEqual(planClipTrim(doc, 'a', 39, 'left', ripple).command, {op: 'trim_edge', track_id: 'V1', clip_id: 'a', edge: 'left', delta_frames: 10, ripple});
    assert.equal(planClipTrim(doc, 'a', 70, 'right', ripple).command.delta_frames, -10);
  }
  assert.deepEqual(doc, before);
});
test('empty/stale selection and out-of-range frames do not produce commands', () => {
  for (const [doc, id, frame] of [[null, 'a', 39], [fixture(), 'missing', 39], [fixture(), 'a', 28], [fixture(), 'a', 81], [fixture(), 'a', 39.5]]) assert.equal(planClipTrim(doc, id, frame, 'left').command, null);
});
test('unchanged boundaries and a zero-length result are blocked', () => {
  for (const [edge, frame] of [['left', 29], ['right', 80], ['left', 80], ['right', 29]]) assert.equal(planClipTrim(fixture(), 'a', frame, edge).command, null);
});
test('half-second steps honor integer and rational timebases with nearest-frame rounding', () => {
  for (const [num, den, frames] of [[25, 1, 13], [30, 1, 15], [50, 1, 25], [30000, 1001, 15], [60000, 1001, 30]]) {
    assert.equal(planClipDurationStep(fixture(num, den), 'a', -.5).command.delta_frames, -frames);
    assert.equal(planClipDurationStep(fixture(num, den), 'a', .5).command.delta_frames, frames);
  }
});
test('duration steps preserve one frame and reject invalid timebases', () => {
  const doc = fixture();doc.tracks[0].clips[0].duration_frames = 16;
  assert.ok(planClipDurationStep(doc, 'a', -.5).command);
  doc.tracks[0].clips[0].duration_frames = 15;
  assert.equal(planClipDurationStep(doc, 'a', -.5).command, null);
  for (const [num, den] of [[0, 1], [30, 0], [Infinity, 1]]) assert.equal(planClipDurationStep(fixture(num, den), 'a', -.5).command, null);
});
test('all affected locks block ripple while other-track locks remain independent', () => {
  for (const kind of ['track', 'target', 'follower']) {
    const doc = fixture();(kind === 'track' ? doc.tracks[0] : doc.tracks[0].clips[kind === 'target' ? 0 : 1]).locked = true;
    assert.equal(planClipTrim(doc, 'a', 70, 'right', true).command, null);
  }
  const doc = fixture();doc.tracks[0].clips[1].locked = true;
  assert.ok(planClipTrim(doc, 'a', 70, 'right').command);
  assert.ok(planClipTrim(fixture(), 'a', 70, 'right', true).command);
});
test('overlap is blocked before sending ripple or normal extension', () => {
  const doc = fixture();doc.tracks[0].clips[1].start_frame = 70;
  assert.equal(planClipTrim(doc, 'a', 60, 'right', true).command, null);
});
test('bracket physical codes and shifted brace keys map consistently; modified commands are ignored', () => {
  const e = {code: '', key: '', shiftKey: false, ctrlKey: false, metaKey: false, altKey: false};
  assert.deepEqual(trimShortcut({...e, code: 'BracketLeft'}), {edge: 'left', ripple: false});
  assert.deepEqual(trimShortcut({...e, key: '}', shiftKey: true}), {edge: 'right', ripple: true});
  for (const mod of ['ctrlKey', 'metaKey', 'altKey']) assert.equal(trimShortcut({...e, code: 'BracketRight', [mod]: true}), null);
  assert.equal(trimShortcut({...e, key: 'b'}), null);
});
