import {ArrowRight, Check, Scissors, Sparkles, X} from 'lucide-react';
import {useEffect} from 'react';
import type {Timeline, TimelineDiff} from './timeline/types';
import type {CreativeChangePlanEnvelope} from '../utils/creative-change-plan';

export type TimelineAIRoughCutPlan = CreativeChangePlanEnvelope & {
  plan_id: string;
  preview: {
    target_timeline: Timeline;
    selected: Array<{cue_index: number; text: string; media_id: string; start_frame: number; duration_frames: number; transition?: string}>;
    diff: TimelineDiff;
    transition?: string;
    transition_frames?: number;
    padding_seconds?: number;
    source_duration_frames?: number;
    target_duration_frames?: number;
  };
  warnings?: string[];
};

function seconds(frames: number, timeline: Timeline): string {
  const fps = timeline.timebase.num || 30;
  return `${(frames / fps).toFixed(2)}s`;
}

export function TimelineRoughCutPreview({plan, busy = false, error = '', onApply, onClose}: {
  plan: TimelineAIRoughCutPlan;
  busy?: boolean;
  error?: string;
  onApply: () => void | Promise<void>;
  onClose: () => void;
}) {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape' && !busy) onClose(); };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [busy, onClose]);
  const target = plan.preview.target_timeline;
  const selected = plan.preview.selected || [];
  const diff = plan.preview.diff;
  return <div className="timeline-roughcut-preview-backdrop" onClick={() => { if (!busy) onClose(); }}>
    <section className="timeline-roughcut-preview" role="dialog" aria-modal="true" aria-label="AI 粗剪计划预览" onClick={(event) => event.stopPropagation()}>
      <header>
        <div><span>AI 粗剪计划</span><strong>{plan.intent}</strong><small>第 {plan.base_revision} 版 → 新时间线 · {selected.length} 个选中片段</small></div>
        <button type="button" className="icon-btn" aria-label="关闭粗剪预览" disabled={busy} onClick={onClose}><X size={14} /></button>
      </header>
      <div className="timeline-roughcut-summary">
        <div><span>原时间线</span><strong>{seconds(plan.preview.source_duration_frames || 0, target)}</strong></div>
        <ArrowRight size={14} />
        <div><span>粗剪后</span><strong>{seconds(plan.preview.target_duration_frames || target.duration_frames, target)}</strong></div>
        <div><span>节奏</span><strong>{plan.preview.transition === 'fade' ? `淡入淡出 ${plan.preview.transition_frames || 0}f` : '硬切'}</strong></div>
        <div><span>差异</span><strong>+{diff.summary.added} / 改{diff.summary.changed} / -{diff.summary.removed}</strong></div>
      </div>
      {plan.warnings?.length ? <div className="timeline-roughcut-warnings">{plan.warnings.map((warning) => <span key={warning}>{warning}</span>)}</div> : null}
      <div className="timeline-roughcut-selected">
        {selected.map((item, index) => <article key={`${item.cue_index}-${index}`}>
          <div><Scissors size={11} /><strong>{index + 1}</strong><span>cue {item.cue_index + 1}</span></div>
          <p>{item.text}</p>
          <small>{item.media_id} · {seconds(item.duration_frames, target)} · {item.transition === 'fade' ? '短溶解' : '硬切'}</small>
        </article>)}
      </div>
      <details className="timeline-roughcut-advanced">
        <summary>查看计划与差异数据</summary>
        <pre>{JSON.stringify({plan_id: plan.plan_id, selected, diff, transition: plan.preview.transition, transition_frames: plan.preview.transition_frames, padding_seconds: plan.preview.padding_seconds}, null, 2)}</pre>
      </details>
      {error ? <div className="timeline-roughcut-error" role="alert">{error}</div> : null}
      <footer>
        <span><Sparkles size={11} />应用后进入当前 Timeline 的 undo/redo，保存前仍是未提交修改。</span>
        <button type="button" className="btn" disabled={busy} onClick={onClose}>放弃</button>
        <button type="button" className="btn btn-primary" data-testid="timeline-roughcut-apply" disabled={busy || !selected.length} onClick={() => void onApply()}>{busy ? '应用中…' : <><Check size={12} />应用粗剪</>}</button>
      </footer>
    </section>
  </div>;
}