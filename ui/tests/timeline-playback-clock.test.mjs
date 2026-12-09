import assert from 'node:assert/strict';
import test from 'node:test';
import {timelineFps, clipPlaybackRate, clipSourceTime, syncPreviewMedia, timelineTimecode, timelineFrameFromTimecode} from '../src/features/timeline/playback-clock.ts';

test('jump timecode round-trips nominal frame labels at integer and rational rates', () => {
  for (const fps of [24, 25, 30, 30000 / 1001, 60]) {
    for (const frame of [0, 1, 1799, 108000]) assert.equal(timelineFrameFromTimecode(timelineTimecode(frame, fps), fps), frame);
  }
  assert.equal(timelineFrameFromTimecode('59:59', 30), 107970);
  assert.equal(timelineFrameFromTimecode('00：02：01：05', 25), 3030);
  for (const invalid of ['-1:00', '00:60', '00:00:60:00', '00:00:00:30', '1:2:3:4:5', '']) {
    assert.equal(timelineFrameFromTimecode(invalid, 30), null);
  }
});

test('integer and rational frame rates map frames to elapsed seconds', () => {
  for (const [num, den] of [[30, 1], [24000, 1001], [30000, 1001], [60000, 1001]]) {
    const fps = timelineFps({num, den});
    assert.equal(fps, num / den);
    assert.ok(Math.abs(clipSourceTime({start_frame: 0}, num, fps) - den) < 1e-9);
  }
  for (const tb of [undefined, {num: 0, den: 1}, {num: 30, den: 0}, {num: Infinity, den: 1}]) assert.equal(timelineFps(tb), 30);
});

test('source offsets, nonzero timeline starts and speed share one mapping', () => {
  const clip = {start_frame: 90, source_in_frame: 120, speed: 2};
  assert.equal(clipSourceTime(clip, 105, 30), 5);
  assert.equal(clipSourceTime(clip, 105, 30, false), 4);
  assert.equal(clipSourceTime(clip, 0, 30), 4);
  assert.equal(clipSourceTime({...clip, speed: 0.5}, 150, 30), 5);
});

test('a native transport advances at the requested speed without repeated corrective seeks', () => {
  for (const speed of [0.25, 0.5, 1, 2, 4]) {
    let time = 4, seeks = 0;
    const media = {playbackRate: 1, preservesPitch: false, get currentTime() {return time;}, set currentTime(value) {time = value; seeks++;}};
    const clip = {start_frame: 90, source_in_frame: 120, speed};
    for (let step = 0; step < 120; step++) {
      syncPreviewMedia(media, clipSourceTime(clip, 90 + step / 2, 30), clipPlaybackRate(speed), 0.12);
      assert.equal(media.playbackRate, speed);
      time += media.playbackRate / 60;
    }
    assert.equal(seeks, 0);
    assert.equal(media.preservesPitch, true);
    assert.ok(Math.abs(time - (4 + 2 * speed)) < 1e-9);
  }
});

test('seek and speed changes apply immediately while small clock drift stays smooth', () => {
  const media = {currentTime: 3.05, playbackRate: 1, preservesPitch: false};
  syncPreviewMedia(media, 3, 2, 0.12);assert.equal(media.currentTime, 3.05);
  syncPreviewMedia(media, 8, 0.5, 0.12);assert.equal(media.currentTime, 8);assert.equal(media.playbackRate, 0.5);
  for (const speed of [undefined, 0, -1, NaN, Infinity]) assert.equal(clipPlaybackRate(speed), 1);
});

test('fractional-rate timecodes always contain integral bounded frame fields', () => {
  for (const fps of [24000 / 1001, 30000 / 1001, 60000 / 1001, 30]) {
    const nominal = Math.round(fps);
    for (const frame of [0, 29, 30, 1799, 1800, 107892, 215784]) {
      const code = timelineTimecode(frame, fps);assert.match(code, /^\d{2}:\d{2}:\d{2}:\d{2}$/);
      const [h, m, s, f] = code.split(':').map(Number);assert.ok(f < nominal);
      assert.equal(((h * 60 + m) * 60 + s) * nominal + f, frame);
    }
  }
  assert.equal(timelineTimecode(1800, 30000 / 1001), '00:01:00:00');
  assert.equal(timelineTimecode(-2, 30), '00:00:00:00');
});

test('paused one-frame edits seek precisely at rational frame rates and every supported speed', () => {
  for (const fps of [30, 24000 / 1001, 30000 / 1001, 60000 / 1001]) {
    for (const speed of [0.25, 0.5, 1, 2, 4]) {
      const clip = {start_frame: 1800, source_in_frame: 75, speed};
      const media = {currentTime: clipSourceTime(clip, 2799, fps), playbackRate: speed, preservesPitch: true};
      for (const frame of [2800, 2801, 2800, 2799]) {
        const target = clipSourceTime(clip, frame, fps);
        syncPreviewMedia(media, target, speed, .15, false);
        assert.ok(Math.abs(media.currentTime - target) < 1e-6);
      }
    }
  }
});

test('pausing resolves live drift once without repeating an unchanged precise seek', () => {
  let time = 10.05, seeks = 0;
  const media = {playbackRate: 1, preservesPitch: true, get currentTime() {return time;}, set currentTime(value) {time = value; seeks++;}};
  syncPreviewMedia(media, 10, 1, .12, true);
  assert.equal(seeks, 0);
  syncPreviewMedia(media, 10, 1, .12, false);
  assert.equal(time, 10); assert.equal(seeks, 1);
  syncPreviewMedia(media, 10, 1, .12, false);
  assert.equal(seeks, 1);
});
