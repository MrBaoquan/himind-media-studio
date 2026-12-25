export interface ProjectSummary {
  id: string;
  owner_account_id?: string;
  album_id?: string;
  default_cover?: ProjectCoverReference;
  default_delivery_preset?: string;
  project_link_state?: 'linked' | 'missing';
  removal_kind?: 'folder' | 'records' | 'link';
  can_delete_linked_project?: boolean;
  has_timeline?: boolean;
  activity_at?: string;
  library_media?: {
    display_name?: string;
    state: 'empty' | 'available' | 'history' | 'current';
    artifact_id?: string;
    cover_id?: string;
    working_draft?: boolean;
    published?: boolean;
    latest_export?: ExportedFiles;
  };
  name: string;
  naming_policy_version?: string;
  description?: string;
  creative_brief?: string;
  template_id?: string;
  style_id?: string;
  mode?: 'template' | 'code' | string;
  renderer?: string;
  style_pack?: string;
  style_version?: string;
  source_dir?: string;
  entry?: string;
  source_hash?: string;
  preview_status?: string;
  determinism_status?: string;
  determinism_hash?: string;
  duration_seconds?: number;
  revision: number;
  updated_at: string;
  created_at?: string;
  workspace_root?: string;
  status?: string;
  source_creative_id?: string;
  source_creative_revision?: number;
}

export interface ProjectList {
  items: ProjectSummary[];
  total: number;
  workspace_root: string;
  accounts?: ProjectAccountSpace[];
}

export type ProjectCoverReference = {
  template_id: string;
  pack_id?: string;
  pack_version?: string;
  pack_content_sha256?: string;
  style_id?: string;
  brand_id?: string;
  template_sha256?: string;
  engine_version?: string;
};
export type ProjectFolder = {id: string; name: string; workspace_root: string; default_cover?: ProjectCoverReference};
export type DeliveryNaming = {work_title: string; edition_name?: string};
export type NamingPattern = '' | 'title' | 'title_edition' | 'title_date';
export type EditingProfile = {
  account: string; account_id: string;
  style?: {id: string; version: string; selection_name?: string};
  defaults: {naming_pattern?: NamingPattern; planning_seconds?: number; flexible_duration?: boolean; text_overlays?: boolean; burn_subtitles?: boolean;
    music?: string; grade?: {name: string; sha256: string}};
};
export type ProjectAccountSpace = ProjectFolder & {naming_pattern?: NamingPattern; editing_profile?: EditingProfile; albums: ProjectFolder[]; default_delivery_preset?: string};

/**
 * Recipe 是「一条视频」的完整输入文档。
 *
 * 注意 data 的类型：**故意不写任何题材字段**。
 * 创作台不认识 lines / items / media —— 那是模板的事。
 * 外壳只处理通用部分：版本引用、画布、安全区、时长、文案。
 */
export interface Recipe {
  template_id: string;
  template_version?: string;
  style_id: string;
  style_version?: string;
  adapter?: string;
  title?: string;
  subtitle?: string;
  period?: string;
  unit?: string;
  source?: string;
  duration_seconds: number;
  canvas: {width: number; height: number; fps: number};
  safe_area?: {top: number; right: number; bottom: number; left: number};
  style_tokens?: Record<string, unknown>;
  data?: Record<string, unknown>;
}

export interface FeedbackEntry {
  id: string;
  category: string;
  feedback: string;
  accepted?: boolean;
  status?: string;
  status_note?: string;
  resolved_at?: string;
  created_at: string;
}

export interface CoverOutput {
  width: number;
  height: number;
  path: string;
  sha256?: string;
  size?: number;
}

export interface CoverMetadata {
  pack_id?: string;
  pack_version?: string; pack_content_sha256?: string;
  style_id?: string;
  brand_id?: string;
  template_sha256?: string;
  engine_version?: string;
  schema?: string;
  state?: 'draft' | 'approved' | 'stale' | string;
  video_artifact_id: string;
  timeline_revision: number;
  timeline_sha256: string;
  source_time_ms: number;
  template_id: string;
  title: string;
  detail?: string;
  copy_sha256?: string;
  title_safe_score: number;
  focus_x?: number;
  focus_y?: number;
  outputs: CoverOutput[];
}

export interface DeliveryVideoSpec {
  preset: string;
  width: number;
  height: number;
  timebase: {num: number; den: number};
  burn_subtitles: boolean;
}

export type ExportedFiles = {
  video_id: string;
  video_path: string;
  cover_path?: string;
};

export type DeliveryPublication = {
  state: string;
  published_path?: string;
  published_at?: string;
  cover_outputs?: {path: string}[];
};

