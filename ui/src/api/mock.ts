import type {ConstraintPayload, ProjectDetail, ProjectList} from '../types';

// 浏览器里跑 UI 时的假数据。字段形状与真实能力返回一致，
// 这样切到宿主时不需要改组件。
const now = new Date().toISOString();

const lines = [
  {id: 'hening', name: '合宁客专', color: '#FF6B6B', openYear: 2008, lengthKm: 166, coords: [[117.28, 31.86], [117.6, 31.95], [118.0, 32.02], [118.4, 32.08], [118.78, 32.06]]},
  {id: 'jinghu', name: '京沪高铁', color: '#E74C3C', openYear: 2011, lengthKm: 323, coords: [[117.17, 33.72], [117.38, 32.88], [117.84, 32.58], [118.31, 32.2], [118.8, 31.98]]},
  {id: 'hefu', name: '合福高铁', color: '#2ECC71', openYear: 2015, lengthKm: 360, coords: [[117.25, 31.86], [117.3, 31.4], [117.6, 31.0], [117.9, 30.6], [118.1, 30.2], [118.3, 29.9]]},
  {id: 'shanghehang', name: '商合杭高铁', color: '#F39C12', openYear: 2020, lengthKm: 576, coords: [[115.8, 33.9], [116.4, 33.6], [117.0, 33.2], [117.5, 32.6], [117.9, 32.0], [118.4, 31.4], [118.9, 30.9]]},
  {id: 'chihuang', name: '池黄高铁', color: '#AB47BC', openYear: 2024, lengthKm: 125, coords: [[117.5, 30.66], [117.8, 30.5], [118.0, 30.35], [118.15, 30.2]]},
];

const mockShotTemplates = [
  {id: 'big-number', name: '数字冲击', family: 'stat', status: 'ready', duration_seconds: 5, storyboard_shot: true, storyboard_order: 10},
  {id: 'compare', name: '数据对比', family: 'compare', status: 'ready', duration_seconds: 7, storyboard_shot: true, storyboard_order: 20},
  {id: 'quote', name: '引语卡', family: 'quote', status: 'ready', duration_seconds: 6, storyboard_shot: true, storyboard_order: 30},
  {id: 'bar-race', name: '时序竞速', family: 'race', status: 'ready', duration_seconds: 12, storyboard_shot: true, storyboard_order: 40},
  {id: 'timeline', name: '时间线', family: 'timeline', status: 'ready', duration_seconds: 12, storyboard_shot: true, storyboard_order: 50},
  {id: 'choropleth', name: '分级填色地图', family: 'choropleth', status: 'ready', duration_seconds: 10, storyboard_shot: true, storyboard_order: 60},
  {id: 'composition', name: '占比构成', family: 'composition', status: 'ready', duration_seconds: 10, storyboard_shot: true, storyboard_order: 70},
  {id: 'flow', name: '流程链路', family: 'flow', status: 'ready', duration_seconds: 10, storyboard_shot: true, storyboard_order: 80},
  {id: 'route-growth', name: '路网生长', family: 'map-transit', status: 'ready', duration_seconds: 18, storyboard_shot: true, storyboard_order: 90},
];

