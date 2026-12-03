import assert from 'node:assert/strict';
import test from 'node:test';
import {
  canvasConnectionCompatibility,
  canvasConnectionDataType,
  canvasConnectionEdge,
  canvasConnectionRelationOptions,
  canvasNodePorts,
} from '../src/features/canvas-connection.ts';

const artifact = {
  id: 'artifact-1', ref_type: 'artifact',
  __v2: {ports: [{id: 'out', direction: 'output', data_type: 'image'}, {id: 'in', direction: 'input', data_type: 'image'}]},
};
const shot = {
  id: 'shot-1', ref_type: 'shot',
  __v2: {ports: [{id: 'in', direction: 'input', data_type: 'image'}, {id: 'out', direction: 'output', data_type: 'artifact'}]},
};
const audio = {
  id: 'audio-1', ref_type: 'artifact',
  __v2: {ports: [{id: 'in', direction: 'input', data_type: 'audio'}]},
};

test('ports fall back safely and report output data type', () => {
  assert.deepEqual(canvasNodePorts({id: 'n'}, 'output'), [{id: 'out', direction: 'output', data_type: 'any'}]);
  assert.equal(canvasConnectionDataType(artifact), 'image');
});

test('compatible typed ports resolve to a concrete data type', () => {
  const result = canvasConnectionCompatibility(artifact, shot, 'out', 'in');
  assert.equal(result.compatible, true);
  assert.equal(result.dataType, 'image');
  assert.equal(result.sourcePort.id, 'out');
  assert.equal(result.targetPort.id, 'in');
});

test('incompatible types and self-connections fail closed', () => {
  const mismatch = canvasConnectionCompatibility(artifact, audio, 'out', 'in');
  assert.equal(mismatch.compatible, false);
  assert.match(mismatch.reason, /不能连接/);
  const self = canvasConnectionCompatibility(artifact, artifact, 'out', 'in');
  assert.equal(self.compatible, false);
  assert.match(self.reason, /自身/);
});

test('relationship choices are semantic but bounded', () => {
  const options = canvasConnectionRelationOptions({id: 'beat', ref_type: 'script_beat'}, {id: 'shot', ref_type: 'shot'});
  assert.deepEqual(options.map((item) => item.id), ['depicts', 'related']);
  const media = canvasConnectionRelationOptions({id: 'a', ref_type: 'artifact'}, {id: 's', ref_type: 'shot'});
  assert.deepEqual(media.map((item) => item.id), ['source_for', 'related']);
});

test('connection edge stores both visible and Canvas V2 typed topology', () => {
  const resolution = canvasConnectionCompatibility(artifact, shot, 'out', 'in');
  const edge = canvasConnectionEdge('artifact-1', 'shot-1', resolution, 'source_for', 123);
  assert.equal(edge.id, 'edge-artifact-1-shot-1-source_for-123');
  assert.equal(edge.relation, 'source_for');
  assert.equal(edge.__v2.source_port_id, 'out');
  assert.equal(edge.__v2.target_port_id, 'in');
  assert.equal(edge.__v2.data_type, 'image');
  assert.equal(edge.__v2.metadata.origin, 'port-drag');
});
