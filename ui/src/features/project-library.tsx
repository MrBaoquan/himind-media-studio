import {useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode} from 'react';
import {ArrowUpRight, Eraser, Film, Folder, FolderOpen, Image as ImageIcon, MoreHorizontal, Play, Plus, Search, Settings2, Trash2, Unlink, X} from 'lucide-react';
import {callCapability, hostInvoke} from '../api/capability';
import {UserError} from '../components/ui';
import type {ProjectAccountSpace, ProjectSummary} from '../types';
import {createPreviewReadQueue} from '../utils/preview-read-queue';
import {retryCapacity} from '../utils/capability-retry';
import {fixedOverlayPoint} from '../utils/plugin-viewport';
import {openDeliveryArtifact} from '../utils/delivery-output';
import {libraryArtifacts, libraryLayout, type LibraryAction} from '../utils/project-library';
import {ProjectLibraryPreview, type ProjectPreviewAction} from './project-library-preview';
import './project-library.css';

export const UNFILED_ALBUM = '__unfiled__';
export type ProjectLibraryStatus = 'loading' | 'ready' | 'error';

const thumbnails = createPreviewReadQueue(2);
const videoLabels = {empty: '尚无成片', current: '当前成片', available: '已有成片', history: '有历史成片'};
const dateFormat = new Intl.DateTimeFormat('zh-CN', {year: 'numeric', month: '2-digit', day: '2-digit'});
const artifactLabels = {
  file: ['打开文件', '打开视频文件', Film],
  preview: ['预览', '预览视频', Film],
  cover: ['封面', '打开封面', ImageIcon],
  'preview-cover': ['封面', '预览封面', ImageIcon],
  folder: ['文件夹', '打开所在文件夹', FolderOpen],
} as const;

function ArtifactLabel({kind, expanded = false}: {kind: LibraryAction['kind']; expanded?: boolean}) {
  const [short, label, Icon] = artifactLabels[kind];
  return <><Icon size={14} aria-hidden="true" />{expanded ? label : short}</>;
}

const keyFor = (project: ProjectSummary) => JSON.stringify([project.workspace_root, project.id]);
const mediaKey = (project: ProjectSummary) => JSON.stringify([keyFor(project), project.library_media?.artifact_id, project.library_media?.latest_export]);

type ProjectRemovalKind = NonNullable<ProjectSummary['removal_kind']>;
type ProjectRemovalResult = {kind: ProjectRemovalKind; cleanup_path?: string};
type ProjectCleanupCategory = {id: string; label: string; files: number; bytes: number; artifacts?: string[]};
type ProjectCleanupPlan = {current_artifact_id?: string; categories: ProjectCleanupCategory[]; total_files: number; total_bytes: number; stale_covers?: number; blockers?: string[]};
type ProjectCleanupResult = {state: 'cleaned' | 'partial' | 'blocked'; removed_files?: number; removed_bytes?: number; stale_covers?: number; warnings?: string[]};

