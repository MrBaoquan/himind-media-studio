import {useEffect, useRef, useState} from 'react';
import {callCapability, readPreviewFile, bytesToBlob} from '../../api/capability';
import type {Timeline} from './types';

const sizes = [
  {label: '竖屏 9:16', width: 1080, height: 1920},
  {label: '横屏 16:9', width: 1920, height: 1080},
  {label: '正方形 1:1', width: 1080, height: 1080},
] as const;

export function canvasAspectLabel({width, height}: Timeline['canvas']) {
  if (width * 16 === height * 9) return '9:16';
  if (width * 9 === height * 16) return '16:9';
  return width === height ? '1:1' : '';
}

export function CanvasSettings({timeline, workspace, mediaPaths, frame, onApply}: {
  timeline: Timeline; workspace: string; frame: number;
  mediaPaths: () => Record<string, string>; onApply: (value: Timeline) => void;
}) {
  const initializer = sizes.findIndex(size => size.width === timeline.canvas.width && size.height === timeline.canvas.height);
  const [selection, setSelection] = useState(initializer);
  const [width, setWidth] = useState(String(timeline.canvas.width));
  const [height, setHeight] = useState(String(timeline.canvas.height));
  const [fit, setFit] = useState<'cover' | 'contain'>('cover');
  const [automatic, setAutomatic] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [preview, setPreview] = useState<{key: string; url: string; timeline: Timeline} | null>(null);
  const [unavailable, setUnavailable] = useState('');
  const live = useRef(false);
  const w = Number(width), h = Number(height);
  const valid = [w, h].every(value => Number.isInteger(value) && value >= 2 && value <= 4096 && value % 2 === 0);
  const key = JSON.stringify([w, h, fit, automatic]);
  const current = preview?.key === key ? preview : null;
  const hasFrame = timeline.tracks.some(track => track.kind === 'video' && !track.muted && track.clips.length);
  useEffect(() => {live.current = true; return () => {live.current = false;};}, []);
  useEffect(() => () => {if (preview?.url) URL.revokeObjectURL(preview.url);}, [preview]);

  function selectSize(index: number) {
    setSelection(index);
    const size = sizes[index];
    if (size) {setWidth(String(size.width)); setHeight(String(size.height));}
    setError('');
  }

  async function update(previewOnly: boolean) {
    if (!valid || pending) return;
    if (!previewOnly && current) {onApply(current.timeline); return;}
    setPending(true); setError(''); setUnavailable('');
    if (previewOnly) setPreview(null);
    try {
      const paths = mediaPaths();
      const result = await callCapability<{state: string; timeline?: Timeline; blockers?: string[]}>(
        automatic ? 'media.workbench.timeline.reframe.auto' : 'media.workbench.timeline.reframe',
        {workspace_root: workspace, timeline, width: w, height: h, fit_mode: fit, ...(automatic ? {media_paths: paths} : {})});
      if (!live.current) return;
      if (!result.timeline || result.state !== 'ready') throw new Error(result.blockers?.join('；') || '无法调整画布');
      if (!previewOnly) {onApply(result.timeline); return;}
      try {
        const image = await callCapability<{state: string; path?: string}>('media.workbench.timeline.frame', {
          workspace_root: workspace, timeline: result.timeline, media_paths: paths, start_frame: frame, burn_subtitles: true,
        });
        if (image.state !== 'ready' || !image.path) throw new Error('当前帧未生成');
        const file = await readPreviewFile(workspace, image.path);
        if (!live.current) return;
        setPreview({key, url: URL.createObjectURL(bytesToBlob(file.bytes, 'image/png')), timeline: result.timeline});
      } catch (cause) {
        if (live.current) setUnavailable(cause instanceof Error ? cause.message : String(cause));
      }
    } catch (cause) {if (live.current) setError(cause instanceof Error ? cause.message : String(cause));}
    finally {if (live.current) setPending(false);}
  }

  return <section className="timeline-canvas-settings">
    <p>当前画布 {timeline.canvas.width}×{timeline.canvas.height}</p>
    <div className="timeline-canvas-fields">
      <label>画布比例<select className="field" value={selection} disabled={pending} onChange={event => selectSize(Number(event.target.value))}>
        {sizes.map((size, index) => <option key={size.label} value={index}>{size.label}</option>)}
        <option value={-1}>自定义</option>
      </select></label>
      <label>宽度<input className="field" type="number" min={2} max={4096} step={2} value={width} disabled={pending || selection >= 0} onChange={event => {setWidth(event.target.value); setError('');}} /></label>
      <label>高度<input className="field" type="number" min={2} max={4096} step={2} value={height} disabled={pending || selection >= 0} onChange={event => {setHeight(event.target.value); setError('');}} /></label>
      <label>主画面适配<select className="field" value={fit} disabled={pending || automatic} onChange={event => setFit(event.target.value === 'contain' ? 'contain' : 'cover')}>
        <option value="cover">填满画布 · 裁切</option><option value="contain">完整显示 · 留边</option>
      </select></label>
    </div>
    <label><input type="checkbox" checked={automatic} disabled={pending || !hasFrame} onChange={event => {setAutomatic(event.target.checked); if (event.target.checked) setFit('cover');}} /> 内容感知重构</label>
    {!valid ? <p role="alert">宽高须为 2 至 4096 像素之间的偶数。</p> : null}
    {error || unavailable ? <p role="alert">{error || '无法预览当前帧：' + unavailable}</p> : null}
    {current ? <img className="timeline-canvas-frame" src={current.url} alt={`调整为 ${w}×${h} 的画面预览`} /> : null}
    <div className="timeline-task-actions">
      <button type="button" className="btn" disabled={!valid || !hasFrame || pending} onClick={() => void update(true)}>{pending ? '正在处理…' : '预览当前帧'}</button>
      <button type="button" className="btn btn-primary" disabled={!valid || pending} onClick={() => void update(false)}>应用画布</button>
    </div>
  </section>;
}
