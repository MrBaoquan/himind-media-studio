import {useEffect, useMemo, useRef, useState} from 'react';
import {FileUp} from 'lucide-react';
import {TimelineToolDialog} from './tool-dialog';
import {parseSrt, planSubtitleImport, subtitleImportBytes, type SubtitleCue} from './subtitle-import';
import type {Timeline} from './types';

export function SubtitleImportDialog({timeline, busy, onClose, onLoadProject, onApply}: {
  timeline: Timeline; busy: boolean; onClose: () => void;
  onLoadProject: () => Promise<SubtitleCue[]>;
  onApply: (cues: SubtitleCue[]) => Promise<boolean>;
}) {
  const [source, setSource] = useState<'srt' | 'project'>('srt');
  const [raw, setRaw] = useState(''), [fileName, setFileName] = useState('');
  const [cues, setCues] = useState<SubtitleCue[] | null>(null);
  const [error, setError] = useState(''), [loading, setLoading] = useState(false);
  const generation = useRef(0), fileInput = useRef<HTMLInputElement>(null);
  useEffect(() => () => {generation.current++;}, []);
  const preview = useMemo(() => {
    if (!cues) return {plan: null, error: ''};
    try {return {plan: planSubtitleImport(timeline, cues, 'preview'), error: ''};}
    catch (err) {return {plan: null, error: err instanceof Error ? err.message : String(err)};}
  }, [timeline, cues]);
  function changeSource(next: 'srt' | 'project') {
    generation.current++; setLoading(false); setSource(next); setCues(null); setError('');
  }
  async function readFile(file?: File) {
    if (!file) return;
    const request = ++generation.current;
    setLoading(true); setCues(null); setError(''); setFileName(''); setRaw('');
    try {
      if (!/\.srt$/i.test(file.name)) throw new Error('请选择 .srt 字幕文件。');
      if (file.size > subtitleImportBytes) throw new Error('字幕文件不能超过 2 MB。');
      const text = new TextDecoder('utf-8', {fatal: true}).decode(await file.arrayBuffer());
      if (request === generation.current) {setRaw(text); setFileName(file.name);}
    } catch (err) {
      if (request === generation.current) setError(err instanceof TypeError ? '无法读取 UTF-8 字幕，请将文件另存为 UTF-8 后重试。' : err instanceof Error ? err.message : String(err));
    } finally {if (request === generation.current) setLoading(false);}
  }
  async function prepare() {
    const request = ++generation.current;
    setError(''); setCues(null); setLoading(true);
    try {
      const next = source === 'srt' ? parseSrt(raw) : await onLoadProject();
      if (request === generation.current) setCues(next);
    } catch (err) {if (request === generation.current) setError(err instanceof Error ? err.message : String(err));}
    finally {if (request === generation.current) setLoading(false);}
  }
  const pending = loading || busy;
  return <TimelineToolDialog title="导入字幕" onClose={() => {if (!busy) onClose();}}>
    <div className="subtitle-import" aria-busy={pending}>
      <div className="media-filter-tabs" aria-label="字幕来源">
        <button type="button" disabled={pending} data-active={source === 'srt'} aria-pressed={source === 'srt'} onClick={() => changeSource('srt')}>SRT 文件</button>
        <button type="button" disabled={pending} data-active={source === 'project'} aria-pressed={source === 'project'} onClick={() => changeSource('project')}>项目字幕</button>
      </div>
      {source === 'srt' ? <>
        <div className="subtitle-import-file"><input ref={fileInput} type="file" accept=".srt" hidden onChange={event => {void readFile(event.target.files?.[0]); event.target.value = '';}} />
          <button type="button" className="btn" disabled={pending} onClick={() => fileInput.current?.click()}><FileUp size={14} />选择 SRT 文件</button><span>{fileName || 'UTF-8 · 最大 2 MB'}</span></div>
        <label className="timeline-task-field"><span>SRT 内容</span><textarea className="field subtitle-import-source" aria-label="SRT 内容" placeholder="粘贴含时间码的 SRT 字幕…" disabled={pending} value={raw} maxLength={subtitleImportBytes} onChange={event => {generation.current++; setRaw(event.target.value); setFileName(''); setCues(null); setError('');}} /></label>
      </> : <p>读取当前项目的台词字幕，确认后加入时间轴。</p>}
      <p className="subtitle-import-hint">按序列时间码新增字幕轨道，保留已有内容。重叠字幕会分轨；SRT 样式标签转为纯文本。</p>
      {error || preview.error ? <p className="subtitle-import-error" role="alert">{error || preview.error}</p> : null}
      {preview.plan ? <section className="subtitle-import-preview" aria-label="字幕导入预览">
        <strong>{preview.plan.clips.length} 条字幕 · 新增 {preview.plan.trackIds.length} 条轨道</strong>
        <ol>{preview.plan.clips.slice(0, 50).map(clip => <li key={clip.id}><span>{(clip.start_frame * timeline.timebase.den / timeline.timebase.num).toFixed(3)}s → {((clip.start_frame + clip.duration_frames) * timeline.timebase.den / timeline.timebase.num).toFixed(3)}s · {clip.start_frame}–{clip.start_frame + clip.duration_frames}f</span><p>{clip.text}</p></li>)}</ol>
        {preview.plan.clips.length > 50 ? <p>预览显示前 50 条，导入包含全部 {preview.plan.clips.length} 条。</p> : null}
      </section> : null}
      <div className="timeline-task-actions">
        <button type="button" className="btn" disabled={busy} onClick={onClose}>取消</button>
        <button type="button" className="btn" disabled={pending} onClick={() => void prepare()}>{loading ? '读取中…' : source === 'srt' ? '预览字幕' : '载入项目字幕'}</button>
        <button type="button" className="btn btn-primary" disabled={pending || !preview.plan} onClick={async () => {if (!cues) return; if (await onApply(cues)) onClose(); else setError('字幕未能加入时间轴，请重试；已有内容已保留。');}}>{busy ? '导入中…' : '添加到时间轴'}</button>
      </div>
    </div>
  </TimelineToolDialog>;
}
