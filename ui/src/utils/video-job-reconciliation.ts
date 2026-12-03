export type PersistedVideoJobState = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled';

function asRecord(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, any>
    : {};
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value);
}

export function videoJobTake(shot: unknown, jobID: string): Record<string, any> | null {
  const wanted = jobID.trim();
  if (!wanted) return null;
  const takes = Array.isArray(asRecord(shot).takes) ? asRecord(shot).takes : [];
  return takes.find((take: unknown) => text(asRecord(asRecord(take).generation_manifest).video_job_id).trim() === wanted) ?? null;
}

/** A completed job is recoverable only while it has no matching shot Take. */
export function completedVideoNeedsAttachment(shot: unknown, jobID: string): boolean {
  return Boolean(jobID.trim()) && videoJobTake(shot, jobID) === null;
}

export function videoJobShouldPoll(state: PersistedVideoJobState, jobID: string, needsAttachment = false): boolean {
  return Boolean(jobID.trim()) && !needsAttachment && (state === 'queued' || state === 'running');
}

export function reconcileClaimedVideoJob(
  previous: {state: PersistedVideoJobState; needs_attach?: boolean; output_path?: string; artifact_id?: string},
  status: PersistedVideoJobState,
): {state: PersistedVideoJobState; needs_attach: boolean; awaiting_confirmation: boolean; output_path: string; artifact_id: string} {
  if (status === 'succeeded') {
    return {state: 'succeeded', needs_attach: true, awaiting_confirmation: true, output_path: previous.output_path || '', artifact_id: previous.artifact_id || ''};
  }
  return {state: status, needs_attach: Boolean(previous.needs_attach), awaiting_confirmation: false, output_path: previous.output_path || '', artifact_id: previous.artifact_id || ''};
}



export type VideoArchiveRecoveryState = 'in_flight' | 'awaiting_archive' | 'partial_archive' | 'archived';

/**
 * Decide whether a video job is fully archived without writing anything.
 *
 * A matching Take is not by itself proof of completion: attachment may have
 * succeeded before project artifact registration or the succeeded job state
 * was persisted. Such a Take is recoverable and must stay explicitly pending.
 */
export function videoArchiveRecoveryState(
  shot: unknown,
  jobID: string,
  persistedState: PersistedVideoJobState,
  projectLinked: boolean,
): VideoArchiveRecoveryState {
  const take = videoJobTake(shot, jobID);
  if (!take) return persistedState === 'succeeded' ? 'awaiting_archive' : 'in_flight';
  if (persistedState !== 'succeeded') return 'partial_archive';
  const artifactID = text(asRecord(asRecord(take).generation_manifest).artifact_id).trim();
  if (projectLinked && !artifactID) return 'partial_archive';
  return 'archived';
}

export type ShotJobQueueItem = {
  shotId: string;
  jobId: string;
  state: PersistedVideoJobState;
  category: 'running' | 'awaiting_archive' | 'failed' | 'canceled' | 'saved';
  progress: number;
  estimatedCostCny: number;
  title: string;
  resolution?: string;
  action: 'wait' | 'archive' | 'retry' | 'open';
};

export function shotJobQueue(
  jobs: Record<string, {job_id?: string; state?: PersistedVideoJobState; progress?: number; estimated_cost_cny?: number; awaiting_confirmation?: boolean; prompt?: string}>,
  shots: unknown[] = [],
): {items: ShotJobQueueItem[]; running: number; awaitingArchive: number; failed: number; canceled: number} {
  const identities = new Map<string, {label: string; summary: string; resolution: string}>();
  for (const [index, shot] of shots.entries()) {
    const item = asRecord(shot);
    identities.set(text(item.id), {
      label: `镜头 ${index + 1}`,
      summary: text(item.title).trim() || text(item.visual).trim() || text(item.prompt).trim(),
      resolution: text(item.video_resolution).trim(),
    });
  }
  const items = Object.entries(jobs).map(([shotId, job]) => {
    const state = (job.state || 'queued') as PersistedVideoJobState;
    const awaiting = Boolean(job.awaiting_confirmation);
    const category: ShotJobQueueItem['category'] = awaiting ? 'awaiting_archive' : state === 'queued' || state === 'running' ? 'running' : state === 'failed' ? 'failed' : state === 'canceled' ? 'canceled' : 'saved';
    const action: ShotJobQueueItem['action'] = category === 'awaiting_archive' ? 'archive' : category === 'running' ? 'wait' : category === 'failed' || category === 'canceled' ? 'retry' : 'open';
    const identity = identities.get(shotId);
    const summary = (identity?.summary || text(job.prompt)).replace(/\s+/g, ' ').trim();
    const title = `${identity?.label || `镜头 ${shotId}`}${summary ? ` · ${summary.length > 64 ? `${summary.slice(0, 64)}…` : summary}` : ''}`;
    return {shotId, jobId: text(job.job_id), state, category, progress: Math.max(0, Math.min(100, Number(job.progress) || 0)), estimatedCostCny: Number((Number(job.estimated_cost_cny) || 0).toFixed(2)), title, resolution: identity?.resolution || '', action};
  }).filter((item) => Boolean(item.jobId)).sort((a, b) => {
    const rank = {awaiting_archive: 0, failed: 1, canceled: 2, running: 3, saved: 4};
    return rank[a.category] - rank[b.category] || a.shotId.localeCompare(b.shotId);
  });
  return {items, running: items.filter((item) => item.category === 'running').length, awaitingArchive: items.filter((item) => item.category === 'awaiting_archive').length, failed: items.filter((item) => item.category === 'failed').length, canceled: items.filter((item) => item.category === 'canceled').length};
}
