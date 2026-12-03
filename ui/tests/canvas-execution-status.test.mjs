import assert from 'node:assert/strict';
import test from 'node:test';
import {
  canvasExecutionActions,
  canvasExecutionEntries,
  canvasExecutionEntry,
  canvasExecutionStatusCopy,
  isCanvasExecutionActive,
} from '../src/features/canvas-execution-status.ts';

test('execution entries read node-local status without inventing tasks', () => {
  assert.equal(canvasExecutionEntry({id: 'plain', metadata: {title: '普通节点'}}), null);
  const entry = canvasExecutionEntry({
    id: 'gen-1', title: '生成节点', metadata: {
      execution_status: 'running', execution_progress: 37.4, execution_plan_id: 'plan-1', execution_effect_key: 'effect-1', task_id: 'task-1', run_id: 'run-1', execution_error: '',
      execution_capability_id: 'media.video.generate', execution_cost: 2.5, execution_currency: 'CNY', execution_approval_required: true,
    },
  });
  assert.deepEqual(entry, {
    nodeId: 'gen-1', title: '生成节点', status: 'running', progress: 37.4, error: '', planId: 'plan-1', effectKey: 'effect-1', runId: 'run-1', taskId: 'task-1',
    capabilityId: 'media.video.generate', cost: 2.5, currency: 'CNY', approvalRequired: true,
  });
  assert.equal(isCanvasExecutionActive(entry), true);
});

test('execution actions expose refresh, retry and cancel only with stable references', () => {
  const running = {status: 'running', planId: 'plan-1', effectKey: 'effect-1', taskId: 'task-1', runId: ''};
  assert.deepEqual(canvasExecutionActions(running), {refresh: true, retry: false, cancel: true});
  const failed = {status: 'failed', planId: 'plan-1', effectKey: 'effect-1', taskId: '', runId: ''};
  assert.deepEqual(canvasExecutionActions(failed), {refresh: true, retry: true, cancel: false});
  assert.deepEqual(canvasExecutionActions({status: 'unknown', planId: '', effectKey: 'effect-1', taskId: '', runId: ''}), {refresh: false, retry: false, cancel: false});
});

test('status labels distinguish completion, warning and failure states', () => {
  assert.deepEqual(canvasExecutionStatusCopy('succeeded'), {label: '已完成', tone: 'success'});
  assert.deepEqual(canvasExecutionStatusCopy('failed'), {label: '失败', tone: 'error'});
  assert.deepEqual(canvasExecutionStatusCopy('canceled'), {label: '已取消', tone: 'warning'});
  assert.deepEqual(canvasExecutionStatusCopy('bogus'), {label: '状态未知', tone: 'warning'});
});

test('execution listing ignores unrelated nodes and clamps progress', () => {
  const entries = canvasExecutionEntries([
    {id: 'a', metadata: {expected_effect_key: 'effect-a', execution_status: 'queued', execution_progress: 120}},
    {id: 'b', metadata: {title: 'no execution'}},
    {id: 'c', metadata: {execution_status: 'failed', execution_progress: -1}},
  ]);
  assert.equal(entries.length, 2);
  assert.equal(entries[0].progress, 100);
  assert.equal(entries[1].progress, 0);
});

test('artifact result execution status is projected back to its source node',()=>{const entries=canvasExecutionEntries([{id:'generator-1',title:'生成节点',metadata:{title:'画布执行验收',execution_status:'pending',execution_progress:0,expected_effect_key:'effect-1',execution_capability_id:'media.workbench.image.crop'}},{id:'artifact-1',kind:'artifact',metadata:{title:'执行结果',from_node_id:'generator-1',execution_status:'succeeded',execution_progress:100,execution_plan_id:'plan-1',execution_effect_key:'effect-1',execution_capability_id:'media.workbench.image.crop',execution_cost:1,execution_currency:'CNY',execution_approval_required:true}}]);const source=entries.find(e=>e.nodeId==='generator-1');assert.equal(source.status,'succeeded');assert.equal(source.title,'画布执行验收');assert.equal(source.planId,'plan-1');assert.equal(source.progress,100);assert.equal(entries.filter(e=>e.nodeId==='generator-1').length,1);});