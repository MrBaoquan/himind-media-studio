import {monitorClipScale} from './monitor-framing';
import {timelineFps} from './playback-clock';
import {TextInspector} from './text-panel';
import {CaptionTrackFont} from './font-picker';
import {NumberField} from './inspector-number-field';
import {ColorInspector} from './color-inspector';
import {inspectorTabs} from './lut-library';
import {planColorGradePaste, snapshotColorGrade, type StaticColorGrade} from './color-reuse';
import {normalizeSubtitleSeconds, subtitleFrameSeconds} from './subtitle-timing';
import {TextContentField} from './text-content-field';
import {transitionCutPairs, transitionEffect} from './cut-transitions';
import {useEffect, useMemo, useState, type ReactNode} from 'react';
import {Check, ChevronRight, ClipboardPaste, Copy, Download, FileAudio, FileImage, FileVideo, History, Library, ListMusic, Merge, Package, RotateCcw, PictureInPicture2, PanelTop, Scissors, Search, Sparkles, Trash2, Wand2, X} from 'lucide-react';
import {callCapability} from '../../api/capability';
import type {Artifact, HistoryEntry, SemanticHit, Timeline, TimelineClip, TimelineDiff, TimelineTrack} from './types';
import {useArtifactBlob, usePreviewBlob, useMediaDuration} from './hooks';
import {UserError} from '../../components/ui';
import {friendlyClipName, friendlyMediaLabel, humanizeQualityStatus} from '../../utils/userFacing';

function assetStatusLabel(status?: string): string {
  if (status === 'published') return '可安装';
  if (status === 'prepared') return '待发布';
  if (status === 'installed') return '已安装';
  return '状态未确认';
}

function humanSize(size?: number) {
  if (!size || size <= 0) return '—';
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}
function timecode(frame: number, fps: number) {
  const safeFps = Math.max(1, Math.round(fps || 30));
  const total = Math.max(0, Math.round(frame));
  const ff = total % safeFps;
  const seconds = Math.floor(total / safeFps);
  return `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}:${String(ff).padStart(2, '0')}`;
}
function kindLabel(kind: string) {
  if (kind.startsWith('video/')) return '视频';
  if (kind.startsWith('image/')) return '图片';
  if (kind.startsWith('audio/')) return '音频';
  if (kind.includes('subtitle')) return '字幕';
  return kind.split('/')[0] || '文件';
}
function ArtifactIcon({kind}: {kind: string}) {
  if (kind.startsWith('audio/')) return <FileAudio size={12} />;
  if (kind.startsWith('image/')) return <FileImage size={12} />;
  return <FileVideo size={12} />;
}

