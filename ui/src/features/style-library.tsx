import {useEffect, useMemo, useRef, useState, type ReactNode} from 'react';
import {AlertTriangle, ArrowUpFromLine, CheckCircle2, CheckSquare, Clock3, Copy, Download, FileCheck2, Film, Image as ImageIcon, LayoutGrid, Loader2, Plus, RefreshCw, Search, ShieldCheck, Star, Trash2, X} from 'lucide-react';
import {callCapability} from '../api/capability';
import {assetPackCategory, assetPackMediaResources, assetPackMediaSummary, assetPackPrimaryMedia, assetPackReuseReference} from './asset-library';
import {assetReuseContextLabel, assetReuseReadiness, type AssetReuseContext} from './asset-reuse';
import {assetPackReferenceKey, findAssetPack, toAssetPackContract} from './candidate-promotion';
import {ReusableAssetPayloadPanel} from './reusable-asset-payload-panel';
import {assetPackContract, type ReusableAssetRecord} from './reusable-asset-payload';
import type {AssetMarket, AssetMarketEntry, AssetPack} from '../types';
import {UserError} from '../components/ui';
import {retryCapacity} from '../utils/capability-retry';

const FAVORITES_KEY = 'himind.workbench.style.favorites';
const RECENT_KEY = 'himind.workbench.style.recent';

const MEDIA_FILTERS = [
  {id: 'all', label: '全部', tags: []},
  {id: 'favorites', label: '收藏', tags: []},
  {id: 'recent', label: '最近', tags: []},
  {id: 'video', label: '视频', tags: ['video', 'media', 'project-artifact']},
  {id: 'audio', label: '音频', tags: ['audio']},
  {id: 'image', label: '图片', tags: ['image', 'preview']},
];

const STYLE_FILTERS = [
  {id: 'all', label: '全部', tags: []},
  {id: 'favorites', label: '收藏', tags: []},
  {id: 'recent', label: '最近', tags: []},
  {id: 'data', label: '数据', tags: ['data', 'chart', 'dashboard', 'kinetic']},
  {id: 'map', label: '地图路线', tags: ['map', 'route', 'transit']},
  {id: 'brand', label: '品牌编辑', tags: ['brand', 'editorial', 'minimal', 'identity', 'palette']},
  {id: 'illustration', label: '插画手绘', tags: ['painted', 'paper', 'whiteboard', 'isometric', 'collage', 'hand-drawn']},
  {id: 'retro', label: '复古', tags: ['retro', 'vhs', 'arcade', 'comic', 'pixel']},
  {id: '3d', label: '3D', tags: ['3d', 'threejs']},
  {id: 'science', label: '科学', tags: ['astronomy', 'science', 'space']},
  {id: 'tech', label: '技术', tags: ['blueprint', 'technical', 'diagram', 'engineering']},
  {id: 'type', label: '字体歌词', tags: ['typography', 'lyric', 'karaoke', 'kinetic']},
];

function styleKey(pack: AssetPack): string {
  return `${pack.id}@${pack.version}`;
}

function readStoredList(key: string): string[] {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as string[]) : [];
  } catch {
    return [];
  }
}

function sourceLabel(source?: string): string {
  if (source === 'workspace') return '工作区';
  if (source === 'repository') return '仓库';
  if (source === 'installed') return '已安装';
  return source || '未知来源';
}

function imageMime(path: string): string {
  const lower = path.toLowerCase();
  if (lower.endsWith('.png')) return 'image/png';
  if (lower.endsWith('.webp')) return 'image/webp';
  return 'image/jpeg';
}

type Candidate = {
  candidate_id: string;
  project_id: string;
  candidate_type: string;
  base_template_id?: string;
  base_template_version?: string;
  base_style_id?: string;
  base_style_version?: string;
  changes?: Record<string, unknown>;
  evidence?: unknown[];
  source_manifest_refs?: string[];
  status?: string;
  promotion_state?: string;
  promoted_asset_path?: string;
  created_at?: string;
};

type SourceReview = {
  ref: string;
  state?: string;
  state_label?: string;
  provider?: string;
  author?: string;
  license?: string;
  rights_status?: string;
  permissions?: Record<string, string>;
  commercial_use?: boolean | null;
  validation_issue_count?: number;
  manifest?: {
    source?: {provider?: string; author?: string};
    rights?: {license?: string; status?: string; permissions?: Record<string, string>; commercial_use?: boolean | null};
  };
};

type PromotionForm = {
  version: string;
  license: string;
  rightsBasis: 'creator_owned' | 'source_manifests';
  rightsConfirmed: boolean;
  crossProjectReuse: boolean;
  publicOutput: boolean;
  assetRedistribution: boolean;
  qaConfirmed: boolean;
  assetPack: Pick<AssetPack, 'id' | 'version'> | null;
};

function candidateTypeLabel(value?: string): string {
  if (value === 'style_pack') return '风格包';
  if (value === 'template_variant') return '模板变体';
  if (value === 'quality_rule') return '质量规则';
  return value || '候选资产';
}

function candidateStatusLabel(candidate: Candidate): string {
  if (candidate.status === 'promoted' || candidate.promotion_state === 'promoted') return '已入库';
  if (candidate.status === 'blocked') return '已阻断';
  return '待审阅';
}

function permissionLabel(value?: string): string {
  if (value === 'allowed') return '允许';
  if (value === 'denied') return '禁止';
  return '待确认';
}

function formatReviewValue(value: unknown): string {
  if (value === undefined || value === null) return '暂无记录';
  try { return JSON.stringify(value, null, 2); } catch { return String(value); }
}

function blockerMessage(result: {blockers?: Array<{message?: string; code?: string}>}): string {
  const blockers = result.blockers ?? [];
  if (!blockers.length) return '候选尚未满足入库条件';
  return blockers.map((item) => item.message || item.code || '入库条件未满足').join('；');
}

