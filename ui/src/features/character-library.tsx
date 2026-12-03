import {useEffect, useMemo, useRef, useState} from 'react';
import {Archive, Bot, Check, ChevronDown, CircleAlert, Image as ImageIcon, Link2, Loader2, Lock, Palette, Plus, RefreshCw, Save, Search, ShieldCheck, SlidersHorizontal, Sparkles, Trash2, UserRound, Users, Volume2, Wand2, X} from 'lucide-react';
import {callCapability, readPreviewFile} from '../api/capability';
import {useConfirm} from '../components/confirm-dialog';
import type {CreativePackage} from '../types';
import {CHARACTER_REQUIRED_VIEWS, CHARACTER_VIEW_LABELS, characterAssignedToCreative, characterCoverageCopy, characterReferenceAssets, characterStatusLabel, characterUsageSummary, characterViewSlots} from '../utils/character-library';
import {friendlyError} from '../utils/userFacing';

type CharacterRecord = Record<string, any>;
type GenerationRecord = Record<string, any>;

type CharacterLibraryPanelProps = {
  workspace: string;
  currentCreative?: CreativePackage | null;
  onCreativeChange?: (creative: CreativePackage) => void;
  onNotice?: (message: string) => void;
  onError?: (message: string) => void;
  focusCharacterId?: string;
  onClose?: () => void;
  onUseInCanvas?: (character: CharacterRecord) => void;
};

const FIELD = 'field-input';
const SMALL_FIELD = 'field-input h-8 text-[11px]';

function clone<T>(value: T): T { return JSON.parse(JSON.stringify(value ?? {})); }
function text(value: any): string { return value == null ? '' : String(value); }
function list(value: any): any[] { return Array.isArray(value) ? value : []; }
function record(value: any): Record<string, any> { return value && typeof value === 'object' && !Array.isArray(value) ? value : {}; }
function csv(value: any): string { return list(value).join(', '); }
function splitCSV(value: string): string[] { return value.split(',').map((item) => item.trim()).filter(Boolean); }

function blankCharacter(): CharacterRecord {
  return {
    id: '', name: '', role: '主角', status: 'draft', tags: [], appearance: '', wardrobe: '', personality: '',
    consistency_prompt: '', negative_prompt: '', reference_assets: [], continuity_key: '',
    license: {type: 'unknown', commercial_use: false, attribution: '', source: '', notes: ''},
    voice_profile: {provider: 'piper', voice: 'zh_CN-huayan-medium', model: '', license: '', commercial_use: false, status: 'draft', fingerprint: '', samples: []},
    views: CHARACTER_REQUIRED_VIEWS.map((view) => ({view, path: '', asset_id: '', status: 'draft', notes: ''})),
    wardrobe_states: [{id: 'default', label: '默认服装', status: 'draft', notes: '', reference_assets: []}],
  };
}

export function CharacterImage({workspace, path, alt, className = ''}: {workspace: string; path: string; alt: string; className?: string}) {
  const [url, setUrl] = useState('');
  const [failed, setFailed] = useState(false);
  const currentURL = useRef('');
  useEffect(() => {
    let cancelled = false;
    if (currentURL.current) URL.revokeObjectURL(currentURL.current);
    currentURL.current = '';
    setUrl('');
    setFailed(false);
    if (!path) return () => { cancelled = true; };
    void readPreviewFile(workspace, path).then((result) => {
      if (cancelled) return;
      const buffer = new ArrayBuffer(result.bytes.byteLength);
      new Uint8Array(buffer).set(result.bytes);
      const next = URL.createObjectURL(new Blob([buffer], {type: result.kind || 'image/png'}));
      currentURL.current = next;
      setUrl(next);
    }).catch(() => { if (!cancelled) setFailed(true); });
    return () => {
      cancelled = true;
      if (currentURL.current) URL.revokeObjectURL(currentURL.current);
      currentURL.current = '';
    };
  }, [workspace, path]);
  if (!path || failed) return <div className={`flex items-center justify-center ${className}`} style={{background: 'var(--ink-850)', color: 'var(--fg-dim)'}}><ImageIcon size={18} /></div>;
  if (!url) return <div className={`flex items-center justify-center ${className}`} style={{background: 'var(--ink-850)', color: 'var(--fg-dim)'}}><Loader2 size={16} className="animate-spin" /></div>;
  return <img src={url} alt={alt} className={className} style={{objectFit: 'cover'}} />;
}

function VoiceSamplePlayer({workspace, path, label}: {workspace: string; path: string; label: string}) {
  const [url, setUrl] = useState('');
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let cancelled = false;
    let current = '';
    setUrl('');
    setFailed(false);
    if (!path) return () => { cancelled = true; };
    void readPreviewFile(workspace, path).then((result) => {
      if (cancelled) return;
      const buffer = new ArrayBuffer(result.bytes.byteLength);
      new Uint8Array(buffer).set(result.bytes);
      current = URL.createObjectURL(new Blob([buffer], {type: result.kind || 'audio/wav'}));
      setUrl(current);
    }).catch(() => { if (!cancelled) setFailed(true); });
    return () => {
      cancelled = true;
      if (current) URL.revokeObjectURL(current);
    };
  }, [workspace, path]);
  if (!path) return null;
  if (failed) return <div className="text-[9px]" style={{color: 'var(--err)'}}>声音样本无法读取</div>;
  if (!url) return <div className="text-[9px]" style={{color: 'var(--fg-dim)'}}>正在加载声音样本…</div>;
  return <audio controls preload="metadata" src={url} aria-label={label} style={{width: '100%', height: 32}} />;
}

function CoverageBadge({character}: {character: unknown}) {
  const copy = characterCoverageCopy(character);
  const color = copy.tone === 'ok' ? 'var(--ok)' : copy.tone === 'warn' ? 'var(--warn)' : copy.tone === 'error' ? 'var(--err)' : 'var(--fg-dim)';
  return <span className="rounded px-1.5 py-0.5 text-[9.5px]" style={{color, background: 'rgba(255,255,255,.035)'}}>{copy.percent}% · {copy.label}</span>;
}

function GenerationStateBadge({generation}: {generation: GenerationRecord}) {
  const status = text(generation.status) || 'planned';
  const summary = record(generation.summary);
  const label = status === 'planned' ? '蓝图待生成' : status === 'queued' ? '已排队' : status === 'running' ? `生成中 ${Number(summary.ready) || 0}/${Number(summary.total) || 0}` : status === 'adopted' ? '已采纳' : status === 'failed' ? '生成失败' : '待视觉确认';
  const color = status === 'needs_review' ? 'var(--warn)' : status === 'adopted' ? 'var(--ok)' : status === 'failed' ? 'var(--err)' : 'var(--accent)';
  return <span className="badge" style={{color}}>{status === 'running' || status === 'queued' ? <Loader2 size={9} className="animate-spin" /> : status === 'adopted' ? <Check size={9} /> : <Sparkles size={9} />}{label}</span>;
}

