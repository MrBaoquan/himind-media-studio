import assert from 'node:assert/strict';
import test from 'node:test';
import {auditStoryboardOrder} from '../src/utils/storyboard-order-audit.ts';

test('matching story order is ready', () => {
  const result = auditStoryboardOrder([{id: 'b1'}, {id: 'b2'}], [{id: 's1', beat_id: 'b1'}, {id: 's2', beat_id: 'b2'}]);
  assert.equal(result.state, 'ready');
  assert.equal(result.firstIssue, null);
});

test('a swapped first shot exposes the exact expected beat', () => {
  const result = auditStoryboardOrder([{id: 'b1'}, {id: 'b2'}], [{id: 's2', beat_id: 'b2'}, {id: 's1', beat_id: 'b1'}]);
  assert.equal(result.state, 'mismatch');
  assert.equal(result.firstIssue.shotID, 's2');
  assert.equal(result.firstIssue.expectedBeatID, 'b1');
  assert.match(result.firstIssue.message, /第 1 个镜头/);
});

test('unknown associations are not reported as matching order', () => {
  const result = auditStoryboardOrder([{id: 'b1'}], [{id: 's1', beat_id: 'other'}]);
  assert.equal(result.state, 'mismatch');
});

test('missing data remains explicitly unknown', () => {
  assert.equal(auditStoryboardOrder([], []).state, 'unknown');
  assert.equal(auditStoryboardOrder([{id: 'b1'}, {id: 'b2'}], [{id: 's1', beat_id: 'b1'}]).state, 'unknown');
});
