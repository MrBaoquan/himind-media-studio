export type ProjectRebuildPlan = {
  state?: 'ready' | 'blocked' | string;
  read_only?: boolean;
  current_project_revision?: number;
  current_creative_revision?: number;
  bound_creative_revision?: number;
  renderer_input?: {contract_id?: string; projection?: string; data_sha256?: string};
  timeline?: {existing_revision?: number; clip_count?: number; duration_frames?: number; missing_shots?: string[]; fingerprint?: string};
  blockers?: string[];
  risks?: string[];
  steps?: Array<{order?: number; capability?: string; risk?: string; writes?: string[]}>;
  preview_token?: string;
};

const blockerLabels: Record<string, string> = {
  NO_SELECTED_VIDEO_TAKES: '还没有已采用的视频镜头',
  STYLE_PACK_DATA_CONTRACT_MISSING: '当前风格没有可用的页面数据规则',
};

function text(value: unknown): string { return value === null || value === undefined ? '' : String(value).trim(); }
function safeList(value: unknown): string[] { return Array.isArray(value) ? value.map(text).filter(Boolean) : []; }
function friendlyBlocker(value: string): string {
  if (blockerLabels[value]) return blockerLabels[value];
  if (value.startsWith('CREATIVE_RENDERER_PROJECTION_INVALID')) return '稿件内容还不能用于当前页面，请补齐必需内容';
  if (value.startsWith('RENDERER_INPUT_SCHEMA_INVALID')) return '页面需要的内容不完整，请按提示补齐后再试';
  if (value.startsWith('TIMELINE_ASSEMBLY_BLOCKED')) return '镜头还不能组成连续时间线，请先检查素材与修片结果';
  return '计划预检未通过，请先处理来源检查中的待核对项';
}

export function summarizeProjectRebuildPlan(plan: ProjectRebuildPlan) {
  const state = plan.state === 'ready' ? 'ready' : 'blocked';
  const timeline = plan.timeline ?? {};
  const clipCount = Number(timeline.clip_count) || 0;
  const duration = (Number(timeline.duration_frames) || 0) / 30;
  const missing = safeList(timeline.missing_shots);
  const blockers = safeList(plan.blockers).map(friendlyBlocker);
  const risks = safeList(plan.risks).map((item) => {
    if (item.startsWith('MISSING_SHOT_MEDIA:')) return `有镜头缺少可用素材：${item.slice(item.indexOf(':') + 1).trim()}`;
    if (item.startsWith('EXISTING_TIMELINE_REVISION_')) return '现有时间线会被新版本替换，原版本仍可追溯';
    return '执行后需要重新检查和预览';
  });
  const stepNames: Record<string, string> = {
    'media.workbench.project.data.write': '更新页面数据',
    'media.workbench.timeline.from-creative': '重建剪辑时间线',
  };
  const stepLabels = (plan.steps ?? []).map((step, index) => `${Number(step.order) || index + 1}. ${stepNames[text(step.capability)] ?? '更新项目'}`);
  return {
    state,
    tone: state === 'ready' ? 'ok' as const : 'warn' as const,
    canApply: state === 'ready',
    revisionLabel: `项目 r${Number(plan.current_project_revision) || 0} · 稿件 r${Number(plan.current_creative_revision) || 0}`,
    boundLabel: Number(plan.bound_creative_revision) ? `项目当前绑定第 ${plan.bound_creative_revision} 版` : '项目尚未绑定稿件版本',
    inputLabel: text(plan.renderer_input?.projection) ? `${text(plan.renderer_input?.contract_id) || '页面数据'} · 摘要 ${text(plan.renderer_input?.data_sha256).slice(0, 8) || '未生成'}` : '页面数据规则不可用',
    timelineLabel: clipCount ? `${clipCount} 个片段 · ${duration.toFixed(1)} 秒` : '暂无可组装的镜头',
    missingLabel: missing.length ? `缺少素材：连续 ${missing.length} 个镜头` : '镜头素材齐全',
    blockerLabels: blockers,
    cautionLabels: risks,
    stepLabels,
  };
}

export function friendlyMessage(raw: unknown): string {
  const value = text(raw);
  if (!value) return '计划没有生成，请稍后重试。';
  if (/capability not found/i.test(value)) return '当前创作台版本暂不支持这个预览，请更新后再试。';
  if (/NO_SELECTED_VIDEO_TAKES/.test(value)) return '还没有已采用的视频镜头，请先在分镜中完成选片。';
  if (/permission|denied|权限|拒绝访问/i.test(value)) return '没有权限读取项目来源，请确认工作区仍可访问。';
  return '计划没有生成，请检查项目来源后重试。';
}
