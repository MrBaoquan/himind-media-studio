import assert from 'node:assert/strict';
import test from 'node:test';
import {
  actionPlanDecision,
  contextChangeSummary,
  contextChoice,
  contextTransition,
  copilotContextFingerprint,
  copilotCreativeIdFromTarget,
  copilotSelectionLabel,
  copilotTargetID,
  copilotSessionKey,
  copilotTargetVersion,
  createCopilotTarget,
  decodeCopilotTargetID,
  isTerminalCopilotTurn,
  mergeJobStatus,
  mergeRestoredTurns,
  normalizeConversationId,
  pinCopilotTarget,
  proposalNextStatus,
  resolveCopilotLayout,
  stableSerialize,
  targetMatchesContext,
} from '../src/features/creative-copilot/model.ts';

const target = {kind: 'media-workbench.copilot', id: 'creative-1', version: 'v1'};

function context(overrides = {}) {
  return {
    schema: 'himind.media-workbench.copilot-context.v1',
    creative: {id: 'creative-1', revision: 4, title: '雨夜街头', goal: '讲一个人物选择'},
    project: {id: 'project-1', revision: 7, name: '第一条成片'},
    timeline: {revision: 11, savedHash: 'hash-a', hasClips: true},
    stage: 'board',
    selection: {kind: 'shot', id: 'shot-3', label: '镜头 3 · 转场', revision: 2},
    ...overrides,
  };
}

test('target version is stable for authoritative context and ignores display-only labels', () => {
  const first = context();
  const second = context({creative: {...first.creative, title: '标题变了但 revision 未变'}, selection: {...first.selection, label: '显示标签变了'}});
  assert.equal(copilotContextFingerprint(first), copilotContextFingerprint(second));
  assert.equal(copilotTargetVersion(first), copilotTargetVersion(second));
  const builtTarget = createCopilotTarget(first);
  assert.match(builtTarget.id, /^creative-1~[A-Za-z0-9_-]+$/);
  assert.equal(copilotCreativeIdFromTarget(builtTarget), 'creative-1');
  const decoded = decodeCopilotTargetID(builtTarget.id);
  assert.equal(decoded.creativeId, 'creative-1');
  assert.equal(decoded.selector.stage, 'board');
  assert.equal(decoded.selector.selection.kind, 'shot');
  assert.equal(decoded.selector.selection.id, 'shot-3');
  assert.equal(copilotTargetID(second), copilotTargetID(first));
  assert.match(createCopilotTarget(first).version, /^r4:p7:t11:s[0-9a-f]{16}$/);
  assert.equal(targetMatchesContext(createCopilotTarget(first), second), true);
});

test('stage, project, timeline and selection changes all produce a new context version', () => {
  const base = context();
  const variants = [
    context({stage: 'cut'}),
    context({project: {id: 'project-1', revision: 8, name: '第一条成片'}}),
    context({timeline: {revision: 12, savedHash: 'hash-b', hasClips: true}}),
    context({selection: {kind: 'timeline_clip', id: 'clip-9', label: '片段 9', revision: 3}}),
  ];
  const versions = new Set([copilotTargetVersion(base), ...variants.map(copilotTargetVersion)]);
  assert.equal(versions.size, 5);
  assert.equal(copilotSelectionLabel(base.selection), '镜头 3 · 转场');
  assert.equal(copilotSelectionLabel({kind: 'none'}), '整条创作稿');
});

test('context change copy names the authoritative fields that changed', () => {
  const base = context();
  const next = context({
    stage: 'cut',
    creative: {...base.creative, revision: 5},
    project: {...base.project, revision: 8},
    timeline: {...base.timeline, revision: 12},
    selection: {kind: 'timeline_clip', id: 'clip-9', label: '片段 9', revision: 3},
  });
  const summary = contextChangeSummary(base, next);
  assert.match(summary, /阶段 分镜 → 剪辑/);
  assert.match(summary, /创作稿第 4 版 → 第 5 版/);
  assert.match(summary, /选区「镜头 3 · 转场」→「片段 9」/);
  assert.match(summary, /项目「第一条成片」第 7 版 → 项目「第一条成片」第 8 版/);
  assert.match(summary, /时间线第 11 版 → 时间线第 12 版/);
  assert.equal(contextChangeSummary(base, base), '');
});

test('context transition distinguishes same, changed, pinned, creative switch and blocked states', () => {
  const previous = context();
  const currentTarget = createCopilotTarget(previous);
  assert.equal(contextTransition(previous, previous).kind, 'same');

  const changed = contextTransition(previous, context({stage: 'cut'}));
  assert.equal(changed.kind, 'changed');

  const pinned = pinCopilotTarget(previous, '2026-12-09T00:00:00.000Z');
  const pinnedTransition = contextTransition(previous, context({selection: {kind: 'scene', id: 'scene-2', label: '场景 2'}}), pinned);
  assert.equal(pinnedTransition.kind, 'pinned');
  const keepPinned = contextChoice(pinnedTransition, 'keep_pinned');
  assert.equal(keepPinned.action, 'send_pinned');
  assert.deepEqual(keepPinned.target, currentTarget);
  assert.equal(contextChoice(pinnedTransition, 'use_current').action, 'send_current');

  const switched = contextTransition(previous, context({creative: {id: 'creative-2', revision: 1, title: '另一稿'}}));
  assert.equal(switched.kind, 'session_switch');
  assert.equal(contextChoice(switched, 'pin_previous').action, 'blocked');

  const invalid = contextTransition(previous, context({creative: {id: '', revision: 0, title: ''}}));
  assert.equal(invalid.kind, 'blocked');
});

