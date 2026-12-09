import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';

const panel = fs.readFileSync(new URL('../src/features/creative-copilot/panel.tsx', import.meta.url), 'utf8');
const css = fs.readFileSync(new URL('../src/features/creative-copilot/panel.css', import.meta.url), 'utf8');
const manifest = JSON.parse(fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));

test('persistent plans restore from the creative-scoped plan list capability', () => {
  assert.match(panel, /media\.workbench\.copilot\.plan\.list/);
  assert.match(panel, /creative_id: context\.creative\.id/);
  assert.match(panel, /setPlans\(Array\.isArray\(payload\.plans\)/);
  assert.match(panel, /setJobs\(Array\.isArray\(payload\.jobs\)/);
  assert.match(panel, /\[context\?\.creative\.id, open, workspace\]/);
});

test('proposal, action plan, clarification and job cards are durable projections', () => {
  assert.match(panel, /data-card="proposal"/);
  assert.match(panel, /data-card="proposal_draft"/);
  assert.match(panel, /data-card="action_plan"/);
  assert.match(panel, /data-card="clarification"/);
  assert.match(panel, /data-card="job"/);
  assert.match(panel, /plan\.request === turn\.requestId/);
  assert.match(panel, /Proposal · 提案/);
  assert.match(panel, /Action Plan · 动作计划/);
  assert.match(panel, /Job · 后台任务/);
});

test('proposal staging is separate from explicit plan execution', () => {
  assert.match(panel, /media\.workbench\.conversation\.proposal\.stage/);
  assert.match(panel, /schema: turn\.proposal\.schema \|\| turn\.proposalSchema/);
  assert.match(panel, /action === 'apply' \? \{confirmed: true\} : \{\}/);
  assert.match(panel, /requestPlanAction\(plan, 'apply'\)/);
  assert.match(panel, /确认应用/);
  assert.match(panel, /确认撤销/);
  assert.doesNotMatch(panel, /session\.current\.send\([\s\S]{0,200}confirmed/);
});

test('project copilot context prefers the project source creative over a stale creative target', () => {
  const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
  assert.match(app, /creativeOpen\s*\? targetedCreative \?\? creativeSelection \?\? sourceCreative/);
  assert.match(app, /: sourceCreative \?\? \(detail \? null : targetedCreative \?\? creativeSelection\)/);
  assert.match(app, /setCreativeTargetId\(null\);\s+setCreativeSelection\(null\);/);
});
test('domain changes refresh the creative and project context after apply or undo', () => {
  assert.match(panel, /onDomainChanged\?\(\): Promise<void> \| void/);
  assert.match(panel, /payload\.state === 'applied' \|\| payload\.state === 'undone'.*onDomainChanged/);
  assert.match(fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8'), /loadCreatives\(workspace\); if \(selectedId\) await refreshDetail\(\)/);
});

test('blocked and stale results preserve the persistent plan and blockers', () => {
  assert.match(panel, /if \(payload\.plan\) upsertPlan\(payload\.plan\)/);
  assert.match(panel, /payload\.state === 'stale'/);
  assert.match(panel, /payload\.state === 'blocked'/);
  assert.match(panel, /payload\.blockers \|\| plan\.blockers/);
  assert.match(panel, /卡Blocker|cardBlockerLabel/);
});

test('job cards refresh and request cancellation through existing job capabilities', () => {
  assert.match(panel, /media\.workbench\.render\.status/);
  assert.match(panel, /media\.workbench\.render\.cancel/);
  assert.match(panel, /job\.stage === 'render' && active/);
  assert.match(panel, /确认取消/);
  assert.match(panel, /jobIsActive/);
});

test('proposal staging accepts both legacy goals and composite copilot targets', () => {
  const stage = manifest.capabilities.find((item) => item.id === 'media.workbench.conversation.proposal.stage');
  assert.equal(stage.input_schema.properties.target.properties.id.maxLength, 512);
  assert.equal(stage.input_schema.properties.target.properties.version.maxLength, 128);
  assert.ok(stage.input_schema.properties.target.properties.kind.enum.includes('media-workbench.copilot'));
  assert.ok(stage.input_schema.properties.schema.enum.includes('himind.media-workbench.copilot-proposal.v1'));
});

test('card styling exposes states and the view declares every new capability', () => {
  assert.match(css, /\.creative-copilot-plan\[data-status='pending_confirmation'\]/);
  assert.match(css, /\.creative-copilot-job\[data-status='failed'\]/);
  assert.match(css, /\.creative-copilot-progress/);
  const external = new Set(manifest.contributes.views[0].external_capabilities);
  for (const id of [
    'media.workbench.conversation.proposal.stage',
    'media.workbench.copilot.plan.list',
    'media.workbench.copilot.plan.apply',
    'media.workbench.copilot.plan.undo',
    'media.workbench.copilot.plan.reject',
    'media.workbench.render.status',
    'media.workbench.render.cancel',
  ]) assert.ok(external.has(id), `${id} must be declared by the view`);
});
