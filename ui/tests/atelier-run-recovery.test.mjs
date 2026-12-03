import test from 'node:test';
import assert from 'node:assert/strict';
import {projectRunRecoveryState} from '../src/utils/atelier-run-recovery.ts';

test('feedback recovery is prioritized over a generic blocker', () => {
  const state = projectRunRecoveryState({
    run: {status: 'waiting'},
    blockers: [{code: 'NEED_INPUT', message: '需要确认人物身份'}],
    recovery: {available: true, reason: '输入反馈后可继续'},
    interactionRequest: {available: true, title: '需要补充人物设定', description: '请说明角色外观'},
  });
  assert.equal(state.showFeedback, true);
  assert.equal(state.actionKind, 'feedback');
  assert.equal(state.title, '需要补充人物设定');
  assert.equal(state.detail, '请说明角色外观');
});

test('a waiting run points to Agent without exposing unsupported feedback', () => {
  const state = projectRunRecoveryState({
    run: {status: 'waiting'},
    interactionRequest: {available: true, title: '等待审片', description: '请在运行环境确认'},
  });
  assert.equal(state.actionKind, 'external');
  assert.equal(state.showFeedback, false);
  assert.equal(state.eyebrow, '等待处理');
});

test('failed and canceled runs remain failures even with blocker detail', () => {
  for (const status of ['failed', 'canceled']) {
    const state = projectRunRecoveryState({run: {status}, blockers: [{code: 'PROVIDER_ERROR', message: '生成服务不可用'}]});
    assert.equal(state.tone, 'error');
    assert.equal(state.detail, '生成服务不可用');
    assert.equal(state.actionKind, 'inspect');
  }
});

test('blocked projection without a failed run stays a warning', () => {
  const state = projectRunRecoveryState({run: {status: 'running'}, blockers: [{code: 'CREATIVE_CHANGED', message: '创作稿版本已变化'}]});
  assert.equal(state.tone, 'warn');
  assert.equal(state.eyebrow, '运行受阻');
  assert.equal(state.detail, '创作稿版本已变化');
});

test('succeeded and running states stay semantically distinct', () => {
  assert.equal(projectRunRecoveryState({run: {status: 'succeeded'}}).tone, 'ok');
  assert.equal(projectRunRecoveryState({run: {status: 'running'}}).actionKind, 'none');
});

test('a succeeded run is completion, not an active blocker', () => {
  const state = projectRunRecoveryState({
    run: {status: 'succeeded'},
    blockers: [{code: 'CREATIVE_CHANGED', message: '当前创作稿版本与运行输入版本不一致'}],
  });
  assert.equal(state.tone, 'warn');
  assert.equal(state.eyebrow, '运行已完成');
  assert.equal(state.actionKind, 'inspect');
  assert.match(state.detail, /关联检查/);
});