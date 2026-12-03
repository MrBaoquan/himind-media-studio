import test from 'node:test';
import assert from 'node:assert/strict';
import {planSubtitleReplace} from '../src/features/timeline/subtitle-replace.ts';

const clip = (id, text, extra = {}) => ({id, track_id: 'S1', start_frame: 17, duration_frames: 41, text, text_style: {font_size: 44}, ...extra});
const doc = () => ({schema: 'himind.timeline.v1', revision: 117, tracks: [
  {id: 'S1', kind: 'subtitle', role: 'caption', clips: [clip('a', '年后，门后'), clip('b', '保留')]},
  {id: 'S2', kind: 'subtitle', role: 'caption', muted: true, clips: [clip('c', '后', {track_id: 'S2'})]},
  {id: 'TXT1', kind: 'subtitle', role: 'text', clips: [clip('title', '后', {track_id: 'TXT1'})]},
  {id: 'V1', kind: 'video', clips: [clip('video', '后', {track_id: 'V1'})]},
]});
const options = (extra = {}) => ({query: '后', replacement: '之后', trackId: 'S1', caseSensitive: true, ...extra});

test('one existing command batch preserves timing, styling, track identities and input objects', () => {
  const timeline = doc(), before = structuredClone(timeline), plan = planSubtitleReplace(timeline, options());
  assert.deepEqual(timeline, before);
  assert.equal(plan.revision, 117); assert.equal(plan.changes.length, 1); assert.equal(plan.occurrences, 2);
  assert.equal(plan.commands[0].clip.text, '年之后，门之后');
  const expected = {...before.tracks[0].clips[0], text: '年之后，门之后'};
  assert.deepEqual(plan.commands[0], {op: 'update_clip', track_id: 'S1', clip_id: 'a', clip: expected});
});
test('explicit all-caption scope includes hidden captions while excluding ordinary titles and video', () => {
  const plan = planSubtitleReplace(doc(), options({trackId: null}));
  assert.deepEqual(plan.commands.map(command => command.track_id), ['S1', 'S2']);
  assert.equal(plan.occurrences, 3);
});
test('locked tracks and clips are skipped and reported without entering the command batch', () => {
  const timeline = doc(); timeline.tracks[0].clips[0].locked = true; timeline.tracks[1].locked = true;
  const plan = planSubtitleReplace(timeline, options({trackId: null}));
  assert.equal(plan.locked, 2); assert.deepEqual(plan.commands, []);
});
test('search and replacement remain literal including regexp characters and dollar substitutions', () => {
  const timeline = doc(); timeline.tracks[0].clips = [clip('a', 'a.b [x] a.b'), clip('b', 'axb')];
  const plan = planSubtitleReplace(timeline, options({query: 'a.b', replacement: '$&$1'}));
  assert.equal(plan.changes[0].after, '$&$1 [x] $&$1'); assert.equal(plan.changes.length, 1);
});
test('Unicode case-insensitive replacement uses original match boundaries', () => {
  const timeline = doc(); timeline.tracks[0].clips = [clip('a', 'CapCut capcut 尾')];
  assert.equal(planSubtitleReplace(timeline, options({query: 'capcut', replacement: '字幕', caseSensitive: false})).changes[0].after, '字幕 字幕 尾');
  assert.equal(planSubtitleReplace(timeline, options({query: 'capcut', replacement: '字幕'})).changes[0].after, 'CapCut 字幕 尾');
});
test('empty resulting captions block the whole batch while nonempty deletions are allowed', () => {
  const timeline = doc(); timeline.tracks[0].clips = [clip('a', '后'), clip('b', '门后')];
  const blocked = planSubtitleReplace(timeline, options({replacement: ''}));
  assert.match(blocked.error, /1 条字幕为空/); assert.deepEqual(blocked.commands, []);
  timeline.tracks[0].clips.shift();
  assert.equal(planSubtitleReplace(timeline, options({replacement: ''})).commands[0].clip.text, '门');
});
test('no matches and same-value replacements have no commands; empty or stale scopes fail clearly', () => {
  assert.deepEqual(planSubtitleReplace(doc(), options({query: '不存在'})).commands, []);
  assert.deepEqual(planSubtitleReplace(doc(), options({replacement: '后'})).commands, []);
  assert.throws(() => planSubtitleReplace(doc(), options({query: ''})), /查找/);
  assert.throws(() => planSubtitleReplace(doc(), options({trackId: 'missing'})), /范围没有字幕/);
  assert.throws(() => planSubtitleReplace(doc(), options({trackId: 'TXT1'})), /范围没有字幕/);
});
test('a large match set is rejected atomically and the source remains unchanged', () => {
  const timeline = doc(); timeline.tracks[0].clips = Array.from({length: 2001}, (_, i) => clip(String(i), '后'));
  const plan = planSubtitleReplace(timeline, options());
  assert.match(plan.error, /2000/); assert.deepEqual(plan.commands, []); assert.equal(timeline.tracks[0].clips[0].text, '后');
});
