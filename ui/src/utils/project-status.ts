import type {Artifact, Job} from '../types';

const TERMINAL_JOB_STATES = new Set(['completed', 'succeeded', 'success', 'complete', 'done', 'failed', 'error', 'cancelled', 'canceled']);

export type QaTone = 'ok' | 'warn' | 'err' | 'idle';

/** Legacy artifact links share the jobs collection but contain no execution record. */
export function taskRecords(jobs: Job[] = []): Job[] {
  return jobs.filter((job) => Boolean(job.job_id?.trim() || job.stage?.trim() || job.status?.trim()));
}

export function isActiveProductionJob(job: Job): boolean {
  const status = job.status?.trim().toLowerCase();
  return Boolean(status) && !TERMINAL_JOB_STATES.has(status);
}

export function activeProductionJob(jobs: Job[] = []): Job | null {
  return jobs.find(isActiveProductionJob) ?? null;
}

/** A previously selected project must never supply facts for a different creative. */
export function scopedCreativeProject<T extends {project: {id: string}}>(detail: T | null, creativeId: string | null, selection: {id: string; projectId?: string} | null): T | null {
  return creativeId && selection?.id === creativeId && selection.projectId && detail?.project.id === selection.projectId ? detail : null;
}

type ArtifactKind = Pick<Artifact, 'kind' | 'role' | 'renderer'>;

export function isSourceArtifact(artifact: ArtifactKind): boolean {
  return artifact.role === 'source' || artifact.renderer?.toLowerCase().startsWith('source') === true;
}

export function isDeliveryArtifact(artifact: ArtifactKind): boolean {
  return artifact.kind.startsWith('video/') && !isSourceArtifact(artifact);
}

export function videoArtifacts<T extends ArtifactKind & {created_at?: string} = Artifact>(artifacts: T[] = []): T[] {
  return [...artifacts]
    .filter(isDeliveryArtifact)
    .sort((left, right) => (right.created_at || '').localeCompare(left.created_at || ''));
}

export function qaStatusView(artifacts: Artifact[] = []): {label: string; tone: QaTone} {
  const latest = videoArtifacts(artifacts)[0];
  if (!latest) return {label: '待生成', tone: 'idle'};
  if (!latest.quality_status) return {label: '未检查', tone: 'warn'};
  switch (latest.quality_status) {
    case 'passed': return {label: '通过', tone: 'ok'};
    case 'warning': return {label: '通过（有提醒）', tone: 'warn'};
    case 'failed': return {label: '未通过', tone: 'err'};
    case 'error': return {label: '检查未完成', tone: 'warn'};
    case 'preflight': return {label: '仅文件预检', tone: 'warn'};
    case 'sampled': return {label: '已抽查', tone: 'warn'};
    default: return {label: '处理中', tone: 'warn'};
  }
}

export function completedStageCount(stageDone: Record<string, boolean>): number {
  return Object.values(stageDone).filter(Boolean).length;
}
export function scopedDurationAudit<T extends {project_id?: string}>(audit: T | null, projectId?: string): T | null {
  if (!audit || !projectId || audit.project_id !== projectId) return null;
  return audit;
}
