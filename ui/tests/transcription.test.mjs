import test from 'node:test';
import assert from 'node:assert/strict';
import {recognitionAuditionRange, recognitionProviders, validateRecognitionScope, correctionRows, correctedCues, planRecognitionImport, readRecognitionDraft, transcriptionBaseline} from '../src/features/timeline/transcription.ts';

const doc = () => ({schema:'himind.timeline.v1',revision:1,timebase:{num:30,den:1},duration_frames:300,canvas:{width:640,height:360},tracks:[
  {id:'A1',kind:'audio',index:1,clips:[{id:'voice',track_id:'A1',media_id:'voice',start_frame:60,duration_frames:120}]},
  {id:'A2',kind:'audio',index:2,muted:true,clips:[{id:'muted',track_id:'A2',start_frame:0,duration_frames:300}]},
  {id:'S1',kind:'subtitle',role:'caption',index:3,locked:true,clips:[{id:'old',track_id:'S1',start_frame:60,duration_frames:30,text:'保留'}]},
  {id:'TXT1',kind:'subtitle',role:'text',index:4,clips:[{id:'title',track_id:'TXT1',start_frame:90,duration_frames:30,text:'标题'}]},
]});
const source = {schema:'himind.timeline.transcription-source.v1',timeline_revision:1,timeline_sha256:'timeline',start_frame:60,duration_frames:120,sample_rate:16000,path:'.himind-media/asr.wav',sha256:'audio'};
const prepared = {state:'ready',source,file:'C:/workspace/.himind-media/asr.wav',duration_seconds:4};
const provider = (id, overrides={}) => ({id,display_name:'服务 '+id,health:{state:'ready'},media_capabilities:[{capability:'audio.transcribe',adapter:'openai-audio',execution_mode:'sync',health:{state:'ready'},model:'whisper-1',models:['whisper-1'],...overrides}]});

test('service choices require available synchronous ASR and bind service/model without fallback',()=>{
  const choices=recognitionProviders({providers:[provider('ok'),provider('fish',{adapter:'fish-audio-asr',model:'transcribe',models:[]}),provider('bad',{adapter:'unknown'}),provider('async',{execution_mode:'async'}),provider('missing',{health:{state:'blocked'}}),{...provider('offline'),health:{state:'blocked'}}]});
  assert.equal(choices.length,2);assert.equal(choices[0].service,'custom:ok');assert.equal(choices[0].model,'whisper-1');assert.equal(choices[0].pricingKnown,false);
  assert.deepEqual(recognitionProviders({providers:[]}),[]);
});
test('clip/track/range use program time and honor muted/solo audio with no mutation',()=>{
  const timeline=doc(),before=structuredClone(timeline);
  assert.deepEqual(validateRecognitionScope(timeline,{scope:'clip',track_id:'A1',clip_id:'voice'}),{start:60,end:180});
  assert.deepEqual(validateRecognitionScope(timeline,{scope:'track',track_id:'A1'}),{start:0,end:300});
  assert.deepEqual(validateRecognitionScope(timeline,{scope:'range',start_frame:90,end_frame:150}),{start:90,end:150});
  assert.throws(()=>validateRecognitionScope(timeline,{scope:'track',track_id:'A2'}),/不可听/);
  for(const [start,end] of [[0,30],[100,100],[-1,100],[0,301],[NaN,100],[.5,100]])assert.throws(()=>validateRecognitionScope(timeline,{scope:'range',start_frame:start,end_frame:end}));
  assert.deepEqual(timeline,before);
  timeline.tracks[0].solo=true;timeline.tracks[1].muted=false;
  assert.throws(()=>validateRecognitionScope(timeline,{scope:'track',track_id:'A2'}),/不可听/);
  timeline.tracks[0].muted=true;
  assert.deepEqual(validateRecognitionScope(timeline,{scope:'track',track_id:'A1'}),{start:0,end:300});
  assert.throws(()=>validateRecognitionScope(timeline,{scope:'track',track_id:'A2'}),/不可听/);
});
test('ten minute duration limit and sequence timebase fail before any provider request',()=>{
  const timeline=doc();timeline.duration_frames=18001;
  assert.throws(()=>validateRecognitionScope(timeline,{scope:'range',start_frame:0,end_frame:18001}),/10 分钟/);
  assert.deepEqual(validateRecognitionScope(timeline,{scope:'range',start_frame:0,end_frame:18000}),{start:0,end:18000});
  timeline.timebase.num=0;assert.throws(()=>validateRecognitionScope(timeline,{scope:'track',track_id:'A1'}),/时基/);
});
test('correction is frame-exact for 29.97 fps, never reapplies source speed',()=>{
  const timeline={...doc(),timebase:{num:30000,den:1001}},cues=[{start:60*1001/30000,end:90*1001/30000,text:'原文'}];
  const rows=correctionRows(timeline,cues);assert.deepEqual(rows,[{start:'60',end:'90',text:'原文'}]);
  assert.deepEqual(correctionRows(timeline,correctedCues(timeline,source,rows)),rows);
});

