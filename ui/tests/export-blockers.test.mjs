import assert from 'node:assert/strict';
import test from 'node:test';
import {exportBlockersText} from '../src/utils/export-blockers.ts';

test('structured export blockers keep their message and remediation readable', () => {
  const text = exportBlockersText([
    {code: 'CONTINUITY_RETAKE_REQUIRED', message: 'shot02 → shot03 已要求重拍，完成前不能交付', remediation: '完成人工复核或切换为非 strict 策略'},
    {code: 'CONTINUITY_REVIEW_PENDING', message: 'shot07 → shot08 存在未处理连续性风险', remediation: '完成人工复核'},
    'MEDIA_PARENT_MISSING',
  ]);
  assert.equal(text, 'shot02 → shot03 已要求重拍，完成前不能交付；完成人工复核或切换为非 strict 策略；shot07 → shot08 存在未处理连续性风险；完成人工复核；MEDIA_PARENT_MISSING');
  assert.doesNotMatch(text, /\[object Object\]/);
});