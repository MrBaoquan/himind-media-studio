import {useEffect, useMemo, useRef, useState} from 'react';
import {fixedOverlayPoint} from '../utils/plugin-viewport';
import type {CSSProperties, DragEvent as ReactDragEvent, KeyboardEvent as ReactKeyboardEvent, MouseEvent as ReactMouseEvent, PointerEvent as ReactPointerEvent} from 'react';
import {Activity, AlertCircle, Check, ChevronLeft, ChevronRight, Clapperboard, Copy, Film, Frame, GitBranch, Grid3X3, Image as ImageIcon, LayoutGrid, Library, Link2, ListFilter, LoaderCircle, LocateFixed, Lock, Maximize2, Minimize2, Minus, MoreHorizontal, Move, Music2, PanelRight, Play, Plus, RefreshCw, Redo2, RotateCcw, Save, Scan, Search, Sparkles, StickyNote, Trash2, Undo2, Unlink, Workflow, X} from 'lucide-react';
import {bytesToBlob, callCapability, hostInvoke, readArtifact, readPreviewFile} from '../api/capability';
import {useConfirm} from '../components/confirm-dialog';
import {atelierCanvasImageAction} from '../utils/atelier-canvas-image-action';
import {CANVAS_MIN_ZOOM, canvasZoomMode, focusCanvasViewport, globalCanvasViewport, keyboardPanCanvasViewport, minimapDragCanvasViewport} from '../utils/atelier-canvas-camera';
import {atelierCanvasMediaState} from '../utils/atelier-canvas-media-state';
import {atelierCanvasGridStyle} from '../utils/atelier-canvas-grid';
import {summarizeShotTakes} from '../utils/atelier-take-summary';
import {relationshipFocus} from '../utils/atelier-relationship-focus';
import {atelierShotSourceState} from '../utils/atelier-shot-source-state';
import {workflowApplicabilityReason, workflowAppliesToVideoWorkbench} from '../utils/atelier-workflow-applicability';
import {storyBeatProductionStatus} from '../utils/atelier-story-overview-strip';
import {projectRunRecoveryState} from '../utils/atelier-run-recovery';
import {atelierProposalIntentCopy} from '../utils/atelier-proposal-copy';
import {latestUndoableProposal} from '../utils/atelier-proposal-undo';
import {canvasV2ToLegacyView} from '../utils/canvas-v2-adapter';
import {jsonEqual} from '../utils/json-equal';
import {canvasExecutionActions, canvasExecutionEntries, canvasExecutionEntry, canvasExecutionStatusCopy, isCanvasExecutionActive, type CanvasExecutionEntry} from './canvas-execution-status';
import {buildCanvasNodeExecutionPlan, canvasExecutionDraftFromNode, canvasExecutionLiveState, isExecutableCanvasNode, type CanvasNodeExecutionDraft} from './canvas-execution-plan';
import {CANVAS_CONTRIBUTION_COMMAND_PREFIX, canvasContributionCommands, canvasContributionNodeFromCommand, contributedCanvasNodePlan, emptyCanvasContributionRegistry, failedCanvasContributionRegistry, normalizeCanvasContributionRegistry, type CanvasContributionNode} from './canvas-contributions';

import {isOverviewSupportType, projectStoryOverview} from '../utils/atelier-canvas-overview';
import {AtelierStoryboardTimelineView} from './atelier-storyboard-timeline';
import {AtelierProductionChain, type CanvasCropAspect} from './atelier-production-chain';
import {CanvasContextMenu, type CanvasContextMenuRequest} from './canvas-context-menu';
import {CharacterImage, CharacterLibraryPanel} from './character-library';
import {ExternalMediaLibraryPicker} from './external-media-library';
import {CanvasCreatePalette, CanvasPortCreateMenu, type CanvasCreateItem} from './canvas-create-palette';
import {buildCanvasAgentPlan, type CanvasAgentPlanDraft, type CanvasAgentPlanMode} from './canvas-agent-plan';
import {
  canvasConnectionCompatibility,
  canvasConnectionDataType,
  canvasConnectionEdge,
  canvasConnectionRelationOptions,
  type CanvasPortResolution,
  type CanvasRelationOption,
} from './canvas-connection';
import type {CanvasCommandContext, CanvasCommandID} from './canvas-command-registry';
import {creativeObjectRefFromCanvasNode, sameCreativeObject, type CreativeObjectRef} from './cross-view-selection';
import {
  alignCanvasRects,
  autoArrangeCanvasRects,
  canvasFrameRect,
  distributeCanvasRects,
  resizeCanvasRect,
  type CanvasAlignment,
  type CanvasDistribution,
  type CanvasLayoutRect,
  type CanvasResizeHandle,
} from './canvas-node-operations';
import {
  CANVAS_ARTIFACT_MIME,
  CANVAS_DROP_MIME,
  canvasDropBindingEdge,
  canvasDropCompatibility,
  canvasDropItemFromAsset,
  canvasDropItemFromChapter,
  canvasDropItemFromFile,
  canvasDropNodePlan,
  dataTransferHasCanvasDrop,
  isSupportedCanvasDropFile,
  parseCanvasDropItem,
  serializeCanvasDropItem,
  type CanvasDropItem,
} from './canvas-drop';

const asArray = (value: any): any[] => Array.isArray(value) ? value : [];
const asRecord = (value: any): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value : {};
const asText = (value: any): string => value === null || value === undefined ? '' : String(value);
const clamp = (value: number, min: number, max: number) => Math.max(min, Math.min(max, value));
const clone = <T,>(value: T): T => JSON.parse(JSON.stringify(value ?? {}));
function storyClock(seconds: number): string {
  const tenths = Math.max(0, Math.round(seconds * 10));
  const minutes = Math.floor(tenths / 600);
  const wholeSeconds = Math.floor((tenths % 600) / 10);
  return `${String(minutes).padStart(2, '0')}:${String(wholeSeconds).padStart(2, '0')}.${tenths % 10}`;
}
function storyDuration(seconds: number): string {
  return `${Number.isInteger(seconds) ? seconds : seconds.toFixed(1)}s`;
}
const proposalRiskLabels: Record<string, string> = {remove_node: '包含移除', large_change: '多项调整', cost_declared: '已申报费用', resource_link: '资源接入'};
const SNAP_SIZE = 24;
const NODE_DRAG_THRESHOLD_PX = 4;
const MINI_WIDTH = 202;
const MINI_HEIGHT = 122;
const MINI_PADDING = 10;
const MIN_CANVAS_ZOOM = CANVAS_MIN_ZOOM;
const NARROW_CANVAS_MAX_WIDTH = 520;
const NARROW_CANVAS_MIN_ZOOM = .9;
function normalizeCanvasTakeCopy(value: string): string {
  return value.replace(/已选中/g, '当前采用');
}
const READ_ONLY_EDGE_RELATIONS = new Set(['story_order', 'depicts', 'supports', 'informs', 'source_for', 'profiled_as', 'audited_by']);
const CANVAS_CREATE_MIME = 'application/x-himind-canvas-create';
const CANVAS_CREATE_PREFIX = 'create:';
type CanvasExperienceMode = 'standard' | 'professional';

const CANVAS_SNAP_STORAGE_KEY = 'himind.workbench.canvas.snap-enabled';
function readCanvasSnapEnabled() {
  try {
    return window.localStorage.getItem(CANVAS_SNAP_STORAGE_KEY) !== 'false';
  } catch {
    return true;
  }
}
function writeCanvasSnapEnabled(enabled: boolean) {
  try {
    window.localStorage.setItem(CANVAS_SNAP_STORAGE_KEY, enabled ? 'true' : 'false');
  } catch {
    // Storage can be unavailable in hardened WebViews; the in-memory mode still works.
  }
}
const LOCAL_CANVAS_NODE_TYPES = new Set(['note', 'frame', 'generator', 'operation', 'workflow', 'artifact']);
function isLocalCanvasNode(node: Record<string, any> | null | undefined) {
  return Boolean(node && LOCAL_CANVAS_NODE_TYPES.has(asText(node.ref_type)));
}
const LOCAL_NODE_EDITOR_COPY: Record<string, {title: string; textLabel: string; text: string}> = {
  note: {title: '备注标题', textLabel: '说明', text: '记录构图、情绪或镜头想法'},
  frame: {title: '画框标题', textLabel: '说明', text: '说明这个画框收纳什么内容'},
  generator: {title: '生成节点标题', textLabel: '生成配置', text: '描述生成目标、模型或提示词约束、参考素材与输出类型'},
  operation: {title: '处理节点标题', textLabel: '处理配置', text: '描述确定性处理或媒体加工步骤、参数与输出要求'},
  workflow: {title: '工作流节点标题', textLabel: '运行配置', text: '描述工作流选择、版本约束与运行输入'},
  artifact: {title: '产物节点标题', textLabel: '结果说明', text: '由执行输出绑定回投的媒体或文件'},
};
function localNodeEditorCopy(type: string) {
  return LOCAL_NODE_EDITOR_COPY[type] ?? LOCAL_NODE_EDITOR_COPY.note;
}

function normalizedViewport(value: unknown): {x: number; y: number; zoom: number} {
  const viewport = asRecord(value);
  return {
    x: Number(viewport.x) || 0,
    y: Number(viewport.y) || 0,
    zoom: clamp(Number(viewport.zoom) || 1, MIN_CANVAS_ZOOM, 3),
  };
}

type WorkflowPackageSummary = {
  workflow_id: string;
  version: string;
  name: string;
  description: string;
  enabled: boolean;
  package_digest: string;
  capabilities: string[];
  steps: Array<{
    id: string;
    title: string;
    kind: string;
    capability_id: string;
    depends_on: string[];
    risk_level: string;
    approval_required: boolean;
  }>;
};

type WorkflowBindingRef = {workflow_id: string; version: string; package_digest: string};

type WorkflowPackageList = {
  items?: WorkflowPackageSummary[];
  issues?: Array<{workflow_id: string; version: string; message: string}>;
};

function workflowPackageKey(workflow: WorkflowPackageSummary): string {
  return `${workflow.workflow_id}@${workflow.version}`;
}

function proposalPreconditionLabel(value: unknown): string {
  const condition = asText(value);
  const [key, expected] = condition.split('=', 2);
  if (key === 'creative_revision') return `创作稿仍为第 ${expected} 版`;
  if (key === 'canvas_schema' || key === 'atelier_canvas_schema') return `画布格式为 ${expected}`;
  if (key === 'object_exists') {
    const [kind, id] = (expected || '').split(':', 2);
    const label = ({shot: '镜头', scene: '场景', asset: '素材', asset_anchor: '素材锚点', candidate: '候选', note: '画布备注'} as Record<string, string>)[kind] || '对象';
    return `依赖${label} ${id || '（未指定）'} 存在`;
  }
  return condition;
}

function proposalCostLabel(proposal: Record<string, any>): string {
  if (proposal.cost_estimate === null || proposal.cost_estimate === undefined || proposal.cost_estimate === '') return '未申报';
  const amount = Number(proposal.cost_estimate);
  if (!Number.isFinite(amount)) return '金额无法读取';
  const currency = asText(proposal.cost_currency).trim() || '币种未说明';
  return `${amount.toFixed(2)} ${currency}`;
}

