import test from 'node:test';
import assert from 'node:assert/strict';
import {snapshotColorGrade, planColorGradePaste} from '../src/features/timeline/color-reuse.ts';

const grade = {brightness: .2, contrast: 1.2, saturation: .9, gamma: 1.1, lut: ''};
const clip = (id, color = {}) => ({id, track_id: 'V1', start_frame: 0, duration_frames: 60, media_id: 'gray', source_in_frame: 12, source_out_frame: 72, volume_db: -3, transform: {scale: .8}, color});
const timeline = () => ({tracks: [{id: 'V1', kind: 'video', clips: [clip('a'), clip('b', {brightness: -.1, keyframes: [{frame: 0, brightness: .5}]})]}, {id: 'A1', kind: 'audio', clips: [{...clip('voice'), track_id: 'A1'}]}]});
test('copy samples an animated clip in local frames and returns a detached static grade with LUT', () => {
  const source = {...clip('source'), start_frame: 100, color: {lut: 'looks/day.cube', keyframes: [{frame: 0, brightness: 0}, {frame: 40, brightness: .4}]}};
  assert.deepEqual(snapshotColorGrade(source, 120), {...grade, brightness: .2, contrast: 1, saturation: 1, gamma: 1, lut: 'looks/day.cube'});
  const copied = snapshotColorGrade(source, 120);source.color.keyframes[0].brightness = -.5;assert.equal(copied.brightness, .2);
  assert.equal(copied.keyframes, undefined);
});
test('batch paste replaces only grading atomically, preserves source/timing/transform/audio and never mutates inputs', () => {
  const doc = timeline(), before = structuredClone(doc), plan = planColorGradePaste(doc, ['a','b','a'], grade);
  assert.equal(plan.reason, '');assert.equal(plan.commands.length, 2);assert.deepEqual(doc, before);
  for (const command of plan.commands) {
    const original = doc.tracks[0].clips.find(c => c.id === command.clip_id);
    assert.deepEqual(command.clip, {...original, color: grade});assert.equal(command.clip.color.keyframes, undefined);
    assert.notEqual(command.clip.color, grade);
  }
});
test('one locked, missing or non-picture target prevents every paste command', () => {
  for (const mutate of [doc => {doc.tracks[0].locked = true;}, doc => {doc.tracks[0].clips[1].locked = true;}]) {
    const doc = timeline();mutate(doc);assert.deepEqual(planColorGradePaste(doc, ['a','b'], grade).commands, []);
  }
  assert.match(planColorGradePaste(timeline(), ['a','missing'], grade).reason, /已变化/);
  assert.match(planColorGradePaste(timeline(), ['a','voice'], grade).reason, /音频或字幕/);
  assert.match(planColorGradePaste(timeline(), ['a'], null).reason, /先复制/);
});
test('identical static targets are no-ops; animated targets and stale LUT values are explicitly replaced', () => {
  const doc = timeline();doc.tracks[0].clips[0].color = {...grade};
  assert.equal(planColorGradePaste(doc, ['a'], grade).commands.length, 0);
  assert.equal(planColorGradePaste(doc, ['a','b'], grade).commands.length, 1);
  doc.tracks[0].clips[0].color.lut = 'looks/old.cube';assert.equal(planColorGradePaste(doc, ['a'], grade).commands.length, 1);
  assert.equal(planColorGradePaste(doc, ['a'], grade).commands[0].clip.color.lut, '');
});
