import {Clapperboard, Film, LayoutList} from 'lucide-react';
import type {PlanShot} from '../types';
import {humanizeRole, humanizeShot} from '../utils/userFacing';

export function BoardPane({
  shots,
  selectedIndex,
  onSelect,
  onContinue,
}: {
  shots: PlanShot[];
  selectedIndex: number | null;
  onSelect: (index: number) => void;
  onContinue: () => void;
}) {
  if (!shots.length) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-2 px-6 text-center">
        <LayoutList size={28} style={{color: 'var(--fg-dim)'}} />
        <div className="text-[13px]" style={{color: 'var(--fg-muted)'}}>还没有可审阅的分镜</div>
        <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>先在创作脉络中完成脚本和分镜，再回到这里安排镜头。</div>
      </div>
    );
  }
  return (
    <div className="h-full overflow-auto px-4 pb-8">
      <div className="mx-auto max-w-[1180px]">
        <div className="flex items-end gap-3 py-4">
          <div>
            <div className="text-[10px] font-semibold uppercase tracking-[0.12em]" style={{color: 'var(--fg-dim)'}}>分镜总览</div>
            <div className="mt-1 text-[18px] font-semibold">分镜板</div>
            <div className="mt-1 text-[11px]" style={{color: 'var(--fg-dim)'}}>{shots.length} 个镜头 · 按叙事顺序排列</div>
          </div>
          <button type="button" className="btn btn-primary ml-auto" onClick={onContinue}><Film size={12} />进入剪辑</button>
        </div>
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {shots.map((shot, index) => (
            <button
              key={`${shot.shot}-${index}`}
              type="button"
              className="overflow-hidden rounded-xl border text-left transition"
              data-active={selectedIndex === index}
              style={{
                borderColor: selectedIndex === index ? 'var(--accent-line)' : 'var(--line)',
                background: selectedIndex === index ? 'var(--accent-soft)' : 'var(--ink-900)',
                boxShadow: selectedIndex === index ? '0 0 0 1px var(--accent-line)' : 'none',
              }}
              onClick={() => onSelect(index)}
            >
              <div className="relative flex h-28 items-center justify-center overflow-hidden" style={{background: `linear-gradient(135deg, hsl(${205 + index * 17} 48% 24%), hsl(${152 + index * 9} 40% 18%))`}}>
                <Clapperboard size={24} style={{color: 'rgba(255,255,255,.45)'}} />
                <span className="absolute left-2 top-2 rounded-md px-1.5 py-0.5 font-mono text-[10px]" style={{background: 'rgba(0,0,0,.46)', color: '#fff'}}>{String(index + 1).padStart(2, '0')}</span>
                <span className="absolute bottom-2 right-2 rounded-md px-1.5 py-0.5 text-[10px]" style={{background: 'rgba(0,0,0,.46)', color: '#fff'}}>{shot.duration_seconds}s</span>
              </div>
              <div className="p-3">
                <div className="flex items-center gap-2">
                  <span className="truncate text-[12px] font-semibold">{shot.title || humanizeShot(shot.shot)}</span>
                  <span className="badge ml-auto shrink-0">{humanizeRole(shot.role)}</span>
                </div>
                <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>{humanizeShot(shot.shot)}{shot.data_binding ? ` · ${shot.data_binding}` : ''}</div>
                {shot.beat_id || shot.claim_refs?.length ? <div className="mt-1 flex flex-wrap gap-2 text-[10px]" style={{color: 'var(--fg-dim)'}}>
                  {shot.beat_id ? <span title="可从项目记录打开来源创作稿查看对应节拍">脚本已关联</span> : null}
                  {shot.claim_refs?.length ? <span>事实依据：{shot.claim_refs.length} 项</span> : null}
                </div> : null}
                {shot.rationale ? <div className="mt-2 line-clamp-2 text-[10.5px] leading-4" style={{color: 'var(--fg-muted)'}}>{shot.rationale}</div> : null}
              </div>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
