import assert from 'node:assert/strict';
import test from 'node:test';
import {assetPackReferenceKey, findAssetPack, toAssetPackContract} from '../src/features/candidate-promotion.ts';

const pack = {schema: 'himind.asset-pack.v1', id: 'data-chart-reel', version: '1.0.0', name: '数据图表短片', resources: []};

test('maps an explicitly selected pack to the Asset Pack contract identity', () => {
  assert.deepEqual(toAssetPackContract(pack), {
    schema: 'himind.asset-pack.v1',
    pack_id: 'data-chart-reel',
    version: '1.0.0',
  });
});

test('omits the contract when no pack is selected', () => {
  assert.equal(toAssetPackContract(null), undefined);
});

test('resolves only the exact pack ID and version', () => {
  const newerVersion = {...pack, version: '2.0.0'};
  assert.equal(assetPackReferenceKey(pack), 'data-chart-reel@1.0.0');
  assert.equal(findAssetPack('data-chart-reel@1.0.0', [newerVersion]), null);
  assert.equal(findAssetPack('data-chart-reel@2.0.0', [newerVersion]), newerVersion);
});
