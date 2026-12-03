import assert from 'node:assert/strict';
import test from 'node:test';
import {jsonEqual} from '../src/utils/json-equal.ts';

test('jsonEqual ignores object key order but keeps array order significant', () => {
  assert.equal(jsonEqual({b: 2, a: {d: 4, c: 3}}, {a: {c: 3, d: 4}, b: 2}), true);
  assert.equal(jsonEqual([{b: 2, a: 1}], [{a: 1, b: 2}]), true);
  assert.equal(jsonEqual([1, 2], [2, 1]), false);
  assert.equal(jsonEqual({a: 1}, {a: 2}), false);
});