function formatCleanupSize(bytes: number) {
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GB`;
  if (bytes >= 1024 ** 2) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

function ProjectThumbnail({project, active, onOpen}: {project: ProjectSummary; active: boolean; onOpen: () => void}) {
  const anchor = useRef<HTMLButtonElement>(null);
  const [visible, setVisible] = useState(false);
  const [thumbnail, setThumbnail] = useState<{key: string; url: string}>();
  const missing = project.project_link_state === 'missing';
  const workspace = project.workspace_root;
  const imageKey = JSON.stringify([project.library_media?.artifact_id, project.library_media?.cover_id, project.revision]);
  const image = thumbnail?.key === imageKey ? thumbnail.url : '';
  const empty = project.library_media?.state === 'empty';
  useEffect(() => {
    const element = anchor.current;
    if (!element || !active || visible || missing || empty) return;
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) setVisible(true);
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [active, visible, missing, empty]);
  useEffect(() => {
    if (!active || !visible || !workspace || missing || empty || thumbnail?.key === imageKey) return;
    let live = true;
    void thumbnails.run(() => retryCapacity(
      () => callCapability<{thumbnail_data_url?: string}>('media.workbench.project.preview', {workspace_root: workspace, project_id: project.id, thumbnail_only: true}),
      () => live,
    )).then(result => {
      if (!live) return;
      setThumbnail({key: imageKey, url: result?.thumbnail_data_url || ''});
    }).catch(() => {});
    return () => {live = false;};
  }, [active, visible, workspace, project.id, imageKey, missing, empty, thumbnail?.key]);
  return <button ref={anchor} type="button" className="project-library-thumbnail" aria-haspopup="dialog"
    title={empty ? '尚无成片' : '预览视频与封面'} aria-label={'预览视频与封面 · ' + (project.name || project.id)} disabled={missing || empty} onClick={onOpen}>
    {image ? <><img src={image} alt="" onError={() => setThumbnail({key: imageKey, url: ''})} /><Play className="project-thumbnail-play" size={13} aria-hidden="true" /></> : <Film size={18} aria-hidden="true" />}
  </button>;
}

export function ProjectLibrary({active, root, accounts, accountId, albumId, projects, status, error, onAccount, onAlbum, onOpen, onLink, onRemoved, onNew, onCreateAccount, onManage, onRetry}: {
  active: boolean;
  root: string;
  accounts: ProjectAccountSpace[];
  accountId: string;
  albumId: string;
  projects: ProjectSummary[];
  status: ProjectLibraryStatus;
  error: string;
  onAccount: (id: string) => void;
  onAlbum: (id: string) => void;
  onOpen: (project: ProjectSummary, action: ProjectPreviewAction) => void;
  onLink: (project: ProjectSummary) => void;
  onRemoved: (project: ProjectSummary, kind: ProjectRemovalKind) => void;
  onNew: () => void;
  onCreateAccount: () => void;
  onManage: () => void;
  onRetry: () => void;
}) {
  const [query, setQuery] = useState('');
  const [selectedKey, setSelectedKey] = useState('');
  const [sort, setSort] = useState('activity');
  const [detail, setDetail] = useState<ProjectSummary>();
  const [removing, setRemoving] = useState<{project: ProjectSummary; kind: ProjectRemovalKind; root: string}>();
  const [cleaning, setCleaning] = useState<ProjectSummary>();
  const [removalNotice, setRemovalNotice] = useState('');
  const [exportOpenError, setExportOpenError] = useState<{key: string; message: string}>();
  const openRequest = useRef(0);
  const returnKey = useRef('');
  const [menu, setMenu] = useState<{key: string; x: number; y: number}>();
  const menuRef = useRef<HTMLDivElement>(null);
  const menuTrigger = useRef<HTMLButtonElement | null>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const [previewTab, setPreviewTab] = useState<'video' | 'cover' | null>(null);
  const results = useRef<HTMLDivElement>(null);
  const sizing = useRef<HTMLDivElement>(null);
  const [layout, setLayout] = useState(() => libraryLayout(0, 0, 0, 0));
  const scroll = useRef(0);
  const account = accounts.find(item => item.id === accountId);
  const album = account?.albums.find(item => item.id === albumId);
  const normalized = query.trim().toLocaleLowerCase();
  const matches = projects.filter(project => (project.name + ' ' + (project.library_media?.display_name || '')).toLocaleLowerCase().includes(normalized)).sort((left, right) => {
    const names = left.name.localeCompare(right.name, 'zh-CN', {numeric: true});
    if (sort === 'name') return names;
    return (Date.parse(right.activity_at || right.updated_at) || 0) - (Date.parse(left.activity_at || left.updated_at) || 0) || names;
  });
  const selected = matches.find(project => project.project_link_state !== 'missing' && keyFor(project) === selectedKey);
  const menuProject = menu && matches.find(project => keyFor(project) === menu.key);
  const menuActions = menuProject ? libraryArtifacts(menuProject, layout.mode === 'full').menu : [];
  const deleteKind = menuProject?.can_delete_linked_project ? 'records' : menuProject?.removal_kind === 'link' ? undefined : menuProject?.removal_kind;
  const canLink = accounts.some(item => item.albums.length);

  useLayoutEffect(() => {
    const list = results.current;
    const sample = sizing.current;
    if (!active || !list || !sample) return;
    const group = sample.querySelector<HTMLElement>('.project-library-artifacts')!;
    const primary = group.firstElementChild!;
    const date = sample.querySelector('time')!;
    // Measure one complete set, never the visible subset or a row affected by filtering.
    const measure = () => {
      const style = getComputedStyle(list);
      const width = list.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
      const next = libraryLayout(width, group.getBoundingClientRect().width,
        primary.getBoundingClientRect().width, date.getBoundingClientRect().width);
      const focused = document.activeElement;
      if (next.mode !== 'full' && focused?.matches('.project-library-artifacts button:not(:first-child)')) {
        focused.closest('.project-library-row')?.querySelector<HTMLButtonElement>('[aria-haspopup="menu"]')?.focus({preventScroll: true});
      }
      setLayout(current => current.mode === next.mode && current.columns === next.columns ? current : next);
    };
    measure();
    const observer = new ResizeObserver(measure);
    for (const item of [list, group, primary, date]) observer.observe(item);
    return () => observer.disconnect();
  }, [active]);

  useEffect(() => {
    ++openRequest.current;
    setExportOpenError(undefined);
    setMenu(undefined);
  }, [active, root, accountId, albumId, normalized]);

  useLayoutEffect(() => {
    const list = results.current;
    if (!active || !list || status !== 'ready') return;
    list.scrollTop = scroll.current;
    if (returnKey.current) {
      const row = Array.from(list.querySelectorAll<HTMLElement>('.project-library-row'))
        .find(item => item.dataset.key === returnKey.current);
      const button = row?.querySelector<HTMLButtonElement>('.project-library-open:enabled');
      (button ?? searchRef.current)?.focus({preventScroll: true});
      button?.scrollIntoView({block: 'nearest'});
      returnKey.current = '';
    }
  }, [active, status]);

  useLayoutEffect(() => {
    const panel = menuRef.current;
    if (!menu || !panel) return;
    const position = () => {
      const rect = panel.getBoundingClientRect();
      const point = fixedOverlayPoint(menu.x, menu.y, rect.width, rect.height);
      Object.assign(panel.style, {left: `${point.left}px`, top: `${point.top}px`});
    };
    position();
    if (!panel.contains(document.activeElement)) panel.querySelector('button')?.focus({preventScroll: true});
    window.addEventListener('resize', position);
    return () => window.removeEventListener('resize', position);
  }, [menu, layout, menuActions.length]);

  useEffect(() => {
    if (!menu || !active) return;
    const dismiss = (event: PointerEvent) => {
      if (!menuRef.current?.contains(event.target as Node) && !menuTrigger.current?.contains(event.target as Node)) setMenu(undefined);
    };
    document.addEventListener('pointerdown', dismiss);
    return () => document.removeEventListener('pointerdown', dismiss);
  }, [menu, active]);

  function restoreMenuFocus() {
    requestAnimationFrame(() => {
      const target = menuTrigger.current?.isConnected ? menuTrigger.current : searchRef.current;
      target?.focus({preventScroll: true});
    });
  }

  function openMenu(key: string, trigger: HTMLButtonElement, x: number, y: number) {
    menuTrigger.current = trigger;
    setMenu({key, x, y});
  }

  function openProject(project: ProjectSummary, action: ProjectPreviewAction) {
    returnKey.current = keyFor(project);
    onOpen(project, action);
  }

  function openPreview(project: ProjectSummary, tab: 'video' | 'cover') {
    setSelectedKey(keyFor(project));
    setPreviewTab(tab);
  }

  function runArtifact(project: ProjectSummary, action: LibraryAction) {
    const request = ++openRequest.current;
    setExportOpenError(undefined);
    if (!('path' in action)) return openPreview(project, action.kind === 'preview' ? 'video' : 'cover');
    if (!project.workspace_root) return;
    void openDeliveryArtifact(project.workspace_root, action.id, action.path, action.kind === 'folder' ? 'folder' : 'file')
      .catch(reason => {
        if (request === openRequest.current) setExportOpenError({key: mediaKey(project), message: reason instanceof Error ? reason.message : String(reason)});
      });
  }

  return <section className="project-library" aria-label="项目库" hidden={!active}>
    <nav className="project-library-navigation" aria-label="项目范围">
      <div className="project-library-nav-title"><strong>创作账号</strong><button type="button" className="icon-btn" title="管理账号与专辑" aria-label="管理账号与专辑" onClick={onManage}><Settings2 size={15} /></button></div>
      <select className="field" aria-label="创作账号" value={accountId} onChange={event => onAccount(event.target.value)}>
          <option value="">全部账号</option>
          {accounts.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select>
      <div className="project-library-album-nav" aria-label="专辑">
        {[{id: '', name: '全部项目'}, {id: UNFILED_ALBUM, name: '未归入专辑'}, ...(account?.albums || [])].map(item =>
          <button key={item.id} type="button" aria-current={albumId === item.id ? 'true' : undefined} title={item.name}
            className="project-library-nav-item" onClick={() => onAlbum(item.id)}><Folder size={15} /><span>{item.name}</span></button>)}
      </div>
      <select className="project-library-album-select field" aria-label="筛选专辑" value={albumId} onChange={event => onAlbum(event.target.value)}>
          <option value="">全部项目</option>
          <option value={UNFILED_ALBUM}>未归入专辑</option>
          {account?.albums.map(album => <option key={album.id} value={album.id}>{album.name}</option>)}
      </select>
    </nav>
    <div className="project-library-workspace">
    <header className="project-library-heading">
      <div className="project-library-scope">
        <span>{account?.name || '全部账号'}</span>
        <h2>{album?.name || (albumId === UNFILED_ALBUM ? '未归入专辑' : '项目库')}</h2>
      </div>
      <button type="button" className="btn btn-primary" disabled={status !== 'ready'} onClick={onNew}><Plus size={15} />新建项目</button>
    </header>
    <div className="project-library-toolbar" data-testid="library-toolbar">
      <label className="project-library-search"><Search size={15} aria-hidden="true" /><input ref={searchRef} className="field" type="search" placeholder="搜索项目" aria-label="搜索项目" value={query} onChange={event => setQuery(event.target.value)} /></label>
      <span role="status" className="project-library-count">{status === 'ready' ? matches.length + ' 个项目' : ''}</span>
      <select className="field" aria-label="项目排序" value={sort} onChange={event => setSort(event.target.value)}>
        <option value="activity">最近编辑</option><option value="name">项目名称</option>
      </select>
    </div>
    <div ref={sizing} aria-hidden="true" className="project-library-sizer">
      <div className="project-library-artifacts">
        {(['file', 'cover', 'folder'] as const).map(kind => <span className="btn btn-ghost" key={kind}><ArtifactLabel kind={kind} /></span>)}
      </div>
      <time className="project-library-activity">{dateFormat.format(new Date(2026, 11, 28))}</time>
    </div>
    <div ref={results} className="project-library-results" data-layout={layout.mode} data-testid="library-results"
      style={{'--library-columns': layout.columns} as CSSProperties} aria-busy={status === 'loading'} onScroll={event => {
      if (active) scroll.current = event.currentTarget.scrollTop;
      setMenu(undefined);
    }}>
      {removalNotice ? <p role="status" className="project-library-removal-notice">{removalNotice}</p> : null}
      {status === 'loading' ? <p role="status" className="project-library-feedback">正在读取项目库…</p> : null}
      {status === 'error' ? <div className="project-library-feedback"><UserError error={error} context="读取项目库" onRetry={onRetry} retryLabel="重试" /></div> : null}
      {status === 'ready' && !accounts.length ? <div className="project-library-feedback project-library-empty-account">
        <span>还没有创作账号</span><button type="button" className="btn" onClick={onCreateAccount}><Plus size={14} />创建账号</button>
      </div> : null}
      {status === 'ready' && !matches.length ? <div className="project-library-feedback">
        <p>{normalized ? '没有匹配的项目' : albumId === UNFILED_ALBUM ? '没有未归入专辑的项目' : '这里还没有项目'}</p>
        {normalized ? <button type="button" className="btn" onClick={() => {setQuery(''); searchRef.current?.focus();}}>清除搜索</button> : null}
      </div> : null}
      {matches.length ? <><div className="project-library-columns" aria-hidden="true"><span>项目</span><span data-testid="library-artifacts-heading">产物</span><span data-testid="library-date-heading">最近编辑</span><span /></div>
      <ul className="project-library-list" aria-label="项目列表">
        {matches.map(project => {
          const owner = accounts.find(item => item.id === project.owner_account_id);
          const album = owner?.albums.find(item => item.id === project.album_id);
          const key = keyFor(project);
          const missing = project.project_link_state === 'missing';
          const placement = missing ? '原目录不可用' : [owner?.name, album?.name].filter(Boolean).join(' / ') || '未归入专辑';
          const updated = Date.parse(project.activity_at || project.updated_at);
          const video = project.library_media;
          const artifacts = libraryArtifacts(project, layout.mode === 'full');
          const state = missing ? '需要重连' : video ? (video.state === 'current' && video.working_draft ? '当前主版本' : videoLabels[video.state]) : '成片信息待核对';
          return <li key={key} data-key={key} className="project-library-row" onContextMenu={event => {
            const trigger = event.currentTarget.querySelector<HTMLButtonElement>('[aria-haspopup="menu"]');
            if (!trigger) return;
            event.preventDefault();
            openMenu(key, trigger, event.clientX, event.clientY);
          }} onKeyDown={event => {
            if (event.key !== 'ContextMenu' && !(event.shiftKey && event.key === 'F10')) return;
            const trigger = event.currentTarget.querySelector<HTMLButtonElement>('[aria-haspopup="menu"]');
            if (!trigger) return;
            event.preventDefault();
            const rect = trigger.getBoundingClientRect();
            openMenu(key, trigger, rect.right, rect.bottom);
          }}>
            <ProjectThumbnail project={project} active={active} onOpen={() => openPreview(project, video?.cover_id ? 'cover' : 'video')} />
            <button type="button" className="project-library-open" title={project.name} disabled={missing}
              aria-label={'继续创作 · ' + (project.name || project.id)}
              onClick={() => openProject(project, {kind: 'continue', hasTimeline: project.has_timeline})}>
              <span><strong>{project.name || project.id}</strong>
                <small title={video?.display_name}>{placement}{video?.display_name && video.display_name !== project.name ? '  /  ' + video.display_name : ''}</small>
              </span>
              <ArrowUpRight size={15} aria-hidden="true" />
            </button>
            <div className="project-library-video-state" data-state={missing ? 'missing' : video?.state}>
              {artifacts.inline.length ? <>
                <div className="project-library-artifacts">
                  {artifacts.inline.map(action => <button key={action.kind} type="button" className="btn btn-ghost"
                    aria-label={`${action.kind === 'file' ? '打开文件' : artifactLabels[action.kind][1]} · ${project.name}`}
                    title={artifactLabels[action.kind][1]} onClick={() => runArtifact(project, action)}>
                    <ArtifactLabel kind={action.kind} />
                  </button>)}
                </div>
                <small>{artifacts.exported ? '最近导出' : video?.published ? '已交付' : state}{artifacts.hasCover ? '' : ' · 待关联封面'}</small>
              </> : <span>{state}</span>}
            </div>
            <time className="project-library-activity" data-testid="library-activity" dateTime={Number.isFinite(updated) ? new Date(updated).toISOString() : undefined}>
              <span className={layout.mode === 'stacked' ? undefined : 'sr-only'}>最近编辑 </span>{Number.isFinite(updated) ? dateFormat.format(updated) : '—'}
            </time>
            <button type="button" className="icon-btn" aria-haspopup="menu" aria-expanded={menu?.key === key} aria-label={'项目操作 · ' + project.name} title="项目操作" onClick={event => {
              if (menu?.key === key) {setMenu(undefined); return;}
              const rect = event.currentTarget.getBoundingClientRect();
              openMenu(key, event.currentTarget, rect.right, rect.bottom);
            }}><MoreHorizontal size={18} /></button>
            {exportOpenError?.key === mediaKey(project) && <div className="project-library-open-error">
              <UserError error={exportOpenError.message} context="打开项目产物" compact />
            </div>}
          </li>;
        })}
      </ul></> : null}
    </div>
    </div>
    {active && menuProject ? <div ref={menuRef} role="menu" data-testid="library-menu" aria-label={'项目操作 · ' + menuProject.name} className="project-library-menu"
      onBlur={event => {
        if (!event.currentTarget.contains(event.relatedTarget) && !menuTrigger.current?.contains(event.relatedTarget)) setMenu(undefined);
      }}
      onKeyDown={event => {
        const items = [...event.currentTarget.querySelectorAll<HTMLButtonElement>('button')];
        const index = items.indexOf(document.activeElement as HTMLButtonElement);
        if (event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          setMenu(undefined);
          restoreMenuFocus();
        } else if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) {
          event.preventDefault();
          const next = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1 :
            (index + items.length + (event.key === 'ArrowDown' ? 1 : -1)) % items.length;
          items[next]?.focus();
        }
      }}>
      {menuActions.map(action => <button key={action.kind} type="button" role="menuitem" tabIndex={-1} onClick={() => {
        setMenu(undefined);
        menuTrigger.current?.focus({preventScroll: true});
        runArtifact(menuProject, action);
      }}><ArtifactLabel kind={action.kind} expanded /></button>)}
      {menuActions.length > 0 && <hr role="separator" />}
      <button type="button" role="menuitem" tabIndex={-1} onClick={() => {setMenu(undefined); setDetail(menuProject);}}><Folder size={15} />项目详情</button>
      {menuProject.project_link_state !== 'missing' ? <button type="button" role="menuitem" tabIndex={-1} onClick={() => {setCleaning(menuProject); setMenu(undefined);}}><Eraser size={15} />清理缓存与旧版本…</button> : null}
      {menuProject.project_link_state === 'missing' || (!menuProject.owner_account_id && canLink) ?
        <button type="button" role="menuitem" tabIndex={-1} onClick={() => {setMenu(undefined); onLink(menuProject);}}><FolderOpen size={15} />{menuProject.project_link_state === 'missing' ? '重连项目' : '归入专辑'}</button> : null}
      {menuProject.removal_kind === 'link' ? <button type="button" role="menuitem" tabIndex={-1} className="project-removal-action" onClick={() => {
        setRemoving({project: menuProject, kind: 'link', root});
        setMenu(undefined);
      }}><Unlink size={15} />移除项目链接…</button> : null}
      {deleteKind ? <button type="button" role="menuitem" tabIndex={-1} className="project-removal-action" onClick={() => {
        setRemoving({project: menuProject, kind: deleteKind, root});
        setMenu(undefined);
      }}><Trash2 size={15} />删除项目…</button> : null}
    </div> : null}
    {selected && previewTab ? <ProjectModal title={selected.name || selected.id} open={active} className="project-preview-modal"
      onClose={() => setPreviewTab(null)}>
      <ProjectLibraryPreview key={`${selectedKey}:${previewTab}`} project={selected} active={active} initialTab={previewTab}
        initialVideoId={selected.library_media?.artifact_id} onOpen={action => {
        setPreviewTab(null);
        openProject(selected, action);
      }} />
    </ProjectModal> : null}
    {detail ? <ProjectModal title={detail.name} className="project-action-modal" onClose={() => {setDetail(undefined); restoreMenuFocus();}}>
      <div className="project-library-form">
        <div className="project-library-meta"><span>项目目录</span><code>{detail.workspace_root}</code></div>
      </div>
      <footer><button type="button" className="btn" onClick={() => {setDetail(undefined); restoreMenuFocus();}}>关闭</button></footer>
    </ProjectModal> : null}
    {cleaning ? <ProjectCleanupDialog project={cleaning} root={root} onClose={() => {setCleaning(undefined); restoreMenuFocus();}} onApplied={result => {
      setCleaning(undefined);
      const removed = Number(result.removed_files || 0);
      const bytes = Number(result.removed_bytes || 0);
      const warnings = Array.isArray(result.warnings) ? result.warnings.filter(Boolean) : [];
      setRemovalNotice(result.state === 'blocked' ? '项目还有未结束的任务，请结束后再清理' :
        warnings.length ? `已清理 ${removed} 个文件，${warnings.join('；')}` :
        `已清理「${cleaning.name}」的 ${removed} 个缓存或旧版本文件${bytes ? `，释放 ${formatCleanupSize(bytes)}` : ''}`);
      onRetry();
      requestAnimationFrame(() => searchRef.current?.focus({preventScroll: true}));
    }} /> : null}
    {removing ? <ProjectRemovalDialog {...removing} onClose={() => {setRemoving(undefined); restoreMenuFocus();}} onRemoved={result => {
      setRemoving(undefined);
      onRemoved(removing.project, result.kind);
      setRemovalNotice(result.cleanup_path ? `项目已移出项目库。剩余文件清理失败，目录为 ${result.cleanup_path}` :
        result.kind === 'link' ? `已移除「${removing.project.name}」的项目链接` : `已删除「${removing.project.name}」`);
      requestAnimationFrame(() => searchRef.current?.focus({preventScroll: true}));
    }} /> : null}
  </section>;
}

function ProjectCleanupDialog({project, root, onClose, onApplied}: {
  project: ProjectSummary; root: string; onClose: () => void; onApplied: (result: ProjectCleanupResult) => void;
}) {
  const [plan, setPlan] = useState<ProjectCleanupPlan>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    let live = true;
    setLoading(true); setError('');
    void callCapability<ProjectCleanupPlan>('media.workbench.project.cleanup.plan', {workspace_root: project.workspace_root || root, project_id: project.id})
      .then(result => {if (live) setPlan(result);})
      .catch(reason => {if (live) setError(reason instanceof Error ? reason.message : String(reason));})
      .finally(() => {if (live) setLoading(false);});
    return () => {live = false;};
  }, [project.id, project.workspace_root, root]);
  const blockers = plan?.blockers || [];
  const categories = plan?.categories || [];
  async function apply() {
    if (!plan || blockers.length || busy) return;
    setBusy(true); setError('');
    try {
      onApplied(await callCapability<ProjectCleanupResult>('media.workbench.project.cleanup.apply', {
        workspace_root: project.workspace_root || root, project_id: project.id, confirmed: true,
      }));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
      setBusy(false);
    }
  }
  return <ProjectModal title="清理缓存与旧版本" className="project-action-modal" busy={busy} onClose={onClose}>
    <div className="project-library-form">
      <strong>{project.name}</strong>
      <p className="project-library-muted">保留当前主版本、源素材、工程文件、时间线和外部交付记录。独立工程会同时清理可重建缓存；共享工作区只清理本项目旧工作稿和封面预览。</p>
      {loading ? <p role="status">正在计算可清理空间…</p> : null}
      {error ? <UserError error={error} context="读取清理计划" compact /> : null}
      {blockers.map((blocker, index) => <p key={index} role="alert">{blocker}</p>)}
      {!loading && plan ? <div className="project-library-meta"><span>合计</span><strong>{formatCleanupSize(plan.total_bytes)} · {plan.total_files} 个文件</strong></div> : null}
      {categories.map(category => <div className="project-library-meta" key={category.id}>
        <span>{category.label}</span><span>{formatCleanupSize(category.bytes)} · {category.files} 个文件</span>
      </div>)}
      {plan?.stale_covers ? <div className="project-library-meta"><span>旧封面</span><span>{plan.stale_covers} 个将标记为过期</span></div> : null}
      {!loading && plan && !categories.length && !blockers.length ? <p role="status">没有可清理的缓存或旧工作稿。</p> : null}
    </div>
    <footer><button type="button" className="btn" data-initial-focus disabled={busy} onClick={onClose}>取消</button>
      <button type="button" className="btn project-removal-action" disabled={busy || loading || !plan || Boolean(blockers.length) || !categories.length} onClick={() => void apply()}>{busy ? '正在清理…' : '确认清理'}</button></footer>
  </ProjectModal>;
}
function ProjectRemovalDialog({project, kind, root, onClose, onRemoved}: {
  project: ProjectSummary; kind: ProjectRemovalKind; root: string; onClose: () => void; onRemoved: (result: ProjectRemovalResult) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const isLink = kind === 'link';
  const action = isLink ? '移除项目链接' : '删除项目';

  async function remove() {
    setBusy(true);
    setError('');
    try {
      onRemoved(await callCapability<ProjectRemovalResult>('media.workbench.project.remove', {
        workspace_root: root,
        project_id: project.id,
        removal: {
          kind, project_workspace_root: project.workspace_root, confirmed: true,
          ...(isLink ? {account_id: project.owner_account_id, album_id: project.album_id} : {created_at: project.created_at}),
        },
      }));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
      setBusy(false);
    }
  }

  return <ProjectModal title={action} className="project-action-modal" busy={busy} onClose={onClose}>
    <div className="project-library-form">
      <strong>{project.name}</strong>
      <div className="project-library-meta"><span>{kind === 'folder' ? '删除目录' : '项目目录'}</span><code>{project.workspace_root}</code></div>
      <span>{kind === 'records' ? '将永久删除项目及其专属记录和可确认归属的生成文件。共用素材、其他项目和已另存的交付件会保留。' :
        isLink ? '仅移除该专辑里的项目入口，原项目和文件仍保存在原目录。' : '此目录内的工程、素材副本、成片和封面将永久删除。目录外的文件不受影响。'}</span>
      {error ? <UserError error={error} context={action} compact /> : null}
    </div>
    <footer><button type="button" className="btn" data-initial-focus disabled={busy} onClick={onClose}>取消</button>
      <button type="button" className="btn project-removal-action" disabled={busy} onClick={() => void remove()}>{busy ? '正在处理…' : isLink ? '移除链接' : '永久删除'}</button></footer>
  </ProjectModal>;
}

export function ProjectModal({title, children, busy, open = true, className = '', onClose}: {
  title: string; children: ReactNode; busy?: boolean; open?: boolean; className?: string; onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current;
    if (!dialog || !open) return;
    dialog.showModal();
    dialog.querySelector<HTMLElement>('[data-initial-focus]')?.focus();
    return () => { dialog.close(); };
  }, [open]);
  return <dialog ref={ref} data-testid="library-dialog" className={`project-library-modal ${className}`} aria-label={title} onCancel={event => {event.preventDefault(); if (!busy) onClose();}}>
    <header><h2>{title}</h2><button type="button" className="icon-btn" aria-label={'关闭' + title} disabled={busy} onClick={onClose}><X size={16} /></button></header>
    {children}
  </dialog>;
}

export function ProjectLinkDialog({project, root, accounts, onClose, onSaved}: {
  project: ProjectSummary; root: string; accounts: ProjectAccountSpace[]; onClose: () => void; onSaved: () => void;
}) {
  const rejoining = project.project_link_state === 'missing';
  const targets = accounts.filter(account => account.albums.length);
  const [accountId, setAccountId] = useState(rejoining ? project.owner_account_id || '' : '');
  const account = targets.find(item => item.id === accountId);
  const [albumId, setAlbumId] = useState(rejoining ? project.album_id || '' : '');
  const [source, setSource] = useState(rejoining ? '' : project.workspace_root || '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const album = account?.albums.find(item => item.id === albumId);

  async function pickSource() {
    setBusy(true);
    try {
      const picked = await hostInvoke<{path?: string | null}>('pick_workspace_directory');
      if (picked.path) setSource(picked.path);
    } catch (reason) { setError(String(reason)); }
    finally { setBusy(false); }
  }

  async function save() {
    if (!source || !album || busy) return;
    setBusy(true); setError('');
    try {
      await callCapability('media.workbench.project.link.save', {workspace_root: root, link: {project_id: project.id, source_workspace_root: source, account_id: accountId, album_id: albumId}});
      onSaved();
    } catch (reason) { setError(String(reason)); }
    finally { setBusy(false); }
  }

  return <ProjectModal title={rejoining ? '重连工程' : '归入专辑'} busy={busy} onClose={onClose}>
    <div className="project-library-form">
      <strong>{project.name}</strong>
      <div className="project-library-meta"><span>源目录</span><code>{source || '请选择原项目文件夹'}</code></div>
      {rejoining ? <><p className="project-library-muted">{[account?.name, album?.name].filter(Boolean).join(' / ')}</p><button type="button" className="btn" disabled={busy} onClick={() => void pickSource()}><FolderOpen size={14} />选择原项目文件夹</button></> :
      <><p className="project-library-muted">工程文件仍保存在源目录。专辑中会新增项目入口。</p>
      <div className="project-link-target"><label>目标账号<select className="field" value={accountId} disabled={busy} onChange={event => {setAccountId(event.target.value); setAlbumId('');}}>
        <option value="">选择账号</option>
        {targets.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select></label>
      <label>目标专辑<select className="field" value={albumId} disabled={busy || !account} onChange={event => setAlbumId(event.target.value)}>
        <option value="">选择专辑</option>
        {account?.albums.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select></label></div>
      {album ? <div className="project-library-meta"><span>专辑目录</span><code>{album.workspace_root}</code></div> : null}
      </>}
      {error ? <UserError error={error} context="保存工程入口" compact /> : null}
    </div>
    <footer><button type="button" className="btn" disabled={busy} onClick={onClose}>取消</button><button type="button" className="btn btn-primary" disabled={busy || !album || !source} onClick={() => void save()}>{busy ? '正在保存…' : rejoining ? '重连' : '确认归入'}</button></footer>
  </ProjectModal>;
}
