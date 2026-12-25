import {useEffect, useRef} from 'react';
import {AlertTriangle, ArrowRight, GitBranch, RefreshCw, X} from 'lucide-react';
import {MEDIA_FACT_LENSES, mediaFactIdentity, mediaFactIssueSummary, mediaFactLensView, mediaFactStateLabel, type MediaFactGraph, type MediaFactLensID} from './media-facts';

type Props = {
  open: boolean;
  graph: MediaFactGraph | null;
  loading: boolean;
  error: string;
  activeLens: MediaFactLensID;
  onLensChange: (lens: MediaFactLensID) => void;
  onRefresh: () => void;
  onOpenLens: (lens: MediaFactLensID) => void;
  onClose: () => void;
};

export function MediaFactsPanel({open, graph, loading, error, activeLens, onLensChange, onRefresh, onOpenLens, onClose}: Props) {
  const closeRef = useRef<HTMLButtonElement | null>(null);
  useEffect(() => {
    if (!open) return;
    closeRef.current?.focus();
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', closeOnEscape);
    return () => window.removeEventListener('keydown', closeOnEscape);
  }, [open, onClose]);
  if (!open) return null;
  const lens = graph ? mediaFactLensView(graph, activeLens) : null;
  const stateTone = graph?.state === 'blocked' ? 'var(--err)' : graph?.state === 'attention' ? 'var(--warn)' : 'var(--ok)';
  return (
    <div className="fixed inset-0 z-50" role="presentation">
      <button type="button" className="absolute inset-0 bg-black/55" aria-label="关闭统一媒体事实" onClick={onClose} />
      <section className="absolute right-0 top-0 flex h-full w-[min(500px,calc(100vw-12px))] flex-col border-l shadow-2xl" role="dialog" aria-modal="true" aria-labelledby="media-facts-title" data-testid="media-facts-panel" style={{borderColor: 'var(--line)', background: 'var(--ink-900)', color: 'var(--fg)'}}>
        <header className="flex items-start gap-3 border-b px-4 py-3" style={{borderColor: 'var(--line)'}}>
          <div className="mt-0.5 grid h-8 w-8 shrink-0 place-items-center rounded-lg" style={{background: 'var(--accent-soft)', color: 'var(--accent)'}}><GitBranch size={15} /></div>
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <h2 id="media-facts-title" className="text-[13px] font-semibold">统一媒体事实</h2>
              {graph ? <span className="rounded-full border px-2 py-0.5 text-[9.5px]" data-testid="media-facts-state" style={{borderColor: stateTone, color: stateTone}}>{mediaFactStateLabel(graph)}</span> : null}
            </div>
            <p className="mt-1 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>短剧、剪辑与代码动画共用同一份项目、镜头、Take、时间线和交付事实。</p>
          </div>
          <button ref={closeRef} type="button" className="icon-btn" aria-label="关闭统一媒体事实" onClick={onClose}><X size={14} /></button>
        </header>

        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
          {loading ? (
            <div className="grid min-h-40 place-items-center rounded-xl border text-[11px]" role="status" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>正在读取项目事实…</div>
          ) : error ? (
            <div className="rounded-xl border p-3 text-[11px]" role="alert" style={{borderColor: 'var(--err)', color: 'var(--err)'}}>
              <div className="font-medium">统一媒体事实读取失败</div>
              <div className="mt-1 leading-relaxed">{error}</div>
              <button type="button" className="btn mt-3 h-7" onClick={onRefresh}><RefreshCw size={11} />重试</button>
            </div>
          ) : graph && lens ? (
            <>
              <div className="rounded-xl border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-850)'}}>
                <div className="flex items-center justify-between gap-3">
                  <div className="min-w-0">
                    <div className="truncate text-[12px] font-semibold">{graph.project.name || graph.project.id}</div>
                    <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>{mediaFactIdentity(graph)}</div>
                  </div>
                  <button type="button" className="icon-btn shrink-0" aria-label="刷新统一媒体事实" title="刷新统一媒体事实" onClick={onRefresh}><RefreshCw size={12} /></button>
                </div>
                <div className="mt-3 grid grid-cols-4 gap-2" data-testid="media-facts-counts">
                  {[
                    ['资产记录', graph.counts.assets ?? graph.assets.length],
                    ['镜头', graph.counts.shots ?? graph.shots.length],
                    ['Take', graph.counts.takes ?? graph.takes.length],
                    ['交付', graph.counts.deliveries ?? graph.deliveries.length],
                  ].map(([label, value]) => <div key={String(label)} className="rounded-lg border px-2 py-2 text-center" style={{borderColor: 'var(--line)'}}><div className="text-[14px] font-semibold">{String(value)}</div><div className="text-[9px]" style={{color: 'var(--fg-dim)'}}>{String(label)}</div></div>)}
                </div>
                <div className="mt-2 text-[9.5px]" style={{color: graph.issues.length ? stateTone : 'var(--fg-dim)'}}>{mediaFactIssueSummary(graph)}</div>
              </div>

              <div className="mt-4">
                <div className="text-[10px] font-medium" style={{color: 'var(--fg-dim)'}}>共享工作区镜头</div>
                <div className="mt-2 grid grid-cols-3 gap-1 rounded-lg border p-1" style={{borderColor: 'var(--line)'}} role="tablist" aria-label="共享工作区镜头">
                  {MEDIA_FACT_LENSES.map((item) => {
                    const availability = graph.mode_lenses.find((candidate) => candidate.id === item.id);
                    return <button key={item.id} type="button" role="tab" aria-selected={activeLens === item.id} data-active={activeLens === item.id} disabled={!availability?.available} className="btn h-8 justify-center px-1 text-[10px]" data-testid={`media-facts-lens-${item.id}`} title={availability?.available ? item.description : '当前项目没有这项事实入口'} onClick={() => onLensChange(item.id)}>{item.shortLabel}</button>;
                  })}
                </div>
              </div>

              <div className="mt-3 rounded-xl border p-3" data-testid="media-facts-active-lens" style={{borderColor: 'var(--line)'}}>
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="text-[12px] font-semibold">{lens.active?.label || MEDIA_FACT_LENSES.find((item) => item.id === activeLens)?.label}</div>
                    <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>{MEDIA_FACT_LENSES.find((item) => item.id === activeLens)?.description}</div>
                  </div>
                  <div className="rounded-md border px-2 py-1 text-[9px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>只读投影</div>
                </div>
                <div className="mt-3 grid grid-cols-3 gap-2">
                  {lens.metrics.map((metric) => <div key={metric.label} className="rounded-lg px-2 py-2" style={{background: 'var(--ink-850)'}}><div className="text-[13px] font-semibold">{metric.value}</div><div className="text-[9px]" style={{color: 'var(--fg-dim)'}}>{metric.label}</div></div>)}
                </div>
                <div className="mt-3 space-y-1.5">
                  {lens.references.map((reference) => <div key={`${reference.label}-${reference.value}`} className="flex items-center justify-between gap-3 text-[10px]"><span className="min-w-0 truncate" style={{color: 'var(--fg-dim)'}}>{reference.label}</span><span className="min-w-0 truncate font-mono text-[9.5px]" title={reference.value}>{reference.value}</span></div>)}
                </div>
                <div className="mt-3 border-t pt-2 text-[9px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>事实所有者：{lens.owner}</div>
                <button type="button" className="btn btn-primary mt-3 h-8 w-full justify-center" data-testid="media-facts-enter-lens" disabled={!lens.active?.available} onClick={() => onOpenLens(activeLens)}>{MEDIA_FACT_LENSES.find((item) => item.id === activeLens)?.entryLabel}<ArrowRight size={11} /></button>
              </div>

              <div className="mt-4">
                <div className="flex items-center gap-2 text-[10px] font-medium" style={{color: graph.issues.length ? stateTone : 'var(--fg-dim)'}}><AlertTriangle size={11} />一致性核对</div>
                {graph.issues.length ? (
                  <div className="mt-2 space-y-2" data-testid="media-facts-issues">
                    {graph.issues.map((issue) => <div key={`${issue.code}-${issue.object_id}`} className="rounded-lg border p-2.5" style={{borderColor: issue.severity === 'error' ? 'var(--err)' : 'var(--warn)'}}><div className="flex items-center justify-between gap-2"><span className="text-[10px] font-semibold">{issue.code}</span><span className="text-[9px]" style={{color: issue.severity === 'error' ? 'var(--err)' : 'var(--warn)'}}>{issue.severity === 'error' ? '阻断' : '需核对'}</span></div><div className="mt-1 text-[10px] leading-relaxed">{issue.message}</div><div className="mt-1 text-[9.5px] leading-relaxed" style={{color: 'var(--fg-dim)'}}>{issue.remediation}</div></div>)}
                  </div>
                ) : <div className="mt-2 rounded-lg border px-3 py-4 text-center text-[10px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>所有对象均指向现有事实源。</div>}
              </div>
              <p className="mt-4 rounded-lg px-3 py-2 text-[9.5px] leading-relaxed" style={{background: 'var(--ink-850)', color: 'var(--fg-dim)'}}>切换镜头只改变工作区视图，不复制或写回项目、素材、Shot、Take、时间线、检查结论与交付记录。</p>
            </>
          ) : null}
        </div>
      </section>
    </div>
  );
}
