import assert from 'node:assert/strict';
import test from 'node:test';
import {
  assetPackContract,
  findContractAssetPack,
  projectsInWorkspace,
  reusableAssetPackageOutput,
  reusableAssetPayloadAvailable,
} from '../src/features/reusable-asset-payload.ts';

const asset = {
  id: 'asset-candidate-1',
  version: '1.0.0',
  candidate_id: 'candidate-1',
  source_project_id: 'source-project',
};

test('an explicit Asset Pack contract selects only the declared version', () => {
  const contracted = {...asset, contract: {schema: 'himind.asset-pack.v1', pack_id: 'visual-kit', version: '1.2.0'}};
  const packs = [
    {id: 'visual-kit', version: '1.3.0'},
    {id: 'visual-kit', version: '1.2.0'},
  ];

  assert.deepEqual(assetPackContract(contracted), {kind: 'valid', id: 'visual-kit', version: '1.2.0'});
  assert.equal(findContractAssetPack(contracted, packs), packs[1]);
  assert.equal(findContractAssetPack(contracted, [packs[0]]), null);
  assert.deepEqual(assetPackContract({...asset, contract: {schema: 'himind.asset-pack.v1', pack_id: 'visual-kit'}}), {kind: 'invalid'});
  assert.deepEqual(assetPackContract(asset), {kind: 'none'});
});

test('materialization targets stay within the workspace whose asset registry is being read', () => {
  const projects = [
    {id: 'inside', name: '本地项目', workspace_root: 'C:\\studio\\workspace\\'},
    {id: 'outside', name: '外部项目', workspace_root: 'D:\\other'},
    {id: 'unknown', name: '来源不明'},
  ];

  assert.deepEqual(projectsInWorkspace(projects, 'c:/STUDIO/workspace'), [projects[0]]);
  assert.deepEqual(projectsInWorkspace(projects, ''), []);
});

test('package output is workspace-relative and uniquely scoped to asset and pack versions', () => {
  const path = reusableAssetPackageOutput(asset, {id: 'visual-kit', version: '2.0.0'}, 'r155-test');
  assert.match(path, /^dist\/asset-packages\/reusable-asset-candidate-1-1\.0\.0-visual-kit-2\.0\.0-r155-test\.hmpack$/);
  assert.equal(path.includes('..'), false);
});

test('metadata-only resolution is never treated as a reusable file payload', () => {
  assert.equal(reusableAssetPayloadAvailable({state: 'resolved', payload_state: 'metadata_only'}), false);
  assert.equal(reusableAssetPayloadAvailable({state: 'blocked', payload_state: 'package_available', payload: {package_path: 'a.hmpack', package_sha256: 'hash'}}), false);
  assert.equal(reusableAssetPayloadAvailable({state: 'resolved', payload_state: 'package_available', payload: {package_path: 'a.hmpack'}}), false);
  assert.equal(reusableAssetPayloadAvailable({state: 'resolved', payload_state: 'package_available', payload: {package_path: 'a.hmpack', package_sha256: 'hash', resource_ids: []}}), false);
  assert.equal(reusableAssetPayloadAvailable({state: 'resolved', payload_state: 'package_available', payload: {package_path: 'a.hmpack', package_sha256: 'hash', resource_ids: ['template']}}), true);
});
