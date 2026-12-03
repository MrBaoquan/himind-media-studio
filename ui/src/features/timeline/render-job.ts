export type TimelineRenderJob = {job_id: string; project_id: string; stage: string; adapter: string; status: string; progress: number; message?: string; artifact_id?: string};
export type RenderReference = {job_id: string; project_id: string};
const identifier = (value: unknown): value is string => typeof value === 'string' && /^[a-z0-9][a-z0-9_-]{1,63}$/.test(value);
export const renderJobTerminal = (job: TimelineRenderJob) => ['completed', 'failed', 'cancelled'].includes(job.status);
export function readRenderReference(raw: string | null, projectId: string): RenderReference | null {
  try {
    const ref = JSON.parse(raw ?? 'null') as RenderReference | null;
    return ref && identifier(ref.job_id) && ref.project_id === projectId ? {job_id: ref.job_id, project_id: ref.project_id} : null;
  } catch {return null;}
}
export function checkedRenderJob(value: unknown, projectId: string, expectedId?: string): TimelineRenderJob {
  const job = value as TimelineRenderJob | null;
  if (!job || !identifier(job.job_id) || (expectedId && job.job_id !== expectedId) || job.project_id !== projectId || job.stage !== 'render' || job.adapter !== 'timeline-ffmpeg' || !['queued','preparing','encoding','mastering','verifying','completed','failed','cancelled'].includes(job.status) || !Number.isInteger(job.progress) || job.progress < 0 || job.progress > 100 || (job.status === 'completed' && (job.progress !== 100 || !identifier(job.artifact_id)))) {
    throw new Error('导出作业与当前项目不一致，未读取成片。');
  }
  return job;
}
