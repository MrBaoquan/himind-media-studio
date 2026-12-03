export type RunRecoveryTone = 'info' | 'warn' | 'error' | 'ok';

export type RunRecoverySummary = {
  tone: RunRecoveryTone;
  eyebrow: string;
  title: string;
  detail: string;
  actionLabel: string;
  actionKind: 'none' | 'feedback' | 'external' | 'inspect';
  showFeedback: boolean;
};

type RecordValue = Record<string, unknown>;

function record(value: unknown): RecordValue {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as RecordValue : {};
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

export function projectRunRecoveryState(input: {
  run?: unknown;
  blockers?: unknown;
  recovery?: unknown;
  interactionRequest?: unknown;
}): RunRecoverySummary {
  const run = record(input.run);
  const recovery = record(input.recovery);
  const request = record(input.interactionRequest);
  const blockers = Array.isArray(input.blockers) ? input.blockers.map(record) : [];
  const status = text(run.status).toLowerCase();
  const firstBlocker = blockers.find((item) => text(item.message)) || {};
  const blockerMessage = text(firstBlocker.message);
  const blockerCode = text(firstBlocker.code);
  const requestTitle = text(request.title);
  const requestDescription = text(request.description);
  const recoveryReason = text(recovery.reason);
  const recoveryAvailable = recovery.available === true;
  const waiting = status === 'waiting' || (request.available === true && !recoveryAvailable);
  const failedStatus = status === 'failed' || status === 'canceled';

  if (recoveryAvailable) {
    return {
      tone: 'warn',
      eyebrow: '需要补充信息',
      title: requestTitle || '工作流已暂停，等待你的反馈',
      detail: requestDescription || recoveryReason || '补充下一步需要的信息后，可以继续当前运行。',
      actionLabel: '提交反馈并继续',
      actionKind: 'feedback',
      showFeedback: true,
    };
  }
  if (waiting) {
    return {
      tone: 'info',
      eyebrow: '等待处理',
      title: requestTitle || '工作流等待人工处理',
      detail: requestDescription || recoveryReason || '请在 Agent 中确认该步骤，完成后刷新运行记录。',
      actionLabel: '去 Agent 处理',
      actionKind: 'external',
      showFeedback: false,
    };
  }
  if (status === 'succeeded') {
    return {
      tone: blockerMessage ? 'warn' : 'ok',
      eyebrow: '运行已完成',
      title: '运行已完成',
      detail: blockerMessage ? `运行已完成；关联检查：${blockerMessage}` : '核对候选、QA、审批与 ProductionRecord 后，再决定下一步。',
      actionLabel: '检查结果',
      actionKind: 'inspect',
      showFeedback: false,
    };
  }
  if (failedStatus || blockerMessage) {
    return {
      tone: failedStatus ? 'error' : 'warn',
      eyebrow: failedStatus ? '运行未完成' : '运行受阻',
      title: failedStatus ? '当前运行失败或已取消' : '当前运行有阻塞项',
      detail: blockerMessage || recoveryReason || '查看失败步骤，修正后从 Agent 重新运行。',
      actionLabel: '查看并重试',
      actionKind: 'inspect',
      showFeedback: false,
    };
  }
  return {
    tone: 'info',
    eyebrow: '运行中',
    title: '工作流正在推进',
    detail: blockerCode ? `最近阻塞：${blockerCode}` : '可以刷新运行记录查看最新步骤。',
    actionLabel: '刷新记录',
    actionKind: 'none',
    showFeedback: false,
  };
}
