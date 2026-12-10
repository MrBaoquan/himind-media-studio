export const COPILOT_STAGES = ['brief', 'plan', 'board', 'cut', 'review', 'deliver'] as const;
export type CopilotStage = typeof COPILOT_STAGES[number];

export function copilotStageLabel(stage: CopilotStage): string {
  return {brief: '需求', plan: '创意', board: '分镜', cut: '剪辑', review: '审片', deliver: '导出'}[stage];
}

export type CopilotSelection =
  | {kind: 'none'}
  | {kind: 'shot'; id: string; label: string; revision?: number}
  | {kind: 'scene'; id: string; label: string}
  | {kind: 'asset'; id: string; label: string; revision?: string}
  | {kind: 'artifact'; id: string; label: string; revision?: string}
  | {kind: 'timeline_clip'; id: string; label: string; revision?: number}
  | {kind: 'timeline_range'; id: string; label: string; start: number; end: number; revision?: number};

export type CopilotContextSnapshot = {
  schema: 'himind.media-workbench.copilot-context.v1';
  creative: {id: string; revision: number; title: string; goal?: string};
  project?: {id: string; revision: number; name: string};
  timeline?: {revision: number; savedHash?: string; hasClips: boolean};
  stage: CopilotStage;
  selection: CopilotSelection;
};

export type CopilotTarget = {
  kind: 'media-workbench.copilot';
  id: string;
  version: string;
};

export type CopilotPinnedTarget = {
  target: CopilotTarget;
  label: string;
  pinnedAt: string;
};

export type CopilotContextTransition =
  | {kind: 'same'; target: CopilotTarget}
  | {kind: 'session_switch'; fromCreativeId: string; toCreativeId: string; target: CopilotTarget}
  | {kind: 'changed'; previousTarget: CopilotTarget; nextTarget: CopilotTarget}
  | {kind: 'pinned'; pinnedTarget: CopilotPinnedTarget; nextTarget: CopilotTarget}
  | {kind: 'blocked'; reason: string};

export type CopilotContextChoice = 'use_current' | 'pin_previous' | 'keep_pinned' | 'clear_pin';

export type CopilotContextSelector = {
  v: 1;
  stage: CopilotStage;
  projectId?: string;
  selection: {
    kind: CopilotSelection['kind'];
    id?: string;
    revision?: string | number;
    start?: number;
    end?: number;
  };
};

export function stableSerialize(value: unknown): string {
  if (value === null || typeof value !== 'object') return JSON.stringify(value);
  if (Array.isArray(value)) return `[${value.map(stableSerialize).join(',')}]`;
  const record = value as Record<string, unknown>;
  return `{${Object.keys(record).sort().map((key) => `${JSON.stringify(key)}:${stableSerialize(record[key])}`).join(',')}}`;
}

export function fnv1a64(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let hash = 0xcbf29ce484222325n;
  for (const byte of bytes) {
    hash ^= BigInt(byte);
    hash = BigInt.asUintN(64, hash * 0x100000001b3n);
  }
  return hash.toString(16).padStart(16, '0');
}

function base64UrlEncode(value: string): string {
  const bytes = new TextEncoder().encode(value);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

function base64UrlDecode(value: string): string {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - value.length % 4) % 4);
  const binary = atob(padded);
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}

function selectionIdentity(selection: CopilotSelection): Record<string, unknown> {
  if (selection.kind === 'none') return {kind: 'none'};
  if (selection.kind === 'timeline_range') {
    return {kind: selection.kind, id: selection.id, revision: selection.revision ?? 0, start: selection.start, end: selection.end};
  }
  return {kind: selection.kind, id: selection.id, revision: 'revision' in selection ? selection.revision ?? '' : ''};
}

export function copilotContextSelector(context: CopilotContextSnapshot): CopilotContextSelector {
  const selection = selectionIdentity(context.selection);
  return {
    v: 1,
    stage: context.stage,
    ...(context.project?.id ? {projectId: context.project.id} : {}),
    selection: {
      kind: context.selection.kind,
      ...(typeof selection.id === 'string' ? {id: selection.id} : {}),
      ...('revision' in selection ? {revision: selection.revision as string | number} : {}),
      ...('start' in selection ? {start: selection.start as number} : {}),
      ...('end' in selection ? {end: selection.end as number} : {}),
    },
  };
}