function formatDuration(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0) return '';
  if (seconds < 60) return `${seconds.toFixed(1)}s`;
  const whole = Math.round(seconds);
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`;
}
function MediaThumb({artifact, url}: {artifact: Artifact; url: string}) {
  if (artifact.kind.startsWith('image/') && url) return <img className="media-thumb" src={url} alt="" />;
  if (artifact.kind.startsWith('video/') && url) return <video className="media-thumb" src={url} muted preload="metadata" onLoadedMetadata={(event) => { try { event.currentTarget.currentTime = Math.min(0.15, event.currentTarget.duration || 0.15); } catch {} }} />;
  return <span className="media-thumb media-thumb-fallback"><ArtifactIcon kind={artifact.kind} /><em>{kindLabel(artifact.kind)}</em></span>;
}
function MediaLibraryItem({workspace, artifact, index, enabled, onInsert, onDragStart, proxy}: {
  proxy?: string;
  workspace: string; artifact: Artifact; index: number; enabled: boolean;
  onInsert: (artifact: Artifact) => void;
  onDragStart: (event: React.DragEvent, artifact: Artifact) => void;
}) {
  const linked = artifact.renderer === 'source-timeline';
  const registered = useArtifactBlob(workspace, artifact.artifact_id, enabled && !linked, artifact.kind);
  const preview = usePreviewBlob(workspace, proxy || '', enabled && linked && !!proxy, artifact.kind);
  const url = linked ? preview.url : registered.url;
  const probeDuration = artifact.kind.startsWith('video/') || artifact.kind.startsWith('audio/');
  const duration = useMediaDuration(probeDuration ? url : '');
  const durationLabel = duration > 0 ? formatDuration(duration) : '';
  const displayLabel = linked ? artifact.title : friendlyMediaLabel({id: artifact.artifact_id, kind: artifact.kind, title: artifact.title, index});
  return <div className="media-library-item" draggable onDragStart={(event) => onDragStart(event, artifact)} onDoubleClick={() => onInsert(artifact)} tabIndex={0} role="button" aria-label={`插入${displayLabel}`} onKeyDown={(event) => { if (event.key === 'Enter') onInsert(artifact); }}>
    <MediaThumb artifact={artifact} url={url} />
    <div className="media-library-meta"><strong>{displayLabel}</strong><span>{kindLabel(artifact.kind)} · {durationLabel ? `${durationLabel} · ` : ''}{humanSize(artifact.size)}{artifact.quality_status ? ` · ${humanizeQualityStatus(artifact.quality_status)}` : ''}</span>{artifact.path ? <details className="media-path"><summary>文件位置</summary><span>{artifact.path}</span></details> : null}</div>
    <button type="button" className="icon-btn" title="插入播放头" aria-label="插入媒体" onClick={() => onInsert(artifact)}>+</button>
  </div>;
}

export function MediaLibraryPanel({artifacts, previewPaths, workspace, onClose, onInsert, onDragStart, onSemantic, onOpenExternal, actions}: {
  previewPaths?: Record<string, string>; artifacts: Artifact[]; workspace: string; onClose: () => void; onInsert: (artifact: Artifact) => void;
  onDragStart: (event: React.DragEvent, artifact: Artifact) => void; onSemantic: (query: string) => void;
  onOpenExternal: () => void;
  actions?: ReactNode;
}) {
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [sort, setSort] = useState<'recent' | 'name' | 'kind'>('recent');
  const filtered = useMemo(() => {
    const items = artifacts.filter((artifact) => {
      const type = artifact.kind.split('/')[0] || 'other';
      if (filter !== 'all' && type !== filter) return false;
      const haystack = `${artifact.title || ''} ${artifact.artifact_id} ${artifact.kind} ${artifact.path}`.toLowerCase();
      return !query.trim() || haystack.includes(query.trim().toLowerCase());
    });
    return items.sort((left, right) => {
      if (sort === 'name') return left.artifact_id.localeCompare(right.artifact_id);
      if (sort === 'kind') return left.kind.localeCompare(right.kind);
      return String(right.created_at || '').localeCompare(String(left.created_at || ''));
    });
  }, [artifacts, filter, query, sort]);
  const groups = useMemo(() => {
    const map = new Map<string, Artifact[]>();
    for (const artifact of filtered) {
      const key = artifact.kind.split('/')[0] || 'other';
      map.set(key, [...(map.get(key) || []), artifact]);
    }
    return Array.from(map.entries());
  }, [filtered]);
  return <aside className="timeline-side-panel timeline-media-library" aria-label="媒体库">
    <div className="timeline-panel-head"><strong>媒体库</strong><span>{filtered.length}/{artifacts.length}</span><button type="button" className="btn btn-ghost h-7" data-testid="timeline-external-library-open" onClick={onOpenExternal} title="从媒体资源库添加素材"><Library size={12} />资源库</button><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭媒体库"><X size={14} /></button></div>
    <div className="media-search"><Search size={13} /><input value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter' && query.trim()) onSemantic(query.trim()); }} placeholder="搜索素材，回车按画面查找" aria-label="搜索媒体" /></div>
    <div className="media-filter-tabs">{[['all', '全部'], ['video', '视频'], ['image', '图片'], ['audio', '音频']].map(([value, label]) => <button key={value} type="button" data-active={filter === value} onClick={() => setFilter(value)}>{label}</button>)}</div>
    <div className="media-sort-row"><span>排序</span><select className="field" value={sort} onChange={(event) => setSort(event.target.value as typeof sort)} aria-label="素材排序"><option value="recent">最近</option><option value="name">名称</option><option value="kind">类型</option></select></div>
    <div className="media-library-list">
      {groups.map(([kind, items]) => <section key={kind} className="media-group"><div className="media-group-head"><span>{kindLabel(kind + '/x')}</span><span>{items.length}</span></div>
        {items.map((artifact, index) => <MediaLibraryItem proxy={previewPaths?.[artifact.artifact_id]} key={artifact.artifact_id} workspace={workspace} artifact={artifact} index={index} enabled={index < 12} onInsert={onInsert} onDragStart={onDragStart} />)}
      </section>)}
      {!filtered.length ? <div className="timeline-panel-empty">{query ? '没有匹配的素材；按回车按画面查找。' : '项目还没有素材。'}</div> : null}
    </div>
    {actions ? <div className="timeline-media-actions">{actions}</div> : null}
    <div className="media-library-foot">双击或拖拽到轨道</div>
  </aside>;
}

export function ClipInspectorPanel({clip, clipTitle, timeline, selectedIds, workspace, playhead, onClose, onUpdate, onMove, onTrim, onRetime, onSpeedCurve, onPip, onDelete, onBatch, onSeek, onApply, onPreviewColor, onEditTransition, busy = false, contextActions}: {
  clipTitle?: string;
  onPreviewColor?: () => void;
  onEditTransition?: (id: string) => void;
  clip: TimelineClip | null; timeline: Timeline; selectedIds: string[]; workspace: string; playhead: number;
  onClose: () => void; onUpdate: (patch: Partial<TimelineClip>) => void;
  onMove: (atFrame: number) => void; onTrim: (edge: 'left' | 'right', delta: number) => void;
  onRetime: (speed: number) => void; onSpeedCurve: () => void; onPip: (placementOnly?: boolean) => void; onDelete: () => void;
  onBatch: (action: 'delete' | 'ripple-delete' | 'retime-0.5' | 'retime-1' | 'retime-2' | 'warm' | 'cool') => void;
  onSeek: (frame: number) => void;
  onApply: (commands: Array<Record<string, unknown>>) => Promise<void> | void;
  busy?: boolean;
  contextActions?: Partial<Record<string, ReactNode>>;
}) {
  const [tab, setTab] = useState('clip');
  const [copiedColor, setCopiedColor] = useState<{workspace: string; grade: StaticColorGrade} | null>(null);
  const kind = timeline.tracks.find(item => item.id === clip?.track_id)?.kind;
  const tabs = inspectorTabs(kind);
  const activeTab = tabs.some(([id]) => id === tab) ? tab : tabs[0][0];
  const source = timeline.media?.find(item => item.id === clip?.media_id);
  const clipName = clipTitle || source?.uri.split(/[\\/]/).at(-1) || friendlyClipName(clip?.id ?? '', undefined, 0);
  if (!clip) return <aside className="timeline-side-panel timeline-inspector-panel" aria-label="片段属性"><div className="timeline-panel-head"><strong>片段属性</strong><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭属性"><X size={14} /></button></div><div className="timeline-panel-empty inspector-empty"><strong>选择要调整的片段</strong><p>点击时间轴中的画面、音频或字幕，查看对应的调整项。</p></div></aside>;
  const track = timeline.tracks.find((item) => item.id === clip.track_id);
  if (track?.kind === 'subtitle' && track.role === 'text') return <TextInspector key={clip.id} clip={clip} timeline={timeline} busy={busy} onClose={onClose} onUpdate={onUpdate} onMove={onMove} onTrim={onTrim} onDelete={onDelete} />;
  const transform = clip.transform || {};
  const primary = track?.kind !== 'video' || timeline.tracks.find(item => item.kind === 'video' && !item.muted && item.clips.length > 0)?.id === track.id;
  const isSubtitle = track?.kind === 'subtitle';
  const multi = selectedIds.length > 1;
  const grade = copiedColor?.workspace === workspace ? copiedColor.grade : null;
  const pastePlan = planColorGradePaste(timeline, selectedIds, grade);
  const copyInside = playhead >= clip.start_frame && playhead < clip.start_frame + clip.duration_frames;
  const fps = timelineFps(timeline.timebase);
  const cut = activeTab === 'transition' ? transitionCutPairs(timeline).find(pair => pair.right.id === clip.id) : undefined;
  const cutEdge = clip.transition_in?.alignment ? clip.transition_in : undefined;
  const fadeFrames = (edge: 'in' | 'out') => {
    const fade = edge === 'in' ? clip.transition_in : clip.transition_out;
    return fade?.type === 'fade' ? Math.max(0, Math.min(clip.duration_frames, fade.duration_frames ?? 0)) : 0;
  };
  const fadeSeconds = (frames: number) => Number((frames / fps).toFixed(6));
  const normalizeFade = (seconds: number) => fadeSeconds(Math.max(0, Math.min(clip.duration_frames, Math.round(seconds * fps))));
  const setFade = (edge: 'in' | 'out', seconds: number) => {
    const frames = Math.max(0, Math.min(clip.duration_frames, Math.round(seconds * fps)));
    if (frames === fadeFrames(edge)) return;
    onUpdate({[edge === 'in' ? 'transition_in' : 'transition_out']: frames ? {type: 'fade', duration_frames: frames} : undefined});
  };
  return <aside className="timeline-side-panel timeline-inspector-panel" aria-label="片段属性">
    <div className="timeline-panel-head"><strong>片段属性</strong><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭属性"><X size={14} /></button></div>
    <div className="inspector-object-context"><strong title={clipName}>{clipName}</strong><span>{track?.name || (kind === 'audio' ? '音频轨道' : '视频轨道')} · {(clip.duration_frames / fps).toFixed(2)} 秒</span><small>{multi ? `已选 ${selectedIds.length} 段 · 下方参数仅修改当前片段` : '修改当前片段'}{track?.locked || clip.locked ? ' · 已锁定' : ''}</small></div>
    <div className="inspector-tabs" role="tablist" aria-label="属性分类" onKeyDown={(event) => {
      const tabs = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]'));
      const index = tabs.indexOf(document.activeElement as HTMLButtonElement);
      const next = event.key === 'ArrowRight' ? (index + 1) % tabs.length : event.key === 'ArrowLeft' ? (index + tabs.length - 1) % tabs.length : event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1 : -1;
      if (next < 0) return;
      event.preventDefault(); event.stopPropagation(); tabs[next].click(); tabs[next].focus();
    }}>{tabs.map(([value, label]) => <button key={value} id={`clip-inspector-tab-${value}`} aria-controls="clip-inspector-content" type="button" role="tab" aria-selected={activeTab === value} tabIndex={activeTab === value ? 0 : -1} data-testid={`inspector-tab-${value}`} data-active={activeTab === value} onClick={() => setTab(value)}>{label}</button>)}</div>
    <fieldset id="clip-inspector-content" role="tabpanel" aria-labelledby={`clip-inspector-tab-${activeTab}`} className="inspector-scroll" disabled={busy || Boolean(track?.locked || clip.locked)}>
      {multi ? <details className="inspector-advanced inspector-multi"><summary>批量操作 · {selectedIds.length} 个片段</summary><div className="inspector-button-row"><button type="button" className="btn" onClick={() => onBatch('retime-0.5')}>批量 0.5×</button><button type="button" className="btn" onClick={() => onBatch('retime-1')}>批量 1×</button><button type="button" className="btn" onClick={() => onBatch('retime-2')}>批量 2×</button><button type="button" className="btn" onClick={() => onBatch('delete')}>删除所选</button><button type="button" className="btn" onClick={() => onBatch('ripple-delete')}>波纹删除所选</button></div></details> : null}
      {activeTab === 'clip' ? <div className="inspector-section"><div className="inspector-section-title">片段</div><dl className="inspector-kv"><dt>轨道</dt><dd>{track?.name || (track?.kind === 'audio' ? '音频轨道' : '视频轨道')}</dd><dt>入点</dt><dd>{timecode(clip.start_frame, timelineFps(timeline.timebase))}</dd><dt>时长</dt><dd>{clip.duration_frames}f · {(clip.duration_frames / timelineFps(timeline.timebase)).toFixed(2)}s</dd><dt>源区间</dt><dd>{clip.source_in_frame ?? 0}–{clip.source_out_frame ?? 0}f</dd><dt>媒体</dt><dd className="truncate">{clip.media_id ? friendlyMediaLabel({id: clip.media_id, kind: track?.kind}) : '文字轨道'}</dd><dt>速度</dt><dd>{clip.speed ?? 1}×</dd></dl>
        <div className="inspector-grid"><NumberField label="开始帧" value={clip.start_frame} step={1} onCommit={(value) => onMove(Math.max(0, Math.round(value)))} testId="inspector-start-frame" /><NumberField label="时长帧" value={clip.duration_frames} step={1} onCommit={(value) => { const next = Math.max(1, Math.round(value)); if (next !== clip.duration_frames) onTrim('right', next - clip.duration_frames); }} testId="inspector-duration-frame" /></div>
        {isSubtitle ? <TextContentField value={clip.text || ''} label="字幕文本" disabled={Boolean(track?.locked || clip.locked)} onCommit={text => onUpdate({text})} /> : null}
        <div className="inspector-actions"><button type="button" className="btn" disabled={busy || clip.locked || track?.locked || track?.muted || track?.kind !== 'video'} onClick={() => onPip(false)}>添加画中画副本</button><button type="button" className="btn" onClick={() => onSeek(clip.start_frame)}>定位播放头</button><button type="button" className="btn btn-danger" title="删除所选片段，保留空隙（Delete）" onClick={onDelete}>删除片段</button></div>
        {isSubtitle ? <div className="inspector-hint">字幕与文稿双向联动：在“文稿”页签改字，会写回同一片段。</div> : null}
      </div> : null}
      {activeTab === 'transform' ? <div className="inspector-section"><div className="inspector-section-title">变换</div><div className="inspector-grid"><NumberField label="缩放" value={monitorClipScale(transform, primary)} min={primary ? 0.05 : 0.001} max={4} step={0.01} onCommit={(value) => onUpdate({transform: {...transform, scale: value}})} /><NumberField label={primary ? '水平裁切' : '水平位置'} value={Number(transform.position_x ?? 0)} onCommit={(value) => onUpdate({transform: {...transform, position_x: value}})} /><NumberField label={primary ? '垂直裁切' : '垂直位置'} value={Number(transform.position_y ?? 0)} onCommit={(value) => onUpdate({transform: {...transform, position_y: value}})} /><NumberField label="旋转" value={Number(transform.rotation ?? 0)} suffix="°" onCommit={(value) => onUpdate({transform: {...transform, rotation: value}})} /><NumberField label="不透明度" value={Number(clip.opacity ?? 1)} min={0} max={1} step={0.05} onCommit={(value) => onUpdate({opacity: value})} /></div>{primary ? <label className="inspector-field inspector-field-block"><span>适配</span><select className="field" value={transform.fit || 'cover'} onChange={(event) => onUpdate({transform: {...transform, fit: event.target.value}})}><option value="cover">填充画面</option><option value="contain">完整入画</option></select></label> : null}<div className="inspector-button-row"><button type="button" className="icon-btn" title="重置变换" aria-label="重置变换" disabled={busy || clip.locked || track?.locked} onClick={() => onUpdate({transform: {scale: primary ? 1 : .35, fit: 'cover', position_x: 0, position_y: 0, rotation: 0}})}><RotateCcw size={14} /></button>{primary ? <button type="button" className="icon-btn" title="添加画中画副本" aria-label="添加画中画副本" disabled={busy || clip.locked || track?.locked || track?.muted || track?.kind !== 'video'} onClick={() => onPip(false)}><PictureInPicture2 size={14} /></button> : <button type="button" className="icon-btn" title="定位到右上角" aria-label="定位到右上角" disabled={busy || clip.locked || track?.locked || track?.muted} onClick={() => onPip(true)}><PanelTop size={14} /></button>}</div></div> : null}
      {activeTab === 'speed' ? <div className="inspector-section"><div className="inspector-section-title">速度</div><div className="inspector-button-row"><button type="button" className="btn" onClick={() => onRetime(0.5)}>0.5×</button><button type="button" className="btn" onClick={() => onRetime(1)}>1×</button><button type="button" className="btn" onClick={() => onRetime(2)}>2×</button><button type="button" className="btn" onClick={onSpeedCurve}>速度曲线</button></div><NumberField label="自定义速度" value={Number(clip.speed ?? 1)} min={0.25} max={4} step={0.05} suffix="×" onCommit={onRetime} /><div className="inspector-hint">变速会按源区间重算时长；开启 ripple 时后续片段跟随。</div></div> : null}
      {activeTab === 'audio' ? <div className="inspector-section">
        <div className="inspector-section-heading"><span className="inspector-section-title">音频</span><button type="button" className="icon-btn" aria-label="重置音量" title="重置音量为 0 dB" disabled={!Number(clip.volume_db ?? 0)} onClick={() => onUpdate({volume_db: 0})}><RotateCcw size={13} /></button></div>
        <NumberField label="音量" value={Number(clip.volume_db ?? 0)} min={-60} max={12} step={0.5} suffix="dB" onCommit={(value) => onUpdate({volume_db: value})} />
        <div className="inspector-section-heading"><span className="inspector-section-title">淡入淡出</span><button type="button" className="icon-btn" aria-label="清除音频淡入淡出" title="清除音频淡入淡出" disabled={!fadeFrames('in') && !fadeFrames('out')} onClick={() => onUpdate({transition_in: undefined, transition_out: undefined})}><RotateCcw size={13} /></button></div>
        <div className="inspector-grid"><NumberField label="淡入时长" value={fadeSeconds(fadeFrames('in'))} min={0} max={fadeSeconds(clip.duration_frames)} step={0.01} suffix="s" normalize={normalizeFade} onCommit={(value) => setFade('in', value)} /><NumberField label="淡出时长" value={fadeSeconds(fadeFrames('out'))} min={0} max={fadeSeconds(clip.duration_frames)} step={0.01} suffix="s" normalize={normalizeFade} onCommit={(value) => setFade('out', value)} /></div>
        <div className="inspector-hint">按工程帧率对齐；0 表示无淡变。</div>
      </div> : null}
      {activeTab === 'color' ? <ColorInspector key={clip.id} workspace={workspace} clip={clip} playhead={playhead} disabled={busy || Boolean(track?.locked || clip.locked)} onUpdate={onUpdate} onSeek={onSeek} onPreview={onPreviewColor}
        reuseActions={<><button type="button" className="icon-btn" aria-label="复制当前调色" title={!copyInside ? '将播放头移入片段后复制当前调色' : '复制当前帧调色，不复制动画'} disabled={busy || track?.kind !== 'video' || !copyInside} onClick={() => setCopiedColor({workspace, grade: snapshotColorGrade(clip, playhead)})}><Copy size={13} /></button>
          <button type="button" className="icon-btn" aria-label="粘贴静态调色" title={pastePlan.reason || `粘贴到 ${selectedIds.length} 个画面片段，替换其颜色动画`} disabled={busy || Boolean(pastePlan.reason)} onClick={() => onApply(pastePlan.commands)}><ClipboardPaste size={13} /></button></>}
        reuseHint={grade ? <p className="inspector-hint" role="status">{pastePlan.reason || `粘贴到 ${selectedIds.length} 个画面片段，替换颜色动画；可撤销。`}</p> : null} /> : null}
      {activeTab === 'transition' ? <div className="inspector-section">
        <div className="inspector-section-title">转场</div>
        <dl className="inspector-kv"><dt>片头</dt><dd>{cutEdge ? `${transitionEffect(cutEdge.type).label} · ${cutEdge.duration_frames} 帧${cut?.left.id === cutEdge.from_clip_id ? '' : ' · 切点已改变'}` : clip.transition_in ? `淡入 · ${clip.transition_in.duration_frames ?? 0} 帧` : '无'}</dd><dt>片尾</dt><dd>{clip.transition_out ? `淡出 · ${clip.transition_out.duration_frames ?? 0} 帧` : '无'}</dd></dl>
        <div className="inspector-button-row">
          {cut && onEditTransition && <button type="button" className="btn" disabled={Boolean(cut.left.locked)} onClick={() => onEditTransition(clip.id)}>编辑转场…</button>}
          {!cut && !cutEdge && <button type="button" className="btn" onClick={() => onUpdate({transition_in: {type: 'fade', duration_frames: Math.min(10, clip.duration_frames)}})}>片头淡入</button>}
          <button type="button" className="btn" onClick={() => onUpdate({transition_out: {type: 'fade', duration_frames: Math.min(10, clip.duration_frames)}})}>片尾淡出</button>
          <button type="button" className="btn" disabled={!clip.transition_in && !clip.transition_out} onClick={() => onUpdate({transition_in: undefined, transition_out: undefined})}>清除转场</button>
        </div>
      </div> : null}
      {contextActions?.[activeTab]}
    </fieldset>
  </aside>;
}

export function HistoryPanel({entries, currentRevision, diff, onCompare, onRestore, onClose}: {
  entries: HistoryEntry[]; currentRevision: number; diff: TimelineDiff | null;
  onCompare: (entry: HistoryEntry) => void; onRestore: (entry: HistoryEntry) => void; onClose: () => void;
}) {
  const [active, setActive] = useState('');
  return <aside className="timeline-side-panel timeline-history-panel" aria-label="编辑历史">
    <div className="timeline-panel-head"><strong>历史与版本</strong><span>第 {currentRevision} 版</span><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭历史"><X size={14} /></button></div>
    <div className="history-scroll">
      {entries.length ? entries.slice().reverse().map((entry) => <div key={entry.id} className="history-item" data-active={active === entry.id}>
        <button type="button" className="history-main" onClick={() => { setActive(entry.id); onCompare(entry); }}>
          <span className="history-revision">第 {entry.revision} 版</span>
          <span className="history-label">{entry.label}</span>
          <span className="history-time">{new Date(entry.createdAt).toLocaleTimeString()}</span>
        </button>
        <button type="button" className="btn h-6" onClick={() => onRestore(entry)}>恢复</button>
      </div>) : <div className="timeline-panel-empty">还没有可比较的历史版本。每次修改或拖动都会记录快照。</div>}
    </div>
    {diff ? <div className="history-diff">
      <div className="inspector-section-title">第 {diff.from_revision} 版 → 第 {diff.to_revision} 版</div>
      <div className="history-diff-summary"><span className="diff-added">+{diff.summary.added}</span><span className="diff-removed">−{diff.summary.removed}</span><span className="diff-changed">~{diff.summary.changed}</span></div>
      <div className="history-diff-items">
        {diff.added.map((item, index) => <span key={`a-${item.clip_id}`} className="diff-chip diff-added">+ {friendlyClipName(item.clip_id, undefined, index)}</span>)}
        {diff.removed.map((item, index) => <span key={`r-${item.clip_id}`} className="diff-chip diff-removed">− {friendlyClipName(item.clip_id, undefined, index)}</span>)}
        {diff.changed.map((item, index) => <span key={`c-${item.clip_id}`} className="diff-chip diff-changed">~ {friendlyClipName(item.clip_id, undefined, index)}</span>)}
      </div>
    </div> : <div className="history-foot">选择任一历史版本查看差异。</div>}
  </aside>;
}

export function TranscriptPanel({timeline, selectedIds, busy = false, onClose, onSeek, onSelect, onUpdateText, onUpdateTiming, onUpdateFont, onTrackEdit, onSplit, onMerge, actions}: {
  actions?: ReactNode;
  timeline: Timeline; selectedIds: string[]; busy?: boolean; onClose: () => void; onSeek: (frame: number) => void;
  onSelect: (id: string) => void; onUpdateText: (clip: TimelineClip, text: string) => void;
  onUpdateTiming: (clip: TimelineClip, startFrame: number, durationFrames: number) => void;
  onUpdateFont: (trackId: string, family: string) => void;
  onTrackEdit: () => void;
  onSplit: (clipId: string) => void; onMerge: (clipId: string) => void;
}) {
  const [query, setQuery] = useState('');
  const subtitleTracks = timeline.tracks.filter((track) => track.kind === 'subtitle' && track.role !== 'text');
  const fps = timelineFps(timeline.timebase);
  const seconds = (frame: number) => subtitleFrameSeconds(frame, fps);
  const normalize = (value: number) => normalizeSubtitleSeconds(value, fps);
  const clips = subtitleTracks.flatMap((track) => track.clips.map((clip) => ({clip, track}))).sort((left, right) => left.clip.start_frame - right.clip.start_frame);
  const filtered = clips.filter(({clip}) => !query.trim() || (clip.text || '').toLowerCase().includes(query.trim().toLowerCase()));
  return <aside className="timeline-side-panel timeline-transcript-panel" aria-label="文稿">
    <div className="timeline-panel-head"><strong>文稿 / 字幕</strong><span>{clips.length}</span><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭文稿"><X size={14} /></button></div>
    <div className="timeline-text-actions">{actions}<button type="button" className="btn" disabled={busy || !clips.length} onClick={onTrackEdit}>整轨编辑</button></div>
    <CaptionTrackFont timeline={timeline} selectedIds={selectedIds} busy={busy} onChange={onUpdateFont} />
    <div className="media-search"><Search size={13} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="搜索文稿" aria-label="搜索文稿" /></div>
    <div className="transcript-list">
      {filtered.map(({clip, track}) => <div key={clip.id} className="transcript-item" data-active={selectedIds.includes(clip.id)}>
        <div className="transcript-timing-row">
          <button type="button" className="transcript-time" onClick={() => { onSelect(clip.id); onSeek(clip.start_frame); }}>{timecode(clip.start_frame, timelineFps(timeline.timebase))}<span>{track.id}</span></button>
          <NumberField label="开始" ariaLabel={`字幕开始 ${clip.id}`} value={seconds(clip.start_frame)} min={0} max={seconds(Math.max(0, timeline.duration_frames - clip.duration_frames))} step={1 / fps} normalize={normalize} suffix="s" disabled={busy || Boolean(track.locked || clip.locked)} onCommit={value => onUpdateTiming(clip, Math.round(value * fps), clip.duration_frames)} />
          <NumberField label="结束" ariaLabel={`字幕结束 ${clip.id}`} value={seconds(clip.start_frame + clip.duration_frames)} min={seconds(clip.start_frame + 1)} max={seconds(timeline.duration_frames)} step={1 / fps} normalize={normalize} suffix="s" disabled={busy || Boolean(track.locked || clip.locked)} onCommit={value => onUpdateTiming(clip, clip.start_frame, Math.round(value * fps) - clip.start_frame)} />
        </div>
        <TextContentField value={clip.text || ''} label="字幕文本" ariaLabel={`编辑字幕 ${clip.id}`} inputClassName="transcript-text" showHint={false} disabled={busy || Boolean(track.locked || clip.locked)} onCommit={text => onUpdateText(clip, text)} />
        <div className="subtitle-edit-actions" role="group" aria-label={`字幕操作 ${clip.id}`}>
          <button type="button" className="text-icon-control" aria-label={`拆分字幕 ${clip.id}`} title="在播放头拆分字幕" disabled={busy || Boolean(track.locked || clip.locked)} onClick={() => onSplit(clip.id)}><Scissors size={15} /></button>
          <button type="button" className="text-icon-control" aria-label={`合并字幕 ${clip.id}`} title="与下一条字幕合并" disabled={busy || Boolean(track.locked || clip.locked)} onClick={() => onMerge(clip.id)}><Merge size={15} /></button>
        </div>
      </div>)}
      {!filtered.length ? <div className="timeline-panel-empty">没有字幕片段。从素材区导入项目字幕。</div> : null}
    </div>
    <div className="media-library-foot"><ListMusic size={11} /> 时间按 Enter 确认 · 文字按 Ctrl+Enter · Esc 取消</div>
  </aside>;
}

export function AssetBrowserPanel({workspace, onClose, onApplyTemplate, onToast}: {
  workspace: string; onClose: () => void; onApplyTemplate: (templateId: string) => void; onToast: (message: string) => void;
}) {
  const [tab, setTab] = useState<'templates' | 'assets'>('templates');
  const [templates, setTemplates] = useState<any[]>([]);
  const [assets, setAssets] = useState<any[]>([]);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function load() {
    setBusy(true); setError('');
    try {
      const templateResult = await callCapability<any>('media.workbench.timeline.templates.list', {});
      setTemplates(templateResult?.templates ?? []);
      const assetResult = await callCapability<any>('media.workbench.asset.market.list', {workspace_root: workspace});
      setAssets(assetResult?.assets ?? []);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  useEffect(() => { void load(); }, [workspace]);
  async function install(asset: any) {
    if (asset.status !== 'published') { onToast?.(`${asset.name || asset.id} 当前状态为 ${asset.status}，尚不可安装`); return; }
    setBusy(true); setError('');
    try {
      await callCapability('media.workbench.asset.market.install', {workspace_root: workspace, pack_id: asset.id, version: asset.version});
      onToast?.('素材包已安装');
      await load();
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  const templateMatches = templates.filter((item) => !query.trim() || `${item.name} ${item.description} ${(item.tags || []).join(' ')}`.toLowerCase().includes(query.trim().toLowerCase()));
  const assetMatches = assets.filter((item) => !query.trim() || `${item.name} ${item.id} ${(item.tags || []).join(' ')}`.toLowerCase().includes(query.trim().toLowerCase()));
  return <aside className="timeline-side-panel timeline-asset-panel" aria-label="素材市场">
    <div className="timeline-panel-head"><strong>素材市场</strong><span>{templates.length + assets.length}</span><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭市场"><X size={14} /></button></div>
    <div className="media-filter-tabs"><button type="button" data-active={tab === 'templates'} onClick={() => setTab('templates')}>剪辑模板</button><button type="button" data-active={tab === 'assets'} onClick={() => setTab('assets')}>素材包</button></div>
    <div className="media-search"><Search size={13} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="搜索模板、风格或素材包" aria-label="搜索市场" /></div>
    <div className="asset-browser-list">
      <UserError error={error} context="素材市场" compact />
      {tab === 'templates' ? templateMatches.map((template) => <div key={template.id} className="asset-card">
        <div className="asset-card-head"><strong>{template.name || template.id}</strong><span className="badge">{template.slots?.length ?? 0} 个可替换片段</span></div>
        <p>{template.description || '无描述'}</p>
        <div className="asset-tags">{(template.tags || []).map((tag: string) => <span key={tag}>{tag}</span>)}</div>
        <button type="button" className="btn btn-primary h-7" onClick={() => onApplyTemplate(template.id)}>套用模板</button>
      </div>) : assetMatches.map((asset) => <div key={asset.id} className="asset-card">
        <div className="asset-card-head"><strong>{asset.name || asset.id}</strong><span className="badge">{asset.version}</span></div>
        <p>{assetStatusLabel(asset.status)} · {asset.license || '许可未声明'}</p>
        <div className="asset-tags">{(asset.tags || []).map((tag: string) => <span key={tag}>{tag}</span>)}</div>
        <div className="asset-card-foot"><span>{humanSize(asset.file_size)}</span>{asset.installed ? <span className="badge" style={{color: 'var(--ok)'}}><Check size={10} /> 已安装 {asset.installed_version}</span> : <button type="button" className="btn h-7" disabled={busy || asset.status !== 'published'} onClick={() => void install(asset)}><Download size={11} /> 安装</button>}</div>
      </div>)}
      {!busy && !templateMatches.length && tab === 'templates' ? <div className="timeline-panel-empty">没有匹配模板。</div> : null}
      {!busy && !assetMatches.length && tab === 'assets' ? <div className="timeline-panel-empty">没有匹配素材包。</div> : null}
      {busy ? <div className="timeline-panel-empty">正在读取市场…</div> : null}
    </div>
  </aside>;
}

export function DiffPanel({diff, onApply, onDiscard, onClose}: {
  diff: TimelineDiff; onApply: (selected: Set<string>) => void; onDiscard: () => void; onClose: () => void;
}) {
  const [selected, setSelected] = useState<Set<string>>(() => new Set([...diff.added, ...diff.changed].map((item) => item.clip_id)));
  function toggle(id: string) {
    setSelected((current) => { const next = new Set(current); if (next.has(id)) next.delete(id); else next.add(id); return next; });
  }
  return <div className="timeline-modal-backdrop" onClick={onClose}>
    <div className="timeline-diff-panel" onClick={(event) => event.stopPropagation()} role="dialog" aria-label="修改预览">
      <div className="timeline-panel-head"><strong>修改预览</strong><span>第 {diff.from_revision} 版 → 第 {diff.to_revision} 版</span><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭预览"><X size={14} /></button></div>
      <div className="diff-summary-bar"><span className="diff-added">新增 {diff.summary.added}</span><span className="diff-removed">删除 {diff.summary.removed}</span><span className="diff-changed">修改 {diff.summary.changed}</span></div>
      <div className="diff-columns">
        {([['added', '新增', diff.added], ['changed', '修改', diff.changed], ['removed', '删除', diff.removed]] as const).map(([kind, label, items]) => <div key={kind} className="diff-column">
          <div className="inspector-section-title">{label} · {items.length}</div>
          {items.length ? items.map((item, index) => <label key={`${kind}-${item.clip_id}`} className={`diff-row diff-${kind}`}><input type="checkbox" checked={selected.has(item.clip_id)} onChange={() => toggle(item.clip_id)} /><span>{friendlyClipName(item.clip_id, undefined, index)}</span><em>{item.track_id.startsWith('audio') ? '音频轨道' : '视频轨道'}</em></label>) : <div className="diff-empty">无</div>}
        </div>)}
      </div>
      <div className="diff-foot"><span>默认选中新增与修改项；取消勾选可局部应用。</span><button type="button" className="btn" onClick={onDiscard}>放弃修改</button><button type="button" className="btn btn-primary" disabled={!selected.size} onClick={() => onApply(selected)}>应用选中 {selected.size}</button></div>
    </div>
  </div>;
}

export function SemanticPanel({workspace, timeline, mediaPaths, initialQuery, onClose, onSeek, onSelect}: {
  workspace: string; timeline: Timeline; mediaPaths: Record<string, string>; initialQuery: string;
  onClose: () => void; onSeek: (frame: number) => void; onSelect: (id: string) => void;
}) {
  const [query, setQuery] = useState(initialQuery);
  const [hits, setHits] = useState<SemanticHit[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function search(next = query) {
    if (!next.trim()) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.semantic-search', {workspace_root: workspace, timeline, media_paths: mediaPaths, query: next, limit: 30});
      setHits(result?.hits ?? []);
    } catch (err) { setError(err instanceof Error ? err.message : String(err)); }
    finally { setBusy(false); }
  }
  useEffect(() => { void search(initialQuery); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, []);
  return <aside className="timeline-side-panel timeline-semantic-panel" aria-label="画面搜索">
    <div className="timeline-panel-head"><strong>画面搜索</strong><span>{hits.length}</span><button type="button" className="icon-btn" onClick={onClose} aria-label="关闭检索"><X size={14} /></button></div>
    <div className="media-search"><Sparkles size={13} /><input value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') void search(); }} placeholder="例如：找讨论磁场的镜头" aria-label="按画面查找" /><button type="button" className="btn h-6" disabled={busy || !query.trim()} onClick={() => void search()}>检索</button></div>
    <UserError error={error} context="画面搜索" compact />
    <div className="semantic-list">
      {hits.map((hit, index) => <button key={`${hit.kind}-${hit.clip_id || hit.media_id}-${index}`} type="button" className="semantic-hit" onClick={() => { if (hit.clip_id) { onSelect(hit.clip_id); onSeek(hit.start_frame || 0); } }}>
        <span className="semantic-score">{hit.score.toFixed(1)}</span>
        <span className="semantic-main"><strong>{hit.kind === 'clip' && hit.clip_id ? friendlyClipName(hit.clip_id, undefined, index) : friendlyMediaLabel({id: hit.media_id, index})}</strong><em>{hit.reason}</em><span>{hit.kind === 'clip' ? `${timecode(hit.start_frame || 0, timelineFps(timeline.timebase))} · 视频轨道` : '素材'}</span></span>
        <ChevronRight size={12} />
      </button>)}
      {!busy && !hits.length ? <div className="timeline-panel-empty">输入自然语言查找素材或片段。结果会定位到播放头。</div> : null}
      {busy ? <div className="timeline-panel-empty">正在检索…</div> : null}
    </div>
  </aside>;
}
