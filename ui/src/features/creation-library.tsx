import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {Check, Copy, ImageOff, LibraryBig, MessageSquarePlus, Play, RefreshCw, Search, X} from 'lucide-react';
import {matchesLibraryQuery} from '../utils/library-search';
import {bytesToBlob, callCapability, decodeBase64Bytes} from '../api/capability';
import type {CreativePackage} from '../types';
import {OpuscarReferences} from './opuscar-references';
import {copyStyleReference, styleReferenceText, type StyleConversationReference} from './style-conversation';
import './creation-library.css';

export type CreationAsset = {id: string; pack_id: string; version: string; content_sha256: string};
type Kind = 'project_template' | 'project_style' | 'shot_template' | 'timeline_style';
type LibraryTab = Kind | 'opuscar';
type InputField = {id: string; label: string; type: 'json' | 'file' | 'text'; required: boolean};
type Entry = CreationAsset & {
  kind: Kind; name: string; description: string; tasks?: string[]; aspects?: string[]; aliases?: string[];
  duration_seconds?: number; inputs?: InputField[]; missing?: string[]; reason?: string; timeline_style?: Record<string, unknown>;
  sample_resource?: string; sample_mime?: string; preview_resource?: string;
  outline?: {task: string; duration_seconds: number; slots: string[]}[];
  directory_state: string; availability: string; can_install?: boolean;
  alternatives?: string[]; package_sha256?: string;
};
type RenderJob = {job_id: string; status: string; message?: string; progress?: number};
type Result = {creative?: CreativePackage; entry?: Entry; job?: RenderJob; blockers?: Array<{message?: string}>};
type LibraryContext = {creative: CreativePackage; shot?: Record<string, any>};

const tabs: Record<LibraryTab, string> = {project_template: '项目模板', project_style: '项目风格', shot_template: '镜头模板', timeline_style: '时间线风格', opuscar: 'Opuscar 风格参考'};
const directoryLabels: Record<string, string> = {
  builtin: '内置', installed: '已安装', installable: '可安装', workspace: '可安装 · 本地资产包', listed: '目录已收录', conflict: '内容冲突',
};
const statusLabels: Record<string, string> = {
  ready: '可用', missing_input: '待补素材', missing_dependency: '待补依赖', sample_only: '仅供参考',
  not_installed: '待安装', incompatible: '与当前项目不兼容', integrity_conflict: '完整性校验未通过',
  unavailable: '暂无可执行模板',
};

function reference(entry: Entry): CreationAsset {
  return {id: entry.id, pack_id: entry.pack_id, version: entry.version, content_sha256: entry.content_sha256};
}

function assetKey(asset: CreationAsset) {
  return [asset.pack_id, asset.version, asset.content_sha256, asset.id].join('/');
}

function formatInput(field: InputField, value: unknown): string {
  if (value == null) return '';
  return field.type === 'json' ? JSON.stringify(value, null, 2) : String(value);
}

type SampleResponse = {base64: string; mime: string};
type PosterLoader = (entry: Entry) => Promise<string>;

function CreationPoster({entry, load, decorative = false}: {entry: Entry; load: PosterLoader; decorative?: boolean}) {
  const [state, setState] = useState<{url?: string; failed?: boolean}>({});
  useEffect(() => {
    let mounted = true;
    setState({});
    if (entry.preview_resource) {
      void load(entry).then(url => { if (mounted) setState({url}); })
        .catch(() => { if (mounted) setState({failed: true}); });
    }
    return () => { mounted = false; };
  }, [load, entry.preview_resource, entry.id, entry.pack_id, entry.version, entry.content_sha256]);
  return <span className="creation-preview-frame" aria-hidden={decorative || undefined}>
    {state.url && !state.failed
      ? <img src={state.url} alt={decorative ? '' : `${entry.name}效果预览`} onError={() => setState({failed: true})} />
      : <span className="creation-preview-empty">
        {!entry.preview_resource || state.failed ? <ImageOff size={17} aria-hidden="true" /> : null}
        {state.failed ? '预览暂不可用' : entry.preview_resource ? '正在加载预览…' : '暂无效果预览'}
      </span>}
  </span>;
}