test('pin previous freezes the old target while current context stays visible', () => {
  const previous = context();
  const next = context({stage: 'cut'});
  const transition = contextTransition(previous, next);
  const choice = contextChoice(transition, 'pin_previous', previous, '2026-12-09T01:02:03.000Z');
  assert.equal(choice.action, 'send_pinned');
  assert.equal(choice.target.version, copilotTargetVersion(previous));
  assert.equal(choice.pinned.pinnedAt, '2026-12-09T01:02:03.000Z');
});

test('restore merges by request and preserves terminal or accepted local state', () => {
  const existing = [{
    requestId: 'request-1', sequence: 1, state: 'completed', message: '旧请求', target,
    proposal: {kind: 'proposal', proposalId: 'p1', requestId: 'request-1', target, title: '提案', summary: '摘要', status: 'accepted'},
    job: {kind: 'job', jobId: 'job-1', requestId: 'request-1', target, status: 'succeeded'},
  }];
  const restored = [
    {requestId: 'request-1', sequence: 1, state: 'running', message: '旧请求', target, reply: '不应回退'},
    {requestId: 'request-2', sequence: 2, state: 'queued', message: '新请求', target},
    {requestId: 'request-1', sequence: 1, state: 'delivery_unknown', target,
      job: {kind: 'job', jobId: 'job-1', requestId: 'request-1', target, status: 'unknown'}},
  ];
  const merged = mergeRestoredTurns(existing, restored);
  assert.deepEqual(merged.map((item) => item.requestId), ['request-1', 'request-2']);
  assert.equal(merged[0].state, 'completed');
  assert.equal(merged[0].proposal.status, 'accepted');
  assert.equal(merged[0].job.status, 'succeeded');
  assert.equal(merged[1].state, 'queued');
  assert.equal(isTerminalCopilotTurn('delivery_unknown'), true);
  assert.equal(isTerminalCopilotTurn('running'), false);
});

test('job status projection does not let unknown or stale progress erase durable success', () => {
  const local = {kind: 'job', jobId: 'job-1', requestId: 'request-1', target, status: 'succeeded', progress: 100};
  assert.equal(mergeJobStatus(local, {status: 'unknown'}).status, 'succeeded');
  assert.equal(mergeJobStatus(local, {status: 'running', progress: 40}).status, 'succeeded');
  assert.equal(mergeJobStatus(local, {status: 'failed', error: 'late failure'}).status, 'succeeded');
});

test('proposal and action plan gates keep human review and paid execution explicit', () => {
  assert.equal(proposalNextStatus('ready', 'review'), 'reviewing');
  assert.equal(proposalNextStatus('reviewing', 'accept'), 'accepted');
  assert.equal(proposalNextStatus('ready', 'invalidate'), 'stale');
  assert.equal(proposalNextStatus('accepted', 'invalidate'), 'accepted');

  const card = {
    kind: 'action_plan', planId: 'plan-1', requestId: 'request-1', target, intent: '生成镜头', status: 'pending_confirmation',
    mutations: 2, blockers: [], confirmationToken: '', invocations: [{effectKey: 'shot-1', capabilityId: 'media.video.generate', approvalRequired: true, cost: {amount: 1, currency: 'CNY'}, status: 'pending'}],
  };
  assert.equal(actionPlanDecision(card, 'execute', false).allowed, false);
  assert.equal(actionPlanDecision(card, 'execute', true).allowed, false);
  assert.equal(actionPlanDecision({...card, confirmationToken: 'confirm-1'}, 'execute', true).allowed, true);
  assert.equal(actionPlanDecision({...card, status: 'applied'}, 'undo').allowed, true);
  assert.equal(actionPlanDecision({...card, status: 'running', blockers: ['bad target']}, 'cancel').allowed, true);
});

test('responsive layout keeps timeline canvas available and requires attention without auto-opening late stages', () => {
  assert.deepEqual(resolveCopilotLayout({viewportWidth: 1600, stage: 'board'}), {mode: 'docked', open: true, reserveWidth: 380, attention: false, reason: '宽屏早期创作阶段默认停靠'});
  assert.equal(resolveCopilotLayout({viewportWidth: 1600, stage: 'cut'}).open, false);
  assert.equal(resolveCopilotLayout({viewportWidth: 1600, stage: 'cut'}).reserveWidth, 0);
  assert.equal(resolveCopilotLayout({viewportWidth: 1600, stage: 'cut', hasAttention: true}).open, false);
  assert.equal(resolveCopilotLayout({viewportWidth: 1280, stage: 'brief'}).mode, 'drawer');
  assert.equal(resolveCopilotLayout({viewportWidth: 900, stage: 'review'}).mode, 'bottom');
  assert.equal(resolveCopilotLayout({viewportWidth: 1280, stage: 'brief', userOpen: true}).reserveWidth, 0);
});

test('session and utility helpers normalize stable keys and values', () => {
  assert.equal(stableSerialize({b: 2, a: 1}), '{"a":1,"b":2}');
  assert.equal(copilotSessionKey('C:\\Work\\Demo', 'creative-1'), 'himind.creative-copilot.session:c:/work/demo:creative-1');
  assert.equal(normalizeConversationId('12345678-1234-1234-1234-123456789abc'), '12345678-1234-1234-1234-123456789abc');
  assert.equal(normalizeConversationId('not-a-uuid'), undefined);
});
