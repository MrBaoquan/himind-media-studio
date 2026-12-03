import assert from 'node:assert/strict';
import test from 'node:test';
import {atelierCanvasImageAction} from '../src/utils/atelier-canvas-image-action.ts';

test('pending image exposes an enabled save-only retry even without a prompt', () => {
  assert.deepEqual(atelierCanvasImageAction({
    pending: true, busy: false, dirty: false, hasPrompt: false, hasImage: false,
  }), {
    label: '重试保存',
    ariaLabel: '重试保存图片',
    disabled: false,
    title: '保存已生成的图片，不会再次请求服务',
  });
});

test('dirty or busy canvas state disables retry while preserving its action label', () => {
  const dirty = atelierCanvasImageAction({
    pending: true, busy: false, dirty: true, hasPrompt: false, hasImage: false,
  });
  assert.equal(dirty.label, '重试保存');
  assert.equal(dirty.disabled, true);
  assert.equal(dirty.title, '先保存本节');

  const busy = atelierCanvasImageAction({
    pending: true, busy: true, dirty: false, hasPrompt: false, hasImage: false,
  });
  assert.equal(busy.label, '处理中');
  assert.equal(busy.disabled, true);
  assert.equal(busy.title, '当前操作完成后可继续');
  assert.equal(busy.ariaLabel, '重试保存图片');
});

test('generation labels and prompt gating remain distinct from pending retries', () => {
  const missingPrompt = atelierCanvasImageAction({
    pending: false, busy: false, dirty: false, hasPrompt: false, hasImage: false,
  });
  assert.equal(missingPrompt.label, '生成图片');
  assert.equal(missingPrompt.disabled, true);
  assert.equal(missingPrompt.title, '先填写画面描述');

  const newVersion = atelierCanvasImageAction({
    pending: false, busy: false, dirty: false, hasPrompt: true, hasImage: true,
  });
  assert.equal(newVersion.label, '生成新版本');
  assert.equal(newVersion.disabled, false);
  assert.equal(newVersion.title, '确认后生成新的图片版本');
});