export function copilotTargetID(context: CopilotContextSnapshot): string {
  return `${context.creative.id}~${base64UrlEncode(JSON.stringify(copilotContextSelector(context)))}`;
}

export function decodeCopilotTargetID(id: string): {creativeId: string; selector: CopilotContextSelector} | undefined {
  const separator = id.lastIndexOf('~');
  if (separator <= 0 || separator >= id.length - 1) return undefined;
  const creativeId = id.slice(0, separator);
  if (!/^[a-z0-9][a-z0-9_-]{1,63}$/.test(creativeId)) return undefined;
  try {
    const parsed = JSON.parse(base64UrlDecode(id.slice(separator + 1))) as CopilotContextSelector;
    const kinds = ['none', 'shot', 'scene', 'asset', 'artifact', 'timeline_clip', 'timeline_range'];
    if (parsed?.v !== 1 || !COPILOT_STAGES.includes(parsed.stage) || !kinds.includes(parsed.selection?.kind)) return undefined;
    return {creativeId, selector: parsed};
  } catch {
    return undefined;
  }
}

export function copilotCreativeIdFromTarget(target: CopilotTarget | null | undefined): string {
  if (!target || target.kind !== 'media-workbench.copilot') return '';
  return decodeCopilotTargetID(target.id)?.creativeId ?? '';
}

export function copilotContextFingerprint(context: CopilotContextSnapshot): string {
  return stableSerialize({
    schema: context.schema,
    creative: {id: context.creative.id, revision: context.creative.revision},
    project: context.project ? {id: context.project.id, revision: context.project.revision} : null,
    timeline: context.timeline ? {revision: context.timeline.revision, hasClips: context.timeline.hasClips} : null,
    stage: context.stage,
    selection: selectionIdentity(context.selection),
  });
}

export function copilotTargetVersion(context: CopilotContextSnapshot): string {
  const digest = fnv1a64(copilotContextFingerprint(context));
  return `r${context.creative.revision}:p${context.project?.revision ?? 0}:t${context.timeline?.revision ?? 0}:s${digest}`;
}

export function createCopilotTarget(context: CopilotContextSnapshot): CopilotTarget {
  return {kind: 'media-workbench.copilot', id: copilotTargetID(context), version: copilotTargetVersion(context)};
}

export function targetMatchesContext(target: CopilotTarget | null | undefined, context: CopilotContextSnapshot): boolean {
  if (!target || target.kind !== 'media-workbench.copilot' || target.id !== copilotTargetID(context)) return false;
  return target.version === copilotTargetVersion(context);
}

export function copilotSelectionLabel(selection: CopilotSelection): string {
  return selection.kind === 'none' ? '整条创作稿' : selection.label;
}
export function contextChangeSummary(previous: CopilotContextSnapshot, next: CopilotContextSnapshot): string {
  const changes: string[] = [];
  if (previous.stage !== next.stage) changes.push(`阶段 ${copilotStageLabel(previous.stage)} → ${copilotStageLabel(next.stage)}`);
  if (previous.creative.revision !== next.creative.revision) changes.push(`创作稿第 ${previous.creative.revision} 版 → 第 ${next.creative.revision} 版`);
  if (previous.creative.title !== next.creative.title) changes.push(`创作稿「${previous.creative.title}」→「${next.creative.title}」`);
  if (stableSerialize(selectionIdentity(previous.selection)) !== stableSerialize(selectionIdentity(next.selection))) {
    changes.push(`选区「${copilotSelectionLabel(previous.selection)}」→「${copilotSelectionLabel(next.selection)}」`);
  }
  if (previous.project?.id !== next.project?.id || previous.project?.revision !== next.project?.revision) {
    const before = previous.project ? `项目「${previous.project.name}」第 ${previous.project.revision} 版` : '无项目';
    const after = next.project ? `项目「${next.project.name}」第 ${next.project.revision} 版` : '无项目';
    changes.push(`${before} → ${after}`);
  }
  if (previous.timeline?.revision !== next.timeline?.revision || previous.timeline?.hasClips !== next.timeline?.hasClips) {
    const before = previous.timeline ? `时间线第 ${previous.timeline.revision} 版${previous.timeline.hasClips ? '' : '（空）'}` : '无时间线';
    const after = next.timeline ? `时间线第 ${next.timeline.revision} 版${next.timeline.hasClips ? '' : '（空）'}` : '无时间线';
    changes.push(`${before} → ${after}`);
  }
  return changes.join('；');
}

