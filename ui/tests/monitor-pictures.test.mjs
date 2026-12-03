import test from 'node:test';
import assert from 'node:assert/strict';
import {activeClipAt, monitorBuffersAt, monitorPictureStatus} from '../src/features/timeline/monitor-pictures.ts';

const clip=(id,opacity)=>({id,track_id:id,start_frame:10,duration_frames:20,...(opacity===undefined?{}:{opacity})});
const timeline=(...tracks)=>({tracks:tracks.map((item,index)=>({id:String(index),kind:'video',index,...item}))});
test('fully transparent upper picture reveals legacy opaque lower picture without mutating order',()=>{
  const t=timeline({clips:[clip('base')]},{clips:[clip('upper',0)]});
  const before=structuredClone(t);
  assert.equal(activeClipAt(t,15).clip.id,'base');
  assert.deepEqual(t,before);
});
test('partial upper picture remains selected and an intentionally invisible occupied picture stays valid',()=>{
  assert.equal(activeClipAt(timeline({clips:[clip('base')]},{clips:[clip('partial',.5)]}),15).clip.id,'partial');
  assert.equal(activeClipAt(timeline({clips:[clip('zero',0)]},{muted:true,clips:[clip('muted')]}),15).clip.id,'zero');
  assert.equal(activeClipAt(timeline({muted:true,clips:[clip('muted')]}),15),null);
  assert.equal(activeClipAt(null,15),null);
});
test('picture activation uses exclusive end and does not select audio or subtitle tracks',()=>{
  const t=timeline({clips:[clip('video')]},{kind:'audio',clips:[clip('audio')]},{kind:'subtitle',clips:[clip('subtitle')]});
  assert.equal(activeClipAt(t,9),null);assert.equal(activeClipAt(t,10).clip.id,'video');
  assert.equal(activeClipAt(t,29).clip.id,'video');assert.equal(activeClipAt(t,30),null);
});

test('each video track preloads its next picture across gaps; ordering matches exporter document order',()=>{
  const t=timeline({index:9,clips:[clip('base'),{...clip('next'),start_frame:40}]},{index:1,clips:[{...clip('upper'),start_frame:20}]},{muted:true,clips:[clip('muted')]});
  const before=structuredClone(t);
  assert.deepEqual(monitorBuffersAt(t,15).map(({clip,active,primary})=>[clip.id,active,primary]),[['base',true,true],['next',false,true],['upper',false,false]]);
  assert.equal(activeClipAt(t,25).clip.id,'upper');
  assert.deepEqual(monitorBuffersAt(t,35).map(({clip,active})=>[clip.id,active]),[['next',false],['upper',true]]);
  assert.deepEqual(t,before);
});

test('layer readiness includes lower media errors but excludes zero alpha and future preloads',()=>{
  const layers=monitorBuffersAt(timeline({clips:[clip('base')]},{clips:[clip('upper',.5)]},{clips:[clip('zero',0)]},{clips:[{...clip('next'),start_frame:40}]}),15);
  const ready={label:'代理预览',error:'',loading:false,ready:true,proxy:true,width:540,height:960};
  assert.equal(monitorPictureStatus(layers,{upper:ready}).loading,true);
  assert.equal(monitorPictureStatus(layers,{upper:ready,base:{...ready,error:'读取失败',ready:false}}).error,'视频轨道 1：读取失败');
  const source={...ready,label:'原片预览',proxy:false,width:1080,height:1920};
  assert.equal(monitorPictureStatus(layers,{upper:ready,base:source}).label,'多轨预览 · 含代理');
  assert.equal(monitorPictureStatus(layers,{upper:source,base:source}).label,'多轨预览');
  assert.deepEqual(monitorPictureStatus(layers.slice(0,1),{base:ready}),ready);
  assert.equal(monitorPictureStatus(monitorBuffersAt(timeline({clips:[clip('zero',0)]}),15),{}).ready,true);
});
