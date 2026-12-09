import assert from 'node:assert/strict';
import test from 'node:test';
import {creativeConversationMessage, styleReferenceText} from '../src/features/style-conversation.ts';

const reference = {
  id: 'blueprint',
  name: '工程蓝图',
  effect: '用深蓝网格衬托浅色线稿。',
  inputs: ['构件线稿', '尺度'],
  source: {commit: 'source-revision', url: 'https://example.test/blueprint'},
  local: {
    asset: {pack_id: 'media-workbench-opuscar', id: 'opuscar-blueprint', version: '1.0.0', content_sha256: 'a'.repeat(64)},
    use: '内置事件时间线，竖屏 9:16',
  },
};

test('style reaches the existing conversation with the exact asset, scope and picture rules', () => {
  const text = creativeConversationMessage('  讲清结构变化。 ', reference, {id: 'shot-2', label: '镜头 2 · 结构变化'});
  assert.match(text, /^讲清结构变化。\n\n/);
  assert.match(text, /镜头 ID：shot-2/);
  assert.match(text, /media-workbench-opuscar\/opuscar-blueprint@1\.0\.0/);
  assert.match(text, new RegExp('a'.repeat(64)));
  assert.match(text, /深蓝网格/);
  assert.match(text, /构件线稿、尺度/);
  assert.match(text, /内置事件时间线/);
  assert.match(text, /source-revision/);
});

test('reference-only selection explains its scope and removed styles leave the draft untouched', () => {
  const referenceOnly = {...reference, local: undefined};
  const text = creativeConversationMessage('', referenceOnly);
  assert.match(text, /请把这个风格和适用范围写入创作目标/);
  assert.match(text, /使用范围：全片/);
  assert.match(text, /没有对应的本地可执行资产/);
  assert.doesNotMatch(text, /本地资产：/);
  assert.match(styleReferenceText(referenceOnly), /画面规则：/);
  assert.equal(creativeConversationMessage('  原来的要求。  '), '原来的要求。');
  assert.equal(creativeConversationMessage('  '), '');
});
