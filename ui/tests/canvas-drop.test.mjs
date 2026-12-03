import assert from 'node:assert/strict';
import test from 'node:test';
import {
  CANVAS_ARTIFACT_MIME,
  CANVAS_DROP_MIME,
  canvasDropBindingEdge,
  canvasDropCompatibility,
  canvasDropItemFromAsset,
  canvasDropItemFromChapter,
  canvasDropItemFromFile,
  canvasDropNodePlan,
  dataTransferHasCanvasDrop,
  isSupportedCanvasDropFile,
  parseCanvasDropItem,
  serializeCanvasDropItem,
} from '../src/features/canvas-drop.ts';

test('project chapters round-trip and become domain_ref Canvas V2 nodes', () => {
  const item = canvasDropItemFromChapter({id: 'beat-1', title: '开场', subtitle: '第 1 拍', chapterType: 'script_beat'});
  const parsed = parseCanvasDropItem(serializeCanvasDropItem(item));
  assert.equal(parsed?.source, 'chapter');
  assert.equal(parsed?.chapterType, 'script_beat');
  const plan = canvasDropNodePlan(parsed, {x: 120, y: 80}, 1700000000000, 0);
  assert.equal(plan.node.ref_type, 'script_beat');
  assert.equal(plan.node.ref_id, 'beat-1');
  assert.equal(plan.node.__v2.kind, 'domain_ref');
  assert.deepEqual(plan.node.__v2.domain_ref, {type: 'script_beat', id: 'beat-1'});
  assert.equal(plan.node.x, 120);
  assert.equal(plan.node.y, 80);
});

test('assets and files become ArtifactRef nodes without copying media into Canvas metadata', () => {
  const asset = canvasDropItemFromAsset({artifactId: 'artifact-video-1', title: '车站空镜', mime_type: 'video/mp4', path: '.himind-media/artifacts/video.mp4'});
  const assetPlan = canvasDropNodePlan(asset, {x: 40, y: 50}, 1700000000000, 1);
  assert.equal(assetPlan.node.ref_type, 'artifact');
  assert.equal(assetPlan.node.__v2.kind, 'artifact');
  assert.deepEqual(assetPlan.node.__v2.artifact_ref, {artifact_id: 'artifact-video-1', mime_type: 'video/mp4', path: '.himind-media/artifacts/video.mp4'});
  assert.equal(assetPlan.node.__v2.ports[1].data_type, 'video');
  assert.equal(assetPlan.node.metadata.registration_state, 'registered');

  const file = canvasDropItemFromFile({name: 'cover.png', type: 'image/png', size: 2048}, 0);
  const filePlan = canvasDropNodePlan(file, {x: 10, y: 20}, 1700000000000, 0);
  assert.equal(filePlan.node.metadata.registration_state, 'unregistered');
  assert.equal(filePlan.node.__v2.artifact_ref.mime_type, 'image/png');
});

test('drop compatibility is explicit for bindable, non-bindable and chapter targets', () => {
  const asset = canvasDropItemFromAsset({id: 'asset-1', title: '参考图', mediaType: 'image/png'});
  assert.equal(canvasDropCompatibility('shot', asset).mode, 'bind');
  assert.equal(canvasDropCompatibility('asset_anchor', asset).relation, 'reference');
  assert.equal(canvasDropCompatibility('generator', asset).accepted, false);
  const chapter = canvasDropItemFromChapter({id: 'beat-1', title: '开场'});
  assert.equal(canvasDropCompatibility('scene', chapter).relation, 'related');
  assert.equal(canvasDropCompatibility('shot', chapter).accepted, false);
});

test('binding edges carry Canvas V2 ports, data type and relation', () => {
  const asset = canvasDropItemFromAsset({artifactId: 'artifact-1', title: '画面', mediaType: 'image/png'});
  const edge = canvasDropBindingEdge(asset, 'artifact-drop-1', 'shot-node-1', 99, 'reference');
  assert.equal(edge.source_node_id, 'artifact-drop-1');
  assert.equal(edge.target_node_id, 'shot-node-1');
  assert.equal(edge.relation, 'reference');
  assert.equal(edge.__v2.source_port_id, 'out');
  assert.equal(edge.__v2.target_port_id, 'in');
  assert.equal(edge.__v2.data_type, 'image');
});

test('desktop media acceptance and invalid payloads fail closed', () => {
  assert.equal(isSupportedCanvasDropFile(canvasDropItemFromFile({name: 'clip.mp4', type: 'video/mp4'})), true);
  assert.equal(isSupportedCanvasDropFile(canvasDropItemFromFile({name: 'poster.webp', type: ''})), true);
  assert.equal(isSupportedCanvasDropFile(canvasDropItemFromFile({name: 'payload.exe', type: 'application/octet-stream'})), false);
  assert.equal(parseCanvasDropItem('{"source":"asset"}'), null);
  assert.equal(parseCanvasDropItem('not-json'), null);
});

test('drag transfer detection covers custom payloads, timeline artifacts and desktop files', () => {
  assert.equal(dataTransferHasCanvasDrop([CANVAS_DROP_MIME]), true);
  assert.equal(dataTransferHasCanvasDrop([CANVAS_ARTIFACT_MIME]), true);
  assert.equal(dataTransferHasCanvasDrop([], 1), true);
  assert.equal(dataTransferHasCanvasDrop(['text/plain']), false);
});
