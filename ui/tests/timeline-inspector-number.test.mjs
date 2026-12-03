import test from 'node:test';
import assert from 'node:assert/strict';
import {inspectNumberDraft} from '../src/features/timeline/inspector-number-value.ts';

test('unchanged numeric representations never request a retime or new command', () => {
  for (const draft of ['1', '1.00', ' 1 ', '01']) assert.deepEqual(inspectNumberDraft(draft, 1, '速度'), {value: 1, changed: false, error: ''});
  assert.equal(inspectNumberDraft('-0', 0, '水平').changed, false);
});
test('empty and non-finite drafts preserve the original value instead of becoming zero', () => {
  for (const draft of ['', ' ', 'invalid', 'Infinity', '1e999']) {
    const result = inspectNumberDraft(draft, 2, '自定义速度', .25, 4);
    assert.equal(result.value, 2); assert.equal(result.changed, false); assert.equal(result.error, '自定义速度需要有效数字。');
  }
});
test('declared ranges reject outside values and accept exact boundaries', () => {
  for (const draft of ['0', '4.01']) assert.equal(inspectNumberDraft(draft, 1, '自定义速度', .25, 4).error, '自定义速度应在 0.25–4 之间。');
  for (const draft of ['0.25', '4']) assert.equal(inspectNumberDraft(draft, 1, '自定义速度', .25, 4).changed, true);
  assert.equal(inspectNumberDraft('-1', 1, '下限', 0).value, 1);
  assert.equal(inspectNumberDraft('2', 1, '上限', undefined, 1).value, 1);
});
test('legal signed and fractional edits retain precision for command submission', () => {
  assert.deepEqual(inspectNumberDraft('-12.5', 0, '旋转'), {value: -12.5, changed: true, error: ''});
  assert.deepEqual(inspectNumberDraft('0', 1, '不透明度', 0, 1), {value: 0, changed: true, error: ''});
});
