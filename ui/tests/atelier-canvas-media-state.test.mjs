import assert from 'node:assert/strict';
import test from 'node:test';
import {atelierCanvasMediaState} from '../src/utils/atelier-canvas-media-state.ts';

test('missing shot and missing anchor have actionable but distinct labels', () => {
  const shot = atelierCanvasMediaState({refType: 'shot', ref: {}, media: {state: 'missing'}});
  const anchor = atelierCanvasMediaState({refType: 'asset_anchor', ref: {}, media: {state: 'missing'}});
  assert.equal(shot.label, '待生成');
  assert.equal(anchor.label, '待补素材');
  assert.equal(shot.tone, 'attention');
  assert.equal(anchor.tone, 'attention');
  assert.notEqual(shot.title, anchor.title);
});

test('ready, pending and adopted media retain distinct semantic tones', () => {
  assert.equal(atelierCanvasMediaState({refType: 'shot', media: {state: 'ready'}}).tone, 'ready');
  assert.equal(atelierCanvasMediaState({refType: 'candidate', media: {state: 'ready', status: 'pending', status_label: '待审'}}).label, '待审');
  assert.equal(atelierCanvasMediaState({refType: 'candidate', media: {state: 'ready', status: 'adopted', status_label: '已采用'}}).tone, 'active');
  assert.deepEqual(atelierCanvasMediaState({refType: 'shot', media: {state: 'ready', status: 'selected', status_label: '已选中'}}), {label: '当前采用', tone: 'active', title: '当前采用版本'});
});

test('error and loading states never masquerade as missing media', () => {
  assert.deepEqual(atelierCanvasMediaState({refType: 'shot', objectsState: 'loading'}), {label: '读取中', tone: 'quiet', title: '正在读取关联内容'});
  assert.equal(atelierCanvasMediaState({refType: 'shot', objectsState: 'error'}).label, '待恢复');
  assert.equal(atelierCanvasMediaState({refType: 'shot', media: {state: 'unavailable'}}).label, '引用失效');
});

test('fallbacks do not invent production readiness', () => {
  assert.equal(atelierCanvasMediaState({refType: 'shot', ref: {}, media: {}}).label, '需补描述');
  assert.equal(atelierCanvasMediaState({refType: 'shot', ref: {prompt: '车站晨雾'}, media: {}}).label, '可生成');
  assert.equal(atelierCanvasMediaState({refType: 'candidate', media: {}}).label, '待选择');
  assert.equal(atelierCanvasMediaState({refType: 'asset_anchor', media: {}}).label, '待补素材');
  assert.equal(atelierCanvasMediaState({refType: 'source_manifest', media: {}}).label, '来源已记录');
});

test('canvas notes do not invent a media state', () => {
  assert.deepEqual(atelierCanvasMediaState({refType: 'note', media: {}}), {label: '', tone: 'quiet', title: '画布备注'});
});
