import {useRef, useState} from 'react';
import {TimelineToolDialog} from './tool-dialog';
import {captionMergePair, captionTarget, captionTextBoundaries, planCaptionMerge, planCaptionSplit, type CaptionEditTarget} from './subtitle-edit';
import {timelineTimecode, timelineFps} from './playback-clock';
import type {Timeline} from './types';

export function SubtitleEditDialog({timeline, target, busy, onClose, onApply}: {
  timeline: Timeline; target: CaptionEditTarget; busy: boolean; onClose: () => void;
  onApply: (commands: Array<Record<string, unknown>>, revision: number) => Promise<boolean>;
}) {
  const [base] = useState(timeline);
  const [offset, setOffset] = useState(0), [joiner, setJoiner] = useState('\n'), [fillGap, setFillGap] = useState(false);
  const [error, setError] = useState(''), [applying, setApplying] = useState(false);
  const inFlight = useRef(false);
  const split = target.mode === 'split', pending = busy || applying, stale = timeline !== base;
  const title = split ? '拆分字幕' : '合并字幕';
  const code = (frame: number) => timelineTimecode(frame, timelineFps(base.timebase));
  let caption = null, pair = null, splitPlan = null, mergePlan = null, reason = '';
  try {
    caption = captionTarget(base, target.clipId).clip;
    if (split) splitPlan = planCaptionSplit(base, target.clipId, target.frame, offset);
    else {pair = captionMergePair(base, target.clipId); mergePlan = planCaptionMerge(base, target.clipId, joiner, fillGap);}
  } catch (err) {reason = err instanceof Error ? err.message : String(err);}
  const plan = splitPlan || mergePlan;
  function selectBoundary(input: HTMLTextAreaElement) {
    setOffset(input.selectionStart === input.selectionEnd ? input.selectionStart : 0); setError('');
  }
  async function apply() {
    if (!plan || pending || stale || inFlight.current) return;
    inFlight.current = true; setApplying(true); setError('');
    try {
      if (await onApply(plan.commands, base.revision)) onClose();
      else setError('修改没有完成，原字幕已保留。请关闭后重新打开重试。');
    } catch {setError('修改没有完成，原字幕已保留。请关闭后重试。');}
    finally {inFlight.current = false; setApplying(false);}
  }
  return <TimelineToolDialog title={title} onClose={() => {if (!inFlight.current && !busy) onClose();}}>
    <div className="subtitle-import subtitle-edit" aria-busy={pending}>
      {split && caption ? <>
        <p>选择文字断点；时间按打开时的播放头拆分。</p>
        <label className="timeline-task-field"><span>原字幕文字</span><textarea className="field subtitle-edit-source" aria-label="原字幕文字" value={caption.text || ''} readOnly disabled={pending} onSelect={event => selectBoundary(event.currentTarget)} /></label>
        <label className="timeline-task-field"><span>文字断点</span><select className="field" aria-label="文字断点" value={offset} disabled={pending} onChange={event => {setOffset(Number(event.target.value)); setError('');}}><option value={0}>选择文字断点</option>{captionTextBoundaries(caption.text || '').map(boundary => <option key={boundary.offset} value={boundary.offset}>{boundary.label}</option>)}</select></label>
        <dl className="timeline-task-summary"><dt>原时间</dt><dd>{code(caption.start_frame)} → {code(caption.start_frame + caption.duration_frames)}</dd><dt>时间断点</dt><dd>{code(target.frame)}</dd></dl>
      </> : null}
      {!split && pair ? <>
        <dl className="timeline-task-summary"><dt>合并范围</dt><dd>{code(pair.left.start_frame)} → {code(pair.right.start_frame + pair.right.duration_frames)}</dd><dt>时间间隙</dt><dd>{pair.gap} 帧</dd></dl>
        <label className="timeline-task-field"><span>文字连接</span><select className="field" aria-label="文字连接方式" value={joiner} disabled={pending} onChange={event => {setJoiner(event.target.value); setError('');}}><option value={'\n'}>换行</option><option value=" ">空格</option><option value="">直接连接</option></select></label>
        {pair.gap > 0 ? <label className="subtitle-replace-options"><input type="checkbox" checked={fillGap} disabled={pending} onChange={event => {setFillGap(event.target.checked); setError('');}} />填满 {pair.gap} 帧空白，合并字幕持续显示</label> : <p>首尾时间保留，其他字幕不移动。</p>}
      </> : null}
      {error || stale || reason ? <p className="subtitle-import-error" role="alert">{error || (stale ? '字幕已有更新，请关闭后重新打开。' : reason)}</p> : null}
      {splitPlan && caption ? <section className="subtitle-import-preview" aria-label="字幕拆分预览"><ol>
        <li><span>{code(caption.start_frame)} → {code(target.frame)} · {target.frame - caption.start_frame} 帧</span><p>{splitPlan.parts[0]}</p></li>
        <li><span>{code(target.frame)} → {code(caption.start_frame + caption.duration_frames)} · {caption.start_frame + caption.duration_frames - target.frame} 帧</span><p>{splitPlan.parts[1]}</p></li>
      </ol></section> : mergePlan ? <section className="subtitle-import-preview" aria-label="字幕合并预览"><strong>合并后文字</strong><p>{mergePlan.text}</p></section> : null}
      <div className="timeline-task-actions"><button type="button" className="btn" disabled={pending} onClick={onClose}>取消</button><button type="button" className="btn btn-primary" disabled={pending || stale || !plan} onClick={() => void apply()}>{pending ? '应用中…' : split ? '拆分为两条' : '合并为一条'}</button></div>
    </div>
  </TimelineToolDialog>;
}
