import test from 'node:test';
import assert from 'node:assert/strict';
import {checkedLocalJob, localRecognitionProviders, localRecognitionResult, localJobActive, localRecognitionStage} from '../src/features/timeline/local-transcription.ts';
import {readRecognitionDraft} from '../src/features/timeline/transcription.ts';

const prepared = {state:'ready',file:'C:/workspace/audio.wav',source:{sha256:'audio'},duration_seconds:5};
const ref = {id:'ai-123',model:'small',language:'zh'};
const job = () => ({...ref,kind:'transcribe',input:'C:\\workspace\\audio.wav',status:'running'});

test('local choices require installed multilingual model and complete runtime; never silently use online service',()=>{
  const runtime={ready:true,binary_installed:true,ffmpeg_available:true,installed_models:['small','tiny.en'],job_mode:'detached-worker-v1'};
  const catalog={models:[{id:'small',installed:true,multilingual:true},{id:'tiny.en',installed:true,multilingual:false},{id:'missing',installed:false,multilingual:true}]};
  assert.equal(localRecognitionProviders(runtime,catalog).length,1);
  assert.equal(localRecognitionProviders(runtime,catalog)[0].kind,'local');
  for(const field of ['ready','binary_installed','ffmpeg_available'])assert.deepEqual(localRecognitionProviders({...runtime,[field]:false},catalog),[]);
  assert.deepEqual(localRecognitionProviders({...runtime,installed_models:[]},catalog),[]);
  for(const job_mode of [undefined,'in-process','unknown'])assert.deepEqual(localRecognitionProviders({...runtime,job_mode},catalog),[]);
});

test('local job response binds exact handle, input, kind, model and language before reading results or cancelling',()=>{
  assert.deepEqual(checkedLocalJob(job(),prepared,ref),job());
  for(const patch of [{id:'different'},{input:'C:/other/audio.wav'},{kind:'render'},{model:'tiny'},{language:'en'},{status:'unknown'},{input:undefined},{id:'../bad'}])assert.throws(()=>checkedLocalJob({...job(),...patch},prepared,ref),/不一致/);
  assert.equal(localJobActive(job()),true);
  assert.equal(localJobActive({...job(),status:'completed'}),false);
  assert.match(localRecognitionStage({...job(),stage:'extracting-audio'}),/准备/);
});

test('actual millisecond segments convert to seconds exactly; no second speed or offset mapping',()=>{
  const result=localRecognitionResult({...job(),status:'completed',result:{content_segments:[{start_ms:123,end_ms:1456,text:' 对白 '},{start_ms:1800,end_ms:3001,text:'歌词'}],full_text:'ignored'}});
  assert.deepEqual(result.segments,[{start:.123,end:1.456,text:'对白'},{start:1.8,end:3.001,text:'歌词'}]);
  assert.equal(result.text,'对白 歌词');
});

test('music-only markers never generate lyrics; missing, fractional or reversed timing rejects whole result',()=>{
  assert.deepEqual(localRecognitionResult({...job(),status:'completed',result:{placeholder_only:true,full_text:'[Music]',segments:[{start_ms:0,end_ms:1000,text:'[Music]'}]}}),{state:'ready',segments:[],text:''});
  for(const result of [{full_text:'untimed'}, {content_segments:[{start_ms:0,end_ms:1000,text:'valid'},{start_ms:1.5,end_ms:2000,text:'bad'}]},{content_segments:[{start_ms:10,end_ms:1,text:'bad'}]},{content_segments:[{start_ms:0,end_ms:1,text:' '}]}])assert.throws(()=>localRecognitionResult({...job(),status:'completed',result}));
  assert.throws(()=>localRecognitionResult({...job(),result:{content_segments:[]}}),/尚未成功/);
});

test('saved local job references recover without resubmission and reject malformed handles',()=>{
  const draft={version:1,baseline:'saved',prepared,mode:'lyrics',localJob:ref};
  assert.deepEqual(readRecognitionDraft(JSON.stringify(draft),'saved'),draft);
  assert.equal(readRecognitionDraft(JSON.stringify(draft),'changed'),null);
  for(const localJob of [{...ref,id:'../escape'},{...ref,language:'../../'},{...ref,model:1}])assert.equal(readRecognitionDraft(JSON.stringify({...draft,localJob}),'saved'),null);
});
