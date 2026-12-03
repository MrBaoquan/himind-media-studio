import type {Artifact} from '../types';

export function candidateLabel(item: {title?: string; path: string; artifact_id: string; created_at?: string}): string {
  const file = item.path?.split(/[\\/]/).pop() || item.artifact_id;
  const date = item.created_at ? new Date(item.created_at) : null;
  const stamp = date && !Number.isNaN(date.getTime()) ? date.toLocaleString('zh-CN', {hour12: false}) : '时间未记录';
  return `${item.title || file} · ${stamp} · ${item.artifact_id.slice(-8)}`;
}

export function candidateRevisionState(item: Artifact | null, revision?: number): string {
  const bound = item?.lineage?.timeline_revision;
  if (!item) return '未选择成片';
  if (!bound) return '时间线版本未记录，需人工核对';
  if (!revision) return `来自时间线第 ${bound} 版`;
  return bound === revision ? `时间线第 ${bound} 版` : `来自时间线第 ${bound} 版；当前第 ${revision} 版，需重新审阅`;
}

export function candidateFeedbackPrefix(item: Artifact): string {
  return `【成片 ${item.artifact_id} · SHA ${item.sha256 || '未记录'} · 时间线 ${item.lineage?.timeline_revision || '未记录'} 版】`;
}