function CreationEffect({entry, load, workspace}: {entry: Entry; load: PosterLoader; workspace: string}) {
  const [sample, setSample] = useState<Blob | null>(null);
  const [url, setUrl] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    if (!sample) return;
    const source = URL.createObjectURL(sample);
    setUrl(source);
    return () => URL.revokeObjectURL(source);
  }, [sample]);

  async function play() {
    setError('');
    setLoading(true);
    try {
      const result = await callCapability<SampleResponse>('media.workbench.library.sample', {workspace_root: workspace, creation_asset: reference(entry)});
      if (!result.base64 || !/^(video|image)\//.test(result.mime)) throw new Error('样片内容无效');
      setSample(bytesToBlob(decodeBase64Bytes(result.base64), result.mime));
    } catch {
      setError('样片暂时无法播放');
    } finally {
      setLoading(false);
    }
  }

  const showSample = !!url && !error;
  return <div className="creation-effect">
    {showSample ? <div className="creation-sample">
      {sample?.type.startsWith('video/')
        ? <video src={url} controls autoPlay muted playsInline aria-label={`${entry.name}样片`} onError={() => setError('样片暂时无法播放')} />
        : <img src={url} alt={`${entry.name}关键帧`} onError={() => setError('样片暂时无法显示')} />}
      <button type="button" className="btn btn-ghost" onClick={() => {setUrl(''); setSample(null);}}>返回效果图</button>
    </div> : <div className="creation-preview-stage">
      <CreationPoster entry={entry} load={load} />
      {entry.sample_resource ? <button type="button" className="btn creation-play" disabled={loading} onClick={() => void play()}>
        <Play size={15} aria-hidden="true" />{loading ? '正在加载样片…' : entry.sample_mime?.startsWith('image/') ? '查看关键帧' : '播放样片'}
      </button> : null}
    </div>}
    {error ? <p role="alert" className="creation-preview-error">{error}</p> : null}
  </div>;
}

