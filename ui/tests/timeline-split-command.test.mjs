import test from 'node:test';
import assert from 'node:assert/strict';
import {planClipSplit} from '../src/features/timeline/split-command.ts';

const fixture = () => ({tracks: [{id: 'V1', clips: [{id: 'c1', track_id: 'V1', start_frame: 100, duration_frames: 200}]}]});
test('split uses explicit non-midpoint timeline frame and does not mutate input', () => {
  const timeline = fixture(), before = structuredClone(timeline);
  assert.deepEqual(planClipSplit(timeline, 'c1', 137).command, {op: 'blade', track_id: 'V1', clip_id: 'c1', at_frame: 137});
  assert.deepEqual(timeline, before);
});
test('split rejects half-open boundaries, outside, fractional and invalid frames', () => {
  for (const frame of [99, 100, 300, 301, 137.5, NaN, Infinity]) {
    const plan = planClipSplit(fixture(), 'c1', frame);
    assert.equal(plan.command, null);
    assert.match(plan.reason, /片段内部/);
  }
  assert.ok(planClipSplit(fixture(), 'c1', 101).command);
  assert.ok(planClipSplit(fixture(), 'c1', 299).command);
});
test('missing timeline or selection never creates a split command', () => {
  for (const [timeline, id] of [[null, 'c1'], [fixture(), ''], [fixture(), 'missing']]) {
    assert.equal(planClipSplit(timeline, id, 137).command, null);
  }
});
test('locked track and locked clip both reject split before submission', () => {
  for (const locked of ['track', 'clip']) {
    const timeline = fixture();
    (locked === 'track' ? timeline.tracks[0] : timeline.tracks[0].clips[0]).locked = true;
    const plan = planClipSplit(timeline, 'c1', 137);
    assert.equal(plan.command, null);
    assert.match(plan.reason, /锁定/);
  }
});
test('one-frame clip cannot split; adjacent clips resolve by identity', () => {
  const timeline = fixture();
  timeline.tracks[0].clips.push({id: 'c2', track_id: 'V1', start_frame: 300, duration_frames: 1});
  assert.equal(planClipSplit(timeline, 'c2', 300).command, null);
  assert.equal(planClipSplit(timeline, 'c1', 300).command, null);
  assert.equal(planClipSplit(timeline, 'c1', 299).command.clip_id, 'c1');
});
