import type {Artifact} from '../types';

type LabelInput = Pick<Artifact, 'artifact_id' | 'path'> & Partial<Pick<Artifact, 'title' | 'display_name' | 'created_at' | 'lineage' | 'render_draft_job_id'>>;
export function candidateLabel(item: LabelInput): string {
  if (item.display_name?.trim()) return item.display_name;
  const readable = (value?: string) => {
    const name = value?.trim().replace(/\.mp4$/i, '');
    return !name || name === item.artifact_id || name === '成片' || /^(video-artifact|render|artifact|delivery|draft|job|edition|finished|timeline)-[a-z\d_-]{6,}$/i.test(name) ? '' : name;
  };
  const title = readable(item.title) || readable(item.path?.split(/[\\/]/).pop()) || '成片';
  const revision = item.lineage?.timeline_revision;
  return [title, revision && '第' + revision + '版', item.render_draft_job_id && '工作稿'].filter(Boolean).join(' · ');
}

export function suggestedWorkTitle(projectName: string) {
  const match = projectName.trim().match(/^(.+?[^0-9])((?:19|20)\d{2})?([01]\d)([0-3]\d)$/);
  if (!match) return projectName.trim();
  const month = Number(match[3]), day = Number(match[4]);
  if (!month || month > 12 || !day || day > new Date(Number(match[2] || 2000), month, 0).getDate()) return projectName.trim();
  return match[1].replace(/[\s_.·-]+$/, '') || projectName.trim();
}

export function namingProblem(value: string, limit: number, optional = false) {
  const name = value.trim();
  if (!name) return optional ? '' : '请填写作品名';
  if (Array.from(name).length > limit) return '最多可填写 ' + limit + ' 个字符';
  if (/^[.]|[.]$|[\\/:*?"<>|\u0000-\u001f]|^(?:con|prn|aux|nul|conin\$|conout\$|com[1-9¹²³]|lpt[1-9¹²³]) *(?:\.|$)/i.test(name)) return '名称中不能含路径符号或系统保留名称';
  return /\.mp4$/i.test(name) ? '请去掉 .mp4，导出时会自动添加' : '';
}

export function filenameProblem(value: string) {
  if (!value) return '';
  const stem = value.trim().replace(/\.mp4$/i, '');
  if (!stem) return '请输入文件名，或清空后使用账号规则';
  if (/[\\/:*?"<>|]/.test(stem)) return '文件名不能包含斜杠、冒号、星号、问号、引号、尖括号或竖线';
  return namingProblem(stem, 80);
}

export function suggestedEdition(path: string, work: string) {
  const stem = path.split(/[\\/]/).pop()?.replace(/\.mp4$/i, '') || '';
  const title = work.trim();
  if (!title || !stem.startsWith(title)) return '';
  const suffix = stem.slice(title.length);
  if (!/^\s*[-_·]/.test(suffix)) return '';
  const value = suffix.replace(/^\s*[-_·]\s*/, '').trim();
  return /^\d{4,}$/.test(value) || namingProblem(value, 24) ? '' : value;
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

type CoverInput = Pick<Artifact, 'kind' | 'role' | 'cover'> & {ready?: boolean};
type VideoInput = Pick<Artifact, 'artifact_id' | 'lineage'>;

export function approvedVideoCover<T extends CoverInput>(artifacts: T[], video?: VideoInput): T | undefined {
  return pairedPreviewCover(artifacts.filter(item => item.cover?.state === 'approved'), video);
}

export function pairedPreviewCover<T extends CoverInput>(covers: T[], video?: VideoInput): T | undefined {
  if (!video?.lineage?.timeline_revision || !video.lineage.timeline_sha256) return undefined;
  return covers.find(item => item.ready && item.role === 'cover' && item.kind.startsWith('image/') &&
    item.cover && (!item.cover.state || item.cover.state === 'approved') &&
    item.cover.video_artifact_id === video.artifact_id &&
    item.cover.timeline_revision === video.lineage?.timeline_revision && item.cover.timeline_sha256 === video.lineage.timeline_sha256);
}
