import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import {
  CANVAS_AGENT_BOUNDARY,
  CANVAS_DATA_OWNERS,
  CANVAS_EXECUTION_BOUNDARY,
  CANVAS_EXECUTION_IDEMPOTENCY_KEY,
  CANVAS_EXECUTION_TERMINAL_STATES,
  CANVAS_PLUGIN_CONTRIBUTION_KEYS,
  CANVAS_STABLE_IDENTITIES,
  CANVAS_SURFACE_WRITE_POLICY,
  CANVAS_V1_NODE_MAP,
  CANVAS_V1_POLICY,
  CANVAS_V2_NODE_KINDS,
} from '../src/features/canvas-surface-contract.ts';

test('canvas ownership keeps each fact class with one explicit owner', () => {
  assert.deepEqual(CANVAS_DATA_OWNERS, {
    businessFields: 'creative-domain',
    businessRelations: 'creative-domain',
    canvasLayout: 'canvas-v2',
    canvasTopology: 'canvas-v2',
    canvasLocalAnnotations: 'canvas-v2',
    nodeRunBindings: 'canvas-v2',
    derivedStoryEdges: 'creative-domain',
    timelineClips: 'timeline',
    artifacts: 'artifact-registry',
    agentRuns: 'agent-runtime',
    executionIdempotency: 'canvas-execution-plane',
    pluginCanvasContributions: 'plugin-registry',
    deliveryRules: 'delivery-domain',
  });
});

test('all work surfaces use command or action-plan writes', () => {
  assert.deepEqual(CANVAS_SURFACE_WRITE_POLICY, {
    'guided-form': 'domain-command',
    'canvas-story': 'canvas-v2-action-plan',
    'canvas-free': 'canvas-v2-action-plan',
    storyboard: 'domain-command',
    timeline: 'timeline-command',
    delivery: 'delivery-command',
    'agent-assistant': 'proposal-only',
  });
});

test('V1 is compatibility-only and no longer a write model', () => {
  assert.equal(CANVAS_V1_POLICY.writable, false);
  assert.equal(CANVAS_V1_POLICY.readable, true);
  assert.equal(CANVAS_V1_POLICY.migrationTarget, 'canvas-v2');
  assert.match(CANVAS_V1_POLICY.migrationMode, /idempotent/);
});

test('V1 node migration maps into the six V2 node kinds without inventing data copies', () => {
  const kinds = new Set(CANVAS_V2_NODE_KINDS);
  for (const [legacyType, mapping] of Object.entries(CANVAS_V1_NODE_MAP)) {
    assert.ok(legacyType);
    assert.ok(kinds.has(mapping.kind), `${legacyType} mapped to unknown V2 kind ${mapping.kind}`);
  }
  assert.deepEqual(CANVAS_V1_NODE_MAP.note, {kind: 'annotation', nodeDefinitionID: 'note'});
  assert.deepEqual(CANVAS_V1_NODE_MAP.frame, {kind: 'annotation', nodeDefinitionID: 'frame'});
});

test('Agent capability boundary never absorbs media-specific canvas semantics', () => {
  assert.ok(CANVAS_AGENT_BOUNDARY.owns.includes('artifact-reference'));
  for (const forbidden of ['media-node-type', 'canvas-layout', 'canvas-topology', 'shot-semantics', 'delivery-rules']) {
    assert.ok(CANVAS_AGENT_BOUNDARY.mustNotOwn.includes(forbidden));
    assert.ok(!CANVAS_AGENT_BOUNDARY.owns.includes(forbidden));
  }
});

test('execution identity and run state stay outside Agent Core media semantics', () => {
  assert.equal(CANVAS_EXECUTION_IDEMPOTENCY_KEY, 'plan_id+effect_key');
  assert.deepEqual(CANVAS_EXECUTION_TERMINAL_STATES, ['succeeded', 'failed', 'canceled']);
  for (const forbidden of CANVAS_EXECUTION_BOUNDARY.agentMustNotOwn) {
    assert.ok(!CANVAS_EXECUTION_BOUNDARY.agentOwns.includes(forbidden));
  }
  for (const contribution of CANVAS_PLUGIN_CONTRIBUTION_KEYS) {
    assert.match(contribution, /^canvas\./);
    assert.ok(!CANVAS_EXECUTION_BOUNDARY.agentOwns.includes(contribution));
  }
  assert.ok(CANVAS_EXECUTION_BOUNDARY.canvasExecutionOwns.includes('artifact-output-binding'));
});
test('cross-surface identity is stable and index/title based identity is excluded', () => {
  assert.ok(CANVAS_STABLE_IDENTITIES.includes('creative_id'));
  assert.ok(CANVAS_STABLE_IDENTITIES.includes('domain_ref.type+domain_ref.id'));
  assert.ok(CANVAS_STABLE_IDENTITIES.includes('artifact.artifact_id'));
  assert.ok(!CANVAS_STABLE_IDENTITIES.some((value) => /title|index/i.test(value)));
});

test('accepted Canvas V2 architecture contract documents the required boundaries', () => {
  const document = fs.readFileSync(new URL('../../docs/canvas-v2-maturity-architecture.md', import.meta.url), 'utf8');
  for (const heading of ['## 2. 数据所有权', '## 3. 写路径与并发', '## 4. V1 → V2 迁移契约', '## 6. Agent 边界', '## 7. 视图契约']) {
    assert.match(document, new RegExp(heading.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
  }
  assert.match(document, /Canvas V2/);
  assert.match(document, /唯一画布写模型/);
  assert.match(document, /proposal-only|提议 Action Plan/);
  const executionDocument = fs.readFileSync(new URL('../../docs/canvas-execution-plane-architecture.md', import.meta.url), 'utf8');
  for (const heading of ['## 2. 所有权矩阵', '## 3. 执行闭环', '## 5. 工作流模板与实例', '## 6. 应用层画布扩展契约']) {
    assert.match(executionDocument, new RegExp(heading.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
  }
  assert.match(executionDocument, /Agent Core 不感知媒体节点语义|Agent Core 不得/);
  assert.match(executionDocument, /plan_id \+ effect_key/);
});




