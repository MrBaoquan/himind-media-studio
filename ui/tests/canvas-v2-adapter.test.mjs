import assert from 'node:assert/strict';
import test from 'node:test';
import {canvasV2DocumentFromLegacyView, canvasV2NodeFromLegacyNode, canvasV2ToLegacyView} from '../src/utils/canvas-v2-adapter.ts';

const v2Document = {
  schema: 'himind.video.atelier-canvas.v2',
  revision: 7,
  creative_ref: {creative_id: 'creative-1', revision: 7},
  default_view: 'free',
  views: [
    {id: 'free', kind: 'free', label: '自由画布', viewport: {x: 10, y: 20, zoom: 0.8}},
    {id: 'story', kind: 'story', label: '叙事主线', viewport: {x: 0, y: 0, zoom: 1}},
  ],
  metadata: {migration: {mode: 'v1-to-v2-idempotent'}},
  nodes: [
    {
      id: 'shot-s1', kind: 'domain_ref', title: '镜头一', x: 100, y: 120, width: 320, height: 190,
      ports: [{id: 'in', direction: 'input', data_type: 'any'}, {id: 'out', direction: 'output', data_type: 'video'}],
      domain_ref: {type: 'shot', id: 's1'}, metadata: {node_definition_id: 'shot'},
    },
    {
      id: 'note-1', kind: 'annotation', title: '构图备注', x: 30, y: 40, width: 240, height: 120,
      ports: [], metadata: {node_definition_id: 'note', text: '先保留这个构图'},
    },
    {
      id: 'generator-1', kind: 'generator', title: '图片生成', x: 500, y: 120, width: 300, height: 220,
      ports: [{id: 'prompt', direction: 'input', data_type: 'text'}, {id: 'image', direction: 'output', data_type: 'image'}],
      metadata: {node_definition_id: 'image-generator', prompt: '晨雾中的麦田'},
    },
    {
      id: 'artifact-1', kind: 'artifact', title: '生成结果', x: 900, y: 120, width: 300, height: 220,
      ports: [{id: 'image', direction: 'input', data_type: 'image'}],
      artifact_ref: {artifact_id: 'artifact-a', mime_type: 'image/png'}, metadata: {},
    },
  ],
  edges: [{
    id: 'edge-shot-generator', source_node_id: 'shot-s1', source_port_id: 'out',
    target_node_id: 'generator-1', target_port_id: 'prompt', data_type: 'text', relation: 'related', metadata: {origin: 'user'},
  }],
};

test('V2 document projects into the existing canvas view without losing native nodes', () => {
  const view = canvasV2ToLegacyView(v2Document);
  assert.equal(view.schema, 'himind.video.atelier-canvas.compat-view.v1');
  assert.equal(view.viewport.zoom, 0.8);
  assert.deepEqual(view.nodes.map(node => [node.id, node.ref_type]), [
    ['shot-s1', 'shot'],
    ['note-1', 'note'],
    ['generator-1', 'generator'],
    ['artifact-1', 'artifact'],
  ]);
  assert.equal(view.edges[0].source_node_id, 'shot-s1');
  assert.equal(view.__canvasV2.revision, 7);
});

test('compat view round-trips moves while preserving native generator, artifact, ports and views', () => {
  const view = canvasV2ToLegacyView(v2Document);
  view.nodes[0].x = 777;
  view.nodes[1].metadata.text = '更新后的构图';
  const restored = canvasV2DocumentFromLegacyView(view);
  assert.equal(restored.schema, 'himind.video.atelier-canvas.v2');
  assert.equal(restored.nodes[0].x, 777);
  assert.equal(restored.nodes[1].metadata.text, '更新后的构图');
  assert.equal(restored.nodes[2].kind, 'generator');
  assert.equal(restored.nodes[2].metadata.node_definition_id, 'image-generator');
  assert.equal(restored.nodes[3].artifact_ref.artifact_id, 'artifact-a');
  assert.equal(restored.edges[0].source_port_id, 'out');
  assert.equal(restored.edges[0].target_port_id, 'prompt');
  assert.equal(restored.views.length, 2);
  assert.equal(restored.metadata.migration.mode, 'v1-to-v2-idempotent');
});

test('new local note becomes a V2 annotation instead of falling back to a domain ref', () => {
  const view = canvasV2ToLegacyView(v2Document);
  view.nodes.push({id: 'note-new', ref_type: 'note', ref_id: 'note-new', x: 50, y: 50, width: 280, height: 170, metadata: {title: '新备注', text: '记录'}});
  const restored = canvasV2DocumentFromLegacyView(view);
  const note = restored.nodes.find(node => node.id === 'note-new');
  assert.equal(note.kind, 'annotation');
  assert.equal(note.metadata.node_definition_id, 'note');
  assert.equal(note.ports.length, 2);
});

test('invalid V2 schema fails closed', () => {
  assert.throws(() => canvasV2ToLegacyView({schema: 'himind.video.atelier-canvas.v1', nodes: [], edges: []}), /schema/);
});

test('legacy quick-add domain nodes convert into standalone V2 node.create payloads', () => {
  const node = canvasV2NodeFromLegacyNode({
    id: 'shot-canvas-1', ref_type: 'shot', ref_id: 'shot-canvas-1', x: 640, y: 220, width: 320, height: 190,
    metadata: {title: '未命名镜头'},
  });
  assert.equal(node.id, 'shot-canvas-1');
  assert.equal(node.kind, 'domain_ref');
  assert.deepEqual(node.domain_ref, {type: 'shot', id: 'shot-canvas-1'});
  assert.equal(node.metadata.title, '未命名镜头');
  assert.equal(node.ports[0].direction, 'input');
  assert.equal(node.ports[1].direction, 'output');
});
