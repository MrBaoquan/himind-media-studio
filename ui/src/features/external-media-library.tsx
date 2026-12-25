import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {selectedResource} from '../utils/library-search';
import {AlertTriangle, Check, Film, Image as ImageIcon, Library, LoaderCircle, Music2, RefreshCw, Search, X} from 'lucide-react';
import {callCapability} from '../api/capability';
import {UserError} from '../components/ui';
import {useMediaLibraries} from './use-media-libraries';

type ExternalAsset = {
  id: string;
  entry_type?: string;
  library_id?: string;
  title: string;
  kind: 'image' | 'video' | 'audio' | string;
  path: string;
  relative_path?: string;
  bytes?: number;
  width?: number;
  height?: number;
  duration_ms?: number;
  fps?: number;
  codec?: string;
  license_name?: string;
  source_url?: string;
  tags?: string[];
  content_key?: string;
  reasons?: string[];
  license_url?: string;
  online?: {provider: string; author?: string; download_url: string};
};

type AudioSearchResult = {
  id: string; title: string; provider: string; author?: string; download_url: string;
  source_url?: string; license?: string; license_url?: string; duration_seconds?: number;
};
export type AudioPurpose = 'music' | 'sfx';

const localSources = '@sources';
const pageSize = 60;
const preferredTag = '剪辑优先';

function isPreferred(asset: ExternalAsset) {
  return asset.tags?.includes(preferredTag) ?? false;
}

function assetKindLabel(kind: string) {
  if (kind === 'video') return '视频';
  if (kind === 'image') return '图片';
  if (kind === 'audio') return '音频';
  return '媒体';
}

function assetIcon(kind: string) {
  if (kind === 'video') return <Film size={16} />;
  if (kind === 'audio') return <Music2 size={16} />;
  return <ImageIcon size={16} />;
}

