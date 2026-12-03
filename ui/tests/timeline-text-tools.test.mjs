import test from 'node:test';
import assert from 'node:assert/strict';
import {planAddText, activeTextClips} from '../src/features/timeline/text-tools.ts';
const fixture = () => ({timebase: {num: 30000, den: 1001}, duration_frames: 500, tracks: [{id: 'S1', kind: 'subtitle', role: 'caption', clips: [{id: 'caption', start_frame: 0, duration_frames: 500}]}]});
test('title adds an independent track at playhead without moving captions and uses rational fps', () => {
  const doc = fixture(), before = structuredClone(doc), plan = planAddText(doc, 137.3, 'a');
  assert.equal(plan.clip.start_frame, 137); assert.equal(plan.clip.duration_frames, 90);
  assert.equal(plan.commands[0].track_role, 'text'); assert.equal(plan.commands[1].op, 'overwrite');
  assert.deepEqual(doc, before);
});
test('new overlapping title uses another track; hidden and locked tracks stay untouched', () => {
  const doc = fixture(); doc.tracks.push({id: 'TXT1', kind: 'subtitle', role: 'text', clips: [{start_frame: 0, duration_frames: 90}]});
  assert.equal(planAddText(doc, 30, 'a').clip.track_id, 'TXT2');
  assert.equal(planAddText(doc, 100, 'a').clip.track_id, 'TXT1');
  doc.tracks[1].locked = true; assert.equal(planAddText(doc, 100, 'a').clip.track_id, 'TXT2');
  doc.tracks[1].locked = false; doc.tracks[1].muted = true; assert.equal(planAddText(doc, 100, 'a').clip.track_id, 'TXT2');
});
test('preview selects only visible ordinary text on half-open intervals', () => {
  const doc = fixture(); doc.tracks.push({id: 'TXT1', kind: 'subtitle', role: 'text', index: 1, clips: [{id: 't', start_frame: 10, duration_frames: 20}]});
  assert.deepEqual(activeTextClips(doc, 9), []); assert.equal(activeTextClips(doc, 10)[0].id, 't');
  assert.deepEqual(activeTextClips(doc, 30), []); doc.tracks[1].muted = true; assert.deepEqual(activeTextClips(doc, 20), []);
});
