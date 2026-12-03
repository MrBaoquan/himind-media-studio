import assert from 'node:assert/strict';
import test from 'node:test';
import {firstEnabledCommandIndex, nextEnabledCommandIndex} from '../src/utils/command-palette-keyboard.ts';

test('first enabled command skips disabled leading entries', () => {
  assert.equal(firstEnabledCommandIndex([{disabled: true}, {}, {}]), 1);
  assert.equal(firstEnabledCommandIndex([{disabled: true}]), -1);
  assert.equal(firstEnabledCommandIndex([]), -1);
});

test('arrow navigation skips disabled entries and wraps', () => {
  const items = [{}, {disabled: true}, {}, {}];
  assert.equal(nextEnabledCommandIndex(items, 0, 1), 2);
  assert.equal(nextEnabledCommandIndex(items, 3, 1), 0);
  assert.equal(nextEnabledCommandIndex(items, 0, -1), 3);
  assert.equal(nextEnabledCommandIndex(items, 2, -1), 0);
});