export function StyleLibrary({
  initialView = 'styles',
  workspace,
  context = null,
  onClose,
  onCreated,
  onReturnToContext,
}: {
  initialView?: 'styles' | 'media' | 'candidates';
  workspace: string;
  context?: AssetReuseContext | null;
  onClose: () => void;
  onCreated: (projectId: string) => void | Promise<void>;
  onReturnToContext?: () => void;
}) {
  const [packs, setPacks] = useState<AssetPack[]>([]);
  const [assetPacksLoading, setAssetPacksLoading] = useState(true);
  const [assetPacksError, setAssetPacksError] = useState<string | null>(null);
  const [previews, setPreviews] = useState<Record<string, string>>({});
  const [market, setMarket] = useState<Record<string, AssetMarketEntry>>({});
  const [selected, setSelected] = useState<AssetPack | null>(null);
  const [name, setName] = useState('');
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [favorites, setFavorites] = useState<string[]>(() => readStoredList(FAVORITES_KEY));
  const [recent, setRecent] = useState<string[]>(() => readStoredList(RECENT_KEY));
  const [libraryView, setLibraryView] = useState<'styles' | 'covers' | 'media' | 'candidates'>(initialView);
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [candidateLoading, setCandidateLoading] = useState(false);
  const [candidateError, setCandidateError] = useState<string | null>(null);
  const [selectedCandidate, setSelectedCandidate] = useState<Candidate | null>(null);
  const [candidateNotice, setCandidateNotice] = useState<string | null>(null);
  const [promotionBusy, setPromotionBusy] = useState(false);
  const dialogRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  async function loadAssetPacks(): Promise<AssetPack[]> {
    setAssetPacksLoading(true);
    setAssetPacksError(null);
    try {
      const result = await retryCapacity(
        () => callCapability<{items?: AssetPack[]}>('media.workbench.asset.list', {workspace_root: workspace}),
        undefined,
        {attempts: 6, baseDelayMs: 160},
      );
      const items = result.items ?? [];
      setPacks(items);
      setSelected((current) => {
        const match = items.find((pack) => pack.id === current?.id && pack.version === current?.version);
        if (match) return match;
        if (libraryView === 'media') return items.find((pack) => assetPackCategory(pack) === 'media') ?? null;
        if (libraryView === 'covers') return items.find((pack) => assetPackCategory(pack) === 'cover') ?? null;
        if (libraryView === 'styles') return items.find((pack) => assetPackCategory(pack) === 'style') ?? null;
        return current;
      });
      return items;
    } catch (err) {
      setAssetPacksError(err instanceof Error ? err.message : String(err));
      throw err;
    } finally {
      setAssetPacksLoading(false);
    }
  }

  async function load() {
    setLoading(true);
    setError(null);
    try {
      const items = await loadAssetPacks();
      try {
        const marketResult = await callCapability<AssetMarket>('media.workbench.asset.market.list', {workspace_root: workspace});
        setMarket(Object.fromEntries((marketResult.assets ?? []).map((entry) => [entry.id, entry])));
      } catch {
        setMarket({});
      }
      const entries: Array<readonly [string, string] | null> = [];
      const previewItems = [...items].sort((left, right) => Number(assetPackCategory(right) === 'cover') - Number(assetPackCategory(left) === 'cover'));
      for (let offset = 0; offset < previewItems.length; offset += 2) {
        const batch = await Promise.all(previewItems.slice(offset, offset + 2).map(async (pack) => {
        const preview = pack.resources?.find((resource) => resource.id === 'preview_loop' || resource.role === 'preview_loop')
          ?? pack.resources?.find((resource) => resource.type === 'image' && (resource.role === 'preview' || resource.id === 'preview'));
        if (!preview) return null;
        try {
          const read = await retryCapacity(() => callCapability<{base64?: string}>('media.workbench.asset.read', {
            workspace_root: workspace,
            pack_id: pack.id,
            version: pack.version,
            resource_id: preview.id,
          }));
          return read.base64 ? [styleKey(pack), `data:${preview.mime || imageMime(preview.path)};base64,${read.base64}`] as const : null;
        } catch {
          return null;
        }
        }));
        entries.push(...batch);
        setPreviews(Object.fromEntries(entries.filter(Boolean) as Array<readonly [string, string]>));
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }

  async function loadCandidates() {
    setCandidateLoading(true);
    setCandidateError(null);
    try {
      const result = await retryCapacity(
        () => callCapability<{items?: Candidate[]}>('media.workbench.candidate.list', {workspace_root: workspace}),
        undefined,
        {attempts: 6, baseDelayMs: 160},
      );
      const items = result.items ?? [];
      setCandidates(items);
      setSelectedCandidate((current) => items.find((item) => item.candidate_id === current?.candidate_id) ?? items[0] ?? null);
    } catch (err) {
      setCandidateError(err instanceof Error ? err.message : String(err));
    } finally {
      setCandidateLoading(false);
    }
  }

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [workspace]);

  useEffect(() => {
    try { localStorage.setItem(FAVORITES_KEY, JSON.stringify(favorites)); } catch {}
  }, [favorites]);

  useEffect(() => {
    try { localStorage.setItem(RECENT_KEY, JSON.stringify(recent)); } catch {}
  }, [recent]);

  async function installPack() {
    if (!selected) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const output = `dist/asset-packages/${selected.id}-${selected.version}-${Date.now()}.hmpack`;
      const packaged = await callCapability<{package_path?: string}>('media.workbench.asset.pack', {
        workspace_root: workspace,
        pack_id: selected.id,
        version: selected.version,
        output,
      });
      if (!packaged.package_path) throw new Error('打包没有返回 .hmpack 路径');
      await callCapability('media.workbench.asset.install', {package_path: packaged.package_path});
      await load();
      setNotice('已安装到本机资产库');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function uninstallPack() {
    if (!selected) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await callCapability('media.workbench.asset.uninstall', {pack_id: selected.id, version: selected.version});
      await load();
      setNotice('已从本机移除');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function installFromMarket() {
    if (!selected || !selectedMarket) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await callCapability('media.workbench.asset.market.install', {
        workspace_root: workspace,
        pack_id: selected.id,
        version: selectedMarket.version,
      });
      await load();
      setNotice('已从市场安装');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  async function copyAssetReference(pack: AssetPack) {
    const value = assetPackReuseReference(pack);
    const legacyCopy = () => {
      const area = document.createElement('textarea');
      area.value = value;
      area.style.position = 'fixed';
      area.style.opacity = '0';
      document.body.appendChild(area);
      area.select();
      const copied = document.execCommand('copy');
      area.remove();
      return copied;
    };
    setError(null);
    try {
      try {
        await navigator.clipboard?.writeText(value);
      } catch {
        if (!legacyCopy()) throw new Error('clipboard unavailable');
      }
      setNotice(`已复制资产引用 ${value}`);
    } catch {
      setError(`无法自动复制，请手动记录资产引用：${value}`);
    }
  }

  async function createProject() {
    if (!selected || assetPackCategory(selected) !== 'style') return;
    setBusy(true);
    setError(null);
    try {
      const result = await callCapability<{project?: {id?: string}}>('media.workbench.stylepack.scaffold', {
        workspace_root: workspace,
        pack_id: selected.id,
        version: selected.version,
        naming_policy_version: '1',
        name: name.trim() || `${selected.name} 项目`,
      });
      const projectId = result.project?.id;
      if (!projectId) throw new Error('创作台没有返回项目 ID');
      markRecent(selectedKey);
      await onCreated(projectId);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  const stylePacks = useMemo(() => packs.filter((pack) => assetPackCategory(pack) === 'style'), [packs]);
  const coverPacks = useMemo(() => packs.filter((pack) => assetPackCategory(pack) === 'cover'), [packs]);
  const mediaPacks = useMemo(() => packs.filter((pack) => assetPackCategory(pack) === 'media'), [packs]);
  const selectedCategory = selected ? assetPackCategory(selected) : null;
  const selectedMarket = selected && selectedCategory === 'style' ? market[selected.id] : undefined;
  const selectedKey = selected ? styleKey(selected) : '';
  const selectedFavorite = favorites.includes(selectedKey);
  const selectedMediaResources = selected && selectedCategory === 'media' ? assetPackMediaResources(selected) : [];
  const selectedPrimaryMedia = selected && selectedCategory === 'media' ? assetPackPrimaryMedia(selected) : undefined;
  const selectedReuse = selected && selectedCategory === 'media' ? assetReuseReadiness(selected, selectedMediaResources) : null;
  const visiblePacks = libraryView === 'media' ? mediaPacks : libraryView === 'covers' ? coverPacks : stylePacks;
  const activeFilters = libraryView === 'media' ? MEDIA_FILTERS : libraryView === 'covers' ? STYLE_FILTERS.slice(0, 3) : STYLE_FILTERS;
  const filteredPacks = useMemo(() => {
    const normalized = query.trim().toLowerCase();
    const filterTags = activeFilters.find((item) => item.id === filter)?.tags ?? [];
    return visiblePacks.filter((pack) => {
      const key = styleKey(pack);
      if (filter === 'favorites' && !favorites.includes(key)) return false;
      if (filter === 'recent' && !recent.includes(key)) return false;
      if (filter !== 'all' && filter !== 'favorites' && filter !== 'recent') {
        const tags = (pack.tags ?? []).map((tag) => tag.toLowerCase());
        if (!filterTags.some((tag) => tags.includes(tag))) return false;
      }
      if (!normalized) return true;
      return [pack.name, pack.description ?? '', pack.id, ...(pack.tags ?? [])].join(' ').toLowerCase().includes(normalized);
    });
  }, [activeFilters, visiblePacks, query, filter, favorites, recent]);

  function markRecent(key: string) {
    setRecent((current) => [key, ...current.filter((item) => item !== key)].slice(0, 8));
  }

  function toggleFavorite(key: string) {
    setFavorites((current) => current.includes(key) ? current.filter((item) => item !== key) : [key, ...current]);
  }

  function changeLibraryView(view: 'styles' | 'covers' | 'media' | 'candidates') {
    setLibraryView(view);
    setFilter('all');
    setQuery('');
    setNotice(null);
    if (view === 'candidates') {
      setCandidateNotice(null);
      void loadCandidates();
      return;
    }
    const nextPacks = view === 'media' ? mediaPacks : view === 'covers' ? coverPacks : stylePacks;
    setSelected(nextPacks[0] ?? null);
    setName(view === 'styles' && nextPacks[0] ? `${nextPacks[0].name} 项目` : '');
  }

  async function promoteCandidate(candidate: Candidate, form: PromotionForm): Promise<{state?: string; candidate?: Candidate; blockers?: Array<{message?: string; code?: string}>}> {
    setPromotionBusy(true);
    setCandidateError(null);
    setCandidateNotice(null);
    try {
      const semanticVersion = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/;
      if (!semanticVersion.test(form.version.trim())) {
        const message = '资产版本请使用语义版本号，例如 1.0.0';
        setCandidateError(message);
        return {state: 'blocked', blockers: [{message}]};
      }
      let selectedAssetPack = form.assetPack;
      if (selectedAssetPack) {
        let currentPacks: AssetPack[];
        try {
          currentPacks = await loadAssetPacks();
        } catch {
          const message = '资源包列表读取失败，无法确认所选版本仍可用。请重试读取后再入库。';
          setCandidateError(message);
          return {state: 'error', blockers: [{message}]};
        }
        selectedAssetPack = findAssetPack(assetPackReferenceKey(selectedAssetPack), currentPacks);
        if (!selectedAssetPack) {
          const message = '所选资源包已不在当前资源库中，候选尚未入库。请刷新资源包并重新选择。';
          setCandidateError(message);
          return {state: 'blocked', blockers: [{message}]};
        }
      }
      const contract = toAssetPackContract(selectedAssetPack);
      const result = await callCapability<{state?: string; candidate?: Candidate; blockers?: Array<{message?: string; code?: string}>}>('media.workbench.candidate.promote', {
        workspace_root: workspace,
        candidate_id: candidate.candidate_id,
        version: form.version.trim(),
        value: {
          license: form.license.trim(),
          rights_basis: form.rightsBasis,
          rights_confirmed: form.rightsConfirmed,
          permissions: {
            project_draft_use: 'allowed',
            cross_project_reuse: form.crossProjectReuse ? 'allowed' : 'denied',
            public_output: form.publicOutput ? 'allowed' : 'denied',
            asset_redistribution: form.assetRedistribution ? 'allowed' : 'denied',
          },
          qa: {passed: true, review_kind: 'manual', checks: ['evidence_review'], reviewed_in: '资产库候选审阅', reviewed_at: new Date().toISOString()},
          approved_by: 'user',
          ...(contract ? {contract} : {}),
        },
      });
      if (result.state === 'blocked') {
        setCandidateError(blockerMessage(result));
        return result;
      }
      if (!['promoted', 'already_promoted'].includes(result.state ?? '') || result.candidate?.status !== 'promoted') {
        const message = '资产入库未完成，候选状态尚未更新。请刷新后重试。';
        setCandidateError(message);
        return {...result, state: 'error', blockers: [{message}]};
      }
      setCandidateNotice(`已将 ${candidateTypeLabel(candidate.candidate_type)} 纳入资产库`);
      await loadCandidates();
      return result;
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setCandidateError(message);
      return {state: 'error', blockers: [{message}]};
    } finally {
      setPromotionBusy(false);
    }
  }


  useEffect(() => {
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const dialog = dialogRef.current;
    const focusable = () => Array.from(dialog?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])') ?? []).filter((item) => !item.hasAttribute('hidden'));
    focusable()[0]?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onCloseRef.current();
      if (event.key !== 'Tab') return;
      const items = focusable();
      if (!items.length) {
        event.preventDefault();
        return;
      }
      const first = items[0];
      const last = items[items.length - 1];
      if (event.shiftKey && (document.activeElement === first || !dialog?.contains(document.activeElement))) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && (document.activeElement === last || !dialog?.contains(document.activeElement))) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('keydown', onKeyDown);
      if (previousFocus?.isConnected) previousFocus.focus();
    };
  }, []);
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-3 md:p-6" style={{background: 'rgba(0,0,0,0.62)', backdropFilter: 'blur(4px)'}} onClick={onClose}>
      <div ref={dialogRef} className="style-library-dialog flex max-h-full w-full max-w-[1080px] flex-col overflow-hidden rounded-lg md:rounded-xl" style={{background: 'var(--ink-900)', border: '1px solid var(--line)', boxShadow: '0 24px 90px rgba(0,0,0,0.55)'}} role="dialog" aria-modal="true" aria-labelledby="style-library-title" onClick={(event) => event.stopPropagation()}>
        <header className="style-library-dialog-header flex items-center gap-3 border-b px-4 py-3" style={{borderColor: 'var(--line)'}}>
          {context ? <div className="style-library-context" role="status" aria-label="资产库来源镜头">
            <span className="style-library-context-label">正在为</span>
            <strong title={assetReuseContextLabel(context)}>{assetReuseContextLabel(context)}</strong>
            <span className="style-library-context-note">选择可复用素材</span>
            {onReturnToContext ? <button type="button" onClick={onReturnToContext}>编辑镜头</button> : null}
          </div> : null}
          <span className="style-library-dialog-mark flex h-7 w-7 items-center justify-center rounded-md" style={{background: 'var(--accent-soft)'}}>
            <LayoutGrid size={14} />
          </span>
          <div className="style-library-heading min-w-0 flex-1">
            <h2 id="style-library-title" className="text-[13px] font-semibold">资产库</h2>
            <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>{libraryView === 'covers' ? `${coverPacks.length} 个封面品牌包 · 在封面制作中选择样式` : libraryView === 'styles' ? `${stylePacks.length} 个风格 · 搜索、分类、收藏与最近使用` : libraryView === 'media' ? `${mediaPacks.length} 个媒体资产 · 成片、音频与图片可跨项目复用` : `${candidates.length} 个候选 · 审核后按版本入库`}</div>
          </div>
          <div className="style-library-view-switch flex items-center gap-1 rounded-md p-0.5" style={{background: 'var(--ink-850)', border: '1px solid var(--line)'}} role="group" aria-label="资产视图">
            <button type="button" className="flex min-h-6 items-center gap-1 rounded px-2 py-1 text-[10px]" aria-pressed={libraryView === 'styles'} onClick={() => changeLibraryView('styles')} style={{background: libraryView === 'styles' ? 'var(--accent-soft)' : 'transparent', color: libraryView === 'styles' ? 'var(--fg)' : 'var(--fg-dim)'}}>
              <LayoutGrid size={11} />风格
            </button>
            <button type="button" className="flex min-h-6 items-center gap-1 rounded px-2 py-1 text-[10px]" aria-pressed={libraryView === 'covers'} onClick={() => changeLibraryView('covers')} style={{background: libraryView === 'covers' ? 'var(--accent-soft)' : 'transparent', color: libraryView === 'covers' ? 'var(--fg)' : 'var(--fg-dim)'}}>封面{coverPacks.length ? ` ${coverPacks.length}` : ''}</button>
            <button type="button" className="flex min-h-6 items-center gap-1 rounded px-2 py-1 text-[10px]" aria-pressed={libraryView === 'media'} onClick={() => changeLibraryView('media')} style={{background: libraryView === 'media' ? 'var(--accent-soft)' : 'transparent', color: libraryView === 'media' ? 'var(--fg)' : 'var(--fg-dim)'}}>
              <Film size={11} />媒体{mediaPacks.length ? ` ${mediaPacks.length}` : ''}
            </button>
            <button type="button" className="flex min-h-6 items-center gap-1 rounded px-2 py-1 text-[10px]" aria-pressed={libraryView === 'candidates'} onClick={() => changeLibraryView('candidates')} style={{background: libraryView === 'candidates' ? 'var(--accent-soft)' : 'transparent', color: libraryView === 'candidates' ? 'var(--fg)' : 'var(--fg-dim)'}}>
              <CheckSquare size={11} />候选{candidates.length ? ` ${candidates.length}` : ''}
            </button>
          </div>
          <button type="button" className="style-library-refresh icon-btn" onClick={() => {
            if (libraryView === 'candidates') void Promise.allSettled([loadCandidates(), loadAssetPacks()]);
            else void load();
          }} title={libraryView === 'candidates' ? '刷新候选和资源包' : '刷新资产库'} aria-label={libraryView === 'candidates' ? '刷新候选和资源包' : '刷新资产库'}>
            <RefreshCw size={13} />
          </button>
          <button type="button" className="style-library-close icon-btn" onClick={onClose} title="关闭" aria-label="关闭资产库">
            <X size={14} />
          </button>
        </header>

        {libraryView === 'candidates' ? (
          <CandidateReview
            workspace={workspace}
            assetPacks={packs}
            assetPacksLoading={assetPacksLoading}
            assetPacksError={assetPacksError}
            onRetryAssetPacks={() => void loadAssetPacks().catch(() => {})}
            candidates={candidates}
            selected={selectedCandidate}
            loading={candidateLoading}
            error={candidateError}
            notice={candidateNotice}
            busy={promotionBusy}
            onSelect={setSelectedCandidate}
            onRetry={() => void loadCandidates()}
            onPromote={promoteCandidate}
          />
        ) : <div className="flex min-h-0 flex-1 flex-col overflow-auto md:grid md:grid-cols-[minmax(0,1fr)_300px] md:overflow-hidden">
          <div className="shrink-0 p-4 md:min-h-0 md:shrink md:overflow-auto">
            <div className="mb-3 flex flex-col gap-2">
              <div className="relative">
                <Search size={12} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2" style={{color: 'var(--fg-dim)'}} />
                <input
                  className="field w-full pl-8"
                  placeholder={libraryView === 'covers' ? "搜索封面品牌、标签或用途" : libraryView === 'media' ? "搜索成片、音频、图片或标签" : "搜索风格、标签或用途"}
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                />
              </div>
              <div className="flex flex-wrap gap-1">
                {activeFilters.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className="rounded-full px-2.5 py-1 text-[10px] transition"
                    onClick={() => setFilter(item.id)}
                    style={{
                      background: filter === item.id ? 'var(--accent-soft)' : 'var(--ink-850)',
                      border: '1px solid var(--line)',
                      color: filter === item.id ? 'var(--fg)' : 'var(--fg-dim)',
                    }}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
              <div className="flex items-center justify-between text-[10px]" style={{color: 'var(--fg-dim)'}}>
                <span>{filteredPacks.length} / {visiblePacks.length} 个{libraryView === 'covers' ? '封面品牌包' : libraryView === 'media' ? '媒体资产' : '风格'}</span>
                {filter !== 'all' || query ? (
                  <button type="button" onClick={() => { setFilter('all'); setQuery(''); }} style={{color: 'var(--fg-muted)'}}>清除筛选</button>
                ) : null}
              </div>
            </div>
            {loading ? (
              <div className="flex h-56 items-center justify-center gap-2 text-[12px]" style={{color: 'var(--fg-dim)'}}>
                <Loader2 size={14} className="animate-spin" />正在读取资产库…
              </div>
            ) : visiblePacks.length === 0 ? (
              <div className="flex h-56 flex-col items-center justify-center gap-2 text-center">
                {libraryView === 'media' ? <Film size={30} style={{color: 'var(--fg-dim)'}} /> : <LayoutGrid size={30} style={{color: 'var(--fg-dim)'}} />}
                <div className="text-[12.5px]" style={{color: 'var(--fg-muted)'}}>{libraryView === 'media' ? '还没有可复用的媒体资产' : libraryView === 'covers' ? '还没有可用的封面品牌包' : '还没有可用的视频风格'}</div>
                <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>{libraryView === 'covers' ? '添加封面品牌包后刷新' : libraryView === 'media' ? '在成片属性中将通过的视频沉淀为资产包' : '添加风格包后刷新'}</div>
              </div>
            ) : filteredPacks.length === 0 ? (
              <div className="flex h-56 flex-col items-center justify-center gap-2 text-center">
                <Search size={28} style={{color: 'var(--fg-dim)'}} />
                <div className="text-[12.5px]" style={{color: 'var(--fg-muted)'}}>没有匹配的{libraryView === 'covers' ? '封面品牌包' : libraryView === 'media' ? '媒体资产' : '风格'}</div>
                <button type="button" className="btn mt-1" onClick={() => { setFilter('all'); setQuery(''); }}>清除筛选</button>
              </div>
            ) : (
              <div className="grid gap-3" style={{gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))'}}>
                {filteredPacks.map((pack) => {
                  const packCategory = assetPackCategory(pack);
                  const marketInfo = packCategory === 'style' ? market[pack.id] : undefined;
                  const hasLoop = (pack.resources ?? []).some((resource) => resource.id === 'preview_loop' || resource.role === 'preview_loop');
                  return (
                  <button
                    key={styleKey(pack)}
                    type="button"
                    className="overflow-hidden rounded-lg text-left transition"
                    onClick={() => {
                      setSelected(pack);
                      setName(packCategory === 'style' ? `${pack.name} 项目` : '');
                      markRecent(styleKey(pack));
                    }}
                    style={{
                      background: 'var(--ink-850)',
                      border: selected?.id === pack.id && selected?.version === pack.version ? '1px solid var(--accent-line)' : '1px solid var(--line)',
                      boxShadow: selected?.id === pack.id && selected?.version === pack.version ? '0 0 0 2px var(--accent-soft)' : undefined,
                    }}
                  >
                    <div className="relative flex h-[140px] items-center justify-center overflow-hidden" style={{background: 'var(--ink-950)'}}>
                      {hasLoop ? <span className="absolute left-2 top-2 rounded bg-black/60 px-1.5 py-0.5 text-[9px] text-white">动态预览</span> : null}
                      {previews[styleKey(pack)] ? (
                        <img src={previews[styleKey(pack)]} alt={pack.name} className="max-h-full max-w-full object-contain" />
                      ) : (
                        <ImageIcon size={26} style={{color: 'var(--fg-dim)'}} />
                      )}
                    </div>
                    <div className="p-3">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-[12.5px] font-medium">{pack.name}</span>
                        <span className="ml-auto font-mono text-[9.5px]" style={{color: 'var(--fg-dim)'}}>v{pack.version}</span>
                      </div>
                      <div className="mt-1 line-clamp-2 min-h-[30px] text-[10.5px]" style={{color: 'var(--fg-dim)'}}>
                        {pack.description ?? (packCategory === 'media' ? '可跨项目复用的媒体资产' : '可复用的视频风格资源包')}
                      </div>
                      <div className="mt-2 flex flex-wrap gap-1">
                        <span className="badge">{sourceLabel(pack.source)}</span>
                        <span className="badge">{packCategory === 'cover' ? '封面品牌包' : packCategory === 'media' ? '媒体素材' : '风格模板'}</span>
                        {pack.installed ? <span className="badge" style={{color: 'var(--ok)'}}><CheckCircle2 size={9} />已安装</span> : null}
                        {favorites.includes(styleKey(pack)) ? <span className="badge" style={{color: 'var(--warn)'}}><Star size={9} fill="currentColor" />收藏</span> : null}
                        {recent.includes(styleKey(pack)) ? <span className="badge"><Clock3 size={9} />最近</span> : null}
                        {marketInfo ? <span className="badge">市场第 {marketInfo.version} 版</span> : null}
                        {marketInfo?.status === 'prepared' ? <span className="badge">待发布</span> : null}
                        {marketInfo?.update_available ? <span className="badge" style={{color: 'var(--warn)'}}>可更新</span> : null}
                        {(pack.tags ?? []).slice(0, 3).map((tag) => <span key={tag} className="badge">{tag}</span>)}
                      </div>
                    </div>
                  </button>
                  );
                })}
              </div>
            )}
            <UserError error={error} context="资产库操作" compact />
          </div>

          <aside className="shrink-0 border-t p-4 md:shrink md:border-l md:border-t-0" style={{borderColor: 'var(--line)', background: 'var(--ink-850)'}}>
            <div className="text-[11px] font-medium" style={{color: 'var(--fg-dim)'}}>{libraryView === 'covers' ? '封面品牌包' : selectedCategory === 'media' ? '媒体资产' : '风格模板'}</div>
            {selected ? (
              <>
                <div className="mt-2 text-[13px] font-medium">{selected.name}</div>
                <div className="mt-1 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>
                  {selected.license ?? '未声明许可'} · {selectedCategory === 'media' ? assetPackMediaSummary(selected) : `${selected.resources?.length ?? 0} 个资源`}
                </div>
                <div className="mt-2 flex flex-wrap gap-1">
                  <span className="badge">{sourceLabel(selected.source)}</span>
                  <span className="badge">{selectedCategory === 'cover' ? '封面品牌包' : selectedCategory === 'media' ? '媒体素材' : '风格模板'}</span>
                  <span className="badge" style={{color: selected.installed ? 'var(--ok)' : 'var(--fg-dim)'}}>{selected.installed ? '本机已安装' : '未安装'}</span>
                </div>
                <button type="button" className="btn mt-2 w-full" onClick={() => toggleFavorite(selectedKey)} disabled={busy}>
                  <Star size={11} fill={selectedFavorite ? 'currentColor' : 'none'} />
                  {selectedFavorite ? '已收藏' : selectedCategory === 'cover' ? '收藏品牌包' : selectedCategory === 'media' ? '收藏媒体资产' : '收藏风格'}
                </button>
                {selectedCategory === 'cover' ? (
                  <div className="mt-3 text-[11px] leading-6">
                    <p>此品牌包用于封面制作。进入项目交付阶段，在「品牌与封面样式」中选择；安装后可供其他工作区使用。</p>
                    <button type="button" className="btn mt-2 w-full" onClick={() => void installPack()} disabled={busy || selected.installed}>{selected.installed ? '本机已安装' : '安装封面品牌包'}</button>
                  </div>
                ) : selectedCategory === 'media' ? (
                  <>
                    <button type="button" className="btn btn-primary mt-2 w-full" onClick={() => void copyAssetReference(selected)} disabled={busy}>
                      <Copy size={11} />复制资产引用
                    </button>
                    <div className="mt-2 rounded-md p-2 text-[10px]" style={{background: 'var(--ink-800)', border: '1px solid var(--line)'}}>
                      <div className="flex items-center gap-1.5">
                        <Film size={11} style={{color: 'var(--accent)'}} />
                        <span className="font-medium">{selectedPrimaryMedia?.type === 'video' ? '主视频' : selectedPrimaryMedia?.type === 'audio' ? '音频素材' : '图片素材'}</span>
                        <span className="ml-auto font-mono" style={{color: 'var(--fg-dim)'}}>{selectedPrimaryMedia?.role || selectedPrimaryMedia?.id || 'media'}</span>
                      </div>
                      {selectedPrimaryMedia ? <div className="mt-1 break-all font-mono text-[9px]" style={{color: 'var(--fg-dim)'}}>{selectedPrimaryMedia.path}</div> : null}
                    </div>
                    <div className="mt-2 space-y-1">
                      {selectedMediaResources.slice(0, 6).map((resource) => (
                        <div key={resource.id} className="rounded border px-2 py-1.5 text-[9.5px]" style={{borderColor: 'var(--line)'}}>
                          <div className="flex items-center gap-1.5">
                            <span className="font-medium">{resource.type}</span>
                            <span style={{color: 'var(--fg-dim)'}}>{resource.role || resource.id}</span>
                            <span className="ml-auto font-mono" style={{color: 'var(--fg-dim)'}}>{resource.format || resource.mime || ''}</span>
                          </div>
                          <div className="mt-0.5 break-all font-mono" style={{color: 'var(--fg-dim)'}}>{resource.path}</div>
                        </div>
                      ))}
                    </div>
                    {selectedReuse ? <div className="style-library-reuse-readiness" data-state={selectedReuse.state}>
                      <div><strong>{selectedReuse.label}</strong><span>{selectedReuse.detail}</span></div>
                      {context ? <small>当前仅核对资产可复用性；复制到项目后，再从镜头决定是否使用。</small> : <small>选择资产后，可从创作画布镜头直达此视图。</small>}
                      {context && onReturnToContext ? <button type="button" className="btn" onClick={onReturnToContext}>编辑 {context.shotLabel || '该镜头'}</button> : null}
                    </div> : null}
                    <div className="mt-2 rounded-md p-2 text-[9.5px] leading-4" style={{background: 'var(--ink-800)', border: '1px solid var(--line)', color: 'var(--fg-dim)'}}>
                      安装到本机后，其他项目可按 ID 和版本发现；不会自动授予公开发布或再分发权限。
                    </div>
                    {selected.installed ? (
                      <button type="button" className="btn mt-2 w-full" onClick={() => void uninstallPack()} disabled={busy}>
                        {busy ? <Loader2 size={11} className="animate-spin" /> : <Trash2 size={11} />}从本机移除
                      </button>
                    ) : (
                      <button type="button" className="btn mt-2 w-full" onClick={() => void installPack()} disabled={busy}>
                        {busy ? <Loader2 size={11} className="animate-spin" /> : <Download size={11} />}安装到本机资产库
                      </button>
                    )}
                  </>
                ) : (
                  <>
                    {selected.installed ? (
                      <button type="button" className="btn mt-2 w-full" onClick={() => void uninstallPack()} disabled={busy}>
                        {busy ? <Loader2 size={11} className="animate-spin" /> : <Trash2 size={11} />}从本机移除
                      </button>
                    ) : (
                      <button type="button" className="btn mt-2 w-full" onClick={() => void installPack()} disabled={busy}>
                        {busy ? <Loader2 size={11} className="animate-spin" /> : <Download size={11} />}安装到本机
                      </button>
                    )}
                    {selectedMarket ? (
                      <div className="mt-2 rounded-md p-2 text-[10px]" style={{background: 'var(--ink-800)', border: '1px solid var(--line)'}}>
                        <div className="flex items-center gap-1">
                          <span>市场第 {selectedMarket.version} 版</span>
                          <span className="ml-auto" style={{color: selectedMarket.status === 'published' ? 'var(--ok)' : 'var(--fg-dim)'}}>
                            {selectedMarket.status === 'published'
                              ? selectedMarket.update_available ? '可更新' : selectedMarket.installed ? '已是最新' : '可安装'
                              : '待发布'}
                          </span>
                        </div>
                        {selectedMarket.status === 'published' ? (
                          <button type="button" className="btn mt-2 w-full" onClick={() => void installFromMarket()} disabled={busy || (selected.installed && !selectedMarket.update_available)}>
                            {busy ? <Loader2 size={11} className="animate-spin" /> : <Download size={11} />}
                            {selectedMarket.update_available ? `更新到第 ${selectedMarket.version} 版` : selected.installed ? '市场版本已安装' : '从市场安装'}
                          </button>
                        ) : (
                          <div className="mt-1" style={{color: 'var(--fg-dim)'}}>发布到风格市场后可从本机安装</div>
                        )}
                      </div>
                    ) : null}
                    <div className="mt-2 flex flex-wrap gap-1">
                      {(selected.resources ?? []).filter((resource) => resource.type !== 'docs').slice(0, 6).map((resource) => (
                        <span key={resource.id} className="badge">{resource.type}</span>
                      ))}
                    </div>
                    <label className="mt-3 block text-[10.5px]" style={{color: 'var(--fg-dim)'}}>项目名称</label>
                    <input className="field mt-1 w-full" value={name} onChange={(event) => setName(event.target.value)} />
                    <button type="button" className="btn btn-primary mt-3 w-full" onClick={() => void createProject()} disabled={busy || !name.trim()}>
                      {busy ? <Loader2 size={12} className="animate-spin" /> : <Plus size={12} />}
                      {busy ? '正在创建…' : '创建项目并进入审片'}
                    </button>
                    <div className="mt-3 text-[10px] leading-relaxed" style={{color: 'var(--fg-dim)'}}>
                      会自动复制模板到工作区并创建项目，然后进入审片。
                    </div>
                  </>
                )}
                {selected.install_path ? <div className="mt-1 break-all text-[9px]" style={{color: 'var(--fg-dim)'}}>{selected.install_path}</div> : null}
                {notice ? <div className="mt-2 text-[10px]" style={{color: 'var(--ok)'}}>{notice}</div> : null}
              </>
            ) : (
              <div className="mt-4 text-[11px] leading-6" style={{color: 'var(--fg-dim)'}}>{libraryView === 'media' ? '从左侧选择一个媒体资产。' : '从左侧选择一个风格。'}</div>
            )}
          </aside>
        </div>}
      </div>
    </div>
  );
}

function CandidateReview({
  workspace,
  assetPacks,
  assetPacksLoading,
  assetPacksError,
  onRetryAssetPacks,
  candidates,
  selected,
  loading,
  error,
  notice,
  busy,
  onSelect,
  onRetry,
  onPromote,
}: {
  workspace: string;
  assetPacks: AssetPack[];
  assetPacksLoading: boolean;
  assetPacksError: string | null;
  onRetryAssetPacks: () => void;
  candidates: Candidate[];
  selected: Candidate | null;
  loading: boolean;
  error: string | null;
  notice: string | null;
  busy: boolean;
  onSelect: (candidate: Candidate) => void;
  onRetry: () => void;
  onPromote: (candidate: Candidate, form: PromotionForm) => Promise<{state?: string; blockers?: Array<{message?: string; code?: string}>}>;
}) {
  const [detail, setDetail] = useState<Candidate | null>(selected);
  const [sources, setSources] = useState<SourceReview[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);
  const [assetVersion, setAssetVersion] = useState('1.0.0');
  const [license, setLicense] = useState('');
  const [rightsBasis, setRightsBasis] = useState<PromotionForm['rightsBasis']>('creator_owned');
  const [rightsConfirmed, setRightsConfirmed] = useState(false);
  const [crossProjectReuse, setCrossProjectReuse] = useState(false);
  const [publicOutput, setPublicOutput] = useState(false);
  const [assetRedistribution, setAssetRedistribution] = useState(false);
  const [qaConfirmed, setQaConfirmed] = useState(false);
  const [selectedAssetPackKey, setSelectedAssetPackKey] = useState('');

  useEffect(() => {
    let cancelled = false;
    if (!selected) {
      setDetail(null);
      setSources([]);
      return () => { cancelled = true; };
    }
    setDetailLoading(true);
    setSources([]);
    setAssetVersion('1.0.0');
    setLicense('');
    setRightsBasis((selected.source_manifest_refs ?? []).length ? 'source_manifests' : 'creator_owned');
    setRightsConfirmed(false);
    setCrossProjectReuse(false);
    setPublicOutput(false);
    setAssetRedistribution(false);
    setQaConfirmed(false);
    setSelectedAssetPackKey('');
    void (async () => {
      try {
        const result = await callCapability<{candidate?: Candidate}>('media.workbench.candidate.get', {workspace_root: workspace, candidate_id: selected.candidate_id});
        const current = result.candidate ?? selected;
        if (cancelled) return;
        setDetail(current);
        const refs = current.source_manifest_refs ?? [];
        const details = await Promise.all(refs.map(async (ref) => {
          try {
            const result = await callCapability<SourceReview>('media.workbench.source.manifest.get', {workspace_root: workspace, source_manifest_ref: ref});
            return {
              ref,
              state: result.state,
              state_label: result.state === 'ready' ? '来源信息完整' : '来源待检查',
              provider: result.manifest?.source?.provider,
              author: result.manifest?.source?.author,
              license: result.manifest?.rights?.license,
              rights_status: result.manifest?.rights?.status,
              permissions: result.manifest?.rights?.permissions,
              commercial_use: result.manifest?.rights?.commercial_use,
              validation_issue_count: result.validation_issue_count,
            };
          } catch {
            return {ref, state: 'missing', state_label: '来源记录无法读取'};
          }
        }));
        if (!cancelled) setSources(details);
      } catch {
        if (!cancelled) setDetail(selected);
      } finally {
        if (!cancelled) setDetailLoading(false);
      }
    })();
    return () => { cancelled = true; };
  }, [selected, workspace]);

  const promoted = detail?.status === 'promoted' || detail?.promotion_state === 'promoted';
  const sourceRefs = detail?.source_manifest_refs ?? [];
  const sourcesPermitReuse = !sourceRefs.length || (sources.length === sourceRefs.length && sources.every((source) => source.state === 'ready' && source.rights_status === 'verified' && source.permissions?.cross_project_reuse === 'allowed'));
  const versionValid = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(assetVersion.trim());
  const selectedAssetPack = findAssetPack(selectedAssetPackKey, assetPacks);
  const assetPackSelectionStale = Boolean(selectedAssetPackKey && !assetPacksLoading && !assetPacksError && !selectedAssetPack);
  const assetPackSelectionReady = !selectedAssetPackKey || (!assetPacksLoading && !assetPacksError && Boolean(selectedAssetPack));
  const canPromote = Boolean(detail && !promoted && (detail.evidence?.length ?? 0) > 0 && versionValid && license.trim() && rightsConfirmed && qaConfirmed && crossProjectReuse && sourcesPermitReuse && assetPackSelectionReady && (!sourceRefs.length || rightsBasis === 'source_manifests'));

  return (
    <div className="style-library-candidate-review grid min-h-0 flex-1 grid-cols-1 md:grid-cols-[320px_minmax(0,1fr)]">
      <section className="style-library-candidate-list min-h-0 max-h-56 overflow-auto border-b p-4 md:max-h-none md:border-b-0 md:border-r" style={{borderColor: 'var(--line)'}}>
        <div className="mb-3 flex items-center justify-between">
          <div>
            <div className="text-[11px] font-medium">候选审阅</div>
            <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>先看依据，再决定是否入库</div>
          </div>
          <span className="badge">{candidates.length} 个</span>
        </div>
        {loading ? (
          <div className="flex h-48 items-center justify-center gap-2 text-[11px]" style={{color: 'var(--fg-dim)'}}><Loader2 size={13} className="animate-spin" />正在读取候选…</div>
        ) : error && !candidates.length ? (
          <div className="flex h-48 flex-col items-center justify-center gap-2 rounded-lg border text-center" style={{borderColor: 'var(--err-soft)', color: 'var(--fg-dim)'}}>
            <AlertTriangle size={26} style={{color: 'var(--err)'}} />
            <div className="text-[11.5px]">候选列表没有读取成功</div>
            <div className="text-[10px]">请重试；已有候选不会因此被删除。</div>
          </div>
        ) : candidates.length ? (
          <div className="space-y-2">
            {candidates.map((candidate) => {
              const active = selected?.candidate_id === candidate.candidate_id;
              const done = candidate.status === 'promoted' || candidate.promotion_state === 'promoted';
              return (
                <button key={candidate.candidate_id} type="button" aria-pressed={active} className="w-full rounded-lg border p-3 text-left transition" onClick={() => onSelect(candidate)} style={{borderColor: active ? 'var(--accent)' : 'var(--line)', background: active ? 'var(--accent-soft)' : 'var(--ink-850)'}}>
                  <div className="flex items-center gap-2">
                    <FileCheck2 size={13} style={{color: done ? 'var(--ok)' : 'var(--accent)'}} />
                    <span className="text-[11.5px] font-medium">{candidateTypeLabel(candidate.candidate_type)}</span>
                    <span className="ml-auto badge" style={{color: done ? 'var(--ok)' : 'var(--warn)'}}>{candidateStatusLabel(candidate)}</span>
                  </div>
                  <div className="mt-1 truncate font-mono text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{candidate.candidate_id}</div>
                  <div className="mt-2 flex flex-wrap gap-1">
                    {candidate.base_style_id ? <span className="badge">基于 {candidate.base_style_id}</span> : null}
                    {candidate.source_manifest_refs?.length ? <span className="badge">{candidate.source_manifest_refs.length} 条来源</span> : <span className="badge">原创声明</span>}
                  </div>
                </button>
              );
            })}
          </div>
        ) : (
          <div className="flex h-48 flex-col items-center justify-center gap-2 rounded-lg border text-center" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
            <CheckSquare size={26} />
            <div className="text-[11.5px]">还没有待审候选</div>
            <div className="text-[10px]">从项目或 Agent 保存候选后会出现在这里</div>
          </div>
        )}
        {!selected ? <UserError error={error} context="候选审阅" onRetry={onRetry} compact /> : null}
      </section>

      <section className="style-library-candidate-detail min-h-0 overflow-auto p-5" aria-label="候选详情">
        {detail ? (
          <div className="mx-auto max-w-[700px] space-y-4">
            <header className="flex items-start gap-3 border-b pb-4" style={{borderColor: 'var(--line)'}}>
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md" style={{background: 'var(--accent-soft)'}}><ShieldCheck size={16} style={{color: 'var(--accent)'}} /></div>
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2"><h3 className="text-[14px] font-semibold">{candidateTypeLabel(detail.candidate_type)}</h3><span className="badge">{candidateStatusLabel(detail)}</span></div>
                <div className="mt-1 break-all font-mono text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{detail.candidate_id} · 项目 {detail.project_id}</div>
              </div>
              {detailLoading ? <Loader2 size={13} className="animate-spin" style={{color: 'var(--fg-dim)'}} /> : null}
            </header>

            <div className="grid gap-3 sm:grid-cols-2">
              <ReviewBlock label="基础版本">
                <div className="text-[10.5px]" style={{color: 'var(--fg-muted)'}}>{detail.base_style_id ? `${detail.base_style_id} ${detail.base_style_version ? `· v${detail.base_style_version}` : ''}` : detail.base_template_id ? `${detail.base_template_id} ${detail.base_template_version ? `· v${detail.base_template_version}` : ''}` : '未绑定基础版本'}</div>
              </ReviewBlock>
              <ReviewBlock label="验证证据">
                <div className="flex items-center gap-1 text-[10.5px]" style={{color: detail.evidence?.length ? 'var(--ok)' : 'var(--warn)'}}>{detail.evidence?.length ? <CheckCircle2 size={12} /> : <AlertTriangle size={12} />}{detail.evidence?.length ?? 0} 条记录</div>
              </ReviewBlock>
            </div>

            <ReviewBlock label="本次变更">
              <pre className="max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-md p-3 text-[10px] leading-5" style={{background: 'var(--ink-950)', color: 'var(--fg-muted)'}}>{formatReviewValue(detail.changes)}</pre>
            </ReviewBlock>

            <ReviewBlock label="验证依据">
              {detail.evidence?.length ? <div className="space-y-1">{detail.evidence.map((item, index) => <pre key={index} className="overflow-auto whitespace-pre-wrap break-words rounded-md px-2.5 py-2 text-[9.5px]" style={{background: 'var(--ink-850)', color: 'var(--fg-muted)'}}>{formatReviewValue(item)}</pre>)}</div> : <div className="text-[10.5px]" style={{color: 'var(--warn)'}}>没有验证证据，暂时不能入库。</div>}
              {detail.evidence?.length && !detail.evidence.some((item) => /qa|quality/i.test(String((item as {kind?: unknown})?.kind ?? ''))) ? <div className="mt-2 flex items-start gap-1.5 text-[10px]" style={{color: 'var(--warn)'}}><AlertTriangle size={12} className="mt-0.5 shrink-0" />尚未发现自动质量报告；入库前需要完成下方人工核验。</div> : null}
            </ReviewBlock>

            <ReviewBlock label="来源与权限">
              {sourceRefs.length ? <div className="space-y-2">{detailLoading ? <div role="status" aria-live="polite" className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>正在核对来源许可与跨项目范围...</div> : null}{sources.map((source) => <div key={source.ref} className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="flex items-center gap-2"><span className="min-w-0 flex-1 truncate font-mono text-[9.5px]">{source.ref}</span><span className="badge" style={{color: source.state === 'ready' && source.rights_status === 'verified' ? 'var(--ok)' : 'var(--warn)'}}>{source.state_label || '来源待确认'}</span></div><div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}><span>来源：{source.provider || source.author || '未标注'}</span><span>许可：{source.license || '未声明'}</span><span>权利：{source.rights_status === 'verified' ? '已核验' : '待核验'}</span><span>草稿使用：{permissionLabel(source.permissions?.project_draft_use)}</span><span>跨项目：{permissionLabel(source.permissions?.cross_project_reuse)}</span><span>公开成片：{permissionLabel(source.permissions?.public_output)}</span><span>资产再分发：{permissionLabel(source.permissions?.asset_redistribution)}</span><span>商用：{source.commercial_use === true ? '允许' : source.commercial_use === false ? '禁止' : '待确认'}</span></div></div>)}{!detailLoading && !sourcesPermitReuse ? <div className="flex items-start gap-1.5 text-[10px]" style={{color: 'var(--warn)'}}><AlertTriangle size={12} className="mt-0.5 shrink-0" />来源许可或跨项目范围尚未核验，当前不能入库。</div> : null}</div> : <div className="flex items-start gap-2 text-[10.5px]" style={{color: 'var(--fg-muted)'}}><FileCheck2 size={13} style={{color: 'var(--ok)'}} />{promoted ? '此候选无外部来源，原创依据已在入库时确认。' : '此候选未登记外部来源，入库时仍需明确原创依据。'}</div>}
            </ReviewBlock>

            {promoted ? (
              <>
                <div className="flex items-start gap-2 rounded-lg border p-3 text-[10.5px]" style={{borderColor: 'rgba(78,205,145,.35)', background: 'rgba(78,205,145,.08)', color: 'var(--fg-muted)'}}><CheckCircle2 size={14} style={{color: 'var(--ok)'}} /><div><div style={{color: 'var(--ok)'}}>已纳入资产库</div><div className="mt-1 break-all font-mono text-[9px]">{detail.promoted_asset_path || '资产路径已记录'}</div></div></div>
                <ReusableAssetPayloadPanel
                  workspace={workspace}
                  candidateID={detail.candidate_id}
                  assetPacks={assetPacks}
                  assetPacksLoading={assetPacksLoading}
                  assetPacksError={assetPacksError}
                  onRetryAssetPacks={onRetryAssetPacks}
                />
              </>
            ) : (
              <PromotionPanel
                version={assetVersion}
                license={license}
                rightsBasis={rightsBasis}
                sourceCount={sourceRefs.length}
                assetPacks={assetPacks}
                assetPacksLoading={assetPacksLoading}
                assetPacksError={assetPacksError}
                selectedAssetPackKey={selectedAssetPackKey}
                selectedAssetPack={selectedAssetPack}
                assetPackSelectionStale={assetPackSelectionStale}
                onRetryAssetPacks={onRetryAssetPacks}
                rightsConfirmed={rightsConfirmed}
                crossProjectReuse={crossProjectReuse}
                publicOutput={publicOutput}
                assetRedistribution={assetRedistribution}
                qaConfirmed={qaConfirmed}
                evidenceCount={detail.evidence?.length ?? 0}
                busy={busy}
                canPromote={Boolean(canPromote)}
                onVersionChange={setAssetVersion}
                onLicenseChange={setLicense}
                onRightsBasisChange={setRightsBasis}
                onAssetPackChange={setSelectedAssetPackKey}
                onRightsConfirmChange={setRightsConfirmed}
                onCrossProjectChange={setCrossProjectReuse}
                onPublicOutputChange={setPublicOutput}
                onAssetRedistributionChange={setAssetRedistribution}
                onQAChange={setQaConfirmed}
                onPromote={() => void onPromote(detail, {
                  version: assetVersion,
                  license,
                  rightsBasis,
                  rightsConfirmed,
                  crossProjectReuse,
                  publicOutput,
                  assetRedistribution,
                  qaConfirmed,
                  assetPack: selectedAssetPack,
                })}
              />
            )}
            {notice ? <div className="text-[10.5px]" style={{color: 'var(--ok)'}}>{notice}</div> : null}
            <UserError error={error} context="候选入库" compact />
          </div>
        ) : (
          <div className="flex h-full min-h-64 items-center justify-center text-center text-[11px]" style={{color: 'var(--fg-dim)'}}>选择一个候选查看变更、证据和来源。</div>
        )}
      </section>
    </div>
  );
}

function ReviewBlock({label, children}: {label: string; children: ReactNode}) {
  return <section><div className="mb-1.5 text-[10px] font-semibold" style={{color: 'var(--fg-dim)'}}>{label}</div>{children}</section>;
}

function PromotionPanel({
  version,
  license,
  rightsBasis,
  sourceCount,
  assetPacks,
  assetPacksLoading,
  assetPacksError,
  selectedAssetPackKey,
  selectedAssetPack,
  assetPackSelectionStale,
  onRetryAssetPacks,
  rightsConfirmed,
  crossProjectReuse,
  publicOutput,
  assetRedistribution,
  qaConfirmed,
  evidenceCount,
  busy,
  canPromote,
  onVersionChange,
  onLicenseChange,
  onRightsBasisChange,
  onAssetPackChange,
  onRightsConfirmChange,
  onCrossProjectChange,
  onPublicOutputChange,
  onAssetRedistributionChange,
  onQAChange,
  onPromote,
}: {
  version: string;
  license: string;
  rightsBasis: PromotionForm['rightsBasis'];
  sourceCount: number;
  assetPacks: AssetPack[];
  assetPacksLoading: boolean;
  assetPacksError: string | null;
  selectedAssetPackKey: string;
  selectedAssetPack: AssetPack | null;
  assetPackSelectionStale: boolean;
  onRetryAssetPacks: () => void;
  rightsConfirmed: boolean;
  crossProjectReuse: boolean;
  publicOutput: boolean;
  assetRedistribution: boolean;
  qaConfirmed: boolean;
  evidenceCount: number;
  busy: boolean;
  canPromote: boolean;
  onVersionChange: (value: string) => void;
  onLicenseChange: (value: string) => void;
  onRightsBasisChange: (value: PromotionForm['rightsBasis']) => void;
  onAssetPackChange: (value: string) => void;
  onRightsConfirmChange: (value: boolean) => void;
  onCrossProjectChange: (value: boolean) => void;
  onPublicOutputChange: (value: boolean) => void;
  onAssetRedistributionChange: (value: boolean) => void;
  onQAChange: (value: boolean) => void;
  onPromote: () => void;
}) {
  const versionValid = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(version.trim());
  return <section className="rounded-lg border p-3" style={{borderColor: 'var(--line-strong)', background: 'var(--ink-850)'}}>
    <div className="flex items-center gap-2"><ArrowUpFromLine size={14} style={{color: 'var(--accent)'}} /><div className="text-[11px] font-medium">纳入资产库</div><span className="ml-auto text-[9.5px]" style={{color: 'var(--fg-dim)'}}>需要确认</span></div>
    <div className="mt-1 text-[10px] leading-5" style={{color: 'var(--fg-dim)'}}>入库后会生成不可变版本，可在其他项目中复用。许可和来源权限不会自动推导。</div>
    <div className="mt-3 grid gap-2 sm:grid-cols-2">
      <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>资产版本<input className="field mt-1 w-full font-mono" value={version} onChange={(event) => onVersionChange(event.target.value)} placeholder="1.0.0" aria-invalid={Boolean(version.trim() && !versionValid)} />{version.trim() && !versionValid ? <span className="mt-1 block text-[10px]" style={{color: 'var(--err)'}}>版本号需为 x.y.z 格式</span> : null}</label>
      <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>许可或权利依据<input className="field mt-1 w-full" value={license} onChange={(event) => onLicenseChange(event.target.value)} placeholder="例如 MIT、原创" /></label>
      <label className="text-[10px] sm:col-span-2" style={{color: 'var(--fg-dim)'}}>资产依据<select className="field mt-1 w-full" value={rightsBasis} onChange={(event) => onRightsBasisChange(event.target.value as PromotionForm['rightsBasis'])} disabled={sourceCount > 0}><option value="creator_owned">原创资产</option><option value="source_manifests">来源台账</option></select></label>
      <div className="sm:col-span-2">
        <label htmlFor="candidate-asset-pack" className="text-[10px]" style={{color: 'var(--fg-dim)'}}>关联资源包（可选）</label>
        <select id="candidate-asset-pack" className="field mt-1 w-full" value={selectedAssetPackKey} onChange={(event) => onAssetPackChange(event.target.value)} disabled={busy || assetPacksLoading}>
          <option value="">不关联资源包</option>
          {selectedAssetPackKey && !selectedAssetPack ? <option value={selectedAssetPackKey} disabled>所选资源包已不可用</option> : null}
          {assetPacks.map((pack) => <option key={assetPackReferenceKey(pack)} value={assetPackReferenceKey(pack)}>{pack.name} · {pack.id} · v{pack.version}</option>)}
        </select>
        <div className="mt-1 text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>只登记资源包 ID 和版本，不复制文件，也不绑定 .hmpack。</div>
        {assetPacksLoading ? <div role="status" aria-live="polite" className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>正在读取资源包…</div> : null}
        {assetPacksError ? <div className="mt-1 flex flex-wrap items-center gap-2 text-[10px]" role="alert" style={{color: 'var(--warn)'}}><span>资源包读取失败：{assetPacksError}</span><button type="button" className="btn" onClick={onRetryAssetPacks} disabled={busy || assetPacksLoading}><RefreshCw size={11} />重试读取</button></div> : null}
        {!assetPacksLoading && !assetPacksError && assetPacks.length === 0 ? <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>当前没有可关联的资源包。</div> : null}
        {assetPackSelectionStale ? <div className="mt-1 text-[10px]" role="alert" style={{color: 'var(--warn)'}}>所选资源包已不在当前资源库中，请重新选择或清除关联。</div> : null}
        {selectedAssetPack && assetPacksError ? <button type="button" className="btn mt-1" onClick={() => onAssetPackChange('')} disabled={busy}>清除资源包关联</button> : null}
      </div>
    </div>
    <label className="mt-3 flex cursor-pointer items-start gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={rightsConfirmed} onChange={(event) => onRightsConfirmChange(event.target.checked)} /><span>我确认填写的原创或来源依据准确</span></label>
    <label className="mt-3 flex cursor-pointer items-start gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={crossProjectReuse} onChange={(event) => onCrossProjectChange(event.target.checked)} /><span>我已确认候选的来源和许可允许跨项目复用</span></label>
    <label className="mt-2 flex cursor-pointer items-start gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={publicOutput} onChange={(event) => onPublicOutputChange(event.target.checked)} /><span>允许公开成片（默认关闭，需单独确认）</span></label>
    <label className="mt-2 flex cursor-pointer items-start gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={assetRedistribution} onChange={(event) => onAssetRedistributionChange(event.target.checked)} /><span>允许资产再分发（默认关闭，需单独确认）</span></label>
    <label className="mt-2 flex cursor-pointer items-start gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={qaConfirmed} onChange={(event) => onQAChange(event.target.checked)} /><span>我已查看变更与 {evidenceCount} 条验证证据，确认当前版本可作为资产</span></label>
    <button type="button" className="btn btn-primary mt-3 w-full" onClick={onPromote} disabled={busy || !canPromote}>{busy ? <Loader2 size={12} className="animate-spin" /> : <ArrowUpFromLine size={12} />}{busy ? '正在入库…' : '确认并纳入资产库'}</button>
    {!canPromote ? <div className="mt-2 text-[9.5px]" style={{color: 'var(--warn)'}}>{evidenceCount === 0 ? '缺少验证证据，暂不能入库。' : '检查资产版本、许可、权利依据、来源状态和复用确认后继续。'}</div> : null}
  </section>;
}
