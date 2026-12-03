import assert from 'node:assert/strict';
import test from 'node:test';
import {continuityRetakeState} from '../src/utils/continuity-retake.ts';

test('a requested retake stays blocked until a different take is adopted', () => {
  const view = continuityRetakeState({state: 'requested', reason: '构图跳变'}, 'retake');
  assert.deepEqual([view.tone, view.label, view.detail], ['warn', '等待重拍结果', '构图跳变']);
});

test('a resolved retake points back to a fresh continuity review', () => {
  const view = continuityRetakeState({state: 'resolved', resolved_take_id: 'take-new'}, 'pending');
  assert.equal(view.tone, 'warn');
  assert.equal(view.label, '新 Take 已采用');
  assert.match(view.detail, /take-new/);
  assert.match(view.detail, /重新播放/);
});

test('no retake task yields no extra status', () => {
  assert.equal(continuityRetakeState(null, 'approved'), null);
});
