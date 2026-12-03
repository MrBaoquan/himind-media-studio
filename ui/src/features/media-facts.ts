export type MediaFactLensID = 'short_drama' | 'source_cut' | 'code_animation';

export type MediaFactIssue = {
  code: string;
  severity: 'warning' | 'error';
  scope: string;
  object_id: string;
  message: string;
  remediation: string;
};

export type MediaFactGraph = {
  schema: 'himind.media-fact-graph.v1';
  state: 'ready' | 'attention' | 'blocked';
  read_only: true;
  project_id: string;
  creative_id: string;
  project: {
    id: string;
    name?: string;
    revision: number;
    mode?: string;
    renderer?: string;
    source_creative_id?: string;
    source_creative_revision?: number;
    owner_ref?: string;
  };
  creative?: {
    id: string;
    revision: number;
    current_take_fingerprint?: string;
    timeline_take_fingerprint?: string;
    timeline_stale?: boolean | null;
    owner_ref?: string;
  } | null;
  assets: Array<Record<string, any>>;
  shots: Array<{id: string; selected_take_id?: string; take_count?: number; qa_status?: string; owner_ref?: string}>;
  takes: Array<{id: string; shot_id?: string; status?: string; sha256?: string; qa_status?: string; owner_ref?: string}>;
  timeline: {
    state?: string;
    id?: string;
    revision?: number;
    sha256?: string;
    clip_count?: number;
    media_count?: number;
    source_shot_ids?: string[];
    source_take_ids?: string[];
    owner_ref?: string;
  };
  qa: Array<Record<string, any>>;
  deliveries: Array<Record<string, any>>;
  mode_lenses: Array<{
    id: MediaFactLensID;
    label: string;
    available: boolean;
    shared_objects: string[];
    counts: Record<string, any>;
  }>;
  counts: Record<string, number>;
  issues: MediaFactIssue[];
};

export const MEDIA_FACT_LENSES: Array<{id: MediaFactLensID; label: string; shortLabel: string; description: string; entryLabel: string}> = [
  {id: 'short_drama', label: '短剧工作区', shortLabel: '短剧', description: '角色、场景、镜头与当前采用 Take', entryLabel: '进入分镜工作区'},
  {id: 'source_cut', label: '剪辑工作区', shortLabel: '剪辑', description: '同一时间线、素材来源与交付血缘', entryLabel: '进入剪辑工作区'},
  {id: 'code_animation', label: '代码动画工作区', shortLabel: '代码动画', description: '同一项目渲染配置与共享媒体事实', entryLabel: '进入代码动画工作区'},
];

export function parseMediaFactLens(value: string | null | undefined): MediaFactLensID {
  return MEDIA_FACT_LENSES.some((item) => item.id === value) ? value as MediaFactLensID : 'short_drama';
}

export function mediaFactStateLabel(graph: MediaFactGraph | null): string {
  if (!graph) return '未读取';
  if (graph.state === 'blocked') return '有阻断项';
  if (graph.state === 'attention') return '需核对';
  return '一致';
}

export function mediaFactIdentity(graph: MediaFactGraph): string {
  const creative = graph.creative ? `创作稿 r${graph.creative.revision}` : '无关联创作稿';
  const timeline = graph.timeline?.revision ? `时间线 r${graph.timeline.revision}` : '无时间线';
  return `项目 r${graph.project.revision} · ${creative} · ${timeline}`;
}

export function mediaFactLensView(graph: MediaFactGraph, lens: MediaFactLensID): {
  active: MediaFactGraph['mode_lenses'][number] | undefined;
  metrics: Array<{label: string; value: string}>;
  references: Array<{label: string; value: string}>;
  owner: string;
} {
  const active = graph.mode_lenses.find((item) => item.id === lens);
  if (lens === 'short_drama') {
    return {
      active,
      metrics: [
        {label: '镜头', value: String(graph.counts.shots ?? graph.shots.length)},
        {label: 'Take', value: String(graph.counts.takes ?? graph.takes.length)},
        {label: '检查', value: String(graph.counts.qa ?? graph.qa.length)},
      ],
      references: graph.shots.slice(0, 6).map((shot) => ({label: shot.id, value: shot.selected_take_id || '未采用 Take'})),
      owner: 'CreativePackage.storyboard.shots',
    };
  }
  if (lens === 'source_cut') {
    return {
      active,
      metrics: [
        {label: '片段', value: String(graph.timeline.clip_count ?? 0)},
        {label: '媒体', value: String(graph.timeline.media_count ?? 0)},
        {label: '交付', value: String(graph.counts.deliveries ?? graph.deliveries.length)},
      ],
      references: (graph.timeline.source_shot_ids ?? []).slice(0, 6).map((id) => ({label: id, value: graph.timeline.source_take_ids?.[(graph.timeline.source_shot_ids ?? []).indexOf(id)] || '稳定镜头引用'})),
      owner: 'projects/<project_id>/timeline.json',
    };
  }
  return {
    active,
    metrics: [
      {label: '项目版本', value: `r${graph.project.revision}`},
      {label: '时间线', value: graph.timeline.revision ? `r${graph.timeline.revision}` : '未建立'},
      {label: '共享素材', value: String(graph.counts.assets ?? graph.assets.length)},
    ],
    references: [
      {label: graph.project.mode || 'template', value: graph.project.renderer || '未声明渲染器'},
      {label: '创作稿', value: graph.creative_id || '无'},
      {label: '时间线', value: graph.timeline.sha256 ? graph.timeline.sha256.slice(0, 12) : '无哈希'},
    ],
    owner: 'project.json + shared media facts',
  };
}

export function mediaFactIssueSummary(graph: MediaFactGraph): string {
  const errors = graph.issues.filter((item) => item.severity === 'error').length;
  const warnings = graph.issues.filter((item) => item.severity === 'warning').length;
  if (!errors && !warnings) return '所有对象均指向现有事实源';
  return `${errors} 个阻断 · ${warnings} 个需核对`;
}
