import assert from 'node:assert/strict';
import test from 'node:test';
import {activeProductionJob, completedStageCount, isActiveProductionJob, qaStatusView, scopedCreativeProject, scopedDurationAudit, taskRecords, videoArtifacts} from '../src/utils/project-status.ts';

test('creative navigation never inherits the last project facts while selection or loading changes', () => {
  const detail = {project: {id: 'old-project'}, jobs: [{job_id: 'old-render'}]};
  assert.equal(scopedCreativeProject(detail, 'new-draft', {id: 'new-draft'}), null);
  assert.equal(scopedCreativeProject(detail, 'new-draft', {id: 'old-draft', projectId: 'old-project'}), null);
  assert.equal(scopedCreativeProject(detail, 'linked-draft', {id: 'linked-draft', projectId: 'new-project'}), null);
  assert.equal(scopedCreativeProject(null, 'linked-draft', {id: 'linked-draft', projectId: 'new-project'}), null);
  assert.equal(scopedCreativeProject(detail, 'linked-draft', {id: 'linked-draft', projectId: 'old-project'}), detail);
});

test('completed and failed jobs are not presented as active production', () => {
  assert.equal(activeProductionJob([{job_id: 'done', status: 'completed', progress: 100}]), null);
  assert.equal(activeProductionJob([{job_id: 'failed', status: 'failed', progress: 72}]), null);
  assert.equal(activeProductionJob([{job_id: 'worker', status: '', progress: 0}]), null);
  assert.equal(activeProductionJob([{job_id: 'legacy', status: 'succeeded', progress: 100}]), null);
  assert.equal(activeProductionJob([{job_id: 'live', status: 'running', progress: 38}, {job_id: 'done', status: 'completed', progress: 100}])?.job_id, 'live');
});

test('legacy artifact links do not create phantom history rows or polling', () => {
  const jobs = [
    {job_id: 'render-1', stage: 'render', status: 'completed', progress: 100},
    {job_id: 'render-2', stage: 'render', status: 'failed', progress: 100},
    {job_id: '', stage: '', status: '', progress: 0, artifact_id: 'video-1'},
    {job_id: '', stage: '', status: '', progress: 0, artifact_id: 'video-2'},
  ];
  const before = JSON.stringify(jobs);
  assert.deepEqual(taskRecords(jobs).map(job => job.job_id), ['render-1', 'render-2']);
  assert.equal(jobs.filter(isActiveProductionJob).length, 0);
  assert.equal(activeProductionJob(jobs), null);
  assert.equal(JSON.stringify(jobs), before);
  for (const status of ['canceled', 'cancelled', 'succeeded', 'error', 'DONE']) {
    assert.equal(isActiveProductionJob({job_id: 'terminal', status}), false);
  }
  assert.equal(isActiveProductionJob({job_id: 'queued', status: 'queued'}), true);
});

test('footer counts only video outputs and reads the newest video QA', () => {
  const artifacts = [
    {artifact_id: 'preview', kind: 'preview/image', path: 'preview.png', size: 1, sha256: 'a', ready: true, created_at: '2026-01-03T00:00:00Z'},
    {artifact_id: 'old-video', kind: 'video/mp4', path: 'old.mp4', size: 2, sha256: 'b', ready: true, quality_status: 'passed', created_at: '2026-01-01T00:00:00Z'},
    {artifact_id: 'new-video', kind: 'video/mp4', path: 'new.mp4', size: 3, sha256: 'c', ready: true, quality_status: 'warning', created_at: '2026-01-02T00:00:00Z'},
    {artifact_id: 'source-video', title: '航拍原片', role: 'source', kind: 'video/mp4', path: 'source.mp4', size: 4, sha256: 'd', ready: true, created_at: '2026-01-04T00:00:00Z'},
  ];
  assert.deepEqual(videoArtifacts(artifacts).map((item) => item.artifact_id), ['new-video', 'old-video']);
  assert.deepEqual(qaStatusView(artifacts), {label: '通过（有提醒）', tone: 'warn'});
  assert.deepEqual(qaStatusView([artifacts[2]]), {label: '通过（有提醒）', tone: 'warn'});
  assert.deepEqual(qaStatusView([{...artifacts[1], artifact_id: 'unchecked-new', quality_status: undefined, created_at: '2026-01-04T00:00:00Z'}]), {label: '未检查', tone: 'warn'});
  assert.deepEqual(qaStatusView([]), {label: '待生成', tone: 'idle'});
});

test('stage completion is derived from actual stage booleans', () => {
  assert.equal(completedStageCount({brief: true, plan: false, board: true, cut: false, review: false, deliver: false}), 2);
  assert.equal(completedStageCount({brief: false, plan: false, board: false, cut: false, review: false, deliver: false}), 0);
});
test('duration audit never leaks across project selection', () => {
  const audit = {project_id: 'project-a', state: 'conflict'};
  assert.equal(scopedDurationAudit(audit, 'project-b'), null);
  assert.equal(scopedDurationAudit(audit, 'project-a'), audit);
});
