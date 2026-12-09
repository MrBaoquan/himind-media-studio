import {useState} from 'react';
import {TimelineToolDialog} from './tool-dialog';
import {RangePreviewDialog} from './range-preview-dialog';
import {transitionEffect, transitionFrameLimit, transitionGroups} from './cut-transitions';
import {timelineFps, timelineTimecode} from './playback-clock';
import type {Artifact, Timeline, TimelineClip, TimelineTransition} from './types';
import {NumberField} from './inspector-number-field';

type Alignment = NonNullable<TimelineTransition['alignment']>;

export function CutTransitionDialog({timeline, left, right, workspace, artifacts, captions, onApply, onClose}: {
  timeline: Timeline;
  left: TimelineClip;
  right: TimelineClip;
  workspace: string;
  artifacts: Artifact[];
  captions: boolean;
  onApply: (edge?: TimelineTransition) => Promise<boolean>;
  onClose: () => void;
}) {
  const current = right.transition_in;
  const [type, setType] = useState(current?.alignment ? current.type : 'fade');
  const [alignment, setAlignment] = useState<Alignment>(() => {
    return current?.alignment ?? (['center', 'start', 'end'] as const).find(value => transitionFrameLimit(timeline, left, right, value) >= 2) ?? 'center';
  });
  const [frames, setFrames] = useState(current?.duration_frames || 8);
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState<Timeline | null>(null);
  const [error, setError] = useState('');
  const effect = transitionEffect(type);
  const max = transitionFrameLimit(timeline, left, right, alignment);
  const duration = Math.min(max, Math.max(2, frames));
  const edge: TimelineTransition = {type, alignment, duration_frames: duration, from_clip_id: left.id};

  async function commit(value?: TimelineTransition) {
    setError('');
    setBusy(true);
    try {
      if (await onApply(value)) onClose();
      else setError('转场未保存。请检查片段和素材后重试。');
    } finally {
      setBusy(false);
    }
  }

  return <>
    <TimelineToolDialog title="编辑转场" onClose={() => {if (!busy) onClose();}}>
      <div className="inspector-section timeline-cut-transition" aria-busy={busy}>
        <p>切点 {timelineTimecode(right.start_frame, timelineFps(timeline.timebase))}</p>
        <label className="inspector-field inspector-field-block"><span>转场效果</span><select className="field" value={effect.options[0].id} disabled={busy} onChange={event => setType(event.target.value)}>
          {transitionGroups.map(group => <optgroup key={group.group} label={group.group}>{group.effects.map(item => <option key={item.label} value={item.options[0].id}>{item.label}</option>)}</optgroup>)}
        </select></label>
        {effect.options.length > 1 && <label className="inspector-field inspector-field-block"><span>{effect.options.length === 4 ? '方向' : '开合'}</span><select className="field" value={type} disabled={busy} onChange={event => setType(event.target.value)}>{effect.options.map(option => <option key={option.id} value={option.id}>{option.label ?? effect.label}</option>)}</select></label>}
        <div className="inspector-grid">
          <label className="inspector-field inspector-field-block"><span>对齐</span><select className="field" value={alignment} disabled={busy} onChange={event => setAlignment(event.target.value as Alignment)}><option value="center">切点居中</option><option value="start">从切点开始</option><option value="end">在切点结束</option></select></label>
          <NumberField label="时长（帧）" min={2} max={Math.max(2, max)} step={1} normalize={Math.round} disabled={busy || max < 2} value={duration} onCommit={setFrames} />
        </div>
        <p className="inspector-hint">{max < 2 ? '此对齐方式的素材余量不足。请选择另一种对齐方式，或修剪源片段留出余量。' : `当前对齐最多 ${max} 帧。`}</p>
        {error && <p role="alert">{error}</p>}
        <div className="inspector-actions">
          {current && <button type="button" className="btn" disabled={busy} onClick={() => void commit()}>清除转场</button>}
          <button type="button" className="btn" disabled={busy || max < 2} onClick={() => {
            setPreview({...timeline, tracks: timeline.tracks.map(track => track.id === right.track_id ? {...track, clips: track.clips.map(clip => clip.id === right.id ? {...clip, transition_in: edge} : clip)} : track)});
          }}>预览转场</button>
          <button type="button" className="btn btn-primary" disabled={busy || max < 2} onClick={() => void commit(edge)}>{busy ? '正在应用…' : '应用转场'}</button>
        </div>
      </div>
    </TimelineToolDialog>
    {preview && <RangePreviewDialog workspace={workspace} timeline={preview} artifacts={artifacts} frame={right.start_frame} preset="web" captions={captions} seconds={3} loop onClose={() => setPreview(null)} />}
  </>;
}