export function pinCopilotTarget(context: CopilotContextSnapshot, pinnedAt = new Date().toISOString()): CopilotPinnedTarget {
  return {
    target: createCopilotTarget(context),
    label: `${context.creative.title} · ${copilotStageLabel(context.stage)} · ${copilotSelectionLabel(context.selection)} · 创作稿第 ${context.creative.revision} 版${context.timeline ? ` · 时间线第 ${context.timeline.revision} 版` : ''}`,
    pinnedAt,
  };
}

export function contextTransition(
  previous: CopilotContextSnapshot,
  next: CopilotContextSnapshot,
  pinned?: CopilotPinnedTarget | null,
): CopilotContextTransition {
  if (!next.creative.id || !Number.isSafeInteger(next.creative.revision) || next.creative.revision < 1) {
    return {kind: 'blocked', reason: '创作稿上下文不可用，请重新选择创作稿。'};
  }
  if (previous.creative.id !== next.creative.id) {
    return {kind: 'session_switch', fromCreativeId: previous.creative.id, toCreativeId: next.creative.id, target: createCopilotTarget(next)};
  }
  const nextTarget = createCopilotTarget(next);
  if (pinned && !targetMatchesContext(pinned.target, next)) {
    return copilotCreativeIdFromTarget(pinned.target) === next.creative.id
      ? {kind: 'pinned', pinnedTarget: pinned, nextTarget}
      : {kind: 'blocked', reason: '固定目标属于其他创作稿，已阻止发送。'};
  }
  const previousTarget = createCopilotTarget(previous);
  if (previousTarget.version === nextTarget.version) return {kind: 'same', target: nextTarget};
  return {kind: 'changed', previousTarget, nextTarget};
}

export function contextChoice(
  transition: CopilotContextTransition,
  choice: CopilotContextChoice,
  previousContext?: CopilotContextSnapshot | null,
  pinnedAt?: string,
): {action: 'send_current' | 'send_pinned' | 'switch_session' | 'blocked' | 'clear_pin'; target?: CopilotTarget; pinned?: CopilotPinnedTarget; reason?: string} {
  if (transition.kind === 'blocked') return {action: 'blocked', reason: transition.reason};
  if (transition.kind === 'session_switch') {
    if (choice === 'pin_previous') return {action: 'blocked', reason: '不能跨创作稿固定目标。'};
    return {action: 'switch_session', target: transition.target};
  }
  if (transition.kind === 'same') return {action: 'send_current', target: transition.target};
  if (transition.kind === 'pinned') {
    if (choice === 'clear_pin' || choice === 'use_current') return {action: 'send_current', target: transition.nextTarget};
    return {action: 'send_pinned', target: transition.pinnedTarget.target};
  }
  if (choice === 'pin_previous' && previousContext) {
    return {action: 'send_pinned', pinned: pinCopilotTarget(previousContext, pinnedAt), target: transition.previousTarget};
  }
  return {action: 'send_current', target: transition.nextTarget};
}

export type CopilotPanelMode = 'docked' | 'drawer' | 'bottom';

export type CopilotLayoutDecision = {
  mode: CopilotPanelMode;
  open: boolean;
  reserveWidth: number;
  attention: boolean;
  reason: string;
};

