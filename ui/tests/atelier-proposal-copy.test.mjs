import assert from 'node:assert/strict';
import test from 'node:test';
import {atelierProposalIntentCopy} from '../src/utils/atelier-proposal-copy.ts';

test('resource proposals are declared as resource writes with backend validation copy', () => {
  const resource = atelierProposalIntentCopy({schema: 'himind.video.agent-shot-resource-proposal.v1', intent: 'link_reusable_asset'});
  assert.equal(resource.title, '可复用资源建议');
  assert.equal(resource.impactLabel, '影响范围');
  assert.equal(resource.impactValue, '镜头候选 Take');
  assert.equal(resource.impactDetail, '加入资源候选；已存在时不重复添加，当前选中项保持不变。');
  assert.match(resource.impactEmpty, /已存在时不重复添加/u);
  assert.match(resource.impactEmpty, /当前选中项保持不变/u);
  assert.equal(resource.inlineSummary, '资源会加入镜头候选，不会改变当前选中项');
  assert.equal(resource.confirmLabel, '确认接入');
  assert.equal(resource.confirmTitle, '确认加入镜头候选');
  assert.equal(resource.isResource, true);
});

test('resource proposals identify the resource and target shot', () => {
  const resource = atelierProposalIntentCopy({
    intent: 'link_reusable_asset',
    asset_id: 'char-lin-consistency',
    asset_version: '1.0.0',
    resource_id: 'reference-01',
    shot_id: 'shot-cut-01',
  });
  assert.match(resource.impactEmpty, /char-lin-consistency@1\.0\.0:reference-01/u);
  assert.match(resource.impactEmpty, /镜头 shot-cut-01/u);
});

test('resource intent lookup without exact schema still classifies as resource', () => {
  assert.equal(atelierProposalIntentCopy({intent: 'LINK_REUSABLE_ASSET'}).isResource, true);
});

test('canvas proposals keep canvas impact and require summaries before confirm', () => {
  const canvas = atelierProposalIntentCopy({intent: 'update_canvas_layout'});
  assert.equal(canvas.title, '画布调整建议');
  assert.equal(canvas.impactLabel, '画布影响');
  assert.equal(canvas.impactValue, '');
  assert.equal(canvas.impactDetail, '');
  assert.equal(canvas.impactEmpty, '当前版本没有可读的变更摘要，请拒绝并重新生成提案。');
  assert.equal(canvas.inlineSummary, '画布布局提案需先补充变更摘要');
  assert.equal(canvas.confirmLabel, '确认调整');
  assert.equal(canvas.confirmTitle, '确认并应用画布布局调整');
  assert.equal(canvas.isResource, false);
});

test('unknown intent with resource schema still classifies as resource', () => {
  assert.equal(atelierProposalIntentCopy({schema: 'himind.video.agent-shot-resource-proposal.v1'}).isResource, true);
});
