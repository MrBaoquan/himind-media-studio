import test from 'node:test';
import assert from 'node:assert/strict';
import {planClipDelete} from '../src/features/timeline/delete-command.ts';

const clip = (id, start, duration = 10) => ({id, start_frame: start, duration_frames: duration});
const fixture = () => ({tracks: [{id: 'V1', clips: [clip('a', 0), clip('b', 10), clip('c', 30)]}, {id: 'A1', clips: [clip('music', 0, 100)]}]});
test('delete leaves a gap; ripple uses the same explicit identities and never expands to another track', () => {
  const timeline = fixture(), before = structuredClone(timeline);
  assert.deepEqual(planClipDelete(timeline, ['a']).commands, [{op: 'lift', track_id: 'V1', clip_id: 'a'}]);
  assert.deepEqual(planClipDelete(timeline, ['a'], true).commands, [{op: 'ripple_delete', track_id: 'V1', clip_id: 'a'}]);
  assert.deepEqual(timeline, before);
});
test('multi-selection is deduplicated and ordered from right to left across tracks', () => {
  assert.deepEqual(planClipDelete(fixture(), ['a', 'c', 'b', 'a', 'music'], true).commands.map(c => c.clip_id), ['c', 'b', 'a', 'music']);
});
test('missing or stale selection cannot partially delete', () => {
  for (const [doc, ids] of [[null, ['a']], [fixture(), []], [fixture(), ['a', 'gone']]]) assert.equal(planClipDelete(doc, ids).commands.length, 0);
});
test('locked selection or track blocks the entire batch in both deletion modes', () => {
  for (const ripple of [false, true]) for (const kind of ['track', 'clip']) {
    const doc = fixture();(kind === 'track' ? doc.tracks[0] : doc.tracks[0].clips[1]).locked = true;
    assert.match(planClipDelete(doc, ['a', 'b'], ripple).reason, /锁定/);
    assert.deepEqual(planClipDelete(doc, ['a', 'b'], ripple).commands, []);
  }
});
test('ripple protects downstream locked clips while lift and other-track locks remain independent', () => {
  const doc = fixture();doc.tracks[0].clips[2].locked = true;doc.tracks[1].locked = true;
  assert.match(planClipDelete(doc, ['a'], true).reason, /后续片段/);
  assert.equal(planClipDelete(doc, ['a']).commands.length, 1);
  doc.tracks[0].clips[2].locked = false;
  assert.equal(planClipDelete(doc, ['a'], true).commands.length, 1);
});
test('overlapping ranges cannot silently collapse time; touching edges and gaps are valid', () => {
  const doc = fixture();doc.tracks[0].clips.push(clip('overlay', 5));
  assert.match(planClipDelete(doc, ['a'], true).reason, /重叠/);
  assert.equal(planClipDelete(doc, ['a']).commands.length, 1);
  assert.equal(planClipDelete(fixture(), ['a', 'c'], true).commands.length, 2);
});
test('only main-track ripple opts into explicit caption and effect following', () => {
  const timeline = fixture();
  timeline.tracks[0].kind = 'video';
  timeline.tracks[1].kind = 'audio';
  timeline.tracks[1].role = 'music';
  timeline.tracks[1].locked = true;
  timeline.tracks.push({id: 'S1', kind: 'subtitle', clips: [clip('subtitle', 10)]});
  assert.equal(planClipDelete(timeline, ['b'], true, true).commands[0].ripple_follow, true);
  assert.equal(planClipDelete(timeline, ['b'], false, true).commands[0].ripple_follow, undefined);
  assert.match(planClipDelete(timeline, ['b', 'subtitle'], true, true).reason, /主视频轨/);
  timeline.tracks[2].locked = true;
  assert.match(planClipDelete(timeline, ['b'], true, true).reason, /字幕或音效.*锁定/);
  assert.equal(planClipDelete(timeline, ['b'], true, false).commands.length, 1);
});