const projects: ProjectDetail[] = [
  {
    project: {
      id: 'anhui-hsr', name: '安徽高铁网络', template_id: 'route-growth', style_id: 'tech-blue',
      revision: 3, updated_at: now, status: 'draft',
      recipe: {
        template_id: 'route-growth', template_version: '1.0.0', style_id: 'tech-blue', style_version: '1.1.0',
        adapter: 'remotion', title: '安徽省高铁网络', subtitle: '17 条线路 · 市市通高铁', period: '2008 - 2025',
        duration_seconds: 18, canvas: {width: 2160, height: 3840, fps: 30},
        safe_area: {top: 460, right: 108, bottom: 268, left: 108},
        data: {region: {name: '安徽省'}, totalMileage: 2972, lines},
      },
    },
    jobs: [{job_id: 'render-1', status: 'completed', progress: 100, message: 'Remotion 视频已生成', stage: 'render'}],
    artifacts: [{artifact_id: 'video-artifact-1', project_id: 'anhui-hsr', kind: 'video/mp4', path: 'artifacts/v1.mp4', size: 3148758, sha256: '884944fc', ready: true, quality_status: 'warning', quality_report: {ok: true, warnings: ['检测到 1 个 ≥1.5s 静帧区间，请确认是否为有意停顿'], checks: [{id: 'frames', status: 'passed', level: 'error', detail: '540 帧'}]}, created_at: now}],
  },
  {
    project: {
      id: 'storyboard-demo', name: '多镜头演示', template_id: 'storyboard', style_id: 'tech-blue',
      revision: 1, updated_at: now, status: 'draft',
      recipe: {
        template_id: 'storyboard', style_id: 'tech-blue', adapter: 'remotion',
        title: '多镜头演示', duration_seconds: 8, canvas: {width: 2160, height: 3840, fps: 30},
        data: {storyboard: [
          {shot: 'big-number', duration_seconds: 4, data: {value: 2972, unit: '公里', label: '安徽高铁总里程'}},
          {shot: 'quote', duration_seconds: 4, data: {text: '交通运输是国民经济的基础性、先导性、战略性产业。', author: '《交通强国建设纲要》'}},
        ]},
      },
    },
    jobs: [], artifacts: [],
  },
  {
    project: {
      id: 'hefei-gdp', name: '合肥 GDP 排行', template_id: 'leaderboard-tech', style_id: 'culture-ink',
      revision: 1, updated_at: now, status: 'draft',
      recipe: {
        template_id: 'leaderboard-tech', style_id: 'culture-ink', adapter: 'remotion',
        title: '合肥各区 GDP', duration_seconds: 12, canvas: {width: 2160, height: 3840, fps: 30},
        data: {items: []},
      },
    },
    jobs: [], artifacts: [],
  },
];

const rule = (code: string, level: string, stage: string, message: string, kind: string, id: string) => ({
  code, level, stage, message, enforced_by: {kind, id}, resolved: true, detail: '已解析',
});

const rules = [
      rule('SAFE_AREA', 'error', 'recipe', '安全区必须有效且不重叠', 'capability', 'media.workbench.recipe.validate'),
      rule('DURATION_RANGE', 'error', 'recipe', '时长 1–300 秒', 'capability', 'media.workbench.recipe.validate'),
      rule('STATION_ANCHORED', 'error', 'geometry', '站点到轨迹 ≤5 km', 'capability', 'media.workbench.route.validate'),
      rule('NO_VISIBLE_SPIKE', 'error', 'geometry', '不能有原路返回尖刺', 'capability', 'media.workbench.route.validate'),
      rule('NO_LOOP', 'error', 'geometry', '轨迹不能回到先前位置', 'capability', 'media.workbench.route.validate'),
      rule('ADJACENT_GAP', 'warn', 'geometry', '相邻点间距 ≤30 km', 'capability', 'media.workbench.route.validate'),
      rule('RENDER_APPROVAL', 'gate', 'render', '渲染前需人工确认', 'runtime', 'approval_center'),
      rule('DETERMINISTIC_OUTPUT', 'error', 'render', '两次渲染逐字节相同', 'script', 'dev/verify-render.py'),
      rule('CAPABILITY_NAMESPACE', 'error', 'extension', '能力 ID 落在声明命名空间下', 'test', 'TestManifestDeclaresNamespaceAndDistributionTargets'),
  rule('FALLBACK_MATCHES_CATALOG', 'error', 'extension', '兜底与目录一致', 'test', 'TestFallbackTemplatesMatchCatalog'),
];

const constraints: ConstraintPayload = {
  constraints: {id: 'media-workbench.standard', version: '1.0.0', rules},
  resolved: rules,
  summary: {rules: rules.length, resolved: rules.length, unresolved: 0, by_level: {error: 8, warn: 1, gate: 1}, by_kind: {capability: 5, runtime: 1, script: 1, test: 2}},
  unresolved: [],
};

function toBase64Utf8(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let binary = '';
  for (const b of bytes) binary += String.fromCharCode(b);
  return btoa(binary);
}

const MOCK_PREVIEW_HTML = '<!doctype html><html><body style="margin:0;background:#111412;color:#e7eaf0;font-family:Microsoft YaHei,sans-serif;display:flex;align-items:center;justify-content:center;height:100vh"><div style="text-align:center"><div style="font-size:20px;font-weight:700">动效预览（mock）</div><div style="margin-top:8px;font-size:12px;opacity:.6">浏览器模式下不运行 Remotion Player</div></div></body></html>';

const reusableAssetPreviewCandidate = {
  candidate_id: 'candidate-e2e-reusable-file',
  project_id: 'anhui-hsr',
  candidate_type: 'style_pack',
  base_style_id: 'culture-ink',
  base_style_version: '1.0.0',
  changes: {summary: '用于验证可复用文件面板'},
  evidence: [{kind: 'qa', summary: '浏览器预览样本'}],
  source_manifest_refs: [],
  status: 'promoted',
  promotion_state: 'promoted',
  promoted_asset_path: 'memory://e2e/reusable-asset.json',
};

