import test from 'node:test';
import assert from 'node:assert/strict';
import {mediaImportPlan, audioImportPlan} from '../src/utils/timeline-import.ts';

const timeline = {timebase:{num:30000,den:1001},tracks:[{id:'V1',kind:'video',clips:[]}]};
test('music is fitted to the sequence without inserting on the original sound track', () => {
  const source = {id:'score', audio_duration_seconds:40};
  const original = {id:'A1',kind:'audio',role:'ambience',clips:[{id:'classroom'}]};
  const sequence = {...timeline, tracks:[...timeline.tracks, original], duration_frames:750};
  const [add, level, insert] = audioImportPlan(sequence, source, 'music', 40, 'sample');
  assert.deepEqual(add, {op:'add_track',track_id:'A2',track_kind:'audio',track_role:'music'});
  assert.equal(level.track_volume_db, -18);
  assert.equal(insert.clip.duration_frames, 750);
  assert.equal(insert.clip.media_id, 'score');
  assert.equal(insert.at_frame, 0);
  assert.equal(original.clips[0].id, 'classroom');
  assert.throws(() => audioImportPlan(sequence, {id:'broken'}, 'music', 0), /无法读取音频时长/);
});
test('sound effects land at the playhead and fit the remaining sequence', () => {
  const sequence = {...timeline, duration_frames:750};
  const [add, level, insert] = audioImportPlan(sequence, {id:'transition', audio_duration_seconds:2}, 'sfx', 740, 'sample');
  assert.equal(add.track_role, 'sfx');
  assert.equal(level.track_name, '音效');
  assert.equal(insert.at_frame, 740);
  assert.equal(insert.clip.duration_frames, 10);
});
test('narration fits the selected frame without clipping or replacing existing audio', () => {
  const track = {id:'A1',kind:'audio',role:'narration',clips:[{start_frame:90,duration_frames:36}]};
  const score = {id:'A2',kind:'audio',role:'music',clips:[{start_frame:0,duration_frames:432}]};
  const sequence = {...timeline, timebase:{num:30,den:1}, duration_frames:432, tracks:[...timeline.tracks, track, score]};
  const media = {id:'voice', audio_duration_seconds:2.5};
  const [add, level, put] = audioImportPlan(sequence, media, 'narration', 100, 'sample');
  assert.equal(add.track_role, 'narration');
  assert.equal(level.track_name, '旁白');
  assert.equal(put.at_frame, 100);
  assert.equal(put.clip.duration_frames, 75);
  assert.equal(put.track_id, 'A3');
  const [reuse] = audioImportPlan(sequence, media, 'narration', 357, 'sample');
  assert.equal(reuse.track_id, 'A1');
  assert.throws(() => audioImportPlan(sequence, media, 'narration', 358), /旁白超出时间轴/);
  assert.throws(() => audioImportPlan(sequence, media, 'narration', -1), /旁白超出时间轴/);
});
test('import preserves source duration and embedded audio as linked timeline clips', () => {
  const plan = mediaImportPlan(timeline,{artifact_id:'source',kind:'video/mp4'},{video_duration_seconds:7.5,audio_duration_seconds:7.5},0,undefined,'sample');
  const inserts=plan.commands.filter(x=>x.op==='insert');
  assert.equal(inserts.length,2);
  assert.equal(plan.duration,225);
  assert.equal(inserts[0].clip.linked_group,inserts[1].clip.linked_group);
  assert.equal(inserts[0].clip.media_id,inserts[1].clip.media_id);
  assert.ok(plan.commands.some(x=>x.op==='add_track'&&x.track_kind==='audio'));
});
test('silent video, still image and standalone sound have distinct track requirements', () => {
  assert.equal(mediaImportPlan(timeline,{artifact_id:'silent',kind:'video/mp4'},{video_duration_seconds:2}).commands.filter(x=>x.op==='insert').length,1);
  const audio=mediaImportPlan(timeline,{artifact_id:'sound',kind:'audio/wav'},{audio_duration_seconds:2});
  assert.equal(audio.duration,60);
  assert.equal(audio.commands[0].track_kind,'audio');
  assert.equal(mediaImportPlan(timeline,{artifact_id:'image',kind:'image/png'}).duration,90);
  assert.equal(mediaImportPlan(timeline,{artifact_id:'image',kind:'image/png'},{kind:'image',video_duration_seconds:1}).duration,90);
  const shortSound = mediaImportPlan(timeline,{artifact_id:'source',kind:'video/mp4'},{video_duration_seconds:3,audio_duration_seconds:2});
  assert.equal(shortSound.commands.filter(x=>x.op==='insert')[1].clip.duration_frames,60);
});
