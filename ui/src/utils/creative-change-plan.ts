import type {Timeline, TimelineDiff} from '../features/timeline/types';

export const CREATIVE_CHANGE_PLAN_SCHEMA = 'himind.creative-change-plan.v1' as const;

export type CreativeChangeMode = 'drama' | 'source_cut' | 'code_animation' | 'canvas';

export type CreativeChangeImpact = {
  kind: 'script' | 'shot' | 'timeline' | 'code' | 'asset' | 'canvas';
  summary: string;
};

export type CreativeChangeMissing = {
  label: string;
  why: string;
  example?: string;
};

export type CreativeChangePlanEnvelope = {
  schema: typeof CREATIVE_CHANGE_PLAN_SCHEMA;
  mode: CreativeChangeMode;
  target: {kind: string; id: string; label: string};
  base_revision: number;
  intent: string;
  impact: CreativeChangeImpact[];
  missing: CreativeChangeMissing[];
  preview: Record<string, unknown>;
  apply: {adapter: string; payload: Record<string, unknown>};
  undo: {strategy: string; token: string};
  warnings: string[];
  cost_basis: string;
};

type TimelineCommandPlan = {
  state?: string;
  formatted?: string;
  blockers?: string[];
  commands?: Array<Record<string, unknown>>;
  target_clip?: string;
};

export function createTimelineChangePlan(input: {
  request: string;
  projectId: string;
  projectName?: string;
  timeline: Timeline;
  plan: TimelineCommandPlan;
  diff: TimelineDiff;
}): CreativeChangePlanEnvelope {
  const added = Number(input.diff.summary?.added) || 0;
  const changed = Number(input.diff.summary?.changed) || 0;
  const removed = Number(input.diff.summary?.removed) || 0;
  const commands = Array.isArray(input.plan.commands) ? input.plan.commands : [];
  const targetClip = String(input.plan.target_clip || '').trim();
  const impactParts = [
    added ? `新增 ${added} 个片段` : '',
    changed ? `修改 ${changed} 个片段` : '',
    removed ? `删除 ${removed} 个片段` : '',
  ].filter(Boolean);
  return {
    schema: CREATIVE_CHANGE_PLAN_SCHEMA,
    mode: 'source_cut',
    target: {
      kind: 'timeline',
      id: input.projectId,
      label: targetClip ? `${input.projectName || input.projectId} · ${targetClip}` : input.projectName || input.projectId,
    },
    base_revision: Number(input.timeline.revision) || 0,
    intent: String(input.plan.formatted || input.request).trim(),
    impact: [{kind: 'timeline', summary: impactParts.join('，') || '时间线没有可应用的变化'}],
    missing: (input.plan.blockers || []).map((code) => ({
      label: code,
      why: '当前时间线无法完成这条修改，请补充目标或换一种表达。',
    })),
    preview: {
      diff: input.diff,
      command_count: commands.length,
      target_clip: targetClip,
    },
    apply: {
      adapter: 'timeline.commands',
      payload: {commands},
    },
    undo: {
      strategy: 'timeline.undo',
      token: `timeline:${input.timeline.revision}:${targetClip || 'timeline'}`,
    },
    warnings: [],
    cost_basis: '本地时间线编辑，不调用付费生成能力。',
  };
}

export function creativeChangePlanImpact(plan: CreativeChangePlanEnvelope | null): string {
  if (!plan?.impact.length) return '等待计划';
  return plan.impact.map((item) => item.summary).join('；');
}

export function creativeChangePlanCanApply(plan: CreativeChangePlanEnvelope | null): boolean {
  return Boolean(plan && !plan.missing.length && plan.apply.adapter);
}