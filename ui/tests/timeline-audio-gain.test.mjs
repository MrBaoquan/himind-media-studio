import assert from 'node:assert/strict';
import test from 'node:test';
import {previewAudioGain, audioFadeEnvelope, musicDuckGain, registerPreviewGain, previewGainState} from '../src/features/timeline/audio-gain.ts';

test('track and clip dB compose with the renderer convention including headroom', () => {
  assert.equal(previewAudioGain(), 1);
  assert.equal(previewAudioGain(6, -6), 1);
  assert.equal(previewAudioGain(-60, -60), 0.000001);
  for (const [track, clip] of [[0, 6], [0, -6], [6, 12], [12, 12], [-12, 6]]) {
    assert.ok(Math.abs(previewAudioGain(track, clip) - Math.pow(10, track / 20) * Math.pow(10, clip / 20)) < 1e-12);
  }
  assert.ok(previewAudioGain(12, 12) > 15);
  assert.equal(previewAudioGain(NaN, Infinity), 1);
});

test('linear audio fade envelope uses timeline frames and preserves clip gain', () => {
  const clip = {start_frame: 90, duration_frames: 60, transition_in: {type: 'fade', duration_frames: 12}, transition_out: {type: 'fade', duration_frames: 12}};
  for (const [frame, envelope] of [[90, 0], [96, .5], [102, 1], [120, 1], [138, 1], [144, .5], [150, 0]]) {
    assert.equal(audioFadeEnvelope(clip, frame), envelope);
    assert.equal(audioFadeEnvelope(clip, frame) * previewAudioGain(6, -6), envelope);
  }
  assert.equal(audioFadeEnvelope({...clip, transition_in: undefined, transition_out: undefined}, 90), 1);
  assert.equal(audioFadeEnvelope({...clip, transition_in: {type: 'dissolve', duration_frames: 12}}, 90), 1);
});

test('overlapping fade envelopes multiply and clamp at clip boundaries', () => {
  const clip = {start_frame: 0, duration_frames: 10, transition_in: {type: 'fade', duration_frames: 20}, transition_out: {type: 'fade', duration_frames: 20}};
  assert.equal(audioFadeEnvelope(clip, 5), .25);
  assert.equal(audioFadeEnvelope(clip, -5), 0);
  assert.equal(audioFadeEnvelope(clip, 15), 0);
});

test('music ducking follows the render envelope in program time and composes with manual gain', () => {
  const windows = [{start: 4, end: 5}, {start: 5.25, end: 6}];
  const duck = {depth_db: 9, attack_seconds: .5, release_seconds: .5};
  const reduced = 10 ** (-9 / 20);
  const midpoint = (1 + reduced) / 2;
  for (const [seconds, expected] of [[0, 1], [3.75, midpoint], [4, reduced], [5.125, 1 - (1 - reduced) * .75], [6.25, midpoint], [6.5, 1]]) {
    assert.ok(Math.abs(musicDuckGain(windows, seconds, duck) - expected) < 1e-10, String(seconds));
  }
  assert.equal(musicDuckGain([], 4, duck), 1);
  assert.equal(musicDuckGain(windows, 4.5), 1);
  assert.equal(musicDuckGain(windows, 4.5, {...duck, depth_db: 0}), 1);
  const instantaneous = {...duck, attack_seconds: 0, release_seconds: 0};
  assert.ok(Math.abs(previewAudioGain(-2, -1) * musicDuckGain(windows, 4, instantaneous) - previewAudioGain(-12)) < 1e-10);
  assert.equal(musicDuckGain(windows, 5, instantaneous), 1);
});

test('support gain observations read the live node and stale cleanup cannot unregister a new route', () => {
  const media = {volume: 1}, node = {gain: {value: 2}}, context = {state: 'running'};
  const oldDispose = registerPreviewGain(media, node, context);
  assert.deepEqual(previewGainState(media), {gain: 2, context: 'running', mediaVolume: 1});
  node.gain.value = 0.5;assert.equal(previewGainState(media).gain, 0.5);
  const dispose = registerPreviewGain(media, {gain: {value: 1}}, context);oldDispose();
  assert.equal(previewGainState(media).gain, 1);dispose();assert.equal(previewGainState(media), null);
});
