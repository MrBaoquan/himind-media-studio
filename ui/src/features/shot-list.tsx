import {useMemo, useState} from 'react';
import {ChevronLeft, ChevronRight, Edit3, Plus, Search, Trash2, Wand2} from 'lucide-react';
import type {ShotProduceAsset, ShotProvider} from '../types';
import {humanizeShot} from '../utils/userFacing';

export interface ShotTableProps {
  shots: any[];
  providers: ShotProvider[];
  providerLabel: (provider: ShotProvider) => string;
  assets: Record<string, ShotProduceAsset>;
  onPatch: (index: number, key: string, value: any) => void;
  onBulkPatch: (indices: number[], key: string, value: any) => void;
  onDelete: (indices: number[]) => void;
  onAdd: () => void;
  onOpen: (index: number) => void;
  onProduce: (indices: number[]) => void;
  bulkPreflight?: Array<{shotId: string; allowed: boolean; message: string; cumulativeCostCny: number}>;
  bulkResults?: Array<{shotId: string; state: 'succeeded' | 'failed' | 'skipped'; message: string}>;
  bulkEstimatedCostCny?: number;
  sceneFilter?: string;
  scenes?: any[];
  onSceneFilterChange?: (sceneId: string) => void;
  selectedShotID?: string;
}

function shotKey(shot: any, index: number): string {
  return String(shot?.id || `index:${index}`);
}

