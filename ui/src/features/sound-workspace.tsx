import {useEffect, useRef, useState} from 'react';
import {ArrowRight, AudioLines, Play, Plus, RefreshCw, Save, Search, Undo2} from 'lucide-react';
import {callCapability} from '../api/capability';
import {useEditorNavigationGuard} from '../components/navigation-guard';
import type {PlanShot, ProjectDetail} from '../types';
import {friendlyError} from '../utils/userFacing';
import {audibleAudioTracks, isMusicTrack, narrationWindows} from './timeline/audio-audibility';
import {useAudioPeaks, usePreviewBlob} from './timeline/hooks';
import {availableSpeechProviders, fishVoiceId} from './timeline/narration-providers';
import type {ProviderCatalog} from './timeline/transcription';
import type {Timeline, TimelineMediaRef} from './timeline/types';
import {DEFAULT_DUCK, availableNarrationTrack, defaultSoundPicture, findSoundClip, isSoundPicture, musicDuckDepth, soundCues, soundPlacement, timelineFromSoundPicture, timelineWithSoundCue, voiceSignature, type SoundCue, type SoundDraft, type SoundPlan, type VoiceTake} from './sound-plan';
import './sound-workspace.css';
import {markerProblem, type MarkerInput} from './sound-plan';

type SoundRecord = {revision: number; plan: SoundPlan};
type Voice = {id: string; title?: string};
type SavedTimeline = {timeline: Timeline | null; ok?: boolean; blockers?: string[]};
type Preview = {path: string; start: number};
const emptyDraft: SoundDraft = {};
const seconds = (value: number) => value.toFixed(2) + ' 秒';
const errorMessage = (value: unknown) => friendlyError(value instanceof Error ? value.message : String(value));
const serviceKey = (id?: string, model?: string) => JSON.stringify([id, model]);

function Waveform({peaks, label}: {peaks: number[]; label: string}) {
  if (!peaks.length) return null;
  return <svg className="sound-wave" viewBox="0 0 240 28" preserveAspectRatio="none" role="img" aria-label={label}>
    {peaks.map((peak, index) => {
      const x = (index + 0.5) * 240 / peaks.length;
      const height = Math.max(0.5, peak * 13);
      return <line key={index} x1={x} x2={x} y1={14 - height} y2={14 + height} />;
    })}
  </svg>;
}

