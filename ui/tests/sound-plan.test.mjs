import test from 'node:test';
import assert from 'node:assert/strict';
import {markerProblem} from '../src/features/sound-plan.ts';

test('time marker identifies the invalid field, including blanks and boundaries', () => {
  const m = {label: '开场', start: '0', end: '3.25'};
  assert.equal(markerProblem(m, 3.25), null);
  assert.equal(markerProblem({...m, label: ' '}, 4).field, 'label');
  for (const start of ['', '-1', 'NaN', '4']) assert.equal(markerProblem({...m, start}, 4).field, 'start');
  for (const end of ['', '0', 'Infinity', '4.01']) assert.equal(markerProblem({...m, end}, 4).field, 'end');
});
import {soundCues, timedStoryboardRow, timelineFromSoundPicture, timelineWithSoundCue, findSoundClip, musicDuckDepth, soundPlacement, voiceSignature} from '../src/features/sound-plan.ts';

const scenes = soundCues('| 时间 | 画面 |\n| 0–4.20 秒 | 铺设既有线路 |\n| 4.20–7.73 秒 | 三线同日开通 |\n| 7.73–14.40 秒 | 待通县市 |', []);
const video = {id: 'map', kind: 'video', uri: 'map.mp4', width: 2160, height: 3840, fps: '30/1', video_duration_seconds: 14.4, audio_duration_seconds: 14.4};
const take = (id, seconds) => ({id, seconds, uri: id + '.wav', sha256: 'file', signature: 'take'});

test('picture and sound share the saved anchor for a two-column storyboard', () => {
  const row = '| 4.20–7.73 秒 | 三线同日开通 |';
  const cue = {id: 'code-4.2-7.73', label: '三线同日开通', start: 4.2, end: 7.73};
  assert.deepEqual(timedStoryboardRow(row), {...cue, time: '4.20–7.73 秒', description: ''});
  assert.deepEqual(soundCues('| 时间 | 地图与字幕 |\n| --- | --- |\n' + row, []), [cue]);
  assert.equal(timedStoryboardRow('| 4.20–7.73 秒 | 三线同日开通 | 新线亮起 |')?.description, '新线亮起');
  assert.equal(timedStoryboardRow('| 7.73–4.20 秒 | 三线同日开通 |'), undefined);
});

test('code storyboard anchors preserve the program timebase and embedded music', () => {
  assert.deepEqual(scenes.map(cue => cue.start), [0, 4.2, 7.73]);
  const base = timelineFromSoundPicture(video, true);
  assert.equal(base.duration_frames, 432);
  assert.deepEqual(base.canvas, {width: 2160, height: 3840});
  assert.equal(base.tracks[1].role, 'music');
  assert.equal(base.tracks[1].clips[0].duration_frames, 432);
  assert.equal(timelineFromSoundPicture(video, false).tracks[1].role, 'ambience');
  assert.deepEqual(soundPlacement(scenes[2], {}, base, take('ending', 3)), {start: 232, duration: 90, planned: 232});
});

test('replacing a take retains the other narration, the original tracks and manual gain', () => {
  const base = timelineFromSoundPicture(video, true);
  const middle = timelineWithSoundCue(base, scenes[1], {gain: -2}, take('middle', 3.3), undefined);
  const both = timelineWithSoundCue(middle, scenes[2], {gain: -3, fadeIn: 0.1}, take('end', 3), undefined);
  const ending = findSoundClip(both, scenes[2]).clip;
  const revised = timelineWithSoundCue(both, scenes[2], {}, take('new-end', 3.4), undefined);
  const replacement = findSoundClip(revised, scenes[2]).clip;
  assert.deepEqual(revised.tracks.slice(0, 2), base.tracks);
  assert.deepEqual(findSoundClip(revised, scenes[1]).clip, findSoundClip(both, scenes[1]).clip);
  assert.equal(replacement.id, ending.id);
  assert.equal(replacement.media_id, 'new-end');
  assert.equal(replacement.start_frame, 232);
  assert.equal(replacement.volume_db, -3);
  assert.deepEqual(replacement.transition_in, {type: 'fade', duration_frames: 3});
  assert.equal(revised.duration_frames, 432);
});

test('an obsolete script, out-of-range take, and moved clip are distinguishable', () => {
  assert.notEqual(voiceSignature({}, {text: '旧稿'}), voiceSignature({}, {text: '新稿'}));
  const base = timelineFromSoundPicture(video, true);
  assert.throws(() => timelineWithSoundCue(base, scenes[1], {}, take('too-long', 4), undefined), /超过分镜/);
  const withMiddle = timelineWithSoundCue(base, scenes[1], {}, take('middle', 2), undefined);
  findSoundClip(withMiddle, scenes[1]).clip.start_frame = 132;
  const revised = timelineWithSoundCue(withMiddle, scenes[1], {}, take('revised', 2), undefined, true);
  assert.equal(findSoundClip(revised, scenes[1]).clip.start_frame, 132);
  const musicOnly = timelineWithSoundCue(revised, scenes[1], {musicOnly: true}, undefined, undefined);
  assert.equal(findSoundClip(musicOnly, scenes[1]), undefined);
  assert.deepEqual(musicOnly.tracks.slice(0, 2), base.tracks);
});

test('music reaches the configured depth, bridges nearby cues, and recovers', () => {
  const windows = [{start: 4.2, end: 7.5}, {start: 7.55, end: 11}];
  assert.equal(musicDuckDepth(windows, 0), 0);
  assert.ok(musicDuckDepth(windows, 4.15) > 0);
  assert.ok(Math.abs(musicDuckDepth(windows, 4.2) - 9) < 1e-8);
  assert.ok(musicDuckDepth(windows, 7.52) > 8);
  assert.ok(musicDuckDepth(windows, 11.1) > 0);
  assert.equal(musicDuckDepth(windows, 12), 0);
});
