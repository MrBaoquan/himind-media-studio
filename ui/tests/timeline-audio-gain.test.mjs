import assert from 'node:assert/strict';
import test from 'node:test';
import {previewAudioGain, audioFadeEnvelope, registerPreviewGain, previewGainState} from '../src/features/timeline/audio-gain.ts';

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

test('support gain observations read the live node and stale cleanup cannot unregister a new route', () => {
  const media = {volume: 1}, node = {gain: {value: 2}}, context = {state: 'running'};
  const oldDispose = registerPreviewGain(media, node, context);
  assert.deepEqual(previewGainState(media), {gain: 2, context: 'running', mediaVolume: 1});
  node.gain.value = 0.5;assert.equal(previewGainState(media).gain, 0.5);
  const dispose = registerPreviewGain(media, {gain: {value: 1}}, context);oldDispose();
  assert.equal(previewGainState(media).gain, 1);dispose();assert.equal(previewGainState(media), null);
});
