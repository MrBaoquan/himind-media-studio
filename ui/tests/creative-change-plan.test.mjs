import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import {createTimelineChangePlan, creativeChangePlanCanApply, creativeChangePlanImpact, CREATIVE_CHANGE_PLAN_SCHEMA} from '../src/utils/creative-change-plan.ts';

const bar = fs.readFileSync(new URL('../src/features/ai-creation-bar.tsx', import.meta.url), 'utf8');
const timelineEditor = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');

test('source_cut emits the shared creative change plan envelope', () => {
  const plan = createTimelineChangePlan({
    request: '把第 1 段缩短到 3 秒',
    projectId: 'project-1',
    projectName: '验收项目',
    timeline: {revision: 4},
    plan: {state: 'ready', formatted: '对第 1 段生成 1 条精剪命令', target_clip: 'clip-1', commands: [{op: 'ripple_trim'}]},
    diff: {summary: {added: 0, removed: 0, changed: 1}},
  });
  assert.equal(plan.schema, CREATIVE_CHANGE_PLAN_SCHEMA);
  assert.equal(plan.mode, 'source_cut');
  assert.equal(plan.base_revision, 4);
  assert.equal(plan.target.id, 'project-1');
  assert.match(plan.target.label, /clip-1/);
  assert.match(creativeChangePlanImpact(plan), /修改 1 个片段/);
  assert.equal(plan.apply.adapter, 'timeline.commands');
  assert.equal(plan.undo.strategy, 'timeline.undo');
  assert.equal(creativeChangePlanCanApply(plan), true);
});

test('blocked plans keep missing items and cannot be applied', () => {
  const plan = createTimelineChangePlan({
    request: '改一下',
    projectId: 'project-1',
    timeline: {revision: 1},
    plan: {state: 'blocked', blockers: ['NO_SUPPORTED_EDIT'], commands: []},
    diff: {summary: {added: 0, removed: 0, changed: 0}},
  });
  assert.equal(creativeChangePlanCanApply(plan), false);
  assert.equal(plan.missing[0].label, 'NO_SUPPORTED_EDIT');
  assert.match(creativeChangePlanImpact(plan), /没有可应用的变化/);
});

test('the AI bar exposes plan, preview, apply result and undo semantics', () => {
  assert.match(bar, /计划已生成，尚未修改项目/);
  assert.match(bar, /查看差异/);
  assert.match(bar, /已应用，可撤销/);
  assert.match(bar, /撤销应用/);
  assert.match(bar, /<details className="ai-creation-bar-advanced">/);
  assert.match(timelineEditor, /<AiCreationBar/);
  assert.match(timelineEditor, /createTimelineChangePlan/);
  assert.match(timelineEditor, /aiPlanPreviewOpen/);
});