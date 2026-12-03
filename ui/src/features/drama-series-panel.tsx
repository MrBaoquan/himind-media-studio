import {useEffect, useMemo, useState} from 'react';
import {AlertTriangle, BookOpen, CheckCircle2, ChevronRight, Clapperboard, Link2, Loader2, Plus, RefreshCw, Save, Trash2, Users} from 'lucide-react';
import {callCapability} from '../api/capability';
import {friendlyError} from '../utils/userFacing';
import {downloadLocalDraft, LocalDraftRecovery, useLocalDraft} from '../components/local-draft-recovery';
import {useConfirm} from '../components/confirm-dialog';
import {draftStorageKey} from '../utils/local-draft';
import type {CreativePackage} from '../types';

type DramaSeriesSummary = {id: string; title: string; logline?: string; genre?: string; episode_count?: number; character_count?: number; updated_at?: string};
type DramaSeries = {
  schema?: string;
  id?: string;
  title?: string;
  logline?: string;
  genre?: string;
  audience?: string;
  story_bible?: Record<string, any>;
  character_bible?: Array<Record<string, any>>;
  episodes?: Array<Record<string, any>>;
  created_at?: string;
  updated_at?: string;
};
type DramaBoard = {
  overall_readiness_percent?: number;
  episode_count?: number;
  episodes?: Array<Record<string, any>>;
  continuity?: {issues?: Array<Record<string, any>>; characters?: Array<Record<string, any>>; issue_count?: number};
};

const FIELD_CLASS = 'mt-1 w-full rounded-md border px-2 py-1.5 text-[13px] outline-none';
const FIELD_STYLE = {borderColor: 'var(--line)', background: 'var(--ink-850)', color: 'var(--fg)'};

function clone<T>(value: T): T { return JSON.parse(JSON.stringify(value ?? {})); }
function text(value: any): string { return value == null ? '' : String(value); }
function list(value: any): any[] { return Array.isArray(value) ? value : []; }
function lines(value: any): string { return Array.isArray(value) ? value.join('\n') : text(value); }
function splitLines(value: string): string[] { return value.split('\n').map((item) => item.trim()).filter(Boolean); }
function csv(value: any): string { return Array.isArray(value) ? value.join(', ') : text(value); }
function splitCSV(value: string): string[] { return value.split(',').map((item) => item.trim()).filter(Boolean); }
function blankSeries(): DramaSeries {
  return {title: '', logline: '', genre: '', audience: '', story_bible: {theme: '', tone: '', world_rules: [], visual_rules: [], continuity_rules: []}, character_bible: [], episodes: []};
}

function ReviewBadge({state}: {state: string}) {
  const tone = state === 'consistent' || state === 'passed' || state === 'ready' ? 'var(--ok)' : state === 'incomplete' || state === 'needs_review' ? 'var(--warn)' : 'var(--fg-dim)';
  const label = state === 'consistent' ? '一致' : state === 'incomplete' ? '待补齐' : state === 'needs_review' ? '待复核' : state === 'passed' ? '已通过' : state === 'ready' ? '就绪' : state || '待检查';
  return <span className="rounded px-1.5 py-0.5 text-[10px]" style={{color: tone, background: 'rgba(255,255,255,.035)'}}>{label}</span>;
}

function Field({label, value, onChange, placeholder, rows}: {label: string; value: string; onChange: (value: string) => void; placeholder?: string; rows?: number}) {
  return <label className="block min-w-0"><span className="field-label">{label}</span>{rows ? <textarea className={FIELD_CLASS} style={{...FIELD_STYLE, minHeight: rows * 18}} value={value} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} /> : <input className={FIELD_CLASS} style={FIELD_STYLE} value={value} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} />}</label>;
}

