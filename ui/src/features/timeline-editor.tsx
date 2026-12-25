import {FinishedEdition, RenameDelivery} from './finished-edition';
import {currentSeconds, sourceCatalog, sourceSelection, usesFinishedVideo} from '../utils/source-catalog';
import {timelineFps} from './timeline/playback-clock';
import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {createPortal} from 'react-dom';
import {pluginViewportBounds} from '../utils/plugin-viewport';
import {ArrowLeftToLine, ArrowRightToLine, ExternalLink, FileDown, Film, FolderOpen, History as HistoryIcon, Library, Maximize2, MessageSquareText, Mic2, Minimize2, Minus, Music2, PanelLeft, Plus, Redo2, ShieldCheck, SlidersHorizontal, Sparkles, Undo2, Waves, X} from 'lucide-react';
import {useEditorFullscreen} from './timeline/use-editor-fullscreen';
import {ExportCancelled, ExportDetached, useTimelineRenderJob} from './timeline/use-render-job';
import {planClipSplit} from './timeline/split-command';
import {timelineShortcutFocus} from './timeline/shortcut-focus';
import {planClipDelete, rippleDeleteScope, rippleFollowScope} from './timeline/delete-command';
import {planClipTrim, planClipDurationStep, trimShortcut, type ClipTrimPlan, type TrimEdge} from './timeline/trim-command';
import {timelineCommandBlockers} from './timeline/command-blockers';
import {planAddText} from './timeline/text-tools';
import {planSubtitleImport, type SubtitleCue} from './timeline/subtitle-import';
import {SubtitleImportDialog} from './timeline/subtitle-import-dialog';
import {TranscriptionDialog} from './timeline/transcription-dialog';
import {NarrationDialog} from './timeline/narration-dialog';
import {planRecognitionImport, transcriptionBaseline} from './timeline/transcription';
import {SubtitleReplaceDialog} from './timeline/subtitle-replace-dialog';
import {SubtitleEditDialog} from './timeline/subtitle-edit-dialog';
import {CaptionTrackEdit} from './timeline/caption-track-edit';
import type {CaptionEditTarget} from './timeline/subtitle-edit';
import {TextPanel} from './timeline/text-panel';
import {callCapability} from '../api/capability';
import type {Artifact, HistoryEntry, StudioMode, Timeline, TimelineClip, TimelineDiff, TimelineMediaRef, TimelineTool, TimelineTrack, TimelineTextStyle, TimelineTransform} from './timeline/types';
import type {CoverSourceFrame} from '../utils/cover-source-frame';
import {usePersistentState, useArtifactBlob, usePreviewBlob} from './timeline/hooks';
import {EditingSplitter} from './timeline/editing-splitter';
import {clampLayout, dockedEditingLayout, editingLayout} from './timeline/editing-layout';
import {candidateLabel, filenameProblem, candidateRevisionState, deliverySpecState, matchesTimelineVersion, approvedVideoCover, type VideoDimensions} from '../utils/delivery-candidate';
import {CanvasSettings, canvasAspectLabel} from './timeline/canvas-settings';
import {DeliveryProgressDialog, type DeliveryProgress} from './timeline/delivery-progress';

export type TimelineSelectionSnapshot = {id: string; label: string; revision: number};

type DeliveryFileProps = {workspace: string; artifact?: Artifact | null; revision: number; timelineHash?: string;
  onDimensions: (id: string, size: VideoDimensions) => void};
type EditingPanel = 'media' | 'inspector' | 'transcript' | 'history' | 'asset' | 'semantic';

function DeliveryFilePreview(props: DeliveryFileProps) {
  const {workspace, artifact} = props;
  return <DeliveryFilePlayer key={`${workspace}:${artifact?.artifact_id ?? ''}:${artifact?.sha256 ?? ''}`} {...props} />;
}

function DeliveryFilePlayer({workspace, artifact, revision, timelineHash, onDimensions}: DeliveryFileProps) {
  const [retry, setRetry] = useState(0);
  const [metadata, setMetadata] = useState<{width: number; height: number; seconds: number} | null>(null);
  const [playbackError, setPlaybackError] = useState(false);
  const media = useArtifactBlob(workspace, artifact?.artifact_id, Boolean(artifact), artifact?.kind, retry);
  function retryVideo() {
    setPlaybackError(false);
    setMetadata(null);
    setRetry(value => value + 1);
  }
  if (!artifact) return <p className="delivery-file-preview">导出后可在这里播放视频；也可从历史成片中选择。</p>;
  const size = artifact.size ?? 0;
  return <section className="delivery-file-preview" aria-label="所选成片核对">
    <h3>{candidateLabel(artifact)}</h3><p>{candidateRevisionState(artifact, revision, timelineHash)}</p>
    {(metadata || artifact.delivery_spec) && <p data-testid="delivery-file-spec">已有成片 · {(metadata ?? artifact.delivery_spec)?.width}×{(metadata ?? artifact.delivery_spec)?.height}
      {size > 0 && ` · ${(size / 1e6).toFixed(1)} MB`}
      {size > 0 && metadata && metadata.seconds > 0 && ` · 平均总码率 ${(size * 8 / metadata.seconds / 1e6).toFixed(1)} Mbps`}
    </p>}
    {media.error || playbackError ? <UserError error={media.error || '成片无法播放'} context="读取所选成片" onRetry={retryVideo} /> :
      !media.url ? <p role="status">正在读取视频…</p> : <video key={retry} controls src={media.url} preload="metadata" aria-label="导出成片预览"
        onLoadedMetadata={({currentTarget: video}) => {
          const size = {width: video.videoWidth, height: video.videoHeight};
          setMetadata({...size, seconds: video.duration});
          onDimensions(artifact.artifact_id, size);
        }}
        onError={() => setPlaybackError(true)} />}
  </section>;
}
import {TimelineCanvas} from './timeline/canvas';
import {CutTransitionDialog} from './timeline/cut-transition-dialog';
import {transitionCutPairs} from './timeline/cut-transitions';
import {TimelineToolDialog} from './timeline/tool-dialog';
import {ProgramMonitor} from './timeline/program-monitor';
import {UserError} from '../components/ui';
import {friendlyMediaLabel, humanizeQualityStatus} from '../utils/userFacing';
import {MediaLibraryPanel, ClipInspectorPanel, HistoryPanel, TranscriptPanel, AssetBrowserPanel, DiffPanel, SemanticPanel} from './timeline/panels-media-inspector';
import {ExternalMediaLibraryPicker, type AudioPurpose} from './external-media-library';
import {useMediaLibraries} from './use-media-libraries';
import {deliveryLibraryBlocker} from '../utils/media-library';
import {DavinciHandoffPanel} from './davinci-panel';
import {TimelineAudioMixer} from './timeline/audio-mixer';
import {CoverDock} from './cover-dock';
import {AiCreationBar} from './ai-creation-bar';
import {TimelineRoughCutPreview, type TimelineAIRoughCutPlan} from './timeline-roughcut-preview';
import {createTimelineChangePlan, type CreativeChangePlanEnvelope} from '../utils/creative-change-plan';
import {replaceTimelinePreview} from '../utils/timeline-commit-state';
import {retryCapacity} from '../utils/capability-retry';
import {exportBlockersText} from '../utils/export-blockers';
import {timelineStageView} from '../utils/timeline-stage';
import {timelineClipMatchesObject, type CreativeObjectRef} from './cross-view-selection';
import {useEditorNavigationGuard} from '../components/navigation-guard';
import {useConfirm} from '../components/confirm-dialog';
import {LocalDraftRecovery, useLocalDraft} from '../components/local-draft-recovery';
import {draftStorageKey} from '../utils/local-draft';
import {mediaImportPlan, audioImportPlan} from '../utils/timeline-import';
import {videoArtifacts as deliveryArtifacts} from '../utils/project-status';
import {latestExportedFiles, openDeliveryArtifact} from '../utils/delivery-output';

type DeliveryBatch = {id: string; naming?: import('../types').DeliveryNaming; filename?: string; planned_filename?: string; keep_version?: boolean; replaces?: string};
type DeliveryDirectoryPlan = {filename: string; cover_stem: string; naming_pattern?: string; path: string; root: string; previous_batch_id?: string};

type DeliveryIntent = {
  grade?: {name: string; sha256: string};
  includeCover: boolean;
  outputDir: string;
  libraryId: string;
  filename: string;
  preset: string;
  size: VideoDimensions;
  burnSubtitles: boolean;
  videoId?: string;
  coverId?: string;
  batch?: DeliveryBatch;
  directory?: string;
};

function newDeliveryBatchId() {
  const timestamp = new Intl.DateTimeFormat('sv-SE', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
  }).format(new Date()).replace(/\s+/, '_').replaceAll(':', '-');
  return timestamp + '-' + crypto.randomUUID().replaceAll('-', '').slice(0, 12);
}

function commentCategoryLabel(category: string): string {
  const labels: Record<string, string> = {general: '整体', picture: '画面', sound: '声音', subtitle: '字幕', edit: '剪辑'};
  return labels[category] ?? '其他';
}

function commentStatusLabel(status: string): string {
  if (status === 'resolved') return '已处理';
  if (status === 'ignored') return '已忽略';
  return '待处理';
}

function timelinePreviewKey(timeline: Timeline | null) {
  if (!timeline) return '';
  return (timeline.media ?? []).map((item) => `${item.id}:${item.kind}:${item.uri}`).join('|');
}

function timelinePreviewPlan(timeline: Timeline) {
  const used = new Set(timeline.tracks.filter((track) => track.kind === 'video' && !track.muted).flatMap((track) => track.clips.map((clip) => clip.media_id).filter(Boolean)));
  const videoPaths: Record<string, string> = {};
  const imagePaths: Record<string, string> = {};
  for (const item of timeline.media ?? []) {
    if (!used.has(item.id) || !item.uri) continue;
    if (item.kind === 'video') videoPaths[item.id] = item.uri;
    else if (item.kind === 'image') imagePaths[item.id] = item.uri;
  }
  return {videoPaths, imagePaths};
}