export function SoundWorkspace({workspace, detail, shots, selectedCueId, onCueChange, onCut}: {
  workspace: string;
  detail: ProjectDetail;
  shots: PlanShot[];
  selectedCueId?: string;
  onCueChange: (id: string) => void;
  onCut: () => void;
}) {
  const project = detail.project.id;
  const scope = {workspace_root: workspace, project_id: project};
  const [saved, setSaved] = useState<SoundRecord | null>(null);
  const [plan, setPlan] = useState<SoundPlan>({});
  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [selectedMarkerId, setSelectedMarkerId] = useState<string | null>(null);
  const [providers, setProviders] = useState<ReturnType<typeof availableSpeechProviders>>([]);
  const [query, setQuery] = useState('');
  const [voices, setVoices] = useState<Voice[]>([]);
  const [voiceStatus, setVoiceStatus] = useState('');
  const [phase, setPhase] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [pictureMedia, setPictureMedia] = useState<TimelineMediaRef | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [heard, setHeard] = useState('');
  const [previous, setPrevious] = useState(false);
  const [position, setPosition] = useState<'planned' | 'keep' | ''>('');
  const [undo, setUndo] = useState<{before: Timeline; after: number} | null>(null);
  const [marker, setMarker] = useState<MarkerInput | null>(null);
  const [markerError, setMarkerError] = useState<ReturnType<typeof markerProblem>>(null);
  const markerTrigger = useRef<HTMLButtonElement>(null);
  const markerForm = useRef<HTMLFieldSetElement>(null);
  const workspaceRef = useRef<HTMLElement>(null);
  const [previewTime, setPlayhead] = useState<number | null>(null);
  const lock = useRef(false);
  const video = useRef<HTMLVideoElement>(null);

  const storyboard = soundCues(detail.storyboard, shots);
  const markers = plan.markers ?? [];
  const cues = [...storyboard, ...markers].sort((left, right) => left.start - right.start);
  const cue = markers.find(item => item.id === selectedMarkerId) ??
    storyboard.find(item => item.id === selectedCueId) ?? storyboard[0] ?? cues[0];
  const playhead = previewTime ?? cue?.start ?? 0;
  const draft = cue ? plan.drafts?.[cue.id] ?? emptyDraft : emptyDraft;
  const provider = providers.find(item => serviceKey(item.id, item.model) === serviceKey(plan.provider, plan.model)) ??
    (plan.provider ? undefined : providers[0]);
  const fish = provider?.adapter === 'fish-audio-tts';
  const rawVoice = draft.voice || plan.voice || '';
  const voice = fish ? fishVoiceId(rawVoice) : rawVoice.trim();
  const signature = voiceSignature(plan, draft, provider?.id, provider?.model);
  const take = previous ? draft.previous : draft.take;
  const fresh = draft.take?.signature === signature;
  const duck = plan.duck ?? DEFAULT_DUCK;
  const busy = !!phase;
  const dirty = !!saved && JSON.stringify(saved.plan) !== JSON.stringify(plan);
  const videos = (detail.artifacts ?? []).filter(isSoundPicture);
  const picture = videos.find(item => item.artifact_id === plan.picture) ?? (!plan.picture ? defaultSoundPicture(videos) : undefined);
  const base = timeline ?? (pictureMedia && pictureMedia.id === picture?.artifact_id ? timelineFromSoundPicture(pictureMedia, plan.embeddedMusic ?? false) : null);
  const fps = base ? base.timebase.num / base.timebase.den : 30;
  const total = base ? base.duration_frames / fps : detail.project.duration_seconds || 0;
  const timelinePicture = base?.tracks.find(track => track.kind === 'video' && !track.muted)?.clips[0];
  const timelinePictureMedia = base?.media?.find(item => item.id === timelinePicture?.media_id);
  const picturePath = timeline ? timelinePictureMedia?.uri || '' : picture?.path || '';
  const [stream, setStream] = useState<{key: string; url?: string}>();
  const [retryPicture, setRetryPicture] = useState(0);
  const streamKey = !timeline && picture && !preview ? JSON.stringify([workspace, picture.artifact_id, retryPicture]) : '';
  useEffect(() => {
    if (!streamKey || !picture) return;
    let current = true;
    void callCapability<{stream_url?: string}>('media.workbench.artifact.read', {
      workspace_root: workspace, artifact_id: picture.artifact_id, playback: true,
    }).then(data => {
      if (!current) return;
      const url = data?.stream_url || '';
      setStream({key: streamKey, url: /^http:\/\/127\.0\.0\.1:\d+\/plugin-media\?ticket=/.test(url) ? url : undefined});
    }).catch(() => {if (current) setStream({key: streamKey});});
    return () => {current = false;};
  }, [workspace, streamKey]);
  const localStream = stream?.key === streamKey ? stream.url : '';
  const fallback = usePreviewBlob(workspace, picturePath, !preview && (!streamKey || (stream?.key === streamKey && !localStream)), 'video/mp4', retryPicture);
  const pictureBlob = localStream ? {url: localStream, error: ''} : fallback;
  const previewBlob = usePreviewBlob(workspace, preview?.path ?? '', Boolean(preview), 'video/mp4');
  const voiceBlob = usePreviewBlob(workspace, take?.uri ?? '', !draft.musicOnly, 'audio/wav');
  const voicePeaks = useAudioPeaks(voiceBlob.blob, 96);
  const cueStart = cue?.start;
  function seekPicture(element: HTMLVideoElement, start: number | undefined) {
    if (start === undefined || element.readyState < HTMLMediaElement.HAVE_METADATA || start >= element.duration) return;
    element.pause();
    element.currentTime = start;
  }
  useEffect(() => {
    if (video.current) seekPicture(video.current, cueStart);
  }, [cue?.id, cueStart, pictureBlob.url, preview]);
  const audible = base ? audibleAudioTracks(base.tracks) : [];
  const music = audible.find(isMusicTrack);
  const musicMedia = base?.media?.find(item => item.id === music?.clips[0]?.media_id);
  const musicBlob = usePreviewBlob(workspace, musicMedia?.uri ?? '', !!musicMedia);
  const musicPeaks = useAudioPeaks(musicBlob.blob, 96);
  let existing: ReturnType<typeof findSoundClip> = undefined;
  let placement: ReturnType<typeof soundPlacement> | undefined;
  let placementError = '';
  if (cue) {
    try {
      existing = findSoundClip(timeline, cue);
      if (base && take && !draft.musicOnly) placement = soundPlacement(cue, draft, base, take, position === 'keep' ? existing?.clip : undefined);
    } catch (reason) { placementError = errorMessage(reason); }
  }
  const plannedFrame = cue ? Math.round((cue.start + (draft.offset ?? 0)) * fps) : 0;
  const moved = !!existing && existing.clip.start_frame !== plannedFrame;
  const listened = Boolean(preview && heard === preview.path && !previous);
  const windows = narrationWindows(audible, fps, existing?.clip.id);
  const hasSolo = base?.tracks.some(track => track.kind === 'audio' && track.solo);
  if (placement) {
    const {start, duration} = placement;
    const track = existing?.track ?? base?.tracks.find(item => availableNarrationTrack(item, start, duration));
    if (!hasSolo || track?.solo) windows.push({start: start / fps, end: (start + duration) / fps});
  }
  const curve = Array.from({length: 241}, (_, x) => {
    const depth = musicDuckDepth(windows, x * total / 240, duck);
    return x + ',' + (3 + 22 * depth / Math.max(1,duck.depth_db)).toFixed(2);
  }).join(' ');

  function clearPreview() {
    setPreview(null);
    setHeard('');
  }
  function update(values: Partial<SoundPlan>) {
    setPlan(current => ({...current, ...values}));
    clearPreview();
  }
  function edit(values: Partial<SoundDraft>) {
    if (cue) update({drafts: {...plan.drafts, [cue.id]: {...draft, ...values}}});
  }
  function select(next: SoundCue) {
    if (storyboard.some(item => item.id === next.id)) {
      setSelectedMarkerId(null);
      onCueChange(next.id);
    } else {
      setSelectedMarkerId(next.id);
    }
    setPrevious(false);
    setPosition('');
    clearPreview();
    setPlayhead(next.start);
  }

  async function run(label: string, operation: () => Promise<void>, success = '') {
    if (lock.current) return false;
    lock.current = true;
    setPhase(label);
    setError('');
    setNotice('');
    try { await operation(); setNotice(success); return true; }
    catch (reason) { setError(errorMessage(reason)); return false; }
    finally { lock.current = false; setPhase(''); }
  }

  async function loadProject() {
    const [record, sequence] = await Promise.all([
      callCapability<SoundRecord>('media.workbench.sound.get', scope),
      callCapability<SavedTimeline>('media.workbench.timeline.get', scope),
    ]);
    setSaved(record);
    setPlan(record.plan);
    setTimeline(sequence.timeline);
  }
  async function loadProviders() {
    const next = await callCapability<ProviderCatalog>('media.provider.catalog', {});
    setProviders(availableSpeechProviders(next));
  }
  useEffect(() => {
    void loadProject().catch(reason => setError(errorMessage(reason)));
    void loadProviders().catch(reason => setVoiceStatus(errorMessage(reason)));
  }, [workspace,project]);
  useEffect(() => {
    if (!picture || timeline) return;
    let current = true;
    void callCapability<{items: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {
      workspace_root: workspace, media_paths: {[picture.artifact_id]:picture.path},
    }).then(result => {
      if (!current) return;
      const media = result.items[0];
      if (!media) throw new Error('无法读取底片。');
      timelineFromSoundPicture(media, false);
      setPictureMedia(media);
    }).catch(reason => { if (current) setError(errorMessage(reason)); });
    return () => { current = false; };
  }, [workspace,picture?.artifact_id,picture?.path,timeline]);

  async function savePlan(next: SoundPlan, revision = saved?.revision) {
    if (revision === undefined) throw new Error('声音编排尚未加载。');
    const receipt = await callCapability<SoundRecord>('media.workbench.sound.save', {...scope, expected_revision:revision, plan:next});
    if (receipt.revision !== revision + 1) throw new Error('未能确认声音编排已保存。');
    setSaved(receipt);
    setPlan(receipt.plan);
    return receipt;
  }
  const save = () => run('正在保存', async () => { await savePlan(plan); },'声音编排已保存。');
  useEditorNavigationGuard({label:'声音编排',dirty,busy,save,discard:() => { if (saved) setPlan(saved.plan); clearPreview(); }});

  function lookupVoices() {
    if (!provider || !fish) return;
    void run('正在查询音色', async () => {
      setVoices([]);
      setVoiceStatus('');
      const result = await callCapability<{items?: Voice[]}>('media.audio.voice.list', {
        service:provider.id, query:query.trim(), self_only:false, page_size:30,
      });
      const matches = (result.items ?? []).filter(item => fishVoiceId(item.id));
      setVoices(matches);
      if (!matches.length) setVoiceStatus('没有匹配音色，可填写音色链接或 ID。');
    });
  }

  const speed = draft.speed ?? 1;
  const canGenerate = !!(saved && cue && provider && draft.text?.trim() && !draft.musicOnly && (!fish || voice) && speed >= 0.5 && speed <= 2);
  const canAudition = !!placement && (!moved || !!position);
  function generate() {
    if (!canGenerate || !cue || !provider) return;
    void run('正在生成旁白', async () => {
      if (!/^[a-z\d][a-z\d_-]{1,63}$/i.test(project)) throw new Error('项目 ID 无效。');
      const configured = {...plan, provider:provider.id, model:provider.model};
      const snapshot = await savePlan(configured);
      const id = 'voice-' + crypto.randomUUID();
      const result = await callCapability<{state: string; path: string; sha256: string; voice?: string}>('media.audio.speech', {
        text:draft.text?.trim(), service:provider.id, model:provider.model, ...(voice ? {voice} : {}),
        speed, format:'wav', filename:id, output_dir:workspace.replace(/[\\/]+$/,'') + '/.himind-media/projects/' + project + '/narration',
      });
      if (result.state !== 'ready' || !result.path || !result.sha256 || (fish && result.voice !== voice)) throw new Error('服务未返回所选音色的有效音频。');
      const inspected = await callCapability<{items: TimelineMediaRef[]}>('media.workbench.timeline.media.catalog', {
        workspace_root:workspace, media_paths:{[id]:result.path},
      });
      const media = inspected.items.find(item => item.id === id);
      if (!(media?.audio_duration_seconds && media.sha256?.toLowerCase() === result.sha256.toLowerCase())) {
        throw new Error('无法核对已生成旁白的文件完整性和时长。');
      }
      const nextTake: VoiceTake = {id, uri:media.uri, seconds:media.audio_duration_seconds, sha256:result.sha256, signature};
      const next = {...configured, drafts:{...plan.drafts, [cue.id]:{...draft, take:nextTake, previous:draft.take}}};
      setPlan(next);
      setPrevious(false);
      clearPreview();
      await savePlan(next,snapshot.revision);
    },'旁白已生成，待审听。');
  }

  function audition() {
    if (!cue || !base || !take || !placement || (moved && !position)) return;
    void run('正在生成带画面试听', async () => {
      clearPreview();
      const sequence = timelineWithSoundCue(base,cue,draft,take,duck,position === 'keep');
      const start = Math.round(cue.start * fps);
      const end = Math.min(sequence.duration_frames,Math.round(cue.end * fps));
      const count = Math.min(Math.floor(10 * fps),end - start);
      if (count < 1 || placement.start + placement.duration > start + count) {
        throw new Error('单次审听最多 10 秒，请缩短旁白或细分镜头。');
      }
      const result = await callCapability<{state:string; path?:string; start_frame?:number; duration_frames?:number; blockers?:string[]}>('media.workbench.timeline.preview.range', {
        workspace_root:workspace, timeline:sequence, media_paths:Object.fromEntries((sequence.media ?? []).map(item => [item.id,item.uri])),
        start_frame:start, duration_frames:count, burn_subtitles:false,
      });
      if (result.state !== 'ready' || !result.path || result.start_frame !== start || result.duration_frames !== count) {
        throw new Error(result.blockers?.join('，') || '未生成带画面试听。');
      }
      setPreview({path:result.path,start:start / fps});
      setPlayhead(start / fps);
    });
  }

  async function saveTimeline(next: Timeline, revision: number, empty: boolean) {
    const result = await callCapability<SavedTimeline>('media.workbench.timeline.save', {...scope,timeline:next,expected_revision:revision,expect_empty_timeline:empty});
    if (!result.ok || !result.timeline) throw new Error(result.blockers?.join('，') || '时间轴未保存。');
    setTimeline(result.timeline);
    return result.timeline;
  }
  const canApply = !!(base && cue && !placementError && (draft.musicOnly ? existing : fresh && listened && (!moved || position)));
  let nextStep = '';
  if (cue) {
    if (draft.musicOnly) nextStep = existing ? '应用后将移除此段的旁白。' : '此段不需要旁白。';
    else if (placementError) nextStep = '请调整旁白或入点。';
    else if (!base) nextStep = '先选择可用底片。';
    else if (moved && !position) nextStep = '请选择应用位置。';
    else if (previous) nextStep = '正在查看上一版。返回当前版后可应用。';
    else if (fresh) nextStep = listened ? '试听完成，可以应用。' : preview ? '播放至本段结束后可应用。' : '带画面试听后可应用。';
    else if (!provider || (fish && !voice)) nextStep = '在项目配音设置中选择服务和音色。';
    else if (!draft.text?.trim()) nextStep = '输入文稿后可生成。';
    else nextStep = draft.take ? '文稿或音色已变更，请重配。' : '可以生成本段旁白。';
  }
  function apply() {
    if (!base || !cue || !canApply) return;
    void run('正在应用到剪辑', async () => {
      const updated = timelineWithSoundCue(base,cue,draft,draft.take,duck,position === 'keep');
      if (dirty) await savePlan(plan);
      const committed = await saveTimeline(updated,timeline?.revision ?? 0,!timeline);
      setUndo({before:base,after:committed.revision});
      setPosition('');
      clearPreview();
    },draft.musicOnly ? '此镜头的旁白已移除。' : '此镜头的旁白已应用到剪辑。');
  }
  function undoApply() {
    if (!undo) return;
    void run('正在撤销', async () => {
      await saveTimeline(undo.before,undo.after,false);
      setUndo(null);
      clearPreview();
    },'已撤销本次旁白应用。');
  }

  function revealPanel(selector: string) {
    const panel = workspaceRef.current?.querySelector<HTMLElement>(selector);
    panel?.focus({preventScroll: true});
    panel?.scrollIntoView({block: 'start'});
  }
  function focusMarker(selector: string) {
    requestAnimationFrame(() => {
      const form = markerForm.current;
      form?.querySelector<HTMLInputElement>(selector)?.focus({preventScroll: true});
      form?.scrollIntoView({block: 'nearest'});
    });
  }
  function closeMarker() {
    setMarker(null);
    setMarkerError(null);
    requestAnimationFrame(() => markerTrigger.current?.focus());
  }
  function addMarker() {
    if (!marker || busy) return;
    const problem = markerProblem(marker, total);
    if (problem) {
      setMarkerError(problem);
      focusMarker(`[name="${problem.field}"]`);
      return;
    }
    const start = Number(marker.start), end = Number(marker.end);
    const next = {id:'marker-' + crypto.randomUUID(),label:marker.label.trim(),start,end};
    update({markers:[...(plan.markers ?? []),next]});
    select(next);
    closeMarker();
    setError('');
  }
  function cueState(item: SoundCue) {
    const row = plan.drafts?.[item.id] ?? emptyDraft;
    if (row.musicOnly) return '仅配乐';
    if (!row.text?.trim()) return '未编排';
    if (!row.take) return '待生成';
    if (row.take.signature !== voiceSignature(plan,row,provider?.id,provider?.model)) return '待重配';
    try {
      if (findSoundClip(timeline,item)?.clip.media_id === row.take.id) return '已入轨';
      if (base) soundPlacement(item,row,base,row.take);
    } catch { return '检查位置'; }
    return '待审听';
  }

  const number = (label: string, value: number, min: number, max: number, step: number, change: (value: number) => void) =>
    <label className="sound-field">{label}<input className="field" type="number" min={min} max={max} step={step} key={value}
      defaultValue={value} onBlur={event => {
        const input = event.currentTarget;
        if (Number.isFinite(input.valueAsNumber) && input.valueAsNumber >= min && input.valueAsNumber <= max) change(input.valueAsNumber);
        else input.value = String(value);
      }} onKeyDown={event => { if (event.key === 'Enter') event.currentTarget.blur(); }} /></label>;

  if (!saved) return <section className="sound-workspace sound-empty" aria-label="声音编排">
    {error ? <><p role="alert">{error}</p><button className="btn" type="button" onClick={() => void run('正在加载',loadProject)}>重新读取</button></> :
      <p role="status">正在读取声音编排…</p>}
  </section>;

  return <section ref={workspaceRef} className="sound-workspace" aria-label="声音编排" aria-busy={busy}>
    <nav className="sound-quick-nav" aria-label="声音编排定位">
      <button type="button" className="btn btn-ghost" onClick={() => revealPanel('.sound-bar')}>分镜列表</button>
      <button type="button" className="btn btn-ghost" onClick={() => revealPanel('.sound-monitor')}>试听画面</button>
      <button type="button" className="btn btn-ghost" onClick={() => revealPanel('.sound-controls')}>旁白设置</button>
    </nav>
    <header className="sound-bar" tabIndex={-1}>
      <strong>声音编排</strong><span role="status">{phase || notice || (dirty ? '有未保存修改' : '已保存')}</span>
      <div className="sound-actions">
        <button type="button" className="btn" disabled={busy || !undo} onClick={undoApply}><Undo2 size={14} />撤销应用</button>
        <button type="button" className="btn" disabled={busy || !dirty} onClick={() => void save()}><Save size={14} />保存编排</button>
        <button type="button" className="btn" disabled={busy} onClick={onCut}>进入剪辑<ArrowRight size={14} /></button>
      </div>
    </header>
    {error && <p className="sound-error" role="alert">{error}</p>}
    <div className="sound-columns">
      <aside className="sound-scenes" aria-label="分镜声音段">
        <div className="sound-heading"><h2>分镜</h2><button ref={markerTrigger} type="button" className="icon-btn" title="添加时间标记" aria-label="添加时间标记" aria-expanded={Boolean(marker)} disabled={busy}
          onClick={() => {
            if (!marker) setMarker({label:'',start:playhead.toFixed(2),end:Math.min(total || playhead + 3,playhead + 3).toFixed(2)});
            focusMarker('input');
          }}><Plus size={15} /></button></div>
        {marker && <fieldset ref={markerForm} className="sound-marker" aria-label="新建时间标记" disabled={busy} onChange={() => setMarkerError(null)}
          onKeyDown={event => {
            if (event.nativeEvent.isComposing) return;
            if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); closeMarker(); }
            if (event.key === 'Enter' && event.target instanceof HTMLInputElement) { event.preventDefault(); addMarker(); }
          }}>
          <label className="sound-field">标记名称<input name="label" className="field" maxLength={80} value={marker.label} aria-invalid={markerError?.field === 'label'} aria-describedby={markerError?.field === 'label' ? 'marker-error' : undefined} onChange={event => setMarker({...marker,label:event.target.value})} /></label>
          <div className="sound-fields">
            <label className="sound-field">起点（秒）<input name="start" className="field" type="number" min="0" step="0.01" value={marker.start} aria-invalid={markerError?.field === 'start'} aria-describedby={markerError?.field === 'start' ? 'marker-error' : undefined} onChange={event => setMarker({...marker,start:event.target.value})} /></label>
            <label className="sound-field">终点（秒）<input name="end" className="field" type="number" min="0" step="0.01" value={marker.end} aria-invalid={markerError?.field === 'end'} aria-describedby={markerError?.field === 'end' ? 'marker-error' : undefined} onChange={event => setMarker({...marker,end:event.target.value})} /></label>
          </div>
          {markerError && <p role="alert" id="marker-error">{markerError.message}</p>}
          <div className="sound-actions"><button type="button" className="btn" onClick={closeMarker}>取消</button><button type="button" className="btn btn-primary" onClick={addMarker}>添加标记</button></div>
        </fieldset>}
        {!cues.length && <p className="sound-muted">没有可用的分镜时间范围。可添加时间标记。</p>}
        {cues.map(item => <button key={item.id} type="button" className="sound-scene" aria-pressed={cue?.id === item.id} disabled={busy} onClick={() => select(item)}>
          <span>{item.start.toFixed(2)}–{item.end.toFixed(2)} 秒</span><span>{cueState(item)}</span>
          <strong title={item.label}>{item.label}</strong>{plan.drafts?.[item.id]?.text && <small>{plan.drafts[item.id].text}</small>}
        </button>)}
      </aside>
      <section className="sound-monitor" aria-label="分镜试听" tabIndex={-1}>
        <div className="sound-heading"><h2>{preview ? '带画面试听' : '画面'}</h2>
          {preview && <button type="button" className="btn btn-ghost" disabled={busy} onClick={clearPreview}>原画面</button>}</div>
        {!timeline && <div className="sound-marker">
          <label className="sound-field">底片<select className="field" value={picture?.artifact_id ?? ''} disabled={busy} onChange={event => update({picture:event.target.value})}>
            {!picture && <option value="">请选择底片</option>}{videos.map(item => <option key={item.artifact_id} value={item.artifact_id}>{item.title || item.artifact_id}</option>)}
          </select></label>
          {picture && <label className="sound-toggle"><input type="checkbox" checked={plan.embeddedMusic ?? false} disabled={busy}
            onChange={event => update({embeddedMusic:event.target.checked})} />底片原声是配乐</label>}
        </div>}
        <div className="sound-picture">
          {preview ? previewBlob.url ? <video key={preview.path} controls playsInline preload="auto" src={previewBlob.url} aria-label="带画面试听视频"
            onTimeUpdate={event => setPlayhead(preview.start + event.currentTarget.currentTime)} onEnded={() => setHeard(preview.path)}
            onError={() => setError('试听视频无法播放。')} /> : <p role={previewBlob.error ? 'alert' : 'status'}>{previewBlob.error || '正在读取试听视频…'}</p> :
            pictureBlob.url ? <video ref={video} controls playsInline preload="metadata" src={pictureBlob.url} aria-label="底片画面"
              onLoadedMetadata={event => seekPicture(event.currentTarget, cueStart)}
              onTimeUpdate={event => setPlayhead(event.currentTarget.currentTime)} onError={() => localStream ? setStream({key: streamKey}) : setError('底片无法播放。')} /> :
              <p role={pictureBlob.error ? 'alert' : 'status'}>{pictureBlob.error || (picturePath ? '正在读取底片，可先查看分镜和配音设置。' : '没有可预览的底片。')}{pictureBlob.error && <button className="btn" onClick={()=>setRetryPicture(v=>v+1)}>重试读取</button>}</p>}
        </div>
        <div className="sound-meter">
          <div className="sound-heading"><h2>声音时间轴</h2><span>{seconds(playhead)} / {seconds(total)}</span></div>
          <div className="sound-ruler" aria-label="分镜位置">
            {cues.map(item => <button key={item.id} type="button" title={item.label} aria-label={item.label} aria-pressed={cue?.id === item.id} disabled={busy}
              style={{left:(100 * item.start / (total || 1)) + '%',width:(100 * (item.end - item.start) / (total || 1)) + '%'}} onClick={() => select(item)} />)}
            <i style={{left:Math.min(100,Math.max(0,100 * playhead / (total || 1))) + '%'}} />
          </div>
          <div className="sound-lane"><span>旁白</span><div>{placement && <div className="sound-voice-span" style={{left:(100 * placement.start / fps / total) + '%',width:(100 * placement.duration / fps / total) + '%'}}>
            <Waveform peaks={voicePeaks} label="当前旁白波形" />
          </div>}</div></div>
          <div className="sound-lane"><span>配乐</span><div><Waveform peaks={musicPeaks} label="配乐波形" />{music &&
            <svg className="sound-curve" viewBox="0 0 240 28" preserveAspectRatio="none" role="img" aria-label="配乐自动压低曲线"><polyline points={curve} /></svg>}</div></div>
        </div>
      </section>
      <aside className="sound-controls" aria-label="旁白设置" tabIndex={-1}>
        <fieldset className="sound-control-scroll" disabled={busy}>
        {cue && <>
          <div className="sound-heading"><h2>当前分镜</h2><span>{seconds(cue.end - cue.start)}</span></div>
          <p className="sound-current-cue" title={cue.label}>{cue.start.toFixed(2)}–{cue.end.toFixed(2)} 秒 · {cue.label}</p>
          <label className="sound-toggle"><input type="checkbox" checked={draft.musicOnly ?? false} onChange={event => edit({musicOnly:event.target.checked})} />仅配乐</label>
          {!draft.musicOnly && <label className="sound-field">旁白文稿<textarea className="field" rows={3} maxLength={2000} value={draft.text ?? ''} onChange={event => edit({text:event.target.value})} /></label>}
        </>}
        <details className="sound-details sound-voice-settings">
        <summary>项目配音设置{provider ? <span>{provider.name}</span> : null}</summary>
        <div className="sound-settings-content">
        <div className="sound-heading"><span>语音连接</span><button type="button" className="icon-btn" title="刷新语音服务" aria-label="刷新语音服务"
          onClick={() => void run('正在读取语音服务',loadProviders)}><RefreshCw size={14} /></button></div>
        <label className="sound-field">语音服务<select className="field" value={provider ? serviceKey(provider.id,provider.model) : ''} onChange={event => {
          const item = providers.find(value => serviceKey(value.id,value.model) === event.target.value);
          if (item) update({provider:item.id,model:item.model,voice:''});
          setVoices([]);
          setVoiceStatus('');
        }}>
          {!provider && <option value="">{providers.length ? '请选择语音服务' : '无可用语音服务'}</option>}
          {providers.map(item => <option key={serviceKey(item.id,item.model)} value={serviceKey(item.id,item.model)}>{item.name} · {item.model}</option>)}
        </select></label>
        {!providers.length && <p className="sound-muted">在 HiMind Agent 添加语音服务后刷新。</p>}
        {fish && <div className="sound-search">
          <label className="sound-field">搜索音色<input className="field" value={query} maxLength={200} onChange={event => setQuery(event.target.value)}
            onKeyDown={event => { if (event.key === 'Enter') lookupVoices(); }} /></label>
          <button type="button" className="icon-btn" title="搜索 Fish Audio 音色" aria-label="搜索 Fish Audio 音色" onClick={lookupVoices}><Search size={15} /></button>
        </div>}
        {voiceStatus && <p className="sound-muted" role="status">{voiceStatus}</p>}
        {!!voices.length && <label className="sound-field">音色结果<select className="field" value={voices.some(item => item.id === plan.voice) ? plan.voice : ''}
          onChange={event => update({voice:event.target.value})}><option value="">选择音色</option>{voices.map(item => <option key={item.id} value={item.id}>{item.title || item.id}</option>)}</select></label>}
        {provider && <label className="sound-field">{fish ? '项目音色链接或 ID' : '项目音色'}<input className="field" value={plan.voice ?? ''} maxLength={300} onChange={event => update({voice:event.target.value})} /></label>}
        </div>
        </details>
        {cue && <>
          {!draft.musicOnly && <details className="sound-details">
            <summary>本段配音设置</summary>
            <div className="sound-settings-content">
            <label className="sound-field">单段音色<input className="field" placeholder="跟随项目音色" maxLength={300} value={draft.voice ?? ''} onChange={event => edit({voice:event.target.value})} /></label>
            <div className="sound-fields" key={cue.id}>
              {number('语速',speed,0.5,2,0.05,value => { if (value !== speed) edit({speed:value}); })}
              {number('相对入点（秒）',draft.offset ?? 0,0,cue.end-cue.start,0.01,value => { if (value !== (draft.offset ?? 0)) { setPosition(''); edit({offset:value}); } })}
            </div>
            <details className="sound-details"><summary>旁白增益与淡化</summary><div className="sound-fields" key={cue.id}>
              {number('增益（dB）',draft.gain ?? existing?.clip.volume_db ?? 0,-24,12,1,value => edit({gain:value}))}
              {number('淡入（秒）',draft.fadeIn ?? (existing?.clip.transition_in?.duration_frames ?? 0) / fps,0,2,0.05,value => edit({fadeIn:value}))}
              {number('淡出（秒）',draft.fadeOut ?? (existing?.clip.transition_out?.duration_frames ?? 0) / fps,0,2,0.05,value => edit({fadeOut:value}))}
            </div></details>
            </div>
          </details>}
          {moved && existing && !draft.musicOnly && <label className="sound-field">应用位置
            <select className="field" value={position} onChange={event => { setPosition(event.target.value as typeof position); clearPreview(); }}>
              <option value="">剪辑位置与分镜入点不同</option><option value="keep">保留剪辑位置 · {seconds(existing.clip.start_frame / fps)}</option>
              <option value="planned">使用分镜入点 · {seconds(plannedFrame / fps)}</option>
            </select></label>}
          {placementError && <p className="sound-error" role="alert">{placementError}</p>}
          {!draft.musicOnly && take && <div className="sound-take">
            <span>{previous ? '上一版' : fresh ? '当前配音' : '待重配'} · {seconds(take.seconds)}</span>
            {placement && !previous && fresh && <span className="sound-muted">余量 {seconds(Math.max(0, cue.end - (placement.start + placement.duration) / fps))}</span>}
            {draft.previous && <button type="button" className="btn btn-ghost" onClick={() => { setPrevious(!previous); clearPreview(); }}>{previous ? '听当前版' : '听上一版'}</button>}
            {voiceBlob.url && <audio controls src={voiceBlob.url} aria-label="单听旁白" />}
            {voiceBlob.error && <p role="alert">{voiceBlob.error}</p>}
          </div>}
        </>}
        <details className="sound-details"><summary>配乐压低</summary><div className="sound-fields">
          {number('压低（dB）',duck.depth_db,0,24,1,value => update({duck:{...duck,depth_db:value}}))}
          {number('压低过渡（秒）',duck.attack_seconds,0,2,0.05,value => update({duck:{...duck,attack_seconds:value}}))}
          {number('恢复（秒）',duck.release_seconds,0,2,0.05,value => update({duck:{...duck,release_seconds:value}}))}
        </div></details>
        </fieldset>
        {cue && <footer className="sound-cue-actions" aria-label="本段操作">
          <p className="sound-muted" role="status">{phase || nextStep}</p>
          {!draft.musicOnly && <div className="sound-actions">
            <button type="button" className="btn" disabled={busy || !canGenerate} onClick={generate}><AudioLines size={14} />{draft.take ? '重配本段' : '生成本段'}</button>
            <button type="button" className="btn" disabled={busy || !canAudition} onClick={audition}><Play size={14} />带画面试听</button>
          </div>}
          {(!draft.musicOnly || existing) && <button type="button" className="btn btn-primary" disabled={busy || !canApply} onClick={apply}>
            {draft.musicOnly ? '应用仅配乐' : existing ? '确认并替换本段' : '确认并加入旁白轨'}
          </button>}
        </footer>}
      </aside>
    </div>
  </section>;
}
