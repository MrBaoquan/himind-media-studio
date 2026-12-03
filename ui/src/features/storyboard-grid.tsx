import {ArrowLeft, ArrowRight, Check, Image as ImageIcon, Maximize2, X} from 'lucide-react';
import type {ShotProduceAsset} from '../types';

const asArray = (value: any): any[] => Array.isArray(value) ? value : [];
const asText = (value: any): string => value === null || value === undefined ? '' : String(value);
const asRecord = (value: any): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value : {};
const SHOT_STATUS_LABELS: Record<string, string> = {draft: '草稿', planned: '待生成', ready: '可生成', generating: '生成中', generated: '已生成', approved: '已确认', failed: '生成失败', blocked: '需要处理', selected: '已采用', rejected: '未采用'};
const shotStatusLabel = (value: unknown): string => SHOT_STATUS_LABELS[asText(value)] || (asText(value) ? '待检查' : '草稿');

function gridCells(layout: number, shots: any[]): Array<{shot: any; index: number; row: number; column: number}> {
  const cols = layout === 25 ? 5 : 3;
  return shots.slice(0, layout).map((shot, index) => ({shot, index, row: Math.floor(index / cols), column: index % cols}));
}

function shotPreview(shot: any, asset?: ShotProduceAsset): string {
  const preview = asText(asset?.preview_data_url);
  if (preview) return preview;
  const takes = asArray(shot?.takes);
  const selectedID = asText(shot?.selected_take_id);
  const take = takes.find((item) => selectedID && asText(item?.id) === selectedID)
    ?? takes.find((item) => asText(item?.status) === 'selected')
    ?? takes[takes.length - 1];
  return asText(take?.preview_data_url);
}