export function TimelineEditor({workspace, projectId, profile, namingPattern, projectName = '', defaultDeliveryPreset = 'douyin', artifacts = [], durationConflictReason = '', onSaved, onReview, active = true, initialMode = 'easy', onModeChange, focusObject, onFocusConsumed, onSelectionChange, deliveryCandidateId = '', initialDeliverySection = 'settings'}: {
  workspace: string;
  projectId: string;
  profile?: import('../types').EditingProfile;
  namingPattern?: string;
  projectName?: string;
  defaultDeliveryPreset?: string;
  artifacts?: Artifact[];
  durationConflictReason?: string;
  onSaved?: () => void | Promise<void>;
  onReview?: (videoId?: string) => void;
  active?: boolean;
  initialMode?: StudioMode;
  onModeChange?: (mode: StudioMode) => void;
  deliveryCandidateId?: string;
  initialDeliverySection?: 'settings' | 'cover';
  focusObject?: CreativeObjectRef | null;
  onFocusConsumed?: () => void;
  onSelectionChange?: (selection: TimelineSelectionSnapshot | null) => void;
}) {
  const confirm = useConfirm();
  const editorFullscreen = useEditorFullscreen(active);
  const fullscreenControl = <button ref={editorFullscreen.triggerRef} type="button" className="btn btn-ghost timeline-fullscreen-toggle" data-testid="timeline-fullscreen-toggle" aria-label={editorFullscreen.expanded ? '退出全屏剪辑' : '全屏剪辑'} aria-pressed={editorFullscreen.expanded} disabled={editorFullscreen.pending} title={editorFullscreen.expanded ? '退出全屏剪辑（Esc）' : '全屏显示素材、监视器、时间轴与属性面板'} onClick={() => void editorFullscreen.toggle()}>{editorFullscreen.expanded ? <Minimize2 size={16} /> : <Maximize2 size={16} />}{editorFullscreen.expanded ? '退出全屏' : '全屏剪辑'}</button>;
  const fullscreenMessage = editorFullscreen.message ? <p className="timeline-fullscreen-message" role="status">{editorFullscreen.message}</p> : null;
  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [timelineLoading, setTimelineLoading] = useState(true);
  const timelineRef = useRef<Timeline | null>(null);
  useEffect(() => { timelineRef.current = timeline; }, [timeline]);
  const [selected, setSelected] = useState('');
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const selectionRef = useRef<{ids: string[]; primary: string}>({ids: [], primary: ''});
  const [busy, setBusy] = useState(false);
  const exportJob = useTimelineRenderJob(workspace, projectId);
  const [tool, setTool] = usePersistentState<TimelineTool>('himind.timeline.tool', 'select');
  const [playing, setPlaying] = useState(false);
  const [colorVerifySignal, setColorVerifySignal] = useState(0);
  const [audioLevels, setAudioLevels] = useState<Record<string, number>>({});
  const [historyEntries, setHistoryEntries] = useState<HistoryEntry[]>([]);
  const [historyDiff, setHistoryDiff] = useState<TimelineDiff | null>(null);
  const [commandBusy, setCommandBusy] = useState(false);
  const [pendingCommands, setPendingCommands] = useState<{commands: Array<Record<string, unknown>>; diff: TimelineDiff; label: string} | null>(null);
  const [aiChangePlan, setAiChangePlan] = useState<CreativeChangePlanEnvelope | null>(null);
  const [aiPlanPreviewOpen, setAiPlanPreviewOpen] = useState(false);
  const [aiPlanApplied, setAiPlanApplied] = useState(false);
  const [aiPlanError, setAiPlanError] = useState('');
  const [toolDialog, setToolDialog] = useState<'auto' | 'media' | 'sequence' | 'subtitles' | 'subtitle-replace' | 'transcription' | 'narration' | null>(null);
  const [captionEdit, setCaptionEdit] = useState<CaptionEditTarget | null>(null);
  const [transitionClipId, setTransitionClipId] = useState('');
  const [captionTrackEditOpen, setCaptionTrackEditOpen] = useState(false);
  const [autoRequest, setAutoRequest] = useState('');
  const [generatedPreview, setGeneratedPreview] = useState<{timeline: Timeline; base: Timeline | null; label: string} | null>(null);
  const [transcriptOpen, setTranscriptOpen] = useState(false);
  const [textPanelMode, setTextPanelMode] = useState<'text' | 'captions'>('text');
  const [historyOpen, setHistoryOpen] = useState(false);
  const [assetOpen, setAssetOpen] = useState(false);
  const [semanticOpen, setSemanticOpen] = useState(false);
  const [semanticQuery, setSemanticQuery] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [savedRevision, setSavedRevision] = useState(0);
  const [dirty, setDirty] = useState(false);
  const pendingCommandsRef = useRef<Array<Record<string, unknown>>>([]);
  const savedTimelineRef = useRef<Timeline | null>(null);
  const [playhead, setPlayhead] = useState(0);
  const recovery = useLocalDraft({storageKey: draftStorageKey(workspace, projectId, 'timeline'), base: String(savedRevision), ready: !timelineLoading, dirty, value: timeline ? {projectId, timeline, commands: pendingCommandsRef.current} : null});


  const deliveryScope = JSON.stringify([workspace, projectId]);
  const [keepDeliveryVersion, setKeepDeliveryVersion] = useState(false);
  const [deliveryLibraryID, setDeliveryLibraryID] = usePersistentState<string>('himind.workbench.delivery.media-library-id.' + deliveryScope, '');
  const [externalLibraryOpen, setExternalLibraryOpen] = useState<false | 'media' | 'music'>(false);
  const [davinciOpen, setDavinciOpen] = useState(false);
  const davinciTriggerRef = useRef<HTMLButtonElement | null>(null);
  const [moreMenuOpen, setMoreMenuOpen] = useState(false);
  const [moreMenuPosition, setMoreMenuPosition] = useState<{top: number; left?: number; right?: number; compact: boolean} | null>(null);
  const moreMenuTriggerRef = useRef<HTMLButtonElement | null>(null);
  const moreMenuPopoverRef = useRef<HTMLDivElement | null>(null);
  const [deliveryProgress, setDeliveryProgress] = useState<DeliveryProgress | null>(null);
  const [deliveryProgressOpen, setDeliveryProgressOpen] = useState(false);
  const [deliveryOpenError, setDeliveryOpenError] = useState('');
  const deliveryInFlight = useRef(false);
  const [deliveryIntent, setDeliveryIntent] = usePersistentState<DeliveryIntent | null>(`himind.delivery.v1:${workspace}:${projectId}`, null);
  const [nextDeliveryBatchId, setNextDeliveryBatchId] = useState(newDeliveryBatchId);
  const [deliveryDirectoryPlan, setDeliveryDirectoryPlan] = useState<{key: string; plan?: DeliveryDirectoryPlan; error?: string}>();
  const [directoryPlanAttempt, setDirectoryPlanAttempt] = useState(0);
  const [coverDraftChanged, setCoverDraftChanged] = useState(false);
  const [deliverySection, setDeliverySection] = useState<'settings' | 'cover'>(initialDeliverySection);
  useEffect(() => {setDeliverySection(initialDeliverySection);}, [initialDeliverySection]);
  const [deliveryDialog, setDeliveryDialog] = useState<'history' | 'checks' | 'edition' | 'rename' | null>(null);
  const [liveProfile, setLiveProfile] = useState<import('../types').EditingProfile>();
  const [gradeChoice, setGradeChoice] = useState<boolean>();
  const hasFinishedInput = useMemo(() => usesFinishedVideo(artifacts, timeline, workspace), [artifacts, timeline, workspace]);
  const gradeEnabled = gradeChoice ?? !hasFinishedInput;
  useEffect(() => setGradeChoice(undefined), [workspace, projectId, hasFinishedInput]);
  const [editionFiles, setEditionFiles] = useState<string[]>([]);
  const [selectedDeliveryId, setSelectedDeliveryId] = useState('');
  const [selectedCoverFrame, setSelectedCoverFrame] = useState<CoverSourceFrame | null | undefined>(undefined);
  useEffect(() => { setSelectedDeliveryId(deliveryCandidateId); }, [deliveryCandidateId, projectId]);
  const [missingMedia, setMissingMedia] = useState<string[]>([]);
  const [pendingRenderRetention, setPendingRenderRetention] = useState<'working_draft' | 'independent'>('working_draft');
  const [relinkMap, setRelinkMap] = useState<Record<string, string>>({});
  const [skipMissing, setSkipMissing] = useState<Record<string, boolean>>({});
  const [sourceIn, setSourceIn] = useState(0);
  const [sourceOut, setSourceOut] = useState(90);
  const [sourceVideoMeta, setSourceVideoMeta] = useState<{width: number; height: number} | null>(null);

  const [undoStack, setUndoStack] = useState<Timeline[]>([]);
  const [redoStack, setRedoStack] = useState<Timeline[]>([]);
  const [snap, setSnap] = usePersistentState('himind.timeline.snap', true);
  const [rippleFollow, setRippleFollow] = usePersistentState('himind.timeline.rippleFollow', false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [aiDialogOpen, setAiDialogOpen] = useState(false);
  const [aiDraft, setAiDraft] = useState('');
  const [mode, setMode] = useState<StudioMode>(initialMode);
  const deliveryBatchId = deliveryIntent?.batch?.id ?? nextDeliveryBatchId;
  const {libraries: mediaLibraries, state: mediaLibraryState, error: mediaLibraryError, reload: reloadMediaLibraries} = useMediaLibraries(active && mode === 'deliver');
  const mediaLibraryBlocker = deliveryLibraryBlocker(deliveryLibraryID, mediaLibraries, mediaLibraryState);

  useLayoutEffect(() => {
    if (!moreMenuOpen) {
      setMoreMenuPosition(null);
      return;
    }
    const updatePosition = () => {
      const trigger = moreMenuTriggerRef.current;
      if (!trigger) return;
      const rect = trigger.getBoundingClientRect();
      const viewport = pluginViewportBounds();
      const compact = window.innerWidth <= 680;
      setMoreMenuPosition(compact
        ? {top: rect.bottom - viewport.top + 6, left: 8, right: 8, compact: true}
        : {top: rect.bottom - viewport.top + 6, right: Math.max(8, viewport.right - rect.right), compact: false});
    };
    updatePosition();
    window.addEventListener('resize', updatePosition);
    window.addEventListener('scroll', updatePosition, true);
    const frame = window.requestAnimationFrame(() => {
      moreMenuPopoverRef.current?.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus();
    });
    const closeOutside = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (target && (moreMenuTriggerRef.current?.contains(target) || moreMenuPopoverRef.current?.contains(target))) return;
      setMoreMenuOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      setMoreMenuOpen(false);
      moreMenuTriggerRef.current?.focus();
    };
    document.addEventListener('pointerdown', closeOutside);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      window.cancelAnimationFrame(frame);
      window.removeEventListener('resize', updatePosition);
      window.removeEventListener('scroll', updatePosition, true);
      document.removeEventListener('pointerdown', closeOutside);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [moreMenuOpen]);

  useEffect(() => {
    setMode(initialMode === 'deliver' ? 'deliver' : 'pro');
  }, [initialMode]);
  const stageView = timelineStageView(mode);
  const [chosenIds, setChosenIds] = useState<string[] | null>(null);
  const [reuseDelivery, setReuseDelivery] = useState(false);
  const [offline, setOffline] = useState<string[]>([]);
  const [requestedSeconds, setTargetDuration] = useState<number>();
  const targetDuration = requestedSeconds ?? currentSeconds(timeline) ?? profile?.defaults.planning_seconds ?? 15;
  const [deliveryPreset, setDeliveryPreset] = useState(defaultDeliveryPreset);
  const [includeCover, setIncludeCover] = useState(true);
  const [releaseIntent, setReleaseIntent] = useState<'public_noncommercial' | 'public_commercial'>('public_noncommercial');
  const [rightsResult, setRightsResult] = useState<any>(null);
  const [rightsCheckSnapshot, setRightsCheckSnapshot] = useState<Timeline | null>(null);
  const [rightsBusy, setRightsBusy] = useState(false);
  const [burnSubtitles, setBurnSubtitles] = useState(false);
  const [qaSnapshot, setQaSnapshot] = useState<{timeline: Timeline; preset: string; result: any} | null>(null);
  const qaResult = qaSnapshot?.timeline === timeline && qaSnapshot.preset === deliveryPreset ? qaSnapshot.result : null;
  const canvasWidth = timeline?.canvas.width;
  const canvasHeight = timeline?.canvas.height;
  const [presetCatalog, setPresetCatalog] = useState<{
    width: number; height: number; presets: Array<{id: string; crf: number; max_rate?: string}>;
    outputs: Record<string, {width: number; height: number}>;
  } | null>(null);
  const [presetCatalogError, setPresetCatalogError] = useState(false);
  const [presetCatalogAttempt, setPresetCatalogAttempt] = useState(0);
  useEffect(() => {
    if (!active || mode !== 'deliver' || !canvasWidth || !canvasHeight) return;
    let current = true;
    setPresetCatalogError(false);
    void retryCapacity(() => callCapability<Pick<NonNullable<typeof presetCatalog>, 'outputs' | 'presets'>>(
      'media.workbench.delivery.presets', {width: canvasWidth, height: canvasHeight}), () => current)
      .then(result => {
        if (!current) return;
        if (result?.outputs && Array.isArray(result.presets)) setPresetCatalog({...result, width: canvasWidth, height: canvasHeight});
        else setPresetCatalogError(true);
      })
      .catch(() => { if (current) setPresetCatalogError(true); });
    return () => {current = false;};
  }, [active, mode, canvasWidth, canvasHeight, presetCatalogAttempt]);
  const outputSize = presetCatalog?.width === canvasWidth && presetCatalog?.height === canvasHeight
    ? presetCatalog?.outputs[deliveryPreset] : undefined;
  const outputPreset = outputSize && presetCatalog?.presets.find(preset => preset.id === deliveryPreset);
  const [mediaCatalog, setMediaCatalog] = useState<TimelineMediaRef[]>([]);
  const [proxyBusy, setProxyBusy] = useState(false);
  const [previewPaths, setPreviewPaths] = useState<Record<string, string>>({});
  const [previewSizes, setPreviewSizes] = useState<Record<string, {width: number; height: number}>>({});
  const [previewPending, setPreviewPending] = useState(false);
  const [previewError, setPreviewError] = useState('');
  const previewKeyRef = useRef('');
  const [creativeLyricMarkers, setCreativeLyricMarkers] = useState<NonNullable<Timeline['markers']>>([]);
  const [templateId, setTemplateId] = useState('hook-proof-payoff');
  const [searchQuery, setSearchQuery] = useState('合肥');
  const [searchHits, setSearchHits] = useState<any[]>([]);
  const [roughCutBusy, setRoughCutBusy] = useState(false);
  const [commentsOpen, setCommentsOpen] = useState(false);
  const [comments, setComments] = useState<any[]>([]);
  const [commentText, setCommentText] = useState('');
  const [beatPath, setBeatPath] = useState('');
  const [probedDeliveries, setProbedDeliveries] = useState<Record<string, VideoDimensions>>({});
  const [mediaPanelOpen, setMediaPanelOpen] = usePersistentState('himind.timeline.layout.mediaOpen', false);
  const [sourceMonitorOpen, setSourceMonitorOpen] = usePersistentState('himind.timeline.layout.sourceMonitorOpen', false);
  const [inspectorPanelOpen, setInspectorPanelOpen] = useState(false);
  const [mediaPanelWidth, setMediaPanelWidth] = usePersistentState<number>('himind.timeline.layout.mediaWidth', editingLayout.leftDefault);
  const [inspectorPanelWidth, setInspectorPanelWidth] = usePersistentState<number>('himind.timeline.layout.inspectorWidth', editingLayout.rightDefault);
  const [portraitSide, setPortraitSide] = usePersistentState('himind.timeline.layout.portraitSide', false);
  const [timelineHeight, setTimelineHeight] = usePersistentState('himind.timeline.layout.timelineHeight', 0);
  const [sourceWidth, setSourceWidth] = usePersistentState<number>('himind.timeline.layout.sourceWidth', editingLayout.sourceDefault);
  const [leftDraft, setLeftDraft] = useState<number | null>(null);
  const [rightDraft, setRightDraft] = useState<number | null>(null);
  const [heightDraft, setHeightDraft] = useState<number | null>(null);
  const [sourceDraft, setSourceDraft] = useState<number | null>(null);
  const [drawer, setDrawer] = useState<EditingPanel | null>(null);
  const [editingBox, setEditingBox] = useState({width: 0, height: 0});
  const editingRef = useRef<HTMLDivElement>(null);
  const editingVisible = Boolean(timeline) && mode !== 'deliver';
  useLayoutEffect(() => {
    const element = editingRef.current;
    if (!editingVisible || !element) return;
    const measure = () => {
      const {width, height} = element.getBoundingClientRect();
      setEditingBox(current => current.width === width && current.height === height ? current : {width, height});
    };
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    measure();
    return () => observer.disconnect();
  }, [editingVisible]);
  const leftPanel = semanticOpen ? 'semantic' : assetOpen ? 'asset' : historyOpen ? 'history' : transcriptOpen ? 'transcript' : mediaPanelOpen ? 'media' : null;
  const dock = dockedEditingLayout(editingBox.width, Boolean(leftPanel), inspectorPanelOpen, leftDraft ?? mediaPanelWidth, rightDraft ?? inspectorPanelWidth);
  const visibleLeft = dock.docked ? leftPanel : drawer !== 'inspector' && drawer === leftPanel ? drawer : null;
  const visibleRight = inspectorPanelOpen && (dock.docked || drawer === 'inspector');
  const drawerOpen = !dock.docked && Boolean(visibleLeft || visibleRight);
  const centerWidth = editingBox.width - dock.left - dock.right;
  const sourcePercent = clampLayout(sourceDraft ?? sourceWidth, editingLayout.sourceMin, editingLayout.sourceMax);
  const monitorMin = editingBox.height < 380 ? editingLayout.compactMonitorMin : editingLayout.monitorMin;
  const trackMin = centerWidth <= 420 ? 196 : editingLayout.timelineMin;
  const maxTimelineHeight = Math.max(trackMin, Math.floor(editingBox.height - monitorMin - editingLayout.divider));
  const portraitCanvas = (timeline?.canvas.height ?? 0) > (timeline?.canvas.width ?? 0);
  const compactPortrait = portraitCanvas && editingBox.height < 620;
  const defaultTrackHeight = compactPortrait ? Math.max(152, Math.round(editingBox.height * .33)) : editingLayout.timelineDefault;
  const effectiveTimelineHeight = clampLayout(heightDraft ?? (timelineHeight || defaultTrackHeight), trackMin, maxTimelineHeight);
  function selectClips(ids: string[], primary?: string) {
    const nextPrimary = primary ?? ids[0] ?? '';
    selectionRef.current = {ids, primary: nextPrimary};
    setSelectedIds(ids);
    setSelected(nextPrimary);
  }
  function selectClip(id: string) { selectClips(id ? [id] : []); }
  function pushHistory(label: string, snapshot: Timeline) {
    setHistoryEntries((items) => [...items, {id: `hist-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`, label, revision: snapshot.revision, timeline: snapshot, createdAt: Date.now()}].slice(-60));
  }
  async function load() {
    setTimelineLoading(true);
    setError('');
    try {
      const result = await retryCapacity(() => callCapability<any>('media.workbench.timeline.get', {workspace_root: workspace, project_id: projectId}));
      const loaded = result?.state === 'ready' ? result.timeline : null;
      timelineRef.current = loaded;
      savedTimelineRef.current = loaded;
      setTimeline(loaded);
      setSavedRevision(result?.state === 'ready' ? result.timeline.revision : 0);
      setDirty(false);
      pendingCommandsRef.current = [];
      selectionRef.current = {ids: [], primary: ''};
      setSelected(''); setSelectedIds([]);
      setPlayhead(0);
      setPlaying(false);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setTimeline(null);
      setError(message);
    } finally {
      setTimelineLoading(false);
    }
  }
  useEffect(() => { void load(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [workspace, projectId]);
  useEffect(() => {
    if (timelineLoading || !focusObject) return;
    if (timeline && focusObject.type === 'timeline_time') {
      const seconds = Math.max(0, Number(focusObject.id) || 0);
      const frame = Math.min(timeline.duration_frames - 1, Math.round(seconds * timeline.timebase.num / (timeline.timebase.den || 1)));
      setPlayhead(Math.max(0, frame));
      const clip = timeline.tracks.flatMap((track) => track.clips).find((item) => item.start_frame <= frame && item.start_frame + item.duration_frames > frame);
      if (clip) selectClips([clip.id]);
      setNotice('已定位到当前时间线的对应时间；旧成片的剪辑可能与当前版不同。');
      onFocusConsumed?.(); return;
    }
    if (!timeline) {
      setNotice(`项目还没有时间线，已保留 ${focusObject.type} ${focusObject.id} 的跨视图选择，未创建或改写片段。`);
      onFocusConsumed?.();
      return;
    }
    const clip = timeline.tracks.flatMap((track) => track.clips).find((item) => timelineClipMatchesObject(item as unknown as Record<string, any>, focusObject));
    if (clip) {
      selectClips([clip.id]);
      setPlayhead(Math.max(0, Number(clip.start_frame) || 0));
      setNotice(`已按 ${focusObject.type} ${focusObject.id} 定位到时间线片段`);
    } else {
      setNotice(`时间线尚未包含 ${focusObject.type} ${focusObject.id}，未改写任何片段。`);
    }
    onFocusConsumed?.();
  }, [timeline, timelineLoading, focusObject?.type, focusObject?.id, onFocusConsumed]);
  useEffect(() => {
    if (!timeline) return;
    const max = Math.max(0, timeline.duration_frames - 1);
    setPlayhead((frame) => Math.min(frame, max));
  }, [timeline]);
  const previewMediaKey = useMemo(() => timelinePreviewKey(timeline), [timeline]);
  useEffect(() => {
    if (timeline) void preparePreview(timeline);
    // The media key only changes when paths/kinds change; clip edits must not rebuild proxies.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [previewMediaKey, workspace]);

  useEffect(() => {
    let active = true;
    if (!workspace || !projectId) {
      setCreativeLyricMarkers([]);
      return () => { active = false; };
    }
    void (async () => {
      try {
        const project = await callCapability<any>('media.workbench.project.get', {workspace_root: workspace, project_id: projectId});
        const creativeID = String(project?.project?.source_creative_id || '').trim();
        if (!creativeID) {
          if (active) setCreativeLyricMarkers([]);
          return;
        }
        const loaded = await callCapability<any>('media.workbench.creative.get', {workspace_root: workspace, creative_id: creativeID});
        const cues = loaded?.creative?.production?.data?.lyric_cues;
        if (!active) return;
        if (!Array.isArray(cues)) {
          setCreativeLyricMarkers([]);
          return;
        }
        const fps = timelineFps(timelineRef.current?.timebase);
        setCreativeLyricMarkers(cues.flatMap((cue: any, index: number) => {
          const text = String(cue?.text || '').trim();
          const start = Number(cue?.start);
          const end = Number(cue?.end);
          if (!text || !Number.isFinite(start) || !Number.isFinite(end) || start < 0 || end <= start) return [];
          return [{id: `creative-lyric-${index + 1}`, frame: Math.round(start * fps), end_frame: Math.round(end * fps), label: text, kind: 'lyric', source: 'creative.production.data.lyric_cues'}];
        }));
      } catch {
        if (active) setCreativeLyricMarkers([]);
      }
    })();
    return () => { active = false; };
  }, [projectId, workspace]);

  const renderedTimeline = useMemo(() => {
    if (!timeline || !creativeLyricMarkers.length) return timeline;
    const nonCreativeLyrics = (timeline.markers ?? []).filter((marker) => marker.source !== 'creative.production.data.lyric_cues');
    return {...timeline, markers: [...nonCreativeLyrics, ...creativeLyricMarkers]};
  }, [creativeLyricMarkers, timeline]);
  const transitionPair = transitionClipId && timeline ? transitionCutPairs(timeline).find(pair => pair.right.id === transitionClipId) : undefined;

  async function apply(commands: Array<Record<string, unknown>>, media?: TimelineMediaRef): Promise<boolean> {
    const currentTimeline = timelineRef.current ?? timeline;
    if (!currentTimeline) return false;
    setBusy(true); setError(''); setNotice('');
    try {
      const input = media ? {...currentTimeline, media: [...(currentTimeline.media ?? []).filter((item) => item.id !== media.id), media]} : currentTimeline;
      const result = await callCapability<any>('media.workbench.timeline.apply', {workspace_root: workspace, project_id: projectId, timeline: input, commands});
      if (result?.ok) {
        setUndoStack((stack) => [...stack, currentTimeline].slice(-50));
        setRedoStack([]);
        timelineRef.current = result.timeline;
        setTimeline(result.timeline);
        pendingCommandsRef.current = [...pendingCommandsRef.current, ...commands];
        setDirty(true);
        setNotice(`有未保存修改 · ${pendingCommandsRef.current.length} 项`);
        const nextIDs = new Set<string>((result.timeline?.tracks ?? []).flatMap((track: TimelineTrack) => track.clips.map((clip) => clip.id)));
        const current = selectionRef.current;
        const alive = current.ids.filter((id) => nextIDs.has(id));
        const nextPrimary = alive.includes(current.primary) ? current.primary : (alive[0] ?? '');
        selectionRef.current = {ids: alive, primary: nextPrimary};
        setSelectedIds(alive);
        setSelected(nextPrimary);
        return true;
      }
      setError(timelineCommandBlockers(result?.blockers) || '修改没有完成，请重试。');
      return false;
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      return false;
    } finally {
      setBusy(false);
    }
  }  function invalidatePendingCommands() {
    const next = replaceTimelinePreview(
      {dirty, pending: pendingCommandsRef.current},
      timelineRef.current,
      savedTimelineRef.current,
    );
    pendingCommandsRef.current = next.pending;
    setDirty(next.dirty);
    if (!next.dirty) recovery.revertEdits();
  }
  function undo() {
    if (!undoStack.length || !timeline) return;
    const previous = undoStack[undoStack.length - 1];
    setUndoStack((stack) => stack.slice(0, -1));
    setRedoStack((stack) => [...stack, timeline].slice(-50));
    timelineRef.current = previous;
    setTimeline(previous);
    invalidatePendingCommands();
    setAiPlanApplied(false);
    setNotice(replaceTimelinePreview({dirty, pending: []}, previous, savedTimelineRef.current).dirty ? '已撤销 · 有未保存修改' : '已撤销到已保存版本');
  }
  function redo() {
    if (!redoStack.length || !timeline) return;
    const next = redoStack[redoStack.length - 1];
    setRedoStack((stack) => stack.slice(0, -1));
    setUndoStack((stack) => [...stack, timeline].slice(-50));
    timelineRef.current = next;
    setTimeline(next);
    invalidatePendingCommands();
    setNotice(replaceTimelinePreview({dirty, pending: []}, next, savedTimelineRef.current).dirty ? '已重做 · 有未保存修改' : '已重做到已保存版本');
  }
  async function save(): Promise<boolean> {
    if (busy || commandBusy) return false;
    if (!dirty) return true;
    if (!timeline) return false;
    setBusy(true); setError(''); setNotice('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.save', {
        workspace_root: workspace, project_id: projectId,
        timeline, expected_revision: savedRevision, commands: pendingCommandsRef.current,
      });
      if (result?.ok) {
        setTimeline(result.timeline);
        timelineRef.current = result.timeline;
        savedTimelineRef.current = result.timeline;
        setSavedRevision(result.revision ?? result.timeline.revision);
        pendingCommandsRef.current = [];
        setDirty(false);
        recovery.clear();
        setNotice(`已保存为第 ${result.revision} 版`);
        // A failed summary refresh must not turn a persisted save into a failure.
        try { await onSaved?.(); } catch { setNotice('时间线已保存，项目摘要暂未刷新。'); }
        return true;
      } else setError((result?.blockers ?? []).join('；') || '保存没有完成，请重试。');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally { setBusy(false); }
    return false;
  }
  function discardEdits() {
    recovery.clear();
    const saved = savedTimelineRef.current;
    timelineRef.current = saved;
    setTimeline(saved);
    pendingCommandsRef.current = [];
    setPendingCommands(null);
    setGeneratedPreview(null);
    setUndoStack([]);
    setRedoStack([]);
    setDirty(false);
    setPlaying(false);
    setError('');
    setNotice('已恢复到已保存版本');
  }
  useEditorNavigationGuard({label: `${projectName || '当前项目'}的时间线`, dirty, busy: busy || commandBusy || timelineLoading, save, discard: discardEdits});
  function insertWithRange() {
    if (!selectedClip || !timeline) return;
    const inFrame = Math.max(0, Math.min(sourceIn, sourceOut - 1));
    const outFrame = Math.max(inFrame + 1, sourceOut);
    void apply([{
      op: 'insert', track_id: selectedClip.track_id, at_frame: playhead,
      clip: {
        id: `clip-${Date.now()}`, media_id: selectedClip.media_id, track_id: selectedClip.track_id,
        start_frame: playhead, duration_frames: outFrame - inFrame, source_in_frame: inFrame, source_out_frame: outFrame, speed: 1,
      },
    }]);
  }
  async function newTimeline(artifact?: Artifact, media?: TimelineMediaRef) {
    const [num, den = 1] = (media?.fps || '').split('/').map(Number);
    const timebase = Number.isInteger(num) && num > 0 && Number.isInteger(den) && den > 0 ? {num, den} : {num: 30, den: 1};
    const importedDuration = mediaImportPlan({timebase, tracks: []}, artifact || {artifact_id: ''}, media).duration;
    const canvas = media?.width && media?.height ? {width: media.width, height: media.height} : {width: 1080, height: 1920};
    const next: Timeline = {schema: 'himind.timeline.v1', revision: savedRevision, timebase, duration_frames: artifact ? importedDuration : Math.max(90, Math.round(targetDuration * 30)), canvas, tracks: [{id: 'V1', kind: 'video', index: 0, clips: []}], media: []};
    timelineRef.current = next; setTimeline(next); setDirty(true); setNotice('已建立时间线草稿，保存后写入项目。');
    if (artifact) return apply(mediaImportPlan(next, artifact, media).commands, media);
    return true;
  }
  function restoreDraft(draft: {projectId: string; timeline: Timeline; commands: Array<Record<string, unknown>>}) {
    if (!Array.isArray(draft.timeline?.tracks) || draft.projectId !== projectId) { setError('草稿与当前项目不匹配，请下载核对。'); return false; }
    timelineRef.current = draft.timeline; setTimeline(draft.timeline); pendingCommandsRef.current = draft.commands || [];
    setDirty(true); setPlaying(false); setUndoStack([]); setRedoStack([]); setNotice('已恢复本机草稿，保存后才会写入项目。');
    return true;
  }
  async function importedMedia(artifact: Artifact, audioPurpose?: AudioPurpose) {
    const result = await callCapability<{items: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {workspace_root: workspace, media_paths: {[artifact.artifact_id]: artifact.path}});
    const media = result.items?.[0];
    if (!media) throw new Error('素材已登记，但无法读取媒体信息。请重试导入。');
    const current = timelineRef.current;
    const inserted = audioPurpose
      ? Boolean(current && await apply(audioImportPlan(current, media, audioPurpose, playhead), media))
      : !current ? await newTimeline(artifact, media) : await insertArtifact(artifact, undefined, playhead, media);
    if (!inserted) throw new Error('素材已登记，但未加入时间线。请检查剪辑错误后重试。');
    setExternalLibraryOpen(false);
    const destination = audioPurpose === 'music' ? '配乐轨' : audioPurpose === 'sfx' ? '音效轨' : '时间线';
    setNotice(`已将「${artifact.title || artifact.artifact_id}」加入${destination}，保存后保留剪辑。`); void onSaved?.();
  }
  async function startFromVideo(artifact: Artifact) {
    setBusy(true);
    setError('');
    try {
      const result = await callCapability<{items: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {workspace_root: workspace, media_paths: {[artifact.artifact_id]: artifact.path}});
      const media = result.items?.find(item => item.id === artifact.artifact_id);
      if (!media?.video_duration_seconds) throw new Error('无法读取所选视频的时长。');
      await newTimeline(artifact, media);
    } catch (err) {
      setNotice(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }
  async function addNarration(media: TimelineMediaRef, startFrame: number) {
    const current = timelineRef.current;
    if (!current || busy || commandBusy) return false;
    return apply(audioImportPlan(current, media, 'narration', startFrame), media);
  }
  async function insertArtifact(artifact: {artifact_id: string; kind?: string}, trackId?: string, atFrame = playhead, media?: TimelineMediaRef) {
    const current = timelineRef.current;
    if (!current) return false;
    let source = media || current.media?.find((item) => item.id === artifact.artifact_id);
    if (!source) {
      const item = artifacts.find((item) => item.artifact_id === artifact.artifact_id);
      if (!item?.path) { setError('无法读取素材路径，请从资源库重新导入。'); return false; }
      try {
        const catalog = await callCapability<{items: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {workspace_root: workspace, media_paths: {[artifact.artifact_id]: item.path}});
        source = catalog.items?.[0];
        if (!source) { setError('无法读取媒体信息，请重试导入。'); return false; }
      } catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)); return false; }
    }
    return apply(mediaImportPlan(current, artifact, source, atFrame, trackId).commands, source);
  }
  const inputs = useMemo(() => sourceCatalog(artifacts, timeline, workspace), [artifacts, timeline, workspace]);
  const originals = inputs.filter(item => item.kind.startsWith('video/'));
  const deliveryCandidates = deliveryArtifacts(artifacts).filter((item) => item.ready !== false);
  const lastExport = deliveryProgress?.phase === 'finished' && deliveryProgress.videoId && deliveryProgress.publishedVideo
    ? {video_id: deliveryProgress.videoId, video_path: deliveryProgress.publishedVideo, cover_path: deliveryProgress.publishedCover}
    : latestExportedFiles(deliveryCandidates);
  const [savedTimelineHash, setSavedTimelineHash] = useState('');
  const currentDeliveries = !dirty && timeline ? deliveryCandidates.filter((item) =>
    matchesTimelineVersion(item, timeline.revision, savedTimelineHash)) : [];
  const currentDelivery = currentDeliveries[0]?.renderer === 'external-finish' || currentDeliveries[0]?.renderer?.startsWith('account-grade/') ? currentDeliveries[0] : currentDeliveries.find(item => deliverySpecState(item, outputSize, deliveryPreset, probedDeliveries[item.artifact_id]) === 'matched')
    ?? currentDeliveries[0];
  const preferredDeliveryId = selectedDeliveryId || deliveryIntent?.videoId;
  const selectedDelivery = deliveryCandidates.find(item => item.artifact_id === preferredDeliveryId) ?? currentDelivery;
  const selectedDeliveryCurrent = Boolean(selectedDelivery && !dirty && matchesTimelineVersion(selectedDelivery, timeline?.revision, savedTimelineHash));
  const [filenameEdit, setFilenameEdit] = useState<{key: string; value: string}>();
  const naming = selectedDeliveryCurrent ? selectedDelivery?.resolved_naming : undefined;
  const nameKey = JSON.stringify([workspace, projectId, selectedDelivery?.artifact_id, naming]);
  const customFilename = filenameEdit?.key === nameKey ? filenameEdit.value : '';
  const invalidFilename = filenameProblem(customFilename);
  const directoryPlanKey = JSON.stringify([workspace, projectId, keepDeliveryVersion, deliveryBatchId, nameKey, customFilename, namingPattern]);
  const directoryPlan = deliveryDirectoryPlan?.key === directoryPlanKey ? deliveryDirectoryPlan : undefined;
  useEffect(() => {
    if (!active || mode !== 'deliver' || deliveryIntent?.directory || invalidFilename) return;
    let live = true;
    const timeout = window.setTimeout(() => {
      void retryCapacity(() => callCapability<DeliveryDirectoryPlan>('media.workbench.delivery.plan', {
        workspace_root: workspace, project_id: projectId,
        delivery_batch: {id: deliveryBatchId, keep_version: keepDeliveryVersion, naming, filename: customFilename || undefined},
      }), () => live).then(plan => {
        if (live && plan) setDeliveryDirectoryPlan({key: directoryPlanKey, plan});
      }).catch(reason => {
        if (live) setDeliveryDirectoryPlan({key: directoryPlanKey, error: reason instanceof Error ? reason.message : String(reason)});
      });
    }, 180);
    return () => {live = false; window.clearTimeout(timeout);};
  }, [active, mode, directoryPlanKey, directoryPlanAttempt, deliveryIntent?.directory, invalidFilename]);

  const plannedFile = deliveryIntent?.batch?.planned_filename || directoryPlan?.plan?.filename;
  const plannedCover = deliveryIntent?.batch?.planned_filename ? (deliveryIntent.filename === '成片.mp4' ? '封面' : deliveryIntent.filename.replace(/\.mp4$/i, '-封面')) : directoryPlan?.plan?.cover_stem;
  const selectedSpec = deliverySpecState(selectedDelivery, outputSize, deliveryPreset, selectedDelivery && probedDeliveries[selectedDelivery.artifact_id]);
  const grade = (liveProfile ?? profile)?.defaults.grade;
  const graded = selectedDelivery?.renderer?.startsWith('account-grade/');
  const externalFinish = selectedDelivery?.renderer === 'external-finish';
  const reusableSelected = selectedDeliveryCurrent && selectedSpec === 'matched' &&
    (externalFinish ? !burnSubtitles : selectedDelivery?.delivery_spec?.burn_subtitles === burnSubtitles);
  const gradePending = !!grade && gradeEnabled && !externalFinish && !(graded && reusableSelected);
  const deliverySpecWarning = selectedSpec === 'size-mismatch' ? '已有成片尺寸与本次目标不符，请更新主版本'
    : selectedSpec === 'preset-mismatch' ? '已有成片使用了其他生成预设，请更新主版本' : '';
  const currentCover = approvedVideoCover(artifacts, selectedDelivery ?? undefined);
  const waitingForCover = Boolean(deliveryIntent?.includeCover && deliveryIntent.videoId && deliveryIntent.videoId === selectedDelivery?.artifact_id);
  const deliveryActive = deliveryProgress?.phase === 'render' || deliveryProgress?.phase === 'verify' || deliveryProgress?.phase === 'save';
  const deliveryLocked = deliveryActive || Boolean(exportJob.reference);
  useEffect(() => {
    setSavedTimelineHash('');
    if (mode !== 'deliver' || dirty || !timeline?.revision) return;
    let active = true;
    void retryCapacity(() => callCapability<{timeline_revision?: number; timeline_sha256?: string; local_files?: string[]; editing_profile?: import('../types').EditingProfile}>('media.workbench.cover.context',
      {workspace_root: workspace, project_id: projectId}), () => active)
      .then(result => {
        if (active) {setEditionFiles(result.local_files ?? []); setLiveProfile(result.editing_profile);}
        if (active && result.timeline_revision === timeline.revision) setSavedTimelineHash(result.timeline_sha256 || '');
      }).catch(() => undefined);
    return () => {active = false;};
  }, [workspace, projectId, mode, dirty, timeline?.revision]);
  const videoArtifacts = reuseDelivery && toolDialog === 'auto' ? deliveryCandidates : originals;
  const selectedMedia = sourceSelection(chosenIds, videoArtifacts.filter(a => a.ready !== false && a.path).map(a => a.artifact_id));
  function setSelectedMedia(update: (items: string[]) => string[]) { setChosenIds(update(selectedMedia)); }
  function selectedArtifactIds() { return selectedMedia; }
  function switchInputs(reuse: boolean) {
    setReuseDelivery(reuse);
    setChosenIds(reuse ? [] : null);
    setOffline([]);
    setError('');
  }
  function openAutoEdit() {
    switchInputs(false);
    setTargetDuration(undefined);
    setToolDialog('auto');
  }
  async function verifiedSources(ids: string[]) {
    const result = await callCapability<{items: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {
      workspace_root: workspace, media_paths: mediaPathMap(ids),
    });
    const missing = ids.filter(id => !result.items?.some(m => m.id === id && m.kind === 'video' &&
      (!m.sha256 || !videoArtifacts.find(a => a.artifact_id === id)?.sha256 ||
        m.sha256 === videoArtifacts.find(a => a.artifact_id === id)?.sha256)));
    setOffline(missing);
    if (missing.length) throw new Error('部分原片离线或内容发生变化，请取消勾选或从资源库重新导入。');
    return result.items;
  }
  function mediaPathMap(ids?: string[]) {
    const paths: Record<string, string> = {};
    const chosen = ids ? new Set(ids) : null;
    for (const item of timeline?.media ?? []) {
      if (item.uri && (item.kind === 'video' || item.kind === 'image' || item.kind === 'audio') && (!chosen || chosen.has(item.id))) paths[item.id] = item.uri;
    }
    for (const artifact of artifacts) {
      if ((!chosen || chosen.has(artifact.artifact_id)) && !paths[artifact.artifact_id]) paths[artifact.artifact_id] = artifact.path;
    }
    return paths;
  }
  async function preparePreview(input: Timeline, force = false, announce = false) {
    const key = timelinePreviewKey(input);
    if (!force && previewKeyRef.current === key) return;
    previewKeyRef.current = key;
    const {videoPaths, imagePaths} = timelinePreviewPlan(input);
    setPreviewPaths((current) => ({...current, ...imagePaths}));
    setPreviewError('');
    if (!Object.keys(videoPaths).length) {
      setPreviewPending(false);
      return;
    }
    setPreviewPending(true);
    try {
      const result = await retryCapacity(() => callCapability<any>('media.workbench.timeline.proxy.build', {
        workspace_root: workspace,
        media_paths: videoPaths,
        proxy_width: 540,
      }), () => active, {attempts: 3, baseDelayMs: 350});
      const next: Record<string, string> = {...imagePaths};
      const sizes: Record<string, {width: number; height: number}> = {};
      const failures: string[] = [];
      for (const item of result?.items ?? []) {
        const id = String(item?.id ?? '');
        if (!id) continue;
        const proxy = String(item?.proxy_uri ?? '').trim();
        if (item?.state === 'ready' && proxy) {
          const width = Number(item.source_width), height = Number(item.source_height);
          // A raw source fallback supplies its own intrinsic dimensions. Never
          // infer original pixel geometry from the resized proxy's dimensions.
          if (width > 0 && height > 0) { next[id] = proxy; sizes[id] = {width, height}; }
          else next[id] = videoPaths[id];
        }
        else {
          next[id] = videoPaths[id];
          if (item?.state === 'failed') failures.push(`${id}: ${item?.message ?? '预览代理没有生成完成'}`);
        }
      }
      for (const [id, path] of Object.entries(videoPaths)) if (!next[id]) next[id] = path;
      setPreviewSizes(sizes);
      setPreviewPaths((current) => ({...current, ...next}));
      if (failures.length) setPreviewError(failures.join('；'));
      else if (announce) setNotice(`预览代理已生成：${Object.keys(videoPaths).length} 个视频`);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setPreviewError(message);
      setPreviewSizes({});
      setPreviewPaths((current) => ({...current, ...videoPaths}));
      if (announce) setError(message);
    } finally {
      setPreviewPending(false);
    }
  }

  function stageGeneratedTimeline(next: Timeline, label: string, base: Timeline | null) {
    if (!base) { replaceTimeline(next, label); return; }
    setGeneratedPreview({timeline: next, base, label});
    setToolDialog('auto');
  }
  function applyGeneratedTimeline() {
    if (!generatedPreview) return;
    if (timelineRef.current !== generatedPreview.base) { setError('时间轴已变化，请重新生成预览后再应用。'); setGeneratedPreview(null); return; }
    replaceTimeline(generatedPreview.timeline, generatedPreview.label);
    setGeneratedPreview(null);
    setToolDialog(null);
  }
  function replaceTimeline(nextTimeline: Timeline, message: string) {
    const before = timelineRef.current ?? timeline;
    if (before) { setUndoStack((stack) => [...stack, before].slice(-50)); }
    setRedoStack([]);
    timelineRef.current = nextTimeline;
    setTimeline(nextTimeline);
    invalidatePendingCommands();
    const nextIDs = new Set<string>(nextTimeline.tracks.flatMap((track) => track.clips.map((clip) => clip.id)));
    const current = selectionRef.current;
    const alive = current.ids.filter((id) => nextIDs.has(id));
    const nextPrimary = alive.includes(current.primary) ? current.primary : (alive[0] ?? '');
    selectionRef.current = {ids: alive, primary: nextPrimary};
    setSelectedIds(alive);
    setSelected(nextPrimary);
    setNotice(`${message} · 有未保存修改`);
  }
  async function autoEdit() {
    const base = timelineRef.current;
    const ids = selectedArtifactIds();
    if (!Number.isFinite(targetDuration) || targetDuration < 3 || targetDuration > 180) { setError('目标时长应为 3–180 秒。'); return; }
    if (!ids.length) { setError('至少选择一个视频素材'); return; }
    setBusy(true); setError(''); setNotice('');
    try {
      const media = await verifiedSources(ids);
      const result = await callCapability<any>('media.workbench.timeline.autoedit', {
        workspace_root: workspace, project_id: projectId, media_ids: ids,
        media_paths: mediaPathMap(ids), duration_seconds: targetDuration,
        transition: 'fade', transition_frames: 6,
        timeline: timeline ? {timebase: timeline.timebase, canvas: timeline.canvas} : {timebase: {num: 30, den: 1}, canvas: {width: 1080, height: 1920}},
      });
      if (result?.state === 'ready' && result.timeline) stageGeneratedTimeline({...result.timeline, media}, '初剪已应用', base);
      else setError((result?.blockers ?? []).join('；') || '初剪没有完成，请重试。');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally { setBusy(false); }
  }
  async function addBeatMarkers() {
    if (!timeline || !beatPath.trim()) { setError('填写工作区内的音频路径后再检测节奏点'); return; }
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.beats.markers', {workspace_root: workspace, path: beatPath.trim(), timeline});
      if (result?.state === 'ready') { setTimeline(result.timeline); setNotice(`已写入 ${result.total} 个节拍标记`); }
      else setError((result?.blockers ?? []).join('；') || '节奏点检测没有完成，请重试。');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function removeSilence() {
    const base = timelineRef.current;
    const id = selectedClip?.media_id || selectedArtifactIds()[0];
    const artifact = artifacts.find((item) => item.artifact_id === id);
    if (!artifact) { setError('先选择一个视频素材'); return; }
    setBusy(true); setError(''); setNotice('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.silence.trim', {
        workspace_root: workspace, path: artifact.path, media_id: artifact.artifact_id,
        noise_db: -35, min_silence_seconds: 0.35, padding_seconds: 0.08,
        timeline: timeline ? {timebase: timeline.timebase, canvas: timeline.canvas} : {timebase: {num: 30, den: 1}, canvas: {width: 1080, height: 1920}},
      });
      if (result?.state === 'ready' && result.timeline) stageGeneratedTimeline(result.timeline, `已去除 ${result.removed_seconds.toFixed(1)}s 静音`, base);
      else setError((result?.blockers ?? []).join('；') || '没有可去除的静音区间');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function applyTemplate(nextTemplateId = templateId) {
    const base = timelineRef.current;
    const ids = selectedArtifactIds();
    if (!ids.length) { setError('至少选择一个视频素材'); return; }
    setBusy(true); setError(''); setNotice('');
    try {
      const media = await verifiedSources(ids);
      const result = await callCapability<any>('media.workbench.timeline.template.apply', {
        workspace_root: workspace, template_id: nextTemplateId, media_ids: ids, duration_seconds: targetDuration,
        transition: 'fade', timeline: timeline ? {timebase: timeline.timebase, canvas: timeline.canvas} : {timebase: {num: 30, den: 1}, canvas: {width: 1080, height: 1920}},
      });
      if (result?.state === 'ready' && result.timeline) stageGeneratedTimeline({...result.timeline, media}, `已应用剪辑结构 ${result.template_id}`, base);
      else setError((result?.blockers ?? []).join('；') || '模板没有套用成功，请重试。');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function searchTranscript() {
    if (!timeline) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.transcript.search', {workspace_root: workspace, timeline, query: searchQuery, match_mode: 'any'});
      setSearchHits(result?.hits ?? []);
      setNotice(`文本命中 ${result?.total ?? 0} 段`);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function roughCut() {
    const base = timelineRef.current;
    if (!timeline) return;
    setRoughCutBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.roughcut', {workspace_root: workspace, timeline, query: searchQuery, match_mode: 'any', padding_seconds: 0.15, duration_seconds: targetDuration});
      if (result?.state === 'ready' && result.timeline) { stageGeneratedTimeline(result.timeline, `按台词粗剪：${result.selected_cues} 段文本`, base); setSearchHits([]); }
      else setError((result?.blockers ?? []).join('；') || '没有找到可用于粗剪的台词');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setRoughCutBusy(false); }
  }
  async function addText() {
    const base = timelineRef.current;
    if (!base || busy) return;
    const plan = planAddText(base, playhead, crypto.randomUUID());
    if (await apply(plan.commands)) {
      selectClip(plan.clip.id); toggleSidePanel('inspector', true); setSourceMonitorOpen(false);
      setPlaying(false); setPlayhead(plan.clip.start_frame);
    }
  }
  function attachSubtitles() {
    setToolDialog('subtitles');
  }
  async function exportSubtitleSrt() {
    const base = timelineRef.current;
    if (!base || busy || commandBusy) return;
    setBusy(true); setError(''); setNotice('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.subtitle.export', {workspace_root: workspace, timeline: base});
      if (result?.state !== 'ready' || !result.path) throw new Error((result?.blockers ?? []).join('；') || 'SRT 导出没有完成。');
      setNotice(`SRT 已导出到 ${result.path} · ${result.cue_count} 条字幕`);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function loadProjectSubtitles(): Promise<SubtitleCue[]> {
    // The old attach result is a preview only; never replace existing tracks.
    // Keep its creative-dialogue fallback without mutating the editor document.
    const base = timelineRef.current;
    if (!base) throw new Error('请先打开时间轴。');
    try {
      const result = await callCapability<{subtitles?: SubtitleCue[]}>('media.workbench.subtitle.list', {workspace_root: workspace, project_id: projectId});
      if (result.subtitles?.length) return result.subtitles;
    } catch { /* Older creative projects may only have dialogue-subtitles.json. */ }
    const result = await callCapability<any>('media.workbench.timeline.subtitle.attach', {
      workspace_root: workspace, project_id: projectId,
      timeline: {...base, tracks: [{id: 'S1', kind: 'subtitle', index: 1, role: 'caption', clips: []}]},
    });
    if (result?.state !== 'ready' || !result.timeline) throw new Error('当前项目没有可读取的字幕，请选择 SRT 文件。');
    if (result.source_cues?.length) return result.source_cues;
    const fps = timelineFps(base.timebase);
    return result.timeline.tracks.filter((track: TimelineTrack) => track.kind === 'subtitle' && track.role !== 'text')
      .flatMap((track: TimelineTrack) => track.clips.map(clip => ({start: clip.start_frame / fps, end: (clip.start_frame + clip.duration_frames) / fps, text: clip.text || ''})));
  }
  async function importSubtitles(cues: SubtitleCue[]): Promise<boolean> {
    const base = timelineRef.current;
    if (!base || busy) return false;
    try {
      const plan = planSubtitleImport(base, cues, crypto.randomUUID());
      if (!await apply(plan.commands)) return false;
      setNotice(`已新增 ${plan.clips.length} 条字幕 · 有未保存修改`);
      setPlaying(false); toggleSidePanel('transcript', true); setTextPanelMode('captions');
      return true;
    } catch (err) {setError(err instanceof Error ? err.message : String(err)); return false;}
  }
  async function importRecognizedSubtitles(cues: SubtitleCue[], baseline: string): Promise<boolean> {
    const base = timelineRef.current;
    if (!base || busy || commandBusy || transcriptionBaseline(base) !== baseline) return false;
    try {
      const plan = planRecognitionImport(base, cues, crypto.randomUUID());
      if (!await apply(plan.commands)) return false;
      setNotice(`已新增 ${plan.clips.length} 条识别字幕 · 有未保存修改`);
      setPlaying(false); toggleSidePanel('transcript', true); setTextPanelMode('captions');
      return true;
    } catch (err) {setError(err instanceof Error ? err.message : String(err)); return false;}
  }
  async function updateSubtitleTiming(clip: TimelineClip, startFrame: number, durationFrames: number) {
    if (!timeline || busy || clip.locked || timeline.tracks.find(track => track.id === clip.track_id)?.locked) return;
    setBusy(true); setError(''); setNotice('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.subtitle.update', {
        workspace_root: workspace, timeline, clip_id: clip.id,
        start_frame: Math.max(0, Math.round(startFrame)),
        duration_frames: Math.max(1, Math.round(durationFrames)),
        text: clip.text || '',
      });
      if (result?.state === 'ready' && result.timeline) replaceTimeline(result.timeline, '字幕时间已更新');
      else setError((result?.blockers ?? []).join('；') || '字幕时间更新失败');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function inspectMedia() {
    setBusy(true); setError('');
    try {
      const ids = selectedArtifactIds();
      const result = await callCapability<any>('media.workbench.timeline.media.catalog', {workspace_root: workspace, media_paths: mediaPathMap(ids)});
      setMediaCatalog(result?.items ?? []);
      setNotice(`已探测 ${result?.total ?? 0} 个媒体`);
      if ((result?.errors ?? []).length) setError(result.errors.map((item: any) => `${item.id}: ${item.message}`).join('；'));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally { setBusy(false); }
  }
  async function buildProxies() {
    if (!timeline) return;
    setProxyBusy(true); setError('');
    try {
      await preparePreview(timeline, true, true);
    } finally { setProxyBusy(false); }
  }
  async function loadComments() {
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.comment.list', {workspace_root: workspace, project_id: projectId});
      setComments(result?.items ?? []); setCommentsOpen(true);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function addComment() {
    if (!commentText.trim()) return;
    setBusy(true); setError('');
    try {
      const fps = timelineFps(timeline?.timebase);
      const result = await callCapability<any>('media.workbench.timeline.comment.add', {workspace_root: workspace, project_id: projectId, time: playhead / fps, note: commentText.trim(), category: 'edit', timeline});
      if (result?.state === 'ready') { setComments(result.items ?? []); setCommentText(''); setNotice(`已添加批注 ${result.comment?.timecode ?? ''}`); }
      else setError((result?.blockers ?? []).join('；') || '批注写入失败');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function resolveComment(id: string) {
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.comment.resolve', {workspace_root: workspace, project_id: projectId, feedback_id: id, status: 'resolved'});
      if (result?.state === 'ready') { setComments(result.items ?? []); setNotice('批注已解决'); }
      else setError((result?.blockers ?? []).join('；') || '批注解决失败');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function runQA() {
    if (!timeline) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.qa', {workspace_root: workspace, project_id: projectId, timeline, media_paths: mediaPathMap(), delivery_preset: mode === 'deliver' ? deliveryPreset : 'master'});
      setQaSnapshot({timeline, preset: deliveryPreset, result});
      if (!result?.passed) setError(exportBlockersText(result?.blockers) || '导出前检查没有通过');
      else if (result?.quality_state === 'attention') setNotice('可以导出，请查看检查详情中的提醒');
      else setNotice('导出前检查通过');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally { setBusy(false); }
  }
  async function checkPublicRights() {
    const currentTimeline = timelineRef.current ?? timeline;
    if (!currentTimeline) return;
    const checkedIntent = releaseIntent;
    setRightsBusy(true);
    setRightsResult(null);
    setRightsCheckSnapshot(null);
    setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.rights.check', {
        workspace_root: workspace,
        timeline: currentTimeline,
        release_intent: checkedIntent,
      });
      setRightsResult(result);
      setRightsCheckSnapshot(currentTimeline);
      setNotice(result?.eligible ? '公开权利检查通过' : '公开权利检查发现待处理项');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setRightsBusy(false);
    }
  }
  function missingMediaIds(input: Timeline) {
    const available = new Set(Object.keys(mediaPathMap()));
    const missing = new Set<string>();
    for (const track of input.tracks) {
      for (const clip of track.clips) {
        if (clip.media_id && !available.has(clip.media_id)) missing.add(clip.media_id);
      }
    }
    return Array.from(missing);
  }
  async function saveDeliveryBundle(intent: DeliveryIntent, video: Artifact, cover?: Artifact) {
    const outputDir = intent.outputDir;
    const libraryID = intent.libraryId;
    const files = {videoId: video.artifact_id, path: video.path, coverId: cover?.artifact_id, coverPath: cover?.path, bundle: true};
    if (!intent.batch && !outputDir) {
      setDeliveryIntent(null);
      setDeliverySection('settings');
      throw new Error('请选择输出文件夹，再重新开始导出。已生成的成片可继续使用。');
    }
    setDeliveryProgress({phase: 'save', directory: intent.directory});
    const result = await callCapability<any>('media.workbench.delivery.publish', {
      workspace_root: workspace,
      project_id: projectId,
      artifact_id: video.artifact_id,
      cover_artifact_id: cover?.artifact_id,
      video_only: !cover,
      delivery_preset: video.renderer === 'external-finish' ? undefined : intent.preset,
      width: intent.size.width,
      height: intent.size.height,
      path: video.path,
      output_dir: outputDir || undefined,
      delivery_batch: intent.batch,
      filename: intent.filename,
      library_id: libraryID || undefined,
      title: intent.filename?.replace(/\.mp4$/i, '') || video.display_name || projectName,
      license: 'project generated',
      tags: ['creative-workbench', 'delivery', 'short-video'],
    });
    if (result?.state === 'published') {
      setDeliveryProgress({phase: 'finished', ...files, destination: true,
        path: result.published_path || files.path, coverPath: result.cover_outputs?.[0]?.path || files.coverPath,
        publishedVideo: result.published_path, publishedCover: result.cover_outputs?.[0]?.path,
        directory: result.output_dir || intent.directory,
        detail: cover ? '视频和封面已导出' : '视频已导出',
        library: Number(result.media_library?.total) > 0});
      setDeliveryIntent(null);
      setKeepDeliveryVersion(false);
      setNextDeliveryBatchId(newDeliveryBatchId());
      if (result.published_path) await openDeliveryFile(video.artifact_id, result.published_path, 'folder');
      try {await onSaved?.();} catch {setNotice('导出已完成，重新打开可刷新项目状态。');}
      return;
    }
    if (result?.state === 'blocked' || result?.state === 'partial') {
      const blockers = Array.isArray(result.blockers) ? result.blockers.map((item: any) => String(item?.message || item)).filter(Boolean) : [];
      const savedPath = result.published_path || result.delivery?.published_path;
      if (savedPath) {
        setDeliveryProgress({phase: 'partial', ...files, path: savedPath, publishedVideo: savedPath, directory: intent.directory,
          detail: blockers.join('；') || '请检查交付设置后重试'});
        return;
      }
      throw new Error(blockers.join('；') || '文件保存未完成');
    }
    throw new Error('文件保存未完成');
  }

  async function continueDelivery(intent: DeliveryIntent, video: Artifact, cover?: Artifact) {
    const pending = {...intent, videoId: video.artifact_id, coverId: cover?.artifact_id};
    setDeliveryIntent(pending);
    setSelectedDeliveryId(video.artifact_id);
    if (pending.includeCover && !cover) {
      setDeliveryProgress({phase: 'cover', bundle: true, videoId: video.artifact_id, path: video.path, directory: intent.directory});
      showDeliveryResult('cover');
      return;
    }
    try {
      await saveDeliveryBundle(pending, video, pending.includeCover ? cover : undefined);
    } catch (reason) {
      setDeliveryProgress({phase: 'failed', bundle: true, videoId: video.artifact_id, path: video.path, coverId: cover?.artifact_id, coverPath: cover?.path,
        directory: pending.directory, detail: reason instanceof Error ? reason.message : String(reason)});
    }
  }

  async function findDeliveryCover(video: Artifact) {
    if (coverDraftChanged) return undefined;
    const data = await callCapability<{latest_cover?: Artifact}>('media.workbench.cover.context', {workspace_root: workspace, project_id: projectId});
    const match = (item: Artifact | undefined) => item?.cover?.state === 'approved' &&
      item.cover.video_artifact_id === video.artifact_id && item.cover.timeline_revision === video.lineage?.timeline_revision &&
      item.cover.timeline_sha256 === video.lineage?.timeline_sha256;
    return match(data.latest_cover) ? data.latest_cover : artifacts.find(item => match(item));
  }
  function deliveryFailure(reason: unknown) {
    if (reason instanceof ExportDetached) return;
    if (reason instanceof ExportCancelled) {
      setDeliveryIntent(null);
      setNextDeliveryBatchId(newDeliveryBatchId());
    }
    setDeliveryProgress({
      phase: reason instanceof ExportCancelled ? 'cancelled' : 'failed',
      detail: reason instanceof Error ? reason.message : String(reason),
    });
  }
  async function withAccountGrade(video: Artifact, preset?: {name: string; sha256: string}, chosenName?: import('../types').DeliveryNaming) {
    if (!preset || video.renderer === 'external-finish' || video.renderer?.startsWith('account-grade/')) return video;
    if (!video.lineage?.timeline_sha256 || !video.artifact_id) throw new Error('母版未绑定时间线，无法执行账号调色。');
    const result = await callCapability<{artifact: Artifact}>('media.workbench.artifact.register', {
      workspace_root: workspace, project_id: projectId, path: video.path, artifact_role: 'delivery',
      artifact_id: video.artifact_id, expected_timeline_sha256: video.lineage?.timeline_sha256,
      naming: chosenName || video.resolved_naming, sha256: preset.sha256, title: (projectName || '成片') + ' · ' + preset.name,
    });
    return result.artifact;
  }
  async function finishRender(result: any, retention: 'working_draft' | 'independent', intent?: DeliveryIntent | null) {
    if (result?.state !== 'completed') throw new Error(result?.blockers?.join('；') || '导出没有完成，请重试。');
    const master = result.artifact;
    if (!master?.path || !master?.artifact_id) throw new Error('缺少已登记的渲染母版');
    const artifact = await withAccountGrade(master, intent?.grade, intent?.batch?.naming);
    const id = artifact.artifact_id;
    if (!id || !artifact?.path) throw new Error('导出结果缺少成片文件。');
    setSelectedDeliveryId(id);
    setDeliveryProgress({phase: 'verify'});
    try { await onSaved?.(); }
    catch { setNotice('项目摘要刷新失败，请重新打开项目查看成片。'); }
    setMissingMedia([]);
    setRelinkMap({});
    setSkipMissing({});
    const video = {...artifact, artifact_id: id} as Artifact;
    if (intent) {
      const cover = intent.includeCover ? await findDeliveryCover(video).catch(() => undefined) : undefined;
      await continueDelivery(intent, video, cover);
      return;
    }
    const reused = result.reused ? '已复用匹配的成片。' : '';
    const audioWarning = Array.isArray(result.warnings) && result.warnings.some((warning: unknown) => String(warning).startsWith('AUDIO_MASTERING_TARGET_MISSED'))
      ? '音频未达到模板响度目标，已保留最佳结果。' : '';
    const cleanup = result?.job?.cleanup || result?.cleanup;
    const removed = Number(cleanup?.removed_artifacts || 0);
    const removedMiB = Number(cleanup?.removed_bytes || 0) / 1024 / 1024;
    const cleanupDetail = removed > 0 ? ` 已清理 ${removed} 个旧工作稿${removedMiB >= 0.1 ? `，释放 ${removedMiB.toFixed(1)} MiB` : ''}。` : '';
    const cleanupWarnings = Array.isArray(cleanup?.warnings) ? cleanup.warnings.map((warning: unknown) => String(warning)).filter(Boolean) : [];
    const cleanupWarningDetail = cleanupWarnings.length ? ` 部分旧工作稿未清理：${cleanupWarnings.join('；')}` : '';
    const saved = retention === 'working_draft' ? '当前主版本已更新。' + cleanupDetail : '已另存独立版本。';
    const detail = saved + reused + audioWarning + cleanupWarningDetail;
    setDeliveryProgress({phase: 'finished', videoId: id, path: artifact.path, detail});
  }
  async function performRender(input: Timeline, missing: string[], retention: 'working_draft' | 'independent', intent?: DeliveryIntent | null) {
    if (deliveryInFlight.current) return;
    deliveryInFlight.current = true;
    let accepted = false;
    setMissingMedia([]);
    setDeliveryProgress({phase: 'render'});
    setDeliveryProgressOpen(true);
    setBusy(true); setError(''); setNotice('');
    try {
      const paths = mediaPathMap();
      for (const id of missing) {
        const artifact = artifacts.find((item) => item.artifact_id === relinkMap[id]);
        if (artifact) paths[id] = artifact.path;
      }
      const renderDoc = {
        ...input,
        tracks: input.tracks.map((track) => ({
          ...track,
          clips: track.clips.filter((clip) => !(clip.media_id && skipMissing[clip.media_id])),
        })),
      };
      const preset = intent?.preset ?? (mode === 'deliver' ? deliveryPreset : 'master');
      const result = await exportJob.run({
        workspace_root: workspace, project_id: projectId, timeline: renderDoc, media_paths: paths,
        delivery_preset: preset,
        burn_subtitles: intent?.burnSubtitles ?? burnSubtitles,
        render_retention: retention,
        reuse_completed: retention === 'working_draft',
      }, () => {accepted = true; setBusy(false);});
      await finishRender(result, retention, intent);
    } catch (err) {
      deliveryFailure(err);
    } finally {
      if (!accepted) setBusy(false);
      deliveryInFlight.current = false;
    }
  }
  async function resumeExport() {
    if (deliveryInFlight.current) return;
    deliveryInFlight.current = true;
    setDeliveryProgress({phase: 'render'});
    try {
      const result = await exportJob.run();
      await finishRender(result, 'working_draft', deliveryIntent);
    } catch (err) {deliveryFailure(err);}
    finally {deliveryInFlight.current = false;}
  }
  async function startDelivery() {
    if (deliveryInFlight.current) return;
    if (!timeline || !outputSize || dirty) return;
    if (externalFinish && !reusableSelected && !deliveryIntent?.videoId) return;
    if (deliveryIntent?.batch && deliveryIntent.videoId) {
      await retryDeliverySave();
      return;
    }
    if (!directoryPlan?.plan) {
      setDeliverySection('settings');
      return;
    }
    const intent: DeliveryIntent = {grade: gradeEnabled && !externalFinish ? grade : undefined, includeCover, preset: deliveryPreset, size: outputSize, burnSubtitles, outputDir: '',
      batch: {id: deliveryBatchId, keep_version: keepDeliveryVersion, replaces: directoryPlan.plan.previous_batch_id,
        naming, filename: customFilename || undefined, planned_filename: directoryPlan.plan.filename},
      directory: directoryPlan.plan.path, libraryId: deliveryLibraryID.trim(), filename: directoryPlan.plan.filename};
    setDeliveryIntent(intent);
    // Never substitute a different video merely because it uses the same preset.
    const matching = reusableSelected ? selectedDelivery : undefined;
    if (!matching) {
      await renderTimeline('independent', intent);
      return;
    }
    deliveryInFlight.current = true;
    setDeliveryProgressOpen(true);
    setDeliveryProgress({phase: 'verify'});
    setError(''); setNotice('');
    try {
      const finished = await withAccountGrade(matching, intent.grade, intent.batch?.naming);
      setSelectedDeliveryId(finished.artifact_id);
      if (finished !== matching) await onSaved?.();
      const cover = includeCover ? await findDeliveryCover(finished).catch(() => undefined) : undefined;
      await continueDelivery(intent, finished, cover);
    } catch (err) {deliveryFailure(err);} finally { deliveryInFlight.current = false; }
  }

  async function completeDelivery(cover: Artifact, video: Artifact) {
    if (!deliveryIntent?.includeCover || deliveryIntent.videoId !== video.artifact_id || deliveryInFlight.current) {
      try {await onSaved?.();} catch {setNotice('封面已确认，重新打开可刷新项目状态。');}
      return;
    }
    deliveryInFlight.current = true;
    setDeliveryProgressOpen(true);
    try {
      await continueDelivery(deliveryIntent, video, cover);
    } catch {setNotice('封面已确认，重新打开可刷新项目状态。');}
    finally {deliveryInFlight.current = false;}
  }

  async function retryDeliverySave() {
    const video = artifacts.find(item => item.artifact_id === deliveryIntent?.videoId);
    if (!deliveryIntent || deliveryInFlight.current) return;
    if (!video) {setError('本次导出的视频已不可用，请结束本次导出后重试。'); return;}
    deliveryInFlight.current = true;
    setDeliveryProgressOpen(true);
    try {
      const pinned = deliveryIntent.coverId && artifacts.find(item => item.artifact_id === deliveryIntent.coverId && item.cover?.state === 'approved');
      const cover = deliveryIntent.includeCover ? pinned || await findDeliveryCover(video).catch(() => undefined) : undefined;
      await continueDelivery(deliveryIntent, video, cover);
    } finally {deliveryInFlight.current = false;}
  }

  async function openDeliveryFile(id: string, publishedPath?: string, mode: 'file' | 'folder' = 'file') {
    setDeliveryOpenError('');
    try {
      await openDeliveryArtifact(workspace, id, publishedPath, mode);
    } catch (reason) {setDeliveryOpenError(reason instanceof Error ? reason.message : String(reason));}
  }
  function showDeliveryResult(section: 'settings' | 'cover') {
    setDeliveryProgressOpen(false);
    setDeliverySection(section);
    if (mode !== 'deliver') {
      if (onModeChange) onModeChange('deliver');
      else setMode('deliver');
    }
    requestAnimationFrame(() => document.getElementById(`delivery-tab-${section}`)?.focus());
  }

  async function captureCoverFrame(frame: number) {
    const currentTimeline = timelineRef.current;
    if (dirty) throw new Error('时间线有未保存修改，请先保存再设为封面。');
    if (!currentTimeline || frame < 0 || frame >= currentTimeline.duration_frames) throw new Error('当前帧超出已保存时间线范围。');
    const context = await callCapability<{timeline_revision?: number; timeline_sha256?: string}>('media.workbench.cover.context', {
      workspace_root: workspace, project_id: projectId,
    });
    if (context.timeline_revision !== currentTimeline.revision || !context.timeline_sha256) {
      throw new Error('当前时间线版本已变化，请重新载入后再设为封面。');
    }
    const result = await callCapability<{state: string; source_frame?: CoverSourceFrame; blockers?: string[]}>('media.workbench.cover.frame.capture', {
      workspace_root: workspace, project_id: projectId, start_frame: frame,
      expected_timeline_sha256: context.timeline_sha256,
    });
    if (result.state !== 'ready' || !result.source_frame) {
      throw new Error(result.blockers?.join('；') || '未能保存此时间线画面，请检查当前帧是否有可用素材。');
    }
    setSelectedCoverFrame(result.source_frame);
    return result.source_frame;
  }

  async function openCoverAtPlayhead() {
    if (busy || dirty) {
      if (dirty) setError('时间线有未保存修改，请先保存后再设为封面。');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await captureCoverFrame(playhead);
      setBusy(false);
      await new Promise<void>(resolve => window.requestAnimationFrame(() => window.requestAnimationFrame(() => resolve())));
      showDeliveryResult('cover');
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {setBusy(false);}
  }

  async function renderTimeline(retention: 'working_draft' | 'independent' = 'working_draft', intent?: DeliveryIntent | null) {
    if (deliveryInFlight.current || deliveryLocked || exportJob.watching) return;
    if (!timeline) return;
    if (durationConflictReason) { setError(durationConflictReason); return; }
    const missing = missingMediaIds(timeline);
    if (!missing.length) { await performRender(timeline, [], retention, intent); return; }
    if (missing.every((id) => relinkMap[id] || skipMissing[id])) { await performRender(timeline, missing, retention, intent); return; }
    setPendingRenderRetention(retention);
    setMissingMedia(missing);
    setError('');
    setNotice('');
  }
  function updateSelected(patch: Partial<TimelineClip>) {
    if (!selectedClip) return;
    if ('color' in patch) {
      setPlaying(false);
      setPlayhead(Math.max(selectedClip.start_frame, Math.min(playhead, selectedClip.start_frame + selectedClip.duration_frames - 1)));
    }
    void apply([{op: 'update_clip', track_id: selectedClip.track_id, clip_id: selectedClip.id, clip: {...selectedClip, ...patch}}]);
  }
  function selectMonitorText(id: string, edit = false) {
    setPlaying(false); selectClip(id); toggleSidePanel('inspector', true);
    if (edit) requestAnimationFrame(() => requestAnimationFrame(() => {
      const input = document.querySelector<HTMLTextAreaElement>('textarea[aria-label="文本内容"]');
      input?.focus(); input?.select();
    }));
  }
  function updateMonitorText(id: string, style: TimelineTextStyle) {
    const current = timelineRef.current;
    const track = current?.tracks.find(t => t.kind === 'subtitle' && t.role === 'text' && t.clips.some(c => c.id === id));
    const clip = track?.clips.find(c => c.id === id);
    if (!clip || clip.locked || track?.locked || busy || commandBusy) return;
    void apply([{op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, text_style: {...clip.text_style, ...style}}}]);
  }
  function updateMonitorPicture(id: string, transform: TimelineTransform) {
    const current = timelineRef.current;
    const track = current?.tracks.find(t => t.kind === 'video' && t.clips.some(c => c.id === id));
    const clip = track?.clips.find(c => c.id === id);
    const primary = current?.tracks.find(t => t.kind === 'video' && !t.muted && t.clips.length > 0);
    if (!clip || track === primary || clip.locked || track?.locked || track?.muted || busy || commandBusy || playing) return;
    void apply([{op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, transform}}]);
  }
  async function applySpeedCurve() {
    if (!selectedClip || !timeline) return;
    setBusy(true); setError('');
    try {
      const mid = Math.floor(selectedClip.duration_frames / 2);
      const result = await callCapability<any>('media.workbench.timeline.speed.curve', {workspace_root: workspace, timeline, clip_id: selectedClip.id, speed_keyframes: [{frame: 0, speed: 1}, {frame: mid, speed: 2}, {frame: selectedClip.duration_frames, speed: 1}]});
      if (result?.state === 'ready' && result.timeline) { replaceTimeline(result.timeline, `速度曲线已拆分 ${result.segments} 段`); selectClip(`${selectedClip.id}-sc01`); }
      else setError((result?.blockers ?? []).join('；') || '速度曲线生成失败');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  async function addPictureInPicture(placementOnly = false) {
    if (!selectedClip || !timeline) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.pip.apply', {workspace_root: workspace, timeline, clip_id: selectedClip.id, media_paths: mediaPathMap(), placement_only: placementOnly});
      if (result?.state === 'ready' && result.timeline) { replaceTimeline(result.timeline, placementOnly ? '画中画已定位到右上角' : '已添加画中画副本，原片段保持不变'); selectClip(result.clip_id); }
      else setError((result?.blockers ?? []).join('；') || '画中画创建失败');
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  function linkSelected() {
    if (!selectedClip || !timeline) return;
    const candidates = timeline.tracks.flatMap((track) => track.clips.map((clip) => ({track, clip}))).filter(({track, clip}) => track.id !== selectedClip.track_id && clip.start_frame < selectedClip.start_frame + selectedClip.duration_frames && clip.start_frame + clip.duration_frames > selectedClip.start_frame);
    if (!candidates.length) { setError('当前片段附近没有可联动的音视频片段'); return; }
    const other = candidates[0].clip;
    void apply([{op: 'link', clip_ids: [selectedClip.id, other.id], linked_group: `av-${selectedClip.id}`}]);
  }

  const selectedClip = timeline?.tracks.flatMap((track) => track.clips).find((clip) => clip.id === selected) ?? null;
  useEffect(() => {
    if (selectedClip) return;
    setSourceMonitorOpen(false);
    setInspectorPanelOpen(false);
  }, [selectedClip?.id, setSourceMonitorOpen]);
const flatTimelineClips = timeline?.tracks.flatMap((track) => track.clips) ?? [];
  const selectedClipIndex = Math.max(0, flatTimelineClips.findIndex((clip) => clip.id === selectedClip?.id));
  const selectedArtifact = artifacts.find((item) => item.artifact_id === selectedClip?.media_id);
  const selectedSource = timeline?.media?.find(item => item.id === selectedClip?.media_id);
  const selectedTrack = timeline?.tracks.find(track => track.id === selectedClip?.track_id);
  const selectedKind = selectedArtifact?.kind ?? selectedSource?.kind ?? selectedTrack?.kind;
  const selectedMediaLabel = selectedTrack?.kind === 'audio' ? selectedTrack.name || '音频片段' : selectedTrack?.kind === 'subtitle' ? selectedClip?.text || '文本' :
    friendlyMediaLabel({id: selectedClip?.media_id, kind: selectedKind, title: selectedArtifact?.title, index: selectedClipIndex});
  useEffect(() => {
    onSelectionChange?.(selectedClip ? {id: selectedClip.id, label: `${selectedMediaLabel} · 第 ${selectedClipIndex + 1} 段`, revision: timeline?.revision ?? 0} : null);
  }, [onSelectionChange, selectedClip?.id, selectedMediaLabel, selectedClipIndex, timeline?.revision]);
  const sourceMime = selectedKind?.startsWith('image') ? 'image/png' : 'video/mp4';
  const sourceAvailable = Boolean(selectedClip?.media_id && (selectedKind?.startsWith('image') || selectedKind?.startsWith('video')));
  const showSource = sourceMonitorOpen && sourceAvailable;
  const splitMonitors = showSource && centerWidth >= 700;
  const localSource = usePreviewBlob(workspace, previewPaths[selectedSource?.id ?? ''] || selectedSource?.uri || '', showSource, sourceMime);
  const registeredSource = useArtifactBlob(workspace, selectedArtifact?.artifact_id, showSource && (!selectedSource || Boolean(localSource.error)), sourceMime);
  const mediaUrl = localSource.url || registeredSource.url;
  const mediaError = registeredSource.error || (!selectedArtifact ? localSource.error : '') ||
    (showSource && !selectedSource && !selectedArtifact ? '这个片段没有可用的媒体文件，请重新链接素材后重试。' : '');
  useEffect(() => {
    setSourceVideoMeta(null);
  }, [selectedClip?.media_id]);

  const sourceAspect = sourceVideoMeta
    ? `${sourceVideoMeta.width} / ${sourceVideoMeta.height}`
    : selectedArtifact?.kind?.startsWith('video/')
      ? '16 / 9'
      : timeline
        ? `${timeline.canvas.width} / ${timeline.canvas.height}`
        : '16 / 9';
  const selectedClips = timeline?.tracks.flatMap((track) => track.clips).filter((clip) => selectedIds.includes(clip.id)) ?? [];
  const splitAtPlayhead = planClipSplit(timeline, selectedClip?.id ?? '', playhead);
  function splitSelectedAtPlayhead() {
    const plan = planClipSplit(timelineRef.current ?? timeline, selectionRef.current.primary, playhead);
    if (!plan.command) { setNotice(plan.reason); return; }
    if (timelineRef.current?.tracks.some(track => track.kind === 'subtitle' && track.role !== 'text' && track.clips.some(clip => clip.id === plan.command.clip_id))) {
      setCaptionEdit({mode: 'split', clipId: plan.command.clip_id, frame: playhead}); setPlaying(false); return;
    }
    void apply([plan.command]);
  }
  function applyTrimPlan(plan: ClipTrimPlan) {
    if (!plan.command) { setNotice(plan.reason); return; }
    void apply([plan.command]);
  }
  function trimSelectedAtPlayhead(edge: TrimEdge, ripple = false) {
    applyTrimPlan(planClipTrim(timelineRef.current ?? timeline, selectionRef.current.primary, playhead, edge, ripple));
  }
  function stepSelectedDuration(seconds: number) {
    applyTrimPlan(planClipDurationStep(timelineRef.current ?? timeline, selectionRef.current.primary, seconds));
  }
  const durationShorten = planClipDurationStep(timeline, selectedClip?.id ?? '', -.5);
  const durationExtend = planClipDurationStep(timeline, selectedClip?.id ?? '', .5);
  const duration = Math.max(
    timeline?.duration_frames ?? 0,
    ...(timeline?.tracks.flatMap((track) => track.clips.map((clip) => clip.start_frame + clip.duration_frames)) ?? [0]),
    1,
  );
  const deletionIds = selectedIds.length ? selectedIds : selectedClip ? [selectedClip.id] : [];
  const deletePlan = planClipDelete(timeline, deletionIds);
  const rippleDeletePlan = planClipDelete(timeline, deletionIds, true, rippleFollow);
  async function deleteSelected(ripple = false) {
    const selection = selectionRef.current;
    const plan = planClipDelete(timelineRef.current ?? timeline, selection.ids.length ? selection.ids : selection.primary ? [selection.primary] : [], ripple, rippleFollow);
    if (!plan.commands.length) { setNotice(plan.reason); return; }
    await apply(plan.commands);
  }
  async function batchApply(action: 'delete' | 'ripple-delete' | 'retime-0.5' | 'retime-1' | 'retime-2' | 'warm' | 'cool') {
    if (action === 'delete' || action === 'ripple-delete') { await deleteSelected(action === 'ripple-delete'); return; }
    const clips = selectedClips.length ? selectedClips : selectedClip ? [selectedClip] : [];
    if (!clips.length) return;
    const commands: Array<Record<string, unknown>> = [];
    for (const clip of clips) {
      if (action.startsWith('retime-')) commands.push({op: 'retime', track_id: clip.track_id, clip_id: clip.id, speed: Number(action.split('-')[1]), ripple: true});
      else if (action === 'warm' || action === 'cool') commands.push({op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, color: {brightness: action === 'warm' ? 0.02 : -0.01, contrast: 1.06, saturation: action === 'warm' ? 1.12 : 0.92, gamma: 1.02}}});
    }
    if (commands.length) await apply(commands);
  }
  async function previewAIRoughCutPlan(requestText: string) {
    const currentTimeline = timelineRef.current ?? timeline;
    const request = requestText.trim();
    if (!currentTimeline || !request) { setAiPlanError('先说清楚想怎样选片、控制节奏或替换片段。'); return; }
    setCommandBusy(true); setError(''); setNotice(''); setAiPlanError('');
    try {
      let plannerService = '';
      let plannerModel = '';
      try {
        plannerService = localStorage.getItem('himind.workbench.ai-planner-service')?.trim() || '';
        plannerModel = localStorage.getItem('himind.workbench.ai-planner-model')?.trim() || '';
      } catch {}
      const result = await callCapability<{state: string; plan?: TimelineAIRoughCutPlan; message?: string; blockers?: string[]}>('media.workbench.timeline.ai-roughcut.plan', {
        workspace_root: workspace,
        project_id: projectId,
        timeline: currentTimeline,
        instruction: request,
        duration_seconds: targetDuration,
        ai_service: plannerService || undefined,
        model: plannerModel || undefined,
      });
      if (result?.state !== 'ready' || !result.plan?.plan_id) {
        const message = result?.message || (result?.blockers ?? []).join('；') || 'AI 没有生成可应用的粗剪计划。';
        setAiPlanError(message);
        setError(message);
        return;
      }
      setAiChangePlan(result.plan);
      setAiPlanApplied(false);
      setPendingCommands(null);
      setAiPlanPreviewOpen(false);
      setNotice(`AI 粗剪计划已生成：选中 ${result.plan.preview.selected?.length || 0} 个片段。`);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setAiPlanError(message || 'AI 粗剪规划失败，请稍后重试。');
      setError(message);
    } finally {
      setCommandBusy(false);
    }
  }


  function applyAIRoughCutPlan() {
    const roughCut = aiChangePlan?.apply.adapter === 'timeline.replace' ? aiChangePlan as TimelineAIRoughCutPlan : null;
    if (!roughCut?.preview?.target_timeline) return;
    setAiPlanPreviewOpen(false);
    replaceTimeline(roughCut.preview.target_timeline, 'AI 粗剪已应用');
    setAiPlanApplied(true);
  }
  async function previewCommandPlan(requestText: string) {
    const currentTimeline = timelineRef.current ?? timeline;
    const request = requestText.trim();
    if (!currentTimeline || !request) { setAiPlanError('先用一句话说清楚你想怎么改。'); return; }
    setCommandBusy(true); setError(''); setNotice(''); setAiPlanError('');
    try {
      const plan = await callCapability<any>('media.workbench.timeline.command.plan', {workspace_root: workspace, timeline: currentTimeline, command_text: request});
      if (plan?.state !== 'ready' || !plan?.preview) {
        const message = (plan?.blockers ?? []).join('；') || '没有可执行的精剪命令';
        setAiPlanError(message);
        setError(message);
        return;
      }
      const diff = await callCapability<TimelineDiff>('media.workbench.timeline.diff', {base_timeline: currentTimeline, target_timeline: plan.preview});
      setAiChangePlan(createTimelineChangePlan({request, projectId, projectName, timeline: currentTimeline, plan, diff}));
      setAiPlanApplied(false);
      setPendingCommands({commands: plan.commands ?? [], diff, label: plan.formatted || request});
      setAiPlanPreviewOpen(false);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setAiPlanError(message);
      setError(message);
    } finally { setCommandBusy(false); }
  }
  async function applyPendingCommands(selected: Set<string>) {
    if (!pendingCommands) return;
    const commands = pendingCommands.commands.filter((command) => {
      const clip = command.clip as any;
      const id = String(command.clip_id ?? clip?.id ?? '');
      return !id || selected.has(id);
    });
    setPendingCommands(null);
    setAiPlanPreviewOpen(false);
    if (commands.length && await apply(commands)) setAiPlanApplied(true);
  }
  function discardAiPlan() {
    setPendingCommands(null);
    setAiPlanPreviewOpen(false);
    setAiChangePlan(null);
    setAiPlanApplied(false);
    setAiPlanError('');
  }  async function compareHistory(entry: HistoryEntry) {
    if (!timeline) return;
    try {
      const diff = await callCapability<any>('media.workbench.timeline.diff', {base_timeline: entry.timeline, target_timeline: timeline});
      setHistoryDiff(diff);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
  }
  function restoreHistory(entry: HistoryEntry) {
    if (!timeline) return;
    replaceTimeline(entry.timeline, `已恢复第 ${entry.revision} 版快照`);
  }
  function insertArtifactAt(trackId: string, frame: number, artifactId?: string) {
    const artifact = artifactId ? artifacts.find((item) => item.artifact_id === artifactId) : undefined;
    if (artifact) insertArtifact(artifact, trackId, frame);
  }
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      const target = event.target as HTMLElement | null;
      if (mode === 'deliver' || !active || event.defaultPrevented || event.isComposing || document.querySelector('dialog[open], [role="dialog"], [role="alertdialog"], [role="menu"]')) return;
      if (event.key === 'Escape' && drawerOpen) {
        event.preventDefault();
        event.stopPropagation();
        const trigger = visibleRight ? 'timeline-inspector-toggle' : visibleLeft === 'media' ? 'timeline-media-toggle' :
          visibleLeft === 'transcript' && textPanelMode === 'captions' ? 'timeline-subtitles-toggle' : 'timeline-edit-more';
        setDrawer(null);
        document.querySelector<HTMLButtonElement>(`[data-testid="${trigger}"]`)?.focus();
        return;
      }
      if (target?.closest('[role="tablist"], .timeline-side-panel')) return;
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') { event.preventDefault(); if (dirty && !busy) void save(); return; }
      const focus = timelineShortcutFocus(target);
      if (focus === 'blocked') return;
      const key = event.key.toLowerCase();
      const mod = event.metaKey || event.ctrlKey;
      if (mod && key === 'z') {
        event.preventDefault();
        if (event.shiftKey) redo(); else undo();
        return;
      }
      if (mod && key === 'y') { event.preventDefault(); redo(); return; }
      if (mod || event.altKey) return;
      if (key === ' ') {
        if (target?.closest('button, summary, a[href]')) return;
        event.preventDefault();
        setPlaying((value) => !value);
        return;
      }
      if (focus === 'playhead' && (key === 'home' || key === 'end' || (!event.shiftKey && (key === 'arrowleft' || key === 'arrowright')))) return;
      if (key === 'arrowleft') { event.preventDefault(); setPlayhead((frame) => Math.max(0, frame - (event.shiftKey ? 10 : 1))); return; }
      if (key === 'arrowright') { event.preventDefault(); setPlayhead((frame) => Math.min(duration - 1, frame + (event.shiftKey ? 10 : 1))); return; }
      if (key === 'home') { event.preventDefault(); setPlayhead(0); return; }
      if (key === 'end') { event.preventDefault(); setPlayhead(duration - 1); return; }
      if (key === 'escape') { selectClips([]); return; }
      const trim = trimShortcut(event);
      if (trim && !busy) {
        event.preventDefault();
        if (!event.repeat) trimSelectedAtPlayhead(trim.edge, trim.ripple);
        return;
      }
      if (!selectedClip || busy) return;
      if (key === 'b' && !mod && !event.altKey) { event.preventDefault(); if (!event.repeat) splitSelectedAtPlayhead(); }
      else if (key === 'delete' && event.shiftKey && !mod && !event.altKey) { event.preventDefault(); if (!event.repeat) void deleteSelected(true); }
      else if ((key === 'delete' || key === 'backspace') && !mod && !event.altKey && !event.shiftKey) { event.preventDefault(); if (!event.repeat) void deleteSelected(); }
      else if (key === 'i') { event.preventDefault(); void apply([{op: 'insert', track_id: selectedClip.track_id, at_frame: playhead, clip: {...selectedClip, id: selectedClip.id + '-i' + playhead}}]); }
      else if (key === 'o') { event.preventDefault(); void apply([{op: 'overwrite', track_id: selectedClip.track_id, at_frame: playhead, clip: {...selectedClip, id: selectedClip.id + '-o' + playhead}}]); }
      else if (key === 'n') { event.preventDefault(); setSnap((value) => !value); }
      else if (key === '?') { event.preventDefault(); setShortcutsOpen(true); }
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [timeline, undoStack, redoStack, selectedClip, selectedClips, selectedIds, busy, playhead, duration, active, mode, dirty, drawerOpen, visibleRight, visibleLeft, textPanelMode, rippleFollow]);
  useEffect(() => {
    if (!selectedClip) return;
    setSourceIn(selectedClip.source_in_frame ?? 0);
    setSourceOut(selectedClip.source_out_frame ?? selectedClip.duration_frames);
  }, [selectedClip?.id]);


  if (!timeline) {
    const deliverBlocked = mode === 'deliver';
    if (timelineLoading || error) return (
      <section className="timeline-editor flex h-full flex-col items-center justify-center gap-4 p-6" data-mode={mode} data-editor-fullscreen={editorFullscreen.expanded} aria-busy={timelineLoading}>
        {fullscreenControl}{fullscreenMessage}
        {timelineLoading ? <p role="status">正在读取时间轴…</p> : <><UserError error={error} context="读取时间轴" onRetry={() => void load()} /><button type="button" className="btn" onClick={() => void load()}>重新读取</button></>}
      </section>
    );
    return (
      <div className="timeline-editor flex h-full flex-col" data-mode={mode} data-editor-fullscreen={editorFullscreen.expanded} data-stage-surface={stageView.stageLabel} data-media-open={mediaPanelOpen} data-text-open={transcriptOpen} data-inspector-open={inspectorPanelOpen} style={{background: 'var(--ink-950)', '--media-panel-width': `${mediaPanelWidth}px`, '--inspector-panel-width': `${inspectorPanelWidth}px`} as React.CSSProperties}>
        <div className="timeline-empty-header flex flex-wrap items-center gap-2 px-3 py-2" style={{borderBottom: '1px solid var(--line)', background: 'var(--ink-900)'}}>
          <span className="text-[12px] font-semibold" data-testid="timeline-stage-label">{stageView.stageLabel}</span>
          <span className="badge" data-timeline-state={timelineLoading ? "loading" : "empty"}>{timelineLoading ? "正在读取时间轴…" : stageView.emptyLabel}</span>
          <span className="ml-auto text-[10px]" style={{color: 'var(--fg-dim)'}}>{stageView.emptyHint}</span>
          {fullscreenControl}
        </div>
        {fullscreenMessage}
        <LocalDraftRecovery recovery={recovery} busy={busy || dirty} onRestore={restoreDraft} />
        <div className="timeline-empty-content flex min-h-0 flex-1 items-start justify-center overflow-auto p-6">
          <div className="mt-4 w-full max-w-[720px] rounded-xl border p-5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
            <div className="flex items-center gap-2">
              <span className={`badge ${deliverBlocked ? 'badge-warn' : 'badge-accent'}`}>{deliverBlocked ? '前置条件未满足' : '素材剪辑'}</span>
              <strong className="text-[15px]" data-testid="timeline-stage-title">{stageView.emptyTitle}</strong>
            </div>
            <div className="mt-3 text-[11px] leading-5" style={{color: 'var(--fg-muted)'}}>{stageView.emptyMessage}</div>
            {deliverBlocked ? (
              <div className="mt-4 flex items-center gap-2">
                <button type="button" className="btn btn-primary" data-testid="timeline-return-to-edit" onClick={() => { if (onModeChange) onModeChange(stageView.returnMode); else setMode(stageView.returnMode); }}>返回剪辑</button>
              </div>
            ) : (
              <>
                <div className="mt-3 flex flex-wrap items-center gap-2 text-[10.5px]" style={{color: 'var(--fg-muted)'}}>
                  <label>目标时长 <input className="field ml-1 w-16" type="number" min={3} max={180} value={targetDuration} onChange={(event) => setTargetDuration(Number(event.target.value) || 15)} aria-label="目标时长" /> 秒</label>
                  <span>· {videoArtifacts.length} 个视频素材</span>
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {videoArtifacts.slice(0, 12).map((artifact, index) => {
                    const checked = selectedMedia.includes(artifact.artifact_id);
                    return <label key={artifact.artifact_id} className="badge cursor-pointer" style={{borderColor: checked ? 'var(--accent)' : 'var(--line)', color: checked ? 'var(--accent)' : 'var(--fg-muted)'}}><input type="checkbox" className="mr-1" checked={checked} onChange={() => setSelectedMedia((current) => current.includes(artifact.artifact_id) ? current.filter((id) => id !== artifact.artifact_id) : [...current, artifact.artifact_id])} />{friendlyMediaLabel({id: artifact.artifact_id, kind: artifact.kind, title: artifact.title, index})}</label>;
                  })}
                  {!videoArtifacts.length ? <span className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>还没有可用于剪辑的视频，先从资源库选择素材。</span> : null}
                </div>
                <div className="mt-4 flex flex-wrap gap-2">
                  <button type="button" className={!videoArtifacts.length ? "btn btn-primary" : "btn"} disabled={busy} onClick={() => setExternalLibraryOpen('media')}><Library size={13} />导入素材</button>
                  {selectedMedia.length === 1 && <button type="button" className="btn" disabled={busy} onClick={() => { const artifact = videoArtifacts.find(item => item.artifact_id === selectedMedia[0]); if (artifact) void startFromVideo(artifact); }}><Film size={13} />用所选视频开始剪辑</button>}
                  <button type="button" className="btn" disabled={busy || !selectedMedia.length || Boolean(durationConflictReason)} title={durationConflictReason || undefined} onClick={() => void autoEdit()}>生成可精修时间轴</button>
                  <button type="button" className="btn" disabled={busy} onClick={() => newTimeline()}>建立空白时间线</button>
                </div>
              </>
            )}
            <UserError error={error} context={deliverBlocked ? '导出与交付' : '生成可精修时间轴'} compact />
            {notice ? <div className="mt-3 text-[10.5px]" style={{color: 'var(--ok)'}}>{notice}</div> : null}
          </div>
        </div>
        {externalLibraryOpen ? <ExternalMediaLibraryPicker workspace={workspace} projectId={projectId} onClose={() => setExternalLibraryOpen(false)} onImported={(artifact) => importedMedia(artifact as Artifact)} /> : null}
      </div>
    );
  }
  function toggleSidePanel(panel: EditingPanel, next: boolean) {
    if (panel === 'inspector') setInspectorPanelOpen(next);
    else if (next) {
      setMediaPanelOpen(panel === 'media');
      setTranscriptOpen(panel === 'transcript');
      setHistoryOpen(panel === 'history');
      setAssetOpen(panel === 'asset');
      setSemanticOpen(panel === 'semantic');
    } else {
      ({media: setMediaPanelOpen, transcript: setTranscriptOpen, history: setHistoryOpen, asset: setAssetOpen, semantic: setSemanticOpen})[panel](false);
    }
    setDrawer(current => next ? panel : current === panel ? null : current);
  }
  const hasTimelineContent = timeline.tracks.some((track) => track.clips.length > 0);
  const aiEditor = <AiCreationBar
    mode="source_cut"
    draft={{value: aiDraft, onChange: setAiDraft}}
    inlinePlan
    label="AI 修改"
    submitLabel="预览修改"
    targetLabel={selectedClip ? `${selectedMediaLabel} · 第 ${selectedClipIndex + 1} 段` : `整条时间线 · 第 ${timeline.revision} 版`}
    busy={commandBusy}
    disabled={busy}
    plan={aiPlanPreviewOpen ? null : aiChangePlan}
    applied={aiPlanApplied}
    error={aiPlanError}
    onPlan={previewCommandPlan}
    onShowPreview={() => { setAiDialogOpen(false); setAiPlanPreviewOpen(true); }}
    onDiscard={discardAiPlan}
    onUndo={() => { undo(); setAiPlanApplied(false); }}
  />;
  return (
    <div className="timeline-editor flex h-full flex-col" data-mode={mode} data-editor-fullscreen={editorFullscreen.expanded} data-empty={!hasTimelineContent} style={{background: 'var(--ink-950)'}}>
      <LocalDraftRecovery recovery={recovery} busy={busy || commandBusy || dirty} onRestore={restoreDraft} />
      <div className="timeline-editor-header">
        <div className="timeline-title-block">
          <div>
            <div className="timeline-title" data-testid="timeline-stage-title">{projectName || stageView.workspaceTitle}</div>
          </div>
          <div className="timeline-meta">
            <span data-testid="timeline-commit-status" data-dirty={dirty}>{dirty ? "未保存" : ""}</span><span>时间线 v{timeline.revision}</span>
            {portraitCanvas && mode !== 'deliver' && <button type="button" className="btn btn-ghost portrait-layout" aria-pressed={portraitSide} title="竖屏项目并排预览，空间不足时自动上下排列" onClick={()=>setPortraitSide(!portraitSide)}>{portraitSide ? '上下布局' : '并排预览'}</button>}
            <span>{timeline.timebase.den === 1 ? `${timeline.timebase.num} fps` : `${timeline.timebase.num}/${timeline.timebase.den} fps`}</span>
            {mode === 'deliver' ? <span>画布 {timeline.canvas.width}×{timeline.canvas.height}</span> :
              <button type="button" className="btn btn-ghost timeline-canvas-settings-trigger" aria-haspopup="dialog"
                disabled={busy || commandBusy} onClick={() => {setPlaying(false); setToolDialog('sequence');}}>
                画布 {canvasAspectLabel(timeline.canvas) ? canvasAspectLabel(timeline.canvas) + ' · ' : ''}{timeline.canvas.width}×{timeline.canvas.height}
              </button>}
            {selectedIds.length > 1 ? <span className="timeline-meta-selected">已选 {selectedIds.length} 个</span> : selectedClip ? <span className="timeline-meta-selected">{selectedMediaLabel}</span> : null}
          </div>
        </div>
        <div className="timeline-header-actions">
          <button type="button" data-testid="timeline-media-toggle" className="btn btn-ghost" data-active={visibleLeft === 'media'} aria-expanded={visibleLeft === 'media'} onClick={() => toggleSidePanel('media', visibleLeft !== 'media')}><PanelLeft size={13} />素材</button>
          <button type="button" data-testid="timeline-subtitles-toggle" className="btn btn-ghost" data-active={visibleLeft === 'transcript' && textPanelMode === 'captions'} aria-expanded={visibleLeft === 'transcript' && textPanelMode === 'captions'} onClick={() => {setTextPanelMode('captions'); toggleSidePanel('transcript', visibleLeft !== 'transcript' || textPanelMode !== 'captions');}}><MessageSquareText size={13} />字幕</button>
          <button type="button" data-testid="timeline-inspector-toggle" className="btn btn-ghost" data-active={visibleRight} aria-expanded={visibleRight} disabled={!selectedClip} onClick={() => toggleSidePanel('inspector', !visibleRight)} title={selectedClip ? '编辑当前片段属性' : '先选择一个片段'}><SlidersHorizontal size={13} />属性</button>
          <div className="timeline-more-menu" data-testid="timeline-more-menu" data-active={transcriptOpen || historyOpen || assetOpen || semanticOpen || davinciOpen || commentsOpen || shortcutsOpen}>
            <button ref={moreMenuTriggerRef} data-testid="timeline-edit-more" type="button" className="btn btn-ghost" title="更多剪辑工具" data-active={moreMenuOpen} aria-haspopup="menu" aria-expanded={moreMenuOpen} aria-controls="timeline-more-menu-popover" onClick={() => setMoreMenuOpen((value) => !value)}>更多</button>
            {moreMenuOpen && moreMenuPosition && typeof document !== 'undefined' ? createPortal(
              <div
                ref={moreMenuPopoverRef}
                id="timeline-more-menu-popover"
                className="timeline-more-menu-popover"
                role="menu"
                aria-label="更多剪辑工具"
                style={{top: moreMenuPosition.top, left: moreMenuPosition.left, right: moreMenuPosition.right, width: moreMenuPosition.compact ? 'auto' : 210}}
                onKeyDown={(event) => {
                  const items = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button:not(:disabled)'));
                  if (!items.length) return;
                  const index = items.indexOf(document.activeElement as HTMLButtonElement);
                  let next = -1;
                  if (event.key === 'ArrowDown') next = (index + 1) % items.length;
                  else if (event.key === 'ArrowUp') next = (index - 1 + items.length) % items.length;
                  else if (event.key === 'Home') next = 0;
                  else if (event.key === 'End') next = items.length - 1;
                  if (next < 0) return;
                  event.preventDefault();
                  items[next].focus();
                }}
              >
                <button type="button" role="menuitem" data-testid="timeline-text-toggle" onClick={() => {setMoreMenuOpen(false); setTextPanelMode('text'); toggleSidePanel('transcript', true);}}><MessageSquareText size={13} />标题与文本</button>
                <button type="button" role="menuitem" data-testid="timeline-source-monitor-toggle" disabled={!sourceAvailable} onClick={() => {setMoreMenuOpen(false); setSourceMonitorOpen(value => !value);}}><Film size={13} />{showSource ? '隐藏源监视器' : '显示源监视器'}</button>
                <button type="button" role="menuitem" onClick={() => {setMoreMenuOpen(false); setAiDialogOpen(true);}}><Sparkles size={13} />AI 修改</button>
                <button type="button" role="menuitem" data-testid="timeline-auto-edit-open" onClick={() => {setMoreMenuOpen(false); openAutoEdit();}}>自动剪辑</button>
                <button type="button" role="menuitem" onClick={() => {setPlaying(false); setMoreMenuOpen(false); setToolDialog('sequence');}}>画布设置</button>
                <button type="button" role="menuitem" onClick={() => { setMoreMenuOpen(false); setToolDialog('media'); }}>素材管理</button>
                <button type="button" role="menuitem" data-testid="timeline-narration-open" disabled={busy || commandBusy} onClick={() => { setPlaying(false); setMoreMenuOpen(false); setToolDialog('narration'); }}><Mic2 size={13} />生成旁白</button>
                <button type="button" role="menuitem" data-active={historyOpen} onClick={() => { setMoreMenuOpen(false); toggleSidePanel('history', !historyOpen); }}><HistoryIcon size={13} />历史</button>
                <button type="button" role="menuitem" data-active={assetOpen} onClick={() => { setMoreMenuOpen(false); toggleSidePanel('asset', !assetOpen); }}><Library size={13} />市场</button>
                <button type="button" role="menuitem" data-active={semanticOpen} onClick={() => { setMoreMenuOpen(false); setSemanticQuery(searchQuery); toggleSidePanel('semantic', true); }}><Sparkles size={13} />找片段</button>
                <button ref={davinciTriggerRef} type="button" role="menuitem" data-testid="timeline-davinci-open" data-active={davinciOpen} disabled={!projectId} onClick={() => { setMoreMenuOpen(false); setDavinciOpen(true); }}><ExternalLink size={13} />DaVinci 精剪</button>
                <button type="button" role="menuitem" onClick={() => { setMoreMenuOpen(false); void loadComments(); }} disabled={busy}>批注</button>
                <button type="button" role="menuitem" data-testid="timeline-shortcuts" onClick={() => { setMoreMenuOpen(false); setShortcutsOpen((value) => !value); }}><span className="timeline-more-kbd">?</span>快捷键</button>
              </div>, document.body) : null}
          </div>
          <span className="timeline-action-divider" />
          <button type="button" data-testid="timeline-undo" className="icon-btn" aria-label="撤销" disabled={!undoStack.length || busy} onClick={undo} title="撤销 Ctrl+Z"><Undo2 size={14} /></button>
          <button type="button" data-testid="timeline-redo" className="icon-btn" aria-label="重做" disabled={!redoStack.length || busy} onClick={redo} title="重做 Ctrl+Shift+Z"><Redo2 size={14} /></button>
          {dirty ? <button type="button" data-testid="timeline-save" className="btn" disabled={busy} title="保存当前时间轴与本次修改记录" onClick={() => void save()}>保存修改</button> : <span className="timeline-save-state" data-testid="timeline-save" aria-label="时间轴已保存">已保存</span>}
          {(deliveryLocked || deliveryProgress) && <button type="button" className="btn" data-testid="timeline-export-progress" onClick={() => setDeliveryProgressOpen(true)}><FileDown size={14} />{deliveryLocked ? '导出进度' : '导出结果'}</button>}
          <button type="button" data-testid="timeline-export-open" className={mode === 'deliver' || !hasTimelineContent ? 'btn' : 'btn btn-primary'} onClick={() => { const next = mode === 'deliver' ? 'pro' : 'deliver'; if (onModeChange) onModeChange(next); else setMode(next); }} title={mode === 'deliver' ? '返回剪辑工作区' : '进入导出与交付'}>{mode === 'deliver' ? '返回剪辑' : '导出'}</button>
          {fullscreenControl}
        </div>
      </div>
      {fullscreenMessage}
      {previewError ? <div className="timeline-proxy-warning"><UserError error={previewError} context="生成代理预览" compact /></div> : null}
      {error || notice ? <div className="timeline-toast-stack">{error ? <div className="timeline-toast timeline-toast-error"><UserError error={error} context="时间轴操作" compact /></div> : null}{notice ? <div className="timeline-toast timeline-toast-ok">{notice}</div> : null}</div> : null}
      {mode === 'deliver' ? (
        <section className="delivery-task-surface" aria-label="导出设置">
          <header className="delivery-task-header">
              <div className="delivery-section-tabs" role="tablist" aria-label="导出工作区" onKeyDown={(event) => {
                const tabs = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]'));
                const index = tabs.indexOf(document.activeElement as HTMLButtonElement);
                const next = event.key === 'ArrowRight' ? (index + 1) % tabs.length : event.key === 'ArrowLeft' ? (index + tabs.length - 1) % tabs.length : event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1 : -1;
                if (next >= 0) {event.preventDefault(); tabs[next].click(); tabs[next].focus();}
              }}>
                {([['settings', '视频'], ['cover', '封面']] as const).map(([id, label]) => <button key={id} type="button" role="tab" id={`delivery-tab-${id}`} aria-selected={deliverySection === id} aria-controls={`delivery-panel-${id}`} tabIndex={deliverySection === id ? 0 : -1} onClick={() => setDeliverySection(id)}>{label}</button>)}
              </div>
              <p>导出来源 · 当前时间线第 {timeline.revision} 版 · {(duration / timelineFps(timeline.timebase)).toFixed(1)} 秒{dirty ? ' · 有未保存修改' : ''}</p>
              <div className="delivery-utilities" hidden={deliverySection !== 'settings'}>
                <button type="button" className="btn btn-ghost" disabled={dirty || busy || deliveryLocked || !!deliveryIntent || !savedTimelineHash} onClick={() => setDeliveryDialog('edition')}>登记后期成片</button>
                <button type="button" className="btn btn-ghost" onClick={() => setDeliveryDialog('history')}><HistoryIcon size={14} />成片记录</button>
                <button type="button" className="btn btn-ghost" onClick={() => setDeliveryDialog('checks')}><ShieldCheck size={14} />检查详情</button>
              </div>
          </header>
          <div className="delivery-workspace" id="delivery-panel-settings" role="tabpanel" aria-labelledby="delivery-tab-settings" hidden={deliverySection !== 'settings'}>
            <aside className="delivery-preview-pane" aria-label="成片核对">
              <DeliveryFilePreview workspace={workspace} artifact={selectedDelivery} revision={timeline.revision} timelineHash={dirty ? undefined : savedTimelineHash}
                onDimensions={(id, size) => setProbedDeliveries(old => ({...old, [id]: size}))} />
              <p className="delivery-preview-note" data-testid="delivery-pair-status">{selectedDelivery
                ? [!selectedDeliveryCurrent ? '正在查看历史成片' : reusableSelected ? (externalFinish ? '保留后期成片原画质和调色' : '复用所选成片') :
                  deliverySpecWarning || (selectedSpec === 'unknown' ? '正在核对成片尺寸' : '按当前时间线重新生成'),
                  currentCover ? '所选成片已关联封面' : '所选成片未关联封面'].join(' · ')
                : '当前版本待生成视频'}</p>
            </aside>
            <div className="delivery-section-body" aria-label="视频导出设置">
          <fieldset className="delivery-settings-fields" disabled={deliveryLocked || Boolean(deliveryIntent?.batch && deliveryIntent.videoId)}>
          {externalFinish && <p className="edition-warning" role="status">{reusableSelected ? '将直接保存后期文件，不再套用编码预设。' : '请核对当前版本和画面尺寸，并关闭烧录字幕以保留外部调色。如需重新生成，请在成片记录中另存独立版本。'}</p>}
          <section className="delivery-settings-group" aria-labelledby="delivery-render-heading">
            <h3 id="delivery-render-heading">生成规格</h3>
            <label className="delivery-form-field">平台预设
              <select className="field" value={deliveryPreset} onChange={(event) => setDeliveryPreset(event.target.value)} id="delivery-preset" aria-label="导出预设">
                <option value="master">母版</option><option value="web">Web</option><option value="douyin">抖音竖屏</option><option value="bilibili">B 站</option><option value="youtube">YouTube</option><option value="xigua">西瓜视频</option>
              </select>
            </label>
            <p className="delivery-scope delivery-output-spec" data-testid="delivery-output-spec">{outputSize && outputPreset
              ? `本次目标 · ${outputSize.width} × ${outputSize.height} · ${Number(timelineFps(timeline.timebase).toFixed(3))} fps · MP4 / H.264 · CRF ${outputPreset.crf}${outputPreset.max_rate ? ` · 视频峰值 ${outputPreset.max_rate.replace(/M$/i, ' Mbps')}` : ''}`
              : presetCatalogError ? <>暂时无法读取导出规格 <button type="button" className="btn btn-ghost" onClick={() => setPresetCatalogAttempt(value => value + 1)}>重试读取规格</button></> : '正在读取导出规格…'}</p>
            {grade && !externalFinish && hasFinishedInput && !(graded && reusableSelected) &&
              <p className="delivery-scope">时间线含已生成的视频，默认关闭调色以免重复应用。</p>}
            {grade && !externalFinish && (graded && reusableSelected ?
              <p className="delivery-scope">已调色 · {selectedDelivery?.title} · 直接复用</p> :
              <label className="delivery-checkbox"><input type="checkbox" checked={gradeEnabled} onChange={e => setGradeChoice(e.target.checked)} />导出时应用 {grade.name}，保留母版</label>)}
            <label className="delivery-checkbox"><input type="checkbox" checked={burnSubtitles} onChange={(event) => setBurnSubtitles(event.target.checked)} />烧录字幕</label>
            {outputSize && outputSize.width * timeline.canvas.height !== outputSize.height * timeline.canvas.width
              ? <p className="delivery-scope">目标画幅与画布不同，导出将完整保留构图并补黑边。</p> : null}
            {dirty ? <p role="status" className="delivery-library-warning">生成视频前请保存时间线修改。</p> : null}
          </section>
          <section className="delivery-settings-group" aria-labelledby="delivery-save-heading">
            <div className="delivery-name-heading">
              <h3 id="delivery-save-heading">输出文件</h3>
              {selectedDelivery && <button type="button" className="btn btn-ghost" disabled={busy || deliveryLocked || !!deliveryIntent || !selectedDelivery.sha256}
                onClick={() => setDeliveryDialog('rename')}>重命名成片</button>}
            </div>
            <label className="delivery-name-field">本次文件名
              <input className="field" maxLength={84} aria-invalid={!!invalidFilename} aria-describedby={invalidFilename ? 'delivery-filename-problem' : undefined} value={deliveryIntent?.batch?.planned_filename || customFilename}
                placeholder={plannedFile?.replace(/\.mp4$/i, '') || '留空使用账号规则'} disabled={deliveryLocked || !!deliveryIntent}
                onChange={event => setFilenameEdit({key: nameKey, value: event.target.value})} />
            </label>
            {invalidFilename && <p className="delivery-name-error" role="alert" id="delivery-filename-problem">{invalidFilename}</p>}
            {plannedFile && <div className="delivery-name-preview" role="status"><span>{plannedFile}</span>
              {includeCover && plannedCover && <span>{plannedCover}{currentCover?.cover?.outputs?.[0]?.path?.match(/\.(png|jpe?g)$/i)?.[0]?.toLowerCase() || '.png'}</span>}
            </div>}
            <h3>输出文件夹</h3>
            {(directoryPlan?.plan || deliveryIntent?.directory) &&
              <output className="delivery-directory-path">{deliveryIntent?.directory || directoryPlan?.plan?.path}</output>}
            <p className="delivery-scope">{(deliveryIntent?.batch?.keep_version ?? keepDeliveryVersion) ? '写入「历史版本」，保留当前成片。' : '更新「成片」目录里上次导出的视频和封面。'}</p>
            {directoryPlan?.error && <UserError error={directoryPlan.error} context="读取输出文件夹" compact onRetry={() => setDirectoryPlanAttempt(value => value + 1)} />}
            <label className="delivery-checkbox"><input type="checkbox" checked={includeCover} onChange={(event) => setIncludeCover(event.target.checked)} />同时导出封面</label>
            <details className="delivery-advanced" open={Boolean(deliveryLibraryID) || undefined}><summary>媒体资源库</summary>
            <label className="delivery-form-field">保存到媒体库
              <select className="field" data-testid="timeline-delivery-media-library" value={deliveryLibraryID} onChange={(event) => setDeliveryLibraryID(event.target.value)} aria-label="成片落地媒体资源库" disabled={mediaLibraryState === 'loading'}>
                <option value="">不落地</option>
                {deliveryLibraryID && !mediaLibraries.some((library) => library.id === deliveryLibraryID) ? <option value={deliveryLibraryID}>原目标库（待读取）</option> : null}
                {mediaLibraries.map((library) => <option key={String(library.id)} value={String(library.id)} disabled={library.access_mode === 'read_only'}>{String(library.name || library.id)}{library.state === 'offline' ? ' · 离线' : ''}</option>)}
              </select>
            </label>
            <button type="button" className="btn btn-ghost" data-testid="timeline-delivery-library-retry" aria-disabled={mediaLibraryState === 'loading'} onClick={reloadMediaLibraries}>{mediaLibraryState === 'loading' ? '读取媒体库…' : mediaLibraryState === 'error' ? '重试读取媒体库' : '刷新媒体库'}</button>
            </details>
          </section>
          </fieldset>
            </div>
          </div>
          <div className="delivery-cover-panel" id="delivery-panel-cover" role="tabpanel" aria-labelledby="delivery-tab-cover" hidden={deliverySection !== 'cover'}>
            <CoverDock workspace={workspace} projectId={projectId} artifacts={artifacts} active={deliverySection === 'cover'}
              videoId={selectedDelivery?.artifact_id || ''} onVideoChange={setSelectedDeliveryId} onRegistered={completeDelivery}
              onDraftChange={setCoverDraftChanged}
              sourceFrame={selectedCoverFrame} onSourceFrameChange={setSelectedCoverFrame}
              onCaptureTimelineFrame={captureCoverFrame} timelineDirty={dirty} timelinePlayhead={playhead}
              finishDelivery={waitingForCover} deliveryBusy={deliveryLocked}
              onBackToVideo={() => {
                if (!selectedDelivery) {
                  if (onModeChange) onModeChange('pro');
                  else setMode('pro');
                  return;
                }
                setDeliverySection('settings'); requestAnimationFrame(() => document.getElementById('delivery-tab-settings')?.focus());
              }} />
          </div>
          {deliveryDialog === 'rename' && selectedDelivery && <RenameDelivery key={selectedDelivery.artifact_id} workspace={workspace} projectId={projectId}
            projectName={projectName} video={selectedDelivery} onClose={() => setDeliveryDialog(null)} onSaved={() => {
              setDeliveryDialog(null); setFilenameEdit(undefined);
              setNotice('成片名称已更新，已导出的文件保持原名。');
              void Promise.resolve(onSaved?.()).catch(() => setNotice('名称已保存，请刷新项目。'));
            }} />}
          {deliveryDialog === 'edition' && <FinishedEdition workspace={workspace} projectName={projectName} projectId={projectId} revision={timeline.revision}
            hash={savedTimelineHash} files={editionFiles} onClose={() => setDeliveryDialog(null)}
            onRegistered={(video, cover) => {
              setDeliveryDialog(null);
              setCoverDraftChanged(false);
              setSelectedDeliveryId(video.artifact_id);
              setDeliverySection('settings');
              setNotice(cover ? '后期成片与封面已配对登记，请核对后交付。' : '后期成片已登记，尚未关联封面。');
              void Promise.resolve(onSaved?.()).catch(() => setNotice('登记成功，请刷新项目查看新版本。'));
            }} />}
          {deliveryDialog === 'history' ? <TimelineToolDialog title="成片记录" onClose={() => setDeliveryDialog(null)}>
          <div className="timeline-existing-delivery">
            <label htmlFor="timeline-existing-delivery">导出记录</label>
            <select id="timeline-existing-delivery" className="field" value={selectedDelivery?.artifact_id || ''} onChange={(event) => setSelectedDeliveryId(event.target.value)}>
              <option value="">{deliveryCandidates.length ? '选择成片文件…' : '尚无已生成成片'}</option>
              {deliveryCandidates.map((item) => <option key={item.artifact_id} value={item.artifact_id}>{candidateLabel(item)}</option>)}
            </select>
            <div className="timeline-task-actions">
              <button type="button" className="btn" disabled={busy || dirty || deliveryLocked || Boolean(durationConflictReason)} onClick={() => {setDeliveryDialog(null); setDeliveryIntent(null); void renderTimeline('independent');}}>另存独立视频版本</button>
              <button type="button" className="btn btn-primary" onClick={() => setDeliveryDialog(null)}>返回预览</button>
            </div>
          </div>
          </TimelineToolDialog> : null}
          {deliveryDialog === 'checks' ? <TimelineToolDialog title="检查详情" onClose={() => setDeliveryDialog(null)}>
                  {qaResult ? <p className="delivery-scope" data-export-quality-state={qaResult.quality_state || (qaResult.passed ? 'passed' : 'blocked')}>{!qaResult.passed ? '检查未通过' : qaResult.quality_state === 'attention' ? '可以导出 · 有质量提醒' : '检查通过'} · {qaResult.checks?.length ?? 0} 项</p> : null}
                  <button type="button" className="btn" disabled={busy} onClick={() => void runQA()}>重新检查</button>
                  {!qaResult ? <p className="delivery-scope">尚未检查。导出时会自动检查，也可在此提前检查。</p> : null}
          {qaResult?.continuity_review?.state === 'needs_review' ? (() => {
            const review = qaResult.continuity_review;
            const blockers = exportBlockersText(qaResult.blockers);
            return <section className="timeline-export-quality" data-state="failed" role="alert" aria-label="连续性复核检查">
              <div className="timeline-export-quality-head"><strong>连续性复核尚未完成，暂时不能交付</strong><span>{review.approved ?? 0} 已通过 · {review.waived ?? 0} 已放行 · {review.pending ?? 0} 待复核 · {review.retake ?? 0} 需重拍</span></div>
              <p>请先在创作稿的连续性复核中处理待复核镜头和重拍任务；自动检查不会代替人工批准。</p>
              {blockers ? <p>{blockers}</p> : null}
            </section>;
          })() : null}
          {qaResult?.checks?.find((check: any) => check.id === 'media_specs') ? (() => {
            const mediaSpecs = qaResult.checks.find((check: any) => check.id === 'media_specs');
            const items = Array.isArray(mediaSpecs.items) ? mediaSpecs.items : [];
            const findings = items.filter((item: any) => Array.isArray(item.codes) && item.codes.length > 0);
            const sources = items.filter((item: any) => item.kind === 'video' || item.kind === 'image' || item.codes?.length);
            return <section className="timeline-export-quality" data-state={mediaSpecs.status} role={mediaSpecs.status === 'failed' ? 'alert' : 'status'} aria-label="导出画面规格检查">
              <div className="timeline-export-quality-head">
                <strong>{mediaSpecs.status === 'failed' ? '素材规格需要先处理' : mediaSpecs.status === 'warning' ? `${findings.length} 个片段有规格提醒` : '原片规格检查通过'}</strong>
                <span>导出画布 {mediaSpecs.target?.width ?? '?'}×{mediaSpecs.target?.height ?? '?'} · {(mediaSpecs.target?.fps ?? 0).toFixed?.(2) ?? mediaSpecs.target?.fps} fps</span>
              </div>
              {sources.length ? <div className="timeline-export-quality-list">{sources.map((item: any) => <div className="timeline-export-quality-item" data-state={item.status} key={item.clip_id || item.media_id}>
                <div><strong>{friendlyMediaLabel({id: item.media_id, kind: item.kind, title: artifacts.find(artifact => artifact.artifact_id === item.media_id)?.title})}</strong>
                  <span>{item.width && item.height ? `原片 ${item.width}×${item.height}` : item.kind === 'audio' ? '音频' : '规格未知'}{item.fps_value > 0 ? ` · ${Number(item.fps_value.toFixed(3))} fps` : ''}</span></div>
                {item.rotation ? <p>编码 {item.coded_width}×{item.coded_height} · 旋转 {item.rotation}°</p> : null}
                {item.messages?.length ? <ul>{item.messages.map((message: string, index: number) => <li key={`${item.codes[index] || 'finding'}-${index}`}>{message}</li>)}</ul> : null}
              </div>)}</div> : <p>没有可检查的画面素材。</p>}
            </section>;
          })() : null}
          <div className="timeline-rights-check-row">
            <label className="timeline-rights-intent"><span>公开范围</span><select className="field" value={releaseIntent} onChange={(event) => { setReleaseIntent(event.target.value as typeof releaseIntent); setRightsResult(null); setRightsCheckSnapshot(null); }} aria-label="公开发布范围">
              <option value="public_noncommercial">非商业公开</option><option value="public_commercial">商业公开</option>
            </select></label>
            <button type="button" className="btn" data-testid="timeline-rights-check" disabled={busy || rightsBusy || !timeline} onClick={() => void checkPublicRights()}>
              <ShieldCheck size={12} />{rightsBusy ? '正在检查…' : '检查公开权利'}
            </button>
          </div>
          {rightsResult ? (() => {
            const stale = rightsCheckSnapshot !== timeline;
            const sources = Array.isArray(rightsResult.sources) ? rightsResult.sources : [];
            const blockers = Array.isArray(rightsResult.blockers) ? rightsResult.blockers : [];
            return <section className="timeline-rights-report" data-state={stale ? 'stale' : rightsResult.eligible ? 'eligible' : 'blocked'} role={stale ? 'status' : rightsResult.eligible ? 'status' : 'alert'} aria-label="公开权利检查结果">
              <div className="timeline-rights-report-head"><strong>{stale ? '时间轴已变化，结果已过期' : rightsResult.eligible ? '公开使用条件已满足' : '公开使用暂不可确认'}</strong><span>{rightsResult.release_intent === 'public_commercial' ? '商业公开' : '非商业公开'} · {sources.length} 项来源</span></div>
              {!stale ? <>
                {sources.map((source: any, index: number) => <div className="timeline-rights-source" key={`${source.source_manifest_ref || source.media_id}-${index}`}>
                  <span>{source.media_id || source.source_manifest_ref || `来源 ${index + 1}`}</span><strong data-state={source.state}>{source.state === 'verified' ? '已核验' : source.state === 'missing' ? '缺少来源台账' : source.state === 'unavailable' ? '无法读取' : '存在阻断项'}</strong>
                </div>)}
                {blockers.map((blocker: any, index: number) => <div className="timeline-rights-blocker" key={`${blocker.code || 'blocker'}-${index}`}><span>{blocker.message || blocker.code || '来源权利待处理'}</span>{blocker.remediation ? <small>{blocker.remediation}</small> : null}</div>)}
              </> : <span className="timeline-rights-stale-copy">修改时间轴后需要重新检查。</span>}
            </section>;
          })() : null}
          </TimelineToolDialog> : null}
          <div className="delivery-status-area" aria-live="polite">
          {mediaLibraryState === 'error' ? <div className="delivery-library-error"><UserError error={mediaLibraryError} context="读取交付媒体库" compact /><p>目标选择已保留。请重试读取媒体库；仅保存本地文件可选择“不落地”。</p></div> : null}
          {mediaLibraryBlocker && mediaLibraryState !== 'error' ? <p className="delivery-library-warning" role="status">{mediaLibraryBlocker}</p> : null}
          </div>
          {deliveryOpenError && !deliveryProgressOpen && <UserError error={deliveryOpenError} context="打开导出文件夹" compact />}
          <footer className="delivery-actionbar project-export-actionbar">
            <div className="project-export-path">
              <span>本次输出文件夹</span>
              <code data-testid="timeline-delivery-directory" title={deliveryIntent?.directory || directoryPlan?.plan?.path}>
                {deliveryIntent?.directory || directoryPlan?.plan?.path || (invalidFilename ? '请修改本次文件名' : directoryPlan?.error ? '输出文件夹无法读取' : '正在读取输出文件夹…')}
              </code>
            </div>
            <div className="project-export-actions">
              <label className="delivery-checkbox project-export-keep-version"><input type="checkbox" data-testid="timeline-delivery-keep-version"
                checked={deliveryIntent?.batch?.keep_version ?? keepDeliveryVersion} disabled={deliveryLocked || Boolean(deliveryIntent?.batch && deliveryIntent.videoId)}
                onChange={event => {
                  setKeepDeliveryVersion(event.target.checked);
                  if (event.target.checked) setNextDeliveryBatchId(newDeliveryBatchId());
                }} />另存新版本</label>
              {lastExport && <button type="button" className="btn" data-testid="timeline-open-export-folder"
                onClick={() => void openDeliveryFile(lastExport.video_id, lastExport.video_path, 'folder')}><FolderOpen size={14} />打开所在文件夹</button>}
              {deliveryIntent?.batch && deliveryIntent.videoId && !deliveryLocked && <button type="button" className="btn btn-ghost"
                onClick={() => {setDeliveryIntent(null); setDeliveryProgress(null); setKeepDeliveryVersion(false); setNextDeliveryBatchId(newDeliveryBatchId());}}>结束本次导出</button>}
              {deliveryLocked ? <button type="button" className="btn btn-primary" onClick={() => setDeliveryProgressOpen(true)}>查看导出进度</button> :
              <button type="button" className="btn btn-primary" data-testid="timeline-publish-bundle"
                disabled={busy || dirty || !outputSize || (externalFinish && !reusableSelected && !deliveryIntent?.videoId) || Boolean(durationConflictReason) || Boolean(mediaLibraryBlocker) || (!directoryPlan?.plan && !deliveryIntent?.directory)}
                title={durationConflictReason || (dirty ? '先保存时间轴修改再导出' : undefined)}
                onClick={() => void startDelivery()}><FileDown size={14} />{deliveryIntent?.batch && deliveryIntent.videoId ? '继续本次导出' : gradePending ? (includeCover ? '调色并选封面' : '调色并导出') : !reusableSelected && !waitingForCover ? (includeCover ? '生成视频并选封面' : '生成并导出视频') : includeCover ? (!currentCover || coverDraftChanged ? '继续确认封面' : '导出视频和封面') : '导出视频'}</button>}
            </div>
          </footer>
        </section>
      ) : null}

      {deliveryProgressOpen && (deliveryProgress || exportJob.reference) && <DeliveryProgressDialog task={deliveryProgress} job={exportJob.job}
        hasReference={Boolean(exportJob.reference)} watching={exportJob.watching} cancelling={exportJob.cancelling} storageError={exportJob.storageError}
        onClose={() => {setDeliveryProgressOpen(false); setDeliveryOpenError('');}} onResume={() => void resumeExport()}
        onCancel={() => void exportJob.cancel().then(() => {if (!exportJob.watching) return resumeExport();}).catch(reason => setError(reason instanceof Error ? reason.message : String(reason)))}
        onShowVideo={() => {
          if (!onReview) {showDeliveryResult('settings'); return;}
          setDeliveryProgressOpen(false);
          onReview(deliveryProgress?.videoId);
        }} onShowCover={() => showDeliveryResult('cover')} onOpenArtifact={(id, path) => void openDeliveryFile(id, path)}
        onOpenFolder={(id, path) => void openDeliveryFile(id, path, 'folder')} openError={deliveryOpenError}
        onRetrySave={() => void retryDeliverySave()} />}
      {captionTrackEditOpen ? <CaptionTrackEdit timeline={timeline} selectedIds={selectedIds} busy={busy || commandBusy} onClose={() => setCaptionTrackEditOpen(false)} onApply={(commands, revision) => {
        if (timelineRef.current?.revision !== revision) return Promise.resolve(false);
        return apply(commands);
      }} /> : null}

      {captionEdit ? <SubtitleEditDialog timeline={timeline} target={captionEdit} busy={busy || commandBusy} onClose={() => setCaptionEdit(null)} onApply={async (commands, revision) => {
        if (timelineRef.current?.revision !== revision || busy || commandBusy) return false;
        return apply(commands);
      }} /> : null}
      {toolDialog === 'narration' ? <NarrationDialog key={`${workspace}:${projectId}`} timeline={timeline} workspace={workspace} projectId={projectId} playhead={playhead} onClose={() => setToolDialog(null)} onApply={addNarration} /> : toolDialog === 'transcription' ? <TranscriptionDialog key={`${workspace}:${projectId}`} timeline={timeline} workspace={workspace} projectId={projectId} mediaPaths={mediaPathMap()} selectedId={selected} busy={busy || commandBusy} onClose={() => setToolDialog(null)} onApply={importRecognizedSubtitles} /> : toolDialog === 'subtitle-replace' ? <SubtitleReplaceDialog timeline={timeline} selectedIds={selectedIds} busy={busy} onClose={() => setToolDialog(null)} onApply={async (commands, revision) => {
        if (timelineRef.current?.revision !== revision || busy) return false;
        return apply(commands);
      }} /> : toolDialog === 'subtitles' ? <SubtitleImportDialog timeline={timeline} busy={busy} onClose={() => setToolDialog(null)} onLoadProject={loadProjectSubtitles} onApply={importSubtitles} /> : toolDialog ? <TimelineToolDialog title={toolDialog === 'auto' ? (generatedPreview ? '初剪预览' : '自动剪辑') : toolDialog === 'media' ? '素材管理' : '画布设置'} onClose={() => setToolDialog(null)}>
        {error ? <UserError error={error} context="剪辑操作" compact /> : null}
        {toolDialog === 'auto' ? generatedPreview ? <>
          <p>方案已生成。应用将替换当前时间轴，可撤销；保存前不写入已保存版本。</p>
          <dl className="timeline-task-summary"><dt>当前</dt><dd>{timeline.tracks.reduce((n, tr) => n + tr.clips.length, 0)} 个片段</dd><dt>预览</dt><dd>{generatedPreview.timeline.tracks.reduce((n, tr) => n + tr.clips.length, 0)} 个片段 · {(generatedPreview.timeline.duration_frames / timelineFps(generatedPreview.timeline.timebase)).toFixed(1)} 秒</dd></dl>
          <ol className="timeline-task-clips">{generatedPreview.timeline.tracks.filter((tr) => tr.kind === 'video').flatMap((tr) => tr.clips).map((clip, index) => <li key={clip.id}>{friendlyMediaLabel({id: clip.media_id || clip.id, kind: 'video', index})}<span>{(clip.duration_frames / timelineFps(generatedPreview.timeline.timebase)).toFixed(1)} 秒</span></li>)}</ol>
          <div className="timeline-task-actions"><button type="button" className="btn" onClick={() => setGeneratedPreview(null)}>返回设置</button><button type="button" className="btn btn-primary" data-testid="timeline-generated-apply" disabled={busy} onClick={applyGeneratedTimeline}>应用到时间轴</button></div>
        </> : <>
          <p>从项目素材生成初剪方案，预览后再应用到当前时间轴。</p>
          <label className="timeline-task-field">目标时长（秒）<input className="field" type="number" min={3} max={180} value={targetDuration} onChange={(event) => setTargetDuration(Number(event.target.value))} aria-label="初剪目标时长" /></label>
          <div className="source-picker-actions">
            <button type="button" className="btn" aria-pressed={!reuseDelivery} disabled={busy} onClick={() => switchInputs(false)}>项目原片 · {originals.length}</button>
            <button type="button" className="btn" aria-pressed={reuseDelivery} disabled={busy || !deliveryCandidates.length} onClick={() => switchInputs(true)}>复用成片 · {deliveryCandidates.length}</button>
            <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => {setToolDialog(null); setExternalLibraryOpen('media');}}>从资源库导入</button>
          </div>
          {reuseDelivery ? <p role="status">成片可能已含音乐、转场和调色，请确认后手动选择。</p> : null}
          <fieldset className="timeline-task-sources"><legend>视频素材 · {selectedMedia.length} / {videoArtifacts.length}</legend>
            {videoArtifacts.map((a, index) => <label key={a.artifact_id} title={a.path}>
              <input type="checkbox" disabled={busy || a.ready === false || !a.path} checked={selectedMedia.includes(a.artifact_id)}
                onChange={() => setSelectedMedia(ids => ids.includes(a.artifact_id) ? ids.filter(id => id !== a.artifact_id) : [...ids, a.artifact_id])} />
              {reuseDelivery ? candidateLabel(a) : a.title}
              {a.ready === false || !a.path || offline.includes(a.artifact_id) ? ' · 离线或已变更' : ''}
            </label>)}
            {!videoArtifacts.length ? <p>没有可用原片，请导入素材或手动选择复用成片。</p> : null}
          </fieldset>
          <div className="timeline-task-actions"><button type="button" className="btn" disabled={busy || !selectedMedia.length || targetDuration < 3 || targetDuration > 180} onClick={() => void autoEdit()}>{busy ? '生成中…' : '预览初剪'}</button></div>
          <details className="timeline-task-section"><summary>剪辑结构</summary><select className="field" value={templateId} onChange={(event) => setTemplateId(event.target.value)} aria-label="剪辑结构"><option value="hook-proof-payoff">钩子-论证-收束</option><option value="six-beat-story">六拍故事</option><option value="explainer-five">五段式讲解</option></select><button type="button" className="btn" disabled={busy || !selectedMedia.length} onClick={() => void applyTemplate()}>预览结构</button></details>
          <details className="timeline-task-section"><summary>按台词组织</summary><label className="timeline-task-field">台词关键词<input className="field" value={searchQuery} onChange={(event) => setSearchQuery(event.target.value)} /></label><div className="timeline-task-actions"><button type="button" className="btn" disabled={busy || !searchQuery.trim()} onClick={() => void searchTranscript()}>搜索转写</button><button type="button" className="btn" disabled={busy || roughCutBusy || !searchQuery.trim()} onClick={() => void roughCut()}>预览台词粗剪</button></div>{searchHits.length ? <p>{searchHits.length} 段命中</p> : null}</details>
          <details className="timeline-task-section"><summary>按意图选片</summary><label className="timeline-task-field">剪辑要求<textarea className="field" value={autoRequest} onChange={(event) => setAutoRequest(event.target.value)} placeholder="例如：挑出悬念最强的片段，做成 12 秒快节奏粗剪" /></label><button type="button" className="btn" disabled={commandBusy || busy || !autoRequest.trim()} onClick={() => void previewAIRoughCutPlan(autoRequest)}>{commandBusy ? '规划中…' : '生成粗剪计划'}</button>{aiChangePlan?.apply.adapter === 'timeline.replace' ? <button type="button" className="btn" onClick={() => { setToolDialog(null); setAiPlanPreviewOpen(true); }}>查看粗剪差异</button> : null}</details>
        </> : toolDialog === 'media' ? <><p>管理当前项目素材与预览代理。</p><div className="timeline-task-actions"><button type="button" className="btn" disabled={busy} onClick={() => void inspectMedia()}>重新分析素材</button><button type="button" className="btn" disabled={proxyBusy} onClick={() => void buildProxies()}>{proxyBusy ? '生成中…' : '生成预览代理'}</button><button type="button" className="btn" disabled={busy} onClick={() => void attachSubtitles()}>导入字幕</button></div></> :
          <CanvasSettings timeline={timeline} workspace={workspace} mediaPaths={mediaPathMap} frame={playhead}
            onApply={next => {replaceTimeline(next, `画布已调整为 ${next.canvas.width}×${next.canvas.height}`); setToolDialog(null);}} />}
      </TimelineToolDialog> : null}
      {shortcutsOpen ? (
        <div className="fixed inset-0 z-30 flex items-center justify-center" style={{background: 'rgba(0,0,0,.42)'}} onClick={() => setShortcutsOpen(false)}>
          <div className="w-[420px] rounded-xl border p-4" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-label="时间轴快捷键">
            <div className="flex items-center justify-between">
              <strong className="text-[13px]">时间轴快捷键</strong>
              <button type="button" className="icon-btn" aria-label="关闭快捷键" onClick={() => setShortcutsOpen(false)}>×</button>
            </div>
            <div className="mt-3 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 text-[11px]">
              <span>撤销 / 重做</span><kbd>Ctrl Z / Ctrl Shift Z</kbd>
              <span>在播放头分割所选片段</span><kbd>B</kbd>
              <span>删除留空 / 同轨波纹删除</span><kbd>Delete / Shift Delete</kbd>
              <span>片头 / 片尾修剪至播放头</span><kbd>[ / ]</kbd>
              <span>同轨波纹片头 / 片尾至播放头</span><kbd>Shift [ / Shift ]</kbd>
              <span>插入 / 覆盖</span><kbd>I / O</kbd>
              <span>吸附开关</span><kbd>N</kbd>
              <span>打开快捷键表</span><kbd>?</kbd>
            </div>
            <div className="mt-3 text-[10px]" style={{color: 'var(--fg-dim)'}}>快捷键作用于所选片段；文本输入框中不会触发。{rippleFollow ? rippleFollowScope : rippleDeleteScope}</div>
          </div>
        </div>
      ) : null}
      {commentsOpen ? (
        <div className="fixed inset-0 z-30 flex items-center justify-center" style={{background: 'rgba(0,0,0,.42)'}} onClick={() => setCommentsOpen(false)}>
          <div className="w-[520px] max-h-[70vh] overflow-auto rounded-xl border p-4" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-label="时间轴批注">
            <div className="flex items-center justify-between">
              <strong className="text-[13px]">时间轴批注</strong>
              <button type="button" className="icon-btn" aria-label="关闭批注" onClick={() => setCommentsOpen(false)}>×</button>
            </div>
            <div className="mt-3 flex gap-2">
              <input className="field flex-1" value={commentText} onChange={(event) => setCommentText(event.target.value)} placeholder={`在播放头 ${(playhead / (timelineFps(timeline?.timebase))).toFixed(1)}s 添加批注`} aria-label="批注内容" />
              <button type="button" className="btn" disabled={busy || !commentText.trim()} onClick={() => void addComment()}>添加</button>
            </div>
            <div className="mt-3 space-y-2">
              {comments.length ? comments.map((comment: any) => (
                <div key={comment.id} className="flex items-start gap-2 rounded-md border px-2.5 py-2" style={{borderColor: 'var(--line)', opacity: comment.status === 'resolved' ? 0.55 : 1}}>
                  <span className="badge badge-accent">{comment.timecode}</span>
                  <div className="min-w-0 flex-1 text-[10.5px]"><div>{comment.text}</div><div className="mt-0.5 text-[9px]" style={{color: 'var(--fg-dim)'}}>{commentCategoryLabel(comment.category)} · {commentStatusLabel(comment.status)}</div></div>
                  {comment.status !== 'resolved' ? <button type="button" className="btn h-6" onClick={() => void resolveComment(comment.id)}>解决</button> : null}
                </div>
              )) : <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>还没有批注。拖动播放头到需要讨论的位置再添加。</div>}
            </div>
          </div>
        </div>
      ) : null}
      {mode !== 'deliver' ? <>
      <TimelineAudioMixer timeline={timeline} workspace={workspace} playhead={playhead} playing={playing} active={active} onLevels={setAudioLevels} />
      <div ref={editingRef} className="editing-workspace" data-docked={dock.docked} style={{
        minBlockSize: centerWidth <= 420 ? 406 : undefined,
        '--edit-left': `${dock.left}px`, '--edit-right': `${dock.right}px`,
        '--edit-track-height': `${effectiveTimelineHeight}px`, '--edit-monitor-min': `${monitorMin}px`,
        '--media-panel-width': `${dock.left || mediaPanelWidth}px`, '--inspector-panel-width': `${dock.right || inspectorPanelWidth}px`,
      } as React.CSSProperties}>
      <div className="editing-center" data-portrait-side={portraitSide && portraitCanvas && !showSource && centerWidth >= 860} inert={drawerOpen}>
        <div className="timeline-viewers" data-source-open={showSource} data-split-monitors={splitMonitors} style={{'--source-share': `${sourcePercent}%`} as React.CSSProperties}>
          {showSource ? <div id="editing-source-monitor" className="timeline-source-monitor source-monitor nle-monitor">
            <div className="nle-monitor-head">
              <div className="nle-monitor-title">
                <span className="nle-monitor-kicker">素材</span>
                <strong>源监视器</strong>
              </div>
              <div className="nle-monitor-head-meta">
                <span title={selectedMediaLabel}>{selectedMediaLabel}</span>
                <button className="icon-btn" type="button" aria-label="关闭源监视器" onClick={() => setSourceMonitorOpen(false)}><X size={14} /></button>
              </div>
            </div>
            <div className="nle-monitor-stage-shell">
              <div className="source-monitor-stage nle-monitor-stage" style={{aspectRatio: sourceAspect, maxHeight: 240}}>
                {selectedClip && mediaUrl ? (
                  selectedKind?.startsWith('video')
                    ? <video src={mediaUrl} controls muted playsInline preload="metadata" onLoadedMetadata={(event) => setSourceVideoMeta({width: event.currentTarget.videoWidth, height: event.currentTarget.videoHeight})} />
                    : <img src={mediaUrl} alt="源片段画面" />
                ) : null}
                {!selectedClip ? <div className="nle-monitor-empty"><Film size={22} /><span>从时间线选择一个片段</span></div> : null}
                {selectedClip && !mediaUrl && !mediaError ? <div className="nle-monitor-empty"><span>正在载入源画面…</span></div> : null}
                {selectedClip && mediaError ? <UserError error={mediaError} context="源监视器加载素材" compact /> : null}
                {selectedClip ? <div className="nle-stage-label">{selectedMediaLabel}<span>源片段</span></div> : null}
                <div className="nle-stage-format">IN {sourceIn}f · OUT {sourceOut}f</div>
              </div>
            </div>
            <div className="nle-transport source-monitor-transport">
              <label className="source-range-field"><span>入点</span><input type="number" min={0} value={sourceIn} onChange={(event) => setSourceIn(Number(event.target.value) || 0)} aria-label="源入点" /></label>
              <label className="source-range-field"><span>出点</span><input type="number" min={1} value={sourceOut} onChange={(event) => setSourceOut(Number(event.target.value) || 1)} aria-label="源出点" /></label>
              <span className="nle-transport-duration">{selectedClip ? `${((selectedClip.duration_frames || 0) / timelineFps(timeline?.timebase)).toFixed(1)} 秒` : '—'}</span>
              <button type="button" className="btn" disabled={busy || !selectedClip} onClick={insertWithRange}>插入源范围</button>
            </div>
          </div> : null}
          {splitMonitors && <EditingSplitter vertical label="调整源监视器宽度" controls="editing-source-monitor" className="editing-source-splitter" value={sourcePercent} min={editingLayout.sourceMin} max={editingLayout.sourceMax} reset={editingLayout.sourceDefault} unit="%" pixelsPerUnit={Math.max(1,(centerWidth - 28) / 100)} onPreview={setSourceDraft} onCommit={setSourceWidth} />}
          <ProgramMonitor onFitText={apply} verifySignal={colorVerifySignal} deliveryPreset={deliveryPreset} burnSubtitles={burnSubtitles} timeline={timeline} artifacts={artifacts as Artifact[]} workspace={workspace} playhead={playhead} onPlayhead={setPlayhead} playing={playing} onPlaying={setPlaying} height={240} previewPaths={previewPaths} previewSizes={previewSizes} previewPending={previewPending || (timeline.media ?? []).some((item) => item.kind === 'video' && !previewPaths[item.id])} selectedText={selected} textBusy={busy || commandBusy} onSelectText={id => selectMonitorText(id)} onEditText={id => selectMonitorText(id, true)} onUpdateText={updateMonitorText} onSelectPicture={selectClip} onUpdatePicture={updateMonitorPicture} onSetCoverFrame={() => void openCoverAtPlayhead()} />
        </div>
      {aiDialogOpen && <TimelineToolDialog title="AI 修改" onClose={() => setAiDialogOpen(false)}>
          <div className="timeline-ai-dialog">{aiEditor}</div>
      </TimelineToolDialog>}
        <EditingSplitter vertical={false} inverse label="调整时间线高度" controls="editing-timeline" className="editing-row-splitter" value={effectiveTimelineHeight} min={trackMin} max={maxTimelineHeight} reset={Math.max(trackMin, defaultTrackHeight)} onPreview={setHeightDraft} onCommit={setTimelineHeight} />
        <div id="editing-timeline" className="timeline-canvas-host">
          {renderedTimeline ? <TimelineCanvas
            timeline={renderedTimeline}
            rippleFollow={rippleFollow}
            onRippleFollow={setRippleFollow}
            artifacts={artifacts as Artifact[]}
            workspace={workspace}
            playhead={playhead}
            onPlayhead={(frame) => { setPlaying(false); setPlayhead(frame); }}
            selectedIds={selectedIds.length ? selectedIds : selectedClip ? [selectedClip.id] : []}
            onSelect={selectClips}
            tool={tool}
            onTool={setTool}
            snap={snap}
            onSnap={setSnap}
            onApply={(commands) => { void apply(commands); }}
            onSplitCaption={(clipId, frame) => {setPlaying(false); setCaptionEdit({mode: 'split', clipId, frame});}}
            onEditTransition={clipId => {setPlaying(false); setTransitionClipId(clipId);}}
            onInsertAt={insertArtifactAt}
            diff={pendingCommands?.diff ?? historyDiff}
            audioLevels={audioLevels}
            onToast={(message) => setNotice(message)}
          /> : null}
        </div>
      </div>
      {transitionPair && <CutTransitionDialog key={transitionPair.right.id} timeline={timeline} left={transitionPair.left} right={transitionPair.right} workspace={workspace} artifacts={artifacts as Artifact[]} captions={burnSubtitles} onClose={() => setTransitionClipId('')} onApply={transition => apply([{op: 'update_clip', track_id: transitionPair.track.id, clip_id: transitionPair.right.id, clip: {...transitionPair.right, transition_in: transition}}])} />}
      {drawerOpen && <div className="editing-panel-backdrop" onClick={() => setDrawer(null)} aria-hidden="true" />}
      {visibleLeft && <div id="editing-left-panel" className="editing-dock editing-dock-left">
      {visibleLeft === 'media' ? <MediaLibraryPanel previewPaths={previewPaths} artifacts={inputs} workspace={workspace} actions={<><button type="button" className="btn" disabled={busy || commandBusy} onClick={() => {setPlaying(false); setExternalLibraryOpen('music');}}><Music2 size={13} />找音频</button><button type="button" className="btn" onClick={openAutoEdit}>自动剪辑</button><button type="button" className="btn" disabled={busy} onClick={() => void attachSubtitles()}>导入字幕</button><button type="button" className="btn" onClick={() => setToolDialog('media')}>素材管理</button></>} onClose={() => toggleSidePanel('media', false)} onInsert={(artifact) => insertArtifact(artifact)} onDragStart={(event, artifact) => { event.dataTransfer.setData('application/x-himind-artifact', artifact.artifact_id); event.dataTransfer.effectAllowed = 'copy'; }} onSemantic={(query) => { setSemanticQuery(query); toggleSidePanel('semantic', true); }} onOpenExternal={() => setExternalLibraryOpen('media')} /> : null}

      {visibleLeft === 'history' ? <HistoryPanel entries={historyEntries} currentRevision={timeline.revision} diff={historyDiff} onCompare={(entry) => void compareHistory(entry)} onRestore={restoreHistory} onClose={() => setHistoryOpen(false)} /> : null}
      {visibleLeft === 'transcript' && textPanelMode === 'text' ? <TextPanel timeline={timeline} selectedIds={selectedIds} busy={busy} onClose={() => toggleSidePanel('transcript', false)} onAdd={() => void addText()} onSelect={clip => {selectClip(clip.id); setSourceMonitorOpen(false); setPlayhead(clip.start_frame); setPlaying(false); toggleSidePanel('inspector', true);}} onCaptions={() => setTextPanelMode('captions')} /> : null}
      {visibleLeft === 'transcript' && textPanelMode === 'captions' ? <TranscriptPanel actions={<><button type="button" className="btn" data-testid="timeline-transcribe" disabled={busy || commandBusy} onClick={() => {setPlaying(false); setToolDialog('transcription');}}>识别字幕</button><button type="button" className="btn btn-ghost" onClick={() => setTextPanelMode('text')}>返回文本</button><button type="button" className="btn" disabled={busy} onClick={() => void attachSubtitles()}>导入字幕</button><button type="button" className="btn btn-ghost" disabled={busy || commandBusy || !timeline.tracks.some(track => track.kind === 'subtitle' && track.role !== 'text' && track.clips.length > 0)} onClick={() => setToolDialog('subtitle-replace')}>查找替换</button><button type="button" data-testid="timeline-subtitle-export-srt" className="btn btn-ghost" disabled={busy || commandBusy || !timeline.tracks.some(track => track.kind === 'subtitle' && track.role !== 'text' && !track.muted && track.clips.some(clip => Boolean(clip.text?.trim())))} onClick={() => void exportSubtitleSrt()} title="导出未静音字幕到当前工作区"><FileDown size={13} />导出 SRT</button></>} timeline={timeline} busy={busy || commandBusy} onTrackEdit={() => {setPlaying(false); setCaptionTrackEditOpen(true);}} onUpdateFont={(track_id, font_family) => { void apply([{op: 'set_track_font', track_id, font_family}]); }} selectedIds={selectedIds.length ? selectedIds : selectedClip ? [selectedClip.id] : []} onClose={() => toggleSidePanel('transcript', false)} onSeek={(frame) => { setPlaying(false); setPlayhead(frame); }} onSelect={selectClip} onUpdateText={(clip, text) => { void apply([{op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, text}}]); }} onUpdateTiming={(clip, startFrame, durationFrames) => { if (startFrame !== clip.start_frame || durationFrames !== clip.duration_frames) void updateSubtitleTiming(clip, startFrame, durationFrames); }} onSplit={clipId => {setPlaying(false); setCaptionEdit({mode: 'split', clipId, frame: playhead});}} onMerge={clipId => {setPlaying(false); setCaptionEdit({mode: 'merge', clipId, frame: playhead});}} /> : null}
      {visibleLeft === 'asset' ? <AssetBrowserPanel workspace={workspace} onClose={() => setAssetOpen(false)} onApplyTemplate={(id) => { setTemplateId(id); setAssetOpen(false); void applyTemplate(id); }} onToast={(message) => setNotice(message)} /> : null}
      {visibleLeft === 'semantic' ? <SemanticPanel workspace={workspace} timeline={timeline} mediaPaths={mediaPathMap()} initialQuery={semanticQuery} onClose={() => setSemanticOpen(false)} onSeek={(frame) => { setPlaying(false); setPlayhead(frame); }} onSelect={selectClip} /> : null}
      </div>}
      {visibleRight && <div id="editing-right-panel" className="editing-dock editing-dock-right">
      {visibleRight ? <ClipInspectorPanel clipTitle={selectedArtifact?.title || selectedMediaLabel} onEditTransition={clipId => {setPlaying(false); setTransitionClipId(clipId);}} onPreviewColor={() => { if (!selectedClip) return; setPlaying(false); setPlayhead(Math.max(selectedClip.start_frame, Math.min(playhead, selectedClip.start_frame + selectedClip.duration_frames - 1))); setColorVerifySignal(value => value + 1); }} busy={busy} contextActions={{clip: selectedClip ? <><div className="command-group"><span className="command-group-label">编辑</span>
                <button type="button" data-testid="timeline-blade" className="btn" disabled={busy || !splitAtPlayhead.command} title={splitAtPlayhead.reason || '在播放头分割所选片段（B）'} onClick={splitSelectedAtPlayhead}>在播放头分割</button>
                <button type="button" data-testid="timeline-lift" className="btn" disabled={busy || !deletePlan.commands.length} title={deletePlan.reason || '删除所选片段，保留空隙（Delete）'} onClick={() => void deleteSelected()}>删除（留空）</button>
                <button type="button" data-testid="timeline-ripple-delete" className="btn" disabled={busy || !rippleDeletePlan.commands.length} title={rippleDeletePlan.reason || `波纹删除（Shift+Delete）：${rippleDeletePlan.commands[0]?.ripple_follow ? rippleFollowScope : rippleDeleteScope}`} onClick={() => void deleteSelected(true)}>波纹删除</button>
                <button type="button" data-testid="timeline-insert" className="btn" disabled={busy} onClick={() => void apply([{op: 'insert', track_id: selectedClip.track_id, at_frame: playhead, clip: {...selectedClip, id: selectedClip.id + '-i' + playhead}}])}>插入</button>
                <button type="button" data-testid="timeline-overwrite" className="btn" disabled={busy} onClick={() => void apply([{op: 'overwrite', track_id: selectedClip.track_id, at_frame: playhead, clip: {...selectedClip, id: selectedClip.id + '-o' + playhead}}])}>覆盖</button>
              </div><div className="command-group"><span className="command-group-label">修剪</span>
                {([false, true] as const).flatMap(ripple => (['left', 'right'] as const).map(edge => {
                  const plan = planClipTrim(timeline, selectedClip.id, playhead, edge, ripple);
                  const label = `${ripple ? '波纹' : ''}修剪${edge === 'left' ? '片头' : '片尾'}至播放头`;
                  const shortcut = `${ripple ? 'Shift+' : ''}${edge === 'left' ? '[' : ']'}`;
                  const Icon = edge === 'left' ? ArrowLeftToLine : ArrowRightToLine;
                  return <button key={`${edge}-${ripple}`} type="button" className="icon-btn inspector-command-icon" aria-label={label} title={plan.reason || `${label}（${shortcut}）${ripple ? '；仅同轨后续片段联动' : '；保留后续片段位置'}`} disabled={busy || !plan.command} onClick={() => trimSelectedAtPlayhead(edge, ripple)}><Icon size={16} />{ripple ? <Waves className="command-ripple-mark" size={9} /> : null}</button>;
                }))}
                <button type="button" className="icon-btn inspector-command-icon" aria-label="波纹缩短0.5秒" title={durationShorten.reason || '波纹缩短0.5秒；按项目帧率取最近整帧，仅同轨联动'} disabled={busy || !durationShorten.command} onClick={() => stepSelectedDuration(-.5)}><Minus size={16} /></button>
                <button type="button" className="icon-btn inspector-command-icon" aria-label="波纹延长0.5秒" title={durationExtend.reason || '波纹延长0.5秒；按项目帧率取最近整帧，仅同轨联动'} disabled={busy || !durationExtend.command} onClick={() => stepSelectedDuration(.5)}><Plus size={16} /></button>
                <button type="button" className="btn" disabled={busy} onClick={() => void apply([{op: 'roll', track_id: selectedClip.track_id, clip_id: selectedClip.id, delta_frames: -10}])}>卷动 ←</button>
                <button type="button" className="btn" disabled={busy} onClick={() => void apply([{op: 'roll', track_id: selectedClip.track_id, clip_id: selectedClip.id, delta_frames: 10}])}>卷动 →</button>
                <button type="button" className="btn" disabled={busy} onClick={() => void apply([{op: 'slip', track_id: selectedClip.track_id, clip_id: selectedClip.id, delta_frames: -10}])}>滑移 ←</button>
                <button type="button" className="btn" disabled={busy} onClick={() => void apply([{op: 'slip', track_id: selectedClip.track_id, clip_id: selectedClip.id, delta_frames: 10}])}>滑移 →</button>
              </div><div className="command-group"><span className="command-group-label">联动</span>
                <button type="button" className="btn" disabled={busy} onClick={linkSelected}>联动 A/V</button>
                <button type="button" className="btn" disabled={busy} onClick={() => void apply([{op: 'unlink', clip_ids: [selectedClip.id]}])}>解除</button>
              </div></> : null, audio: <><div className="command-group"><span className="command-group-label">音频分析</span><button type="button" className="btn" disabled={busy} onClick={() => void removeSilence()}>预览去静音</button><label className="inspector-field inspector-field-block"><span>节奏点音频</span><select className="field" value={beatPath} onChange={(event) => setBeatPath(event.target.value)}><option value="">选择项目音频</option>{artifacts.filter((item) => item.kind.startsWith('audio/') || item.kind.startsWith('video/')).map((item, index) => <option key={item.artifact_id} value={item.path}>{friendlyMediaLabel({id: item.artifact_id, kind: item.kind, title: item.title, index})}</option>)}</select></label><button type="button" className="btn" disabled={busy || !beatPath} onClick={() => void addBeatMarkers()}>标记节奏点</button></div></>}} clip={selectedClip} timeline={timeline} selectedIds={selectedIds.length ? selectedIds : selectedClip ? [selectedClip.id] : []} workspace={workspace} playhead={playhead} onClose={() => toggleSidePanel('inspector', false)} onUpdate={updateSelected} onMove={(atFrame) => { if (selectedClip) void apply([{op: 'move', track_id: selectedClip.track_id, clip_id: selectedClip.id, at_frame: Math.max(0, Math.round(atFrame))}]); }} onTrim={(edge, delta) => { if (selectedClip && delta !== 0) void apply([{op: 'trim_edge', track_id: selectedClip.track_id, clip_id: selectedClip.id, edge, delta_frames: Math.round(delta)}]); }} onRetime={(speed) => { if (selectedClip) void apply([{op: 'retime', track_id: selectedClip.track_id, clip_id: selectedClip.id, speed, ripple: true}]); }} onSpeedCurve={() => void applySpeedCurve()} onPip={(placementOnly) => void addPictureInPicture(placementOnly)} onDelete={() => void deleteSelected()} onBatch={(action) => void batchApply(action)} onSeek={(frame) => { setPlaying(false); setPlayhead(frame); }} onApply={(commands) => { void apply(commands); }} /> : null}
      </div>}
      {dock.docked && visibleLeft && <EditingSplitter label="调整左侧面板宽度" controls="editing-left-panel" className="editing-left-splitter" value={dock.left} min={editingLayout.leftMin} max={dock.leftMax} reset={editingLayout.leftDefault} onPreview={setLeftDraft} onCommit={setMediaPanelWidth} />}
      {dock.docked && visibleRight && <EditingSplitter inverse label="调整属性面板宽度" controls="editing-right-panel" className="editing-right-splitter" value={dock.right} min={editingLayout.rightMin} max={dock.rightMax} reset={editingLayout.rightDefault} onPreview={setRightDraft} onCommit={setInspectorPanelWidth} />}
      </div>
      {externalLibraryOpen ? <ExternalMediaLibraryPicker workspace={workspace} projectId={projectId} music={externalLibraryOpen === 'music' ? {scene: projectName, durationMS: Math.round(timeline.duration_frames / timelineFps(timeline.timebase) * 1000)} : undefined} onClose={() => setExternalLibraryOpen(false)} onImported={(artifact, purpose) => importedMedia(artifact as Artifact, purpose)} /> : null}
      {davinciOpen && timeline ? <DavinciHandoffPanel key={workspace + ":" + projectId} workspace={workspace} projectId={projectId} projectName={projectName} timeline={timeline} dirty={dirty} returnFocusRef={davinciTriggerRef} onClose={() => setDavinciOpen(false)} onPrepared={(result) => setNotice('DaVinci 精剪包已准备：' + result.clip_count + ' 个片段，' + result.media_count + ' 个媒体')} onRoundtrip={(next) => { setTimeline(next); timelineRef.current = next; savedTimelineRef.current = next; setSavedRevision(next.revision); setDirty(false); pendingCommandsRef.current = []; setUndoStack([]); setRedoStack([]); setNotice('Resolve 修改已回导为第 ' + next.revision + ' 版'); void onSaved?.(); }} /> : null}
      {pendingCommands && aiPlanPreviewOpen ? <DiffPanel diff={pendingCommands.diff} onApply={(selected) => void applyPendingCommands(selected)} onDiscard={discardAiPlan} onClose={() => setAiPlanPreviewOpen(false)} /> : null}
      {aiPlanPreviewOpen && aiChangePlan?.apply.adapter === 'timeline.replace' ? <TimelineRoughCutPreview plan={aiChangePlan as TimelineAIRoughCutPlan} busy={commandBusy} error={aiPlanError} onApply={applyAIRoughCutPlan} onClose={() => setAiPlanPreviewOpen(false)} /> : null}
      </> : null}
      {missingMedia.length ? (
        <div className="fixed inset-0 z-40 flex items-center justify-center" style={{background: 'rgba(0,0,0,.48)'}} onClick={() => setMissingMedia([])}>
          <div className="w-[560px] max-h-[80vh] overflow-auto rounded-xl border p-4" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-label="导出前检查">
            <div className="flex items-center justify-between">
              <strong className="text-[14px]">导出前检查</strong>
              <button type="button" className="icon-btn" aria-label="关闭预检" onClick={() => setMissingMedia([])}>×</button>
            </div>
            <div className="mt-2 text-[12px]" style={{color: 'var(--fg-muted)'}}>有 {missingMedia.length} 个片段缺少媒体路径。请重新链接或跳过后再导出。</div>
            <div className="mt-3 space-y-2">
              {missingMedia.map((id) => {
                const track = timeline?.tracks.find((item) => item.clips.some((clip) => clip.media_id === id));
                const candidates = artifacts.filter((artifact) => track?.kind === 'audio' ? artifact.kind.startsWith('audio/') : artifact.kind.startsWith('video/') || artifact.kind.startsWith('image/'));
                return (
                  <div key={id} className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                    <div className="flex items-center gap-2">
                      <span className="font-mono text-[12px]">{id}</span>
                      <span className="badge">{track?.kind ?? 'media'}</span>
                    </div>
                    <div className="mt-1 flex items-center gap-2">
                      <select className="field flex-1" value={relinkMap[id] ?? ''} onChange={(event) => { const value = event.target.value; setRelinkMap((current) => ({...current, [id]: value})); if (value) setSkipMissing((current) => ({...current, [id]: false})); }}>
                        <option value="">选择项目素材重新链接</option>
                        {candidates.map((artifact) => <option key={artifact.artifact_id} value={artifact.artifact_id}>{artifact.artifact_id} · {artifact.kind}</option>)}
                      </select>
                      <label className="flex items-center gap-1 text-[11px]">
                        <input type="checkbox" checked={Boolean(skipMissing[id])} onChange={(event) => { const checked = event.target.checked; setSkipMissing((current) => ({...current, [id]: checked})); if (checked) setRelinkMap((current) => ({...current, [id]: ''})); }} />
                        跳过
                      </label>
                    </div>
                  </div>
                );
              })}
            </div>
            <div className="mt-2 text-[11px]" style={{color: 'var(--fg-dim)'}}>跳过只影响本次导出，不修改已保存的时间轴。</div>
            <div className="mt-3 flex justify-end gap-2">
              <button type="button" className="btn" onClick={() => {setMissingMedia([]); setDeliveryIntent(null);}}>取消</button>
              <button type="button" className="btn btn-primary" disabled={!missingMedia.every((id) => relinkMap[id] || skipMissing[id])} onClick={() => { if (timeline) void performRender(timeline, missingMedia, pendingRenderRetention, deliveryIntent); }}>继续导出</button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}