test('audition seeks relative to the prepared WAV and rejects invalid correction boundaries',()=>{
  const fps=30000/1001,preparedSource={...source,start_frame:390,duration_frames:473};
  const range=recognitionAuditionRange(preparedSource,{start:'420',end:'480',text:'带乐对白'},fps);
  assert.ok(Math.abs(range.start-1.001)<1e-12);
  assert.ok(Math.abs(range.end-3.003)<1e-12);
  for(const row of [{start:'389',end:'420'},{start:'390',end:'864'},{start:'420',end:'420'},{start:'390.5',end:'420'},{start:'',end:'420'}])assert.throws(()=>recognitionAuditionRange(preparedSource,{...row,text:'字幕'},fps),/有效起止帧/);
});
test('invalid corrections reject whole batch; empty, inverted, fractional and out-of-range times are not invented',()=>{
  const good={start:'60',end:'90',text:'正常'};
  for(const bad of [{...good,start:''},{...good,start:'59'},{...good,end:'181'},{...good,end:'60'},{...good,start:'60.5'},{...good,text:'  '},{...good,text:'x'.repeat(10001)}])assert.throws(()=>correctedCues(doc(),source,[good,bad]),/第 2 条/);
  assert.throws(()=>correctedCues(doc(),source,[]));
});
test('atomic import retains locked captions/titles, skips exact duplicates, retains distinct wording and overlaps',()=>{
  const timeline=doc(),before=structuredClone(timeline),cues=[{start:2,end:3,text:'保留'},{start:3,end:4,text:'标题'},{start:3,end:4,text:'识别'},{start:3,end:4,text:'识别'}];
  const plan=planRecognitionImport(timeline,cues,'asr');assert.equal(plan.skipped,2);assert.equal(plan.clips.length,2);assert.equal(plan.trackIds.length,2);
  assert.deepEqual(timeline,before);assert.ok(plan.commands.every(command=>command.track_id!=='S1'&&command.track_id!=='TXT1'));
  assert.throws(()=>planRecognitionImport(timeline,[cues[0]],'asr'),/重复/);
  assert.throws(()=>planRecognitionImport(timeline,[cues[0],{start:0,end:11,text:'错误'}],'asr'),/超出/);
});
test('recovery is bound to exact timeline, keeps edited/deleted rows, and never implies successful ASR',()=>{
  const timeline=doc(),baseline=transcriptionBaseline(timeline),draft={version:1,baseline,prepared,mode:'lyrics',interrupted:true,rows:[]};
  assert.deepEqual(readRecognitionDraft(JSON.stringify(draft),baseline),draft);
  assert.equal(readRecognitionDraft(JSON.stringify(draft),transcriptionBaseline({...timeline,revision:2})),null);
  for(const raw of ['{',JSON.stringify({...draft,version:2}),JSON.stringify({...draft,rows:[{start:60,end:'90',text:'bad'}]}),'x'.repeat(4*1024*1024+1)])assert.equal(readRecognitionDraft(raw,baseline),null);
});