export function resolveCopilotLayout(input: {
  viewportWidth: number;
  stage: CopilotStage;
  userOpen?: boolean;
  hasAttention?: boolean;
}): CopilotLayoutDecision {
  const mode: CopilotPanelMode = input.viewportWidth >= 1440 ? 'docked' : input.viewportWidth >= 1100 ? 'drawer' : 'bottom';
  const attention = input.hasAttention === true;
  const earlyStage = input.stage === 'brief' || input.stage === 'plan' || input.stage === 'board';
  const defaultOpen = mode === 'docked' && earlyStage;
  const open = input.userOpen ?? defaultOpen;
  const reserveWidth = open && mode === 'docked' ? 380 : 0;
  const reason = input.userOpen != null
    ? '用户显式控制面板开合'
    : defaultOpen
      ? '宽屏早期创作阶段默认停靠'
      : attention
        ? '存在待审阅卡片，仅提示入口'
        : '当前阶段保持画布可编辑，不默认展开';
  return {mode, open, reserveWidth, attention, reason};
}

export type CopilotTurnState =
  | 'queued' | 'running' | 'stopping' | 'completed' | 'failed' | 'canceled' | 'rejected'
  | 'unavailable' | 'indeterminate' | 'delivery_unknown' | 'outcome_unknown' | 'observation_timeout';

export type CopilotProposalStatus = 'ready' | 'reviewing' | 'stale' | 'accepted' | 'dismissed' | 'failed';
export type CopilotActionPlanStatus = 'draft' | 'pending_confirmation' | 'applied' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'undone' | 'stale';
export type CopilotJobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'unknown';

export type CopilotProposalCard = {
  kind: 'proposal';
  proposalId: string;
  requestId: string;
  target: CopilotTarget;
  title: string;
  summary: string;
  status: CopilotProposalStatus;
  domainPlanId?: string;
  warnings?: string[];
  disposition?: string;
};

export type CopilotActionInvocation = {
  effectKey: string;
  capabilityId: string;
  approvalRequired: boolean;
  cost?: {amount: number; currency: string; basis?: string};
  status: 'pending' | 'running' | 'succeeded' | 'failed' | 'canceled';
};

export type CopilotActionPlanCard = {
  kind: 'action_plan';
  planId: string;
  requestId: string;
  target: CopilotTarget;
  intent: string;
  status: CopilotActionPlanStatus;
  mutations: number;
  invocations: CopilotActionInvocation[];
  blockers: string[];
  confirmationToken?: string;
};

export type CopilotJobCard = {
  kind: 'job';
  jobId: string;
  requestId: string;
  planId?: string;
  target: CopilotTarget;
  status: CopilotJobStatus;
  progress?: number;
  error?: string;
  lastCheckedAt?: string;
};

export type CopilotRestoredTurn = {
  requestId: string;
  sequence: number;
  state: CopilotTurnState | string;
  message?: string;
  target?: CopilotTarget;
  reply?: string;
  proposal?: CopilotProposalCard;
  actionPlan?: CopilotActionPlanCard;
  job?: CopilotJobCard;
};

export type CopilotMessageState = {
  requestId: string;
  sequence: number;
  state: string;
  message?: string;
  target?: CopilotTarget;
  reply?: string;
  proposal?: CopilotProposalCard;
  actionPlan?: CopilotActionPlanCard;
  job?: CopilotJobCard;
};

const TERMINAL_TURNS = new Set(['completed', 'failed', 'canceled', 'rejected', 'unavailable', 'indeterminate', 'delivery_unknown', 'outcome_unknown', 'observation_timeout']);

export function isTerminalCopilotTurn(state: string): boolean {
  return TERMINAL_TURNS.has(state);
}

export function proposalNextStatus(current: CopilotProposalStatus, event: 'review' | 'stage' | 'invalidate' | 'accept' | 'dismiss' | 'fail'): CopilotProposalStatus {
  if (event === 'invalidate') return current === 'accepted' || current === 'dismissed' ? current : 'stale';
  if (event === 'review') return current === 'ready' || current === 'stale' ? 'reviewing' : current;
  if (event === 'stage') return current === 'reviewing' ? 'reviewing' : current;
  if (event === 'accept') return current === 'reviewing' ? 'accepted' : current;
  if (event === 'dismiss') return current === 'accepted' ? current : 'dismissed';
  if (event === 'fail') return current === 'reviewing' ? 'failed' : current;
  return current;
}

export type ActionPlanDecision = {allowed: boolean; reason?: string};

