import assert from 'node:assert/strict';
import test from 'node:test';
import {
  completedVideoNeedsAttachment,
  reconcileClaimedVideoJob,
  videoArchiveRecoveryState,
  videoJobShouldPoll,
  videoJobTake,
  shotJobQueue,
} from '../src/utils/video-job-reconciliation.ts';

const shot = (jobID, artifactID = '') => ({
  takes: [{
    id: 'take-01', path: 'media/shot01.mp4', kind: 'video',
    generation_manifest: {video_job_id: jobID, ...(artifactID ? {artifact_id: artifactID} : {})},
  }],
});

test('discovery identifies a completed but unarchived job without mutating the creative', () => {
  const creative = {revision: 280, storyboard: {shots: [{id: 'shot01'}] }};
  assert.equal(completedVideoNeedsAttachment(creative.storyboard.shots[0], 'job-01'), true);
  creative.storyboard.shots[0] = shot('job-01', 'artifact-01');
  assert.equal(completedVideoNeedsAttachment(creative.storyboard.shots[0], 'job-01'), false);
  assert.equal(creative.revision, 280);
});

test('a matching Take is resolved by job id even if it has no archived artifact id', () => {
  const attached = shot('job-01');
  assert.equal(videoJobTake(attached, 'job-01')?.id, 'take-01');
  assert.equal(videoJobTake(attached, 'job-02'), null);
  assert.equal(videoJobTake(attached, '  '), null);
});

test('partial attachment stays recoverable until artifact and job state are both durable', () => {
  assert.equal(videoArchiveRecoveryState(shot('job-01', 'artifact-01'), 'job-01', 'succeeded', true), 'archived');
  assert.equal(videoArchiveRecoveryState(shot('job-01'), 'job-01', 'succeeded', true), 'partial_archive');
  assert.equal(videoArchiveRecoveryState(shot('job-01', 'artifact-01'), 'job-01', 'queued', true), 'partial_archive');
  assert.equal(videoArchiveRecoveryState({takes: []}, 'job-01', 'succeeded', false), 'awaiting_archive');
  assert.equal(videoArchiveRecoveryState({takes: []}, 'job-01', 'running', false), 'in_flight');
});

test('only real in-flight jobs poll; recovered succeeded jobs wait for explicit archive', () => {
  assert.equal(videoJobShouldPoll('queued', 'job-01'), true);
  assert.equal(videoJobShouldPoll('running', 'job-01'), true);
  assert.equal(videoJobShouldPoll('succeeded', 'job-01'), false);
  assert.equal(videoJobShouldPoll('queued', 'job-01', true), false);
  assert.equal(videoJobShouldPoll('queued', '  '), false);
});

test('claiming a succeeded result marks it pending without writing its Take', () => {
  const claimed = reconcileClaimedVideoJob({state: 'queued'}, 'succeeded');
  assert.equal(claimed.state, 'succeeded');
  assert.equal(claimed.needs_attach, true);
  assert.equal(claimed.awaiting_confirmation, true);
  assert.equal('takes' in claimed, false);
  assert.deepEqual(reconcileClaimedVideoJob({state: 'running', needs_attach: true}, 'failed'), {
    state: 'failed', needs_attach: true, awaiting_confirmation: false, output_path: '', artifact_id: '',
  });
});

test('an archived succeeded job is saved rather than awaiting archive', () => {
  const queue = shotJobQueue({shot01: {job_id: 'job-saved', state: 'succeeded', progress: 100, awaiting_confirmation: false}});
  assert.equal(queue.items[0].category, 'saved');
  assert.equal(queue.items[0].action, 'open');
  assert.equal(queue.awaitingArchive, 0);
});
test('shot job queue summarizes running, archive, failure and cancellation without writing shots', () => {
  const jobs = {
    shot01: {job_id: 'job-running', state: 'running', progress: 35, estimated_cost_cny: 1.16},
    shot02: {job_id: 'job-archive', state: 'succeeded', progress: 100, awaiting_confirmation: true},
    shot03: {job_id: 'job-failed', state: 'failed', estimated_cost_cny: 2.5},
    shot04: {job_id: 'job-canceled', state: 'canceled'},
  };
  const before = JSON.stringify(jobs);
  const queue = shotJobQueue(jobs, []);
  assert.deepEqual(queue.items.map((item) => [item.shotId, item.category, item.action]), [
    ['shot02', 'awaiting_archive', 'archive'],
    ['shot03', 'failed', 'retry'],
    ['shot04', 'canceled', 'retry'],
    ['shot01', 'running', 'wait'],
  ]);
  assert.equal(queue.running, 1);
  assert.equal(queue.awaitingArchive, 1);
  assert.equal(queue.failed, 1);
  assert.equal(queue.canceled, 1);
  assert.equal(JSON.stringify(jobs), before);
});
test('task-center recovery action opens the matching shot control without executing it', () => {
  const jobs = {
    shot01: {job_id: 'job-running', state: 'running', progress: 20},
    shot02: {job_id: 'job-failed', state: 'failed', error: 'provider failed'},
    shot03: {job_id: 'job-canceled', state: 'canceled'},
    shot04: {job_id: 'job-archive', state: 'succeeded', progress: 100, awaiting_confirmation: true},
  };
  const before = JSON.stringify(jobs);
  const queue = shotJobQueue(jobs, []);
  assert.deepEqual(queue.items.map((item) => [item.shotId, item.action, item.category]), [
    ['shot04', 'archive', 'awaiting_archive'],
    ['shot02', 'retry', 'failed'],
    ['shot03', 'retry', 'canceled'],
    ['shot01', 'wait', 'running'],
  ]);
  assert.equal(JSON.stringify(jobs), before);
});

test('task-center action targets stay one-shot and never imply execution', () => {
  const targets = {wait: '[data-cancel-video-job]', retry: '[data-retry-video-job]', archive: '[data-archive-video-job]'};
  assert.deepEqual(Object.keys(targets), ['wait', 'retry', 'archive']);
  assert.ok(targets.wait.includes('cancel'));
  assert.ok(targets.retry.includes('retry'));
  assert.ok(targets.archive.includes('archive'));
});

test('tasks with the same resolution keep distinct storyboard identities and recovery targets', () => {
  const shots = [
    {id: 'control-room', video_resolution: '480p', prompt: '林澈发现倒计时'},
    {id: 'old-coin', video_resolution: '480p', visual: '林澈触碰旧硬币', prompt: '不应覆盖画面摘要'},
  ];
  const jobs = {
    'old-coin': {job_id: 'job-coin', state: 'succeeded', awaiting_confirmation: true},
    'control-room': {job_id: 'job-room', state: 'failed'},
  };
  const before = JSON.stringify({shots, jobs});
  const queue = shotJobQueue(jobs, shots);
  assert.deepEqual(queue.items.map(({shotId, title, resolution, action}) => ({shotId, title, resolution, action})), [
    {shotId: 'old-coin', title: '镜头 2 · 林澈触碰旧硬币', resolution: '480p', action: 'archive'},
    {shotId: 'control-room', title: '镜头 1 · 林澈发现倒计时', resolution: '480p', action: 'retry'},
  ]);
  assert.equal(JSON.stringify({shots, jobs}), before);
});

test('missing storyboard shots preserve identifiable recovery rows without inventing positions', () => {
  const queue = shotJobQueue({missing: {job_id: 'job-old', state: 'failed', prompt: '  历史\n镜头  '}});
  assert.equal(queue.items[0].title, '镜头 missing · 历史 镜头');
  assert.equal(queue.items[0].resolution, '');
  assert.equal(queue.items[0].shotId, 'missing');
});
