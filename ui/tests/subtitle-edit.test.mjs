import test from 'node:test';
import assert from 'node:assert/strict';
import {captionTextBoundaries, captionTextParts, captionMergePair, planCaptionSplit, planCaptionMerge} from '../src/features/timeline/subtitle-edit.ts';

const clip = (id, start, duration, text, extra = {}) => ({id, track_id: 'S1', start_frame: start, duration_frames: duration, text, text_style: {font_size: 44}, ...extra});
const doc = () => ({schema: 'himind.timeline.v1', revision: 125, duration_frames: 240, timebase: {num: 30, den: 1}, tracks: [
  {id: 'S1', kind: 'subtitle', clips: [clip('a', 17, 41, '你好，世界'), clip('b', 58, 40, '下一句')]},
  {id: 'TXT1', kind: 'subtitle', role: 'text', clips: [clip('title', 0, 100, '普通文本', {track_id: 'TXT1'})]},
]});

test('split preserves exact text and expresses an explicit frame through one command without mutating the document', () => {
  const timeline = doc(), before = structuredClone(timeline);
  for (const frame of [18, 37, 57]) {
    const plan = planCaptionSplit(timeline, 'a', frame, 3);
    assert.equal(plan.revision, 125);
    assert.deepEqual(plan.parts, ['你好，', '世界']);
    assert.deepEqual(plan.commands, [{op: 'split_subtitle', track_id: 'S1', clip_id: 'a', at_frame: frame, text_parts: ['你好，', '世界']}]);
  }
  assert.deepEqual(timeline, before);
});
test('split rejects sequence/clip boundaries, fractional frames, locks, titles and missing captions', () => {
  for (const frame of [0, 17, 58, 240, 37.5, NaN]) assert.throws(() => planCaptionSplit(doc(), 'a', frame, 3));
  for (const kind of ['track', 'clip']) {
    const timeline = doc(); (kind === 'track' ? timeline.tracks[0] : timeline.tracks[0].clips[0]).locked = true;
    assert.throws(() => planCaptionSplit(timeline, 'a', 37, 3), /锁定/);
  }
  for (const id of ['title', 'missing']) assert.throws(() => planCaptionSplit(doc(), id, 37, 2), /台词字幕/);
});
test('text boundary respects emoji, combining characters and CRLF while preserving all whitespace', () => {
  for (const glyph of ['👩🏽‍💻', '🇨🇳', 'e\u0301', '\r\n']) {
    const text = '前' + glyph + '后';
    for (let offset = 2; offset < 1 + glyph.length; offset++) assert.throws(() => captionTextParts(text, offset), /完整字符/);
    assert.deepEqual(captionTextParts(text, 1 + glyph.length), ['前' + glyph, '后']);
  }
  assert.deepEqual(captionTextParts('前  后', 2), ['前 ', ' 后']);
  for (const offset of [0, 4, 1.5]) assert.throws(() => captionTextParts('前  后', offset));
  assert.throws(() => captionTextParts('前  ', 1), /都需要文字/);
});
test('explicit boundary choices exclude empty halves and never split complete graphemes', () => {
  assert.deepEqual(captionTextBoundaries('  前👩🏽‍💻后  ').map(b => b.offset), [3, 10]);
  assert.deepEqual(captionTextBoundaries('   '), []);
  assert.deepEqual(captionTextBoundaries('单'), []);
  for (const boundary of captionTextBoundaries('七年后的第一封信突然出现')) {
    const parts = captionTextParts('七年后的第一封信突然出现', boundary.offset);
    assert.equal(parts.join(''), '七年后的第一封信突然出现');
    assert.ok(boundary.label.includes(' │ '));
  }
});
test('merge uses chronological adjacency, retains input state and requires explicit text joining', () => {
  const timeline = doc(); timeline.tracks[0].clips.reverse(); const before = structuredClone(timeline);
  for (const joiner of ['', ' ', '\n']) {
    const plan = planCaptionMerge(timeline, 'a', joiner, false);
    assert.equal(plan.text, '你好，世界' + joiner + '下一句');
    assert.equal(plan.gap, 0); assert.equal(plan.revision, 125);
    assert.deepEqual(plan.commands, [{op: 'merge_subtitles', track_id: 'S1', clip_ids: ['a', 'b'], joiner, fill_gap: false}]);
  }
  assert.deepEqual(timeline, before);
  assert.throws(() => planCaptionMerge(timeline, 'a', ',', false), /连接方式/);
  assert.throws(() => captionMergePair(timeline, 'b'), /最后一条/);
});
test('a temporal gap is disclosed and cannot be filled without confirmation', () => {
  const timeline = doc(); timeline.tracks[0].clips[1].start_frame = 78;
  assert.equal(captionMergePair(timeline, 'a').gap, 20);
  assert.throws(() => planCaptionMerge(timeline, 'a', '\n', false), /确认/);
  assert.equal(planCaptionMerge(timeline, 'a', '\n', true).commands[0].fill_gap, true);
});
test('overlap, out-of-sequence captions, locks, empty text, different provenance and time-dependent effects reject merge', () => {
  const changes = [
    t => {t.tracks[0].clips[1].start_frame = 57;},
    t => {t.duration_frames = 97;},
    t => {t.tracks[0].clips[1].locked = true;},
    t => {t.tracks[0].locked = true;},
    t => {t.tracks[0].clips[1].text = '  ';},
    t => {t.tracks[0].clips[1].text_style.font_size = 60;},
    t => {t.tracks[0].clips[1].source_artifact_id = 'other';},
    t => {t.tracks[0].clips[0].transition_out = {type: 'fade'};},
    t => {for (const c of t.tracks[0].clips) c.color = {keyframes: [{frame: 0}]};},
    t => {t.tracks[0].clips.push(clip('overlap', 0, 100, '重叠'));},
  ];
  for (const change of changes) {
    const timeline = doc(); change(timeline); const before = structuredClone(timeline);
    assert.throws(() => planCaptionMerge(timeline, 'a', '\n', true));
    assert.deepEqual(timeline, before);
  }
});
test('absent default speed and object key ordering do not block compatible captions', () => {
  const timeline = doc(); timeline.tracks[0].clips[1].speed = 1;
  timeline.tracks[0].clips[0].transform = {scale: 1, fit: 'contain'};
  timeline.tracks[0].clips[1].transform = {fit: 'contain', scale: 1};
  assert.equal(planCaptionMerge(timeline, 'a', '', false).text, '你好，世界下一句');
});
