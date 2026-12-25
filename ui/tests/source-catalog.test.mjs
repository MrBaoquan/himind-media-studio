import test from 'node:test';
import assert from 'node:assert/strict';
import {sourceCatalog, sourceSelection, currentSeconds, usesFinishedVideo} from '../src/utils/source-catalog.ts';
const rendered = {artifact_id:'r1',role:'delivery',path:'artifacts/render.mp4',kind:'video/mp4',sha256:'a123'};
const ref = i => ({id:'v'+i,kind:'video',uri:'assets/'+i+'.mp4',sha256:'v'+i});
test('timeline media remain discoverable while deliveries are never default inputs', () => {
  for(const [count,used] of [[5,3],[4,4],[3,3]]) {
    const media=Array.from({length:count},(_,i)=>ref(i));
    const t={media:[...media,{...ref(10),sha256:'a123'}],tracks:[{clips:media.slice(0,used).map(m=>({media_id:m.id}))}]};
    const choices=sourceCatalog([rendered,{...rendered,artifact_id:'r2',sha256:'x'}],t);
    assert.equal(choices.length,count);
    assert.equal(choices.filter(a=>a.title.includes('已用')).length,used);
    assert.ok(choices.every(a=>a.role==='source'));
  }
});
test('deduplicate artifact by file, fingerprint or ID, block conflicting output IDs',()=>{
 const t={media:[ref(1),ref(2),ref(3),{...ref(4),id:'r1'}],tracks:[]};
 const other={...rendered,role:'source',path:'E:/project/assets/1.mp4',sha256:'',artifact_id:'something'};
 const result=sourceCatalog([rendered,other,{...other,path:'elsewhere',sha256:'v2'}],t,'E:/project');
 assert.deepEqual(result.map(a=>a.artifact_id),['v1','v2','v3']);
 assert.deepEqual(sourceCatalog([rendered],null),[]);
});
test('preserve an explicit empty selection and use timeline length',()=>{
 assert.deepEqual(sourceSelection([],['a']),[]);
 assert.deepEqual(sourceSelection(null,['a','b']),['a','b']);
 assert.deepEqual(sourceSelection(['r1'],['b']),[]);
 assert.equal(currentSeconds({timebase:{num:30,den:1},duration_frames:990}),33);
});

import {editingRules,profileFor} from '../src/utils/editing-profile.ts';
test('account rules require both matching owner ID and name',()=>{
 const a={name:'舞蹈',id:'a',editing_profile:{account:'舞蹈',account_id:'a',defaults:{grade:{name:'A 版'},flexible_duration:true,text_overlays:false}}};
 assert.equal(editingRules(profileFor(a)), 'A 版 · 画面无叠字 · 时长随动作调整');
 assert.equal(profileFor({...a,id:'b'}),undefined);
 assert.equal(profileFor({...a,name:'风光'}),undefined);
 assert.equal(editingRules(profileFor({id:'b',name:'风光'})),'未设置账号剪辑规则');
});

test('reused output warns only for used video, including a renamed copy',()=>{
  const t={media:[ref(1),{...ref(2),sha256:'A123'}],tracks:[{clips:[{media_id:'v1'}]}]};
  assert.equal(usesFinishedVideo([rendered],t),false);
  t.tracks[0].clips[0].media_id='v2';
  assert.equal(usesFinishedVideo([rendered],t),true);
  t.media[1]={...ref(2),uri:'E:/project/artifacts/render.mp4'};
  assert.equal(usesFinishedVideo([rendered],t,'E:/project'),true);
});