const reusableAssetPreviewPack = {
  schema: 'himind.asset-pack.v1',
  id: 'e2e-reusable-pack',
  version: '1.0.0',
  name: '可复用文件预览包',
  resources: [{id: 'template', type: 'json', path: 'template.json', description: '镜头模板'}],
};

const reusableAssetPreviewPackage = {
  pack_id: reusableAssetPreviewPack.id,
  pack_version: reusableAssetPreviewPack.version,
  package_path: 'dist/asset-packages/e2e-reusable-file.hmpack',
  package_sha256: 'e'.repeat(64),
  resource_ids: ['template'],
};

let reusableAssetPreviewPackageBound = false;
let mockBatchQAAttempts = 0;
let mockBatchQACreativeRevision = 3;

const mockSystemProjectFolder = 'C:\\Users\\Demo\\Documents\\HiMind\\创作项目';
let mockProjectFolder = '';

export async function mockCapability<T>(id: string, input: Record<string, unknown>): Promise<T> {
  await new Promise((r) => setTimeout(r, 100));
  const previewMode = typeof window === 'undefined'
    ? ''
    : new URLSearchParams(window.location.search).get('e2e-reusable-asset') ?? '';
  const assetLibraryMode = typeof window === 'undefined'
    ? ''
    : new URLSearchParams(window.location.search).get('e2e-asset-library') ?? '';
  if (assetLibraryMode === '1' || assetLibraryMode === 'empty') {
    const previewBase64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2nWQAAAAASUVORK5CYII=';
    const stylePack = {
      schema: 'himind.asset-pack.v1', id: 'style-editorial-mock', version: '1.0.0', name: '编辑感叙事风格', source: 'workspace',
      resources: [
        {id: 'template', type: 'template', path: 'template', role: 'render-template', runtime: 'browser-code', entry: 'render.mjs'},
        {id: 'preview', type: 'image', path: 'preview/sheet.png', role: 'preview', mime: 'image/png'},
      ],
      tags: ['editorial', 'brand'],
    };
    const mediaPack = {
      schema: 'himind.asset-pack.v1', id: 'hometown-final-mock', version: '1.0.1', name: '故乡成片 · 可复用版本', source: 'workspace',
      description: '从已通过成片检查的视频沉淀，可被其他项目按版本复用。', license: 'original',
      resources: [
        {id: 'media', type: 'video', path: 'media/final.mp4', role: 'final-cut', mime: 'video/mp4', format: 'mp4'},
        {id: 'music', type: 'audio', path: 'media/music.m4a', role: 'music', mime: 'audio/mp4', format: 'm4a'},
        {id: 'preview', type: 'image', path: 'preview/sheet.png', role: 'preview', mime: 'image/png'},
      ],
      tags: ['video', 'media', 'project-artifact'],
    };
    switch (id) {
      case 'media.workbench.asset.list':
        return {items: assetLibraryMode === 'empty' ? [stylePack] : [stylePack, mediaPack], total: assetLibraryMode === 'empty' ? 1 : 2} as T;
      case 'media.workbench.asset.market.list':
        return {assets: []} as T;
      case 'media.workbench.asset.read':
        return {base64: previewBase64} as T;
    }
  }
  const archiveMode = typeof window === 'undefined'
    ? ''
    : new URLSearchParams(window.location.search).get('e2e-video-archive') ?? '';
  if (archiveMode === '1') {
    const archiveNow = new Date().toISOString();
    const archiveCreative = {
      version: 'himind.creative.v1', id: 'creative-video-archive', revision: 7, status: 'draft', title: '视频归档确认验收',
      brief: {goal: '确认已完成任务不会自动写入镜头', audience: '剧情短片用户', platform: 'douyin', duration_seconds: 5, tone: '克制'},
      research: {claims: [], sources: []}, story: {logline: '一段等待确认的镜头'}, characters: {items: []}, scenes: {items: []}, assets: {items: []},
      script: {beats: [{id: 'b1', narration: '画面生成完成，但仍等待确认。', duration_seconds: 5}]},
      storyboard: {shots: [{
        id: 'shot01', shot: '中景', duration_seconds: 5, beat_id: 'b1', provider: 'ai.video', generation_reason: '角色有轻微动作',
        video_job_id: 'job-awaiting-archive', video_job_state: 'succeeded', video_job: {job_id: 'job-awaiting-archive', state: 'succeeded', progress: 100, model: 'video-model', prompt: '麦地黄昏', requested_resolution: '480p', estimated_cost_cny: 1.16},
        generation_manifest: {video_job_id: 'job-awaiting-archive', video_job_state: 'succeeded', model: 'video-model', estimated_cost_cny: 1.16, requested_resolution: '480p'},
        takes: [], asset_refs: [],
      }]},
      production: {aspect: '9:16', duration_seconds: 5, mode: 'code', platform: 'douyin', renderer: 'browser-code'},
      approval: {approved_revision: 0}, links: {}, created_at: archiveNow, updated_at: archiveNow,
    };
    const archiveJob = {job_id: 'job-awaiting-archive', status: 'succeeded', progress: 100, model: 'video-model', outputs: [{path: 'C:/mock/awaiting-archive.mp4', mime_type: 'video/mp4', duration_seconds: 5}]};
    switch (id) {
      case 'media.workbench.project.cleanup.plan':
      return {current_artifact_id: 'mock-current-video', categories: [{id: 'proxies', label: '代理视频缓存', files: 2, bytes: 4096}], total_files: 2, total_bytes: 4096, blockers: []} as T;
    case 'media.workbench.project.cleanup.apply':
      return {state: 'cleaned', removed_files: 2, removed_bytes: 4096, warnings: []} as T;    case 'media.workbench.creative.list':
        return {items: [{id: archiveCreative.id, title: archiveCreative.title, status: 'draft', revision: 7, updated_at: archiveNow}], total: 1, workspace_root: String(input.workspace_root || '')} as T;
      case 'media.workbench.creative.get':
        return {creative: archiveCreative, validation: {valid: true, issues: []}} as T;
      case 'media.job.get':
        return archiveJob as T;
      case 'media.workbench.shot.status':
        return {creative_id: archiveCreative.id, revision: 7, total: 1, items: [{shot_id: 'shot01', provider: 'ai.video', status: 'generated', asset_refs: [], assets: [], mock: false}]} as T;
      case 'media.workbench.shot.providers':
        return {items: [{id: 'ai.video', label: 'AI 视频'}]} as T;
      case 'media.workbench.ai-provider.list':
        return {items: []} as T;
      case 'media.workbench.creative.continuity.audit':
        return {state: 'ready', issues: [], warnings: []} as T;
      case 'media.workbench.shot.identity.preflight':
        return {state: 'ready', blockers: [], warnings: [], identity_context: {character_states: []}} as T;
      case 'media.workbench.project.get':
        return {project: {id: 'archive-project', name: '视频归档确认验收', revision: 1, workspace_root: String(input.workspace_root || '')}, artifacts: [], jobs: [], feedback: [], plan: null, storyboard: null, latest_preview: null, latest_video: null, latest_job: null, project_path: '', workspace_root: String(input.workspace_root || '')} as T;
    }
  }  const batchQAMode = typeof window === 'undefined'
    ? ''
    : new URLSearchParams(window.location.search).get('e2e-batch-qa') ?? '';
  if (batchQAMode === '1') {
    const now = new Date().toISOString();
    const creative = {
      version: 'himind.creative.v1', id: String(input.creative_id || 'creative-batch-qa'), revision: mockBatchQACreativeRevision, status: 'draft', title: '批量镜头检查验收',
      brief: {goal: '恢复旧版已采用镜头的 QA 绑定', audience: '剧情短片用户', platform: 'douyin', duration_seconds: 10, tone: '克制'},
      research: {claims: [], sources: []}, story: {logline: '一枚重复出现的硬币', theme: '记忆'},
      characters: {items: [{id: 'char-lin', name: '林澈'}]}, scenes: {items: [{id: 'scene-control', location: '控制室'}]},
      assets: {items: [{id: 'asset-lin-front', type: 'character_ref', path: 'assets/lin.jpg', status: 'approved'}]},
      script: {beats: [{id: 'b1', narration: '这枚硬币又出现了', duration_seconds: 5}, {id: 'b2', narration: '他决定再走一次', duration_seconds: 5}]},
      storyboard: {shots: [
        {id: 'shot01', shot: '近景', duration_seconds: 5, beat_id: 'b1', scene_id: 'scene-control', character_ids: ['char-lin'], reference_assets: ['asset-lin-front'], selected_take_id: 'take-01', qa_status: mockBatchQAAttempts ? 'passed' : 'failed', takes: [{id: 'take-01', kind: 'video', status: 'selected', path: 'media/shot01.mp4', sha256: 'a'.repeat(64), qa_status: mockBatchQAAttempts ? 'passed' : 'failed', qa: mockBatchQAAttempts ? {passed: true, media_sha256: 'a'.repeat(64)} : {passed: true}}]},
        {id: 'shot02', shot: '中景', duration_seconds: 5, beat_id: 'b2', scene_id: 'scene-control', character_ids: ['char-lin'], reference_assets: ['asset-lin-front'], selected_take_id: 'take-02', qa_status: mockBatchQAAttempts ? 'passed' : 'failed', takes: [{id: 'take-02', kind: 'video', status: 'selected', path: 'media/shot02.mp4', sha256: 'b'.repeat(64), qa_status: mockBatchQAAttempts ? 'passed' : 'failed', qa: mockBatchQAAttempts ? {passed: true, media_sha256: 'b'.repeat(64)} : {passed: true}}]},
      ]},
      production: {aspect: '9:16', duration_seconds: 10, mode: 'code', platform: 'douyin', renderer: 'browser-code', style_pack: 'painted-animation', style_version: '1.0.0'},
      approval: {approved_revision: 0}, links: {project_id: 'batch-qa-project'}, created_at: now, updated_at: now,
    };
    switch (id) {
      case 'media.workbench.project.list':
        return {items: [{id: 'batch-qa-project', name: '批量镜头检查验收', description: '旧版 Take 检查恢复样本', mode: 'code', renderer: 'browser-code', revision: 1, updated_at: now, status: 'draft'}], total: 1, workspace_root: String(input.workspace_root || '')} as T;
      case 'media.workbench.project.get':
        return {project: {id: 'batch-qa-project', name: '批量镜头检查验收', description: '旧版 Take 检查恢复样本', mode: 'code', renderer: 'browser-code', revision: 1, created_at: now, updated_at: now, workspace_root: String(input.workspace_root || '')}, artifacts: [], jobs: [], feedback: [], plan: null, storyboard: null, latest_preview: null, latest_video: null, latest_job: null, project_path: '', workspace_root: String(input.workspace_root || '')} as T;
      case 'media.workbench.creative.list':
        return {items: [{id: 'creative-batch-qa', title: '批量镜头检查验收', status: 'draft', revision: mockBatchQACreativeRevision, updated_at: now, project_id: 'batch-qa-project'}], total: 1, workspace_root: String(input.workspace_root || '')} as T;
      case 'media.workbench.creative.get':
        return {creative, validation: {valid: true, issues: []}} as T;
      case 'media.workbench.creative.save':
        return {state: 'saved', creative, validation: {valid: true, issues: []}} as T;
      case 'media.workbench.creative.materialize':
        return {state: 'materialized', creative, project: {id: 'batch-qa-project'}} as T;
      case 'media.workbench.shot.qa-batch':
        mockBatchQAAttempts += 1;
        if (mockBatchQAAttempts === 1) return {state: 'blocked', checked_count: 0, results: [], blockers: [{code: 'TAKE_QA_FAILED', message: '模拟：第 2 个镜头检查失败，请重试。'}]} as T;
        mockBatchQACreativeRevision += 1;
        return {state: 'ready', checked_count: 2, results: [{shot_id: 'shot01', status: 'passed'}, {shot_id: 'shot02', status: 'passed'}], blockers: [], creative: {...creative, revision: mockBatchQACreativeRevision, updated_at: new Date().toISOString()}} as T;
      case 'media.workbench.timeline.get':
        return {state: 'missing', project_id: 'batch-qa-project', timeline: null, blockers: []} as T;
      case 'media.workbench.atelier.canvas.get':
        return {canvas: {schema: 'himind.atelier-canvas.v1', version: 1, viewport: {x: 0, y: 0, zoom: 1}, nodes: [], edges: [], notes: []}, objects: {script_beats: [], scenes: [], shots: creative.storyboard.shots, asset_anchors: [], candidates: [], sources: []}, proposals: []} as T;
      case 'media.workbench.creative.continuity.audit':
        return {state: 'ready', issues: [], warnings: [], checked_at: new Date().toISOString()} as T;
    }
  }
  if (previewMode === 'metadata' || previewMode === 'available' || previewMode === 'missing') {
    const previewAsset = {
      id: 'asset-e2e-reusable-file',
      version: '1.0.0',
      candidate_id: reusableAssetPreviewCandidate.candidate_id,
      source_project_id: 'anhui-hsr',
    };
    switch (id) {
      case 'media.workbench.asset.list':
        return {items: [reusableAssetPreviewPack], total: 1} as T;
      case 'media.workbench.asset.market.list':
        return {assets: []} as T;
      case 'media.workbench.candidate.list':
        return {items: [reusableAssetPreviewCandidate], total: 1, workspace_root: String(input.workspace_root || '')} as T;
      case 'media.workbench.candidate.get':
        return {candidate: reusableAssetPreviewCandidate} as T;
      case 'media.workbench.reusable-asset.list':
        return {items: previewMode === 'missing' ? [] : [previewAsset], total: previewMode === 'missing' ? 0 : 1} as T;
      case 'media.workbench.reusable-asset.resolve':
        return previewMode === 'available' || reusableAssetPreviewPackageBound
          ? {state: 'resolved', payload_state: 'package_available', payload: reusableAssetPreviewPackage, blockers: []} as T
          : {state: 'resolved', payload_state: 'metadata_only', blockers: []} as T;
      case 'media.workbench.asset.pack':
        return {valid: true, package_sha256: reusableAssetPreviewPackage.package_sha256, issues: []} as T;
      case 'media.workbench.reusable-asset.bind-payload':
        reusableAssetPreviewPackageBound = true;
        return {state: 'bound', blockers: []} as T;
      case 'media.workbench.reusable-asset.materialize':
        return {state: 'materialized', materialized_path: `assets/reusable/${String(input.asset_id)}@${String(input.version)}`} as T;
      case 'media.workbench.reusable-asset.uses':
        return {
          items: [{
            state: 'verified',
            record: {
              asset_id: 'asset-e2e-reusable-file',
              asset_version: '1.0.0',
              project_id: String(input.project_id || ''),
            },
          }],
        } as T;
      case 'media.workbench.project.list':
        return {
          items: projects.map((project) => ({
            id: project.project.id,
            name: project.project.name,
            template_id: project.project.template_id,
            style_id: project.project.style_id,
            revision: project.project.revision,
            updated_at: project.project.updated_at,
            status: project.project.status,
            workspace_root: String(input.workspace_root || ''),
          })),
          total: projects.length,
          workspace_root: String(input.workspace_root || ''),
        } as T;
      default:
        break;
    }
  }
  switch (id) {
    case 'media.workbench.project.list':
      return {
        items: projects.map((p) => ({
          id: p.project.id, name: p.project.name, template_id: p.project.template_id,
          style_id: p.project.style_id, revision: p.project.revision,
          updated_at: p.project.updated_at, status: p.project.status,
        })),
        total: projects.length, workspace_root: 'D:/develop/video-flow（示例）',
      } as T;
    case 'media.workbench.project.get': {
      const found = projects.find((p) => p.project.id === input.project_id);
      if (!found) throw new Error('project not found');
      return found as T;
    }
    case 'media.workbench.creative.list':
      return {
        items: [
          {id: 'creative-mock-1', title: '安徽高铁网络创作脉络', status: 'materialized', revision: 3, updated_at: now, project_id: 'anhui-hsr'},
          {id: 'creative-mock-2', title: '多镜头叙事练习', status: 'approved', revision: 1, updated_at: now, project_id: 'storyboard-demo'},
        ],
        total: 2,
        workspace_root: String(input.workspace_root || ''),
      } as T;
    case 'media.workbench.creative.get': {
      const creativeId = String(input.creative_id || 'creative-mock-1');
      const summary = creativeId === 'creative-mock-2'
        ? {id: creativeId, title: '多镜头叙事练习', project_id: 'storyboard-demo', revision: 1}
        : {id: creativeId, title: '安徽高铁网络创作脉络', project_id: 'anhui-hsr', revision: 3};
      return {
        creative: {
          version: 'himind.creative.v1',
          id: summary.id,
          revision: summary.revision,
          status: summary.project_id ? 'materialized' : 'draft',
          title: summary.title,
          brief: {goal: '用 18 秒解释安徽高铁网络如何形成。', audience: '泛知识用户', platform: 'douyin', duration_seconds: 18, tone: '克制、清晰'},
          research: {claims: [{claim: '安徽实现市市通高铁'}], sources: [{url: 'https://example.com'}]},
          story: {logline: '一条铁路线串起一座城市群', synopsis: '从合宁客专到市市通高铁', theme: '连接', tone: '克制', world_rules: ['现实世界'], episode_arc: ['引出', '展开', '收束']},
          characters: {items: [{id: 'char1', name: '林澈', role: '讲解者', appearance: '短发青年', wardrobe: '深蓝夹克', personality: '冷静', voice_profile: {provider: 'piper', voice: 'zh_CN-huayan-medium'}, reference_assets: ['asset-char1-front'], status: 'approved'}]},
          scenes: {items: [{id: 'scene1', location: '高铁站台', time_of_day: '清晨', character_ids: ['char1'], action: '看向驶来的列车', dialogue: [{character_id: 'char1', text: '一座城市，如何被一条线连接？', emotion: '好奇', duration_seconds: 4}], mood: '开阔', duration_seconds: 18}]},
          assets: {items: [{id: 'asset-char1-front', type: 'character_ref', path: 'assets/char1/front.png', source: 'generated', license: 'original', character_id: 'char1', status: 'approved'}]},
          script: {beats: [{id: 'b1', narration: '从一条线到一张网', duration_seconds: 4}]},
          storyboard: {shots: [{id: 's1', shot: 'route-growth', duration_seconds: 18}]},
          production: {style_pack: 'tech-blue', style_version: '1.1.0', mode: 'remotion', data: {scenes: []}},
          approval: {approved_revision: summary.revision},
          links: {project_id: summary.project_id},
          created_at: now,
          updated_at: now,
        },
        validation: {valid: true, issues: []},
      } as T;
    }
    case 'media.workbench.constraint.list':
      return constraints as T;
    case 'media.workbench.preview.player':
      return {artifact: {artifact_id: 'mock-preview-player', kind: 'preview/player'}} as T;
    case 'media.workbench.artifact.read':
      return {artifact: {artifact_id: input.artifact_id}, size: MOCK_PREVIEW_HTML.length, base64: toBase64Utf8(MOCK_PREVIEW_HTML)} as T;
    case 'media.workbench.catalog.list':
      return {
        templates: [
          ...mockShotTemplates,
          {id: 'leaderboard-tech', family: 'leaderboard', name: '排行榜 · 科技蓝', status: 'ready'},
          {id: 'storyboard', family: 'storyboard', name: '多镜头成片', status: 'ready', duration_seconds: 14},
          {id: 'gdp-map-story', family: 'map-story', name: '地图数据故事', status: 'placeholder'},
        ],
        styles: [{id: 'tech-blue', name: '科技蓝'}, {id: 'culture-ink', name: '徽墨'}],
        adapters: [{id: 'remotion'}, {id: 'hyperframes'}],
      } as T;
    case 'media.workbench.project.location.set':
      mockProjectFolder = String(input.workspace_root || '');
      return {path: mockProjectFolder || mockSystemProjectFolder, system_path: mockSystemProjectFolder, configured: !!mockProjectFolder} as T;
    case 'media.workbench.project.location':
      return {path: input.workspace_root || mockProjectFolder || mockSystemProjectFolder, system_path: mockSystemProjectFolder, configured: !!mockProjectFolder} as T;
    case 'media.workbench.template.schema': {
      const templateId = String(input.template_id ?? '');
      const template = mockShotTemplates.find((item) => item.id === templateId);
      if (!template) throw new Error(`mock 未实现镜头: ${templateId}`);
      const defaults: Record<string, Record<string, unknown>> = {
        'big-number': {value: 2972, unit: '公里', label: '安徽高铁总里程', delta: '+12.4%'},
        compare: {unit: '亿元', left: {label: '合肥', value: 12674}, right: {label: '芜湖', value: 5121}, verdict: '合肥约为芜湖的 2.5 倍'},
        quote: {text: '交通运输是国民经济的基础性、先导性、战略性产业。', author: '《交通强国建设纲要》', role: '2019'},
        composition: {unit: '亿元', total_label: '文旅消费', categories: [{label: '交通', value: 2860}, {label: '住宿', value: 2450}]},
        flow: {conclusion: '一条流水线，从想法到成片', steps: [{label: '洞察'}, {label: '脚本'}]},
        timeline: {unit: '年', events: [{year: 2008, title: '合宁客专开通'}, {year: 2025, title: '市市通高铁'}]},
        choropleth: {geo: {$ref: 'plugin:catalog/data/geo/anhui-cities.geojson'}, values: {}},
        'bar-race': {unit: '亿元', years: {start: 2015, end: 2025}, items: []},
        'route-growth': {region: {name: '安徽省'}, lines: [], totalMileage: 0},
      };
      return {template, schema: null, default_data: defaults[templateId] ?? {}} as T;
    }
    case 'media.workbench.audio.catalog':
      return {
        providers: [
          {id: 'piper', name: 'Piper 离线神经 TTS', available: true, network: false, offline: true, license: 'MIT', runtime: {
            id: 'piper', version: '2023.11.14-2', installed: true, license: 'MIT',
            voices: [
              {id: 'zh_CN-huayan-medium', name: '华言 · 女声', language: 'zh-CN', quality: 'medium', license: '数据集许可未知（仅开发/演示）', commercial_use: false, demo_only: true, available: true, note: 'mock'},
              {id: 'zh_CN-chaowen-medium', name: '超文 · 男声', language: 'zh-CN', quality: 'medium', license: 'CC0', commercial_use: true, available: false, note: 'mock'},
            ],
          }},
          {id: 'windows-sapi', name: 'Windows SAPI', available: false, network: false, offline: true, license: 'system'},
        ],
        voices: [],
        bgm_presets: [
          {id: 'documentary-drone', name: '纪录片低频', description: '克制的低频铺底', license: 'generated-original', loop: true},
          {id: 'hopeful-pulse', name: '希望脉冲', description: '未来与能源主题', license: 'generated-original', loop: true},
        ],
        defaults: {provider: 'piper', voice: 'zh_CN-huayan-medium', rate: 4, volume: 100, bgm_preset: 'documentary-drone', voice_gain_db: 0, bgm_gain_db: -20, ducking: true},
        warnings: [],
      } as T;
    case 'media.workbench.audio.status':
      return {state: 'missing', creative_id: input.creative_id} as T;
    case 'media.workbench.audio.runtime.install':
      return {state: 'ready', runtime: {id: 'piper', version: '2023.11.14-2', installed: true, license: 'MIT', voices: []}} as T;
    case 'media.workbench.audio.build':
      return {state: 'ready', warnings: [], manifest: {
        version: 'himind.audio-manifest.v1', creative_id: input.creative_id, voice_provider: 'piper', voice: 'zh_CN-huayan-medium',
        voice_license: '数据集许可未知（仅开发/演示）', commercial_voice: false, rate: 4, bgm_preset: 'documentary-drone',
        bgm_gain_db: -20, voice_gain_db: 0, ducking: true, duration_seconds: Number(input.duration_seconds) || 72,
        clips: [{beat_id: 'b1', voice: 'zh_CN-huayan-medium', duration_seconds: 4.8, effective_duration_seconds: 4.8}],
        subtitles: [{start: 0, end: 4.8, text: 'mock 字幕', beat_id: 'b1'}],
        bgm: {id: 'documentary-drone', name: '纪录片低频', license: 'generated-original', duration_seconds: 72},
        mix_path: '.himind-media/creatives/mock/audio/mix.m4a',
        qa: {ok: true, status: 'passed', duration_seconds: 72, integrated_lufs: -16.2, true_peak_dbtp: -2.4, max_volume_db: -2.5},
      }} as T;
    case 'media.workbench.audio.attach':
      return {state: 'ready', attached_path: 'mock/input/data.json', subtitles: []} as T;
    case 'media.workbench.audio.align':
      return {state: 'ready', word_count: 0, words: []} as T;
    case 'media.workbench.audio.subtitle.from-alignment':
      return {state: 'ready', subtitles: []} as T;
    case 'media.workbench.audio.qa':
      return {qa: {ok: true, status: 'passed', duration_seconds: 72, integrated_lufs: -16.2, true_peak_dbtp: -2.4, max_volume_db: -2.5}} as T;
    case 'media.workbench.timeline.get':
      return {state: 'missing', project_id: String(input.project_id || ''), timeline: null, blockers: []} as T;
    case 'media.workbench.quality.artifact.record':
      return {state: 'recorded', artifact: {artifact_id: String(input.artifact_id || ''), quality_status: 'warning', quality_report: {ok: true, warnings: ['mock warning']}}, quality: {ok: true, checks: [{id: 'freeze', status: 'warning', detail: '检测到 1 个静帧区间'}], warnings: ['检测到 1 个静帧区间']}} as T;
    case 'media.workbench.asset.media-pack.create': {
      const packID = String(input.pack_id || 'media-asset-pack');
      if (packID.includes('blocked')) {
      }
      return {
        state: 'created',
        pack: {id: packID, version: String(input.version || '1.0.0'), name: String(input.name || '媒体资产包')},
        pack_path: `asset-packs/${packID}/${String(input.version || '1.0.0')}`,
        source_sha256: 'mock-sha256',
      } as T;
    }
    default:
      throw new Error(`mock 未实现能力: ${id}`);
  }
}
