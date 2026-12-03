import {ChevronLeft, ChevronRight, Diamond, RotateCcw, Trash2} from 'lucide-react';
import {NumberField} from './inspector-number-field';
import {clearColorKeyframes, colorAtFrame, colorKeyframes, removeColorKeyframe, setColorKeyframe, type ColorValues} from './color-keyframes';
import type {TimelineClip} from './types';
import type {ReactNode} from 'react';
import {LutPicker} from './lut-picker';

export function ColorInspector({clip, workspace, playhead, disabled, onUpdate, onSeek, onPreview, reuseActions, reuseHint}: {
  workspace: string; onPreview?: () => void;
  clip: TimelineClip; playhead: number; disabled: boolean; onUpdate: (patch: Partial<TimelineClip>) => void; onSeek: (frame: number) => void;
  reuseActions?: ReactNode; reuseHint?: ReactNode;
}) {
  const color = clip.color ?? {}, keys = colorKeyframes(color), animated = keys.length > 0;
  const inside = playhead >= clip.start_frame && playhead < clip.start_frame + clip.duration_frames;
  const frame = Math.max(0, Math.min(clip.duration_frames - 1, Math.round(playhead - clip.start_frame)));
  const current = keys.find(key => key.frame === frame), previous = keys.filter(key => key.frame < frame).at(-1), next = keys.find(key => key.frame > frame);
  const value = colorAtFrame(color, frame), blocked = disabled || (animated && !inside);
  const update = (patch: Partial<ColorValues>) => onUpdate({color: animated ? setColorKeyframe(color, frame, patch) : {...color, ...patch}});
  return <div className="inspector-section inspector-color-workflow">
    <div className="inspector-section-heading"><span className="inspector-section-title">基础调色</span>
      <div className="color-keyframe-actions">{reuseActions}<button type="button" className="icon-btn" aria-label="重置基础调色" title="重置当前帧调色" disabled={blocked} onClick={() => update({brightness: 0, contrast: 1, saturation: 1, gamma: 1})}><RotateCcw size={13} /></button></div>
    </div>
    {reuseHint}
    <div className="inspector-grid">
      <NumberField label="亮度" value={value.brightness} min={-1} max={1} step={0.01} disabled={blocked} onCommit={brightness => update({brightness})} />
      <NumberField label="对比度" value={value.contrast} min={0.01} step={0.01} disabled={blocked} onCommit={contrast => update({contrast})} />
      <NumberField label="饱和度" value={value.saturation} min={0.01} step={0.01} disabled={blocked} onCommit={saturation => update({saturation})} />
      <NumberField label="中间调" ariaLabel="中间调 Gamma" value={value.gamma} min={0.01} step={0.01} disabled={blocked} onCommit={gamma => update({gamma})} />
    </div>
    <LutPicker workspace={workspace} value={color.lut ?? ''} disabled={disabled} onChange={lut => onUpdate({color: {...color, lut}})} />
    <details className="inspector-advanced" open={animated || undefined}><summary>随时间变化{animated ? ` · ${keys.length} 个关键帧` : ''}</summary>
    <div className="inspector-section-heading"><span className="inspector-section-title">颜色关键帧 · {keys.length}</span>
      <div className="color-keyframe-actions" role="group" aria-label="颜色关键帧操作">
        <button type="button" className="icon-btn" aria-label="上一个颜色关键帧" title="上一个关键帧" disabled={!previous} onClick={() => previous && onSeek(clip.start_frame + previous.frame)}><ChevronLeft size={14} /></button>
        <button type="button" className="icon-btn" aria-label={current ? '删除当前颜色关键帧' : '添加颜色关键帧'} title={current ? '删除当前关键帧' : '在播放头添加关键帧'} aria-pressed={Boolean(current)} disabled={disabled || !inside} onClick={() => onUpdate({color: current ? removeColorKeyframe(color, frame) : setColorKeyframe(color, frame)})}><Diamond size={13} fill={current ? 'currentColor' : 'none'} /></button>
        <button type="button" className="icon-btn" aria-label="下一个颜色关键帧" title="下一个关键帧" disabled={!next} onClick={() => next && onSeek(clip.start_frame + next.frame)}><ChevronRight size={14} /></button>
        <button type="button" className="icon-btn" aria-label="移除颜色动画" title="移除动画，保留当前调色" disabled={disabled || !animated} onClick={() => onUpdate({color: clearColorKeyframes(color, frame)})}><Trash2 size={13} /></button>
      </div>
    </div>
    <p className="inspector-hint">{!inside ? '将播放头移入片段后编辑关键帧。' : !animated ? '添加关键帧后，调色参数随时间变化。' : current ? `第 ${frame} 帧 · 修改当前关键帧` : `第 ${frame} 帧 · 修改参数将新增关键帧`}</p>
    {animated ? <div className="inspector-keyframe-list">{keys.map(key => <div key={key.frame} className="color-keyframe-row" data-active={key.frame === frame}>
      <button type="button" className="inspector-keyframe-row" aria-label={`定位颜色关键帧 ${key.frame}`} onClick={() => onSeek(clip.start_frame + key.frame)}><span>◆ {key.frame}f</span><span>亮度 {(key.brightness ?? 0).toFixed(2)}</span></button>
      <button type="button" className="icon-btn" aria-label={`删除颜色关键帧 ${key.frame}`} title="删除关键帧" disabled={disabled} onClick={() => onUpdate({color: removeColorKeyframe(color, key.frame)})}><Trash2 size={12} /></button>
    </div>)}</div> : null}
    <div className="inspector-button-row">
      <button type="button" className="btn" disabled={disabled || clip.duration_frames < 3} onClick={() => onUpdate({color: {...color, keyframes: [
      {frame: 0, brightness: -0.04, contrast: 1, saturation: 1, gamma: 1},
      {frame: Math.floor((clip.duration_frames - 1) / 2), brightness: 0.08, contrast: 1.06, saturation: 1.12, gamma: 1.02},
      {frame: clip.duration_frames - 1, brightness: -0.04, contrast: 1, saturation: 1, gamma: 1},
    ]}})}>呼吸曲线</button></div></details>
    <div className="inspector-color-preview"><button type="button" className="btn" disabled={disabled || !onPreview} onClick={onPreview}>刷新调色预览</button><p>暂停时自动更新效果；播放时显示代理画面。修改可撤销。</p></div>
  </div>;
}
