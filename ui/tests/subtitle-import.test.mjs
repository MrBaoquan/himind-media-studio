import test from 'node:test';
import assert from 'node:assert/strict';
import {parseSrt, planSubtitleImport} from '../src/features/timeline/subtitle-import.ts';

const doc = () => ({schema:'himind.timeline.v1', revision:70, timebase:{num:30,den:1}, duration_frames:240, canvas:{width:2160,height:3840}, tracks:[
  {id:'S1',kind:'subtitle',role:'caption',index:1,locked:true,clips:[{id:'old',track_id:'S1',start_frame:0,duration_frames:80,text:'保留'}]},
  {id:'TXT1',kind:'subtitle',role:'text',index:2,clips:[{id:'title',track_id:'TXT1',start_frame:0,duration_frames:80,text:'标题'}]},
]});
test('UTF-8 BOM, CRLF, multiline and supported SRT formatting retain plain text safely',()=>{
  assert.deepEqual(parseSrt('\uFEFF1\r\n00:00:00,500 --> 00:00:01,500\r\n<b>你好</b>\r\n第二行\r\n\r\n2\r\n00:00:01.500 --> 00:00:02.400\r\n<script>literal</script>'),[
    {start:.5,end:1.5,text:'你好\n第二行'},{start:1.5,end:2.4,text:'<script>literal</script>'}]);
});
test('sequence numbers are optional, cue timing order is preserved until planning',()=>{
  assert.equal(parseSrt('00:00:02,000 --> 00:00:03,000\n后\n\n1\n00:00:00,000 --> 00:00:01,000\n前')[0].start,2);
});
test('empty, broken ranges, reversed/zero ranges and missing text reject the whole import',()=>{
  for(const input of ['', '1\nwrong\ntext','1\n00:61:00,000 --> 00:62:00,000\ntext', '1\n00:00:02,000 --> 00:00:01,000\ntext','1\n00:00:01,000 --> 00:00:01,000\ntext','1\n00:00:01,000 --> 00:00:02,000\n<b></b>'])assert.throws(()=>parseSrt(input));
  assert.throws(()=>parseSrt('1\n00:00:00,000 --> 00:00:01,000\n正常\n\n2\nwrong\n错误'),/第 2 条/);
});
test('limits cover UTF-8 byte length and total cue count',()=>{
  assert.throws(()=>parseSrt('中'.repeat(700000)),/2 MB/);
  assert.throws(()=>parseSrt(Array(2001).fill('1\n00:00:00,000 --> 00:00:01,000\nx').join('\n\n')),/2000/);
});
test('one atomic batch allocates new tracks, preserving locked captions, titles and input objects',()=>{
  const timeline=doc(),before=structuredClone(timeline),cues=[{start:.5,end:1.5,text:'一'},{start:1.5,end:2.4,text:'二'}];
  const plan=planSubtitleImport(timeline,cues,'test');
  assert.deepEqual(plan.trackIds,['S2']);assert.equal(plan.commands.length,3);
  assert.deepEqual(plan.clips.map(c=>[c.start_frame,c.duration_frames]),[[15,30],[45,27]]);
  assert.deepEqual(timeline,before);assert.equal(plan.commands[0].track_role,'caption');
  assert.ok(plan.commands.slice(1).every(c=>c.track_id==='S2'));
});
test('overlap is retained on separate lanes; exact boundaries reuse a lane without overwrite',()=>{
  const plan=planSubtitleImport(doc(),[{start:1,end:3,text:'长'},{start:2,end:2.5,text:'短'},{start:3,end:4,text:'续'}],'overlap');
  assert.deepEqual(plan.trackIds,['S2','S3']);assert.deepEqual(plan.clips.map(c=>c.track_id),['S2','S3','S2']);
  assert.equal(plan.clips[0].duration_frames,60);
});
test('29.97 fps uses rational timebase and rounds endpoints independently',()=>{
  const timeline={...doc(),timebase:{num:30000,den:1001},duration_frames:300};
  const plan=planSubtitleImport(timeline,[{start:1.001,end:2.002,text:'精确'},{start:2.002,end:3.003,text:'连续'}],'fps');
  assert.deepEqual(plan.clips.map(c=>[c.start_frame,c.duration_frames]),[[30,30],[60,30]]);
});
test('SRT export round-trip retains 29.97 fps frame boundaries and multiline cues',()=>{
  const timeline={...doc(),timebase:{num:30000,den:1001},duration_frames:300,tracks:[
    {id:'S1',kind:'subtitle',role:'caption',index:1,clips:[{id:'cue-1',track_id:'S1',start_frame:1,duration_frames:30,text:'第一行\n第二行'}]},
    {id:'S2',kind:'subtitle',role:'caption',index:2,clips:[{id:'cue-2',track_id:'S2',start_frame:2,duration_frames:8,text:'重叠字幕'}]},
    {id:'TXT1',kind:'subtitle',role:'text',index:3,clips:[{id:'title',track_id:'TXT1',start_frame:0,duration_frames:30,text:'画面标题'}]},
  ]};
  const exported='1\n00:00:00,033 --> 00:00:01,034\n第一行\n第二行\n\n2\n00:00:00,067 --> 00:00:00,334\n重叠字幕\n\n';
  const imported=planSubtitleImport({...timeline,tracks:[]},parseSrt(exported),'roundtrip');
  assert.deepEqual(imported.clips.map(c=>[c.start_frame,c.duration_frames,c.text]),[[1,30,'第一行\n第二行'],[2,8,'重叠字幕']]);
});
test('invalid, sub-frame and out-of-sequence cues fail instead of truncating or partially importing',()=>{
  for(const cue of [{start:0,end:9,text:'越界'},{start:1,end:1.001,text:'太短'},{start:-1,end:1,text:'负值'},{start:0,end:1,text:''},{start:NaN,end:1,text:'数值'}])assert.throws(()=>planSubtitleImport(doc(),[cue],'invalid'));
  assert.throws(()=>planSubtitleImport(doc(),[],'empty'),/没有/);
  assert.throws(()=>planSubtitleImport({...doc(),timebase:{num:0,den:1}},[{start:0,end:1,text:'x'}],'invalid'),/时基/);
});
test('out-of-order source is sorted and repeat tokens cannot collide with existing clip or track IDs',()=>{
  const timeline=doc();timeline.tracks.push({id:'S2',kind:'subtitle',index:3,clips:[{id:'caption-repeat-1',track_id:'S2',start_frame:0,duration_frames:30,text:'既有'}]});
  const plan=planSubtitleImport(timeline,[{start:2,end:3,text:'后'},{start:0,end:1,text:'前'}],'repeat');
  assert.deepEqual(plan.clips.map(c=>c.text),['前','后']);assert.deepEqual(plan.trackIds,['S3']);
  assert.ok(!plan.clips.some(c=>c.id==='caption-repeat-1'));
});
