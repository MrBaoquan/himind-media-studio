import type {Artifact} from '../types';

export function candidateLabel(item: {title?: string; path: string; artifact_id: string; created_at?: string; render_draft_job_id?: string}): string {
  const file = item.path?.split(/[\\/]/).pop() || item.artifact_id;
  const date = item.created_at ? new Date(item.created_at) : null;
  const stamp = date && !Number.isNaN(date.getTime()) ? date.toLocaleString('zh-CN', {hour12: false}) : '时间未记录';
  return item.render_draft_job_id ? `当前主版本 · ${stamp}` : `${item.title || file} · ${stamp} · ${item.artifact_id.slice(-8)}`;
}

export function matchesTimelineVersion(item: Pick<Artifact, 'lineage'>, revision?: number, sha?: string): boolean {
  return Boolean(sha && revision && item.lineage?.timeline_revision === revision && item.lineage.timeline_sha256 === sha);
}

export type VideoDimensions = {width: number; height: number};

export function deliverySpecState(item: Pick<Artifact, 'delivery_spec'> | null | undefined, target: VideoDimensions | undefined, preset: string, actual?: VideoDimensions) {
  const size = actual ?? item?.delivery_spec;
  if (!item || !size || !target || !size.width || !size.height) return 'unknown';
  if (target.width !== size.width || target.height !== size.height) return 'size-mismatch';
  if (item.delivery_spec && item.delivery_spec.preset !== preset) return 'preset-mismatch';
  return 'matched';
}

export function candidateRevisionState(item: Pick<Artifact, 'lineage'> | null, revision?: number, sha?: string): string {
  const bound = item?.lineage?.timeline_revision;
  if (!item) return '未选择成片';
  if (!bound) return '时间线版本未记录，需人工核对';
  if (!revision) return `来自时间线第 ${bound} 版`;
  if (bound !== revision) return `来源时间线第 ${bound} 版，当前第 ${revision} 版`;
  return matchesTimelineVersion(item, revision, sha) ? `当前时间线第 ${bound} 版` : `来源时间线第 ${bound} 版，当前内容未匹配`;
}

export function candidateFeedbackPrefix(item: Artifact): string {
  return `【成片 ${item.artifact_id} · SHA ${item.sha256 || '未记录'} · 时间线 ${item.lineage?.timeline_revision || '未记录'} 版】`;
}

export function selectPreviewCandidate(videos: Artifact[], selectedId: string, revision?: number, hash?: string): Artifact | undefined {
  return videos.find(item => item.artifact_id === selectedId)
    ?? videos.find(item => matchesTimelineVersion(item, revision, hash))
    ?? videos[0];
}

export function pairedPreviewCover(covers: Artifact[], video?: Artifact): Artifact | undefined {
  if (!video?.lineage?.timeline_revision || !video.lineage.timeline_sha256) return undefined;
  return covers.find(item => item.ready && item.role === 'cover' && item.kind.startsWith('image/') &&
    item.cover && (!item.cover.state || item.cover.state === 'approved') &&
    item.cover.video_artifact_id === video.artifact_id &&
    item.cover.timeline_revision === video.lineage?.timeline_revision && item.cover.timeline_sha256 === video.lineage.timeline_sha256);
}