function humanBytes(bytes?: number) {
  if (!bytes || bytes <= 0) return '大小未知';
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

function durationLabel(ms?: number) {
  if (!ms || ms <= 0) return '';
  const seconds = ms / 1000;
  return seconds < 60 ? `${seconds.toFixed(1)}s` : `${Math.floor(seconds / 60)}:${String(Math.round(seconds % 60)).padStart(2, '0')}`;
}

function mimeFor(asset: ExternalAsset) {
  const ext = (asset.path || '').split('.').pop()?.toLowerCase() || '';
  if (asset.kind === 'video') return ext === 'webm' ? 'video/webm' : 'video/mp4';
  if (asset.kind === 'audio') return ext === 'wav' ? 'audio/wav' : ext === 'm4a' ? 'audio/mp4' : 'audio/mpeg';
  if (asset.kind === 'image') return ext === 'png' ? 'image/png' : ext === 'webp' ? 'image/webp' : 'image/jpeg';
  return 'application/octet-stream';
}

export function ExternalMediaLibraryPicker({workspace, projectId, music, onClose, onImported}: {
  workspace: string;
  projectId: string;
  music?: {scene: string; durationMS: number};
  onClose: () => void;
  onImported: (artifact: Record<string, any>, purpose?: AudioPurpose) => void | Promise<void>;
}) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  const importingRef = useRef(false);
  const [online, setOnline] = useState(false);
  const [audioPurpose, setAudioPurpose] = useState<AudioPurpose>('music');
  const [onlineKeyword, setOnlineKeyword] = useState('');
  const [targetID, setTargetID] = useState('');
  const {libraries, state: libraryState, error: libraryError, reload: reloadLibraries} = useMediaLibraries(!music || online);
  const [libraryID, setLibraryID] = useState('');
  const [kind, setKind] = useState<'all' | 'video' | 'image' | 'audio'>('all');
  const initialScene = music?.scene.slice(0, 200) || '';
  const [query, setQuery] = useState(initialScene);
  const [items, setItems] = useState<ExternalAsset[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const list = useRef<HTMLDivElement>(null);
  const detail = useRef<HTMLDivElement>(null);
  const searchField = useRef<HTMLInputElement>(null);
  const [previewUrl, setPreviewUrl] = useState('');
  const [previewError, setPreviewError] = useState('');
  const [importError, setImportError] = useState('');
  const [searching, setSearching] = useState(false);
  const [searchAttempt, setSearchAttempt] = useState(0);
  const [appliedQuery, setAppliedQuery] = useState(initialScene);
  const [page, setPage] = useState(0);
  const [preferredOnly, setPreferredOnly] = useState(false);
  const isLocal = libraryID === localSources;
  const loading = (!music && libraryState === 'loading') || searching;
  const musicDuration = music?.durationMS;
  const musicMode = Boolean(music);
  const [importing, setImporting] = useState(false);
  importingRef.current = importing;
  useEffect(() => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const editor = dialogRef.current?.closest('.timeline-editor');
    const frame = requestAnimationFrame(() => dialogRef.current?.querySelector<HTMLElement>('button:not(:disabled)')?.focus());
    const keydown = (event: KeyboardEvent) => {
      if (event.isComposing) return;
      if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); if (!importingRef.current) closeRef.current(); return; }
      if (event.key !== 'Tab') return;
      const elements = [...(dialogRef.current?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), video[controls], audio[controls]') ?? [])].filter((element) => element.getClientRects().length);
      const first = elements[0], last = elements.at(-1);
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
    };
    document.addEventListener('keydown', keydown, true);
    return () => {
      cancelAnimationFrame(frame);
      document.removeEventListener('keydown', keydown, true);
      requestAnimationFrame(() => {
        if (dialogRef.current?.isConnected || document.querySelector('dialog[open], [aria-modal="true"]')) return;
        // The dock is unmounted when the window shrinks to drawer mode.
        const target = previous?.isConnected && previous !== document.body && previous.getClientRects().length
          ? previous : editor?.querySelector<HTMLButtonElement>('[data-testid="timeline-media-toggle"]');
        target?.focus();
      });
    };
  }, []);
  const [error, setError] = useState('');
  const activeLibrary = libraries.find((item) => item.id === libraryID) || null;
  const targets = libraries.filter(library => library.state === 'online' && library.access_mode === 'contribute' && library.backend_type === 'local' && library.kind !== 'curated');
  const ranked = useMemo(() => {
    const preferred = items.filter(isPreferred);
    if (musicMode) return preferredOnly ? preferred : items;
    return preferredOnly ? preferred : [...preferred, ...items.filter(asset => !isPreferred(asset))];
  }, [items, musicMode, preferredOnly]);
  const visible = useMemo(() => ranked.slice(page * pageSize, (page + 1) * pageSize), [ranked, page]);
  const selected = loading || error ? null : selectedResource(visible, selectedId);

  useEffect(() => {
    if (libraryState === 'ready' || libraryState === 'error') {
      setLibraryID(current => current === localSources || libraries.some(item => item.id === current)
        ? current
        : (libraries[0]?.id || localSources));
    }
  }, [libraries, libraryState]);

  function search() {
    if ((!libraryID && !musicMode) || loading || importing) return;
    if (musicMode && !query.trim()) {
      setError('请填写使用场景。');
      return;
    }
    setOnline(false);
    setAppliedQuery(query.trim());
    setSearchAttempt((current) => current + 1);
  }

  useLayoutEffect(() => {
    let active = true;
    setItems([]);
    setPage(0);
    setSelectedId('');
    setError('');
    setImportError('');
    if (musicMode ? (online ? !onlineKeyword : !appliedQuery) : !libraryID) { setSearching(false); return; }
    setSearching(true);
    async function loadCandidates() {
      if (musicMode) {
        if (online) {
          const result = await callCapability<{items?: AudioSearchResult[]; warnings?: string[]}>('media-library.asset.search', {
            audio_discovery: {scene: onlineKeyword, type: audioPurpose, online: true},
          });
          if (!result.items?.length && result.warnings?.length) throw new Error(result.warnings.join('；'));
          return (result.items ?? []).map((track): ExternalAsset => ({
            id: track.id, title: track.title, kind: 'audio', path: '', source_url: track.source_url,
            license_name: track.license, license_url: track.license_url,
            duration_ms: (track.duration_seconds || 0) * 1000,
            online: {provider: track.provider, author: track.author, download_url: track.download_url},
          }));
        }
        const result = await callCapability<{items?: ExternalAsset[]; online_query?: string}>('media-library.asset.search', {
          audio_discovery: {scene: appliedQuery, type: audioPurpose, duration_ms: audioPurpose === 'music' ? musicDuration : 0},
        });
        if (active) setOnlineKeyword(result.online_query || '');
        return result.items ?? [];
      }
      const assets = new Map<string, ExternalAsset>();
      const cursors = new Set<string>();
      let cursor: string | undefined;
      // Rank the whole search before slicing pages so a later marked item can appear first.
      do {
        const result = await callCapability<{items?: ExternalAsset[];next_cursor?:string}>('media-library.asset.search', {
          query: appliedQuery,
          kinds: kind === 'all' ? [] : [kind],
          scope: isLocal ? 'sources' : 'library',
          ...(isLocal ? {} : {library_id: libraryID}),
          limit: 200,
          mode: 'exact',
          ...(cursor ? {cursor} : {}),
        });
        if (!active) return;
        for (const asset of result.items ?? []) assets.set(asset.id, asset);
        cursor = result.next_cursor;
        if (cursor && cursors.has(cursor)) throw new Error('素材分页游标重复，请刷新后重试。');
        if (cursor) cursors.add(cursor);
      } while (cursor);
      return [...assets.values()];
    }
    loadCandidates().then(next => {
      if (!active) return;
      setPage(0);
      setItems(next ?? []);
    }).catch((reason) => { if (active) setError(reason instanceof Error ? reason.message : String(reason)); })
      .finally(() => { if (active) setSearching(false); });
    return () => { active = false; };
  }, [musicMode ? '' : libraryID, musicMode ? false : isLocal, kind, appliedQuery, searchAttempt, musicMode, musicDuration, audioPurpose, online, online ? onlineKeyword : '']);

  useLayoutEffect(() => {
    if (list.current) list.current.scrollTop = 0;
  }, [page, preferredOnly, items]);

  useLayoutEffect(() => {
    let active = true;
    if (detail.current) detail.current.scrollTop = 0;
    setImportError('');
    setPreviewUrl('');
    setPreviewError('');
    if (selected?.online) {
      setPreviewUrl(selected.online.download_url);
      return;
    }
    if (!selected?.path) {
      if (selected) setPreviewError('该素材缺少预览路径');
      return;
    }
    const preview = (options: Record<string, unknown>) => callCapability<Record<string, any>>('media-library.asset.preview', {
      ...options,
      asset_id: selected.id,
      path: selected.path,
      kind: selected.kind,
      max_bytes: 16 * 1024 * 1024,
    });
    const request = selected.kind === 'image' ? preview({prefer_stream: true}).catch(reason => {
      // Older library versions reject the optional preview preference.
      if (active && /prefer_stream|additional properties|未知字段/i.test(String(reason))) return preview({});
      throw reason;
    }) : preview({});
    request.then((result) => {
      if (!active) return;
      const url = String(result.stream_url || result.data_url || result.file_url || '').trim();
      if (url) setPreviewUrl(url);
      else setPreviewError('该素材暂无可安全预览地址');
    }).catch((reason) => {
      if (active) setPreviewError(reason instanceof Error ? reason.message : String(reason));
    });
    return () => { active = false; };
  }, [selected]);

  const visibleMeta = useMemo(() => {
    if (!selected) return [];
    return [
      selected.width && selected.height ? `${selected.width}×${selected.height}` : '',
      selected.fps ? `${selected.fps.toFixed(2)} fps` : '',
      durationLabel(selected.duration_ms),
      selected.codec,
      humanBytes(selected.bytes),
    ].filter(Boolean);
  }, [selected]);

  async function importSelected() {
    if (!selected || (!musicMode && !libraryID) || loading || error || importing) return;
    setImporting(true);
    setImportError('');
    try {
      let asset = selected;
      if (selected.online) {
        if (!targets.some(library => library.id === targetID)) throw new Error('请选择入库位置。');
        const result = await callCapability<{saved?: Array<{id: string; library_id: string; local_path: string; relative_path?: string; sha256?: string}>; failed?: Array<{error?: string}>}>('media-library.asset.adopt', {
          library_id: targetID, mode: 'copy', items: [{
            provider: selected.online.provider, provider_id: selected.id, kind: 'audio',
            title: selected.title, author: selected.online.author || '',
            license_name: selected.license_name || '', license_url: selected.license_url || '',
            source_url: selected.source_url || '', download_url: selected.online.download_url,
            tags: [audioPurpose === 'sfx' ? '音效' : '背景音乐', ...appliedQuery.split(/[，,]/).map(term => term.trim()).filter(term => term && term.length <= 60).slice(0, 4)],
          }],
        });
        const saved = result.saved?.[0];
        if (!saved?.local_path) throw new Error(result.failed?.[0]?.error || '入库未返回音频文件。');
        asset = {...selected, id: saved.id, library_id: saved.library_id, path: saved.local_path, relative_path: saved.relative_path, content_key: saved.sha256};
      }
      const result = await callCapability<Record<string, any>>('media.workbench.artifact.register', {
        workspace_root: workspace,
        project_id: projectId,
        path: asset.path,
        type: mimeFor(asset),
        title: asset.title,
        artifact_role: 'source',
        renderer: 'media-library',
        external_asset_ref: {
          schema: 'himind.video.external-asset-ref.v1',
          source: 'media-library',
          source_library_id: asset.library_id || (isLocal ? '' : libraryID),
          source_asset_id: asset.id,
          source_kind: asset.kind,
          content_key: asset.content_key || '',
          title: asset.title,
          relative_path: asset.relative_path || '',
          materialization_mode: 'copy',
          source_url: asset.source_url || '',
          license_name: asset.license_name || '',
          license_url: asset.license_url || '',
          redistribution_allowed: false,
          rights_snapshot_at: new Date().toISOString(),
        },
      });
      const artifact = result.artifact;
      if (!artifact?.artifact_id) throw new Error('素材已复制，但没有返回 ProductionAsset 引用');
      await onImported(artifact, musicMode ? audioPurpose : undefined);
      onClose();
    } catch (reason) {
      setImportError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setImporting(false);
    }
  }

  function pickAudioPurpose(purpose: AudioPurpose) {
    if (purpose === audioPurpose) return;
    setItems([]);
    setOnline(false);
    setOnlineKeyword('');
    setAudioPurpose(purpose);
  }

  const heading = musicMode ? '找音频' : '从媒体资源库添加';
  const audioLabel = audioPurpose === 'sfx' ? '音效' : '背景音乐';
  const trackLabel = audioPurpose === 'sfx' ? '音效轨' : '配乐轨';
  return <div className="timeline-modal-backdrop" onClick={() => { if (!importing) onClose(); }}>
    <div ref={dialogRef} className="external-library-dialog" data-audio-picker={musicMode || undefined} role="dialog" aria-modal="true" aria-label={heading} onClick={(event) => event.stopPropagation()}>
      <div className="external-library-head">
        <div><strong>{musicMode ? <Music2 size={16} /> : <Library size={16} />}{heading}</strong></div>
        <button type="button" className="icon-btn" disabled={importing} onClick={onClose} aria-label="关闭媒体资源库选择器"><X size={15} /></button>
      </div>
      <div className="external-library-toolbar">
        {!musicMode ? <select className="field min-w-[220px]" value={libraryID} onChange={(event) => setLibraryID(event.target.value)} aria-label="选择媒体资源库" disabled={libraryState === 'loading' || importing}>
          {!libraryID ? <option value="">正在读取资源库…</option> : null}
          <option value={localSources}>本地来源</option>
          {libraries.map((library) => <option key={library.id} value={library.id}>{library.name}{library.state === 'offline' ? ' · 离线' : ''}{library.access_mode === 'read_only' ? ' · 只读' : ''}</option>)}
        </select> : null}
        <div className="media-search flex-1"><Search size={13} /><input ref={searchField} value={query} disabled={importing} onChange={(event) => setQuery(event.target.value)} onKeyDown={event => { if (event.key === 'Enter' && !event.nativeEvent.isComposing && event.keyCode !== 229) search(); }} maxLength={200} placeholder={musicMode ? (audioPurpose === 'sfx' ? '例如：转场、掌声、脚步声' : '例如：拉丁舞课堂，节拍清晰') : '搜索课程、名称或标签'} aria-label={musicMode ? '音频使用场景' : '搜索媒体资源库'} /></div>
        <button type="button" className="btn" disabled={loading || (!musicMode && !libraryID) || importing} onClick={search}><Search size={12} />{searching && !online ? '搜索中…' : musicMode ? '推荐' + audioLabel : '搜索'}</button>
        {musicMode ? <button type="button" className="btn btn-ghost" disabled={loading || importing || !onlineKeyword || query.trim() !== appliedQuery} onClick={() => { setPreferredOnly(false); setOnline(true); setSearchAttempt(value => value + 1); }}><Music2 size={12} />搜索在线{audioLabel}</button> : <button type="button" className="btn btn-ghost" disabled={loading || importing} onClick={() => { reloadLibraries(); setSearchAttempt(value => value + 1); }}><RefreshCw size={12} />刷新资源库</button>}
      </div>
      <div className="external-library-filters">
        {musicMode ? <><button type="button" data-active={audioPurpose === 'music'} aria-pressed={audioPurpose === 'music'} disabled={importing} onClick={() => pickAudioPurpose('music')}>背景音乐（BGM）</button><button type="button" data-active={audioPurpose === 'sfx'} aria-pressed={audioPurpose === 'sfx'} disabled={importing} onClick={() => pickAudioPurpose('sfx')}>音效</button></> : null}
        {!musicMode ? (['all', 'video', 'image', 'audio'] as const).map((value) => <button key={value} type="button" data-active={kind === value} aria-pressed={kind === value} disabled={importing} onClick={() => setKind(value)}>{value === 'all' ? '全部' : assetKindLabel(value)}</button>) : null}
        {!online ? <button type="button" data-active={preferredOnly} aria-pressed={preferredOnly} disabled={importing} onClick={() => { setPreferredOnly(value => !value); setPage(0); }}>只看剪辑优先</button> : <span>Openverse · {onlineKeyword}</span>}
        {!musicMode && activeLibrary ? <span>{activeLibrary.root_uri} · {activeLibrary.access_mode === 'read_only' ? '只读' : '可引用'}</span> : null}
      </div>
      {libraryError && !isLocal ? <div className="external-library-error"><UserError error={libraryError} context="读取媒体资源库" compact /></div> : null}
      {error ? <div className="external-library-error"><UserError error={error} context={online ? '搜索在线音频' : musicMode ? '推荐' + audioLabel : '媒体资源库'} compact /></div> : null}
      <div className="external-library-body">
        <div className="external-library-list" ref={list} role="group" aria-label="素材结果" aria-busy={loading}>
          {loading ? <div className="external-library-empty" role="status"><LoaderCircle className="animate-spin" size={18} />正在读取素材…</div> : null}
          {!loading && !visible.length && !error ? <div className="external-library-empty">
            <span role="status">{preferredOnly ? '没有标记为「剪辑优先」的匹配素材。' : musicMode ? (appliedQuery ? (online ? '在线' : '库内') + '暂无匹配的' + audioLabel : '填写场景后即可查找音频。') : '没有匹配素材。可以切换来源、搜索词或类型。'}</span>
            {preferredOnly || (!musicMode && (appliedQuery || kind !== 'all')) ? <button type="button" className="btn" onClick={() => {
              setPreferredOnly(false); setPage(0);
              if (!musicMode) {setQuery(''); setAppliedQuery(''); setKind('all');}
              searchField.current?.focus();
            }}>清除筛选</button> : null}
          </div> : null}
          {!loading && !error && visible.map((asset) => <button key={asset.id} type="button" className="external-library-item" data-active={selected?.id === asset.id} aria-pressed={selected?.id === asset.id} disabled={importing} onClick={() => setSelectedId(asset.id)}>
            <span className="external-library-kind">{assetIcon(asset.kind)}</span>
          <span className="min-w-0 flex-1 text-left"><strong>{asset.title || '未命名素材'}</strong><small>{asset.online ? durationLabel(asset.duration_ms) : musicMode ? asset.reasons?.join(' · ') : `${assetKindLabel(asset.kind)} · ${humanBytes(asset.bytes)} · ${durationLabel(asset.duration_ms) || (asset.kind === 'image' ? '静态素材' : '时长待读取')}`}</small><em>{!musicMode && isPreferred(asset) ? '剪辑优先 · ' : ''}{asset.license_name || '许可未声明'}</em></span>
            {selected?.id === asset.id ? <Check size={13} /> : null}
          </button>)}
        </div>
        {selected ? <div className="external-library-detail" ref={detail} role="region" aria-label="素材详情">
            <div className="external-library-preview" key={selected.id}>
              {previewUrl && selected.kind === 'video' && !previewError ? <video src={previewUrl} controls muted playsInline aria-label={selected.title} onError={() => setPreviewError('视频暂时无法播放。')} /> : null}
              {previewUrl && selected.kind === 'audio' && !previewError ? <audio key={previewUrl} src={previewUrl} controls preload="metadata" onError={() => setPreviewError('音频暂时无法播放。')} /> : null}
              {previewUrl && selected.kind === 'image' && !previewError ? <img src={previewUrl} alt={selected.title} onError={() => setPreviewError('图片暂时无法显示。')} /> : null}
              {!previewUrl && !previewError ? <div className="external-library-empty">正在读取安全预览…</div> : null}
              {previewError ? <div role="status" className="external-library-empty">{previewError}</div> : null}
            </div>
            <div className="external-library-detail-copy">
              <strong>{selected.title}</strong>
              <span>{visibleMeta.join(' · ') || '规格信息待补充'}</span>
              {selected.online ? <dl><dt>作者</dt><dd>{selected.online.author || '未标注'}</dd><dt>来源</dt><dd><a href={selected.source_url} target="_blank" rel="noreferrer">打开原作品</a></dd><dt>许可</dt><dd><a href={selected.license_url} target="_blank" rel="noreferrer">{selected.license_name || '未声明'}</a></dd></dl> : <dl><dt>来源</dt><dd>媒体资源库</dd><dt>文件</dt><dd className="break-all">{selected.path}</dd><dt>许可</dt><dd>{selected.license_name || '未声明'}</dd><dt>内容标识</dt><dd className="break-all">{selected.content_key || '按素材哈希去重'}</dd></dl>}
              {!selected.license_name ? <div className="external-library-warning"><AlertTriangle size={13} />许可未声明：可以加入项目预览，但交付门禁会继续标记风险。</div> : null}
              {importError ? <UserError error={importError} context="加入项目" compact /> : null}
              {selected.online ? <label>入库位置<select className="field" value={targetID} disabled={importing} onChange={event => setTargetID(event.target.value)}><option value="">{libraryState === 'loading' ? '正在读取资源库…' : targets.length ? '选择本地资源库' : '暂无可写的本地资源库'}</option>{targets.map(library => <option key={library.id} value={library.id}>{library.name}</option>)}</select></label> : null}
              <button type="button" className="btn btn-primary" disabled={loading || !!error || importing || Boolean(selected.online && !targetID)} onClick={() => void importSelected()}>{importing ? '正在登记到项目…' : musicMode ? (selected.online ? '入库并加入' : '加入') + trackLabel : '加入当前项目'}</button>
            </div>
        </div> : null}
      </div>
      <div className="external-library-filters" aria-label="素材分页">
        <span role="status">{loading ? '正在检索' : error ? '检索失败' : ranked.length ? `共 ${ranked.length} 项 · 第 ${page + 1} 页` : '共 0 项'}</span>
        <button type="button" disabled={loading || importing || page === 0} onClick={() => setPage(current => current - 1)}>上一页</button>
        <button type="button" disabled={loading || importing || (page + 1) * pageSize >= ranked.length} onClick={() => setPage(current => current + 1)}>下一页</button>
      </div>
    </div>
  </div>;
}