function ViewState({view}: {view: Record<string, any>}) {
  const status = text(view.status) || 'pending';
  const qa = record(view.qa);
  const label = status === 'ready' ? '待采纳' : status === 'running' ? '生成中' : status === 'failed' ? '失败' : status === 'accepted' ? '已采用' : status === 'pending' ? '未生成' : status;
  const color = status === 'ready' ? 'var(--warn)' : status === 'failed' ? 'var(--err)' : status === 'accepted' ? 'var(--ok)' : 'var(--fg-dim)';
  return <div className="flex flex-wrap items-center gap-1.5"><span className="badge" style={{color}}>{label}</span>{qa.state ? <span className="badge" style={{color: qa.state === 'pass' ? 'var(--ok)' : qa.state === 'needs_review' ? 'var(--warn)' : 'var(--fg-dim)'}}>QA {qa.state === 'pass' ? '通过' : qa.state === 'needs_review' ? '需确认' : '未评估'}</span> : null}</div>;
}
export function CharacterLibraryPanel({workspace, currentCreative, onCreativeChange, onNotice, onError, focusCharacterId = '', onClose, onUseInCanvas}: CharacterLibraryPanelProps) {
  const confirm = useConfirm();
  const [items, setItems] = useState<CharacterRecord[]>([]);
  const [selectedID, setSelectedID] = useState('');
  const [editing, setEditing] = useState<CharacterRecord>(blankCharacter);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [historyCount, setHistoryCount] = useState(0);
  const [instruction, setInstruction] = useState('');
  const [referenceAssets, setReferenceAssets] = useState<string[]>([]);
  const [generation, setGeneration] = useState<GenerationRecord | null>(null);
  const [viewInstructions, setViewInstructions] = useState<Record<string, string>>({});
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [generationTargets, setGenerationTargets] = useState<string[]>([]);
  const [directorMode, setDirectorMode] = useState<'identity' | 'wardrobe' | 'voice'>('identity');
  const [voiceDraft, setVoiceDraft] = useState<CharacterRecord | null>(null);
  const [allowRestrictedVoice, setAllowRestrictedVoice] = useState(false);

  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return items;
    return items.filter((item) => [item.id, item.name, item.role, item.appearance, item.wardrobe, csv(item.tags)].join(' ').toLowerCase().includes(needle));
  }, [items, query]);
  const selectedAssigned = Boolean(editing.id && characterAssignedToCreative(editing, currentCreative));
  const usage = characterUsageSummary(editing);
  const generationSummary = record(generation?.summary);
  const wardrobeGeneration = text(generation?.mode) === 'wardrobe_variant';
  const wardrobeStates = list(editing.wardrobe_states).map(record);
  const generationHasReadyViews = list(generation?.views).some((view: any) => text(view.status) === 'ready' && text(view.path));
  const creativeAssets = useMemo(() => characterReferenceAssets(currentCreative), [currentCreative]);

  function notify(value: string) { setNotice(value); onNotice?.(value); }
  function fail(value: string) { setError(value); onError?.(value); }

  async function loadLatestGeneration(characterID: string) {
    if (!characterID) { setGeneration(null); return; }
    try {
      const result = await callCapability<{items?: GenerationRecord[]}>('media.workbench.character.generation.list', {workspace_root: workspace, character_id: characterID, limit: 8});
      const next = list(result.items);
      const latest = next[0] || null;
      setGeneration(latest);
      setDirectorMode(text(latest?.mode) === 'wardrobe_variant' ? 'wardrobe' : 'identity');
    } catch {
      setGeneration(null);
    }
  }

  async function refreshLibrary(preferred = selectedID) {
    setBusy(true);
    setError('');
    try {
      const result = await callCapability<{items?: CharacterRecord[]}>('media.workbench.character.library.list', {workspace_root: workspace});
      const next = list(result.items);
      setItems(next);
      const nextID = preferred && next.some((item) => text(item.id) === preferred) ? preferred : text(next[0]?.id);
      setSelectedID(nextID);
      if (nextID) {
        const detail = await callCapability<any>('media.workbench.character.library.get', {workspace_root: workspace, character_id: nextID});
        setEditing(clone(record(detail.character)));
        setHistoryCount(Number(detail.history_count) || 0);
        await loadLatestGeneration(nextID);
      } else {
        setEditing(blankCharacter());
        setHistoryCount(0);
        setGeneration(null);
      }
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '角色库读取失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => { void refreshLibrary(focusCharacterId || ''); }, [workspace, focusCharacterId]);

  useEffect(() => {
    const status = text(generation?.status);
    const generationID = text(generation?.generation_id);
    if (!generationID || (status !== 'queued' && status !== 'running')) return;
    let cancelled = false;
    const timer = window.setInterval(() => {
      void callCapability<any>('media.workbench.character.generation.get', {workspace_root: workspace, generation_id: generationID}).then((result) => {
        if (cancelled) return;
        const next = record(result.generation);
        setGeneration(next);
        if (text(next.status) !== 'queued' && text(next.status) !== 'running') {
          notify(text(next.status) === 'failed' ? '角色视图生成失败，请查看每个视图的错误后重试。' : '角色视图已生成，请先检查视觉 QA 再决定是否采纳。');
        }
      }).catch(() => {});
    }, 1400);
    return () => { cancelled = true; window.clearInterval(timer); };
  }, [generation?.generation_id, generation?.status, workspace]);

  async function selectCharacter(id: string) {
    if (!id) return;
    setBusy(true);
    setError('');
    try {
      const detail = await callCapability<any>('media.workbench.character.library.get', {workspace_root: workspace, character_id: id});
      setSelectedID(id);
      setEditing(clone(record(detail.character)));
      setHistoryCount(Number(detail.history_count) || 0);
      setInstruction('');
      setReferenceAssets([]);
      setDirectorMode('identity');
      setVoiceDraft(null);
      setAllowRestrictedVoice(false);
      await loadLatestGeneration(id);
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '角色读取失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  function newAICreation() {
    setSelectedID('');
    setEditing(blankCharacter());
    setHistoryCount(0);
    setGeneration(null);
    setInstruction('');
    setReferenceAssets([]);
    setDirectorMode('identity');
    setVoiceDraft(null);
    setAllowRestrictedVoice(false);
    setNotice('');
    setError('');
  }

  function toggleReference(id: string) {
    setReferenceAssets((current) => current.includes(id) ? current.filter((item) => item !== id) : current.length >= 8 ? current : [...current, id]);
  }

  function patch(key: string, value: any) { setEditing((current) => ({...current, [key]: value})); }
  function patchNested(key: string, nestedKey: string, value: any) { setEditing((current) => ({...current, [key]: {...record(current[key]), [nestedKey]: value}})); }

  function upsertView(view: string, patchValue: Record<string, any>) {
    setEditing((current) => {
      const views = list(current.views).map(record);
      const existing = views.findIndex((item) => text(item.view) === view);
      const next = existing >= 0 ? {...views[existing], ...patchValue, view} : {view, status: 'draft', ...patchValue};
      if (existing >= 0) views[existing] = next; else views.push(next);
      return {...current, views};
    });
  }

  function addVoiceSample() {
    setEditing((current) => {
      const voice = record(current.voice_profile);
      const samples = list(voice.samples).map(record);
      samples.push({id: `voice-sample-${samples.length + 1}`, label: '', path: '', status: 'draft', notes: ''});
      return {...current, voice_profile: {...voice, samples}};
    });
  }

  function patchVoiceSample(index: number, key: string, value: any) {
    setEditing((current) => {
      const voice = record(current.voice_profile);
      const samples = list(voice.samples).map(record);
      samples[index] = {...(samples[index] || {}), [key]: value};
      return {...current, voice_profile: {...voice, samples}};
    });
  }

  function removeVoiceSample(index: number) {
    setEditing((current) => {
      const voice = record(current.voice_profile);
      return {...current, voice_profile: {...voice, samples: list(voice.samples).filter((_: any, itemIndex: number) => itemIndex !== index)}};
    });
  }

  async function planCharacter(targetViews?: string[], modeOverride?: 'identity' | 'wardrobe') {
    if (busy) return;
    const prompt = instruction.trim();
    const mode = modeOverride || directorMode;
    if (!prompt) { fail(mode === 'wardrobe' ? '先写下想要的服装场景、风格或修改意见。' : selectedID ? '先写下你想修改角色的地方。' : '先用一句话描述你想创建的角色。'); return; }
    if (mode === 'wardrobe' && !selectedID) { fail('先选择一个已有角色，再设计服装变体。'); return; }
    setBusy(true);
    setError('');
    try {
      const requestedViews = targetViews?.length ? targetViews : generationTargets.length ? generationTargets : mode === 'identity' && selectedID && missingViews.length ? missingViews : undefined;
      const result = await callCapability<any>('media.workbench.character.plan', {
        workspace_root: workspace, character_id: selectedID || undefined, instruction: prompt,
        reference_assets: referenceAssets,
        target_views: requestedViews,
        generation_mode: mode === 'wardrobe' ? 'wardrobe_variant' : selectedID ? 'view_set' : 'blueprint',
      });
      const next = record(result.generation);
      setGeneration(next);
      setDirectorMode(mode);
      notify(mode === 'wardrobe' ? 'AI 已形成服装变体方案。确认服装方向和费用后再生成；未采纳不会写入角色版本。' : 'AI 已形成角色蓝图。确认无误后，再生成标准视图；这一步可能产生图片费用。');
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), 'AI 角色规划没有完成，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function generateVoiceDraft() {
    if (!selectedID || busy) { fail('先选择一个已有角色。'); return; }
    const textValue = instruction.trim();
    if (!textValue) { fail('先写一句想让角色试说的台词。'); return; }
    const voice = record(editing.voice_profile);
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.voice.generate', {
        workspace_root: workspace, character_id: selectedID, text: textValue, name: 'AI 声纹样本',
        voice_provider: text(voice.provider) || undefined, voice: text(voice.voice) || undefined,
        voice_model: text(voice.model) || undefined, voice_license: text(voice.license) || undefined,
        voice_commercial_use: Boolean(voice.commercial_use), voice_rate: 4, allow_restricted_voice: allowRestrictedVoice,
      });
      if (text(result.state) === 'blocked') {
        const blockers = list(result.blockers).map((item: any) => text(item?.message || item)).filter(Boolean).join('；');
        throw new Error(blockers || '声音样本生成失败。');
      }
      setVoiceDraft(record(result.sample));
      notify('声音样本已生成，可先试听再绑定到角色。');
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '声音样本生成失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function bindVoiceDraft() {
    if (!voiceDraft || !selectedID || busy) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.voice.bind', {
        workspace_root: workspace, character_id: selectedID, expected_revision: Number(editing.revision) || undefined, sample: voiceDraft,
      });
      const character = record(result.character);
      setEditing(clone(character));
      setSelectedID(text(character.id));
      setVoiceDraft(null);
      await refreshLibrary(text(character.id));
      notify('声音样本已绑定到角色，并创建新的角色版本。');
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '声音样本绑定失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function generateViews() {
    if (!generation || busy) return;
    const wardrobe = text(generation.mode) === 'wardrobe_variant';
    const viewCount = list(generation.target_views).length || CHARACTER_REQUIRED_VIEWS.length;
    const accepted = await confirm({
      title: wardrobe ? '生成服装变体视图？' : '生成角色标准视图？',
      message: wardrobe ? `将生成 ${viewCount} 个服装变体视图，并保持角色身份一致。请求会发送给当前配置的图片服务，可能产生费用。` : `将生成 ${viewCount} 个标准视图。请求会发送给当前配置的图片服务，可能产生费用。`,
      details: wardrobe ? '结果先进入服装变体草稿，不会覆盖标准视图；视觉 QA 后再决定采纳。' : '生成结果先进入待审草稿，不会自动覆盖角色库；视觉 QA 后由你决定采纳哪些视图。',
      confirmLabel: '确认并生成', cancelLabel: '暂不生成', tone: 'warning',
    });
    if (!accepted) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.generate', {workspace_root: workspace, generation_id: text(generation.generation_id), confirmed: true});
      setGeneration(record(result.generation));
      notify(wardrobe ? '服装变体生成任务已提交，视图状态会自动更新。' : '生成任务已提交，可以继续检查蓝图；视图状态会自动更新。');
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), wardrobe ? '服装变体生成没有启动，请重试。' : '角色视图生成没有启动，请重试。'));
    } finally { setBusy(false); }
  }

  async function regenerateView(view: string) {
    if (!generation || busy) return;
    const direction = text(viewInstructions[view]).trim();
    if (!direction) { fail(`先写一句对${CHARACTER_VIEW_LABELS[view] || view}的修改意见。`); return; }
    const accepted = await confirm({
      title: `重新生成${CHARACTER_VIEW_LABELS[view] || view}？`, message: '只会替换这个视图的候选结果，其他视图和已采纳角色版本不受影响。请求可能产生图片费用。',
      details: '新结果仍先进入待审草稿；未点击采纳前不会写入角色库。', confirmLabel: '确认重生成', cancelLabel: '取消', tone: 'warning',
    });
    if (!accepted) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.view.regenerate', {
        workspace_root: workspace, generation_id: text(generation.generation_id), target_views: [view], instruction: direction, confirmed: true,
      });
      setGeneration(record(result.generation));
      setViewInstructions((current) => ({...current, [view]: ''}));
      notify(`正在按你的意见重新生成${CHARACTER_VIEW_LABELS[view] || view}。`);
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '单视图重生成没有启动，请重试。'));
    } finally { setBusy(false); }
  }

  async function refreshGenerationQA() {
    if (!generation || busy) return;
    setBusy(true); setError('');
    try {
      const readyViews = list(generation.views).filter((view: any) => text(view.status) === 'ready' && text(view.path)).map((view: any) => text(view.view)).filter(Boolean);
      const result = await callCapability<any>('media.workbench.character.generation.qa', {workspace_root: workspace, generation_id: text(generation.generation_id), target_views: readyViews});
      setGeneration(record(result.generation));
      notify(`已重新检查 ${Number(result.checked) || 0} 个视图的视觉 QA。`);
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '视觉 QA 重新检查失败，请重试。'));
    } finally {
      setBusy(false);
    }
  }

  async function acceptGeneration(views?: string[]) {
    if (!generation || busy) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.generation.accept', {workspace_root: workspace, generation_id: text(generation.generation_id), target_views: views});
      const character = record(result.character);
      setGeneration(record(result.generation));
      setSelectedID(text(character.id));
      setEditing(clone(character));
      await refreshLibrary(text(character.id));
      notify(views?.length ? `已采纳 ${views.map((view) => CHARACTER_VIEW_LABELS[view] || view).join('、')}。` : '已采纳整套生成结果并写入角色库。');
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '采纳失败，角色库没有被修改。'));
    } finally { setBusy(false); }
  }
  async function saveCharacter() {
    if (busy) return;
    setBusy(true); setError('');
    try {
      const payload = {...editing, id: text(editing.id).trim() || undefined, continuity_key: text(editing.continuity_key).trim() || text(editing.id).trim() || undefined};
      const result = await callCapability<any>('media.workbench.character.library.save', {workspace_root: workspace, character: payload, expected_revision: Number(editing.revision) || undefined});
      const next = record(result.character);
      setSelectedID(text(next.id));
      setEditing(clone(next));
      await refreshLibrary(text(next.id));
      notify('角色高级设置已保存。');
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '角色保存失败，请重试。'));
    } finally { setBusy(false); }
  }

  async function importFromCreative() {
    if (!currentCreative?.id || busy) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.library.import', {workspace_root: workspace, creative_id: currentCreative.id});
      await refreshLibrary(selectedID);
      notify(`已从本集导入 ${Number(result.imported) || 0} 个角色，并更新 ${Number(result.updated) || 0} 个角色。`);
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '从本集导入角色失败，请重试。'));
    } finally { setBusy(false); }
  }

  async function syncSelectedToCreative() {
    if (!editing.id || !currentCreative?.id || busy) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<any>('media.workbench.character.library.sync', {workspace_root: workspace, creative_id: currentCreative.id, character_ids: [editing.id]});
      if (result.creative) onCreativeChange?.(result.creative as CreativePackage);
      notify('角色已同步到当前分集，镜头将使用这一版本的身份锁。');
      await refreshLibrary(editing.id);
    } catch (reason) {
      fail(friendlyError(reason instanceof Error ? reason.message : String(reason), '同步到本集失败，请重试。'));
    } finally { setBusy(false); }
  }

  const generationViews = new Map(list(generation?.views).map((view: any) => [text(view.view), record(view)]));
  const blueprint = record(generation?.blueprint);
  const missingViews = CHARACTER_REQUIRED_VIEWS.filter((view) => {
    const characterView = record(characterViewSlots(editing).find((slot) => slot.view === view)?.image);
    const generatedView = generationViews.get(view);
    return !text(characterView.path) && !(text(generatedView?.status) === 'ready');
  });
  const displayName = text(blueprint.name) || text(editing.name) || '新角色';
  const displayRole = text(blueprint.role) || text(editing.role) || '待定位';
  const displayAppearance = text(blueprint.appearance) || text(editing.appearance) || '描述想法后，由 AI 形成具体外观、服装和一致性约束。';
  const voiceSuggestion = record(blueprint.voice_suggestion);
  const licenseSuggestion = record(blueprint.license_suggestion);
  const thumbnail = text(editing.thumbnail) || text(characterViewSlots(editing).find((slot) => text(slot.image.path))?.image.path);
