import assert from 'node:assert/strict';
import test from 'node:test';
import {friendlyMessage, summarizeProjectRebuildPlan} from '../src/utils/project-rebuild-plan.ts';

test('project rebuild plan summarizes a blocked plan without offering a write action', () => {
  const view = summarizeProjectRebuildPlan({
    state: 'blocked',
    read_only: true,
    current_project_revision: 5,
    current_creative_revision: 44,
    bound_creative_revision: 22,
    renderer_input: {contract_id: 'mv.combined', projection: 'scene-schedule-lyric-cues.v1'},
    timeline: {existing_revision: 0, clip_count: 0, missing_shots: ['shot1', 'shot2']},
    blockers: ['NO_SELECTED_VIDEO_TAKES'],
    risks: ['MISSING_SHOT_MEDIA: shot1, shot2'],
    steps: [],
  });
  assert.equal(view.tone, 'warn');
  assert.equal(view.canApply, false);
  assert.equal(view.blockerLabels[0], '还没有已采用的视频镜头');
  assert.match(view.missingLabel, /连续 2 个镜头/);
  assert.equal(view.stepLabels.length, 0);
});

test('project rebuild plan summarizes a ready two-step write and its consequences', () => {
  const view = summarizeProjectRebuildPlan({
    state: 'ready',
    read_only: true,
    current_project_revision: 5,
    current_creative_revision: 44,
    bound_creative_revision: 22,
    renderer_input: {contract_id: 'mv.combined', projection: 'scene-schedule-lyric-cues.v1', data_sha256: 'a'.repeat(64)},
    timeline: {existing_revision: 2, clip_count: 7, duration_frames: 1020, fingerprint: 'b'.repeat(64)},
    blockers: [],
    risks: ['EXISTING_TIMELINE_REVISION_2_WILL_BE_SUPERSEDED'],
    steps: [
      {order: 1, capability: 'media.workbench.project.data.write', risk: '项目将重新检查'},
      {order: 2, capability: 'media.workbench.timeline.from-creative', risk: '稿件回到草稿'},
    ],
  });
  assert.equal(view.tone, 'ok');
  assert.equal(view.canApply, true);
  assert.equal(view.revisionLabel, '项目 r5 · 稿件 r44');
  assert.equal(view.timelineLabel, '7 个片段 · 34.0 秒');
  assert.equal(view.stepLabels[0], '1. 更新页面数据');
  assert.equal(view.stepLabels[1], '2. 重建剪辑时间线');
  assert.match(view.cautionLabels.join(' '), /现有时间线/);
});


test('project rebuild plan maps unavailable capability to safe guidance', () => {
  assert.match(friendlyMessage('capability not found: media.workbench.project.rebuild.plan'), /暂不支持|更新/);
});