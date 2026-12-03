import assert from 'node:assert/strict';
import test from 'node:test';
import {buildCanvasAgentPlan} from '../src/features/canvas-agent-plan.ts';

const nodes = [
  {id: 'note-a', ref_type: 'note', x: 100, y: 80, width: 200, height: 120, metadata: {locked: false}},
  {id: 'shot-b', ref_type: 'shot', x: 430, y: 200, width: 280, height: 170, metadata: {locked: false}},
  {id: 'locked', ref_type: 'scene', x: 0, y: 0, width: 200, height: 120, metadata: {locked: true}},
];

test('selection organization produces reversible update_node operations only', () => {
  const plan = buildCanvasAgentPlan('arrange', nodes, {creativeRevision: 26, canvasSchema: 'himind.video.atelier-canvas.v1'});
  assert.equal(plan.operations.length, 2);
  assert.ok(plan.operations.every((operation) => operation.action === 'update_node'));
  assert.deepEqual(plan.preconditions, ['creative_revision=26', 'canvas_schema=himind.video.atelier-canvas.v1']);
  assert.deepEqual(plan.impact, {nodesCreated: 0, nodesUpdated: 2, edgesCreated: 0, capabilities: 0, estimatedCost: 0, currency: 'CNY'});
  assert.match(plan.risk_notes[0], /不修改剧本/);
});

test('plans target the canonical Canvas V2 schema by default', () => {
  const plan = buildCanvasAgentPlan('downstream', nodes, {creativeRevision: 26, stamp: 123});
  assert.ok(plan.preconditions.includes('canvas_schema=himind.video.atelier-canvas.v2'));
});
test('downstream plan previews one node and one edge without invoking generation', () => {
  const plan = buildCanvasAgentPlan('downstream', nodes, {creativeRevision: 26, stamp: 123});
  assert.equal(plan.operations[0].action, 'add_node');
  assert.equal(plan.operations[0].node.ref_type, 'generator');
  assert.equal(plan.operations[1].action, 'add_edge');
  assert.equal(plan.operations[1].edge.source_node_id, 'note-a');
  assert.equal(plan.impact.nodesCreated, 1);
  assert.equal(plan.impact.edgesCreated, 1);
  assert.equal(plan.impact.capabilities, 0);
  assert.match(plan.cost_basis, /不调用模型/);
});

test('plan builders fail closed without enough unlocked selection', () => {
  assert.throws(() => buildCanvasAgentPlan('arrange', [nodes[0]], {creativeRevision: 1}), /两个/);
  assert.throws(() => buildCanvasAgentPlan('downstream', [nodes[2]], {creativeRevision: 1}), /未锁定/);
});