const generatedReady = Number(generationSummary.ready) || 0;
  const approvedViewCount = characterViewSlots(editing).filter((slot) => text(slot.image.status) === 'approved' && text(slot.image.path)).length;

  return <section className="space-y-3" data-testid="character-library" style={{color: 'var(--fg)'}}>
    <div className="flex flex-wrap items-start gap-3 rounded-xl border p-3.5" style={{borderColor: 'var(--line)', background: 'linear-gradient(135deg, var(--ink-900), var(--ink-850))'}}>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2 text-[14px] font-semibold"><Users size={15} />角色库</div>
        <div className="mt-1 text-[10.5px] leading-5" style={{color: 'var(--fg-dim)'}}>先描述角色或修改意见，由 AI 形成蓝图和标准视图；人工只确认、局部调整和做权利决策。</div>
      </div>
      <div className="flex flex-wrap gap-1.5">
        {currentCreative?.id ? <button type="button" className="btn h-8" onClick={() => void importFromCreative()} disabled={busy}><RefreshCw size={10} />从本集导入</button> : null}
        <button type="button" className="btn btn-primary h-8" onClick={newAICreation} disabled={busy}><Wand2 size={10} />AI 创建角色</button>
        {onClose ? <button type="button" className="btn h-8" onClick={onClose} aria-label="返回画布"><X size={10} />返回画布</button> : null}
      </div>
    </div>

    <div className="grid gap-3 lg:grid-cols-[230px_minmax(0,1fr)]">
      <aside className="min-w-0 rounded-lg border p-2.5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
        <label className="relative block"><Search size={11} className="absolute left-2 top-2.5" style={{color: 'var(--fg-dim)'}} /><input className={`${SMALL_FIELD} pl-7`} aria-label="搜索角色" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="搜索角色、标签或外观" /></label>
        <div className="mt-2 flex items-center justify-between text-[9.5px]" style={{color: 'var(--fg-dim)'}}><span>{items.length} 个角色</span><span>标准视图覆盖</span></div>
        <div className="mt-2 space-y-1.5">
          {filtered.map((character) => {
            const assigned = characterAssignedToCreative(character, currentCreative);
            const characterUsage = characterUsageSummary(character);
            return <button type="button" key={text(character.id)} className="w-full rounded-md border p-2 text-left" style={{borderColor: selectedID === text(character.id) ? 'var(--accent-line)' : 'var(--line)', background: selectedID === text(character.id) ? 'var(--accent-soft)' : 'var(--ink-850)'}} onClick={() => void selectCharacter(text(character.id))}>
              <div className="flex items-start gap-2">
                <CharacterImage workspace={workspace} path={text(character.thumbnail)} alt={text(character.name)} className="h-16 w-14 shrink-0 rounded-md" />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1"><span className="truncate text-[11.5px] font-semibold">{text(character.name) || '未命名角色'}</span>{assigned ? <span className="badge" style={{color: 'var(--ok)'}}>本集</span> : null}</div>
                  <div className="mt-0.5 truncate text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{text(character.role) || '未设定位'} · v{Number(character.revision) || 0}</div>
                  <div className="mt-1 flex flex-wrap gap-1"><CoverageBadge character={character} /><span className="badge">{characterStatusLabel(character.status)}</span></div>
                  <div className="mt-1 truncate text-[9px]" style={{color: 'var(--fg-dim)'}}>{characterUsage.label}</div>
                </div>
              </div>
            </button>;
          })}
          {!filtered.length ? <div className="rounded-lg border p-4 text-center text-[10.5px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
            {items.length ? <><div>没有匹配的角色，请调整搜索条件。</div><button type="button" className="btn mt-2 h-8" onClick={() => setQuery('')}>清空角色搜索</button></> : '角色库为空，点击“AI 创建角色”创建角色。'}
          </div> : null}
        </div>
      </aside>

      <div className="min-w-0 space-y-3">
        <section className="rounded-xl border p-3.5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}} data-testid="character-ai-studio">
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-2 text-[12px] font-semibold"><Bot size={14} />AI 角色导演</div>
            <span className="badge">{selectedID ? `迭代 ${editing.name || editing.id}` : '一句话创建'}</span>
            {generation ? <GenerationStateBadge generation={generation} /> : null}
            {selectedID ? <div className="flex items-center gap-1 rounded border p-0.5" style={{borderColor: 'var(--line)'}} role="group" aria-label="角色创作模式" data-testid="character-director-mode">
              <button type="button" className="badge" aria-pressed={directorMode === 'identity'} style={{borderColor: directorMode === 'identity' ? 'var(--accent)' : 'transparent', color: directorMode === 'identity' ? 'var(--accent)' : 'var(--fg-dim)'}} onClick={() => setDirectorMode('identity')}>标准视图</button>
              <button type="button" className="badge" aria-pressed={directorMode === 'wardrobe'} style={{borderColor: directorMode === 'wardrobe' ? 'var(--accent)' : 'transparent', color: directorMode === 'wardrobe' ? 'var(--accent)' : 'var(--fg-dim)'}} onClick={() => setDirectorMode('wardrobe')}>服装变体</button>
              <button type="button" className="badge" aria-pressed={directorMode === 'voice'} style={{borderColor: directorMode === 'voice' ? 'var(--accent)' : 'transparent', color: directorMode === 'voice' ? 'var(--accent)' : 'var(--fg-dim)'}} onClick={() => setDirectorMode('voice')}>声纹样本</button>
            </div> : null}
            <div className="ml-auto text-[9.5px]" style={{color: 'var(--fg-dim)'}}>默认入口 · 不需要填写复杂表单</div>
          </div>
          <textarea className={`${FIELD} mt-3 min-h-24 text-[12px] leading-6`} value={instruction} onChange={(event) => setInstruction(event.target.value)} placeholder={directorMode === 'voice' && selectedID ? '例如：用冷静克制的语气说：那枚硬币不是昨天消失的，是有人把它从记忆里拿走了。' : directorMode === 'wardrobe' && selectedID ? '例如：设计一套雨夜追查用的黑色长外套，保留林澈的脸、短发、体型和身份特征。' : selectedID ? '例如：把服装改成更旧的深蓝雨衣，保留短发和窄长脸；补一张侧面标准图。' : '例如：一个 27 岁的失忆气象观测员，冷静、执拗，黑色短发，穿旧银色雨衣，写实电影感。'} />
          <div className="mt-2 flex flex-wrap items-center gap-1.5">
            <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>参考素材（可选）</span>
            {creativeAssets.map((asset) => <button type="button" key={asset.id} className="badge min-w-0 max-w-full" style={{maxWidth: 'min(100%, 240px)', borderColor: referenceAssets.includes(asset.id) ? 'var(--accent)' : 'var(--line)', color: referenceAssets.includes(asset.id) ? 'var(--accent)' : 'var(--fg-dim)'}} title={asset.path || asset.label} aria-label={`参考图片：${asset.label}`} aria-pressed={referenceAssets.includes(asset.id)} onClick={() => toggleReference(asset.id)}><span className="truncate">{asset.label}</span></button>)}
            {!creativeAssets.length ? <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>当前分集没有可选图片素材；也可以后续在高级检查器补充。</span> : null}
          </div>
          {directorMode !== 'voice' ? <div className="mt-2 flex flex-wrap items-center gap-1.5">
            <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>本轮处理视图</span>
            {CHARACTER_REQUIRED_VIEWS.map((view) => {
              const selectedTarget = generationTargets.includes(view);
              const missing = missingViews.includes(view);
              return <button type="button" key={view} className="badge" style={{borderColor: selectedTarget ? 'var(--accent)' : missing ? 'var(--warn)' : 'var(--line)', color: selectedTarget ? 'var(--accent)' : missing ? 'var(--warn)' : 'var(--fg-dim)'}} onClick={() => setGenerationTargets((current) => current.includes(view) ? current.filter((item) => item !== view) : [...current, view])}>{CHARACTER_VIEW_LABELS[view]}{missing ? ' · 缺失' : ''}</button>;
            })}
            <span className="text-[9px]" style={{color: 'var(--fg-dim)'}}>{generationTargets.length ? `仅处理 ${generationTargets.map((view) => CHARACTER_VIEW_LABELS[view] || view).join('、')}` : selectedID && missingViews.length ? '默认补齐缺失视图' : directorMode === 'wardrobe' ? '默认四个变体视图' : '默认四个标准视图'}</span>
          </div> : null}          {directorMode === 'voice' ? <label className="mt-2 flex items-start gap-2 rounded border p-2 text-[9.5px]" style={{borderColor: 'var(--warn)', color: 'var(--warn)'}}>
            <input type="checkbox" checked={allowRestrictedVoice} onChange={(event) => setAllowRestrictedVoice(event.target.checked)} />
            <span>当前可用中文音色可能仅限开发/演示。我确认本次试听允许使用受限音色；正式商用前仍需替换为可商用声音并确认许可。</span>
          </label> : null}
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <button type="button" className="btn btn-primary h-8" onClick={() => directorMode === 'voice' ? void generateVoiceDraft() : void planCharacter()} disabled={busy || !instruction.trim()}>{busy ? <Loader2 size={10} className="animate-spin" /> : <Sparkles size={10} />}{directorMode === 'voice' ? '生成试听样本' : directorMode === 'wardrobe' && selectedID ? '让 AI 设计服装变体' : selectedID ? '让 AI 更新方案' : '让 AI 生成角色'}</button>
            {generation && text(generation.status) === 'planned' ? <button type="button" className="btn h-8" onClick={() => void generateViews()} disabled={busy}><ImageIcon size={10} />{wardrobeGeneration ? '生成服装变体' : '生成标准视图'}</button> : null}
            {!wardrobeGeneration && missingViews.length && generation && text(generation.status) === 'adopted' ? <button type="button" className="btn h-8" onClick={() => void planCharacter([...missingViews])} disabled={busy}><Plus size={10} />补齐缺失视图</button> : null}
            <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{directorMode === 'voice' ? 'TTS 声音配置 → 台词试听 → 人工确认 → 绑定角色' : directorMode === 'wardrobe' ? 'AI 理解服装意图 → 保持身份 → 变体视图 → 视觉 QA → 人工采纳' : 'AI 理解意图 → 角色蓝图 → 视图任务 → 视觉 QA → 人工采纳'}</span>
          </div>
          {directorMode === 'voice' && voiceDraft ? <div className="mt-3 rounded-lg border p-3" style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)'}} data-testid="character-voice-draft">
            <div className="flex flex-wrap items-center gap-2"><div className="flex items-center gap-2 text-[11px] font-semibold"><Volume2 size={12} />试听样本</div><span className="badge">{text(voiceDraft.provider) || 'TTS'} · {text(voiceDraft.voice) || '默认音色'}</span><span className="badge">{Number(voiceDraft.duration_seconds || 0).toFixed(1)}s</span>{text(voiceDraft.license) ? <span className="badge" style={{color: voiceDraft.commercial_use ? 'var(--ok)' : 'var(--warn)'}}>{voiceDraft.commercial_use ? '可商用' : '不可商用'} · {text(voiceDraft.license)}</span> : null}<button type="button" className="btn btn-primary ml-auto h-7" onClick={() => void bindVoiceDraft()} disabled={busy}><Check size={9} />绑定到角色</button></div>
            <VoiceSamplePlayer workspace={workspace} path={text(voiceDraft.path)} label={`${displayName} 的 AI 声音样本`} />
            <div className="mt-1 line-clamp-2 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{text(voiceDraft.text)}</div>
          </div> : null}
          {list(generation?.warnings).length ? <div className="mt-2 rounded border p-2 text-[9.5px]" style={{borderColor: 'var(--warn)', color: 'var(--warn)'}}><CircleAlert size={10} className="inline" /> {list(generation?.warnings).join('；')}</div> : null}
        </section>
        {generation && directorMode !== 'voice' ? <section className="rounded-xl border p-3.5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-2 text-[12px] font-semibold"><Sparkles size={13} />{wardrobeGeneration ? '服装变体方案' : '角色蓝图'} · {displayName}</div>
            <GenerationStateBadge generation={generation} />
            <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{text(generation.status) === 'adopted' ? wardrobeGeneration ? `已采纳服装变体 · ${generatedReady}/${Number(generationSummary.total) || 0} 视图` : `当前标准视图 ${approvedViewCount}/${CHARACTER_REQUIRED_VIEWS.length}` : `${generatedReady}/${Number(generationSummary.total) || 0} 视图可审`}</span>
            <div className="ml-auto flex gap-1.5">{generationHasReadyViews ? <button type="button" className="btn h-8" data-testid="character-generation-refresh-qa" onClick={() => void refreshGenerationQA()} disabled={busy}><RefreshCw size={9} />重新检查 QA</button> : null}{text(generation.status) === 'needs_review' ? <button type="button" className="btn btn-primary h-8" onClick={() => void acceptGeneration()} disabled={busy || generatedReady === 0}><Check size={10} />{wardrobeGeneration ? '采纳整套变体' : '采纳整套'}</button> : null}</div>
          </div>
          <div className="mt-3 grid gap-3 lg:grid-cols-[minmax(0,1fr)_260px]">
            <div className="grid gap-2 sm:grid-cols-2">
              <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="field-label">角色核心</div><div className="mt-1 text-[11px] leading-5">{text(blueprint.logline) || '等待 AI 概括角色核心'}</div></div>
              <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="field-label">{wardrobeGeneration ? '身份保持' : '外观与身份锁'}</div><div className="mt-1 text-[10.5px] leading-5">{displayAppearance}</div></div>
              <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="field-label">{wardrobeGeneration ? '变体服装 / 配色' : '服装 / 配色'}</div><div className="mt-1 text-[10.5px] leading-5">{text(blueprint.wardrobe) || '待定'}{list(blueprint.palette).length ? ` · ${list(blueprint.palette).join(' / ')}` : ''}</div></div>
              <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}><div className="field-label">AI 声线建议</div><div className="mt-1 text-[10.5px] leading-5">{text(voiceSuggestion.tone) || '待 AI 建议'}{text(voiceSuggestion.pace) ? ` · ${text(voiceSuggestion.pace)}` : ''}</div></div>
            </div>
            <div className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}>
              <div className="field-label">许可与使用边界</div>
              <div className="mt-1 flex items-center gap-1 text-[10.5px]" style={{color: 'var(--warn)'}}><ShieldCheck size={10} />{text(licenseSuggestion.type) || 'unknown'} · AI 建议不等于授权</div>
              <div className="mt-2 text-[9.5px] leading-5" style={{color: 'var(--fg-dim)'}}>{text(licenseSuggestion.notes) || '采用前需确认来源、肖像/声音权利和商业使用边界。'}</div>
            </div>
          </div>

          <div className="mt-3 grid gap-2 sm:grid-cols-2 xl:grid-cols-4" data-testid="character-view-grid">
            {CHARACTER_REQUIRED_VIEWS.map((view) => {
              const generatedView = record(generationViews.get(view));
              const qa = record(generatedView.qa);
              return <article key={view} className="overflow-hidden rounded-lg border" style={{borderColor: text(generatedView.status) === 'ready' ? 'var(--accent-line)' : 'var(--line)', background: 'var(--ink-850)'}}>
                <CharacterImage workspace={workspace} path={text(generatedView.path)} alt={`${displayName} ${CHARACTER_VIEW_LABELS[view]}`} className="aspect-square w-full" />
                <div className="space-y-1.5 p-2">
                  <div className="flex items-center gap-1.5"><span className="text-[11px] font-semibold">{CHARACTER_VIEW_LABELS[view]}</span><div className="ml-auto"><ViewState view={generatedView} /></div></div>
                  {qa.summary ? <div className="text-[9px] leading-4" style={{color: qa.state === 'pass' ? 'var(--ok)' : 'var(--warn)'}}>{text(qa.summary)}</div> : null}
                  {generatedView.error ? <div className="text-[9px] leading-4" style={{color: 'var(--err)'}}>{text(generatedView.error)}</div> : null}
                  {text(generatedView.status) === 'ready' ? <button type="button" className="btn h-7 w-full" onClick={() => void acceptGeneration([view])} disabled={busy}><Check size={9} />只采纳此视图</button> : null}
                  <input className="field-input h-7 text-[9.5px]" value={text(viewInstructions[view])} onChange={(event) => setViewInstructions((current) => ({...current, [view]: event.target.value}))} placeholder={`${CHARACTER_VIEW_LABELS[view]}的局部修改意见`} />
                  <button type="button" className="btn h-7 w-full" onClick={() => void regenerateView(view)} disabled={busy}><RefreshCw size={9} />按意见重生成此视图</button>
                </div>
              </article>;
            })}
          </div>
          {text(generation.error) ? <div className="mt-2 rounded border p-2 text-[9.5px]" style={{borderColor: 'var(--err)', color: 'var(--err)'}}>{text(generation.error)}</div> : null}
          {text(generation.status) === 'planned' ? <div className="mt-3 flex items-center gap-2 rounded border p-2.5" style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)'}}><Sparkles size={12} style={{color: 'var(--accent)'}} /><div className="min-w-0 flex-1 text-[10px] leading-5">{wardrobeGeneration ? '服装变体方案已就绪。下一步只生成变体视图，标准身份视图不会被覆盖。' : '蓝图已就绪。下一步按目标视图生成图片；生成结果不会自动覆盖正式角色版本。'}</div><button type="button" className="btn btn-primary h-8" onClick={() => void generateViews()} disabled={busy}>开始生成</button></div> : null}
        </section> : null}

        <section className="rounded-xl border p-3.5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}}>
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-2 text-[12px] font-semibold"><UserRound size={13} />{displayName}</div>
            <span className="badge">{displayRole}</span>
            <CoverageBadge character={editing} />
            {selectedAssigned ? <span className="badge" style={{color: 'var(--ok)'}}><Check size={9} />已加入本集</span> : null}
            <div className="ml-auto flex gap-1.5">
              {onUseInCanvas && editing.id ? <button type="button" className="btn btn-primary h-8" data-testid="character-use-in-canvas" onClick={() => onUseInCanvas(editing)} disabled={busy}><Plus size={10} />加入画布</button> : null}
              <button type="button" className="btn h-8" onClick={() => void syncSelectedToCreative()} disabled={busy || !editing.id || !currentCreative?.id} title={currentCreative?.id ? '同步到当前分集和系列角色圣经' : '先打开一个分集'}><Link2 size={10} />同步到本集</button>
              <button type="button" className="btn h-8" onClick={() => setAdvancedOpen((value) => !value)}><SlidersHorizontal size={10} />高级检查器<ChevronDown size={9} style={{transform: advancedOpen ? 'rotate(180deg)' : undefined}} /></button>
            </div>
          </div>
          <div className="mt-3 grid gap-3 sm:grid-cols-[120px_minmax(0,1fr)_220px]">
            <CharacterImage workspace={workspace} path={thumbnail} alt={displayName} className="aspect-[4/5] w-full rounded-md" />
            <div className="min-w-0 space-y-2">
              <div className="text-[11px] leading-5">{displayAppearance}</div>
              <div className="flex flex-wrap gap-1">{list(editing.tags).map((tag) => <span key={text(tag)} className="badge">{text(tag)}</span>)}{!list(editing.tags).length ? <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>标签由 AI 自动补充</span> : null}</div>
              <div className="grid grid-cols-2 gap-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}><span>系列 {usage.series}</span><span>分集 {usage.episodes}</span><span>创作稿 {usage.creatives}</span><span>镜头 {usage.shots}</span></div>
            </div>
            <div className="space-y-2 rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}>
              <div className="flex items-center gap-1 text-[10.5px] font-semibold"><Volume2 size={11} />声线</div>
              <div className="text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>{text(editing.voice_profile?.voice) || text(voiceSuggestion.tone) || '尚未选择声音'}{text(editing.voice_profile?.fingerprint) ? ` · ${text(editing.voice_profile.fingerprint)}` : ''}</div>
              <div className="flex items-center gap-1 text-[9px]" style={{color: 'var(--fg-dim)'}}>样本 {list(editing.voice_profile?.samples).length} · {text(editing.voice_profile?.status) || 'draft'}</div>
              {selectedID ? <button type="button" className="btn h-6 w-full justify-center" data-testid="character-voice-entry" onClick={() => setDirectorMode('voice')}><Wand2 size={9} />AI 生成试听样本</button> : null}
              <div className="flex items-center gap-1 text-[9.5px]" style={{color: editing.license?.commercial_use ? 'var(--ok)' : 'var(--warn)'}}><ShieldCheck size={9} />{editing.license?.commercial_use ? '商用许可已确认' : '商用许可待人工确认'}</div>
              {editing.id ? <div className="text-[9px]" style={{color: 'var(--fg-dim)'}}>v{Number(editing.revision) || 0} · 历史 {historyCount}</div> : <div className="text-[9px]" style={{color: 'var(--fg-dim)'}}>尚未写入角色库</div>}
            </div>
          </div>
        </section>

        <section className="rounded-xl border p-3.5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}} data-testid="character-wardrobe-gallery">
          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-2 text-[12px] font-semibold"><Palette size={13} />服装变体</div>
            <span className="badge">{wardrobeStates.length} 套</span>
            <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>默认服装与 AI 生成变体共用同一角色身份；变体不会覆盖标准视图。</span>
            {selectedID ? <button type="button" className="btn ml-auto h-7" onClick={() => setDirectorMode('wardrobe')}><Wand2 size={9} />AI 设计服装变体</button> : null}
          </div>
          <div className="mt-3 grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {wardrobeStates.map((state, index) => {
              const coverage = record(state.coverage);
              const status = text(state.status);
              const statusLabel = status === 'approved' ? '已确认' : status === 'needs_review' ? '待复核' : status === 'partial' ? '待补齐' : status === 'locked' ? '已锁定' : '草稿';
              const statusTone = status === 'approved' || status === 'locked' ? 'var(--ok)' : status === 'needs_review' || status === 'partial' ? 'var(--warn)' : 'var(--fg-dim)';
              return <article key={text(state.id) || index} className="overflow-hidden rounded-lg border" style={{borderColor: status === 'approved' ? 'var(--accent-line)' : 'var(--line)', background: 'var(--ink-850)'}} data-testid="character-wardrobe-card">
                <CharacterImage workspace={workspace} path={text(state.preview_path)} alt={`${displayName} ${text(state.label)}`} className="aspect-[16/10] w-full" />
                <div className="space-y-1.5 p-2">
                  <div className="flex items-center gap-1.5"><strong className="min-w-0 flex-1 truncate text-[11px]">{text(state.label) || '服装变体'}</strong><span className="badge" style={{color: statusTone}}>{statusLabel}</span></div>
                  <div className="flex items-center gap-1 text-[9px]" style={{color: 'var(--fg-dim)'}}><span>{Number(coverage.percent) || 0}% 视图</span><span>·</span><span>{list(state.views).filter((view: any) => text(view.path)).length}/{list(coverage.target_views).length || CHARACTER_REQUIRED_VIEWS.length} 已生成</span></div>
                  {text(state.notes) ? <div className="line-clamp-2 text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>{text(state.notes)}</div> : null}
                  <div className="flex flex-wrap gap-1">{list(state.palette).slice(0, 5).map((color) => <span key={text(color)} className="badge">{text(color)}</span>)}{list(state.views).slice(0, 4).map((view: any) => <span key={text(view.view)} className="badge" style={{color: text(view.path) ? 'var(--ok)' : 'var(--fg-dim)'}}>{CHARACTER_VIEW_LABELS[text(view.view)] || text(view.view)}</span>)}</div>
                </div>
              </article>;
            })}
          </div>
        </section>

        {advancedOpen ? <section className="rounded-xl border p-3.5" style={{borderColor: 'var(--line)', background: 'var(--ink-900)'}} data-testid="character-advanced-inspector">
          <div className="flex flex-wrap items-center gap-2"><div className="flex items-center gap-2 text-[12px] font-semibold"><SlidersHorizontal size={13} />高级检查器</div><span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>用于精确微调、人工兜底和权利/费用决策；不是默认创作入口。</span><button type="button" className="btn btn-primary ml-auto h-8" onClick={() => void saveCharacter()} disabled={busy || !text(editing.name).trim()}>{busy ? <Loader2 size={10} className="animate-spin" /> : <Save size={10} />}保存角色</button></div>
          <div className="mt-3 grid gap-3 xl:grid-cols-2">
            <div className="space-y-3">
              <section className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}>
                <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><UserRound size={12} />身份与一致性</div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <label className="block"><span className="field-label">角色 ID</span><input className={SMALL_FIELD} value={text(editing.id)} onChange={(event) => patch('id', event.target.value)} placeholder="char-lin" /></label>
                  <label className="block"><span className="field-label">姓名</span><input className={SMALL_FIELD} value={text(editing.name)} onChange={(event) => patch('name', event.target.value)} /></label>
                  <label className="block"><span className="field-label">角色定位</span><input className={SMALL_FIELD} value={text(editing.role)} onChange={(event) => patch('role', event.target.value)} /></label>
                  <label className="block"><span className="field-label">状态</span><select className={SMALL_FIELD} value={text(editing.status) || 'draft'} onChange={(event) => patch('status', event.target.value)}><option value="draft">草稿</option><option value="approved">已确认</option><option value="locked">已锁定</option><option value="archived">归档</option></select></label>
                  <label className="block"><span className="field-label">连续性键</span><input className={SMALL_FIELD} value={text(editing.continuity_key)} onChange={(event) => patch('continuity_key', event.target.value)} placeholder="跨集稳定 ID" /></label>
                  <label className="block"><span className="field-label">标签</span><input className={SMALL_FIELD} value={csv(editing.tags)} onChange={(event) => patch('tags', splitCSV(event.target.value))} placeholder="主角, 悬疑" /></label>
                  <label className="block sm:col-span-2"><span className="field-label">外观</span><textarea className={`${FIELD} min-h-20`} value={text(editing.appearance)} onChange={(event) => patch('appearance', event.target.value)} /></label>
                  <label className="block sm:col-span-2"><span className="field-label">服装</span><textarea className={`${FIELD} min-h-14`} value={text(editing.wardrobe)} onChange={(event) => patch('wardrobe', event.target.value)} /></label>
                  <label className="block sm:col-span-2"><span className="field-label">一致性正向约束</span><textarea className={`${FIELD} min-h-14`} value={text(editing.consistency_prompt)} onChange={(event) => patch('consistency_prompt', event.target.value)} /></label>
                  <label className="block sm:col-span-2"><span className="field-label">避免项</span><textarea className={`${FIELD} min-h-14`} value={text(editing.negative_prompt)} onChange={(event) => patch('negative_prompt', event.target.value)} /></label>
                </div>
              </section>

              <section className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}>
                <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><ImageIcon size={12} />标准视图（人工 fallback）</div>
                <div className="space-y-1.5">{CHARACTER_REQUIRED_VIEWS.map((view) => {
                  const slot = record(characterViewSlots(editing).find((item) => item.view === view)?.image);
                  return <div key={view} className="grid grid-cols-[72px_minmax(0,1fr)_64px] gap-1.5"><span className="self-center text-[9.5px]">{CHARACTER_VIEW_LABELS[view]}</span><input className={SMALL_FIELD} value={text(slot.path)} onChange={(event) => upsertView(view, {path: event.target.value, status: event.target.value ? 'approved' : 'draft'})} placeholder="工作区相对图片路径" /><span className="badge self-center justify-center">{text(slot.status) || 'draft'}</span></div>;
                })}</div>
              </section>
            </div>

            <div className="space-y-3">
              <section className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}>
                <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><Volume2 size={12} />声纹与许可</div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <label className="block"><span className="field-label">Provider</span><input className={SMALL_FIELD} value={text(editing.voice_profile?.provider)} onChange={(event) => patchNested('voice_profile', 'provider', event.target.value)} /></label>
                  <label className="block"><span className="field-label">音色</span><input className={SMALL_FIELD} value={text(editing.voice_profile?.voice)} onChange={(event) => patchNested('voice_profile', 'voice', event.target.value)} /></label>
                  <label className="block"><span className="field-label">声纹指纹</span><input className={SMALL_FIELD} value={text(editing.voice_profile?.fingerprint)} onChange={(event) => patchNested('voice_profile', 'fingerprint', event.target.value)} /></label>
                  <label className="block"><span className="field-label">声音许可</span><input className={SMALL_FIELD} value={text(editing.voice_profile?.license)} onChange={(event) => patchNested('voice_profile', 'license', event.target.value)} /></label>
                  <label className="block"><span className="field-label">角色许可</span><input className={SMALL_FIELD} value={text(editing.license?.type)} onChange={(event) => patchNested('license', 'type', event.target.value)} placeholder="original / licensed / unknown" /></label>
                  <label className="block"><span className="field-label">来源</span><input className={SMALL_FIELD} value={text(editing.license?.source)} onChange={(event) => patchNested('license', 'source', event.target.value)} /></label>
                  <label className="flex items-center gap-2 text-[10px]"><input type="checkbox" checked={Boolean(editing.license?.commercial_use)} onChange={(event) => patchNested('license', 'commercial_use', event.target.checked)} />角色可用于商业用途</label>
                  <label className="flex items-center gap-2 text-[10px]"><input type="checkbox" checked={Boolean(editing.voice_profile?.commercial_use)} onChange={(event) => patchNested('voice_profile', 'commercial_use', event.target.checked)} />声音可用于商业用途</label>
                  <label className="block sm:col-span-2"><span className="field-label">许可备注</span><textarea className={`${FIELD} min-h-14`} value={text(editing.license?.notes)} onChange={(event) => patchNested('license', 'notes', event.target.value)} /></label>
                  <div className="flex items-center gap-2 text-[9.5px] sm:col-span-2" style={{color: 'var(--fg-dim)'}}><span>声音样本 {list(editing.voice_profile?.samples).length}</span><button type="button" className="btn ml-auto h-7" onClick={addVoiceSample}><Plus size={9} />添加样本</button></div>
                  <div className="space-y-1.5 sm:col-span-2" data-testid="voice-sample-list">
                    {list(editing.voice_profile?.samples).map((sample: any, index: number) => <div key={text(sample.id) || index} className="rounded border p-1.5" style={{borderColor: 'var(--line)'}}>
                      <div className="flex items-center gap-1"><input className={`${SMALL_FIELD} min-w-0 flex-1`} value={text(sample.label)} onChange={(event) => patchVoiceSample(index, 'label', event.target.value)} placeholder="样本标签" /><button type="button" className="icon-btn" title="删除声音样本" onClick={() => removeVoiceSample(index)}><Trash2 size={10} /></button></div>
                      <input className={`${SMALL_FIELD} mt-1`} value={text(sample.path)} onChange={(event) => patchVoiceSample(index, 'path', event.target.value)} placeholder="工作区相对音频路径" />
                      {text(sample.path) ? <div className="mt-1 space-y-1"><VoiceSamplePlayer workspace={workspace} path={text(sample.path)} label={`${displayName} 声音样本 ${text(sample.label) || index + 1}`} /><div className="text-[9px]" style={{color: sample.commercial_use ? 'var(--ok)' : 'var(--warn)'}}>{text(sample.provider) || 'TTS'} · {text(sample.voice) || '默认音色'} · {sample.commercial_use ? '可商用' : '不可商用'}{text(sample.license) ? ` · ${text(sample.license)}` : ''}</div></div> : null}
                    </div>)}
                  </div>
                </div>
              </section>

              <section className="rounded-md border p-2.5" style={{borderColor: 'var(--line)'}}>
                <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><Link2 size={12} />使用关系与成熟度</div>
                <div className="grid grid-cols-2 gap-1.5 text-[10px]"><span>系列 {usage.series}</span><span>分集 {usage.episodes}</span><span>创作稿 {usage.creatives}</span><span>镜头 {usage.shots}</span></div>
                <div className="mt-2 space-y-1 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{list(editing.usage?.series).map((item: any) => <div key={text(item.id)}>系列 · {text(item.title)}</div>)}{list(editing.usage?.episodes).map((item: any) => <div key={`${text(item.series_id)}-${text(item.episode_id)}`}>第 {text(item.number)} 集 · {text(item.title)}</div>)}{list(editing.usage?.creatives).map((item: any) => <div key={text(item.id)}>创作稿 · {text(item.title)} · r{text(item.revision)}</div>)}</div>
                <div className="mt-2 flex items-center gap-2"><CoverageBadge character={editing} /><span className="badge">{text(record(editing.identity_lock).status) || '待检查'}</span>{text(editing.status) === 'locked' ? <span className="badge" style={{color: 'var(--ok)'}}><Lock size={9} />版本已锁定</span> : null}</div>
                {!Boolean(editing.license?.commercial_use) ? <div className="mt-1 flex items-center gap-1 text-[9.5px]" style={{color: 'var(--warn)'}}><CircleAlert size={9} />商业许可未确认；AI 不能替你完成权利确认。</div> : null}
              </section>

              {editing.status !== 'archived' && editing.id ? <button type="button" className="btn w-full" onClick={() => patch('status', 'archived')}><Archive size={10} />标记归档</button> : null}
              {!editing.id ? <button type="button" className="btn w-full" onClick={() => void saveCharacter()} disabled={busy || !text(editing.name).trim()}><Save size={10} />先保存空白角色</button> : null}
            </div>
          </div>
        </section> : null}

        {error ? <div className="rounded-md border p-2.5 text-[10.5px]" style={{borderColor: 'var(--err)', color: 'var(--err)'}}>{error}</div> : null}
        {notice ? <div className="rounded-md border p-2.5 text-[10.5px]" style={{borderColor: 'var(--accent-line)', color: 'var(--fg)'}}>{notice}</div> : null}
      </div>
    </div>
  </section>;
}
