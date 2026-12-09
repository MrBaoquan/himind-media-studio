import test from 'node:test';
import assert from 'node:assert/strict';
import {activeCaptionClips, captionLines, captionLayout, captionRows, hasTimelineCaptions} from '../src/features/timeline/caption-layout.ts';

const fixture = () => ({tracks: [
  {kind: 'subtitle', role: 'caption', clips: [{id: 'a', start_frame: 38, duration_frames: 80, text: '第一条'}, {id: 'b', start_frame: 118, duration_frames: 40, text: '第二条'}]},
  {kind: 'subtitle', role: 'text', clips: [{id: 'title', start_frame: 0, duration_frames: 300, text: '标题'}]},
  {kind: 'subtitle', muted: true, clips: [{id: 'hidden', start_frame: 0, duration_frames: 300, text: '隐藏'}]},
  {kind: 'subtitle', clips: [{id: 'empty', start_frame: 0, duration_frames: 300, text: '   '}]},
]});
test('captions switch at exact half-open boundaries without leaking titles, muted or empty cues', () => {
  const doc = fixture(), before = structuredClone(doc);
  assert.deepEqual(activeCaptionClips(doc, 37), []);
  assert.deepEqual(activeCaptionClips(doc, 38).map(c => c.id), ['a']);
  assert.deepEqual(activeCaptionClips(doc, 118).map(c => c.id), ['b']);
  assert.deepEqual(activeCaptionClips(doc, 158), []);
  assert.deepEqual(doc, before);
});
test('overlapping caption tracks retain stable start order including legacy tracks without role', () => {
  const doc = fixture(); doc.tracks.push({kind: 'subtitle', clips: [{id: 'early', start_frame: 20, duration_frames: 100, text: '较早'}]});
  assert.deepEqual(activeCaptionClips(doc, 50).map(c => c.id), ['early', 'a']);
});
test('deterministic caption wrapping preserves newlines, CJK, latin and combining marks', () => {
  assert.deepEqual(captionLines('一二三四五六七八九十一二三四五六七'), ['一二三四五六七八九十一二三四五六', '七']);
  assert.deepEqual(captionLines('  第一行\r\n第二行\r第三行  '), ['第一行', '第二行', '第三行']);
  assert.deepEqual(captionLines('a'.repeat(30)), ['a'.repeat(29), 'a']);
  assert.deepEqual(captionLines('一'.repeat(16) + '\u0301二'), ['一'.repeat(16) + '\u0301', '二']);
});
test('caption availability is independent of playhead and titles; default layout is canvas-relative', () => {
  assert.equal(hasTimelineCaptions(null), false);
  assert.equal(hasTimelineCaptions({tracks: [fixture().tracks[1]]}), false);
  assert.equal(hasTimelineCaptions(fixture()), true);
  assert.equal(captionLayout.font_size * 2160 / captionLayout.reference_width, 112);
  assert.equal(captionLayout.bottom_margin, .08);
});

test('caption styling uses canvas anchors and scaled line spacing', () => {
  const doc = fixture();
  const clip = doc.tracks[0].clips[0];
  clip.text = '前半句，后半句\n下一行';
  clip.text_style = {caption_align: 'right', position_x: 0.3, position_y: 0.82, font_size: 48};
  const rows = captionRows(doc, 38);
  assert.deepEqual(rows.map(({text, align, x, y, size, centerY, offset}) => ({text, align, x, y, size, centerY, offset})), [
    {text: '前半句，后半句', align: 'right', x: 0.94, y: 0.82, size: 48, centerY: true, offset: 60},
    {text: '下一行', align: 'right', x: 0.94, y: 0.82, size: 48, centerY: true, offset: 0},
  ]);
  assert.equal(captionRows(doc, 118)[0].centerY, false);
});
