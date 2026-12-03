import {AlignCenterVertical, AlignEndVertical, AlignStartVertical, Bold, Plus, RotateCcw, Trash2, Type, X} from 'lucide-react';
import type {Timeline, TimelineClip, TimelineTextStyle} from './types';
import {textDefaults} from './text-tools';
import {NumberField} from './inspector-number-field';
import {TextContentField} from './text-content-field';
import {FontPicker} from './font-picker';

export function TextPanel({timeline, selectedIds, busy, onClose, onAdd, onSelect, onCaptions}: {
  timeline: Timeline; selectedIds: string[]; busy: boolean; onClose: () => void; onAdd: () => void; onSelect: (clip: TimelineClip) => void; onCaptions: () => void;
}) {
  const clips = timeline.tracks.filter(t => t.kind === 'subtitle' && t.role === 'text').flatMap(t => t.clips);
  return <aside className="timeline-side-panel timeline-text-panel" aria-label="文本">
    <div className="timeline-panel-head"><strong>文本</strong><span>{clips.length} 个</span><button type="button" className="icon-btn" aria-label="关闭文本" onClick={onClose}><X size={14} /></button></div>
    <div className="timeline-text-actions"><button type="button" className="btn" disabled={busy} onClick={onAdd}><Plus size={14} />添加文本</button><button type="button" className="btn btn-ghost" onClick={onCaptions}>台词字幕</button></div>
    <div className="timeline-text-list">{clips.map(clip => <button type="button" className="timeline-text-item" key={clip.id} data-active={selectedIds.includes(clip.id)} onClick={() => onSelect(clip)}><Type size={15} /><span>{clip.text}</span></button>)}
      {!clips.length ? <div className="timeline-panel-empty">还没有文本。添加标题或说明，随画面一起导出。</div> : null}</div>
    <p className="timeline-text-foot">在播放头添加；拖动片段调整位置与时长。</p>
  </aside>;
}

export function TextInspector({clip, timeline, busy, onClose, onUpdate, onMove, onTrim, onDelete}: {
  clip: TimelineClip; timeline: Timeline; busy: boolean; onClose: () => void; onUpdate: (patch: Partial<TimelineClip>) => void;
  onMove: (frame: number) => void; onTrim: (edge: 'right', delta: number) => void; onDelete: () => void;
}) {
  const style = textDefaults(clip.text_style);
  const fps = timeline.timebase.num / Math.max(1, timeline.timebase.den);
  const track = timeline.tracks.find(t => t.id === clip.track_id);
  const locked = Boolean(track?.locked || clip.locked);
  const changeStyle = (patch: TimelineTextStyle) => onUpdate({text_style: {...style, ...patch}});
  function number(label: string, value: number, min: number, max: number, commit: (n: number) => void, step = 1, normalize?: (n: number) => number) {
    return <NumberField label={label} value={value} min={min} max={max} step={step} normalize={normalize} onCommit={commit} />;
  }
  const frameSeconds = (seconds: number) => Number((Math.round(seconds * fps) / fps).toFixed(3));
  return <aside className="timeline-side-panel timeline-inspector-panel" aria-label="文本属性">
    <div className="timeline-panel-head"><strong>文本属性</strong><button type="button" className="icon-btn" aria-label="关闭属性" onClick={onClose}><X size={14} /></button></div>
    <fieldset className="inspector-scroll" disabled={busy || locked}>
      <div className="inspector-section">
        <TextContentField value={clip.text ?? ''} maxLength={2000} onCommit={text => onUpdate({text})} />
        <div className="inspector-section-title">样式</div>
        <FontPicker label="文字字体" value={style.font_family} disabled={busy || locked} onChange={font_family => changeStyle({font_family})} />
        <div className="text-style-compact" data-testid="text-style-compact">{number('文本字号', style.font_size, 12, 200, font_size => changeStyle({font_size}))}
          <label className="inspector-field"><span>颜色</span><input type="color" aria-label="文字颜色" value={style.color} onChange={e => changeStyle({color: e.target.value})} /></label>
          <button type="button" className="text-icon-control" aria-label="加粗文本" title="加粗文本" aria-pressed={style.bold} onClick={() => changeStyle({bold: !style.bold})}><Bold size={16} /></button>
        </div>
        <div className="inspector-hint">字号以 1080px 画布宽度为基准。</div>
        <div className="text-property-heading"><span className="inspector-section-title">位置</span><button type="button" className="text-icon-control" aria-label="重置文本位置" title="重置文本位置" onClick={() => changeStyle({position_x: 0.5, position_y: 0.5})}><RotateCcw size={16} /></button></div>
        <div className="inspector-grid">{number('文本水平位置', Math.round(style.position_x * 100), 0, 100, n => changeStyle({position_x: n / 100}))}{number('文本垂直位置', Math.round(style.position_y * 100), 0, 100, n => changeStyle({position_y: n / 100}))}</div>
        <div className="text-position-presets" role="group" aria-label="文本位置预设">{([
          ['顶部居中', 0.2, AlignStartVertical], ['画面居中', 0.5, AlignCenterVertical], ['底部居中', 0.85, AlignEndVertical],
        ] as const).map(([label, y, Icon]) => <button key={label} type="button" className="text-icon-control" aria-label={label} title={label} aria-pressed={Math.abs(style.position_x - 0.5) < .001 && Math.abs(style.position_y - y) < .001} onClick={() => changeStyle({position_x: 0.5, position_y: y})}><Icon size={16} /></button>)}</div>
        <div className="inspector-section-title">时间</div>
        <div className="inspector-grid">{number('文本开始秒', Number((clip.start_frame / fps).toFixed(3)), 0, 86400, n => onMove(Math.round(n * fps)), 1 / fps, frameSeconds)}{number('文本时长秒', Number((clip.duration_frames / fps).toFixed(3)), 1 / fps, 86400, n => onTrim('right', Math.max(1, Math.round(n * fps)) - clip.duration_frames), 1 / fps, frameSeconds)}</div>
        <div className="text-property-heading"><span className="inspector-hint">画面中拖动 · 双击改字</span><button type="button" className="text-icon-control text-icon-danger" aria-label="删除文本" title="删除文本" onClick={onDelete}><Trash2 size={16} /></button></div>
      </div>
    </fieldset>
    {locked ? <p className="timeline-text-foot">文本已锁定，请先解锁轨道或片段。</p> : null}
  </aside>;
}