export function ShotTable({shots, providers, providerLabel, assets, onPatch, onBulkPatch, onDelete, onAdd, onOpen, onProduce, sceneFilter = '', scenes = [], onSceneFilterChange, bulkPreflight = [], bulkEstimatedCostCny = 0, bulkResults = [], selectedShotID = ''}: ShotTableProps) {
  const [query, setQuery] = useState('');
  const [providerFilter, setProviderFilter] = useState('all');
  const [statusFilter, setStatusFilter] = useState('all');
  const [pageSize, setPageSize] = useState(25);
  const [page, setPage] = useState(0);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [bulkProvider, setBulkProvider] = useState('');
  const [bulkStatus, setBulkStatus] = useState('');

  const indexed = useMemo(() => shots.map((shot, index) => ({shot, index})), [shots]);
  const unavailableProviders = useMemo(() => [...new Set(shots.map((shot) => String(shot.provider || '')))]
    .filter((id) => id && !providers.some((provider) => provider.id === id)), [shots, providers]);
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return indexed.filter(({shot}) => {
      const text = [shot.id, shot.shot, shot.beat_id, shot.visual, shot.text, shot.prompt, shot.technique].map((value) => String(value ?? '')).join(' ').toLowerCase();
      const provider = String(shot.provider ?? '');
      const status = String(shot.status ?? 'planned');
      return (!q || text.includes(q)) && (providerFilter === 'all' || provider === providerFilter) && (statusFilter === 'all' || status === statusFilter) && (!sceneFilter || String(shot.scene_id ?? '') === sceneFilter);
    });
  }, [indexed, query, providerFilter, statusFilter, sceneFilter]);
  const pageCount = Math.max(1, Math.ceil(filtered.length / pageSize));
  const currentPage = Math.min(page, pageCount - 1);
  const pageItems = filtered.slice(currentPage * pageSize, (currentPage + 1) * pageSize);
  const pageKeys = pageItems.map(({shot, index}) => shotKey(shot, index));
  const allPageSelected = pageKeys.length > 0 && pageKeys.every((key) => selected.has(key));
  const selectedIndices = indexed.filter(({shot, index}) => selected.has(shotKey(shot, index))).map(({index}) => index);
  const selectedShotIds = indexed.filter(({shot, index}) => selected.has(shotKey(shot, index))).map(({shot}) => String(shot?.id || '')).filter(Boolean);
  const visibleBulkPreflight = bulkPreflight.filter((item) => selectedShotIds.includes(item.shotId));

  function toggle(key: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key); else next.add(key);
      return next;
    });
  }
  function togglePage() {
    setSelected((prev) => {
      const next = new Set(prev);
      if (allPageSelected) pageKeys.forEach((key) => next.delete(key));
      else pageKeys.forEach((key) => next.add(key));
      return next;
    });
  }
  function applyBulk(key: 'provider' | 'status') {
    if (!selectedIndices.length) return;
    const value = key === 'provider' ? bulkProvider : bulkStatus;
    if (!value) return;
    onBulkPatch(selectedIndices, key, value);
    setSelected(new Set());
  }

  return (
    <div className="shot-table space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <label className="relative min-w-[180px] flex-1">
          <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2" style={{color: 'var(--fg-dim)'}} />
          <input className="field-input pl-7" aria-label="搜索分镜" value={query} onChange={(event) => { setQuery(event.target.value); setPage(0); }} placeholder="搜索镜头编号 / 画面 / 描述" />
        </label>
        <select className="field-input w-[150px]" aria-label="按生成方式筛选分镜" value={providerFilter} onChange={(event) => { setProviderFilter(event.target.value); setPage(0); }}>
          <option value="all">全部生成方式</option>
          {providers.map((provider) => <option key={provider.id} value={provider.id}>{provider.name}</option>)}
          {unavailableProviders.map((id) => <option key={id} value={id}>{id}（当前不可用）</option>)}
        </select>
        <select className="field-input w-[120px]" aria-label="按状态筛选分镜" value={statusFilter} onChange={(event) => { setStatusFilter(event.target.value); setPage(0); }}>
          <option value="all">全部状态</option>
          <option value="planned">待生成</option>
          <option value="ready">可生成</option>
          <option value="generated">已生成</option>
          <option value="approved">已确认</option>
          <option value="failed">需处理</option>
        </select>
        <select className="field-input w-[90px]" aria-label="每页镜头数" value={pageSize} onChange={(event) => { setPageSize(Number(event.target.value)); setPage(0); }}>
          <option value={25}>25 / 页</option>
          <option value={50}>50 / 页</option>
          <option value={100}>100 / 页</option>
        </select>
        <button type="button" className="btn btn-primary" onClick={onAdd}><Plus size={12} />新增镜头</button>
      </div>

      <div className="flex flex-wrap items-center gap-2 rounded-md border px-2 py-1.5 text-[10.5px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
        <span>共 {shots.length} 个镜头 · 当前筛选 {filtered.length} 个</span>
        {selected.size > 0 ? (
          <>
            <span className="badge badge-accent">已选 {selected.size}</span>
            <select className="field-input w-[150px]" aria-label="批量生成方式" value={bulkProvider} onChange={(event) => setBulkProvider(event.target.value)}>
              <option value="">批量设置生成方式</option>
              {providers.map((provider) => <option key={provider.id} value={provider.id}>{provider.name}</option>)}
            </select>
            <button type="button" className="btn" onClick={() => applyBulk('provider')} disabled={!bulkProvider}>应用</button>
            <select className="field-input w-[110px]" aria-label="批量镜头状态" value={bulkStatus} onChange={(event) => setBulkStatus(event.target.value)}>
              <option value="">批量设置状态</option>
              <option value="planned">待生成</option>
              <option value="ready">可生成</option>
              <option value="generated">已生成</option>
              <option value="approved">已确认</option>
              <option value="failed">需处理</option>
            </select>
            <button type="button" className="btn" onClick={() => applyBulk('status')} disabled={!bulkStatus}>应用</button>
            <button type="button" className="btn btn-primary" data-generate-production-sheet onClick={() => onProduce(selectedIndices)}><Wand2 size={11} />生成制作单 · {selectedIndices.length}</button>
            {visibleBulkPreflight.length ? <span className="w-full rounded border px-2 py-1 text-[10px]" data-generation-batch-preflight style={{borderColor: visibleBulkPreflight.some((item) => !item.allowed) ? 'rgba(230,189,62,.32)' : 'var(--line)', color: 'var(--fg-muted)'}}>预检：可提交 {visibleBulkPreflight.filter((item) => item.allowed).length} · 跳过 {visibleBulkPreflight.filter((item) => !item.allowed).length} · 本轮预计约 ¥{Number(bulkEstimatedCostCny).toFixed(2)}{visibleBulkPreflight.filter((item) => !item.allowed).map((item) => <span key={item.shotId} className="ml-1" style={{color: 'var(--warn)'}}>{item.shotId}：{item.message}</span>)}</span> : null}
            <button type="button" className="btn" onClick={() => { onDelete(selectedIndices); setSelected(new Set()); }}><Trash2 size={11} />删除选中</button>
            {bulkResults.length ? <span className="w-full rounded border px-2 py-1 text-[10px]" data-generation-batch-results style={{borderColor: 'var(--line)', color: 'var(--fg-muted)'}}>{bulkResults.map((item) => <span key={item.shotId} className="mr-2" style={{color: item.state === 'succeeded' ? 'var(--ok)' : item.state === 'failed' ? 'var(--err)' : 'var(--warn)'}}>{item.shotId}：{item.message}</span>)}</span> : null}
            <button type="button" className="btn btn-ghost ml-auto" onClick={() => setSelected(new Set())}>清除选择</button>
          </>
        ) : <span className="ml-auto">支持搜索、筛选、分页与批量操作</span>}
      </div>

      <div className="flex flex-wrap items-center gap-2 rounded-md border p-2" data-storyboard-scene-filter style={{borderColor: sceneFilter ? 'var(--accent-line)' : 'var(--line)', background: sceneFilter ? 'var(--accent-soft)' : 'transparent'}}>
        <span className="field-label">场次筛选</span>
        <select className="field-input h-7 max-w-[260px]" aria-label="按场次筛选镜头" value={sceneFilter} onChange={(event) => { setPage(0); onSceneFilterChange?.(event.target.value); }}>
          <option value="">全部场次</option>
          {scenes.map((scene, index) => <option key={String(scene?.id || index)} value={String(scene?.id || '')}>{index + 1}. {String(scene?.location || '未命名场景')}</option>)}
        </select>
        {sceneFilter ? <span className="text-[10px]" style={{color: 'var(--fg-muted)'}}>只显示本场镜头；缺失段落可回到脚本场次卡补镜。</span> : null}
      </div>
      <div className="shot-table-scroll overflow-x-auto rounded-md border" style={{borderColor: 'var(--line)'}}>
        <table aria-label="分镜列表" className="w-full min-w-[880px] border-collapse text-left text-[12px]">
          <thead>
            <tr style={{background: 'var(--ink-850)', color: 'var(--fg-dim)'}}>
              <th className="w-8 px-2 py-2"><label className="shot-selection-target"><input type="checkbox" aria-label="选择本页全部镜头" checked={allPageSelected} onChange={togglePage} /></label></th>
              <th className="w-10 px-2 py-2">#</th>
              <th className="px-2 py-2">镜头</th>
              <th className="w-20 px-2 py-2">脚本段落</th>
              <th className="w-[170px] px-2 py-2">生成方式</th>
              <th className="w-[100px] px-2 py-2">状态</th>
              <th className="w-16 px-2 py-2 text-right">时长</th>
              <th className="w-12 px-2 py-2">素材</th>
              <th className="px-2 py-2">内容</th>
              <th className="w-20 px-2 py-2" />
            </tr>
          </thead>
          <tbody>
            {pageItems.map(({shot, index}) => {
              const key = shotKey(shot, index);
              const provider = String(shot.provider || '');
              const status = String(shot.status || 'planned');
              return (
                <tr key={key} className="border-t" data-shot-id={String(shot.id || '')} data-active={selectedShotID === String(shot.id || '')} style={{borderColor: selectedShotID === String(shot.id || '') ? 'var(--accent-line)' : 'var(--line)', background: selected.has(key) || selectedShotID === String(shot.id || '') ? 'var(--accent-soft)' : 'transparent'}}>
                  <td className="px-2 py-2"><label className="shot-selection-target"><input type="checkbox" aria-label={`选择镜头 ${index + 1}`} checked={selected.has(key)} onChange={() => toggle(key)} /></label></td>
                  <td className="px-2 py-2" style={{color: 'var(--fg-dim)'}}>{index + 1}</td>
                  <td className="px-2 py-2">
                    <div className="font-medium">{String(shot.id || '—')}</div>
                    <div className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{humanizeShot(String(shot.shot || ''))}</div>
                  </td>
                  <td className="px-2 py-2" style={{color: 'var(--fg-dim)'}}>{String(shot.beat_id || '—')}</td>
                  <td className="px-2 py-2">
                    <select className="field-input h-7" aria-label={`镜头 ${index + 1} 生成方式`} value={provider} onChange={(event) => onPatch(index, 'provider', event.target.value)}>
                      <option value="">默认（程序化）</option>
                      {provider && unavailableProviders.includes(provider) ? <option value={provider}>{provider}（当前不可用）</option> : null}
                      {providers.map((item) => <option key={item.id} value={item.id}>{providerLabel(item)}</option>)}
                    </select>
                  </td>
                  <td className="px-2 py-2">
                    <select className="field-input h-7" aria-label={`镜头 ${index + 1} 状态`} value={status} onChange={(event) => onPatch(index, 'status', event.target.value)}>
                      <option value="planned">待生成</option>
                      <option value="ready">可生成</option>
                      <option value="generated">已生成</option>
                      <option value="approved">已确认</option>
                      <option value="failed">需处理</option>
                    </select>
                  </td>
                  <td className="px-2 py-2 text-right" style={{fontVariantNumeric: 'tabular-nums'}}>{Number(shot.duration_seconds) || 0}s</td>
                  <td className="px-2 py-2">{assets[String(shot.id)]?.preview_data_url ? <img src={assets[String(shot.id)].preview_data_url} alt="" className="h-9 w-9 rounded object-cover" /> : assets[String(shot.id)]?.kind === 'video' ? <span className="badge">视频</span> : <span className="text-[9px]" style={{color: 'var(--fg-dim)'}}>—</span>}</td>
                  <td className="max-w-[260px] px-2 py-2">
                    <div className="truncate" style={{color: 'var(--fg-muted)'}}>{String(shot.visual || shot.text || shot.prompt || '—')}</div>
                  </td>
                  <td className="px-2 py-2 text-right">
                    {String(shot.provider || '') === 'ai.image' ? <button type="button" className="icon-btn" title="生成预览图片" aria-label={`为镜头 ${index + 1} 生成预览图片`} onClick={() => onProduce([index])}><Wand2 size={12} /></button> : null}
                    {String(shot.provider || '') === 'ai.video' ? <button type="button" className="icon-btn" title="生成视频制作单" aria-label={`为镜头 ${index + 1} 生成视频制作单`} onClick={() => onProduce([index])}><Wand2 size={12} /></button> : null}
                    <button type="button" className="icon-btn" title="编辑镜头" aria-label={`编辑镜头 ${index + 1}`} onClick={() => onOpen(index)}><Edit3 size={12} /></button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {!pageItems.length ? <div className="p-4 text-center text-[11px]" style={{color: 'var(--fg-dim)'}}>{shots.length ? '没有匹配的镜头' : '还没有镜头，点击“新增镜头”。'}</div> : null}
      </div>

      <div className="flex items-center gap-2 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>
        <span>第 {currentPage + 1} / {pageCount} 页 · 共 {filtered.length} 个匹配</span>
        <button type="button" className="btn ml-auto" onClick={() => setPage((value) => Math.max(0, value - 1))} disabled={currentPage <= 0}><ChevronLeft size={11} />上一页</button>
        <button type="button" className="btn" onClick={() => setPage((value) => Math.min(pageCount - 1, value + 1))} disabled={currentPage >= pageCount - 1}>下一页<ChevronRight size={11} /></button>
      </div>
    </div>
  );
}