export function CreationLibrary({workspace, context, initialTab = 'project_template', open = true, onClose, onSaved, onUseStyle}: {
  workspace: string; context?: LibraryContext; initialTab?: Kind; open?: boolean;
  onClose: () => void; onSaved: (creative: CreativePackage) => void;
  onUseStyle?: (reference: StyleConversationReference) => void;
}) {
  const [tab, setTab] = useState<LibraryTab>(initialTab);
  const [task, setTask] = useState('');
  const [query, setQuery] = useState('');
  const search = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const details = useRef<HTMLElement>(null);
  const [loadError, setLoadError] = useState('');
  const [entries, setEntries] = useState<Entry[]>([]);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [active, setActive] = useState('');
  const [title, setTitle] = useState('');
  const [brief, setBrief] = useState('');
  const [inputDraft, setInputDraft] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [styleCopy, setStyleCopy] = useState<{key: string; copied: boolean}>();
  const [refresh, setRefresh] = useState(0);
  const dialog = useRef<HTMLDialogElement>(null);
  const shot = context?.shot;
  const creative = context?.creative;
  const currentAsset = shot?.creation_asset as CreationAsset | undefined;
  const key = currentAsset ? assetKey(currentAsset) : '';
  const visible = entries.filter(item => item.kind === tab && (!task || item.tasks?.includes(task)) && matchesLibraryQuery(item, query));
  const entry = visible.find((item) => assetKey(item) === active) ?? visible[0];
  const selectedKey = entry ? assetKey(entry) : '';
  const timelineStyle = entry?.kind === 'timeline_style' ? entry.timeline_style ?? {} : {};
  const selectedStyle = (entry?.kind === 'project_style' || entry?.kind === 'timeline_style') && entry.availability === 'ready' ? {
    id: entry.id, name: entry.name, effect: entry.description, inputs: [],
    local: {asset: reference(entry), use: entry.kind === 'timeline_style'
      ? [
          entry.aspects?.join(' / '), entry.duration_seconds ? `${entry.duration_seconds} 秒默认时长` : '',
          String((timelineStyle.media_binding as Record<string, unknown> | undefined)?.selection_name ?? ''),
          '课堂原声 + 低音量 BGM', '柔和交叉淡化', '上三分之一字幕与全幅封面',
        ].filter(Boolean).join('，')
      : [entry.aspects?.join(' / '), entry.description].filter(Boolean).join('，')},
  } satisfies StyleConversationReference : undefined;
  const localStyles = useMemo(() => new Map(entries
    .filter(item => item.kind === 'project_style' && item.pack_id === 'media-workbench-opuscar' && item.availability === 'ready')
    .map(item => [item.id.slice('opuscar-'.length), {asset: reference(item), use: '内置事件时间线，竖屏 9:16'}])), [entries]);
  const loadPoster = useMemo<PosterLoader>(() => {
    const cache = new Map<string, Promise<string>>();
    return (item) => {
      const id = assetKey(item);
      const existing = cache.get(id);
      if (existing) return existing;
      const result = callCapability<SampleResponse>('media.workbench.library.sample', {
        workspace_root: workspace, creation_asset: reference(item), action: 'poster',
      }).then(({base64, mime}) => {
        if (!base64 || !/^image\/(jpeg|png|webp)$/.test(mime)) throw new Error('效果预览图片格式无效');
        return `data:${mime};base64,${base64}`;
      });
      cache.set(id, result);
      return result;
    };
  }, [workspace, refresh]);
  const inputs = shot ? {...shot.data, ...shot.creation_inputs} : {};
  const aspect = String(creative?.production?.aspect_ratio || creative?.production?.aspect || '9:16');
  const style = creative?.creation_style?.asset;
  const shotID = String(shot?.id ?? '');
  const updatedAt = creative?.updated_at;
  const jobKey = JSON.stringify(['creation-library-render', workspace, creative?.id, shotID]);
  const [job, setJob] = useState<RenderJob | null>(() => {
    try { return JSON.parse(localStorage.getItem(jobKey) || 'null') as RenderJob | null; }
    catch { return null; }
  });

  useLayoutEffect(() => {
    const node = dialog.current;
    if (!open || !node) return;
    node.showModal();
    return () => node.close();
  }, [open]);

  useLayoutEffect(() => {
    if (list.current) list.current.scrollTop = 0;
  }, [tab, task, query]);

  useLayoutEffect(() => {
    if (details.current) details.current.scrollTop = 0;
  }, [selectedKey]);

  function changeTab(kind: LibraryTab, nextKey?: string) {
    if (busy || (kind === tab && !nextKey)) return;
    setTab(kind);
    setTask('');
    setQuery('');
    setError('');
    setNotice('');
    setActive(nextKey ?? (kind === 'shot_template' ? key : ''));
  }

  function clearFilters() {
    setQuery('');
    setTask('');
    search.current?.focus();
  }

  useEffect(() => {
    let active = true;
    const query = {aspect, duration_seconds: Number(shot?.duration_seconds) || 0, style_id: style?.id, inputs};
    setLoading(true);
    setLoadError('');
    setError('');
    void callCapability<{entries: Entry[]; warnings: string[]}>('media.workbench.library.list', {
      workspace_root: workspace, creation_query: query, creation_asset: currentAsset,
    }).then((result) => {
      if (!active) return;
      setEntries(result.entries ?? []);
      setWarnings(result.warnings ?? []);
      setActive((previous) => previous || key || '');
    }).catch((reason) => { if (active) setLoadError(String(reason)); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [workspace, aspect, key, shotID, updatedAt, refresh]);

  // Filtering changes the preview, never the source of an in-progress shot edit.
  const appliedEntry = key ? entries.find(item => assetKey(item) === key) : undefined;
  useEffect(() => {
    if (!appliedEntry || !shot) return;
    setInputDraft(Object.fromEntries((appliedEntry.inputs ?? []).map(field => [field.id, formatInput(field, inputs[field.id])])));
  }, [key, !!appliedEntry, shotID, updatedAt]);

  useEffect(() => {
    if (!job || ['completed', 'failed', 'cancelled'].includes(job.status)) return;
    let active = true;
    const timer = window.setTimeout(async () => {
      try {
        const next = await callCapability<{job: RenderJob}>('media.workbench.render.status', {workspace_root: workspace, job_id: job.job_id});
        if (active) setJob(next.job);
      } catch (reason) {
        if (active) { setError(String(reason)); setJob({...job, status: 'failed'}); }
      }
    }, 2000);
    return () => { active = false; window.clearTimeout(timer); };
  }, [job, workspace]);

  useEffect(() => {
    try {
      if (job) localStorage.setItem(jobKey, JSON.stringify(job));
      else localStorage.removeItem(jobKey);
    } catch {}
  }, [job, jobKey]);

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError('');
    setNotice('');
    try { await action(); }
    catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)); }
    finally { setBusy(false); }
  }

  const target = {workspace_root: workspace, creative_id: creative?.id, shot_id: shotID || undefined, expected_updated_at: updatedAt};

  function apply(selected: Entry, saveInputs = false) {
    void run(async () => {
      const input: Record<string, unknown> = {};
      if (saveInputs) {
        for (const field of selected.inputs ?? []) {
          const value = (inputDraft[field.id] ?? '').trim();
          try { input[field.id] = value && field.type === 'json' ? JSON.parse(value) : value || null; }
          catch { throw new Error(`${field.label}的 JSON 格式无效`); }
        }
      }
      const result = await callCapability<Result>('media.workbench.library.apply', {
        ...target, creation_asset: reference(selected), creation_query: saveInputs ? {inputs: input} : {},
      });
      if (result.creative) onSaved(result.creative);
      setNotice(saveInputs ? '镜头输入已保存' : selected.kind === 'project_style' ? '已应用项目风格' : '已应用到当前镜头');
    });
  }

  function install(selected: Entry) {
    void run(async () => {
      if (selected.can_install) {
        await callCapability('media.workbench.asset.market.install', {workspace_root: workspace, pack_id: selected.pack_id,
          version: selected.version, package_sha256: selected.package_sha256});
      } else {
        const output = `dist/asset-packages/${selected.pack_id}-${selected.version}-${Date.now()}.hmpack`;
        const packaged = await callCapability<{package_path: string; package_sha256: string}>('media.workbench.asset.pack', {
          workspace_root: workspace, pack_id: selected.pack_id, version: selected.version, content_sha256: selected.content_sha256, output,
        });
        await callCapability('media.workbench.asset.install', {package_path: packaged.package_path, package_sha256: packaged.package_sha256,
          pack_id: selected.pack_id, version: selected.version, content_sha256: selected.content_sha256});
      }
      setRefresh((value) => value + 1);
      setNotice(`已安装 ${selected.pack_id} ${selected.version}`);
    });
  }

  function render(action: 'start' | 'attach') {
    void run(async () => {
      const result = await callCapability<Result>('media.workbench.library.render', {...target, action, job_id: action === 'attach' ? job?.job_id : undefined});
      if (result.job) setJob(result.job);
      else if (result.creative) { onSaved(result.creative); setJob(null); setNotice('候选已加入镜头的视频版本'); }
      else {
        const message = result.entry ? [result.entry.reason, ...(result.entry.missing ?? [])].filter(Boolean).join(' · ')
          : result.blockers?.map((item) => item.message).filter(Boolean).join(' · ');
        throw new Error(message || '未收到生成任务');
      }
    });
  }

  const tasks = [...new Set(entries.filter((item) => item.kind === 'shot_template').flatMap((item) => item.tasks ?? []))];
  const applied = !!entry && selectedKey === key;
  const pending = !!job && !['failed', 'cancelled', 'completed'].includes(job.status);
  const canApply = !loading && !loadError && !!entry && (entry.availability === 'ready' || entry.availability === 'missing_input' || entry.availability === 'missing_dependency');
  const unsavedInputs = entry?.inputs?.some((field) => (inputDraft[field.id] ?? '').trim() !== formatInput(field, inputs[field.id]));

  return (
    <dialog ref={dialog} data-testid="creation-dialog" className={tab === 'opuscar' ? 'creation-library creation-library--gallery' : 'creation-library'} aria-labelledby="creation-library-title" aria-modal={open || undefined} onCancel={(event) => { event.preventDefault(); if (!busy) onClose(); }}>
      <header className="creation-library-header">
        <LibraryBig size={16} /><h2 id="creation-library-title">创作库</h2>
        <button type="button" className="icon-btn ml-auto" disabled={busy || loading} onClick={() => setRefresh((value) => value + 1)} aria-label="刷新创作库"><RefreshCw size={14} /></button>
        <button type="button" className="icon-btn" disabled={busy} onClick={onClose} aria-label="关闭创作库"><X size={15} /></button>
      </header>
      <nav className="creation-library-tabs" aria-label="创作库入口">
        {(Object.keys(tabs) as LibraryTab[]).map(kind => <button key={kind} type="button" className="btn btn-ghost" disabled={busy} aria-pressed={tab === kind} onClick={() => changeTab(kind)}>{tabs[kind]}</button>)}
        <select className="field creation-library-category" aria-label="创作库分类" value={tab} disabled={busy} onChange={event => changeTab(event.target.value as LibraryTab)}>
          {Object.entries(tabs).map(([kind, label]) => <option key={kind} value={kind}>{label}</option>)}
        </select>
      </nav>
      {creative && tab === 'project_style' && style ? <div className="creation-library-message">当前风格 {style.id} · {style.version} <button type="button" className="btn" disabled={busy} onClick={() => void run(async () => {
        const result = await callCapability<Result>('media.workbench.library.apply', {...target, action: 'reset_style'});
        if (result.creative) onSaved(result.creative);
        setNotice('已恢复项目默认风格');
      })}>恢复默认风格</button></div> : null}
      {loadError ? <div role="alert" className="creation-library-message creation-library-error">{entries.length ? '刷新失败，仍显示上次的条目。' : '创作库加载失败。'}{loadError} <button type="button" className="btn" onClick={() => setRefresh(value => value + 1)}>重试</button></div> : null}
      {key && !entries.some((item) => assetKey(item) === key) && !loading && !loadError ? <p className="creation-library-message" role="alert">缺少镜头原版本 {currentAsset?.pack_id} {currentAsset?.version}。请通过资产库安装该版本，然后刷新。</p> : null}
      {warnings.length ? <p className="creation-library-message">外部资产包目录暂不可用。内置条目仍可浏览。</p> : null}
      {error ? <p className="creation-library-message creation-library-error" role="alert">{error}</p> : null}
      {notice ? <p className="creation-library-message" role="status">{notice}</p> : null}
      <OpuscarReferences active={tab === 'opuscar'} visible={open} available={localStyles} onUseStyle={onUseStyle}
        openStyle={id => {
          const styleEntry = entries.find(item => item.pack_id === 'media-workbench-opuscar' && item.id === 'opuscar-' + id);
          if (styleEntry) changeTab('project_style', assetKey(styleEntry));
        }} />
      {tab !== 'opuscar' ? <div className="creation-library-body">
        <div className="creation-library-catalog">
          <div className="creation-library-filters">
            <label className="creation-search field"><Search size={15} aria-hidden="true" />
              <input ref={search} type="search" aria-label="搜索创作库" placeholder={'搜索' + tabs[tab]} value={query} disabled={busy} onChange={event => setQuery(event.target.value)} />
            </label>
            <span role="status">{loading ? '加载中…' : loadError && !entries.length ? '' : visible.length + ' 项'}</span>
            {tab === 'shot_template' ? <select className="field creation-task" aria-label="镜头任务" title="观众在这一镜要看懂什么" disabled={busy} value={task} onChange={event => {setTask(event.target.value); setActive('');}}><option value="">全部镜头任务</option>{tasks.map(option => <option key={option}>{option}</option>)}</select> : null}
          </div>
          <div className="creation-library-entries" ref={list} role="group" aria-label={tabs[tab] + '列表'} aria-busy={loading}>
          {!loading && !visible.length && !loadError ? <div className="creation-library-empty">
            <p role="status">{query.trim() || task ? '没有匹配的条目' : '暂无' + tabs[tab]}</p>
            {query.trim() || task ? <button type="button" className="btn" onClick={clearFilters}>清除筛选</button> : null}
          </div> : null}
          {visible.map((item) => <button type="button" key={assetKey(item)} className="creation-library-entry" title={item.name} aria-pressed={selectedKey === assetKey(item)} disabled={busy} onClick={() => {setActive(assetKey(item)); setError(''); setNotice('');}}>
            <CreationPoster entry={item} load={loadPoster} decorative />
            <span className="creation-entry-info"><strong>{item.name}</strong><span>{item.version} · {directoryLabels[item.directory_state] ?? '来源待核对'}</span><span>{statusLabels[item.availability] ?? '状态待核对'}</span></span>
          </button>)}
          </div>
        </div>
        {entry ? <section className="creation-library-details" ref={details} aria-label="条目详情" tabIndex={0}>
          {entry && entry.kind === tab ? <>
            <header><h3>{entry.name}</h3><p>{entry.kind === 'project_template' ? '用此模板新建创作稿'
              : entry.kind === 'shot_template' ? (shot ? '应用到当前镜头 · ' + (shot.title || shotID) : '仅预览，进入创作稿并选择镜头后可应用')
              : entry.kind === 'project_style' ? (creative ? '应用到当前创作稿 · ' + (creative.title || creative.id) : '仅预览，进入创作稿后可应用')
              : '时间线风格参考'}</p></header>
            <CreationEffect key={selectedKey} entry={entry} load={loadPoster} workspace={workspace} />
            {entry.kind === 'project_template' && entry.preview_resource ? <p>分镜效果示例 · 虚构内容</p> : null}
            {entry.id === 'ink-teal-bronze' && entry.pack_id === 'media-workbench-base' ? <p>区域定位 · 事件时间线</p> : null}
            {entry.outline?.length ? <ol className="creation-outline" aria-label="分镜结构">
              {entry.outline.map((shot, index) => <li key={index}>
                <span><strong>{shot.task}</strong><span>{shot.duration_seconds} 秒</span></span>
                <span>{shot.slots.join(' · ')}</span>
              </li>)}
            </ol> : null}
            <p>{entry.description}</p>
            {entry.kind === 'timeline_style' ? <div className="creation-library-message">
              <p>素材绑定 {(timelineStyle.media_binding as Record<string, unknown> | undefined)?.selection_name as string || '未绑定'}</p>
              <p>镜头 {(timelineStyle.shot_plan as Record<string, unknown> | undefined)?.count_min as number || 3}–{(timelineStyle.shot_plan as Record<string, unknown> | undefined)?.count_max as number || 5} 个 · 每镜 {(timelineStyle.shot_plan as Record<string, unknown> | undefined)?.duration_seconds_min as number || 3.8}–{(timelineStyle.shot_plan as Record<string, unknown> | undefined)?.duration_seconds_max as number || 5.2} 秒</p>
              <p>转场 {((timelineStyle.transitions as Record<string, unknown> | undefined)?.video as Record<string, unknown> | undefined)?.duration_frames as number || 9} 帧柔和过渡 · 原声优先并叠加轻 BGM</p>
            </div> : null}
            <p>{[entry.pack_id, entry.version, entry.aspects?.join(' / '), entry.duration_seconds ? `${entry.duration_seconds} 秒` : ''].filter(Boolean).join(' · ')}</p>
            {entry.reason ? <p>{entry.reason}</p> : null}
            {entry.inputs?.length ? <p>所需输入 {entry.inputs.map((field) => field.label).join('、')}</p> : null}
            {entry.missing?.length ? <p>待补齐 {entry.missing.join('、')}</p> : null}
            {entry.alternatives?.length ? <p>备选 {entry.alternatives.join('、')}</p> : null}
            {entry.can_install || entry.directory_state === 'workspace' ? <button type="button" className="btn" disabled={busy || !workspace} onClick={() => install(entry)}>安装资产包</button> : null}
            {entry.kind === 'project_template' && canApply ? <form onSubmit={(event) => {event.preventDefault(); void run(async () => {
              const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.create', {
                workspace_root: workspace, title, creative_brief: brief, creation_asset: reference(entry),
              });
              onSaved(result.creative);
              onClose();
            });}}>
              <label>项目名称<input className="field-input" required value={title} onChange={(event) => setTitle(event.target.value)} /></label>
              <label>创作简报<textarea className="field-input" required rows={3} value={brief} onChange={(event) => setBrief(event.target.value)} /></label>
              <button type="submit" className="btn btn-primary" disabled={busy || !workspace}>用模板起稿</button>
            </form> : null}
            {selectedStyle ? <div className="creation-library-actions">
              {onUseStyle ? <button type="button" className="btn btn-primary" onClick={() => onUseStyle(selectedStyle)}><MessageSquarePlus size={15} />带入 AI 创作</button> : null}
              {creative && canApply && entry.kind === 'project_style' ? <button type="button" className="btn" disabled={busy} onClick={() => apply(entry)}>应用项目风格</button> : null}
              <button type="button" className="btn" onClick={() => {
                void copyStyleReference(selectedStyle).then(() => setStyleCopy({key: selectedKey, copied: true}),
                  () => setStyleCopy({key: selectedKey, copied: false}));
              }}>{styleCopy?.key === selectedKey && styleCopy.copied ? <><Check size={14} />已复制</> : <><Copy size={14} />复制风格描述</>}</button>
              {styleCopy?.key === selectedKey && !styleCopy.copied ? <textarea readOnly rows={4} className="field-textarea" aria-label="风格描述"
                ref={field => {field?.focus(); field?.select();}} value={styleReferenceText(selectedStyle)} /> : null}
            </div> : null}
            {entry.kind === 'shot_template' && shot && canApply && !applied ? <button type="button" className="btn btn-primary" disabled={busy || pending} onClick={() => apply(entry)}>应用到镜头</button> : null}
            {entry.kind === 'shot_template' && applied ? <div className="creation-library-inputs">
              <p>当前镜头使用此版本</p>
              <div className="creation-library-actions">
                <button type="button" className="btn" disabled={busy || pending} onClick={() => apply(entry, true)}>保存镜头输入</button>
                <button type="button" className="btn btn-primary" disabled={busy || pending || unsavedInputs || job?.status === 'completed'} onClick={() => render('start')}>生成候选</button>
                {job?.status === 'completed' ? <button type="button" className="btn btn-primary" disabled={busy} onClick={() => render('attach')}>加入镜头候选</button> : null}
                {job?.status === 'completed' ? <button type="button" className="btn" disabled={busy} onClick={() => setJob(null)}>清除任务状态</button> : null}
              </div>
              {job ? <p role="status">{job.message || job.status}{pending && job.progress != null ? ` · ${job.progress}%` : ''}</p> : null}
              {entry.inputs?.map((field) => <label key={field.id}>{field.label}{field.type === 'json'
                ? <textarea className="field-input" rows={4} value={inputDraft[field.id] ?? ''} onChange={(event) => setInputDraft({...inputDraft, [field.id]: event.target.value})} />
                : <input className="field-input" value={inputDraft[field.id] ?? ''} onChange={(event) => setInputDraft({...inputDraft, [field.id]: event.target.value})} />}</label>)}
            </div> : null}
          </> : null}
        </section> : null}
      </div> : null}
    </dialog>
  );
}