export interface Artifact {
  display_name?: string;
  resolved_naming?: DeliveryNaming;
  artifact_id: string;
  publications?: DeliveryPublication[];
  render_draft_job_id?: string;
  delivery_spec?: DeliveryVideoSpec;
  kind: string;
  title?: string;
  role?: 'source' | 'delivery' | 'media' | 'artifact' | 'cover' | string;
  path: string;
  size: number;
  sha256: string;
  project_id?: string;
  renderer?: string;
  lineage?: ArtifactLineage;
  ready: boolean;
  quality_status?: string;
  cover?: CoverMetadata;
  quality_report?: {
    evidence?: Array<{kind:string; seconds:number; region:string; thumbnail?:string}>;
    ok?: boolean;
    warnings?: string[];
    checks?: Array<{id: string; status: string; level?: string; detail?: string}>;
    findings?: Array<{code: string; message: string; remediation?: string; stage?: string}>;
  };
  created_at: string;
}

export interface ArtifactLineage {
  timeline_revision?: number;
  timeline_sha256?: string;
  project_revision?: number;
  source_hash?: string;
  source_creative_id?: string;
  source_creative_revision?: number;
  source_creative_hash?: string;
  renderer_input_contract_id?: string;
  renderer_input_contract_version?: string;
  renderer_input_projection?: string;
  renderer_input_data_sha256?: string;
  renderer_input_validation?: string;
}

export interface Job {
  job_id: string;
  status: string;
  progress: number;
  message?: string;
  stage?: string;
}

export interface ProjectDetail {
  delivery_bundle?: {state: string};
  project: ProjectSummary & {recipe?: Recipe};
  mode?: 'template' | 'code' | string;
  storyboard?: string;
  feedback?: FeedbackEntry[];
  plan?: VideoPlan | null;
  brief?: NonNullable<VideoPlan['brief']> | null;
  jobs?: Job[];
  artifacts?: Artifact[];
  latest_job?: Job | null;
  latest_video?: Artifact | null;
  latest_preview?: Artifact | null;
}

export interface ConstraintRule {
  code: string;
  level: 'error' | 'warn' | 'gate' | 'info' | string;
  stage: string;
  message: string;
  enforced_by: {kind: string; id: string};
  resolved?: boolean;
  detail?: string;
}

export interface DurationAuditFact {
  source_id: string;
  label: string;
  seconds: number;
  available: boolean;
  detail?: string;
}

export interface DurationAuditConflict {
  source_id: string;
  label: string;
  seconds: number;
  delta_seconds: number;
}

export interface ProjectDurationAudit {
  state: 'ok' | 'conflict' | 'partial' | string;
  blocking: boolean;
  canonical_seconds: number;
  tolerance_seconds: number;
  facts: DurationAuditFact[];
  conflicts: DurationAuditConflict[];
  reason: string;
  project_id?: string;
  project_revision?: number;
  creative_id?: string;
  creative_revision?: number;
}
export interface ConstraintPayload {
  constraints: {id: string; version: string; rules: ConstraintRule[]};
  resolved: ConstraintRule[];
  summary: {
    rules: number;
    resolved: number;
    unresolved: number;
    by_level: Record<string, number>;
    by_kind: Record<string, number>;
  };
  unresolved: string[];
}
/** 模板目录项。Storyboard 编辑器只消费这里声明的 storyboard_* 字段。 */
export interface CatalogOption {
  id: string;
  name?: string;
  status?: string;
  family?: string;
  composition?: string;
  duration_seconds?: number;
  data_contract?: string;
  storyboard_shot?: boolean;
  storyboard_order?: number;
}

/** template.schema 的返回：契约 + 新建镜头时的最小示例数据。 */
export interface TemplateSchemaPayload {
  template: CatalogOption;
  schema?: Record<string, unknown> | null;
  default_data?: Record<string, unknown>;
}
/** Plan 是 AI 与确定性执行之间的规划契约。 */
export interface PlanKeyPoint {
  claim_id?: string;
  claim: string;
  evidence_ref?: string;
  evidence_refs?: string[];
}

export interface PlanShot {
  id?: string;
  shot: string;
  role?: string;
  duration_seconds: number;
  beat_id?: string;
  claim_refs?: string[];
  data_binding?: string;
  rationale?: string;
  title?: string;
  subtitle?: string;
}

export interface VideoPlan {
  version: string;
  brief?: {
    goal?: string;
    audience?: string;
    platform?: string;
    duration_seconds?: number;
    tone?: string;
    must_include?: string[];
    must_avoid?: string[];
    data_refs?: string[];
  };
  narrative?: {
    thesis?: string;
    structure?: string;
    key_points?: PlanKeyPoint[];
    required_data?: string[];
    constraints?: string[];
    risk_notes?: string[];
  };
  storyboard?: {shots?: PlanShot[]};
  presentation?: {
    title?: string;
    subtitle?: string;
    source?: string;
    style_id?: string;
    transition_frames?: number;
  };
}

export interface AssetResource {
  id: string;
  type: string;
  path: string;
  format?: string;
  mime?: string;
  role?: string;
  runtime?: string;
  entry?: string;
  description?: string;
  source_manifest_refs?: string[];
}

export interface AssetPack {
  schema: string;
  id: string;
  version: string;
  name: string;
  description?: string;
  license?: string;
  resources: AssetResource[];
  provenance?: Record<string, any>;
  quality?: Record<string, any>;
  permissions?: Record<string, any>;
  entrypoints?: Array<{id: string; resource: string; runtime: string; entry: string}>;
  consumers?: string[];
  tags?: string[];
  path?: string;
  source?: string;
  installed?: boolean;
  install_path?: string;
}