export function StoryboardGridView({
  shots,
  grid,
  shotAssets,
  busy,
  onMove,
  onOpenShot,
  onUpdateGrid,
  selectedShotID: selectedShotIDOverride = '',
}: {
  shots: any[];
  grid: Record<string, any>;
  shotAssets: Record<string, ShotProduceAsset>;
  busy?: boolean;
  onMove: (index: number, delta: number) => void;
  onOpenShot: (index: number) => void;
  onUpdateGrid: (next: Record<string, any>) => void;
  selectedShotID?: string;
}) {
  const layout = Number(grid?.layout) === 25 ? 25 : 9;
  const compareIDs = asArray(grid?.compare_shot_ids).map(asText).filter(Boolean).slice(0, 4);
  const selectedID = asText(selectedShotIDOverride) || asText(grid?.selected_shot_id);
  const cells = gridCells(layout, shots);
  const shotByID = new Map(shots.map((shot) => [asText(shot?.id), shot]));
  const compareShots = compareIDs.map((id) => shotByID.get(id)).filter(Boolean);

  function toggleCompare(id: string) {
    const next = compareIDs.includes(id) ? compareIDs.filter((item) => item !== id) : [...compareIDs, id].slice(0, 4);
    onUpdateGrid({...grid, compare_shot_ids: next});
  }

  return (
    <div className="storyboard-grid-view flex min-h-0 flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
        <span className="text-[11.5px] font-semibold">{layout === 9 ? '9 宫格分镜' : '25 宫格分镜'}</span>
        <span className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>按叙事顺序排列，最多比较 4 个镜头。</span>
        <div className="ml-auto flex items-center gap-1">
          <button type="button" className="btn h-7" disabled={busy || layout === 9} onClick={() => onUpdateGrid({...grid, layout: 9, cell_map: []})}>9 宫格</button>
          <button type="button" className="btn h-7" disabled={busy || layout === 25} onClick={() => onUpdateGrid({...grid, layout: 25, cell_map: []})}>25 宫格</button>
        </div>
      </div>

      {shots.length ? (
        <div className="min-w-0 pb-1">
          <div className={`storyboard-grid-cells ${layout === 25 ? 'storyboard-grid-cells-25' : ''}`}>
            {cells.map(({shot, index, row, column}) => {
              const id = asText(shot?.id);
              const preview = shotPreview(shot, shotAssets[id]);
              const compared = compareIDs.includes(id);
              return (
                <div key={id || index} role="group" aria-label={`镜头 ${index + 1}`} className="flex min-w-0 flex-col overflow-hidden rounded-lg border" data-active={selectedID === id} style={{borderColor: selectedID === id ? 'var(--accent-line)' : compared ? 'var(--warn)' : 'var(--line)', background: 'var(--ink-950)'}}>
                  <div className="relative aspect-video overflow-hidden" style={{background: 'linear-gradient(135deg, rgba(145,183,160,.13), var(--accent-soft))'}}>
                    {preview ? <img src={preview} alt={`镜头 ${index + 1}`} className="h-full w-full object-cover" /> : <div className="flex h-full items-center justify-center"><ImageIcon size={20} style={{color: 'var(--fg-dim)'}} /></div>}
                    <span className="absolute left-1.5 top-1.5 rounded px-1.5 py-0.5 font-mono text-[9px]" style={{background: 'rgba(0,0,0,.58)', color: '#fff'}}>{index + 1}</span>
                    <button type="button" className="icon-btn absolute right-1.5 top-1.5 h-6 w-6" disabled={busy || (!compared && compareIDs.length >= 4)} title={compared ? '移出比较' : compareIDs.length >= 4 ? '已选 4 个镜头，请先移出一个' : '加入比较'} aria-label={`比较镜头 ${index + 1}`} aria-pressed={compared} onClick={() => toggleCompare(id)} style={{background: compared ? 'var(--warn)' : 'rgba(0,0,0,.58)', color: compared ? '#1b1608' : '#fff'}}>
                      {compared ? <Check size={11} /> : <Maximize2 size={10} />}
                    </button>
                    <span className="absolute bottom-1.5 right-1.5 rounded px-1.5 py-0.5 font-mono text-[9px]" style={{background: 'rgba(0,0,0,.58)', color: '#fff'}}>{row + 1}·{column + 1}</span>
                  </div>
                  <div className="flex min-w-0 flex-1 flex-col gap-1 p-2">
                    <button type="button" className="storyboard-grid-shot-title truncate text-left text-[11px] font-semibold" title={asText(shot?.title) || asText(shot?.visual) || asText(shot?.shot)} aria-label={`编辑镜头 ${index + 1}：${asText(shot?.title) || asText(shot?.visual) || asText(shot?.shot) || `镜头 ${index + 1}`}`} onClick={() => onOpenShot(index)}>{asText(shot?.title) || asText(shot?.visual) || asText(shot?.shot) || `镜头 ${index + 1}`}</button>
                    <div className="flex items-center gap-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>
                      <span>{Number(shot?.duration_seconds || 0)}s</span>
                      <span>·</span>
                      <span>{shotStatusLabel(shot?.status)}</span>
                    </div>
                    <div className="mt-auto flex items-center gap-1">
                      <button type="button" className="icon-btn h-6 w-6" disabled={busy || index === 0} title="前移镜头" aria-label={`前移镜头 ${index + 1}`} onClick={() => onMove(index, -1)}><ArrowLeft size={10} /></button>
                      <button type="button" className="icon-btn h-6 w-6" disabled={busy || index === shots.length - 1} title="后移镜头" aria-label={`后移镜头 ${index + 1}`} onClick={() => onMove(index, 1)}><ArrowRight size={10} /></button>
                      <button type="button" className="btn ml-auto h-6 px-2 text-[9.5px]" aria-label={`编辑镜头 ${index + 1}`} onClick={() => onOpenShot(index)}>编辑</button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      ) : <div className="rounded-lg border px-4 py-8 text-center text-[11.5px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>还没有镜头。先在列表视图中添加镜头，再回到宫格比较。</div>}

      {shots.length > layout ? <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>当前展示前 {layout} 个镜头，其余镜头可在列表查看。</div> : null}

      <div className="rounded-lg border p-3" style={{borderColor: compareShots.length ? 'var(--warn)' : 'var(--line)', background: 'var(--ink-950)'}}>
        <div className="mb-2 flex items-center gap-2">
          <span className="text-[11.5px] font-semibold">镜头比较</span>
          <span className="badge" role="status" aria-live="polite" aria-atomic="true">已选 {compareShots.length}/4{compareShots.length >= 4 ? '，已达上限' : ''}</span>
          {compareShots.length ? <button type="button" className="btn ml-auto h-7" onClick={() => onUpdateGrid({...grid, compare_shot_ids: []})}><X size={10} />清除比较</button> : null}
        </div>
        {compareShots.length ? <div className="grid gap-2 md:grid-cols-2 xl:grid-cols-4">{compareShots.map((shot: any) => {
          const id = asText(shot?.id);
          const preview = shotPreview(shot, shotAssets[id]);
          return <div key={id} className="overflow-hidden rounded-md border" style={{borderColor: 'var(--line)'}}>
            <div className="aspect-video" style={{background: 'rgba(255,255,255,.035)'}}>{preview ? <img src={preview} alt={`比较镜头 ${id}`} className="h-full w-full object-cover" /> : <div className="flex h-full items-center justify-center"><ImageIcon size={16} style={{color: 'var(--fg-dim)'}} /></div>}</div>
            <div className="p-2"><div className="truncate text-[10.5px] font-semibold">{asText(shot?.title) || asText(shot?.shot) || id}</div><div className="mt-1 line-clamp-2 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{asText(shot?.visual) || asText(shot?.prompt) || '还没有画面描述'}</div></div>
          </div>;
        })}</div> : <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>在宫格右上角勾选镜头，比较构图、时长和状态。</div>}
      </div>
    </div>
  );
}
