import assert from 'node:assert/strict';
import test from 'node:test';
import {productionCanvasV2Document} from '../src/utils/production-canvas-document.ts';

test('single-shot production chain keeps generated and cropped artifacts distinct', () => {
  const document = productionCanvasV2Document({
    creative: {id: 'creative-test', revision: 7},
    shot: {id: 'shot-1', title: '街角', prompt: '雨夜的街角'},
    sourceArtifact: {artifactId: 'artifact-source-abc', uri: '.himind-media/artifacts/source.png', sha256: 'source-sha', mimeType: 'image/png'},
    resultArtifact: {artifactId: 'artifact-crop-def', uri: '.himind-media/creatives/creative-test/assets/shot-1/crop.png', sha256: 'result-sha', mimeType: 'image/png'},
    aspect: '9:16',
    rect: {x: 0, y: 0, width: 1, height: 1},
    outputWidth: 720,
    outputHeight: 1280,
  });

  assert.equal(document.nodes.find((node) => node.id === 'source-artifact').artifact_ref.artifact_id, 'artifact-source-abc');
  assert.equal(document.nodes.find((node) => node.id === 'result-artifact').artifact_ref.artifact_id, 'artifact-crop-def');
  assert.notEqual(
    document.nodes.find((node) => node.id === 'source-artifact').artifact_ref.artifact_id,
    document.nodes.find((node) => node.id === 'result-artifact').artifact_ref.artifact_id,
  );
  assert.deepEqual(
    document.edges.filter((edge) => edge.relation === 'derivation').map((edge) => [edge.source_node_id, edge.target_node_id]),
    [['generator', 'source-artifact'], ['source-artifact', 'crop'], ['crop', 'result-artifact']],
  );
  assert.equal(document.metadata.lineage.source_artifact_id, 'artifact-source-abc');
  assert.equal(document.metadata.lineage.result_artifact_id, 'artifact-crop-def');
  assert.equal(document.default_view, 'production');
  assert.ok(document.nodes.every((node) => node.metadata.shot_id === 'shot-1'));
  assert.ok(document.nodes.every((node) => node.metadata.production_group_id === 'shot:shot-1'));
  assert.ok(document.edges.every((edge) => edge.metadata.shot_id === 'shot-1'));
  assert.equal(document.metadata.production_group_id, 'shot:shot-1');
});