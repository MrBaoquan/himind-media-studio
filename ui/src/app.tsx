import {profileFor} from './utils/editing-profile';
import {sourceCatalog, currentSeconds} from './utils/source-catalog';
import type {Timeline as SourceTimeline} from './features/timeline/types';
import {isEditingStage, readWorkspaceContext, workspaceContextKey} from './utils/workspace-context';
import {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowRight,
  BookOpen,
  ChevronRight,
  Command,
  Eye,
  Film,
  FolderKanban,
  FolderOpen,
  GitBranch,
  PanelLeft,
  PanelRightOpen,
  Plus,
  RefreshCw,
  Search,
  Settings,
  Sparkles,
  X,
} from 'lucide-react';
import {callCapability, hostInvoke, hosted} from './api/capability';
import type {Artifact, CatalogOption, ConstraintPayload, CreativeList, CreativeSummary, ProjectDetail, ProjectDurationAudit, ProjectList, ProjectSummary} from './types';
import type {StudioMode} from './features/timeline/types';
import {WorkspaceRail} from './features/project-tree';
import {ProjectLibrary, ProjectLinkDialog, UNFILED_ALBUM, type ProjectLibraryStatus} from './features/project-library';
import type {ProjectPreviewAction} from './features/project-library-preview';
import {WorkbenchSettings} from './features/workbench-settings';
import {PreviewPane} from './features/storyboard';
import {CodeStoryboardPane, ReviewPane} from './features/review';
import {StyleLibrary} from './features/style-library';
import {CreationLibrary} from './features/creation-library';
import type {AssetReuseContext} from './features/asset-reuse';
import {CreativeWorkspace, type CreativeSelectionSnapshot} from './features/creative';
import {isCreativeObjectRef, TIMELINE_FOCUS_EVENT, type CreativeObjectRef, type TimelineFocusDetail} from './features/cross-view-selection';
import type {ShotJobQueueItem} from './utils/video-job-reconciliation';
import {StoryboardEditor} from './features/storyboard-editor';
import {PlanPane} from './features/plan';
import {BriefPane} from './features/brief-pane';
import {BoardPane} from './features/board-pane';
import {SoundWorkspace} from './features/sound-workspace';
import {ContextInspector} from './features/context-inspector';
import type {WorkspaceSelection} from './features/context-inspector';
import {TimelineEditor, type TimelineSelectionSnapshot} from './features/timeline-editor';
import {CreativeCopilot} from './features/creative-copilot/panel';
import {resolveCopilotLayout, type CopilotContextSnapshot, type CopilotSelection} from './features/creative-copilot/model';
import {StatusBar} from './features/status-bar';
import {CreateDialog} from './features/create-dialog';
import {CommandPalette} from './features/command-palette';
import type {CommandItem} from './features/command-palette';
import {TaskCenter} from './features/task-center';
import {MediaFactsPanel} from './features/media-facts-panel';
import {mediaFactStateLabel, parseMediaFactLens, type MediaFactGraph, type MediaFactLensID} from './features/media-facts';
import {Empty, UserError} from './components/ui';
import {friendlyError, humanizeStyle} from './utils/userFacing';
import {activeProductionJob, isActiveProductionJob, isDeliveryArtifact, scopedCreativeProject, scopedDurationAudit, videoArtifacts} from './utils/project-status';
import {retryCapacity} from './utils/capability-retry';
import {ThemeToggle} from './theme';
import {useNavigationGuard} from './components/navigation-guard';

const WORKSPACE_KEY = 'himind.workbench.workspace';
const PROJECT_LOCATION_KEY = 'himind.workbench.default-project-location';
type ProjectLocation = {path: string; system_path: string; configured: boolean};

async function readProjectLocation(): Promise<ProjectLocation> {
  const location = await callCapability<ProjectLocation>('media.workbench.project.location', {});
  const previous = readFolderPreference(PROJECT_LOCATION_KEY);
  if (!previous) return location;
  const migrated = location.configured ? location : await callCapability<ProjectLocation>(
    'media.workbench.project.location.set', {workspace_root: previous},
  ).catch(() => location);
  if (migrated.configured) {
    try { localStorage.removeItem(PROJECT_LOCATION_KEY); } catch { /* The shared setting has already been saved. */ }
  }
  return migrated;
}

type WorkspaceStage = 'brief' | 'plan' | 'board' | 'cut' | 'review' | 'deliver';

const STAGE_LABELS: Record<WorkspaceStage, string> = {
  brief: '需求',
  plan: '创意',
  board: '分镜',
  cut: '剪辑',
  review: '审片',
  deliver: '导出',
};

const STAGE_ORDER: WorkspaceStage[] = ['brief', 'plan', 'board', 'cut', 'review', 'deliver'];

function readFolderPreference(key: string): string {
  try {
    return (localStorage.getItem(key) ?? '').trim();
  } catch {
    return '';
  }
}

function rememberWorkspace(root: string) {
  try {
    if (root) localStorage.setItem(WORKSPACE_KEY, root);
    else localStorage.removeItem(WORKSPACE_KEY);
  } catch {
    // 忽略存储不可用。
  }
}

function workspaceName(path: string): string {
  if (!path) return '打开项目文件夹';
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts.at(-1) || path;
}

