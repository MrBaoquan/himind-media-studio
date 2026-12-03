import test from 'node:test';
import assert from 'node:assert/strict';
import {performTrendAction,prepareVideoPreview,invokeTrendCapability} from '../ui/trend-actions.mjs';
const scope={workspace_root:'C:/workspace',profile_id:'travel'};
test('broker errors show recovery advice without exposing nested protocol data and keep abort semantics',async()=>{
  const detail=JSON.stringify({code:-32602,message:'媒体库操作失败: plugin capability media-library.discovery.search failed: '+JSON.stringify({code:-32000,message:'官网未返回可读取的作品，请检查网络或完成官网验证后重试'})});
  const original=new Error('plugin capability media.inspiration.video.search failed: '+detail);
  await assert.rejects(invokeTrendCapability(async()=>{throw original;},scope.workspace_root,'media-library.discovery.search',{query:'GitHub Copilot'}),error=>{
    assert.match(error.message,/媒体库.*抖音连接.*官网验证/);assert.match(error.message,/原有记录已保留/);
    assert.doesNotMatch(error.message,/plugin|capability|code|\{|\}/);assert.equal(error.cause,original);return true;
  });
  const aborted=new DOMException('stopped','AbortError');
  await assert.rejects(invokeTrendCapability(async()=>{throw aborted;},scope.workspace_root,'media-library.remote.preview',{}),error=>error===aborted);
});
test('audio and video imports preserve one-job limits and distinct receipt purpose',async()=>{
  for(const mode of ['audio','video']){
    const calls=[];const receipt={job_id:'acq-test'};
    await performTrendAction(async(id,input)=>{calls.push({id,input});return id==='media-library.acquisition.start'?receipt:{};},scope,'video-import',{id:'item',mode,url:'https://www.douyin.com/video/123456',library_id:'library',idempotency_key:'intent'});
    assert.deepEqual(calls.map(c=>c.id),['media-library.remote.resolve','media-library.acquisition.start','media.inspiration.trend.video.receipt']);
    const input=calls[1].input;assert.equal(input.audio_only,mode==='audio');assert.equal(input.overwrite,false);assert.equal(input.max_items,1);assert.equal(input.playlist,false);assert.equal(input.idempotency_key,'intent');assert.equal(input.library_id,'library');assert.equal(input.max_bytes,mode==='audio'?134217728:536870912);
    assert.equal(input.purpose,mode==='audio'?'bgm':undefined);assert.equal(calls[2].input.receipt,receipt);assert.equal(calls[2].input.profile_id,'travel');
  }
});
test('resolve failure never starts acquisition or saves a success receipt',async()=>{
  const calls=[];await assert.rejects(performTrendAction(async(id)=>{calls.push(id);throw new Error('resolve failed');},scope,'video-import',{mode:'video',url:'source'}),/resolve failed/);assert.deepEqual(calls,['media-library.remote.resolve']);
});
test('search and status archive the original media-library response',async()=>{
  const receipt={items:[]};const calls=[];await performTrendAction(async(id,input)=>{calls.push({id,input});return receipt;},scope,'video-search',{query:'topic',request_id:'request'});assert.equal(calls[1].input.receipt,receipt);assert.equal(calls[1].input.kind,'video');assert.equal(calls[0].input.provider,'douyin');
  calls.length=0;await performTrendAction(async(id,input)=>{calls.push({id,input});return receipt;},scope,'video-status',{id:'item',mode:'audio',job_id:'job'});assert.deepEqual(calls[0].input,{job_id:'job'});assert.equal(calls[1].input.receipt,receipt);
});
test('evicted preview cancels the original native request before the slow call returns',async()=>{
  const controller=new AbortController();const calls=[];let complete;
  const promise=prepareVideoPreview(async(id,input)=>{calls.push({id,input});if(id.endsWith('.cancel'))return {canceled:true};return new Promise(resolve=>{complete=resolve;});},'source','original-request',controller.signal);
  controller.abort();await Promise.resolve();assert.equal(calls[1].id,'media-library.remote.preview.cancel');assert.equal(calls[1].input.request_id,'original-request');
  complete({stream_url:'http://127.0.0.1:18181/plugin-media?ticket=signed'});await assert.rejects(promise,{name:'AbortError'});assert.equal(calls.length,2);
});
test('preview rejects an external playback URL and cancels its request',async()=>{
  const calls=[];await assert.rejects(prepareVideoPreview(async(id,input)=>{calls.push({id,input});return {stream_url:'https://attacker.example/video'};},'source','request',new AbortController().signal),/有效/);assert.equal(calls[1].id,'media-library.remote.preview.cancel');
});
