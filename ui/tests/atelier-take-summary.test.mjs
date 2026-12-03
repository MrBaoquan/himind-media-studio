import assert from 'node:assert/strict';
import test from 'node:test';
import {summarizeShotTakes} from '../src/utils/atelier-take-summary.ts';

test('two versions retain candidate and selected roles', () => {
  const result = summarizeShotTakes({takes: [{id: 't1', status: 'candidate', qa_status: 'passed', kind: 'video'}, {id: 't2', status: 'selected', qa_status: 'passed', kind: 'video'}]});
  assert.equal(result.length, 2);
  assert.equal(result[0].statusLabel, '候选');
  assert.equal(result[1].statusLabel, '已采用');
  assert.equal(result[1].qaLabel, '检查通过');
});

test('selected_take_id marks the adopted take even without status', () => {
  const result = summarizeShotTakes({selected_take_id: 'b', takes: [{id: 'a'}, {id: 'b'}]});
  assert.equal(result[1].isSelected, true);
  assert.equal(result[0].isSelected, false);
});

test('missing shot and empty takes are explicit empty lists', () => {
  assert.deepEqual(summarizeShotTakes(null), []);
  assert.deepEqual(summarizeShotTakes({takes: []}), []);
});
