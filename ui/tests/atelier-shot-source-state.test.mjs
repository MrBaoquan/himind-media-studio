import assert from 'node:assert/strict';
import test from 'node:test';
import {atelierShotSourceState} from '../src/utils/atelier-shot-source-state.ts';

test('a selected existing source asset is active', () => {
  assert.deepEqual(atelierShotSourceState({takes: [], selectedSourceAssetID: 'asset-1', availableAssetIDs: ['asset-1'], sourceCut: true}), {label: '已选素材', tone: 'active', title: '已为剪辑镜头选择现有素材'});
});

test('source cut with available assets asks for selection instead of generation', () => {
  assert.equal(atelierShotSourceState({takes: [], availableAssetIDs: ['asset-1'], sourceCut: true}).label, '待选素材');
});

test('an absent selected source asset is an explicit failure', () => {
  assert.equal(atelierShotSourceState({takes: [], selectedSourceAssetID: 'asset-x', availableAssetIDs: ['asset-1'], sourceCut: true}).label, '素材失效');
});

test('takes and ordinary generation remain distinct', () => {
  assert.equal(atelierShotSourceState({takes: [{id: 't1'}], sourceCut: true}).label, '已有版本');
  assert.equal(atelierShotSourceState({takes: []}).label, '待生成');
});
