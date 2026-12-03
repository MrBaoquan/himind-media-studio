export type ProjectSourceAuditState = 'loading' | 'ready' | 'attention' | 'blocked';
export type ProjectTimelineAuditState = 'loading' | 'ready' | 'missing' | 'error';

export type ProjectSourceAudit = {
  state: ProjectSourceAuditState;
  label: string;
  projectCreativeRevision: number;
  currentCreativeRevision: number;
  revisionDrift: boolean;
  rendererInputReady: boolean;
  latestVideoLineageMatches: boolean;
  timeline: ProjectTimelineAuditState;
  checks: Array<{id: string; state: 'ok' | 'warn' | 'missing' | 'loading' | 'error'; label: string; detail: string}>;
  blockers: string[];
};

function asRecord(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

export function auditProjectSource(input: {
  project: Record<string, any>;
  currentCreative?: Record<string, any> | null;
  latestVideo?: Record<string, any> | null;
  timeline?: Record<string, any> | null;
  timelineStatus?: ProjectTimelineAuditState;
}): ProjectSourceAudit {
  const project = asRecord(input.project);
  const currentCreative = asRecord(input.currentCreative);
  const latestVideo = asRecord(input.latestVideo);
  const timeline = asRecord(input.timeline);
  const projectCreativeRevision = Number(project.source_creative_revision) || 0;
  const currentCreativeRevision = Number(currentCreative.revision) || 0;
  const revisionDrift = Boolean(project.source_creative_id && currentCreativeRevision && projectCreativeRevision !== currentCreativeRevision);
  const rendererInputReady = Boolean(text(project.renderer_input_projection) && /^[a-f0-9]{64}$/i.test(text(project.renderer_input_data_sha256)));
  const lineage = asRecord(latestVideo.lineage);
  const latestVideoLineageMatches = Boolean(text(latestVideo.artifact_id) && text(lineage.source_creative_id) === text(project.source_creative_id) && Number(lineage.source_creative_revision) === projectCreativeRevision);
  const timelineState = input.timelineStatus ?? (timeline.state === 'ready' || Number(timeline.revision) > 0 ? 'ready' : 'missing');
  const timelineCheck = timelineState === 'ready'
    ? {id: 'timeline', state: 'ok' as const, label: 'Timeline', detail: `已记录 · 第 ${Number(timeline.revision) || 1} 版`}
    : timelineState === 'loading'
      ? {id: 'timeline', state: 'loading' as const, label: 'Timeline', detail: '正在读取项目 Timeline'}
      : timelineState === 'error'
        ? {id: 'timeline', state: 'error' as const, label: 'Timeline', detail: 'Timeline 读取失败，可重试'}
        : {id: 'timeline', state: 'warn' as const, label: 'Timeline', detail: '项目尚无 Timeline 记录'};
  const checks = [
    {id: 'creative_revision', state: revisionDrift ? 'warn' as const : projectCreativeRevision && currentCreativeRevision ? 'ok' as const : 'missing' as const, label: '稿件版本', detail: projectCreativeRevision && currentCreativeRevision ? revisionDrift ? `项目绑定第 ${projectCreativeRevision} 版，当前稿件第 ${currentCreativeRevision} 版` : `项目与当前稿件同为第 ${currentCreativeRevision} 版` : '缺少稿件版本事实'},
    {id: 'renderer_input', state: rendererInputReady ? 'ok' as const : 'warn' as const, label: '渲染输入', detail: rendererInputReady ? `${text(project.renderer_input_projection)} · ${text(project.renderer_input_data_sha256).slice(0, 8)}…` : '项目未记录 renderer input contract 或输入摘要'},
    {id: 'video_lineage', state: latestVideoLineageMatches ? 'ok' as const : 'warn' as const, label: '最新视频血缘', detail: latestVideoLineageMatches ? `匹配稿件第 ${projectCreativeRevision} 版` : '最新视频缺少匹配的稿件版本血缘'},
    timelineCheck,
  ];
  const blockers = checks.filter((check) => check.state !== 'ok' && check.state !== 'loading').map((check) => check.detail);
  const state: ProjectSourceAuditState = !projectCreativeRevision
    ? 'blocked'
    : timelineState === 'loading'
      ? 'loading'
      : blockers.length ? 'attention' : 'ready';
  return {
    state,
    label: state === 'ready' ? '来源一致' : state === 'blocked' ? '缺少来源版本' : state === 'loading' ? '正在核对来源' : '需要核对来源',
    projectCreativeRevision,
    currentCreativeRevision,
    revisionDrift,
    rendererInputReady,
    latestVideoLineageMatches,
    timeline: timelineState,
    checks,
    blockers,
  };
}
