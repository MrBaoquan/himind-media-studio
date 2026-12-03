import test from 'node:test';
import assert from 'node:assert/strict';
import {createPreviewQueue} from '../ui/preview-queue.mjs';
const tick=()=>new Promise(resolve=>setImmediate(resolve));
function fixture(options={}){
  const jobs=[],changes=[];
  const queue=createPreviewQueue({...options,onChange:(key,result)=>changes.push([key,result?.state]),load:(key,{signal})=>new Promise((resolve,reject)=>{
    jobs.push({key,resolve,reject,signal});if(!options.ignoreAbort)signal.addEventListener('abort',()=>reject(new Error('aborted')),{once:true});
  })});
  return {queue,jobs,changes};
}
test('rapid skips preempt background work and load the selected video first',async()=>{
  const {queue,jobs}=fixture();queue.setTargets(['a','b','c','d']);await tick();
  assert.deepEqual(jobs.map(j=>j.key),['a','b']);
  queue.setTargets(['d','e','f','c']);await tick();
  assert.ok(jobs[0].signal.aborted&&jobs[1].signal.aborted);
  assert.deepEqual(jobs.slice(2).map(j=>j.key),['d','e']);
  assert.equal(queue.inspect().active.length,2);
});
test('current priority can preempt a still-nearby prefetch',async()=>{
  const {queue,jobs}=fixture();queue.setTargets(['a','b','c','d']);await tick();
  queue.setTargets(['c','d','b']);await tick();
  assert.ok(jobs[0].signal.aborted);assert.ok(!jobs[1].signal.aborted);assert.equal(jobs[2].key,'c');
});
test('late completion after profile reset never becomes playable',async()=>{
  const {queue,jobs,changes}=fixture({ignoreAbort:true});queue.setTargets(['a']);await tick();queue.reset();
  jobs[0].resolve({url:'stale',expires:Date.now()+1000});await tick();
  assert.equal(queue.get('a'),undefined);assert.ok(!changes.some(v=>v[1]==='ready'));
});
test('switching beyond two live prefetches reserves a slot for the current video',async()=>{
  const {queue,jobs}=fixture();queue.setTargets(['a','b']);await tick();
  jobs[0].resolve({url:'a',expires:Date.now()+10000});await tick();queue.setTargets(['a','b','c','d']);await tick();
  assert.deepEqual(queue.inspect().active,['b','c']);queue.setTargets(['d','b','c']);await tick();
  assert.ok(jobs.find(j=>j.key==='c').signal.aborted);assert.ok(!jobs.find(j=>j.key==='b').signal.aborted);
  assert.equal(jobs.at(-1).key,'d');
});
test('cache stays bounded and revisiting ready previews avoids another load',async()=>{
  const evicted=[];const {queue,jobs}=fixture({cacheSize:3,onEvict:key=>evicted.push(key)});
  for(const key of ['a','b','c','d','e']){queue.setTargets([key]);await tick();jobs.at(-1).resolve({url:key,expires:Date.now()+10000});await tick();}
  assert.ok(queue.inspect().cached.length<=3);assert.ok(evicted.includes('a'));
  const count=jobs.length;queue.setTargets(['d']);await tick();assert.equal(jobs.length,count);
});
test('expired preview is reloaded and failures require explicit retry',async()=>{
  let time=0;const {queue,jobs}=fixture({now:()=>time});queue.setTargets(['a']);await tick();
  jobs[0].resolve({url:'old',expires:10});await tick();time=11;queue.setTargets(['a']);await tick();
  assert.equal(jobs.length,2);jobs[1].reject(new Error('offline'));await tick();queue.setTargets(['a']);await tick();
  assert.equal(jobs.length,2);queue.retry('a');await tick();assert.equal(jobs.length,3);
});
