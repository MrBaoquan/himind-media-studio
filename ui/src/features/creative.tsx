import {useEffect, useImperativeHandle, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent} from 'react';
import {ThemeToggle} from '../theme';
import {CreativeConversation, creativeConversationSDK, type CreativeConversationProposal} from './creative-conversation';
import {CreativeCopyEditor, MontageWorkspace} from './creative-copy';
import {isCodeAnimationCreative} from '../utils/creative-intent';
import {useConfirm} from '../components/confirm-dialog';
import {keepTaskActionVisible, useShotEditorModal} from '../components/use-shot-editor-modal';
import {CreationLibrary} from './creation-library';
import type {StyleContext, StyleConversationReference} from './style-conversation';
import {ShotTakePreview} from '../components/shot-take-preview';
import {shotTakeMedia, shotTakeVersionLabel} from '../utils/shot-take-media';
import {LocalDraftRecovery, useLocalDraft} from '../components/local-draft-recovery';
import {draftStorageKey} from '../utils/local-draft';
import {factCoverage, sourceCoverage} from '../utils/atelier-review-model';
import {assignScenesToBeats, duplicateNarrationGroups, durationDecisionRecord, durationDecisionSummary, mergeReviewIssueDrafts, missingShotDraft, missingShotPlan, sceneAssignmentCoverage, sceneBeatCoverage, scriptDurationDecision, scriptReviewIssueDraft, scriptReviewQueue, shotGenerationBatchPreflight, shotGenerationConfirmation, shotGenerationConfirmationState, shotGenerationGate, shotGenerationReadiness, shotGenerationScopeGate, type ShotGenerationGate, type ScriptDurationAction} from '../utils/creative-script-model';
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  BookOpen,
  Bot,
  Box,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  Clapperboard,
  Copy,
  FileText,
  FlaskConical,
  FolderKanban,
  GitBranch,
  History,
  Lightbulb,
  Link2,
  Loader2,
  MapPin,
  MessageSquare,
  Music2,
  Palette,
  PanelLeft,
  PanelRight,
  Plus,
  RefreshCw,
  Save,
  Scissors,
  Search,
  ShieldCheck,
  Sparkles,
  Target,
  Trash2,
  Users,
  Wand2,
  X,
} from 'lucide-react';
import {bytesToBlob, callCapability, readArtifact, readPreviewFile} from '../api/capability';
import {friendlyError, humanizeQualityStatus, humanizeStyle} from '../utils/userFacing';
import {
  failedOutputStyleAudit,
  prepareOutputStyleAudit,
  presentOutputStyleAudit,
  projectOutputStyleAudit,
  resolveStyleGenerationReference,
  validateOutputStyleAuditDocument,
  validateOutputStyleAuditProfile,
} from '../utils/style-transfer-generation';
import {
  clearPendingShotImage,
  composeShotImagePrompt,
  createOrAttachShotImage,
  makePendingShotImage,
  pendingShotImageMatchesRequest,
  pendingShotImageStorageKey,
  readPendingShotImage,
  SHOT_IMAGE_SIZE,
  shotImageRequestFingerprint,
  writePendingShotImage,
  type PendingShotImage,
} from '../utils/shot-image-generation';
import {retryCapacity} from '../utils/capability-retry';
import {clearStyleSampleVideo, replaceStyleSampleVideo, type StyleSampleVideo} from '../utils/style-sample-video';
import {emptyStyleManualReviewDraft, styleManualReviewProjection, type StyleManualReview, type StyleManualReviewDraft} from '../utils/style-manual-review';
import {continuityRetakeState} from '../utils/continuity-retake';
import {shotJobQueue, videoArchiveRecoveryState, videoJobShouldPoll, videoJobTake} from '../utils/video-job-reconciliation';
import {CREATIVE_PATH_PRESETS, creativePathPresetFields, crossTypeEvidenceFor, crossTypeReadinessSummary, emptyCreativePathDraft, findCreativePathPreset, getCreativePathPreset, type CreativePathID} from '../utils/creative-path-presets';
import {ShotTable} from './shot-list';
import {StoryboardGridView} from './storyboard-grid';
import {AtelierCanvas} from './atelier-canvas';
import {creativeObjectKey, creativeObjectRefForScene, creativeObjectRefForShot, type CreativeObjectRef} from './cross-view-selection';
import type {CanvasAgentPlanDraft} from './canvas-agent-plan';
import type {CanvasCropAspect} from './atelier-production-chain';
import {productionCanvasV2Document} from '../utils/production-canvas-document';
import {canvasV2DocumentFromLegacyView, canvasV2NodeFromLegacyNode, canvasV2ToLegacyView} from '../utils/canvas-v2-adapter';
import {placeCanvasNodeWithoutOverlap} from '../utils/canvas-placement';
import {jsonEqual} from '../utils/json-equal';
import {AudioPanel} from './audio-panel';
import {CharacterImage, CharacterLibraryPanel} from './character-library';
import {DramaSeriesPanel} from './drama-series-panel';
import {AiCreationBar} from './ai-creation-bar';
import {CreativeDraftPreview, type CreativeAIDraftPlan} from './creative-draft-preview';
import type {CreativeList, CreativePackage, CreativeSummary, CreativeValidation, MediaVideoGenerateResult, MediaVideoTask, ProjectDetail, ShotProduceAsset, ShotProvider, ShotStatusResult, TimelinePlan} from '../types';

type TabID = 'brief' | 'directions' | 'story' | 'series' | 'characters' | 'scenes' | 'research' | 'script' | 'review' | 'reference' | 'storyboard' | 'atelier' | 'assets' | 'asset_anchors' | 'production';
type InspectorTabID = 'logic' | 'sources' | 'versions' | 'plan';

const INSPECTOR_TABS: Array<{id: InspectorTabID; label: string}> = [
  {id: 'logic', label: '结构'},
  {id: 'sources', label: '来源'},
  {id: 'versions', label: '版本'},
  {id: 'plan', label: '镜头'},
];

const CREATIVE_PATH_ICONS: Record<CreativePathID, any> = {mv: Music2, drama: Clapperboard, explainer: FlaskConical, source_cut: Scissors, style_transfer: Palette};

const TABS: Array<{id: TabID; label: string; icon: any}> = [
  {id: 'brief', label: '需求', icon: FileText},
  {id: 'directions', label: '创意', icon: Lightbulb},
  {id: 'story', label: '故事设定', icon: BookOpen},
  {id: 'series', label: '剧集', icon: Clapperboard},
  {id: 'characters', label: '角色库', icon: Users},
  {id: 'scenes', label: '场景', icon: MapPin},
  {id: 'research', label: '资料与来源', icon: FlaskConical},
  {id: 'script', label: '脚本', icon: MessageSquare},
  {id: 'review', label: '交付检查', icon: ShieldCheck},
  {id: 'reference', label: '参考视频', icon: Search},
  {id: 'storyboard', label: '分镜', icon: Clapperboard},
  {id: 'atelier', label: '创作画布', icon: GitBranch},
  {id: 'assets', label: '素材', icon: Box},
  {id: 'asset_anchors', label: '资产锚点', icon: Target},
  {id: 'production', label: '制作设置', icon: Sparkles},
];

type CreativePhaseID = 'definition' | 'narrative' | 'visual' | 'delivery';

type CreativePhaseDefinition = {
  id: CreativePhaseID;
  label: string;
  description: string;
  icon: any;
  tabs: TabID[];
  canvasEntry?: boolean;
};

const CREATIVE_PHASES: CreativePhaseDefinition[] = [
  {id: 'definition', label: '定义', description: '明确目标、受众与创意方向', icon: FileText, tabs: ['brief', 'directions']},
  {id: 'narrative', label: '叙事', description: '建立故事、角色、场景、来源与脚本', icon: BookOpen, tabs: ['story', 'series', 'characters', 'scenes', 'research', 'script']},
  {id: 'visual', label: '视觉', description: '准备参考、分镜、素材与资产锚点', icon: Clapperboard, tabs: ['reference', 'storyboard', 'assets', 'asset_anchors'], canvasEntry: true},
  {id: 'delivery', label: '交付', description: '完成交付检查与制作设置', icon: ShieldCheck, tabs: ['review', 'production']},
];

const TAB_BY_ID = Object.fromEntries(TABS.map((tab) => [tab.id, tab])) as Record<TabID, {id: TabID; label: string; icon: any}>;

function phaseForTab(tab: TabID): CreativePhaseDefinition {
  if (tab === 'atelier') return CREATIVE_PHASES.find((phase) => phase.id === 'visual') ?? CREATIVE_PHASES[0];
  return CREATIVE_PHASES.find((phase) => phase.tabs.includes(tab)) ?? CREATIVE_PHASES[0];
}

const AI_ACTIONS = [
  {id: 'directions', label: '生成 3 个创意方向', prompt: '请基于当前需求，给出 3 个不同的短视频创意。每个创意包含：开场钩子、核心反直觉点、视觉母题、风险。'},
  {id: 'story', label: '生成故事设定', prompt: '请基于当前需求生成故事脊柱和设定：一句话故事、主角目标、核心阻力、失败代价、中段转折、高潮选择、结局变化、下集钩子、故事梗概、主题、世界规则和单集结构。'},
  {id: 'characters', label: '生成角色设定', prompt: '请生成 3 个角色设定：姓名、角色定位、外观、服装、性格、声音描述、形象一致性描述、避免出现的内容和参考图建议。'},
  {id: 'scenes', label: '生成场景与对白', prompt: '请把脚本拆成场次，并为每个场景补地点、时间、出场角色、本场目标、冲突、转折、结果、处境变化、情节线、动作、对白、情绪、时长和参考素材需求。'},
  {id: 'research', label: '补充资料', prompt: '请为当前主题补充 3–5 条可核实的事实，并给出具体来源 URL。区分“事实”“机制解释”“常见误解”。'},
  {id: 'script', label: '生成脚本', prompt: '请按当前需求中的目标时长生成竖屏短视频脚本。按开场钩子、铺垫、冲突、转折、选择、结论收束组织内容；每段给出 id、所属场景 scene_id、剧情作用、旁白、屏幕文字、画面意图和时长。'},
  {id: 'storyboard', label: '生成分镜', prompt: '请把当前脚本拆成 6 个分镜。每个分镜给出镜头类型、对应脚本段落、画面构图、屏幕文字、时长和转场意图。'},
  {id: 'critique', label: '检查脚本与节奏', prompt: '请检查当前脚本：指出事实性风险、过度简化、节奏拖沓、视觉不可实现的地方，并给出具体修改建议。'},
];

function inputStyle(): Record<string, string> {
  return {background: 'var(--ink-950)', borderColor: 'var(--line)', color: 'var(--fg)'};
}
type StyleTransferDeclarationForm = {
  commercialUse: boolean | null;
  referenceRightsConfirmed: boolean | null;
  hasBrandAssets: boolean | null;
  hasPeople: boolean | null;
  hasThirdPartyMusic: boolean | null;
  riskItemsReviewed: boolean;
};
function emptyStyleTransferDeclaration(): StyleTransferDeclarationForm {
  return {commercialUse: null, referenceRightsConfirmed: null, hasBrandAssets: null, hasPeople: null, hasThirdPartyMusic: null, riskItemsReviewed: false};
}
function booleanChoice(value: boolean | null): string {
  return value === null ? '' : value ? 'true' : 'false';
}
function parseBooleanChoice(value: string): boolean | null {
  return value === '' ? null : value === 'true';
}
function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value ?? {}));
}
function asArray<T = any>(value: any): T[] {
  return Array.isArray(value) ? value : [];
}
function asText(value: any): string {
  return value == null ? '' : String(value);
}
function splitLines(value: string): string[] {
  return value.split('\n').map((item) => item.trim()).filter(Boolean);
}
function joinLines(value: any): string {
  return Array.isArray(value) ? value.join('\n') : asText(value);
}
function statusLabel(status: string): string {
  if (status === 'approved') return '已确认';
  if (status === 'materialized') return '已生成项目';
  return '草稿';
}function continuityReviewLabel(status: string): string {
  if (status === 'approved') return '已通过';
  if (status === 'waived') return '风险已接受';
  if (status === 'retake') return '需要重拍';
  if (status === 'stale') return '已失效';
  return '待复核';
}
function continuityReviewColor(status: string): string {
  if (status === 'approved' || status === 'waived') return 'var(--ok)';
  if (status === 'stale') return 'var(--err)';
  if (status === 'retake') return 'var(--warn)';
  return 'var(--fg-dim)';
}
function revisionLabel(value: any): string {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? `第 ${number} 版` : '—';
}

function directionStatusLabel(status: string): string {
  if (status === 'selected') return '当前采用';
  if (status === 'rejected') return '未采用';
  return '待选择';
}

function feedbackSeverityLabel(severity: string): string {
  if (severity === 'blocker') return '必须修改';
  if (severity === 'risk') return '风险';
  return '建议';
}

function feedbackStatusLabel(status: string): string {
  if (status === 'resolved') return '已处理';
  if (status === 'accepted_risk') return '已接受风险';
  return '待处理';
}

function reviewStatusLabel(status: string): string {
  if (status === 'passed') return '已通过';
  if (status === 'changes_requested') return '待修改';
  return '待检查';
}

function auditDecisionLabel(decision: string): string {
  if (decision === 'approved') return '通过';
  if (decision === 'blocked') return '需要修改';
  return '需要人工复核';
}

function characterStatusLabel(status: string): string {
  if (status === 'approved') return '已确认';
  if (status === 'locked') return '已锁定';
  return '草稿';
}

function beatPurposeLabel(purpose: string): string {
  const labels: Record<string, string> = {
    hook: '开场钩子',
    setup: '铺垫',
    mechanism: '机制解释',
    proof: '事实依据',
    twist: '转折',
    takeaway: '结论收束',
    beat: '脚本段落',
  };
  return labels[purpose] ?? '脚本段落';
}

function capabilityLabel(capability: string): string {
  const labels: Record<string, string> = {
    'media.image.generate': 'AI 图片生成',
    'media.video.generate': 'AI 视频生成',
    'media.workbench.visual.reference.style-profile': '参考视频分析',
    'media.workbench.visual.reference.style-compare': '风格一致性检查',
    'audio.tts.generate': '旁白生成',
  };
  return labels[capability] ?? '生成能力';
}

function providerStatusLabel(status: string): string {
  if (status === 'ready' || status === 'available' || status === 'installed') return '可用';
  if (status === 'error' || status === 'failed') return '异常';
  if (status === 'unavailable' || status === 'missing' || status === 'not_installed') return '未安装';
  return '待确认';
}

function providerAvailabilityLabel(value: string): string {
  if (value === 'available' || value === 'ready') return '可用';
  if (value === 'local') return '本机';
  if (value === 'remote' || value === 'cloud') return '云端';
  if (value === 'unavailable') return '暂不可用';
  return '状态待确认';
}

function licenseStatusLabel(status: string): string {
  if (status === 'clear' || status === 'commercial' || status === 'allowed') return '可商用';
  if (status === 'restricted') return '使用受限';
  if (status === 'unknown' || status === 'unconfirmed' || !status) return '许可未确认';
  return '需要核对';
}

function shotPlanStatusLabel(status: string): string {
  if (status === 'ready') return '可以生成';
  if (status === 'blocked') return '需要处理';
  if (status === 'running' || status === 'generating') return '生成中';
  if (status === 'generated') return '已生成';
  return '待生成';
}

function takeKindLabel(kind: string): string {
  if (kind === 'image') return '图片';
  if (kind === 'audio') return '音频';
  return kind === 'video' ? '视频' : '素材';
}

function qaStatusLabel(status: string): string {
  if (status === 'passed') return '通过';
  if (status === 'warning') return '有提醒';
  if (status === 'failed' || status === 'error') return '未通过';
  return '待检查';
}

const IDENTITY_ISSUE_MESSAGES: Record<string, string> = {
  IDENTITY_REFERENCE_MISSING: '补充角色参考图',
  IDENTITY_VIEW_COVERAGE_LOW: '补充角色的其他视角参考图',
  IDENTITY_REFERENCE_UNRESOLVED: '重新关联可读取的角色参考图',
  IDENTITY_REFERENCE_MISSING_FILE: '角色参考图文件缺失，请重新关联',
  IDENTITY_NOT_APPROVED: '请先确认角色形象',
  SHOT_CHARACTER_UNKNOWN: '镜头关联的角色不存在，请重新选择',
  SHOT_CHARACTER_STATE_MISSING: '请为镜头确认角色与服装状态',
  SHOT_ANCHOR_MISSING: '请先为镜头关联角色标准图或首帧锚点',
  SHOT_ANCHOR_NOT_APPROVED: '请先确认镜头锚点',
  PREVIOUS_SHOT_NOT_FOUND: '上一镜头不存在，请重新选择',
  PREVIOUS_SHOT_VIDEO_TAKE_MISSING: '请先为上一镜头采用一个视频版本',
  CONTINUITY_FIRST_FRAME_NOT_PREPARED: '请提取上一镜头尾帧作为当前首帧',
  PREVIOUS_SHOT_LINK_MISSING: '请关联上一镜头以检查角色连续性',
};

function IdentityIssueMessages({issues, warning = false}: {issues: unknown[]; warning?: boolean}) {
  if (!issues.length) return null;
  const values = issues.map(asText).filter(Boolean);
  const messages = values.map((value) => IDENTITY_ISSUE_MESSAGES[value.split(':')[0].trim()]
    || (/^[A-Z][A-Z_]+(?:\s*:|$)/.test(value) ? '请核对角色资料和镜头关联后重新检查' : value));
  return <div className="mt-2 w-full min-w-0 break-words text-[12px]" style={{color: warning ? 'var(--warn)' : 'var(--err)'}}>
    <div>{warning ? '风险提示' : '必须修改'}：{[...new Set(messages)].join('；')}</div>
    <details className="shot-continuity-details"><summary>诊断详情</summary><ul>{values.map((value, index) => <li key={index}>{value}</li>)}</ul></details>
  </div>;
}

function auditStateLabel(state: string): string {
  if (state === 'passed' || state === 'approved' || state === 'completed' || state === 'done') return '通过';
  if (state === 'ready_with_warnings' || state === 'warning') return '有提醒';
  if (state === 'ready') return '可以生成';
  if (state === 'blocked' || state === 'retake' || state === 'failed') return '需要处理';
  if (state === 'running' || state === 'in_progress') return '处理中';
  if (state === 'stale') return '已失效';
  return '待检查';
}

function anchorStatusLabel(status: string): string {
  if (status === 'approved' || status === 'locked') return '已确认';
  if (status === 'missing') return '缺少锚点';
  return '待确认';
}

function styleDimensionLabel(dimension: string): string {
  const labels: Record<string, string> = {
    'visual.palette': '色彩构成',
    'visual.luminance_contrast': '明暗对比',
    'visual.saturation': '色彩饱和度',
    'editing.cut_rhythm': '剪辑节奏',
    'editing.pacing_curve': '节奏变化',
    'visual.aspect_ratio': '画幅比例',
  };
  return labels[dimension] ?? '画面风格';
}

function styleRuleText(rule: string): string {
  return rule
    .replaceAll('low-key', '低调')
    .replaceAll('muted', '低饱和')
    .replaceAll('镜头中位长度', '单镜头时长中位数')
    .replaceAll('切点密度', '剪辑点密度')
    .replaceAll('切点', '剪辑点');
}

function referenceInputError(raw: string, subject = '参考视频'): string {
  if (/no such file|not found|file is missing|找不到|不存在/i.test(raw)) {
    return '找不到' + subject + '。请确认文件仍在工作区，然后重试。';
  }
  if (/codec|decode|invalid data|unsupported|无法解码|不支持的格式/i.test(raw)) {
    return '无法读取这个' + subject + '。请换用 MP4 或 WebM 文件，或重新导出后再试。';
  }
  return friendlyError(raw, subject + '分析没有完成，请检查文件后重试。');
}

function statusColor(status: string): string {
  return status === 'approved' || status === 'materialized' ? 'var(--ok)' : 'var(--warn)';
}

type VideoJobView = {
  job_id: string;
  state: 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled';
  progress?: number;
  error?: string;
  poll_error?: string;
  model?: string;
  fingerprint?: string;
  input_image?: string;
  artifact_id?: string;
  resolution?: '480p' | '720p';
  estimated_cost_cny?: number;
  prompt?: string;
  style_transfer_reference?: Record<string, any>;
  needs_attach?: boolean;
  awaiting_confirmation?: boolean;
  source?: 'saved' | 'live' | 'recovered';
};

function asRecord(value: any): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value : {};
}

function isVideoPath(value: any): boolean {
  return /\.(mp4|webm|mov)$/i.test(asText(value));
}

function isImagePath(value: any): boolean {
  return /\.(png|jpe?g|webp|gif|svg)$/i.test(asText(value));
}

function imageMimeType(value: string): string {
  const path = asText(value).toLowerCase();
  if (path.endsWith('.png')) return 'image/png';
  if (path.endsWith('.jpg') || path.endsWith('.jpeg')) return 'image/jpeg';
  if (path.endsWith('.webp')) return 'image/webp';
  if (path.endsWith('.gif')) return 'image/gif';
  if (path.endsWith('.svg')) return 'image/svg+xml';
  return '';
}

function workspacePath(workspace: string, value: string): string {
  if (/^(?:[a-zA-Z]:[\\/]|\\\\|\/)/.test(value)) return value.replaceAll('\\', '/');
  return `${workspace.replace(/[\\/]+$/, '')}/${value.replace(/^[\\/]+/, '')}`;
}

function safePathSegment(value: string): string {
  return value.replace(/[^a-zA-Z0-9._-]/g, '_').replace(/^\.+$/, '').slice(0, 64) || 'item';
}

function browserStorage(): Storage | undefined {
  try {
    return typeof window === 'undefined' ? undefined : window.localStorage;
  } catch {
    return undefined;
  }
}

function shotContainsImage(shot: any, pending: PendingShotImage): boolean {
  const mediaID = asText(pending.result.file.media_id);
  const sha256 = asText(pending.result.file.sha256);
  return asArray(shot?.takes).some((take: any) => {
    const manifest = asRecord(take?.generation_manifest);
    return (mediaID && (asText(take?.media_id) === mediaID || asText(manifest.media_id) === mediaID))
      || (sha256 && (asText(take?.sha256) === sha256 || asText(manifest.sha256) === sha256));
  });
}

function stableFingerprint(value: string): string {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(16).padStart(8, '0');
}

function videoJobStatusDetail(state: string, archived: boolean): string {
  if (state === 'queued') return '任务已提交，正在等待生成服务接收。';
  if (state === 'running') return '正在生成。完成后会先显示待归档结果，确认后才写入镜头版本。';
  if (state === 'succeeded') return archived ? '视频已归档为镜头版本。' : '生成已完成，待确认归档。';
  if (state === 'failed') return '任务没有完成，可检查原因后重新提交。';
  if (state === 'canceled') return '任务已取消；已采用版本和剪辑时间线保持不变。';
  return '任务尚未开始。';
}

function videoStateLabel(state: string): string {
  if (state === 'queued') return '排队中';
  if (state === 'running') return '生成中';
  if (state === 'succeeded') return '已完成';
  if (state === 'failed') return '生成失败';
  if (state === 'canceled') return '已取消';
  return '未开始';
}

const VIDEO_COST_ESTIMATE = {
  '480p': {tokens: 50638, cny: 1.16, label: '480p 低成本估算'},
  '720p': {tokens: 108900, cny: 2.50, label: '720p 高质量估算'},
} as const;

function selectedTakeOfShot(shot: any): any | undefined {
  const takes = asArray(shot?.takes);
  const selectedID = asText(shot?.selected_take_id);
  return takes.find((take) => selectedID && asText(take?.id) === selectedID)
    ?? takes.find((take) => asText(take?.status) === 'selected')
    ?? takes[takes.length - 1];
}

function takeStatusLabel(status: string): string {
  if (status === 'selected') return '当前采用';
  if (status === 'rejected') return '未采用';
  return '候选';
}

function Field({label, value, onChange, placeholder, textarea = false, rows = 3, mono = false}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  textarea?: boolean;
  rows?: number;
  mono?: boolean;
}) {
  return (
    <label className="block min-w-0">
      <span className="field-label">{label}</span>
      {textarea ? (
        <textarea
          className="field-textarea"
          style={{minHeight: rows * 22, fontFamily: mono ? 'monospace' : 'inherit'}}
          value={value}
          placeholder={placeholder}
          onChange={(event) => onChange(event.target.value)}
        />
      ) : (
        <input
          className="field-input"
          value={value}
          placeholder={placeholder}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
    </label>
  );
}

function SelectField({label, value, onChange, options}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: Array<{value: string; label: string}>;
}) {
  return (
    <label className="block min-w-0">
      <span className="field-label">{label}</span>
      <select className="field-input" value={value} onChange={(event) => onChange(event.target.value)}>
        {options.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
      </select>
    </label>
  );
}

function Card({title, icon: Icon, children, actions}: {title: string; icon: any; children: any; actions?: any}) {
  return (
    <section className="panel creative-card">
      <div className="panel-head">
        <Icon size={12} className="shrink-0" style={{color: 'var(--accent)'}} />
        <h2 className="creative-card-title font-semibold">{title}</h2>
        {actions ? <div className="creative-card-actions">{actions}</div> : null}
      </div>
      <div className="panel-body">{children}</div>
    </section>
  );
}

export type CreativeSelectionSnapshot = {id: string; title: string; revision: number; projectId?: string};
export function CreativeWorkspace({beforeLeaveRef, workspace, onClose, onMaterialized, onOpenTimeline, initialCreativeId, embedded = false, focusShotId, focusShotAction, focusShotRequestId, onShotJobsChange, onSelectedCreativeChange, onOpenAssetLibrary, onOpenCopilot, onOpenCommand, onOpenTasks, activeTaskCount = 0}: {beforeLeaveRef?: React.Ref<() => Promise<boolean>>; workspace: string; onClose: () => void; onMaterialized: (projectId: string) => void | Promise<void>; onOpenTimeline?: (projectId: string, focus?: CreativeObjectRef | null) => void; initialCreativeId?: string; embedded?: boolean; focusShotId?: string; focusShotAction?: 'wait' | 'retry' | 'archive' | 'open'; focusShotRequestId?: number; onShotJobsChange?: (items: any[]) => void; onSelectedCreativeChange?: (selection: CreativeSelectionSnapshot | null) => void; onOpenAssetLibrary?: (context: {creativeId: string; creativeTitle: string; shotId: string; shotLabel: string; projectId?: string}) => void; onOpenCopilot?: (prompt?: string) => void; onOpenCommand?: () => void; onOpenTasks?: () => void; activeTaskCount?: number}) {
  const confirm = useConfirm();
  const [items, setItems] = useState<CreativeSummary[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [detail, setDetail] = useState<CreativePackage | null>(null);
  const [validation, setValidation] = useState<CreativeValidation | null>(null);
  const [activeTab, setActiveTab] = useState<TabID>(() => {
    try { const saved = localStorage.getItem(`himind.creative.tab:${workspace}:${initialCreativeId || ''}`); return TABS.some((tab) => tab.id === saved) ? saved as TabID : 'brief'; } catch { return 'brief'; }
  });
  const activePhase = phaseForTab(activeTab);
  const [lastCreativeTab, setLastCreativeTab] = useState<Exclude<TabID, 'atelier'>>('brief');
  const [editingShotIndex, setEditingShotIndex] = useState<number | null>(null);
  const [creationLibraryTab, setCreationLibraryTab] = useState<'project_style' | 'shot_template' | null>(null);
  const [crossViewSelection, setCrossViewSelection] = useState<CreativeObjectRef | null>(null);
  const shotEditorReturnToCanvasRef = useRef(false);
  const shotEditorCanvasSnapshotRef = useRef<Record<string, any> | null>(null);
  const shotEditorCanvasRevisionRef = useRef('');
  const shotEditorOriginRef = useRef<HTMLElement | null>(null);
  const pendingTaskActionFocusRef = useRef<{shotId: string; action: 'wait' | 'retry' | 'archive' | 'open'} | null>(null);
  const studioCanvasScrollRef = useRef<HTMLDivElement | null>(null);
  const atelierCanvasFocusRef = useRef<HTMLDivElement | null>(null);
  const creativeTabsRef = useRef<HTMLDivElement | null>(null);
  const storyboardChecksRef = useRef<HTMLDivElement | null>(null);
  const storyboardChecksTriggerRef = useRef<HTMLButtonElement | null>(null);
  const storyboardSceneFilterRef = useRef('');
  const pendingMissingShotRef = useRef<{sceneId: string; beatId?: string; beatIds?: string[]} | null>(null);
  const [storyboardView, setStoryboardView] = useState<'list' | 'grid'>('list');
  const [atelierObjects, setAtelierObjects] = useState<Record<string, any>>({});
  const [atelierObjectsCreativeID, setAtelierObjectsCreativeID] = useState('');
  const [atelierObjectsState, setAtelierObjectsState] = useState<'loading' | 'ready' | 'error'>('loading');
  const [atelierProposals, setAtelierProposals] = useState<any[]>([]);
  const [editing, setEditing] = useState<Record<string, any> | null>(null);
  const [dirty, setDirty] = useState(false);
  const autoSaveTimerRef = useRef<number | null>(null);
  const autoSaveInFlightRef = useRef(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [prompt, setPrompt] = useState('');
  const [showPrompt, setShowPrompt] = useState(false);
  const [railOpen, setRailOpen] = useState(true);
  const [railBeforeAtelier, setRailBeforeAtelier] = useState<boolean | null>(null);
  useEffect(() => {
    if (!detail || detail.id !== selectedId) return;
    try { localStorage.setItem(`himind.creative.tab:${workspace}:${detail.id}`, activeTab); } catch { /* Optional navigation memory. */ }
  }, [workspace, detail?.id, selectedId, activeTab]);
  const [inspectorOpen, setInspectorOpen] = useState(() => (typeof window === 'undefined' ? true : window.innerWidth >= 1280));
  const railToggleRef = useRef<HTMLButtonElement | null>(null);
  const railPanelRef = useRef<HTMLElement | null>(null);
  const inspectorToggleRef = useRef<HTMLButtonElement | null>(null);
  const inspectorPanelRef = useRef<HTMLElement | null>(null);
  const promptRef = useRef<HTMLTextAreaElement | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const atelierFocusMode = activeTab === 'atelier' && !showCreate;
  const responsivePanelsRef = useRef({active: false, rail: true, inspector: false});
  const [newBrief, setNewBrief] = useState(() => emptyCreativePathDraft());
  const initialBrief = useRef(newBrief);
  const briefChanged = showCreate && JSON.stringify(newBrief) !== JSON.stringify(initialBrief.current);
  const createTrigger = useRef<HTMLElement | null>(null);
  const createForm = useRef<HTMLDivElement>(null);
  const [aiDraftPlan, setAiDraftPlan] = useState<CreativeAIDraftPlan | null>(null);
  const [aiDraftBusy, setAiDraftBusy] = useState(false);
  const [aiDraftError, setAiDraftError] = useState('');
  const [aiDraftPreviewOpen, setAiDraftPreviewOpen] = useState(false);
  const [aiDraftApplied, setAiDraftApplied] = useState(false);
  const [conversationOpen, setConversationOpen] = useState(false);
  const [conversationStyle, setConversationStyle] = useState<{draftId: string; value: StyleContext}>();

  useEffect(() => {
    if (activeTab !== 'atelier') return;
    const scroll = studioCanvasScrollRef.current;
    if (scroll) scroll.scrollTop = 0;
  }, [activeTab]);
  useEffect(() => { setCrossViewSelection(null); }, [selectedId]);

  useEffect(() => {
    const compact = window.matchMedia('(max-width: 1100px)');
    const syncResponsivePanels = () => {
      if (compact.matches && !responsivePanelsRef.current.active) {
        responsivePanelsRef.current = {active: true, rail: railOpen, inspector: inspectorOpen};
        setRailOpen(false);
        setInspectorOpen(false);
      } else if (!compact.matches && responsivePanelsRef.current.active) {
        const previous = responsivePanelsRef.current;
        responsivePanelsRef.current.active = false;
        setRailOpen(previous.rail);
        setInspectorOpen(previous.inspector);
      }
    };
    syncResponsivePanels();
    compact.addEventListener('change', syncResponsivePanels);
    return () => compact.removeEventListener('change', syncResponsivePanels);
  }, [railOpen, inspectorOpen]);
  const [inspectorTab, setInspectorTab] = useState<InspectorTabID>('logic');
  const [creativeQuery, setCreativeQuery] = useState('');
  const [creativeFilter, setCreativeFilter] = useState<'all' | 'draft' | 'approved' | 'materialized'>('all');
  const [projectInfo, setProjectInfo] = useState<ProjectDetail | null>(null);
  const [providers, setProviders] = useState<ShotProvider[]>([]);
  const [timelinePlan, setTimelinePlan] = useState<TimelinePlan | null>(null);
  const [planBusy, setPlanBusy] = useState(false);
  const [identityAudit, setIdentityAudit] = useState<any>(null);
  const [identityPreflightResult, setIdentityPreflightResult] = useState<{scope: string; result: any} | null>(null);
  const identityPreflightScopeRef = useRef('');
  const identityPreflightRequestRef = useRef(0);
  const [identityBusy, setIdentityBusy] = useState(false);
  const [visualAudit, setVisualAudit] = useState<any>(null);
  const [visualBusy, setVisualBusy] = useState(false);
  const [contactSheet, setContactSheet] = useState<any>(null);
  const [contactSheetUrl, setContactSheetUrl] = useState('');
  const [continuityFilter, setContinuityFilter] = useState('all');
  const [selectedContinuityShotId, setSelectedContinuityShotId] = useState('');
  const [reviewNotes, setReviewNotes] = useState<Record<string, string>>({});
  const [scriptQuery, setScriptQuery] = useState('');
  const [scriptFilter, setScriptFilter] = useState<'all' | 'issues'>('all');
  const [scriptPage, setScriptPage] = useState(0);
  const [expandedBeatIndex, setExpandedBeatIndex] = useState<number | null>(0);
  const [scriptIssueFocus, setScriptIssueFocus] = useState<'duplicate' | 'unlinked' | 'all' | ''>('');
  const [scriptDecisionAction, setScriptDecisionAction] = useState<ScriptDurationAction | ''>('');
  const [scriptDecisionNote, setScriptDecisionNote] = useState('');
  const [scriptDecisionBusy, setScriptDecisionBusy] = useState(false);
  const [selectedUnassignedBeatIds, setSelectedUnassignedBeatIds] = useState<string[]>([]);
  const [batchSceneId, setBatchSceneId] = useState('');
  const [batchSceneBusy, setBatchSceneBusy] = useState(false);
  const [focusedDuplicateGroup, setFocusedDuplicateGroup] = useState('');
  const [focusedSceneId, setFocusedSceneId] = useState('');
  const [storyboardSceneFilter, setStoryboardSceneFilter] = useState('');
  const [referenceVideoPath, setReferenceVideoPath] = useState('');
  const [targetVideoPath, setTargetVideoPath] = useState('');
  const [referenceProfile, setReferenceProfile] = useState<any>(null);
  const [referenceProfilePath, setReferenceProfilePath] = useState('');
  const [styleAudit, setStyleAudit] = useState<any>(null);
  const [referenceBusy, setReferenceBusy] = useState(false);
  const [referenceFrameUrls, setReferenceFrameUrls] = useState<{reference?: string; target?: string}>({});
  const [styleSampleVideo, setStyleSampleVideo] = useState<StyleSampleVideo | null>(null);
  const [styleManualReview, setStyleManualReview] = useState<StyleManualReview | null>(null);
  const [styleManualReviewMeta, setStyleManualReviewMeta] = useState<{auditSHA256: string; targetVideoSHA256: string}>({auditSHA256: '', targetVideoSHA256: ''});
  const [styleManualReviewDraft, setStyleManualReviewDraft] = useState<StyleManualReviewDraft>(emptyStyleManualReviewDraft);
  const [styleManualReviewBusy, setStyleManualReviewBusy] = useState(false);
  const [creativeReviewBusy, setCreativeReviewBusy] = useState(false);
  const [seriesDirty, setSeriesDirty] = useState(false);
  const [styleManualReviewNotice, setStyleManualReviewNotice] = useState<{tone: 'ok' | 'warn' | 'error'; message: string} | null>(null);
  const [sourceManifestRef, setSourceManifestRef] = useState('');
  const [sourceManifest, setSourceManifest] = useState<any>(null);
  const [sourceManifestBusy, setSourceManifestBusy] = useState(false);
  const sourceManifestLoadSequenceRef = useRef(0);
  const referenceProfileRequestSequenceRef = useRef(0);
  const styleAuditRequestSequenceRef = useRef(0);
  const [styleTransferDeclaration, setStyleTransferDeclaration] = useState<StyleTransferDeclarationForm>(emptyStyleTransferDeclaration);
  const [styleLinkBusy, setStyleLinkBusy] = useState(false);
  const [styleLinkResult, setStyleLinkResult] = useState<any>(null);

  const [providerList, setProviderList] = useState<any>(null);
  const [shotAssets, setShotAssets] = useState<Record<string, ShotProduceAsset>>({});
  const [pendingShotImages, setPendingShotImages] = useState<Record<string, PendingShotImage | null>>({});
  const [pendingShotImageDurability, setPendingShotImageDurability] = useState<Record<string, boolean>>({});
  const [shotImageErrors, setShotImageErrors] = useState<Record<string, string>>({});
  const [videoJobs, setVideoJobs] = useState<Record<string, VideoJobView>>({});
  const [generationBudgetLimit, setGenerationBudgetLimit] = useState('');
  const [generationCommittedCost, setGenerationCommittedCost] = useState(0);
  const [generationGateMessage, setGenerationGateMessage] = useState<Record<string, string>>({});
  const [generationBatchResults, setGenerationBatchResults] = useState<Array<{shotId: string; state: 'succeeded' | 'failed' | 'skipped'; message: string}>>([]);
  const [videoPreviews, setVideoPreviews] = useState<Record<string, {artifactId: string; url: string}>>({});
  const [takePreviewStatus, setTakePreviewStatus] = useState<Record<string, {loading: boolean; error?: string}>>({});
  const takePreviewRequests = useRef(new Map<string, symbol>());
  const [comparedTakeIDs, setComparedTakeIDs] = useState<string[]>([]);
  const [taskActionNotice, setTaskActionNotice] = useState<{shotId: string; action: 'wait' | 'retry' | 'archive'} | null>(null);
  const [outputAuditReport, setOutputAuditReport] = useState<{takeID: string; reportID: string; path: string; report?: Record<string, any>; error?: string} | null>(null);
  const [outputAuditBusy, setOutputAuditBusy] = useState('');
  const pollingVideoJobsRef = useRef<Set<string>>(new Set());
  const pollingVideoJobsLoopRef = useRef(false);
  const [remoteUpdate, setRemoteUpdate] = useState<{revision: number; updated_at: string} | null>(null);
  const dismissedRemoteRef = useRef(0);
  const remoteStateRef = useRef({selectedId: '', detailId: '', revision: 0, dirty: false, busy: false, loading: false});
  const remoteCheckInFlightRef = useRef(false);
  const creativeSelectionSequenceRef = useRef(0);
  const atelierObjectsReadErrorRef = useRef('');

  const brief = detail?.brief ?? {};
  const styleTransferDeclarationComplete = styleTransferDeclaration.commercialUse !== null && styleTransferDeclaration.referenceRightsConfirmed !== null && styleTransferDeclaration.hasBrandAssets !== null && styleTransferDeclaration.hasPeople !== null && styleTransferDeclaration.hasThirdPartyMusic !== null && styleTransferDeclaration.riskItemsReviewed;
  const story = detail?.story ?? {};
  const characters = detail?.characters ?? {items: []};
  const scenes = detail?.scenes ?? {items: []};
  const assets = detail?.assets ?? {items: []};
  const assetAnchors = (detail as any)?.asset_anchors ?? {items: []};
  const research = detail?.research ?? {};
  const script = detail?.script ?? {};
  const directions = asArray((detail as any)?.directions);
  const scriptReview = asRecord((detail as any)?.script_review);
  const creativeFeedback = asArray((detail as any)?.creative_feedback);
  const storyboard = detail?.storyboard ?? {};
  const production = detail?.production ?? {};
  const claims = asArray(research.claims);
  const sources = asArray(research.sources);
  const beats = asArray(script.beats);
  const shots = asArray(storyboard.shots);
  remoteStateRef.current = {selectedId, detailId: detail?.id ?? '', revision: detail?.revision ?? 0, dirty, busy, loading};
  useEffect(() => {
    if (showCreate || !detail || detail.id !== selectedId) {
      onSelectedCreativeChange?.(null);
      return;
    }
    onSelectedCreativeChange?.({
      id: detail.id,
      title: detail.title,
      revision: detail.revision,
      projectId: asText(asRecord(detail.links).project_id),
    });
  }, [detail?.id, detail?.title, detail?.revision, detail?.links, onSelectedCreativeChange, selectedId, showCreate]);

  async function load(preferred?: string) {
    setLoading(true);
    setError(null);
    setRemoteUpdate(null);
    dismissedRemoteRef.current = 0;
    try {
      const result = await retryCapacity(() => callCapability<CreativeList>('media.workbench.creative.list', {workspace_root: workspace}));
      const next = result.items ?? [];
      if (preferred) void loadIdentityAudit(preferred);
      setItems(next);
      setSelectedId((current) => {
        if (preferred) return preferred;
        return current && next.some((item) => item.id === current) ? current : next[0]?.id ?? '';
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }

  async function select(id: string) {
    const sequence = ++creativeSelectionSequenceRef.current;
    setSelectedId(id);
    remoteStateRef.current.selectedId = id;
    setError(null);
    setNotice(null);
    setRemoteUpdate(null);
    dismissedRemoteRef.current = 0;
    try {
      const result = await retryCapacity(() => callCapability<{creative: CreativePackage; validation?: CreativeValidation}>('media.workbench.creative.get', {
        workspace_root: workspace,
        creative_id: id,
      }), () => sequence === creativeSelectionSequenceRef.current);
      const current = remoteStateRef.current;
      if (sequence !== creativeSelectionSequenceRef.current) return;
      if (current.detailId === id && current.revision > (Number(result.creative?.revision) || 0)) return;
      setDetail(result.creative);
      setValidation(result.validation ?? null);
      void loadIdentityAudit(id);
    } catch (err) {
      if (sequence !== creativeSelectionSequenceRef.current || remoteStateRef.current.selectedId !== id) return;
      setError(err instanceof Error ? err.message : String(err));
    }
  }

  async function checkRemote() {
    const state = remoteStateRef.current;
    if (!state.selectedId || state.busy || state.loading || remoteCheckInFlightRef.current) return;
    remoteCheckInFlightRef.current = true;
    try {
      const result = await retryCapacity(() => callCapability<CreativeList>('media.workbench.creative.list', {workspace_root: workspace}));
      const next = result.items ?? [];
      setItems((prev) => {
        const changed = prev.length !== next.length || prev.some((item, index) => item.id !== next[index]?.id || item.revision !== next[index]?.revision || item.updated_at !== next[index]?.updated_at);
        return changed ? next : prev;
      });
      const current = remoteStateRef.current;
      if (current.selectedId !== state.selectedId || current.busy || current.loading) return;
      const item = next.find((entry) => entry.id === current.selectedId);
      if (!item || item.revision <= current.revision) return;
      if (item.revision === dismissedRemoteRef.current) return;
      if (!current.dirty) {
        await select(current.selectedId);
        setNotice(`创作稿已在其他窗口更新，已刷新到第 ${item.revision} 版`);
      } else {
        setRemoteUpdate({revision: item.revision, updated_at: item.updated_at});
      }
    } catch {
      // 轮询失败不打断创作；用户仍可手动刷新
    } finally {
      remoteCheckInFlightRef.current = false;
    }
  }

  const activeCreativePath = detail ? findCreativePathPreset(asText(asRecord(detail.brief).creative_path)) : undefined;
  const isCodeCreative = isCodeAnimationCreative(detail);
  const selectedCreativePathPreset = getCreativePathPreset(newBrief.creative_path);
  const atelierCanvasObjects = atelierObjectsCreativeID === detail?.id && atelierObjectsState === 'ready' ? atelierObjects : {};
  const atelierCanvasObjectsState = atelierObjectsCreativeID === detail?.id ? atelierObjectsState : 'loading';
  const canvasPendingImageShotIDs = useMemo(() => {
    if (!detail?.id) return [] as string[];
    return asArray(detail.storyboard?.shots).flatMap((shot: any) => {
      const shotID = asText(shot?.id);
      if (!shotID) return [];
      const key = pendingShotImageStorageKey(workspace, detail.id, shotID);
      const pending = Object.prototype.hasOwnProperty.call(pendingShotImages, key)
        ? pendingShotImages[key]
        : readPendingShotImage(browserStorage(), workspace, detail.id, shotID);
      const current = pending && !shotContainsImage(shot, pending) && pendingShotImageMatchesRequest(pending, {
        creativeId: detail.id,
        shotId: shotID,
        prompt: asText(shot?.prompt || shot?.visual),
        negativePrompt: asText(shot?.negative_prompt),
        referenceAssets: asArray(shot?.reference_assets).map(asText).filter(Boolean),
        size: SHOT_IMAGE_SIZE,
      });
      return current ? [shotID] : [];
    });
  }, [detail?.id, detail?.storyboard?.shots, pendingShotImages, workspace]);

  function absorbAtelierObjects(creativeID: string, value: unknown) {
    setAtelierObjects(asRecord(value));
    setAtelierObjectsCreativeID(creativeID);
    setAtelierObjectsState('ready');
  }

  async function loadAtelierCanvasDataFor(target: CreativePackage) {
    const [legacyResult, migrationResult] = await Promise.all([
      callCapability<any>('media.workbench.atelier.canvas.get', {workspace_root: workspace, creative_id: target.id}),
      callCapability<any>('media.workbench.canvas.v2.migrate-v1', {
        workspace_root: workspace,
        creative_id: target.id,
        expected_updated_at: target.updated_at,
      }),
    ]);
    const document = asRecord(migrationResult?.document);
    if (!asText(document.schema)) throw new Error('创作画布 V2 文档不可用，请刷新后重试。');
    return {
      view: canvasV2ToLegacyView(document),
      creative: asRecord(migrationResult?.creative).id ? migrationResult.creative as CreativePackage : target,
      objects: asRecord(legacyResult?.objects),
      proposals: asArray(legacyResult?.proposals),
    };
  }

  useEffect(() => {
    void load(initialCreativeId);
  }, [workspace]);

  useEffect(() => {
    if (!detail?.id) {
      setShotAssets({});
      return;
    }
    void loadShotStatus(detail.id);
  }, [detail?.id, detail?.revision, workspace]);

  useEffect(() => {
    void (async () => {
      try {
        const result = await retryCapacity(() => callCapability<{items: ShotProvider[]}>('media.workbench.shot.providers', {workspace_root: workspace}));
        setProviders(result.items ?? []);
      } catch {
        setProviders([]);
      }
    })();
  }, [workspace]);



  useEffect(() => {
    takePreviewRequests.current.clear();
    setTakePreviewStatus({});
    setVideoPreviews(previous => {
      for (const preview of Object.values(previous)) URL.revokeObjectURL(preview.url);
      return {};
    });
  }, [detail?.id]);

  useEffect(() => {
    if (!detail) {
      setVideoJobs({});
      setVideoPreviews({});
      return;
    }
    const next: Record<string, VideoJobView> = {};
    for (const shot of asArray(detail.storyboard?.shots)) {
      const shotID = asText(shot.id);
      const manifest = asRecord(shot.generation_manifest);
      const job = asRecord(shot.video_job);
      const jobID = asText(shot.video_job_id) || asText(manifest.video_job_id);
      if (!shotID || !jobID) continue;
      const attachedTake = videoJobTake(shot, jobID);
      const persistedState = (asText(shot.video_job_state) || asText(manifest.video_job_state) || 'queued') as VideoJobView['state'];
      const archiveState = videoArchiveRecoveryState(shot, jobID, persistedState, Boolean(asText(asRecord(detail.links).project_id)));
      const needsAttach = archiveState === 'awaiting_archive' || archiveState === 'partial_archive';
      next[shotID] = {
        job_id: jobID,
        state: persistedState,
        progress: Number(job.progress ?? manifest.video_job_progress) || 0,
        error: asText(job.error) || asText(manifest.error) || undefined,
        model: asText(job.model) || asText(manifest.model),
        fingerprint: asText(job.video_request_fingerprint) || asText(manifest.video_request_fingerprint),
        input_image: asText(job.input_image) || asText(manifest.input_image),
        artifact_id: asText(manifest.artifact_id) || asText(asRecord(attachedTake?.generation_manifest).artifact_id),
        resolution: asText(job.requested_resolution || manifest.requested_resolution) === '720p' ? '720p' : '480p',
        estimated_cost_cny: Number(job.estimated_cost_cny ?? manifest.estimated_cost_cny) || undefined,
        prompt: asText(job.prompt) || asText(manifest.prompt) || asText(shot.prompt) || asText(shot.visual),
        style_transfer_reference: Object.keys(asRecord(job.style_transfer_reference)).length
          ? asRecord(job.style_transfer_reference)
          : Object.keys(asRecord(manifest.style_transfer_reference)).length
            ? asRecord(manifest.style_transfer_reference)
            : undefined,
        needs_attach: needsAttach,
        awaiting_confirmation: needsAttach,
        source: archiveState === 'partial_archive' ? 'recovered' : 'saved',
      };
    }
    setVideoJobs((prev) => {
      const merged: Record<string, VideoJobView> = {};
      for (const [shotID, job] of Object.entries(next)) {
        const live = prev[shotID];
        merged[shotID] = live?.job_id === job.job_id ? {...job, ...live} : job;
      }
      return merged;
    });
    // Preview reads are intentionally on demand. Opening a 12-shot storyboard
    // must not consume the host's four plugin invocation slots with media reads.
  }, [detail?.id, detail?.revision, workspace]);

  useEffect(() => {
    const pending = Object.values(videoJobs).some((job) => videoJobShouldPoll(job.state, job.job_id, job.needs_attach));
    if (!pending) return;
    const timer = window.setTimeout(() => void pollVideoJobs(), 6000);
    return () => window.clearTimeout(timer);
  }, [videoJobs, detail?.revision]);
  useEffect(() => {
    if (selectedId) void select(selectedId);
    else setDetail(null);
  }, [selectedId]);

  useEffect(() => {
    if (!focusShotId || !detail || detail.id !== selectedId || dirty) return;
    const index = asArray(detail.storyboard?.shots).findIndex((shot: any) => asText(shot?.id) === focusShotId);
    if (index < 0) return;
    setActiveTab('storyboard');
    setEditingShotIndex(index);
    pendingTaskActionFocusRef.current = {shotId: focusShotId, action: focusShotAction || 'open'};
    if (focusShotAction === 'wait' || focusShotAction === 'retry' || focusShotAction === 'archive') {
      setTaskActionNotice({shotId: focusShotId, action: focusShotAction});
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focusShotId, focusShotAction, focusShotRequestId, detail?.id, detail?.revision, selectedId, dirty]);
  useEffect(() => {
    shotEditorReturnToCanvasRef.current = false;
    shotEditorCanvasSnapshotRef.current = null;
    shotEditorCanvasRevisionRef.current = '';
    shotEditorOriginRef.current = null;
    setVisualAudit(null);
    setIdentityAudit(null);
    setIdentityPreflightResult(null);
    setContactSheet(null);
    setContactSheetUrl((previous) => {
      if (previous) URL.revokeObjectURL(previous);
      return '';
    });
    setContinuityFilter('all');
    setSelectedContinuityShotId('');
    setReviewNotes({});
    setScriptFilter('all');
    setScriptIssueFocus('');
    setScriptPage(0);
    setExpandedBeatIndex(0);
    setScriptDecisionAction('');
    setScriptDecisionNote('');
    setSelectedUnassignedBeatIds([]);
    setBatchSceneId('');
    setFocusedDuplicateGroup('');
    setFocusedSceneId('');
    setStoryboardSceneFilter('');
  }, [selectedId]);

  const styleSampleVideoUrlRef = useRef('');
  const atelierCanvasBaselineRef = useRef<Record<string, any> | null>(null);
  useEffect(() => {
    styleSampleVideoUrlRef.current = styleSampleVideo?.url ?? '';
  }, [styleSampleVideo]);
  useEffect(() => () => {
    if (referenceFrameUrls.reference) URL.revokeObjectURL(referenceFrameUrls.reference);
    if (referenceFrameUrls.target) URL.revokeObjectURL(referenceFrameUrls.target);
    if (styleSampleVideoUrlRef.current) URL.revokeObjectURL(styleSampleVideoUrlRef.current);
  }, []);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 6000);
    return () => window.clearTimeout(timer);
  }, [notice]);
  useEffect(() => {
    if (activeTab !== 'atelier' || !dirty || busy || loading || !detail || !editing) return;
    if (autoSaveInFlightRef.current) return;
    const timer = window.setTimeout(() => {
      if (autoSaveInFlightRef.current) return;
      autoSaveInFlightRef.current = true;
      void saveSection({automatic: true}).finally(() => {
        autoSaveInFlightRef.current = false;
      });
    }, 1800);
    autoSaveTimerRef.current = timer;
    return () => {
      window.clearTimeout(timer);
      if (autoSaveTimerRef.current === timer) autoSaveTimerRef.current = null;
    };
  }, [activeTab, dirty, busy, loading, detail?.id, detail?.updated_at, editing]);


  useEffect(() => {
    let cancelled = false;
    let openedMissingShot = false;
    if (!detail) {
      setEditing(null);
      setDirty(false);
      return () => { cancelled = true; };
    }
    if (activeTab === 'directions') {
      setEditing({
        items: clone(asArray((detail as any).directions)),
        selected_direction_id: asText((detail as any).selected_direction_id),
        selection_reason: asText(directions.find((item: any) => asText(item.id) === asText((detail as any).selected_direction_id))?.selection_reason),
      });
    } else if (activeTab === 'review') {
      setEditing({
        script_review: clone(scriptReview),
        creative_feedback: clone(creativeFeedback),
      });
    } else if (activeTab === 'storyboard') {
      const baseShots = clone(asArray((detail as any).storyboard?.shots));
      let shots = baseShots;
      let storyboardGrid = clone((detail as any).storyboard_grid ?? {schema: 'himind.video.storyboard-grid-view.v1', layout: 9, shot_order: [], cell_map: [], selected_shot_id: '', compare_shot_ids: [], compare_take_ids: []});
      const pending = pendingMissingShotRef.current;
      pendingMissingShotRef.current = null;
      if (pending) {
        const pendingBeats = pending.beatIds?.length ? pending.beatIds : [asText(pending.beatId).trim()].filter(Boolean);
        const pendingBeatRows = asArray((detail as any).script?.beats).filter((item: any) => pendingBeats.includes(asText(item?.id)));
        if (pendingBeatRows.length) {
          const additions: any[] = [];
          for (const beat of pendingBeatRows) {
            const next = missingShotDraft({shots: [...baseShots, ...additions], sceneId: pending.sceneId, beat});
            additions.push(next);
          }
          shots = [...baseShots, ...additions];
          storyboardGrid = {...storyboardGrid, shot_order: shots.map((shot: any) => asText(shot?.id)).filter(Boolean), cell_map: []};
          openedMissingShot = true;
          setEditingShotIndex(additions.length === 1 ? shots.length - 1 : null);
          setNotice(additions.length === 1 ? `已为 ${pendingBeats[0]} 生成镜头草稿 ${additions[0].id}，保存本节后才会写入创作稿。` : `已加入 ${additions.length} 个镜头草稿；保存分镜后才会写入创作稿。`);
        } else {
          setNotice('找不到待补镜的脚本段落，请先刷新创作稿。');
        }
      }
      setEditing({shots, storyboard_grid: storyboardGrid});
    } else if (activeTab === 'atelier') {
      const resume = shotEditorCanvasSnapshotRef.current;
      if (resume && shotEditorCanvasRevisionRef.current === detail.updated_at && atelierObjectsCreativeID === detail.id && atelierObjectsState === 'ready') {
        // An unchanged editor roundtrip retains the loaded objects and its trigger DOM.
        atelierCanvasBaselineRef.current = clone(resume);
        shotEditorCanvasSnapshotRef.current = null;
        shotEditorCanvasRevisionRef.current = '';
        setEditing(clone(resume));
        setDirty(false);
        return () => { cancelled = true; };
      }
      setEditing({});
      setAtelierObjectsCreativeID(detail.id);
      setAtelierObjectsState('loading');
      void retryCapacity(() => loadAtelierCanvasDataFor(detail), () => !cancelled)
        .then((result) => {
          if (cancelled) return;
          atelierCanvasBaselineRef.current = clone(result.view);
          shotEditorCanvasSnapshotRef.current = null;
          shotEditorCanvasRevisionRef.current = '';
          setEditing(result.view);
          absorbAtelierObjects(detail.id, result.objects);
          setAtelierProposals(result.proposals);
          setDirty(false);
          if (result.creative.updated_at !== detail.updated_at) absorbCreative(result.creative);
          const previousReadError = atelierObjectsReadErrorRef.current;
          if (previousReadError) {
            atelierObjectsReadErrorRef.current = '';
            setError((current) => current === previousReadError ? null : current);
          }
        })
        .catch((err) => {
          if (cancelled) return;
          setAtelierObjects({});
          setAtelierObjectsCreativeID(detail.id);
          setAtelierObjectsState('error');
          const message = friendlyError(err instanceof Error ? err.message : String(err), '创作画布加载没有完成，请重试。');
          atelierObjectsReadErrorRef.current = message;
          setError(message);
        });
    } else if (activeTab === 'reference') {
      setEditing({});
    } else {
      setEditing(clone((detail as any)[activeTab] ?? {}));
    }
    setDirty(openedMissingShot);
    return () => { cancelled = true; };
  }, [detail, activeTab]);

  useEffect(() => {
    const projectId = detail?.links?.project_id;
    if (!projectId) {
      setProjectInfo(null);
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const info = await retryCapacity(() => callCapability<ProjectDetail>('media.workbench.project.get', {workspace_root: workspace, project_id: projectId}), () => !cancelled);
        if (!cancelled) setProjectInfo(info);
      } catch {
        if (!cancelled) setProjectInfo(null);
      }
    })();
    return () => { cancelled = true; };
  }, [detail?.links?.project_id, workspace]);

  const sectionRecovery = useLocalDraft({storageKey: draftStorageKey(workspace, detail?.id || '', activeTab), base: String(detail?.updated_at || ''), ready: Boolean(detail && editing && !loading && activeTab !== 'series' && activeTab !== 'reference' && (activeTab !== 'atelier' || atelierObjectsState === 'ready')), dirty, value: editing});

  const filteredItems = useMemo(() => {
    const query = creativeQuery.trim().toLowerCase();
    return items.filter((item) => {
      const matchesQuery = !query || (item.title || '').toLowerCase().includes(query) || item.id.toLowerCase().includes(query);
      const matchesFilter = creativeFilter === 'all' || item.status === creativeFilter;
      return matchesQuery && matchesFilter;
    });
  }, [items, creativeQuery, creativeFilter]);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented || event.isComposing || document.querySelector('[aria-modal="true"]')) return;
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
        event.preventDefault();
        if (!showCreate && dirty && detail && editing) void saveSection();
        return;
      }
      if (event.key === 'Escape') {
        if (editingShotIndex !== null) {
          setEditingShotIndex(null);
          return;
        }
        if (window.matchMedia('(max-width: 1100px)').matches && (railOpen || inspectorOpen)) {
          const returnRef = inspectorOpen ? inspectorToggleRef : railToggleRef;
          setRailOpen(false);
          setInspectorOpen(false);
          window.setTimeout(() => returnRef.current?.focus(), 0);
          return;
        }
        if (showCreate) void cancelCreateDraft();
        else void handleClose();
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [dirty, detail, editing, activeTab, onClose, editingShotIndex, railOpen, inspectorOpen, seriesDirty, showCreate, briefChanged, busy]);

  useEffect(() => {
    const timer = window.setInterval(() => { void checkRemote(); }, 4000);
    const onFocus = () => { void checkRemote(); };
    window.addEventListener('focus', onFocus);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('focus', onFocus);
    };
  }, [workspace]);

  function markDirty() {
    setDirty(true);
  }

  function focusScriptIssue(kind: 'duplicate' | 'unlinked' | 'all') {
    setScriptFilter('issues');
    setScriptIssueFocus(kind);
    setScriptPage(0);
    setExpandedBeatIndex(null);
    setSelectedUnassignedBeatIds([]);
    setBatchSceneId('');
    window.setTimeout(() => document.querySelector('[data-script-issues]')?.scrollIntoView({block: 'start', behavior: 'smooth'}), 40);
  }
  function openReviewQueueItem(item: {kind: string; sourceKey: string; beatIds: string[]; targetId: string}) {
    if (item.kind === 'duration') {
      document.querySelector('[data-duration-decision]')?.scrollIntoView({block: 'center', behavior: 'smooth'});
      return;
    }
    if (item.kind === 'duplicate_narration') {
      focusDuplicateGroup({key: item.sourceKey});
      return;
    }
    focusScriptIssue('unlinked');
    const targets = new Set(item.beatIds);
    setSelectedUnassignedBeatIds([]);
    window.setTimeout(() => {
      const row = Array.from(document.querySelectorAll<HTMLElement>('[data-script-row]')).find((node) => targets.has(node.getAttribute('data-script-row') || ''));
      row?.scrollIntoView({block: 'center', behavior: 'smooth'});
    }, 120);
  }

  function focusDuplicateGroup(group: {key: string}) {
    setFocusedDuplicateGroup(group.key);
    setScriptFilter('issues');
    setScriptIssueFocus('duplicate');
    setScriptPage(0);
    setExpandedBeatIndex(null);
    window.setTimeout(() => document.querySelector('[data-script-issues]')?.scrollIntoView({block: 'start', behavior: 'smooth'}), 40);
  }
  function toggleUnassignedBeat(beatId: string, checked: boolean) {
    setSelectedUnassignedBeatIds((current) => checked ? Array.from(new Set([...current, beatId])) : current.filter((id) => id !== beatId));
  }
  function selectAllUnassignedBeats() {
    setSelectedUnassignedBeatIds(scriptView.sceneAssignment.rows.filter((row) => row.state !== 'linked').map((row) => row.beatId).filter(Boolean));
  }
  async function applyBatchScene() {
    if (!detail || batchSceneBusy || dirty || !batchSceneId || !selectedUnassignedBeatIds.length) return;
    setBatchSceneBusy(true);
    setError(null);
    try {
      const assigned = assignScenesToBeats(draftBeats, selectedUnassignedBeatIds, batchSceneId);
      if (!assigned.changedIndexes.length) {
        setNotice('所选段落已经关联这个场景');
        return;
      }
      const nextScript = {...draftScript, beats: assigned.beats};
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {workspace_root: workspace, creative_id: detail.id, expected_updated_at: detail.updated_at, section: 'script', value: nextScript});
      absorbCreative(result.creative);
      setValidation(null);
      setSelectedUnassignedBeatIds([]);
      setBatchSceneId('');
      setNotice(`已为 ${assigned.changedIndexes.length} 个段落关联场景，保存为第 ${result.creative.revision} 版`);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '批量关联场景没有保存，请重试。'));
    } finally {
      setBatchSceneBusy(false);
    }
  }
  async function saveScriptReviewIssue(draft: any) {
    if (!detail || busy) return;
    if (dirty) {
      setNotice('脚本还有未保存修改，先保存本节再记录审校意见');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const merged = mergeReviewIssueDrafts(creativeFeedback, [draft]);
      if (!merged.added) { setNotice('这条审校意见已经存在'); return; }
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {workspace_root: workspace, creative_id: detail.id, expected_updated_at: detail.updated_at, section: 'creative_feedback', creative_feedback: merged.items});
      absorbCreative(result.creative);
      setValidation(null);
      setNotice(`已记录审校意见，保存为第 ${result.creative.revision} 版`);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '审校意见没有保存，请重试。'));
    } finally {
      setBusy(false);
    }
  }
  async function saveScriptDurationDecision(action: ScriptDurationAction) {
    if (!detail || scriptDecisionBusy || !action) return;
    setScriptDecisionBusy(true);
    setError(null);
    try {
      const nextScript = durationDecisionRecord(draftScript, {action, note: scriptDecisionNote});
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {workspace_root: workspace, creative_id: detail.id, expected_updated_at: detail.updated_at, section: 'script', value: nextScript});
      absorbCreative(result.creative);
      setValidation(null);
      setScriptDecisionAction('');
      setNotice(`已记录时长处理方式，保存为第 ${result.creative.revision} 版`);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '时长处理方式没有保存，请重试。'));
    } finally {
      setScriptDecisionBusy(false);
    }
  }
  function patch(key: string, value: any) {
    setEditing((prev) => ({...(prev ?? {}), [key]: value}));
    markDirty();
  }
  function patchArray(section: string, index: number, key: string, value: any) {
    setEditing((prev) => {
      const list = asArray(prev?.[section]).map((item, i) => (i === index ? {...item, [key]: value} : item));
      return {...(prev ?? {}), [section]: list};
    });
    markDirty();
  }
  function selectDirection(id: string) {
    setEditing((prev) => ({
      ...(prev ?? {}),
      selected_direction_id: id,
      selection_reason: asText(prev?.selected_direction_id) === id ? asText(prev?.selection_reason) : asText((prev?.items ?? []).find((item: any) => asText(item.id) === id)?.selection_reason),
    }));
    markDirty();
  }

  function addArrayItem(section: string, item: any) {
    setEditing((prev) => ({...(prev ?? {}), [section]: [...asArray(prev?.[section]), item]}));
    markDirty();
  }
  function removeArrayItem(section: string, index: number) {
    setEditing((prev) => ({...(prev ?? {}), [section]: asArray(prev?.[section]).filter((_, i) => i !== index)}));
    markDirty();
  }
  function patchNestedObject(section: string, index: number, field: string, key: string, value: any) {
    setEditing((prev) => {
      const list = asArray(prev?.[section]).map((item, itemIndex) => itemIndex === index ? {...item, [field]: {...(item?.[field] ?? {}), [key]: value}} : item);
      return {...(prev ?? {}), [section]: list};
    });
    markDirty();
  }
  function patchNestedArray(section: string, index: number, field: string, childIndex: number, key: string, value: any) {
    setEditing((prev) => {
      const list = asArray(prev?.[section]).map((item, itemIndex) => {
        if (itemIndex !== index) return item;
        const children = asArray(item?.[field]).map((child, current) => current === childIndex ? {...child, [key]: value} : child);
        return {...item, [field]: children};
      });
      return {...(prev ?? {}), [section]: list};
    });
    markDirty();
  }
  function addNestedItem(section: string, index: number, field: string, child: any) {
    setEditing((prev) => {
      const list = asArray(prev?.[section]).map((item, itemIndex) => itemIndex === index ? {...item, [field]: [...asArray(item?.[field]), child]} : item);
      return {...(prev ?? {}), [section]: list};
    });
    markDirty();
  }
  function removeNestedItem(section: string, index: number, field: string, childIndex: number) {
    setEditing((prev) => {
      const list = asArray(prev?.[section]).map((item, itemIndex) => itemIndex === index ? {...item, [field]: asArray(item?.[field]).filter((_, current) => current !== childIndex)} : item);
      return {...(prev ?? {}), [section]: list};
    });
    markDirty();
  }
  function patchShotsBulk(indices: number[], key: string, value: any) {
    setEditing((prev) => {
      const list = [...asArray(prev?.shots)];
      for (const index of indices) {
        if (list[index]) list[index] = {...list[index], [key]: value};
      }
      return {...(prev ?? {}), shots: list};
    });
    markDirty();
  }
  function deleteShots(indices: number[]) {
    if (!indices.length) return;
    setEditing((prev) => {
      const shots = asArray(prev?.shots).filter((_, index) => !indices.includes(index));
      const grid = {...asRecord(prev?.storyboard_grid), shot_order: shots.map((shot: any) => asText(shot?.id)).filter(Boolean), cell_map: []};
      return {...(prev ?? {}), shots, storyboard_grid: grid};
    });
    markDirty();
    setEditingShotIndex(null);
  }
  function addShot() {
    setEditing((prev) => {
      const shots = [...asArray(prev?.shots)];
      const index = shots.length;
      shots.push({id: `shot${index + 1}`, shot: '', beat_id: '', duration_seconds: 5, visual: '', text: '', provider: '', technique: '', prompt: '', fallback_provider: '', status: 'planned'});
      const grid = {...asRecord(prev?.storyboard_grid), shot_order: shots.map((shot: any) => asText(shot?.id)).filter(Boolean), cell_map: []};
      return {...(prev ?? {}), shots, storyboard_grid: grid};
    });
    markDirty();
    setEditingShotIndex(asArray(editing?.shots).length);
  }

  function moveArrayItem(section: string, index: number, delta: number) {
    setEditing((prev) => {
      const list = [...asArray(prev?.[section])];
      const next = index + delta;
      if (next < 0 || next >= list.length) return prev ?? {};
      [list[index], list[next]] = [list[next], list[index]];
      return {...(prev ?? {}), [section]: list};
    });
    markDirty();
  }

  function moveStoryboardShot(index: number, delta: number) {
    setEditing((prev) => {
      const shots = [...asArray(prev?.shots)];
      const next = index + delta;
      if (next < 0 || next >= shots.length) return prev ?? {};
      [shots[index], shots[next]] = [shots[next], shots[index]];
      const grid = {...asRecord(prev?.storyboard_grid), shot_order: shots.map((shot: any) => asText(shot?.id)).filter(Boolean), cell_map: []};
      return {...(prev ?? {}), shots, storyboard_grid: grid};
    });
    markDirty();
  }

  function updateStoryboardGrid(next: Record<string, any>) {
    setEditing((prev) => ({...(prev ?? {}), storyboard_grid: next}));
    markDirty();
  }

  async function createCanvasAgentPlan(plan: CanvasAgentPlanDraft) {
    if (!detail) return;
    if (dirty) throw new Error('先保存画布布局，再生成 Agent 动作计划。');
    setBusy(true);
    setError(null);
    try {
      const created = await callCapability<any>('media.workbench.atelier.proposal.create', {
        workspace_root: workspace,
        creative_id: detail.id,
        intent: plan.intent,
        operations: plan.operations,
        preconditions: plan.preconditions,
        cost_estimate: plan.cost_estimate,
        cost_currency: plan.cost_currency,
        cost_basis: plan.cost_basis,
        risk_notes: plan.risk_notes,
        agent_source: {model: 'himind-agent.canvas-selection-planner'},
      });
      if (created.state === 'blocked') {
        const blockers = asArray(created.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
        throw new Error(blockers || 'Agent 动作计划未通过预检。');
      }
      const refreshed = await callCapability<{creative: CreativePackage}>('media.workbench.creative.get', {workspace_root: workspace, creative_id: detail.id});
      absorbCreative(refreshed.creative);
      const latest = await loadAtelierCanvasDataFor(refreshed.creative);
      setEditing(latest.view);
      absorbAtelierObjects(refreshed.creative.id, latest.objects);
      setAtelierProposals(latest.proposals);
      setNotice('Agent 动作计划已生成，等待核对影响与费用后确认。');
    } finally {
      setBusy(false);
    }
  }

  async function confirmAtelierProposal(proposal: Record<string, any>) {
    if (!detail) return;
    if (asText(proposal.schema) === 'himind.video.agent-shot-resource-proposal.v1') {
      setBusy(true);
      setError(null);
      try {
        const result2 = await callCapability<any>('media.workbench.shot.proposal.apply', {
          workspace_root: workspace,
          creative_id: detail.id,
          proposal_id: asText(proposal.proposal_id),
          confirmation_token: asText(proposal.confirmation_token),
          shot_id: asText(proposal.shot_id),
          project_id: asText(proposal.project_id),
          asset_id: asText(proposal.asset_id),
          version: asText(proposal.asset_version),
          resource_id: asText(proposal.resource_id),
        });
        if (result2.state === 'blocked') {
          const blockers2 = asArray(result2.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
          throw new Error(blockers2 || '可复用资源提案没有执行，请刷新后重试。');
        }
        absorbCreative(result2.result?.creative as CreativePackage);
        const canvasResult2 = await callCapability<any>('media.workbench.atelier.canvas.get', {workspace_root: workspace, creative_id: detail.id});
        absorbAtelierObjects(detail.id, canvasResult2.objects);
        setAtelierProposals(asArray(canvasResult2.proposals));
        setDirty(false);
        setNotice('可复用资源提案已确认执行');
      } catch (err) {
        setError(friendlyError(err instanceof Error ? err.message : String(err), '可复用资源提案执行失败，请重试。'));
      } finally {
        setBusy(false);
      }
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<any>('media.workbench.atelier.proposal.apply', {
        workspace_root: workspace,
        creative_id: detail.id,
        proposal_id: asText(proposal.proposal_id),
        confirmation_token: asText(proposal.confirmation_token),
        confirmed: true,
      });
      if (result.state === 'blocked') {
        const blockers = asArray(result.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '画布提案没有执行，请刷新后重试。');
      }
      absorbCreative(result.creative as CreativePackage);
      if (asText(asRecord(result.document).schema)) setEditing(canvasV2ToLegacyView(result.document));
      else if (result.canvas) setEditing(clone(result.canvas));
      absorbAtelierObjects(detail.id, result.objects);
      setAtelierProposals(asArray(result.creative?.atelier_proposals));
      setDirty(false);
      setNotice('画布提案已确认执行');
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '画布提案执行失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }
  async function undoAtelierProposal(proposal: Record<string, any>) {
    if (!detail) return;
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<any>('media.workbench.atelier.proposal.undo', {
        workspace_root: workspace,
        creative_id: detail.id,
        proposal_id: asText(proposal.proposal_id),
      });
      if (result.state === 'blocked') {
        const blockers = asArray(result.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
        throw new Error(blockers || 'Agent 提案暂不能撤销，请刷新后重试。');
      }
      const creative = result.creative as CreativePackage;
      absorbCreative(creative);
      if (asText(asRecord(result.document).schema)) setEditing(canvasV2ToLegacyView(result.document));
      else if (result.canvas) setEditing(clone(result.canvas));
      if (result.objects) absorbAtelierObjects(creative.id, result.objects);
      setAtelierProposals(asArray((creative as any)?.atelier_proposals));
      setDirty(false);
      setNotice('已撤销最近应用的 Agent 提案');
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), 'Agent 提案撤销失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function rejectAtelierProposal(proposal: Record<string, any>) {
    if (!detail) return;
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<any>('media.workbench.atelier.proposal.reject', {
        workspace_root: workspace,
        creative_id: detail.id,
        proposal_id: asText(proposal.proposal_id),
        note: '用户在创作画布中拒绝',
      });
      absorbCreative(result.creative as CreativePackage);
      setAtelierProposals(asArray(result.creative?.atelier_proposals));
      setDirty(false);
      setNotice('画布提案已拒绝');
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '画布提案拒绝失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function createCanvasObject(kind: 'scene' | 'shot' | 'asset_anchor' | 'character', position?: {x: number; y: number}, characterID?: string) {
    if (!detail) return;
    if (dirty) {
      setNotice('画布布局还有未保存修改，先保存本节再快速添加对象');
      return;
    }
    setBusy(true);
    setError(null);
    let syncedCreative: CreativePackage | null = null;
    try {
      const stamp = Date.now().toString().slice(-8);
      let label = '';
      let newRefID = '';
      let sourceCreative: CreativePackage = detail;
      let legacyNode: Record<string, any> | undefined;
      if (kind === 'character') {
        if (!asText(characterID)) throw new Error('角色引用缺少角色 ID。');
        let character = asArray(sourceCreative.characters?.items).find((item: any) => asText(item?.id) === asText(characterID));
        const versionedCharacter = Boolean(character && asText(character.library_character_id) && Number(asRecord(character.character_library_snapshot).revision) > 0);
        if (!versionedCharacter) {
          const synced = await callCapability<any>('media.workbench.character.library.sync', {
            workspace_root: workspace,
            creative_id: sourceCreative.id,
            character_ids: [asText(characterID)].filter(Boolean),
          });
          if (synced.state === 'blocked') {
            const blockers = asArray(synced.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
            throw new Error(blockers || '角色没有同步到当前创作稿。');
          }
          const creative = asRecord(synced.creative);
          if (!asText(creative.id)) throw new Error('角色已同步，但创作稿没有返回，请刷新后重试。');
          sourceCreative = creative as CreativePackage;
          syncedCreative = sourceCreative;
          character = asArray(sourceCreative.characters?.items).find((item: any) => asText(item?.id) === asText(characterID));
        }
        if (!character) throw new Error('角色不存在，请先在角色库中创建或同步角色。');
        newRefID = asText(character.id);
        label = asText(character.name) || newRefID;
        const existingNode = asArray(asRecord(sourceCreative.atelier_canvas).nodes).find((node: any) => asText(node?.ref_type) === 'character' && asText(node?.ref_id) === newRefID);
        if (existingNode) {
          if (syncedCreative) absorbCreative(syncedCreative);
          setNotice(`${label}已在画布中，可直接拖动或打开角色四视图。`);
          return;
        }
        const safeID = newRefID.replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || stamp;
        legacyNode = {
          id: `node-character-${safeID}`,
          ref_type: 'character',
          ref_id: newRefID,
          x: position?.x ?? 80,
          y: position?.y ?? 140,
          width: 300,
          height: 220,
          collapsed: false,
          pinned: false,
          metadata: {title: label, character_id: newRefID, library_character_id: asText(character.library_character_id) || newRefID},
        };
      } else {
        let section = '';
        let value: Record<string, any> = {};
        if (kind === 'scene') {
          const items = asArray(detail.scenes?.items);
          section = 'scenes';
          label = '场景';
          newRefID = `scene-canvas-${stamp}`;
          value = {items: [...items, {id: newRefID, location: '未命名场景', time_of_day: '待定', character_ids: [], objective: '', conflict: '', turn: '', result: '', action: '', dialogue: [], mood: '', duration_seconds: 5, reference_assets: [], status: 'draft'}]};
        } else if (kind === 'shot') {
          const shots = asArray(detail.storyboard?.shots);
          const firstSceneID = asText(detail.scenes?.items?.[0]?.id);
          section = 'storyboard';
          label = '镜头';
          newRefID = `shot-canvas-${stamp}`;
          value = {shots: [...shots, {id: newRefID, shot: 'cinematic', beat_id: '', scene_id: firstSceneID, duration_seconds: 5, visual: '未命名镜头', text: '', provider: '', technique: '', prompt: '', fallback_provider: '', status: 'planned', reference_assets: [], anchor_ids: []}]};
        } else {
          const doc = asRecord(detail.asset_anchors);
          const items = asArray(doc.items);
          section = 'asset_anchors';
          label = '资产锚点';
          newRefID = `anchor-canvas-${stamp}`;
          value = {...doc, schema: asText(doc.schema) || 'himind.video.asset-anchor.v1', items: [...items, {id: newRefID, anchor_type: 'character', name: '未命名角色', status: 'draft', canonical_asset_ids: [], source_manifest_ref: '', continuity_key: `continuity-anchor-canvas-${stamp}`, constraints: {must_keep: [], avoid: [], continuity_rules: []}, expires_at: '', notes: ''}]};
        }
        const updated = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: detail.updated_at,
          section,
          value,
        });
        sourceCreative = updated.creative;
        const legacyNodes = asArray(asRecord(sourceCreative.atelier_canvas).nodes);
        legacyNode = legacyNodes.find((node: any) => asText(node?.ref_type) === kind && asText(node?.ref_id) === newRefID);
        if (!legacyNode) throw new Error(`${label}已写入创作稿，但没有生成画布节点投影。`);
      }
      const node = canvasV2NodeFromLegacyNode(legacyNode);
      if (position) {
        const placed = placeCanvasNodeWithoutOverlap(position, node, asArray(asRecord(asRecord(editing).__canvasV2).nodes));
        node.x = placed.x;
        node.y = placed.y;
      }
      const baseRevision = Number(asRecord(asRecord(sourceCreative).__canvasV2).revision) || Number(asRecord(asRecord(editing).__canvasV2).revision) || 0;
      const applied = await callCapability<any>('media.workbench.canvas.action-plan.apply', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: sourceCreative.updated_at,
        plan: {
          schema: 'himind.video.canvas-action-plan.v2',
          plan_id: `ui-quick-add-${newRefID}-${Date.now()}`,
          canvas_id: detail.id,
          base_canvas_revision: baseRevision,
          intent: `快速添加${label}`,
          mutations: [{id: `quick-add-${newRefID}`, action: 'node.create', node}],
          invocations: [],
          output_bindings: [],
          approval: {required: false},
          status: 'draft',
        },
      });
      if (applied.state === 'blocked') {
        const blockers = asArray(applied.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '画布节点没有创建，请刷新后重试。');
      }
      if (!asText(asRecord(applied.document).schema) || !applied.creative) {
        throw new Error('画布动作已提交，但没有返回有效的 V2 文档。');
      }
      absorbCreative(applied.creative as CreativePackage);
      setDirty(false);
      setNotice(kind === 'character' ? `已将角色「${label}」加入画布；四视图仍由角色库管理` : `已在画布中新增${label}，可继续拖动或建立连线`);
    } catch (err) {
      if (syncedCreative) absorbCreative(syncedCreative);
      setError(friendlyError(err instanceof Error ? err.message : String(err), '快速添加没有完成，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function confirmDiscard(message: string, confirmLabel = '放弃并继续') {
    const accepted = await confirm({
      title: '放弃未保存的修改？',
      message,
      confirmLabel,
      cancelLabel: '继续编辑',
      tone: 'warning',
    });
    if (accepted) sectionRecovery.clear();
    return accepted;
  }


  function handleCreativeTabKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>, tabs: TabID[], currentTab: TabID) {
    const currentIndex = tabs.indexOf(currentTab);
    if (currentIndex < 0) return;
    let nextIndex = currentIndex;
    if (event.key === 'ArrowRight') nextIndex = (currentIndex + 1) % tabs.length;
    else if (event.key === 'ArrowLeft') nextIndex = (currentIndex - 1 + tabs.length) % tabs.length;
    else if (event.key === 'Home') nextIndex = 0;
    else if (event.key === 'End') nextIndex = tabs.length - 1;
    else return;
    if (nextIndex === currentIndex) return;
    event.preventDefault();
    const nextTab = tabs[nextIndex];
    void (async () => {
      if (!(await changeTab(nextTab))) return;
      window.setTimeout(() => {
        const tab = document.getElementById(`creative-tab-${nextTab}`);
        if (!tab) return;
        // UI53: focus alone can leave a partially visible tab label clipped.
        tab.focus({preventScroll: true});
        tab.scrollIntoView({block: 'nearest', inline: 'nearest'});
      }, 0);
    })();
  }
  function selectInspectorTab(tab: InspectorTabID) {
    setInspectorTab(tab);
    if (tab === 'plan') void loadTimelinePlan();
  }

  function handleInspectorTabKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>, currentTab: InspectorTabID) {
    const tabIDs = INSPECTOR_TABS.map((tab) => tab.id);
    const currentIndex = tabIDs.indexOf(currentTab);
    if (currentIndex < 0) return;
    let nextIndex = currentIndex;
    if (event.key === 'ArrowRight') nextIndex = (currentIndex + 1) % tabIDs.length;
    else if (event.key === 'ArrowLeft') nextIndex = (currentIndex - 1 + tabIDs.length) % tabIDs.length;
    else if (event.key === 'Home') nextIndex = 0;
    else if (event.key === 'End') nextIndex = tabIDs.length - 1;
    else return;
    if (nextIndex === currentIndex) return;
    event.preventDefault();
    const nextTab = tabIDs[nextIndex];
    selectInspectorTab(nextTab);
    window.setTimeout(() => document.getElementById(`creative-inspector-tab-${nextTab}`)?.focus(), 0);
  }

  async function changeTab(next: TabID): Promise<boolean> {
    if (next === activeTab) return true;
    const hasUnsaved = dirty || (activeTab === 'series' && seriesDirty);
    if (hasUnsaved && !(await confirmDiscard('切换页面会丢失当前尚未保存的修改。', '放弃并切换'))) return false;
    if (activeTab === 'series' && next !== 'series') setSeriesDirty(false);
    if (next !== 'atelier') setLastCreativeTab(next);
    if (next === 'atelier') {
      setRailBeforeAtelier((current) => current === null ? railOpen : current);
      setRailOpen(false);
    } else if (activeTab === 'atelier') {
      setRailOpen(railBeforeAtelier ?? true);
      setRailBeforeAtelier(null);
    }
    setActiveTab(next);
    return true;
  }


  function closeShotEditor() {
    setTaskActionNotice(null);
    const returnToCanvas = shotEditorReturnToCanvasRef.current;
    storyboardSceneFilterRef.current = '';
    shotEditorReturnToCanvasRef.current = false;
    setEditingShotIndex(null);
    if (returnToCanvas && !dirty) {
      setActiveTab('atelier');
    } else if (returnToCanvas) {
      setNotice('修改已保留在分镜草稿中；保存本节后可返回画布。');
    }
  }

  async function openSceneInStoryboard(sceneId: string) {
    const scene = asArray(draftSceneItems).find((item: any) => asText(item?.id) === sceneId);
    setCrossViewSelection(creativeObjectRefForScene(scene ?? {id: sceneId}, detail?.id));
    storyboardSceneFilterRef.current = sceneId;
    if (!detail || !(await changeTab('storyboard'))) return;
    setStoryboardView('list');
    setStoryboardSceneFilter(sceneId);
    window.setTimeout(() => document.querySelector('[data-storyboard-scene-filter]')?.scrollIntoView({block: 'center', behavior: 'smooth'}), 120);
  }
  async function addMissingShotBatch(sceneId: string) {
    const plan = missingShotPlan({beats: draftBeats, scenes: draftSceneItems, shots: draftShots, sceneId});
    if (!plan.length) {
      setNotice('这场已经没有缺少镜头的段落');
      return;
    }
    storyboardSceneFilterRef.current = sceneId;
    pendingMissingShotRef.current = {sceneId, beatIds: plan.map((item) => item.beatId)};
    if (!detail || !(await changeTab('storyboard'))) {
      pendingMissingShotRef.current = null;
      return;
    }
    setStoryboardView('list');
    setStoryboardSceneFilter(sceneId);
    window.setTimeout(() => document.querySelector('[data-storyboard-scene-filter]')?.scrollIntoView({block: 'center', behavior: 'smooth'}), 120);
  }
  async function addMissingShot(sceneId: string, beatId: string) {
    storyboardSceneFilterRef.current = sceneId;
    pendingMissingShotRef.current = {sceneId, beatId};
    if (!detail || !(await changeTab('storyboard'))) {
      pendingMissingShotRef.current = null;
      return;
    }
    setStoryboardView('list');
    setStoryboardSceneFilter(sceneId);
    window.setTimeout(() => document.querySelector('[data-storyboard-scene-filter]')?.scrollIntoView({block: 'center', behavior: 'smooth'}), 120);
  }

  function openStoryboardShot(index: number) {
    const shot = asArray(draftShots)[index];
    if (!shot) return;
    setCrossViewSelection(creativeObjectRefForShot(shot, detail?.id));
    setEditingShotIndex(index);
  }

  async function openShotFromCanvas(shotID: string) {
    const index = asArray(detail?.storyboard?.shots).findIndex((shot: any) => asText(shot?.id) === shotID);
    if (index < 0) {
      setNotice(`找不到镜头 ${shotID}，请先刷新创作稿。`);
      return;
    }
    if (dirty && !(await confirmDiscard('打开镜头会离开当前画布，尚未保存的修改会丢失。', '放弃并打开'))) return;
    shotEditorCanvasSnapshotRef.current = clone(dirty ? asRecord(detail?.atelier_canvas) : draftAtelierCanvas);
    shotEditorCanvasRevisionRef.current = asText(detail?.updated_at);
    shotEditorOriginRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setCrossViewSelection(creativeObjectRefForShot(asArray(detail?.storyboard?.shots)[index], detail?.id));
    shotEditorReturnToCanvasRef.current = true;
    setActiveTab('storyboard');
    setEditingShotIndex(index);
  }


  function generateShotImageFromCanvas(shotID: string) {
    const index = asArray(detail?.storyboard?.shots).findIndex((shot: any) => asText(shot?.id) === shotID);
    if (index < 0) {
      setNotice(`找不到镜头 ${shotID}，请先刷新创作稿。`);
      return;
    }
    void produceShotImage(index);
  }

  async function cropShotImageFromCanvas(shotID: string, sourcePath: string, aspect: CanvasCropAspect): Promise<boolean> {
    if (!detail) return false;
    if (dirty) {
      setNotice('先保存本节，再加工镜头图片。');
      return false;
    }
    if (busy) return false;
    const currentShot = asArray(detail.storyboard?.shots).find((shot: any) => asText(shot?.id) === shotID);
    if (!currentShot) {
      setNotice(`找不到镜头 ${shotID}，请先刷新创作稿。`);
      return false;
    }
    const source = sourcePath.trim();
    if (!source) {
      setNotice('当前镜头没有可用于裁切的原图路径。');
      return false;
    }
    const selectedTake = asArray(currentShot.takes).find((take: any) => asText(take?.id) === asText(currentShot.selected_take_id))
      ?? asArray(currentShot.takes).find((take: any) => asText(take?.status) === 'selected')
      ?? asArray(currentShot.takes)[0]
      ?? {};
    const selectedManifest = asRecord(selectedTake?.generation_manifest);
    const priorCropManifest = asRecord(currentShot.generation_manifest);
    const lineageSourcePath = asText(priorCropManifest.source_path);
    const lineageSourceArtifactID = asText(priorCropManifest.source_artifact_id);
    const lineageSourceHash = asText(priorCropManifest.source_artifact_sha256);
    const hasOriginalSource = Boolean(lineageSourcePath && lineageSourceArtifactID && lineageSourceHash
      && ['image/png', 'image/jpeg'].includes(imageMimeType(lineageSourcePath)));
    const effectiveSource = hasOriginalSource ? lineageSourcePath : source;
    const effectiveSourceMime = imageMimeType(effectiveSource);
    if (effectiveSourceMime !== 'image/png' && effectiveSourceMime !== 'image/jpeg') {
      setNotice('确定性裁切目前只支持 PNG/JPEG 原图；请先生成或导入兼容图片。');
      return false;
    }
    const projectID = asText(asRecord(detail.links).project_id) || detail.id;
    const sourceHash = hasOriginalSource
      ? lineageSourceHash
      : asText(selectedTake?.sha256) || asText(selectedManifest.sha256);
    const sourceIdentity = hasOriginalSource ? lineageSourceArtifactID : stableFingerprint(`${shotID}|${sourceHash || source}`);
    const sourceArtifactID = hasOriginalSource ? lineageSourceArtifactID : `artifact-source-${sourceIdentity}`;
    const cropArtifactID = `artifact-crop-${stableFingerprint(`${sourceIdentity}|${aspect}`)}`;
    const outputPath = `.himind-media/creatives/${safePathSegment(detail.id)}/assets/${safePathSegment(shotID)}/crop-${aspect.replace(':', 'x')}-${stableFingerprint(`${sourceIdentity}|${aspect}`)}.png`;
    if (asText(selectedManifest.operation) === 'image.crop' && asText(selectedManifest.aspect) === aspect) {
      setNotice(`${shotID} 已存在 ${aspect} 裁切结果，本次复用同一 Artifact，不会重复登记。`);
      return true;
    }
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      // Reuse the original source Artifact for every aspect. Cropping a crop
      // would silently change resolution and lineage after the first result.
      let sourceArtifact: Record<string, any>;
      let registeredSourcePath = '';
      if (hasOriginalSource) {
        sourceArtifact = {artifact_id: lineageSourceArtifactID, sha256: lineageSourceHash};
        registeredSourcePath = lineageSourcePath;
      } else {
        const sourceRegistered = await callCapability<{artifact: Record<string, any>; path: string}>('media.workbench.artifact.register', {
          workspace_root: workspace,
          project_id: projectID,
          path: effectiveSource,
          artifact_id: sourceArtifactID,
          type: effectiveSourceMime,
          renderer: 'media-workbench/canvas-source',
        });
        sourceArtifact = asRecord(sourceRegistered?.artifact);
        registeredSourcePath = asText(sourceRegistered?.path);
      }
      if (!registeredSourcePath || !asText(sourceArtifact.artifact_id) || !asText(sourceArtifact.sha256)) {
        throw new Error('原图登记没有返回可用 Artifact。');
      }      const crop = await callCapability<any>('media.workbench.image.crop', {
        workspace_root: workspace,
        project_id: projectID,
        source_path: registeredSourcePath,
        output_path: outputPath,
        artifact_id: cropArtifactID,
        aspect,
      });
      if (asText(crop?.state) !== 'ready' || !asText(crop?.path) || !crop?.artifact) {
        throw new Error('裁切没有返回可用 Artifact。');
      }
      const cropArtifact = asRecord(crop.artifact);
      const cropArtifactIDResult = asText(cropArtifact.artifact_id);
      const outputSize = asRecord(crop.output_size);
      if (!cropArtifactIDResult || !asText(cropArtifact.sha256)) {
        throw new Error('裁切结果没有登记 Artifact 摘要。');
      }
      const attached = await callCapability<{creative: CreativePackage}>('media.workbench.shot.attach-asset', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: detail.updated_at,
        shot_id: shotID,
        path: asText(crop.path),
        provider: 'deterministic',
        model: 'image.crop',
        sha256: asText(cropArtifact.sha256),
        width: Number(outputSize.width) || 0,
        height: Number(outputSize.height) || 0,
        status: 'selected',
        mock: false,
        prompt: asText(currentShot.prompt || currentShot.visual),
        manifest: {
          operation: 'image.crop',
          source_operation: 'media.image.generate',
          source_path: registeredSourcePath,
          output_path: asText(crop.output_path || crop.path),
          artifact_path: asText(crop.path),
          aspect,
          crop: asRecord(crop.rect),
          crop_summary: `${aspect} · ${Number(outputSize.width) || '?'}×${Number(outputSize.height) || '?'}`,
          artifact_id: cropArtifactIDResult,
          source_artifact_id: asText(sourceArtifact.artifact_id),
          source_artifact_sha256: asText(sourceArtifact.sha256),
          result_artifact_id: cropArtifactIDResult,
          result_artifact_sha256: asText(cropArtifact.sha256),
        },
      });
      if (!attached?.creative) throw new Error('裁切结果已生成，但保存结果缺少创作稿。');
      let creative = attached.creative;
      const savedCanvas = await callCapability<{creative: CreativePackage; document: Record<string, any>}>('media.workbench.canvas.v2.merge-shot-chain', {
        workspace_root: workspace,
        creative_id: creative.id,
        expected_updated_at: creative.updated_at,
        shot_id: shotID,
        document: productionCanvasV2Document({
          creative,
          shot: currentShot,
          sourceArtifact: {
            artifactId: asText(sourceArtifact.artifact_id),
            uri: registeredSourcePath,
            sha256: asText(sourceArtifact.sha256),
            mimeType: effectiveSourceMime,
          },
          resultArtifact: {
            artifactId: cropArtifactIDResult,
            uri: asText(crop.path),
            sha256: asText(cropArtifact.sha256),
            mimeType: 'image/png',
          },
          aspect,
          rect: asRecord(crop.rect) as {x: number; y: number; width: number; height: number},
          outputWidth: Number(outputSize.width) || 0,
          outputHeight: Number(outputSize.height) || 0,
        }),
      });
      if (savedCanvas?.creative) creative = savedCanvas.creative;
      absorbCreative(creative);
      await loadShotStatus(creative.id);
      setNotice(`${shotID} 已生成 ${aspect} 裁切结果，并保存单镜生产链。`);
      return true;
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '图片裁切没有完成，请重试。'));
      return false;
    } finally {
      setBusy(false);
    }
  }  async function openTimelineFromCanvas() {
    const projectID = asText(detail?.links?.project_id);
    if (!projectID || !onOpenTimeline) return;
    if (dirty && !(await confirmDiscard('离开画布会丢失当前尚未保存的修改。', '放弃并离开'))) return;
    onOpenTimeline(projectID, crossViewSelection);
  }

  async function saveSection({automatic = false}: {automatic?: boolean} = {}) {
    if (!detail || !editing) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      let result: {creative: CreativePackage};
      let expectedUpdatedAt = detail.updated_at;
      if (activeTab === 'directions') {
        const selectedId = asText(editing.selected_direction_id);
        const items = asArray(editing.items).map((direction: any) => {
          const id = asText(direction.id);
          return {
            ...direction,
            status: id === selectedId ? 'selected' : asText(direction.status) === 'selected' ? 'proposed' : asText(direction.status),
            selection_reason: id === selectedId ? asText(editing.selection_reason) : asText(direction.selection_reason),
          };
        });
        result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: expectedUpdatedAt,
          section: 'directions',
          directions: items,
        });
        expectedUpdatedAt = result.creative.updated_at;
        result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: expectedUpdatedAt,
          section: 'selected_direction',
          value: {selected_direction_id: selectedId, selection_reason: asText(editing.selection_reason)},
        });
      } else if (activeTab === 'review') {
        result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: expectedUpdatedAt,
          section: 'script_review',
          value: asRecord(editing.script_review),
        });
        expectedUpdatedAt = result.creative.updated_at;
        result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: expectedUpdatedAt,
          section: 'creative_feedback',
          creative_feedback: asArray(editing.creative_feedback),
        });
      } else if (activeTab === 'atelier') {
        const document = canvasV2DocumentFromLegacyView(editing);
        const canvasResult = await callCapability<any>('media.workbench.canvas.v2.save', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: detail.updated_at,
          document,
        });
        if (!asText(asRecord(canvasResult.document).schema)) {
          throw new Error('画布已提交，但没有返回有效的 Canvas V2 文档。');
        }
        setEditing(canvasV2ToLegacyView(canvasResult.document));
        result = {creative: canvasResult.creative as CreativePackage};
      } else if (activeTab === 'storyboard') {
        result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: expectedUpdatedAt,
          section: 'storyboard',
          value: {shots: clone(asArray(editing.shots))},
        });
        const grid = asRecord(editing.storyboard_grid);
        if (Object.keys(grid).length) {
          const gridResult = await callCapability<any>('media.workbench.storyboard.grid.update', {
            workspace_root: workspace,
            creative_id: detail.id,
            expected_updated_at: result.creative.updated_at,
            grid,
          });
          if (gridResult.state === 'blocked') {
            const blockers = asArray(gridResult.blockers).map((item: any) => asText(item?.message || item)).filter(Boolean).join('；');
            throw new Error(blockers || '宫格保存没有完成，请检查镜头顺序和比较选择。');
          }
          result = {creative: gridResult.creative as CreativePackage};
        }
      } else if (activeTab === 'reference') {
        setNotice('参考视频分析不需要保存创作稿');
        return;
      } else {
        result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: expectedUpdatedAt,
          section: activeTab,
          value: editing,
        });
      }
      absorbCreative(result.creative);
      setDirty(false);
      sectionRecovery.clear();
      setRemoteUpdate(null);
      dismissedRemoteRef.current = 0;
      setNotice(automatic ? `画布已自动保存为第 ${result.creative.revision} 版` : `${TABS.find((tab) => tab.id === activeTab)?.label ?? activeTab}已保存为第 ${result.creative.revision} 版`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function bindWorkflow(binding: {workflow_id: string; version: string; package_digest: string} | null) {
    if (!detail || busy || dirty) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const nextProduction = clone(asRecord(detail.production));
      if (binding) nextProduction.workflow_binding = binding;
      else delete nextProduction.workflow_binding;
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: detail.updated_at,
        section: 'production',
        value: nextProduction,
      });
      absorbCreative(result.creative);
      setValidation(null);
      setNotice(binding
        ? `工作流已绑定为第 ${result.creative.revision} 版`
        : `工作流绑定已解除，创作稿更新为第 ${result.creative.revision} 版`);
      return result.creative;
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function frameUrlFor(pathValue: string): Promise<string> {
    if (!pathValue) return '';
    const file = await readPreviewFile(workspace, pathValue);
    return URL.createObjectURL(bytesToBlob(file.bytes, pathValue.toLowerCase().endsWith('.png') ? 'image/png' : 'image/jpeg'));
  }

  function replaceFrameUrls(next: {reference?: string; target?: string}) {
    setReferenceFrameUrls((prev) => {
      if (prev.reference) URL.revokeObjectURL(prev.reference);
      if (prev.target) URL.revokeObjectURL(prev.target);
      return next;
    });
  }

  function clearStyleTransferResults() {
    referenceProfileRequestSequenceRef.current += 1;
    styleAuditRequestSequenceRef.current += 1;
    setReferenceBusy(false);
    setReferenceProfile(null);
    setReferenceProfilePath('');
    setStyleAudit(null);
    setStyleLinkResult(null);
    replaceFrameUrls({});
  }

  function clearStyleAuditResult() {
    setStyleManualReview(null);
    setStyleManualReviewMeta({auditSHA256: '', targetVideoSHA256: ''});
    setStyleManualReviewDraft(emptyStyleManualReviewDraft());
    setStyleManualReviewBusy(false);
    setStyleManualReviewNotice(null);
    styleAuditRequestSequenceRef.current += 1;
    setReferenceBusy(false);
    setStyleAudit(null);
    setStyleLinkResult(null);
    setStyleSampleVideo((previous) => clearStyleSampleVideo(previous, (url) => URL.revokeObjectURL(url)));
    setReferenceFrameUrls((prev) => {
      if (prev.target) URL.revokeObjectURL(prev.target);
      return {reference: prev.reference};
    });
  }

  function updateStyleTransferDeclaration(next: Partial<StyleTransferDeclarationForm>) {
    setStyleTransferDeclaration((current) => ({...current, ...next}));
    clearStyleAuditResult();
  }

  async function loadSourceManifest(ref = sourceManifestRef) {
    const normalizedRef = ref.trim();
    if (!normalizedRef) {
      setError('填写来源记录 ID 或工作区内的 JSON 路径');
      return;
    }
    const requestSequence = ++sourceManifestLoadSequenceRef.current;
    setSourceManifestBusy(true);
    setError(null);
    setStyleLinkResult(null);
    try {
      const result = await callCapability<any>('media.workbench.source.manifest.get', {
        workspace_root: workspace,
        source_manifest_ref: normalizedRef,
      });
      if (requestSequence !== sourceManifestLoadSequenceRef.current) return;
      clearStyleTransferResults();
      setStyleTransferDeclaration(emptyStyleTransferDeclaration);
      setTargetVideoPath('');
      setSourceManifest(result);
      const manifest = asRecord(result.manifest);
      setReferenceVideoPath(asText(manifest.path));
      const reference = asRecord(manifest.reference);
      const declaration = asRecord(reference.style_transfer_declaration);
      if (typeof declaration.commercial_use === 'boolean' || typeof declaration.reference_rights_confirmed === 'boolean' || typeof declaration.has_brand_assets === 'boolean' || typeof declaration.has_people === 'boolean' || typeof declaration.has_third_party_music === 'boolean') {
        setStyleTransferDeclaration({
          commercialUse: typeof declaration.commercial_use === 'boolean' ? declaration.commercial_use : null,
          referenceRightsConfirmed: typeof declaration.reference_rights_confirmed === 'boolean' ? declaration.reference_rights_confirmed : null,
          hasBrandAssets: typeof declaration.has_brand_assets === 'boolean' ? declaration.has_brand_assets : null,
          hasPeople: typeof declaration.has_people === 'boolean' ? declaration.has_people : null,
          hasThirdPartyMusic: typeof declaration.has_third_party_music === 'boolean' ? declaration.has_third_party_music : null,
          riskItemsReviewed: declaration.risk_items_reviewed === true,
        });
      }
      const transfer = asRecord(result.style_transfer);
      const profileProjection = asRecord(transfer.profile);
      const profileRecord = asRecord(profileProjection.record);
      const auditProjection = asRecord(transfer.audit);
      const auditRecord = asRecord(auditProjection.record);
      if (asText(transfer.style_profile_id)) {
        setReferenceProfile(asText(transfer.profile_record_state) === 'ready' ? profileRecord : null);
        setReferenceProfilePath(asText(profileProjection.artifact_path));
        setReferenceVideoPath(asText(asRecord(profileRecord.source).path) || asText(manifest.path));
        const framePath = asArray(profileRecord.keyframes)[0]?.path;
        let referenceUrl = '';
        if (framePath) {
          try {
            referenceUrl = await frameUrlFor(asText(framePath));
          } catch {
            referenceUrl = '';
          }
        }
        if (requestSequence !== sourceManifestLoadSequenceRef.current) {
          if (referenceUrl) URL.revokeObjectURL(referenceUrl);
          return;
        }
        replaceFrameUrls({reference: referenceUrl});
      }
      if (asText(transfer.originality_report_id)) {
        setStyleAudit(asText(transfer.audit_record_state) === 'ready' ? auditRecord : null);
        setTargetVideoPath(asText(auditRecord.target_video_path));
      }
      setNotice(asText(result.state) === 'ready' ? '来源记录已读取，文件完整性与许可状态已显示' : '来源记录已读取，但仍有信息待补');
    } catch (err) {
      if (requestSequence !== sourceManifestLoadSequenceRef.current) return;
      setSourceManifest(null);
      clearStyleTransferResults();
      setStyleTransferDeclaration(emptyStyleTransferDeclaration);
      setTargetVideoPath('');
      setError(referenceInputError(err instanceof Error ? err.message : String(err), '来源记录'));
    } finally {
      if (requestSequence === sourceManifestLoadSequenceRef.current) setSourceManifestBusy(false);
    }
  }

  async function analyzeReference() {
    if (!referenceVideoPath.trim()) {
      setNotice('先填写工作区内的参考视频路径');
      return;
    }
    clearStyleTransferResults();
    const requestSequence = ++referenceProfileRequestSequenceRef.current;
    const sourcePath = referenceVideoPath.trim();
    setReferenceBusy(true);
    setError(null);
    setNotice(null);
    try {
      try {
        await readPreviewFile(workspace, sourcePath);
      } catch {
        if (requestSequence !== referenceProfileRequestSequenceRef.current) return;
        setError('找不到参考视频。请确认文件仍在工作区，然后重试。');
        return;
      }
      const result = await callCapability<any>('media.workbench.visual.reference.style-profile', {
        workspace_root: workspace,
        video_path: sourcePath,
        sample_count: 8,
        scene_threshold: 0.25,
      });
      if (requestSequence !== referenceProfileRequestSequenceRef.current) return;
      setReferenceProfile(result.profile);
      setReferenceProfilePath(asText(result.profile_path));
      setStyleAudit(null);
      setStyleLinkResult(null);
      const framePath = asArray(result.profile?.keyframes)[0]?.path;
      const referenceUrl = framePath ? await frameUrlFor(asText(framePath)) : '';
      if (requestSequence !== referenceProfileRequestSequenceRef.current) {
        if (referenceUrl) URL.revokeObjectURL(referenceUrl);
        return;
      }
      replaceFrameUrls({reference: referenceUrl});
      setNotice(`参考视频分析完成：${asArray(result.profile?.dimensions).length} 个风格维度`);
    } catch (err) {
      if (requestSequence !== referenceProfileRequestSequenceRef.current) return;
      setError(referenceInputError(err instanceof Error ? err.message : String(err)));
    } finally {
      if (requestSequence === referenceProfileRequestSequenceRef.current) setReferenceBusy(false);
    }
  }

  async function runStyleAudit() {
    if (!referenceProfilePath || !targetVideoPath.trim()) {
      setNotice('先分析参考视频，并填写待检查的成片或样片路径');
      return;
    }
    const declaration = styleTransferDeclaration;
    if (declaration.commercialUse === null || declaration.referenceRightsConfirmed === null || declaration.hasBrandAssets === null || declaration.hasPeople === null || declaration.hasThirdPartyMusic === null || !declaration.riskItemsReviewed) {
      setError('先填写用途与权利信息，并完成品牌、人物和音乐风险核对');
      return;
    }
    clearStyleAuditResult();
    const requestSequence = ++styleAuditRequestSequenceRef.current;
    const profilePath = referenceProfilePath;
    const targetPath = targetVideoPath.trim();
    setReferenceBusy(true);
    setError(null);
    setNotice(null);
    try {
      try {
        const targetFile = await readPreviewFile(workspace, targetPath);
        setStyleManualReview(null);
        setStyleManualReviewMeta({auditSHA256: '', targetVideoSHA256: ''});
        setStyleManualReviewDraft(emptyStyleManualReviewDraft());
        setStyleManualReviewNotice(null);
        setStyleSampleVideo((previous) => replaceStyleSampleVideo(
          previous,
          targetPath,
          () => URL.createObjectURL(bytesToBlob(targetFile.bytes, targetFile.kind || 'video/mp4')),
          (url) => URL.revokeObjectURL(url),
        ));
      } catch {
        if (requestSequence !== styleAuditRequestSequenceRef.current) return;
        setError('找不到待检查视频。请确认文件仍在工作区，然后重试。');
        return;
      }
      const result = await callCapability<any>('media.workbench.visual.reference.style-compare', {
        workspace_root: workspace,
        profile_path: profilePath,
        video_path: targetPath,
        sample_count: 8,
        scene_threshold: 0.2,
        commercial_use: declaration.commercialUse,
        reference_rights_confirmed: declaration.referenceRightsConfirmed,
        has_brand_assets: declaration.hasBrandAssets,
        has_people: declaration.hasPeople,
        has_third_party_music: declaration.hasThirdPartyMusic,
      });
      if (requestSequence !== styleAuditRequestSequenceRef.current) return;
      setStyleAudit(result.report);
      setStyleLinkResult(null);
      await loadStyleManualReview(asText(result.report?.id));
      const targetFramePath = asArray(result.target_profile?.keyframes)[0]?.path;
      const referenceFramePath = asArray(referenceProfile?.keyframes)[0]?.path;
      const referenceUrl = referenceFramePath ? await frameUrlFor(asText(referenceFramePath)) : '';
      const targetUrl = targetFramePath ? await frameUrlFor(asText(targetFramePath)) : '';
      if (requestSequence !== styleAuditRequestSequenceRef.current) {
        if (referenceUrl) URL.revokeObjectURL(referenceUrl);
        if (targetUrl) URL.revokeObjectURL(targetUrl);
        return;
      }
      replaceFrameUrls({reference: referenceUrl, target: targetUrl});
      setNotice(asText(result.report?.decision) === 'approved' ? '自动检查通过，仍需人工审片' : `自动检查：${auditDecisionLabel(asText(result.report?.decision))}`);
    } catch (err) {
      if (requestSequence !== styleAuditRequestSequenceRef.current) return;
      setError(referenceInputError(err instanceof Error ? err.message : String(err), '待检查视频'));
    } finally {
      if (requestSequence === styleAuditRequestSequenceRef.current) setReferenceBusy(false);
    }
  }

  async function saveStyleTransferLink() {
    const sourceRef = asText(sourceManifest?.source_manifest_ref || sourceManifestRef).trim();
    const profileID = asText(referenceProfile?.id).trim();
    const auditID = asText(styleAudit?.id).trim();
    const declaration = styleTransferDeclaration;
    if (!sourceManifest || !profileID || !auditID) {
      setError('先读取来源记录、分析参考视频并完成风格检查');
      return;
    }
    if (declaration.commercialUse === null || declaration.referenceRightsConfirmed === null || declaration.hasBrandAssets === null || declaration.hasPeople === null || declaration.hasThirdPartyMusic === null || !declaration.riskItemsReviewed) {
      setError('先填写用途与权利信息，并完成品牌、人物和音乐风险核对');
      return;
    }
    setStyleLinkBusy(true);
    setError(null);
    setStyleLinkResult(null);
    try {
      const fresh = await callCapability<any>('media.workbench.source.manifest.get', {
        workspace_root: workspace,
        source_manifest_ref: sourceRef,
      });
      if (asText(fresh.manifest_sha256) !== asText(sourceManifest.manifest_sha256)) {
        setSourceManifest(fresh);
        setStyleLinkResult({state: 'conflict', message: '来源记录已更新，已重新读取；请核对后再保存'});
        return;
      }
      if (asText(fresh.integrity?.state) !== 'verified') {
        setSourceManifest(fresh);
        setStyleLinkResult({state: 'blocked', message: '来源文件完整性未通过，暂不能关联风格分析'});
        return;
      }
      const result = await callCapability<any>('media.workbench.source.style-transfer.link', {
        workspace_root: workspace,
        source_manifest_ref: sourceRef,
        expected_manifest_sha256: asText(fresh.manifest_sha256),
        style_profile_id: profileID,
        style_audit_id: auditID,
        style_transfer_declaration: {
          commercial_use: declaration.commercialUse,
          reference_rights_confirmed: declaration.referenceRightsConfirmed,
          risk_items_reviewed: declaration.riskItemsReviewed,
          has_brand_assets: declaration.hasBrandAssets,
          has_people: declaration.hasPeople,
          has_third_party_music: declaration.hasThirdPartyMusic,
        },
      });
      setStyleLinkResult(result);
      if (asText(result.state) === 'updated') {
        setNotice('风格画像、检查报告和本次声明已关联到来源记录');
        await loadSourceManifest(sourceRef);
        setStyleLinkResult({state: 'updated', message: '风格画像、检查报告和本次声明已保存'});
      } else if (asText(result.state) === 'conflict') {
        setSourceManifest(await callCapability<any>('media.workbench.source.manifest.get', {workspace_root: workspace, source_manifest_ref: sourceRef}));
      }
    } catch (err) {
      setError(referenceInputError(err instanceof Error ? err.message : String(err), '保存风格关联'));
    } finally {
      setStyleLinkBusy(false);
    }
  }

  async function loadStyleManualReview(auditID = asText(styleAudit?.id).trim()) {
    if (!auditID) return;
    setStyleManualReviewBusy(true);
    setStyleManualReviewNotice(null);
    try {
      const result = await callCapability<any>('media.workbench.style.review.get', {workspace_root: workspace, style_audit_id: auditID});
      const review = asRecord(result.review) as StyleManualReview;
      setStyleManualReview(review);
      setStyleManualReviewMeta({auditSHA256: asText(result.audit_sha256), targetVideoSHA256: asText(result.target_video_sha256)});
      setStyleManualReviewDraft({
        action: (asText(review.action) || 'pending') as StyleManualReviewDraft['action'],
        reviewer: asText(review.reviewer),
        note: asText(review.note),
        watchedFullSample: review.watched_full_sample === true,
        originalityRiskConfirmed: review.originality_risk_confirmed === true,
        rightsBoundaryConfirmed: review.rights_boundary_confirmed === true,
      });
    } catch (err) {
      setStyleManualReview(null);
      setStyleManualReviewNotice({tone: 'error', message: referenceInputError(err instanceof Error ? err.message : String(err), '读取人工审片记录')});
    } finally {
      setStyleManualReviewBusy(false);
    }
  }

  async function saveStyleManualReview(action: StyleManualReviewDraft['action']) {
    const auditID = asText(styleAudit?.id).trim();
    if (!auditID) {
      setStyleManualReviewNotice({tone: 'error', message: '先完成风格检查，再记录人工审片结论'});
      return;
    }
    const reviewer = styleManualReviewDraft.reviewer.trim();
    if (!reviewer) {
      setStyleManualReviewNotice({tone: 'error', message: '填写审片人后再保存结论'});
      return;
    }
    if (!styleManualReviewMeta.auditSHA256 || !styleManualReviewMeta.targetVideoSHA256) {
      setStyleManualReviewNotice({tone: 'error', message: '缺少审计或样片摘要，请重新读取审片记录'});
      return;
    }
    if (action === 'approved' && (!styleManualReviewDraft.watchedFullSample || !styleManualReviewDraft.originalityRiskConfirmed || !styleManualReviewDraft.rightsBoundaryConfirmed)) {
      setStyleManualReviewNotice({tone: 'warn', message: '人工通过前，请完整播放样片，并确认原创风险和授权边界'});
      return;
    }
    if (action === 'returned' && !styleManualReviewDraft.note.trim()) {
      setStyleManualReviewNotice({tone: 'warn', message: '退回修改时，请写明需要调整的具体问题'});
      return;
    }
    setStyleManualReviewBusy(true);
    setStyleManualReviewNotice(null);
    try {
      const result = await callCapability<any>('media.workbench.style.review.record', {
        workspace_root: workspace, style_audit_id: auditID,
        expected_audit_sha256: styleManualReviewMeta.auditSHA256,
        expected_target_video_sha256: styleManualReviewMeta.targetVideoSHA256,
        review_action: action, reviewer, note: styleManualReviewDraft.note.trim(),
        watched_full_sample: styleManualReviewDraft.watchedFullSample,
        originality_risk_confirmed: styleManualReviewDraft.originalityRiskConfirmed,
        rights_boundary_confirmed: styleManualReviewDraft.rightsBoundaryConfirmed,
      });
      if (asText(result.state) === 'conflict') {
        setStyleManualReviewNotice({tone: 'error', message: asText(result.message) || '审计或样片已变化，请重新审片'});
        await loadStyleManualReview(auditID);
        return;
      }
      const saved = asRecord(result.review) as StyleManualReview;
      setStyleManualReview(saved);
      setStyleManualReviewDraft((current) => ({...current, action}));
      setStyleManualReviewNotice({tone: action === 'approved' ? 'ok' : 'warn', message: action === 'approved' ? '人工审片已通过，并已绑定当前审计与样片版本' : action === 'returned' ? '已记录退回原因' : '已保存为待复核'});
    } catch (err) {
      setStyleManualReviewNotice({tone: 'error', message: referenceInputError(err instanceof Error ? err.message : String(err), '保存人工审片')});
    } finally {
      setStyleManualReviewBusy(false);
    }
  }

  async function validate() {
    if (!selectedId) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const result = await callCapability<CreativeValidation>('media.workbench.creative.validate', {workspace_root: workspace, creative_id: selectedId});
      setValidation(result);
      setNotice(result.valid ? '创作稿检查通过' : `还有 ${result.issues?.length ?? 0} 个问题`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function loadShotStatus(creativeId: string) {
    try {
      const result = await retryCapacity(() => callCapability<ShotStatusResult>('media.workbench.shot.status', {workspace_root: workspace, creative_id: creativeId}));
      const map: Record<string, ShotProduceAsset> = {};
      for (const item of result.items ?? []) {
        const candidates = item.assets?.filter((entry) => entry.exists) ?? [];
        const asset = candidates[candidates.length - 1];
        if (asset) {
          map[item.shot_id] = {
            shot_id: item.shot_id,
            provider: item.provider || '',
            path: asset.path,
            preview_data_url: asset.preview_data_url,
            mock: item.mock,
            kind: isVideoPath(asset.path) ? 'video' : isImagePath(asset.path) ? 'image' : 'file',
          };
        }
      }
      setShotAssets(map);
    } catch {
      setShotAssets({});
    }
  }

  function absorbCreative(next: CreativePackage) {
    creativeSelectionSequenceRef.current += 1;
    setDetail(next);
    setItems((prev) => prev.map((item) => item.id === next.id
      ? {...item, title: next.title, status: next.status, revision: next.revision, updated_at: next.updated_at}
      : item));
    setRemoteUpdate(null);
    dismissedRemoteRef.current = 0;
  }

  async function saveBeatClaimRefs(beatID: string, claimRefs: string[]) {
    if (!detail || busy) throw new Error('创作稿正在保存其他修改，请稍后重试。');
    if (dirty) throw new Error('先保存画布布局，再编辑事实关联。');
    if (atelierObjectsState !== 'ready') throw new Error('事实主张尚未加载完成，请稍后重试。');
    const scriptValue = clone(asRecord(detail.script));
    let found = false;
    scriptValue.beats = asArray(scriptValue.beats).map((beat: any) => {
      if (asText(beat?.id) !== beatID) return beat;
      found = true;
      return {...beat, claim_refs: Array.from(new Set(claimRefs.map((value) => asText(value).trim()).filter(Boolean)))};
    });
    if (!found) throw new Error('当前节拍已变化，请刷新创作稿后重试。');
    setBusy(true);
    try {
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: detail.updated_at,
        section: 'script',
        value: scriptValue,
      });
      absorbCreative(result.creative);
      setValidation(null);
      setNotice(`事实关联已保存为第 ${result.creative.revision} 版`);
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      if (/creative was changed|expected_updated_at/i.test(message)) {
        throw new Error('创作稿版本已变化，请刷新后再保存关联。');
      }
      throw error;
    } finally {
      setBusy(false);
    }
  }

  async function persistVideoJob(shotID: string, task: MediaVideoTask, fingerprint: string, inputImage: string, resolution: '480p' | '720p', creativeOverride?: CreativePackage, generationPrompt = '', styleReference?: Record<string, any>) {
    const sourceCreative = creativeOverride ?? detail;
    if (!sourceCreative) return null;
    const shot = asArray(sourceCreative.storyboard?.shots).find((item: any) => asText(item.id) === shotID) ?? {};
    const previousManifest = asRecord(shot.generation_manifest);
    const previousJob = asRecord(shot.video_job);
    const prompt = generationPrompt || asText(previousJob.prompt) || asText(previousManifest.prompt) || asText(shot.prompt) || asText(shot.visual);
    const persistedStyleReference = styleReference ?? asRecord(previousJob.style_transfer_reference ?? previousManifest.style_transfer_reference);
    const result = await callCapability<{creative: CreativePackage}>('media.workbench.shot.video-job', {
      workspace_root: workspace,
      creative_id: sourceCreative.id,
      expected_updated_at: sourceCreative.updated_at,
      shot_id: shotID,
      job_id: task.job_id,
      status: task.status,
      progress: task.progress ?? 0,
      provider: 'ai.video',
      model: task.model || '',
      prompt,
      reference_assets: asArray(shot.reference_assets),
      duration_seconds: 5,
      error: task.error || '',
      manifest: {
        video_request_fingerprint: fingerprint,
        requested_resolution: resolution,
        requested_duration_seconds: 5,
        estimated_tokens: VIDEO_COST_ESTIMATE[resolution].tokens,
        estimated_cost_cny: VIDEO_COST_ESTIMATE[resolution].cny,
        generation_reason: asText(shot.generation_reason),
        input_image: inputImage,
        service_id: task.service_id || '',
        ...(Object.keys(persistedStyleReference).length ? {style_transfer_reference: persistedStyleReference} : {}),
      },
    });
    absorbCreative(result.creative);
    return result.creative;
  }

  async function loadVideoPreview(shotID: string, artifactId: string, path = '', kind = 'video', force = false, localFeedback = false, request?: symbol) {
    const previewKey = artifactId || path;
    if (!previewKey || (!force && videoPreviews[shotID]?.artifactId === previewKey)) return;
    try {
      const result = artifactId ? await readArtifact(workspace, artifactId) : await readPreviewFile(workspace, path);
      if (request && takePreviewRequests.current.get(shotID) !== request) return false;
      const mimeType = shotTakeMedia({path, kind}).mimeType;
      const resultType = result.kind?.includes('/') && result.kind !== 'application/octet-stream' ? result.kind : mimeType;
      const url = URL.createObjectURL(bytesToBlob(result.bytes, resultType));
      setVideoPreviews((prev) => {
        const previous = prev[shotID]?.url;
        if (previous && previous !== url) URL.revokeObjectURL(previous);
        return {...prev, [shotID]: {artifactId: previewKey, url}};
      });
      return true;
    } catch (err) {
      if (!localFeedback) setError(err instanceof Error ? err.message : String(err));
      return false;
    }
  }

  async function inspectOutputStyleAudit(takeID: string, expected: ReturnType<typeof presentOutputStyleAudit>) {
    if (outputAuditReport?.takeID === takeID && outputAuditReport.reportID === expected.report_id
      && outputAuditReport.path === expected.report_path && !outputAuditReport.error) {
      setOutputAuditReport(null);
      return;
    }
    if (!expected.report_path || !expected.report_id) return;
    if (outputAuditBusy) return;
    setOutputAuditBusy(takeID);
    setOutputAuditReport(null);
    try {
      const file = await readPreviewFile(workspace, expected.report_path);
      const payload = JSON.parse(new TextDecoder().decode(file.bytes));
      const report = validateOutputStyleAuditDocument(expected, payload);
      setOutputAuditReport({takeID, reportID: expected.report_id, path: expected.report_path, report});
    } catch (err) {
      setOutputAuditReport({takeID, reportID: expected.report_id, path: expected.report_path, error: friendlyError(err instanceof Error ? err.message : String(err), '审查报告读取失败，请重试。')});
    } finally {
      setOutputAuditBusy('');
    }
  }

  async function attachCompletedVideo(shotID: string, task: MediaVideoTask, view: VideoJobView) {
    if (!detail) return;
    const output = task.outputs?.[0];
    if (!output?.path) throw new Error('视频任务完成但没有返回文件路径');
    let creative = detail;
    let currentShot = asArray(creative.storyboard?.shots).find((item: any) => asText(item.id) === shotID) ?? {};
    const generationPrompt = view.prompt || asText(currentShot.prompt) || asText(currentShot.visual);
    const styleReference = view.style_transfer_reference;
    const alreadyAttached = asArray(currentShot.takes).some((take: any) => asText(asRecord(take?.generation_manifest).video_job_id) === task.job_id);
    let videoRef = asArray(currentShot.takes)
      .find((take: any) => asText(asRecord(take?.generation_manifest).video_job_id) === task.job_id)?.path
      || asArray(currentShot.asset_refs).find((ref: any) => isVideoPath(ref));

    if (!alreadyAttached) {
      const attached = await callCapability<{creative: CreativePackage; asset?: {path?: string}}>('media.workbench.shot.attach-asset', {
        workspace_root: workspace,
        creative_id: creative.id,
        expected_updated_at: creative.updated_at,
        shot_id: shotID,
        path: output.path,
        provider: 'ai.video',
        model: task.model || view.model || '',
        media_id: output.media_id || '',
        status: 'generated',
        mock: false,
        prompt: generationPrompt,
        reference_assets: asArray(currentShot.reference_assets),
        manifest: {
          source: 'agent.media.video.generate',
          video_job_id: task.job_id,
          video_job_state: 'succeeded',
          video_request_fingerprint: view.fingerprint || '',
          requested_resolution: view.resolution || '480p',
          requested_duration_seconds: 5,
          estimated_tokens: VIDEO_COST_ESTIMATE[view.resolution || '480p'].tokens,
          estimated_cost_cny: VIDEO_COST_ESTIMATE[view.resolution || '480p'].cny,
          generation_reason: asText(currentShot.generation_reason),
          duration_seconds: output.duration_seconds || 5,
          width: output.width || 0,
          height: output.height || 0,
          input_reference: view.input_image || '',
          service_id: task.service_id || '',
          ...(styleReference ? {style_transfer_reference: styleReference} : {}),
        },
      });
      creative = attached.creative;
      currentShot = asArray(creative.storyboard?.shots).find((item: any) => asText(item.id) === shotID) ?? {};
      videoRef = attached.asset?.path || asArray(currentShot.asset_refs).find((ref: any) => isVideoPath(ref));
      absorbCreative(creative);
      await loadShotStatus(creative.id);
    }

    const attachedTake = asArray(currentShot.takes).find((take: any) => asText(asRecord(take?.generation_manifest).video_job_id) === task.job_id);
    let artifactId = asText(asRecord(attachedTake?.generation_manifest).artifact_id) || view.artifact_id || '';
    const projectId = asText(creative.links?.project_id);
    if (projectId && !artifactId && videoRef) {
      try {
        const registered = await callCapability<{artifact: {artifact_id: string}}>('media.workbench.artifact.register', {
          workspace_root: workspace,
          project_id: projectId,
          path: workspacePath(workspace, asText(videoRef)),
          type: output.mime_type || 'video/mp4',
        });
        artifactId = registered.artifact?.artifact_id || '';
      } catch (err) {
        setError(`视频已挂载，但登记到项目导出文件失败：${err instanceof Error ? err.message : String(err)}`);
      }
    }
    const saved = await callCapability<{creative: CreativePackage}>('media.workbench.shot.video-job', {
      workspace_root: workspace,
      creative_id: creative.id,
      expected_updated_at: creative.updated_at,
      shot_id: shotID,
      job_id: task.job_id,
      status: 'succeeded',
      progress: 100,
      provider: 'ai.video',
      model: task.model || view.model || '',
      prompt: generationPrompt,
      reference_assets: asArray(currentShot.reference_assets),
      duration_seconds: output.duration_seconds || 5,
      manifest: {
        ...(artifactId ? {artifact_id: artifactId} : {}),
        video_job_state: 'succeeded',
        ...(styleReference ? {style_transfer_reference: styleReference} : {}),
        ...(styleReference ? {
          output_style_audit_state: 'pending',
          output_style_audit_review_state: 'pending',
          output_style_audit_target_video_path: asText(videoRef),
          output_style_audit_reference_profile_id: asText(styleReference.style_profile_id),
          output_style_audit_reference_profile_fingerprint: asText(styleReference.style_profile_fingerprint),
        } : {}),
      },
    });
    creative = saved.creative;
    currentShot = asArray(creative.storyboard?.shots).find((item: any) => asText(item.id) === shotID) ?? {};
    absorbCreative(creative);
    const savedTakeID = asText(asArray(currentShot.takes).find((take: any) => asText(asRecord(take?.generation_manifest).video_job_id) === task.job_id)?.id);
    setVideoJobs((prev) => ({...prev, [shotID]: {...view, state: 'succeeded', progress: 100, artifact_id: artifactId}}));
    setNotice(`视频已生成并挂载到 ${shotID}${artifactId ? '，已登记项目导出文件' : ''}`);
    if (savedTakeID && artifactId) await loadVideoPreview(`${shotID}::${savedTakeID}`, artifactId);
    if (styleReference) {
      let outputStyleAuditManifest: Record<string, any>;
      try {
        const preparation = prepareOutputStyleAudit(styleReference, workspace, asText(videoRef));
        if (preparation.state !== 'ready') throw new Error(preparation.message);
        const profileFile = await readPreviewFile(workspace, preparation.request.profile_path);
        const currentProfile = JSON.parse(new TextDecoder().decode(profileFile.bytes));
        const profileValidation = await validateOutputStyleAuditProfile(preparation, currentProfile);
        if (profileValidation.state !== 'ready') throw new Error(profileValidation.message);
        const audit = await callCapability<any>('media.workbench.visual.reference.style-compare', preparation.request);
        outputStyleAuditManifest = projectOutputStyleAudit(preparation, audit);
      } catch (err) {
        outputStyleAuditManifest = failedOutputStyleAudit(videoRef, err instanceof Error ? err.message : String(err));
      }
      try {
        const audited = await callCapability<{creative: CreativePackage}>('media.workbench.shot.video-job', {
          workspace_root: workspace,
          creative_id: creative.id,
          expected_updated_at: creative.updated_at,
          shot_id: shotID,
          job_id: task.job_id,
          status: 'succeeded',
          progress: 100,
          manifest: outputStyleAuditManifest,
        });
        creative = audited.creative;
        absorbCreative(creative);
      } catch (err) {
        setError(`视频已生成，但风格审计记录暂未保存：${err instanceof Error ? err.message : String(err)}`);
      }
    }
    if (projectId) {
      try {
        const info = await callCapability<ProjectDetail>('media.workbench.project.get', {workspace_root: workspace, project_id: projectId});
        setProjectInfo(info);
      } catch {}
    }
  }
  async function archiveCompletedVideo(shotID: string, view: VideoJobView) {
    if (!detail || busy || !view.awaiting_confirmation) return;
    if (!(await confirm({
      title: '归档为镜头版本？',
      message: `将 ${shotID} 的已完成任务归档为镜头版本。`,
      details: '这会更新创作稿版本并清除当前审批；不会再次调用生成服务。',
      confirmLabel: '归档为版本',
      cancelLabel: '暂不归档',
    }))) return;
    setBusy(true);
    setError(null);
    try {
      const task = await callCapability<MediaVideoTask>('media.job.get', {job_id: view.job_id});
      if (task.status !== 'succeeded') throw new Error('任务尚未完成，暂不能归档');
      if (!task.outputs?.[0]?.path) throw new Error('视频任务完成但没有返回文件路径');
      const currentShot = asArray(detail.storyboard?.shots).find((item: any) => asText(item.id) === shotID);
      await attachCompletedVideo(shotID, task, view);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '归档没有完成，请刷新后重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function pollVideoJobs() {
    if (pollingVideoJobsLoopRef.current) return;
    const pending = Object.entries(videoJobs).filter(([, job]) => videoJobShouldPoll(job.state, job.job_id, job.needs_attach));
    if (!pending.length) return;
    const [shotID, view] = pending[0];
    if (pollingVideoJobsRef.current.has(view.job_id)) return;
    pollingVideoJobsLoopRef.current = true;
    pollingVideoJobsRef.current.add(view.job_id);
    try {
      const task = await callCapability<MediaVideoTask>('media.job.get', {job_id: view.job_id});
      const nextView: VideoJobView = {
        ...view,
        state: task.status,
        progress: task.progress,
        model: task.model || view.model,
        error: task.error || undefined,
        poll_error: undefined,
      };
      if (task.status === 'succeeded') {
        // Discovery is read-only. The completed render stays a recoverable result
        // until the creator explicitly archives it to a shot version.
        const pendingView: VideoJobView = {
          ...nextView,
          artifact_id: asText(task.outputs?.[0]?.media_id) || nextView.artifact_id,
          needs_attach: true,
          awaiting_confirmation: true,
          source: 'recovered',
        };
        setVideoJobs((prev) => ({...prev, [shotID]: pendingView}));
        setNotice(`${shotID} 的视频已生成，等待确认归档；打开稿件不会自动写入`);
      } else {
        if (task.status === 'failed' || task.status === 'canceled') {
          await persistVideoJob(shotID, task, view.fingerprint || '', view.input_image || '', view.resolution || '480p');
        }
        setVideoJobs((prev) => ({...prev, [shotID]: nextView}));
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setVideoJobs((prev) => {
        if (prev[shotID]?.job_id !== view.job_id) return prev;
        return {...prev, [shotID]: {...prev[shotID], poll_error: message}};
      });
    } finally {
      pollingVideoJobsRef.current.delete(view.job_id);
      pollingVideoJobsLoopRef.current = false;
    }
  }
  async function reviewTake(shotID: string, takeID: string, action: 'select' | 'reject') {
    if (!detail || busy) return;
    if (action === 'select') {
      const candidateShot = asArray(detail.storyboard?.shots).find((item: any) => asText(item.id) === shotID);
      const candidate = asArray(candidateShot?.takes).find((item: any) => asText(item.id) === takeID);
      const videoTake = isVideoPath(asText(candidate?.path));
      if (videoTake && (asText(candidate?.qa_status) !== 'passed' || asRecord(candidate?.qa).passed !== true)) {
        setNotice('先完成并通过视频检查，再采用这个版本');
        return;
      }
      if (videoTake && !(await confirm({
        title: '采用这个视频版本？',
        message: `采用 ${takeID} 会更新创作稿版本并清除当前审批。`,
        details: '已经生成的剪辑时间线可能需要重新生成。',
        confirmLabel: '采用版本',
        cancelLabel: '暂不采用',
        tone: 'warning',
      }))) return;
    }
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<{creative: CreativePackage; shot: any; timeline_stale?: boolean}>('media.workbench.shot.take', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: detail.updated_at,
        shot_id: shotID,
        take_id: takeID,
        action,
      });
      absorbCreative(result.creative);
      await loadShotStatus(result.creative.id);
      if (action === 'select') {
        const take = asArray(result.shot?.takes).find((item: any) => asText(item.id) === takeID);
        const artifactId = asText(asRecord(take?.generation_manifest).artifact_id);
        if (artifactId) await loadVideoPreview(`${shotID}::${takeID}`, artifactId);
      }
      setNotice(action === 'select' ? `已采用这个版本${result.timeline_stale ? '；剪辑时间轴需要重新生成' : ''}` : '已标记为不采用');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function previewTake(shotID: string, take: any) {
    const takeID = asText(take?.id);
    const key = `${shotID}::${takeID}`;
    if (takePreviewRequests.current.has(key)) return;
    const artifactId = asText(asRecord(take?.generation_manifest).artifact_id);
    const path = asText(take?.path) || asText(asRecord(take?.generation_manifest).path);
    if (!artifactId && !path) {
      setTakePreviewStatus(prev => ({...prev, [key]: {loading: false, error: '这个版本没有媒体文件，可预览其他版本。'}}));
      return;
    }
    const request = Symbol();
    takePreviewRequests.current.set(key, request);
    setTakePreviewStatus(prev => ({...prev, [key]: {loading: true}}));
    const ready = await loadVideoPreview(key, artifactId, path, shotTakeMedia(take).kind, true, true, request);
    if (takePreviewRequests.current.get(key) !== request) return;
    takePreviewRequests.current.delete(key);
    setTakePreviewStatus(prev => ({...prev, [key]: {loading: false, error: ready ? undefined : '预览未能读取，请确认文件仍在原位置且可访问后重试。'}}));
  }

  function toggleTakeComparison(shotID: string, take: any) {
    const takeID = asText(take?.id);
    if (!takeID) return;
    if (comparedTakeIDs.includes(takeID)) {
      setComparedTakeIDs(comparedTakeIDs.filter((id) => id !== takeID));
      return;
    }
    if (comparedTakeIDs.length >= 2) {
      setNotice('一次最多比较两个视频版本，请先移除一个版本');
      return;
    }
    setComparedTakeIDs([...comparedTakeIDs, takeID]);
    void previewTake(shotID, take);
  }

  async function runTakeQA(shotID: string, takeID: string) {
    if (!detail || busy) return;
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<{creative: CreativePackage; qa: Record<string, any>}>('media.workbench.shot.take.qa', {
        workspace_root: workspace,
        creative_id: detail.id,
        shot_id: shotID,
        take_id: takeID,
      });
      if (result.creative) absorbCreative(result.creative);
      const findings = asArray(result.qa?.findings).length;
      const warnings = asArray(result.qa?.warnings).length;
      setNotice(`视频检查${result.qa?.passed ? '通过' : '未通过'}${findings ? ` · ${findings} 个问题` : ''}${warnings ? ` · ${warnings} 个风险提示` : ''}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }
  async function prepareContinuity(shotID: string, previousShotID: string) {
    if (!detail || !previousShotID || busy) return;
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<{creative: CreativePackage; continuity: Record<string, any>; frame?: {path?: string}}>('media.workbench.shot.continuity.prepare', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: detail.updated_at,
        shot_id: shotID,
        previous_shot_id: previousShotID,
      });
      absorbCreative(result.creative);
      setNotice(`已从 ${previousShotID} 提取尾帧，当前镜头连续性参考就绪`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function assembleTimelineFromTakes(): Promise<boolean> {
    if (!detail || busy) return false;
    const projectID = asText(detail.links?.project_id);
    if (!projectID) {
      setNotice('先创建视频项目，再生成剪辑时间轴');
      return false;
    }
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<any>('media.workbench.timeline.from-creative', {
        workspace_root: workspace,
        creative_id: detail.id,
        project_id: projectID,
        transition: 'fade',
        transition_frames: 6,
        commit_timeline: true,
      });
      if (result.state === 'blocked') throw new Error((result.blockers ?? []).join('；') || '剪辑时间轴暂时无法生成');
      if (result.creative) absorbCreative(result.creative);
      const info = await callCapability<ProjectDetail>('media.workbench.project.get', {workspace_root: workspace, project_id: projectID});
      setProjectInfo(info);
      setNotice(`已按镜头选用的素材生成第 ${result.timeline_revision} 版剪辑时间轴，共 ${result.clip_count} 个片段`);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      return false;
    } finally {
      setBusy(false);
    }
  }
  async function produceVideoShot(index: number): Promise<boolean> {
    if (!detail || !editing) return false;
    const shotIDForGate = asText(asArray(editing.shots)[index]?.id);
    const shotGate = shotIDForGate ? generationGateByShot[shotIDForGate] : undefined;
    if (!shotGate?.allowed) {
      const message = shotGate?.message || '当前镜头不在确认单范围内，请重新记录';
      setGenerationGateMessage((previous) => ({...previous, [shotIDForGate || `index:${index}`]: message}));
      setNotice(message);
      return false;
    }
    setGenerationGateMessage((previous) => { const next = {...previous}; delete next[shotIDForGate]; return next; });
    if (dirty) {
      setNotice('先保存本节，再生成视频');
      return false;
    }
    const shot = asArray(editing.shots)[index] ?? {};
    if (asText(shot.provider) !== 'ai.video') {
      setNotice('当前镜头不是 AI 视频镜头');
      return false;
    }
    const shotID = asText(shot.id);
    const promptText = (asText(shot.prompt) || asText(shot.visual)).trim();
    const generationReason = asText(shot.generation_reason).trim();
    if (!shotID || !promptText) {
      setNotice('请先填写镜头编号和画面描述');
      return false;
    }
    if (!generationReason) {
      setNotice('请填写使用视频生成的原因：只有动作、表情或镜头运动必须用视频时才生成');
      return false;
    }

    try {
      const preflight = await callCapability<any>('media.workbench.shot.identity.preflight', {workspace_root: workspace, creative_id: detail.id, shot_id: shotID});
      if (preflight.state === 'blocked') { setError('角色一致性检查还有必须修改的问题：' + (preflight.blockers ?? []).join('；')); return false; }
      if ((preflight.warnings ?? []).length) setNotice('角色一致性检查有 ' + preflight.warnings.length + ' 个风险提示，可继续生成并人工复核');
    } catch (err) { setError(friendlyError(err instanceof Error ? err.message : String(err), '角色一致性检查没有完成，请重试。')); return false; }

    const resolution: '480p' | '720p' = asText(shot.video_resolution) === '720p' ? '720p' : '480p';
    const estimate = VIDEO_COST_ESTIMATE[resolution];
    let creativeForGeneration: CreativePackage = detail;
    let generationShot = shot;
    let firstFrame = '';

    const previousShotID = asText(asRecord(shot.continuity).previous_shot_id);
    if (previousShotID) {
      try {
        const prepared = await callCapability<{creative: CreativePackage; continuity: Record<string, any>}>('media.workbench.shot.continuity.prepare', {
          workspace_root: workspace,
          creative_id: detail.id,
          expected_updated_at: detail.updated_at,
          shot_id: shotID,
          previous_shot_id: previousShotID,
        });
        creativeForGeneration = prepared.creative;
        generationShot = asArray(prepared.creative.storyboard?.shots).find((item: any) => asText(item.id) === shotID) ?? shot;
        firstFrame = asText(prepared.continuity?.first_frame_ref);
      } catch (err) {
        setError(`连续性准备失败：${err instanceof Error ? err.message : String(err)}`);
        return false;
      }
    }

    if (!firstFrame) {
      const assetItems = asArray(draftAssets.items);
      const referencePaths = asArray(generationShot.reference_assets)
        .map((ref: any) => {
          const key = asText(ref);
          const asset = assetItems.find((item: any) => asText(item.id) === key);
          return asset ? asText(asset.path) : isImagePath(key) ? key : '';
        })
        .filter(Boolean);
      firstFrame = asArray(generationShot.asset_refs).find((ref: any) => isImagePath(ref)) || referencePaths[0] || '';
    }
    const inputImage = firstFrame ? workspacePath(workspace, asText(firstFrame)) : '';
    const styleGeneration = await resolveStyleGenerationReference(sourceManifest);
    if (styleGeneration.state === 'blocked') {
      setError(styleGeneration.message || '风格参考暂不可用，请重新读取来源记录。');
      return false;
    }
    const effectivePrompt = `${promptText.slice(0, 2000)}${styleGeneration.prompt_suffix}`.slice(0, 8000);
    const fingerprint = stableFingerprint([
      creativeForGeneration.id,
      shotID,
      effectivePrompt,
      generationReason,
      inputImage,
      resolution,
      '9:16',
      '5',
      styleGeneration.fingerprint,
    ].join('|'));
    const manifest = asRecord(generationShot.generation_manifest);
    const reusable = asArray(generationShot.takes).find((take: any) => {
      const takeManifest = asRecord(take?.generation_manifest);
      return asText(takeManifest.video_request_fingerprint) === fingerprint
        && (isVideoPath(take?.path) || asText(takeManifest.artifact_id));
    });
    if (reusable) {
      setNotice('已有相同的视频版本，本次直接复用；可在视频版本列表采用');
      return false;
    }
    if (asText(manifest.video_request_fingerprint) === fingerprint && asArray(generationShot.asset_refs).some((ref: any) => isVideoPath(ref))) {
      setNotice('已有相同画面描述、参考图和参数的视频，本次直接复用，不重复生成');
      return false;
    }

    const qualityNote = resolution === '720p' ? '\n\n720p 仅用于明确需要最终画质的镜头，成本约是 480p 的 2.2 倍。' : '';
    const previousJob = videoJobs[shotID];
    const retryNote = previousJob && ['failed', 'canceled'].includes(previousJob.state)
      ? `\n\n上次任务 ${previousJob.job_id} ${videoStateLabel(previousJob.state)}；确认后会创建新任务并产生新费用。`
      : '';
    const styleNote = styleGeneration.state === 'ready'
      ? `\n风格参考：画像 ${asText(styleGeneration.lineage?.style_profile_id)} · ${asArray(styleGeneration.lineage?.applied_rules).length} 条视觉规则；只迁移抽象视觉规律，镜头内容仍按当前描述创作。`
      : '';
    const videoAccepted = await confirm({
      title: '开始生成视频？',
      message: `为 ${shotID} 生成 5 秒 ${resolution} 视频。提交后会发送给当前配置的视频服务。`,
      details: <div className="space-y-2">
        <div><strong>必要性</strong><br />{generationReason}</div>
        {styleNote ? <div>{styleNote.trim()}</div> : null}
        <div><strong>费用估算</strong><br />{estimate.tokens.toLocaleString()} tokens，约 ¥{estimate.cny.toFixed(2)}。这是公开牌价估算，不是真实账单。</div>
        {qualityNote ? <div>{qualityNote.trim()}</div> : null}
        {retryNote ? <div>{retryNote.trim()}</div> : null}
      </div>,
      confirmLabel: '确认并生成',
      cancelLabel: '暂不生成',
      tone: 'warning',
    });
    if (!videoAccepted) return false;

    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const outputDir = workspacePath(workspace, `.himind-media/creatives/${creativeForGeneration.id}/assets/${shotID}/video`);
      const result = await callCapability<MediaVideoGenerateResult>('media.video.generate', {
        prompt: effectivePrompt,
        input_images: inputImage ? [inputImage] : [],
        duration_seconds: 5,
        ratio: '9:16',
        resolution,
        output_dir: outputDir,
        filename: `${shotID}-${fingerprint}`,
      });
      const nextView: VideoJobView = {
        job_id: result.job_id,
        state: result.status,
        progress: result.progress || 0,
        model: result.model,
        fingerprint,
        input_image: inputImage,
        resolution,
        estimated_cost_cny: estimate.cny,
        prompt: effectivePrompt,
        style_transfer_reference: styleGeneration.lineage,
      };
      setVideoJobs((prev) => ({...prev, [shotID]: nextView}));
      await persistVideoJob(shotID, result, fingerprint, inputImage, resolution, creativeForGeneration, effectivePrompt, styleGeneration.lineage);
      setGenerationCommittedCost((previous) => Number((previous + estimate.cny).toFixed(2)));
      setNotice(`已提交 ${shotID} 的 5 秒 ${resolution} 视频任务；预计约 ¥${estimate.cny.toFixed(2)}${styleGeneration.state === 'ready' ? ` · 已引用风格画像 ${asText(styleGeneration.lineage?.style_profile_id)}` : ''}`);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
    return false;
  }

  async function cancelVideoJob(shotID: string) {
    const view = videoJobs[shotID];
    if (!detail || !view?.job_id || !['queued', 'running'].includes(view.state)) return;
    if (!(await confirm({
      title: '取消视频生成？',
      message: `取消 ${shotID} 的视频任务 ${view.job_id}。`,
      details: '只取消当前生成任务，不会删除已采用版本，也不会回退剪辑时间线。',
      confirmLabel: '取消任务',
      cancelLabel: '继续生成',
      tone: 'danger',
    }))) return;
    setBusy(true);
    setError(null);
    try {
      const task = await callCapability<MediaVideoTask>('media.job.cancel', {job_id: view.job_id});
      await persistVideoJob(shotID, task, view.fingerprint || '', view.input_image || '', view.resolution || '480p');
      setVideoJobs((prev) => ({...prev, [shotID]: {...prev[shotID], state: task.status, progress: task.progress ?? prev[shotID]?.progress ?? 0, error: task.error || undefined, poll_error: undefined}}));
      await loadShotStatus(detail.id);
      setNotice(`${shotID} 的生成任务${videoStateLabel(task.status)}`);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '取消任务失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }
  async function attachPendingShotImage(pending: PendingShotImage) {
    const key = pendingShotImageStorageKey(pending.workspace_root, pending.creative_id, pending.shot_id);
    const currentShot = asArray(detail?.storyboard?.shots).find((shot: any) => asText(shot?.id) === pending.shot_id);
    if (shotContainsImage(currentShot, pending)) {
      clearPendingShotImage(browserStorage(), pending);
      setPendingShotImages((previous) => ({...previous, [key]: null}));
      await loadShotStatus(pending.creative_id);
      setNotice('这张图片已经保存到镜头，已恢复本地记录');
      return;
    }

    const file = pending.result.file;
    const attached = await callCapability<{creative: CreativePackage}>('media.workbench.shot.attach-asset', {
      workspace_root: pending.workspace_root,
      creative_id: pending.creative_id,
      shot_id: pending.shot_id,
      path: file.path,
      provider: 'ai.image',
      model: pending.result.model,
      media_id: file.media_id,
      sha256: file.sha256,
      width: file.width,
      height: file.height,
      status: 'generated',
      mock: false,
      prompt: pending.prompt,
      reference_assets: pending.reference_assets,
      manifest: {
        origin_capability: 'media.image.generate',
        image_request_fingerprint: pending.request_fingerprint,
        service_id: pending.result.service_id,
        mime_type: file.mime_type,
        size_bytes: file.size_bytes,
        width: file.width,
        height: file.height,
      },
    });
    if (!attached?.creative) throw new Error('图片已生成，但保存结果中缺少创作稿');

    absorbCreative(attached.creative);
    clearPendingShotImage(browserStorage(), pending);
    setPendingShotImages((previous) => ({...previous, [key]: null}));
    setShotImageErrors((previous) => ({...previous, [pending.shot_id]: ''}));
    await loadShotStatus(pending.creative_id);
    setNotice(`已将图片保存为 ${pending.shot_id} 的镜头版本；本次服务费用无法核实`);
  }

  async function produceShotImage(index: number): Promise<boolean> {
    if (!detail) return false;
    if (dirty) {
      setNotice('先保存本节，再生成镜头图片');
      return false;
    }
    if (busy) return false;

    const currentShot = asArray(detail.storyboard?.shots)[index];
    const shotID = asText(currentShot?.id);
    if (!shotID || asText(currentShot?.provider) !== 'ai.image') return false;
    const key = pendingShotImageStorageKey(workspace, detail.id, shotID);
    let pending = Object.prototype.hasOwnProperty.call(pendingShotImages, key)
      ? pendingShotImages[key]
      : readPendingShotImage(browserStorage(), workspace, detail.id, shotID);
    let discardedStalePending = false;
    if (pending && shotContainsImage(currentShot, pending)) {
      clearPendingShotImage(browserStorage(), pending);
      setPendingShotImages((previous) => ({...previous, [key]: null}));
      pending = null;
    }
    if (pending) {
      const matchesCurrentShot = pendingShotImageMatchesRequest(pending, {
        creativeId: detail.id,
        shotId: shotID,
        prompt: asText(currentShot.prompt || currentShot.visual),
        negativePrompt: asText(currentShot.negative_prompt),
        referenceAssets: asArray(currentShot.reference_assets).map(asText).filter(Boolean),
        size: SHOT_IMAGE_SIZE,
      });
      if (!matchesCurrentShot) {
        clearPendingShotImage(browserStorage(), pending);
        setPendingShotImages((previous) => ({...previous, [key]: null}));
        pending = null;
        discardedStalePending = true;
      }
    }
    if (!pending) {
      const scope = shotGenerationScopeGate({confirmation: generationConfirmation, creativeRevision: detail.revision, readiness: shotReadinessView, shotId: shotID});
      if (!scope.allowed) {
        setNotice(scope.message);
        return false;
      }
    }
    const visualPrompt = asText(currentShot.prompt || currentShot.visual).trim();
    const imagePrompt = composeShotImagePrompt(visualPrompt, asText(currentShot.negative_prompt));
    const referenceAssets = asArray(currentShot.reference_assets).map(asText).filter(Boolean);
    const fingerprint = shotImageRequestFingerprint({
      creativeId: detail.id,
      shotId: shotID,
      prompt: imagePrompt,
      referenceAssets,
      size: SHOT_IMAGE_SIZE,
    });

    setBusy(true);
    setError(null);
    setNotice(discardedStalePending ? '镜头描述或参考素材已变化，旧图片结果已丢弃；确认后会重新生成。' : null);
    setShotImageErrors((previous) => ({...previous, [shotID]: ''}));
    try {
      let inputImages: string[] = [];
      if (!pending) {
        if (!visualPrompt) throw new Error('先填写画面描述，再生成图片');
        if ([...imagePrompt].length > 8000) throw new Error('画面描述和避免项合计不能超过 8000 个字符');
        const existingTake = asArray(currentShot.takes).find((take: any) => {
          const manifest = asRecord(take?.generation_manifest);
          return asText(manifest.image_request_fingerprint) === fingerprint && isImagePath(take?.path);
        });
        if (existingTake) {
          await loadShotStatus(detail.id);
          setNotice('已有相同描述生成的图片版本，本次直接复用');
          return true;
        }
        if (!(await confirm({
          title: '开始生成图片？',
          message: `为 ${shotID} 生成 1 张图片。请求会发送给当前配置的图片服务，可能产生费用。`,
          details: '本次服务价格和最终账单无法在此核实。确认后才会开始生成。',
          confirmLabel: '确认并生成',
          cancelLabel: '暂不生成',
          tone: 'warning',
        }))) {
          if (discardedStalePending) setNotice('镜头描述或参考素材已变化，旧图片结果已丢弃；本次未生成。');
          return false;
        }
        inputImages = referenceAssets
          .filter((asset) => /^media:/i.test(asset) || isImagePath(asset))
          .slice(0, 4)
          .map((asset) => /^media:/i.test(asset) ? asset : workspacePath(workspace, asset));
      }

      const action = await createOrAttachShotImage(pending, {
        generate: async () => {
          const result = await callCapability<unknown>('media.image.generate', {
            prompt: imagePrompt,
            input_images: inputImages,
            n: 1,
            size: SHOT_IMAGE_SIZE,
            inline: false,
            output_dir: workspacePath(workspace, `.himind-media/creatives/${safePathSegment(detail.id)}/assets/${safePathSegment(shotID)}`),
            filename: `${safePathSegment(shotID)}-${fingerprint}`,
          });
          return makePendingShotImage({
            workspaceRoot: workspace,
            creativeId: detail.id,
            shotId: shotID,
            requestFingerprint: fingerprint,
            prompt: imagePrompt,
            referenceAssets,
            result,
          });
        },
        remember: (generated) => {
          const durable = writePendingShotImage(browserStorage(), generated);
          setPendingShotImageDurability((previous) => ({...previous, [key]: durable}));
          setPendingShotImages((previous) => ({...previous, [key]: generated}));
        },
        attach: attachPendingShotImage,
      });
      if (action.error !== undefined) {
        pending = action.pending;
        throw action.error;
      }
      return true;
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      if (pending) {
        setPendingShotImages((previous) => ({...previous, [key]: pending}));
        setShotImageErrors((previous) => ({...previous, [shotID]: message}));
        setError(`图片已生成，但保存到镜头失败：${message}`);
        setNotice('已保留生成结果；重试只会保存这张图片，不会再次请求图片服务');
      } else {
        setShotImageErrors((previous) => ({...previous, [shotID]: message}));
        setError(message);
      }
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function saveGenerationConfirmation(shotIds?: string[]) {
    if (!detail) return;
    const requestedBudget = generationBudgetLimit.trim() ? Number(generationBudgetLimit) : undefined;
    if (requestedBudget !== undefined && (!Number.isFinite(requestedBudget) || requestedBudget < 0)) {
      setNotice('请输入不小于 0 的本轮费用上限');
      return;
    }
    const previewConfirmation = shotGenerationConfirmation({creativeRevision: detail.revision + 1, readiness: shotReadinessView, shotIds, budgetLimitCny: requestedBudget});
    if (!previewConfirmation.shot_ids.length) {
      setNotice('没有可记录的镜头确认范围');
      return;
    }
    if (previewConfirmation.blocked_shot_ids.length) {
      setNotice(`还有 ${previewConfirmation.blocked_shot_ids.length} 个镜头需要补全，先记录可生成/待确认镜头`);
    }
    const nextProduction = {...asRecord(draftProduction), shot_generation_confirmation: previewConfirmation};
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {workspace_root: workspace, creative_id: detail.id, expected_updated_at: detail.updated_at, section: 'production', value: nextProduction});
      absorbCreative(result.creative);
      setValidation(null);
      setNotice(`已记录生成确认单：${previewConfirmation.summary}；保存为第 ${result.creative.revision} 版，仍需逐镜确认后生成`);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '生成确认单没有保存，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function produceShots(indices: number[]) {
    if (!detail || !editing) return;
    if (dirty) {
      setNotice('先保存本节，再生成镜头');
      return;
    }
    const selectedShots = indices.map((index) => ({index, shot: asArray(editing.shots)[index] ?? {}})).filter(({shot}) => {
      const provider = asText(shot.provider);
      return provider === 'ai.image' || provider === 'ai.video';
    });
    if (!selectedShots.length) {
      setNotice('选中镜头中没有可生成的 AI 图片或 AI 视频镜头');
      return;
    }
    if (selectedShots.length === 1) {
      if (asText(selectedShots[0].shot.provider) === 'ai.video') void produceVideoShot(selectedShots[0].index);
      else void produceShotImage(selectedShots[0].index);
      return;
    }
    const results: Array<{shotId: string; state: 'succeeded' | 'failed' | 'skipped'; message: string}> = [];
    setGenerationBatchResults([]);
    const appendResult = (result: (typeof results)[number]) => {
      results.push(result);
      setGenerationBatchResults([...results]);
    };
    for (const {index, shot} of selectedShots) {
      const shotID = asText(shot.id);
      const provider = asText(shot.provider);
      if (provider === 'ai.video') {
        const gate = generationGateByShot[shotID];
        if (!gate?.allowed) {
          appendResult({shotId: shotID, state: 'skipped', message: gate?.message || '未通过生成确认'});
          continue;
        }
      } else {
        const scope = shotGenerationScopeGate({confirmation: generationConfirmation, creativeRevision: detail.revision, readiness: shotReadinessView, shotId: shotID});
        if (!scope.allowed) {
          appendResult({shotId: shotID, state: 'skipped', message: scope.message});
          continue;
        }
      }
      try {
        if (provider === 'ai.video') {
          if (!await produceVideoShot(index)) {
            appendResult({shotId: shotID, state: 'failed', message: '视频任务没有提交'});
            continue;
          }
        } else if (!await produceShotImage(index)) {
          appendResult({shotId: shotID, state: 'failed', message: '图片没有保存'});
          continue;
        }
        appendResult({shotId: shotID, state: 'succeeded', message: provider === 'ai.video' ? '视频任务已提交，完成后待归档' : '图片已生成'});
      } catch (err) {
        appendResult({shotId: shotID, state: 'failed', message: friendlyError(err instanceof Error ? err.message : String(err), '生成失败，请重试。')});
      }
    }
    setNotice(`制作单已处理：完成 ${results.filter((item) => item.state === 'succeeded').length} · 跳过 ${results.filter((item) => item.state === 'skipped').length} · 失败 ${results.filter((item) => item.state === 'failed').length}`);
    setNotice(`制作单已处理：完成 ${results.filter((item) => item.state === 'succeeded').length} · 跳过 ${results.filter((item) => item.state === 'skipped').length} · 失败 ${results.filter((item) => item.state === 'failed').length}`);
  }
  async function loadTimelinePlan() {
    if (!selectedId) return;
    setPlanBusy(true);
    setError(null);
    try {
      const result = await callCapability<TimelinePlan>('media.workbench.timeline.plan', {workspace_root: workspace, creative_id: selectedId});
      setTimelinePlan(result);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '时间线方案暂时无法读取，请稍后重试。'));
    } finally {
      setPlanBusy(false);
    }
  }

  async function loadIdentityAudit(creativeID = selectedId) {
    if (!creativeID) return;
    try {
      const result = await retryCapacity(() => callCapability<any>('media.workbench.creative.continuity.audit', {workspace_root: workspace, creative_id: creativeID}));
      setIdentityAudit(result);
      setError((current) => current && /invocation limit|调用.*(?:上限|繁忙)/i.test(current) ? null : current);
    } catch (err) {
      const message = friendlyError(err instanceof Error ? err.message : String(err), '连续性检查暂时无法读取，请稍后刷新。');
      if (!/上一页|重试|暂时|稍后/i.test(message)) setError(message);
    }
  }

  async function loadIdentityPreflight(shotID: string) {
    const request = ++identityPreflightRequestRef.current;
    if (!detail?.id || !shotID) { setIdentityPreflightResult(null); return; }
    const scope = JSON.stringify([workspace, detail.id, detail.revision, shotID]);
    const current = () => request === identityPreflightRequestRef.current && scope === identityPreflightScopeRef.current;
    if (!current()) return;
    setIdentityPreflightResult({scope, result: {state: 'running'}});
    try {
      const result = await retryCapacity(() => callCapability<any>('media.workbench.shot.identity.preflight', {workspace_root: workspace, creative_id: detail.id, shot_id: shotID}), current);
      if (current()) setIdentityPreflightResult({scope, result});
    } catch (err) {
      if (current()) setIdentityPreflightResult({scope, result: {state: 'error', blockers: [friendlyError(err instanceof Error ? err.message : String(err), '角色一致性检查没有完成，请重试。')], warnings: []}});
    }
  }

  async function loadVisualAudit() {
    if (!detail?.id) return;
    setVisualBusy(true); setError(null);
    try {
      const result = await callCapability<any>('media.workbench.visual-continuity.audit', {workspace_root: workspace, creative_id: detail.id});
      setVisualAudit(result);
      const pairs = asArray<any>(result?.pairs);
      setSelectedContinuityShotId((previous) => pairs.some((pair) => asText(pair.next_shot_id) === previous) ? previous : asText(pairs[0]?.next_shot_id));
      setReviewNotes((previous) => {
        const next = {...previous};
        for (const pair of asArray<any>(result?.pairs)) {
          const shotID = asText(pair.next_shot_id);
          if (shotID && next[shotID] === undefined) next[shotID] = asText(pair.manual_review?.note);
        }
        return next;
      });
    }
    catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setVisualBusy(false); }
  }


  function changeContinuityFilter(next: string) {
    setContinuityFilter(next);
    const pairs = asArray<any>(visualAudit?.pairs).filter((pair: any) => next === 'all' || asText(pair.review_status || 'pending') === next);
    if (!pairs.some((pair: any) => asText(pair.next_shot_id) === selectedContinuityShotId)) {
      setSelectedContinuityShotId(asText(pairs[0]?.next_shot_id));
    }
  }

  function focusContinuityPair(shotID: string) {
    if (!shotID) return;
    window.requestAnimationFrame(() => {
      const target = document.querySelector(`[data-continuity-shot="${shotID}"]`) as HTMLElement | null;
      target?.focus();
    });
  }

  function handleContinuityKeyDown(event: React.KeyboardEvent<HTMLDivElement>) {
    const target = event.target as HTMLElement;
    if (!target.matches('.review-list-item')) return;
    const pairs = asArray<any>(visualAudit?.pairs).filter((pair: any) => continuityFilter === 'all' || asText(pair.review_status || 'pending') === continuityFilter);
    if (!pairs.length) return;
    const currentIndex = Math.max(0, pairs.findIndex((pair: any) => asText(pair.next_shot_id) === selectedContinuityShotId));
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const delta = event.key === 'ArrowDown' ? 1 : -1;
      const nextIndex = (currentIndex + delta + pairs.length) % pairs.length;
      const nextID = asText(pairs[nextIndex]?.next_shot_id);
      setSelectedContinuityShotId(nextID);
      focusContinuityPair(nextID);
      return;
    }
    const activePair = pairs[currentIndex];
    const action = event.key.toLowerCase();
    if (action === 'a' || action === 'w' || action === 'r' || action === 'p') {
      event.preventDefault();
      const reviewAction = action === 'a' ? 'approved' : action === 'w' ? 'waived' : action === 'r' ? 'retake' : 'pending';
      void updateContinuityReview(activePair, reviewAction);
    }
  }

  async function updateContinuityReview(pair: any, action: 'pending' | 'approved' | 'waived' | 'retake') {
    if (!detail?.id) return;
    const shotID = asText(pair.next_shot_id);
    const note = (reviewNotes[shotID] ?? asText(pair.manual_review?.note)).trim();
    if ((action === 'waived' || action === 'retake') && !note) {
      setError(action === 'waived' ? '接受风险时需要填写原因' : '要求重拍时需要填写原因');
      return;
    }
    setVisualBusy(true); setError(null); setNotice(null);
    try {
      const result = await callCapability<any>('media.workbench.continuity.review.update', {
        workspace_root: workspace, creative_id: detail.id, expected_updated_at: detail.updated_at,
        shot_id: shotID, review_action: action, note, reviewer: 'local-user',
      });
      if (result?.state !== 'updated') {
        setError((result?.blockers ?? []).join('；') || '连续性复核保存失败');
        return;
      }
      absorbCreative(result.creative);
      setVisualAudit(result.audit);
      const nextPairs = asArray<any>(result.audit?.pairs).filter((item: any) => continuityFilter === 'all' || asText(item.review_status || 'pending') === continuityFilter);
      if (!nextPairs.some((item: any) => asText(item.next_shot_id) === shotID)) setSelectedContinuityShotId(asText(nextPairs[0]?.next_shot_id));
      setNotice(`${pair.previous_shot_id} → ${shotID}：${continuityReviewLabel(action)}`);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setVisualBusy(false); }
  }

  async function setContinuityPolicy(policy: 'advisory' | 'strict') {
    if (!detail?.id) return;
    setVisualBusy(true); setError(null); setNotice(null);
    try {
      const result = await callCapability<any>('media.workbench.continuity.policy.set', {
        workspace_root: workspace, creative_id: detail.id, review_policy: policy,
      });
      if (result?.state !== 'updated') {
        setError((result?.blockers ?? []).join('；') || '连续性策略保存失败');
        return;
      }
      absorbCreative(result.creative);
      setNotice(policy === 'strict' ? '连续性复核已切换为严格模式' : '连续性复核已切换为建议模式');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setVisualBusy(false); }
  }

  async function locateContactSheet() {
    if (!contactSheetUrl) await generateContactSheet();
    window.setTimeout(() => document.getElementById('continuity-contact-sheet')?.scrollIntoView({block: 'center', behavior: 'smooth'}), 200);
  }

  async function generateContactSheet() {
    if (!detail?.id) return;
    setVisualBusy(true); setError(null);
    try {
      const result = await callCapability<any>('media.workbench.contact-sheet.create', {workspace_root: workspace, creative_id: detail.id, cols: 4});
      if (result.state !== 'ready') throw new Error((result.blockers ?? []).join('；') || '联系表生成失败');
      const image = await readPreviewFile(workspace, result.path);
      if (contactSheetUrl) URL.revokeObjectURL(contactSheetUrl);
      setContactSheet(result);
      setContactSheetUrl(URL.createObjectURL(bytesToBlob(image.bytes, image.kind || 'image/png')));
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setVisualBusy(false); }
  }

  async function loadProviderList() {
    try { setProviderList(await retryCapacity(() => callCapability<any>('media.workbench.ai-provider.list', {}))); }
    catch (err) { setError(friendlyError(err instanceof Error ? err.message : String(err), '生成能力暂时无法读取，请稍后刷新。')); }
  }

  async function confirmIdentityLock(shotID: string) {
    if (!detail?.id || !shotID) return;
    setIdentityBusy(true); setError(null); setNotice(null);
    try {
      const result = await callCapability<any>('media.workbench.shot.identity.confirm', {workspace_root: workspace, creative_id: detail.id, shot_id: shotID});
      if (result.state === 'blocked') { setError('角色一致性还有必须修改的问题：' + (result.blockers ?? []).join('；')); return; }
      absorbCreative(result.creative); setIdentityAudit(result.audit); await loadIdentityPreflight(shotID); setNotice('角色一致性已确认');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setIdentityBusy(false); }
  }

  async function approve() {
    if (!selectedId) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const result = await callCapability<{state?: string; blockers?: unknown[]}>('media.workbench.creative.approve', {workspace_root: workspace, creative_id: selectedId});
      if (result.state === 'blocked') throw new Error(`确认没有完成：还有 ${result.blockers?.length ?? 0} 个问题需要处理。`);
      await select(selectedId);
      setNotice('创作稿已确认');
      await load(selectedId);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function materialize() {
    if (!selectedId) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const result = await callCapability<{state?: string; project?: {id?: string}; blockers?: unknown[]}>('media.workbench.creative.materialize', {workspace_root: workspace, creative_id: selectedId, naming_policy_version: '1'});
      const projectId = result.project?.id;
      if (result.state === 'blocked' || !projectId) throw new Error(`暂时无法创建视频项目：还有 ${result.blockers?.length ?? 0} 个问题需要处理。`);
      await onMaterialized(projectId);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  function openCreateDraft() {
    if (busy) return;
    if (window.matchMedia('(max-width: 1100px)').matches) {
      setRailOpen(false);
      setInspectorOpen(false);
    }
    if (!showCreate) {
      createTrigger.current = document.activeElement as HTMLElement | null;
      setNewBrief(emptyCreativePathDraft());
    }
    setError(null);
    setShowCreate(true);
    requestAnimationFrame(() => {
      if (studioCanvasScrollRef.current) studioCanvasScrollRef.current.scrollTop = 0;
      createForm.current?.focus({preventScroll: true});
    });
  }
  async function cancelCreateDraft() {
    if (busy || (briefChanged && !await confirm({
      title: '放弃新建创作稿？', message: '已填写的内容还没有保存。', confirmLabel: '放弃新稿', cancelLabel: '继续填写', tone: 'warning',
    }))) return;
    closeCreateDraft();
    requestAnimationFrame(() => {
      const trigger = createTrigger.current;
      if (trigger?.isConnected) trigger.focus();
      else railToggleRef.current?.focus();
    });
  }
  function closeCreateDraft() {
    setError(null);
    setNewBrief(emptyCreativePathDraft());
    setShowCreate(false);
  }
  function selectCreativePath(id: CreativePathID) {
    setNewBrief((previous) => ({...previous, ...creativePathPresetFields(id)}));
  }
  async function createCreative() {
    if (busy) return;
    if (!newBrief.title.trim()) {
      setError('先给创作稿填写标题');
      createForm.current?.querySelector<HTMLInputElement>('input')?.focus();
      return;
    }
    if ((dirty || seriesDirty) && !await confirmDiscard('创建成功后会打开新稿，当前创作稿的修改将丢失。', '放弃并创建')) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const pathPreset = getCreativePathPreset(newBrief.creative_path);
      const created = await callCapability<{creative: CreativePackage}>('media.workbench.creative.create', {
        workspace_root: workspace,
        title: newBrief.title.trim(),
        brief: {
          title: newBrief.title.trim(),
          topic: newBrief.topic.trim(),
          goal: newBrief.goal.trim(),
          audience: newBrief.audience.trim(),
          platform: newBrief.platform.trim(),
          duration_seconds: Number(newBrief.duration_seconds) || 45,
          tone: newBrief.tone.trim(),
          constraints: splitLines(newBrief.constraints),
          success_criteria: splitLines(newBrief.success_criteria),
          source: '',
          creative_path: pathPreset.id,
          creative_path_preset_version: pathPreset.version,
        },
      });
      await callCapability('media.workbench.creative.update', {
        workspace_root: workspace,
        creative_id: created.creative.id,
        section: 'production',
        value: {
          mode: 'code',
          style_pack: newBrief.style_pack.trim() || pathPreset.stylePack,
          style_version: newBrief.style_version.trim() || pathPreset.styleVersion,
          renderer: 'browser-code',
          duration_seconds: Number(newBrief.duration_seconds) || Number(pathPreset.durationSeconds),
          aspect: '9:16',
          platform: newBrief.platform.trim() || 'douyin',
          required_data: [...pathPreset.requiredData],
          required_assets: [...pathPreset.requiredAssets],
          quality_gates: [...pathPreset.qualityGates],
        },
      });
      closeCreateDraft();
      setActiveTab('brief');
      await load(created.creative.id);
      setNotice('创作稿已创建，可以把生成的内容填进右侧对应字段');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  function applyAction(action: typeof AI_ACTIONS[number]) {
    const context = detail
      ? `当前创作稿：${detail.title}\n目标：${asText(brief.goal) || '（未填写）'}\n受众：${asText(brief.audience) || '（未填写）'}\n平台：${asText(brief.platform) || 'douyin'}\n时长：${asText(brief.duration_seconds) || 45}s\n风格：${asText(production.style_pack) || 'science-sketch'}@${asText(production.style_version) || '0.1.2'}\n当前脚本：\n${beats.map((beat: any, index: number) => `${index + 1}. ${asText(beat.narration || beat.on_screen_text)}`).join('\n') || '（尚未生成）'}`
      : '我想做一个新的科普类手绘短视频。';
    setPrompt(`${context}\n\n【本次创作说明】\n${action.prompt}\n\n请直接输出可以写入创作稿的结构化内容，不要写泛泛的建议。`);
    setNotice('创作说明已生成，可在创作副驾继续。');
  }

  async function copyPrompt() {
    if (!prompt.trim()) {
      setNotice('先选择一个创作动作，或写下你想让 AI 做什么');
      return;
    }
    try {
      await Promise.race([
        navigator.clipboard.writeText(prompt),
        new Promise((_, reject) => setTimeout(() => reject(new Error('clipboard timeout')), 300)),
      ]);
      setNotice('创作说明已复制，可粘贴到创作副驾');
      return;
    } catch {
      // WebView2 的 Clipboard API 可能被权限或焦点拦截，退回“全选 + Ctrl+C”。
    }
    const area = promptRef.current;
    if (area) {
      area.focus();
      area.select();
      setNotice('已选中创作说明，按 Ctrl+C 复制');
      return;
    }
    setNotice('复制失败，请手动选中文案复制');
  }

  async function continueInCopilot() {
    if (!(await confirmClose())) return;
    onOpenCopilot?.(prompt.trim() || undefined);
    if (!onOpenCopilot) setNotice('当前界面没有可用的创作副驾入口。');
  }

  function creativeAIDraftTarget() {
    let section = 'full';
    let targetRef = '';
    if (crossViewSelection) {
      targetRef = `${crossViewSelection.type}:${crossViewSelection.id}`;
      section = crossViewSelection.type === 'shot' ? 'storyboard'
        : crossViewSelection.type === 'scene' ? 'scenes'
          : crossViewSelection.type === 'script_beat' ? 'script'
            : crossViewSelection.type === 'asset_anchor' ? 'storyboard'
              : 'full';
    } else if (editingShotIndex !== null && asText(shots[editingShotIndex]?.id)) {
      targetRef = asText(shots[editingShotIndex]?.id);
      section = 'storyboard';
    } else if (activeTab === 'characters') section = 'characters';
    else if (activeTab === 'scenes') section = 'scenes';
    else if (activeTab === 'script' || activeTab === 'review') section = 'script';
    else if (activeTab === 'storyboard' || activeTab === 'atelier') section = 'storyboard';
    else if (activeTab === 'story') section = 'story';
    else if (activeTab === 'brief') {
      const hasDraft = asArray(detail?.characters?.items).length || asArray(detail?.script?.beats).length || asArray(detail?.storyboard?.shots).length;
      section = hasDraft ? 'brief' : 'full';
    }
    return {section, targetRef};
  }

  async function planCreativeDraft(request: string) {
    if (!detail?.id) { setAiDraftError('先选择一个创作稿，再让 AI 生成或修改草稿。'); return; }
    if (dirty) { setAiDraftError('先保存当前修改，再让 AI 生成新草稿。'); return; }
    setAiDraftBusy(true); setAiDraftError(''); setNotice(null);
    try {
      const target = creativeAIDraftTarget();
      let plannerService = '';
      let plannerModel = '';
      try {
        plannerService = localStorage.getItem('himind.workbench.ai-planner-service')?.trim() || '';
        plannerModel = localStorage.getItem('himind.workbench.ai-planner-model')?.trim() || '';
      } catch {}
      const result = isCodeCreative
        ? await callCapability<{state: string; plan: CreativeAIDraftPlan}>('media.workbench.creative.code-plan', {
          workspace_root: workspace,
          creative_id: detail.id,
          instruction: request,
          ai_service: plannerService || undefined,
          model: plannerModel || undefined,
        })
        : await callCapability<{state: string; plan: CreativeAIDraftPlan}>('media.workbench.creative.ai-draft.plan', {
          workspace_root: workspace,
          creative_id: detail.id,
          instruction: request,
          section: target.section,
          target_ref: target.targetRef,
        });
      if (result?.state !== 'planned' || !result.plan?.plan_id) throw new Error('AI 没有返回可应用草稿。');
      setAiDraftPlan(result.plan);
      setAiDraftApplied(false);
      setAiDraftPreviewOpen(false);
      setNotice(target.section === 'full' ? 'AI 草稿已生成，请预览后确认应用。' : 'AI 已生成局部草稿，请预览后确认。');
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setAiDraftError(/AI JSON|输出|unexpected end|truncat/i.test(message) ? 'AI 返回的草稿内容不完整，请减少一次生成范围，或稍后重试。' : friendlyError(message, 'AI 创作草稿生成失败，请稍后重试。'));
    } finally {
      setAiDraftBusy(false);
    }
  }

  function openCreativeConversation() {
    if (!detail?.id || dirty) {
      setAiDraftError('请先选择并保存创作稿。');
      return;
    }
    if (!creativeConversationSDK()?.create) {
      setAiDraftError('当前 Agent 版本不支持插件创作对话。');
      return;
    }
    setAiDraftError('');
    setConversationOpen(true);
  }

  function bringStyleToConversation(reference: StyleConversationReference) {
    if (!detail?.id || dirty || seriesDirty || !creativeConversationSDK()?.create) return;
    const id = creationLibraryTab === 'shot_template' ? asText(activeShot?.id) : '';
    const shot = id && editingShotIndex !== null
      ? {id, label: `镜头 ${editingShotIndex + 1}${activeShot?.title ? ` · ${asText(activeShot.title)}` : ''}`}
      : undefined;
    setConversationStyle({draftId: detail.id, value: {reference, shot, scope: shot ? 'shot' : 'project'}});
    setAiDraftError('');
    setConversationOpen(true);
  }

  function returnFromConversationToShot(id: string) {
    const index = asArray(draftShots).findIndex((shot: any) => asText(shot?.id) === id);
    setConversationOpen(false);
    if (index < 0 || index === editingShotIndex) {
      setCreationLibraryTab(null);
      return;
    }
    setCreationLibraryTab(null);
    setActiveTab('storyboard');
    openStoryboardShot(index);
  }

  async function reviewCreativeConversation(proposal: CreativeConversationProposal) {
    const result = await callCapability<{plan: CreativeAIDraftPlan}>('media.workbench.conversation.proposal.stage', {
      workspace_root: workspace,
      ...proposal,
    });
    if (!result.plan?.plan_id) throw new Error('创作台未能打开提案。');
    setAiDraftPlan(result.plan);
    setCreationLibraryTab(null);
    setAiDraftApplied(false);
    setAiDraftPreviewOpen(true);
  }

  async function applyCreativeDraft() {
    if (!detail?.id || !aiDraftPlan) return;
    setAiDraftBusy(true); setAiDraftError(''); setNotice(null);
    try {
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.ai-draft.apply', {
        workspace_root: workspace,
        creative_id: detail.id,
        plan_id: aiDraftPlan.plan_id,
        expected_updated_at: detail.updated_at,
        confirmed: true,
      });
      setAiDraftApplied(true);
      setAiDraftPreviewOpen(false);
      await select(detail.id);
      setActiveTab(isCodeCreative ? 'production' : 'brief');
      setNotice(`AI 草稿已应用为第 ${result.creative.revision} 版，可继续审阅或撤销。`);
    } catch (err) {
      setAiDraftError(friendlyError(err instanceof Error ? err.message : String(err), 'AI 草稿应用失败，请刷新后重试。'));
    } finally {
      setAiDraftBusy(false);
    }
  }

  async function undoCreativeDraft() {
    if (!detail?.id || !aiDraftPlan) return;
    setAiDraftBusy(true); setAiDraftError(''); setNotice(null);
    try {
      await callCapability('media.workbench.creative.ai-draft.undo', {
        workspace_root: workspace,
        creative_id: detail.id,
        plan_id: aiDraftPlan.plan_id,
        expected_updated_at: detail.updated_at,
      });
      setAiDraftPlan(null);
      setAiDraftApplied(false);
      await select(detail.id);
      setNotice('AI 草稿已撤销，并从应用前版本生成新的恢复 revision。');
    } catch (err) {
      setAiDraftError(friendlyError(err instanceof Error ? err.message : String(err), 'AI 草稿撤销失败，请检查当前 revision。'));
    } finally {
      setAiDraftBusy(false);
    }
  }

  function discardCreativeDraft() {
    setAiDraftPlan(null);
    setAiDraftPreviewOpen(false);
    setAiDraftApplied(false);
    setAiDraftError('');
  }
  const draftBrief = activeTab === 'brief' && editing ? editing : brief;
  const draftDirections = activeTab === 'directions' && editing ? asArray(editing.items) : directions;
  const draftSelectedDirectionId = activeTab === 'directions' && editing ? asText(editing.selected_direction_id) : asText((detail as any)?.selected_direction_id);
  const draftScriptReview = activeTab === 'review' && editing ? asRecord(editing.script_review) : scriptReview;
  const draftCreativeFeedback = activeTab === 'review' && editing ? asArray(editing.creative_feedback) : creativeFeedback;
  const draftStory = activeTab === 'story' && editing ? editing : story;
  const draftCharacters = activeTab === 'characters' && editing ? editing : characters;
  const draftScenes = activeTab === 'scenes' && editing ? editing : scenes;
  const draftAssets = activeTab === 'assets' && editing ? editing : assets;
  const draftAssetAnchors = activeTab === 'asset_anchors' && editing ? editing : assetAnchors;
  const draftResearch = activeTab === 'research' && editing ? editing : research;
  const draftScript = activeTab === 'script' && editing ? editing : script;
  const draftStoryboard = activeTab === 'storyboard' && editing ? editing : storyboard;
  const draftStoryboardGrid = activeTab === 'storyboard' && editing ? asRecord(editing.storyboard_grid) : asRecord((detail as any)?.storyboard_grid);
  const draftAtelierCanvas = activeTab === 'atelier' && editing && Array.isArray(editing.nodes)
    ? editing : shotEditorCanvasSnapshotRef.current ?? asRecord((detail as any)?.atelier_canvas);
  const draftProduction = activeTab === 'production' && editing ? editing : production;
  const draftCharacterItems = asArray(draftCharacters.items);
  const draftSceneItems = asArray(draftScenes.items);
  const draftAssetItems = asArray(draftAssets.items);
  const draftAnchorItems = asArray(draftAssetAnchors.items);
  const draftClaims = asArray(draftResearch.claims);
  const draftSources = asArray(draftResearch.sources);
  const draftBeats = asArray(draftScript.beats);
  const draftShots = asArray(draftStoryboard.shots);
  const crossViewSelectionLabel = crossViewSelection
    ? crossViewSelection.type === 'shot'
      ? asText(draftShots.find((shot: any) => asText(shot?.id) === crossViewSelection.id)?.title)
        || asText(draftShots.find((shot: any) => asText(shot?.id) === crossViewSelection.id)?.visual)
        || crossViewSelection.id
      : crossViewSelection.type === 'scene'
        ? asText(draftSceneItems.find((scene: any) => asText(scene?.id) === crossViewSelection.id)?.location) || crossViewSelection.id
        : crossViewSelection.id
    : '';
  const beatDuration = draftBeats.reduce((sum: number, beat: any) => sum + (Number(beat.duration_seconds) || 0), 0);
  const storySpineItems = [
    {key: 'logline', label: '一句话故事', value: asText(draftStory.logline)},
    {key: 'protagonist_goal', label: '主角目标', value: asText(draftStory.protagonist_goal)},
    {key: 'core_conflict', label: '核心阻力', value: asText(draftStory.core_conflict)},
    {key: 'stakes', label: '失败代价', value: asText(draftStory.stakes)},
    {key: 'midpoint_turn', label: '中段转折', value: asText(draftStory.midpoint_turn)},
    {key: 'climax_choice', label: '高潮选择', value: asText(draftStory.climax_choice)},
    {key: 'resolution', label: '结局变化', value: asText(draftStory.resolution)},
    {key: 'next_hook', label: '下集钩子', value: asText(draftStory.next_hook)},
  ];
  const storySpineMissing = storySpineItems.filter((item) => !item.value.trim()).length;
  const duplicateNarrationView = useMemo(() => duplicateNarrationGroups(draftBeats), [draftBeats]);
  const sceneAssignmentView = useMemo(() => sceneAssignmentCoverage(draftBeats, draftSceneItems), [draftBeats, draftSceneItems]);
  const draftDurationDecision = durationDecisionSummary(draftScript);
  const sceneCount = draftSceneItems.length || asArray((draftProduction.data as any)?.scenes).length;
  const draftFactCoverage = useMemo(() => factCoverage({...detail, brief: draftBrief, scenes: draftScenes, research: draftResearch, script: draftScript, storyboard: draftStoryboard}), [detail, draftBrief, draftScenes, draftResearch, draftScript, draftStoryboard]);
  const scriptView = useMemo(() => {
    const narrationCounts = new Map<string, number>();
    for (const beat of draftBeats) {
      const key = asText(beat?.narration).trim().toLowerCase();
      if (key.length < 2) continue;
      narrationCounts.set(key, (narrationCounts.get(key) ?? 0) + 1);
    }
    const sceneIDs = new Set(draftSceneItems.map((scene: any) => asText(scene?.id)).filter(Boolean));
    const rows = draftBeats.map((beat: any, index: number) => {
      const narration = asText(beat?.narration).trim();
      const onScreenText = asText(beat?.on_screen_text).trim();
      const duplicate = narration.length >= 2 && (narrationCounts.get(narration.toLowerCase()) ?? 0) > 1;
      const missingText = !narration && !onScreenText;
      const sceneID = asText(beat?.scene_id);
      const sceneIndex = draftSceneItems.findIndex((scene: any) => asText(scene?.id) === sceneID);
      const scene = sceneIndex >= 0 ? draftSceneItems[sceneIndex] : null;
      const unlinkedScene = draftSceneItems.length > 0 && !scene;
      const facts = draftFactCoverage.rows[index];
      const missingFacts = facts?.required && !facts.claimIds.length;
      const issueText = [duplicate ? '台词重复' : '', unlinkedScene ? '未关联场景' : '', missingText ? '缺少台词' : '', missingFacts ? '未绑定事实' : '', facts?.missingClaimIds.length ? '事实引用不存在' : ''].filter(Boolean);
      return {beat, index, sceneID, scene, sceneIndex, duplicate, unlinkedScene, missingText, issueText};
    });
    const needle = scriptQuery.trim().toLowerCase();
    const filteredRows = rows.filter((row) => {
      if (scriptFilter === 'issues' && !row.issueText.length) return false;
      if (scriptIssueFocus === 'duplicate' && !row.duplicate) return false;
      if (scriptIssueFocus === 'unlinked' && !row.unlinkedScene) return false;
      if (!needle) return true;
      return [asText(row.beat.id), asText(row.beat.purpose), asText(row.beat.narration), asText(row.beat.on_screen_text), asText(row.beat.visual_intent), asText(row.scene?.location), asText(row.scene?.time_of_day)]
        .join(' ').toLowerCase().includes(needle);
    });
    const pageSize = 30;
    const pageCount = Math.max(1, Math.ceil(filteredRows.length / pageSize));
    const safePage = Math.min(scriptPage, pageCount - 1);
    const visibleRows = filteredRows.slice(safePage * pageSize, safePage * pageSize + pageSize);
    const sceneRows = draftSceneItems.map((scene: any, index: number) => ({
      scene,
      index,
      beatCount: rows.filter((row) => row.sceneID === asText(scene?.id)).length,
      shotCount: draftShots.filter((shot: any) => asText(shot?.scene_id) === asText(scene?.id)).length,
      missingNarrative: ['objective', 'conflict', 'turn', 'result', 'value_shift'].filter((key) => !asText(scene?.[key]).trim()).length,
    }));
    return {
      rows,
      visibleRows,
      filteredCount: filteredRows.length,
      pageCount,
      safePage,
      sceneRows,
      duplicateCount: rows.filter((row) => row.duplicate).length,
      unlinkedCount: rows.filter((row) => row.unlinkedScene).length,
      issueCount: rows.filter((row) => row.issueText.length).length,
      duplicateGroups: duplicateNarrationView,
      sceneAssignment: sceneAssignmentView,
    };
  }, [draftBeats, draftSceneItems, draftShots, draftFactCoverage, duplicateNarrationView, sceneAssignmentView, scriptFilter, scriptIssueFocus, scriptPage, scriptQuery]);

  function focusSceneBeats(sceneId: string, beatIds: string[]) {
    setFocusedSceneId(sceneId);
    const ids = new Set(beatIds);
    setScriptQuery('');
    setScriptFilter('all');
    setScriptIssueFocus('');
    setScriptPage(0);
    setSelectedUnassignedBeatIds([]);
    setBatchSceneId('');
    const firstIndex = draftBeats.findIndex((beat: any) => ids.has(asText(beat?.id)));
    setExpandedBeatIndex(firstIndex >= 0 ? firstIndex : null);
    window.setTimeout(() => {
      const row = Array.from(document.querySelectorAll<HTMLElement>('[data-script-row]')).find((node) => ids.has(node.getAttribute('data-script-row') || ''));
      row?.scrollIntoView({block: 'center', behavior: 'smooth'});
    }, 120);
  }

  async function openReviewIssueTarget(feedback: any) {
    if (!detail || !(await changeTab('script'))) return;
    const beatIds = asArray(feedback.beat_ids).map(asText).filter(Boolean);
    const targetId = asText(feedback.target_id) || beatIds[0] || '';
    const sourceKind = asText(feedback.source_kind) || (asText(feedback.finding).includes('未关联场景') ? 'scene_assignment' : 'duplicate_narration');
    const focus = sourceKind === 'scene_assignment' ? 'unlinked' : sourceKind === 'duplicate_narration' ? 'duplicate' : 'all';
    const matchesTarget = (row: any) => {
      if (targetId && asText(row.beat.id) === targetId) return true;
      return beatIds.length > 0 && beatIds.includes(asText(row.beat.id));
    };
    const filteredRows = scriptView.rows.filter((row: any) => {
      if (focus === 'duplicate') return row.duplicate;
      if (focus === 'unlinked') return row.unlinkedScene;
      return row.issueText.length > 0;
    });
    const filteredIndex = filteredRows.findIndex(matchesTarget);
    const sourceIndex = draftBeats.findIndex((beat: any) => matchesTarget({beat}));
    setScriptQuery('');
    setScriptFilter('issues');
    setScriptIssueFocus(focus);
    setFocusedDuplicateGroup(sourceKind === 'duplicate_narration' ? asText(feedback.source_key) : '');
    setSelectedUnassignedBeatIds(sourceKind === 'scene_assignment' ? beatIds : []);
    setBatchSceneId('');
    setScriptPage(filteredIndex >= 0 ? Math.floor(filteredIndex / 30) : 0);
    setExpandedBeatIndex(sourceIndex >= 0 ? sourceIndex : null);
    window.setTimeout(() => {
      const row = Array.from(document.querySelectorAll<HTMLElement>('[data-script-row]')).find((item) => item.getAttribute('data-script-row') === targetId || beatIds.includes(item.getAttribute('data-script-row') || ''));
      row?.scrollIntoView({block: 'center', behavior: 'smooth'});
    }, 120);
  }

  const flow = useMemo(() => {
    const tabReady: Record<string, boolean> = {
      brief: Boolean(asText(draftBrief.goal) && asText(draftBrief.audience)),
      directions: draftDirections.length > 0 && Boolean(asText(draftSelectedDirectionId)),
      story: Boolean(asText(draftStory.logline) && asText(draftStory.synopsis)),
      characters: draftCharacterItems.length > 0,
      scenes: draftSceneItems.length > 0,
      research: !draftFactCoverage.applicable || (draftClaims.length > 0 && draftSources.length > 0),
      script: draftBeats.length > 0,
      review: Boolean(validation?.valid),
      reference: Boolean(referenceVideoPath || referenceProfilePath),
      storyboard: draftShots.length > 0,
      assets: draftAssetItems.length > 0,
      asset_anchors: asArray(draftAssetAnchors.items).length > 0,
      production: Boolean(asText(draftProduction.style_pack) && asText(draftProduction.mode)),
    };
    return CREATIVE_PHASES.map((phase) => {
      const readyCount = phase.tabs.filter((tab) => tabReady[tab]).length;
      const nextTab = phase.tabs.find((tab) => !tabReady[tab]) ?? phase.tabs[0];
      return {
        id: phase.id,
        label: phase.label,
        description: phase.description,
        detail: `${readyCount}/${phase.tabs.length} · ${readyCount === phase.tabs.length ? '阶段就绪' : `待完善：${TAB_BY_ID[nextTab].label}`}`,
        ready: readyCount === phase.tabs.length,
        tab: nextTab,
      };
    });
  }, [draftAssetAnchors, draftAssetItems.length, draftBeats.length, draftBrief, draftCharacterItems.length, draftClaims.length, draftFactCoverage.applicable, draftDirections.length, draftScenes, draftSelectedDirectionId, draftShots.length, draftSources.length, draftStory, draftProduction, referenceProfilePath, referenceVideoPath, validation]);

  const logicRisks = useMemo(() => {
    if (!detail) return [] as Array<{code: string; text: string; level: 'error' | 'warn'}>;
    const risks: Array<{code: string; text: string; level: 'error' | 'warn'}> = [];
    if (!asText(draftBrief.goal)) risks.push({code: 'BRIEF_GOAL', text: 'Brief 缺少创作目标', level: 'error'});
    if (!asText(draftBrief.audience)) risks.push({code: 'BRIEF_AUDIENCE', text: 'Brief 缺少受众', level: 'warn'});
    if (!asText(draftStory.logline)) risks.push({code: 'STORY_LOGLINE', text: '故事设定还没有一句话故事', level: 'warn'});
    if (!draftCharacterItems.length) risks.push({code: 'NO_CHARACTERS', text: '还没有角色设定', level: 'error'});
    if (!draftSceneItems.length) risks.push({code: 'NO_SCENES', text: '还没有场景', level: 'error'});
    if (!draftAssetItems.length) risks.push({code: 'NO_ASSETS', text: '还没有角色或场景参考素材', level: 'warn'});
    const reviewNeeded = draftAssetItems.filter((asset: any) => asText(asset?.generation_manifest?.consistency_review?.state) && asText(asset.generation_manifest.consistency_review.state) !== 'consistent').length;
    if (reviewNeeded) risks.push({code: 'CONSISTENCY_REVIEW', text: `${reviewNeeded} 个生成资产需要人工复核角色一致性`, level: 'warn'});
    if (draftFactCoverage.applicable && !draftClaims.length) risks.push({code: 'NO_CLAIMS', text: '资料区还没有事实记录', level: 'error'});
    if (draftFactCoverage.applicable && !draftSources.length) risks.push({code: 'NO_SOURCES', text: '资料区还没有来源链接', level: 'error'});
    if (!draftBeats.length) risks.push({code: 'NO_BEATS', text: '脚本还没有段落', level: 'error'});
    if (draftBeats.length && draftShots.length && draftBeats.length !== draftShots.length) risks.push({code: 'BEAT_SHOT_MISMATCH', text: `脚本 ${draftBeats.length} 段与分镜 ${draftShots.length} 个镜头数量不一致`, level: 'warn'});
    if (draftBeats.length && beatDuration && Number(draftBrief.duration_seconds) && Math.abs(beatDuration - Number(draftBrief.duration_seconds)) > 1) risks.push({code: 'DURATION_DRIFT', text: `脚本总时长 ${beatDuration}s 与需求时长 ${draftBrief.duration_seconds}s 不一致`, level: 'warn'});
    if (!asText(draftProduction.style_pack)) risks.push({code: 'NO_STYLE', text: '尚未选择风格', level: 'error'});
    for (const issue of validation?.issues ?? []) risks.push({code: issue.code, text: issue.message, level: 'error'});
    if (validation?.valid && !detail.approval?.approved_revision) risks.push({code: 'NOT_APPROVED', text: '当前版本已通过检查但尚未确认', level: 'warn'});
    return risks;
  }, [detail, draftBrief, draftStory, draftCharacterItems.length, draftSceneItems.length, draftAssetItems.length, draftClaims.length, draftSources.length, draftFactCoverage.applicable, draftBeats, beatDuration, draftShots, draftProduction, validation]);

  const activeFlowIndex = Math.max(0, flow.findIndex((node) => node.id === activePhase.id));
  const activeFlowNode = flow[activeFlowIndex] ?? flow[0];
  const nextFlowNode = flow[activeFlowIndex + 1];
  const nextCreativeTab: TabID = activeFlowNode?.ready ? (nextFlowNode?.tab ?? 'review') : (activeFlowNode?.tab ?? 'brief');
  const nextCreativeActionLabel = activeFlowNode?.ready ? (nextFlowNode ? `进入${nextFlowNode.label}` : '查看交付检查') : `继续：${TAB_BY_ID[nextCreativeTab].label}`;
  const blockerCount = logicRisks.filter((risk) => risk.level === 'error').length;
  const warningCount = logicRisks.filter((risk) => risk.level === 'warn').length;
  const readyPhaseCount = flow.filter((node) => node.ready).length;
  const projectArtifacts = projectInfo?.artifacts ?? [];
  const videoArtifacts = projectArtifacts.filter((artifact) => artifact.kind.includes('video'));
  const latestVideo = [...videoArtifacts].sort((a, b) => (b.size || 0) - (a.size || 0))[0];
  const storyboardSeconds = draftShots.reduce((sum: number, shot: any) => sum + (Number(shot?.duration_seconds) || 0), 0);
  const timelineFacts = asRecord(asRecord(projectInfo).timeline);
  const timelineFps = Number(asRecord(timelineFacts.timebase).num) / Math.max(1, Number(asRecord(timelineFacts.timebase).den) || 1) || 30;
  const timelineSeconds = Number(timelineFacts.duration_frames || 0) / timelineFps;
  const scriptDurationFacts = scriptDurationDecision({targetSeconds: Number(draftBrief.duration_seconds) || 0, scriptSeconds: beatDuration, storyboardSeconds, timelineSeconds});
  const sceneBeatCoverageView = useMemo(() => sceneBeatCoverage(draftBeats, draftSceneItems, draftShots), [draftBeats, draftSceneItems, draftShots]);
  const missingShotPlanView = useMemo(() => missingShotPlan({beats: draftBeats, scenes: draftSceneItems, shots: draftShots}), [draftBeats, draftSceneItems, draftShots]);
  const shotReadinessView = useMemo(() => shotGenerationReadiness({shots: draftShots, scenes: draftSceneItems, providers, videoCosts: {'480p': VIDEO_COST_ESTIMATE['480p'].cny, '720p': VIDEO_COST_ESTIMATE['720p'].cny}}), [draftShots, draftSceneItems, providers]);
  const generationConfirmation = asRecord(asRecord(draftProduction).shot_generation_confirmation);
  const generationRunningShotIds = Object.entries(videoJobs).filter(([, job]) => job.job_id && (job.state === 'queued' || job.state === 'running')).map(([shotId]) => shotId);
  const generationBatchPreflight = useMemo(() => shotGenerationBatchPreflight({confirmation: generationConfirmation, creativeRevision: detail?.revision ?? 0, readiness: shotReadinessView, shotIds: draftShots.map((shot: any) => asText(shot.id)), committedVideoCostCny: generationCommittedCost, runningShotIds: generationRunningShotIds}), [generationConfirmation, detail?.revision, shotReadinessView, draftShots, generationCommittedCost, generationRunningShotIds.join('|')]);
  const generationGateByShot = useMemo(() => Object.fromEntries(generationBatchPreflight.items.map((item) => [item.shotId, item])), [generationBatchPreflight]);
  const shotJobQueueView = useMemo(() => shotJobQueue(videoJobs, draftShots), [videoJobs, draftShots]);

  useEffect(() => {
    onShotJobsChange?.(shotJobQueueView.items);
  }, [shotJobQueueView.items, onShotJobsChange]);
  const generationConfirmationStatus = shotGenerationConfirmationState(generationConfirmation, detail?.revision ?? 0);
  const scriptReviewQueueView = useMemo(() => scriptReviewQueue({
    duplicateGroups: duplicateNarrationView,
    sceneAssignment: sceneAssignmentView,
    durationNeedsDecision: scriptDurationFacts.needsDecision,
    durationLabel: scriptDurationFacts.label,
    durationDecision: draftDurationDecision,
    feedback: creativeFeedback,
  }), [duplicateNarrationView, sceneAssignmentView, scriptDurationFacts.needsDecision, scriptDurationFacts.label, draftDurationDecision, creativeFeedback]);
  const claimsWithoutEvidence = draftClaims.filter((claim: any) => !asArray(claim.evidence_refs).length);
const factCoverageView = draftFactCoverage;
const sourceCoverageView = useMemo(() => sourceCoverage(detail), [detail]);
const [claimLinkDrafts, setClaimLinkDrafts] = useState<Record<string, string[]>>({});
const [claimLinkBusy, setClaimLinkBusy] = useState<string | null>(null);
const reviewEvidenceIssueCount = factCoverageView.unlinkedBeats + factCoverageView.missingClaimRefs + sourceCoverageView.reusedUrls.length + sourceCoverageView.orphanSourceIds.length;

  async function saveReviewBeatClaims(beatID: string, claimRefs: string[]) {
    if (!detail || busy || claimLinkBusy) return;
    setClaimLinkBusy(beatID);
    setError(null);
    try {
      await saveBeatClaimRefs(beatID, claimRefs);
      setClaimLinkDrafts((current) => { const next = {...current}; delete next[beatID]; return next; });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setClaimLinkBusy(null);
    }
  }

  async function runCreativeReview() {
    if (!detail) return;
    if (dirty) {
      setNotice('先保存当前修改，再运行创意审查');
      return;
    }
    setCreativeReviewBusy(true);
    setError(null);
    setNotice(null);
    try {
      const result = await callCapability<{creative: CreativePackage; review: Record<string, any>}>('media.workbench.creative.review.run', {
        workspace_root: workspace,
        creative_id: detail.id,
        expected_updated_at: detail.updated_at,
      });
      absorbCreative(result.creative);
      if (activeTab === 'review') {
        setEditing({
          script_review: clone(result.creative.script_review ?? result.review),
          creative_feedback: clone(result.creative.creative_feedback ?? []),
        });
        setDirty(false);
      }
      setValidation(null);
      const review = asRecord(result.review);
      const score = asText(review.overall_score);
      const blockers = asArray(review.blockers).length;
      const risks = asArray(review.risks).length;
      setNotice(`创意审查完成：${score ? `${score}/100` : '已生成评分'} · ${blockers} 个必须修改 · ${risks} 个风险`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setCreativeReviewBusy(false);
    }
  }
  function openReviewEvidence() {
    setInspectorTab('sources');
    setInspectorOpen(true);
    if (window.matchMedia('(max-width: 1100px)').matches) setRailOpen(false);
  }

  function providerLabel(provider: ShotProvider) {
    if (provider.source === 'agent') return `${provider.name} · 内置 AI`;
    if (provider.source === 'external') return `${provider.name} · 需安装扩展`;
    return provider.name;
  }

  function flowColor(node: {id: string; ready: boolean}) {
    if (node.ready) return 'var(--ok)';
    if (node.id === 'delivery' && !validation) return 'var(--fg-dim)';
    return 'var(--warn)';
  }

  async function focusNode(node: {id: string; tab: TabID | null; ready: boolean}) {
    if (node.tab) {
      await changeTab(node.tab);
      return;
    }
    if (node.id === 'approval') {
      void validate();
      return;
    }
    if (node.id === 'project') {
      setNotice(node.ready ? `项目 ${detail?.links?.project_id} 已创建` : '先确认创作稿，再创建项目');
    }
  }

  async function confirmClose() {
    if (busy) { setNotice('正在处理创作稿，请稍后再离开。'); return false; }
    return !(briefChanged || dirty || seriesDirty) || confirmDiscard('离开创作稿会丢失尚未保存的内容。', '放弃并离开');
  }
  useImperativeHandle(beforeLeaveRef, () => confirmClose);

  async function handleClose() {
    if (!(await confirmClose())) return false;
    onClose();
    return true;
  }

  function focusFirstIn(panel: HTMLElement | null) {
    window.setTimeout(() => panel?.querySelector<HTMLElement>('button:not([disabled]), input:not([disabled]), [href]')?.focus(), 0);
  }

  function closePanels() {
    const returnRef = inspectorOpen ? inspectorToggleRef : railToggleRef;
    setRailOpen(false);
    setInspectorOpen(false);
    window.setTimeout(() => returnRef.current?.focus(), 0);
  }

  function toggleRailPanel() {
    const next = !railOpen;
    const compact = window.matchMedia('(max-width: 1100px)').matches;
    if (next && compact) setInspectorOpen(false);
    setRailOpen(next);
    if (!compact) return;
    window.setTimeout(() => {
      if (next) focusFirstIn(railPanelRef.current);
      else railToggleRef.current?.focus();
    }, 0);
  }

  function toggleInspectorPanel() {
    const next = !inspectorOpen;
    const compact = window.matchMedia('(max-width: 1100px)').matches;
    if (next && compact) setRailOpen(false);
    setInspectorOpen(next);
    if (!compact) return;
    window.setTimeout(() => {
      if (next) focusFirstIn(inspectorPanelRef.current);
      else inspectorToggleRef.current?.focus();
    }, 0);
  }

  const activeShot = editing && editingShotIndex !== null ? asArray(editing.shots)[editingShotIndex] : null;
  const shotEditorForeground = Boolean(activeShot && editingShotIndex !== null &&
    !creationLibraryTab && !conversationOpen && !aiDraftPreviewOpen);
  const shotEditorDialogRef = useShotEditorModal(shotEditorForeground, closeShotEditor, () => shotEditorOriginRef.current);
  const activeShotProvider = activeShot ? providers.find((provider) => provider.id === asText(activeShot.provider)) : undefined;
  const activeShotID = asText(activeShot?.id);
  const activeGenerationGate = activeShotID ? generationGateByShot[activeShotID] : undefined;
  const activeImageScopeGate = activeShotID ? shotGenerationScopeGate({confirmation: generationConfirmation, creativeRevision: detail?.revision ?? 0, readiness: shotReadinessView, shotId: activeShotID}) : undefined;
  const activeShotImageKey = detail?.id && activeShotID ? pendingShotImageStorageKey(workspace, detail.id, activeShotID) : '';
  const storedPendingShotImage = detail?.id && activeShotID
    ? readPendingShotImage(browserStorage(), workspace, detail.id, activeShotID)
    : null;
  const pendingShotImageCandidate = activeShotImageKey
    ? (Object.prototype.hasOwnProperty.call(pendingShotImages, activeShotImageKey)
      ? pendingShotImages[activeShotImageKey]
      : storedPendingShotImage)
    : null;
  const activePendingShotImage = pendingShotImageCandidate && !shotContainsImage(activeShot, pendingShotImageCandidate)
    ? pendingShotImageCandidate
    : null;
  const activeShotImagePrompt = composeShotImagePrompt(asText(activeShot?.prompt || activeShot?.visual), asText(activeShot?.negative_prompt));
  const activeShotImageReferences = asArray(activeShot?.reference_assets).map(asText).filter(Boolean);
  const activePendingShotImageStale = Boolean(activePendingShotImage && detail?.id && activeShotID && !pendingShotImageMatchesRequest(activePendingShotImage, {
    creativeId: detail.id,
    shotId: activeShotID,
    prompt: asText(activeShot?.prompt || activeShot?.visual),
    negativePrompt: asText(activeShot?.negative_prompt),
    referenceAssets: activeShotImageReferences,
    size: SHOT_IMAGE_SIZE,
  }));
  const activeShotImageError = activeShotID ? shotImageErrors[activeShotID] : '';
  const activePendingImageDurable = activeShotImageKey ? pendingShotImageDurability[activeShotImageKey] !== false : true;
  const activeShotTakes = asArray(activeShot?.takes);
  const activeShotHasImage = activeShotTakes.some((take: any) => shotTakeMedia(take).kind === 'image' && Boolean(asText(take?.path).trim()))
    || asArray(activeShot?.asset_refs).some((ref: any) => isImagePath(asText(ref)))
    || isImagePath(asText(shotAssets[activeShotID]?.path));
  const activeImageNeedsGeneration = !activePendingShotImage || activePendingShotImageStale;
  const activeImageActionDisabled = busy || dirty || (activeImageNeedsGeneration && (!activeImageScopeGate?.allowed || !activeShotImagePrompt.trim()));
  const activeImageActionTitle = dirty
    ? '先保存本节'
    : !activeImageNeedsGeneration
      ? '保存已生成的图片，不会再次请求服务'
      : !activeImageScopeGate?.allowed
        ? activeImageScopeGate?.message || '当前镜头不在确认单范围内'
        : activePendingShotImageStale
          ? '镜头已变化；确认后重新生成，旧图片结果会丢弃'
          : !activeShotImagePrompt.trim()
            ? '先填写画面描述'
            : activeShotHasImage
              ? '确认后生成新的图片版本'
              : '确认后生成图片';
  const activeImageActionLabel = busy
    ? activePendingShotImage ? '正在保存' : '正在生成'
    : activePendingShotImageStale
      ? '重新生成'
      : activePendingShotImage
        ? '重试保存'
        : activeShotHasImage
          ? '生成新版本'
          : '生成图片';
  const comparedTakes = comparedTakeIDs
    .map((takeID) => activeShotTakes.find((take: any) => asText(take?.id) === takeID))
    .filter(Boolean);
  const activeSelectedTake = selectedTakeOfShot(activeShot);
  const identityPreflightScope = activeShotID && detail ? JSON.stringify([workspace, detail.id, detail.revision, activeShotID]) : '';
  identityPreflightScopeRef.current = identityPreflightScope;
  const identityPreflight = identityPreflightResult?.scope === identityPreflightScope ? identityPreflightResult.result : null;
  const activeContinuity = asRecord(activeShot?.continuity);
  const activeVideoResolution = asText(activeShot?.video_resolution) === '720p' ? '720p' : '480p';
  const activeVideoEstimate = VIDEO_COST_ESTIMATE[activeVideoResolution];
  const timelineStale = Boolean(asRecord(detail?.production).timeline_stale);
  const activeVideoJob = activeShotID ? videoJobs[activeShotID] : undefined;
  const activeVideoArchived = Boolean(activeVideoJob && !activeVideoJob.awaiting_confirmation
    && videoArchiveRecoveryState(activeShot, activeVideoJob.job_id, activeVideoJob.state, Boolean(asText(asRecord(detail?.links).project_id))) === 'archived');

  useEffect(() => {
    const pending = pendingTaskActionFocusRef.current;
    if (!pending || !activeShotID || pending.shotId !== activeShotID) return;
    const selector = pending.action === 'wait'
      ? '[data-cancel-video-job]'
      : pending.action === 'retry'
        ? '[data-retry-video-job]'
        : pending.action === 'archive'
          ? '[data-archive-video-job]'
          : '';
    if (!selector) {
      pendingTaskActionFocusRef.current = null;
      return;
    }
    let cancelled = false;
    let attempts = 0;
    let timer = 0;
    let stopKeepingVisible: (() => void) | undefined;
    const focusTarget = () => {
      if (cancelled) return;
      const target = document.querySelector<HTMLElement>(selector);
      if (target) {
        target.scrollIntoView({block: 'center', behavior: 'instant'});
        target.focus({preventScroll: true});
        target.setAttribute('data-task-action-focused', document.activeElement === target ? 'true' : 'attempted');
        const container = target.closest<HTMLElement>('[data-shot-editor-body]');
        if (container) stopKeepingVisible = keepTaskActionVisible(target, container);
        if (pending.action === 'wait' || pending.action === 'retry' || pending.action === 'archive') setTaskActionNotice({shotId: pending.shotId, action: pending.action});
        pendingTaskActionFocusRef.current = null;
        return;
      }
      attempts += 1;
      if (attempts < 20) timer = window.setTimeout(focusTarget, 100);
    };
    timer = window.setTimeout(focusTarget, 80);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
      stopKeepingVisible?.();
    };
  }, [activeShotID, activeVideoJob?.state, activeVideoJob?.awaiting_confirmation, focusShotRequestId]);
  const activeVideoPreview = activeShotID ? videoPreviews[activeShotID] : undefined;
  const totalShots = asArray(editing?.shots).length;

  useEffect(() => {
    void loadProviderList();
  }, [workspace]);

  useEffect(() => {
    if (activeShotID) void loadIdentityPreflight(activeShotID);
    else setIdentityPreflightResult(null);
    return () => { identityPreflightRequestRef.current += 1; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeShotID, detail?.id, detail?.revision, workspace]);

  useEffect(() => {
    setComparedTakeIDs([]);
  }, [activeShotID]);

  async function loadRemote() {
    if (!remoteUpdate) return;
    const revision = remoteUpdate.revision;
    setRemoteUpdate(null);
    setDirty(false);
    await select(selectedId);
    setNotice(`已加载其他窗口的更新，第 ${revision} 版`);
  }

  async function selectCreativeFromRail(item: CreativeSummary) {
    if (busy) return;
    if (showCreate) {
      if (briefChanged && !await confirm({title:'放弃新建创作稿？', message:'切换创作稿会丢失已填写的内容。', confirmLabel:'放弃并切换', cancelLabel:'继续填写', tone:'warning'})) return;
      closeCreateDraft();
    }
    if (window.matchMedia('(max-width: 1100px)').matches) closePanels();
    if (item.id === selectedId) return;
    if ((dirty || seriesDirty) && !(await confirmDiscard('切换创作稿会丢失当前尚未保存的修改。', '放弃并切换'))) return;
    if (activeTab === 'series') setSeriesDirty(false);
    creativeSelectionSequenceRef.current += 1;
    remoteStateRef.current.selectedId = item.id;
    setSelectedId(item.id);
  }

  async function deleteEditingShot() {
    if (editingShotIndex === null) return;
    if (!(await confirm({
      title: '删除这个镜头？',
      message: '镜头将从当前草稿移除；保存本节后才会写入新的创作稿版本。',
      confirmLabel: '删除镜头',
      cancelLabel: '保留镜头',
      tone: 'danger',
    }))) return;
    removeArrayItem('shots', editingShotIndex);
    setEditingShotIndex(null);
  }

  if (detail?.brief?.creative_path === 'short_montage') return <MontageWorkspace key={detail.id} workspace={workspace} creative={detail} onBack={onClose} onSaved={setDetail} onOpen={id => {if (onOpenTimeline) onOpenTimeline(id); else void onMaterialized(id);}} />;

  return (
    <div className={`studio-shell${embedded ? ' studio-shell-embedded' : ''}`} data-embedded={embedded}>
      <header className="studio-topbar" aria-label="创作稿工具栏">
        <div className="studio-topbar-location">
          <button type="button" className="studio-back-button" onClick={() => void handleClose()} aria-label="返回项目工作区" title="返回项目工作区">
            <ArrowLeft size={14} />
            <span>返回项目</span>
          </button>
          <nav className="studio-topbar-breadcrumb" aria-label="当前创作稿">
            <span>创作稿</span>
            <ChevronRight size={11} />
            <strong title={detail?.title || '未选择创作稿'}>{detail?.title || '未选择创作稿'}</strong>
          </nav>
          <div className="studio-topbar-meta">
            {activeCreativePath ? <span className="badge hidden md:inline-flex studio-topbar-path" title={`创作路径 · ${activeCreativePath.description}`}>{activeCreativePath.label}</span> : null}
            {detail ? <span className="badge studio-topbar-status" style={{color: statusColor(detail.status)}}>{statusLabel(detail.status)}</span> : null}
            {detail ? <span className="badge studio-topbar-revision">第 {detail.revision} 版</span> : null}
          </div>
        </div>
        <div className="studio-topbar-actions">
          {detail ? <button type="button" className="btn btn-ghost studio-topbar-global-action" disabled={dirty || busy || seriesDirty} onClick={() => setCreationLibraryTab('project_style')}>创作库</button> : null}
          {onOpenCommand ? <button type="button" className="btn btn-ghost studio-topbar-global-action" onClick={onOpenCommand} title="搜索与操作 Ctrl+K"><Search size={13} /><span>搜索命令</span></button> : null}
          {onOpenTasks ? <button type="button" className="btn btn-ghost studio-topbar-global-action" onClick={onOpenTasks} title="任务中心"><Activity size={13} /><span>任务</span>{activeTaskCount ? <span className="badge badge-warn">{activeTaskCount}</span> : null}</button> : null}
          <span className="studio-topbar-divider" aria-hidden="true" />
          <button ref={railToggleRef} id="creative-toggle-rail" type="button" className="icon-btn" title={railOpen ? '隐藏创作导航' : '显示创作导航'} aria-label={railOpen ? '隐藏创作导航' : '显示创作导航'} aria-expanded={railOpen} aria-controls="creative-left-rail" onClick={toggleRailPanel}><PanelLeft size={14} /></button>
          <button ref={inspectorToggleRef} id="creative-toggle-inspector" type="button" className="icon-btn" title={inspectorOpen ? '隐藏创作检查' : '显示创作检查'} aria-label={inspectorOpen ? '隐藏创作检查' : '显示创作检查'} aria-expanded={inspectorOpen} aria-controls="creative-right-inspector" onClick={toggleInspectorPanel}><PanelRight size={14} /></button>
          <button type="button" className="icon-btn hidden sm:inline-flex" onClick={() => void load(selectedId)} disabled={busy || loading} title="刷新创作稿"><RefreshCw size={14} /></button>
          <span className="hidden sm:inline studio-topbar-theme"><ThemeToggle /></span>
          {showCreate ? <span className="studio-save-state" role="status">{briefChanged ? '未保存' : '新稿'}</span> : !detail ? null : activeTab === 'series' ? (
            <span className="studio-save-state" data-save-state={seriesDirty ? 'dirty' : 'saved'} role="status">{seriesDirty ? <AlertTriangle size={12} /> : <CheckCircle2 size={12} />}{seriesDirty ? '系列页内未保存' : '已保存'}</span>
          ) : busy ? (
            <span className="studio-save-state" data-save-state="busy" role="status"><Loader2 size={12} className="animate-spin" />处理中</span>
          ) : dirty ? (
            <button type="button" className="btn studio-save-button" data-save-state="dirty" onClick={() => void saveSection()}><Save size={12} />保存修改</button>
          ) : (
            <span className="studio-save-state" data-save-state="saved" role="status"><CheckCircle2 size={12} />已保存</span>
          )}
        </div>
      </header>

      {error ? <div className="notice-bar notice-bar-error" role="alert" aria-live="assertive" aria-atomic="true"><span>{error}</span><button type="button" className="icon-btn" aria-label="关闭错误提示" onClick={() => setError(null)}><X size={13} /></button></div> : null}
      {notice ? <div className="notice-bar notice-bar-success" role="status" aria-live="polite" aria-atomic="true"><span>{notice}</span><button type="button" className="icon-btn" aria-label="关闭提示" onClick={() => setNotice(null)}><X size={13} /></button></div> : null}

      {remoteUpdate ? (
        <div className="flex items-center gap-2 px-4 py-2 text-[11.5px]" style={{background: 'rgba(245,196,81,.07)', color: 'var(--warn)', borderBottom: '1px solid rgba(245,196,81,.18)'}}>
          <RefreshCw size={12} />
          <span>创作稿已在其他窗口更新到第 {remoteUpdate.revision}；本地有未保存修改。</span>
          <button type="button" className="btn ml-auto" onClick={() => void loadRemote()}>加载新版</button>
          <button type="button" className="btn btn-ghost" onClick={() => { dismissedRemoteRef.current = remoteUpdate.revision; setRemoteUpdate(null); }}>保留本地</button>
        </div>
      ) : null}

        <div className="studio-body" data-atelier-focus={atelierFocusMode ? 'true' : undefined} style={{gridTemplateColumns: `${railOpen ? 300 : 0}px minmax(0,1fr) ${inspectorOpen ? 320 : 0}px`}}>
          {railOpen || inspectorOpen ? <button type="button" className="studio-drawer-backdrop" aria-label="关闭侧栏" onClick={closePanels} /> : null}
          {railOpen ? <aside ref={railPanelRef} id="creative-left-rail" className="studio-rail" aria-label="创作导航" tabIndex={-1} style={{gridColumn: '1'}}>
            <div className="studio-section">
              <div className="studio-section-head">
                <span>创作稿</span>
                <span className="badge">{filteredItems.length}/{items.length}</span>
                <button type="button" className="icon-btn ml-auto" onClick={openCreateDraft} title="新建创作稿"><Plus size={13} /></button>
              </div>
              <div className="studio-section-body space-y-2">
                <label className="relative block">
                  <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2" style={{color: 'var(--fg-dim)'}} />
                  <input className="field-input pl-7" value={creativeQuery} onChange={(event) => setCreativeQuery(event.target.value)} placeholder="搜索创作稿" />
                </label>
                <div className="segmented w-full">
                  {[{id: 'all', label: '全部'}, {id: 'draft', label: '草稿'}, {id: 'approved', label: '已确认'}, {id: 'materialized', label: '已创建'}].map((filter) => (
                    <button key={filter.id} type="button" className="segmented-item flex-1" data-active={creativeFilter === filter.id} onClick={() => setCreativeFilter(filter.id as any)}>{filter.label}</button>
                  ))}
                </div>
                <div className="max-h-[190px] space-y-1 overflow-y-auto pr-1">
                  {loading ? <div className="flex items-center gap-2 p-2 text-[11px]" style={{color: 'var(--fg-dim)'}}><Loader2 size={12} className="animate-spin" />读取中</div> : null}
                  {filteredItems.map((item) => (
                    <button
                      key={item.id}
                      data-creative-id={item.id}
                      data-selected={item.id === selectedId ? 'true' : 'false'}
                      aria-current={item.id === selectedId ? 'true' : undefined}
                      type="button"
                      className="w-full rounded-md border px-2 py-2 text-left"
                      style={{
                        borderColor: item.id === selectedId ? 'var(--accent-line)' : 'transparent',
                        background: item.id === selectedId ? 'var(--accent-soft)' : 'transparent',
                      }}
                      onClick={() => void selectCreativeFromRail(item)}
                    >
                      <div className="truncate text-[11.5px] font-medium">{item.title || '未命名创作稿'}</div>
                      <div className="mt-1 flex items-center gap-2 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>
                        <span style={{color: statusColor(item.status)}}>{statusLabel(item.status)}</span>
                        <span>第 {item.revision} 版</span>
                        {item.project_id ? <span className="truncate">已生成视频项目</span> : null}
                      </div>
                    </button>
                  ))}
                  {!loading && !items.length ? <div className="p-2 text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有创作稿，点右上角“新建创作稿”。</div> : null}
                  {!loading && items.length > 0 && !filteredItems.length ? <div className="p-2 text-[11px]" style={{color: 'var(--fg-dim)'}}>没有匹配的创作稿。</div> : null}
                </div>
              </div>
            </div>

            <div className="flex min-h-0 flex-1 flex-col">
              <div className="flex items-center gap-2 border-b px-3 py-2" style={{borderColor: 'var(--line)'}}>
                <GitBranch size={13} style={{color: 'var(--accent)'}} />
                <span className="text-[11px] font-semibold">创作阶段</span>
                <span className="badge ml-auto">{flow.filter((node) => node.ready).length}/{flow.length || 0}</span>
              </div>
              <div className="min-h-0 flex-1 overflow-y-auto p-3">
                {flow.map((node, index) => (
                  <button key={node.id} type="button" className="flex w-full gap-2 pb-3 text-left" onClick={() => void focusNode(node)}>
                    <span className="flex w-5 shrink-0 flex-col items-center">
                      <span className="flex h-5 w-5 items-center justify-center rounded-full border text-[9px]" style={{borderColor: flowColor(node), color: flowColor(node)}}>{index + 1}</span>
                      {index < flow.length - 1 ? <span className="mt-1 w-px flex-1" style={{background: 'var(--line)'}} /> : null}
                    </span>
                    <span className="min-w-0 flex-1 rounded-md border px-2 py-1.5" style={{borderColor: activePhase.id === node.id ? 'var(--accent-line)' : 'var(--line)', background: activePhase.id === node.id ? 'var(--accent-soft)' : 'transparent'}}>
                      <span className="flex items-center gap-2">
                        <span className="text-[11px] font-medium">{node.label}</span>
                        <span className="ml-auto text-[9px]" style={{color: flowColor(node)}}>{node.ready ? '就绪' : '待补'}</span>
                      </span>
                      <span className="mt-1 block text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>{node.detail}</span>
                    </span>
                  </button>
                ))}
                {!detail ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>选择或新建创作稿后，这里会显示创作流程。</div> : null}
              </div>
              <div className="border-t p-3" style={{borderColor: 'var(--line)'}}>
                <div className="mb-2 flex items-center gap-2">
                  <Bot size={12} style={{color: 'var(--accent)'}} />
                  <span className="text-[10px] font-semibold">辅助创作</span>
                  <span className="badge ml-auto">创作副驾</span>
                </div>
                <div className="flex flex-wrap gap-1">
                  {AI_ACTIONS.slice(1, 4).map((action) => (
                    <button key={action.id} type="button" className="badge" style={{cursor: 'pointer'}} onClick={() => { applyAction(action); setShowPrompt(true); }}>{action.label}</button>
                  ))}
                  <button type="button" className="badge" style={{cursor: 'pointer'}} onClick={() => setShowPrompt((value) => !value)}>{showPrompt ? '收起' : '创作说明'}</button>
                </div>
                {showPrompt ? (
                  <>
                    <textarea
                      className="mt-2 w-full rounded-md border p-2 text-[11px] leading-5"
                      style={{...inputStyle(), minHeight: 92}}
                      ref={promptRef}
                      value={prompt}
                      placeholder="例如：把第 3 段改成从观察者视角解释……"
                      onChange={(event) => setPrompt(event.target.value)}
                    />
                    <div className="mt-2 flex gap-1">
                      <button type="button" className="btn flex-1" onClick={() => void copyPrompt()}><Copy size={12} />复制说明</button>
                      <button type="button" className="btn" onClick={() => void continueInCopilot()}><Sparkles size={12} />在副驾继续</button>
                    </div>
                  </>
                ) : null}
                <div className="mt-2 text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>把修改要求写清楚，副驾会带入当前创作稿、阶段与选区。</div>
              </div>
            </div>
          </aside> : null}

          <main className="studio-canvas" style={{gridColumn: '2'}}>
            {detail && !showCreate && <div className="creative-ai-command-shell">
              <AiCreationBar
                mode={isCodeCreative ? 'code_animation' : 'drama'}
                placeholder={isCodeCreative ? '例如：用五座城市的夜间活跃度做一条 10 秒科技感 3D 数据动画' : undefined}
                targetLabel={detail ? `${detail.title} · ${TABS.find((tab) => tab.id === activeTab)?.label || activeTab}${crossViewSelection ? ` · ${crossViewSelection.id}` : ''}` : '先选择一个创作稿'}
                busy={aiDraftBusy}
                plan={aiDraftPreviewOpen ? null : aiDraftPlan}
                applied={aiDraftApplied}
                error={aiDraftError}
                leadingControl={!isCodeCreative ? (
                  <button type="button" className="btn" onClick={openCreativeConversation} disabled={aiDraftBusy}>
                    对话改目标
                  </button>
                ) : null}
                onPlan={planCreativeDraft}
                onShowPreview={() => setAiDraftPreviewOpen(true)}
                onDiscard={discardCreativeDraft}
                onUndo={() => void undoCreativeDraft()}
              />
            </div>}
            <div className="studio-canvas-scroll" ref={studioCanvasScrollRef}>
            <div className={atelierFocusMode ? 'studio-canvas-focus w-full p-0' : 'mx-auto max-w-[980px] p-5'}>
            {showCreate ? (
              <div ref={createForm} className="creative-create-form mx-auto max-w-[760px]" tabIndex={-1} role="region" aria-label="填写新创作稿">
                <div className="mb-3 flex items-center gap-2">
                  <Lightbulb size={15} style={{color: 'var(--warn)'}} />
                  <div><div className="text-[15px] font-semibold">新建创作稿</div><div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>先写清楚要做什么，后续再逐步补充细节。</div></div>
                  <button type="button" className="icon-btn ml-auto" aria-label="取消新建创作稿" disabled={busy} onClick={() => void cancelCreateDraft()}><X size={14} /></button>
                </div>
                <section className="mb-5 rounded-xl border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}} aria-labelledby="creative-path-title">
                  <div className="flex items-start gap-3">
                    <div className="min-w-0 flex-1">
                      <div id="creative-path-title" className="text-[12px] font-semibold">先选创作路径</div>
                      <div className="mt-1 text-[12px] leading-5" style={{color: 'var(--fg-muted)'}}>选择路径会预填风格和制作要求，创建前可以调整。</div>
                    </div>
                    <span className="badge shrink-0">5 条路径</span>
                  </div>
                  <div className="mt-3 grid gap-2 sm:grid-cols-2">
                    {CREATIVE_PATH_PRESETS.map((preset) => {
                      const active = newBrief.creative_path === preset.id;
                      const Icon = CREATIVE_PATH_ICONS[preset.id];
                      return <button key={preset.id} type="button" className="min-h-[64px] rounded-lg border p-3 text-left transition" data-active={active} aria-pressed={active} style={{borderColor: active ? 'var(--accent-line)' : 'var(--line)', background: active ? 'var(--accent-soft)' : 'transparent'}} onClick={() => selectCreativePath(preset.id)} title={`${preset.label}：${preset.description}`}>
                        <span className="flex items-start gap-2.5">
                          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md" style={{background: active ? 'var(--accent)' : 'var(--panel)', color: active ? 'var(--accent-contrast)' : 'var(--accent)'}}><Icon size={13} /></span>
                          <span className="min-w-0 flex-1">
                            <span className="flex items-center gap-1.5 text-[12px] font-semibold"><span className="truncate">{preset.label}</span>{active ? <CheckCircle2 size={12} style={{color: 'var(--accent)', flexShrink: 0}} /> : null}</span>
                            <span className="mt-1 block text-[10.5px] leading-4" style={{color: 'var(--fg-dim)'}}>{preset.description}</span>
                          </span>
                        </span>
                      </button>;
                    })}
                  </div>
                  <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[10px]" style={{color: 'var(--fg-muted)'}}>
                    <span>推荐风格 · {humanizeStyle(selectedCreativePathPreset.stylePack)}</span>
                    <span>建议时长 · {selectedCreativePathPreset.durationSeconds} 秒</span>
                    <span>素材要求 · {selectedCreativePathPreset.requiredAssets.length} 类</span>
                  </div>
                </section>
                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="标题" value={newBrief.title} onChange={(value) => setNewBrief((prev) => ({...prev, title: value}))} placeholder={selectedCreativePathPreset.titlePlaceholder} />
                  <Field label="主题" value={newBrief.topic} onChange={(value) => setNewBrief((prev) => ({...prev, topic: value}))} placeholder={selectedCreativePathPreset.topicPlaceholder} />
                  <div className="md:col-span-2"><Field label="创作目标" value={newBrief.goal} onChange={(value) => setNewBrief((prev) => ({...prev, goal: value}))} textarea rows={3} placeholder="用反直觉问题解释……" /></div>
                  <Field label="受众" value={newBrief.audience} onChange={(value) => setNewBrief((prev) => ({...prev, audience: value}))} />
                  <Field label="平台" value={newBrief.platform} onChange={(value) => setNewBrief((prev) => ({...prev, platform: value}))} />
                  <Field label="时长（秒）" value={newBrief.duration_seconds} onChange={(value) => setNewBrief((prev) => ({...prev, duration_seconds: value}))} />
                  <Field label="语气" value={newBrief.tone} onChange={(value) => setNewBrief((prev) => ({...prev, tone: value}))} />
                  <div className="md:col-span-2"><Field label="约束（每行一条）" value={newBrief.constraints} onChange={(value) => setNewBrief((prev) => ({...prev, constraints: value}))} textarea rows={3} /></div>
                  <div className="md:col-span-2"><Field label="成功标准（每行一条）" value={newBrief.success_criteria} onChange={(value) => setNewBrief((prev) => ({...prev, success_criteria: value}))} textarea rows={3} /></div>
                  <Field label="风格" value={newBrief.style_pack} onChange={(value) => setNewBrief((prev) => ({...prev, style_pack: value}))} />
                  <Field label="风格版本" value={newBrief.style_version} onChange={(value) => setNewBrief((prev) => ({...prev, style_version: value}))} />
                </div>
                <div className="mt-4 flex items-center gap-2">
                  <button type="button" className="btn btn-primary" onClick={() => void createCreative()} disabled={busy}>{busy ? <Loader2 size={12} className="animate-spin" /> : <Plus size={12} />}创建创作稿</button>
                  <button type="button" className="btn" disabled={busy} onClick={() => void cancelCreateDraft()}>取消</button>
                </div>
              </div>
            ) : !detail || !editing ? (
              <div className="creative-start flex flex-col items-center justify-center gap-3 text-center">
                <Wand2 size={24} style={{color: 'var(--fg-dim)'}} />
                <h2 className="text-[16px] font-semibold">{loading ? '正在读取创作稿…' : items.length ? '选择创作稿' : '还没有创作稿'}</h2>
                <p style={{color:'var(--fg-muted)'}}>从选题和目标开始，逐步完善脚本与分镜。</p>
                <div className="flex flex-wrap justify-center gap-2">
                  {items.length > 0 && <button type="button" className="btn" onClick={() => railOpen ? focusFirstIn(railPanelRef.current) : toggleRailPanel()}>浏览创作稿</button>}
                  <button type="button" id="creative-start-new" className="btn btn-primary" onClick={openCreateDraft} disabled={busy || loading}><Plus size={14} />新建创作稿</button>
                </div>
              </div>
            ) : (
              <div id="creative-panel" role="tabpanel" aria-labelledby={`creative-tab-${activeTab}`} tabIndex={0}>
              <>
                <LocalDraftRecovery recovery={sectionRecovery} busy={busy || dirty} onRestore={(value) => {setEditing(value); setDirty(true); setNotice('已恢复本机草稿，保存本节后才会写入创作稿。');}} />
                <h1 className="sr-only">{detail.title} · {TAB_BY_ID[activeTab]?.label}</h1>
                <div className={atelierFocusMode ? 'hidden' : 'creative-navigation mb-4'}>
                  <div className="creative-phase-nav" role="group" aria-label="创作阶段">
                    {CREATIVE_PHASES.map((phase) => {
                      const PhaseIcon = phase.icon;
                      const phaseNode = flow.find((node) => node.id === phase.id);
                      const isActive = activePhase.id === phase.id;
                      return (
                        <button
                          key={phase.id}
                          type="button"
                          className="creative-phase-button"
                          data-active={isActive}
                          aria-pressed={isActive}
                          title={phase.description}
                          aria-description={phase.description}
                          onClick={() => void changeTab(isActive ? activeTab : (phaseNode?.tab ?? phase.tabs[0]))}
                        >
                          <span className="creative-phase-icon"><PhaseIcon size={14} /></span>
                          <span className="creative-phase-copy"><strong>{phase.label}</strong></span>
                          <span className="creative-phase-status" data-ready={phaseNode?.ready ? 'true' : 'false'}>{phaseNode?.ready ? '就绪' : '待完善'}</span>
                        </button>
                      );
                    })}
                  </div>
                  <div className="creative-subnav-row">
                    <div ref={creativeTabsRef} className="creative-tabs-shell min-w-0 flex-1">
                      <div className="segmented creative-tabs-scroll creative-subtabs" role="tablist" aria-label={`${activePhase.label}阶段`} aria-orientation="horizontal">
                        {activePhase.tabs.map((tabID) => {
                          const tab = TAB_BY_ID[tabID];
                          const Icon = tab.icon;
                          return <button key={tab.id} id={`creative-tab-${tab.id}`} type="button" role="tab" aria-selected={tab.id === activeTab} aria-controls="creative-panel" tabIndex={tab.id === activeTab ? 0 : -1} className="segmented-item flex items-center gap-1.5" data-active={tab.id === activeTab} onClick={() => void changeTab(tab.id)} onKeyDown={(event) => handleCreativeTabKeyDown(event, activePhase.tabs, tab.id)}><Icon size={11} />{tab.label}</button>;
                        })}
                      </div>
                    </div>
                    {activePhase.canvasEntry ? (
                      <button
                        type="button"
                        id="creative-tab-atelier"
                        aria-controls="creative-panel"
                        aria-label="打开创作画布"
                        className="btn creative-canvas-entry"
                        data-active={activeTab === 'atelier'}
                        aria-pressed={activeTab === 'atelier'}
                        onClick={() => void changeTab('atelier')}
                        title="打开无限画布进行创作"
                      >
                        <GitBranch size={12} />
                        <span>{activeTab === 'atelier' ? '正在画布' : '创作画布'}</span>
                      </button>
                    ) : null}
                <div className={atelierFocusMode ? 'hidden' : 'creative-context-line'} aria-label="当前创作上下文">
                  {detail.approval?.approved_revision ? <span>已确认 · 第 {detail.approval.approved_revision} 版</span> : null}
                  <button type="button" className="btn btn-ghost" onClick={() => {setInspectorTab('versions'); setInspectorOpen(true); if (window.matchMedia('(max-width: 1100px)').matches) setRailOpen(false); requestAnimationFrame(() => inspectorPanelRef.current?.focus());}}>检查与版本 · {blockerCount} 项待处理</button>
                </div>
                  </div>
                </div>

                {activeTab === 'series' ? (
                  <DramaSeriesPanel
                    workspace={workspace}
                    currentCreative={detail}
                    onOpenCreative={(creativeId) => { if (creativeId) void select(creativeId); }}
                    onCreativeChanged={(creative) => { absorbCreative(creative); setValidation(null); }}
                    onDirtyChange={setSeriesDirty}
                    onNotice={(message) => setNotice(message)}
                    onError={(message) => setError(message)}
                  />
                ) : null}

                {activeTab === 'directions' ? (
                  <div className="space-y-3">
                    <Card title={`创意方向 · ${draftDirections.length}`} icon={Lightbulb} actions={<button type="button" className="btn" onClick={() => addArrayItem('items', {id: `d${draftDirections.length + 1}`, title: '', audience_insight: '', single_minded_proposition: '', narrative_strategy: '', hook: '', status: 'proposed', selection_reason: ''})}><Plus size={11} />添加方向</button>}>
                      <div className="space-y-3">
                        {draftDirections.map((direction: any, index: number) => (
                          <div key={`${asText(direction.id)}-${index}`} className="rounded-lg border p-3" style={{borderColor: draftSelectedDirectionId === asText(direction.id) ? 'var(--accent-line)' : 'var(--line)', background: draftSelectedDirectionId === asText(direction.id) ? 'var(--accent-soft)' : 'transparent'}}>
                            <div className="mb-2 flex flex-wrap items-center gap-1.5">
                              <button type="button" className={`btn ${draftSelectedDirectionId === asText(direction.id) ? 'btn-primary' : ''}`} onClick={() => selectDirection(asText(direction.id))}>{draftSelectedDirectionId === asText(direction.id) ? '已选方向' : '选择此方向'}</button>
                              <span className="badge">{directionStatusLabel(asText(direction.status))}</span>
                              <button type="button" className="icon-btn ml-auto" onClick={() => removeArrayItem('items', index)}><Trash2 size={12} /></button>
                            </div>
                            <div className="grid gap-2 md:grid-cols-[120px_1fr]">
                              <Field label="方向编号" value={asText(direction.id)} onChange={(value) => patchArray('items', index, 'id', value)} />
                              <Field label="方向标题" value={asText(direction.title)} onChange={(value) => patchArray('items', index, 'title', value)} />
                            </div>
                            <div className="mt-2 grid gap-2 md:grid-cols-2">
                              <Field label="受众洞察" value={asText(direction.audience_insight)} onChange={(value) => patchArray('items', index, 'audience_insight', value)} textarea rows={2} />
                              <Field label="核心主张" value={asText(direction.single_minded_proposition)} onChange={(value) => patchArray('items', index, 'single_minded_proposition', value)} textarea rows={2} />
                              <Field label="讲述方式" value={asText(direction.narrative_strategy)} onChange={(value) => patchArray('items', index, 'narrative_strategy', value)} />
                              <Field label="开场钩子" value={asText(direction.hook)} onChange={(value) => patchArray('items', index, 'hook', value)} />
                              <Field label="差异化理由" value={asText(direction.differentiator)} onChange={(value) => patchArray('items', index, 'differentiator', value)} textarea rows={2} />
                              <Field label="风险" value={joinLines(direction.risks)} onChange={(value) => patchArray('items', index, 'risks', splitLines(value))} textarea rows={2} />
                            </div>
                          </div>
                        ))}
                        {!draftDirections.length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有创意方向。至少建立两个方向，再选一个进入创作处理。</div> : null}
                      </div>
                    </Card>
                    <Card title="方向选择" icon={GitBranch}>
                      <Field label="为什么选这个方向" value={activeTab === 'directions' ? asText(editing?.selection_reason) : ''} onChange={(value) => patch('selection_reason', value)} textarea rows={3} placeholder="写下放弃其他方向的真实理由，避免只按风格差异选择。" />
                    </Card>
                  </div>
                ) : null}
                {activeTab === 'brief' ? (
                  <div className="grid gap-3 md:grid-cols-2">
                    {detail?.copy ? <div className="md:col-span-2"><CreativeCopyEditor key={`${detail.id}:${detail.revision}`} workspace={workspace} creative={detail} onSaved={setDetail} /></div> : null}
                    <Field label="标题" value={asText(editing.title)} onChange={(value) => patch('title', value)} />
                    <Field label="主题" value={asText(editing.topic)} onChange={(value) => patch('topic', value)} />
                    <div className="md:col-span-2"><Field label="创作目标" value={asText(editing.goal)} onChange={(value) => patch('goal', value)} textarea rows={3} /></div>
                    <Field label="受众" value={asText(editing.audience)} onChange={(value) => patch('audience', value)} />
                    <Field label="平台" value={asText(editing.platform)} onChange={(value) => patch('platform', value)} />
                    <Field label="时长（秒）" value={asText(editing.duration_seconds)} onChange={(value) => patch('duration_seconds', Number(value) || 0)} />
                    <Field label="语气" value={asText(editing.tone)} onChange={(value) => patch('tone', value)} />
                    <div className="md:col-span-2"><Field label="约束（每行一条）" value={joinLines(editing.constraints)} onChange={(value) => patch('constraints', splitLines(value))} textarea rows={3} /></div>
                    <div className="md:col-span-2"><Field label="成功标准（每行一条）" value={joinLines(editing.success_criteria)} onChange={(value) => patch('success_criteria', splitLines(value))} textarea rows={3} /></div>
                    <div className="md:col-span-2"><Field label="来源说明" value={asText(editing.source)} onChange={(value) => patch('source', value)} placeholder="来源名称 / 待补 URL" /></div>
                  </div>
                ) : null}

                {activeTab === 'story' ? (
                  <div className="space-y-3">
                    <Card title="故事脊柱" icon={Target} actions={<span className={storySpineMissing ? 'badge' : 'badge badge-ok'} style={storySpineMissing ? {color: 'var(--warn)'} : undefined}>{storySpineMissing ? '待补 ' + storySpineMissing + ' 项' : '完整'}</span>}>
                      <div className="mb-2 text-[10.5px] leading-4" style={{color: 'var(--fg-dim)'}}>先让故事一句话就能成立，再进入场次和台词。这里不是简介，而是整条剧情的主干。</div>
                      <div className="grid gap-3 md:grid-cols-2">
                        <div className="md:col-span-2"><Field label="一句话故事" value={asText(editing.logline)} onChange={(value) => patch('logline', value)} placeholder="谁想要什么，遇到什么阻力，代价是什么" /></div>
                        <Field label="主角目标" value={asText(editing.protagonist_goal)} onChange={(value) => patch('protagonist_goal', value)} placeholder="主角主动想得到或改变什么" />
                        <Field label="核心阻力" value={asText(editing.core_conflict)} onChange={(value) => patch('core_conflict', value)} placeholder="谁或什么在阻止主角" />
                        <Field label="失败代价" value={asText(editing.stakes)} onChange={(value) => patch('stakes', value)} placeholder="失败会失去什么" />
                        <Field label="中段转折" value={asText(editing.midpoint_turn)} onChange={(value) => patch('midpoint_turn', value)} placeholder="什么新信息改变了方向" />
                        <Field label="高潮选择" value={asText(editing.climax_choice)} onChange={(value) => patch('climax_choice', value)} placeholder="主角必须做出的关键选择" />
                        <Field label="结局变化" value={asText(editing.resolution)} onChange={(value) => patch('resolution', value)} placeholder="世界或人物发生了什么变化" />
                        <div className="md:col-span-2"><Field label="下集钩子" value={asText(editing.next_hook)} onChange={(value) => patch('next_hook', value)} placeholder="单集结尾留下什么未解问题或行动" /></div>
                      </div>
                    </Card>
                    <Card title="故事设定" icon={BookOpen}>
                      <div className="grid gap-3 md:grid-cols-2">
                        <div className="md:col-span-2"><Field label="故事梗概" value={asText(editing.synopsis)} onChange={(value) => patch('synopsis', value)} textarea rows={4} /></div>
                        <Field label="主题" value={asText(editing.theme)} onChange={(value) => patch('theme', value)} />
                        <Field label="语气" value={asText(editing.tone)} onChange={(value) => patch('tone', value)} />
                        <div className="md:col-span-2"><Field label="世界规则（每行一条）" value={joinLines(editing.world_rules)} onChange={(value) => patch('world_rules', splitLines(value))} textarea rows={4} /></div>
                        <div className="md:col-span-2"><Field label="单集结构（每行一段）" value={joinLines(editing.episode_arc)} onChange={(value) => patch('episode_arc', splitLines(value))} textarea rows={4} /></div>
                      </div>
                    </Card>
                    <div className="rounded-lg border p-3 text-[10.5px] leading-5" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
                      单集先保证故事闭合；多集连续剧情在后续 Series / Episode 模型中加入集间钩子与角色弧线。
                    </div>
                  </div>
                ) : null}

                {activeTab === 'characters' ? (
                  <CharacterLibraryPanel
                    workspace={workspace}
                    currentCreative={detail}
                    onCreativeChange={(next) => absorbCreative(next)}
                    onNotice={(message) => setNotice(message)}
                    onError={(message) => setError(message)}
                  />
                ) : null}
                {activeTab === 'scenes' ? (
                  <Card title={`场景与对白 · ${asArray(editing.items).length}`} icon={MapPin} actions={<button type="button" className="btn" onClick={() => addArrayItem('items', {id: `scene${asArray(editing.items).length + 1}`, location: '', time_of_day: '', character_ids: [], objective: '', conflict: '', turn: '', result: '', value_shift: '', plotline: '', action: '', dialogue: [], mood: '', duration_seconds: 12, reference_assets: [], status: 'draft'})}><Plus size={11} />添加场景</button>}>
                    {asArray(editing.items).length ? <div className="space-y-3">{asArray(editing.items).map((scene: any, index: number) => (
                      <div key={index} className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                        <div className="mb-2 flex items-center gap-2"><span className="badge">{asText(scene.id) || `scene${index + 1}`}</span><span className="text-[11px] font-semibold">{asText(scene.location) || '未命名场景'}</span><span className="ml-auto text-[10px]" style={{color: 'var(--fg-dim)'}}>{asText(scene.duration_seconds) || '0'}s</span><button type="button" className="icon-btn" onClick={() => removeArrayItem('items', index)}><Trash2 size={12} /></button></div>
                        <div className="grid gap-2 md:grid-cols-4">
                          <Field label="场景编号" value={asText(scene.id)} onChange={(value) => patchArray('items', index, 'id', value)} />
                          <Field label="地点" value={asText(scene.location)} onChange={(value) => patchArray('items', index, 'location', value)} />
                          <Field label="时间" value={asText(scene.time_of_day)} onChange={(value) => patchArray('items', index, 'time_of_day', value)} />
                          <Field label="时长（秒）" value={asText(scene.duration_seconds)} onChange={(value) => patchArray('items', index, 'duration_seconds', Number(value) || 0)} />
                          <div className="md:col-span-2"><Field label="出场角色（逗号分隔）" value={asArray(scene.character_ids).join(', ')} onChange={(value) => patchArray('items', index, 'character_ids', value.split(',').map((item) => item.trim()).filter(Boolean))} /></div>
                          <div className="md:col-span-2"><Field label="参考素材（逗号分隔）" value={asArray(scene.reference_assets).join(', ')} onChange={(value) => patchArray('items', index, 'reference_assets', value.split(',').map((item) => item.trim()).filter(Boolean))} /></div>
                          <div className="md:col-span-2"><Field label="本场目标" value={asText(scene.objective)} onChange={(value) => patchArray('items', index, 'objective', value)} placeholder="这场戏里，谁想得到什么" /></div>
                          <div className="md:col-span-2"><Field label="冲突" value={asText(scene.conflict)} onChange={(value) => patchArray('items', index, 'conflict', value)} placeholder="谁或什么在阻止，冲突如何升级" /></div>
                          <div className="md:col-span-2"><Field label="转折" value={asText(scene.turn)} onChange={(value) => patchArray('items', index, 'turn', value)} placeholder="本场发生什么新信息或意外" /></div>
                          <div className="md:col-span-2"><Field label="结果" value={asText(scene.result)} onChange={(value) => patchArray('items', index, 'result', value)} placeholder="这场结束时局势发生了什么变化" /></div>
                          <Field label="处境变化" value={asText(scene.value_shift)} onChange={(value) => patchArray('items', index, 'value_shift', value)} placeholder="怀疑 → 主动调查" />
                          <Field label="情节线" value={asText(scene.plotline)} onChange={(value) => patchArray('items', index, 'plotline', value)} placeholder="A 主线 / B 感情线" />
                          <div className="md:col-span-2"><Field label="动作" value={asText(scene.action)} onChange={(value) => patchArray('items', index, 'action', value)} textarea rows={2} /></div>
                          <Field label="情绪" value={asText(scene.mood)} onChange={(value) => patchArray('items', index, 'mood', value)} />
                          <Field label="状态" value={asText(scene.status)} onChange={(value) => patchArray('items', index, 'status', value)} />
                        </div>
                        <div className="mt-3 rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                          <div className="mb-2 flex items-center gap-2 text-[10.5px] font-semibold"><MessageSquare size={11} />对白 · {asArray(scene.dialogue).length}<button type="button" className="btn ml-auto h-6" onClick={() => addNestedItem('items', index, 'dialogue', {character_id: asArray(scene.character_ids)[0] || '', text: '', emotion: '', duration_seconds: 3})}><Plus size={10} />添加对白</button></div>
                          <div className="space-y-2">{asArray(scene.dialogue).map((line: any, dialogueIndex: number) => (
                            <div key={dialogueIndex} className="grid gap-2 md:grid-cols-[120px_1fr_100px_80px_28px] md:items-end">
                              <Field label="角色" value={asText(line.character_id)} onChange={(value) => patchNestedArray('items', index, 'dialogue', dialogueIndex, 'character_id', value)} />
                              <Field label="台词" value={asText(line.text)} onChange={(value) => patchNestedArray('items', index, 'dialogue', dialogueIndex, 'text', value)} />
                              <Field label="情绪" value={asText(line.emotion)} onChange={(value) => patchNestedArray('items', index, 'dialogue', dialogueIndex, 'emotion', value)} />
                              <Field label="秒" value={asText(line.duration_seconds)} onChange={(value) => patchNestedArray('items', index, 'dialogue', dialogueIndex, 'duration_seconds', Number(value) || 0)} />
                              <button type="button" className="icon-btn mb-[1px]" onClick={() => removeNestedItem('items', index, 'dialogue', dialogueIndex)}><Trash2 size={12} /></button>
                            </div>
                          ))}</div>
                        </div>
                      </div>
                    ))}</div> : <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有场景。先把脚本拆成 5–6 个可生成场景。</div>}
                  </Card>
                ) : null}

                {activeTab === 'research' ? (
                  <div className="space-y-3">
                    <div className="grid gap-3 md:grid-cols-2">
                      <label className="block min-w-0"><span className="field-label">资料要求</span><select className="field-input" value={asText(editing.mode) || 'required'} onChange={(event) => patch('mode', event.target.value)}><option value="required">发布前必须核对</option><option value="optional">可选补充</option></select></label>
                      <div className="text-[11px] leading-5" style={{color: 'var(--fg-dim)'}}>事实、机制解释和常见误解分开写；每条事实尽量附上来源。</div>
                    </div>
                    <Card title={`事实 · ${asArray(editing.claims).length}`} icon={FlaskConical} actions={<button type="button" className="btn" onClick={() => addArrayItem('claims', {id: `c${asArray(editing.claims).length + 1}`, text: '', confidence: 'medium', evidence_refs: []})}><Plus size={11} />添加</button>}>
                      <div className="space-y-2">
                        {asArray(editing.claims).map((claim: any, index: number) => (
                          <div key={index} className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                            <div className="mb-1 flex items-center gap-2"><span className="badge">{asText(claim.id) || `c${index + 1}`}</span><button type="button" className="icon-btn ml-auto" onClick={() => removeArrayItem('claims', index)}><Trash2 size={12} /></button></div>
                            <textarea className="w-full rounded-md border p-2 text-[11.5px] leading-5" style={{...inputStyle(), minHeight: 52}} value={asText(claim.text)} onChange={(event) => patchArray('claims', index, 'text', event.target.value)} />
                            <div className="mt-2 grid gap-2 md:grid-cols-2">
                              <label className="block min-w-0"><span className="field-label">可信程度</span><select className="field-input" value={asText(claim.confidence) || 'medium'} onChange={(event) => patchArray('claims', index, 'confidence', event.target.value)}><option value="high">高</option><option value="medium">中</option><option value="low">低</option></select></label>
                              <Field label="关联来源（逗号分隔）" value={asArray(claim.evidence_refs).join(', ')} onChange={(value) => patchArray('claims', index, 'evidence_refs', value.split(',').map((item) => item.trim()).filter(Boolean))} />
                            </div>
                          </div>
                        ))}
                        {!asArray(editing.claims).length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有事实记录。可补充资料或手动添加。</div> : null}
                      </div>
                    </Card>
                    <Card title={`来源 · ${asArray(editing.sources).length}`} icon={Link2} actions={<button type="button" className="btn" onClick={() => addArrayItem('sources', {id: `s${asArray(editing.sources).length + 1}`, publisher: '', title: '', url: ''})}><Plus size={11} />添加</button>}>
                      <div className="space-y-2">
                        {asArray(editing.sources).map((source: any, index: number) => (
                          <div key={index} className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                            <div className="mb-1 flex items-center gap-2"><span className="badge">{asText(source.id) || `s${index + 1}`}</span><button type="button" className="icon-btn ml-auto" onClick={() => removeArrayItem('sources', index)}><Trash2 size={12} /></button></div>
                            <div className="grid gap-2 md:grid-cols-2">
                              <Field label="发布方" value={asText(source.publisher)} onChange={(value) => patchArray('sources', index, 'publisher', value)} />
                              <Field label="标题" value={asText(source.title)} onChange={(value) => patchArray('sources', index, 'title', value)} />
                            </div>
                            <div className="mt-2"><Field label="URL" value={asText(source.url)} onChange={(value) => patchArray('sources', index, 'url', value)} placeholder="https://..." /></div>
                          </div>
                        ))}
                        {!asArray(editing.sources).length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>来源为空，发布前必须补齐。</div> : null}
                      </div>
                    </Card>
                    <Card title="待核实 / 发布前复核" icon={AlertTriangle}>
                      <Field label="每行一条" value={joinLines(editing.uncertainties)} onChange={(value) => patch('uncertainties', splitLines(value))} textarea rows={3} />
                    </Card>
                  </div>
                ) : null}

                {activeTab === 'review' ? (
                  <div className="space-y-3">
                    <Card title="内容检查" icon={ShieldCheck} actions={<button type="button" className="btn" data-testid="creative-review-run" onClick={() => void runCreativeReview()} disabled={busy || creativeReviewBusy || dirty}>{creativeReviewBusy ? <Loader2 size={11} className="animate-spin" /> : <Wand2 size={11} />}运行创意审查</button>}>
                      <div className="grid gap-2 md:grid-cols-[180px_1fr]">
                        <label className="text-[11px]" style={{color: 'var(--fg-muted)'}}>检查状态
                          <select className="mt-1 w-full rounded-md border px-2 py-1.5 text-[12px] outline-none" style={inputStyle()} value={asText(draftScriptReview.status) || 'draft'} onChange={(event) => patch('script_review', {...draftScriptReview, status: event.target.value})}>
                            <option value="draft">待检查</option>
                            <option value="changes_requested">需要修改</option>
                            <option value="passed">已通过</option>
                          </select>
                        </label>
                        <div className="grid grid-cols-3 gap-2 text-center">
                          <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-lg font-semibold" style={{color: 'var(--err)'}}>{asArray(draftScriptReview.blockers).length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>必须修改</div></div>
                          <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-lg font-semibold" style={{color: 'var(--warn)'}}>{asArray(draftScriptReview.risks).length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>风险</div></div>
                          <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-lg font-semibold" style={{color: 'var(--ok)'}}>{asArray(draftScriptReview.opportunities).length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>优化建议</div></div>
                        </div>
                      </div>
                      {draftScriptReview.overall_score != null ? (
                        <div className="mt-2 rounded-md border p-2.5" data-creative-review-summary style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                          <div className="flex flex-wrap items-center gap-2 text-[10.5px]">
                            <span className="font-medium">创意审查 {asText(draftScriptReview.overall_score)}/100</span>
                            <span style={{color: 'var(--fg-dim)'}}>{asText(draftScriptReview.summary)}</span>
                          </div>
                          <div className="mt-1.5 grid grid-cols-2 gap-1.5 text-[10px] sm:grid-cols-3">
                            {[
                              ['钩子', draftScriptReview.scores?.hook],
                              ['目标与代价', draftScriptReview.scores?.goal_stakes],
                              ['场景推进', draftScriptReview.scores?.scene_progression],
                              ['情绪推进', draftScriptReview.scores?.emotional_progression],
                              ['方向取舍', draftScriptReview.scores?.direction],
                              ['Treatment', draftScriptReview.scores?.treatment],
                            ].map(([label, value]) => <div key={String(label)} className="flex items-center justify-between gap-2 rounded px-1.5 py-1" style={{background: 'rgba(255,255,255,.025)', color: 'var(--fg-dim)'}}><span>{label}</span><span className="font-mono" style={{color: Number(value) >= 70 ? 'var(--ok)' : Number(value) >= 40 ? 'var(--warn)' : 'var(--err)'}}>{value == null ? '—' : `${value}`}</span></div>)}
                          </div>
                        </div>
                      ) : null}
                      <div className="mt-2 text-[10.5px] leading-4" style={{color: 'var(--fg-dim)'}}>发布前需要确认检查状态并处理完必须修改项。事实、版权和品牌问题不能靠审美评分绕过。</div>
                      <div className="creative-review-scope"><strong>检查范围：当前创作稿第 {detail.revision} 版</strong><p>剧情与画面检查不等同于成片通过。虚构台词无需逐段绑定事实；涉及真实人物、数据、品牌或引用时仍需核对依据与权利。</p></div>
                      <details className="creative-support"><summary>事实与引用依据 · 按内容适用范围核对</summary>
                      <div className="mt-3 rounded-md border p-2.5" data-review-evidence style={{borderColor: reviewEvidenceIssueCount ? 'rgba(240,190,90,.35)' : 'rgba(70,180,130,.3)', background: reviewEvidenceIssueCount ? 'rgba(240,190,90,.035)' : 'rgba(70,180,130,.035)'}}>
                        <div className="flex flex-wrap items-start gap-x-4 gap-y-2">
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2 text-[11px] font-medium">
                              <BookOpen size={12} style={{color: reviewEvidenceIssueCount ? 'var(--warn)' : 'var(--ok)'}} />
                              <span>依据覆盖</span>
                              <span style={{color: reviewEvidenceIssueCount ? 'var(--warn)' : 'var(--ok)'}}>{!factCoverageView.applicable ? '原创剧情无需逐段事实核对' : reviewEvidenceIssueCount ? '需要补全' : '已齐备'}</span>
                            </div>
                            <div className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-[10.5px]" style={{color: 'var(--fg-muted)'}}>
                              <span>{factCoverageView.applicable ? '需核对段落' : '已引用段落'} <b style={{color: factCoverageView.unlinkedBeats || factCoverageView.missingClaimRefs ? 'var(--warn)' : 'var(--ok)'}}>{factCoverageView.linkedBeats}/{factCoverageView.requiredRows.length}</b> 段</span>
                              <span>来源 <b>{draftSources.length}</b> 个</span>
                              {sourceCoverageView.reusedUrls.length ? <span style={{color: 'var(--warn)'}}>{sourceCoverageView.reusedUrls.length} 个重复链接</span> : null}
                              {sourceCoverageView.orphanSourceIds.length ? <span style={{color: 'var(--warn)'}}>{sourceCoverageView.orphanSourceIds.length} 个未引用</span> : null}
                            </div>
                          </div>
                          <button type="button" className="btn h-8 shrink-0" data-open-source-review onClick={openReviewEvidence}><Link2 size={11} />逐段核对依据<ArrowRight size={11} /></button>
                        </div>
                        {factCoverageView.unlinkedBeats ? <div className="mt-2 text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>还有 {factCoverageView.unlinkedBeats} 段脚本没有关联事实。打开来源检查后，可逐段勾选并保存，不需要改动正文。</div> : null}
                      </div>
                      </details>
                    </Card>
                    <Card title={`修改意见 · ${draftCreativeFeedback.length}`} icon={MessageSquare} actions={<button type="button" className="btn" onClick={() => addArrayItem('creative_feedback', {id: `cf${draftCreativeFeedback.length + 1}`, target_type: 'script', target_id: '', finding: '', severity: 'risk', status: 'open', resolution: ''})}><Plus size={11} />添加反馈</button>}>
                      <div className="space-y-2">
                        {draftCreativeFeedback.map((feedback: any, index: number) => (
                          <div key={`${asText(feedback.id)}-${index}`} className="rounded-md border p-2" style={{borderColor: asText(feedback.status) === 'open' && asText(feedback.severity) === 'blocker' ? 'rgba(255,107,107,.55)' : 'var(--line)'}}>
                            <div className="mb-2 flex flex-wrap items-center gap-1.5"><span className="badge">修改意见 {index + 1}</span><span className="badge">{feedbackSeverityLabel(asText(feedback.severity))}</span><span className="badge">{feedbackStatusLabel(asText(feedback.status))}</span>{asText(feedback.source) === 'script_diagnostic' ? <button type="button" className="btn h-6" data-locate-script-review onClick={() => void openReviewIssueTarget(feedback)}><MapPin size={10} />定位到段落</button> : null}<button type="button" className="icon-btn ml-auto" onClick={() => removeArrayItem('creative_feedback', index)}><Trash2 size={12} /></button></div>
                            <div className="grid gap-2 md:grid-cols-3">
                              <label className="block min-w-0"><span className="field-label">涉及内容</span><select className="field-input" value={asText(feedback.target_type) || 'script'} onChange={(event) => patchArray('creative_feedback', index, 'target_type', event.target.value)}><option value="script">脚本</option><option value="storyboard">分镜</option><option value="character">角色</option><option value="scene">场景</option></select></label>
                              <Field label="对应条目" value={asText(feedback.target_id)} onChange={(value) => patchArray('creative_feedback', index, 'target_id', value)} />
                              <label className="block min-w-0"><span className="field-label">类型</span><select className="field-input" value={asText(feedback.severity) || 'risk'} onChange={(event) => patchArray('creative_feedback', index, 'severity', event.target.value)}><option value="blocker">必须修改</option><option value="risk">风险</option><option value="opportunity">优化建议</option></select></label>
                            </div>
                            <div className="mt-2"><Field label="问题" value={asText(feedback.finding)} onChange={(value) => patchArray('creative_feedback', index, 'finding', value)} textarea rows={2} /></div>
                            <div className="mt-2 grid gap-2 md:grid-cols-[140px_1fr]">
                              <label className="block min-w-0"><span className="field-label">状态</span><select className="field-input" value={asText(feedback.status) || 'open'} onChange={(event) => patchArray('creative_feedback', index, 'status', event.target.value)}><option value="open">待处理</option><option value="resolved">已处理</option><option value="accepted_risk">已接受风险</option></select></label>
                              <Field label="处理结果" value={asText(feedback.resolution)} onChange={(value) => patchArray('creative_feedback', index, 'resolution', value)} />
                            </div>
                          </div>
                        ))}
                        {!draftCreativeFeedback.length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有修改意见。区分必须修改、风险和优化建议，不要只写一句“再改改”。</div> : null}
                      </div>
                    </Card>
                  </div>
                ) : null}

                {activeTab === 'reference' ? (
                  <div className="space-y-3">
                    <div className="creative-optional-reference"><div><strong>参考视频（可选）</strong><p>已有视觉方向可直接进入分镜；需要借鉴节奏或画面风格时再添加参考。</p></div><button type="button" className="btn" onClick={() => void changeTab('storyboard')}>跳过参考，进入分镜</button></div>
                    <Card title="参考视频" icon={Search}>
                      <div className="grid gap-2 md:grid-cols-2">
                        <Field label="参考视频路径" value={referenceVideoPath} onChange={(value) => {
                          setReferenceVideoPath(value);
                          sourceManifestLoadSequenceRef.current += 1;
                          setSourceManifestBusy(false);
                          setSourceManifest(null);
                          setSourceManifestRef('');
                          setStyleTransferDeclaration(emptyStyleTransferDeclaration());
                          clearStyleTransferResults();
                        }} placeholder="工作区内 MP4/WebM 路径" />
                        <Field label="待检查视频路径" value={targetVideoPath} onChange={(value) => { setTargetVideoPath(value); clearStyleAuditResult(); }} placeholder="工作区内待检查的成片或样片" />
                      </div>
                      <div className="mt-2 grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto]">
                        <Field label="参考视频来源记录" value={sourceManifestRef} onChange={(value) => {
                          const changed = value.trim() !== sourceManifestRef.trim();
                          setSourceManifestRef(value);
                          sourceManifestLoadSequenceRef.current += 1;
                          setSourceManifestBusy(false);
                          if (changed && sourceManifest) {
                            setSourceManifest(null);
                            setReferenceVideoPath('');
                            setTargetVideoPath('');
                            setStyleTransferDeclaration(emptyStyleTransferDeclaration());
                            clearStyleTransferResults();
                          }
                          setStyleLinkResult(null);
                        }} placeholder="src-... 或工作区内 JSON 路径" />
                        <button type="button" className="btn self-end" onClick={() => void loadSourceManifest()} disabled={sourceManifestBusy || !sourceManifestRef.trim()}>{sourceManifestBusy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}读取来源记录</button>
                      </div>
                      {sourceManifest ? (() => {
                        const manifest = asRecord(sourceManifest.manifest);
                        const rights = asRecord(manifest.rights);
                        const permissions = asRecord(rights.permissions);
                        const transfer = asRecord(sourceManifest.style_transfer);
                        const profileProjection = asRecord(transfer.profile);
                        const auditProjection = asRecord(transfer.audit);
                        return <div className="mt-2 rounded border p-2 text-[10.5px] leading-4" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1"><strong>{asText(manifest.path) || asText(sourceManifest.source_manifest_ref)}</strong><span style={{color: sourceManifest.integrity?.state === 'verified' ? 'var(--ok)' : 'var(--warn)'}}>文件：{asText(sourceManifest.integrity?.state_label) || '待核验'}</span><span>许可：{asText(rights.status) || 'unknown'} · 商用{rights.commercial_use === true ? '允许' : rights.commercial_use === false ? '禁止' : '待确认'}</span></div>
                          <div className="mt-1 break-all" style={{color: 'var(--fg-dim)'}}>记录版本 SHA-256 · {asText(sourceManifest.manifest_sha256)}</div>
                          <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1" style={{color: 'var(--fg-dim)'}}>用途权限 · 草稿 {asText(permissions.project_draft_use) || 'unknown'} · 跨项目 {asText(permissions.cross_project_reuse) || 'unknown'} · 公开成片 {asText(permissions.public_output) || 'unknown'} · 资产再分发 {asText(permissions.asset_redistribution) || 'unknown'}</div>
                          {asArray(sourceManifest.validation_issues).length ? <div className="mt-2 space-y-1" data-source-manifest-issues>
                            <div className="grid grid-cols-[minmax(0,.8fr)_minmax(0,1.4fr)_minmax(0,1.6fr)] gap-2 text-[9px] font-semibold uppercase tracking-wide" style={{color: 'var(--fg-dim)'}}><span>字段</span><span>问题</span><span>下一步</span></div>
                            {asArray(sourceManifest.validation_issues).map((issue: any, index: number) => <div key={`${asText(issue.code)}-${index}`} className="grid grid-cols-[minmax(0,.8fr)_minmax(0,1.4fr)_minmax(0,1.6fr)] gap-2 rounded border px-2 py-1.5" data-source-manifest-issue={asText(issue.code)} style={{borderColor: 'rgba(230,189,62,.28)', background: 'rgba(155,111,48,.05)', color: 'var(--warn)'}}><span className="break-all font-mono text-[9px]">{asText(issue.path) || '来源记录'}</span><span>{asText(issue.message)}</span><span style={{color: 'var(--fg-muted)'}}>{asText(issue.remediation) || '补齐后重新读取来源记录。'}</span></div>)}
                          </div> : null}
                          {asText(transfer.style_profile_id) ? <div className="mt-1" style={{color: 'var(--accent)'}}>已关联画像 {asText(transfer.style_profile_id)} · 检查 {asText(transfer.style_audit_id)} · {asText(profileProjection.source_hash_match_label) || '来源待核对'} · {asText(auditProjection.state_label) || '报告待核对'}</div> : <div className="mt-1" style={{color: 'var(--fg-dim)'}}>尚未关联风格画像和检查报告</div>}
                          <div className="mt-1" style={{color: 'var(--fg-dim)'}}>此处记录本次用途声明，不会修改来源许可或四项发布权限。</div>
                        </div>;
                      })() : null}
                      <div className="mt-2 grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
                        <SelectField label="计划商用" value={booleanChoice(styleTransferDeclaration.commercialUse)} onChange={(value) => updateStyleTransferDeclaration({commercialUse: parseBooleanChoice(value)})} options={[{value: '', label: '请选择'}, {value: 'true', label: '是'}, {value: 'false', label: '否'}]} />
                        <SelectField label="参考视频使用权" value={booleanChoice(styleTransferDeclaration.referenceRightsConfirmed)} onChange={(value) => updateStyleTransferDeclaration({referenceRightsConfirmed: parseBooleanChoice(value)})} options={[{value: '', label: '请选择'}, {value: 'true', label: '已确认'}, {value: 'false', label: '未确认'}]} />
                        <SelectField label="含品牌标识" value={booleanChoice(styleTransferDeclaration.hasBrandAssets)} onChange={(value) => updateStyleTransferDeclaration({hasBrandAssets: parseBooleanChoice(value)})} options={[{value: '', label: '请选择'}, {value: 'true', label: '存在'}, {value: 'false', label: '未发现'}]} />
                        <SelectField label="含可识别人物" value={booleanChoice(styleTransferDeclaration.hasPeople)} onChange={(value) => updateStyleTransferDeclaration({hasPeople: parseBooleanChoice(value)})} options={[{value: '', label: '请选择'}, {value: 'true', label: '存在'}, {value: 'false', label: '未发现'}]} />
                        <SelectField label="含第三方音乐" value={booleanChoice(styleTransferDeclaration.hasThirdPartyMusic)} onChange={(value) => updateStyleTransferDeclaration({hasThirdPartyMusic: parseBooleanChoice(value)})} options={[{value: '', label: '请选择'}, {value: 'true', label: '存在'}, {value: 'false', label: '未发现'}]} />
                        <label className="flex items-center gap-2 text-[10.5px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={styleTransferDeclaration.riskItemsReviewed} onChange={(event) => updateStyleTransferDeclaration({riskItemsReviewed: event.target.checked})} />已逐项核对品牌、人物和音乐风险</label>
                      </div>
                      <div className="mt-1 text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>“未发现”是本次人工检查结果；未选择的信息不会按“没有”处理。风格分析不等同于版权、肖像或商标授权。</div>
                      <div className="mt-2 flex flex-wrap gap-2">
                        <button type="button" className="btn btn-primary" onClick={() => void analyzeReference()} disabled={referenceBusy || !referenceVideoPath.trim()}>{referenceBusy ? <Loader2 size={12} className="animate-spin" /> : <Wand2 size={12} />}分析参考视频</button>
                        <button type="button" className="btn" onClick={() => void runStyleAudit()} disabled={referenceBusy || !referenceProfilePath || !targetVideoPath.trim() || !styleTransferDeclarationComplete}>{referenceBusy ? <Loader2 size={12} className="animate-spin" /> : <ShieldCheck size={12} />}检查风格一致性</button>
                        <button type="button" className="btn" onClick={() => void saveStyleTransferLink()} disabled={styleLinkBusy || sourceManifestBusy || !sourceManifest || !referenceProfile?.id || !styleAudit?.id || !styleTransferDeclarationComplete || sourceManifest.integrity?.state !== 'verified'}>{styleLinkBusy ? <Loader2 size={12} className="animate-spin" /> : <Link2 size={12} />}关联到来源记录</button>
                        {referenceProfilePath ? <details className="self-center text-[10px]" style={{color: 'var(--fg-dim)'}}><summary className="cursor-pointer">诊断详情</summary><span className="break-all">{referenceProfilePath}</span></details> : null}
                      </div>
                      {styleLinkResult ? <div className="mt-2 text-[10.5px] leading-4" style={{color: styleLinkResult.state === 'updated' ? 'var(--ok)' : styleLinkResult.state === 'conflict' ? 'var(--warn)' : 'var(--err)'}}>{asText(styleLinkResult.message) || (styleLinkResult.state === 'updated' ? '已保存来源关联' : asArray(styleLinkResult.blockers).map((item: any) => asText(item.message)).join('；') || '来源关联未完成')}</div> : null}
                    </Card>
                    {referenceProfile ? (
                      <Card title="风格画像" icon={Sparkles}>
                        <div className="grid gap-2 text-[11px] md:grid-cols-4">
                          <div className="kv"><dt>置信度</dt><dd>{Math.round(Number(referenceProfile.confidence || 0) * 100)}%</dd></div>
                          <div className="kv"><dt>剪辑点</dt><dd>{asText(referenceProfile.editing?.cut_count)}</dd></div>
                          <div className="kv"><dt>单镜头时长中位数</dt><dd>{asText(referenceProfile.editing?.median_shot_seconds)}s</dd></div>
                          <div className="kv"><dt>画幅</dt><dd>{asText(referenceProfile.source?.aspect_ratio)}</dd></div>
                        </div>
                        <div className="mt-2 flex flex-wrap gap-1.5">{asArray(referenceProfile.visual?.palette).map((color: any) => <span key={asText(color.hex)} className="inline-flex items-center gap-1 rounded border px-1.5 py-1 text-[10px]" style={{borderColor: 'var(--line)'}}><span className="inline-block h-3 w-3 rounded-sm" style={{background: asText(color.hex)}} />{asText(color.hex)}</span>)}</div>
                        <div className="mt-2 space-y-1">{asArray(referenceProfile.dimensions).slice(0, 6).map((dimension: any) => <div key={asText(dimension.dimension)} className="text-[10.5px] leading-4"><span style={{color: 'var(--accent)'}}>{styleDimensionLabel(asText(dimension.dimension))}</span><span style={{color: 'var(--fg-dim)'}}> · {Math.round(Number(dimension.confidence || 0) * 100)}% · {styleRuleText(asText(dimension.rule))}</span></div>)}</div>
                      </Card>
                    ) : null}
                    {styleAudit ? (() => {
                      const manualReviewView = styleManualReviewProjection(asText(styleAudit.decision), styleManualReview);
                      const reviewTone = manualReviewView.tone === 'ok' ? 'var(--ok)' : manualReviewView.tone === 'error' ? 'var(--err)' : manualReviewView.tone === 'warn' ? 'var(--warn)' : 'var(--fg-dim)';
                      return <Card title="风格检查" icon={ShieldCheck}>
                        <div className="grid grid-cols-3 gap-2 text-center">
                          <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-xl font-semibold">{Math.round(Number(styleAudit.style_fidelity?.score || 0) * 100)}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>风格相似度</div></div>
                          <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-xl font-semibold">{Math.round(Number(styleAudit.content_similarity?.score || 0) * 100)}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>内容重复度</div></div>
                          <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-xl font-semibold">{Math.round(Number(styleAudit.identity_risk?.score || 0) * 100)}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>品牌与人物风险</div></div>
                        </div>
                        <div className="mt-2 text-[11px]" style={{color: asText(styleAudit.decision) === 'approved' ? 'var(--ok)' : asText(styleAudit.decision) === 'blocked' ? 'var(--err)' : 'var(--warn)'}}>自动检查：{auditDecisionLabel(asText(styleAudit.decision))}</div>
                        <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>相似度只用于排查风险，不等同于原创性、授权或发布批准。</div>
                        {asArray(styleAudit.blockers).map((item: any, index: number) => <div key={index} className="mt-1 text-[10px] leading-4" style={{color: 'var(--err)'}}>必须修改 · {asText(item.message)}</div>)}
                        {asArray(styleAudit.warnings).map((item: any, index: number) => <div key={index} className="mt-1 text-[10px] leading-4" style={{color: 'var(--warn)'}}>风险提示 · {asText(item.message)}</div>)}
                        <div className="mt-3 rounded-md border p-2.5" data-style-manual-review style={{borderColor: reviewTone, background: 'var(--ink-950)'}}>
                          <div className="flex flex-wrap items-center gap-2"><strong className="text-[11px]">人工审片</strong><span className="rounded px-1.5 py-0.5 text-[10px]" style={{color: reviewTone, background: 'rgba(255,255,255,.035)'}}>{manualReviewView.label}</span>{styleManualReview?.reviewer ? <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>{styleManualReview.reviewer}{styleManualReview.reviewed_at ? ` · ${styleManualReview.reviewed_at}` : ''}</span> : null}</div>
                          <div className="mt-1 text-[10.5px] leading-4" style={{color: reviewTone}}>{manualReviewView.detail}</div>
                          {styleManualReview?.note && String(styleManualReview.action || '') !== 'returned' ? <div className="mt-2 rounded border px-2 py-1.5 text-[10.5px] leading-4" style={{borderColor: 'var(--line)', color: 'var(--fg-muted)'}}>审片备注 · {styleManualReview.note}</div> : null}
                          <div className="mt-2 grid gap-2 md:grid-cols-[minmax(0,.7fr)_minmax(0,1.3fr)]">
                            <Field label="审片人" value={styleManualReviewDraft.reviewer} onChange={(value) => setStyleManualReviewDraft((current) => ({...current, reviewer: value}))} placeholder="填写真实审片人" />
                            <Field label="审片备注" value={styleManualReviewDraft.note} onChange={(value) => setStyleManualReviewDraft((current) => ({...current, note: value}))} placeholder="记录判断依据；退回时必须说明要改什么" textarea rows={2} />
                          </div>
                          <div className="mt-2 grid gap-1.5 text-[10.5px]" style={{color: 'var(--fg-muted)'}}>
                            <label className="flex items-start gap-2"><input type="checkbox" checked={styleManualReviewDraft.watchedFullSample} onChange={(event) => setStyleManualReviewDraft((current) => ({...current, watchedFullSample: event.target.checked}))} />已完整播放并检查当前样片</label>
                            <label className="flex items-start gap-2"><input type="checkbox" checked={styleManualReviewDraft.originalityRiskConfirmed} onChange={(event) => setStyleManualReviewDraft((current) => ({...current, originalityRiskConfirmed: event.target.checked}))} />已人工判断原创性与内容相似风险</label>
                            <label className="flex items-start gap-2"><input type="checkbox" checked={styleManualReviewDraft.rightsBoundaryConfirmed} onChange={(event) => setStyleManualReviewDraft((current) => ({...current, rightsBoundaryConfirmed: event.target.checked}))} />已确认参考素材、人物、品牌与音乐授权边界</label>
                          </div>
                          <div className="mt-2 flex flex-wrap gap-1.5">
                            <button type="button" className="btn btn-primary" data-style-review-approve onClick={() => void saveStyleManualReview('approved')} disabled={styleManualReviewBusy || !manualReviewView.canApprove}>{styleManualReviewBusy ? <Loader2 size={12} className="animate-spin" /> : <CheckCircle2 size={12} />}确认人工通过</button>
                            <button type="button" className="btn" data-style-review-return onClick={() => void saveStyleManualReview('returned')} disabled={styleManualReviewBusy}>{styleManualReviewBusy ? <Loader2 size={12} className="animate-spin" /> : <AlertTriangle size={12} />}退回修改</button>
                            <button type="button" className="btn" data-style-review-pending onClick={() => void saveStyleManualReview('pending')} disabled={styleManualReviewBusy}>{styleManualReviewBusy ? <Loader2 size={12} className="animate-spin" /> : <History size={12} />}保存待复核</button>
                            <button type="button" className="btn" onClick={() => void loadStyleManualReview()} disabled={styleManualReviewBusy}><RefreshCw size={12} />刷新有效性</button>
                          </div>
                          {styleManualReviewNotice ? <div role="status" className="mt-2 text-[10.5px] leading-4" style={{color: styleManualReviewNotice.tone === 'ok' ? 'var(--ok)' : styleManualReviewNotice.tone === 'error' ? 'var(--err)' : 'var(--warn)'}}>{styleManualReviewNotice.message}</div> : null}
                          <div className="mt-1 break-all text-[9px]" style={{color: 'var(--fg-dim)'}}>绑定审计 {styleManualReviewMeta.auditSHA256 ? styleManualReviewMeta.auditSHA256.slice(0, 12) : '待读取'} · 样片 {styleManualReviewMeta.targetVideoSHA256 ? styleManualReviewMeta.targetVideoSHA256.slice(0, 12) : '待读取'}</div>
                        </div>
                        {styleSampleVideo ? <div className="mt-3 grid gap-1.5">
                          <div className="flex items-center justify-between gap-2 text-[10px]" style={{color: 'var(--fg-dim)'}}><span>风格样片审片</span><span className="truncate font-mono" title={styleSampleVideo.path}>{styleSampleVideo.path}</span></div>
                          <video data-style-sample-player src={styleSampleVideo.url} controls playsInline preload="metadata" className="max-h-[360px] w-full rounded-md border object-contain" style={{borderColor: 'var(--line)', background: '#090d12'}} />
                        </div> : null}
                      </Card>;
                    })() : null}
                    {(referenceFrameUrls.reference || referenceFrameUrls.target) ? (
                      <Card title="并排对比" icon={PanelLeft}>
                        <div className="grid gap-2 md:grid-cols-2">
                          <div><div className="mb-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>参考关键帧</div>{referenceFrameUrls.reference ? <img src={referenceFrameUrls.reference} alt="参考关键帧" className="w-full rounded-md border object-cover" style={{borderColor: 'var(--line)'}} /> : <div className="text-[10px]" style={{color: 'var(--warn)'}}>尚未生成</div>}</div>
                          <div><div className="mb-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>目标关键帧</div>{referenceFrameUrls.target ? <img src={referenceFrameUrls.target} alt="目标关键帧" className="w-full rounded-md border object-cover" style={{borderColor: 'var(--line)'}} /> : <div className="text-[10px]" style={{color: 'var(--warn)'}}>运行风格检查后显示</div>}</div>
                        </div>
                      </Card>
                    ) : null}
                  </div>
                ) : null}
                {activeTab === 'script' ? (
                  <div className="creative-content-workspace space-y-3">
                    <details className="creative-support">
                      <summary>脚本检查与场次 · {scriptReviewQueueView.todoCount} 项待处理 · {beatDuration} 秒 / {draftBeats.length} 段</summary>
                    <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
                      <div className="rounded-lg border p-2.5" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}><div className="text-[18px] font-semibold">{beatDuration}s</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>脚本时长 · 目标 {asText(draftBrief.duration_seconds) || '—'}s</div></div>
                      <div className="rounded-lg border p-2.5" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}><div className="text-[18px] font-semibold">{draftBeats.length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>脚本段落</div></div>
                      <div className="rounded-lg border p-2.5" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}><div className="text-[18px] font-semibold">{draftSceneItems.length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>场景</div></div>
                      <div className="rounded-lg border p-2.5" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}><div className="text-[18px] font-semibold">{draftShots.length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>分镜</div></div>
                    </div>
                    {scriptDurationFacts.needsDecision ? <div className="rounded-lg border p-2.5" data-duration-decision style={{borderColor: 'rgba(230,189,62,.38)', background: 'rgba(155,111,48,.05)'}}>
                      <div className="text-[11px] font-semibold" style={{color: 'var(--warn)'}}>{scriptDurationFacts.label}</div>
                      <div className="mt-1 text-[10px] leading-4" style={{color: 'var(--fg-muted)'}}>需求 {scriptDurationFacts.targetSeconds || '—'}s · 脚本 {scriptDurationFacts.scriptSeconds}s · 分镜 {scriptDurationFacts.storyboardSeconds}s · 剪辑 {scriptDurationFacts.timelineSeconds || '—'}s。先选处理方式，再决定是否改稿或补镜。</div>
                      <input className="field-input mt-2" value={scriptDecisionNote} onChange={(event) => setScriptDecisionNote(event.target.value)} placeholder="备注（可选）：为什么这样处理" aria-label="时长处理备注" />
                      <div className="mt-2 flex flex-wrap gap-1.5">
                        <button type="button" className="btn h-7" disabled={scriptDecisionBusy || dirty} title={dirty ? '先保存当前脚本修改' : '记录处理方式，不自动改稿'} onClick={() => void saveScriptDurationDecision('shorten_script')}>缩短脚本</button>
                        <button type="button" className="btn h-7" disabled={scriptDecisionBusy || dirty} title={dirty ? '先保存当前脚本修改' : '记录处理方式，不自动补镜'} onClick={() => void saveScriptDurationDecision('extend_storyboard')}>补足镜头</button>
                        <button type="button" className="btn h-7" disabled={scriptDecisionBusy || dirty} title={dirty ? '先保存当前脚本修改' : '记录处理方式，不自动新建项目'} onClick={() => void saveScriptDurationDecision('new_project_version')}>另建项目版本</button>
                        <button type="button" className="btn h-7" disabled={scriptDecisionBusy || dirty} title={dirty ? '先保存当前脚本修改' : '记录处理方式，不自动发布'} onClick={() => void saveScriptDurationDecision('accept_current_cut')}>接受当前成片</button>
                      </div>
                      <div className="mt-2 text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>{draftDurationDecision.state === 'decided' ? `已记录：${draftDurationDecision.label}${draftDurationDecision.note ? ` · ${draftDurationDecision.note}` : ''}` : dirty ? '先保存当前脚本修改，再记录时长处理方式。' : '选择会写入当前创作稿的新版本，但不会自动调整脚本、分镜或时间线。'}</div>
                    </div> : null}
                    <Card title={`审校清单 · ${scriptReviewQueueView.items.length}`} icon={CheckCircle2} actions={<span className="badge" data-review-queue-summary>{scriptReviewQueueView.todoCount} 项待处理</span>}>
                      {scriptReviewQueueView.items.length ? <div className="space-y-2" data-script-review-queue>
                        {scriptReviewQueueView.items.map((item) => <button key={item.id} type="button" className="flex w-full items-start gap-3 rounded-md border p-2.5 text-left" data-review-queue-item={item.kind} data-review-queue-state={item.state} style={{borderColor: item.state === 'todo' ? 'rgba(230,189,62,.35)' : 'var(--line)', background: 'var(--ink-950)'}} onClick={() => openReviewQueueItem(item)}>
                          <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border text-[10px]" style={{borderColor: item.state === 'todo' ? 'var(--warn)' : 'var(--ok)', color: item.state === 'todo' ? 'var(--warn)' : 'var(--ok)'}}>{item.state === 'todo' ? '待' : item.state === 'recorded' ? '记' : '定'}</span>
                          <span className="min-w-0 flex-1"><span className="block text-[11px] font-medium">{item.title}</span><span className="mt-1 block text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>{item.detail}</span></span>
                          <span className="shrink-0 text-[10px]" style={{color: item.state === 'todo' ? 'var(--warn)' : 'var(--ok)'}}>{item.state === 'todo' ? '去处理' : item.state === 'recorded' ? '已记录' : '已决定'}</span>
                        </button>)}
                      </div> : <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>当前没有需要人工确认的剧情问题。诊断只提示结构风险，不会自动改稿。</div>}
                    </Card>

                    <Card title="剧情脉络检查" icon={AlertTriangle} actions={<button type="button" className="btn h-8" onClick={() => focusScriptIssue('all')}>查看全部问题</button>}>
                      <div className="grid gap-2 sm:grid-cols-3">
                        <button type="button" className="rounded-md border p-2 text-left" data-script-diagnostic="duplicate" style={{borderColor: scriptView.duplicateGroups.length ? 'rgba(230,189,62,.35)' : 'var(--line)', background: 'var(--ink-950)'}} onClick={() => focusScriptIssue('duplicate')}><div className="text-[17px] font-semibold">{scriptView.duplicateGroups.length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>组重复台词 · 点击定位</div></button>
                        <button type="button" className="rounded-md border p-2 text-left" data-script-diagnostic="scene" style={{borderColor: scriptView.sceneAssignment.missingCount ? 'rgba(230,189,62,.35)' : 'var(--line)', background: 'var(--ink-950)'}} onClick={() => focusScriptIssue('unlinked')}><div className="text-[17px] font-semibold">{scriptView.sceneAssignment.missingCount}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>段未关联场景 · 点击定位</div></button>
                        <button type="button" className="rounded-md border p-2 text-left" data-script-diagnostic="duration" style={{borderColor: scriptDurationFacts.needsDecision ? 'rgba(230,189,62,.35)' : 'var(--line)', background: 'var(--ink-950)'}} onClick={() => document.querySelector('[data-duration-decision]')?.scrollIntoView({block: 'center', behavior: 'smooth'})}><div className="text-[17px] font-semibold">{scriptDurationFacts.needsDecision ? `${Math.abs(scriptDurationFacts.scriptGap)}s` : '一致'}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>脚本与已制作内容 · 处理时长差</div></button>
                      </div>
                      {scriptView.duplicateGroups.length ? <div className="mt-3 space-y-2">
                        <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>重复台词对照 · 同组段落保持原顺序，先判断是否需要改写。</div>
                        {scriptView.duplicateGroups.slice(0, 6).map((group) => <div key={group.key} className="flex w-full flex-wrap items-start gap-2 rounded-md border p-2" data-duplicate-group={group.key} style={{borderColor: focusedDuplicateGroup === group.key ? 'rgba(240,161,135,.55)' : 'var(--line)', background: 'var(--ink-950)'}}>
                          <button type="button" className="min-w-0 flex-1 text-left" aria-label={`查看重复台词：${group.key}`} onClick={() => focusDuplicateGroup(group)}>
                            <span className="flex items-center gap-2"><span className="badge" style={{color: 'var(--warn)'}}>{group.count} 段同台词</span><span className="min-w-0 flex-1 truncate text-[10.5px]" style={{color: 'var(--fg-muted)'}}>{group.key}</span></span>
                            <span className="mt-1 flex flex-wrap gap-1">{group.beatIds.map((beatId, index) => <span key={`${beatId}-${index}`} className="badge">{beatId || `第 ${group.indexes[index] + 1} 段`}</span>)}</span>
                          </button>
                          <button type="button" className="btn h-6 shrink-0" data-record-duplicate-review disabled={busy || dirty} title={dirty ? '先保存当前脚本修改' : '只记录待确认问题，不改写台词'} onClick={() => void saveScriptReviewIssue(scriptReviewIssueDraft({kind: 'duplicate_narration', key: group.key, beatIds: group.beatIds}))}>记录为审校意见</button>
                        </div>)}
                      </div> : null}
                      {scriptView.sceneAssignment.missingCount ? <div className="mt-1 text-[10px] leading-4" style={{color: 'var(--fg-muted)'}}>未关联场景的段落会让长剧本失去场次导航；可在下方逐段补场景，不会自动移动内容。</div> : null}
                    </Card>
                    <Card title="故事脊柱" icon={Target} actions={<button type="button" className="btn h-8" onClick={() => void changeTab('story')}>{storySpineMissing ? '完善 ' + storySpineMissing + ' 项' : '编辑'}</button>}>
                      <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
                        {storySpineItems.map((item) => <div key={item.key} className="rounded-md border p-2" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                          <div className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{item.label}</div>
                          <div className="mt-1 line-clamp-2 text-[10.5px] leading-4" style={{color: item.value ? 'var(--fg-muted)' : 'var(--warn)'}}>{item.value || '待补充'}</div>
                        </div>)}
                      </div>
                      <div className="mt-2"><Field label="整体结构" value={asText(editing.structure)} onChange={(value) => patch('structure', value)} placeholder="例如：开场钩子 → 冲突升级 → 转折 → 选择 → 收束" /></div>
                    </Card>
                    <Card title={'剧情场次 · ' + draftSceneItems.length} icon={MapPin} actions={<button type="button" className="btn h-8" onClick={() => void changeTab('scenes')}>编辑场次</button>}>
                      <div className="mb-3 grid gap-2 sm:grid-cols-3" data-scene-coverage-summary>
                        <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="text-[15px] font-semibold">{scriptView.sceneRows.filter((row: any) => row.beatCount > 0).length}/{draftSceneItems.length}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>场次已有脚本</div></div>
                        <div className="rounded-md border p-2" style={{borderColor: sceneBeatCoverageView.uncoveredCount ? 'rgba(230,189,62,.35)' : 'var(--line)'}}><div className="text-[15px] font-semibold">{sceneBeatCoverageView.uncoveredCount}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>段落缺少镜头覆盖</div></div>
                        <div className="rounded-md border p-2" style={{borderColor: sceneBeatCoverageView.unassignedScriptShotCount ? 'rgba(230,189,62,.35)' : 'var(--line)'}}><div className="text-[15px] font-semibold">{sceneBeatCoverageView.unassignedScriptShotCount}</div><div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>镜头对应段落未分场</div></div>
                      </div>
                      {sceneBeatCoverageView.unassignedScriptShotCount ? <div className="mb-2 text-[10px] leading-4" style={{color: 'var(--warn)'}}>已有镜头按场次制作，但对应脚本段落还没有 scene_id；这里只提示差异，不会用镜头归属反写脚本。</div> : null}
                      {scriptView.sceneRows.length ? <div className="flex gap-2 overflow-x-auto pb-1">
                        {scriptView.sceneRows.map((row: any) => {
                          const scene = row.scene;
                          const coverage = sceneBeatCoverageView.rows.find((item) => item.sceneId === asText(scene.id));
                          return <article key={asText(scene.id) || row.index} className="min-w-[300px] max-w-[360px] rounded-lg border p-3" data-script-scene-card={asText(scene.id) || row.index} style={{borderColor: coverage?.uncoveredBeatIds.length ? 'rgba(230,189,62,.38)' : row.missingNarrative ? 'rgba(230,189,62,.3)' : 'var(--line)', background: 'var(--ink-950)'}}>
                            <div className="flex items-center gap-1.5"><span className="badge badge-accent">场景 {row.index + 1}</span>{asText(scene.plotline) ? <span className="badge">{asText(scene.plotline)}</span> : <span className="badge" style={{color: 'var(--warn)'}}>未分情节线</span>}<span className="badge ml-auto">{statusLabel(asText(scene.status))}</span></div>
                            <div className="mt-2 truncate text-[13px] font-semibold">{asText(scene.location) || '未命名场景'}</div>
                            <div className="mt-0.5 text-[10px]" style={{color: 'var(--fg-dim)'}}>{asText(scene.time_of_day) || '时间未写'} · {asText(scene.duration_seconds) || '—'}s · {row.beatCount} 段 · {row.shotCount} 个分镜</div>
                            <div className="mt-2 grid grid-cols-2 gap-1.5 text-[10px] leading-4">
                              <div className="rounded px-1.5 py-1" style={{background: 'var(--ink-900)'}}><span style={{color: 'var(--fg-dim)'}}>目标 </span><span style={{color: asText(scene.objective) ? 'var(--fg-muted)' : 'var(--warn)'}}>{asText(scene.objective) || '待补充'}</span></div>
                              <div className="rounded px-1.5 py-1" style={{background: 'var(--ink-900)'}}><span style={{color: 'var(--fg-dim)'}}>冲突 </span><span style={{color: asText(scene.conflict) ? 'var(--fg-muted)' : 'var(--warn)'}}>{asText(scene.conflict) || '待补充'}</span></div>
                              <div className="rounded px-1.5 py-1" style={{background: 'var(--ink-900)'}}><span style={{color: 'var(--fg-dim)'}}>转折 </span><span style={{color: asText(scene.turn) ? 'var(--fg-muted)' : 'var(--warn)'}}>{asText(scene.turn) || '待补充'}</span></div>
                              <div className="rounded px-1.5 py-1" style={{background: 'var(--ink-900)'}}><span style={{color: 'var(--fg-dim)'}}>结果 </span><span style={{color: asText(scene.result) ? 'var(--fg-muted)' : 'var(--warn)'}}>{asText(scene.result) || '待补充'}</span></div>
                            </div>
                            <div className="mt-2 flex flex-wrap items-center gap-1.5">
                              {asText(scene.value_shift) ? <span className="badge">变化 · {asText(scene.value_shift)}</span> : <span className="badge" style={{color: 'var(--warn)'}}>缺少处境变化</span>}
                              {row.missingNarrative ? <span className="badge" style={{color: 'var(--warn)'}}>待完善 {row.missingNarrative} 项</span> : null}
                              {coverage?.uncoveredBeatIds.length ? <span className="badge" style={{color: 'var(--warn)'}}>{coverage.uncoveredBeatIds.length} 段缺少镜头</span> : coverage?.beatIds.length ? <span className="badge" style={{color: 'var(--ok)'}}>段落均有镜头</span> : <span className="badge" style={{color: 'var(--fg-dim)'}}>尚无脚本段落</span>}
                              {coverage?.orphanShotIds.length ? <span className="badge" style={{color: 'var(--warn)'}}>{coverage.orphanShotIds.length} 个镜头未对应本场段落</span> : null}
                            </div>
                            <div className="mt-2 flex flex-wrap gap-1.5">
                              <button type="button" className="btn h-7" data-open-scene-beats disabled={!coverage?.beatIds.length} onClick={() => focusSceneBeats(asText(scene.id), coverage?.beatIds || [])}>查看本场段落 · {coverage?.beatIds.length || 0}</button>
                              {coverage?.shotIds.length ? <button type="button" className="btn h-7" data-open-scene-storyboard onClick={() => void openSceneInStoryboard(asText(scene.id))}>查看本场分镜 · {coverage.shotIds.length}</button> : null}
                              {coverage?.uncoveredBeatIds.length ? <button type="button" className="btn h-7" data-open-scene-uncovered onClick={() => focusSceneBeats(asText(scene.id), coverage.uncoveredBeatIds)}>处理缺少镜头的段落</button> : null}
                            </div>
                          </article>;
                        })}
                      </div> : <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有场景。长剧本建议先拆分场次，再按场次组织段落。</div>}
                      {scriptView.unlinkedCount ? <div className="mt-2 text-[10.5px]" style={{color: 'var(--warn)'}}>有 {scriptView.unlinkedCount} 个段落尚未关联场景，故事脉络会出现断点。</div> : null}
                      {sceneBeatCoverageView.uncoveredCount ? <div className="mt-1 text-[10.5px]" style={{color: 'var(--warn)'}}>{sceneBeatCoverageView.uncoveredCount} 个已分场段落还没有对应镜头；可在场次卡片中只查看这些段落，再决定补镜。</div> : null}
                      {missingShotPlanView.length ? <div className="mt-2 rounded-md border p-2" data-missing-shot-plan style={{borderColor: 'rgba(230,189,62,.28)', background: 'rgba(155,111,48,.035)'}}>
                        <div className="flex flex-wrap items-center gap-2"><span className="text-[10px] font-medium">批量补镜预览</span><span className="badge" style={{color: 'var(--warn)'}}>{missingShotPlanView.length} 个草稿</span><span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>按场次显式加入，保存分镜前不写入创作稿</span></div>
                        <div className="mt-2 grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
                          {draftSceneItems.map((scene: any, sceneIndex: number) => {
                            const sceneId = asText(scene?.id);
                            const scenePlan = missingShotPlanView.filter((item) => item.sceneId === sceneId);
                            if (!scenePlan.length) return null;
                            return <div key={sceneId || sceneIndex} className="rounded border p-2" style={{borderColor: 'var(--line)'}}>
                              <div className="flex items-center gap-2"><span className="text-[10px] font-medium">场景 {sceneIndex + 1} · {asText(scene.location) || '未命名场景'}</span><button type="button" className="btn h-6 ml-auto" data-add-missing-shot-batch={sceneId} onClick={() => void addMissingShotBatch(sceneId)}>加入这组</button></div>
                              <div className="mt-1 space-y-1">{scenePlan.map((item) => <div key={item.beatId} className="text-[9.5px]" style={{color: 'var(--fg-muted)'}}><span className="font-mono">{item.shotId}</span> · {item.beatId} · {item.durationSeconds}s · {item.visual || '待补画面'}</div>)}</div>
                            </div>;
                          })}
                        </div>
                      </div> : null}
                      {sceneBeatCoverageView.uncoveredCount ? <div className="mt-2 rounded-md border p-2" data-missing-shot-actions style={{borderColor: 'rgba(230,189,62,.28)', background: 'rgba(155,111,48,.035)'}}><div className="text-[10px] font-medium">缺失镜头段落</div><div className="mt-1 flex flex-wrap gap-1.5">{draftBeats.filter((beat: any) => { const sceneId = asText(beat?.scene_id); if (!sceneId) return false; const coverage = sceneBeatCoverageView.rows.find((row: any) => row.sceneId === sceneId); return coverage?.uncoveredBeatIds.includes(asText(beat?.id)); }).map((beat: any) => <button key={asText(beat.id)} type="button" className="btn h-7" data-add-missing-shot={asText(beat.id)} onClick={() => void addMissingShot(asText(beat.scene_id), asText(beat.id))} title="创建未保存的镜头草稿">补 {asText(beat.id)} 的镜头</button>)}</div><div className="mt-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>只创建镜头草稿并打开编辑；保存分镜后才写入创作稿。</div></div> : null}
                    </Card>
                    </details>
                    <div data-script-issues>
                      <Card title={'脚本段落 · ' + draftBeats.length} icon={MessageSquare} actions={<button type="button" className="btn" onClick={() => addArrayItem('beats', {id: 'b' + (draftBeats.length + 1), purpose: 'beat', scene_id: '', duration_seconds: 5, narration: '', on_screen_text: '', visual_intent: ''})}><Plus size={11} />添加段落</button>}>
                        <div className="mb-3 grid gap-2 md:grid-cols-[minmax(0,1fr)_auto]">
                          <input className="field-input" value={scriptQuery} onChange={(event) => { setScriptPage(0); setScriptQuery(event.target.value); }} placeholder="搜索台词、画面或场次" aria-label="搜索脚本段落" />
                          <div className="segmented">
                            <button type="button" className="segmented-item" data-active={scriptFilter === 'all'} onClick={() => { setScriptPage(0); setScriptFilter('all'); setScriptIssueFocus(''); }}>全部</button>
                            <button type="button" className="segmented-item" data-active={scriptFilter === 'issues'} onClick={() => { setScriptPage(0); setScriptFilter('issues'); setScriptIssueFocus('all'); }}>需要处理 · {scriptView.issueCount}</button>
                          </div>
                        </div>
                        {focusedSceneId ? <div className="mb-2 flex flex-wrap items-center gap-2 rounded-md border px-2 py-1.5 text-[10px]" data-focused-scene-context style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)', color: 'var(--fg-muted)'}}>
                          <span>正在查看场次 {draftSceneItems.findIndex((scene: any) => asText(scene.id) === focusedSceneId) + 1} · {asText(draftSceneItems.find((scene: any) => asText(scene.id) === focusedSceneId)?.location) || '未命名场景'}</span>
                          <button type="button" className="btn h-6" data-clear-scene-focus onClick={() => { setFocusedSceneId(''); setScriptFilter('all'); setScriptIssueFocus(''); }}>显示全部段落</button>
                        </div> : null}
                        <div className="mb-2 flex flex-wrap items-center gap-2 text-[10px]" style={{color: 'var(--fg-dim)'}}>
                          <span>显示 {scriptView.visibleRows.length} / {scriptView.filteredCount} 段</span>
                          {scriptView.duplicateCount ? <span className="badge" style={{color: 'var(--warn)'}}>重复台词 {scriptView.duplicateCount}</span> : null}
                          {scriptView.unlinkedCount ? <span className="badge" style={{color: 'var(--warn)'}}>未关联场景 {scriptView.unlinkedCount}</span> : null}
                        </div>
                        {scriptIssueFocus === 'unlinked' && scriptView.sceneAssignment.missingCount ? <div className="mb-3 rounded-md border p-2" data-batch-scene style={{borderColor: 'rgba(230,189,62,.35)', background: 'rgba(155,111,48,.04)'}}>
                          <div className="flex flex-wrap items-center gap-2 text-[10.5px]"><strong>批量关联场景</strong><span style={{color: 'var(--fg-muted)'}}>已选 {selectedUnassignedBeatIds.length} 段</span><button type="button" className="btn h-7" onClick={selectAllUnassignedBeats}>选择全部未分场</button><button type="button" className="btn h-7" disabled={!selectedUnassignedBeatIds.length} onClick={() => setSelectedUnassignedBeatIds([])}>清除选择</button></div>
                          <div className="mt-2 grid gap-2 md:grid-cols-[minmax(0,1fr)_auto]"><select className="field-input" value={batchSceneId} onChange={(event) => setBatchSceneId(event.target.value)} aria-label="批量关联目标场景"><option value="">选择目标场景</option>{draftSceneItems.map((scene: any, sceneIndex: number) => <option key={asText(scene.id) || sceneIndex} value={asText(scene.id)}>{sceneIndex + 1}. {asText(scene.location) || '未命名场景'}</option>)}</select><button type="button" className="btn btn-primary" disabled={batchSceneBusy || dirty || !batchSceneId || !selectedUnassignedBeatIds.length} title={dirty ? '先保存当前脚本修改' : '只为选中段落关联场景'} onClick={() => void applyBatchScene()}>{batchSceneBusy ? <Loader2 size={11} className="animate-spin" /> : <MapPin size={11} />}关联到所选段落</button></div>
                          <div className="mt-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>只修改选中段落的所属场景，不改台词、时长或镜头。</div>
                          <div className="mt-2 flex flex-wrap items-center gap-2 border-t pt-2" style={{borderColor: 'var(--line)'}}>
                            <span className="min-w-0 flex-1 text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>暂不决定归属时，可把这组场景问题记入审校意见。</span>
                            <button type="button" className="btn h-7 shrink-0" data-save-scene-review disabled={busy || dirty || !selectedUnassignedBeatIds.length || !batchSceneId} title={dirty ? '先保存当前脚本修改' : '只记录待确认问题，不修改场景'} onClick={() => void saveScriptReviewIssue(scriptReviewIssueDraft({kind: 'scene_assignment', key: selectedUnassignedBeatIds.join(','), beatIds: selectedUnassignedBeatIds, targetId: selectedUnassignedBeatIds[0], sceneLabel: asText(draftSceneItems.find((scene: any) => asText(scene.id) === batchSceneId)?.location)}))}>记录为审校意见</button>
                          </div>
                        </div> : null}
                        <div className="space-y-2">
                          {scriptView.visibleRows.map((row: any) => {
                            const beat = row.beat;
                            const index = row.index;
                            const expanded = expandedBeatIndex === index;
                            return <div key={asText(beat.id) || index} data-script-row={asText(beat.id) || index} className="rounded-md border p-2" style={{borderColor: row.issueText.length ? 'rgba(230,189,62,.38)' : 'var(--line)'}}>
                              <div className="flex flex-wrap items-center gap-1.5">
                                {scriptIssueFocus === 'unlinked' && row.unlinkedScene ? <label className="flex items-center gap-1 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={selectedUnassignedBeatIds.includes(asText(beat.id))} onChange={(event) => toggleUnassignedBeat(asText(beat.id), event.target.checked)} />选择</label> : null}
                                <span className="badge">段落 {index + 1}</span>
                                <span className="badge">{beatPurposeLabel(asText(beat.purpose))}</span>
                                {row.scene ? <span className="badge">{'场景 ' + (row.sceneIndex + 1) + ' · ' + (asText(row.scene.location) || '未命名场景')}</span> : null}
                                {row.issueText.map((issue: string) => <span key={issue} className="badge" style={{color: 'var(--warn)'}}>{issue}</span>)}
                                <span className="ml-auto" />
                                <button type="button" className="btn h-7" aria-expanded={expanded} onClick={() => setExpandedBeatIndex(expanded ? null : index)}>{expanded ? '收起' : '编辑'}</button>
                                <button type="button" className="icon-btn" onClick={() => moveArrayItem('beats', index, -1)} title="上移"><ChevronUp size={12} /></button>
                                <button type="button" className="icon-btn" onClick={() => moveArrayItem('beats', index, 1)} title="下移"><ChevronDown size={12} /></button>
                                <button type="button" className="icon-btn" onClick={() => removeArrayItem('beats', index)} title="删除"><Trash2 size={12} /></button>
                              </div>
                              <div className="mt-1 flex items-center gap-2 text-[11px]">
                                <span className="min-w-0 flex-1 truncate" style={{color: 'var(--fg-muted)'}}>{asText(beat.narration) || asText(beat.visual_intent) || '尚未填写台词或画面意图'}</span>
                                <span className="shrink-0 text-[10px]" style={{color: 'var(--fg-dim)'}}>{asText(beat.duration_seconds) || 0}s</span>
                              </div>
                              {expanded ? <div className="mt-2 border-t pt-2" style={{borderColor: 'var(--line)'}}>
                                <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_170px_90px]">
                                  <Field label="旁白" value={asText(beat.narration)} onChange={(value) => patchArray('beats', index, 'narration', value)} textarea rows={2} />
                                  <label className="block min-w-0"><span className="field-label">所属场景</span><select className="field-input" value={row.sceneID} onChange={(event) => patchArray('beats', index, 'scene_id', event.target.value)}><option value="">未关联场景</option>{draftSceneItems.map((scene: any, sceneIndex: number) => <option key={asText(scene.id) || sceneIndex} value={asText(scene.id)}>{sceneIndex + 1}. {asText(scene.location) || '未命名场景'}</option>)}</select></label>
                                  <Field label="时长（秒）" value={asText(beat.duration_seconds)} onChange={(value) => patchArray('beats', index, 'duration_seconds', Number(value) || 0)} />
                                </div>
                                <div className="mt-2 grid gap-2 md:grid-cols-3">
                                  <Field label="剧情作用" value={asText(beat.purpose)} onChange={(value) => patchArray('beats', index, 'purpose', value)} placeholder="开场钩子 / 冲突 / 转折 / 收束" />
                                  <Field label="屏幕文字" value={asText(beat.on_screen_text)} onChange={(value) => patchArray('beats', index, 'on_screen_text', value)} />
                                  <Field label="画面意图" value={asText(beat.visual_intent)} onChange={(value) => patchArray('beats', index, 'visual_intent', value)} />
                                  <Field label="关联事实（逗号分隔）" value={asArray(beat.claim_refs).join(', ')} onChange={(value) => patchArray('beats', index, 'claim_refs', value.split(',').map((item) => item.trim()).filter(Boolean))} placeholder="c1, c2" />
                                </div>
                              </div> : null}
                            </div>;
                          })}
                          {!draftBeats.length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有脚本段落。按目标时长生成，或手动添加。</div> : null}
                          {draftBeats.length && !scriptView.visibleRows.length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>没有匹配的段落。</div> : null}
                        </div>
                        {scriptView.pageCount > 1 ? <div className="mt-3 flex items-center justify-center gap-2"><button type="button" className="btn h-7" disabled={scriptView.safePage <= 0} onClick={() => setScriptPage(Math.max(0, scriptView.safePage - 1))}>上一页</button><span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>第 {scriptView.safePage + 1} / {scriptView.pageCount} 页</span><button type="button" className="btn h-7" disabled={scriptView.safePage >= scriptView.pageCount - 1} onClick={() => setScriptPage(Math.min(scriptView.pageCount - 1, scriptView.safePage + 1))}>下一页</button></div> : null}
                      </Card>
                    </div>
                  </div>
                ) : null}

                {activeTab === 'atelier' || (activeTab === 'storyboard' && shotEditorReturnToCanvasRef.current) ? (
                  <div ref={atelierCanvasFocusRef} data-atelier-focus-anchor="true" style={activeTab !== 'atelier' ? {display: 'none'} : undefined}>
                    <AtelierCanvas
                      active={activeTab === 'atelier'}
                      canvas={activeTab === 'atelier' ? draftAtelierCanvas : shotEditorCanvasSnapshotRef.current ?? draftAtelierCanvas}
                      objects={atelierCanvasObjects}
                      objectsState={atelierCanvasObjectsState}
                      proposals={atelierProposals}
                      workflowBinding={asRecord(detail?.production).workflow_binding}
                      workspaceRoot={workspace}
                      creativeSnapshot={detail}
                      projectId={asText(detail.links?.project_id)}
                      busy={busy}
                      dirty={dirty}
                      onChange={(next, dirtyOverride) => {
                        if (activeTab !== 'atelier') return;
                        if (jsonEqual(next, draftAtelierCanvas)) return;
                        setEditing(next);
                        setDirty(dirtyOverride ?? !jsonEqual(next, atelierCanvasBaselineRef.current ?? asRecord(detail?.atelier_canvas)));
                      }}
                      onCreateObject={(kind, position, characterID) => void createCanvasObject(kind, position, characterID)}
                      onOpenShot={openShotFromCanvas}
                      onOpenScript={() => void changeTab('script')}
                      onExitCanvas={() => { void (async () => { if (!(await changeTab(lastCreativeTab))) return; window.setTimeout(() => { const scroll = studioCanvasScrollRef.current; const tabs = creativeTabsRef.current; if (!scroll || !tabs) return; const delta = tabs.getBoundingClientRect().top - scroll.getBoundingClientRect().top - 12; scroll.scrollTo({top: Math.max(0, scroll.scrollTop + delta), behavior: 'smooth'}); }, 40); })(); }}
                      onGenerateImage={generateShotImageFromCanvas}
                      onCropImage={cropShotImageFromCanvas}
                      pendingImageShotIDs={canvasPendingImageShotIDs}
                      onOpenTimeline={onOpenTimeline ? openTimelineFromCanvas : undefined}
                      onAssembleTimeline={assembleTimelineFromTakes}
                      onCreativeChange={(next) => absorbCreative(next as CreativePackage)}
                      onSave={() => void saveSection()}
                      onSaveBeatClaims={saveBeatClaimRefs}
                      onConfirmProposal={(proposal) => void confirmAtelierProposal(proposal)}
                      onRejectProposal={(proposal) => void rejectAtelierProposal(proposal)}
                      onUndoProposal={(proposal) => void undoAtelierProposal(proposal)}
                      onBindWorkflow={bindWorkflow}
                      onOpenAssetLibrary={onOpenAssetLibrary ? (context) => onOpenAssetLibrary(context) : undefined}
                      focusObject={crossViewSelection}
                      onSelectObject={setCrossViewSelection}
                      onCreateAgentPlan={createCanvasAgentPlan}
                      onExecutionResult={({creative, document, message}) => {
                        absorbCreative(creative as CreativePackage);
                        setEditing(canvasV2ToLegacyView(document));
                        setDirty(false);
                        setError(null);
                        setNotice(message);
                      }}
                    />
                  </div>
                ) : null}

                {activeTab === 'storyboard' ? (
                  <Card title={`分镜 · ${draftShots.length}`} icon={Clapperboard} actions={<>
                    <button ref={storyboardChecksTriggerRef} type="button" className="btn" onClick={() => {
                      const target = storyboardChecksRef.current;
                      const first = target?.querySelector('details');
                      if (first) first.open = true;
                      target?.scrollIntoView({block: 'start'});
                      target?.focus({preventScroll: true});
                    }}><ShieldCheck size={12} />制作检查{asArray(identityAudit?.blockers).length ? ` · ${asArray(identityAudit?.blockers).length} 项必须修改` : ''}</button>
                    {timelineStale ? <span className="badge" style={{color: 'var(--warn)'}}>剪辑时间轴已过期</span> : null}
                      <button type="button" className="btn" onClick={() => void assembleTimelineFromTakes()} disabled={busy || !detail?.links?.project_id} title={detail?.links?.project_id ? '按当前采用的视频版本生成剪辑时间轴' : '先创建视频项目'}><Clapperboard size={11} />{timelineStale ? '更新剪辑' : '生成剪辑时间轴'}</button>
                      {dirty ? <span className="badge" style={{color: 'var(--warn)'}}>有未保存修改</span> : null}
                    </>}>
                    {crossViewSelection ? <div className="mb-3 flex flex-wrap items-center gap-2 rounded-md border px-2.5 py-2" data-cross-view-selection={creativeObjectKey(crossViewSelection)} style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)'}}><Link2 size={12} style={{color: 'var(--accent)'}} /><span className="text-[10.5px] font-medium">跨视图选择</span><span className="badge">{crossViewSelection.type} · {crossViewSelectionLabel}</span><button type="button" className="btn h-7" onClick={() => void changeTab('atelier')}>在画布定位</button>{onOpenTimeline ? <button type="button" className="btn h-7" disabled={!detail?.links?.project_id} onClick={() => { const projectID = asText(detail?.links?.project_id); if (projectID) onOpenTimeline(projectID, crossViewSelection); }}>打开时间线</button> : null}<span className="ml-auto font-mono text-[9px]" style={{color: 'var(--fg-dim)'}}>{crossViewSelection.id}</span></div> : null}
                    <div className="mb-2 flex flex-wrap items-center gap-1.5 rounded-md border p-2" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                      <span className="field-label">分镜视图</span>
                      <button type="button" className="btn h-7" style={{borderColor: storyboardView === 'list' ? 'var(--accent-line)' : 'var(--line)'}} onClick={() => setStoryboardView('list')}>列表</button>
                      <button type="button" className="btn h-7" style={{borderColor: storyboardView === 'grid' ? 'var(--accent-line)' : 'var(--line)'}} onClick={() => {
                        setStoryboardView('grid');
                        if (!Object.keys(draftStoryboardGrid).length) updateStoryboardGrid({
                          schema: 'himind.video.storyboard-grid-view.v1', layout: 9,
                          shot_order: asArray(editing?.shots).map((shot: any) => asText(shot?.id)).filter(Boolean),
                          cell_map: [], selected_shot_id: asText(asArray(editing?.shots)[0]?.id), compare_shot_ids: [], compare_take_ids: [],
                        });
                      }}>宫格</button>
                      <span className="ml-auto text-[10px]" style={{color: 'var(--fg-dim)'}}>宫格顺序与剪辑叙事顺序一致</span>
                    </div>
                    {storyboardSceneFilter ? <div className="mb-2 flex flex-wrap items-center gap-2 rounded-md border px-2 py-1.5 text-[10px]" data-storyboard-scene-context style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)', color: 'var(--fg-muted)'}}>
                      <span>正在查看场次 {draftSceneItems.findIndex((scene: any) => asText(scene.id) === storyboardSceneFilter) + 1} · {asText(draftSceneItems.find((scene: any) => asText(scene.id) === storyboardSceneFilter)?.location) || '未命名场景'} 的镜头</span>
                      <button type="button" className="btn h-6" data-clear-storyboard-scene onClick={() => setStoryboardSceneFilter('')}>显示全部镜头</button>
                    </div> : null}
                    {storyboardView === 'grid' ? (
                      <StoryboardGridView
                        shots={asArray(editing?.shots)}
                        grid={draftStoryboardGrid}
                        shotAssets={shotAssets}
                        busy={busy}
                        onMove={moveStoryboardShot}
                        onOpenShot={(index) => openStoryboardShot(index)}
                        onUpdateGrid={updateStoryboardGrid}
                        selectedShotID={crossViewSelection?.type === 'shot' ? crossViewSelection.id : ''}
                      />
                    ) : (
                      <ShotTable
                        bulkPreflight={generationBatchPreflight.items.map((item) => ({shotId: item.shotId, allowed: item.allowed, message: item.message, cumulativeCostCny: item.cumulativeCostCny}))}
                        bulkEstimatedCostCny={generationBatchPreflight.estimatedAllowedCostCny}
                        bulkResults={generationBatchResults}
                        shots={asArray(editing.shots)}
                        scenes={draftSceneItems}
                        sceneFilter={storyboardSceneFilter}
                        onSceneFilterChange={setStoryboardSceneFilter}
                        providers={providers}
                        providerLabel={providerLabel}
                        assets={shotAssets}
                        onPatch={(index, key, value) => patchArray('shots', index, key, value)}
                        onBulkPatch={patchShotsBulk}
                        onDelete={deleteShots}
                        onAdd={addShot}
                        onOpen={(index) => openStoryboardShot(index)}
                        onProduce={(indices) => void produceShots(indices)}
                        selectedShotID={crossViewSelection?.type === 'shot' ? crossViewSelection.id : ''}
                      />
                    )}
                    <div ref={storyboardChecksRef} className="storyboard-production-checks" tabIndex={-1} role="region" aria-label="分镜制作检查">
                    <details className="creative-support mb-3" data-shot-readiness style={{borderColor: shotReadinessView.blockedCount ? 'rgba(230,189,62,.38)' : 'var(--line)', background: shotReadinessView.blockedCount ? 'rgba(155,111,48,.04)' : 'var(--ink-950)'}}>
                      <summary>重新生成前检查 · 可生成 {shotReadinessView.readyCount} · 需补全 {shotReadinessView.blockedCount} · 预计 ¥{shotReadinessView.estimatedVideoCostCny.toFixed(2)}</summary>
                      <div className="flex flex-wrap items-center gap-2"><ShieldCheck size={12} style={{color: shotReadinessView.blockedCount ? 'var(--warn)' : 'var(--ok)'}} /><span className="text-[11px] font-medium">生成前检查</span><span className="badge" style={{color: shotReadinessView.readyCount ? 'var(--ok)' : 'var(--fg-dim)'}}>可生成 {shotReadinessView.readyCount}</span><span className="badge" style={{color: shotReadinessView.blockedCount ? 'var(--err)' : 'var(--fg-dim)'}}>需补全 {shotReadinessView.blockedCount}</span><span className="badge" style={{color: shotReadinessView.warningCount ? 'var(--warn)' : 'var(--fg-dim)'}}>待确认 {shotReadinessView.warningCount}</span><span className="ml-auto text-[10px]" style={{color: 'var(--fg-dim)'}}>图片 {shotReadinessView.imageCount} · 视频 {shotReadinessView.videoCount} · 视频估算约 ¥{shotReadinessView.estimatedVideoCostCny.toFixed(2)}</span></div>
                      <div className="mt-2 flex flex-wrap items-center gap-2"><button type="button" className="btn h-7" data-record-generation-confirmation disabled={busy || dirty || shotReadinessView.readyCount + shotReadinessView.warningCount === 0} title={dirty ? '先保存分镜修改' : '记录本次生成范围和费用快照，不提交任务'} onClick={() => void saveGenerationConfirmation()}>记录生成确认单</button>{generationConfirmationStatus !== 'none' ? <span className="badge" data-generation-confirmation-state={generationConfirmationStatus} style={{color: generationConfirmationStatus === 'current' ? 'var(--ok)' : generationConfirmationStatus === 'stale' ? 'var(--warn)' : 'var(--err)'}}>{generationConfirmationStatus === 'current' ? '确认单有效' : generationConfirmationStatus === 'stale' ? '确认单已过期 · 稿件已变化' : generationConfirmationStatus === 'blocked' ? '确认单含阻断镜头' : '确认单待核对'}</span> : <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>只记录确认范围和公开牌价估算，不发起生成</span>}{asText(generationConfirmation.summary) ? <span className="text-[9.5px]" style={{color: 'var(--fg-muted)'}}>{asText(generationConfirmation.summary)}</span> : null}</div>
                      <div className="mt-2 flex flex-wrap items-center gap-2 rounded border px-2 py-1.5" data-generation-budget>
                        <label className="text-[10px]" style={{color: 'var(--fg-muted)'}}>本轮费用上限</label>
                        <input className="field-input h-7 w-28" type="number" min="0" step="0.01" inputMode="decimal" value={generationBudgetLimit} onChange={(event) => setGenerationBudgetLimit(event.target.value)} placeholder={shotReadinessView.estimatedVideoCostCny.toFixed(2)} aria-label="本轮视频生成费用上限（元）" data-generation-budget-limit />
                        <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>公开牌价估算；留空按当前镜头估算</span>
                        <span className="ml-auto badge" data-generation-committed-cost>已提交约 ¥{generationCommittedCost.toFixed(2)}</span>
                      </div>
                      <div className="mt-2 grid gap-1.5 sm:grid-cols-2 xl:grid-cols-3">{shotReadinessView.items.map((item) => <button key={item.shotId} type="button" className="rounded border p-2 text-left" data-shot-readiness-item={item.shotId} data-shot-readiness-state={item.state} onClick={() => { const index = draftShots.findIndex((shot: any) => asText(shot?.id) === item.shotId); if (index >= 0) openStoryboardShot(index); }} style={{borderColor: item.state === 'blocked' ? 'rgba(230,80,80,.38)' : item.state === 'warning' ? 'rgba(230,189,62,.32)' : 'var(--line)'}}><div className="flex items-center gap-2"><span className="font-mono text-[10px]">{item.shotId}</span><span className="badge" style={{color: item.state === 'blocked' ? 'var(--err)' : item.state === 'warning' ? 'var(--warn)' : 'var(--ok)'}}>{item.state === 'blocked' ? '需补全' : item.state === 'warning' ? '待确认' : '可生成'}</span><span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{item.providerLabel} · {item.durationSeconds}s</span></div><div className="mt-1 text-[9.5px]" style={{color: 'var(--fg-muted)'}}>{item.beatId || '无段落'} · {item.sceneLabel}</div>{item.issues.length ? <div className="mt-1 text-[9.5px] leading-4" style={{color: 'var(--err)'}}>{item.issues.join('；')}</div> : null}{item.warnings.length ? <div className="mt-1 text-[9.5px] leading-4" style={{color: 'var(--warn)'}}>{item.warnings.join('；')}</div> : null}{item.estimatedCostCny !== null ? <div className="mt-1 text-[9px]" style={{color: 'var(--fg-dim)'}}>预计 ¥{item.estimatedCostCny.toFixed(2)} · 公开牌价估算</div> : null}</button>)}</div>
                    </details>

                    <details className="creative-support mb-3">
                      <summary>角色与连续性检查 · {asArray(identityAudit?.blockers).length} 项必须修改 · {visualAudit?.warning_pairs ?? 0} 对连续性提醒</summary>
                    {identityAudit ? <div className="mb-3 flex flex-wrap items-center gap-2 rounded-md border p-2" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                      <span className="badge" style={{color: identityAudit.state === 'passed' ? 'var(--ok)' : identityAudit.state === 'blocked' ? 'var(--err)' : 'var(--warn)'}}>角色一致性 {auditStateLabel(asText(identityAudit.state))}</span>
                      <span className="badge">分数 {identityAudit.score ?? '—'}</span>
                      <span className="badge">必须修改 {asArray(identityAudit.blockers).length}</span>
                      <span className="badge">风险提示 {asArray(identityAudit.warnings).length}</span>
                      <button type="button" className="btn ml-auto h-7" onClick={() => void loadIdentityAudit()} disabled={identityBusy}>刷新</button>
                      <IdentityIssueMessages issues={asArray(identityAudit.blockers).slice(0, 2)} />
                    </div> : null}
                    <div className="continuity-review">
                      <div className="review-toolbar mb-3 flex flex-wrap items-center gap-2 rounded-md border p-2" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                        <span className="field-label">连续性审片</span>
                        <button type="button" className="btn h-8" disabled={visualBusy} onClick={() => void loadVisualAudit()}>刷新指标</button>
                        <button type="button" className="btn h-8" disabled={visualBusy} onClick={() => void generateContactSheet()}>生成联系表</button>
                        <button type="button" className="btn h-8" disabled={visualBusy} onClick={() => void locateContactSheet()}>定位联系表</button>
                        {visualAudit ? <span className="badge" style={{color: visualAudit.warning_pairs ? 'var(--warn)' : 'var(--ok)'}}>自动告警 {visualAudit.warning_pairs}/{visualAudit.total}</span> : null}
                        {visualAudit && visualAudit.state !== 'empty' ? <span className="badge" style={{color: Number(visualAudit.review_summary?.progress_percent) === 100 ? 'var(--ok)' : 'var(--warn)'}}>复核 {visualAudit.review_summary?.reviewed ?? 0}/{visualAudit.total} · {visualAudit.review_summary?.progress_percent ?? 0}%</span> : null}
                        <span className="badge" style={{color: detail.production?.continuity_review_policy === 'strict' ? 'var(--warn)' : 'var(--fg-dim)'}}>{detail.production?.continuity_review_policy === 'strict' ? '严格模式' : '建议模式'}</span>
                      </div>
                      {visualAudit?.state === 'empty' ? <div className="review-empty mb-3 rounded-md border" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>没有可比较的相邻视频镜头。生成并采用至少两个视频版本后再审片。</div> : null}
                      {visualAudit && visualAudit.state !== 'empty' ? (() => {
                        const allPairs = asArray<any>(visualAudit.pairs);
                        const visiblePairs = allPairs.filter((pair: any) => continuityFilter === 'all' || asText(pair.review_status || 'pending') === continuityFilter);
                        const selectedPair = visiblePairs.find((pair: any) => asText(pair.next_shot_id) === selectedContinuityShotId) ?? visiblePairs[0] ?? null;
                        const selectedShotID = asText(selectedPair?.next_shot_id);
                        const selectedStatus = asText(selectedPair?.review_status || 'pending');
                        const selectedNote = reviewNotes[selectedShotID] ?? asText(selectedPair?.manual_review?.note);
                        const selectedTask = detail.storyboard?.shots?.find((shot: any) => asText(shot.id) === selectedShotID)?.retake_task;
                        const selectedRetakeState = continuityRetakeState(selectedTask, selectedStatus);
                        return <details className="mb-3 rounded-md border p-2" style={{borderColor: 'var(--line)'}} open>
                          <summary className="cursor-pointer text-[12px]">画面连续性：{visualAudit.total} 对镜头，{visualAudit.warning_pairs} 对自动告警，复核 {visualAudit.review_summary?.reviewed ?? 0}/{visualAudit.total}</summary>
                          <div className="review-controls mt-2">
                            <select className="field review-select" value={continuityFilter} onChange={(event) => changeContinuityFilter(event.target.value)} aria-label="连续性复核筛选">
                              <option value="all">全部复核状态</option>
                              <option value="pending">待复核</option>
                              <option value="approved">已通过</option>
                              <option value="waived">已接受风险</option>
                              <option value="retake">需要重拍</option>
                              <option value="stale">已失效</option>
                            </select>
                            <select className="field review-select" value={detail.production?.continuity_review_policy === 'strict' ? 'strict' : 'advisory'} onChange={(event) => void setContinuityPolicy(event.target.value === 'strict' ? 'strict' : 'advisory')} disabled={visualBusy} aria-label="连续性复核策略">
                              <option value="advisory">建议模式：允许放行</option>
                              <option value="strict">严格模式：风险阻断交付</option>
                            </select>
                            <span className="review-help">自动指标只告警；复核结论由人工确认并持久化。</span>
                          </div>
                          {visiblePairs.length ? <div className="review-layout" onKeyDown={handleContinuityKeyDown}>
                            <div className="review-list" role="listbox" aria-label="连续性镜头对">
                              {visiblePairs.map((pair: any) => {
                                const shotID = asText(pair.next_shot_id);
                                const reviewStatus = asText(pair.review_status || 'pending');
                                const isActive = shotID === selectedShotID;
                                return <button key={pair.previous_shot_id + pair.next_shot_id} type="button" role="option" aria-selected={isActive} tabIndex={isActive ? 0 : -1} data-continuity-shot={shotID} className="review-list-item" data-active={isActive} onFocus={() => setSelectedContinuityShotId(shotID)} onClick={() => setSelectedContinuityShotId(shotID)}>
                                  <div className="review-list-title font-mono">{asText(pair.previous_shot_id)} → {shotID}</div>
                                  <div className="review-list-meta flex flex-wrap items-center gap-x-2 gap-y-1">
                                    <span>画面指纹差异 {pair.metrics?.phash_distance ?? '—'}</span>
                                    <span>构图相似度 {(Number(pair.metrics?.ssim) || 0).toFixed(2)}</span>
                                    <span className="badge" style={{color: continuityReviewColor(reviewStatus)}}>{continuityReviewLabel(reviewStatus)}</span>
                                    <span style={{color: pair.warnings?.length ? 'var(--warn)' : 'var(--ok)'}}>{pair.warnings?.length ? `${pair.warnings.length} 项告警` : '指标正常'}</span>
                                  </div>
                                </button>;
                              })}
                            </div>
                            <div className="review-inspector">
                              {selectedPair ? <>
                                <div className="flex flex-wrap items-center gap-2">
                                  <span className="review-inspector-title font-mono">{asText(selectedPair.previous_shot_id)} → {selectedShotID}</span>
                                  <span className="badge review-status" style={{color: continuityReviewColor(selectedStatus)}}>{continuityReviewLabel(selectedStatus)}</span>
                                  <button type="button" className="btn ml-auto h-8" onClick={() => { const index = asArray(editing.shots).findIndex((shot: any) => asText(shot.id) === selectedShotID); if (index >= 0) openStoryboardShot(index); }}>打开镜头</button>
                                </div>
                                <div className="review-metrics">
                                  <div className="review-metric"><div className="review-metric-label">画面指纹差异</div><div className="review-metric-value">{selectedPair.metrics?.phash_distance ?? '—'}</div></div>
                                  <div className="review-metric"><div className="review-metric-label">色彩相似度</div><div className="review-metric-value">{(Number(selectedPair.metrics?.histogram_similarity) || 0).toFixed(2)}</div></div>
                                  <div className="review-metric"><div className="review-metric-label">构图相似度</div><div className="review-metric-value">{(Number(selectedPair.metrics?.ssim) || 0).toFixed(2)}</div></div>
                                </div>
                                <div className="mt-2 text-[12px]" style={{color: asArray(selectedPair.warnings).length ? 'var(--warn)' : 'var(--ok)'}}>
                                  {asArray(selectedPair.warnings).length ? asArray(selectedPair.warnings).join(' · ') : '自动指标正常'}
                                </div>
                                <label className="field-label mt-3" htmlFor={`continuity-note-${selectedShotID}`}>复核备注</label>
                                <textarea id={`continuity-note-${selectedShotID}`} className="field review-note" value={selectedNote} onChange={(event) => setReviewNotes((previous) => ({...previous, [selectedShotID]: event.target.value}))} placeholder="接受风险或要求重拍时请填写原因" rows={2} />
                                <div className="review-actions">
                                  <button type="button" className="btn btn-primary" disabled={visualBusy} onClick={() => void updateContinuityReview(selectedPair, 'approved')} title="快捷键 A">通过</button>
                                  <button type="button" className="btn btn-warning" disabled={visualBusy} onClick={() => void updateContinuityReview(selectedPair, 'waived')} title="快捷键 W">接受风险</button>
                                  <button type="button" className="btn btn-danger" disabled={visualBusy} onClick={() => void updateContinuityReview(selectedPair, 'retake')} title="快捷键 R">要求重拍</button>
                                  <button type="button" className="btn btn-ghost" disabled={visualBusy} onClick={() => void updateContinuityReview(selectedPair, 'pending')} title="快捷键 P">重置</button>
                                </div>
                                <div className="review-help mt-2">↑/↓ 切换镜头 · A 通过 · W 接受风险 · R 重拍 · P 重置</div>
                                {selectedStatus === 'stale' ? <div className="mt-2 text-[12px]" style={{color: 'var(--err)'}}>视频版本或检查指标已变化，原复核失效；请重新审片。</div> : null}
                                {selectedRetakeState ? <div className="mt-2 text-[12px]" data-continuity-retake-state={asText(selectedTask?.state)} style={{color: selectedRetakeState.tone === 'ok' ? 'var(--ok)' : selectedRetakeState.tone === 'warn' ? 'var(--warn)' : selectedRetakeState.tone === 'error' ? 'var(--err)' : 'var(--fg-dim)'}}><strong>{selectedRetakeState.label}</strong> · {selectedRetakeState.detail}</div> : null}
                              </> : <div className="review-empty">选择左侧镜头对查看指标和复核动作。</div>}
                            </div>
                          </div> : <div className="review-empty mt-2">当前筛选下没有连续性记录。</div>}
                        </details>;
                      })() : null}
                      {contactSheetUrl ? <div id="continuity-contact-sheet" className="mb-3 rounded-md border p-2" style={{borderColor: 'var(--line)'}}><div className="mb-2 flex items-center gap-2"><span className="field-label">镜头联系表</span><span className="badge ml-auto">{contactSheet?.frames ?? 0} 帧</span></div><img src={contactSheetUrl} alt="镜头联系表" className="max-h-[520px] w-full rounded object-contain" /></div> : null}
                    </div>
                    </details>
                      <button type="button" className="btn" onClick={() => {storyboardChecksTriggerRef.current?.scrollIntoView({block: 'nearest'});storyboardChecksTriggerRef.current?.focus();}}>返回分镜</button>
                    </div>
                  </Card>
                ) : null}

                {activeTab === 'assets' ? (
                  <Card title={`素材 · ${asArray(editing.items).length}`} icon={Box} actions={<button type="button" className="btn" onClick={() => addArrayItem('items', {id: `asset-${asArray(editing.items).length + 1}`, type: 'image', path: '', source: 'generated', license: '', sha256: '', status: 'draft', character_id: '', scene_id: '', provider: '', model: '', prompt: '', seed: '', reference_assets: [], tags: []})}><Plus size={11} />添加素材</button>}>
                    {asArray(editing.items).length ? <div className="grid gap-3 md:grid-cols-2">{asArray(editing.items).map((asset: any, index: number) => (
                      <div key={index} className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                        <div className="mb-2 flex items-center gap-2"><span className="badge">{asText(asset.type) || 'asset'}</span><span className="truncate text-[11px] font-semibold">{asText(asset.id) || `asset${index + 1}`}</span><span className="badge ml-auto">{asText(asset.status) || 'draft'}</span><button type="button" className="icon-btn" onClick={() => removeArrayItem('items', index)}><Trash2 size={12} /></button></div>
                        <div className="grid gap-2 sm:grid-cols-2">
                          <Field label="类型" value={asText(asset.type)} onChange={(value) => patchArray('items', index, 'type', value)} placeholder="character_ref / location_ref / image / voice" />
                          <div className="sm:col-span-2"><Field label="路径" value={asText(asset.path)} onChange={(value) => patchArray('items', index, 'path', value)} mono /></div>
                          <Field label="来源" value={asText(asset.source)} onChange={(value) => patchArray('items', index, 'source', value)} />
                          <Field label="许可证" value={asText(asset.license)} onChange={(value) => patchArray('items', index, 'license', value)} />
                        </div>
                        <details className="creative-support mt-3"><summary>关联与生成参数</summary><div className="grid gap-2 sm:grid-cols-2 p-3">
                          <Field label="资产 ID" value={asText(asset.id)} onChange={(value) => patchArray('items', index, 'id', value)} />
                          <Field label="角色编号" value={asText(asset.character_id)} onChange={(value) => patchArray('items', index, 'character_id', value)} />
                          <Field label="场景编号" value={asText(asset.scene_id)} onChange={(value) => patchArray('items', index, 'scene_id', value)} />
                          <Field label="生成服务" value={asText(asset.provider)} onChange={(value) => patchArray('items', index, 'provider', value)} />
                          <Field label="模型" value={asText(asset.model)} onChange={(value) => patchArray('items', index, 'model', value)} />
                          <Field label="随机种子" value={asText(asset.seed)} onChange={(value) => patchArray('items', index, 'seed', value)} />
                          <Field label="状态" value={asText(asset.status)} onChange={(value) => patchArray('items', index, 'status', value)} />
                          <div className="sm:col-span-2"><Field label="生成描述" value={asText(asset.prompt)} onChange={(value) => patchArray('items', index, 'prompt', value)} textarea rows={3} /></div>
                          <div className="sm:col-span-2"><Field label="参考素材（逗号分隔）" value={asArray(asset.reference_assets).join(', ')} onChange={(value) => patchArray('items', index, 'reference_assets', value.split(',').map((item) => item.trim()).filter(Boolean))} /></div>
                        </div></details>
                      </div>
                    ))}</div> : <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>还没有参考素材。角色参考图、场景图和声音包都应在这里登记。</div>}
                  </Card>
                ) : null}

                {activeTab === 'asset_anchors' ? (
                  <div className="space-y-3">
                    <Card title={`资产锚点 · ${draftAnchorItems.length}`} icon={Target} actions={<button type="button" className="btn" onClick={() => addArrayItem('items', {id: `anchor-${draftAnchorItems.length + 1}`, anchor_type: 'character', name: '', status: 'draft', canonical_asset_ids: [], source_manifest_ref: '', continuity_key: '', constraints: {must_keep: [], avoid: [], continuity_rules: []}, expires_at: '', notes: ''})}><Plus size={11} />添加锚点</button>}>
                      <div className="mb-3 rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                        <div className="text-[11px] font-semibold">让角色、地点、道具和风格跨镜头保持一致</div>
                        <div className="mt-1 text-[10px] leading-5" style={{color: 'var(--fg-dim)'}}>文件在“素材”里管理；这里记录不能漂移的特征、来源和失效时间。草稿可以先写，标为“已确认”或“锁定”时会检查标准素材与来源。</div>
                        <div className="mt-2 flex flex-wrap gap-1">
                          {['character', 'location', 'prop', 'style'].map((type) => <span key={type} className="badge">{({character: '角色', location: '地点', prop: '道具', style: '风格'} as Record<string, string>)[type]} {draftAnchorItems.filter((anchor: any) => asText(anchor.anchor_type) === type).length}</span>)}
                        </div>
                      </div>
                      {draftAnchorItems.length ? <div className="space-y-3">{draftAnchorItems.map((anchor: any, index: number) => {
                        const constraints = asRecord(anchor.constraints);
                        const canonicalIDs = asArray(anchor.canonical_asset_ids).map(asText).filter(Boolean);
                        const invalidAssetIDs = canonicalIDs.filter((assetID: string) => !draftAssetItems.some((asset: any) => asText(asset.id) === assetID));
                        const linkedShots = draftShots.filter((shot: any) => asArray(shot.anchor_ids).map(asText).includes(asText(anchor.id))).length;
                        const approved = ['approved', 'locked'].includes(asText(anchor.status));
                        const needsAttention = approved && (!canonicalIDs.length || !asText(anchor.source_manifest_ref).trim() || !asArray(constraints.must_keep).length);
                        return <div key={`${asText(anchor.id)}-${index}`} className="rounded-lg border p-3" style={{borderColor: needsAttention ? 'var(--warn)' : 'var(--line)', background: 'var(--ink-950)'}}>
                          <div className="mb-3 flex flex-wrap items-center gap-2">
                            <span className="badge" style={{color: 'var(--accent)'}}>{({character: '角色', location: '地点', prop: '道具', style: '风格'} as Record<string, string>)[asText(anchor.anchor_type)] ?? '锚点'}</span>
                            <span className="text-[11px] font-semibold">{asText(anchor.name) || '未命名锚点'}</span>
                            <span className="badge">{linkedShots} 个镜头使用</span>
                            {needsAttention ? <span className="badge" style={{color: 'var(--warn)'}}>确认前需补全</span> : null}
                            <button type="button" className="icon-btn ml-auto" title="删除锚点" onClick={() => removeArrayItem('items', index)}><Trash2 size={12} /></button>
                          </div>
                          <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
                            <Field label="锚点 ID" value={asText(anchor.id)} onChange={(value) => patchArray('items', index, 'id', value)} placeholder="anchor-worker" />
                            <Field label="名称" value={asText(anchor.name)} onChange={(value) => patchArray('items', index, 'name', value)} placeholder="皖北务工者" />
                            <SelectField label="类型" value={asText(anchor.anchor_type) || 'character'} onChange={(value) => patchArray('items', index, 'anchor_type', value)} options={[{value: 'character', label: '角色'}, {value: 'location', label: '地点'}, {value: 'prop', label: '道具'}, {value: 'style', label: '风格'}]} />
                            <SelectField label="状态" value={asText(anchor.status) || 'draft'} onChange={(value) => patchArray('items', index, 'status', value)} options={[{value: 'draft', label: '草稿'}, {value: 'approved', label: '已确认'}, {value: 'locked', label: '锁定'}]} />
                            <Field label="连续性键" value={asText(anchor.continuity_key)} onChange={(value) => patchArray('items', index, 'continuity_key', value)} placeholder="同一角色跨集复用同一个键" />
                            <Field label="来源台账" value={asText(anchor.source_manifest_ref)} onChange={(value) => patchArray('items', index, 'source_manifest_ref', value)} placeholder="SourceManifest ID 或相对路径" />
                            <Field label="失效时间" value={asText(anchor.expires_at)} onChange={(value) => patchArray('items', index, 'expires_at', value)} placeholder="2026-12-31T23:59:59+08:00" />
                            <div className="flex items-end"><span className="badge" style={{color: canonicalIDs.length ? 'var(--ok)' : 'var(--fg-dim)'}}>{canonicalIDs.length ? `已关联 ${canonicalIDs.length} 个标准素材` : '尚未关联标准素材'}</span></div>
                            <div className="sm:col-span-2 xl:col-span-4">
                              <span className="field-label">标准素材</span>
                              <div className="flex flex-wrap gap-2 rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                                {draftAssetItems.length ? draftAssetItems.map((asset: any, assetIndex: number) => {
                                  const assetID = asText(asset.id);
                                  return <label key={`${assetID}-${assetIndex}`} className="flex items-center gap-1 rounded px-2 py-1 text-[10px]" style={{background: 'var(--ink-900)', color: 'var(--fg-muted)'}}>
                                    <input type="checkbox" checked={canonicalIDs.includes(assetID)} onChange={(event) => patchArray('items', index, 'canonical_asset_ids', event.target.checked ? [...canonicalIDs, assetID] : canonicalIDs.filter((id: string) => id !== assetID))} />
                                    {assetID || `素材 ${assetIndex + 1}`} · {asText(asset.type) || '未分类'}
                                  </label>;
                                }) : <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>先在“素材”里登记参考图或媒体，再回来关联。</span>}
                              </div>
                              {invalidAssetIDs.length ? <div className="mt-1 text-[9.5px]" style={{color: 'var(--err)'}}>失效素材：{invalidAssetIDs.join('、')}</div> : null}
                            </div>
                            <div className="sm:col-span-2"><Field label="必须保持" value={asArray(constraints.must_keep).join('\n')} onChange={(value) => patchNestedObject('items', index, 'constraints', 'must_keep', value.split('\n').map((item) => item.trim()).filter(Boolean))} textarea rows={3} placeholder="每行一条，例如：短寸头、深灰外套、右手旧表" /></div>
                            <div className="sm:col-span-2"><Field label="避免出现" value={asArray(constraints.avoid).join('\n')} onChange={(value) => patchNestedObject('items', index, 'constraints', 'avoid', value.split('\n').map((item) => item.trim()).filter(Boolean))} textarea rows={3} placeholder="每行一条，例如：城市潮牌、明显妆造、发色漂染" /></div>
                            <div className="sm:col-span-2"><Field label="连续性规则" value={asArray(constraints.continuity_rules).join('\n')} onChange={(value) => patchNestedObject('items', index, 'constraints', 'continuity_rules', value.split('\n').map((item) => item.trim()).filter(Boolean))} textarea rows={2} placeholder="每行一条，例如：同一场戏内围巾始终在左肩" /></div>
                            <div className="sm:col-span-2"><Field label="备注" value={asText(anchor.notes)} onChange={(value) => patchArray('items', index, 'notes', value)} textarea rows={2} placeholder="给创作或生成环节的补充说明" /></div>
                          </div>
                        </div>;
                      })}</div> : <div className="rounded-md border p-4 text-center text-[11px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>还没有资产锚点。先添加一个角色或地点，写下跨镜头必须保持一致的特征。</div>}
                    </Card>
                    <Card title="锚点怎么用" icon={GitBranch}>
                      <div className="grid gap-2 md:grid-cols-3">
                        <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="text-[10.5px] font-semibold">1 · 先定标准</div><div className="mt-1 text-[10px] leading-5" style={{color: 'var(--fg-dim)'}}>从素材中选出参考图，写清必须保持的特征。</div></div>
                        <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="text-[10.5px] font-semibold">2 · 再关联镜头</div><div className="mt-1 text-[10px] leading-5" style={{color: 'var(--fg-dim)'}}>在分镜镜头中填写锚点 ID，画布会自动显示引用关系。</div></div>
                        <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="text-[10.5px] font-semibold">3 · 确认后复用</div><div className="mt-1 text-[10px] leading-5" style={{color: 'var(--fg-dim)'}}>来源和标准素材齐备后再确认，后续镜头和跨集创作可继续使用。</div></div>
                      </div>
                    </Card>
                  </div>
                ) : null}

                {activeTab === 'production' ? (
                  <div className="space-y-3">
                    {activeCreativePath ? <div className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                      <div className="flex flex-wrap items-center gap-2"><span className="text-[11px] font-semibold">创作路径</span><span className="badge">{activeCreativePath.label}</span><span className="badge">预设 {asText(asRecord(detail?.brief).creative_path_preset_version) || '1.0.0'}</span></div>
                      <div className="mt-1 text-[11px] leading-5" style={{color: 'var(--fg-muted)'}}>{activeCreativePath.description}。路径只提供推荐配置，不替代工作流绑定或审批事实。</div>
                      {(() => {
                        const evidence = crossTypeEvidenceFor(activeCreativePath.id);
                        const readiness = crossTypeReadinessSummary(activeCreativePath.id);
                        if (!evidence) return null;
                        return <details className="mt-2 rounded-md border p-2" data-cross-type-readiness={activeCreativePath.id} open style={{borderColor: 'var(--line)'}}>
                          <summary className="cursor-pointer text-[10.5px] font-medium" style={{color: readiness.tone === 'warn' ? 'var(--warn)' : readiness.tone === 'ok' ? 'var(--ok)' : 'var(--fg-dim)'}}>{readiness.label} · 查看跨类型证据</summary>
                          <div className="mt-2 grid gap-2 text-[10px] leading-4 sm:grid-cols-2">
                            <div><span style={{color:'var(--fg-dim)'}}>共用能力：</span>{evidence.sharedCapabilities.join(' · ')}</div>
                            <div><span style={{color:'var(--fg-dim)'}}>专属对象：</span>{evidence.exclusiveObjects.join(' · ')}</div>
                            <div><span style={{color:'var(--fg-dim)'}}>技术证据：</span>{evidence.technicalEvidence.join(' · ')}</div>
                            <div><span style={{color:'var(--fg-dim)'}}>真实样本：</span>{evidence.sampleEvidence.join(' · ')}</div>
                          </div>
                          <div className="mt-2 rounded border px-2 py-1.5" style={{borderColor:'rgba(230,189,62,.3)', color:'var(--warn)'}}>仍需人工或真实业务确认：{evidence.remaining.join(' · ')}</div>
                        </details>;
                      })()}
                    </div> : null}
                    <div className="grid gap-3 md:grid-cols-2">
                      <Field label="制作模式" value={asText(editing.mode)} onChange={(value) => patch('mode', value)} placeholder="code / template" />
                      <Field label="渲染器" value={asText(editing.renderer)} onChange={(value) => patch('renderer', value)} />
                      <Field label="风格" value={asText(editing.style_pack)} onChange={(value) => patch('style_pack', value)} />
                      <Field label="风格版本" value={asText(editing.style_version)} onChange={(value) => patch('style_version', value)} />
                      <Field label="时长（秒）" value={asText(editing.duration_seconds)} onChange={(value) => patch('duration_seconds', Number(value) || 0)} />
                      <Field label="画幅" value={asText(editing.aspect)} onChange={(value) => patch('aspect', value)} />
                      <Field label="平台" value={asText(editing.platform)} onChange={(value) => patch('platform', value)} />
                      <Field label="交付检查（逗号分隔）" value={asArray(editing.quality_gates).join(', ')} onChange={(value) => patch('quality_gates', value.split(',').map((item) => item.trim()).filter(Boolean))} />
                    </div>
                    <AudioPanel
                      workspace={workspace}
                      creativeId={detail.id}
                      projectId={asText(detail.links?.project_id)}
                      durationSeconds={Number(draftProduction.duration_seconds) || 72}
                      onNotice={setNotice}
                      onError={setError}
                    />
                    <Card title="生成能力" icon={Bot} actions={<button type="button" className="btn h-8" onClick={() => void loadProviderList()}>刷新状态</button>}>
                      {providerList ? <div className="flex flex-wrap gap-2">
                        {asArray(providerList.items).map((item: any) => <div key={asText(item.capability)} className="rounded-lg border p-2.5" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                          <div className="flex items-center gap-2"><span className="text-[13px] font-semibold">{capabilityLabel(asText(item.capability))}</span><span className="badge ml-auto">{providerStatusLabel(asText(item.status))}</span></div>
                          <div className="mt-1 text-[12px]" style={{color: 'var(--fg-dim)'}}>{providerAvailabilityLabel(asText(item.availability))} · {licenseStatusLabel(asText(item.license_status))}</div>
                          <div className="mt-1 text-[12px]" style={{color: 'var(--fg-muted)'}}>{asText(item.recommended)}</div>
                        </div>)}
                      </div> : <div className="text-[12px]" style={{color: 'var(--fg-dim)'}}>尚未读取生成能力。</div>}
                    </Card>
                    <Card title={asText(editing.mode) === 'code' ? '代码动画参数' : '制作数据'} icon={Sparkles}>
                      {asText(editing.mode) === 'code' ? <div className="creative-code-inspector">
                        <dl><dt>模板</dt><dd>{asText(editing.style_pack) || '—'} @ {asText(editing.style_version) || '—'}</dd><dt>入口</dt><dd>{asText(asRecord(editing.code).entry) || asText(editing.entry) || 'render.mjs'}</dd><dt>渲染器</dt><dd>{asText(editing.renderer) || '—'}</dd><dt>动效</dt><dd>{asText(asRecord(editing.animation).entrance) || 'rise-stagger'} · {asText(asRecord(editing.animation).camera) || 'slow-push'}</dd></dl>
                        <div className="creative-draft-items">{asArray(asRecord(editing.data).items).map((entry: any, index: number) => <div key={`${asText(entry.name)}-${index}`}><strong>{asText(entry.name) || `数据 ${index + 1}`}</strong><span>{asText(entry.value)} {asText(asRecord(editing.data).unit)}</span></div>)}</div>
                        <small>{asText(asRecord(editing.data).source) || '来源待核对'}</small>
                      </div> : <div className="text-[11px] leading-5" style={{color: 'var(--fg-muted)'}}>
                        <div>title · {asText((editing.data as any)?.title)}</div>
                        <div>scenes · {asArray((editing.data as any)?.scenes).length} 个</div>
                        <div>source · {asText((editing.data as any)?.source)}</div>
                      </div>}
                      <div className="mt-2 text-[10px]" style={{color: 'var(--fg-dim)'}}>制作内容由 AI 计划生成；代码动画只使用受控模板与参数，不执行任意代码。</div>
                    </Card>
                  </div>
                ) : null}
              </>
              </div>
            )}
            </div>
            </div>
          </main>

          {inspectorOpen ? <aside ref={inspectorPanelRef} id="creative-right-inspector" className="studio-inspector" aria-label="创作检查" tabIndex={-1} style={{gridColumn: '3'}}>
            <div className="border-b p-3" style={{borderColor: 'var(--line)'}}>
              <div className="flex items-center gap-2"><ShieldCheck size={13} style={{color: 'var(--accent)'}} /><span className="text-[11px] font-semibold">创作检查</span></div>
              <div className="mt-1 text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>结构、来源与版本。</div>
            </div>
            <div className="inspector-tabs" role="tablist" aria-label="检查内容">
              {INSPECTOR_TABS.map((tab) => (
                <button
                  key={tab.id}
                  id={`creative-inspector-tab-${tab.id}`}
                  type="button"
                  role="tab"
                  className="inspector-tab"
                  aria-selected={inspectorTab === tab.id}
                  aria-controls="creative-inspector-panel"
                  tabIndex={inspectorTab === tab.id ? 0 : -1}
                  data-active={inspectorTab === tab.id}
                  onClick={() => selectInspectorTab(tab.id)}
                  onKeyDown={(event) => handleInspectorTabKeyDown(event, tab.id)}
                >{tab.label}</button>
              ))}
            </div>
            <div id="creative-inspector-panel" role="tabpanel" aria-labelledby={`creative-inspector-tab-${inspectorTab}`} tabIndex={0} className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3">
              {inspectorTab === 'logic' ? (
                <>
                  <Card title="流程摘要" icon={GitBranch}>
                    <div className="space-y-1.5 text-[10.5px]" style={{color: 'var(--fg-muted)'}}>
                      <div className="kv"><dt>资料 → 脚本</dt><dd>{draftClaims.length} 条事实 · {draftSources.length} 个来源 → {draftBeats.length} 段脚本</dd></div>
                      <div className="kv"><dt>脚本 → 分镜</dt><dd>{draftBeats.length} 段脚本 · {beatDuration}s → {draftShots.length} 个镜头</dd></div>
                      <div className="kv"><dt>分镜 → 场景</dt><dd>{draftShots.length} 个镜头 → {sceneCount} 个场景</dd></div>
                      <div className="kv"><dt>制作</dt><dd className="truncate">{asText(draftProduction.style_pack) || '未选择风格'}{asText(draftProduction.style_version) ? ` · 版本 ${asText(draftProduction.style_version)}` : ''}</dd></div>
                    </div>
                  </Card>
                  <Card title="镜头能力" icon={Clapperboard}>
                    <div className="space-y-1.5 text-[10.5px]" style={{color: 'var(--fg-muted)'}}>
                      <div className="kv"><dt>程序化</dt><dd>{draftShots.filter((shot: any) => !asText(shot.provider) || asText(shot.provider).startsWith('programmatic.')).length}</dd></div>
                      <div className="kv"><dt>AI 图片</dt><dd>{draftShots.filter((shot: any) => asText(shot.provider) === 'ai.image').length}</dd></div>
                      <div className="kv"><dt>AI 视频</dt><dd>{draftShots.filter((shot: any) => asText(shot.provider) === 'ai.video').length}</dd></div>
                      <div className="kv"><dt>缺画面描述</dt><dd>{draftShots.filter((shot: any) => (asText(shot.provider) === 'ai.image' || asText(shot.provider) === 'ai.video') && !asText(shot.prompt)).length}</dd></div>
                      <div className="kv"><dt>图片生成方式</dt><dd>AI 图片</dd></div>
                      <div className="kv"><dt>视频生成方式</dt><dd>AI 视频</dd></div>
                    </div>
                  </Card>
                  <Card title="待处理问题" icon={AlertTriangle}>
                    <div className="space-y-1.5">
                      {logicRisks.length ? logicRisks.slice(0, 8).map((risk, index) => (
                        <div key={`${risk.code}-${index}`} className="flex gap-2 text-[10.5px] leading-4">
                          <span style={{color: risk.level === 'error' ? 'var(--err)' : 'var(--warn)'}}>●</span>
                          <span style={{color: 'var(--fg-muted)'}}>{risk.text}</span>
                        </div>
                      )) : <div className="text-[10.5px]" style={{color: 'var(--ok)'}}>没有发现明显问题。</div>}
                    </div>
                  </Card>
                </>
              ) : null}

              {inspectorTab === 'sources' ? (
                <>
                  <Card title={`来源 · ${draftSources.length}`} icon={Link2}>
                    <div className="space-y-2">
                      {draftSources.map((source: any, index: number) => (
                        <div key={index} className="rounded-md border p-2 text-[10.5px] leading-4" style={{borderColor: 'var(--line)'}}>
                          <div style={{color: 'var(--fg-muted)'}}>{asText(source.publisher)} · {asText(source.title)}</div>
                          {source.url ? <a href={asText(source.url)} target="_blank" rel="noreferrer" className="break-all" style={{color: 'var(--accent)'}}>{asText(source.url)}</a> : <div style={{color: 'var(--warn)'}}>缺少 URL</div>}
                        </div>
                      ))}
                      {!draftSources.length ? <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>还没有来源。发布前必须补齐。</div> : null}
                      {sourceCoverageView.reusedUrls.length ? <div className="mt-2 space-y-1 border-t pt-2 text-[10px] leading-4" style={{borderColor: 'var(--line)', color: 'var(--warn)'}}>{sourceCoverageView.reusedUrls.map((item) => <div key={item.url}>同一链接被 {item.sourceIds.join('、')} 复用；请确认是否应合并来源或补充独立链接。<div className="break-all" style={{color: 'var(--fg-dim)'}}>{item.url}</div></div>)}</div> : null}
                      {sourceCoverageView.orphanSourceIds.length ? <div className="mt-2 text-[10px]" style={{color: 'var(--warn)'}}>未支撑任何事实：{sourceCoverageView.orphanSourceIds.join('、')}</div> : null}
                    </div>
                  </Card>
                  <Card title={`来源覆盖 · ${draftClaims.length - claimsWithoutEvidence.length}/${draftClaims.length}`} icon={FlaskConical}>
                    <div className="space-y-1.5">
                      {!draftClaims.length ? <div className="text-[12px]" style={{color: 'var(--fg-muted)'}}>尚无事实主张，不代表事实检查已通过。</div> : claimsWithoutEvidence.length ? claimsWithoutEvidence.map((claim: any, index: number) => <div key={index} className="text-[10.5px] leading-4" style={{color: 'var(--warn)'}}>· {asText(claim.text) || asText(claim.id)}</div>) : <div className="text-[10.5px]" style={{color: 'var(--ok)'}}>所有事实都已关联来源。</div>}
                    </div>
                  </Card>
                  <Card title={`事实到脚本 · ${factCoverageView.linkedBeats}/${factCoverageView.rows.length}`} icon={BookOpen}>
                    <div className="space-y-2">
                      <div className="text-[10px] leading-4" style={{color: factCoverageView.unlinkedBeats || factCoverageView.missingClaimRefs ? 'var(--warn)' : 'var(--ok)'}}>
                        {!factCoverageView.applicable ? '原创剧情无需逐段绑定事实；涉及真实人物、数据或引用时，请关联依据。' : factCoverageView.unlinkedBeats ? `${factCoverageView.unlinkedBeats} 个需核对段落尚未绑定事实` : '需核对段落的事实关联已齐备'}
                        {factCoverageView.missingClaimRefs ? ` · ${factCoverageView.missingClaimRefs} 个事实引用不存在` : ''}
                      </div>
                      {factCoverageView.requiredRows.map((row) => {
                        const draftRefs = claimLinkDrafts[row.beatId] ?? row.claimIds;
                        return <div key={row.beatId || `beat-${row.beat?.id}`} className="rounded-md border p-2 text-[10px] leading-4" style={{borderColor: row.resolvedClaims.length && !row.missingClaimIds.length ? 'rgba(70,180,130,.3)' : 'rgba(240,190,90,.3)'}}>
                          <div className="flex items-center gap-2"><span className="badge">{row.beatId || '未编号'}</span><span className="min-w-0 flex-1 truncate" style={{color: 'var(--fg-muted)'}}>{asText(row.beat?.on_screen_text || row.beat?.narration) || '段落文案待补'}</span><span style={{color: row.resolvedClaims.length && !row.missingClaimIds.length ? 'var(--ok)' : 'var(--warn)'}}>{row.resolvedClaims.length ? `${row.resolvedClaims.length} 条事实` : '未绑定事实'}</span></div>
                          <div className="mt-1 flex flex-wrap gap-1">{row.claimIds.length ? row.claimIds.map((claimId) => <span key={claimId} className="badge" style={{color: row.missingClaimIds.includes(claimId) ? 'var(--err)' : 'var(--fg-muted)'}}>{claimId}{row.missingClaimIds.includes(claimId) ? ' · 不存在' : ''}</span>) : <span style={{color: 'var(--warn)'}}>尚未关联事实</span>}</div>
                          {draftClaims.length ? <div className="mt-2 grid gap-1.5">
                            <div className="flex flex-wrap gap-1">{draftClaims.map((claim: any) => { const claimID = asText(claim.id); const checked = draftRefs.includes(claimID); return <label key={claimID} className="flex max-w-full cursor-pointer items-start gap-1 rounded border px-1.5 py-1" style={{borderColor: checked ? 'rgba(70,180,130,.35)' : 'var(--line)', color: checked ? 'var(--fg)' : 'var(--fg-dim)'}}><input type="checkbox" checked={checked} onChange={(event) => setClaimLinkDrafts((current) => ({...current, [row.beatId]: event.target.checked ? Array.from(new Set([...draftRefs, claimID])) : draftRefs.filter((id) => id !== claimID)}))} /><span className="break-words">{claimID} · {asText(claim.text) || '事实待补'}</span></label>; })}</div>
                            <button type="button" className="btn h-7 justify-self-start" disabled={!row.beatId || claimLinkBusy === row.beatId || JSON.stringify([...draftRefs].sort()) === JSON.stringify([...row.claimIds].sort())} onClick={() => void saveReviewBeatClaims(row.beatId, draftRefs)}>{claimLinkBusy === row.beatId ? <Loader2 size={11} className="animate-spin" /> : <Link2 size={11} />}保存事实关联</button>
                          </div> : null}
                          <div className="mt-1 break-all" style={{color: 'var(--fg-dim)'}}>{row.shotId ? `对应分镜 ${row.shotId}` : '尚未找到对应分镜'}</div>
                        </div>;
                      })}
                    </div>
                  </Card>
                </>
              ) : null}

              {inspectorTab === 'versions' ? (
                <>
                  <Card title="检查与确认" icon={ShieldCheck}>
                    <div className="space-y-2">
                      <div className="text-[11px]" style={{color: validation?.valid ? 'var(--ok)' : validation ? 'var(--err)' : 'var(--fg-dim)'}}>{validation ? (validation.valid ? '检查通过' : `${validation.issues?.length ?? 0} 个问题`) : '尚未校验'}</div>
                      {validation?.issues?.length ? <div className="space-y-1">{validation.issues.slice(0, 6).map((issue, index) => <div key={index} className="text-[10px] leading-4" style={{color: 'var(--warn)'}}>{issue.code} · {issue.message}</div>)}</div> : null}
                    </div>
                  </Card>
                  <Card title="溯源" icon={History}>
                    <dl className="space-y-1 text-[10.5px]">
                      <div className="kv"><dt>当前版本</dt><dd>{revisionLabel(detail?.revision)}</dd></div>
                      <div className="kv"><dt>确认版本</dt><dd>{detail?.approval?.approved_revision ? `第 ${detail.approval.approved_revision} 版` : '—'}</dd></div>
                      <div className="kv"><dt>视频项目</dt><dd>{detail?.links?.project_id ? '已创建' : '—'}</dd></div>
                    </dl>
                    <div className="mt-2 text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>修改任一区块都会生成新版本并清除确认；已生成的项目不会自动跟随新版本。</div>
                  </Card>
                  <Card title="视频项目与导出" icon={Clapperboard}>
                    {detail?.links?.project_id ? (
                      <dl className="space-y-1 text-[10.5px]">
                        <div className="kv"><dt>视频项目</dt><dd>已创建</dd></div>
                        <div className="kv"><dt>最新成片</dt><dd>{latestVideo ? `${latestVideo.quality_status ? humanizeQualityStatus(latestVideo.quality_status) : '待检查'} · ${Math.round((latestVideo.size || 0) / 1024)} KB` : '尚未生成'}</dd></div>
                        <div className="kv"><dt>导出文件</dt><dd>{videoArtifacts.length} 个视频 / {projectArtifacts.length} 个导出文件</dd></div>
                      </dl>
                    ) : <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>创作稿尚未生成项目。</div>}
                  </Card>
                </>
              ) : null}

              {inspectorTab === 'plan' ? (
                <Card title="镜头安排" icon={Clapperboard} actions={<button type="button" className="btn" onClick={() => void loadTimelinePlan()} disabled={planBusy}>{planBusy ? <Loader2 size={11} className="animate-spin" /> : <RefreshCw size={11} />}刷新</button>}>
                  {timelinePlan ? (
                    <div className="space-y-2">
                      <div className="kv"><dt>状态</dt><dd style={{color: timelinePlan.state === 'ready' ? 'var(--ok)' : 'var(--warn)'}}>{shotPlanStatusLabel(asText(timelinePlan.state))}</dd></div>
                      <div className="kv"><dt>镜头</dt><dd>{timelinePlan.shots.length}</dd></div>
                      <div className="kv"><dt>总时长</dt><dd>{timelinePlan.duration_seconds}s / {timelinePlan.target_duration_seconds || '—'}s</dd></div>
                      <div className="space-y-1.5">
                        {timelinePlan.shots.map((shot) => (
                          <div key={shot.id} className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                            <div className="flex flex-wrap items-center gap-1">
                              <span className="badge">{shot.id}</span>
                              <span className="badge badge-accent">{shot.provider_name || shot.provider}</span>
                              <span className="badge">{shotPlanStatusLabel(asText(shot.status))}</span>
                              <span className="ml-auto text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{shot.duration_seconds}s</span>
                            </div>
                            <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>{shot.technique || '默认方式'}</div>
                            {shot.prompt ? <div className="mt-1 text-[10px]" style={{color: 'var(--fg-muted)'}}>{shot.prompt}</div> : null}
                          </div>
                        ))}
                      </div>
                      {timelinePlan.blockers.length ? <div className="space-y-1">{timelinePlan.blockers.map((blocker, index) => <details key={index} className="text-[10px]" style={{color: 'var(--err)'}}><summary className="cursor-pointer">必须修改 · {blocker.message}</summary><span className="break-all">诊断代码：{blocker.code}</span></details>)}</div> : null}
                      {timelinePlan.warnings.length ? <div className="space-y-1">{timelinePlan.warnings.map((warning, index) => <details key={index} className="text-[10px]" style={{color: 'var(--warn)'}}><summary className="cursor-pointer">风险提示 · {warning.message}</summary><span className="break-all">诊断代码：{warning.code}</span></details>)}</div> : null}
                    </div>
                  ) : <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>点击刷新编译镜头生成计划。</div>}
                </Card>
              ) : null}
            </div>
            <div className="border-t p-3" style={{borderColor: 'var(--line)'}}>
              <div className="flex flex-wrap gap-1">
                <button type="button" className="btn flex-1 whitespace-nowrap" onClick={() => void validate()} disabled={busy || !detail}><ShieldCheck size={11} />检查创作稿</button>
                <button type="button" className="btn flex-1 whitespace-nowrap" onClick={() => void approve()} disabled={busy || !detail || detail.status === 'materialized'}><CheckCircle2 size={11} />确认定稿</button>
                <button type="button" className="btn btn-primary flex-1 whitespace-nowrap" onClick={() => void materialize()} disabled={busy || detail?.status !== 'approved'}><ArrowRight size={11} />进入项目</button>
              </div>
            </div>
          </aside> : null}

        {activeShot && editingShotIndex !== null ? (
          <div className="fixed inset-0 z-[60] flex items-center justify-center p-4" style={{background: 'rgba(0,0,0,.62)'}} data-shot-editor-overlay>
            <div ref={shotEditorDialogRef} role="dialog" aria-modal={shotEditorForeground || undefined} aria-labelledby="shot-editor-title" className="flex max-h-full w-full max-w-[760px] flex-col overflow-hidden rounded-xl" style={{background: 'var(--ink-900)', border: '1px solid var(--line)'}}>
              <header className="flex flex-wrap items-center gap-2 border-b px-4 py-3" style={{borderColor: 'var(--line)'}}>
                <Clapperboard size={14} style={{color: 'var(--accent)'}} />
                <span id="shot-editor-title" className="text-[13px] font-semibold">镜头 {editingShotIndex + 1} / {totalShots}</span>
                {taskActionNotice?.shotId === activeShotID ? <span className="badge" data-task-action-arrived={taskActionNotice.action} style={{color:'var(--accent)', borderColor:'var(--accent-line)'}}>{taskActionNotice.action === 'wait' ? '已定位到取消任务' : taskActionNotice.action === 'retry' ? '已定位到重新提交' : '已定位到归档操作'}</span> : null}
                <div className="ml-auto flex items-center gap-1">
                  <button type="button" className="btn" onClick={() => setEditingShotIndex(Math.max(0, editingShotIndex - 1))} disabled={editingShotIndex <= 0}><ChevronUp size={11} />上一个</button>
                  <button type="button" className="btn" onClick={() => setEditingShotIndex(Math.min(totalShots - 1, editingShotIndex + 1))} disabled={editingShotIndex >= totalShots - 1}>下一个<ChevronDown size={11} /></button>
                  <button type="button" className="icon-btn" aria-label="关闭镜头编辑" onClick={closeShotEditor}><X size={14} /></button>
                </div>
              </header>
              <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-4" data-shot-editor-body>
                <div className="flex items-center gap-2">
                  <button type="button" className="btn" disabled={dirty || busy || !detail} onClick={() => setCreationLibraryTab('shot_template')}>选择镜头模板</button>
                  {activeShot.creation_asset ? <span className="badge">{asText(activeShot.creation_asset.id)} · {asText(activeShot.creation_asset.version)}</span> : null}
                </div>
                <div className="grid gap-3 md:grid-cols-[1fr_110px_100px]">
                  <Field label="镜头编号" value={asText(activeShot.id)} onChange={(value) => patchArray('shots', editingShotIndex, 'id', value)} />
                  <Field label="镜头类型" value={asText(activeShot.shot)} onChange={(value) => patchArray('shots', editingShotIndex, 'shot', value)} />
                  <Field label="时长（秒）" value={asText(activeShot.duration_seconds)} onChange={(value) => patchArray('shots', editingShotIndex, 'duration_seconds', Number(value) || 0)} />
                </div>
                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="对应脚本段落" value={asText(activeShot.beat_id)} onChange={(value) => patchArray('shots', editingShotIndex, 'beat_id', value)} />
                  <label className="block min-w-0"><span className="field-label">所属场景</span><select className="field-input" value={asText(activeShot.scene_id)} onChange={(event) => patchArray('shots', editingShotIndex, 'scene_id', event.target.value)}><option value="">未关联场景</option>{draftSceneItems.map((scene: any, sceneIndex: number) => <option key={asText(scene.id) || sceneIndex} value={asText(scene.id)}>{sceneIndex + 1}. {asText(scene.location) || '未命名场景'}</option>)}</select></label>
                </div>
                <div className="grid gap-3 md:grid-cols-2">
                  <label className="block min-w-0"><span className="field-label">状态</span><select className="field-input" value={asText(activeShot.status) || 'planned'} onChange={(event) => patchArray('shots', editingShotIndex, 'status', event.target.value)}><option value="planned">待生成</option><option value="generating">生成中</option><option value="ready">可生成</option><option value="generated">已生成</option><option value="blocked">需要处理</option></select></label>
                  <Field label="技法" value={asText(activeShot.technique)} onChange={(value) => patchArray('shots', editingShotIndex, 'technique', value)} placeholder="hand-drawn / cinematic / whiteboard" />
                </div>
                <div className="grid gap-3 md:grid-cols-2">
                  <label className="block">
                    <span className="field-label">生成方式</span>
                    <select className="field-input" value={asText(activeShot.provider)} onChange={(event) => patchArray('shots', editingShotIndex, 'provider', event.target.value)}>
                      <option value="">默认（程序化）</option>
                      {asText(activeShot.provider) && !activeShotProvider ? <option value={asText(activeShot.provider)}>{asText(activeShot.provider)}（当前不可用）</option> : null}
                      {providers.map((provider) => <option key={provider.id} value={provider.id}>{providerLabel(provider)}</option>)}
                    </select>
                  </label>
                </div>
                {activeShotProvider && activeShotProvider.source === 'external' && !activeShotProvider.available ? <div className="text-[10px]" style={{color: 'var(--warn)'}}>需要安装对应扩展</div> : null}
                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="画面描述" value={asText(activeShot.prompt)} onChange={(value) => patchArray('shots', editingShotIndex, 'prompt', value)} textarea rows={4} placeholder="AI 图片/视频镜头使用" />
                  <Field label="避免出现" value={asText(activeShot.negative_prompt)} onChange={(value) => patchArray('shots', editingShotIndex, 'negative_prompt', value)} textarea rows={4} />
                </div>
                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="备选生成方式" value={asText(activeShot.fallback_provider)} onChange={(value) => patchArray('shots', editingShotIndex, 'fallback_provider', value)} placeholder="programmatic.browser-code" />
                  <Field label="参考素材（逗号分隔）" value={asArray(activeShot.reference_assets).join(', ')} onChange={(value) => patchArray('shots', editingShotIndex, 'reference_assets', value.split(',').map((item) => item.trim()).filter(Boolean))} />
                </div>
                <div>
                  <span className="field-label">保持一致的资产锚点</span>
                  <div className="flex flex-wrap gap-2 rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                    {draftAnchorItems.length ? draftAnchorItems.map((anchor: any, anchorIndex: number) => {
                      const anchorID = asText(anchor.id);
                      const selected = asArray(activeShot.anchor_ids).map(asText).includes(anchorID);
                      return <label key={`${anchorID}-${anchorIndex}`} className="flex items-center gap-1 rounded px-2 py-1 text-[10px]" style={{background: 'var(--ink-950)', color: selected ? 'var(--accent)' : 'var(--fg-muted)'}}>
                        <input type="checkbox" checked={selected} onChange={(event) => patchArray('shots', editingShotIndex, 'anchor_ids', event.target.checked ? [...asArray(activeShot.anchor_ids), anchorID] : asArray(activeShot.anchor_ids).filter((id: any) => asText(id) !== anchorID))} />
                        {asText(anchor.name) || anchorID || `锚点 ${anchorIndex + 1}`}
                      </label>;
                    }) : <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>先在“资产锚点”中建立角色、地点、道具或风格约束。</span>}
                  </div>
                </div>
                {asText(activeShot.provider) === 'ai.video' ? (
                  <>
                    <div className="grid gap-3 md:grid-cols-2">
                      <label className="block">
                        <span className="field-label">视频生成分辨率</span>
                        <select className="field-input" value={activeVideoResolution} onChange={(event) => patchArray('shots', editingShotIndex, 'video_resolution', event.target.value)}>
                          <option value="480p">480p · 测试/草稿默认 · 约 ¥{VIDEO_COST_ESTIMATE['480p'].cny.toFixed(2)}</option>
                          <option value="720p">720p · 仅在明确需要最终画质时 · 约 ¥{VIDEO_COST_ESTIMATE['720p'].cny.toFixed(2)}</option>
                        </select>
                      </label>
                      <Field label="使用视频生成的原因" value={asText(activeShot.generation_reason)} onChange={(value) => patchArray('shots', editingShotIndex, 'generation_reason', value)} textarea rows={2} placeholder="例如：需要角色转身、表情变化或镜头运动；静态信息镜头应改用图片" />
                    </div>
                    <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="field-label">镜头连续性</span>
                        <span className="badge" style={{color: activeContinuity.first_frame_ref ? 'var(--ok)' : 'var(--fg-dim)'}}>{activeContinuity.first_frame_ref ? '首帧已准备' : '未准备首帧'}</span>
                        {asText(activeContinuity.previous_take_id) ? <span className="badge">沿用上一镜头尾帧</span> : null}
                      </div>
                      <div className="mt-2 grid gap-2 md:grid-cols-[1fr_auto]">
                        <label className="block">
                          <span className="field-label">上一镜头</span>
                          <select className="field-input" value={asText(activeContinuity.previous_shot_id)} onChange={(event) => {
                            const previous = event.target.value;
                            patchNestedObject('shots', editingShotIndex, 'continuity', 'previous_shot_id', previous);
                            if (!previous) patchNestedObject('shots', editingShotIndex, 'continuity', 'first_frame_ref', '');
                          }}>
                            <option value="">无，使用当前首帧/参考图</option>
                            {asArray(editing?.shots).filter((shot: any) => asText(shot.id) !== activeShotID).map((shot: any) => <option key={asText(shot.id)} value={asText(shot.id)}>{asText(shot.id)} · {asText(shot.shot)}</option>)}
                          </select>
                        </label>
                        <button type="button" className="btn self-end" disabled={busy || dirty || !asText(activeContinuity.previous_shot_id)} onClick={() => void prepareContinuity(activeShotID, asText(activeContinuity.previous_shot_id))}><GitBranch size={11} />提取上一镜头尾帧</button>
                      </div>
                      {asText(activeContinuity.first_frame_ref) ? <details className="shot-continuity-details"><summary>首帧已关联</summary><span className="break-all">{asText(activeContinuity.first_frame_ref)}</span></details> : <div className="mt-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>设置上一镜头后，生成前会自动提取已采用视频版本的尾帧作为当前首帧。</div>}
                    </div>
                    <div className="rounded-md border p-2" style={{borderColor: identityPreflight?.state === 'blocked' ? 'var(--err-soft)' : 'var(--line)'}}>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="field-label">角色一致性</span>
                        <span className="badge" style={{color: identityPreflight?.state === 'blocked' || identityPreflight?.state === 'error' ? 'var(--err)' : identityPreflight?.state === 'ready_with_warnings' ? 'var(--warn)' : identityPreflight?.state === 'ready' ? 'var(--ok)' : 'var(--fg-dim)'}}>{identityPreflight?.state === 'running' ? '检查中' : identityPreflight?.state === 'error' ? '检查失败' : auditStateLabel(asText(identityPreflight?.state))}</span>
                        <button type="button" className="btn ml-auto h-7" disabled={identityBusy || dirty} onClick={() => void loadIdentityPreflight(activeShotID)}><RefreshCw size={11} />检查</button>
                        <button type="button" className="btn btn-primary h-7" disabled={identityBusy || dirty || !['ready', 'ready_with_warnings'].includes(asText(identityPreflight?.state)) || asText(asRecord(identityPreflight?.identity_context).anchor_status) === 'approved'} onClick={() => void confirmIdentityLock(activeShotID)}><ShieldCheck size={11} />确认角色一致性</button>
                      </div>
                      <div className="mt-2 grid gap-2 sm:grid-cols-2">
                        <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>角色锚点：{asText(asRecord(identityPreflight?.identity_context).anchor_ref) ? '已关联' : '未关联'}<br />状态：{anchorStatusLabel(asText(asRecord(identityPreflight?.identity_context).anchor_status))}</div>
                        <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>上一镜头：{asText(asRecord(identityPreflight?.identity_context).previous_shot_id) || '未锁定'}<br />上一视频版本：{asText(asRecord(identityPreflight?.identity_context).previous_take_id) || '—'}</div>
                      </div>
                      <div className="mt-2 flex flex-wrap gap-1.5">{asArray(asRecord(identityPreflight?.identity_context).character_states).map((state: any) => <span key={asText(state.character_id)} className="badge">{asText(state.character_id)} · {asText(state.wardrobe_state_id) ? '已锁定服装' : '默认服装'}</span>)}</div>
                      <IdentityIssueMessages issues={asArray(identityPreflight?.blockers)} />
                      <IdentityIssueMessages issues={asArray(identityPreflight?.warnings)} warning />
                      <div className="mt-2 grid grid-cols-3 gap-2" data-testid="identity-visual-evidence" aria-label="角色一致性视觉证据">
                        {(() => {
                          const identityContext = asRecord(identityPreflight?.identity_context);
                          const assetItems = asArray(draftAssets.items);
                          const canonical = asArray(identityContext.identity_asset_ids).map(asText).filter(Boolean).map((id) => ({id, asset: asRecord(assetItems.find((item: any) => asText(item.id) === id))})).filter((item) => asText(item.asset.path));
                          const anchorRef = asText(identityContext.anchor_ref);
                          return <>
                            {canonical.slice(0, 2).map((item) => <div key={item.id} className="min-w-0 rounded border p-1.5" style={{borderColor: 'var(--line)'}}><div className="mb-1 truncate text-[9px]" style={{color: 'var(--fg-dim)'}}>标准参考 · {item.id}</div><CharacterImage workspace={workspace} path={asText(item.asset.path)} alt={`标准角色参考 ${item.id}`} className="h-20 w-full rounded" /></div>)}
                            <div className="min-w-0 rounded border p-1.5" style={{borderColor: anchorRef ? 'var(--accent-line)' : 'var(--line)'}}><div className="mb-1 truncate text-[9px]" style={{color: 'var(--fg-dim)'}}>当前镜头锚点</div><CharacterImage workspace={workspace} path={anchorRef} alt="当前镜头角色锚点" className="h-20 w-full rounded" /></div>
                            {!canonical.length && !anchorRef ? <div className="col-span-3 rounded border p-2 text-[9.5px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>尚未关联角色标准图或镜头锚点。</div> : null}
                          </>;
                        })()}
                      </div>
                    </div>
                  </>
                ) : null}                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="画面" value={asText(activeShot.visual)} onChange={(value) => patchArray('shots', editingShotIndex, 'visual', value)} textarea rows={3} />
                  <Field label="屏幕文字" value={asText(activeShot.text)} onChange={(value) => patchArray('shots', editingShotIndex, 'text', value)} textarea rows={3} />
                </div>
                {activeVideoJob || activeVideoPreview || shotAssets[activeShotID]?.kind === 'video' ? (
                  <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                    <div className="flex items-center gap-2">
                      <div className="field-label">AI 视频生成</div>
                      {activeVideoJob ? <span className="badge ml-auto">{videoStateLabel(activeVideoJob.state)}{activeVideoJob.progress ? ` · ${activeVideoJob.progress}%` : ''}</span> : null}
                    </div>
                    {activeVideoJob?.state === 'failed' ? (
                      <div className="mt-2 text-[10px]" style={{color: 'var(--err)'}} role="status">
                        {activeVideoJob.error ? friendlyError(activeVideoJob.error, '视频生成没有完成，请重试。') : '视频生成失败。检查失败原因后，可重新提交任务。'}
                      </div>
                    ) : activeVideoPreview?.url ? (
                      <video src={activeVideoPreview.url} controls playsInline preload="metadata" className="mt-2 max-h-[360px] w-full rounded object-contain" />
                    ) : (
                      <div className="mt-2 text-[10px]" style={{color: 'var(--fg-dim)'}}>
                        {activeVideoJob ? `${videoStateLabel(activeVideoJob.state)}${activeVideoJob.progress ? ` · ${activeVideoJob.progress}%` : ''}。${videoJobStatusDetail(activeVideoJob.state, activeVideoArchived)}` : '视频已挂载，可在项目媒体库查看。'}
                      </div>
                    )}
                    {activeVideoJob?.poll_error ? <div className="mt-2 text-[10px]" style={{color: 'var(--warn)'}} role="status">任务状态暂时无法读取，将自动重试：{friendlyError(activeVideoJob.poll_error, '连接暂时不可用。')}</div> : null}
                    {activeShotID && generationGateMessage[activeShotID] ? <div className="mt-2 rounded-md border p-2 text-[10px]" data-shot-generation-gate="blocked" style={{borderColor: 'rgba(230,189,62,.38)', color: 'var(--warn)'}} role="status">生成确认未通过：{generationGateMessage[activeShotID]}</div> : null}
                    {activeShotID && activeVideoJob && ['queued', 'running'].includes(activeVideoJob.state) ? <button type="button" className="btn mt-2 h-7" data-cancel-video-job data-task-action-target="wait" data-task-action-arrival-target="wait" disabled={busy || dirty} onClick={() => void cancelVideoJob(activeShotID)} title={dirty ? '先保存本节' : '取消当前生成任务，不删除已采用版本'}><X size={11} />取消当前任务</button> : null}
                    {activeVideoJob?.awaiting_confirmation ? (
                      <div className="mt-2 rounded-md border p-2" style={{borderColor: 'rgba(236,188,95,.45)', background: 'rgba(236,188,95,.06)'}} role="status" data-video-result-state="awaiting-archive">
                        <div className="text-[10.5px] font-semibold" style={{color: 'var(--warn)'}}>视频已生成，尚未归档到镜头</div>
                        <div className="mt-1 text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>打开稿件不会自动写入。确认后才会新增镜头版本，并更新创作稿版本与审批状态。</div>
                        <div className="mt-1 grid grid-cols-2 gap-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>
                          <span className="col-span-2 break-all">任务：{activeVideoJob.job_id}</span>
                          <span>模型：{activeVideoJob.model || '未记录'}</span>
                          <span>费用：{activeVideoJob.estimated_cost_cny ? `约 ¥${activeVideoJob.estimated_cost_cny.toFixed(2)}` : '未记录'}</span>
                          <span>分辨率：{activeVideoJob.resolution || '480p'}</span>
                          <span>检查：待归档后检查</span>
                        </div>
                        <button type="button" className="btn btn-primary mt-2 h-7" data-archive-video-job data-task-action-target="archive" data-task-action-arrival-target="archive" disabled={busy || dirty} onClick={() => void archiveCompletedVideo(activeShotID, activeVideoJob)} title={dirty ? '先保存本节' : '将已完成任务归档为镜头版本'}>{busy ? <Loader2 size={11} className="animate-spin" /> : <Save size={11} />}归档到镜头版本</button>
                      </div>
                    ) : null}
                    {shotAssets[activeShotID]?.path ? <div className="mt-1 break-all text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{shotAssets[activeShotID].path}</div> : null}
                  </div>
                ) : null}
                {activeShotTakes.length ? (
                  <div id="shot-version-list" className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                    <div className="shot-version-header">
                      <div className="field-label">{shotTakeVersionLabel(activeShotTakes)} · {activeShotTakes.length}</div>
                      <span className="badge shot-version-selection">当前采用 {asText(activeShot.selected_take_id) || '未选择'}</span>
                    </div>
                    <div className="mt-2 space-y-2">
                      {activeShotTakes.map((take: any, takeIndex: number) => {
                        const takeID = asText(take.id);
                        const preview = videoPreviews[`${activeShotID}::${takeID}`];
                        const previewStatus = takePreviewStatus[`${activeShotID}::${takeID}`];
                        const previewStatusID = `take-preview-status-${encodeURIComponent(activeShotID)}-${encodeURIComponent(takeID)}`;
                        const status = asText(take.status) || 'candidate';
                        const manifest = asRecord(take.generation_manifest);
                        const styleReference = asRecord(manifest.style_transfer_reference);
                        const outputAudit = presentOutputStyleAudit(manifest);
                        const hasOutputAudit = outputAudit.state !== 'none';
                        const qa = asRecord(take.qa);
                        return (
                          <div key={takeID || takeIndex} className="rounded border p-2" style={{borderColor: status === 'selected' ? 'var(--accent-line)' : 'var(--line)', background: 'var(--ink-950)'}}>
                            <div className="flex flex-wrap items-center gap-2 text-[10px]">
                              <span className="badge">{takeID || `take-${takeIndex + 1}`}</span>
                              <span className="badge" style={{color: status === 'selected' ? 'var(--ok)' : status === 'rejected' ? 'var(--err)' : 'var(--fg-muted)'}}>{takeStatusLabel(status)}</span>
                              <span className="badge">{shotTakeMedia(take).label}</span>
                              {asText(manifest.requested_resolution) ? <span className="badge">{asText(manifest.requested_resolution)}</span> : null}
                              {asText(manifest.video_job_id) ? <span className="badge" title="Agent 媒体生成任务">任务 {asText(manifest.video_job_id)}</span> : null}
                              {asText(styleReference.style_profile_id) ? <span className="badge" title={`来源记录 ${asText(styleReference.source_manifest_ref)} · SHA-256 ${asText(styleReference.source_manifest_sha256)}`}>风格画像 {asText(styleReference.style_profile_id)}</span> : null}
                              {hasOutputAudit ? <span className="badge" data-output-style-audit-state={outputAudit.state} style={{color: outputAudit.tone === 'ok' ? 'var(--ok)' : outputAudit.tone === 'warn' ? 'var(--warn)' : outputAudit.tone === 'err' ? 'var(--err)' : 'var(--fg-dim)'}} title={outputAudit.error || outputAudit.target_video_path || '本次成片的风格审计状态'}>输出审计 · {outputAudit.label}</span> : null}
                              {asText(take.qa_status) ? <span className="badge" style={{color: take.qa_status === 'passed' ? 'var(--ok)' : 'var(--warn)'}}>检查 {qaStatusLabel(asText(take.qa_status))}</span> : null}
                              {asText(take.model) ? <span className="truncate" style={{color: 'var(--fg-dim)', maxWidth: 180}}>{asText(take.model)}</span> : null}
                            </div>
                            <div className="mt-1 break-all text-[9px]" style={{color: 'var(--fg-dim)'}}>{asText(take.path)}</div>
                            {asArray(qa.warnings).length ? <div className="mt-1 text-[9.5px]" style={{color: 'var(--warn)'}}>{asArray(qa.warnings).slice(0, 3).join('；')}</div> : null}
                            {asArray(qa.findings).length ? <div className="mt-1 text-[9.5px]" style={{color: 'var(--err)'}}>{asArray(qa.findings).slice(0, 2).map((item: any) => asText(item.message) || asText(item.code)).join('；')}</div> : null}
                            {hasOutputAudit ? <div className="mt-2 rounded border p-2" data-output-style-audit={outputAudit.state} style={{borderColor: outputAudit.tone === 'ok' ? 'rgba(94,211,154,.45)' : outputAudit.tone === 'warn' ? 'rgba(236,188,95,.45)' : outputAudit.tone === 'err' ? 'rgba(240,111,111,.45)' : 'var(--line)', background: 'rgba(255,255,255,.018)'}}>
                              <div className="flex flex-wrap items-center gap-2 text-[10px]"><strong>输出风格审计</strong><span className="badge" style={{color: outputAudit.tone === 'ok' ? 'var(--ok)' : outputAudit.tone === 'warn' ? 'var(--warn)' : outputAudit.tone === 'err' ? 'var(--err)' : 'var(--fg-dim)'}}>{outputAudit.label}</span>{outputAudit.review_state === 'required' ? <span style={{color: 'var(--warn)'}}>需要人工复核</span> : null}</div>
                              {outputAudit.error ? <div className="mt-1 text-[9.5px]" style={{color: 'var(--err)'}}>{friendlyError(outputAudit.error, '风格审计未完成，请稍后重试。')}</div> : null}
                              {outputAudit.report_id ? <div className="mt-1 break-all text-[9.5px]" style={{color: 'var(--fg-dim)'}}>报告 {outputAudit.report_id}</div> : null}
                              {outputAudit.report_path && outputAudit.report_id ? <button type="button" className="mt-1 text-left text-[9.5px] underline" style={{color: 'var(--accent)'}} disabled={Boolean(outputAuditBusy)} onClick={() => void inspectOutputStyleAudit(takeID, outputAudit)}>{outputAuditBusy === takeID ? '正在读取审计报告…' : outputAuditReport?.takeID === takeID && outputAuditReport.reportID === outputAudit.report_id && outputAuditReport.path === outputAudit.report_path ? outputAuditReport.error ? '重试读取' : '收起审计报告' : '查看审计报告'}</button> : null}
                              {outputAuditReport?.takeID === takeID && outputAuditReport.reportID === outputAudit.report_id && outputAuditReport.path === outputAudit.report_path ? <div className="mt-2 rounded border p-2 text-[9.5px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
                                {outputAuditReport.error ? <div style={{color: 'var(--err)'}}>报告读取失败：{outputAuditReport.error}</div> : <>
                                  <div>报告结论：{auditDecisionLabel(asText(outputAuditReport.report?.decision) || outputAudit.decision)}</div>
                                  {asArray(outputAuditReport.report?.blockers).length ? <div className="mt-1" style={{color: 'var(--err)'}}>阻断项：{asArray(outputAuditReport.report?.blockers).map((item: any) => asText(item.message) || asText(item.code)).join('；')}</div> : null}
                                  {asArray(outputAuditReport.report?.warnings).length ? <div className="mt-1" style={{color: 'var(--warn)'}}>提醒：{asArray(outputAuditReport.report?.warnings).map((item: any) => asText(item.message) || asText(item.code)).join('；')}</div> : null}
                                  <div className="mt-1 break-all">报告路径：{outputAuditReport.path}</div>
                                </>}
                              </div> : null}
                            </div> : null}
                            <div className="mt-2 flex flex-wrap gap-1">
                              <button type="button" className="btn h-7" disabled={busy} aria-disabled={busy || previewStatus?.loading || undefined} aria-busy={previewStatus?.loading || undefined} aria-describedby={previewStatus?.loading || previewStatus?.error ? previewStatusID : undefined} onClick={() => void previewTake(activeShotID, take)}>{previewStatus?.loading ? '读取中…' : previewStatus?.error ? '重试预览' : '预览'}</button>
                              {isVideoPath(take.path) ? <button type="button" className="btn h-7" aria-pressed={comparedTakeIDs.includes(takeID)} onClick={() => toggleTakeComparison(activeShotID, take)}>{comparedTakeIDs.includes(takeID) ? '移出比较' : '比较'}</button> : null}
                              <button type="button" className="btn h-7" disabled={busy || !isVideoPath(take.path)} onClick={() => void runTakeQA(activeShotID, takeID)}>检查</button>
                              <button type="button" className="btn h-7" disabled={busy || status === 'selected' || status === 'rejected' || (isVideoPath(take.path) && (asText(take.qa_status) !== 'passed' || qa.passed !== true))} title={isVideoPath(take.path) && (asText(take.qa_status) !== 'passed' || qa.passed !== true) ? '通过视频检查后才能采用' : '采用会更新创作稿版本并清除当前审批'} onClick={() => void reviewTake(activeShotID, takeID, 'select')}>采用</button>
                              <button type="button" className="btn h-7" disabled={busy || status === 'selected' || status === 'rejected'} onClick={() => void reviewTake(activeShotID, takeID, 'reject')}>不采用</button>
                            </div>
                            {previewStatus?.loading || previewStatus?.error ? <p id={previewStatusID} className="shot-take-preview-status" role="status" data-state={previewStatus.error ? 'error' : 'loading'}>{previewStatus.loading ? '正在读取预览…' : previewStatus.error}</p> : null}
                            {preview?.url && !previewStatus?.loading && !previewStatus?.error ? <ShotTakePreview take={take} url={preview.url} /> : null}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ) : null}
                {comparedTakes.length ? (
                  <div className="rounded-md border p-2" style={{borderColor: 'var(--accent-line)'}}>
                    <div className="mb-2 flex items-center gap-2"><span className="field-label">版本对比</span><span className="badge">{comparedTakes.length}/2</span></div>
                    <div className="grid gap-2 sm:grid-cols-2">
                      {comparedTakes.map((take: any) => {
                        const takeID = asText(take.id);
                        const preview = videoPreviews[`${activeShotID}::${takeID}`];
                        const previewStatus = takePreviewStatus[`${activeShotID}::${takeID}`];
                        const qa = asRecord(take.qa);
                        const manifest = asRecord(take.generation_manifest);
                        return <div key={takeID} className="min-w-0 rounded border p-2" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                          <div className="flex flex-wrap items-center gap-1.5 text-[10px]"><span className="badge">{takeID}</span><span className="badge">{takeStatusLabel(asText(take.status))}</span><span className="badge">{asText(manifest.requested_resolution) || '分辨率未知'}</span></div>
                          {preview?.url && !previewStatus?.loading && !previewStatus?.error ? <ShotTakePreview take={take} url={preview.url} /> : <div className="shot-take-preview-status" role="status" data-state={previewStatus?.error ? 'error' : 'loading'}>{previewStatus?.error || (previewStatus?.loading ? '正在读取预览…' : '尚未读取预览')}</div>}
                          {previewStatus?.error ? <button type="button" className="btn mt-2" disabled={busy} onClick={() => void previewTake(activeShotID, take)}>重试预览</button> : null}
                          <div className="mt-2 grid grid-cols-2 gap-2 text-[9.5px]" style={{color: 'var(--fg-dim)'}}><span>模型：{asText(take.model) || '—'}</span><span>检查：{qaStatusLabel(asText(take.qa_status))}</span><span>时长：{Number(manifest.requested_duration_seconds || activeShot.duration_seconds || 0)} 秒</span><span>费用：{Number(manifest.estimated_cost_cny || 0) ? `约 ¥${Number(manifest.estimated_cost_cny).toFixed(2)}` : '未记录'}</span><span className="col-span-2 break-all">生成任务：{asText(manifest.video_job_id) || '未关联'}</span><span className="col-span-2">ProductionRecord：{asText(manifest.production_record_id) || '尚未关联'}</span></div>
                        </div>;
                      })}
                    </div>
                  </div>
                ) : null}
                {shotAssets[asText(activeShot.id)]?.preview_data_url ? (
                  <div className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                    <div className="field-label">镜头图片</div>
                    <img src={shotAssets[asText(activeShot.id)].preview_data_url} alt="镜头预览" className="mt-2 max-h-[320px] w-full rounded object-contain" />
                    <div className="mt-1 break-all text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{shotAssets[asText(activeShot.id)].path}</div>
                  </div>
                ) : null}
                {asText(activeShot.provider) === 'ai.image' ? (
                  activePendingShotImage ? (
                    <div className="rounded-md border p-2" style={{borderColor: 'rgba(236,188,95,.45)', background: 'rgba(236,188,95,.06)'}} role="status">
                      <div className="text-[10.5px] font-semibold" style={{color: 'var(--warn)'}}>图片已生成，尚未保存到镜头</div>
                      <div className="mt-1 text-[10px] leading-4" style={{color: activePendingShotImageStale ? 'var(--warn)' : 'var(--fg-dim)'}}>{activePendingShotImageStale ? '镜头描述或参考素材已变化，这张图片已过期。点击“重新生成”会丢弃旧结果并再次请求服务。' : `重试会复用这张图片，不会再次请求服务。${activePendingImageDurable ? '' : '恢复记录没有写入本机存储，请保持当前窗口打开。'}`}</div>
                      <div className="mt-1 break-all text-[9px]" style={{color: 'var(--fg-dim)'}}>{activePendingShotImage.result.file.path}</div>
                      {activeShotImageError ? <div className="mt-1 text-[10px]" style={{color: 'var(--err)'}}>上次保存失败：{friendlyError(activeShotImageError, '暂时无法保存，请重试。')}</div> : null}
                    </div>
                  ) : shotAssets[activeShotID]?.path ? (
                    !shotAssets[activeShotID]?.preview_data_url ? <div className="rounded-md border p-2 text-[10px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}} role="status">已关联图片，当前无法读取预览。</div> : null
                  ) : !activeShotHasImage ? (
                    <div className="rounded-md border p-2 text-[10px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}} role="status">
                      <div>还没有保存的图片</div>
                      <div className="mt-1">当前图片服务的价格和最终账单无法在此核实。</div>
                      {activeShotImageError ? <div className="mt-1" style={{color: 'var(--err)'}}>生成失败：{friendlyError(activeShotImageError, '图片生成失败，请检查服务设置后重试。')}</div> : null}
                    </div>
                  ) : activeShotImageError ? <div className="text-[12px]" style={{color: 'var(--err)'}} role="status">新版本生成失败：{friendlyError(activeShotImageError, '图片生成失败，请检查服务设置后重试。')}</div> : null
                ) : null}
              </div>
              <footer className="flex flex-wrap items-center gap-2 border-t px-4 py-3" style={{borderColor: 'var(--line)'}}>
                {(() => { const gate = asText(activeShot.provider) === 'ai.image' && activeImageNeedsGeneration ? activeImageScopeGate : asText(activeShot.provider) === 'ai.video' ? activeGenerationGate : undefined; return gate && !gate.allowed ? <span className="rounded border px-2 py-1 text-[9.5px]" data-shot-generation-gate="blocked" style={{borderColor: 'rgba(230,189,62,.38)', color: 'var(--warn)'}} role="status">{gate.message}</span> : null; })()}
                <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>修改会实时进入草稿；关闭后点“保存本节”生成新版本。</span>
                {asText(activeShot.provider) === 'ai.image' ? <button type="button" className="btn btn-primary ml-auto" onClick={() => void produceShotImage(editingShotIndex)} disabled={activeImageActionDisabled} title={activeImageActionTitle} aria-label={activeImageActionTitle}>{busy ? <Loader2 size={11} className="animate-spin" /> : <Wand2 size={11} />}{activeImageActionLabel}</button> : null}
                {asText(activeShot.provider) === 'ai.video' ? <button type="button" className="btn btn-primary ml-auto" data-retry-video-job data-task-action-target="retry" data-task-action-arrival-target="retry" onClick={() => void produceVideoShot(editingShotIndex)} disabled={busy || dirty || !activeGenerationGate?.allowed || !asText(activeShot.generation_reason).trim() || ['queued', 'running'].includes(asText(activeVideoJob?.state))} title={!activeGenerationGate?.allowed ? activeGenerationGate?.message || '当前镜头不在确认单范围内' : dirty ? '先保存本节' : !asText(activeShot.generation_reason).trim() ? '先填写使用视频生成的原因' : ['failed', 'canceled'].includes(asText(activeVideoJob?.state)) ? '按当前设置重新提交任务，并再次确认预估费用' : `提交 ${activeVideoResolution} 视频任务`}>{busy || ['queued', 'running'].includes(asText(activeVideoJob?.state)) ? <Loader2 size={11} className="animate-spin" /> : <Clapperboard size={11} />}{['queued', 'running'].includes(asText(activeVideoJob?.state)) ? '视频生成中' : ['failed', 'canceled'].includes(asText(activeVideoJob?.state)) ? `重新提交 · ${activeVideoResolution}` : activeShotTakes.length ? `生成新版本 · ${activeVideoResolution}` : `生成 5 秒 ${activeVideoResolution}`}</button> : null}
                {asText(activeShot.provider) !== 'ai.image' && asText(activeShot.provider) !== 'ai.video' ? <span className="ml-auto" /> : null}
                <button type="button" className="btn" onClick={() => void deleteEditingShot()}><Trash2 size={11} />删除</button>
              </footer>
            </div>
          </div>
        ) : null}
      </div>
      {detail ? <CreativeConversation key={JSON.stringify([workspace, detail.id])} workspace={workspace}
        draftId={detail.id} title={detail.title} revision={detail.revision} goal={asText(detail.brief?.goal)}
        open={conversationOpen} returnToLibrary={creationLibraryTab !== null}
        style={conversationStyle?.draftId === detail.id ? conversationStyle.value : undefined}
        onStyleChange={value => setConversationStyle(value ? {draftId: detail.id, value} : undefined)}
        onStyleSent={sent => setConversationStyle(previous => previous?.value === sent ? undefined : previous)}
        onReturnToShot={returnFromConversationToShot}
        onClose={() => setConversationOpen(false)} onReview={reviewCreativeConversation} /> : null}
      {aiDraftPreviewOpen && aiDraftPlan ? <CreativeDraftPreview plan={aiDraftPlan} busy={aiDraftBusy} error={aiDraftError} onApply={applyCreativeDraft} onClose={() => setAiDraftPreviewOpen(false)} /> : null}
      {creationLibraryTab && detail ? <CreationLibrary key={JSON.stringify([workspace, detail.id, creationLibraryTab])}
        workspace={workspace} initialTab={creationLibraryTab} open={!conversationOpen}
        onUseStyle={creativeConversationSDK()?.create ? bringStyleToConversation : undefined}
        context={{creative: detail, shot: creationLibraryTab === 'shot_template' ? activeShot : undefined}}
        onClose={() => setCreationLibraryTab(null)}
        onSaved={(next) => {
          if (next.id !== detail.id) { setSelectedId(next.id); return; }
          absorbCreative(next);
          if (creationLibraryTab === 'shot_template') {
            const nextShots = asArray(next.storyboard.shots);
            setEditing((previous) => previous ? {...previous, shots: clone(nextShots)} : previous);
            void loadShotStatus(next.id);
          }
        }} /> : null}
    </div>
  );
}