export function DramaSeriesPanel({workspace, currentCreative, onOpenCreative, onCreativeChanged, onDirtyChange, onNotice, onError}: {
  workspace: string;
  currentCreative?: CreativePackage | null;
  onOpenCreative: (creativeId: string) => void;
  onCreativeChanged?: (creative: CreativePackage) => void;
  onDirtyChange?: (dirty: boolean) => void;
  onNotice?: (message: string) => void;
  onError?: (message: string) => void;
}) {
  const confirm = useConfirm();
  const [items, setItems] = useState<DramaSeriesSummary[]>([]);
  const [selectedID, setSelectedID] = useState('');
  const [editing, setEditing] = useState<DramaSeries>(blankSeries());
  const [board, setBoard] = useState<DramaBoard | null>(null);
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [savedBase, setSavedBase] = useState('');
  const [busyText, setBusyText] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const selectionKey = draftStorageKey(workspace, 'drama-series', 'selection');
  const recovery = useLocalDraft({storageKey: draftStorageKey(workspace, selectedID || 'new-series', 'series'), base: savedBase, ready: loaded && !busy, dirty, value: editing});
  useEffect(() => {
    if (loaded && !busy) { try { localStorage.setItem(selectionKey, JSON.stringify(selectedID)); } catch { /* Draft backup reports storage failures separately. */ } }
  }, [selectionKey, selectedID, loaded, busy]);

  const selectedSummary = useMemo(() => items.find((item) => item.id === selectedID), [items, selectedID]);
  const linkedEpisode = useMemo(() => list(editing.episodes).find((episode) => text(episode.creative_id) === text(currentCreative?.id)), [editing.episodes, currentCreative?.id]);

  async function loadList(preferred: string | null = selectedID) {
    setBusy(true);
    setBusyText('正在读取短剧系列…');
    setError('');
    try {
      const result = await callCapability<{items?: DramaSeriesSummary[]}>('media.workbench.drama.series.list', {workspace_root: workspace});
      const next = result.items ?? [];
      setItems(next);
      const id = preferred === '' ? '' : preferred && next.some((item) => item.id === preferred) ? preferred : next[0]?.id || '';
      setSelectedID(id);
      if (id) await loadSeries(id); else { setEditing(blankSeries()); setSavedBase(''); setBoard(null); setDirty(false); }
      setLoaded(true);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '短剧系列读取失败，请重试。'));
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function loadSeries(id: string) {
    const result = await callCapability<{series?: DramaSeries; board?: DramaBoard}>('media.workbench.drama.series.get', {workspace_root: workspace, series_id: id});
    setEditing(clone(result.series ?? blankSeries()));
    setSavedBase(text(result.series?.updated_at));
    setBoard(result.board ?? null);
    setDirty(false);
    setSelectedID(id);
    setNotice('');
    setError('');
  }

  useEffect(() => {
    setLoaded(false);
    let preferred: string | null = null;
    try { const stored = JSON.parse(localStorage.getItem(selectionKey) || 'null'); if (typeof stored === 'string') preferred = stored; } catch { /* Open the saved list if no selection is readable. */ }
    void loadList(preferred);
  }, [workspace]);

  useEffect(() => { onDirtyChange?.(dirty); }, [dirty, onDirtyChange]);

  function patch(key: keyof DramaSeries, value: any) {
    setNotice('');
    setError('');
    setEditing((current) => ({...current, [key]: value}));
    setDirty(true);
  }

  function patchStory(key: string, value: any) {
    setNotice('');
    setError('');
    setEditing((current) => ({...current, story_bible: {...(current.story_bible || {}), [key]: value}}));
    setDirty(true);
  }

  function patchCharacter(index: number, key: string, value: any) {
    setNotice('');
    setError('');
    setEditing((current) => ({...current, character_bible: list(current.character_bible).map((item, itemIndex) => itemIndex === index ? {...item, [key]: value} : item)}));
    setDirty(true);
  }

  function patchVoice(index: number, key: string, value: any) {
    setNotice('');
    setError('');
    setEditing((current) => ({...current, character_bible: list(current.character_bible).map((item, itemIndex) => itemIndex === index ? {...item, voice_profile: {...(item.voice_profile || {}), [key]: value}} : item)}));
    setDirty(true);
  }

  function addCharacter() {
    setNotice('');
    setError('');
    setEditing((current) => ({...current, character_bible: [...list(current.character_bible), {
      id: `char-${list(current.character_bible).length + 1}`, name: '', role: '主角', appearance: '', wardrobe: '', consistency_prompt: '', negative_prompt: '', reference_assets: [], status: 'draft', continuity_key: '',
      voice_profile: {provider: 'piper', voice: '', license: '', commercial_use: false},
    }]}));
    setDirty(true);
  }

  function removeCharacter(index: number) {
    setNotice('');
    setError('');
    setEditing((current) => ({...current, character_bible: list(current.character_bible).filter((_, itemIndex) => itemIndex !== index)}));
    setDirty(true);
  }

  async function newSeries() {
    if (dirty && !await confirm({title: '放弃系列修改？', message: '当前系列尚未保存，放弃后新建系列。', confirmLabel: '放弃并新建', cancelLabel: '继续编辑', tone: 'warning'})) return;
    if (dirty) recovery.clear();
    setSelectedID('');
    setEditing(blankSeries());
    setSavedBase('');
    setBoard(null);
    setDirty(false);
    setError('');
    setNotice('已打开新系列草稿');
  }

  async function saveSeries() {
    setNotice('');
    if (!text(editing.title).trim()) { setError('先填写系列标题'); return; }
    setBusy(true);
    setBusyText('正在保存系列与角色圣经…');
    setError('');
    try {
      const result = await callCapability<{series?: DramaSeries}>('media.workbench.drama.series.save', {workspace_root: workspace, series: clone(editing)});
      const saved = result.series ?? editing;
      setEditing(clone(saved));
      setSelectedID(text(saved.id));
      setDirty(false);
      recovery.clear();
      await loadList(text(saved.id));
      setNotice('系列已保存；后续分集可以复用角色圣经');
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '系列保存失败，请重试。'));
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function addEpisode() {
    if (!selectedID) { setError('先保存系列，再添加分集'); return; }
    if (dirty) { setError('先保存系列修改，再添加分集'); return; }
    const used = new Set(list(editing.episodes).map((episode) => Number(episode.number) || 0));
    let number = 1;
    while (used.has(number)) number += 1;
    setBusy(true);
    setBusyText('正在创建分集创作稿…');
    setError('');
    try {
      const result = await callCapability<{episode?: Record<string, any>; creative?: CreativePackage}>('media.workbench.drama.episode.create', {
        workspace_root: workspace,
        series_id: selectedID,
        episode: {title: `第 ${number} 集`, number, goal: `推进《${text(editing.title)}》的主线并留下下一集钩子`, target_duration_seconds: 90, copy_characters: true},
      });
      if (result.creative) onCreativeChanged?.(result.creative);
      setNotice(`已创建第 ${number} 集，并复制系列角色圣经`);
      await loadSeries(selectedID);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '分集创建失败，请重试。'));
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function syncCharacters() {
    if (!selectedID || !currentCreative) return;
    setBusy(true);
    setBusyText('正在把角色圣经同步到当前分集…');
    setError('');
    try {
      const result = await callCapability<{creative?: CreativePackage; synced?: number}>('media.workbench.drama.character.sync', {workspace_root: workspace, series_id: selectedID, creative_id: currentCreative.id});
      if (result.creative) onCreativeChanged?.(result.creative);
      setNotice(`已同步 ${result.synced ?? 0} 个角色；声纹、参考资产和连续性键写入当前分集`);
      await loadSeries(selectedID);
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '角色同步失败，请重试。'));
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function refreshBoard() {
    if (!selectedID) return;
    setBusy(true);
    setBusyText('正在汇总整集制作板…');
    try {
      const result = await callCapability<{board?: DramaBoard}>('media.workbench.drama.production.board', {workspace_root: workspace, series_id: selectedID});
      setBoard(result.board ?? null);
      setNotice('制作板已刷新');
    } catch (err) {
      setError(friendlyError(err instanceof Error ? err.message : String(err), '制作板刷新失败，请重试。'));
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function selectSeries(id: string) {
    if (id === selectedID) return;
    if (dirty && !await confirm({title: '放弃系列修改？', message: '当前系列尚未保存，放弃后切换系列。', confirmLabel: '放弃并切换', cancelLabel: '继续编辑', tone: 'warning'})) return;
    if (dirty) recovery.clear();
    setBusy(true);
    setBusyText('正在打开系列…');
    void loadSeries(id).catch((err) => setError(friendlyError(err instanceof Error ? err.message : String(err), '系列读取失败，请重试。'))).finally(() => { setBusy(false); setBusyText(''); });
  }

  const episodes = list(editing.episodes);
  const characters = list(editing.character_bible);
  const continuityIssues = list(board?.continuity?.issues);
  const overall = Number(board?.overall_readiness_percent) || 0;

  return (
    <div className="space-y-3" data-testid="drama-series-panel">
      <LocalDraftRecovery recovery={recovery} busy={busy || dirty} onRestore={(draft) => {
        if (text(draft.id) !== selectedID) { setError('草稿与当前系列不匹配，请下载后核对。'); return false; }
        setEditing(clone(draft)); setDirty(true); setNotice('已恢复本机草稿，保存系列后才会写入项目。');
      }} />
      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-0 flex-1">
          <div className="text-[12px] font-semibold">短剧系列</div>
          <div className="text-[12px]" style={{color: 'var(--fg-dim)'}}>管理跨集故事与角色设定；每一集单独保存创作稿。</div>
        </div>
        <button type="button" className="btn" onClick={newSeries} disabled={busy}><Plus size={11} />新建系列</button>
        <button type="button" className="btn btn-primary" onClick={() => void saveSeries()} disabled={busy}><Save size={11} />{busy ? '处理中…' : '保存系列'}</button>
      </div>

      {busy ? <div className="rounded-md border px-3 py-2 text-[11px]" style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)', color: 'var(--accent)'}}>{busyText}</div> : null}
      {error ? <div role="alert" className="flex flex-wrap items-start gap-2 rounded-md border px-3 py-2 text-[12px]" style={{borderColor: 'var(--status-error)', background: 'var(--status-error-soft)', color: 'var(--status-error)'}}><AlertTriangle size={14} className="mt-0.5 shrink-0" /><span className="min-w-0 flex-1">{error}</span>{dirty ? <button type="button" className="btn" onClick={() => downloadLocalDraft({schema: 'himind.local-draft.v1', key: draftStorageKey(workspace, selectedID || 'new-series', 'series'), base: savedBase, savedAt: new Date().toISOString(), value: editing})}>下载当前草稿</button> : null}</div> : null}
      {notice ? <div role="status" className="rounded-md border px-3 py-2 text-[12px]" style={{borderColor: 'var(--status-success)', background: 'var(--status-success-soft)', color: 'var(--status-success)'}}>{notice}</div> : null}

      <div className="grid gap-3 lg:grid-cols-[240px_minmax(0,1fr)]">
        <section className="rounded-lg border p-2" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
          <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><BookOpen size={12} />系列列表</div>
          <div className="space-y-1">
            {items.map((item) => <button key={item.id} type="button" className="w-full rounded-md border p-2 text-left" style={{borderColor: item.id === selectedID ? 'var(--accent-line)' : 'transparent', background: item.id === selectedID ? 'var(--accent-soft)' : 'rgba(255,255,255,.018)'}} onClick={() => selectSeries(item.id)}><div className="truncate text-[11px] font-medium">{item.title}</div><div className="mt-1 flex flex-wrap gap-1.5 text-[10px]" style={{color: 'var(--fg-dim)'}}><span>{item.episode_count ?? 0} 集</span><span>·</span><span>{item.character_count ?? 0} 角色</span></div></button>)}
            {!items.length ? <div className="rounded-md border px-2 py-3 text-[10.5px] leading-4" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>还没有系列。新建一个系列后，分集会在右侧列表中出现。</div> : null}
          </div>
        </section>

        <div className="space-y-3">
          <section className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
            <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><Clapperboard size={12} />系列设定</div>
            <div className="grid gap-2 md:grid-cols-2">
              <Field label="系列标题" value={text(editing.title)} onChange={(value) => patch('title', value)} placeholder="例如：夜班公交" />
              <Field label="类型 / 受众" value={text(editing.genre)} onChange={(value) => patch('genre', value)} placeholder="都市悬疑 · 18–35 岁" />
              <div className="md:col-span-2"><Field label="一句话系列故事" value={text(editing.logline)} onChange={(value) => patch('logline', value)} placeholder="谁在什么世界阻力下，持续追求什么" /></div>
              <Field label="主题" value={text(editing.story_bible?.theme)} onChange={(value) => patchStory('theme', value)} />
              <Field label="语气" value={text(editing.story_bible?.tone)} onChange={(value) => patchStory('tone', value)} />
              <Field label="世界规则（每行一条）" value={lines(editing.story_bible?.world_rules)} onChange={(value) => patchStory('world_rules', splitLines(value))} rows={3} />
              <Field label="连续性规则（每行一条）" value={lines(editing.story_bible?.continuity_rules)} onChange={(value) => patchStory('continuity_rules', splitLines(value))} rows={3} />
            </div>
          </section>

          <section className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
            <div className="mb-2 flex flex-wrap items-center gap-2"><div className="flex items-center gap-2 text-[11px] font-semibold"><Users size={12} />角色圣经 · {characters.length}</div><button type="button" className="btn ml-auto h-7" onClick={addCharacter} disabled={busy}><Plus size={10} />添加角色</button>{selectedID ? <button type="button" className="btn h-7" onClick={() => void syncCharacters()} disabled={busy || !currentCreative} title={currentCreative ? '把角色圣经同步到当前打开的分集' : '先在左侧打开一个分集'}><Link2 size={10} />同步到当前集</button> : null}</div>
            <div className="space-y-2">
              {characters.map((character, index) => <article key={`${text(character.id)}-${index}`} className="rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
                <div className="mb-2 flex flex-wrap items-center gap-1.5"><span className="badge">角色 {index + 1}</span><span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>{text(character.name) || '未命名'}</span><button type="button" className="icon-btn ml-auto" onClick={() => removeCharacter(index)}><Trash2 size={11} /></button></div>
                <div className="grid gap-2 md:grid-cols-3">
                  <Field label="姓名" value={text(character.name)} onChange={(value) => patchCharacter(index, 'name', value)} />
                  <Field label="定位" value={text(character.role)} onChange={(value) => patchCharacter(index, 'role', value)} />
                  <Field label="外观 / 连续性描述" value={text(character.appearance)} onChange={(value) => patchCharacter(index, 'appearance', value)} rows={2} />
                  <Field label="服装" value={text(character.wardrobe)} onChange={(value) => patchCharacter(index, 'wardrobe', value)} />
                  <Field label="不要出现" value={text(character.negative_prompt)} onChange={(value) => patchCharacter(index, 'negative_prompt', value)} rows={2} />
                  <Field label="声音许可" value={text(character.voice_profile?.license)} onChange={(value) => patchVoice(index, 'license', value)} />
                </div>
                <details className="creative-support mt-2"><summary>关联与声音参数</summary><div className="grid gap-2 pt-2 md:grid-cols-2">
                  <Field label="角色 ID" value={text(character.id)} onChange={(value) => patchCharacter(index, 'id', value)} />
                  <Field label="连续性键" value={text(character.continuity_key)} onChange={(value) => patchCharacter(index, 'continuity_key', value)} placeholder="跨集复用同一角色时保持一致" />
                  <Field label="参考资产（逗号分隔）" value={csv(character.reference_assets)} onChange={(value) => patchCharacter(index, 'reference_assets', splitCSV(value))} />
                  <Field label="固定提示词" value={text(character.consistency_prompt)} onChange={(value) => patchCharacter(index, 'consistency_prompt', value)} rows={2} />
                  <Field label="音色 Provider" value={text(character.voice_profile?.provider)} onChange={(value) => patchVoice(index, 'provider', value)} />
                  <Field label="音色 / Voice" value={text(character.voice_profile?.voice)} onChange={(value) => patchVoice(index, 'voice', value)} />
                </div></details>
                <label className="mt-2 flex items-center gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}><input type="checkbox" checked={character.voice_profile?.commercial_use === true} onChange={(event) => patchVoice(index, 'commercial_use', event.target.checked)} />已确认该音色可用于正式发布</label>
              </article>)}
              {!characters.length ? <div className="rounded-md border px-2 py-3 text-[10.5px] leading-4" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>还没有角色圣经。角色 ID、声纹、参考资产和连续性键会随分集一起保存。</div> : null}
            </div>
          </section>

          <section className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
            <div className="mb-2 flex flex-wrap items-center gap-2"><div className="flex items-center gap-2 text-[11px] font-semibold"><Clapperboard size={12} />分集 · {episodes.length}</div>{selectedID ? <button type="button" className="btn ml-auto h-7" onClick={() => void addEpisode()} disabled={busy || dirty}><Plus size={10} />添加分集</button> : null}</div>
            <div className="space-y-1">
              {episodes.map((episode) => {
                const row = list(board?.episodes).find((item) => text(item.episode_id) === text(episode.id));
                const creativeID = text(episode.creative_id);
                return <div key={text(episode.id)} className="flex flex-wrap items-center gap-2 rounded-md border px-2 py-2" style={{borderColor: 'var(--line)'}}>
                  <span className="badge">第 {text(episode.number)} 集</span>
                  <span className="min-w-0 flex-1 truncate text-[11px]">{text(episode.title) || '未命名分集'}</span>
                  <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>{row ? `${row.readiness_percent ?? 0}% · ${list(row.blockers).length} 阻断` : '待创建制作板'}</span>
                  {creativeID ? <button type="button" className="btn h-7" onClick={() => onOpenCreative(creativeID)}><ChevronRight size={10} />打开分集</button> : <span className="badge" style={{color: 'var(--warn)'}}>未关联创作稿</span>}
                </div>;
              })}
              {!episodes.length ? <div className="rounded-md border px-2 py-3 text-[10.5px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>还没有分集。保存系列后添加第一集。</div> : null}
            </div>
          </section>

          <section className="rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
            <div className="mb-2 flex flex-wrap items-center gap-2"><div className="flex items-center gap-2 text-[11px] font-semibold"><CheckCircle2 size={12} />整集制作板</div><button type="button" className="btn ml-auto h-7" onClick={() => void refreshBoard()} disabled={busy || !selectedID}><RefreshCw size={10} />刷新</button></div>
            <div className="mb-2 flex flex-wrap items-center gap-3 text-[10.5px]"><span>系列就绪度 <b style={{color: overall >= 80 ? 'var(--ok)' : overall >= 40 ? 'var(--warn)' : 'var(--err)'}}>{overall}%</b></span><span style={{color: 'var(--fg-dim)'}}>{board?.episode_count ?? episodes.length} 集 · {continuityIssues.length} 个连续性问题</span>{linkedEpisode ? <span className="badge" style={{color: 'var(--accent)'}}>当前打开第 {text(linkedEpisode.number)} 集</span> : null}</div>
            <div className="space-y-1">
              {list(board?.episodes).map((row) => <div key={text(row.episode_id)} className="rounded-md border p-2" style={{borderColor: list(row.blockers).length ? 'rgba(255,120,120,.35)' : 'var(--line)'}}>
                <div className="flex flex-wrap items-center gap-2"><span className="text-[11px] font-medium">第 {text(row.number)} 集 · {text(row.title)}</span><span className="badge">{text(row.stage) || 'story'}</span><ReviewBadge state={list(row.blockers).length ? 'needs_review' : 'ready'} /><span className="ml-auto font-mono text-[10px]" style={{color: Number(row.readiness_percent) >= 80 ? 'var(--ok)' : 'var(--warn)'}}>{text(row.readiness_percent)}%</span></div>
                <div className="mt-1 flex flex-wrap gap-2 text-[10px]" style={{color: 'var(--fg-dim)'}}><span>角色 {text(row.counts?.characters)}</span><span>场次 {text(row.counts?.scenes)}</span><span>段落 {text(row.counts?.beats)}</span><span>镜头 {text(row.counts?.shots)}</span><span>采用 Take {text(row.counts?.selected_takes)}</span>{row.next_action ? <span style={{color: 'var(--accent)'}}>下一步：{text(row.next_action.label)}</span> : null}</div>
                {list(row.blockers).length ? <div className="mt-1 text-[10px]" style={{color: 'var(--danger)'}}>{list(row.blockers).map((item) => text(item.message)).join('；')}</div> : null}
                {list(row.warnings).length ? <div className="mt-1 text-[10px]" style={{color: 'var(--warn)'}}>{list(row.warnings).map((item) => text(item.message)).join('；')}</div> : null}
              </div>)}
              {!list(board?.episodes).length ? <div className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>制作板会在创建分集后汇总脚本、镜头、Take、QA、连续性和时间线状态。</div> : null}
            </div>
            {continuityIssues.length ? <div className="mt-2 rounded-md border p-2" style={{borderColor: 'rgba(230,189,62,.28)', background: 'rgba(155,111,48,.035)'}}><div className="text-[10px] font-medium" style={{color: 'var(--warn)'}}>角色连续性待处理</div><div className="mt-1 space-y-1">{continuityIssues.map((item, index) => <div key={`${text(item.code)}-${index}`} className="text-[10px] leading-4" style={{color: 'var(--fg-muted)'}}>{text(item.message)}</div>)}</div></div> : null}
          </section>
        </div>
      </div>
      {selectedSummary ? <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>上次更新 {text(selectedSummary.updated_at)}</div> : null}
    </div>
  );
}
