import test from 'node:test';
import assert from 'node:assert/strict';
import {subtitleFrameSeconds, normalizeSubtitleSeconds} from '../src/features/timeline/subtitle-timing.ts';
import {inspectNumberDraft} from '../src/features/timeline/inspector-number-value.ts';

test('subtitle seconds preserve frame positions across integer and rational timebases', () => {
  for (const timebase of [{num: 30, den: 1}, {num: 24, den: 1}, {num: 30000, den: 1001}, {num: 60000, den: 1001}]) {
    const fps = timebase.num / timebase.den;
    for (const frame of [1, 21, 80, 101, 129, 220, 300, 1234567]) {
      const seconds = subtitleFrameSeconds(frame, fps);
      assert.equal(Math.round(seconds * fps), frame);
      assert.equal(normalizeSubtitleSeconds(seconds, fps), seconds);
    }
  }
});
test('subtitle no-op and subframe edits retain the same frame without a command', () => {
  assert.equal(subtitleFrameSeconds(101, 30), 3.366667);
  assert.equal(normalizeSubtitleSeconds(3.367, 30), subtitleFrameSeconds(101, 30));
  assert.equal(normalizeSubtitleSeconds(3.4, 30), subtitleFrameSeconds(102, 30));
  assert.deepEqual(inspectNumberDraft('10.0', 10, '结束', 7.366667, 8), {value: 10, changed: false, error: ''});
});
test('empty, reversed and out-of-sequence subtitle drafts retain the old boundary', () => {
  for (const draft of ['', '-1', '0.7', '8.1']) {
    const result = inspectNumberDraft(draft, 3.366667, '结束', .733333, 8);
    assert.equal(result.value, 3.366667); assert.equal(result.changed, false); assert.ok(result.error);
  }
  assert.equal(inspectNumberDraft('0.733333', 3.366667, '结束', .733333, 8).error, '');
  assert.equal(inspectNumberDraft('8', 3.366667, '结束', .733333, 8).error, '');
});