export interface AssetMarketEntry {
  id: string;
  name?: string;
  version: string;
  file_name: string;
  file_size: number;
  sha256: string;
  download_url: string;
  license?: string;
  status?: string;
  tags?: string[];
  installed?: boolean;
  installed_version?: string;
  update_available?: boolean;
}

export interface AssetMarket {
  schema: string;
  name?: string;
  version?: string;
  repository?: string;
  assets: AssetMarketEntry[];
  total: number;
}


/** 创意开发阶段的创作需求包。 */
export interface CreativeSummary {
  id: string;
  title: string;
  status: string;
  revision: number;
  updated_at: string;
  project_id?: string;
  approved_revision?: number;
  production?: Record<string, any>;
}

export interface CreativePackage {
  creation_template?: {id: string; pack_id: string; version: string; content_sha256: string};
  creation_style?: {asset: {id: string; pack_id: string; version: string; content_sha256: string}; visual: Record<string, unknown>};
  copy?: Record<string, any>;
  origin?: Record<string, any>;
  version: string;
  id: string;
  revision: number;
  status: string;
  title: string;
  brief: Record<string, any>;
  directions?: Array<Record<string, any>>;
  selected_direction_id?: string;
  treatment?: Record<string, any>;
  research: Record<string, any>;
  story: Record<string, any>;
  characters: Record<string, any>;
  scenes: Record<string, any>;
  assets: Record<string, any>;
  asset_anchors?: Record<string, any>;
  script: Record<string, any>;
  script_review?: Record<string, any>;
  creative_feedback?: Array<Record<string, any>>;
  storyboard: Record<string, any>;
  storyboard_grid?: Record<string, any>;
  atelier_canvas?: Record<string, any>;
  production: Record<string, any>;
  approval: Record<string, any>;
  links: Record<string, any>;
  created_at: string;
  updated_at: string;
}

export interface CreativeList {
  items: CreativeSummary[];
  total: number;
  workspace_root: string;
}

export interface CreativeValidation {
  valid: boolean;
  issues: Array<{code: string; stage: string; message: string; remediation?: string}>;
}

/** 镜头生产方式：程序化、AI 图片、AI 视频、素材库等。 */
export interface ShotProvider {
  id: string;
  name: string;
  kind: string;
  source?: string;
  description?: string;
  cost_tier?: string;
  latency_tier?: string;
  network?: boolean;
  builtin?: boolean;
  available?: boolean;
  requires_pack?: string;
  capability?: string;
  requires_service?: string;
  async?: boolean;
  inputs?: string[];
  outputs?: string[];
}

export interface TimelinePlanShot {
  id: string;
  beat_id?: string;
  duration_seconds: number;
  provider: string;
  provider_name?: string;
  provider_kind?: string;
  provider_source?: string;
  capability?: string;
  requires_service?: string;
  async?: boolean;
  available?: boolean;
  technique?: string;
  prompt?: string;
  status?: string;
  fallback_provider?: string;
}

export interface TimelinePlan {
  creative_id: string;
  revision: number;
  title?: string;
  duration_seconds: number;
  target_duration_seconds?: number;
  shots: TimelinePlanShot[];
  coverage: Record<string, number>;
  blockers: Array<{code: string; message: string; remediation?: string}>;
  warnings: Array<{code: string; message: string; remediation?: string}>;
  state: string;
}

export interface ShotProduceAsset {
  shot_id: string;
  provider: string;
  path: string;
  sha256?: string;
  size?: number;
  mock?: boolean;
  kind?: string;
  preview_data_url?: string;
}

export interface ShotStatusItem {
  shot_id: string;
  provider?: string;
  status?: string;
  asset_refs?: string[];
  assets?: Array<{path: string; exists: boolean; kind?: string; size?: number; preview_data_url?: string}>;
  mock?: boolean;
}

export interface ShotStatusResult {
  creative_id: string;
  revision: number;
  items: ShotStatusItem[];
  total: number;
}

export interface ShotProduceResult {
  state: string;
  mode?: string;
  assets?: ShotProduceAsset[];
  blockers?: Array<{code: string; message: string; remediation?: string}>;
  warnings?: Array<{code: string; message: string; remediation?: string}>;
}


/** Agent 本机异步视频任务；媒体仅以路径和元数据返回，避免进入模型上下文。 */
export interface MediaVideoTask {
  job_id: string;
  capability?: string;
  service_id?: string;
  provider?: string;
  model?: string;
  status: 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled';
  progress?: number;
  outputs?: Array<{
    media_id?: string;
    path: string;
    mime_type?: string;
    size_bytes?: number;
    duration_seconds?: number;
    width?: number;
    height?: number;
    cover_path?: string;
  }>;
  error?: string;
  message?: string;
  timeout?: boolean;
  hint?: string;
}

export interface MediaVideoGenerateResult extends MediaVideoTask {}
