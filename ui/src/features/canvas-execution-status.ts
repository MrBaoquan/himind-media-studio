export type CanvasExecutionStatus = 'pending' | 'queued' | 'running' | 'recovering' | 'succeeded' | 'failed' | 'canceled' | 'unknown';

export type CanvasExecutionEntry = {
  nodeId: string;
  title: string;
  status: CanvasExecutionStatus;
  progress: number;
  error: string;
  planId: string;
  effectKey: string;
  runId: string;
  taskId: string;
  capabilityId: string;
  cost: number;
  currency: string;
  approvalRequired: boolean;
};

const EXECUTION_STATUSES = new Set<CanvasExecutionStatus>(['pending', 'queued', 'running', 'recovering', 'succeeded', 'failed', 'canceled', 'unknown']);
const ACTIVE_STATUSES = new Set<CanvasExecutionStatus>(['queued', 'running', 'recovering']);
const RETRYABLE_STATUSES = new Set<CanvasExecutionStatus>(['failed', 'canceled']);

function record(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

function normalizedStatus(value: unknown): CanvasExecutionStatus {
  const status = text(value).toLowerCase() as CanvasExecutionStatus;
  return EXECUTION_STATUSES.has(status) ? status : 'unknown';
}

function normalizedProgress(value: unknown): number {
  const progress = Number(value);
  if (!Number.isFinite(progress)) return 0;
  return Math.max(0, Math.min(100, progress));
}

export function canvasExecutionEntry(nodeValue: unknown): CanvasExecutionEntry | null {
  const node = record(nodeValue);
  const metadata = record(node.metadata);
  const statusValue = text(metadata.execution_status);
  const expectedEffect = text(metadata.expected_effect_key);
  if (!statusValue && !expectedEffect) return null;
  return {
    nodeId: text(node.id),
    title: text(metadata.title) || text(node.title) || text(node.ref_id) || text(node.id),
    status: normalizedStatus(statusValue || 'pending'),
    progress: normalizedProgress(metadata.execution_progress),
    error: text(metadata.execution_error),
    planId: text(metadata.execution_plan_id),
    effectKey: text(metadata.execution_effect_key) || expectedEffect,
    runId: text(metadata.run_id),
    taskId: text(metadata.task_id),
    capabilityId: text(metadata.execution_capability_id),
    cost: Math.max(0, Number(metadata.execution_cost) || 0),
    currency: text(metadata.execution_currency) || 'CNY',
    approvalRequired: Boolean(metadata.execution_approval_required),
  };
}

export function canvasExecutionEntries(nodesValue: unknown): CanvasExecutionEntry[] {
  const nodes = Array.isArray(nodesValue) ? nodesValue : [];
  const entries = nodes.map(canvasExecutionEntry).filter((entry): entry is CanvasExecutionEntry => Boolean(entry));
  const nodeByID = new Map(nodes.map((value) => {
    const node = record(value);
    return [text(node.id), node] as const;
  }));
  const derivedBySource = new Map<string, CanvasExecutionEntry>();
  for (const nodeValue of nodes) {
    const node = record(nodeValue);
    const sourceNodeID = text(record(node.metadata).from_node_id);
    if (!sourceNodeID) continue;
    const entry = canvasExecutionEntry(node);
    if (!entry) continue;
    const source = record(nodeByID.get(sourceNodeID));
    const sourceMetadata = record(source.metadata);
    derivedBySource.set(sourceNodeID, {
      ...entry,
      nodeId: sourceNodeID,
      title: text(sourceMetadata.title) || text(source.title) || text(source.ref_id) || entry.title,
    });
  }
  return [...entries.filter((entry) => !derivedBySource.has(entry.nodeId)), ...derivedBySource.values()];
}

export function canvasExecutionStatusCopy(status: CanvasExecutionStatus): {label: string; tone: 'quiet' | 'info' | 'success' | 'warning' | 'error'} {
  switch (status) {
    case 'pending':
      return {label: '待执行', tone: 'quiet'};
    case 'queued':
      return {label: '排队中', tone: 'info'};
    case 'running':
      return {label: '执行中', tone: 'info'};
    case 'recovering':
      return {label: '恢复中', tone: 'warning'};
    case 'succeeded':
      return {label: '已完成', tone: 'success'};
    case 'failed':
      return {label: '失败', tone: 'error'};
    case 'canceled':
      return {label: '已取消', tone: 'warning'};
    default:
      return {label: '状态未知', tone: 'warning'};
  }
}

export function canvasExecutionActions(entryValue: unknown): {refresh: boolean; retry: boolean; cancel: boolean} {
  const entry = record(entryValue) as CanvasExecutionEntry;
  const status = normalizedStatus(entry.status);
  return {
    refresh: Boolean(entry.planId) && (ACTIVE_STATUSES.has(status) || status === 'failed' || status === 'unknown'),
    retry: Boolean(entry.planId && entry.effectKey) && RETRYABLE_STATUSES.has(status),
    cancel: (ACTIVE_STATUSES.has(status) || status === 'unknown') && Boolean(entry.taskId || entry.runId),
  };
}

export function isCanvasExecutionActive(entryValue: unknown): boolean {
  const entry = record(entryValue) as CanvasExecutionEntry;
  return ACTIVE_STATUSES.has(normalizedStatus(entry.status));
}
