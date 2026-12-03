import test from 'node:test';
import assert from 'node:assert/strict';
import {workflowApplicabilityReason, workflowAppliesToVideoWorkbench, workflowVideoCapabilities} from '../src/utils/atelier-workflow-applicability.ts';

const promo = {
  workflow_id: 'com.himind.media.workflow.generate-promo-video',
  capabilities: ['media.workbench.creative.materialize', 'media.workbench.render.start'],
  steps: [
    {capability_id: 'media.workbench.creative.materialize'},
    {capability_id: 'media.workbench.quality.check'},
    {capability_id: ''},
  ],
};

test('keeps only video workbench capabilities declared by capabilities or steps', () => {
  assert.deepEqual(workflowVideoCapabilities(promo), [
    'media.workbench.creative.materialize',
    'media.workbench.render.start',
    'media.workbench.quality.check',
  ]);
  assert.equal(workflowAppliesToVideoWorkbench(promo), true);
  assert.equal(workflowApplicabilityReason(promo), '调用 3 项视频制作能力');
});

test('does not classify unrelated installed workflows as video production', () => {
  for (const workflow of [
    {workflow_id: 'com.himind.workflow.daily-work-log', capabilities: ['worklog.collect'], steps: [{capability_id: 'worklog.collect'}]},
    {workflow_id: 'com.himind.workflow.software-release', capabilities: ['release.publish'], steps: []},
    {workflow_id: 'com.himind.workflow.tech-radar', capabilities: ['github.search'], steps: []},
  ]) {
    assert.equal(workflowAppliesToVideoWorkbench(workflow), false);
  }
  assert.equal(workflowApplicabilityReason({workflow_id: 'com.himind.workflow.daily-work-log'}), '与视频创作稿无关');
});

test('reports media workflow without an executable current capability instead of inventing compatibility', () => {
  assert.equal(workflowApplicabilityReason({workflow_id: 'com.himind.media.workflow.source-media', capabilities: ['media.download']}), '媒体工作流，但未声明当前创作台可执行能力');
});

test('normalizes missing or malformed capability data without throwing', () => {
  assert.deepEqual(workflowVideoCapabilities({capabilities: null, steps: null}), []);
  assert.equal(workflowAppliesToVideoWorkbench({}), false);
});
