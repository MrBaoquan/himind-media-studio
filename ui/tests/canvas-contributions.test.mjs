import assert from 'node:assert/strict';
import test from 'node:test';
import {
  CANVAS_CONTRIBUTION_COMMAND_PREFIX,
  canvasContributionCommands,
  canvasContributionNodeFromCommand,
  contributedCanvasNodePlan,
  normalizeCanvasContributionRegistry,
} from '../src/features/canvas-contributions.ts';

const payload = {
  state: 'ready',
  items: [{
    plugin_id: 'com.himind.media-source',
    plugin_name: '素材来源',
    plugin_version: '0.2.0',
    namespace: 'media.source',
    nodes: [{
      id: 'media.source.search-node',
      label: '搜索素材',
      description: '检索公开素材并返回许可线索',
      kind: 'generator',
      capability_id: 'media.source.search',
      input_kinds: ['text'],
      output_kinds: ['artifact'],
      renderer: {kind: 'builtin'},
    }],
    tools: [{
      id: 'media.source.search-tool',
      label: '搜索素材',
      node_definition_id: 'media.source.search-node',
      capability_id: 'media.source.search',
      collection: 'tools',
    }],
  }],
  issues: [],
};

test('registry normalizes only namespaced executable contributions', () => {
  const registry = normalizeCanvasContributionRegistry(payload);
  assert.equal(registry.state, 'ready');
  assert.equal(registry.nodes.length, 1);
  assert.equal(registry.nodes[0].pluginId, 'com.himind.media-source');
  assert.equal(registry.nodes[0].capabilityId, 'media.source.search');
  assert.deepEqual(registry.nodes[0].inputKinds, ['text']);
  assert.deepEqual(registry.nodes[0].outputKinds, ['artifact']);
  assert.equal(registry.nodes[0].toolId, 'media.source.search-tool');
});

test('contribution commands are app-local and resolve back to their definition', () => {
  const registry = normalizeCanvasContributionRegistry(payload);
  const commands = canvasContributionCommands(registry);
  assert.equal(commands.length, 1);
  assert.equal(commands[0].id, `${CANVAS_CONTRIBUTION_COMMAND_PREFIX}media.source.search-node`);
  assert.equal(commands[0].section, 'create');
  assert.equal(canvasContributionNodeFromCommand(registry, commands[0].id)?.label, '搜索素材');
  assert.equal(canvasContributionNodeFromCommand(registry, 'create.note'), null);
});

test('contributed nodes keep plugin identity and capability out of Agent Core', () => {
  const registry = normalizeCanvasContributionRegistry(payload);
  const plan = contributedCanvasNodePlan(registry.nodes[0], {x: 120, y: 80}, 1700000000000);
  assert.equal(plan.node.__v2.kind, 'generator');
  assert.equal(plan.node.metadata.capability_id, 'media.source.search');
  assert.equal(plan.node.metadata.plugin_id, 'com.himind.media-source');
  assert.equal(plan.node.metadata.canvas_contribution, true);
  assert.deepEqual(plan.node.__v2.ports.map((port) => [port.id, port.direction, port.data_type]), [
    ['in', 'input', 'text'],
    ['out', 'output', 'artifact'],
  ]);
  assert.equal(plan.node.ref_type, 'generator');
});

test('registry issues remain visible and malformed nodes fail closed', () => {
  const registry = normalizeCanvasContributionRegistry({
    state: 'partial',
    items: [{nodes: [{id: 'bad', kind: 'generator', label: '坏节点'}], tools: []}],
    issues: [{code: 'CANVAS_CONTRIBUTION_CAPABILITY_MISSING', message: '执行节点缺少能力', plugin_id: 'bad.plugin', stage: 'node'}],
  });
  assert.equal(registry.state, 'partial');
  assert.equal(registry.nodes.length, 0);
  assert.equal(registry.issues[0].code, 'CANVAS_CONTRIBUTION_CAPABILITY_MISSING');
});