function InstalledWorkflowView({
  binding,
  busy,
  layoutDirty,
  workspaceRoot,
  creativeSnapshot,
  selectedNodeIDs,
  onBind,
  onCreativeChange,
  onWorkflowInstanceResult,
}: {
  binding?: Record<string, any> | null;
  busy?: boolean;
  layoutDirty?: boolean;
  workspaceRoot?: string;
  creativeSnapshot?: Record<string, any> | null;
  selectedNodeIDs?: string[];
  onBind?: (binding: WorkflowBindingRef | null) => void | Promise<Record<string, any> | void>;
  onCreativeChange?: (creative: Record<string, any>) => void;
  onWorkflowInstanceResult?: (result: {creative: Record<string, any>; document: Record<string, any>; message: string}) => void;
}) {
  const [items, setItems] = useState<WorkflowPackageSummary[]>([]);
  const [issues, setIssues] = useState<NonNullable<WorkflowPackageList['issues']>>([]);
  const [loadState, setLoadState] = useState<'loading' | 'ready' | 'error'>('loading');
  const [error, setError] = useState('');
  const [selectedKey, setSelectedKey] = useState('');
  const [reloadToken, setReloadToken] = useState(0);
  const [recipeBusy, setRecipeBusy] = useState(false);
  const [recipeNotice, setRecipeNotice] = useState('');
  const [recipeError, setRecipeError] = useState('');
  const [recipeCandidate, setRecipeCandidate] = useState<{archivePath: string; name: string; workflowId: string; version: string; sha256: string; runInput: Record<string, any>; stepCount: number; inputSlotCount: number; outputCount: number; inputSlots: Array<Record<string, any>>} | null>(null);
  const [recipeInstanceID, setRecipeInstanceID] = useState("");
  const [instancePreview, setInstancePreview] = useState<Record<string, any> | null>(null);
  const [recipeBinding, setRecipeBinding] = useState<WorkflowBindingRef | null>(null);
  const [trialRun, setTrialRun] = useState<Record<string, any> | null>(null);
  const confirm = useConfirm();
  const bindingID = asText(binding?.workflow_id);
  const bindingVersion = asText(binding?.version);
  const workflowInstances = useMemo(() => asArray(asRecord(creativeSnapshot?.atelier_canvas_v2).nodes)
    .filter((node) => asText(node?.kind) === 'workflow' && asText(asRecord(node?.metadata).instance_id))
    .map((node) => asRecord(node)), [creativeSnapshot?.atelier_canvas_v2]);
  const instanceWorkflowID = recipeBinding?.workflow_id || bindingID;
  const selectedWorkflowInstance = workflowInstances.find((node) => asText(asRecord(node.metadata).template_workflow_id) === instanceWorkflowID);
  const effectiveInstanceID = recipeInstanceID || asText(asRecord(selectedWorkflowInstance?.metadata).instance_id);
  const versionHistory = asArray(asRecord(selectedWorkflowInstance?.metadata).version_history).map((item) => asRecord(item)).filter((item) => asText(item.history_id));
  const latestVersionHistory = versionHistory.at(-1) || null;

  useEffect(() => {
    let active = true;
    setLoadState('loading');
    setError('');
    hostInvoke<WorkflowPackageList>('list_installed_workflow_packages').then((result) => {
      if (!active) return;
      const next = asArray(result?.items) as WorkflowPackageSummary[];
      setItems(next);
      setIssues(asArray(result?.issues));
      setSelectedKey((current) => {
        if (current && next.some((item) => workflowPackageKey(item) === current)) return current;
        const bound = next.find((item) => item.workflow_id === bindingID && item.version === bindingVersion);
        if (bound) return workflowPackageKey(bound);
        const firstApplicable = next.find((item) => workflowAppliesToVideoWorkbench(item));
        return firstApplicable ? workflowPackageKey(firstApplicable) : next[0] ? workflowPackageKey(next[0]) : '';
      });
      setLoadState('ready');
    }).catch((reason) => {
      if (!active) return;
      setError(reason instanceof Error ? reason.message : String(reason));
      setLoadState('error');
    });
    return () => { active = false; };
  }, [reloadToken, bindingID, bindingVersion]);

  const applicableItems = items.filter((item) => workflowAppliesToVideoWorkbench(item));
  const otherItems = items.filter((item) => !workflowAppliesToVideoWorkbench(item));
  const selected = applicableItems.find((item) => workflowPackageKey(item) === selectedKey) ?? items.find((item) => workflowPackageKey(item) === selectedKey);
  const bindingDigest = asText(binding?.package_digest);
  useEffect(() => {
    if (!bindingID || !bindingVersion || !bindingDigest) return;
    setRecipeBinding((current) => current ?? {workflow_id: bindingID, version: bindingVersion, package_digest: bindingDigest});
  }, [bindingDigest, bindingID, bindingVersion]);
  const currentBinding = Boolean(selected
    && selected.workflow_id === bindingID
    && selected.version === bindingVersion
    && selected.package_digest === bindingDigest);
  const bindingAvailable = items.some((item) => item.workflow_id === bindingID
    && item.version === bindingVersion
    && item.package_digest === bindingDigest);
  const kindLabel = (value: string) => ({research: '调研', creative: '创意', script: '脚本', storyboard: '分镜', generate: '生成', assemble: '合成', review: '审查', render: '渲染', deliver: '交付'}[value] || value || '步骤');

  function absoluteWorkspacePath(relative: string): string {
    if (/^(?:[a-zA-Z]:[\\/]|\\\\|\/)/.test(relative)) return relative;
    return `${workspaceRoot?.replace(/[\\/]+$/, '')}/${relative.replace(/^[\\/]+/, '')}`;
  }

  async function autoLayoutCanvas() {
    if (!workspaceRoot || !creativeSnapshot?.id || recipeBusy) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const result = await callCapability<{creative: Record<string, any>; document: Record<string, any>}>('media.workbench.canvas.v2.auto-layout', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
        expected_updated_at: asText(creativeSnapshot?.updated_at),
      });
      if (result.creative) onCreativeChange?.(result.creative);
      setRecipeNotice('画布已按生产语义自动整理，并保存为新的创作稿版本。');
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }
  async function compileRecipeCandidate() {
    if (!workspaceRoot || !creativeSnapshot?.id || recipeBusy) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    setTrialRun(null);
    try {
      if (!selectedNodeIDs?.length) throw new Error('先在画布中选择要封装的节点。');
      const result = await callCapability<Record<string, any>>('media.workbench.canvas.recipe.compile', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
        name: `画布生产工作流 · ${asText(creativeSnapshot.title) || '未命名创作'}`,
        selected_node_ids: selectedNodeIDs,
      });
      const candidate = asRecord(result.candidate);
      const workflow = asRecord(asRecord(result.recipe).workflow);
      const validation = asRecord(asRecord(result.recipe).validation);
      const archivePath = asText(candidate.path || workflow.archive_path);
      if (asText(result.state) !== 'candidate_ready' || !archivePath) {
        const blockers = asArray(result.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '画布配方没有返回可安装的候选制品。');
      }
      const stepCount = Number(candidate.step_count ?? validation.step_count ?? 0) || 0;
      const inputSlotCount = Number(candidate.input_slot_count ?? validation.input_slot_count ?? 0) || 0;
      const outputCount = Number(candidate.output_count ?? validation.output_count ?? 0) || 0;
      setRecipeCandidate({
        archivePath,
        name: asText(asRecord(result.recipe).name) || `画布生产工作流 · ${asText(creativeSnapshot.title) || '未命名创作'}`,
        workflowId: asText(candidate.workflow_id || workflow.id),
        version: asText(candidate.version || workflow.version),
        sha256: asText(candidate.sha256 || workflow.sha256),
        runInput: asRecord(result.run_input),
        stepCount,
        inputSlotCount,
        outputCount,
        inputSlots: asArray(asRecord(result.recipe).input_slots) as Array<Record<string, any>>,
      });
      setRecipeNotice(`已封装 ${stepCount} 步 DAG · ${inputSlotCount} 个输入槽 · ${outputCount} 个输出；下一步安装并绑定。`);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }

  async function installRecipeCandidate() {
    if (!recipeCandidate || recipeBusy) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const installed = await hostInvoke<Record<string, any>>('install_local_workflow_archive', {
        archivePath: absoluteWorkspacePath(recipeCandidate.archivePath),
        requireSignature: false,
      });
      const packageRecord = asRecord(installed.package);
      const installedBinding: WorkflowBindingRef = {
        workflow_id: asText(packageRecord.id || recipeCandidate.workflowId),
        version: asText(packageRecord.version || recipeCandidate.version),
        package_digest: asText(installed.package_digest || recipeCandidate.sha256),
      };
      if (!installedBinding.workflow_id || !installedBinding.version || !installedBinding.package_digest) {
        throw new Error('工作流安装结果缺少稳定引用。');
      }
      setRecipeBinding(installedBinding);
      setSelectedKey(`${installedBinding.workflow_id}@${installedBinding.version}`);
      setRecipeNotice(`候选已安装：${installedBinding.workflow_id}@${installedBinding.version}`);
      setReloadToken((value) => value + 1);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }

  function recipeInputBindings(): Record<string, any> {
    const bindings: Record<string, any> = {};
    for (const slot of recipeCandidate?.inputSlots || []) {
      const id = asText(slot.id);
      if (id) bindings[id] = recipeCandidate?.runInput?.[id] ?? null;
    }
    return bindings;
  }

  function stableWorkflowInstanceID(): string {
    if (!recipeBinding || !creativeSnapshot?.id) return '';
    const clean = (value: string) => value.replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '').slice(-48);
    return `canvas-instance-${clean(creativeSnapshot?.id)}-${clean(recipeBinding.workflow_id)}-${clean(recipeBinding.version)}`;
  }

  async function bindRecipeCandidate() {
    if (!recipeBinding || !recipeCandidate || !onBind || recipeBusy || !creativeSnapshot?.id) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const boundCreative = await onBind(recipeBinding);
      const expectedUpdatedAt = asText(asRecord(boundCreative).updated_at) || asText(creativeSnapshot?.updated_at);
      const result = await callCapability<Record<string, any>>('media.workbench.canvas-instance.create', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
        expected_updated_at: expectedUpdatedAt,
        instance_id: stableWorkflowInstanceID(),
        workflow_id: recipeBinding.workflow_id,
        workflow_version: recipeBinding.version,
        package_digest: recipeBinding.package_digest,
        name: recipeCandidate.name,
        description: '固定模板版本；运行参数只通过输入槽绑定。',
        input_slots: recipeCandidate.inputSlots,
        input_bindings: recipeInputBindings(),
      });
      if (asText(result.state) === 'blocked') {
        const blockers = asArray(result.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '工作流实例创建被阻断。');
      }
      const creative = asRecord(result.creative);
      const document = asRecord(result.document);
      const instanceID = asText(result.instance_id || asRecord(result.instance).metadata.instance_id);
      if (!asText(document.schema) || !instanceID) throw new Error('工作流实例创建没有返回可应用的画布文档。');
      if (onWorkflowInstanceResult) onWorkflowInstanceResult({creative, document, message: `工作流实例已创建：${instanceID}`});
      else onCreativeChange?.(creative);
      setRecipeInstanceID(instanceID);
      setInstancePreview(null);
      setRecipeNotice(`工作流实例 ${instanceID} 已作为画布节点创建；模板固定为 ${recipeBinding.workflow_id}@${recipeBinding.version}。`);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }

  async function previewRecipeInstanceUpgrade() {
    if (!recipeBinding || !recipeCandidate || !effectiveInstanceID || !creativeSnapshot?.id || recipeBusy) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const preview = await callCapability<Record<string, any>>('media.workbench.canvas-instance.preview', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
        instance_id: effectiveInstanceID,
        target_workflow_id: recipeBinding.workflow_id,
        target_workflow_version: recipeBinding.version,
        target_package_digest: recipeBinding.package_digest,
        input_slots: recipeCandidate.inputSlots,
      });
      setInstancePreview(preview);
      if (asText(preview.state) === 'blocked') {
        const blockers = asArray(preview.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
        setRecipeError(blockers || '实例升级预检被阻断。');
      } else if (asText(preview.state) === 'noop') {
        setRecipeNotice('实例已经固定在当前模板版本，没有可应用的升级。');
      } else {
        const kept = Object.keys(asRecord(preview.kept_bindings));
        const removed = asArray(preview.removed_bindings).map(asText).filter(Boolean);
        setRecipeNotice(`升级差异已生成：保留 ${kept.length} 个绑定${removed.length ? `，移除 ${removed.join('、')}` : ''}。确认后才写入。`);
      }
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }

  async function applyRecipeInstanceUpgrade() {
    if (!recipeBinding || !recipeCandidate || !effectiveInstanceID || !instancePreview || !creativeSnapshot?.id || recipeBusy) return;
    const token = asText(instancePreview.preview_token);
    if (!token) return;
    const accepted = await confirm({
      title: '变更画布工作流实例',
      message: '将保留兼容输入绑定，移除不再存在的槽位，并清空该实例旧运行回执与产物引用。画布节点与上游创意不会被删除。',
      confirmLabel: '确认升级',
      tone: 'warning',
    });
    if (!accepted) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const result = await callCapability<Record<string, any>>('media.workbench.canvas-instance.apply', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
        expected_updated_at: asText(creativeSnapshot?.updated_at),
        instance_id: effectiveInstanceID,
        target_workflow_id: recipeBinding.workflow_id,
        target_workflow_version: recipeBinding.version,
        target_package_digest: recipeBinding.package_digest,
        input_slots: recipeCandidate.inputSlots,
        preview_token: token,
      });
      if (asText(result.state) === 'blocked') {
        const blockers = asArray(result.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '实例升级没有应用。');
      }
      const creative = asRecord(result.creative);
      const document = asRecord(result.document);
      if (!asText(document.schema)) throw new Error('实例升级没有返回 Canvas V2 文档。');
      if (onWorkflowInstanceResult) onWorkflowInstanceResult({creative, document, message: `实例已升级到 ${recipeBinding.workflow_id}@${recipeBinding.version}`});
      else onCreativeChange?.(creative);
      setInstancePreview(null);
      setRecipeNotice(`实例已固定到 ${recipeBinding.workflow_id}@${recipeBinding.version}，旧运行回执已清空。`);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }

  async function rollbackRecipeInstance() {
    if (!latestVersionHistory || !effectiveInstanceID || !creativeSnapshot?.id || recipeBusy) return;
    const targetVersion = `${asText(latestVersionHistory.workflow_id)}@${asText(latestVersionHistory.version)}`;
    const accepted = await confirm({
      title: '回滚工作流实例版本？',
      message: `实例将恢复到 ${targetVersion}。已有运行产物会保留，不会删除文件。`,
      confirmLabel: '回滚版本',
      tone: 'warning',
    });
    if (!accepted) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const result = await callCapability<Record<string, any>>('media.workbench.canvas-instance.rollback', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
        expected_updated_at: asText(creativeSnapshot?.updated_at),
        instance_id: effectiveInstanceID,
        history_id: asText(latestVersionHistory.history_id),
        confirmed: true,
      });
      if (asText(result.state) === 'blocked') {
        const blockers = asArray(result.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '工作流实例回滚被阻断。');
      }
      const creative = asRecord(result.creative);
      const document = asRecord(result.document);
      if (!asText(document.schema)) throw new Error('回滚没有返回可应用的画布文档。');
      if (onWorkflowInstanceResult) onWorkflowInstanceResult({creative, document, message: `工作流实例已回滚到 ${targetVersion}`});
      else onCreativeChange?.(creative);
      setRecipeBinding({workflow_id: asText(latestVersionHistory.workflow_id), version: asText(latestVersionHistory.version), package_digest: asText(latestVersionHistory.package_digest)});
      setRecipeInstanceID(effectiveInstanceID);
      setInstancePreview(null);
      setTrialRun(null);
      setRecipeNotice(`工作流实例已回滚到 ${targetVersion}；完成过的产物仍保留。`);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }
  async function applyTrialResult() {
    const runID = asText(asRecord(trialRun?.run).run_id);
    if (!runID || !workspaceRoot || !creativeSnapshot?.id || recipeBusy) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    try {
      const snapshot = await hostInvoke<Record<string, any>>('get_workflow_run', {runId: runID});
      setTrialRun(current => current ? {...current, run: asRecord(snapshot.run)} : current);
      let artifact: Record<string, any> = {};
      for (const event of asArray(snapshot.events)) {
        const output = asRecord(asRecord(event).payload);
        const candidate = asRecord(asRecord(output.output).artifact);
        if (asText(candidate.artifact_id)) {
          artifact = candidate;
          break;
        }
      }
      if (!asText(artifact.artifact_id)) throw new Error('工作流运行没有返回可回填的 Artifact。');
      if (effectiveInstanceID) {
        const result = await callCapability<Record<string, any>>('media.workbench.canvas-run.update', {
          workspace_root: workspaceRoot,
          creative_id: asText(creativeSnapshot?.id),
          expected_updated_at: asText(creativeSnapshot?.updated_at),
          instance_id: effectiveInstanceID,
          run_id: runID,
          run_status: 'succeeded',
          run_artifact_ref: artifact,
        });
        if (asText(result.state) === 'blocked') {
          const blockers = asArray(result.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
          throw new Error(blockers || '工作流结果没有写回实例节点。');
        }
        if (result.creative && result.document && onWorkflowInstanceResult) onWorkflowInstanceResult({creative: result.creative, document: result.document, message: `工作流实例已回填运行 ${runID}`});
        else if (result.creative) onCreativeChange?.(result.creative);
      } else {
        const result = await callCapability<{creative: Record<string, any>; document: Record<string, any>}>('media.workbench.canvas.recipe.apply', {
          workspace_root: workspaceRoot,
          creative_id: asText(creativeSnapshot?.id),
          expected_updated_at: asText(creativeSnapshot?.updated_at),
          run_id: runID,
          run_output: {artifact},
        });
        if (result.creative) onCreativeChange?.(result.creative);
      }
      const audit = await callCapability<Record<string, any>>('media.workbench.canvas.v2.audit', {
        workspace_root: workspaceRoot,
        creative_id: asText(creativeSnapshot?.id),
      });
      setRecipeNotice(`工作流产物已回填到${effectiveInstanceID ? '实例节点' : '画布结果节点'}；交付门禁：${audit.delivery_allowed === true ? '可进入交付' : '仍需人工确认来源、许可或质量'}`);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }
  async function preflightAndRunRecipe() {
    if (!recipeBinding || !recipeCandidate || recipeBusy) return;
    setRecipeBusy(true);
    setRecipeError('');
    setRecipeNotice('');
    setTrialRun(null);
    try {
      const preflight = await hostInvoke<Record<string, any>>('preflight_workflow_run', {
        packageId: recipeBinding.workflow_id,
        input: recipeCandidate.runInput,
      });
      if (preflight.ready !== true) {
        setRecipeError(`工作流预检未通过：${asArray(preflight.blockers).join('；') || '检查工作流输入'}`);
        return;
      }
      const started = await hostInvoke<Record<string, any>>('start_workflow_run', {
        packageId: recipeBinding.workflow_id,
        input: recipeCandidate.runInput,
      });
      setTrialRun(started);
      const startedRunID = asText(asRecord(started.run).run_id);
      if (effectiveInstanceID && startedRunID) {
        const recorded = await callCapability<Record<string, any>>('media.workbench.canvas-run.update', {
          workspace_root: workspaceRoot,
          creative_id: asText(creativeSnapshot?.id),
          expected_updated_at: asText(creativeSnapshot?.updated_at),
          instance_id: effectiveInstanceID,
          run_id: startedRunID,
          run_status: asText(asRecord(started.run).status) || 'queued',
        });
        if (asText(recorded.state) === 'blocked') {
          const blockers = asArray(recorded.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
          throw new Error(blockers || '工作流已启动，但 Run 没有写回实例节点。');
        }
        if (recorded.creative && recorded.document && onWorkflowInstanceResult) onWorkflowInstanceResult({creative: recorded.creative, document: recorded.document, message: `工作流实例已绑定运行 ${startedRunID}`});
        else if (recorded.creative) onCreativeChange?.(recorded.creative);
      }
      setRecipeNotice(`工作流实例已启动：${startedRunID || '已提交'}${effectiveInstanceID ? '，Run 已写回画布实例节点' : ''}`);
    } catch (reason) {
      setRecipeError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRecipeBusy(false);
    }
  }

  return (
    <section className="atelier-workflow-view" aria-label="制作流程">
      <div className="atelier-workflow-toolbar">
        <div className="min-w-0">
          <div className="flex items-center gap-2"><Workflow size={15} /><strong>制作流程</strong><span className="atelier-readonly-tag">只读定义</span></div>
          <p>查看已安装工作流的步骤依赖与能力声明。绑定会新建创作稿版本并重置审批。</p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <span className="atelier-workflow-count">{items.length} 个已安装</span>
          <button type="button" className="icon-btn h-7 w-7" title="刷新工作流列表" aria-label="刷新工作流列表" onClick={() => setReloadToken((value) => value + 1)} disabled={loadState === 'loading'}><RefreshCw size={12} /></button>
        </div>
      </div>

      {workspaceRoot && creativeSnapshot?.id ? <div className="atelier-recipe-actions" aria-label="画布工作流封装">
        <button type="button" className="btn h-7" data-testid="canvas-recipe-auto-layout" onClick={() => void autoLayoutCanvas()} disabled={recipeBusy || !creativeSnapshot?.id}>自动整理画布</button>
        <button type="button" className="btn h-7" data-testid="canvas-recipe-compile" onClick={() => void compileRecipeCandidate()} disabled={recipeBusy || !selectedNodeIDs?.length} title={selectedNodeIDs?.length ? `封装所选 ${selectedNodeIDs.length} 个节点为版本化 DAG` : '先选择要封装的画布节点'}>
          {recipeBusy ? <LoaderCircle size={11} className="animate-spin" /> : <Workflow size={11} />}封装所选节点
        </button>
        <button type="button" className="btn h-7" data-testid="canvas-recipe-install" onClick={() => void installRecipeCandidate()} disabled={recipeBusy || !recipeCandidate}>安装候选</button>
        <button type="button" className="btn h-7" data-testid="canvas-recipe-bind" onClick={() => void bindRecipeCandidate()} disabled={recipeBusy || !recipeBinding || !recipeCandidate || !onBind || !selected}>绑定并创建实例</button>
        <button type="button" className="btn h-7" data-testid="canvas-instance-upgrade-preview" onClick={() => void previewRecipeInstanceUpgrade()} disabled={recipeBusy || !recipeCandidate || !recipeBinding || !effectiveInstanceID}>预览实例变更</button>
        <button type="button" className="btn h-7" data-testid="canvas-instance-upgrade-apply" onClick={() => void applyRecipeInstanceUpgrade()} disabled={recipeBusy || !instancePreview || asText(instancePreview.state) === 'blocked'}>应用实例变更</button>
        <button type="button" className="btn h-7" data-testid="canvas-instance-rollback" onClick={() => void rollbackRecipeInstance()} disabled={recipeBusy || !latestVersionHistory || !effectiveInstanceID} title={latestVersionHistory ? `恢复到 ${asText(latestVersionHistory.workflow_id)}@${asText(latestVersionHistory.version)}；既有产物保留` : '当前实例没有可回滚版本'}>回滚上一版</button>
        <button type="button" className="btn h-7" data-testid="canvas-recipe-preflight" onClick={() => void preflightAndRunRecipe()} disabled={recipeBusy || !recipeCandidate || !recipeBinding}>预检并试运行</button>
        <button type="button" className="btn h-7" data-testid="canvas-recipe-apply" onClick={() => void applyTrialResult()} disabled={recipeBusy || !trialRun || !creativeSnapshot?.id}>回填工作流结果</button>
        {recipeCandidate ? <span className="atelier-workflow-count" title={recipeCandidate.archivePath}>{recipeCandidate.workflowId}@{recipeCandidate.version} · {recipeCandidate.stepCount} 步 · {recipeCandidate.inputSlotCount} 输入 · {recipeCandidate.outputCount} 输出</span> : null}
      </div> : null}
      {latestVersionHistory ? <div className="atelier-workflow-state" data-testid="canvas-instance-version-history" role="status">版本历史 {versionHistory.length} 条 · 可回滚至 {asText(latestVersionHistory.workflow_id)}@{asText(latestVersionHistory.version)}；回滚不删除已有产物。</div> : null}
      {recipeNotice ? <div className="atelier-workflow-state" role="status">{recipeNotice}</div> : null}
      {instancePreview ? <section className="atelier-workflow-state" data-instance-upgrade-preview={asText(instancePreview.state)} aria-label="工作流实例升级差异">
        <strong>实例升级差异：{asText(instancePreview.state) === 'blocked' ? '不可升级' : asText(instancePreview.state) === 'noop' ? '无需升级' : '待确认'}</strong>
        <span>{asText(asRecord(instancePreview.from).workflow_id)}@{asText(asRecord(instancePreview.from).version)} → {asText(asRecord(instancePreview.to).workflow_id)}@{asText(asRecord(instancePreview.to).version)}</span>
        <span>保留绑定 {Object.keys(asRecord(instancePreview.kept_bindings)).length} · 移除槽位 {asArray(instancePreview.removed_bindings).length} · 缺必需输入 {asArray(instancePreview.missing_required_slots).length} · 类型冲突 {asArray(instancePreview.type_conflicts).length}</span>
        <code title={asText(instancePreview.preview_token)}>预览 {asText(instancePreview.preview_token).slice(0, 12)}…</code>
      </section> : null}      {recipeError ? <div className="atelier-workflow-state is-error" role="alert">{recipeError}</div> : null}
      {trialRun ? <div className="atelier-workflow-state" role="status">试运行：{asText(asRecord(trialRun.run).status) || '已提交'}{asText(asRecord(trialRun.run).run_id) ? ` · ${asText(asRecord(trialRun.run).run_id)}` : ''}</div> : null}
      {loadState === 'loading' ? <div className="atelier-workflow-state"><LoaderCircle size={15} className="animate-spin" />正在读取已安装工作流…</div> : null}
      {loadState === 'error' ? <div className="atelier-workflow-state is-error" role="alert"><AlertCircle size={15} /><span>{error || '工作流列表读取失败。'}</span><button type="button" className="btn h-7" onClick={() => setReloadToken((value) => value + 1)}>重试</button></div> : null}
      {loadState === 'ready' && !items.length ? (
        <div className="atelier-workflow-empty">
          <Workflow size={21} />
          <strong>当前没有可读取的已安装工作流</strong>
          <span>{issues.length ? `有 ${issues.length} 个工作流未能通过读取校验。` : '安装工作流包后，可在这里查看它的步骤和能力。'}</span>
          {issues.slice(0, 3).map((issue) => <small key={`${issue.workflow_id}@${issue.version}`}>{issue.workflow_id}{issue.version ? ` · ${issue.version}` : ''}：{issue.message}</small>)}
        </div>
      ) : null}

      {loadState === 'ready' && items.length ? (
        <>
          {bindingID && !bindingAvailable ? <div className="atelier-workflow-warning" role="status">
            <AlertCircle size={14} />
            <span>已绑定的 {bindingID}@{bindingVersion} 与当前已安装版本不一致，请核对后重新绑定。</span>
          </div> : null}
          <div className="atelier-workflow-select-row">
            <label htmlFor="atelier-workflow-select">工作流</label>
            <select id="atelier-workflow-select" className="field-input" value={selectedKey} onChange={(event) => setSelectedKey(event.target.value)}>
              {applicableItems.map((item) => <option key={workflowPackageKey(item)} value={workflowPackageKey(item)}>{item.name} · {item.version}{item.enabled ? '' : '（已停用）'}</option>)}
            </select>
            {selected ? <span className={`atelier-workflow-status${selected.enabled ? ' is-enabled' : ''}`}>{selected.enabled ? '已启用' : '已停用'}</span> : null}
          </div>

          {selected ? <>
            <div className="atelier-workflow-summary">
              <div className="atelier-workflow-summary-title"><GitBranch size={15} /><strong>{selected.name}</strong><span className="badge">v{selected.version}</span>{currentBinding ? <span className="badge badge-ok"><Check size={10} />已绑定</span> : null}</div>
              {selected.description ? <p>{selected.description}</p> : null}
              <div className="atelier-workflow-identifiers"><span>{selected.workflow_id}</span><code title={selected.package_digest}>SHA-256 · {selected.package_digest.slice(0, 16)}…</code></div>
            </div>

            <div className="atelier-workflow-section-head"><span>步骤</span><span>{selected.steps.length}</span></div>
            {selected.steps.length ? <div className="atelier-workflow-steps">
              {selected.steps.map((step, index) => <article className="atelier-workflow-step" key={step.id}>
                <div className="atelier-workflow-step-top"><span className="atelier-workflow-step-index">{String(index + 1).padStart(2, '0')}</span><span>{kindLabel(step.kind)}</span>{step.approval_required ? <span className="atelier-workflow-approval">需确认</span> : null}</div>
                <strong>{step.title || step.id}</strong>
                <code>{step.capability_id || '由运行环境处理'}</code>
                <div className="atelier-workflow-dependencies">依赖：{step.depends_on?.length ? step.depends_on.join(' · ') : '无'}</div>
              </article>)}
            </div> : <div className="atelier-workflow-empty-steps">此工作流没有可展示的步骤。</div>}

            <div className="atelier-workflow-section-head"><span>能力</span><span>{selected.capabilities.length}</span></div>
            <div className="atelier-workflow-capabilities">
              {selected.capabilities.length ? selected.capabilities.map((capability) => <code key={capability}>{capability}</code>) : <span>未声明能力</span>}
            </div>

            <div className="atelier-workflow-footer">
              <span>运行记录由 Agent 工作流引擎管理。</span>
              <div className="flex items-center gap-2">
                {bindingID && onBind ? <button type="button" className="btn h-8" disabled={busy || layoutDirty} onClick={() => void onBind(null)} title={layoutDirty ? '先保存画布布局' : '解除当前工作流绑定'}><Unlink size={12} />解除绑定</button> : null}
                {onBind ? <button type="button" className="btn btn-primary h-8" disabled={!selected?.enabled || currentBinding || busy || layoutDirty} onClick={() => selected && void onBind({workflow_id: selected.workflow_id, version: selected.version, package_digest: selected.package_digest})} title={layoutDirty ? '先保存画布布局' : selected?.enabled ? '将此工作流版本记录到创作稿' : '启用后才能绑定'}>{currentBinding ? <><Check size={12} />当前版本已绑定</> : '绑定此版本'}</button> : null}
              </div>
            </div>
            {layoutDirty ? <div className="atelier-workflow-footnote">先保存未完成的画布布局，再绑定工作流。</div> : null}
          </> : null}
        </>
      ) : null}
          {otherItems.length ? <details className="atelier-workflow-other" data-count={otherItems.length}>
            <summary>其他已安装工作流 · {otherItems.length}<small>不归入当前视频制作候选</small></summary>
            <p>以下工作流未声明当前创作台可执行的视频能力。仍可查看，但不会作为本稿的制作流程首选。</p>
            <div className="atelier-workflow-other-list">
              {otherItems.map((item) => <div key={workflowPackageKey(item)} className="atelier-workflow-other-item">
                <strong>{item.name}</strong><span>{item.version}</span><small>{workflowApplicabilityReason(item)}</small>
              </div>)}
            </div>
          </details> : null}
      <ProductionRunHistoryView workspaceRoot={workspaceRoot || ''} creativeSnapshot={creativeSnapshot || {}} />
    </section>
  );
}

type LocalWorkflowActivity = {
  id?: string;
  workflow_run_id?: string;
  source?: string;
  title?: string;
  subtitle?: string;
  status?: string;
  updated_at?: string;
};

function ProductionRunHistoryView({workspaceRoot, creativeSnapshot}: {workspaceRoot: string; creativeSnapshot: Record<string, any>}) {
  const [activity, setActivity] = useState<LocalWorkflowActivity[]>([]);
  const [activityState, setActivityState] = useState<'loading' | 'ready' | 'error'>('loading');
  const [activityError, setActivityError] = useState('');
  const [selectedRunID, setSelectedRunID] = useState('');
  const [projection, setProjection] = useState<Record<string, any> | null>(null);
  const [projectionError, setProjectionError] = useState('');
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState('');
  const [notice, setNotice] = useState('');
  const [reloadToken, setReloadToken] = useState(0);
  const [recipeBusy, setRecipeBusy] = useState(false);
  const [recipeNotice, setRecipeNotice] = useState('');
  const [recipeError, setRecipeError] = useState('');
  const [recipeCandidate, setRecipeCandidate] = useState<{archivePath: string; name: string; workflowId: string; version: string; sha256: string; runInput: Record<string, any>; stepCount: number; inputSlotCount: number; outputCount: number; inputSlots: Array<Record<string, any>>} | null>(null);
  const [recipeInstanceID, setRecipeInstanceID] = useState("");
  const [instancePreview, setInstancePreview] = useState<Record<string, any> | null>(null);
  const [recipeBinding, setRecipeBinding] = useState<WorkflowBindingRef | null>(null);
  const [trialRun, setTrialRun] = useState<Record<string, any> | null>(null);
  const [detailToken, setDetailToken] = useState(0);

  useEffect(() => {
    let active = true;
    setActivityState('loading');
    setActivityError('');
    hostInvoke<LocalWorkflowActivity[]>('list_local_activity', {limit: 100}).then((items) => {
      if (!active) return;
      const runs = asArray(items).filter((item) => asText(item.source) === 'workflow' && asText(item.workflow_run_id || item.id));
      setActivity(runs);
      setSelectedRunID((current) => current && runs.some((item) => asText(item.workflow_run_id || item.id) === current)
        ? current
        : asText(runs[0]?.workflow_run_id || runs[0]?.id));
      setActivityState('ready');
    }).catch((reason) => {
      if (!active) return;
      setActivityError(reason instanceof Error ? reason.message : String(reason));
      setActivityState('error');
    });
    return () => { active = false; };
  }, [reloadToken]);

  useEffect(() => {
    if (!selectedRunID) {
      setProjection(null);
      return;
    }
    let active = true;
    setBusy(true);
    setProjectionError('');
    setNotice('');
    (async () => {
      const snapshot = await hostInvoke<Record<string, any>>('get_workflow_run', {runId: selectedRunID});
      const runInput = asRecord(asRecord(asRecord(snapshot.interaction).business_context).input);
      const productionInput = asRecord(runInput.production);
      const productionID = asText(runInput.production_id || runInput.production_record_id || productionInput.production_record_id || productionInput.id);
      let productionRecord: Record<string, any> = {};
      if (productionID && workspaceRoot) {
        const result = await callCapability<{production?: Record<string, any>}>('media.workbench.production.get', {
          workspace_root: workspaceRoot,
          production_id: productionID,
        });
        productionRecord = asRecord(result.production);
      }
      const runArtifacts = asArray(asRecord(snapshot.run).artifacts);
      const candidateRefs = runArtifacts
        .filter((item) => asText(item.artifact_type).toLowerCase().includes('candidate') || asText(item.artifact_id).startsWith('candidate-'))
        .map((item) => ({candidate_id: asText(item.artifact_id), status: 'recorded', source: 'workflow_run'}));
      const qaRefs = runArtifacts
        .filter((item) => /qa|quality/i.test(asText(item.artifact_type)) || /^qa-/i.test(asText(item.artifact_id)))
        .map((item) => ({qa_id: asText(item.artifact_id), status: 'recorded', source: 'workflow_run'}));
      const result = await callCapability<Record<string, any>>('media.workbench.production.run.project', {
        workflow_run_id: selectedRunID,
        workflow_run: snapshot,
        creative_id: asText(creativeSnapshot?.id),
        creative_revision: Number(creativeSnapshot.revision) || undefined,
        creative_snapshot: creativeSnapshot,
        project_id: asText(asRecord(creativeSnapshot.links).project_id),
        candidate_refs: candidateRefs,
        qa_refs: qaRefs,
        production_id: productionID,
        production_record: productionRecord,
      });
      if (active) setProjection(result);
    })().catch((reason) => {
      if (!active) return;
      setProjection(null);
      setProjectionError(reason instanceof Error ? reason.message : String(reason));
    }).finally(() => { if (active) setBusy(false); });
    return () => { active = false; };
  }, [selectedRunID, detailToken, workspaceRoot, creativeSnapshot]);

  const steps = asArray(asRecord(projection?.run).steps);
  const candidateRefs = asArray(asRecord(projection?.candidates).items);
  const qaRefs = asArray(asRecord(projection?.qa_reports).items);
  const approvalProjection = asRecord(projection?.approvals);
  const approvals = [...asArray(approvalProjection.runtime), ...asArray(asRecord(approvalProjection.production).items)];
  const productionRecord = asRecord(projection?.production_record);
  const recovery = asRecord(projection?.recovery);
  const interactionRequest = asRecord(projection?.interaction_request);
  const selectedActivity = activity.find((item) => asText(item.workflow_run_id || item.id) === selectedRunID);
  const recoverySummary = projectRunRecoveryState({
    run: asRecord(projection?.run),
    blockers: asArray(projection?.blockers),
    recovery,
    interactionRequest,
  });
  const statusLabel = (value: string) => ({queued: '排队中', running: '执行中', waiting: '等待处理', succeeded: '已完成', failed: '失败', canceled: '已取消'}[value] || value || '未知');

  async function submitFeedback() {
    if (!selectedRunID || !feedback.trim()) return;
    setBusy(true);
    setProjectionError('');
    try {
      await hostInvoke('resume_workflow_run', {runId: selectedRunID, feedback: feedback.trim()});
      setFeedback('');
      setNotice('Agent 已接收反馈，运行状态会在刷新后更新。');
      setDetailToken((value) => value + 1);
    } catch (reason) {
      setProjectionError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="atelier-run-history" aria-label="生产运行记录">
      <div className="atelier-workflow-toolbar">
        <div className="min-w-0">
          <div className="flex items-center gap-2"><Activity size={14} /><strong>运行记录</strong><span className="atelier-readonly-tag">Agent 运行事实源</span></div>
          <p>读取本机工作流进度、输入版本和生产关联。运行状态保存在 Agent 中。</p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <span className="atelier-workflow-count">{activity.length} 条记录</span>
          <button type="button" className="icon-btn h-7 w-7" title="刷新运行记录" aria-label="刷新运行记录" onClick={() => setReloadToken((value) => value + 1)} disabled={activityState === 'loading'}><RefreshCw size={12} /></button>
        </div>
      </div>

      {activityState === 'loading' ? <div className="atelier-workflow-state"><LoaderCircle size={15} className="animate-spin" />正在读取运行记录…</div> : null}
      {activityState === 'error' ? <div className="atelier-workflow-state is-error" role="alert"><AlertCircle size={15} /><span>{activityError || '运行记录读取失败。'}</span><button type="button" className="btn h-7" onClick={() => setReloadToken((value) => value + 1)}>重试</button></div> : null}
      {activityState === 'ready' && !activity.length ? <div className="atelier-workflow-empty atelier-run-empty"><Activity size={20} /><strong>还没有工作流运行记录</strong><span>先在 Agent 中运行“生成产品宣传片”或已绑定工作流，完成首个步骤后回到这里查看进度。</span><div className="atelier-run-empty-actions"><button type="button" className="btn h-7" onClick={() => setReloadToken((value) => value + 1)}><RefreshCw size={11} />刷新记录</button><small>不会自动创建运行，也不会改写创作稿。</small></div></div> : null}
      {activityState === 'ready' && activity.length ? <>
        <div className="atelier-workflow-select-row">
          <label htmlFor="atelier-run-select">运行记录</label>
          <select id="atelier-run-select" className="field-input" value={selectedRunID} onChange={(event) => setSelectedRunID(event.target.value)}>
            {activity.map((item) => {
              const id = asText(item.workflow_run_id || item.id);
              return <option key={id} value={id}>{asText(item.title) || '本机工作流'} · {statusLabel(asText(item.status))} · {id}</option>;
            })}
          </select>
          <button type="button" className="btn h-8" onClick={() => setDetailToken((value) => value + 1)} disabled={busy || !selectedRunID}><RefreshCw size={11} />读取</button>
        </div>
        {busy && !projection ? <div className="atelier-workflow-state"><LoaderCircle size={15} className="animate-spin" />正在读取运行详情…</div> : null}
        {projectionError ? <div className="atelier-workflow-state is-error" role="alert"><AlertCircle size={14} /><span>{projectionError}</span><button type="button" className="btn h-7" onClick={() => setDetailToken((value) => value + 1)} disabled={busy || !selectedRunID}><RefreshCw size={11} />重试读取当前运行</button></div> : null}
        {projection ? <>
          <div className={`atelier-run-recovery-summary is-${recoverySummary.tone}`} role={recoverySummary.tone === 'ok' ? 'status' : 'alert'} data-action-kind={recoverySummary.actionKind}>
            <span className="atelier-run-recovery-eyebrow">{recoverySummary.eyebrow}</span>
            <strong>{recoverySummary.title}</strong>
            <p>{recoverySummary.detail}</p>
            <div className="atelier-run-recovery-summary-foot"><small>{recoverySummary.actionLabel}</small>{recoverySummary.actionKind === 'inspect' ? <button type="button" className="btn h-7" onClick={() => setDetailToken((value) => value + 1)}>查看最新状态</button> : null}</div>
          </div>
          <div className={projection.state === 'stale' || projection.state === 'blocked' ? 'atelier-workflow-warning' : 'atelier-run-summary'} role="status">
            <div className="atelier-run-summary-top"><strong>{asText(selectedActivity?.title) || asText(asRecord(projection.workflow).id)}</strong><span className={`atelier-run-status is-${asText(asRecord(projection.run).status)}`}>{statusLabel(asText(asRecord(projection.run).status))}</span></div>
            <code>{asText(projection.run_id)}</code>
            <div className="atelier-run-summary-meta">
              <span>工作流 {asText(asRecord(projection.workflow).id)} · {asText(asRecord(projection.workflow).version)}</span>
              <span>运行输入：{asText(asRecord(asRecord(projection.inputs).creative).creative_id) || '未关联'} · 第 {asText(asRecord(asRecord(projection.inputs).creative).revision) || '—'} 版</span>
              {Number(asRecord(asRecord(projection.inputs).current_creative).revision) > 0 ? <span>当前版本：第 {asText(asRecord(asRecord(projection.inputs).current_creative).revision)} 版</span> : null}
              <span>步骤 {steps.filter((step) => asText(step.status) === 'succeeded').length}/{steps.length}</span>
            </div>
          </div>

          <div className="atelier-workflow-section-head"><span>执行步骤</span><span>{steps.length}</span></div>
          {steps.length ? <div className="atelier-run-steps">{steps.map((step, index) => <div className="atelier-run-step" key={asText(step.step_id)}>
            <span className="atelier-workflow-step-index">{String(index + 1).padStart(2, '0')}</span><strong>{asText(step.title) || asText(step.step_id)}</strong><span className={`atelier-run-step-status is-${asText(step.status)}`}>{statusLabel(asText(step.status))}</span>
            {asText(step.error) ? <small>{asText(step.error)}</small> : null}
          </div>)}</div> : <div className="atelier-workflow-empty-steps">运行没有可展示的步骤。</div>}

          <div className="atelier-run-references">
            <span>候选 {candidateRefs.length}</span><span>QA {qaRefs.length}</span><span>审批 {approvals.length}</span>
            {productionRecord.available && productionRecord.match_status === 'matched' ? <span>ProductionRecord {asText(productionRecord.id)} · r{asText(productionRecord.revision)}</span> : productionRecord.available ? <span>ProductionRecord {asText(productionRecord.id)} · 未核实运行关联</span> : <span>尚未关联 ProductionRecord</span>}
          </div>

          {recoverySummary.showFeedback ? <div className="atelier-run-recovery">
            {asText(interactionRequest.description) ? <p className="atelier-workflow-footnote">{asText(interactionRequest.description)}</p> : null}
            <label htmlFor="atelier-run-feedback">继续前给工作流的反馈</label>
            <textarea id="atelier-run-feedback" className="field-input" rows={2} value={feedback} onChange={(event) => setFeedback(event.target.value)} placeholder="写下要补充或调整的内容" />
            <button type="button" className="btn btn-primary h-8 self-start" disabled={busy || !feedback.trim()} onClick={() => void submitFeedback()}><Play size={11} />提交反馈并继续</button>
          </div> : null}
          {notice ? <div className="atelier-workflow-footnote" role="status">{notice}</div> : null}
        </> : null}
      </> : null}
    </section>
  );
}

const TYPE_STYLE: Record<string, {label: string; color: string; background: string}> = {
  asset_anchor: {label: '资产锚点', color: '#91b7a0', background: 'rgba(79,115,95,.18)'},
  scene: {label: '场景', color: '#9bc3a7', background: 'rgba(70,123,91,.16)'},
  shot: {label: '镜头', color: '#d6b978', background: 'rgba(145,111,50,.16)'},
  script_beat: {label: '脚本节拍', color: '#d79a88', background: 'rgba(145,82,66,.17)'},
  research_source: {label: '资料来源', color: '#8db9a9', background: 'rgba(62,112,96,.17)'},
  research_claim: {label: '事实主张', color: '#d9928d', background: 'rgba(140,72,72,.17)'},
  source_manifest: {label: '来源素材', color: '#c8b27c', background: 'rgba(128,108,58,.17)'},
  style_profile: {label: '风格画像', color: '#96bea4', background: 'rgba(72,120,94,.17)'},
  style_audit: {label: '原创性审查', color: '#d99b8b', background: 'rgba(140,74,64,.17)'},
  candidate: {label: '候选', color: '#b9a1c7', background: 'rgba(104,80,125,.16)'},
  note: {label: '备注', color: '#c8c3b5', background: 'rgba(105,100,84,.16)'},
  frame: {label: '画框', color: '#8fb3b1', background: 'rgba(74,119,117,.12)'},
  generator: {label: '生成节点', color: '#83b9c9', background: 'rgba(62,112,132,.18)'},
  operation: {label: '处理节点', color: '#c2a7d6', background: 'rgba(104,80,125,.18)'},
  workflow: {label: '工作流节点', color: '#d1ad72', background: 'rgba(132,101,48,.18)'},
  artifact: {label: '产物', color: '#a9c4b1', background: 'rgba(75,112,88,.16)'},
  character: {label: '角色', color: '#d8ad87', background: 'rgba(138,88,56,.18)'},
};

function safeSourceURL(value: unknown): string {
  const url = asText(value).trim();
  return /^https?:\/\//i.test(url) ? url : '';
}

function sourceBooleanLabel(value: unknown, yes: string, no: string): string {
  return typeof value === 'boolean' ? (value ? yes : no) : '待补';
}

function sourcePermissionLabel(value: unknown): {state: string; label: string} {
  const state = asText(value).trim().toLowerCase();
  if (state === 'allowed') return {state, label: '允许'};
  if (state === 'denied') return {state, label: '禁止'};
  return {state: 'unknown', label: '待确认'};
}

function sourceTypeLabel(value: unknown): string {
  const type = asText(value);
  return ({local: '本地文件', user: '用户提供', download: '网络下载', stock: '素材库', generator: '生成素材', reference: '参考素材'} as Record<string, string>)[type] || type || '未登记';
}

function sourceByteLabel(value: unknown): string {
  const bytes = Number(value);
  if (!Number.isFinite(bytes) || bytes <= 0) return '未登记';
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${bytes} B`;
}

function stylePercent(value: unknown): string {
  const score = Number(value);
  return Number.isFinite(score) ? `${Math.round(score * 100)}%` : '未评估';
}

function AtelierStyleProfileDetails({profile}: {profile: Record<string, any>}) {
  const transferable = asArray(profile.transferable_rules).map(asRecord);
  const nonTransferable = asArray(profile.non_transferable_rules).map(asRecord);
  const palette = asArray(profile.palette).map(asRecord).filter((color) => /^#[0-9a-f]{6}$/i.test(asText(color.hex)));
  const sourceHash = asText(profile.source_sha256);
  const state = asText(profile.state) || 'missing';

  return <section className="atelier-style-details" data-style-state={state}>
    <div className="atelier-style-head"><strong>参考风格画像</strong><span data-state={state}>{asText(profile.state_label) || '画像状态待确认'}</span></div>
    {state !== 'ready' ? <div className="atelier-style-empty" role="status">{asText(profile.subtitle) || '画像文件不可用'}</div> : <>
      <div className="atelier-style-meta"><span>参考文件</span><span>{asText(profile.source_path) || '路径未登记'}</span></div>
      <div className="atelier-style-meta"><span>来源哈希</span><span title={sourceHash}>{asText(profile.source_hash_match_label) || (sourceHash ? `${sourceHash.slice(0, 12)}…${sourceHash.slice(-8)}` : '待核对')}</span></div>
      <div className="atelier-style-meta"><span>分析范围</span><span>{Number(profile.source_width) > 0 && Number(profile.source_height) > 0 ? `${profile.source_width} × ${profile.source_height}` : '画幅未登记'}{Number(profile.source_duration_seconds) > 0 ? ` · ${Number(profile.source_duration_seconds).toFixed(1)} 秒` : ''}</span></div>
      <div className="atelier-style-meta"><span>视觉特征</span><span>{asText(profile.subtitle) || '特征未登记'}</span></div>
      {palette.length ? <div className="atelier-style-palette" aria-label="参考主色">{palette.map((color, index) => <span key={`${asText(color.hex)}-${index}`} title={`${asText(color.hex)} · ${stylePercent(color.share)}`} style={{backgroundColor: asText(color.hex)}} />)}</div> : null}
      <div className="atelier-style-meta"><span>剪辑节奏</span><span>{Number(profile.shot_count) || 0} 镜头 · 中位 {Number(profile.median_shot_seconds) > 0 ? `${Number(profile.median_shot_seconds).toFixed(1)} 秒` : '未标注'} · {Number(profile.cuts_per_minute) > 0 ? `${Number(profile.cuts_per_minute).toFixed(1)} 次/分钟` : '切点未标注'}</span></div>
      <div className="atelier-style-rule-group"><strong>可迁移规则 · {transferable.length}</strong>{transferable.length ? transferable.map((rule, index) => <div key={`${asText(rule.dimension)}-${index}`}><span>{asText(rule.rule) || asText(rule.dimension)}</span>{asText(rule.observed) ? <small>{asText(rule.observed)}</small> : null}</div>) : <span className="atelier-style-empty">画像未标记可迁移维度</span>}</div>
      {nonTransferable.length ? <div className="atelier-style-rule-group is-restricted"><strong>画像标注的不可迁移项</strong>{nonTransferable.map((rule, index) => <div key={`${asText(rule.dimension)}-${index}`}><span>{asText(rule.rule) || asText(rule.dimension)}</span>{asText(rule.observed) ? <small>{asText(rule.observed)}</small> : null}</div>)}</div> : null}
      <div className="atelier-style-footnote">可迁移维度只描述创作方法，不代表版权许可。</div>
    </>}
  </section>;
}

function AtelierStyleAuditDetails({audit}: {audit: Record<string, any>}) {
  const fidelity = asRecord(audit.style_fidelity);
  const similarity = asRecord(audit.content_similarity);
  const identity = asRecord(audit.identity_risk);
  const blockers = asArray(audit.blockers).map(asRecord);
  const warnings = asArray(audit.warnings).map(asRecord);
  const transferable = asArray(audit.transferable_rules).map(asText).filter(Boolean);
  const nonTransferable = asArray(audit.non_transferable_elements).map(asText).filter(Boolean);
  const state = asText(audit.state) || 'missing';
  const decision = ({approved: '通过', needs_review: '需复核', blocked: '阻断'} as Record<string, string>)[asText(audit.decision)] || '未审查';

  return <section className="atelier-style-details" data-style-state={state}>
    <div className="atelier-style-head"><strong>原创性与风格审查</strong><span data-state={state}>{asText(audit.state_label) || '审查状态待确认'}</span></div>
    {state !== 'approved' && state !== 'needs_review' && state !== 'blocked' ? <div className="atelier-style-empty" role="status">{asText(audit.subtitle) || '审查报告不可用'}</div> : <>
      <div className="atelier-style-metrics">
        <div><span>风格保真</span><strong>{stylePercent(fidelity.score)}</strong></div>
        <div><span>内容相似</span><strong>{stylePercent(similarity.score)}</strong></div>
        <div><span>身份风险</span><strong data-state={asText(identity.status)}>{asText(identity.status) || '未评估'} · {stylePercent(identity.score)}</strong></div>
      </div>
      <div className="atelier-style-meta"><span>审查结论</span><span>{decision}{audit.manual_review_required ? ' · 需要人工复核' : ''}</span></div>
      <div className="atelier-style-meta"><span>对比产物</span><span>{asText(audit.target_profile_id) || '目标画像未登记'}</span></div>
      <div className="atelier-style-meta"><span>目标版本</span><span>{asText(audit.target_freshness_label) || '目标版本待核对'}</span></div>
      {similarity.exact_source_file ? <div className="atelier-style-alert" role="alert">目标文件与参考文件相同，不能作为原创性通过依据。</div> : null}
      {asText(identity.note) ? <div className="atelier-style-note">{asText(identity.note)}</div> : null}
      {asArray(identity.flags).length ? <div className="atelier-style-note">身份风险项：{asArray(identity.flags).map(asText).filter(Boolean).join(' · ')}</div> : null}
      {blockers.length ? <div className="atelier-style-rule-group is-restricted"><strong>阻断项 · {blockers.length}</strong>{blockers.map((item, index) => <div key={`${asText(item.code)}-${index}`}><span>{asText(item.message) || asText(item.code) || '审查阻断'}</span>{asText(item.remedy) ? <small>{asText(item.remedy)}</small> : null}</div>)}</div> : null}
      {warnings.length ? <div className="atelier-style-rule-group is-review"><strong>待复核 · {warnings.length}</strong>{warnings.map((item, index) => <div key={`${asText(item.code)}-${index}`}><span>{asText(item.message) || asText(item.code) || '需要复核'}</span>{asText(item.remedy) ? <small>{asText(item.remedy)}</small> : null}</div>)}</div> : null}
      {transferable.length ? <div className="atelier-style-rule-group"><strong>审查列出的可迁移规则</strong>{transferable.map((rule, index) => <div key={`${rule}-${index}`}><span>{rule}</span></div>)}</div> : null}
      {nonTransferable.length ? <div className="atelier-style-rule-group is-restricted"><strong>不得照搬</strong>{nonTransferable.map((rule, index) => <div key={`${rule}-${index}`}><span>{rule}</span></div>)}</div> : null}
    </>}
  </section>;
}

function AtelierSourceManifestDetails({source, usageLabels, workspaceRoot}: {source: Record<string, any>; usageLabels: string[]; workspaceRoot?: string}) {
  const sourceRef = asText(source.source_manifest_ref).trim();
  const media = asRecord(source.media);
  const issues = asArray(source.validation_issues).map(asRecord).filter((issue) => Object.keys(issue).length > 0);
  const pageURL = safeSourceURL(source.page_url);
  const sourceURLValue = asText(source.source_url).trim();
  const sourceURL = safeSourceURL(sourceURLValue);
  const licenseURL = safeSourceURL(source.license_url);
  const license = asText(source.license);
  const hash = asText(source.sha256);
  const shotIDs = asArray(source.usage_shot_ids).map(asText).filter(Boolean);
  const transformations = asArray(source.transformations).map(asText).filter(Boolean);
  const width = Number(source.width);
  const height = Number(source.height);
  const duration = Number(source.duration_seconds);
  const styleTransfer = asRecord(source.style_transfer);
  const styleProfile = asRecord(styleTransfer.profile);
  const styleAudit = asRecord(styleTransfer.audit);
  const styleProfileID = asText(styleTransfer.style_profile_id);
  const styleAuditID = asText(styleTransfer.originality_report_id);
  const verificationKey = [sourceRef, asText(source.path), hash, asText(source.size_bytes)].join('|');
  const verificationKeyRef = useRef(verificationKey);
  const [integrityResult, setIntegrityResult] = useState<Record<string, any> | null>(null);
  const [integrityBusy, setIntegrityBusy] = useState(false);
  const [integrityError, setIntegrityError] = useState('');
  const styleSummaryState = styleAuditID
    ? asText(styleAudit.state) || 'missing'
    : styleProfileID ? asText(styleProfile.state) || 'missing' : 'unlinked';
  const styleSummaryLabel = styleAuditID
    ? asText(styleAudit.state_label) || '审查报告状态待确认'
    : styleProfileID ? asText(styleProfile.state_label) || '画像状态待确认' : '未关联风格画像';
  const permissions = asRecord(source.permissions);
  const permissionScopes = [
    ['project_draft_use', '稿件草稿'],
    ['cross_project_reuse', '跨项目复用'],
    ['public_output', '公开成片'],
    ['asset_redistribution', '资产再分发'],
  ] as const;

  useEffect(() => {
    verificationKeyRef.current = verificationKey;
    setIntegrityResult(null);
    setIntegrityBusy(false);
    setIntegrityError('');
  }, [verificationKey]);

  async function verifyIntegrity() {
    if (!workspaceRoot || !sourceRef || integrityBusy) return;
    const requestKey = verificationKey;
    setIntegrityBusy(true);
    setIntegrityResult(null);
    setIntegrityError('');
    try {
      const result = await callCapability<Record<string, any>>('media.workbench.source.integrity.verify', {
        workspace_root: workspaceRoot,
        source_manifest_ref: sourceRef,
      });
      if (verificationKeyRef.current === requestKey) setIntegrityResult(asRecord(result));
    } catch {
      if (verificationKeyRef.current === requestKey) setIntegrityError('文件校验失败，请确认来源记录和文件可读取后重试。');
    } finally {
      if (verificationKeyRef.current === requestKey) setIntegrityBusy(false);
    }
  }

  return <section className="atelier-source-details" data-source-state={asText(source.state) || 'missing'}>
    <div className="atelier-source-state"><strong>许可状态</strong><span data-state={asText(source.state)}>{asText(source.state_label) || '状态待核验'}</span></div>
    <dl>
      <div><dt>来源</dt><dd>{sourceTypeLabel(source.source_type)}{asText(source.provider) ? ` · ${asText(source.provider)}` : ''}</dd></div>
      <div><dt>作者</dt><dd>{asText(source.author) || '未登记'}</dd></div>
      <div><dt>来源页面</dt><dd>{pageURL ? <a href={pageURL} target="_blank" rel="noreferrer">打开来源页面</a> : '来源页面待补'}</dd></div>
      <div><dt>原始素材地址</dt><dd>{sourceURL ? <a href={sourceURL} target="_blank" rel="noreferrer">打开素材地址</a> : sourceURLValue ? '地址格式无效' : pageURL ? '待补 · 来源页面已登记' : '待补'}</dd></div>
      <div><dt>使用对象</dt><dd>{usageLabels.length ? usageLabels.join(' · ') : '尚未登记具体使用对象'}</dd></div>
      <div><dt>许可</dt><dd>{license === 'unknown' ? '未注明' : license || '未登记'}{licenseURL ? <> · <a href={licenseURL} target="_blank" rel="noreferrer">许可说明</a></> : null}</dd></div>
      <div><dt>商用</dt><dd>{sourceBooleanLabel(source.commercial_use, '允许', '禁止')}</dd></div>
      <div><dt>使用范围</dt><dd><div className="atelier-source-permission-list" aria-label="四项使用权限">
        {permissionScopes.map(([scope, label]) => {
          const permission = sourcePermissionLabel(permissions[scope]);
          return <span className="atelier-source-permission" data-state={permission.state} key={scope}>{label} · {permission.label}</span>;
        })}
      </div></dd></div>
      <div><dt>署名</dt><dd>{sourceBooleanLabel(source.attribution_required, '需要署名', '无需署名')}{asText(source.attribution) ? ` · ${asText(source.attribution)}` : ''}</dd></div>
      <div><dt>用途</dt><dd>{asText(source.usage_purpose) || '未登记'}</dd></div>
      {shotIDs.length ? <div><dt>关联镜头</dt><dd>{shotIDs.join(' · ')}</dd></div> : null}
      {transformations.length ? <div><dt>处理记录</dt><dd>{transformations.join(' · ')}</dd></div> : null}
      {asText(source.usage_notes) ? <div><dt>用途备注</dt><dd>{asText(source.usage_notes)}</dd></div> : null}
      <div><dt>文件</dt><dd>{media.state === 'ready' ? '可读取' : media.state === 'unavailable' ? '文件不可读取' : '未找到文件'} · {asText(source.mime) || 'MIME 未登记'} · {sourceByteLabel(source.size_bytes)}</dd></div>
      <div><dt>完整性</dt><dd title={hash}>{hash ? `${hash.slice(0, 12)}…${hash.slice(-8)}` : 'SHA-256 待补'}{width > 0 && height > 0 ? ` · ${width} × ${height}` : ''}{duration > 0 ? ` · ${duration.toFixed(1)} 秒` : ''}</dd></div>
      <div><dt>文件校验</dt><dd>
        <div className="atelier-integrity-actions">
          <button type="button" className="btn h-6" onClick={() => void verifyIntegrity()} disabled={!workspaceRoot || !sourceRef || integrityBusy} title="只读取来源文件，核对登记的大小和 SHA-256">
            {integrityBusy ? <LoaderCircle size={10} className="animate-spin" /> : <RefreshCw size={10} />}{integrityBusy ? '正在校验' : '校验文件'}
          </button>
          <span className="atelier-integrity-result" data-state={asText(integrityResult?.state) || (integrityError ? 'error' : 'idle')} role={integrityError ? 'alert' : 'status'}>
            {integrityBusy ? '正在读取文件…' : integrityError || asText(integrityResult?.state_label) || '尚未校验'}
          </span>
        </div>
        {integrityResult?.actual_sha256 ? <small className="atelier-integrity-hash" title={asText(integrityResult.actual_sha256)}>SHA-256 · {asText(integrityResult.actual_sha256).slice(0, 12)}…{asText(integrityResult.actual_sha256).slice(-8)}</small> : null}
        {integrityResult?.actual_size_bytes !== undefined ? <small className="atelier-integrity-hash">登记 {sourceByteLabel(integrityResult.expected_size_bytes)} · 文件 {sourceByteLabel(integrityResult.actual_size_bytes)}</small> : null}
        <small className="atelier-integrity-note">文件一致不代表许可已核验。</small>
      </dd></div>
    </dl>
    <section className="atelier-style-summary" data-style-state={styleSummaryState}>
      <div className="atelier-style-head"><strong>风格参考</strong><span data-state={styleSummaryState}>{styleSummaryLabel}</span></div>
      <div className="atelier-style-meta"><span>来源哈希</span><span>{styleProfileID ? asText(styleTransfer.source_hash_match_label) || '待核对' : '未关联画像'}</span></div>
      <div className="atelier-style-meta"><span>迁移标记</span><span>{asText(styleTransfer.transfer_marker_label) || '未登记风格参考'}</span></div>
      <div className="atelier-style-meta"><span>画像规则</span><span>{styleProfile.state === 'ready' ? `${Number(styleProfile.transferable_rule_count) || 0} 项可迁移` : asText(styleProfile.state_label) || '尚无画像'}</span></div>
      <div className="atelier-style-meta"><span>审查报告</span><span>{styleAuditID ? asText(styleAudit.state_label) || '报告状态待确认' : '尚未指定'}</span></div>
      <div className="atelier-style-footnote">可迁移规则和来源标记均不代表版权许可。</div>
    </section>
    {issues.length ? <div className="atelier-source-issues" role="status"><strong>待补信息 · {issues.length}</strong>{issues.map((issue, index) => <span key={`${asText(issue.code)}-${index}`} title={asText(issue.path)}>{asText(issue.message) || asText(issue.code) || '来源信息需要检查'}</span>)}</div> : null}
  </section>;
}

type NodeRect = {x: number; y: number; width: number; height: number};
type NodeOrigin = {id: string; x: number; y: number};
type StageSize = {width: number; height: number};
type Marquee = {x: number; y: number; width: number; height: number};
type Interaction =
  | {kind: 'pan'; startX: number; startY: number; originX: number; originY: number}
  | {kind: 'node'; startX: number; startY: number; origins: NodeOrigin[]; before: Record<string, any>; moved: boolean}
  | {kind: 'marquee'; startX: number; startY: number; additive: boolean; baseSelection: string[]}
  | {kind: 'resize'; startX: number; startY: number; nodeID: string; handle: CanvasResizeHandle; before: Record<string, any>; beforeRect: CanvasLayoutRect; moved: boolean};
type ConnectionDrag = {
  sourceID: string;
  sourcePortID: string;
  start: {x: number; y: number};
  current: {x: number; y: number};
  targetID: string;
  targetPortID: string;
  compatible: boolean;
  reason: string;
};
type PendingConnection = {
  sourceID: string;
  targetID: string;
  resolution: CanvasPortResolution;
  options: CanvasRelationOption[];
  clientX: number;
  clientY: number;
};

function AtelierNodeMedia({media, refType, workspaceRoot, active}: {
  media: Record<string, any>;
  refType: string;
  workspaceRoot?: string;
  active: boolean;
}) {
  const previewRef = useRef<HTMLDivElement | null>(null);
  const objectURL = useRef('');
  const loadingKey = useRef('');
  const [nearViewport, setNearViewport] = useState(false);
  const [previewURL, setPreviewURL] = useState('');
  const [previewState, setPreviewState] = useState<'idle' | 'loading' | 'ready' | 'error'>('idle');
  const key = `${asText(media.artifact_id)}|${asText(media.preview_path)}|${asText(media.kind)}`;
  const kind = asText(media.kind);
  const previewPath = asText(media.preview_path);
  const artifactID = asText(media.artifact_id);

  useEffect(() => {
    const element = previewRef.current;
    if (!element) return;
    if (!('IntersectionObserver' in window)) {
      setNearViewport(true);
      return;
    }
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) setNearViewport(true);
    }, {rootMargin: '220px'});
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  useEffect(() => () => {
    if (objectURL.current) URL.revokeObjectURL(objectURL.current);
  }, []);

  const shouldLoad = kind === 'image'
    ? nearViewport && Boolean(artifactID || previewPath)
    : (kind === 'video' || kind === 'audio') && active && Boolean(artifactID || previewPath);

  useEffect(() => {
    if (!workspaceRoot || !shouldLoad || objectURL.current || loadingKey.current === key) return;
    let cancelled = false;
    loadingKey.current = key;
    setPreviewState('loading');
    void (async () => {
      try {
        const result = artifactID
          ? await readArtifact(workspaceRoot, artifactID)
          : await readPreviewFile(workspaceRoot, previewPath);
        const extension = (kind === 'video' ? asText(result.kind) : previewPath).toLowerCase();
        const contentType = result.kind || (extension.endsWith('.png') ? 'image/png' : extension.endsWith('.webp') ? 'image/webp' : extension.endsWith('.gif') ? 'image/gif' : extension.endsWith('.mp4') ? 'video/mp4' : extension.endsWith('.webm') ? 'video/webm' : 'image/jpeg');
        const nextURL = URL.createObjectURL(bytesToBlob(result.bytes, contentType));
        if (cancelled) {
          URL.revokeObjectURL(nextURL);
          return;
        }
        objectURL.current = nextURL;
        setPreviewURL(nextURL);
        setPreviewState('ready');
      } catch {
        if (!cancelled) setPreviewState('error');
      } finally {
        if (loadingKey.current === key) loadingKey.current = '';
      }
    })();
    return () => { cancelled = true; };
  }, [artifactID, key, kind, previewPath, shouldLoad, workspaceRoot]);

  const Icon = kind === 'image' ? ImageIcon : kind === 'audio' ? Music2 : Film;
  const emptyLabel = media.state === 'unavailable'
    ? '素材引用不可用'
    : refType === 'shot' ? '暂无镜头素材'
      : refType === 'asset_anchor' ? '未关联标准素材'
        : '暂无可预览证据';
  const waitingLabel = (kind === 'video' || kind === 'audio') && !active ? '选中节点后加载预览' : '预览尚未就绪';
  const statusLabel = normalizeCanvasTakeCopy(asText(media.status_label)) || '待确认';
  const hasVisiblePreview = Boolean(previewURL && previewState === 'ready' && (kind === 'image' || active));
  const durationTitle = asText(media.duration_title);

  return <div className="atelier-node-media" data-state={media.state || 'missing'} ref={previewRef}>
    <div className="atelier-node-media-frame">
      {hasVisiblePreview && kind === 'image' ? <img src={previewURL} alt="" draggable={false} onError={() => setPreviewState('error')} /> : null}
      {hasVisiblePreview && kind === 'video' ? <video src={previewURL} muted autoPlay loop playsInline preload="metadata" aria-label="视频素材预览" onError={() => setPreviewState('error')} /> : null}
      {hasVisiblePreview && kind === 'audio' ? <audio src={previewURL} controls preload="metadata" aria-label="音频素材预览" onError={() => setPreviewState('error')} /> : null}
      {!hasVisiblePreview || previewState === 'error' ? <div className="atelier-node-media-placeholder">
        {previewState === 'loading' ? <LoaderCircle size={14} className="animate-spin" /> : <Icon size={14} />}
        <span>{previewState === 'error' ? '预览暂不可用' : media.state === 'ready' ? waitingLabel : emptyLabel}</span>
      </div> : null}
      {hasVisiblePreview && kind !== 'audio' ? <div className="atelier-node-media-badges">
        <span>{asText(media.version_label) || '当前版本'}</span>
        <span data-status={asText(media.status)}>{statusLabel}</span>
      </div> : null}
    </div>
    <div className="atelier-node-media-meta" title={[asText(media.version_label), durationTitle, asText(media.source_label), statusLabel].filter(Boolean).join(' · ')}>
      <span className="atelier-node-media-version">{asText(media.version_label) || '未登记版本'}</span>
      {asText(media.duration_label) ? <span className="atelier-node-media-duration" title={durationTitle}>{asText(media.duration_label)}</span> : null}
      <span className="atelier-node-media-source">{asText(media.source_label) || '来源未登记'}</span>
      <span className="atelier-node-media-status" data-status={asText(media.status)}>{statusLabel}</span>
    </div>
  </div>;
}

function nodeRect(node: Record<string, any>): NodeRect {
  return {x: Number(node.x) || 0, y: Number(node.y) || 0, width: Number(node.width) || 280, height: Number(node.height) || 170};
}

function rectsIntersect(a: NodeRect, b: NodeRect): boolean {
  return a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y;
}

function frameContains(frame: Record<string, any>, node: Record<string, any>): boolean {
  if (asText(node.id) === asText(frame.id) || asText(node.ref_type) === 'frame') return false;
  const outer = nodeRect(frame);
  const inner = nodeRect(node);
  const centerX = inner.x + inner.width / 2;
  const centerY = inner.y + inner.height / 2;
  return centerX >= outer.x && centerX <= outer.x + outer.width && centerY >= outer.y && centerY <= outer.y + outer.height;
}

const RESIZE_HANDLES: CanvasResizeHandle[] = ['nw', 'n', 'ne', 'e', 'se', 's', 'sw', 'w'];
function CanvasResizeHandles({node, onStart}: {node: Record<string, any>; onStart: (event: ReactPointerEvent, node: Record<string, any>, handle: CanvasResizeHandle) => void}) {
  return <div className="atelier-resize-handles" aria-hidden="true">{RESIZE_HANDLES.map((handle) => <span
    key={handle}
    className="atelier-resize-handle"
    data-resize-handle={handle}
    onPointerDown={(event) => onStart(event, node, handle)}
  />)}</div>;
}

function entryStatusHint(status: string): string {
  if (status === 'queued') return '等待执行';
  if (status === 'running') return '进行中';
  if (status === 'recovering') return '等待恢复';
  if (status === 'failed') return '未完成';
  if (status === 'canceled') return '未完成';
  if (status === 'succeeded') return '完成';
  return '待确认';
}
function uniqueIDs(values: string[]): string[] {
  return Array.from(new Set(values.filter(Boolean)));
}

export function AtelierCanvas({
  canvas,
  objects,
  objectsState = 'ready',
  proposals = [],
  workflowBinding,
  workspaceRoot,
  creativeSnapshot,
  busy,
  dirty = false,
  active = true,
  onChange,
  onConfirmProposal,
  onRejectProposal,
  onUndoProposal,
  onCreateObject,
  onOpenShot,
  onOpenScript,
  onExitCanvas,
  onGenerateImage,
  onCropImage,
  pendingImageShotIDs = [],
  onOpenTimeline,
  onAssembleTimeline,
  onCreativeChange,
  onSave,
  onSaveBeatClaims,
  onBindWorkflow,
  onOpenAssetLibrary,
  focusObject,
  onSelectObject,
  onCreateAgentPlan,
  onExecutionResult,
  projectId,
}: {
  canvas: Record<string, any>;
  objects: Record<string, any>;
  objectsState?: 'loading' | 'ready' | 'error';
  proposals?: any[];
  workflowBinding?: Record<string, any> | null;
  workspaceRoot?: string;
  creativeSnapshot?: Record<string, any> | null;
  busy?: boolean;
  dirty?: boolean;
  active?: boolean;
  onChange: (next: Record<string, any>, dirtyOverride?: boolean) => void;
  onConfirmProposal: (proposal: Record<string, any>) => void;
  onRejectProposal: (proposal: Record<string, any>) => void;
  onUndoProposal?: (proposal: Record<string, any>) => void;
  onCreateObject?: (kind: 'scene' | 'shot' | 'asset_anchor' | 'character', position?: {x: number; y: number}, characterID?: string) => void | Promise<void>;
  onOpenShot?: (shotID: string) => void;
  onOpenScript?: () => void;
  onExitCanvas?: () => void;
  onGenerateImage?: (shotID: string) => void;
  onCropImage?: (shotID: string, sourcePath: string, aspect: CanvasCropAspect) => Promise<boolean | void> | boolean | void;
  pendingImageShotIDs?: string[];
  onOpenTimeline?: () => void;
  onAssembleTimeline?: () => Promise<boolean | void> | boolean | void;
  onCreativeChange?: (creative: Record<string, any>) => void;
  onSave?: () => void;
  onSaveBeatClaims?: (beatID: string, claimRefs: string[]) => Promise<void>;
  onBindWorkflow?: (binding: WorkflowBindingRef | null) => void | Promise<Record<string, any> | void>;
  onOpenAssetLibrary?: (context: {creativeId: string; creativeTitle: string; shotId: string; shotLabel: string; projectId?: string}) => void;
  focusObject?: CreativeObjectRef | null;
  onSelectObject?: (object: CreativeObjectRef | null) => void;
  onCreateAgentPlan?: (plan: CanvasAgentPlanDraft) => void | Promise<void>;
  onExecutionResult?: (result: {creative: Record<string, any>; document: Record<string, any>; message: string}) => void;
  projectId?: string;
}) {
  const confirm = useConfirm();
  const stageRef = useRef<HTMLDivElement | null>(null);
  const minimapRef = useRef<SVGSVGElement | null>(null);
  const inspectorToggleRef = useRef<HTMLButtonElement | null>(null);
  const minimapPanRef = useRef<{
    pointerId: number;
    startX: number;
    startY: number;
    startCameraX: number;
    startCameraY: number;
    startedOnNode: boolean;
    moved: boolean;
  } | null>(null);
  const suppressMinimapClickUntilRef = useRef(0);
  const createPaletteTriggerRef = useRef<HTMLButtonElement | null>(null);
  const [minimapKeyboardFocus, setMinimapKeyboardFocus] = useState(false);
  const [minimapDragging, setMinimapDragging] = useState(false);
  const [minimapItemIndex, setMinimapItemIndex] = useState(0);
  const [keyboardNodeID, setKeyboardNodeID] = useState('');
  const interactionRef = useRef<Interaction | null>(null);
  const resizeCleanupRef = useRef<(() => void) | null>(null);
  const historyRef = useRef<{past: Array<Record<string, any>>; future: Array<Record<string, any>>}>({past: [], future: []});
  const previousDirtyRef = useRef(dirty);
  const baselineUndoRef = useRef(false);
  const clipboardRef = useRef<{nodes: Array<Record<string, any>>; edges: Array<Record<string, any>>}>({nodes: [], edges: []});
  const textEditRef = useRef<Record<string, any> | null>(null);
  const [selectedNodeIDs, setSelectedNodeIDs] = useState<string[]>([]);
  const [characterPanelOpen, setCharacterPanelOpen] = useState(false);
  const [characterFocusID, setCharacterFocusID] = useState('');
  const [selectedEdgeID, setSelectedEdgeID] = useState('');
  const [contextMenu, setContextMenu] = useState<CanvasContextMenuRequest | null>(null);
  const [createPaletteOpen, setCreatePaletteOpen] = useState(false);
  const [externalLibraryOpen, setExternalLibraryOpen] = useState(false);
  const [portCreateMenu, setPortCreateMenu] = useState<{sourceID: string; clientX: number; clientY: number; worldX: number; worldY: number} | null>(null);
  const [viewMode, setViewMode] = useState<'creative' | 'production' | 'storyboard'>('creative');
  const experienceMode: CanvasExperienceMode = 'professional';
  const [canvasScope, setCanvasScope] = useState<'story' | 'all'>('story');
  const [focusedBeatID, setFocusedBeatID] = useState('');
  const [storyViewport, setStoryViewport] = useState<{x: number; y: number; zoom: number} | null>(null);
  const [connectFrom, setConnectFrom] = useState('');
  const [connectMode, setConnectMode] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [snapEnabled, setSnapEnabled] = useState(readCanvasSnapEnabled);
  const [marquee, setMarquee] = useState<Marquee | null>(null);
  const [resizingNodeID, setResizingNodeID] = useState('');
  const [resizePreview, setResizePreview] = useState<{id: string; width: number; height: number} | null>(null);
  const [stageSize, setStageSize] = useState<StageSize>({width: 800, height: 600});
  const [historyVersion, setHistoryVersion] = useState(0);
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [dropPaletteOpen, setDropPaletteOpen] = useState(false);
  const [dropActive, setDropActive] = useState(false);
  const [dropTargetID, setDropTargetID] = useState('');
  const [dropFeedback, setDropFeedback] = useState<{tone: 'ok' | 'error'; text: string} | null>(null);
  const [connectionDrag, setConnectionDrag] = useState<ConnectionDrag | null>(null);
  const [agentPlanOpen, setAgentPlanOpen] = useState(false);
  const [agentPlanMode, setAgentPlanMode] = useState<CanvasAgentPlanMode>('arrange');
  const [agentPlanBusy, setAgentPlanBusy] = useState(false);
  const [agentPlanError, setAgentPlanError] = useState('');
  const [agentPlanStamp, setAgentPlanStamp] = useState(() => Date.now());
  const [canvasContributions, setCanvasContributions] = useState(emptyCanvasContributionRegistry);
  const [contributionLoading, setContributionLoading] = useState(false);
  const [contributionReloadToken, setContributionReloadToken] = useState(0);
  const [executionBusyNodeID, setExecutionBusyNodeID] = useState('');
  const [executionDraft, setExecutionDraft] = useState<CanvasNodeExecutionDraft>(() => canvasExecutionDraftFromNode(null));
  const [executionNotice, setExecutionNotice] = useState('');
  const [executionError, setExecutionError] = useState('');
  const [pendingConnection, setPendingConnection] = useState<PendingConnection | null>(null);
  const [directoryOpen, setDirectoryOpen] = useState(false);
  const [directoryQuery, setDirectoryQuery] = useState('');
  const [claimPickerOpen, setClaimPickerOpen] = useState(false);
  const [draftClaimRefs, setDraftClaimRefs] = useState<string[]>([]);
  const [claimSaveBusy, setClaimSaveBusy] = useState(false);
  const [claimSaveError, setClaimSaveError] = useState('');
  const [claimSaveNotice, setClaimSaveNotice] = useState('');
  const [globalViewport, setGlobalViewport] = useState(() => normalizedViewport(canvas.viewport));
  const autoFitRef = useRef('');
  const lastStageSizeRef = useRef<{width: number; height: number} | null>(null);
  const previousExpandedRef = useRef(expanded);
  const savedPreFullscreenCameraRef = useRef<{global: {x: number; y: number; zoom: number}; story: {x: number; y: number; zoom: number} | null} | null>(null);
  const pendingStageFitRef = useRef<{width: number; height: number; direction: 'enter' | 'exit'} | null>(null);
  const savedHostScrollRef = useRef<{element: HTMLElement; top: number} | null>(null);
  function toggleExpanded(next: boolean) {
    if (next) {
      const scroller = document.querySelector<HTMLElement>('.studio-canvas-scroll');
      savedHostScrollRef.current = scroller ? {element: scroller, top: scroller.scrollTop} : null;
    }
    setExpanded(next);
    if (!next && savedHostScrollRef.current) {
      const saved = savedHostScrollRef.current;
      savedHostScrollRef.current = null;
      requestAnimationFrame(() => requestAnimationFrame(() => { saved.element.scrollTop = saved.top; }));
    }
  }
  const creativeID = asText(creativeSnapshot?.id);
  useEffect(() => {
    if (!workspaceRoot) {
      setCanvasContributions(emptyCanvasContributionRegistry());
      setContributionLoading(false);
      return;
    }
    let active = true;
    setContributionLoading(true);
    callCapability<unknown>('media.workbench.canvas-contribution.list', {workspace_root: workspaceRoot})
      .then((payload) => {
        if (active) setCanvasContributions(normalizeCanvasContributionRegistry(payload));
      })
      .catch((reason) => {
        if (active) setCanvasContributions(failedCanvasContributionRegistry(reason));
      })
      .finally(() => {
        if (active) setContributionLoading(false);
      });
    return () => { active = false; };
  }, [workspaceRoot, contributionReloadToken]);
  const contributionCommands = useMemo(() => canvasContributionCommands(canvasContributions), [canvasContributions]);
  const cameraCreativeIDRef = useRef(creativeID);

  const storedViewport = normalizedViewport(canvas.viewport);
  const nodes = asArray(canvas.nodes);
  const edges = asArray(canvas.edges);
  const executionEntries = useMemo(() => canvasExecutionEntries(nodes), [nodes]);
  const executionEntryByNodeID = useMemo(() => new Map(executionEntries.map((entry) => [entry.nodeId, entry])), [executionEntries]);
  const visibleExecutionEntries = useMemo(() => executionEntries.filter((entry) => isCanvasExecutionActive(entry) || entry.status === 'failed' || entry.status === 'canceled' || entry.status === 'unknown').slice(0, 5), [executionEntries]);
  const activeExecutionCount = executionEntries.filter(isCanvasExecutionActive).length;
  const attentionExecutionCount = executionEntries.filter((entry) => entry.status === 'failed' || entry.status === 'canceled' || entry.status === 'unknown').length;
  const activeExecutionSyncKey = executionEntries.filter(isCanvasExecutionActive).map((entry) => `${entry.nodeId}:${entry.planId}:${entry.effectKey}:${entry.status}`).join('|');
  const nodeByID = useMemo(() => new Map(nodes.map((node) => [asText(node.id), node])), [nodes]);
  const storyBeats = useMemo(() => {
    const beats = orderedNodesForStory(nodes);
    const beatIDs = new Set(beats.map((node) => asText(node.id)));
    const nextByID = new Map<string, string[]>();
    const incoming = new Map(beats.map((node) => [asText(node.id), 0]));
    for (const edge of edges) {
      const source = asText(edge.source_node_id);
      const target = asText(edge.target_node_id);
      if (asText(edge.relation) !== 'story_order' || !beatIDs.has(source) || !beatIDs.has(target)) continue;
      nextByID.set(source, [...(nextByID.get(source) ?? []), target]);
      incoming.set(target, (incoming.get(target) ?? 0) + 1);
    }
    const queue = beats.filter((node) => incoming.get(asText(node.id)) === 0).map((node) => asText(node.id));
    const ordered: string[] = [];
    const seen = new Set<string>();
    while (queue.length) {
      const id = queue.shift()!;
      if (seen.has(id)) continue;
      seen.add(id);
      ordered.push(id);
      for (const target of nextByID.get(id) ?? []) {
        incoming.set(target, (incoming.get(target) ?? 1) - 1);
        if (incoming.get(target) === 0) queue.push(target);
      }
    }
    for (const beat of beats) if (!seen.has(asText(beat.id))) ordered.push(asText(beat.id));
    const byID = new Map(beats.map((node) => [asText(node.id), node]));
    return ordered.flatMap((id) => byID.has(id) ? [byID.get(id)!] : []);
  }, [nodes, edges]);
  const storyBeatTiming = useMemo(() => {
    const scriptBeats = asArray(creativeSnapshot?.script?.beats);
    const shots = asArray(creativeSnapshot?.storyboard?.shots);
    const beatByID = new Map(scriptBeats.map((beat) => [asText(beat?.id), beat]));
    const shotCounts = new Map<string, number>();
    for (const shot of shots) {
      const beatID = asText(shot?.beat_id);
      if (beatID) shotCounts.set(beatID, (shotCounts.get(beatID) ?? 0) + 1);
    }
    let elapsed: number | null = 0;
    const items = storyBeats.map((node, index) => {
      const beatID = asText(node.ref_id);
      const beat = beatByID.get(beatID);
      const rawDuration = Number(beat?.duration_seconds);
      const duration = Number.isFinite(rawDuration) && rawDuration > 0 ? rawDuration : null;
      const start = elapsed;
      elapsed = elapsed === null || duration === null ? null : elapsed + duration;
      return {node, index, nodeID: asText(node.id), beatID, beat, duration, start, shotCount: shotCounts.get(beatID) ?? 0};
    });
    const durations = scriptBeats.map((beat) => Number(beat?.duration_seconds)).filter((value) => Number.isFinite(value) && value > 0);
    const missingDurationCount = scriptBeats.length - durations.length;
    const totalDuration = durations.reduce((sum, value) => sum + value, 0);
    return {
      items,
      maxDuration: Math.max(0, ...durations),
      totalBeatCount: scriptBeats.length || storyBeats.length,
      totalDuration,
      missingDurationCount,
      totalLabel: !durations.length ? '时长未定' : missingDurationCount ? `已定 ${storyClock(totalDuration)}` : storyClock(totalDuration),
    };
  }, [creativeSnapshot, storyBeats]);
  const effectiveScope = canvasScope === 'story' && storyBeats.length ? 'story' : 'all';
  const activeBeat = storyBeats.find((node) => asText(node.id) === focusedBeatID) ?? storyBeats[0];
  const activeBeatIndex = Math.max(0, storyBeats.findIndex((node) => asText(node.id) === asText(activeBeat?.id)));
  const focusProjection = useMemo(() => {
    if (!activeBeat) return {nodes: [] as Array<Record<string, any>>, edges: [] as any[], rects: new Map<string, NodeRect>(), bounds: {minX: 0, minY: 0, maxX: 800, maxY: 600}, related: {scenes: [] as Array<Record<string, any>>, shots: [] as Array<Record<string, any>>, anchors: [] as Array<Record<string, any>>, candidates: [] as Array<Record<string, any>>, sources: [] as Array<Record<string, any>>}};
    const beatID = asText(activeBeat.id);
    const shotIDs = new Set(edges.filter((edge) => asText(edge.relation) === 'depicts' && asText(edge.source_node_id) === beatID).map((edge) => asText(edge.target_node_id)));
    const sceneIDs = new Set(edges.filter((edge) => asText(edge.relation) === 'contains' && shotIDs.has(asText(edge.target_node_id))).map((edge) => asText(edge.source_node_id)));
    const anchorIDs = new Set(edges.filter((edge) => asText(edge.relation) === 'reference' && shotIDs.has(asText(edge.target_node_id))).map((edge) => asText(edge.source_node_id)));
    const candidateIDs = new Set(edges.filter((edge) => asText(edge.relation) === 'derivation' && (shotIDs.has(asText(edge.source_node_id)) || shotIDs.has(asText(edge.target_node_id)))).map((edge) => shotIDs.has(asText(edge.source_node_id)) ? asText(edge.target_node_id) : asText(edge.source_node_id)));
    const sourceIDs = new Set(edges.filter((edge) => asText(edge.relation) === 'source_for' && (shotIDs.has(asText(edge.target_node_id)) || anchorIDs.has(asText(edge.target_node_id)))).map((edge) => asText(edge.source_node_id)));
    const scenes = nodes.filter((node) => sceneIDs.has(asText(node.id)));
    const shots = nodes.filter((node) => shotIDs.has(asText(node.id)));
    const anchors = nodes.filter((node) => anchorIDs.has(asText(node.id)));
    const candidates = nodes.filter((node) => candidateIDs.has(asText(node.id)));
    const sources = nodes.filter((node) => sourceIDs.has(asText(node.id)));
    const contextNodes = [...scenes, ...shots];
    const layout = new Map<string, NodeRect>();
    layout.set(beatID, {...nodeRect(activeBeat), x: 56, y: 54});
    contextNodes.forEach((node, index) => layout.set(asText(node.id), {...nodeRect(node), x: 390, y: 54 + index * 190}));
    const focusIDs = new Set(layout.keys());
    const visibleNodes = nodes.filter((node) => focusIDs.has(asText(node.id)));
    const visibleEdges = edges.filter((edge) => focusIDs.has(asText(edge.source_node_id)) && focusIDs.has(asText(edge.target_node_id)));
    const rectList = [...layout.values()];
    const bounds = rectList.reduce((acc, rect) => ({
      minX: Math.min(acc.minX, rect.x),
      minY: Math.min(acc.minY, rect.y),
      maxX: Math.max(acc.maxX, rect.x + rect.width),
      maxY: Math.max(acc.maxY, rect.y + rect.height),
    }), {minX: rectList[0]?.x ?? 0, minY: rectList[0]?.y ?? 0, maxX: rectList[0] ? rectList[0].x + rectList[0].width : 800, maxY: rectList[0] ? rectList[0].y + rectList[0].height : 600});
    return {nodes: visibleNodes, edges: visibleEdges, rects: layout, bounds, related: {scenes, shots, anchors, candidates, sources}};
  }, [activeBeat, nodes, edges]);
  const activeBeatRecord = asArray(creativeSnapshot?.script?.beats).find((beat) => asText(beat?.id) === asText(activeBeat?.ref_id));
  const activeBeatClaimRefs = asArray(activeBeatRecord?.claim_refs).map((value) => asText(value).trim()).filter(Boolean);
  const availableFactClaims = asArray(creativeSnapshot?.research?.claims).filter((claim) => asText(claim?.id).trim());
  const activeBeatID = asText(activeBeat?.ref_id);
  const claimDraftChanged = JSON.stringify(uniqueIDs(draftClaimRefs)) !== JSON.stringify(uniqueIDs(activeBeatClaimRefs));
  const activeBeatFactClaims = activeBeatClaimRefs.map((claimID) => {
    const claim = asRecord(objects[`research_claim:${claimID}`]);
    const claimNode = nodes.find((node) => asText(node.ref_type) === 'research_claim' && asText(node.ref_id) === claimID);
    const sources = asArray(claim.evidence_refs).map((value) => asText(value).trim()).filter(Boolean).map((sourceID) => ({
      id: sourceID,
      node: nodes.find((node) => asText(node.ref_type) === 'research_source' && asText(node.ref_id) === sourceID),
      detail: asRecord(objects[`research_source:${sourceID}`]),
    }));
    return {id: claimID, claim, claimNode, sources};
  });

  useEffect(() => {
    setDraftClaimRefs(activeBeatClaimRefs);
    setClaimPickerOpen(false);
    setClaimSaveBusy(false);
    setClaimSaveError('');
    setClaimSaveNotice('');
  }, [activeBeatID, asText(creativeSnapshot?.updated_at)]);

  function toggleDraftClaim(claimID: string) {
    setClaimSaveError('');
    setClaimSaveNotice('');
    setDraftClaimRefs((current) => current.includes(claimID)
      ? current.filter((value) => value !== claimID)
      : [...current, claimID]);
  }

  async function saveBeatClaimRefs() {
    if (!onSaveBeatClaims || !activeBeatID || dirty || busy || claimSaveBusy || objectsState !== 'ready' || !claimDraftChanged) return;
    setClaimSaveBusy(true);
    setClaimSaveError('');
    setClaimSaveNotice('');
    try {
      await onSaveBeatClaims(activeBeatID, uniqueIDs(draftClaimRefs));
      setClaimPickerOpen(false);
      setClaimSaveNotice('事实关联已保存');
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      setClaimSaveError(/creative was changed|revision|expected_updated_at/i.test(message)
        ? '创作稿版本已变化，请刷新后再保存关联。'
        : message || '事实关联没有保存，请重试。');
    } finally {
      setClaimSaveBusy(false);
    }
  }

  function cancelBeatClaimEdit() {
    setDraftClaimRefs(activeBeatClaimRefs);
    setClaimPickerOpen(false);
    setClaimSaveError('');
    setClaimSaveNotice('');
  }
  const viewport = effectiveScope === 'story' ? storyViewport ?? {x: 0, y: 0, zoom: 1} : globalViewport;
  const zoom = clamp(Number(viewport.zoom) || 1, MIN_CANVAS_ZOOM, 3);
  const zoomMode = canvasZoomMode(effectiveScope, zoom);
  const overviewMode = zoomMode === 'overview';
  const mapMode = zoomMode === 'map';
  const offsetX = Number(viewport.x) || 0;
  const offsetY = Number(viewport.y) || 0;
  const selectedSet = useMemo(() => new Set(selectedNodeIDs), [selectedNodeIDs]);
  const relationFocus = useMemo(() => relationshipFocus(selectedNodeIDs, edges), [selectedNodeIDs, edges]);
  const selectedNodes = selectedNodeIDs.map((id) => nodeByID.get(id)).filter(Boolean) as Array<Record<string, any>>;
  const movableSelectedNodes = selectedNodes.filter((node) => !asRecord(node.metadata).locked);
  const selectedNode = selectedNodes[0];
  useEffect(() => {
    setExecutionDraft(canvasExecutionDraftFromNode(selectedNode));
  }, [asText(selectedNode?.id), asText(asRecord(selectedNode?.metadata).capability_id), asText(asRecord(selectedNode?.metadata).execution_capability_id)]);
  const selectedExecutionEntry = selectedNode ? executionEntryByNodeID.get(asText(selectedNode.id)) ?? canvasExecutionEntry(selectedNode) : null;
  const selectedExecutionCopy = selectedExecutionEntry ? canvasExecutionStatusCopy(selectedExecutionEntry.status) : null;
  const selectedExecutionActions = selectedExecutionEntry ? canvasExecutionActions(selectedExecutionEntry) : null;
  const selectedCrossViewObject = useMemo(
    () => creativeObjectRefFromCanvasNode(selectedNode, creativeID),
    [selectedNode?.id, selectedNode?.ref_type, selectedNode?.ref_id, asText(asRecord(selectedNode?.__v2).artifact_ref?.artifact_id), creativeID],
  );
  const agentPlanPreview = useMemo(() => {
    if (!agentPlanOpen) return {draft: null as CanvasAgentPlanDraft | null, error: ''};
    try {
      return {
        draft: buildCanvasAgentPlan(agentPlanMode, selectedNodes, {
          creativeRevision: Number(creativeSnapshot?.revision) || 1,
          canvasSchema: asText(asRecord(canvas.__canvasV2).schema) || 'himind.video.atelier-canvas.v2',
          stamp: agentPlanStamp,
        }),
        error: '',
      };
    } catch (reason) {
      return {draft: null as CanvasAgentPlanDraft | null, error: reason instanceof Error ? reason.message : String(reason)};
    }
  }, [agentPlanOpen, agentPlanMode, selectedNodeIDs.join('|'), selectedNodes.map((node) => `${node.id}:${node.x}:${node.y}:${node.width}:${node.height}:${asRecord(node.metadata).locked ? 1 : 0}`).join('|'), creativeSnapshot?.revision, asText(asRecord(canvas.__canvasV2).schema), agentPlanStamp]);
  useEffect(() => {
    if (!onSelectObject) return;
    if (!selectedCrossViewObject && focusObject) return;
    onSelectObject(selectedCrossViewObject);
  }, [selectedCrossViewObject?.type, selectedCrossViewObject?.id, focusObject?.type, focusObject?.id, onSelectObject]);
  useEffect(() => {
    if (!focusObject) return;
    const target = nodes.find((node) => sameCreativeObject(creativeObjectRefFromCanvasNode(node, creativeID), focusObject));
    if (!target || selectedNodeIDs.includes(asText(target.id))) return;
    setCanvasScope('all');
    setSelectedNodeIDs([asText(target.id)]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
    setViewport(fittedViewport([nodeRect(target)], true));
  }, [focusObject?.type, focusObject?.id, creativeID, nodes]);
  const selectedEdge = edges.find((edge) => asText(edge.id) === selectedEdgeID) ?? null;
  const canvasCommandContext: CanvasCommandContext = {
    canCreateDomain: Boolean(onCreateObject) && !busy && !dirty,
    canDeleteNode: selectedNodes.some((node) => isLocalCanvasNode(node) && !asRecord(node.metadata).locked),
    canDeleteEdge: Boolean(selectedEdge && !READ_ONLY_EDGE_RELATIONS.has(asText(selectedEdge.relation))),
    canPaste: clipboardRef.current.nodes.length > 0,
    canSelectAll: nodes.length > 0,
    canDuplicateNode: selectedNodes.some((node) => !asRecord(node.metadata).locked),
    canGenerateDownstream: Boolean(selectedNode),
    canOpenCharacter: Boolean(selectedNode && asText(selectedNode.ref_type) === 'character'),
    canAlignNodes: movableSelectedNodes.length >= 2,
    canDistributeNodes: movableSelectedNodes.length >= 3,
    canGroupNodes: movableSelectedNodes.length >= 1,
    canAutoLayoutNodes: nodes.filter((node) => !asRecord(node.metadata).locked && asText(node.ref_type) !== 'frame').length >= 2,
    nodeLocked: Boolean(selectedNode && asRecord(selectedNode.metadata).locked),
  };
  const selectedRef = selectedNode && objectsState === 'ready' ? objects[`${asText(selectedNode.ref_type)}:${asText(selectedNode.ref_id)}`] : null;
  const selectedShot = selectedNode && asText(selectedNode.ref_type) === 'shot'
    ? asArray(creativeSnapshot?.storyboard?.shots).find((shot) => asText(shot?.id) === asText(selectedNode.ref_id))
    : null;
  const selectedShotID = asText(selectedShot?.id);
  const selectedShotHasPrompt = Boolean(asText(selectedShot?.prompt || selectedShot?.visual).trim());
  const selectedShotHasImage = asArray(selectedShot?.takes).some((take) => asText(take?.kind) === 'image' || /[.](png|jpe?g|webp|svg)$/i.test(asText(take?.path)))
    || asArray(selectedShot?.asset_refs).some((ref) => /[.](png|jpe?g|webp|svg)$/i.test(asText(ref)));
  const selectedShotHasPendingImage = pendingImageShotIDs.includes(selectedShotID);
  const selectedShotImageAction = atelierCanvasImageAction({
    pending: selectedShotHasPendingImage,
    busy: Boolean(busy),
    dirty,
    hasPrompt: selectedShotHasPrompt,
    hasImage: selectedShotHasImage,
  });
  const selectedTakeSummaries = summarizeShotTakes(selectedShot);  const selectedTakeRecord = asArray(selectedShot?.takes).find((take) => asText(take?.id) === asText(selectedShot?.selected_take_id))
    ?? asArray(selectedShot?.takes).find((take) => asText(take?.status) === 'selected')
    ?? null;
  const selectedMedia = asRecord(selectedRef?.media);
  const selectedSourceUsageLabels = selectedNode && asText(selectedNode.ref_type) === 'source_manifest'
    ? edges.filter((edge) => asText(edge.relation) === 'source_for' && asText(edge.source_node_id) === asText(selectedNode.id)).map((edge) => {
      const target = nodeByID.get(asText(edge.target_node_id));
      if (!target) return '';
      const type = asText(target.ref_type);
      const label = asText(objects[`${type}:${asText(target.ref_id)}`]?.label) || asText(target.ref_id);
      return `${TYPE_STYLE[type]?.label || type} · ${label}`;
    }).filter(Boolean)
    : [];
  const safeSelectedSourceURL = safeSourceURL(selectedRef?.source_url);
  const canOpenSelectedShot = Boolean(onOpenShot && selectedNode && asText(selectedNode.ref_type) === 'shot' && selectedRef);
  const localMeta = asRecord(selectedNode?.metadata);
  const selectedNodeLocked = Boolean(localMeta.locked);
  const createPaletteItems = useMemo<CanvasCreateItem[]>(() => {
    const domainDisabled = !onCreateObject || Boolean(busy) || dirty;
    const sharedDisabledReason = dirty ? '先保存当前画布布局' : busy ? '画布正在处理中' : '当前页面不支持创建该对象';
    const items: CanvasCreateItem[] = [
      {id: 'note', label: '备注', description: '记录构图、情绪或镜头想法', group: '画布对象', disabled: Boolean(busy)},
      {id: 'frame', label: '画框', description: '把相关节点收纳到同一区域', group: '画布对象', disabled: Boolean(busy)},
      {id: 'folder', label: '文件夹', description: '按任务收纳画布节点', group: '画布对象', disabled: Boolean(busy)},
      {id: 'scene', label: '场景', description: '添加可投影到画布的业务场景', group: '业务对象', disabled: domainDisabled, disabledReason: sharedDisabledReason},
      {id: 'shot', label: '镜头', description: '添加可进入生产链的镜头', group: '业务对象', disabled: domainDisabled, disabledReason: sharedDisabledReason},
      {id: 'asset_anchor', label: '资产锚点', description: '约束角色、地点、道具或风格', group: '业务对象', disabled: domainDisabled, disabledReason: sharedDisabledReason},
      {id: 'character-library', label: '角色库', description: '创建角色或打开四视图、版本与 QA', group: '角色', disabled: domainDisabled, disabledReason: sharedDisabledReason},
    ];
    for (const character of asArray(asRecord(creativeSnapshot?.characters).items)) {
      const characterID = asText(character.id);
      if (!characterID) continue;
      const coverage = Number(asRecord(character.coverage).percent) || 0;
      const revision = Number(character.revision) || Number(asRecord(character.character_library_snapshot).revision) || 0;
      const versionLabel = revision > 0 ? `v${revision}` : '待同步版本';
      items.push({id: `character:${characterID}`, label: asText(character.name) || characterID, description: `角色 · ${versionLabel} · ${coverage}% 标准视图`, group: '角色', disabled: domainDisabled, disabledReason: sharedDisabledReason});
    }
    if (experienceMode === 'professional') {
      items.push(
        {id: 'generator', label: '生成节点', description: '描述模型、提示词、参考素材与输出类型', group: '生产节点', disabled: Boolean(busy)},
        {id: 'operation', label: '处理节点', description: '描述确定性媒体加工步骤与参数', group: '生产节点', disabled: Boolean(busy)},
        {id: 'workflow', label: '工作流节点', description: '绑定工作流版本并配置运行输入', group: '生产节点', disabled: Boolean(busy)},
      );
      for (const node of canvasContributions.nodes) {
        items.push({
          id: `contribution:${node.id}`,
          label: node.label,
          description: `${node.pluginName} · ${node.capabilityId || node.kind}`,
          group: '扩展节点',
          disabled: Boolean(busy),
        });
      }
    }
    return items;
  }, [busy, canvasContributions.nodes, creativeSnapshot?.characters, dirty, experienceMode, onCreateObject]);
  const draggableAssets = useMemo(() => {
    const items = new Map<string, CanvasDropItem>();
    const add = (value: Record<string, any>) => {
      const item = canvasDropItemFromAsset(value);
      if (item.id && !items.has(item.id)) items.set(item.id, item);
    };
    for (const asset of asArray(asRecord(creativeSnapshot?.assets).items)) add(asRecord(asset));
    for (const [key, value] of Object.entries(objects)) {
      const type = key.slice(0, key.indexOf(':'));
      if (!['source_manifest', 'candidate', 'asset_anchor'].includes(type)) continue;
      const record = asRecord(value);
      add({...record, id: asText(record.id) || key.slice(key.indexOf(':') + 1), artifactId: asText(record.artifact_id), type: asText(record.type) || type, path: asText(record.path || record.source_path)});
    }
    return [...items.values()].slice(0, 24);
  }, [creativeSnapshot, objects]);
  useEffect(() => {
    if (!dropFeedback) return;
    const timer = window.setTimeout(() => setDropFeedback(null), 4200);
    return () => window.clearTimeout(timer);
  }, [dropFeedback]);
  useEffect(() => () => resizeCleanupRef.current?.(), []);
  const pendingProposals = proposals.filter((proposal) => asText(proposal.status) === 'pending');
  const latestUndoable = latestUndoableProposal(proposals, creativeSnapshot?.revision);
  const latestAppliedCopy = latestUndoable ? atelierProposalIntentCopy(latestUndoable) : null;
  const frameCount = nodes.filter((node) => asText(node.ref_type) === 'frame').length;
  const localSelectionCount = selectedNodes.filter((node) => isLocalCanvasNode(node)).length;
  const canUndo = historyVersion >= 0 && historyRef.current.past.length > 0;
  const canRedo = historyVersion >= 0 && historyRef.current.future.length > 0;
  const orderedNodes = useMemo(() => [...nodes].sort((a, b) => {
    const rank = (node: any) => asText(node.ref_type) === 'frame' ? 0 : 1;
    return rank(a) - rank(b);
  }), [nodes]);
  const overviewBeatMeta = useMemo(() => {
    const items = new Map<string, {index: number; label: string; duration: string; shots: number}>();
    storyBeatTiming.items.forEach((item, index) => {
      const shotCount = asArray(creativeSnapshot?.storyboard?.shots).filter((shot) => asText(shot?.beat_id) === item.beatID).length;
      const start = item.start === null || item.start === undefined ? '00:00.0' : storyClock(item.start);
      const duration = item.duration === null || item.duration === undefined ? '时长未定' : storyDuration(item.duration);
      const timingLabel = item.duration === null || item.duration === undefined ? start : `${start} · ${duration}`;
      items.set(item.nodeID, {index: index + 1, label: timingLabel, duration, shots: shotCount});
    });
    return items;
  }, [storyBeatTiming, creativeSnapshot]);
  const storyOverview = useMemo(() => projectStoryOverview(
    orderedNodes,
    storyBeats.map((node) => asText(node.id)),
    edges,
    activeBeatIndex,
  ), [orderedNodes, storyBeats, edges, activeBeatIndex]);
  const visibleNodes = effectiveScope === 'story' ? focusProjection.nodes : overviewMode ? orderedNodes.filter((node) => storyOverview.visibleNodeIDs.has(asText(node.id))) : orderedNodes;
  const rovingNodes = useMemo(() => {
    if (stageSize.width <= 1 || stageSize.height <= 1) return visibleNodes;
    const onScreen = visibleNodes.filter((node) => {
      const rect = rectInScope(node);
      const left = offsetX + rect.x * zoom;
      const top = offsetY + rect.y * zoom;
      return left + rect.width * zoom > 0 && top + rect.height * zoom > 0 && left < stageSize.width && top < stageSize.height;
    });
    return onScreen.length ? onScreen : [];
  }, [visibleNodes.map((node) => asText(node.id)).join('|'), offsetX, offsetY, zoom, stageSize.width, stageSize.height, effectiveScope, zoomMode]);
  const rovingNodeID = useMemo(() => {
    if (keyboardNodeID && rovingNodes.some((node) => asText(node.id) === keyboardNodeID)) return keyboardNodeID;
    if (selectedNode && rovingNodes.some((node) => asText(node.id) === asText(selectedNode.id))) return asText(selectedNode.id);
    return asText(rovingNodes[0]?.id);
  }, [keyboardNodeID, selectedNode?.id, rovingNodes.map((node) => asText(node.id)).join('|')]);
  const visibleEdges = effectiveScope === 'story' ? focusProjection.edges : edges;
  const displayedEdges = effectiveScope === 'story' ? focusProjection.edges : relationFocus.active ? edges.filter((edge) => relationFocus.edgeIDs.has(asText(edge.id))) : edges;
  const focusNodeSignature = focusProjection.nodes.map((node) => asText(node.id)).join('|');
  const directoryResults = useMemo(() => {
    const query = directoryQuery.trim().toLocaleLowerCase();
    return orderedNodes.filter((node) => {
      if (!query) return true;
      const type = asText(node.ref_type);
      const ref = objects[`${type}:${asText(node.ref_id)}`];
      const metadata = asRecord(node.metadata);
      const style = TYPE_STYLE[type] ?? TYPE_STYLE.note;
      return [asText(ref?.label), asText(ref?.subtitle), asText(node.ref_id), asText(node.id), asText(metadata.title), style.label]
        .some((value) => value.toLocaleLowerCase().includes(query));
    });
  }, [directoryQuery, objects, orderedNodes]);

  function orderedNodesForStory(source: any[]): Array<Record<string, any>> {
    return source.filter((node) => asText(node.ref_type) === 'script_beat');
  }

  useEffect(() => {
    if (viewMode !== 'creative') return;
    const stage = stageRef.current;
    if (!stage) return;
    lastStageSizeRef.current = {width: stage.clientWidth, height: stage.clientHeight};
    const update = () => {
      const next = {width: stage.clientWidth, height: stage.clientHeight};
      lastStageSizeRef.current = next;
      setStageSize(next);
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(stage);
    return () => observer.disconnect();
  }, [viewMode]);

  useEffect(() => {
    if (!expanded) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => { document.body.style.overflow = previous; };
  }, [expanded]);

  const bounds = useMemo(() => {
    const points = orderedNodes.map(rectInScope);
    if (!points.length) return {minX: 0, minY: 0, maxX: 800, maxY: 600};
    return points.reduce((acc, rect) => ({
      minX: Math.min(acc.minX, rect.x),
      minY: Math.min(acc.minY, rect.y),
      maxX: Math.max(acc.maxX, rect.x + rect.width),
      maxY: Math.max(acc.maxY, rect.y + rect.height),
    }), {minX: points[0].x, minY: points[0].y, maxX: points[0].x + points[0].width, maxY: points[0].y + points[0].height});
  }, [orderedNodes, effectiveScope, storyOverview, focusProjection]);

  const miniTransform = useMemo(() => {
    const worldWidth = Math.max(1, bounds.maxX - bounds.minX);
    const worldHeight = Math.max(1, bounds.maxY - bounds.minY);
    const scale = Math.min((MINI_WIDTH - MINI_PADDING * 2) / worldWidth, (MINI_HEIGHT - MINI_PADDING * 2) / worldHeight);
    return {scale, offsetX: (MINI_WIDTH - worldWidth * scale) / 2, offsetY: (MINI_HEIGHT - worldHeight * scale) / 2};
  }, [bounds]);

  function openAgentPlan() {
    setAgentPlanMode(movableSelectedNodes.length >= 2 ? 'arrange' : 'downstream');
    setAgentPlanStamp(Date.now());
    setAgentPlanError('');
    setAgentPlanOpen(true);
  }

  async function submitAgentPlan() {
    if (!onCreateAgentPlan || !agentPlanPreview.draft || agentPlanBusy) return;
    setAgentPlanBusy(true);
    setAgentPlanError('');
    try {
      await onCreateAgentPlan(agentPlanPreview.draft);
      setAgentPlanOpen(false);
      setDropFeedback({tone: 'ok', text: 'Agent 动作计划已生成，等待确认后应用'});
    } catch (reason) {
      setAgentPlanError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setAgentPlanBusy(false);
    }
  }

  function recordSnapshot(before: Record<string, any>) {
    historyRef.current.past.push(clone(before));
    if (historyRef.current.past.length > 60) historyRef.current.past.shift();
    historyRef.current.future = [];
    setHistoryVersion((value) => value + 1);
  }

  function commit(next: Record<string, any>, dirtyOverride = true) {
    onChange(next, dirtyOverride);
  }

  function updateCanvas(mutator: (next: Record<string, any>) => void, record = true) {
    const before = clone(canvas);
    const next = clone(canvas);
    mutator(next);
    if (jsonEqual(before, next)) return;
    if (record) recordSnapshot(before);
    commit(next);
  }

  function setViewport(nextViewport: {x: number; y: number; zoom: number}) {
    if (effectiveScope === 'story') {
      setStoryViewport(nextViewport);
      return;
    }
    setGlobalViewport(normalizedViewport(nextViewport));
  }

  function setGlobalCamera(nextViewport: {x: number; y: number; zoom: number}) {
    setGlobalViewport(normalizedViewport(nextViewport));
  }

  function setZoom(nextZoom: number, anchorX = stageSize.width / 2, anchorY = stageSize.height / 2) {
    const next = clamp(nextZoom, MIN_CANVAS_ZOOM, 3);
    const worldX = (anchorX - offsetX) / zoom;
    const worldY = (anchorY - offsetY) / zoom;
    setViewport({x: anchorX - worldX * next, y: anchorY - worldY * next, zoom: next});
  }

  function fittedViewport(rectList: NodeRect[], reserveInspector = inspectorOpen) {
    const minZoom = stageSize.width <= NARROW_CANVAS_MAX_WIDTH ? NARROW_CANVAS_MIN_ZOOM : CANVAS_MIN_ZOOM;
    return focusCanvasViewport(rectList, stageSize, reserveInspector, minZoom);
  }

  function fitRects(rectList: NodeRect[]) {
    setViewport(fittedViewport(rectList));
  }

  function focusGlobalNodes(targetNodes: Array<Record<string, any>>) {
    if (!targetNodes.length) return;
    const ids = targetNodes.map((node) => asText(node.id));
    setCanvasScope('all');
    setSelectedNodeIDs(ids);
    setInspectorOpen(true);
    setGlobalCamera(fittedViewport(targetNodes.map(nodeRect), true));
  }

  function focusSelectedNodes() {
    focusGlobalNodes(selectedNodes);
  }

  function fitContent() {
    const rects = visibleNodes.map((node) => effectiveScope === 'story' ? focusProjection.rects.get(asText(node.id))! : nodeRect(node));
    if (effectiveScope === 'story' && stageSize.width <= NARROW_CANVAS_MAX_WIDTH) {
      const target = selectedNodes[0]
        ?? visibleNodes.find((node) => asText(node.ref_type) === 'shot')
        ?? visibleNodes.find((node) => asText(node.ref_type) === 'scene')
        ?? visibleNodes[0];
      if (target) {
        fitRects([focusProjection.rects.get(asText(target.id)) ?? nodeRect(target)]);
        return;
      }
    }
    fitRects(rects);
  }

  function fitGlobalContent() {
    setGlobalCamera(globalCanvasViewport(storyOverview.visibleNodeIDs.size ? orderedNodes.filter((node) => storyOverview.visibleNodeIDs.has(asText(node.id))).map(rectInScope) : orderedNodes.map(rectInScope), stageSize));
  }

  function showAllNodes() {
    setCanvasScope('all');
    setGlobalCamera(globalCanvasViewport(storyOverview.visibleNodeIDs.size ? orderedNodes.filter((node) => storyOverview.visibleNodeIDs.has(asText(node.id))).map(rectInScope) : orderedNodes.map(rectInScope), stageSize));
    setInspectorOpen(false);
  }

  function showStoryBeat(node: Record<string, any>) {
    setCanvasScope('story');
    setFocusedBeatID(asText(node.id));
    setSelectedNodeIDs([asText(node.id)]);
  }

  useEffect(() => {
    if (viewMode !== 'creative' || effectiveScope !== 'story') {
      autoFitRef.current = '';
      return;
    }
    const key = [asText(activeBeat?.id), focusNodeSignature, stageSize.width, stageSize.height, inspectorOpen].join(':');
    if (key === autoFitRef.current) return;
    autoFitRef.current = key;
    fitContent();
  }, [viewMode, effectiveScope, activeBeat?.id, focusNodeSignature, stageSize.width, stageSize.height, inspectorOpen]);
  useEffect(() => {
    if (previousExpandedRef.current === expanded) return;
    previousExpandedRef.current = expanded;
    if (expanded) savedPreFullscreenCameraRef.current = {global: {...globalViewport}, story: storyViewport ? {...storyViewport} : null};
    pendingStageFitRef.current = lastStageSizeRef.current ? {...lastStageSizeRef.current, direction: expanded ? 'enter' : 'exit'} : null;
  }, [expanded]);

  useEffect(() => {
    const before = pendingStageFitRef.current;
    if (!before || viewMode !== 'creative' || !stageSize.width || !stageSize.height) return;
    if (before.width === stageSize.width && before.height === stageSize.height) return;
    pendingStageFitRef.current = null;
    if (before.direction === 'exit' && savedPreFullscreenCameraRef.current) {
      const saved = savedPreFullscreenCameraRef.current;
      setGlobalCamera(saved.global);
      if (saved.story) setStoryViewport(saved.story);
      savedPreFullscreenCameraRef.current = null;
      return;
    }
    if (effectiveScope === 'all') setGlobalCamera(globalCanvasViewport(storyOverview.visibleNodeIDs.size ? orderedNodes.filter((node) => storyOverview.visibleNodeIDs.has(asText(node.id))).map(rectInScope) : orderedNodes.map(rectInScope), stageSize));
    else if (effectiveScope === 'story') fitContent();
  }, [expanded, stageSize.width, stageSize.height, viewMode, effectiveScope]);

  useEffect(() => {
    if (cameraCreativeIDRef.current === creativeID) return;
    cameraCreativeIDRef.current = creativeID;
    historyRef.current = {past: [], future: []};
    setGlobalViewport(storedViewport);
    setStoryViewport(null);
    setFocusedBeatID('');
    setSelectedNodeIDs([]);
    autoFitRef.current = '';
  }, [creativeID, storedViewport.x, storedViewport.y, storedViewport.zoom]);

  useEffect(() => {
    const wasDirty = previousDirtyRef.current;
    previousDirtyRef.current = dirty;
    if (!wasDirty || dirty) return;
    if (baselineUndoRef.current) {
      baselineUndoRef.current = false;
      historyRef.current.past = [];
      setHistoryVersion((value) => value + 1);
      return;
    }
    historyRef.current = {past: [], future: []};
    setHistoryVersion((value) => value + 1);
  }, [dirty]);

  function undo() {
    const previous = historyRef.current.past.pop();
    if (!previous) return;
    historyRef.current.future.push(clone(canvas));
    setHistoryVersion((value) => value + 1);
    baselineUndoRef.current = historyRef.current.past.length === 0;
    onChange(clone(previous), !baselineUndoRef.current);
    setSelectedNodeIDs((ids) => ids.filter((id) => asArray(previous.nodes).some((node) => asText(node.id) === id)));
  }

  function redo() {
    const next = historyRef.current.future.pop();
    if (!next) return;
    historyRef.current.past.push(clone(canvas));
    setHistoryVersion((value) => value + 1);
    onChange(clone(next), true);
    setSelectedNodeIDs((ids) => ids.filter((id) => asArray(next.nodes).some((node) => asText(node.id) === id)));
  }

  function idsForDrag(nodeID: string, baseSelection: string[]): string[] {
    const selectedFrames = orderedNodes.filter((node) => baseSelection.includes(asText(node.id)) && asText(node.ref_type) === 'frame');
    const contained = selectedFrames.flatMap((frame) => orderedNodes.filter((node) => frameContains(frame, node)).map((node) => asText(node.id)));
    return uniqueIDs([...baseSelection, ...contained]);
  }

  function startStageInteraction(event: ReactPointerEvent) {
    if (event.button !== 0) return;
    const stage = stageRef.current;
    if (!stage) return;
    stage.setPointerCapture(event.pointerId);
    const rect = stage.getBoundingClientRect();
    const point = {x: event.clientX - rect.left, y: event.clientY - rect.top};
    if (event.shiftKey) {
      interactionRef.current = {kind: 'marquee', startX: point.x, startY: point.y, additive: event.ctrlKey || event.metaKey, baseSelection: selectedNodeIDs};
      setMarquee({x: point.x, y: point.y, width: 0, height: 0});
      return;
    }
    setSelectedNodeIDs([]);
    setSelectedEdgeID('');
    interactionRef.current = {kind: 'pan', startX: event.clientX, startY: event.clientY, originX: offsetX, originY: offsetY};
  }

  function startNodeDrag(event: ReactPointerEvent, node: Record<string, any>) {
    event.stopPropagation();
    if (event.button !== 0) return;
    const id = asText(node.id);
    setKeyboardNodeID(id);
    if (connectMode) {
      handleConnect(id, event.clientX, event.clientY);
      return;
    }
    // Overview and map are derived reading layouts. Their card positions are
    // presentation-only; writing drag deltas into the real world coordinates
    // would move the node somewhere unrelated to the pointer. A click drills
    // into the real detail layout, where direct manipulation is safe.
    if (overviewMode || mapMode) {
      if (event.shiftKey) {
        setSelectedNodeIDs((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id]);
        setSelectedEdgeID('');
        setInspectorOpen(true);
      } else {
        focusGlobalNodes([node]);
      }
      return;
    }
    if (event.shiftKey) {
      setSelectedNodeIDs((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id]);
      return;
    }
    const baseSelection = selectedNodeIDs.includes(id) ? selectedNodeIDs : [id];
    if (!selectedNodeIDs.includes(id)) setSelectedNodeIDs([id]);
    const dragIDs = idsForDrag(id, baseSelection);
    const origins = dragIDs.flatMap((nodeID) => {
      const current = nodeByID.get(nodeID);
      if (!current || asRecord(current.metadata).locked) return [];
      const currentRect = nodeRect(current);
      return [{id: nodeID, x: currentRect.x, y: currentRect.y}];
    });
    if (!origins.length) {
      setInspectorOpen(true);
      return;
    }
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    interactionRef.current = {kind: 'node', startX: event.clientX, startY: event.clientY, origins, before: clone(canvas), moved: false};
  }

  function applyNodeResizeAt(clientX: number, clientY: number) {
    const interaction = interactionRef.current;
    if (interaction?.kind !== 'resize') return;
    const screenDX = clientX - interaction.startX;
    const screenDY = clientY - interaction.startY;
    if (!interaction.moved && Math.hypot(screenDX, screenDY) < 2) return;
    interaction.moved = true;
    const nextRect = resizeCanvasRect(interaction.beforeRect, interaction.handle, screenDX / zoom, screenDY / zoom, 120, 80);
    setResizePreview({id: interaction.nodeID, width: nextRect.width, height: nextRect.height});
    updateCanvas((next) => {
      const current = asArray(next.nodes).find((node) => asText(node.id) === interaction.nodeID);
      if (current) applyNodeBounds(current, nextRect);
    }, false);
  }

  function startNodeResize(event: ReactPointerEvent, node: Record<string, any>, handle: CanvasResizeHandle) {
    event.preventDefault();
    event.stopPropagation();
    if (event.button !== 0 || effectiveScope !== 'all' || mapMode || asRecord(node.metadata).locked) return;
    const id = asText(node.id);
    setSelectedNodeIDs([id]);
    setSelectedEdgeID('');
    setResizingNodeID(id);
    interactionRef.current = {
      kind: 'resize',
      startX: event.clientX,
      startY: event.clientY,
      nodeID: id,
      handle,
      before: clone(canvas),
      beforeRect: {...nodeRect(node), id, type: asText(node.ref_type), locked: false},
      moved: false,
    };
    resizeCleanupRef.current?.();
    const onMove = (nativeEvent: PointerEvent) => {
      nativeEvent.preventDefault();
      applyNodeResizeAt(nativeEvent.clientX, nativeEvent.clientY);
    };
    const onEnd = () => {
      resizeCleanupRef.current?.();
      endInteraction();
    };
    resizeCleanupRef.current = () => {
      window.removeEventListener('pointermove', onMove, true);
      window.removeEventListener('pointerup', onEnd, true);
      window.removeEventListener('pointercancel', onEnd, true);
      resizeCleanupRef.current = null;
    };
    window.addEventListener('pointermove', onMove, {capture: true, passive: false});
    window.addEventListener('pointerup', onEnd, true);
    window.addEventListener('pointercancel', onEnd, true);
  }

  function moveInteraction(event: ReactPointerEvent) {
    const interaction = interactionRef.current;
    if (!interaction) return;
    if (interaction.kind === 'pan') {
      setViewport({x: interaction.originX + event.clientX - interaction.startX, y: interaction.originY + event.clientY - interaction.startY, zoom});
      return;
    }
    if (interaction.kind === 'node') {
      const screenDX = event.clientX - interaction.startX;
      const screenDY = event.clientY - interaction.startY;
      if (!interaction.moved && Math.hypot(screenDX, screenDY) < NODE_DRAG_THRESHOLD_PX) return;
      interaction.moved = true;
      const dx = screenDX / zoom;
      const dy = screenDY / zoom;
      updateCanvas((next) => {
        for (const origin of interaction.origins) {
          const current = asArray(next.nodes).find((node) => asText(node.id) === origin.id);
          if (!current) continue;
          const x = origin.x + dx;
          const y = origin.y + dy;
          current.x = snapEnabled ? Math.round(x / SNAP_SIZE) * SNAP_SIZE : x;
          current.y = snapEnabled ? Math.round(y / SNAP_SIZE) * SNAP_SIZE : y;
          if (Object.keys(asRecord(current.__v2)).length) current.__v2 = {...asRecord(current.__v2), x: current.x, y: current.y};
        }
      }, false);
      return;
    }
    if (interaction.kind === 'resize') {
      applyNodeResizeAt(event.clientX, event.clientY);
      return;
    }
    const stage = stageRef.current;
    if (!stage) return;
    const rect = stage.getBoundingClientRect();
    const currentX = clamp(event.clientX - rect.left, 0, stageSize.width);
    const currentY = clamp(event.clientY - rect.top, 0, stageSize.height);
    const nextMarquee = {
      x: Math.min(interaction.startX, currentX),
      y: Math.min(interaction.startY, currentY),
      width: Math.abs(currentX - interaction.startX),
      height: Math.abs(currentY - interaction.startY),
    };
    setMarquee(nextMarquee);
    const worldRect: NodeRect = {
      x: (nextMarquee.x - offsetX) / zoom,
      y: (nextMarquee.y - offsetY) / zoom,
      width: nextMarquee.width / zoom,
      height: nextMarquee.height / zoom,
    };
    const hits = visibleNodes.filter((node) => rectsIntersect(worldRect, rectInScope(node))).map((node) => asText(node.id));
    setSelectedNodeIDs(uniqueIDs([...(interaction.additive ? interaction.baseSelection : []), ...hits]));
  }

  function endInteraction() {
    const interaction = interactionRef.current;
    if (interaction?.kind === 'node' || interaction?.kind === 'resize') {
      if (interaction.moved) recordSnapshot(interaction.before);
      setInspectorOpen(true);
    }
    interactionRef.current = null;
    resizeCleanupRef.current?.();
    setMarquee(null);
    setResizingNodeID('');
    setResizePreview(null);
  }

  function handleConnect(targetID: string, clientX = 0, clientY = 0) {
    if (!connectFrom) {
      setConnectFrom(targetID);
      setSelectedNodeIDs([targetID]);
      return;
    }
    if (connectFrom === targetID) {
      setConnectFrom('');
      return;
    }
    const source = nodeByID.get(connectFrom);
    const target = nodeByID.get(targetID);
    if (!source || !target) {
      setConnectFrom(targetID);
      return;
    }
    openConnectionProposal(connectFrom, targetID, 'in', clientX, clientY);
    setConnectFrom('');
  }

  function rectInScope(node: Record<string, any>): NodeRect {
    if (effectiveScope === 'story') return focusProjection.rects.get(asText(node.id)) ?? nodeRect(node);
    if (zoomMode === 'detail') return nodeRect(node);
    return storyOverview.rects.get(asText(node.id)) ?? nodeRect(node);
  }

  function focusCanvasNode(nodeID: string) {
    let attempts = 0;
    const attemptFocus = () => {
      const element = Array.from(stageRef.current?.querySelectorAll<HTMLElement>('[data-canvas-node-id]') ?? [])
        .find((candidate) => candidate.getAttribute('data-canvas-node-id') === nodeID);
      if (element) {
        element.focus({preventScroll: true});
        return;
      }
      attempts += 1;
      if (attempts < 5) window.setTimeout(attemptFocus, 32);
    };
    window.requestAnimationFrame(attemptFocus);
  }

  function focusRovingCanvasNode(nodeID: string) {
    if (!nodeID) return;
    setKeyboardNodeID(nodeID);
    setSelectedNodeIDs([nodeID]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
    focusCanvasNode(nodeID);
  }

  function startKeyboardConnection(node: Record<string, any>) {
    const id = asText(node.id);
    setConnectMode(true);
    setConnectFrom(id);
    setSelectedNodeIDs([id]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
    stageRef.current?.focus({preventScroll: true});
  }

  function handleCanvasNodeKeyDown(event: ReactKeyboardEvent, node: Record<string, any>) {
    const id = asText(node.id);
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      setConnectionDrag(null);
      setPendingConnection(null);
      setConnectMode(false);
      setConnectFrom('');
      setKeyboardNodeID(id);
      (event.currentTarget as HTMLElement).focus({preventScroll: true});
      return;
    }
    if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
      event.preventDefault();
      event.stopPropagation();
      setSelectedNodeIDs([id]);
      setSelectedEdgeID('');
      setInspectorOpen(true);
      openNodeContextMenu(node);
      return;
    }
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      event.stopPropagation();
      if (connectMode) {
        handleConnect(id);
        return;
      }
      setSelectedNodeIDs((current) => event.shiftKey
        ? current.includes(id) ? current.filter((item) => item !== id) : [...current, id]
        : [id]);
      setSelectedEdgeID('');
      setKeyboardNodeID(id);
      setInspectorOpen(true);
      return;
    }
    const arrowKey = ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key);
    if (!arrowKey && event.key !== 'Home' && event.key !== 'End') return;
    event.preventDefault();
    event.stopPropagation();
    const navigationNodes = rovingNodes.length ? rovingNodes : visibleNodes;
    if ((event.ctrlKey || event.metaKey) || event.key === 'Home' || event.key === 'End') {
      if (!navigationNodes.length) return;
      const currentIndex = navigationNodes.findIndex((candidate) => asText(candidate.id) === id);
      const forward = event.key === 'ArrowRight' || event.key === 'ArrowDown';
      const nextIndex = event.key === 'Home' ? 0
        : event.key === 'End' ? navigationNodes.length - 1
          : currentIndex < 0 ? 0
            : (currentIndex + (forward ? 1 : -1) + navigationNodes.length) % navigationNodes.length;
      focusRovingCanvasNode(asText(navigationNodes[nextIndex]?.id));
      return;
    }
    const isInSelection = selectedNodeIDs.includes(id);
    const activeIDs = isInSelection ? selectedNodeIDs : [id];
    if (!isInSelection) {
      setSelectedNodeIDs([id]);
      setSelectedEdgeID('');
    }
    const step = event.shiftKey ? SNAP_SIZE : 1;
    const dx = event.key === 'ArrowRight' ? step : event.key === 'ArrowLeft' ? -step : 0;
    const dy = event.key === 'ArrowDown' ? step : event.key === 'ArrowUp' ? -step : 0;
    if (event.altKey) resizeSelectedNodes(dx, dy, activeIDs);
    else nudgeSelectedNodes(dx, dy, activeIDs);
    setKeyboardNodeID(id);
    setInspectorOpen(true);
  }

  function selectStoryNode(event: ReactPointerEvent, node: Record<string, any>) {
    event.stopPropagation();
    if (event.button !== 0) return;
    setSelectedEdgeID('');
    const id = asText(node.id);
    setKeyboardNodeID(id);
    setSelectedNodeIDs((current) => event.shiftKey
      ? current.includes(id) ? current.filter((item) => item !== id) : [...current, id]
      : [id]);
    setInspectorOpen(true);
  }

  function viewportWorldPoint(screenX = stageSize.width / 2, screenY = stageSize.height / 2) {
    return {x: (screenX - offsetX) / zoom, y: (screenY - offsetY) / zoom};
  }

  function connectionTargetAt(clientX: number, clientY: number) {
    const element = document.elementFromPoint(clientX, clientY) as Element | null;
    const nodeElement = element?.closest('[data-canvas-node-id]');
    const portElement = element?.closest('[data-connect-port]');
    return {
      id: nodeElement?.getAttribute('data-canvas-node-id') || '',
      portID: portElement?.getAttribute('data-connect-port') || 'in',
    };
  }

  function startPortConnection(event: ReactPointerEvent, node: Record<string, any>) {
    event.preventDefault();
    event.stopPropagation();
    if (event.button !== 0 || effectiveScope !== 'all' || asRecord(node.metadata).locked) return;
    const stage = stageRef.current;
    if (!stage) return;
    const sourceRect = rectInScope(node);
    const sourceID = asText(node.id);
    const sourcePortID = asText((event.target as HTMLElement).getAttribute('data-connect-port')) || 'out';
    const rect = stage.getBoundingClientRect();
    const current = viewportWorldPoint(event.clientX - rect.left, event.clientY - rect.top);
    try {
      (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    } catch {}
    setPendingConnection(null);
    setConnectionDrag({
      sourceID,
      sourcePortID,
      start: {x: sourceRect.x + sourceRect.width, y: sourceRect.y + sourceRect.height / 2},
      current,
      targetID: '',
      targetPortID: 'in',
      compatible: true,
      reason: `${canvasConnectionDataType(node, sourcePortID)} 输出`,
    });
  }

  function movePortConnection(event: ReactPointerEvent) {
    if (!connectionDrag) return;
    event.preventDefault();
    event.stopPropagation();
    const stage = stageRef.current;
    if (!stage) return;
    const rect = stage.getBoundingClientRect();
    const current = viewportWorldPoint(event.clientX - rect.left, event.clientY - rect.top);
    const target = connectionTargetAt(event.clientX, event.clientY);
    const source = nodeByID.get(connectionDrag.sourceID);
    const targetNode = nodeByID.get(target.id);
    if (!source || !targetNode || target.id === connectionDrag.sourceID) {
      setConnectionDrag({...connectionDrag, current, targetID: target.id === connectionDrag.sourceID ? '' : target.id, targetPortID: target.portID, compatible: false, reason: target.id === connectionDrag.sourceID ? '不能连接到自身' : '拖到目标节点的输入端口'});
      return;
    }
    const resolution = canvasConnectionCompatibility(source, targetNode, connectionDrag.sourcePortID, target.portID);
    setConnectionDrag({...connectionDrag, current, targetID: target.id, targetPortID: target.portID, compatible: resolution.compatible, reason: resolution.reason});
  }

  function openConnectionProposal(sourceID: string, targetID: string, targetPortID = 'in', clientX = 0, clientY = 0) {
    const source = nodeByID.get(sourceID);
    const target = nodeByID.get(targetID);
    if (!source || !target) return;
    if (asRecord(target.metadata).locked) {
      setDropFeedback({tone: 'error', text: '目标节点已锁定，不能建立新连线。'});
      return;
    }
    const resolution = canvasConnectionCompatibility(source, target, 'out', targetPortID);
    if (!resolution.compatible) {
      setDropFeedback({tone: 'error', text: resolution.reason});
      return;
    }
    setPendingConnection({
      sourceID,
      targetID,
      resolution,
      options: canvasConnectionRelationOptions(source, target),
      clientX: clientX || window.innerWidth / 2,
      clientY: clientY || window.innerHeight / 2,
    });
  }

  function endPortConnection(event: ReactPointerEvent) {
    if (!connectionDrag) return;
    event.preventDefault();
    event.stopPropagation();
    try {
      (event.currentTarget as HTMLElement).releasePointerCapture(event.pointerId);
    } catch {}
    const target = connectionTargetAt(event.clientX, event.clientY);
    if (!target.id) {
      setPortCreateMenu({
        sourceID: connectionDrag.sourceID,
        clientX: event.clientX,
        clientY: event.clientY,
        worldX: connectionDrag.current.x,
        worldY: connectionDrag.current.y,
      });
      setConnectionDrag(null);
      return;
    }
    if (target.id === connectionDrag.sourceID) {
      setConnectionDrag(null);
      return;
    }
    openConnectionProposal(connectionDrag.sourceID, target.id, target.portID, event.clientX, event.clientY);
    setConnectionDrag(null);
  }

  function createDownstreamNode(type: 'generator' | 'operation' | 'workflow') {
    if (!portCreateMenu) return;
    addLocalCanvasNodeAt(type, portCreateMenu.worldX, portCreateMenu.worldY, portCreateMenu.sourceID);
    setPortCreateMenu(null);
    setDropFeedback({tone: 'ok', text: `已创建${type === 'generator' ? '生成' : type === 'operation' ? '处理' : '工作流'}节点并连接`});
  }

  function cancelPortConnection(event?: ReactPointerEvent) {
    if (event) {
      event.preventDefault();
      event.stopPropagation();
    }
    setConnectionDrag(null);
    setPendingConnection(null);
  }

  function dismissPendingConnection(restoreFocus = true) {
    const targetID = asText(pendingConnection?.targetID);
    setPendingConnection(null);
    if (!restoreFocus || !targetID) return;
    setKeyboardNodeID(targetID);
    focusCanvasNode(targetID);
  }

  function commitConnection(relation: CanvasRelationOption) {
    if (!pendingConnection) return;
    const targetID = pendingConnection.targetID;
    const dataType = pendingConnection.resolution.dataType;
    const edge = canvasConnectionEdge(pendingConnection.sourceID, targetID, pendingConnection.resolution, relation.id);
    updateCanvas((next) => {
      next.edges = [...asArray(next.edges), edge];
    });
    setSelectedNodeIDs([]);
    setSelectedEdgeID(asText(edge.id));
    dismissPendingConnection();
    setDropFeedback({tone: 'ok', text: `已创建「${relation.label}」连线 · ${dataType}`});
  }

  function startCanvasDrag(event: ReactDragEvent, item: CanvasDropItem) {
    event.stopPropagation();
    event.dataTransfer.effectAllowed = 'copy';
    event.dataTransfer.setData(CANVAS_DROP_MIME, serializeCanvasDropItem(item));
    event.dataTransfer.setData('text/plain', item.title);
  }

  function canvasDropItems(dataTransfer: DataTransfer): CanvasDropItem[] {
    const custom = parseCanvasDropItem(dataTransfer.getData(CANVAS_DROP_MIME));
    if (custom) return [custom];
    const artifactID = asText(dataTransfer.getData(CANVAS_ARTIFACT_MIME));
    if (artifactID) return [canvasDropItemFromAsset({artifactId: artifactID, id: artifactID, title: artifactID, mediaType: 'application/octet-stream'})];
    return Array.from(dataTransfer.files || []).map((file, index) => canvasDropItemFromFile({name: file.name, type: file.type, size: file.size, path: (file as File & {path?: string}).path}, index));
  }

  function applyCanvasDropItems(items: CanvasDropItem[], point: {x: number; y: number}, targetID = '') {
    if (!items.length) {
      setDropFeedback({tone: 'error', text: '没有识别到可放入画布的文件、素材引用或项目章节。'});
      return;
    }
    const invalidFiles = items.filter((item) => !isSupportedCanvasDropFile(item));
    const validItems = items.filter((item) => isSupportedCanvasDropFile(item));
    if (!validItems.length) {
      setDropFeedback({tone: 'error', text: `不支持这些文件类型：${invalidFiles.map((item) => item.title).join('、')}`});
      return;
    }
    const target = nodeByID.get(targetID);
    const compatibility = target ? canvasDropCompatibility(asText(target.ref_type), validItems[0]) : null;
    const canBind = Boolean(target && compatibility?.accepted && !asRecord(target.metadata).locked);
    const stamp = Date.now();
    const createdIDs: string[] = [];
    let boundCount = 0;
    updateCanvas((next) => {
      validItems.forEach((item, index) => {
        const plan = canvasDropNodePlan(item, point, stamp, index);
        createdIDs.push(plan.id);
        next.nodes = [...asArray(next.nodes), plan.node];
        if (canBind && target) {
          next.edges = [...asArray(next.edges), canvasDropBindingEdge(item, plan.id, targetID, stamp, compatibility?.relation || 'reference')];
          boundCount += 1;
        }
      });
    });
    setSelectedNodeIDs(createdIDs);
    setSelectedEdgeID('');
    setInspectorOpen(true);
    const createdCopy = `${createdIDs.length} 个节点`;
    const invalidCopy = invalidFiles.length ? `；忽略 ${invalidFiles.length} 个不支持的文件` : '';
    if (canBind) setDropFeedback({tone: 'ok', text: `已创建${createdCopy}并绑定到「${asText(TYPE_STYLE[asText(target?.ref_type)]?.label) || '目标节点'}」${invalidCopy}`});
    else if (compatibility && !compatibility.accepted) setDropFeedback({tone: 'ok', text: `${compatibility.reason}；已创建${createdCopy}${invalidCopy}`});
    else setDropFeedback({tone: 'ok', text: `已在落点创建${createdCopy}${invalidCopy}`});
  }

  function insertCanvasDropItemAtCenter(item: CanvasDropItem) {
    applyCanvasDropItems([item], viewportWorldPoint(stageSize.width / 2, stageSize.height / 2), selectedNode ? asText(selectedNode.id) : '');
  }

  function handleCanvasDragEnter(event: ReactDragEvent) {
    if (!dataTransferHasCanvasDrop(Array.from(event.dataTransfer.types || []), event.dataTransfer.files?.length || 0) && !event.dataTransfer.types?.length) return;
    event.preventDefault();
    setDropActive(true);
  }

  function handleCanvasDragOver(event: ReactDragEvent) {
    if (!event.dataTransfer.types?.length && !event.dataTransfer.files?.length) return;
    event.preventDefault();
    event.stopPropagation();
    event.dataTransfer.dropEffect = 'copy';
    setDropActive(true);
    const target = event.target instanceof Element ? event.target.closest('[data-canvas-node-id]') : null;
    setDropTargetID(target?.getAttribute('data-canvas-node-id') || '');
  }

  function handleCanvasDragLeave(event: ReactDragEvent) {
    const next = event.relatedTarget;
    if (next instanceof Node && event.currentTarget.contains(next)) return;
    setDropActive(false);
    setDropTargetID('');
  }

  function handleCanvasDrop(event: ReactDragEvent) {
    event.preventDefault();
    event.stopPropagation();
    const rect = event.currentTarget.getBoundingClientRect();
    const point = viewportWorldPoint(event.clientX - rect.left, event.clientY - rect.top);
    const createID = event.dataTransfer.getData(CANVAS_CREATE_MIME);
    if (createID) {
      createCanvasPaletteItemAt(createID, point);
      setDropActive(false);
      setDropTargetID('');
      return;
    }
    const target = event.target instanceof Element ? event.target.closest('[data-canvas-node-id]') : null;
    const targetID = target?.getAttribute('data-canvas-node-id') || '';
    applyCanvasDropItems(canvasDropItems(event.dataTransfer), point, targetID);
    setDropActive(false);
    setDropTargetID('');
  }

  function addNoteAt(worldX: number, worldY: number) {
    const id = `note-${Date.now()}`;
    updateCanvas((next) => {
      next.nodes = [...asArray(next.nodes), {id, ref_type: 'note', ref_id: id, x: worldX, y: worldY, width: 280, height: 170, metadata: {title: '画布备注', text: '在这里记录构图、情绪或镜头想法'}}];
    });
    setSelectedNodeIDs([id]);
    setInspectorOpen(true);
  }

  function addNote() {
    const point = viewportWorldPoint(stageSize.width / 2 - 140, stageSize.height / 2 - 85);
    addNoteAt(point.x, point.y);
  }
  function createCanvasPaletteItemAt(id: string, point: {x: number; y: number}) {
    if (id === 'note') addNoteAt(point.x, point.y);
    else if (id === 'frame' || id === 'folder') addFrameAt(point.x, point.y, id);
    else if (id === 'generator' || id === 'operation' || id === 'workflow') addLocalCanvasNodeAt(id, point.x, point.y);
    else if (id === 'scene' || id === 'shot' || id === 'asset_anchor') {
      if (!onCreateObject) {
        setDropFeedback({tone: 'error', text: '当前页面不支持创建该业务对象。'});
        return;
      }
      void onCreateObject(id, point);
    } else if (id === 'character-library') {
      if (!onCreateObject) {
        setDropFeedback({tone: 'error', text: '当前页面不支持角色库。'});
        return;
      }
      setCharacterFocusID('');
      setCharacterPanelOpen(true);
    } else if (id.startsWith('character:')) {
      if (!onCreateObject) {
        setDropFeedback({tone: 'error', text: '当前页面不支持创建角色节点。'});
        return;
      }
      const characterID = id.slice('character:'.length);
      if (!characterID) {
        setDropFeedback({tone: 'error', text: '角色节点缺少角色 ID。'});
        return;
      }
      void onCreateObject('character', point, characterID);
    } else if (id.startsWith('contribution:')) {
      const contributionID = id.slice('contribution:'.length);
      const definition = canvasContributions.nodes.find((node) => node.id === contributionID);
      if (!definition) {
        setDropFeedback({tone: 'error', text: '该扩展节点已不可用，请重新打开创建面板。'});
        return;
      }
      addContributedCanvasNodeAt(definition, point.x, point.y);
    }
    setCreatePaletteOpen(false);
  }

  function createCanvasPaletteItemAtCenter(id: string) {
    createCanvasPaletteItemAt(id, viewportWorldPoint(stageSize.width / 2 - 140, stageSize.height / 2 - 90));
  }

  function createCanvasPaletteItemAtClient(id: string, clientX: number, clientY: number): boolean {
    const stage = stageRef.current;
    if (!stage) return false;
    const rect = stage.getBoundingClientRect();
    if (clientX < rect.left || clientX > rect.right || clientY < rect.top || clientY > rect.bottom) {
      setDropFeedback({tone: 'error', text: '请把节点拖到画布工作区内。'});
      return false;
    }
    createCanvasPaletteItemAt(id, viewportWorldPoint(clientX - rect.left, clientY - rect.top));
    return true;
  }

  function startCanvasCreateDrag(event: ReactDragEvent, id: string) {
    event.stopPropagation();
    event.dataTransfer.effectAllowed = 'copy';
    event.dataTransfer.setData(CANVAS_CREATE_MIME, id);
    event.dataTransfer.setData('text/plain', id);
  }

  function addFrameAt(worldX: number, worldY: number, kind: 'frame' | 'folder' = 'frame') {
    const id = `${kind}-${Date.now()}`;
    const folderCount = nodes.filter((node) => asText(node.ref_type) === 'frame' && asText(asRecord(node.metadata).organization) === 'folder').length;
    const title = kind === 'folder' ? `文件夹 ${folderCount + 1}` : `画框 ${frameCount + 1}`;
    const text = kind === 'folder' ? '把同一任务的节点收进文件夹' : '把相关场景、镜头或备注放在这里';
    const metadata = {node_definition_id: 'frame', organization: kind, title, text};
    const frame = {
      id, ref_type: 'frame', ref_id: id,
      x: worldX, y: worldY, width: 520, height: 360,
      metadata,
      __v2: {id, kind: 'annotation', title, x: worldX, y: worldY, width: 520, height: 360, ports: [], metadata},
    };
    updateCanvas((next) => { next.nodes = [frame, ...asArray(next.nodes)]; });
    setSelectedNodeIDs([id]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
  }

  function addLocalCanvasNodeAt(type: 'generator' | 'operation' | 'workflow', worldX: number, worldY: number, fromNodeID = '') {
    const stamp = Date.now();
    const id = `${type}-${stamp}`;
    const label = type === 'generator' ? '生成节点' : type === 'operation' ? '处理节点' : '工作流节点';
    const text = type === 'generator'
      ? '配置生成模型、提示词、参考素材与输出类型'
      : type === 'operation' ? '配置确定性处理或媒体加工步骤' : '选择工作流版本并配置运行输入';
    const metadata = {node_definition_id: type, title: label, text};
    const node = {
      id, ref_type: type, ref_id: id,
      x: worldX, y: worldY, width: type === 'generator' ? 320 : 300, height: type === 'generator' ? 220 : 200,
      metadata,
      __v2: {
        id, kind: type, title: label, x: worldX, y: worldY,
        width: type === 'generator' ? 320 : 300, height: type === 'generator' ? 220 : 200,
        ports: [
          {id: 'in', direction: 'input', data_type: 'any'},
          {id: 'out', direction: 'output', data_type: 'any'},
        ],
        metadata,
      },
    };
    updateCanvas((next) => {
      next.nodes = [...asArray(next.nodes), node];
      if (fromNodeID) {
        next.edges = [...asArray(next.edges), {
          id: `edge-${fromNodeID}-${id}-related-${stamp}`,
          source_node_id: fromNodeID,
          target_node_id: id,
          relation: 'related',
        }];
      }
    });
    setSelectedNodeIDs([id]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
  }

  function addContributedCanvasNodeAt(definition: CanvasContributionNode, worldX: number, worldY: number) {
    const plan = contributedCanvasNodePlan(definition, {x: worldX, y: worldY}, Date.now());
    updateCanvas((next) => { next.nodes = [...asArray(next.nodes), plan.node]; });
    setSelectedNodeIDs([plan.id]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
    setDropFeedback({tone: 'ok', text: `已添加扩展节点「${definition.label}」`});
  }

  function addContributedCanvasNodeAtCenter(definition: CanvasContributionNode) {
    const point = viewportWorldPoint(stageSize.width / 2 - 140, stageSize.height / 2 - 90);
    addContributedCanvasNodeAt(definition, point.x, point.y);
  }

  function applyNodeBounds(node: Record<string, any>, bounds: CanvasLayoutRect) {
    node.x = bounds.x;
    node.y = bounds.y;
    node.width = bounds.width;
    node.height = bounds.height;
    const v2 = asRecord(node.__v2);
    if (Object.keys(v2).length) {
      node.__v2 = {...v2, x: bounds.x, y: bounds.y, width: bounds.width, height: bounds.height};
    }
  }

  function applyLayoutPositions(positions: Record<string, {x: number; y: number}>) {
    if (!Object.keys(positions).length) return;
    updateCanvas((next) => {
      for (const node of asArray(next.nodes)) {
        const position = positions[asText(node.id)];
        if (!position) continue;
        node.x = position.x;
        node.y = position.y;
        if (Object.keys(asRecord(node.__v2)).length) node.__v2 = {...asRecord(node.__v2), x: position.x, y: position.y};
      }
    });
  }

  function alignSelection(alignment: CanvasAlignment) {
    const rects = movableSelectedNodes.map((node) => ({...nodeRect(node), id: asText(node.id), locked: false, type: asText(node.ref_type)}));
    applyLayoutPositions(alignCanvasRects(rects, alignment));
  }

  function distributeSelection(axis: CanvasDistribution) {
    const rects = movableSelectedNodes.map((node) => ({...nodeRect(node), id: asText(node.id), locked: false, type: asText(node.ref_type)}));
    applyLayoutPositions(distributeCanvasRects(rects, axis));
  }

  function autoLayoutCanvasNodes(selectedOnly = false) {
    const source = (selectedOnly ? movableSelectedNodes : orderedNodes.filter((node) => !asRecord(node.metadata).locked && asText(node.ref_type) !== 'frame'))
      .filter((node) => asText(node.ref_type) !== 'frame')
      .map((node) => ({...nodeRect(node), id: asText(node.id), locked: false, type: asText(node.ref_type)}));
    const positions = autoArrangeCanvasRects(source, {gapX: 56, gapY: 56});
    applyLayoutPositions(positions);
    if (Object.keys(positions).length) setDropFeedback({tone: 'ok', text: `已自动整理 ${Object.keys(positions).length} 个节点`});
  }

  function addFrame(kind: 'frame' | 'folder' = 'frame') {
    const selectedRects = movableSelectedNodes.filter((node) => asText(node.ref_type) !== 'frame').map((node) => ({...nodeRect(node), id: asText(node.id), locked: false, type: asText(node.ref_type)}));
    const bounds = canvasFrameRect(selectedRects);
    const stamp = Date.now();
    const id = `${kind}-${stamp}`;
    const fallbackPoint = viewportWorldPoint(stageSize.width / 2 - 260, stageSize.height / 2 - 180);
    const folderCount = nodes.filter((node) => asText(node.ref_type) === 'frame' && asText(asRecord(node.metadata).organization) === 'folder').length;
    const metadata = {
      node_definition_id: 'frame',
      organization: kind,
      title: kind === 'folder' ? `文件夹 ${folderCount + 1}` : `画框 ${frameCount + 1}`,
      text: kind === 'folder' ? '把同一任务的节点收进文件夹' : '把相关场景、镜头或备注放在这里',
    };
    const x = bounds?.x ?? fallbackPoint.x;
    const y = bounds?.y ?? fallbackPoint.y;
    const width = bounds?.width ?? 520;
    const height = bounds?.height ?? 360;
    const frame = {
      id,
      ref_type: 'frame',
      ref_id: id,
      x,
      y,
      width,
      height,
      metadata,
      __v2: {id, kind: 'annotation', title: metadata.title, x, y, width, height, ports: [], metadata},
    };
    updateCanvas((next) => { next.nodes = [frame, ...asArray(next.nodes)]; });
    setSelectedNodeIDs([id]);
    setSelectedEdgeID('');
    setInspectorOpen(true);
    setDropFeedback({tone: 'ok', text: kind === 'folder' ? '已整理为文件夹' : '已整理为画框'});
  }

  function removeEdge(edgeID: string) {
    const edge = edges.find((item) => asText(item.id) === edgeID);
    if (edge && READ_ONLY_EDGE_RELATIONS.has(asText(edge.relation))) return;
    updateCanvas((next) => { next.edges = asArray(next.edges).filter((edge) => asText(edge.id) !== edgeID); });
  }

  function deleteSelectedLocalNodes() {
    const ids = selectedNodes.filter((node) => isLocalCanvasNode(node) && !asRecord(node.metadata).locked).map((node) => asText(node.id));
    if (!ids.length) return;
    updateCanvas((next) => {
      next.nodes = asArray(next.nodes).filter((node) => !ids.includes(asText(node.id)));
      next.edges = asArray(next.edges).filter((edge) => !ids.includes(asText(edge.source_node_id)) && !ids.includes(asText(edge.target_node_id)));
    });
    setSelectedNodeIDs([]);
  }

  function updateLocalMeta(field: string, value: string | number) {
    if (!isLocalCanvasNode(selectedNode) || asRecord(selectedNode?.metadata).locked) return;
    updateCanvas((next) => {
      const node = asArray(next.nodes).find((item) => asText(item.id) === asText(selectedNode.id));
      if (!node) return;
      if (['width', 'height'].includes(field)) {
        node[field] = Number(value) || 0;
        if (Object.keys(asRecord(node.__v2)).length) node.__v2 = {...asRecord(node.__v2), [field]: node[field]};
      } else node.metadata = {...asRecord(node.metadata), [field]: value};
    }, false);
  }

  function beginTextEdit() {
    if (!textEditRef.current) textEditRef.current = clone(canvas);
  }

  function endTextEdit() {
    const before = textEditRef.current;
    textEditRef.current = null;
    if (before && JSON.stringify(before) !== JSON.stringify(canvas)) recordSnapshot(before);
  }

  function copySelection() {
    const copiedNodes = selectedNodes.map((node) => clone(node));
    const copiedIDs = new Set(copiedNodes.map((node) => asText(node.id)));
    const copiedEdges = edges.filter((edge) => copiedIDs.has(asText(edge.source_node_id)) && copiedIDs.has(asText(edge.target_node_id))).map((edge) => clone(edge));
    clipboardRef.current = {nodes: copiedNodes, edges: copiedEdges};
  }

  function pasteSelection(position?: {x: number; y: number}) {
    const clipboard = clipboardRef.current;
    if (!clipboard.nodes.length) return;
    const stamp = Date.now();
    const idMap = new Map<string, string>();
    const bounds = clipboard.nodes.reduce((current, node) => ({
      minX: Math.min(current.minX, Number(node.x) || 0),
      minY: Math.min(current.minY, Number(node.y) || 0),
      maxX: Math.max(current.maxX, (Number(node.x) || 0) + (Number(node.width) || 0)),
      maxY: Math.max(current.maxY, (Number(node.y) || 0) + (Number(node.height) || 0)),
    }), {minX: Number.POSITIVE_INFINITY, minY: Number.POSITIVE_INFINITY, maxX: Number.NEGATIVE_INFINITY, maxY: Number.NEGATIVE_INFINITY});
    const dx = position ? position.x - (bounds.minX + bounds.maxX) / 2 : 36;
    const dy = position ? position.y - (bounds.minY + bounds.maxY) / 2 : 36;
    const pastedNodes = clipboard.nodes.map((node, index) => {
      const oldID = asText(node.id);
      const newID = `copy-${stamp}-${index}`;
      idMap.set(oldID, newID);
      return {...clone(node), id: newID, x: (Number(node.x) || 0) + dx, y: (Number(node.y) || 0) + dy};
    });
    const pastedEdges = clipboard.edges.map((edge, index) => ({...clone(edge), id: `edge-copy-${stamp}-${index}`, source_node_id: idMap.get(asText(edge.source_node_id)), target_node_id: idMap.get(asText(edge.target_node_id))})).filter((edge) => edge.source_node_id && edge.target_node_id);
    updateCanvas((next) => {
      next.nodes = [...asArray(next.nodes), ...pastedNodes];
      next.edges = [...asArray(next.edges), ...pastedEdges];
    });
    setSelectedNodeIDs(pastedNodes.map((node) => asText(node.id)));
  }

  function nudgeSelectedNodes(dx: number, dy: number, nodeIDs = selectedNodeIDs) {
    const ids = new Set(nodeIDs.filter((id) => !asRecord(nodeByID.get(id)?.metadata).locked));
    if (!ids.size) return;
    updateCanvas((next) => {
      for (const node of asArray(next.nodes)) {
        if (!ids.has(asText(node.id))) continue;
        node.x = (Number(node.x) || 0) + dx;
        node.y = (Number(node.y) || 0) + dy;
        if (Object.keys(asRecord(node.__v2)).length) node.__v2 = {...asRecord(node.__v2), x: node.x, y: node.y};
      }
    });
  }

  function resizeSelectedNodes(deltaWidth: number, deltaHeight: number, nodeIDs = selectedNodeIDs) {
    const ids = new Set(nodeIDs.filter((id) => !asRecord(nodeByID.get(id)?.metadata).locked));
    if (!ids.size) return;
    updateCanvas((next) => {
      for (const node of asArray(next.nodes)) {
        if (!ids.has(asText(node.id))) continue;
        const current = nodeRect(node);
        applyNodeBounds(node, {...current, id: asText(node.id), type: asText(node.ref_type), width: Math.max(120, current.width + deltaWidth), height: Math.max(80, current.height + deltaHeight)});
      }
    });
  }
  function selectAll() {
    setSelectedNodeIDs(orderedNodes.map((node) => asText(node.id)));
    setSelectedEdgeID('');
  }

  function duplicateSelection() {
    const sources = selectedNodes.filter((node) => !asRecord(node.metadata).locked);
    if (!sources.length) return;
    const stamp = Date.now();
    const idMap = new Map(sources.map((node, index) => [asText(node.id), `copy-${stamp}-${index}`]));
    const sourceIDs = new Set(sources.map((node) => asText(node.id)));
    const copies = sources.map((node) => ({...clone(node), id: idMap.get(asText(node.id)), x: (Number(node.x) || 0) + 36, y: (Number(node.y) || 0) + 36}));
    const copiedEdges = edges.filter((edge) => sourceIDs.has(asText(edge.source_node_id)) && sourceIDs.has(asText(edge.target_node_id))).map((edge, index) => ({
      ...clone(edge),
      id: `edge-copy-${stamp}-${index}`,
      source_node_id: idMap.get(asText(edge.source_node_id)),
      target_node_id: idMap.get(asText(edge.target_node_id)),
    })).filter((edge) => edge.source_node_id && edge.target_node_id);
    updateCanvas((next) => {
      next.nodes = [...asArray(next.nodes), ...copies];
      next.edges = [...asArray(next.edges), ...copiedEdges];
    });
    setSelectedNodeIDs(copies.map((node) => asText(node.id)));
    setSelectedEdgeID('');
  }

  function toggleSelectedNodeLock() {
    if (!selectedNodes.length) return;
    const nextLocked = !selectedNodes.every((node) => Boolean(asRecord(node.metadata).locked));
    const ids = new Set(selectedNodes.map((node) => asText(node.id)));
    updateCanvas((next) => {
      next.nodes = asArray(next.nodes).map((node) => ids.has(asText(node.id))
        ? {...node, metadata: {...asRecord(node.metadata), locked: nextLocked}}
        : node);
    });
  }

  function openContextMenuAt(event: ReactMouseEvent) {
    const stage = stageRef.current;
    if (!stage) return;
    event.preventDefault();
    event.stopPropagation();
    const rect = stage.getBoundingClientRect();
    const point = viewportWorldPoint(event.clientX - rect.left, event.clientY - rect.top);
    const target = event.target instanceof Element ? event.target : null;
    const edgeElement = target?.closest('[data-canvas-edge-id]');
    if (edgeElement) {
      const entityID = edgeElement.getAttribute('data-canvas-edge-id') || '';
      const edge = edges.find((item) => asText(item.id) === entityID);
      if (edge) {
        setSelectedEdgeID(entityID);
        setSelectedNodeIDs([]);
        setContextMenu({target: 'edge', clientX: event.clientX, clientY: event.clientY, worldX: point.x, worldY: point.y, entityID});
        return;
      }
    }
    const nodeElement = target?.closest('[data-canvas-node-id]');
    if (nodeElement) {
      const entityID = nodeElement.getAttribute('data-canvas-node-id') || '';
      const node = nodeByID.get(entityID);
      if (node) {
        setSelectedNodeIDs((current) => current.includes(entityID) ? current : [entityID]);
        setSelectedEdgeID('');
        setInspectorOpen(true);
        setContextMenu({target: 'node', clientX: event.clientX, clientY: event.clientY, worldX: point.x, worldY: point.y, entityID});
        return;
      }
    }
    setSelectedNodeIDs([]);
    setSelectedEdgeID('');
    setContextMenu({target: 'canvas', clientX: event.clientX, clientY: event.clientY, worldX: point.x, worldY: point.y});
  }

  function chooseSnapEnabled(next: boolean) {
    setSnapEnabled(next);
    writeCanvasSnapEnabled(next);
  }

  function closeInspector() {
    setInspectorOpen(false);
    requestAnimationFrame(() => inspectorToggleRef.current?.focus({preventScroll: true}));
  }

  function applyCanvasStarter(starter: 'story' | 'production' | 'delivery') {
    if (starter === 'delivery') {
      setViewMode('production');
      return;
    }
    setViewMode('creative');
    if (starter === 'story') {
      setCanvasScope('story');
      if (activeBeat) setSelectedNodeIDs([asText(activeBeat.id)]);
      window.requestAnimationFrame(fitContent);
      return;
    }
    showAllNodes();
    window.requestAnimationFrame(fitGlobalContent);
  }

  function executionPayloadBlockers(payload: Record<string, any>): string {
    return asArray(payload.blockers).map((item) => {
      const blocker = asRecord(item);
      return asText(blocker.message) || asText(blocker.code) || asText(item);
    }).filter(Boolean).join('；');
  }

  function receiveExecutionPayload(payloadValue: unknown, successMessage: string, allowNoCanvasChange = false) {
    const payload = asRecord(payloadValue);
    const blockers = executionPayloadBlockers(payload);
    if (blockers) throw new Error(blockers);
    const creative = asRecord(payload.creative);
    const document = asRecord(payload.document);
    if (!asText(creative.id) || !asText(document.schema)) {
      if (allowNoCanvasChange) {
        setExecutionNotice(`${successMessage}，状态没有新的变化`);
        return;
      }
      throw new Error('执行能力没有返回可应用到画布的创作稿与 Canvas V2 文档');
    }
    if (onExecutionResult) {
      onExecutionResult({creative, document, message: successMessage});
    } else {
      onCreativeChange?.(creative);
    }
    setExecutionNotice(successMessage);
  }

  async function runSelectedCanvasNode() {
    const node = selectedNode;
    if (!node || !isExecutableCanvasNode(node) || busy || executionBusyNodeID) return;
    if (dirty) {
      setExecutionError('画布有未保存修改，先保存布局再运行节点');
      return;
    }
    if (!workspaceRoot || !creativeID) {
      setExecutionError('缺少工作区或创作稿，无法运行节点');
      return;
    }
    const nodeID = asText(node.id);
    if (!nodeID) {
      setExecutionError('当前节点缺少稳定标识，无法运行');
      return;
    }
    let built: ReturnType<typeof buildCanvasNodeExecutionPlan>;
    let liveState: ReturnType<typeof canvasExecutionLiveState>;
    try {
      const [canvasPayload, creativePayload] = await Promise.all([
        callCapability<Record<string, any>>('media.workbench.canvas.v2.get', {
          workspace_root: workspaceRoot,
          creative_id: creativeID,
        }),
        callCapability<Record<string, any>>('media.workbench.creative.get', {
          workspace_root: workspaceRoot,
          creative_id: creativeID,
        }),
      ]);
      liveState = canvasExecutionLiveState(canvasPayload, creativePayload);
      built = buildCanvasNodeExecutionPlan({
        node,
        creativeId: creativeID,
        canvasRevision: liveState.canvasRevision,
        draft: executionDraft,
        stamp: Date.now(),
      });
    } catch (reason) {
      setExecutionError(reason instanceof Error ? reason.message : String(reason));
      return;
    }
    const costLabel = built.cost > 0 ? `预估费用 ${built.currency} ${built.cost.toFixed(2)}。` : '未声明费用。';
    if (built.approvalRequired) {
      const accepted = await confirm({
        title: '运行画布节点',
        message: `将调用 ${built.plan.invocations[0].capability_id}，并创建一个可追踪的结果节点。${costLabel}该操作需要人工确认。`,
        confirmLabel: '确认运行',
        tone: 'warning',
      });
      if (!accepted) return;
    }
    setExecutionBusyNodeID(nodeID);
    setExecutionError('');
    setExecutionNotice('');
    try {
      const approvalInput = built.approvalRequired ? {confirmed: true, confirmation_token: built.confirmationToken} : {};
      const applied = await callCapability<Record<string, any>>('media.workbench.canvas.action-plan.apply', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        expected_updated_at: liveState.creativeUpdatedAt,
        plan: built.plan,
        ...approvalInput,
      });
      if (asText(applied.state) === 'blocked') {
        const blockers = asArray(applied.blockers).map((item) => asText(asRecord(item).message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '画布动作计划未通过预检');
      }
      receiveExecutionPayload(applied, `已应用「${asText(asRecord(node.metadata).title) || '画布节点'}」的执行配置`);
      const appliedCreative = asRecord(applied.creative);
      const executed = await callCapability<Record<string, any>>('media.workbench.canvas.action-plan.execute', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        expected_updated_at: asText(appliedCreative.updated_at) || liveState.creativeUpdatedAt,
        plan: built.plan,
        ...approvalInput,
      });
      receiveExecutionPayload(executed, `已提交「${asText(asRecord(node.metadata).title) || '画布节点'}」`, true);
      const receipt = asRecord(asArray(executed.receipts)[0]);
      const receiptResult = asRecord(receipt.result);
      const runID = asText(receiptResult.run_id) || asText(asRecord(receiptResult.run).run_id);
      const taskID = asText(receiptResult.task_id) || asText(receiptResult.job_id);
      const reference = runID ? `运行 ${runID}` : taskID ? `任务 ${taskID}` : `计划 ${built.planId}`;
      setExecutionNotice(`已提交「${asText(asRecord(node.metadata).title) || '画布节点'}」 · ${reference}`);
      setExecutionDraft((current) => ({...current, inputText: JSON.stringify(built.input, null, 2)}));
    } catch (reason) {
      setExecutionError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setExecutionBusyNodeID('');
    }
  }
  async function refreshCanvasExecution(entry: CanvasExecutionEntry) {
    if (executionBusyNodeID) return;
    if (dirty) {
      setExecutionError('画布有未保存修改，先保存布局再刷新任务状态');
      return;
    }
    if (!workspaceRoot || !creativeID || !entry.planId) {
      setExecutionError('缺少工作区、创作稿或执行计划，无法刷新任务');
      return;
    }
    setExecutionBusyNodeID(entry.nodeId);
    setExecutionError('');
    setExecutionNotice('');
    try {
      const payload = await callCapability<any>('media.workbench.canvas.action-plan.recover', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        plan_id: entry.planId,
      });
      receiveExecutionPayload(payload, `已刷新「${entry.title}」的任务状态`, true);
    } catch (reason) {
      setExecutionError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setExecutionBusyNodeID('');
    }
  }

  async function retryCanvasExecution(entry: CanvasExecutionEntry) {
    if (executionBusyNodeID) return;
    if (dirty) {
      setExecutionError('画布有未保存修改，先保存布局再重试任务');
      return;
    }
    if (!workspaceRoot || !creativeID || !entry.planId || !entry.effectKey) {
      setExecutionError('缺少工作区、创作稿、计划或效果键，无法重试');
      return;
    }
    const cost = entry.cost > 0 ? `原调用估算 ${entry.currency} ${entry.cost.toFixed(2)}。` : '';
    const accepted = await confirm({
      title: '重试画布任务',
      message: `会创建新的执行记录，并沿用原调用条件。${cost}${entry.approvalRequired ? '该步骤需要审批。' : ''}`,
      confirmLabel: '确认重试',
      tone: entry.cost > 0 || entry.approvalRequired ? 'warning' : 'default',
    });
    if (!accepted) return;
    setExecutionBusyNodeID(entry.nodeId);
    setExecutionError('');
    setExecutionNotice('');
    try {
      const payload = await callCapability<any>('media.workbench.canvas.action-plan.retry', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        plan_id: entry.planId,
        effect_key: entry.effectKey,
        confirmed: true,
      });
      receiveExecutionPayload(payload, `已重试「${entry.title}」`);
    } catch (reason) {
      setExecutionError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setExecutionBusyNodeID('');
    }
  }

  async function cancelCanvasExecution(entry: CanvasExecutionEntry) {
    if (executionBusyNodeID) return;
    if (dirty) {
      setExecutionError('画布有未保存修改，先保存布局再取消任务');
      return;
    }
    if (!workspaceRoot || !creativeID || !entry.planId || !entry.effectKey) {
      setExecutionError('缺少工作区、创作稿、计划或效果键，无法取消');
      return;
    }
    const accepted = await confirm({
      title: `取消「${entry.title}」`,
      message: '会停止仍在运行的任务；已完成的产物不会回滚。',
      confirmLabel: '确认取消',
      tone: 'danger',
    });
    if (!accepted) return;
    setExecutionBusyNodeID(entry.nodeId);
    setExecutionError('');
    setExecutionNotice('');
    try {
      const externalCanceled = Boolean(entry.runId && !entry.taskId);
      if (externalCanceled) await hostInvoke('cancel_workflow_run', {runId: entry.runId});
      const payload = await callCapability<any>('media.workbench.canvas.action-plan.cancel', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        plan_id: entry.planId,
        effect_key: entry.effectKey,
        external_canceled: externalCanceled,
      });
      receiveExecutionPayload(payload, `已取消「${entry.title}」`, true);
    } catch (reason) {
      setExecutionError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setExecutionBusyNodeID('');
    }
  }

  useEffect(() => {
    if (!activeExecutionSyncKey || dirty || executionBusyNodeID || !workspaceRoot || !creativeID || !onExecutionResult) return;
    const entry = executionEntries.find(isCanvasExecutionActive);
    if (!entry) return;
    const timer = window.setInterval(() => { void refreshCanvasExecution(entry); }, 5000);
    return () => window.clearInterval(timer);
  }, [activeExecutionSyncKey, dirty, executionBusyNodeID, workspaceRoot, creativeID]);
  function openNodeContextMenu(node: Record<string, any>) {
    const stage = stageRef.current;
    if (!stage || !node) return;
    const stageRect = stage.getBoundingClientRect();
    const rect = rectInScope(node);
    const clientX = stageRect.left + offsetX + (rect.x + rect.width / 2) * zoom;
    const clientY = stageRect.top + offsetY + (rect.y + rect.height / 2) * zoom;
    setContextMenu({
      target: 'node', clientX, clientY, worldX: rect.x, worldY: rect.y, entityID: asText(node.id),
    });
  }
  function openSelectedNodeContextMenu() {
    if (selectedNode) openNodeContextMenu(selectedNode);
  }
  function executeCanvasCommand(id: CanvasCommandID) {
    const request = contextMenu;
    if (!request) return;
    const point = {x: request.worldX, y: request.worldY};
    try {
      if (id === 'create.note') addNoteAt(point.x, point.y);
      else if (id === 'create.frame') addFrameAt(point.x, point.y);
      else if (id === 'create.folder') addFrame('folder');
      else if (id === 'create.scene') void onCreateObject?.('scene', point);
      else if (id === 'create.shot') void onCreateObject?.('shot', point);
      else if (id === 'create.anchor') void onCreateObject?.('asset_anchor', point);
      else if (id === 'create.character') { setCharacterFocusID(''); setCharacterPanelOpen(true); }
      else if (id === 'character.open' && selectedNode && asText(selectedNode.ref_type) === 'character') { setCharacterFocusID(asText(selectedRef?.library_character_id) || asText(selectedNode.ref_id)); setCharacterPanelOpen(true); }
      else if (id === 'create.generator') addLocalCanvasNodeAt('generator', point.x, point.y);
      else if (id === 'create.operation') addLocalCanvasNodeAt('operation', point.x, point.y);
      else if (id === 'create.workflow') addLocalCanvasNodeAt('workflow', point.x, point.y);
      else if (id.startsWith(CANVAS_CONTRIBUTION_COMMAND_PREFIX)) {
        const definition = canvasContributionNodeFromCommand(canvasContributions, id);
        if (!definition) throw new Error('扩展节点已不可用，请重新读取扩展节点。');
        addContributedCanvasNodeAt(definition, point.x, point.y);
      }
      else if (id === 'edit.copy') copySelection();
      else if (id === 'edit.duplicate') duplicateSelection();
      else if (id === 'edit.paste') pasteSelection(point);
      else if (id === 'edit.lock' || id === 'edit.unlock') toggleSelectedNodeLock();
      else if (id === 'edit.delete-node') deleteSelectedLocalNodes();
      else if (id === 'layout.align-left') alignSelection('left');
      else if (id === 'layout.align-center') alignSelection('center');
      else if (id === 'layout.align-right') alignSelection('right');
      else if (id === 'layout.align-top') alignSelection('top');
      else if (id === 'layout.align-middle') alignSelection('middle');
      else if (id === 'layout.align-bottom') alignSelection('bottom');
      else if (id === 'layout.distribute-horizontal') distributeSelection('horizontal');
      else if (id === 'layout.distribute-vertical') distributeSelection('vertical');
      else if (id === 'layout.frame') addFrame('frame');
      else if (id === 'layout.folder') addFrame('folder');
      else if (id === 'layout.auto') autoLayoutCanvasNodes(movableSelectedNodes.length >= 2);
      else if (id === 'generate.downstream' && selectedNode) {
        const rect = nodeRect(selectedNode);
        addLocalCanvasNodeAt('generator', rect.x + rect.width + 100, rect.y, asText(selectedNode.id));
      }
      else if (id === 'connect.start' && request.entityID) {
        setConnectMode(true);
        setConnectFrom(request.entityID);
        setSelectedNodeIDs([request.entityID]);
        setSelectedEdgeID('');
      } else if (id === 'edge.delete' && request.entityID) {
        removeEdge(request.entityID);
        setSelectedEdgeID('');
      } else if (id === 'view.fit') {
        if (effectiveScope === 'story') fitContent();
        else fitGlobalContent();
      } else if (id === 'view.select-all') selectAll();
    } finally {
      setContextMenu(null);
    }
  }

  function focusMinimapItem(index: number) {
    if (!orderedNodes.length) return;
    const safe = ((index % orderedNodes.length) + orderedNodes.length) % orderedNodes.length;
    setMinimapItemIndex(safe);
    window.requestAnimationFrame(() => {
      minimapRef.current?.querySelector<SVGGElement>(`[data-minimap-index="${safe}"]`)?.focus();
    });
  }

  function handleMinimapItemKey(event: ReactKeyboardEvent<SVGGElement>, index: number, node: Record<string, any>) {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      event.stopPropagation();
      const id = asText(node.id);
      setKeyboardNodeID(id);
      if (connectMode) handleConnect(id);
      else {
        focusGlobalNodes([node]);
        focusCanvasNode(id);
      }
      return;
    }
    if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return;
    event.preventDefault();
    event.stopPropagation();
    if (event.shiftKey) {
      const next = keyboardPanCanvasViewport(globalViewport, stageSize, event.key);
      if (next) setGlobalCamera(next);
      return;
    }
    if (event.key === 'Home') {
      focusMinimapItem(0);
    } else if (event.key === 'End') {
      focusMinimapItem(orderedNodes.length - 1);
    } else {
      const forward = event.key === 'ArrowRight' || event.key === 'ArrowDown';
      focusMinimapItem(index + (forward ? 1 : -1));
    }
  }
  useEffect(() => {
    if (!active || !inspectorOpen) return;
    const transientOverlayOpen = Boolean(contextMenu || createPaletteOpen || portCreateMenu || agentPlanOpen || connectionDrag || pendingConnection || connectMode);
    function onInspectorEscape(event: KeyboardEvent) {
      if (document.querySelector('[aria-modal="true"]')) return;
      if (event.key !== 'Escape' || transientOverlayOpen) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      closeInspector();
    }
    window.addEventListener('keydown', onInspectorEscape, true);
    return () => window.removeEventListener('keydown', onInspectorEscape, true);
  }, [active, inspectorOpen, contextMenu, createPaletteOpen, portCreateMenu, agentPlanOpen, connectionDrag, pendingConnection, connectMode]);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (!active || document.querySelector('[aria-modal="true"]')) return;
      const target = event.target as HTMLElement | null;
      if (target?.closest('input, textarea, select, [contenteditable="true"]')) return;
      if (contextMenu) return;
      if ((event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) && selectedNode) {
        event.preventDefault();
        openSelectedNodeContextMenu();
        return;
      }
      if (event.altKey && event.key.toLowerCase() === 'm') {
        event.preventDefault();
        setMinimapKeyboardFocus(true);
        focusMinimapItem(Math.max(0, orderedNodes.findIndex((node) => selectedNodeIDs.includes(asText(node.id)))));
        return;
      }
      const modifier = event.ctrlKey || event.metaKey;
      if (modifier && event.key.toLowerCase() === 'z') {
        event.preventDefault();
        if (event.shiftKey) redo(); else undo();
        return;
      }
      if (modifier && event.key.toLowerCase() === 'y') {
        event.preventDefault();
        redo();
        return;
      }
      if (effectiveScope === 'story') {
        if (event.key === 'Escape') setSelectedNodeIDs([]);
        return;
      }
      if (modifier && event.key.toLowerCase() === 'c') {
        event.preventDefault();
        copySelection();
        return;
      }
      if (modifier && event.key.toLowerCase() === 'v') {
        event.preventDefault();
        pasteSelection();
        return;
      }
      if (modifier && event.key.toLowerCase() === 'd') {
        event.preventDefault();
        duplicateSelection();
        return;
      }
      if (modifier && event.key.toLowerCase() === 'a') {
        event.preventDefault();
        selectAll();
        return;
      }
      if (event.key === 'Delete' || event.key === 'Backspace') {
        if (selectedNodes.some((node) => isLocalCanvasNode(node) && !asRecord(node.metadata).locked)) {
          event.preventDefault();
          deleteSelectedLocalNodes();
        }
        return;
      }
      if (event.key === 'Escape') {
        if (connectionDrag || pendingConnection) {
          event.preventDefault();
          setConnectionDrag(null);
          if (pendingConnection) dismissPendingConnection();
          else setPendingConnection(null);
          return;
        }
        setConnectMode(false);
        setConnectFrom('');
        setSelectedNodeIDs([]);
      }
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  });

  function minimapWorldPointAt(clientX: number, clientY: number) {
    const rect = minimapRef.current?.getBoundingClientRect();
    if (!rect) return null;
    const localX = (clientX - rect.left) * MINI_WIDTH / Math.max(1, rect.width);
    const localY = (clientY - rect.top) * MINI_HEIGHT / Math.max(1, rect.height);
    return {
      x: bounds.minX + (localX - miniTransform.offsetX) / miniTransform.scale,
      y: bounds.minY + (localY - miniTransform.offsetY) / miniTransform.scale,
    };
  }

  function navigateMiniMapAt(clientX: number, clientY: number) {
    const point = minimapWorldPointAt(clientX, clientY);
    if (!point) return;
    setViewport({x: stageSize.width / 2 - point.x * zoom, y: stageSize.height / 2 - point.y * zoom, zoom});
  }

  function startMiniMapPan(event: ReactPointerEvent<SVGSVGElement>) {
    if (event.button !== 0) return;
    const point = minimapWorldPointAt(event.clientX, event.clientY);
    if (!point) return;
    event.preventDefault();
    event.stopPropagation();
    const target = event.target as Element | null;
    minimapPanRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      startCameraX: offsetX,
      startCameraY: offsetY,
      startedOnNode: Boolean(target?.closest?.('[data-minimap-node="true"]')),
      moved: false,
    };
    setMinimapKeyboardFocus(true);
    setMinimapDragging(false);
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {}
  }

  function moveMiniMapPan(event: ReactPointerEvent<SVGSVGElement>) {
    const drag = minimapPanRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    if (!drag.moved && Math.hypot(event.clientX - drag.startX, event.clientY - drag.startY) >= 3) {
      drag.moved = true;
      setMinimapDragging(true);
    }
    if (!drag.moved) return;
    event.preventDefault();
    event.stopPropagation();
    const dx = event.clientX - drag.startX;
    const dy = event.clientY - drag.startY;
    setViewport(minimapDragCanvasViewport({x: drag.startCameraX, y: drag.startCameraY, zoom}, dx, dy));
  }

  function endMiniMapPan(event: ReactPointerEvent<SVGSVGElement>) {
    const drag = minimapPanRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    minimapPanRef.current = null;
    setMinimapDragging(false);
    try {
      event.currentTarget.releasePointerCapture(event.pointerId);
    } catch {}
    if (drag.moved) {
      suppressMinimapClickUntilRef.current = performance.now() + 250;
    } else if (!drag.startedOnNode) {
      navigateMiniMapAt(event.clientX, event.clientY);
    }
  }

  function cancelMiniMapPan(event: ReactPointerEvent<SVGSVGElement>) {
    minimapPanRef.current = null;
    setMinimapDragging(false);
    try {
      event.currentTarget.releasePointerCapture(event.pointerId);
    } catch {}
  }

  function navigateMiniMapWithKeyboard(event: ReactKeyboardEvent<SVGSVGElement>) {
    const next = keyboardPanCanvasViewport(globalViewport, stageSize, event.key);
    if (!next) return;
    event.preventDefault();
    event.stopPropagation();
    setCanvasScope('all');
    setGlobalCamera(next);
  }

  function edgeNodeLabel(nodeID: string): string {
    const node = nodeByID.get(nodeID);
    if (!node) return nodeID;
    return asText(objects[`${asText(node.ref_type)}:${asText(node.ref_id)}`]?.label) || asText(node.ref_id);
  }

  function edgeRelationLabel(relation: string): string {
    if (relation === 'reference') return '引用';
    if (relation === 'contains') return '包含';
    if (relation === 'derivation') return '派生';
    if (relation === 'story_order') return '先后';
    if (relation === 'depicts') return '表现';
    if (relation === 'supports') return '证据支持';
    if (relation === 'informs') return '支撑表述';
    if (relation === 'source_for') return '素材来源';
    if (relation === 'profiled_as') return '画像来源';
    if (relation === 'audited_by') return '审查报告';
    return '关联';
  }

  const rootStyle = expanded ? {position: 'fixed' as const, inset: 0, zIndex: 80, overflow: 'hidden' as const, padding: 14, background: '#111412'} : {};

  return (
    <div className={`atelier-v2 atelier-canvas-layout flex min-h-0 flex-col gap-2${expanded ? ' is-expanded' : ''}`} data-dirty={dirty} data-inspector={inspectorOpen} data-scope={effectiveScope} data-zoom-mode={zoomMode} data-experience="unified" data-relation-focus={relationFocus.active ? "true" : "false"} style={rootStyle}>
      <div className="atelier-toolbar" data-view={viewMode}>
        <div className="atelier-toolbar-main">
        <div className="atelier-brand">
          <span className="atelier-brand-mark"><Frame size={14} /></span>
          <span className="atelier-brand-copy"><strong>创作画布</strong><small>Atelier · 无限画布</small></span>
        </div>
        {viewMode === 'creative' ? <>
          <div className="atelier-scope-switch" role="group" aria-label="画布范围">
            <button type="button" data-active={effectiveScope === 'story'} aria-pressed={effectiveScope === 'story'} disabled={!storyBeats.length} onClick={() => { setCanvasScope('story'); if (activeBeat) setSelectedNodeIDs([asText(activeBeat.id)]); }}>主线</button>
            <button type="button" data-active={effectiveScope === 'all'} aria-pressed={effectiveScope === 'all'} onClick={showAllNodes}>全局</button>
          </div>

          <div className="atelier-tool-group atelier-zoom-group">
            <button type="button" className="icon-btn h-7 w-7" title="缩小" aria-label="缩小画布" onClick={() => setZoom(zoom / 1.15)}><Minus size={11} /></button>
            <button type="button" className="btn h-7 min-w-14 justify-center px-2 text-[10px]" aria-label="重置画布缩放" onClick={() => setZoom(1)}>{Math.round(zoom * 100)}%</button>
            <button type="button" className="icon-btn h-7 w-7" title="放大" aria-label="放大画布" onClick={() => setZoom(zoom * 1.15)}><Plus size={11} /></button>
            <button type="button" className="btn h-7 atelier-snap-toggle" data-active={snapEnabled} aria-pressed={snapEnabled} title={snapEnabled ? '吸附 24px：点击关闭，拖动更自由' : '自由定位：点击开启 24px 吸附'} aria-label={snapEnabled ? '关闭 24px 吸附' : '开启 24px 吸附'} onClick={() => chooseSnapEnabled(!snapEnabled)}><Grid3X3 size={11} /><span>吸附</span></button>
          </div>

        </> : null}
        </div>
        <div className="atelier-view-switch" role="tablist" aria-label="画布视图">
          <button type="button" role="tab" aria-selected={viewMode === 'creative'} className="atelier-view-tab" data-active={viewMode === 'creative'} onClick={() => setViewMode('creative')}><GitBranch size={11} />创意脉络</button>
          <button type="button" role="tab" aria-selected={viewMode === 'production'} className="atelier-view-tab" data-active={viewMode === 'production'} onClick={() => setViewMode('production')}><Workflow size={11} />制作流程</button>
          <button type="button" role="tab" aria-selected={viewMode === 'storyboard'} className="atelier-view-tab" data-active={viewMode === 'storyboard'} onClick={() => setViewMode('storyboard')}><Clapperboard size={11} />分镜 / 时间线</button>
        </div>
        <div className="atelier-toolbar-tail">
          {onExitCanvas ? <button type="button" className="btn h-7 atelier-exit" title="返回创作阶段" aria-label="返回创作阶段" onClick={onExitCanvas}><ChevronLeft size={11} /><span className="atelier-exit-label">返回创作</span></button> : null}
          {viewMode === 'creative' ? <div className="atelier-create-wrap">
            <button ref={createPaletteTriggerRef} type="button" className="btn atelier-create-button h-7" aria-haspopup="dialog" aria-expanded={createPaletteOpen} aria-label="创建画布节点" onClick={() => {
              if (!createPaletteOpen && effectiveScope !== 'all') showAllNodes();
              setCreatePaletteOpen((value) => !value);
            }}><Plus size={11} />创建</button>
            {createPaletteOpen ? <CanvasCreatePalette items={createPaletteItems} onSelect={createCanvasPaletteItemAtCenter} onDragStart={startCanvasCreateDrag} onPointerDrop={createCanvasPaletteItemAtClient} onClose={() => setCreatePaletteOpen(false)} returnFocusRef={createPaletteTriggerRef} /> : null}
          {viewMode === 'creative' ? <button type="button" className="btn h-7 atelier-toolbar-secondary" data-testid="canvas-external-library-open" disabled={!projectId || !workspaceRoot} title={!projectId ? '先生成视频项目，再从媒体资源库添加素材' : '从媒体资源库添加素材'} onClick={() => { if (!projectId || !workspaceRoot) return; if (effectiveScope !== 'all') showAllNodes(); setExternalLibraryOpen(true); }}><Library size={11} /><span>媒体库</span></button> : null}
          {externalLibraryOpen && projectId && workspaceRoot ? <ExternalMediaLibraryPicker workspace={workspaceRoot} projectId={projectId} onClose={() => setExternalLibraryOpen(false)} onImported={(artifact) => { insertCanvasDropItemAtCenter({source: 'asset', id: String(artifact.artifact_id), title: String(artifact.title || artifact.artifact_id), mediaType: String(artifact.kind || 'application/octet-stream'), artifactId: String(artifact.artifact_id), path: String(artifact.path || ''), sizeBytes: Number(artifact.size || 0)}); setDropFeedback({tone: 'ok', text: `已从媒体资源库添加「${artifact.title || artifact.artifact_id}」`}); }} /> : null}
          </div> : null}


          {viewMode === 'creative' && effectiveScope === 'all' && experienceMode === 'professional' ? <details className="atelier-toolbar-secondary relative" data-testid="canvas-contributions-menu">
            <summary className="btn h-7 cursor-pointer list-none" title="由应用层插件提供的可执行画布节点"><Sparkles size={10} />扩展节点{canvasContributions.nodes.length ? <span className="badge ml-1">{canvasContributions.nodes.length}</span> : null}</summary>
            <div className="absolute right-0 z-30 mt-1 grid w-80 gap-1 rounded-lg border p-2 shadow-xl">
              <div className="flex items-center justify-between gap-2 px-1 py-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>
                <strong style={{color: 'var(--fg)'}}>应用层扩展</strong>
                <span>{contributionLoading ? '读取中' : `${canvasContributions.nodes.length} 项`}</span>
              </div>
              {contributionLoading ? <div className="flex items-center gap-2 rounded px-2 py-3 text-[10px]" style={{color: 'var(--fg-dim)'}} role="status"><LoaderCircle size={11} className="animate-spin" />正在读取扩展节点…</div> : canvasContributions.state === 'error' ? <div className="rounded border px-2 py-2 text-[10px]" style={{borderColor: 'var(--warn)', color: 'var(--warn)'}} role="alert">{canvasContributions.error || '扩展节点读取失败'}</div> : canvasContributions.nodes.length ? canvasContributions.nodes.map((node) => <button
                key={node.id}
                type="button"
                className="btn h-auto justify-start gap-2 py-2 text-left"
                data-testid="canvas-contribution-item"
                data-canvas-contribution-id={node.id}
                disabled={busy}
                title={`${node.description} · ${node.pluginName} · ${node.capabilityId || node.kind}`}
                onClick={() => addContributedCanvasNodeAtCenter(node)}
              >
                <span className="grid min-w-0 flex-1 justify-items-start">
                  <strong className="text-[11px] font-medium">{node.label}</strong>
                  <small className="truncate text-[9px]" style={{color: 'var(--fg-dim)'}}>{node.pluginName} · {node.capabilityId || node.kind}</small>
                </span>
                <Plus size={10} />
              </button>) : <div className="rounded border px-2 py-3 text-[10px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>没有可用的应用层扩展节点。</div>}
              {canvasContributions.issues.length ? <div className="rounded px-2 py-1 text-[9px]" style={{color: 'var(--warn)'}} title={canvasContributions.issues.map((issue) => issue.message).join('\n')} role="status">{canvasContributions.issues.length} 项贡献未通过校验，已跳过。</div> : null}
              {!contributionLoading && (canvasContributions.state === 'error' || canvasContributions.issues.length) ? <button type="button" className="btn h-7 justify-center" onClick={() => setContributionReloadToken((value) => value + 1)}><RefreshCw size={9} />重新读取</button> : null}
              <div className="px-1 pt-1 text-[9px]" style={{color: 'var(--fg-dim)'}}>执行仍通过统一能力通道，画布只保存节点与能力引用。</div>
            </div>
          </details> : null}
          {viewMode === 'creative' && effectiveScope === 'all' && experienceMode === 'professional' ? <details className="atelier-toolbar-secondary atelier-drop-source relative" open={dropPaletteOpen} onToggle={(event) => setDropPaletteOpen(event.currentTarget.open)}>
            <summary className="btn h-7 cursor-pointer list-none"><LayoutGrid size={10} />拖入素材</summary>
            <div className="atelier-drop-source-panel">
              <div className="atelier-drop-source-help">拖到画布落点创建产物节点；拖到镜头、资产锚点或来源节点可建立可撤销绑定。</div>
              {draggableAssets.length ? <div className="atelier-drop-source-list">{draggableAssets.map((item) => <button
                key={`${item.source}:${item.id}`}
                type="button"
                draggable
                className="atelier-drop-source-item"
                data-drag-source="asset"
                title={`${item.title} · 拖入画布，或点击插入到视图中心`}
                onDragStart={(event) => startCanvasDrag(event, item)}
                onClick={() => insertCanvasDropItemAtCenter(item)}
              >
                <span className="atelier-drop-source-item-title">{item.title}</span>
                <span className="atelier-drop-source-item-meta">{item.mediaType || '素材引用'}</span>
              </button>)}</div> : <div className="atelier-drop-source-empty">素材库暂无可拖入条目。仍可从桌面拖入媒体文件，或拖动上方故事段落。</div>}
            </div>
          </details> : null}
          {viewMode === 'creative' && effectiveScope === 'all' && experienceMode === 'professional' ? <details className="atelier-toolbar-secondary relative atelier-layout-menu" onClick={(event) => { if ((event.target as HTMLElement).closest('button')) event.currentTarget.open = false; }}>
            <summary className="btn h-7 cursor-pointer list-none"><LayoutGrid size={10} />排列</summary>
            <div className="atelier-layout-panel">
              <div className="atelier-layout-label">对齐</div>
              <div className="atelier-layout-grid">
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 2} onClick={() => alignSelection('left')}>左对齐</button>
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 2} onClick={() => alignSelection('center')}>水平居中</button>
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 2} onClick={() => alignSelection('right')}>右对齐</button>
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 2} onClick={() => alignSelection('top')}>顶部对齐</button>
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 2} onClick={() => alignSelection('middle')}>垂直居中</button>
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 2} onClick={() => alignSelection('bottom')}>底部对齐</button>
              </div>
              <div className="atelier-layout-label">分布</div>
              <div className="atelier-layout-grid">
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 3} onClick={() => distributeSelection('horizontal')}>水平等距</button>
                <button type="button" className="btn justify-start" disabled={movableSelectedNodes.length < 3} onClick={() => distributeSelection('vertical')}>垂直等距</button>
              </div>
              <div className="atelier-layout-label">整理</div>
              <div className="atelier-layout-grid">
                <button type="button" className="btn justify-start" disabled={!movableSelectedNodes.length} onClick={() => addFrame('frame')}><Frame size={10} />画框</button>
                <button type="button" className="btn justify-start" disabled={!movableSelectedNodes.length} onClick={() => addFrame('folder')}><LayoutGrid size={10} />文件夹</button>
                <button type="button" className="btn justify-start atelier-layout-wide" onClick={() => autoLayoutCanvasNodes(movableSelectedNodes.length >= 2)}><Grid3X3 size={10} />{movableSelectedNodes.length >= 2 ? '自动整理所选' : '自动整理画布'}</button>
              </div>
            </div>
          </details> : null}
          {viewMode === 'creative' && effectiveScope === 'all' ? <div className="atelier-toolbar-secondary relative">
            <button type="button" className="btn h-7" data-active={agentPlanOpen} aria-haspopup="dialog" aria-expanded={agentPlanOpen} disabled={!selectedNodes.length || dirty || !onCreateAgentPlan} title={dirty ? '先保存画布布局，再生成 Agent 动作计划' : !selectedNodes.length ? '先选择画布节点' : '根据当前选择生成可审批、可撤销的 Agent 动作计划'} onClick={() => agentPlanOpen ? setAgentPlanOpen(false) : openAgentPlan()}><Sparkles size={10} />Agent 计划</button>
            {agentPlanOpen ? <div className="atelier-agent-plan-panel" role="dialog" aria-label="Agent 动作计划预览">
              <div className="atelier-agent-plan-head"><div><strong>Agent 动作计划</strong><span>基于当前选择，不直接写入画布</span></div><button type="button" className="icon-btn h-6 w-6" title="关闭" aria-label="关闭 Agent 动作计划" onClick={() => setAgentPlanOpen(false)}><X size={10} /></button></div>
              <div className="atelier-agent-plan-selection"><span>{selectedNodes.length} 个节点</span><strong>{selectedNodes.slice(0, 3).map((node) => asText(asRecord(node.metadata).title) || asText(node.ref_id)).join(' · ')}</strong></div>
              <div className="atelier-agent-plan-modes" role="group" aria-label="计划类型">
                <button type="button" className="btn justify-center" data-active={agentPlanMode === 'arrange'} disabled={movableSelectedNodes.length < 2} onClick={() => setAgentPlanMode('arrange')}>整理所选</button>
                <button type="button" className="btn justify-center" data-active={agentPlanMode === 'downstream'} onClick={() => setAgentPlanMode('downstream')}>生成下游</button>
              </div>
              {agentPlanPreview.error ? <div className="atelier-agent-plan-error" role="alert">{agentPlanPreview.error}</div> : agentPlanPreview.draft ? <>
                <div className="atelier-agent-plan-facts">
                  <div><small>节点</small><strong>{agentPlanPreview.draft.impact.nodesCreated ? `新增 ${agentPlanPreview.draft.impact.nodesCreated}` : `调整 ${agentPlanPreview.draft.impact.nodesUpdated}`}</strong></div>
                  <div><small>连线</small><strong>{agentPlanPreview.draft.impact.edgesCreated}</strong></div>
                  <div><small>能力调用</small><strong>{agentPlanPreview.draft.impact.capabilities}</strong></div>
                  <div><small>预估费用</small><strong>{agentPlanPreview.draft.impact.estimatedCost.toFixed(2)} {agentPlanPreview.draft.impact.currency}</strong></div>
                </div>
                <div className="atelier-agent-plan-copy"><strong>{agentPlanPreview.draft.intent}</strong><p>{agentPlanPreview.draft.cost_basis}</p>{agentPlanPreview.draft.risk_notes.map((note) => <span key={note}>{note}</span>)}</div>
                <div className="atelier-agent-plan-conditions">前置条件：{agentPlanPreview.draft.preconditions.join(' · ')}</div>
              </> : null}
              {agentPlanError ? <div className="atelier-agent-plan-error" role="alert">{agentPlanError}</div> : null}
              <div className="atelier-agent-plan-actions"><span>提交后仍需逐项核对并确认</span><button type="button" className="btn btn-primary h-7" disabled={!agentPlanPreview.draft || agentPlanBusy} onClick={() => void submitAgentPlan()}>{agentPlanBusy ? <LoaderCircle size={10} className="animate-spin" /> : <Sparkles size={10} />}{agentPlanBusy ? '生成中' : '生成待确认提案'}</button></div>
            </div> : null}
          </div> : null}
          {viewMode === 'creative' ? <>
          <details className="relative atelier-more" onClick={(event) => { if ((event.target as HTMLElement).closest('button')) event.currentTarget.open = false; }}>
            <summary className="btn h-7 cursor-pointer list-none"><MoreHorizontal size={11} />工具</summary>
            <div className="atelier-tools-panel" role="group" aria-label="画布工具">
              <div className="atelier-tools-label">创作起点</div>
              <div className="atelier-starter-grid">
                <button type="button" className="atelier-starter-option" data-active={viewMode === 'creative' && effectiveScope === 'story'} aria-pressed={viewMode === 'creative' && effectiveScope === 'story'} onClick={() => applyCanvasStarter('story')}><GitBranch size={11} /><span><strong>梳理故事</strong><small>按脚本节拍查看主线</small></span></button>
                <button type="button" className="atelier-starter-option" data-active={viewMode === 'creative' && effectiveScope === 'all'} aria-pressed={viewMode === 'creative' && effectiveScope === 'all'} onClick={() => applyCanvasStarter('production')}><LayoutGrid size={11} /><span><strong>编排镜头</strong><small>在全局画布建立关系</small></span></button>
                <button type="button" className="atelier-starter-option" onClick={() => applyCanvasStarter('delivery')}><Workflow size={11} /><span><strong>检查交付</strong><small>查看制作链与运行状态</small></span></button>
              </div>
              <div className="atelier-tools-separator" />
              <button type="button" className="btn justify-start" onClick={() => setViewport({x: 0, y: 0, zoom: 1})}><RotateCcw size={10} />复位视图</button>
              {effectiveScope === 'all' ? <button type="button" className="btn justify-start" title="撤销 Ctrl+Z" disabled={!canUndo} onClick={undo}><Undo2 size={10} />撤销</button> : null}
              {effectiveScope === 'all' ? <button type="button" className="btn justify-start" title="重做 Ctrl+Shift+Z" disabled={!canRedo} onClick={redo}><Redo2 size={10} />重做</button> : null}
              {effectiveScope === 'all' ? <button type="button" className="btn justify-start" data-active={directoryOpen} onClick={() => setDirectoryOpen((value) => !value)}><Search size={10} />查找内容</button> : null}
              <button type="button" className="btn justify-start" title={effectiveScope === 'story' ? '适应当前故事段落' : '适应全部内容'} onClick={effectiveScope === 'story' ? fitContent : fitGlobalContent}><Scan size={10} />适应视图</button>
              <button type="button" className="btn justify-start" data-active={snapEnabled} aria-pressed={snapEnabled} onClick={() => chooseSnapEnabled(!snapEnabled)}><Grid3X3 size={10} />{snapEnabled ? '吸附：开' : '吸附：关'}</button>
              {experienceMode === 'professional' ? <button type="button" className="btn justify-start" data-active={connectMode} onClick={() => { setConnectMode((value) => !value); setConnectFrom(''); }}><Link2 size={10} />{connectMode ? '退出连线' : '连接内容'}</button> : null}
              <button type="button" className="btn justify-start" onClick={addNote}><StickyNote size={10} />添加备注</button>
              <button type="button" className="btn justify-start" onClick={() => addFrame('frame')}><Frame size={10} />{selectedNodes.length ? '整理为画框' : '新建画框'}</button>
            </div>
          </details>
          <button ref={inspectorToggleRef} type="button" className="icon-btn h-7 w-7" data-active={inspectorOpen} style={{borderColor: inspectorOpen ? 'var(--accent-line)' : 'transparent'}} title={inspectorOpen ? '收起节点详情' : '展开节点详情'} aria-label={inspectorOpen ? '收起节点详情' : '展开节点详情'} onClick={() => inspectorOpen ? closeInspector() : setInspectorOpen(true)}><PanelRight size={11} /></button>
          </> : null}
          {onSave && dirty ? <button type="button" className="btn atelier-save" data-dirty="true" disabled={busy} onClick={onSave}><Save size={11} />保存布局</button> : null}
          <button type="button" className="icon-btn h-7 w-7" title={expanded ? '退出全屏画布' : '全屏画布'} aria-label={expanded ? '退出全屏画布' : '进入全屏画布'} onClick={() => toggleExpanded(!expanded)}>{expanded ? <Minimize2 size={11} /> : <Maximize2 size={11} />}</button>
        </div>
      </div>

      {viewMode === 'creative' && storyBeats.length ? <nav className="atelier-story-nav" aria-label="故事段落" onWheel={(event) => { const list = event.currentTarget.querySelector('.atelier-story-nav-list') as HTMLElement | null; if (!list || Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return; list.scrollLeft += event.deltaY; event.preventDefault(); }}>
        <span className="atelier-story-nav-label">故事段落</span>
        <div className="atelier-story-nav-list">
          {storyBeatTiming.items.map(({node: beat, index, nodeID, beatID, duration, start, shotCount}) => {
            const label = asText(objects[`script_beat:${asText(beat.ref_id)}`]?.label) || `第 ${index + 1} 拍`;
            const startLabel = start === null ? '位置待定' : `${storyClock(start)} 起`;
            const durationLabel = duration === null ? '时长未定' : storyDuration(duration);
            const shotLabel = shotCount ? `${shotCount} 个镜头` : '暂无镜头';
            const productionStatus = storyBeatProductionStatus(asArray(creativeSnapshot?.storyboard?.shots).filter((shot) => asText(shot?.beat_id) === beatID));
            const accessibleSummary = `第 ${index + 1} 拍：${label}，${startLabel}，${durationLabel}，${shotLabel}`;
            const durationRatio = duration === null || storyBeatTiming.maxDuration <= 0 ? 0 : Math.max(8, duration / storyBeatTiming.maxDuration * 100);
            return <button key={nodeID} type="button" draggable className="atelier-story-step" data-beat-id={beatID} data-drag-source="chapter" data-active={effectiveScope === 'story' && asText(activeBeat?.id) === nodeID} aria-pressed={effectiveScope === 'story' && asText(activeBeat?.id) === nodeID} aria-label={accessibleSummary} title={`${accessibleSummary}；可拖入全局画布`} onDragStart={(event) => startCanvasDrag(event, canvasDropItemFromChapter({id: beatID, title: label, subtitle: accessibleSummary, chapterType: 'script_beat'}))} onClick={() => showStoryBeat(beat)}>
              <span className="atelier-story-step-main">
                <span className="atelier-story-step-index">{String(index + 1).padStart(2, '0')}</span>
                <span className="atelier-story-step-label">{label}</span>
              </span>
              <span className="atelier-story-step-meta">
                <span>{startLabel}</span>
                <span>{durationLabel}</span>
                <span>{shotLabel}</span>
              </span>
              <span className="atelier-story-step-production" data-tone={productionStatus.tone}>{productionStatus.label}{productionStatus.shotCount ? ` · ${productionStatus.readyCount}/${productionStatus.shotCount}` : ''}</span>
              <span className="atelier-story-step-pace" aria-hidden="true"><span style={{width: `${durationRatio}%`}} /></span>
            </button>;
          })}
        </div>
        <span className="atelier-story-nav-count" title={`${storyBeatTiming.totalBeatCount} 拍 · ${storyBeatTiming.totalLabel}`}>
          {storyBeatTiming.totalBeatCount} 拍 · {storyBeatTiming.totalLabel}
          {storyBeatTiming.missingDurationCount ? <small>{storyBeatTiming.missingDurationCount} 拍待定</small> : null}
        </span>
      </nav> : null}

      {viewMode === 'production' ? <InstalledWorkflowView binding={workflowBinding} busy={busy} layoutDirty={dirty} workspaceRoot={workspaceRoot} creativeSnapshot={creativeSnapshot} selectedNodeIDs={selectedNodeIDs} onBind={onBindWorkflow} onCreativeChange={onCreativeChange} onWorkflowInstanceResult={onExecutionResult} /> : null}

      {viewMode === 'storyboard' ? <AtelierStoryboardTimelineView
        creativeSnapshot={creativeSnapshot}
        workspaceRoot={workspaceRoot}
        selectedBeatId={effectiveScope === 'story' ? asText(activeBeat?.ref_id) : ''}
        busy={busy}
        layoutDirty={dirty}
        onOpenShot={onOpenShot}
        onOpenScript={onOpenScript}
        onOpenTimeline={onOpenTimeline}
        onAssembleTimeline={onAssembleTimeline}
        onCreativeChange={onCreativeChange}
        selectedObject={focusObject}
        onSelectObject={onSelectObject}
      /> : null}

      {viewMode === 'creative' ? <>
      <div className="atelier-statusbar">
        {dirty ? <><span className="atelier-state-dot" data-dirty="true" /><span>布局有未保存修改</span><span className="atelier-status-divider" /></> : null}
        {effectiveScope === 'story' ? <>
          <span>段落 <b>{activeBeatIndex + 1}/{storyBeats.length}</b></span>
          <span>可见内容 <b>{visibleNodes.length}/{nodes.length}</b></span>
        </> : <span>全部内容 <b>{nodes.length}</b></span>}
        <span>连线 <b>{visibleEdges.length}{effectiveScope === 'story' ? `/${edges.length}` : ''}</b></span>
        <span>画框 <b>{frameCount}</b></span>
        <span>已选 <b>{selectedNodes.length}</b></span>
        <span className="atelier-execution-summary" data-tone={attentionExecutionCount ? 'warning' : activeExecutionCount ? 'info' : 'quiet'} title={activeExecutionCount ? `${activeExecutionCount} 个任务正在运行` : attentionExecutionCount ? `${attentionExecutionCount} 个任务需要处理` : '当前没有运行中的画布任务'} aria-label={`画布任务：${activeExecutionCount ? `${activeExecutionCount} 个运行中` : '无运行任务'}${attentionExecutionCount ? `，${attentionExecutionCount} 个待处理` : ''}`}>
          <Activity size={9} />{activeExecutionCount ? `任务 ${activeExecutionCount}` : '无运行任务'}{attentionExecutionCount ? ` · 待处理 ${attentionExecutionCount}` : ''}
        </span>
        {effectiveScope === 'all' ? <span className="atelier-shortcuts"><Copy size={10} className="inline" /> Ctrl+C / Ctrl+V · Ctrl+A 全选 · Delete 删除</span> : null}
      </div>

      {executionNotice || executionError ? <div className="atelier-execution-feedback" data-tone={executionError ? 'error' : 'success'} role={executionError ? 'alert' : 'status'}>
        {executionError ? <AlertCircle size={11} /> : <Check size={11} />}
        <span>{executionError || executionNotice}</span>
        <button type="button" aria-label="关闭执行提示" onClick={() => { setExecutionError(''); setExecutionNotice(''); }}><X size={10} /></button>
      </div> : null}

      {visibleExecutionEntries.length ? <section className="atelier-execution-queue" aria-label="画布任务">
        <header className="atelier-execution-head">
          <div><strong>画布任务</strong><span>{activeExecutionCount} 运行 · {attentionExecutionCount} 待处理</span></div>
          <p>{dirty ? '画布有未保存修改，自动刷新已暂停；保存后可继续同步任务状态。' : '状态由画布执行台账与 Agent 通用任务共同维护；产物通过输出绑定回投到节点。'}</p>
        </header>
        <div className="atelier-execution-list">{visibleExecutionEntries.map((entry) => {
          const copy = canvasExecutionStatusCopy(entry.status);
          const actions = canvasExecutionActions(entry);
          const busyEntry = executionBusyNodeID === entry.nodeId;
          const node = nodeByID.get(entry.nodeId);
          return <article key={`${entry.planId}:${entry.effectKey}:${entry.nodeId}`} className="atelier-execution-item" data-status={entry.status} data-tone={copy.tone} data-busy={busyEntry}>
            <button type="button" className="atelier-execution-focus" disabled={!node} onClick={() => node && focusGlobalNodes([node])} title={node ? '在画布中定位该任务节点' : '节点已不在当前画布'}>
              <span className="atelier-execution-dot" aria-hidden="true" />
              <span className="atelier-execution-copy"><strong>{entry.title}</strong><small>{entry.capabilityId || '画布执行'} · {copy.label}{entry.progress > 0 ? ` · ${Math.round(entry.progress)}%` : ''}</small></span>
            </button>
            {isCanvasExecutionActive(entry) ? <span className="atelier-execution-track" aria-hidden="true"><i style={{width: `${Math.max(4, entry.progress)}%`}} /></span> : null}
            {entry.error ? <div className="atelier-execution-error">{entry.error}</div> : null}
            <div className="atelier-execution-actions">
              {actions.refresh ? <button type="button" className="btn h-6" disabled={busyEntry || dirty} onClick={() => void refreshCanvasExecution(entry)} title={dirty ? '先保存画布布局' : '查询 Agent 任务的最新状态'}>{busyEntry ? <LoaderCircle size={9} className="animate-spin" /> : <RefreshCw size={9} />}刷新</button> : null}
              {actions.retry ? <button type="button" className="btn h-6" disabled={busyEntry || dirty} onClick={() => void retryCanvasExecution(entry)} title={entry.approvalRequired || entry.cost > 0 ? '重试前会要求确认费用或审批条件' : '创建新的执行记录重试'}><RotateCcw size={9} />重试</button> : null}
              {actions.cancel ? <button type="button" className="btn h-6" disabled={busyEntry || dirty} onClick={() => void cancelCanvasExecution(entry)} title={entry.runId && !entry.taskId ? '先取消 Workflow Run，再同步画布状态' : '取消关联媒体任务'}><X size={9} />取消</button> : null}
              {busyEntry ? <span className="atelier-execution-busy"><LoaderCircle size={9} className="animate-spin" />处理中</span> : null}
            </div>
          </article>;
        })}</div>
      </section> : null}

      {pendingProposals.length ? <section className="atelier-proposal-queue" aria-label="待确认画布提案">
        <header className="atelier-proposal-queue-header">
          <div><strong>待确认建议</strong><span>{pendingProposals.length}</span><p>核对调整内容、稿件版本和来源后再确认。</p></div>
        </header>
        <div className="atelier-proposal-list">{pendingProposals.map((proposal) => {
          const source = asRecord(proposal.source);
          const diff = asRecord(proposal.diff_preview);
          const summaries = asArray(diff.change_summaries).map(asText).filter(Boolean);
          const preconditions = asArray(proposal.preconditions);
          const riskFlags = asArray(proposal.risk_flags).map(asText);
          const stale = asText(proposal.review_state) === 'stale';
          const sourceDigest = asText(source.package_digest).trim();
          const sourceDigestShort = sourceDigest ? `包指纹 ${sourceDigest.replace(/^sha256:/u, '').slice(0, 12)}` : '';
          const sourceDetails = [source.model, source.run_id ? `运行 ${source.run_id}` : '', source.workflow_id ? `工作流 ${source.workflow_id}@${source.workflow_version || '?'}` : '', sourceDigestShort].filter(Boolean);
          const sourceTooltip = [...sourceDetails, sourceDigest ? `完整包指纹 ${sourceDigest}` : ''].filter(Boolean).join(' · ');
          const proposalCopy = atelierProposalIntentCopy(proposal);
          const impactCount = summaries.length || Object.values(asRecord(diff.action_counts)).reduce((sum: number, count) => sum + (Number(count) || 0), 0);
          return <article key={asText(proposal.proposal_id)} className="atelier-proposal-item">
            <div className="atelier-proposal-title-row"><div><h3>{proposalCopy.title}</h3><span>基于创作稿第 {asText(proposal.creative_revision) || '—'} 版</span></div></div>
            <div className="atelier-proposal-facts">
              <div><small>来源</small><strong>{asText(source.label) || 'HiMind Agent'}</strong>{sourceDetails.length ? <span title={sourceTooltip}>{sourceDetails.join(' · ')}</span> : <span>未提供模型或运行记录</span>}</div>
              <div><small>预估费用</small><strong>{proposalCostLabel(proposal)}</strong><span>{asText(proposal.cost_basis) || (proposal.cost_estimate == null ? '未提供估算依据' : '估算依据未说明')}</span></div>
              <div><small>{proposalCopy.impactLabel}</small><strong>{proposalCopy.isResource ? proposalCopy.impactValue : `${impactCount} 项调整`}</strong><span>{proposalCopy.isResource ? proposalCopy.impactDetail : '不改写剧本、镜头或素材'}</span></div>
            </div>
            <div className="atelier-proposal-section"><strong>变更内容</strong>
              {summaries.length ? <ol>{summaries.slice(0, 6).map((summary, index) => <li key={`${index}-${summary}`}>{summary}</li>)}</ol> : <p>{proposalCopy.impactEmpty}</p>}
              {summaries.length > 6 ? <span className="atelier-proposal-muted">另有 {summaries.length - 6} 项调整</span> : null}
            </div>
            <div className="atelier-proposal-section"><strong>风险与条件</strong>
              <div className="atelier-proposal-tags">{riskFlags.length ? riskFlags.map((risk) => <span key={risk} data-tone="warn">{proposalRiskLabels[risk] || risk}</span>) : <span data-tone="quiet">未识别到额外风险</span>}</div>
              {asArray(proposal.risk_details).map((detail, index) => <p key={`risk-${index}`}>{asText(detail)}</p>)}
              {asArray(proposal.agent_risk_notes).map((note, index) => <p key={`agent-risk-${index}`}>Agent 提示：{asText(note)}</p>)}
              {preconditions.length ? <ul>{preconditions.map((condition, index) => <li key={`${index}-${asText(condition)}`}>{proposalPreconditionLabel(condition)}</li>)}</ul> : <p>没有额外前置条件</p>}
            </div>
            {stale ? <div className="atelier-proposal-stale" role="status"><AlertCircle size={13} />{asText(proposal.review_message) || '画布已变化，请重新生成提案'}</div> : null}
            <div className="atelier-proposal-actions">
              <code title={asText(proposal.proposal_id)}>{asText(proposal.proposal_id)}</code>
              <div><button type="button" className="btn h-7" disabled={busy} onClick={() => onRejectProposal(proposal)}>拒绝</button><button type="button" className="btn btn-primary h-7" disabled={busy || stale} title={stale ? '画布已变化，不能应用旧提案' : summaries.length ? proposalCopy.confirmTitle : proposalCopy.inlineSummary} onClick={() => onConfirmProposal(proposal)}>{proposalCopy.confirmLabel}</button></div>
            </div>
          </article>;
        })}</div>
      </section> : null}

      {latestUndoable && latestAppliedCopy && onUndoProposal ? <section className="atelier-proposal-queue atelier-proposal-history" aria-label="最近应用的 Agent 提案">
        <header className="atelier-proposal-queue-header">
          <div><strong>最近应用</strong><span>1</span><p>应用后创作稿未继续变化时，可以恢复到应用前状态。</p></div>
        </header>
        <article className="atelier-proposal-item">
          <div className="atelier-proposal-title-row"><div><h3>{latestAppliedCopy.title}</h3><span>已应用 · 第 {asText(latestUndoable.applied_revision) || '—'} 版</span></div></div>
          <div className="atelier-proposal-section"><strong>影响范围</strong><p>{latestAppliedCopy.isResource ? latestAppliedCopy.impactEmpty : '恢复应用前的画布布局；不会改写剧本、镜头或素材。'}</p></div>
          <div className="atelier-proposal-actions">
            <code title={asText(latestUndoable.proposal_id)}>{asText(latestUndoable.proposal_id)}</code>
            <button type="button" className="btn h-7" disabled={busy} title="仅在应用后创作稿未继续变化时可撤销" onClick={() => onUndoProposal(latestUndoable)}>撤销应用</button>
          </div>
        </article>
      </section> : null}

      <div
        ref={stageRef}
        className="atelier-stage relative overflow-hidden rounded-xl border"
        data-canvas-stage="true"
        data-drop-active={dropActive}
        role="region"
        aria-label="创作画布工作区"
        aria-describedby="atelier-canvas-hint"
        aria-keyshortcuts="Shift+F10 Alt+M ArrowUp ArrowDown ArrowLeft ArrowRight Shift+ArrowUp Shift+ArrowDown Shift+ArrowLeft Shift+ArrowRight Alt+ArrowUp Alt+ArrowDown Alt+ArrowLeft Alt+ArrowRight"
        tabIndex={0}
        onKeyDown={(event) => {
          if (event.target !== event.currentTarget) return;
          if (!['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key)) return;
          event.preventDefault();
          if (!selectedNodes.length) {
            const first = visibleNodes[0];
            if (first) {
              setSelectedNodeIDs([asText(first.id)]);
              setSelectedEdgeID('');
              setInspectorOpen(true);
            }
            return;
          }
          const step = event.shiftKey ? SNAP_SIZE : 1;
          if (event.altKey) {
            resizeSelectedNodes(event.key === 'ArrowRight' ? step : event.key === 'ArrowLeft' ? -step : 0, event.key === 'ArrowDown' ? step : event.key === 'ArrowUp' ? -step : 0);
          } else {
            nudgeSelectedNodes(event.key === 'ArrowRight' ? step : event.key === 'ArrowLeft' ? -step : 0, event.key === 'ArrowDown' ? step : event.key === 'ArrowUp' ? -step : 0);
          }
        }}
        style={{height: expanded ? undefined : 'auto', minHeight: expanded ? 0 : 320, flex: '1 1 0', flexShrink: 1, cursor: marquee ? 'crosshair' : interactionRef.current?.kind === 'pan' ? 'grabbing' : 'grab', touchAction: 'none'}}
        onDragEnter={handleCanvasDragEnter}
        onDragOver={handleCanvasDragOver}
        onDragLeave={handleCanvasDragLeave}
        onDrop={handleCanvasDrop}
        onPointerDown={startStageInteraction}
        onPointerMove={moveInteraction}
        onPointerUp={endInteraction}
        onPointerCancel={endInteraction}
        onContextMenu={openContextMenuAt}
        onDoubleClick={(event) => {
          if (effectiveScope !== 'all') return;
          if ((event.target as HTMLElement).closest('[data-canvas-node]')) return;
          const rect = event.currentTarget.getBoundingClientRect();
          const point = viewportWorldPoint(event.clientX - rect.left, event.clientY - rect.top);
          addNoteAt(point.x, point.y);
        }}
        onWheel={(event) => {
          event.preventDefault();
          const rect = event.currentTarget.getBoundingClientRect();
          setZoom(zoom * (event.deltaY > 0 ? .9 : 1.1), event.clientX - rect.left, event.clientY - rect.top);
        }}
      >
        {dropFeedback ? <div className="atelier-drop-feedback" data-tone={dropFeedback.tone} role={dropFeedback.tone === 'error' ? 'alert' : 'status'}><AlertCircle size={11} /><span>{dropFeedback.text}</span><button type="button" aria-label="关闭拖放提示" onClick={() => setDropFeedback(null)}><X size={10} /></button></div> : null}
        {dropActive ? <div className="atelier-drop-overlay" data-target={dropTargetID ? 'node' : 'canvas'} aria-hidden="true"><LayoutGrid size={16} /><strong>{dropTargetID ? '松开以绑定到当前节点' : '松开以在落点创建节点'}</strong><span>文件、素材引用与故事段落走同一 Canvas V2 命令</span></div> : null}
        <div className="atelier-grid absolute inset-0" style={atelierCanvasGridStyle(zoom, offsetX, offsetY, zoomMode)} />
        <div className="atelier-world absolute left-0 top-0 origin-top-left" style={{transform: `translate(${offsetX}px, ${offsetY}px) scale(${zoom})`}}>
          {effectiveScope === 'all' && overviewMode ? storyOverview.groups.map((group) => <section key={`overview-group-${group.beatID}`} className="atelier-overview-group" data-index={group.index + 1} data-state={group.state || ''} aria-label={`第 ${group.index + 1} 拍：${group.title}，${group.count} 项内容`} style={{left: group.x, top: group.y, width: group.width, height: group.height} as CSSProperties}><span className="atelier-overview-group-label"><b>{String(group.index + 1).padStart(2, '0')}</b>{group.title}<small>{group.count} 项内容</small></span></section>) : null}
          <svg width="1" height="1" className="pointer-events-none absolute left-0 top-0 overflow-visible">
            {visibleEdges.map((edge) => {
              const source = nodeByID.get(asText(edge.source_node_id));
              const target = nodeByID.get(asText(edge.target_node_id));
              if (!source || !target) return null;
              const a = rectInScope(source);
              const b = rectInScope(target);
              const dx = (b.x + b.width / 2) - (a.x + a.width / 2);
              const dy = (b.y + b.height / 2) - (a.y + a.height / 2);
              if (Math.abs(dy) > Math.abs(dx)) {
                const down = dy >= 0;
                const x1 = a.x + a.width / 2;
                const y1 = down ? a.y + a.height : a.y;
                const x2 = b.x + b.width / 2;
                const y2 = down ? b.y : b.y + b.height;
                const control = Math.max(52, Math.abs(y2 - y1) * .42) * (down ? 1 : -1);
                return <g key={asText(edge.id)} className="atelier-edge" data-canvas-edge-id={asText(edge.id)} data-relation={asText(edge.relation)} data-focused={relationFocus.active ? relationFocus.edgeIDs.has(asText(edge.id)) : undefined}><path className="atelier-edge-hit" d={`M ${x1} ${y1} C ${x1} ${y1 + control}, ${x2} ${y2 - control}, ${x2} ${y2}`} /><path className="atelier-edge-path" d={`M ${x1} ${y1} C ${x1} ${y1 + control}, ${x2} ${y2 - control}, ${x2} ${y2}`} /><circle className="atelier-edge-port" cx={x2} cy={y2} r="3.5" /></g>;
              }
              const right = dx >= 0;
              const x1 = right ? a.x + a.width : a.x;
              const y1 = a.y + a.height / 2;
              const x2 = right ? b.x : b.x + b.width;
              const y2 = b.y + b.height / 2;
              const control = Math.max(52, Math.abs(x2 - x1) * .42) * (right ? 1 : -1);
              return <g key={asText(edge.id)} className="atelier-edge" data-canvas-edge-id={asText(edge.id)} data-relation={asText(edge.relation)} data-focused={relationFocus.active ? relationFocus.edgeIDs.has(asText(edge.id)) : undefined}><path className="atelier-edge-hit" d={`M ${x1} ${y1} C ${x1 + control} ${y1}, ${x2 - control} ${y2}, ${x2} ${y2}`} /><path className="atelier-edge-path" d={`M ${x1} ${y1} C ${x1 + control} ${y1}, ${x2 - control} ${y2}, ${x2} ${y2}`} /><circle className="atelier-edge-port" cx={x2} cy={y2} r="3.5" /></g>;
            })}
            {connectionDrag && nodeByID.get(connectionDrag.sourceID) ? (() => {
              const start = connectionDrag.start;
              const target = connectionDrag.targetID ? nodeByID.get(connectionDrag.targetID) : null;
              const targetRect = target ? rectInScope(target) : null;
              const end = targetRect ? {x: targetRect.x, y: targetRect.y + targetRect.height / 2} : connectionDrag.current;
              const control = Math.max(48, Math.abs(end.x - start.x) * .45);
              const path = `M ${start.x} ${start.y} C ${start.x + control} ${start.y}, ${end.x - control} ${end.y}, ${end.x} ${end.y}`;
              return <g className="atelier-connection-preview" data-compatible={connectionDrag.compatible} data-snapped={Boolean(target)}>
                <path className="atelier-connection-preview-hit" d={path} />
                <path className="atelier-connection-preview-path" d={path} />
                <circle cx={end.x} cy={end.y} r="4" />
              </g>;
            })() : null}
          </svg>
          {visibleNodes.map((node) => {
            const id = asText(node.id);
            const type = asText(node.ref_type);
            const style = TYPE_STYLE[type] ?? TYPE_STYLE.note;
            const isLocalNode = isLocalCanvasNode(node);
            const locked = Boolean(asRecord(node.metadata).locked);
            const ref = isLocalNode || objectsState === 'ready' ? objects[`${type}:${asText(node.ref_id)}`] : null;
            const refState = isLocalNode ? 'ready' : objectsState;
            const selected = selectedSet.has(id);
            const sourcePending = id === connectFrom;
            const hasMedia = refState === 'ready' && ['shot', 'candidate', 'asset_anchor', 'source_manifest', 'character'].includes(type) && Boolean(ref?.media);
            const nodeExecution = executionEntryByNodeID.get(id) ?? canvasExecutionEntry(node);
            const nodeExecutionCopy = nodeExecution ? canvasExecutionStatusCopy(nodeExecution.status) : null;
            const artifactRef = asRecord(asRecord(node.__v2).artifact_ref);
            const artifactPath = asText(artifactRef.uri);
            const artifactMime = asText(artifactRef.mime_type);
            const artifactKind = artifactMime.startsWith('video/') || /\.(mp4|webm|mov)$/iu.test(artifactPath) ? 'video'
              : artifactMime.startsWith('audio/') || /\.(mp3|wav|m4a|aac)$/iu.test(artifactPath) ? 'audio'
                : artifactMime.startsWith('image/') || /\.(png|jpe?g|webp|gif)$/iu.test(artifactPath) ? 'image' : '';
            const artifactMedia = artifactPath && artifactKind ? {
              artifact_id: '', preview_path: artifactPath, kind: artifactKind, state: 'ready',
              status_label: '执行产物', version_label: asText(artifactRef.sha256) ? `结果 ${asText(artifactRef.sha256).slice(0, 8)}` : '当前结果',
            } : null;
            const rect = rectInScope(node);
            if (type === 'frame') {
              const frameMetadata = asRecord(node.metadata);
              const frameOrganization = asText(frameMetadata.organization) === 'folder' ? 'folder' : 'frame';
              const frameLabel = frameOrganization === 'folder' ? '文件夹' : '画框';
              const frameTitle = asText(ref?.label) || asText(frameMetadata.title) || frameLabel;
              const frameCopy = asText(ref?.subtitle) || asText(frameMetadata.text);
              const frameCursor = connectMode ? 'crosshair' : overviewMode || mapMode ? 'pointer' : locked ? 'default' : 'move';
              return <div key={id} data-canvas-node="true" data-canvas-node-id={id} data-world-x={nodeRect(node).x} data-world-y={nodeRect(node).y} data-active={selected} data-resizing={resizingNodeID === id} data-locked={locked} data-drop-target={dropTargetID === id} data-connection-target={connectionDrag?.targetID === id ? connectionDrag.compatible : undefined} data-zoom-mode={zoomMode} data-organization={frameOrganization} className="atelier-frame-node absolute" role="button" tabIndex={id === rovingNodeID ? 0 : -1} aria-pressed={selected} aria-label={`${frameLabel}：${frameTitle}`} aria-haspopup="menu" aria-keyshortcuts="Enter Space ArrowUp ArrowDown ArrowLeft ArrowRight Shift+ArrowUp Shift+ArrowDown Shift+ArrowLeft Shift+ArrowRight Alt+ArrowUp Alt+ArrowDown Alt+ArrowLeft Alt+ArrowRight Shift+F10" title={`${frameTitle}${asText(ref?.subtitle) ? ` · ${asText(ref.subtitle)}` : ''}`} style={{left: rect.x, top: rect.y, width: rect.width, minHeight: rect.height, cursor: frameCursor, '--atelier-hit-target': `${24 / zoom}px`, '--atelier-marker-size': `${8 / zoom}px`, '--atelier-marker-border': `${1 / zoom}px`, '--atelier-marker-radius': `${2 / zoom}px`} as CSSProperties} onFocus={() => setKeyboardNodeID(id)} onKeyDown={(event) => handleCanvasNodeKeyDown(event, node)} onPointerDown={(event) => effectiveScope === 'story' ? selectStoryNode(event, node) : startNodeDrag(event, node)} onPointerMove={moveInteraction} onPointerUp={endInteraction} onPointerCancel={endInteraction}>
                <div className="atelier-frame-head"><span className="atelier-frame-icon">{frameOrganization === 'folder' ? <LayoutGrid size={12} /> : <Frame size={12} />}</span><span className="atelier-frame-title">{frameTitle}</span>{locked ? <span className="atelier-node-lock" title="节点已锁定" aria-label="节点已锁定"><Lock size={10} /></span> : null}<span className="atelier-frame-hint">{locked ? '已锁定' : frameOrganization === 'folder' ? '拖动可整体移动文件夹内容' : '拖动可整体移动'}</span></div>
                <div className="atelier-frame-copy">{frameCopy}</div>
                {selected && !locked && effectiveScope === 'all' && !overviewMode && !mapMode ? <CanvasResizeHandles node={node} onStart={startNodeResize} /> : null}
              </div>;
            }
            const metadata = asRecord(node.metadata);
            const nodeTitle = asText(ref?.label) || asText(metadata.title) || (refState === 'loading' ? '正在读取内容…' : refState === 'error' ? '内容读取失败' : ref ? asText(node.ref_id) : '内容已失效');
            const nodeSubtitle = normalizeCanvasTakeCopy(asText(ref?.subtitle) || asText(metadata.text) || (isLocalNode ? (type === 'artifact' ? 'Agent 执行产物' : '本地画布节点') : refState === 'loading' ? '内容读取后显示' : refState === 'error' ? '内容暂不可用' : ref ? '在左侧对应分区编辑业务内容' : '关联内容已删除，请更新画布'));
            const overviewMeta = overviewBeatMeta.get(id);
            const overviewBeat = overviewMode && type === 'script_beat';
            const overviewSupport = overviewMode && (isOverviewSupportType(type) || type === 'shot');
            const sourceCutAssetIDs = asArray(asRecord(creativeSnapshot?.assets).items).filter((item) => asText(item?.type) === 'video').map((item) => asText(item?.id)).filter(Boolean);
            const shotSourceState = type === 'shot' ? atelierShotSourceState({takes: asArray(ref?.takes), selectedSourceAssetID: ref?.selected_source_asset_id, availableAssetIDs: sourceCutAssetIDs, sourceCut: true}) : null;
            const sourceCutAssetNames = new Map(asArray(asRecord(creativeSnapshot?.assets).items).filter((item) => asText(item?.type) === 'video').map((item) => [asText(item?.id), asText(item?.name) || asText(item?.id)]));
            const sourceCutAssetTitle = shotSourceState?.label === '待选素材' ? ['可用素材', ...sourceCutAssetNames.values()].join(' · ') : shotSourceState?.title;
            const overviewMediaState = overviewMode ? atelierCanvasMediaState({refType: type, ref, media: asRecord(ref?.media), objectsState: refState}) : null;
            const showOverviewStatus = Boolean((type === 'shot' ? shotSourceState?.label : overviewMediaState?.label)) && type !== 'script_beat' && type !== 'scene' && type !== 'note';
            const overviewHeaderStyle = overviewMode ? overviewBeat ? {height: `${21 / zoom}px`, minHeight: `${21 / zoom}px`, flex: `0 0 ${21 / zoom}px`, gap: `${5 / zoom}px`, padding: `0 ${7 / zoom}px`} : {height: `${18 / zoom}px`, minHeight: `${18 / zoom}px`, flex: `0 0 ${18 / zoom}px`, gap: `${4 / zoom}px`, padding: `0 ${5 / zoom}px`} : undefined;
            const overviewDotStyle = overviewMode ? {width: `${4 / zoom}px`, height: `${4 / zoom}px`} : undefined;
            const overviewKindStyle = overviewMode ? {fontSize: `${8 / zoom}px`, lineHeight: `${9 / zoom}px`} : undefined;
            const overviewBodyStyle = overviewMode ? {justifyContent: 'center', gap: 0, padding: `0 ${4 / zoom}px`, overflow: 'hidden'} : undefined;
            const overviewTitleStyle = overviewMode ? overviewBeat ? {fontSize: `${13 / zoom}px`, lineHeight: `${15 / zoom}px`, maxHeight: `${30 / zoom}px`, whiteSpace: 'normal' as const, display: '-webkit-box' as const, WebkitLineClamp: 2, WebkitBoxOrient: 'vertical' as const} : {fontSize: `${11 / zoom}px`, lineHeight: `${13 / zoom}px`, maxHeight: `${13 / zoom}px`} : undefined;
            return <div key={id} data-canvas-node="true" data-canvas-node-id={id} data-world-x={nodeRect(node).x} data-world-y={nodeRect(node).y} className="atelier-node absolute flex flex-col" data-active={selected} data-resizing={resizingNodeID === id} data-drop-target={dropTargetID === id} data-connection-target={connectionDrag?.targetID === id ? connectionDrag.compatible : undefined} data-related={relationFocus.active ? relationFocus.nodeIDs.has(id) : undefined} data-pending={sourcePending} data-type={type} data-has-media={hasMedia} data-execution-status={nodeExecution?.status} data-locked={locked} data-zoom-mode={zoomMode} data-current={overviewBeat && overviewMeta ? overviewMeta.index === activeBeatIndex + 1 : undefined} role="button" tabIndex={id === rovingNodeID ? 0 : -1} aria-pressed={selected} aria-label={`${style.label}：${nodeTitle}${nodeSubtitle ? `，${nodeSubtitle}` : ''}${nodeExecutionCopy ? `，执行${nodeExecutionCopy.label}` : ''}`} aria-haspopup="menu" aria-keyshortcuts="Enter Space ArrowUp ArrowDown ArrowLeft ArrowRight Shift+ArrowUp Shift+ArrowDown Shift+ArrowLeft Shift+ArrowRight Alt+ArrowUp Alt+ArrowDown Alt+ArrowLeft Alt+ArrowRight Shift+F10" title={`${style.label} · ${nodeTitle}${nodeSubtitle ? ` · ${nodeSubtitle}` : ''}${nodeExecutionCopy ? ` · ${nodeExecutionCopy.label}` : ''}`} style={{left: rect.x, top: rect.y, width: rect.width, minHeight: rect.height, cursor: effectiveScope === 'story' || overviewMode || mapMode ? 'pointer' : connectMode ? 'crosshair' : locked ? 'default' : 'move', borderColor: sourcePending ? 'var(--atelier-accent)' : selected ? 'rgba(255,255,255,.62)' : style.color, color: style.color, '--atelier-hit-target': `${24 / zoom}px`, '--atelier-marker-size': `${8 / zoom}px`, '--atelier-marker-border': `${1 / zoom}px`, '--atelier-marker-radius': `${2 / zoom}px`} as CSSProperties} onFocus={() => setKeyboardNodeID(id)} onKeyDown={(event) => handleCanvasNodeKeyDown(event, node)} onPointerDown={(event) => { if (overviewMode && type === 'script_beat') { event.stopPropagation(); showStoryBeat(node); return; } if (effectiveScope === 'story') selectStoryNode(event, node); else startNodeDrag(event, node); }} onPointerMove={moveInteraction} onPointerUp={endInteraction} onPointerCancel={endInteraction}>
              <span className="atelier-port atelier-port-in" data-connect-port="in" aria-hidden="true" />
              <span className="atelier-port atelier-port-out" data-connect-port="out" role="button" tabIndex={effectiveScope === 'all' && experienceMode === 'professional' && id === rovingNodeID ? 0 : -1} title="拖动或按 Enter 建立连线" aria-label="从此节点输出端口建立连线，按 Enter 开始键盘连线" aria-keyshortcuts="Enter Space" onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); event.stopPropagation(); startKeyboardConnection(node); } }} onPointerDown={(event) => startPortConnection(event, node)} onPointerMove={movePortConnection} onPointerUp={endPortConnection} onPointerCancel={cancelPortConnection} />
              <div className="atelier-node-head" style={overviewHeaderStyle}>{overviewBeat && overviewMeta ? <span className="atelier-overview-beat-index">{String(overviewMeta.index).padStart(2, '0')}</span> : null}<span className="atelier-node-dot" style={{...overviewDotStyle, background: style.color, boxShadow: `0 0 ${12 / zoom}px ${style.color}66`}} /><span className="atelier-node-kind" style={{...overviewKindStyle, color: style.color}}>{overviewBeat && overviewMeta ? overviewMeta.label : style.label}</span>{overviewBeat && overviewMeta ? <span className="atelier-overview-shot-count">{overviewMeta.index === activeBeatIndex + 1 ? '当前 · ' : '收起 · '}{overviewMeta.shots} 镜</span> : <span className="atelier-node-id">{asText(node.ref_id)}</span>}{nodeExecutionCopy ? <span className="atelier-node-execution-pill" data-tone={nodeExecutionCopy.tone} data-status={nodeExecution?.status} title={nodeExecution?.error || `执行${nodeExecutionCopy.label}`}>{nodeExecutionCopy.label}{nodeExecution && isCanvasExecutionActive(nodeExecution) && nodeExecution.progress > 0 ? ` ${Math.round(nodeExecution.progress)}%` : ''}</span> : null}{locked ? <span className="atelier-node-lock" title="节点已锁定" aria-label="节点已锁定"><Lock size={10} /></span> : null}</div>
              <div className="atelier-node-body" style={overviewBodyStyle}>
                <div className="atelier-node-title" style={overviewTitleStyle}>{nodeTitle}</div>
                {overviewSupport && showOverviewStatus ? <span className="atelier-overview-status" style={{fontSize: `${Math.max(9, 7.5 / zoom)}px`, lineHeight: `${Math.max(11, 9 / zoom)}px`, gap: `${Math.max(4, 3 / zoom)}px`}} data-tone={type === 'shot' ? shotSourceState?.tone : overviewMediaState?.tone} title={type === 'shot' ? sourceCutAssetTitle : overviewMediaState?.title}><i aria-hidden="true" />{type === 'shot' ? shotSourceState?.label : overviewMediaState?.label}</span> : <div className="atelier-node-subtitle">{overviewSupport ? asText(ref?.subtitle) || style.label : nodeSubtitle}</div>}
                {nodeExecution && nodeExecutionCopy && !overviewMode && !mapMode ? <div className="atelier-node-execution-detail" data-tone={nodeExecutionCopy.tone} data-status={nodeExecution.status}>
                  <div className="atelier-node-execution-line"><span>{nodeExecutionCopy.label}</span><span>{nodeExecution.progress > 0 ? `${Math.round(nodeExecution.progress)}%` : entryStatusHint(nodeExecution.status)}</span></div>
                  <span className="atelier-node-execution-track" aria-hidden="true"><i style={{width: `${nodeExecution.status === 'succeeded' ? 100 : Math.max(3, nodeExecution.progress)}%`}} /></span>
                  {nodeExecution.error ? <p>{nodeExecution.error}</p> : null}
                  {nodeExecution.taskId ? <small title={nodeExecution.taskId}>任务 {nodeExecution.taskId}</small> : nodeExecution.runId ? <small title={nodeExecution.runId}>运行 {nodeExecution.runId}</small> : null}
                </div> : null}
                {artifactMedia && nodeExecution?.status === 'succeeded' && !overviewMode && !mapMode ? <AtelierNodeMedia key={`artifact:${id}:${artifactPath}`} media={artifactMedia} refType="artifact" workspaceRoot={workspaceRoot} active={selected} /> : null}
                {hasMedia && !overviewMode && !mapMode ? <AtelierNodeMedia key={`${id}:${asText(asRecord(ref?.media).artifact_id)}:${asText(asRecord(ref?.media).preview_path)}:${asText(asRecord(ref?.media).kind)}`} media={asRecord(ref?.media)} refType={type} workspaceRoot={workspaceRoot} active={selected} /> : null}
                {isLocalNode && !overviewMode && !mapMode ? <div className="mt-1 line-clamp-3 text-[10px]" style={{color: 'rgba(224,222,214,.7)'}}>{asText(asRecord(node.metadata).text)}</div> : null}
              </div>
              {!ref && !isLocalNode && refState === 'ready' ? <div className="mx-2.5 mb-2 rounded border px-2 py-1 text-[9.5px]" style={{borderColor: 'var(--err)', color: 'var(--err)'}}>内容已失效</div> : null}
              {!isLocalNode && refState !== 'ready' ? <div className="mx-2.5 mb-2 rounded border px-2 py-1 text-[9.5px]" data-reference-state={refState} style={{borderColor: refState === 'error' ? 'var(--warn)' : 'var(--line)', color: refState === 'error' ? 'var(--warn)' : 'var(--fg-dim)'}}>{refState === 'loading' ? '正在读取内容…' : '内容暂不可用'}</div> : null}
              {selected && !locked && effectiveScope === 'all' && !overviewMode && !mapMode ? <CanvasResizeHandles node={node} onStart={startNodeResize} /> : null}
              {resizePreview?.id === id ? <span className="atelier-resize-preview" data-resize-preview={id}>{Math.round(resizePreview.width)} × {Math.round(resizePreview.height)}</span> : null}
            </div>;
          })}
        </div>

        {marquee ? <div className="atelier-marquee pointer-events-none absolute" style={{left: marquee.x, top: marquee.y, width: marquee.width, height: marquee.height}} /> : null}
        {!nodes.length ? <div className="atelier-empty-state absolute inset-0" role="region" aria-label="空画布">
          <span className="atelier-empty-icon"><Frame size={18} /></span>
          <strong>从第一个画布节点开始</strong>
          <p>创作稿中还没有可投影内容。先添加一条备注，或右键空白处选择场景、镜头和资产锚点。</p>
          <button type="button" className="btn h-7" onClick={addNote}><StickyNote size={10} />添加第一个备注</button>
        </div> : null}

        <div id="atelier-canvas-hint" className="atelier-hint absolute"><Move size={10} className="inline" /> 空白拖动平移 · Shift+拖动框选 · 双击添加备注 · 吸附 24px · Alt+M 对象导航 · Ctrl+方向键切换对象 · 方向键移动 · Shift 24px · Alt 调整大小 · Shift+F10 命令</div>

        {directoryOpen && effectiveScope === 'all' ? <section className="atelier-directory" aria-label="查找创作内容" onPointerDown={(event) => event.stopPropagation()}>
          <div className="atelier-directory-head">
            <div><strong>查找内容</strong><span>{directoryResults.length}/{orderedNodes.length}</span></div>
            <button type="button" className="icon-btn h-6 w-6" title="关闭查找" aria-label="关闭查找" onClick={() => setDirectoryOpen(false)}><X size={11} /></button>
          </div>
          <label className="atelier-directory-search">
            <Search size={12} aria-hidden="true" />
            <input value={directoryQuery} onChange={(event) => setDirectoryQuery(event.target.value)} placeholder="搜索名称、类型或编号" aria-label="搜索名称、类型或编号" autoFocus />
            {directoryQuery ? <button type="button" className="icon-btn h-5 w-5" title="清空搜索" aria-label="清空搜索" onClick={() => setDirectoryQuery('')}><X size={10} /></button> : null}
          </label>
          <div className="atelier-directory-list">
            {directoryResults.length ? directoryResults.map((node) => {
              const id = asText(node.id);
              const type = asText(node.ref_type);
              const style = TYPE_STYLE[type] ?? TYPE_STYLE.note;
              const ref = objects[`${type}:${asText(node.ref_id)}`];
              const label = asText(ref?.label) || asText(asRecord(node.metadata).title) || asText(node.ref_id) || id;
              const selected = selectedSet.has(id);
              return <button key={id} type="button" className="atelier-directory-row" data-selected={selected} onClick={() => { focusGlobalNodes([node]); setDirectoryOpen(false); }}>
                <span className="atelier-directory-kind" style={{color: style.color, background: style.background}}><ListFilter size={11} /></span>
                <span className="atelier-directory-copy"><strong>{label}</strong><small>{style.label} · {asText(node.ref_id) || id}</small></span>
                {selected ? <Check size={12} className="atelier-directory-check" /> : null}
              </button>;
            }) : <div className="atelier-directory-empty"><Search size={16} /><strong>没有匹配内容</strong><span>清空搜索后查看全部内容</span></div>}
          </div>
        </section> : null}

        <div className="atelier-minimap absolute overflow-hidden" data-keyboard-focus={minimapKeyboardFocus ? "true" : undefined} style={{width: MINI_WIDTH, height: MINI_HEIGHT}} onPointerDown={(event) => event.stopPropagation()}>
        <div className="atelier-minimap-title">{effectiveScope === 'story' ? '全局缩略图 · 拖动平移，点击定位' : '全局缩略图 · 拖动平移，方向键移动'}</div>
          <svg width={MINI_WIDTH} height={MINI_HEIGHT} className={`atelier-minimap-svg ${minimapDragging ? 'cursor-grabbing' : 'cursor-grab'}`} data-dragging={minimapDragging ? 'true' : undefined} ref={minimapRef} role="group" onFocus={() => setMinimapKeyboardFocus(true)} onBlur={() => setMinimapKeyboardFocus(false)} aria-label={`画布小地图，${orderedNodes.length} 个对象，拖动平移视口，Alt+M 聚焦，方向键切换对象，Shift+方向键移动视口，Enter 定位`} aria-keyshortcuts="ArrowUp ArrowDown ArrowLeft ArrowRight Home End Enter Space" tabIndex={-1} onPointerDown={startMiniMapPan} onPointerMove={moveMiniMapPan} onPointerUp={endMiniMapPan} onPointerCancel={cancelMiniMapPan} onLostPointerCapture={() => { minimapPanRef.current = null; setMinimapDragging(false); }}>
            {orderedNodes.map((node, index) => {
              const rect = rectInScope(node);
              const type = asText(node.ref_type);
              const style = TYPE_STYLE[type] ?? TYPE_STYLE.note;
              const x = miniTransform.offsetX + (rect.x - bounds.minX) * miniTransform.scale;
              const y = miniTransform.offsetY + (rect.y - bounds.minY) * miniTransform.scale;
              const width = Math.max(2, rect.width * miniTransform.scale);
              const height = Math.max(2, rect.height * miniTransform.scale);
              const activeBeatNode = effectiveScope === 'story' && asText(activeBeat?.id) === asText(node.id);
              const label = asText(objects[`${type}:${asText(node.ref_id)}`]?.label) || asText(node.ref_id) || style.label;
              return <g key={asText(node.id)} role="button" tabIndex={index === minimapItemIndex ? 0 : -1} data-minimap-index={index} aria-label={`定位：${label}`} data-minimap-node="true" onFocus={() => setMinimapItemIndex(index)} onPointerDown={() => setMinimapItemIndex(index)} onClick={(event) => { event.stopPropagation(); if (performance.now() < suppressMinimapClickUntilRef.current) return; focusGlobalNodes([node]); }} onKeyDown={(event) => handleMinimapItemKey(event, index, node)}>
                <rect x={x + width / 2 - Math.max(width, 24) / 2} y={y + height / 2 - Math.max(height, 24) / 2} width={Math.max(width, 24)} height={Math.max(height, 24)} fill="transparent" />
                <rect x={x} y={y} width={width} height={height} rx="2" fill={style.color} fillOpacity={type === 'frame' ? .08 : .62} stroke={activeBeatNode ? '#ffffff' : style.color} strokeOpacity={type === 'frame' ? .55 : .95} strokeWidth={selectedSet.has(asText(node.id)) || activeBeatNode ? 1.5 : .6} pointerEvents="none" />
              </g>;
            })}
            {effectiveScope === 'all' ? <g className="atelier-minimap-viewport" aria-hidden="true"><rect x={miniTransform.offsetX + ((-offsetX / zoom) - bounds.minX) * miniTransform.scale} y={miniTransform.offsetY + ((-offsetY / zoom) - bounds.minY) * miniTransform.scale} width={Math.max(4, (stageSize.width / zoom) * miniTransform.scale)} height={Math.max(3, (stageSize.height / zoom) * miniTransform.scale)} /><rect className="atelier-minimap-viewport-inner" x={miniTransform.offsetX + ((-offsetX / zoom) - bounds.minX) * miniTransform.scale} y={miniTransform.offsetY + ((-offsetY / zoom) - bounds.minY) * miniTransform.scale} width={Math.max(4, (stageSize.width / zoom) * miniTransform.scale)} height={Math.max(3, (stageSize.height / zoom) * miniTransform.scale)} /></g> : null}
          </svg>
        </div>
      </div>

      <div className="atelier-sidecar" role="region" aria-label="节点详情与关系" aria-hidden={!inspectorOpen} {...(!inspectorOpen ? {inert: true as any} : {})} onPointerDown={(event) => event.stopPropagation()} onWheel={(event) => event.stopPropagation()}>
        <div className="atelier-sidecar-head">
          <div><strong>节点详情</strong><small>{selectedNodes.length ? (selectedNodes.length > 1 ? '已选 ' + selectedNodes.length + ' 项' : '当前内容') : '关系与来源'}</small></div>
          <button type="button" className="icon-btn h-7 w-7" title="收起节点详情" aria-label="收起节点详情" aria-keyshortcuts="Escape" onClick={closeInspector}><X size={11} /></button>
        </div>
        <details className="atelier-side-card atelier-edge-card">
          <summary><span className="text-[11px] font-semibold">连接</span><span className="badge">{displayedEdges.length}</span><span className="atelier-summary-hint">查看关系</span></summary>
          <div className="atelier-edge-list">{displayedEdges.length ? displayedEdges.map((edge) => <div key={asText(edge.id)} className="atelier-edge-row"><span className="atelier-edge-node">{edgeNodeLabel(asText(edge.source_node_id))}</span><span className="atelier-edge-arrow">→</span><span className="atelier-edge-node">{edgeNodeLabel(asText(edge.target_node_id))}</span><span className="badge">{edgeRelationLabel(asText(edge.relation))}</span>{!READ_ONLY_EDGE_RELATIONS.has(asText(edge.relation)) ? <button type="button" className="icon-btn h-5 w-5" title="删除连线" onClick={() => removeEdge(asText(edge.id))}><X size={9} /></button> : null}</div>) : <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>当前视图没有直接连接。</div>}</div>
        </details>
        <div className="atelier-side-card atelier-inspector-card">
          <div className="mb-2 flex items-center gap-2"><span className="text-[11px] font-semibold">{selectedNode ? (selectedNodes.length > 1 ? `已选 ${selectedNodes.length} 项内容` : '所选内容') : '选择内容'}</span>{selectedNode ? <span className="badge">{TYPE_STYLE[asText(selectedNode.ref_type)]?.label || asText(selectedNode.ref_type)}</span> : null}{onOpenAssetLibrary && selectedNode && ['asset_anchor', 'candidate', 'shot'].includes(asText(selectedNode.ref_type)) ? <button type="button" className="btn ml-auto h-6" title={asText(selectedNode.ref_type) === 'shot' ? '打开资产库，为这个镜头查找可复用媒体' : '在资产库中查看可复用媒体'} onClick={() => onOpenAssetLibrary(asText(selectedNode.ref_type) === 'shot' ? {creativeId: asText(creativeSnapshot?.id), creativeTitle: asText(creativeSnapshot?.title) || '当前创作稿', shotId: selectedShotID, shotLabel: asText(selectedShot?.title || selectedShot?.shot || selectedShot?.visual || selectedShot?.description || selectedShot?.action) || selectedShotID, projectId: asText((creativeSnapshot as any)?.links?.project_id)} : {creativeId: asText(creativeSnapshot?.id), creativeTitle: asText(creativeSnapshot?.title) || '当前创作稿', shotId: '', shotLabel: '', projectId: asText((creativeSnapshot as any)?.links?.project_id)})}><LayoutGrid size={9} />打开资产库</button> : null}{localSelectionCount ? <button type="button" className="btn ml-auto h-6" onClick={deleteSelectedLocalNodes} disabled={selectedNodes.every((node) => Boolean(asRecord(node.metadata).locked))}><Trash2 size={9} />删除所选本地节点</button> : null}</div>
          {selectedExecutionEntry && selectedExecutionCopy ? <section className="atelier-inspector-execution" data-tone={selectedExecutionCopy.tone} data-status={selectedExecutionEntry.status} aria-label="所选节点执行状态">
            <div className="atelier-inspector-execution-head">
              <span className="atelier-execution-dot" aria-hidden="true" />
              <div><strong>{selectedExecutionCopy.label}</strong><small>{selectedExecutionEntry.capabilityId || '画布执行'}{selectedExecutionEntry.progress > 0 ? ` · ${Math.round(selectedExecutionEntry.progress)}%` : ` · ${entryStatusHint(selectedExecutionEntry.status)}`}</small></div>
              <span className="badge">{selectedExecutionEntry.planId ? `计划 ${selectedExecutionEntry.planId.slice(-8)}` : '未登记计划'}</span>
            </div>
            <span className="atelier-node-execution-track" aria-hidden="true"><i style={{width: `${selectedExecutionEntry.status === 'succeeded' ? 100 : Math.max(3, selectedExecutionEntry.progress)}%`}} /></span>
            {selectedExecutionEntry.error ? <div className="atelier-inspector-execution-error" role="alert">{selectedExecutionEntry.error}</div> : null}
            <div className="atelier-inspector-execution-refs">
              {selectedExecutionEntry.taskId ? <span title={selectedExecutionEntry.taskId}>任务 {selectedExecutionEntry.taskId}</span> : null}
              {selectedExecutionEntry.runId ? <span title={selectedExecutionEntry.runId}>运行 {selectedExecutionEntry.runId}</span> : null}
              {selectedExecutionEntry.cost > 0 ? <span>估算 {selectedExecutionEntry.currency} {selectedExecutionEntry.cost.toFixed(2)}</span> : null}
              {selectedExecutionEntry.approvalRequired ? <span>需审批</span> : null}
            </div>
            <div className="atelier-inspector-execution-actions">
              {selectedExecutionActions?.refresh ? <button type="button" className="btn h-6" disabled={dirty || executionBusyNodeID === selectedExecutionEntry.nodeId} onClick={() => void refreshCanvasExecution(selectedExecutionEntry)} title={dirty ? '先保存画布布局' : '查询 Agent 任务的最新状态'}>{executionBusyNodeID === selectedExecutionEntry.nodeId ? <LoaderCircle size={9} className="animate-spin" /> : <RefreshCw size={9} />}刷新状态</button> : null}
              {selectedExecutionActions?.retry ? <button type="button" className="btn h-6" disabled={dirty || executionBusyNodeID === selectedExecutionEntry.nodeId} onClick={() => void retryCanvasExecution(selectedExecutionEntry)} title={selectedExecutionEntry.approvalRequired || selectedExecutionEntry.cost > 0 ? '重试前会要求确认费用或审批条件' : '创建新的执行记录重试'}><RotateCcw size={9} />重试</button> : null}
              {selectedExecutionActions?.cancel ? <button type="button" className="btn h-6" disabled={dirty || executionBusyNodeID === selectedExecutionEntry.nodeId} onClick={() => void cancelCanvasExecution(selectedExecutionEntry)} title={selectedExecutionEntry.runId && !selectedExecutionEntry.taskId ? '先取消 Workflow Run，再同步画布状态' : '取消关联媒体任务'}><X size={9} />取消任务</button> : null}
            </div>
          </section> : null}          {canOpenSelectedShot || (onGenerateImage && asText(selectedShot?.provider) === 'ai.image') ? <div className="mb-2 flex flex-wrap items-center gap-1.5">
            {onGenerateImage && asText(selectedShot?.provider) === 'ai.image' ? <button type="button" className="btn h-7" onClick={() => onGenerateImage(selectedShotID)} disabled={selectedShotImageAction.disabled} title={selectedShotImageAction.title} aria-label={selectedShotImageAction.ariaLabel}>
              {busy ? <LoaderCircle size={11} className="animate-spin" /> : selectedShotHasPendingImage ? <RefreshCw size={11} /> : <ImageIcon size={11} />}
              {selectedShotImageAction.label}
            </button> : null}
            {canOpenSelectedShot ? <button type="button" className="btn h-7" onClick={() => onOpenShot?.(selectedShotID)} title="打开分镜设置、版本与检查" aria-label="编辑镜头"><Film size={10} />编辑镜头</button> : null}
          </div> : null}
          {selectedNode && asText(selectedNode.ref_type) === 'shot' && selectedShot ? <AtelierProductionChain
            workspaceRoot={workspaceRoot || ''}
            shot={selectedShot}
            media={selectedMedia}
            take={selectedTakeRecord}
            pending={selectedShotHasPendingImage}
            busy={Boolean(busy)}
            dirty={dirty}
            onGenerate={onGenerateImage ? () => onGenerateImage(selectedShotID) : undefined}
            onCrop={onCropImage ? async (sourcePath, aspect) => { await onCropImage(selectedShotID, sourcePath, aspect); } : undefined}
            onOpenShot={canOpenSelectedShot ? () => onOpenShot?.(selectedShotID) : undefined}
          /> : null}
          {onGenerateImage && asText(selectedShot?.provider) === 'ai.image' && dirty ? <div className="mb-2 text-[10px]" role="status" style={{color: 'var(--fg-dim)'}}>先保存本节，再生成图片。</div> : null}
          {onGenerateImage && asText(selectedShot?.provider) === 'ai.image' && !dirty && !selectedShotHasPendingImage && !selectedShotHasPrompt ? <div className="mb-2 text-[10px]" role="status" style={{color: 'var(--fg-dim)'}}>先补充画面描述，再生成图片。</div> : null}
          {isLocalCanvasNode(selectedNode) ? <div className="grid gap-2 sm:grid-cols-2" data-local-node-editor={asText(selectedNode.ref_type)}>
            {selectedNodeLocked ? <div className="atelier-node-lock-notice sm:col-span-2" role="status"><Lock size={10} />节点已锁定，解除锁定后才能编辑。</div> : null}
            <label className="block"><span className="field-label">{localNodeEditorCopy(asText(selectedNode.ref_type)).title}</span><input className="field-input" value={asText(localMeta.title)} disabled={selectedNodeLocked} onFocus={beginTextEdit} onBlur={endTextEdit} onChange={(event) => updateLocalMeta('title', event.target.value)} placeholder={localNodeEditorCopy(asText(selectedNode.ref_type)).title} /></label>
            <label className="block sm:col-span-2"><span className="field-label">{localNodeEditorCopy(asText(selectedNode.ref_type)).textLabel}</span><textarea className="field-input min-h-20" value={asText(localMeta.text)} disabled={selectedNodeLocked} onFocus={beginTextEdit} onBlur={endTextEdit} onChange={(event) => updateLocalMeta('text', event.target.value)} placeholder={localNodeEditorCopy(asText(selectedNode.ref_type)).text} /></label>
            <label className="block"><span className="field-label">宽度</span><input className="field-input" type="number" min={asText(selectedNode.ref_type) === 'frame' ? 160 : 120} value={Number(selectedNode.width) || (asText(selectedNode.ref_type) === 'frame' ? 520 : 280)} disabled={selectedNodeLocked} onFocus={beginTextEdit} onBlur={endTextEdit} onChange={(event) => updateLocalMeta('width', Number(event.target.value))} /></label>
            <label className="block"><span className="field-label">高度</span><input className="field-input" type="number" min={asText(selectedNode.ref_type) === 'frame' ? 120 : 80} value={Number(selectedNode.height) || (asText(selectedNode.ref_type) === 'frame' ? 360 : 170)} disabled={selectedNodeLocked} onFocus={beginTextEdit} onBlur={endTextEdit} onChange={(event) => updateLocalMeta('height', Number(event.target.value))} /></label>
            {isExecutableCanvasNode(selectedNode) ? <section className="sm:col-span-2 rounded border p-2.5" data-testid="canvas-node-execution-config" aria-label="节点执行配置" style={{borderColor: 'var(--line)', background: 'rgba(255,255,255,.018)'}}>
              <div className="mb-2 flex items-center justify-between gap-2"><strong className="text-[10.5px]">执行配置</strong><span className="badge">{executionDraft.cost > 0 || executionDraft.approvalRequired ? '需确认' : '可直接运行'}</span></div>
              <div className="grid gap-2 sm:grid-cols-2">
                <label className="block sm:col-span-2"><span className="field-label">Capability ID</span><input className="field-input font-mono" value={executionDraft.capabilityId} disabled={selectedNodeLocked} onChange={(event) => setExecutionDraft((current) => ({...current, capabilityId: event.target.value}))} placeholder="例如 media.video.generate / workflow.run.start" /></label>
                <label className="block sm:col-span-2"><span className="field-label">输入 JSON</span><textarea className="field-input min-h-24 font-mono" value={executionDraft.inputText} disabled={selectedNodeLocked} onChange={(event) => setExecutionDraft((current) => ({...current, inputText: event.target.value}))} placeholder='{"prompt":"..."}' /></label>
                <label className="block"><span className="field-label">预估费用</span><input className="field-input" type="number" min={0} step="0.01" value={executionDraft.cost} disabled={selectedNodeLocked} onChange={(event) => setExecutionDraft((current) => ({...current, cost: Math.max(0, Number(event.target.value) || 0)}))} /></label>
                <label className="block"><span className="field-label">币种</span><input className="field-input" value={executionDraft.currency} disabled={selectedNodeLocked || executionDraft.cost > 0} onChange={(event) => setExecutionDraft((current) => ({...current, currency: event.target.value}))} /></label>
                <label className="flex items-center gap-2 text-[10px] sm:col-span-2" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={executionDraft.approvalRequired || executionDraft.cost > 0} disabled={selectedNodeLocked || executionDraft.cost > 0} onChange={(event) => setExecutionDraft((current) => ({...current, approvalRequired: event.target.checked}))} />运行前要求人工审批（正费用自动要求）</label>
                <label className="block"><span className="field-label">源输出端口</span><input className="field-input font-mono" value={executionDraft.sourcePortId} disabled={selectedNodeLocked} onChange={(event) => setExecutionDraft((current) => ({...current, sourcePortId: event.target.value}))} /></label>
                <label className="block"><span className="field-label">结果输入端口</span><input className="field-input font-mono" value={executionDraft.resultPortId} disabled={selectedNodeLocked} onChange={(event) => setExecutionDraft((current) => ({...current, resultPortId: event.target.value}))} /></label>
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-2 text-[9.5px]" style={{color: 'var(--fg-dim)'}}><span>运行会创建结果节点并回填 Artifact；费用与审批在执行前核对。</span><button type="button" className="btn btn-primary ml-auto h-7" data-testid="canvas-run-node" disabled={Boolean(busy || dirty || selectedNodeLocked || executionBusyNodeID === asText(selectedNode.id) || isCanvasExecutionActive(selectedExecutionEntry))} onClick={() => void runSelectedCanvasNode()} title={dirty ? '先保存画布布局' : '提交当前节点执行'}>{executionBusyNodeID === asText(selectedNode.id) ? <LoaderCircle size={10} className="animate-spin" /> : <Play size={10} />}{executionBusyNodeID === asText(selectedNode.id) ? '提交中…' : isCanvasExecutionActive(selectedExecutionEntry) ? '执行进行中' : '运行节点'}</button></div>
            </section> : null}
          </div> : selectedNode ? <div className="atelier-reference-copy"><div>内容编号：{asText(selectedNode.ref_id)}</div>{objectsState === 'loading' ? <div role="status">正在读取关联内容…</div> : null}{objectsState === 'error' ? <div role="alert">关联内容读取失败，请重新打开创作画布。</div> : null}{objectsState === 'ready' && !selectedRef ? <div role="status">关联内容不存在或已删除；画布布局仍可检查，修复后再保存。</div> : null}
            {selectedNode && asText(selectedNode.ref_type) === 'character' ? <div className="space-y-2 rounded border border-white/10 bg-black/10 p-2" data-testid="canvas-character-inspector">
              <CharacterImage workspace={workspaceRoot || ''} path={asText(selectedMedia.preview_path || selectedMedia.path)} alt={asText(selectedRef?.label) || '角色'} className="h-36 w-full rounded object-cover" />
              <div className="flex items-center gap-2"><strong className="text-[10px]">{asText(selectedRef?.label) || asText(selectedNode.ref_id)}</strong><span className="badge">{asText(selectedMedia.version_label) || (Number(selectedRef?.revision) > 0 ? `v${Number(selectedRef?.revision)}` : '待同步版本')}</span><span className="badge" style={{color: Number(asRecord(selectedRef?.coverage).percent) === 100 ? 'var(--ok)' : 'var(--warn)'}}>{Number(asRecord(selectedRef?.coverage).percent) || 0}% 视图</span></div>
              <div className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{asText(selectedRef?.subtitle) || '角色版本引用'}</div>
              <button type="button" className="btn w-full h-7" onClick={() => { setCharacterFocusID(asText(selectedRef?.library_character_id) || asText(selectedNode.ref_id)); setCharacterPanelOpen(true); }}>打开角色四视图</button>
            </div> : null}            {selectedNode && asText(selectedNode.ref_type) === 'research_claim' ? <div className="grid gap-1 rounded border border-white/10 bg-black/10 p-2"><strong className="text-[10px] text-slate-200">事实主张</strong><span className="break-words">{asText(selectedRef?.detail) || '主张内容暂缺'}</span><span>置信度：{asText(selectedRef?.confidence) || '未标注'} · {asText(selectedRef?.status) || '待核验'}</span><span>引用来源：{asArray(selectedRef?.evidence_refs).map((id) => asText(objects[`research_source:${asText(id)}`]?.label) || asText(id)).join(' · ') || '尚未关联'}</span></div> : null}
            {selectedNode && asText(selectedNode.ref_type) === 'research_source' ? <div className="grid gap-1 rounded border border-white/10 bg-black/10 p-2"><strong className="text-[10px] text-slate-200">资料来源</strong><span>{asText(selectedRef?.subtitle) || '出版信息未登记'}</span>{safeSelectedSourceURL ? <a className="break-all text-sky-300 underline underline-offset-2" href={safeSelectedSourceURL} target="_blank" rel="noreferrer">{safeSelectedSourceURL}</a> : <span>来源链接未登记</span>}</div> : null}
            {selectedNode && asText(selectedNode.ref_type) === 'source_manifest' && selectedRef ? <AtelierSourceManifestDetails source={selectedRef} usageLabels={selectedSourceUsageLabels} workspaceRoot={workspaceRoot} /> : null}
            {selectedNode && asText(selectedNode.ref_type) === 'style_profile' && selectedRef ? <AtelierStyleProfileDetails profile={selectedRef} /> : null}
            {selectedNode && asText(selectedNode.ref_type) === 'style_audit' && selectedRef ? <AtelierStyleAuditDetails audit={selectedRef} /> : null}
            {selectedTakeSummaries.length ? <section className="atelier-take-summary" aria-label="镜头版本摘要">
              <div className="atelier-take-summary-head"><strong>镜头版本</strong><span>{selectedTakeSummaries.length} 个版本 · 画布只读</span></div>
              <div className="atelier-take-summary-list">
                {selectedTakeSummaries.map((take) => <button key={take.id} type="button" className="atelier-take-summary-row" data-selected={take.isSelected || undefined} onClick={() => onOpenShot?.(selectedShotID)} title="进入分镜编辑器预览、比较和采用版本">
                  <span className="atelier-take-summary-index">{String(take.index).padStart(2, '0')}</span>
                  <span className="atelier-take-summary-copy"><strong>{take.statusLabel}</strong><small>{take.qaLabel} · {take.id}</small></span>
                  <span className="atelier-take-summary-action">审看</span>
                </button>)}
              </div>
            </section> : null}
            {Object.keys(selectedMedia).length ? <>
            <div>素材状态：{normalizeCanvasTakeCopy(asText(selectedMedia.status_label)) || (selectedMedia.state === 'missing' ? '暂无素材' : '状态未登记')} · {asText(selectedMedia.version_label) || '未登记版本'}</div>
            <div>素材来源：{asText(selectedMedia.source_label) || '来源未登记'}</div>
            {Number(selectedMedia.media_duration_seconds) > 0 ? <div>素材时长：{Number(selectedMedia.media_duration_seconds).toFixed(1)} 秒</div> : null}
            {Number(selectedMedia.shot_duration_seconds) > 0 ? <div>镜头时长：{Number(selectedMedia.shot_duration_seconds).toFixed(1)} 秒</div> : null}
          </> : null}<div>业务内容仍通过左侧对应分区编辑；画布只保存布局和连线。</div>{selectedNodes.length > 1 ? <div>已同时选中 {selectedNodes.length} 项内容，拖动任意一项可整体移动。</div> : null}</div> : <div className="atelier-empty-inspector">点击内容查看来源；Shift+拖动可框选多项。</div>}
          {effectiveScope === 'story' && activeBeat && asText(creativeSnapshot?.research?.mode) === 'required' ? <section className="atelier-fact-chain" data-state={activeBeatClaimRefs.length ? 'linked' : 'pending'} aria-label="本段事实依据">
            <div className="atelier-fact-chain-head"><strong>资料依据</strong><span className="badge">{activeBeatClaimRefs.length ? `${activeBeatClaimRefs.length} 项事实` : '待关联'}</span></div>
            {activeBeatFactClaims.length ? activeBeatFactClaims.map(({id, claim, claimNode, sources}) => <div className="atelier-fact-item" key={id}>
              <div className="atelier-fact-stage"><span>事实主张</span><button type="button" className="atelier-fact-title" disabled={!claimNode} onClick={() => claimNode && focusGlobalNodes([claimNode])}>{asText(claim.detail) || `主张 ${id}`}</button><small>{asText(claim.status) === 'verified' ? '已核验' : asText(claim.status) || '待核验'}</small></div>
              <div className="atelier-fact-sources"><span>资料来源</span>{sources.length ? <div className="atelier-fact-source-list">{sources.map(({id: sourceID, node, detail}) => <span className="atelier-fact-source" key={`${id}:${sourceID}`}>
                <button type="button" className="atelier-fact-title" disabled={!node} onClick={() => node && focusGlobalNodes([node])}>{asText(detail.label) || sourceID}</button>
                {safeSourceURL(detail.source_url) ? <a href={safeSourceURL(detail.source_url)} target="_blank" rel="noreferrer" title={`打开来源：${asText(detail.label) || sourceID}`} aria-label={`打开来源：${asText(detail.label) || sourceID}`}><Link2 size={10} /></a> : null}
                {asText(detail.subtitle) ? <small>{asText(detail.subtitle)}</small> : null}
              </span>)}</div> : <small>来源尚未登记</small>}</div>
            </div>) : <div className="atelier-fact-pending"><strong>待关联</strong><span>当前节拍尚未关联事实主张。</span></div>}
            {onSaveBeatClaims ? <div className="atelier-claim-editor" data-dirty={claimDraftChanged}>
              <button type="button" className="btn atelier-claim-toggle" aria-expanded={claimPickerOpen} onClick={() => { setClaimPickerOpen((open) => !open); setClaimSaveError(''); setClaimSaveNotice(''); }} disabled={busy || claimSaveBusy}>
                <Plus size={11} />{claimPickerOpen ? '收起关联' : activeBeatClaimRefs.length ? '编辑关联' : '关联事实'}
              </button>
              {claimPickerOpen ? <div className="atelier-claim-picker" aria-label="选择支持本段的事实主张">
                <strong>选择支持本段的事实主张</strong>
                {dirty ? <div className="atelier-claim-message" role="status">先保存画布布局，再编辑事实关联。</div> : null}
                {objectsState === 'loading' ? <div className="atelier-claim-message" role="status">正在读取事实主张…</div> : null}
                {objectsState === 'error' ? <div className="atelier-claim-message is-error" role="alert">事实主张读取失败，暂时无法编辑关联。</div> : null}
                {objectsState === 'ready' && !availableFactClaims.length ? <div className="atelier-claim-message" role="status">还没有可用事实主张，可先到“资料”中添加。</div> : null}
                {objectsState === 'ready' && (availableFactClaims.length || draftClaimRefs.some((id) => !availableFactClaims.some((claim) => asText(claim.id) === id))) ? <div className="atelier-claim-options">
                  {availableFactClaims.map((claim) => {
                    const id = asText(claim.id);
                    const selected = draftClaimRefs.includes(id);
                    const status = asText(claim.status) || '待核验';
                    const sources = asArray(claim.evidence_refs);
                    return <label className="atelier-claim-option" key={id}>
                      <input type="checkbox" checked={selected} disabled={dirty || busy || claimSaveBusy} onChange={() => toggleDraftClaim(id)} />
                      <span><strong>{asText(claim.text) || `事实主张 ${id}`}</strong><small>{status} · {sources.length ? `${sources.length} 项来源` : '尚无来源'}</small></span>
                    </label>;
                  })}
                  {draftClaimRefs.filter((id) => !availableFactClaims.some((claim) => asText(claim.id) === id)).map((id) => <label className="atelier-claim-option is-missing" key={`missing:${id}`}>
                    <input type="checkbox" checked disabled={dirty || busy || claimSaveBusy} onChange={() => toggleDraftClaim(id)} />
                    <span><strong>已失效的事实主张：{id}</strong><small>取消勾选可移除此关联</small></span>
                  </label>)}
                </div> : null}
                {claimSaveError ? <div className="atelier-claim-message is-error" role="alert">{claimSaveError}</div> : null}
                {claimSaveNotice ? <div className="atelier-claim-message is-success" role="status">{claimSaveNotice}</div> : null}
                <div className="atelier-claim-actions">
                  <button type="button" className="btn h-7" onClick={cancelBeatClaimEdit} disabled={claimSaveBusy}>取消</button>
                  <button type="button" className="btn btn-primary h-7" onClick={() => void saveBeatClaimRefs()} disabled={dirty || busy || claimSaveBusy || objectsState !== 'ready' || !claimDraftChanged || (!availableFactClaims.length && !activeBeatClaimRefs.length)}>
                    {claimSaveBusy ? <LoaderCircle size={11} className="animate-spin" /> : <Save size={11} />}{claimSaveBusy ? '保存中' : '保存关联'}
                  </button>
                </div>
              </div> : null}
            </div> : null}
            <div className="atelier-fact-endpoints">
              <div><span>当前节拍</span><strong>{asText(objects[`script_beat:${asText(activeBeat.ref_id)}`]?.label) || `第 ${activeBeatIndex + 1} 拍`}</strong><p>{asText(activeBeatRecord?.narration) || asText(activeBeatRecord?.on_screen_text) || '暂无脚本文字'}</p></div>
              <div><span>对应镜头</span>{focusProjection.related.shots.length ? <div className="atelier-fact-shot-list">{focusProjection.related.shots.map((shot) => <button type="button" key={asText(shot.id)} onClick={() => focusGlobalNodes([shot])}>{asText(objects[`shot:${asText(shot.ref_id)}`]?.label) || asText(shot.ref_id)}</button>)}</div> : <small>尚未关联镜头</small>}</div>
            </div>
          </section> : null}
          {effectiveScope === 'story' && activeBeat ? <div className="atelier-related-context">
            <strong>本段关联内容</strong>
            {[
              {label: '场景', items: focusProjection.related.scenes},
              {label: '镜头', items: focusProjection.related.shots},
              {label: '资产锚点', items: focusProjection.related.anchors},
              {label: '候选', items: focusProjection.related.candidates},
              {label: '来源素材', items: focusProjection.related.sources},
            ].map(({label, items}) => <div className="atelier-related-row" key={label}><span>{label}</span><span>{items.map((node) => asText(objects[`${asText(node.ref_type)}:${asText(node.ref_id)}`]?.label) || asText(node.ref_id)).join(' · ') || '无'}</span></div>)}
          </div> : null}
        </div>
      </div>
      </> : null}
      {pendingConnection ? <div
        className="canvas-connection-menu"
        role="dialog"
        aria-label="选择连线关系"
        style={fixedOverlayPoint(pendingConnection.clientX, pendingConnection.clientY, 264, 292)}
        onPointerDown={(event) => event.stopPropagation()}
      >
        <div className="canvas-connection-head"><strong>建立连线</strong><span>{pendingConnection.resolution.dataType} · {pendingConnection.resolution.sourcePort.id} → {pendingConnection.resolution.targetPort.id}</span></div>
        <div className="canvas-connection-endpoints"><span>{edgeNodeLabel(pendingConnection.sourceID)}</span><b>→</b><span>{edgeNodeLabel(pendingConnection.targetID)}</span></div>
        <div className="canvas-connection-options">{pendingConnection.options.map((option, index) => <button key={option.id} type="button" className="canvas-connection-option" autoFocus={index === 0} onClick={() => commitConnection(option)}><strong>{option.label}</strong><small>{option.description}</small></button>)}</div>
        <button type="button" className="btn h-7 w-full justify-center" onClick={() => dismissPendingConnection()}>取消</button>
      </div> : null}
      {portCreateMenu ? <CanvasPortCreateMenu
        items={[
          {id: 'generator', label: '生成节点', description: '描述模型、提示词、参考素材与输出类型', group: '生产节点'},
          {id: 'operation', label: '处理节点', description: '描述确定性媒体加工步骤与参数', group: '生产节点'},
          {id: 'workflow', label: '工作流节点', description: '绑定工作流版本并配置运行输入', group: '生产节点'},
        ]}
        sourceLabel={edgeNodeLabel(portCreateMenu.sourceID)}
        clientX={portCreateMenu.clientX}
        clientY={portCreateMenu.clientY}
        onSelect={(id) => createDownstreamNode(id as 'generator' | 'operation' | 'workflow')}
        onClose={() => setPortCreateMenu(null)}
      /> : null}
      {characterPanelOpen && workspaceRoot ? <div className="fixed inset-0 z-[80] flex justify-end bg-black/55 p-3" role="dialog" aria-modal="true" aria-label="画布角色库">
        <div className="h-[calc(100vh-24px)] w-[min(1180px,96vw)] overflow-auto rounded-xl border p-2 shadow-2xl" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
          <CharacterLibraryPanel
            workspace={workspaceRoot}
            currentCreative={creativeSnapshot as any}
            focusCharacterId={characterFocusID}
            onClose={() => setCharacterPanelOpen(false)}
            onCreativeChange={(next) => onCreativeChange?.(next as any)}
            onNotice={(message) => setDropFeedback({tone: 'ok', text: message})}
            onError={(message) => setDropFeedback({tone: 'error', text: message})}
            onUseInCanvas={(character) => { const id = asText(character.id); if (!id || !onCreateObject) return; void onCreateObject('character', viewportWorldPoint(stageSize.width / 2 - 150, stageSize.height / 2 - 110), id); setCharacterPanelOpen(false); }}
          />
        </div>
      </div> : null}
      {contextMenu ? <CanvasContextMenu request={contextMenu} context={canvasCommandContext} includeAdvanced={experienceMode === 'professional'} additionalCommands={contributionCommands} onSelect={executeCanvasCommand} onClose={() => setContextMenu(null)} /> : null}
    </div>
  );
}























































