export function actionPlanDecision(card: CopilotActionPlanCard, action: 'review' | 'apply' | 'execute' | 'retry' | 'cancel' | 'undo', confirmed = false): ActionPlanDecision {
  if (card.blockers.length > 0 && action !== 'review' && action !== 'cancel') return {allowed: false, reason: '计划存在阻断项，先处理后再继续。'};
  if (action === 'review') return {allowed: true};
  if (action === 'apply') return card.status === 'draft' ? {allowed: true} : {allowed: false, reason: '只有草稿计划可以应用。'};
  if (action === 'execute') {
    if (card.status !== 'pending_confirmation') return {allowed: false, reason: '计划尚未进入待确认状态。'};
    if (!confirmed) return {allowed: false, reason: '需要用户显式确认。'};
    const needsConfirmation = card.invocations.some((item) => item.approvalRequired || (item.cost?.amount ?? 0) > 0);
    if (needsConfirmation && !card.confirmationToken) return {allowed: false, reason: '费用或审批尚未生成有效确认令牌。'};
    return {allowed: true};
  }
  if (action === 'retry') return card.status === 'failed' ? {allowed: true} : {allowed: false, reason: '只有失败计划可以重试。'};
  if (action === 'cancel') return card.status === 'running' || card.status === 'pending_confirmation' ? {allowed: true} : {allowed: false, reason: '当前计划没有可取消任务。'};
  if (action === 'undo') return card.status === 'applied' || card.status === 'succeeded' ? {allowed: true} : {allowed: false, reason: '当前计划没有可撤销的应用版本。'};
  return {allowed: false, reason: '不支持的操作。'};
}

const JOB_RANK: Record<CopilotJobStatus, number> = {queued: 1, running: 2, failed: 3, canceled: 3, succeeded: 4, unknown: 0};

export function mergeJobStatus(local: CopilotJobCard | undefined, remote: Partial<CopilotJobCard>): CopilotJobCard | undefined {
  if (!local) return undefined;
  const remoteStatus = remote.status;
  if (!remoteStatus) return local;
  if (remoteStatus === 'unknown' && JOB_RANK[local.status] > 0) return {...local, lastCheckedAt: remote.lastCheckedAt ?? local.lastCheckedAt};
  if (JOB_RANK[remoteStatus] < JOB_RANK[local.status] && JOB_RANK[local.status] >= 3) return local;
  return {...local, ...remote, status: remoteStatus};
}

function mergeTurn(existing: CopilotMessageState | undefined, incoming: CopilotRestoredTurn): CopilotMessageState {
  if (!existing) return {...incoming};
  const existingTerminal = isTerminalCopilotTurn(existing.state);
  const incomingTerminal = isTerminalCopilotTurn(incoming.state);
  const state = existingTerminal ? (incoming.state === 'completed' ? 'completed' : existing.state) : incoming.state;
  const base: CopilotMessageState = {...existing, ...incoming, state};
  base.proposal = incoming.proposal ? {...existing.proposal, ...incoming.proposal} : existing.proposal;
  base.actionPlan = incoming.actionPlan ? {...existing.actionPlan, ...incoming.actionPlan} : existing.actionPlan;
  base.job = incoming.job ? mergeJobStatus(existing.job, incoming.job) : existing.job;
  return base;
}

export function mergeRestoredTurns(existing: CopilotMessageState[], incoming: CopilotRestoredTurn[]): CopilotMessageState[] {
  const merged = new Map<string, CopilotMessageState>();
  for (const turn of existing) merged.set(turn.requestId, turn);
  for (const turn of incoming) merged.set(turn.requestId, mergeTurn(merged.get(turn.requestId), turn));
  return [...merged.values()].sort((left, right) => left.sequence - right.sequence || left.requestId.localeCompare(right.requestId));
}

export function copilotSessionKey(workspace: string, creativeId: string): string {
  const root = workspace.replace(/\\/g, '/').toLowerCase();
  return `himind.creative-copilot.session:${root}:${creativeId}`;
}

export function normalizeConversationId(value: unknown): string | undefined {
  const id = typeof value === 'string' ? value.trim().toLowerCase() : '';
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(id) ? id : undefined;
}