export function App() {
  const {navigate} = useNavigationGuard();
  const [projects, setProjects] = useState<ProjectSummary[]>([]);
  const [creatives, setCreatives] = useState<CreativeSummary[]>([]);
  const [workspace, setWorkspace] = useState('');
  const [systemProjectFolder, setSystemProjectFolder] = useState('');
  const [defaultProjectFolder, setDefaultProjectFolder] = useState('');
  const [projectBrowserList, setProjectBrowserList] = useState<{root: string; list: ProjectList} | null>(null);
  const [projectBrowserRefresh, setProjectBrowserRefresh] = useState(0);
  const [projectLibraryRequest, setProjectLibraryRequest] = useState<{root: string; status: ProjectLibraryStatus; error: string}>({root: '', status: 'loading', error: ''});
  const [libraryOpen, setLibraryOpen] = useState(true);
  const [previewHandoff, setPreviewHandoff] = useState<{projectId: string; workspace: string; kind: 'review' | 'cover'; artifactId: string; seconds: number} | null>(null);
  const [settingsOpen, setSettingsOpen] = useState<'edit' | 'create-account' | null>(null);
  const [linkProject, setLinkProject] = useState<ProjectSummary | null>(null);
  const [creationAccountId, setCreationAccountId] = useState('');
  const [creationAlbumId, setCreationAlbumId] = useState('');
  const browseRoot = defaultProjectFolder;
  const libraryStatus = projectLibraryRequest.root === browseRoot ? projectLibraryRequest.status : 'loading';
  const browserList = projectBrowserList?.root === browseRoot ? projectBrowserList.list : null;
  const accountSpaces = browserList?.accounts || [];
  const creationAccount = accountSpaces.find(item => item.id === creationAccountId);
  const creationAlbum = creationAccount?.albums.find(item => item.id === creationAlbumId);
  const albumFilter = creationAlbum || creationAlbumId === UNFILED_ALBUM ? creationAlbumId : '';
  const projectRows = new Map<string, ProjectSummary>();
  for (const item of [...projects, ...(browserList?.items || [])]) {
    if (item.project_link_state !== 'missing') projectRows.set(JSON.stringify([item.workspace_root, item.id]), item);
  }
  const libraryProjects = (browserList?.items || []).filter(item =>
    (!creationAccount || item.owner_account_id === creationAccount.id) &&
    (!albumFilter || (albumFilter === UNFILED_ALBUM ? !item.album_id : item.album_id === albumFilter)));

  useEffect(() => {
    if (!browseRoot) return;
    let current = true;
    setProjectLibraryRequest({root: browseRoot, status: 'loading', error: ''});
    void retryCapacity(() => callCapability<ProjectList>('media.workbench.project.list', {workspace_root: browseRoot, include_library_details: true}), () => current)
      .then(list => {
        if (!current || !list) return;
        setProjectBrowserList({root: browseRoot, list});
        setProjectLibraryRequest({root: browseRoot, status: 'ready', error: ''});
      })
      .catch(reason => {
        if (current) setProjectLibraryRequest({root: browseRoot, status: 'error', error: reason instanceof Error ? reason.message : String(reason)});
      });
    return () => { current = false; };
  }, [browseRoot, projectBrowserRefresh]);

  async function retryProjectLibrary() {
    if (browseRoot) {setProjectBrowserRefresh(value => value + 1); return;}
    setProjectLibraryRequest({root: '', status: 'loading', error: ''});
    try {
      const location = await readProjectLocation();
      setSystemProjectFolder(location.system_path);
      setDefaultProjectFolder(location.path);
    } catch (reason) { setProjectLibraryRequest({root: '', status: 'error', error: reason instanceof Error ? reason.message : String(reason)}); }
  }
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [detail, setDetail] = useState<ProjectDetail | null>(null);
  const [timelineSummary, setTimelineSummary] = useState<{projectId: string; revision?: number; hasClips: boolean; timeline?: SourceTimeline} | null>(null);
  const [constraints, setConstraints] = useState<ConstraintPayload | null>(null);
  const [durationAudit, setDurationAudit] = useState<ProjectDurationAudit | null>(null);
  const [loading, setLoading] = useState(true);
  const [startupDataLoaded, setStartupDataLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  useEffect(() => { setNotice(null); setError(null); }, [workspace, selectedId]);
  useEffect(() => {
    const syncViewport = () => setViewportWidth(window.innerWidth);
    window.addEventListener('resize', syncViewport);
    return () => window.removeEventListener('resize', syncViewport);
  }, []);
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 7000);
    return () => window.clearTimeout(timer);
  }, [notice]);
  const [query, setQuery] = useState('');
  const [dialogOpen, setDialogOpen] = useState(false);
  const [guideOpen, setGuideOpen] = useState(false);
  const [catalog, setCatalog] = useState<{templates: CatalogOption[]; styles: CatalogOption[]}>({templates: [], styles: []});
  const [leftOpen, setLeftOpen] = useState(true);
  const [compactLayout, setCompactLayout] = useState(() => typeof window === 'undefined' ? false : window.matchMedia('(max-width: 1100px)').matches);
  const [contextInspectorOpen, setContextInspectorOpen] = useState<boolean | null>(null);
  const [previewSignal, setPreviewSignal] = useState(0);
  const [previewOpen, setPreviewOpen] = useState(false);
  const [stage, setStage] = useState<WorkspaceStage>('brief');
  const [copilotOpen, setCopilotOpen] = useState(false);
  const [copilotPrefill, setCopilotPrefill] = useState<{id: number; text: string} | null>(null);
  const copilotPrefillSequence = useRef(0);
  const [timelineSelection, setTimelineSelection] = useState<TimelineSelectionSnapshot | null>(null);
  const [viewportWidth, setViewportWidth] = useState(() => typeof window === 'undefined' ? 1440 : window.innerWidth);
  const [soundBoard, setSoundBoard] = useState('');
  const [boardCue, setBoardCue] = useState<{scope: string; id: string; legacyIndex?: number} | null>(null);
  const saveUiDiagnostics = useCallback(() => {
    // Capture after the command palette has closed so it does not obscure the target.
    window.setTimeout(() => {
      void import('./utils/ui-diagnostics').then(({collectUiDiagnostics}) => callCapability<{path: string}>('media.workbench.ui.audit.save', {workspace_root: workspace, content: JSON.stringify(collectUiDiagnostics())})).then((result) => setNotice(`界面诊断已保存：${result.path}`)).catch((reason) => setNotice(`未能保存界面诊断：${friendlyError(String(reason), '请稍后重试。')}`));
    }, 180);
  }, [workspace]);
  useEffect(() => {
    const capture = (event: KeyboardEvent) => {
      if (!event.ctrlKey || !event.altKey || !event.shiftKey || event.key.toLowerCase() !== 'd' || !workspace || event.isComposing) return;
      event.preventDefault(); event.stopPropagation();
      saveUiDiagnostics();
    };
    window.addEventListener('keydown', capture, true);
    return () => window.removeEventListener('keydown', capture, true);
  }, [workspace, saveUiDiagnostics]);
  const [selection, setSelection] = useState<WorkspaceSelection>({kind: 'project'});
  const [styleLibraryOpen, setStyleLibraryOpen] = useState(false);
  const [creationLibraryOpen, setCreationLibraryOpen] = useState(false);
  const [creativeOpen, setCreativeOpen] = useState(false);
  const beforeCreativeLeave = useRef<() => Promise<boolean>>(null);
  const copilotDrafts = useRef(new Map<string, string>());
  const [styleLibraryInitialView, setStyleLibraryInitialView] = useState<'styles' | 'media' | 'candidates'>('styles');
  const [styleLibraryContext, setStyleLibraryContext] = useState<AssetReuseContext | null>(null);
  const [creativeTargetId, setCreativeTargetId] = useState<string | null>(null);
  const [creativeSelection, setCreativeSelection] = useState<CreativeSelectionSnapshot | null>(null);
  const onCreativeSelection = useCallback((value: CreativeSelectionSnapshot | null) => {
    setCreativeSelection(value);
    if (value) setCreativeTargetId(value.id);
    if (value?.projectId) setSelectedId(value.projectId);
  }, []);
  useEffect(() => {
    if (!workspace || !selectedId || detail?.project.id !== selectedId || loading) return;
    try {
      const previous = readWorkspaceContext(workspace);
      const editStage = isEditingStage(stage) ? stage : previous.projectId === selectedId ? previous.editStage : undefined;
      localStorage.setItem(workspaceContextKey(workspace), JSON.stringify({projectId: selectedId, stage, editStage, creativeId: creativeTargetId, creativeOpen}));
    } catch { /* Context memory is optional; drafts report storage failures separately. */ }
  }, [workspace, selectedId, detail?.project.id, loading, stage, creativeTargetId, creativeOpen]);
  const [commandOpen, setCommandOpen] = useState(false);
  const [taskCenterOpen, setTaskCenterOpen] = useState(false);
  const [reviewEvidence, setReviewEvidence] = useState<string | null>(null);
  const [mediaFactsOpen, setMediaFactsOpen] = useState(false);
  const [mediaFacts, setMediaFacts] = useState<MediaFactGraph | null>(null);
  const [mediaFactsLoading, setMediaFactsLoading] = useState(false);
  const [mediaFactsError, setMediaFactsError] = useState('');
  const [mediaFactsLens, setMediaFactsLens] = useState<MediaFactLensID>(() => {
    try { return parseMediaFactLens(localStorage.getItem('himind.workbench.media-facts-lens')); } catch { return 'short_drama'; }
  });
  const [shotJobs, setShotJobs] = useState<ShotJobQueueItem[]>([]);
  const [focusedShotId, setFocusedShotId] = useState('');
  const [focusedShotRequestId, setFocusedShotRequestId] = useState(0);
  const [focusedShotAction, setFocusedShotAction] = useState<ShotJobQueueItem['action'] | ''>('');
  const [timelineFocusObject, setTimelineFocusObject] = useState<CreativeObjectRef | null>(null);
  const suppressTaskFocusRestoreRef = useRef(false);
  useEffect(() => {
    const focusTimelineObject = (event: Event) => {
      const detail = (event as CustomEvent<TimelineFocusDetail>).detail;
      const projectId = String(detail?.projectId || '').trim();
      if (!projectId || !isCreativeObjectRef(detail?.object)) return;
      void navigate(() => {
      setTimelineFocusObject(detail.object);
      if (projectId === selectedId) setStage('cut');
      else {
        pendingStageRef.current = 'cut';
        setSelectedId(projectId);
      }
      setSelection({kind: 'project'});
      setCreativeOpen(false);
      setFocusedShotId('');
      setShotJobs([]);
      });
    };
    window.addEventListener(TIMELINE_FOCUS_EVENT, focusTimelineObject);
    return () => window.removeEventListener(TIMELINE_FOCUS_EVENT, focusTimelineObject);
  }, [selectedId, navigate]);
  const leftToggleRef = useRef<HTMLButtonElement | null>(null);
  const inspectorToggleRef = useRef<HTMLButtonElement | null>(null);
  const contextInspectorRef = useRef<HTMLElement | null>(null);
  const mediaFactsButtonRef = useRef<HTMLButtonElement | null>(null);
  const leftDrawerRef = useRef<HTMLElement | null>(null);
  const closeContextInspector = useCallback(() => {
    setContextInspectorOpen(false);
    requestAnimationFrame(() => inspectorToggleRef.current?.focus());
  }, []);

  const wasNarrow = useRef(false);
  const pendingStageRef = useRef<WorkspaceStage | null>(null);
  useEffect(() => {
    const query = window.matchMedia('(max-width: 1100px)');
    const apply = () => {
      setCompactLayout(query.matches);
      if (query.matches) {
        setLeftOpen(false);
      } else if (wasNarrow.current) {
        setLeftOpen(true);
      }
      wasNarrow.current = query.matches;
    };
    apply();
    query.addEventListener('change', apply);
    return () => query.removeEventListener('change', apply);
  }, []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        if (event.isComposing || event.defaultPrevented || document.querySelector('dialog[open], [aria-modal="true"]:not(.workbench-command-dialog)')) return;
        event.preventDefault();
        setCommandOpen((current) => !current);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented || document.querySelector('[aria-modal="true"]')) return;
      if (contextInspectorOpen === true) {
        closeContextInspector();
        return;
      }
      if (compactLayout && leftOpen) {
        setLeftOpen(false);
        requestAnimationFrame(() => leftToggleRef.current?.focus());
      }
    };
    window.addEventListener('keydown', closeOnEscape);
    return () => window.removeEventListener('keydown', closeOnEscape);
  }, [closeContextInspector, contextInspectorOpen, compactLayout, leftOpen]);

  const projectListRequestRef = useRef(0);
  const loadProjects = useCallback(async (root: string, openFolder = false) => {
    const request = ++projectListRequestRef.current;
    if (!root) {
      setProjects([]);
      setSelectedId(null);
      setDetail(null);
      setLoading(false);
      return root;
    }
    setLoading(true);
    setError(null);
    try {
      const list = await retryCapacity(() => callCapability<ProjectList>('media.workbench.project.list', {workspace_root: root}));
      if (projectListRequestRef.current !== request) return root;
      const rows = list.items ?? [];
      setProjects(rows);
      const local = rows.filter(project => !project.workspace_root || project.workspace_root === list.workspace_root);
      if (openFolder) {
        const preferred = readWorkspaceContext(root).projectId;
        const target = rows.find(project => project.id === preferred) || local[0] || rows[0];
        const targetRoot = target?.workspace_root || root;
        if (targetRoot !== root) {
          setWorkspace(targetRoot);
          rememberWorkspace(targetRoot);
        }
        setSelectedId(target?.id ?? null);
        return targetRoot;
      }
      setSelectedId((current) => {
        const preferred = current || readWorkspaceContext(root).projectId;
        return preferred && local.some(project => project.id === preferred) ? preferred : local[0]?.id ?? null;
      });
    } catch (err) {
      if (projectListRequestRef.current === request) setError(err instanceof Error ? err.message : String(err));
    } finally {
      if (projectListRequestRef.current === request) setLoading(false);
    }
    return root;
  }, []);

  const loadCreatives = useCallback(async (root: string) => {
    if (!root) {
      setCreatives([]);
      return;
    }
    try {
      const list = await retryCapacity(() => callCapability<CreativeList>('media.workbench.creative.list', {workspace_root: root}));
      setCreatives(list.items ?? []);
    } catch {
      setCreatives([]);
    }
  }, []);

  const loadCatalog = useCallback(async () => {
    try {
      const data = await callCapability<{templates?: CatalogOption[]; styles?: CatalogOption[]}>('media.workbench.catalog.list', {});
      setCatalog({templates: data.templates ?? [], styles: data.styles ?? []});
    } catch {
      setCatalog({templates: [], styles: []});
    }
  }, []);

  const loadConstraints = useCallback(async () => {
    try {
      setConstraints(await callCapability<ConstraintPayload>('media.workbench.constraint.list', {}));
    } catch {
      setConstraints(null);
    }
  }, []);

  const refreshDetail = useCallback(async () => {
    if (!selectedId || !workspace) return;
    const data = await retryCapacity(() => callCapability<ProjectDetail>('media.workbench.project.get', {
      workspace_root: workspace,
      project_id: selectedId,
    }));
    setDetail(data);
  }, [selectedId, workspace]);
  useEffect(() => {
    let cancelled = false;
    setTimelineSummary(null);
    if (!selectedId || !workspace) return;
    void callCapability<{timeline?: SourceTimeline}>('media.workbench.timeline.get', {workspace_root: workspace, project_id: selectedId})
      .then((result) => { if (!cancelled) setTimelineSummary({projectId: selectedId, timeline: result.timeline, revision: result.timeline?.revision, hasClips: Boolean(result.timeline?.tracks?.some((track) => track.clips?.length))}); })
      .catch(() => { /* An unreadable timeline must not count as ready. */ });
    return () => { cancelled = true; };
  }, [selectedId, workspace, detail]);
  useEffect(() => {
    let cancelled = false;
    if (!detail?.project.id || !workspace) {
      setDurationAudit(null);
      return;
    }
    setDurationAudit(null);
    void (async () => {
      try {
        const audit = await callCapability<ProjectDurationAudit>('media.workbench.project.duration.audit', {
          workspace_root: workspace,
          project_id: detail.project.id,
        });
        if (!cancelled) setDurationAudit(audit);
      } catch {
        if (!cancelled) setDurationAudit(null);
      }
    })();
    return () => { cancelled = true; };
  }, [detail?.project.id, detail?.project.revision, workspace]);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const {path, system_path} = await readProjectLocation().catch(reason => {
        if (!cancelled) setProjectLibraryRequest({root: '', status: 'error', error: reason instanceof Error ? reason.message : String(reason)});
        return {path: '', system_path: ''};
      });
      if (cancelled) return;
      setSystemProjectFolder(system_path);
      setDefaultProjectFolder(path);
      const rememberedFolder = readFolderPreference(WORKSPACE_KEY);
      const root = rememberedFolder
        ? await callCapability<{path: string}>('media.workbench.project.location', {workspace_root: rememberedFolder})
            .then(result => result.path)
            .catch(() => path)
        : path;
      if (cancelled) return;
      const previous = readWorkspaceContext(root);
      pendingStageRef.current = (previous.stage || 'brief') as WorkspaceStage;
      if (previous.creativeOpen && previous.creativeId) { setCreativeTargetId(previous.creativeId); setCreativeOpen(true); }
      setWorkspace(root);
      rememberWorkspace(root);
      const activeRoot = await loadProjects(root, true);
      if (!cancelled) await loadCreatives(activeRoot);
    })().catch((err) => {
      if (!cancelled) {
        setError(err instanceof Error ? err.message : String(err));
        setLoading(false);
      }
    }).finally(() => { if (!cancelled) setStartupDataLoaded(true); });
    void loadConstraints();
    void loadCatalog();
    return () => { cancelled = true; };
  }, [loadProjects, loadCreatives, loadConstraints, loadCatalog]);

  // Reveal the committed project, the usable empty workspace, or its own
  // recoverable error state. Background catalogs and jobs do not gate startup.
  useEffect(() => {
    if (startupDataLoaded && !loading && (!selectedId || detail?.project.id === selectedId || error)) {
      window.HiMindView?.ready();
    }
  }, [startupDataLoaded, loading, selectedId, detail?.project.id, error]);

  useEffect(() => {
    if (!selectedId) {
      setDetail(null);
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const data = await retryCapacity(() => callCapability<ProjectDetail>('media.workbench.project.get', {
          workspace_root: workspace,
          project_id: selectedId,
        }), () => !cancelled);
        if (!cancelled) {
          setDetail(data);
          const pendingStage = pendingStageRef.current;
          pendingStageRef.current = null;
          setStage(pendingStage ?? 'brief');
          setSelection({kind: 'project'});
          setPreviewOpen(false);
        }
      } catch (err) {
        if (!cancelled) {
          pendingStageRef.current = null;
          setError(err instanceof Error ? err.message : String(err));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedId, workspace]);

  const loadMediaFacts = useCallback(async (projectId: string, root: string) => {
    if (!projectId || !root) { setMediaFacts(null); setMediaFactsError(''); return; }
    setMediaFactsLoading(true);
    setMediaFactsError('');
    try {
      setMediaFacts(await callCapability<MediaFactGraph>('media.workbench.media.facts', {workspace_root: root, project_id: projectId}));
    } catch (err) {
      setMediaFacts(null);
      setMediaFactsError(err instanceof Error ? err.message : String(err));
    } finally {
      setMediaFactsLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!selectedId || !workspace) { setMediaFacts(null); setMediaFactsError(''); return; }
    void loadMediaFacts(selectedId, workspace);
  }, [detail?.project.id, detail?.project.revision, loadMediaFacts, selectedId, workspace]);

  function chooseMediaFactLens(lens: MediaFactLensID) {
    setMediaFactsLens(lens);
    try { localStorage.setItem('himind.workbench.media-facts-lens', lens); } catch { /* 忽略存储不可用。 */ }
  }

  const hasActiveJobs = Boolean(activeProductionJob(detail?.jobs));
  useEffect(() => {
    if (!hasActiveJobs || !selectedId || !workspace) return;
    const refresh = () => {
      if (window.HiMindView?.visible !== false) void refreshDetail().catch(() => undefined);
    };
    const off = window.HiMindView?.onVisibilityChange?.(visible => { if (visible) refresh(); });
    const timer = window.setInterval(refresh, 2500);
    return () => { off?.(); window.clearInterval(timer); };
  }, [hasActiveJobs, selectedId, workspace, refreshDetail]);

  async function chooseWorkspace() {
    setNotice(null);
    try {
      const picked = await hostInvoke<{path?: string | null}>('pick_workspace_directory');
      const folder = typeof picked?.path === 'string' ? picked.path.trim() : '';
      if (!folder) return;
      const {path: root} = await callCapability<{path: string}>('media.workbench.project.location', {workspace_root: folder});
      await navigate(async () => {
      setWorkspace(root);
      rememberWorkspace(root);
      setSelectedId(null);
      const activeRoot = await loadProjects(root, true);
      await loadCreatives(activeRoot);
      setLibraryOpen(false);
      });
    } catch (err) {
      setNotice(friendlyError(err instanceof Error ? err.message : String(err), '打开项目文件夹失败，请重试。'));
    }
  }

  async function changeDefaultProjectFolder(path: string) {
    const location = await callCapability<ProjectLocation>('media.workbench.project.location.set', {workspace_root: path});
    setSystemProjectFolder(location.system_path);
    setDefaultProjectFolder(location.path);
    setCreationAccountId('');
    setCreationAlbumId('');
    setProjectBrowserRefresh(value => value + 1);
  }

  function openLibraryProject(id: string, folder?: string, action?: ProjectPreviewAction) {
    const target = folder || workspace;
    const sameProject = id === selectedId && target === workspace;
    if (sameProject && !libraryOpen) return;
    void navigate(() => {
      const previous = action?.kind === 'continue' ? readWorkspaceContext(target) : null;
      const lastEditStage = previous?.projectId === id ? previous.editStage : undefined;
      const next: WorkspaceStage = action?.kind === 'review' ? 'review' : action?.kind === 'cover' ? 'deliver' :
        action?.kind === 'continue' ? (lastEditStage && lastEditStage !== 'brief' ? lastEditStage : action.hasTimeline ? 'cut' : 'brief') : 'brief';
      setPreviewHandoff(action && action.kind !== 'continue' ? {
        projectId: id, workspace: target, kind: action.kind, artifactId: action.artifact.artifact_id, seconds: action.seconds,
      } : null);
      if (target !== workspace) {
        setWorkspace(target);
        rememberWorkspace(target);
        void loadCreatives(target);
      }
      if (!sameProject) {
        setDetail(null);
        setCreativeTargetId(null);
        setCreativeSelection(null);
        pendingStageRef.current = next;
        setSelectedId(id);
      }
      setStage(next);
      setSelection({kind: 'project'});
      setContextInspectorOpen(null);
      setLibraryOpen(false);
      if (compactLayout) setLeftOpen(false);
    });
  }

  const recipe = detail?.project.recipe;
  const isCode = detail?.project.mode === 'code';
  const activeHandoff = previewHandoff?.workspace === workspace && previewHandoff.projectId === detail?.project.id ? previewHandoff : null;
  const isStoryboard = recipe?.template_id === 'storyboard';
  const planShots = detail?.plan?.storyboard?.shots ?? [];
  const recipeStoryboard = Array.isArray((recipe?.data as any)?.storyboard) ? (recipe?.data as any).storyboard : [];
  const boardScope = JSON.stringify([workspace, detail?.project.id]);
  const soundOpen = soundBoard === boardScope;
  const selectedCueId = boardCue?.scope === boardScope ? boardCue.id : undefined;
  const selectBoardCue = (id: string, legacyIndex?: number) => setBoardCue({scope: boardScope, id, legacyIndex});
  const hasPlan = Boolean(detail?.plan);
  const hasBoard = Boolean(detail && (isCode || isStoryboard || planShots.length || recipeStoryboard.length || detail.storyboard));
  const quickCut = detail?.project.mode === 'source_cut';
  const owner = accountSpaces.find(a => a.id === detail?.project.owner_account_id);
  const visibleStages = useMemo(() => STAGE_ORDER.filter(value => {
    if (value === 'plan' && (isCode || quickCut)) return hasPlan;
    if (value === 'board' && quickCut) return hasBoard;
    return true;
  }), [isCode, quickCut, hasPlan, hasBoard]);
  const hasPreview = detail?.project.preview_status === 'ready' || (detail?.artifacts ?? []).some((item) => item.kind.startsWith('preview/'));
  const currentTimeline = detail && timelineSummary?.projectId === detail.project.id ? timelineSummary : null;
  const hasCurrentVideo = currentTimeline?.revision !== undefined && videoArtifacts(detail?.artifacts ?? [])
    .some(artifact => artifact.ready !== false && artifact.lineage?.timeline_revision === currentTimeline.revision);
  const currentDurationAudit = scopedDurationAudit(durationAudit, detail?.project.id);
  const durationConflict = currentDurationAudit?.state === 'conflict';

  const stageAvailability = useMemo(() => ({
    brief: {available: Boolean(detail), reason: '请先选择项目'},
    plan: {available: hasPlan, reason: hasBoard ? '项目尚未生成创意' : '请先在创作稿中完成创意'},
    board: {available: hasBoard, reason: '项目尚无分镜或故事板'},
    cut: {available: Boolean(detail), reason: '请先选择项目'},
    review: {available: Boolean(detail) && !durationConflict, reason: durationConflict ? currentDurationAudit?.reason : '请先选择项目'},
    deliver: {available: Boolean(detail) && !durationConflict, reason: durationConflict ? currentDurationAudit?.reason : '请先选择项目'},
  }), [detail, hasPlan, hasBoard, durationConflict, currentDurationAudit?.reason]);

  const stageDone: Record<WorkspaceStage, boolean> = {
    brief: Boolean(detail?.plan?.brief || detail?.project.source_creative_id || recipe),
    plan: hasPlan,
    board: hasBoard,
    cut: currentTimeline?.hasClips === true,
    review: hasPreview,
    deliver: hasCurrentVideo,
  };

  useEffect(() => {
    if (!durationConflict || stage !== 'review') return;
    setStage('cut');
    setSelection({kind: 'project'});
    setNotice(currentDurationAudit?.reason || '时长事实存在冲突，请先修正创作稿。');
  }, [currentDurationAudit?.reason, durationConflict, stage]);
  const activeTasks = detail?.jobs?.filter(isActiveProductionJob).length ?? 0;
  const creativeProjectDetail = scopedCreativeProject(detail, creativeTargetId, creativeSelection);
  const defaultInspectorOpen = !compactLayout && (stage === 'brief' || stage === 'plan' || (stage === 'board' && !isCode));
  const showContextInspector = Boolean(detail) && (contextInspectorOpen ?? defaultInspectorOpen);
  const compactInspector = compactLayout && showContextInspector;
  const inspectorLabel = selection.kind === 'asset' ? (isDeliveryArtifact(selection.artifact) ? '成片属性' : '素材属性') : selection.kind === 'shot' ? '镜头属性' : '项目属性';
  function openContextInspector() {
    setContextInspectorOpen(true);
    if (compactLayout) requestAnimationFrame(() => contextInspectorRef.current?.focus());
  }

  function closeLeftDrawer() {
    setLeftOpen(false);
    requestAnimationFrame(() => leftToggleRef.current?.focus());
  }

  function toggleLeftDrawer() {
    const next = !leftOpen;
    setLeftOpen(next);
    if (!compactLayout) return;
    window.setTimeout(() => {
      if (next) leftDrawerRef.current?.querySelector<HTMLElement>('button:not([disabled]), input:not([disabled]), [href]')?.focus();
      else leftToggleRef.current?.focus();
    }, 0);
  }
  const goStage = useCallback((next: WorkspaceStage, reviewVideoId?: string) => {
    if (next === stage) return;
    void navigate(() => {
      setPreviewHandoff(next === 'review' && reviewVideoId && detail
        ? {projectId: detail.project.id, workspace, kind: 'review', artifactId: reviewVideoId, seconds: 0}
        : null);
      setStage(next);
      setContextInspectorOpen(null);
      setPreviewOpen(false);
      setSelection({kind: 'project'});
    });
  }, [navigate, stage, detail, workspace]);

  function leaveTaskCenter(action: () => void) {
    setTaskCenterOpen(false);
    void navigate(async () => {
      if (creativeOpen && beforeCreativeLeave.current && !await beforeCreativeLeave.current()) return;
      setCreativeOpen(false);
      setFocusedShotId('');
      setShotJobs([]);
      setPreviewOpen(false);
      setPreviewHandoff(null);
      setContextInspectorOpen(false);
      if (compactLayout) setLeftOpen(false);
      action();
    });
  }
  const openTaskReview = () => {
    if (!detail) return;
    leaveTaskCenter(() => {
      setReviewEvidence(detail.project.id);
      setStage('review');
    });
  };
  const openDeliveryCandidate = (artifactId: string) => {
    const artifact = detail?.artifacts?.find((item) => item.artifact_id === artifactId);
    if (!artifact || artifact.ready === false) return;
    leaveTaskCenter(() => {
      setStage('deliver');
      setSelection({kind: 'asset', artifact});
    });
  };

  const selectShot = useCallback((index: number | null) => {
    if (index === null) setSelection({kind: 'project'});
    else setSelection({kind: 'shot', index});
  }, []);

  const openCreative = useCallback((creative?: CreativeSummary) => {
    void navigate(() => {
    if (creative?.project_id && creative.project_id !== selectedId) {
      setSelectedId(creative.project_id);
    }
    setCreativeTargetId(creative?.id ?? detail?.project.source_creative_id ?? null);
    setCreativeSelection(null);
    setSelection(creative ? {kind: 'creative', creative} : {kind: 'project'});
    setCreativeOpen(true);
    setCommandOpen(false);
    });
  }, [detail?.project.source_creative_id, selectedId, navigate]);

  const newProject = useCallback(() => {
    if (libraryStatus !== 'ready') {
      setNotice(libraryStatus === 'loading' ? '正在读取项目库，请稍后再试。' : '项目库读取失败，请返回项目库重试。');
      return;
    }
    void navigate(() => setDialogOpen(true));
  }, [navigate, libraryStatus]);
  const openShotFromTask = (shotId: string, action?: ShotJobQueueItem['action']) => {
    void navigate(() => {
      suppressTaskFocusRestoreRef.current = true;
      setTaskCenterOpen(false);
      setFocusedShotId(shotId);
      setFocusedShotAction(action || 'open');
      // Reopening the same shot is a new navigation request.
      setFocusedShotRequestId((request) => request + 1);
      setCreativeTargetId(creativeSelection?.id ?? creativeTargetId ?? detail?.project.source_creative_id ?? null);
      setCreativeOpen(true);
    });
  };

  const openCopilot = useCallback((prompt?: string) => {
    const value = prompt?.trim() || '';
    if (value) {
      copilotPrefillSequence.current += 1;
      setCopilotPrefill({id: copilotPrefillSequence.current, text: value});
    } else {
      setCopilotPrefill(null);
    }
    setCopilotOpen(true);
  }, []);
  const handleCopilotPrefill = useCallback((id: number) => {
    setCopilotPrefill((current) => current?.id === id ? null : current);
  }, []);

  const openPreview = useCallback(() => {
    setPreviewOpen(true);
  }, []);

  const closeCommand = useCallback(() => setCommandOpen(false), []);
  const closeTaskCenter = useCallback(() => setTaskCenterOpen(false), []);
  const openTaskCenter = useCallback(() => {
    suppressTaskFocusRestoreRef.current = false;
    setTaskCenterOpen(true);
  }, []);

  const commands = useMemo<CommandItem[]>(() => {
    const stageCommands = visibleStages.map((value): CommandItem => ({
      id: `stage-${value}`,
      label: `前往${STAGE_LABELS[value]}阶段`,
      keywords: `${value} ${STAGE_LABELS[value]}`,
      disabled: !stageAvailability[value].available || creativeOpen,
      reason: creativeOpen ? '请先返回项目' : !stageAvailability[value].available ? stageAvailability[value].reason : undefined,
      run: () => goStage(value),
    }));
    return [
      ...stageCommands,
      {id: 'preview', label: '预览当前项目', keywords: '播放 预览 preview', disabled: !detail, reason: !detail ? '请先选择项目' : undefined, run: openPreview},
      {id: 'creative', label: '打开创作稿', keywords: '创作稿 需求 脚本 分镜', disabled: !workspace, reason: !workspace ? '请先绑定工作区' : undefined, run: () => openCreative()},
      {id: 'style', label: '打开资产库', keywords: '资产 样式 style asset', disabled: !workspace, reason: !workspace ? '请先绑定工作区' : undefined, run: () => setStyleLibraryOpen(true)},
      {id: 'creation-library', label: '打开创作库', keywords: '项目模板 项目风格 镜头模板 时间线风格', disabled: creativeOpen, reason: creativeOpen ? '请在创作稿中选择风格或镜头模板' : undefined, run: () => setCreationLibraryOpen(true)},
      {id: 'settings', label: '打开创作台设置', keywords: '账号 专辑 项目库位置 默认交付规格', disabled: creativeOpen, reason: creativeOpen ? '请先返回项目' : undefined, run: () => setSettingsOpen('edit')},
      {id: 'new', label: '新建项目', keywords: 'create project', shortcut: 'N', run: newProject},
      {id: 'tasks', label: '打开任务中心', keywords: 'job render qa task', disabled: !detail, reason: !detail ? '请先选择项目' : undefined, run: openTaskCenter},
      {id: 'panels', label: leftOpen ? '收起项目与素材' : '打开项目与素材', keywords: '项目 切换 创作稿 素材 成片 panel left rail', run: () => setLeftOpen((value) => !value)},
      {id: 'ui-diagnostics', label: '保存界面诊断', keywords: '支持 布局 几何 diagnostics', shortcut: 'Ctrl+Alt+Shift+D', disabled: !workspace, run: saveUiDiagnostics},
    ];
  }, [creativeOpen, detail, goStage, leftOpen, openCreative, openPreview, stageAvailability, visibleStages, workspace, newProject, saveUiDiagnostics]);

  const copilotContext = useMemo<CopilotContextSnapshot | null>(() => {
    const sourceSummary = detail?.project.source_creative_id
      ? creatives.find((item) => item.id === detail.project.source_creative_id)
      : null;
    const sourceCreative = detail?.project.source_creative_id
      ? {
        id: detail.project.source_creative_id,
        title: sourceSummary?.title || detail.project.name,
        revision: sourceSummary?.revision || detail.project.source_creative_revision || detail.project.revision,
        project_id: detail.project.id,
      }
      : null;
    const targetedCreative = creatives.find((item) => item.id === creativeTargetId) ?? null;
    const creative = creativeOpen
      ? creativeSelection
      : sourceCreative ?? (detail ? null : targetedCreative ?? creativeSelection);
    if (!creative) return null;
    let copilotSelection: CopilotSelection = {kind: 'none'};
    if (!creativeOpen && stage === 'cut' && timelineSelection) {
      copilotSelection = {kind: 'timeline_clip', id: timelineSelection.id, label: timelineSelection.label, revision: timelineSelection.revision};
    } else if (!creativeOpen && selection.kind === 'shot' && detail) {
      const recipeShots = Array.isArray((detail.project.recipe?.data as any)?.storyboard) ? (detail.project.recipe?.data as any).storyboard : [];
      const shots = (detail.plan?.storyboard?.shots ?? recipeShots) as any[];
      const shot = shots[selection.index];
      const id = typeof shot?.id === 'string' ? shot.id : '';
      if (id) {
        const label = String(shot?.title || shot?.visual || shot?.shot || `镜头 ${selection.index + 1}`);
        copilotSelection = {kind: 'shot', id, label: `镜头 ${selection.index + 1} · ${label}`, revision: creative.revision};
      }
    } else if (!creativeOpen && selection.kind === 'asset') {
      copilotSelection = {kind: 'artifact', id: selection.artifact.artifact_id, label: selection.artifact.title || selection.artifact.kind, revision: selection.artifact.sha256};
    }
    const linkedProject = detail && (detail.project.source_creative_id === creative.id || detail.project.id === ('project_id' in creative ? creative.project_id : 'projectId' in creative ? creative.projectId : undefined))
      ? {id: detail.project.id, revision: detail.project.revision, name: detail.project.name}
      : undefined;
    const linkedTimeline = linkedProject && timelineSummary?.projectId === linkedProject.id && timelineSummary.revision !== undefined
      ? {revision: timelineSummary.revision, hasClips: timelineSummary.hasClips}
      : undefined;
    return {
      schema: 'himind.media-workbench.copilot-context.v1',
      creative: {id: creative.id, revision: creative.revision, title: creative.title},
      project: linkedProject,
      timeline: linkedTimeline,
      stage,
      selection: copilotSelection,
    };
  }, [creativeOpen, creativeSelection, creativeTargetId, creatives, detail, selection, stage, timelineSelection, timelineSummary]);
  const copilotScope = JSON.stringify([workspace, copilotContext?.creative.id ?? null]);

  const copilotLayout = resolveCopilotLayout({viewportWidth, stage, userOpen: copilotOpen, hasAttention: false});
  const openCopilotCreative = useCallback(() => {
    setCopilotOpen(false);
    if (creativeOpen) {
      requestAnimationFrame(() => document.querySelector<HTMLElement>('.creative-create-form, #creative-start-new, #creative-panel')?.focus());
      return;
    }
    const creative = creatives.find((item) => item.id === detail?.project.source_creative_id);
    openCreative(creative);
  }, [creativeOpen, creatives, detail?.project.source_creative_id, openCreative]);

  if (creativeOpen) {
    return (
      <div className="grid h-full min-h-0 min-w-0" style={{gridTemplateColumns: 'minmax(0, 1fr)', gridTemplateRows: '1fr 30px', paddingRight: copilotLayout.reserveWidth, boxSizing: 'border-box'}}>
        <main className="creative-host-main min-h-0 min-w-0 overflow-hidden">
          <CreativeWorkspace
            beforeLeaveRef={beforeCreativeLeave}
            focusShotId={focusedShotId}
            focusShotAction={focusedShotAction || undefined}
            focusShotRequestId={focusedShotRequestId}
            workspace={workspace}
            onShotJobsChange={setShotJobs}
            embedded
            initialCreativeId={creativeTargetId ?? undefined}
            onSelectedCreativeChange={onCreativeSelection}
            onOpenCommand={() => setCommandOpen(true)}
            onOpenTasks={openTaskCenter}
            activeTaskCount={(creativeProjectDetail?.jobs?.filter(isActiveProductionJob).length ?? 0) + shotJobs.filter((item) => item.category === 'running').length}
            onOpenAssetLibrary={(context) => { setStyleLibraryContext(context); setStyleLibraryInitialView('media'); setStyleLibraryOpen(true); }}
            onOpenCopilot={openCopilot}
            onClose={() => { setCreativeOpen(false); setFocusedShotId(''); setFocusedShotAction(''); setShotJobs([]); setSelection({kind: 'project'}); }}
            onMaterialized={async (projectId) => {
              await Promise.all([loadProjects(workspace), loadCreatives(workspace)]);
              setSelectedId(projectId);
              setCreativeOpen(false);
              setFocusedShotId('');
              setShotJobs([]);
              setStage('brief');
              setNotice('创作稿已生成视频项目');
            }}
            onOpenTimeline={(projectId, focus) => {
              setTimelineFocusObject(focus ?? null);
              if (projectId === selectedId) setStage('cut');
              else {
                pendingStageRef.current = 'cut';
                setSelectedId(projectId);
              }
              setSelection({kind: 'project'});
              setCreativeOpen(false);
              setFocusedShotId('');
              setShotJobs([]);
            }}
          />
        </main>
        <StatusBar detail={creativeProjectDetail} hosted={hosted} timelineRevision={creativeProjectDetail?.project.id === currentTimeline?.projectId ? currentTimeline?.revision : undefined} contextLabel={!creativeProjectDetail ? '创作稿' : undefined} />
        <CommandPalette open={commandOpen} commands={commands} onClose={closeCommand} />
        {styleLibraryOpen ? (
          <StyleLibrary
            workspace={workspace}
            initialView={styleLibraryInitialView}
            context={styleLibraryContext}
            onClose={() => { setStyleLibraryOpen(false); setStyleLibraryInitialView('styles'); setStyleLibraryContext(null); }}
            onReturnToContext={styleLibraryContext?.shotId ? () => { const shotId = styleLibraryContext.shotId; setStyleLibraryOpen(false); setStyleLibraryInitialView('styles'); setStyleLibraryContext(null); setFocusedShotId(shotId); setFocusedShotAction('open'); setFocusedShotRequestId((request) => request + 1); } : undefined}
            onCreated={async (id) => {
              await Promise.all([loadProjects(workspace), loadCreatives(workspace)]);
              setSelectedId(id);
              setStage('brief');
            }}
          />
        ) : null}

        <TaskCenter workspace={workspace} open={taskCenterOpen} detail={creativeProjectDetail} shotJobs={shotJobs} onOpenShot={openShotFromTask} onClose={closeTaskCenter} restoreFocusOnClose={!suppressTaskFocusRestoreRef.current} onGoReview={openTaskReview} onGoDeliver={openDeliveryCandidate} />
        <CreativeCopilot workspace={workspace} key={copilotScope} drafts={copilotDrafts.current} open={copilotOpen} onOpenChange={setCopilotOpen} context={copilotContext} stage={stage} prefill={copilotPrefill} onPrefillHandled={handleCopilotPrefill} topOffset={48} showLauncher={Boolean(copilotContext)} onOpenCreative={openCopilotCreative} onDomainChanged={async () => { await loadCreatives(workspace); if (selectedId) await refreshDetail(); }} />
      </div>
    );
  }

  return (
    <div className="workbench-shell grid h-full min-h-0 min-w-0" data-stage={libraryOpen ? 'library' : stage} style={{gridTemplateColumns: 'minmax(0, 1fr)', gridTemplateRows: libraryOpen ? '48px minmax(0, 1fr) 28px' : '96px minmax(0, 1fr) 28px', paddingRight: copilotLayout.reserveWidth, boxSizing: 'border-box'}}>
      <h1 className="sr-only">自媒体创作台</h1>
      <div className="workbench-topbar">
      <GlobalHeader
        workspace={workspace}
        project={detail?.project ?? null}
        sourceCreativeRevision={creatives.find((item) => item.id === detail?.project.source_creative_id)?.revision}
        activeTasks={activeTasks}
        onChooseWorkspace={() => void chooseWorkspace()}
        libraryOpen={libraryOpen}
        onOpenLibrary={() => void navigate(() => {
          if (!libraryOpen) setProjectBrowserRefresh(value => value + 1);
          setLibraryOpen(true);
          setLeftOpen(false);
        })}
        onOpenSettings={() => setSettingsOpen('edit')}
        onOpenCreationLibrary={() => setCreationLibraryOpen(true)}
        leftOpen={leftOpen}
        leftToggleRef={leftToggleRef}
        onToggleLeft={toggleLeftDrawer}
        onOpenCommand={() => setCommandOpen(true)}
        onOpenTasks={openTaskCenter}
        onNewProject={newProject}
        onRefresh={() => { void refreshDetail(); void loadProjects(workspace); void loadCreatives(workspace); setProjectBrowserRefresh(value => value + 1); }}
        onOpenCreative={() => openCreative()}
        copilotOpen={copilotOpen}
        onToggleCopilot={() => copilotOpen ? setCopilotOpen(false) : openCopilot()}
        copilotEnabled={Boolean(workspace)}
      />
          {!libraryOpen ? <div className="workbench-stagebar" role="navigation" aria-label="创作流程">
            <span className="workbench-stagebar-label">创作流程</span>
            {detail ? <button type="button" className="workbench-stagebar-compact-facts btn btn-ghost h-7 shrink-0 px-2" data-testid="media-facts-compact-open" aria-label="打开统一媒体事实" title="打开统一媒体事实" onClick={() => { setMediaFactsOpen(true); if (selectedId && workspace) void loadMediaFacts(selectedId, workspace); }}><GitBranch size={11} />{mediaFacts ? <span className="text-[9px]" style={{color: mediaFacts.state === 'blocked' ? 'var(--err)' : mediaFacts.state === 'attention' ? 'var(--warn)' : 'var(--ok)'}}>{mediaFactStateLabel(mediaFacts)}</span> : null}</button> : null}
            {visibleStages.map((value, index) => {
              const availability = stageAvailability[value];
              return (
                <button
                  key={value}
                  type="button"
                  className="workbench-stage"
                  aria-current={stage === value ? 'step' : undefined}
                  data-active={stage === value}
                  data-done={stageDone[value]}
                  disabled={!availability.available}
                  title={!availability.available ? availability.reason : `第 ${index + 1} 阶段：${STAGE_LABELS[value]}`}
                  onClick={() => goStage(value)}
                >
                  <span>{index + 1}</span>{STAGE_LABELS[value]}
                </button>
              );
            })}
            <div className="ml-auto flex items-center gap-2 pl-3">
              {detail ? <button ref={mediaFactsButtonRef} type="button" className="btn btn-ghost h-7 shrink-0 px-2" data-testid="media-facts-open" data-state={mediaFacts?.state || 'idle'} title="查看短剧、剪辑、代码动画共享的项目事实" onClick={() => { setMediaFactsOpen(true); if (selectedId && workspace) void loadMediaFacts(selectedId, workspace); }}><GitBranch size={11} /><span className="media-facts-trigger-label">媒体事实</span>{mediaFacts ? <span className="text-[9px]" style={{color: mediaFacts.state === 'blocked' ? 'var(--err)' : mediaFacts.state === 'attention' ? 'var(--warn)' : 'var(--ok)'}}>{mediaFactStateLabel(mediaFacts)}</span> : null}</button> : null}
              {stage === 'cut' ? <button type="button" className="btn btn-ghost" onClick={openPreview}><Eye size={11} />预览</button> : null}
              {detail ? <button ref={inspectorToggleRef} type="button" className="icon-btn" aria-label={(showContextInspector ? '关闭' : '查看') + inspectorLabel} title={(showContextInspector ? '关闭' : '查看') + inspectorLabel}
                aria-expanded={showContextInspector} aria-controls="workbench-context-inspector" onClick={showContextInspector ? closeContextInspector : openContextInspector}><PanelRightOpen size={14} /></button> : null}
            </div>
          </div> : null}
      </div>

      <ProjectLibrary active={libraryOpen} root={browseRoot} accounts={accountSpaces} accountId={creationAccount?.id || ''} albumId={albumFilter} projects={libraryProjects}
        status={libraryStatus} error={projectLibraryRequest.error} onRetry={() => void retryProjectLibrary()}
        onAccount={id => {setCreationAccountId(id); setCreationAlbumId('');}} onAlbum={setCreationAlbumId}
        onOpen={(item, action) => openLibraryProject(item.id, item.workspace_root, action)} onNew={newProject}
        onCreateAccount={() => setSettingsOpen('create-account')} onManage={() => setSettingsOpen('edit')} onLink={setLinkProject}
        onRemoved={(item, kind) => {
          const other = (project: ProjectSummary) => project.workspace_root !== item.workspace_root || project.id !== item.id;
          setProjectBrowserList(current => current?.root === browseRoot ? {...current, list: {...current.list, items: current.list.items.filter(other)}} : current);
          if (kind !== 'link') {
            setProjects(current => current.filter(other));
            if (workspace === item.workspace_root && (kind === 'folder' || selectedId === item.id)) {
              ++projectListRequestRef.current;
              setLoading(false);
              setSelectedId(null);
              setDetail(null);
              setPreviewHandoff(null);
              if (kind === 'folder') {
                setProjects([]);
                setWorkspace(browseRoot);
                rememberWorkspace(browseRoot);
              }
            }
          }
          setProjectBrowserRefresh(value => value + 1);
        }} />
      {!libraryOpen ?
      <div className="workbench-main-grid grid min-h-0 min-w-0" style={{gridTemplateColumns: `${leftOpen ? 248 : 0}px minmax(0, 1fr) ${showContextInspector && !compactLayout ? 304 : 0}px`}}>
        {compactLayout && leftOpen ? <button type="button" className="workbench-rail-backdrop" aria-label="关闭项目与素材" onClick={closeLeftDrawer} /> : null}
        <aside ref={leftDrawerRef} id="workbench-left-rail" data-open={leftOpen} data-compact={compactLayout} aria-label="项目与素材" tabIndex={compactLayout ? -1 : undefined} className="min-h-0 overflow-hidden" style={{borderRight: leftOpen ? '1px solid var(--line)' : 'none', background: 'var(--ink-900)'}}>
          {leftOpen ? (
            <WorkspaceRail
              projects={[...projectRows.values()]}
              creatives={creatives}
              artifacts={[...sourceCatalog(detail?.artifacts ?? [], currentTimeline?.timeline, workspace), ...videoArtifacts(detail?.artifacts ?? [])]}
              selectedId={selectedId}
              selectedWorkspace={workspace}
              selectedCreativeId={selection.kind === 'creative' ? selection.creative.id : null}
              selectedArtifactId={selection.kind === 'asset' ? selection.artifact.artifact_id : null}
              query={query}
              onQuery={setQuery}
              loading={loading}
              onSelectProject={openLibraryProject}
              onOpenCreative={openCreative}
              onSelectArtifact={(artifact: Artifact) => {
                void navigate(() => {
                setSelection({kind: 'asset', artifact});
                openContextInspector();
                if (compactLayout) setLeftOpen(false);
                if (isDeliveryArtifact(artifact)) { setStage('deliver'); setContextInspectorOpen(false); }
                else if (artifact.kind.startsWith('preview/')) setStage('review');
                });
              }}
              onOpenStyleLibrary={() => setStyleLibraryOpen(true)}
              onNewProject={newProject}
            />
          ) : null}
        </aside>

        <main className="grid min-h-0 min-w-0" style={{gridTemplateRows: durationConflict ? 'auto minmax(0, 1fr)' : 'minmax(0, 1fr)'}}>


          {durationConflict ? (
            <div className="duration-audit-banner" role="alert" data-duration-audit="conflict">
              <AlertTriangle size={13} />
              <span className="min-w-0 flex-1">{currentDurationAudit?.reason}</span>
              <button type="button" className="btn btn-ghost shrink-0" onClick={() => detail?.project.source_creative_id ? openCreative() : openContextInspector()}>
                {detail?.project.source_creative_id ? '打开创作稿' : '查看项目属性'}
              </button>
            </div>
          ) : null}
          <div className="min-h-0 min-w-0 overflow-hidden">
            {error ? (
              <div className="flex h-full items-center justify-center px-6">
                <UserError error={error} context="读取项目" onRetry={() => void loadProjects(workspace)} retryLabel="重新加载" />
              </div>
            ) : !detail ? (
              workspace ? <Empty title="未选择项目" hint="从左侧选择项目，或从创作稿开始" /> : (
                <div className="flex h-full flex-col items-center justify-center gap-2">
                  <div className="text-[12.5px]" style={{color: 'var(--fg-muted)'}}>尚未打开项目文件夹</div>
                  <button type="button" className="btn btn-primary mt-1" onClick={() => void chooseWorkspace()}><FolderOpen size={12} />打开项目文件夹</button>
                </div>
              )
            ) : stage === 'brief' ? (
              <BriefPane account={owner} actualSeconds={currentSeconds(currentTimeline?.timeline)} timelineRevision={currentTimeline?.revision}
                onEdit={() => goStage('cut')} key={detail.project.id} workspace={workspace} onBriefSaved={project => {
                setDetail(current => current?.project.id === project.id ? {...current, project, brief: {...current.brief, goal: project.creative_brief}} : current);
                void loadProjects(workspace);
              }} latestSourceRevision={creatives.find((item) => item.id === detail.project.source_creative_id)?.revision} detail={detail} onNext={() => goStage('plan')} onOpenCreative={() => openCreative()} onOpenCopilot={openCopilot} />
            ) : stage === 'plan' ? (
              <PlanPane plan={detail.plan} selectedShotIndex={selection.kind === 'shot' ? selection.index : null} onSelectShot={selectShot} onContinue={() => hasBoard ? goStage('board') : openCreative()} />
            ) : stage === 'board' ? (
              <div className="flex h-full min-h-0 flex-col">
                <div className="sound-board-tabs" role="group" aria-label="分镜工作区">
                  <button type="button" className="btn" aria-pressed={!soundOpen} onClick={() => { if (soundOpen) void navigate(() => setSoundBoard('')); }}>画面</button>
                  <button type="button" className="btn" aria-pressed={soundOpen} onClick={() => { if (!soundOpen) void navigate(() => setSoundBoard(boardScope)); }}>声音</button>
                  {isCode && !soundOpen && <button type="button" className="btn btn-primary ml-auto" onClick={() => goStage('cut')}>进入剪辑<ArrowRight size={11} /></button>}
                </div>
                <div className="board-content min-h-0 flex-1 overflow-hidden">
              {soundOpen ? <SoundWorkspace key={boardScope} workspace={workspace} detail={detail}
                shots={recipeStoryboard.length ? recipeStoryboard : planShots} selectedCueId={selectedCueId} onCueChange={selectBoardCue} onCut={() => goStage('cut')} /> :
              isCode ? (
                <CodeStoryboardPane key={boardScope} storyboard={detail.storyboard} selectedCueId={selectedCueId}
                  legacyIndex={boardCue?.scope === boardScope ? boardCue.legacyIndex : undefined} onCueChange={selectBoardCue} />
              ) : isStoryboard ? (
                <StoryboardEditor
                  key={boardScope}
                  initialSelected={selection.kind === 'shot' ? selection.index : 0}
                  detail={detail}
                  workspace={workspace}
                  shots={catalog.templates.filter((template) => template.storyboard_shot)}
                  onSelectionChange={selectShot}
                  onSaved={async () => { await refreshDetail(); await loadProjects(workspace); }}
                  onPreview={openPreview}
                />
              ) : <BoardPane shots={planShots} selectedIndex={selection.kind === 'shot' ? selection.index : null} onSelect={selectShot} onContinue={() => goStage('cut')} />}
                </div>
              </div>
            ) : stage === 'review' ? (
              <ReviewPane
                project={detail.project}
                workspace={workspace}
                artifacts={detail.artifacts ?? []}
                feedback={detail.feedback ?? []}
                generateSignal={previewSignal}
                initialCandidate={activeHandoff?.kind === 'review' ? activeHandoff : undefined}
                showEvidence={reviewEvidence === detail.project.id}
                onEvidenceOpened={() => setReviewEvidence(null)}
                onExport={() => goStage('deliver')}
                onRefresh={async () => { await refreshDetail(); await loadProjects(workspace); }}
              />
            ) : (
              <TimelineEditor
                key={JSON.stringify([workspace, detail.project.id])}
                workspace={workspace}
                projectId={detail.project.id}
                projectName={detail.project.name}
                profile={profileFor(owner)} namingPattern={owner?.naming_pattern || owner?.editing_profile?.defaults.naming_pattern} defaultDeliveryPreset={detail.project.default_delivery_preset}
                deliveryCandidateId={activeHandoff?.kind === 'cover' && stage === 'deliver' ? activeHandoff.artifactId : selection.kind === 'asset' && isDeliveryArtifact(selection.artifact) ? selection.artifact.artifact_id : ''}
                initialDeliverySection={activeHandoff?.kind === 'cover' && stage === 'deliver' ? 'cover' : 'settings'}
                artifacts={detail.artifacts ?? []}
                durationConflictReason={durationConflict ? currentDurationAudit?.reason : ''}
                onSaved={async () => {await refreshDetail(); setProjectBrowserRefresh(value => value + 1);}}
                onReview={(videoId) => goStage('review', videoId)}
                active
                focusObject={timelineFocusObject}
                onFocusConsumed={() => setTimelineFocusObject(null)}
                onSelectionChange={setTimelineSelection}
                initialMode={(stage === 'deliver' ? 'deliver' : 'pro') as StudioMode}
                onModeChange={(mode) => {
                  if (mode === 'deliver') goStage('deliver');
                  else if (stage === 'deliver') goStage('cut');
                }}
              />
            )}
          </div>
        </main>

        {compactInspector ? <button type="button" className="workbench-inspector-backdrop" tabIndex={-1} aria-label={'关闭' + inspectorLabel} onClick={closeContextInspector} /> : null}
        <aside ref={contextInspectorRef} id="workbench-context-inspector" data-open={showContextInspector} data-compact={compactInspector} tabIndex={compactInspector ? -1 : undefined} aria-label={inspectorLabel} className="workbench-inspector min-h-0 overflow-hidden" style={{borderLeft: showContextInspector ? '1px solid var(--line)' : 'none', background: 'var(--ink-900)'}}>
          {showContextInspector ? (
            <ContextInspector
              detail={detail}
              constraints={constraints}
              workspace={workspace}
              selection={selection}
              onRefresh={refreshDetail}
              currentCreative={detail?.project.source_creative_id ? creatives.find((item) => item.id === detail.project.source_creative_id) ?? null : null}
              onOpenCreative={() => openCreative(creatives.find((item) => item.id === detail?.project.source_creative_id))}
              onOpenCopilot={openCopilot}
              compact={compactInspector}
              onClose={closeContextInspector}
            />
          ) : null}
        </aside>
      </div> : null}

      <StatusBar detail={libraryOpen ? null : detail} hosted={hosted} timelineRevision={libraryOpen ? undefined : currentTimeline?.revision} contextLabel={libraryOpen ? '项目库' : undefined} />

      {settingsOpen ? <WorkbenchSettings root={browseRoot} systemRoot={systemProjectFolder} accounts={accountSpaces}
        initialAccount={creationAccountId} initialAlbum={creationAlbum?.id || ''} createAccount={settingsOpen === 'create-account'}
        onSaved={accounts => {
          setProjectBrowserList(current => current?.root === browseRoot ? {...current, list: {...current.list, accounts}} : current);
          setProjectBrowserRefresh(value => value + 1);
        }} onRootChange={changeDefaultProjectFolder} onClose={() => setSettingsOpen(null)} /> : null}
      {linkProject ? <ProjectLinkDialog project={linkProject} root={browseRoot} accounts={accountSpaces}
        onClose={() => setLinkProject(null)} onSaved={() => {
          setLinkProject(null);
          setProjectBrowserRefresh(value => value + 1);
          setNotice('工程入口已保存');
        }} /> : null}

      <MediaFactsPanel
        open={mediaFactsOpen}
        graph={mediaFacts}
        loading={mediaFactsLoading}
        error={mediaFactsError}
        activeLens={mediaFactsLens}
        onLensChange={chooseMediaFactLens}
        onRefresh={() => selectedId && workspace ? void loadMediaFacts(selectedId, workspace) : undefined}
        onOpenLens={(lens) => {
          setMediaFactsOpen(false);
          if (lens === 'short_drama') openCreative();
          else if (lens === 'source_cut') goStage('cut');
          else goStage('board');
        }}
        onClose={() => { setMediaFactsOpen(false); requestAnimationFrame(() => mediaFactsButtonRef.current?.focus()); }}
      />

      {styleLibraryOpen ? (
        <StyleLibrary
          workspace={workspace}
          initialView={styleLibraryInitialView}
          context={styleLibraryContext}
          onClose={() => { setStyleLibraryOpen(false); setStyleLibraryInitialView('styles'); setStyleLibraryContext(null); }}
          onReturnToContext={styleLibraryContext?.shotId ? () => { setStyleLibraryOpen(false); setStyleLibraryInitialView('styles'); setFocusedShotId(styleLibraryContext.shotId); setFocusedShotAction('open'); setFocusedShotRequestId((request) => request + 1); setStyleLibraryContext(null); } : undefined}
          onCreated={async (id) => {
            await Promise.all([loadProjects(workspace), loadCreatives(workspace)]);
            await navigate(() => {
            setSelectedId(id);
            setStage('brief');
            });
          }}
        />
      ) : null}

      {creationLibraryOpen ? <CreationLibrary workspace={workspace || defaultProjectFolder} onClose={() => setCreationLibraryOpen(false)} onSaved={(created) => {
        const folder = workspace || defaultProjectFolder;
        setWorkspace(folder);
        rememberWorkspace(folder);
        setCreativeTargetId(created.id);
        setCreativeOpen(true);
        void loadCreatives(folder);
      }} /> : null}

      <CreateDialog
        open={dialogOpen}
        libraryRoot={defaultProjectFolder}
        accounts={accountSpaces}
        initialAccount={creationAccount?.id || ''}
        initialAlbum={creationAlbum?.id || ''}
        templates={catalog.templates}
        styles={catalog.styles}
        onClose={() => setDialogOpen(false)}
        onCreativeCreated={(id, folder) => {
          if (folder !== workspace) setSelectedId(null);
          setWorkspace(folder);
          rememberWorkspace(folder);
          setCreativeTargetId(id);
          setCreativeOpen(true);
          void loadProjects(folder);
          void loadCreatives(folder);
        }}
        onCreated={(id, folder, initialStage) => {
          setWorkspace(folder);
          setLibraryOpen(false);
          rememberWorkspace(folder);
          pendingStageRef.current = initialStage || 'brief';
          setSelectedId(id);
          void loadProjects(folder);
          void loadCreatives(folder);
          setProjectBrowserRefresh(value => value + 1);
        }}
      />

      {previewOpen && detail ? (
        <div className="fixed inset-0 z-40 flex items-center justify-center p-4" style={{background: 'rgba(0,0,0,.58)'}} onClick={() => setPreviewOpen(false)}>
          <div className="flex h-[min(86vh,880px)] w-[min(1180px,94vw)] flex-col overflow-hidden rounded-xl border" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-modal="true" aria-label="项目预览">
            <div className="flex items-center gap-2 border-b px-3 py-2" style={{borderColor: 'var(--line)'}}>
              <Eye size={13} style={{color: 'var(--accent)'}} />
              <strong className="text-[12px]">项目预览</strong>
              <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>{detail.project.name}</span>
              <button type="button" className="icon-btn ml-auto" onClick={() => setPreviewOpen(false)} aria-label="关闭预览"><X size={14} /></button>
            </div>
            <div className="min-h-0 flex-1">
              {isCode ? (
                <ReviewPane project={detail.project} workspace={workspace} artifacts={detail.artifacts ?? []} feedback={detail.feedback ?? []} generateSignal={previewSignal} onRefresh={refreshDetail} />
              ) : recipe ? (
                <PreviewPane recipe={recipe} workspace={workspace} projectId={detail.project.id} generateSignal={previewSignal} />
              ) : <Empty title="当前项目没有可预览内容" />}
            </div>
          </div>
        </div>
      ) : null}

      {guideOpen ? (
        <div className="fixed inset-0 z-30 flex items-center justify-center" style={{background: 'rgba(0,0,0,.45)'}} onClick={() => setGuideOpen(false)}>
          <div className="w-[540px] rounded-xl border p-5" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-modal="true" aria-labelledby="quick-guide-title">
            <div className="flex items-center gap-2"><BookOpen size={16} style={{color: 'var(--accent)'}} /><strong id="quick-guide-title" className="text-[15px]">六阶段创作路径</strong><button type="button" className="icon-btn ml-auto" onClick={() => setGuideOpen(false)} aria-label="关闭快速引导">×</button></div>
            <div className="mt-4 grid gap-2 sm:grid-cols-2">
              {STAGE_ORDER.map((value, index) => <div key={value} className="rounded-lg border p-3" style={{borderColor: 'var(--line)'}}><div className="text-[12px] font-medium">{index + 1}. {STAGE_LABELS[value]}</div><div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>{stageDescription(value)}</div></div>)}
            </div>
            <div className="mt-4 flex gap-2"><button type="button" className="btn btn-primary" onClick={() => { setGuideOpen(false); setCommandOpen(true); }}><Command size={11} />打开命令面板</button><button type="button" className="btn" onClick={() => setGuideOpen(false)}>关闭</button></div>
          </div>
        </div>
      ) : null}

      <CommandPalette open={commandOpen} commands={commands} onClose={closeCommand} />
      <TaskCenter workspace={workspace} open={taskCenterOpen} detail={detail} shotJobs={creativeOpen ? shotJobs : []} onOpenShot={openShotFromTask} onClose={closeTaskCenter} restoreFocusOnClose={!suppressTaskFocusRestoreRef.current} onGoReview={openTaskReview} onGoDeliver={openDeliveryCandidate} />
      <CreativeCopilot workspace={workspace} key={copilotScope} drafts={copilotDrafts.current} open={copilotOpen} onOpenChange={setCopilotOpen} context={copilotContext} stage={stage} prefill={copilotPrefill} onPrefillHandled={handleCopilotPrefill} topOffset={96} onOpenCreative={openCopilotCreative} onDomainChanged={async () => { await loadCreatives(workspace); if (selectedId) await refreshDetail(); }} />

      {notice ? (
        <div className="workspace-notice" role="status"><span>{notice}</span><button type="button" className="icon-btn" aria-label="关闭提示" onClick={() => setNotice(null)}>×</button></div>
      ) : null}
    </div>
  );
}

import {ContinuityHub} from './features/continuity-hub';
function GlobalHeader({
  workspace,
  project,
  sourceCreativeRevision,
  activeTasks,
  leftOpen,
  leftToggleRef,
  onChooseWorkspace,
  libraryOpen,
  onOpenLibrary,
  onOpenCreationLibrary,
  onOpenSettings,
  onToggleLeft,
  onOpenCommand,
  onOpenTasks,
  onNewProject,
  onRefresh,
  onOpenCreative,
  copilotOpen,
  onToggleCopilot,
  copilotEnabled,
}: {
  workspace: string;
  project: ProjectSummary | null;
  sourceCreativeRevision?: number;
  activeTasks: number;
  leftOpen: boolean;
  leftToggleRef: { current: HTMLButtonElement | null };
  onChooseWorkspace: () => void;
  libraryOpen: boolean;
  onOpenLibrary: () => void;
  onOpenCreationLibrary: () => void;
  onOpenSettings: () => void;
  onToggleLeft: () => void;
  onOpenCommand: () => void;
  onOpenTasks: () => void;
  onNewProject: () => void;
  onRefresh: () => void;
  onOpenCreative: () => void;
  copilotOpen: boolean;
  onToggleCopilot: () => void;
  copilotEnabled: boolean;
}) {
  return (
    <header className="workbench-global-header flex items-center gap-3 px-3" aria-label="项目工具栏">
      <button type="button" className="btn btn-ghost" aria-label="项目库" aria-current={libraryOpen ? 'page' : undefined} title="项目库" onClick={onOpenLibrary}><FolderKanban size={15} /><span className="hidden sm:inline">项目库</span></button>
      <button type="button" className="btn btn-ghost" aria-label="创作库" title="创作库" onClick={onOpenCreationLibrary}><BookOpen size={14} /><span className="creation-library-label">创作库</span></button>
      <button className="btn btn-ghost workbench-workspace-button" type="button" onClick={onChooseWorkspace} aria-label={workspace ? `打开项目文件夹 · 当前为${workspaceName(workspace)}` : '打开项目文件夹'} title={workspace ? `当前项目文件夹 · ${workspace}` : '打开已有项目所在的文件夹'}>
        <FolderOpen size={14} /><span>项目文件夹</span><span className="workbench-workspace-name">{workspace ? workspaceName(workspace) : ''}</span>
      </button>
      {!libraryOpen ? <button ref={leftToggleRef} type="button" className="btn btn-ghost workbench-projects-button" data-active={leftOpen} aria-label={leftOpen ? '收起项目与素材' : '打开项目与素材'} aria-expanded={leftOpen} aria-controls="workbench-left-rail" onClick={onToggleLeft} title="切换项目、创作稿，查看当前项目的素材与成片"><PanelLeft size={14} /><span>项目与素材</span></button> : null}
      {!libraryOpen ? <nav className="workspace-breadcrumb" aria-label="当前位置">
        <span className="workbench-context-label">项目</span>
        <strong className="breadcrumb-project" title={project ? `${project.name} · 项目第 ${project.revision} 版` : '在项目与素材中选择项目'}>{project?.name || '未选择项目'}</strong>
      </nav> : null}
      {!libraryOpen && project?.source_creative_id ? (
        <div className="header-creative-source" role="group" aria-label="来源创作稿" data-testid="project-source-navigation">
          <span className="header-source-applied" data-testid="project-applied-creative-version"><GitBranch size={12} />{project.source_creative_revision ? `已应用第 ${project.source_creative_revision} 版` : '应用版本未记录'}</span>
          <button type="button" className="btn btn-ghost" title="打开当前创作稿；打开后不会自动应用到项目" onClick={onOpenCreative}>打开创作稿{sourceCreativeRevision ? ` · 第 ${sourceCreativeRevision} 版` : ''}</button>
        </div>
      ) : null}
      <div className="workbench-header-actions ml-auto flex items-center gap-1.5">
        {!libraryOpen && <ContinuityHub key={workspace + ':' + project?.id} project={project} workspace={workspace} refresh={onRefresh} />}
        <button type="button" className="btn btn-ghost" data-active={copilotOpen} aria-pressed={copilotOpen} aria-label={copilotOpen ? '关闭创作副驾' : '打开创作副驾'} title={copilotEnabled ? '同一创作稿贯穿需求、创意、分镜、剪辑、审片和导出' : '先打开项目文件夹'} disabled={!copilotEnabled} onClick={onToggleCopilot}><Sparkles size={12} /><span className="hidden md:inline">副驾</span></button>
        <button type="button" className="btn btn-ghost header-action-secondary" onClick={onRefresh} title="刷新"><RefreshCw size={12} /><span className="hidden xl:inline">刷新</span></button>
        <button type="button" className="btn btn-ghost header-action-search" onClick={onOpenCommand} title="搜索与操作 Ctrl+K"><Search size={12} /><span>搜索命令</span></button>
        <button type="button" className="btn btn-ghost" onClick={onOpenTasks} title="任务中心"><Activity size={12} /><span className="hidden lg:inline">任务</span>{activeTasks ? <span className="badge badge-warn">{activeTasks}</span> : null}</button>
        {!libraryOpen ? <button type="button" className="btn" aria-label="新建项目" title="新建项目" onClick={onNewProject}><Plus size={12} /><span className="hidden md:inline">新建项目</span></button> : null}
        <button type="button" className="btn btn-ghost" aria-label="创作台设置" title="创作台设置" onClick={onOpenSettings}><Settings size={15} /><span className="hidden lg:inline">创作台设置</span></button>
        <ThemeToggle />
      </div>
    </header>
  );
}

function stageDescription(stage: WorkspaceStage): string {
  if (stage === 'brief') return '目标、受众、平台与约束';
  if (stage === 'plan') return '创意方向、脚本与镜头安排';
  if (stage === 'board') return '按顺序审阅镜头与画面意图';
  if (stage === 'cut') return '素材、轨道与时间线精修';
  if (stage === 'review') return '审片画面、检查结果与修改意见';
  return '导出设置、检查与成片';
}
