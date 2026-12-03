import {useRef, useState} from 'react';
import {TimelineToolDialog} from './tool-dialog';
import {planSubtitleReplace, type SubtitleReplacePlan} from './subtitle-replace';
import {timelineTimecode as timecode, timelineFps} from './playback-clock';
import type {Timeline} from './types';

export function SubtitleReplaceDialog({timeline, selectedIds, busy, onClose, onApply}: {
  timeline: Timeline; selectedIds: string[]; busy: boolean; onClose: () => void;
  onApply: (commands: Array<Record<string, unknown>>, revision: number) => Promise<boolean>;
}) {
  const tracks = timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text');
  const initial = tracks.find(track => track.clips.some(clip => selectedIds.includes(clip.id))) || tracks[0];
  const [trackId, setTrackId] = useState(initial?.id || ''), [allTracks, setAllTracks] = useState(false);
  const [query, setQuery] = useState(''), [replacement, setReplacement] = useState(''), [caseSensitive, setCaseSensitive] = useState(true);
  const [preview, setPreview] = useState<SubtitleReplacePlan | null>(null), [error, setError] = useState(''), [applying, setApplying] = useState(false);
  const inFlight = useRef(false);
  const pending = busy || applying;
  const stale = Boolean(preview && preview.revision !== timeline.revision);
  function invalidate() {setPreview(null); setError('');}
  function prepare() {
    setError('');
    try {setPreview(planSubtitleReplace(timeline, {query, replacement, trackId: allTracks ? null : trackId, caseSensitive}));}
    catch (err) {setPreview(null); setError(err instanceof Error ? err.message : String(err));}
  }
  async function apply() {
    if (!preview?.commands.length || preview.error || stale || inFlight.current) return;
    inFlight.current = true; setApplying(true); setError('');
    try {
      if (await onApply(preview.commands, preview.revision)) onClose();
      else setError('替换没有完成，已有字幕已保留。请重新预览后重试。');
    } catch {setError('替换没有完成，请重新预览后重试。');}
    finally {inFlight.current = false; setApplying(false);}
  }
  return <TimelineToolDialog title="字幕查找替换" onClose={() => {if (!inFlight.current && !busy) onClose();}}>
    <div className="subtitle-import subtitle-replace" aria-busy={pending}>
      <label className="timeline-task-field"><span>查找</span><input className="field" aria-label="查找文本" value={query} maxLength={2000} disabled={pending} onChange={event => {setQuery(event.target.value); invalidate();}} /></label>
      <label className="timeline-task-field"><span>替换为</span><input className="field" aria-label="替换文本" value={replacement} maxLength={10000} disabled={pending} onChange={event => {setReplacement(event.target.value); invalidate();}} /></label>
      <label className="timeline-task-field"><span>范围</span><select className="field" aria-label="替换范围" value={allTracks ? '__all__' : trackId} disabled={pending} onChange={event => {setAllTracks(event.target.value === '__all__'); if (event.target.value !== '__all__') setTrackId(event.target.value); invalidate();}}>
        {tracks.map(track => <option key={track.id} value={track.id}>{track.name || `字幕轨道 ${track.id}`}</option>)}<option value="__all__">全部字幕轨道</option>
      </select></label>
      <label className="subtitle-replace-options"><input type="checkbox" checked={caseSensitive} disabled={pending} onChange={event => {setCaseSensitive(event.target.checked); invalidate();}} />区分大小写</label>
      <p>按原文查找，保留字幕时间。范围包含隐藏轨道；锁定字幕跳过。</p>
      {error || preview?.error || stale ? <p className="subtitle-import-error" role="alert">{error || preview?.error || '字幕已有更新，请重新预览替换。'}</p> : null}
      {preview ? <section className="subtitle-import-preview" aria-label="字幕替换预览">
        <strong>将修改 {preview.changes.length} 条字幕 · {preview.occurrences} 处替换</strong>
        {preview.locked ? <p>{preview.locked} 条锁定字幕已跳过。</p> : null}
        {!preview.changes.length ? <p>{preview.locked ? '匹配的字幕均已锁定。' : '没有需要替换的字幕，请调整查找或替换文本。'}</p> : null}
        <ol>{preview.changes.slice(0, 20).map(change => <li key={change.clipId}><span>{change.trackId} · {timecode(change.startFrame, timelineFps(timeline.timebase))}</span><dl className="subtitle-replace-diff"><dt>原文</dt><dd>{change.before}</dd><dt>替换后</dt><dd>{change.after || '（空）'}</dd></dl></li>)}</ol>
        {preview.changes.length > 20 ? <p>显示前 20 条，应用包含全部 {preview.changes.length} 条。</p> : null}
      </section> : null}
      <div className="timeline-task-actions"><button type="button" className="btn" disabled={pending} onClick={onClose}>取消</button><button type="button" className="btn" disabled={pending} onClick={prepare}>预览替换</button><button type="button" className="btn btn-primary" disabled={pending || stale || !preview?.commands.length || Boolean(preview.error)} onClick={() => void apply()}>{pending ? '应用中…' : '应用替换'}</button></div>
    </div>
  </TimelineToolDialog>;
}
