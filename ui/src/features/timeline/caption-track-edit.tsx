import {useRef, useState} from 'react';
import {TimelineToolDialog} from './tool-dialog';
import type {CaptionAlignment, Timeline, TimelineTextStyle} from './types';

export function CaptionTrackEdit({timeline, selectedIds, busy, onClose, onApply}: {
  timeline: Timeline;
  selectedIds: string[];
  busy: boolean;
  onClose: () => void;
  onApply: (commands: Array<Record<string, unknown>>, revision: number) => Promise<boolean>;
}) {
  const tracks = timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text' && track.clips.length > 0);
  const [trackId, setTrackId] = useState(() => (tracks.find(track => track.clips.some(clip => selectedIds.includes(clip.id))) ?? tracks[0])?.id ?? '');
  const [align, setAlign] = useState<CaptionAlignment | ''>('');
  const [size, setSize] = useState('');
  const [vertical, setVertical] = useState('');
  const [strip, setStrip] = useState(false);
  const [error, setError] = useState('');
  const applying = useRef(false);
  const track = tracks.find(item => item.id === trackId);
  const editable = track && !track.locked ? track.clips.filter(clip => !clip.locked) : [];
  const fontSize = size === '' ? undefined : Number(size);
  const verticalPercent = vertical === '' ? undefined : Number(vertical);
  const valid = (fontSize === undefined || Number.isFinite(fontSize) && fontSize >= 12 && fontSize <= 200)
    && (verticalPercent === undefined || Number.isFinite(verticalPercent) && verticalPercent >= 1 && verticalPercent <= 99);
  const hasStyle = Boolean(align || fontSize !== undefined || verticalPercent !== undefined);
  const commands = editable.flatMap(clip => {
    const text = strip ? clip.text?.trimEnd().replace(/[。！？；，、：…,.!?;:]+$/u, '') : clip.text;
    const style: TimelineTextStyle = {...clip.text_style};
    if (align) style.caption_align = align;
    if (fontSize !== undefined) style.font_size = fontSize;
    if (verticalPercent !== undefined) style.position_y = verticalPercent / 100;
    const styleChanged = style.caption_align !== clip.text_style?.caption_align
      || style.font_size !== clip.text_style?.font_size || style.position_y !== clip.text_style?.position_y;
    if (text === clip.text && !styleChanged) return [];
    return [{op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, text, text_style: hasStyle ? style : clip.text_style}}];
  });

  async function apply() {
    if (busy || applying.current || !valid || !commands.length) return;
    applying.current = true;
    setError('');
    try {
      if (await onApply(commands, timeline.revision)) onClose();
      else setError('字幕修改未应用，请重新打开批量编辑后重试。');
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      applying.current = false;
    }
  }

  return <TimelineToolDialog title="整轨字幕编辑" onClose={() => {if (!applying.current) onClose();}}>
    <form className="subtitle-import" onSubmit={event => {event.preventDefault(); void apply();}}>
      <label className="timeline-task-field"><span>字幕轨道</span><select className="field" value={trackId} disabled={busy} onChange={event => setTrackId(event.target.value)}>
        {tracks.map(item => <option key={item.id} value={item.id}>{item.name || item.id} · {item.clips.length} 段</option>)}
      </select></label>
      <label className="timeline-task-field"><span>水平对齐</span><select className="field" value={align} disabled={busy} onChange={event => setAlign(event.target.value as CaptionAlignment | '')}>
        <option value="">保留原对齐</option><option value="left">左对齐</option><option value="center">居中</option><option value="right">右对齐</option>
      </select></label>
      <label className="timeline-task-field"><span>字号</span><input className="field" type="number" min={12} max={200} step="any" value={size} placeholder="保留原字号" disabled={busy} onChange={event => setSize(event.target.value)} /></label>
      <label className="timeline-task-field"><span>垂直位置（距顶部 %）</span><input className="field" type="number" min={1} max={99} step="any" value={vertical} placeholder="保留原位置" disabled={busy} onChange={event => setVertical(event.target.value)} /></label>
      <label className="subtitle-replace-options"><input type="checkbox" checked={strip} disabled={busy} onChange={event => setStrip(event.target.checked)} />去除段尾标点</label>
      <p role="status">{!tracks.length ? '没有可编辑的字幕轨道' : track?.locked ? '当前字幕轨已锁定' : `将修改 ${commands.length} 段字幕${track && track.clips.length > editable.length ? `，跳过 ${track.clips.length - editable.length} 段锁定字幕` : ''}`}</p>
      {error ? <p role="alert">{error}</p> : null}
      <div className="timeline-task-actions"><button type="button" className="btn" disabled={busy} onClick={onClose}>取消</button><button type="submit" className="btn btn-primary" disabled={busy || !valid || !commands.length}>应用到整轨</button></div>
    </form>
  </TimelineToolDialog>;
}
