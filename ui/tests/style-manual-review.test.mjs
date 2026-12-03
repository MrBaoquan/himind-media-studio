import assert from 'node:assert/strict';
import test from 'node:test';
import {emptyStyleManualReviewDraft, styleManualReviewProjection} from '../src/utils/style-manual-review.ts';

test('automatic approval without a manual record still requires human review', () => {
  const view = styleManualReviewProjection('approved', null);
  assert.equal(view.tone, 'warn');
  assert.equal(view.label, '等待人工审片');
  assert.match(view.detail, /仍需人工看片/);
  assert.equal(view.canApprove, true);
});

test('a current manual approval is distinct from automatic approval', () => {
  const view = styleManualReviewProjection('approved', {state: 'current', action: 'approved'});
  assert.deepEqual([view.tone, view.label, view.canApprove], ['ok', '人工已通过', false]);
});

test('returned review exposes the reason and allows re-review', () => {
  const view = styleManualReviewProjection('approved', {state: 'current', action: 'returned', note: '结尾推镜过快'});
  assert.deepEqual([view.tone, view.label, view.detail, view.canApprove], ['warn', '人工退回修改', '结尾推镜过快', true]);
});

test('hash drift invalidates a prior approval', () => {
  const view = styleManualReviewProjection('approved', {state: 'stale', action: 'approved'});
  assert.deepEqual([view.tone, view.label, view.canApprove], ['error', '审片结果已失效', false]);
});

test('the review draft starts pending with no implied confirmations', () => {
  assert.deepEqual(emptyStyleManualReviewDraft(), {
    action: 'pending', reviewer: '', note: '', watchedFullSample: false, originalityRiskConfirmed: false, rightsBoundaryConfirmed: false,
  });
});
