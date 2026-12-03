import test from 'node:test';
import assert from 'node:assert/strict';
import {coverSourceFrame} from '../src/utils/cover-source-frame.ts';

const timeline = {schema:'himind.timeline.v1',revision:4,timebase:{num:30,den:1},duration_frames:300,canvas:{width:1080,height:1920},media:[{id:'v',kind:'video',uri:'aerial.mp4'}],tracks:[
  {id:'V1',kind:'video',index:1,clips:[{id:'v1',track_id:'V1',media_id:'v',start_frame:0,duration_frames:300,source_in_frame:75,transform:{fit:'cover',scale:1.2},color:{contrast:1.1}}]},
  {id:'title',kind:'subtitle',index:2,role:'text',clips:[{id:'t',track_id:'title',start_frame:0,duration_frames:300,text:'视频标题'}]},
  {id:'caption',kind:'subtitle',index:3,role:'caption',clips:[]},
  {id:'V2',kind:'video',index:4,clips:[]},
]};
const video = {artifact_id:'delivery',kind:'video/mp4',path:'delivery.mp4',lineage:{timeline_revision:4,timeline_sha256:'same-hash'}};
const context = {timeline,timeline_revision:4,timeline_sha256:'same-hash'};

test('cover uses the exact delivery picture, preserving effects and leaving saved titles intact', () => {
  const before = structuredClone(timeline);
  const frame = coverSourceFrame(context,video,3333);
  assert.equal(frame.start_frame,100);
  assert.equal(frame.burn_subtitles,false);
  assert.deepEqual(frame.timeline.tracks.map(t=>t.id),['V1','V2']);
  assert.deepEqual(frame.timeline.tracks[0],timeline.tracks[0]);
  assert.deepEqual(frame.media_paths,{v:'aerial.mp4'});
  assert.deepEqual(timeline,before);
});

test('cover cannot use a later timeline or a missing delivery snapshot', () => {
  for (const change of [{timeline_sha256:'changed'},{timeline_revision:5},{timeline:{...timeline,revision:5}},{timeline:null}]) {
    assert.throws(()=>coverSourceFrame({...context,...change},video,0),/重新导出/);
  }
  assert.throws(()=>coverSourceFrame(context,{...video,lineage:undefined},0),/重新导出/);
  for (const time of [-1,10000,NaN]) assert.throws(()=>coverSourceFrame(context,video,time),/范围/);
});
