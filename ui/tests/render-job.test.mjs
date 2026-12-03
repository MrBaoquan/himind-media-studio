import test from 'node:test';
import assert from 'node:assert/strict';
import {checkedRenderJob,readRenderReference,renderJobTerminal} from '../src/features/timeline/render-job.ts';

test('render recovery reference binds project and safe job identity',()=>{
  const ref={job_id:'timeline-render-123',project_id:'project-1'};
  assert.deepEqual(readRenderReference(JSON.stringify(ref),'project-1'),ref);
  for(const input of ['bad','null',JSON.stringify({...ref,job_id:'../escape'}),JSON.stringify({...ref,project_id:'other'})])assert.equal(readRenderReference(input,'project-1'),null);
});
test('render polling rejects wrong jobs and impossible completion before importing artifact',()=>{
  const job={job_id:'timeline-render-123',project_id:'project-1',stage:'render',adapter:'timeline-ffmpeg',status:'encoding',progress:51};
  assert.deepEqual(checkedRenderJob(job,'project-1',job.job_id),job);
  for(const patch of [{job_id:'other'},{project_id:'other'},{adapter:'browser-code'},{stage:'preview'},{status:'unknown'},{progress:NaN},{progress:101},{status:'completed'}])assert.throws(()=>checkedRenderJob({...job,...patch},'project-1',job.job_id));
  const done={...job,status:'completed',progress:100,artifact_id:'video-artifact-123'};
  assert.equal(renderJobTerminal(checkedRenderJob(done,'project-1')),true);
  assert.equal(renderJobTerminal(job),false);
  assert.equal(renderJobTerminal({...job,status:'cancelled'}),true);
});
