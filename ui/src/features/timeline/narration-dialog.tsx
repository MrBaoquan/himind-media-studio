import {useEffect, useRef, useState} from 'react';
import {AudioLines, Plus, RefreshCw, Search} from 'lucide-react';
import {bytesToBlob, callCapability, readPreviewFile} from '../../api/capability';
import {audioImportPlan} from '../../utils/timeline-import';
import {friendlyError} from '../../utils/userFacing';
import {timelineFps} from './playback-clock';
import {availableSpeechProviders, fishVoiceId} from './narration-providers';
import {TimelineToolDialog} from './tool-dialog';
import type {ProviderCatalog} from './transcription';
import type {Timeline, TimelineMediaRef} from './types';

type Voice = {id: string; title?: string};
type AudioDraft = {id: string; path: string; voiceName: string};

export function NarrationDialog({workspace, projectId, timeline, playhead, onClose, onApply}: {
  workspace: string;
  projectId: string;
  timeline: Timeline;
  playhead: number;
  onClose: () => void;
  onApply: (media: TimelineMediaRef, startFrame: number) => Promise<boolean>;
}) {
  const fps = timelineFps(timeline.timebase);
  const [providers, setProviders] = useState<ReturnType<typeof availableSpeechProviders>>([]);
  const [providerKey, setProviderKey] = useState('');
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [catalogError, setCatalogError] = useState('');
  const [text, setText] = useState('');
  const [speed, setSpeed] = useState('1');
  const [start, setStart] = useState((playhead / fps).toFixed(3));
  const [query, setQuery] = useState('');
  const [voices, setVoices] = useState<Voice[]>([]);
  const [searched, setSearched] = useState(false);
  const [voice, setVoice] = useState('');
  const [voiceError, setVoiceError] = useState('');
  const [draft, setDraft] = useState<AudioDraft | null>(null);
  const [media, setMedia] = useState<TimelineMediaRef | null>(null);
  const [audioUrl, setAudioUrl] = useState('');
  const [error, setError] = useState('');
  const [phase, setPhase] = useState<'idle' | 'search' | 'generate' | 'preview' | 'apply'>('idle');
  const lock = useRef(false);
  const mounted = useRef(false);
  const catalogGeneration = useRef(0);

  const provider = providers.find(item => JSON.stringify([item.id, item.model]) === providerKey);
  const fish = provider?.adapter === 'fish-audio-tts';
  const voiceId = fish ? fishVoiceId(voice) : voice.trim();
  const speedNumber = Number(speed);
  const validSpeed = Number.isFinite(speedNumber) && speedNumber >= 0.5 && speedNumber <= 2;
  const startFrame = start.trim() && Number.isFinite(fps) ? Math.round(Number(start) * fps) : NaN;
  const pending = phase !== 'idle';
  let placementError = '';
  if (!Number.isSafeInteger(startFrame) || startFrame < 0 || startFrame >= timeline.duration_frames) {
    placementError = '入点必须在时间轴范围内。';
  } else if (media) {
    try { audioImportPlan(timeline, media, 'narration', startFrame); }
    catch (reason) { placementError = friendlyError(String((reason as Error).message)); }
  }

  function clearPreview() {
    setDraft(null);
    setMedia(null);
    setAudioUrl('');
    setError('');
  }

  async function loadCatalog() {
    const generation = ++catalogGeneration.current;
    const current = () => mounted.current && generation === catalogGeneration.current;
    setCatalogLoading(true);
    setCatalogError('');
    try {
      const items = availableSpeechProviders(await callCapability<ProviderCatalog>('media.provider.catalog', {}));
      if (!current()) return;
      setProviders(items);
      setProviderKey(current => items.some(item => JSON.stringify([item.id, item.model]) === current) ? current :
        (items.length ? JSON.stringify([items[0].id, items[0].model]) : ''));
    } catch (reason) {
      if (current()) {
        setProviders([]);
        setCatalogError(friendlyError(String((reason as Error).message), '无法读取语音服务。'));
      }
    } finally {
      if (current()) setCatalogLoading(false);
    }
  }

  useEffect(() => {
    mounted.current = true;
    void loadCatalog();
    return () => { mounted.current = false; };
  }, []);
  useEffect(() => () => { if (audioUrl) URL.revokeObjectURL(audioUrl); }, [audioUrl]);

  async function searchVoices() {
    if (!provider || !fish || lock.current) return;
    lock.current = true;
    setPhase('search');
    setVoiceError('');
    setSearched(false);
    setVoices([]);
    try {
      const result = await callCapability<{items?: Voice[]}>('media.audio.voice.list', {service: provider.id, query: query.trim(), self_only: false, page_size: 30});
      if (mounted.current) {
        setVoices((result.items ?? []).filter(item => fishVoiceId(item.id)));
        setSearched(true);
      }
    } catch (reason) {
      if (mounted.current) setVoiceError(friendlyError(String((reason as Error).message), '音色查询失败，可以输入 Fish Audio 音色链接或 ID。'));
    } finally {
      lock.current = false;
      if (mounted.current) setPhase('idle');
    }
  }

  async function loadPreview(source: AudioDraft) {
    const result = await callCapability<{items?: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {
      workspace_root: workspace, media_paths: {[source.id]: source.path},
    });
    const ready = result.items?.find(item => item.id === source.id);
    if (!ready || ready.kind !== 'audio' || !ready.audio_duration_seconds) throw new Error('无法读取生成旁白的音频时长。');
    const file = await readPreviewFile(workspace, source.path);
    if (!mounted.current) return;
    setMedia(ready);
    setAudioUrl(URL.createObjectURL(bytesToBlob(file.bytes, 'audio/wav')));
  }

  async function generate() {
    if (lock.current || !provider || !text.trim() || (fish && !voiceId) || !validSpeed) return;
    lock.current = true;
    clearPreview();
    setPhase('generate');
    try {
      if (!/^[a-z\d-]+$/i.test(projectId)) throw new Error('项目 ID 无效，请重新打开项目。');
      const id = `narration-${crypto.randomUUID()}`;
      const result = await callCapability<{state?: string; path?: string}>('media.audio.speech', {
        service: provider.id, model: provider.model, ...(voiceId ? {voice: voiceId} : {}),
        text: text.trim(), format: 'wav', speed: speedNumber,
        filename: id, output_dir: `${workspace.replace(/[\\/]+$/, '')}/.himind-media/projects/${projectId}/narration`,
      });
      if (!mounted.current) return;
      if (result.state !== 'ready' || !result.path) throw new Error('语音服务未返回旁白文件。');
      const source = {id, path: result.path, voiceName: voices.find(item => item.id === voiceId)?.title || (voiceId ? '所选音色' : '默认音色')};
      setDraft(source);
      setPhase('preview');
      await loadPreview(source);
    } catch (reason) {
      if (mounted.current) setError(friendlyError(String((reason as Error).message), '旁白生成失败。'));
    } finally {
      lock.current = false;
      if (mounted.current) setPhase('idle');
    }
  }

  async function retryPreview() {
    if (!draft || lock.current) return;
    lock.current = true;
    setPhase('preview');
    setError('');
    try { await loadPreview(draft); }
    catch (reason) { if (mounted.current) setError(friendlyError(String((reason as Error).message), '无法读取旁白。')); }
    finally { lock.current = false; if (mounted.current) setPhase('idle'); }
  }

  async function addToTimeline() {
    if (!media || placementError || lock.current) return;
    lock.current = true;
    setPhase('apply');
    setError('');
    try {
      if (!await onApply(media, startFrame)) throw new Error('旁白未加入时间轴，请检查剪辑状态后重试。');
      if (mounted.current) onClose();
    } catch (reason) {
      if (mounted.current) setError(friendlyError(String((reason as Error).message)));
    } finally {
      lock.current = false;
      if (mounted.current) setPhase('idle');
    }
  }

  return <TimelineToolDialog title="生成旁白" onClose={() => { if (!lock.current) onClose(); }}>
    <div className="subtitle-import transcription-dialog" aria-busy={pending || catalogLoading}>
      <div className="flex flex-wrap items-end gap-2">
        <label className="timeline-task-field min-w-0 flex-1">语音服务<select className="field" value={providerKey} disabled={pending || catalogLoading || !providers.length} onChange={event => { setProviderKey(event.target.value); setVoice(''); setVoices([]); setVoiceError(''); setSearched(false); clearPreview(); }}>
          {!providers.length && <option value="">{catalogLoading ? '正在读取…' : '无可用服务'}</option>}
          {providers.map(item => { const key = JSON.stringify([item.id, item.model]); return <option key={key} value={key}>{item.name} · {item.model}</option>; })}
        </select></label>
        <button type="button" className="icon-btn" aria-label="刷新语音服务" title="刷新语音服务" disabled={catalogLoading || pending} onClick={() => void loadCatalog()}><RefreshCw size={14} /></button>
      </div>
      {catalogError ? <p role="alert">{catalogError}</p> : !catalogLoading && !providers.length ? <p role="status">请在 HiMind Agent 设置的 AI 服务中添加语音合成服务，再刷新列表。</p> : null}
      {fish && <>
        <form className="flex flex-wrap items-end gap-2" onSubmit={event => { event.preventDefault(); void searchVoices(); }}>
          <label className="timeline-task-field min-w-0 flex-1">搜索 Fish Audio 音色<input className="field" maxLength={200} value={query} disabled={pending} onChange={event => setQuery(event.target.value)} /></label>
          <button type="submit" className="btn" disabled={pending}><Search size={13} />{phase === 'search' ? '搜索中…' : '搜索'}</button>
        </form>
        {voiceError ? <p role="alert">{voiceError}</p> : searched && !voices.length ? <p role="status">没有匹配的音色。</p> : null}
        {voices.length > 0 && <label className="timeline-task-field">搜索结果<select className="field" value={voices.some(item => item.id === voiceId) ? voiceId : ''} disabled={pending} onChange={event => { setVoice(event.target.value); clearPreview(); }}>
          <option value="">选择音色</option>
          {voices.map(item => <option key={item.id} value={item.id}>{item.title || item.id}</option>)}
        </select></label>}
      </>}
      {provider && <label className="timeline-task-field">{fish ? 'Fish Audio 音色链接或 ID' : '音色'}<input className="field" maxLength={fish ? 300 : 120} value={voice} disabled={pending} placeholder={fish ? undefined : '使用服务默认音色'} onChange={event => { setVoice(event.target.value); clearPreview(); }} /></label>}
      <label className="timeline-task-field">旁白文稿<textarea className="field" rows={3} maxLength={2000} disabled={pending} value={text} onChange={event => { setText(event.target.value); clearPreview(); }} /></label>
      <div className="flex flex-wrap gap-3">
        <label className="timeline-task-field">语速<input className="field" type="number" min="0.5" max="2" step="0.05" value={speed} disabled={pending} onChange={event => { setSpeed(event.target.value); clearPreview(); }} /></label>
        <label className="timeline-task-field">入点（秒）<input className="field" type="number" min="0" step="0.001" value={start} disabled={phase === 'apply'} onChange={event => setStart(event.target.value)} /></label>
      </div>
      {placementError && <p role="status">{placementError}</p>}
      {error && <p role="alert">{error}</p>}
      {audioUrl && media && <div>
        <p>{draft?.voiceName} · {media.audio_duration_seconds?.toFixed(2)} 秒</p>
        <audio className="w-full" controls src={audioUrl} aria-label="旁白试听" onError={() => setError('旁白无法播放，请重新读取试听。')} />
      </div>}
      {provider && <p className="text-[11px]" style={{color: 'var(--fg-muted)'}}>生成时会将文稿发送至所选语音服务，并按服务计费。</p>}
      <div className="flex flex-wrap gap-2">
        <button type="button" className={audioUrl ? 'btn' : 'btn btn-primary'} disabled={!provider || catalogLoading || pending || !text.trim() || (fish && !voiceId) || !validSpeed} onClick={() => void generate()}><AudioLines size={14} />{phase === 'generate' ? '正在生成…' : draft ? '重新生成' : '生成旁白'}</button>
        {draft && (!audioUrl || error) && <button type="button" className="btn" disabled={pending} onClick={() => void retryPreview()}>{phase === 'preview' ? '正在读取…' : '重新读取试听'}</button>}
        <button type="button" className="btn btn-primary" disabled={!media || pending || !!placementError} onClick={() => void addToTimeline()}><Plus size={14} />{phase === 'apply' ? '正在加入…' : '加入旁白轨'}</button>
      </div>
    </div>
  </TimelineToolDialog>;
}
