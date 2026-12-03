import {useEffect, useMemo, useRef, useState} from 'react';
import {AudioLines, Play, RefreshCw, Trash2} from 'lucide-react';
import {callCapability} from '../../api/capability';
import {TimelineToolDialog} from './tool-dialog';
import type {Timeline} from './types';
import type {SubtitleCue} from './subtitle-import';
import {correctedCues, correctionRows, planRecognitionImport, readRecognitionDraft, recognitionProviders, transcriptionBaseline, validateRecognitionScope, type CorrectionRow, type PreparedRecognition, type ProviderCatalog, type RecognitionDraft, type RecognitionPreview, type RecognitionProvider, type RecognitionScope} from './transcription';
import {checkedLocalJob, localJobActive, localRecognitionProviders, localRecognitionResult, localRecognitionStage, type LocalRecognitionJob, type LocalRecognitionModels, type LocalRecognitionReference, type LocalRecognitionRuntime} from './local-transcription';
import {RecognitionAudition, type AuditionRequest} from './recognition-audition';

const message = (error: unknown) => error instanceof Error ? error.message : String(error);

export function TranscriptionDialog({timeline, workspace, projectId, mediaPaths, selectedId, busy, onClose, onApply}: {
  timeline: Timeline; workspace: string; projectId: string; mediaPaths: Record<string, string>; selectedId: string; busy: boolean;
  onClose: () => void; onApply: (cues: SubtitleCue[], baseline: string) => Promise<boolean>;
}) {
  const baseline = transcriptionBaseline(timeline), baselineRef = useRef(baseline);
  baselineRef.current = baseline;
  const storageKey = `himind.transcription.v1:${workspace}:${projectId}`;
  const initial = useRef<RecognitionDraft | null>(null), initialized = useRef(false);
  if (!initialized.current) {
    initialized.current = true;
    try {initial.current = readRecognitionDraft(localStorage.getItem(storageKey), baseline);} catch { /* Storage can be unavailable. */ }
  }
  const audio = timeline.tracks.filter(track => track.kind === 'audio');
  const selectedTrack = audio.find(track => track.clips.some(clip => clip.id === selectedId));
  const [scope, setScope] = useState<RecognitionScope['scope']>(selectedTrack ? 'clip' : 'range');
  const [trackId, setTrackId] = useState(selectedTrack?.id ?? audio[0]?.id ?? '');
  const [clipId, setClipId] = useState(selectedTrack ? selectedId : audio[0]?.clips[0]?.id ?? '');
  const [start, setStart] = useState('0'), [end, setEnd] = useState(String(timeline.duration_frames));
  const [mode, setMode] = useState<'dialogue' | 'lyrics'>(initial.current?.mode ?? 'dialogue');
  const [language, setLanguage] = useState(initial.current?.localJob?.language ?? 'zh');
  const [providers, setProviders] = useState<RecognitionProvider[]>([]), [providerKey, setProviderKey] = useState('');
  const [catalogLoading, setCatalogLoading] = useState(false), [catalogError, setCatalogError] = useState('');
  const [localMessage, setLocalMessage] = useState('');
  const [localJob, setLocalJob] = useState<LocalRecognitionReference | undefined>(initial.current?.localJob);
  const [localStage, setLocalStage] = useState(''), [localSubmitting, setLocalSubmitting] = useState(false), [cancelPending, setCancelPending] = useState(false);
  const [prepared, setPrepared] = useState<PreparedRecognition | null>(initial.current?.prepared ?? null);
  const [rawResult, setRawResult] = useState<Record<string, unknown> | undefined>(initial.current?.result);
  const [rows, setRows] = useState<CorrectionRow[]>(initial.current?.rows ?? []);
  const [preview, setPreview] = useState<RecognitionPreview | null>(null);
  const [phase, setPhase] = useState<'idle' | 'preparing' | 'recognizing' | 'validating' | 'applying'>('idle');
  const [error, setError] = useState(''), [storageError, setStorageError] = useState('');
  const [notice, setNotice] = useState(initial.current?.localJob ? '已恢复本机识别作业，可查询进度或停止。不会重复提交识别。' : initial.current?.interrupted ? '上次识别的结果尚未收到，服务可能仍在运行。不会自动重试；再次提交可能重复计费。' : initial.current ? '已恢复本机识别草稿，请重新校验后添加；不会自动提交识别。' : '');
  const [consent, setConsent] = useState(false), [page, setPage] = useState(0);
  const [reviewKey, setReviewKey] = useState(''), [audition, setAudition] = useState<AuditionRequest>(null);
  const reviewFingerprint = JSON.stringify([baseline, prepared?.source.sha256, rawResult, rows]);
  const reviewed = reviewKey === reviewFingerprint;
  const generation = useRef(0), catalogGeneration = useRef(0), inFlight = useRef(false), mounted = useRef(true), cancelling = useRef(false);
  const provider = providers.find(item => item.key === providerKey);
  const pending = phase !== 'idle';
  const fps = timeline.timebase.num / timeline.timebase.den;
  const selection: RecognitionScope = {scope, track_id: trackId, clip_id: clipId, start_frame: start.trim() ? Number(start) : NaN, end_frame: end.trim() ? Number(end) : NaN};
  let rangeError = '', range: {start: number; end: number} | null = null;
  try {range = validateRecognitionScope(timeline, selection);} catch (err) {rangeError = message(err);}

  function forgetDraft() {try {localStorage.removeItem(storageKey);} catch {setStorageError('无法清除本机识别草稿。');}}
  function persist(next: RecognitionDraft) {
    try {
      const value = JSON.stringify(next);
      if (value.length > 4 * 1024 * 1024) throw new Error();
      localStorage.setItem(storageKey, value); setStorageError('');
    } catch {setStorageError('本机草稿未能保存，刷新后需重新准备音频。');}
  }
  function reset() {
    setReviewKey(''); setAudition(null);
    generation.current++; inFlight.current = false; setPhase('idle'); setPrepared(null); setRawResult(undefined);
    setLocalJob(undefined); setLocalStage(''); setPreview(null); setRows([]); setConsent(false); setError(''); setNotice(''); setPage(0); forgetDraft();
  }
  async function loadProviders() {
    const request = ++catalogGeneration.current;
    setCatalogLoading(true); setCatalogError(''); setConsent(false);
    try {
      const [remote, runtime, models] = await Promise.allSettled([
        callCapability<ProviderCatalog>('media.provider.catalog', {}),
        callCapability<LocalRecognitionRuntime>('media.ai.runtime.status', {}),
        callCapability<LocalRecognitionModels>('media.ai.models', {}),
      ]);
      if (!mounted.current || request !== catalogGeneration.current) return;
      const local = runtime.status === 'fulfilled' && models.status === 'fulfilled' ? localRecognitionProviders(runtime.value, models.value) : [];
      const next = [...local, ...(remote.status === 'fulfilled' ? recognitionProviders(remote.value) : [])];
      setLocalMessage(local.length ? '本机模型已就绪，音频不上传，不产生服务费用。' : runtime.status === 'rejected' || models.status === 'rejected' ? '本机识别暂不可用，请检查媒体理解工具后刷新。' : runtime.value.job_mode !== 'detached-worker-v1' ? '请先更新媒体理解工具，再刷新本机识别服务。' : '本机识别模型尚未就绪，安装模型后刷新此处。');
      if (remote.status === 'rejected') setCatalogError(`无法读取在线识别服务：${message(remote.reason)}`);
      setProviders(next); setProviderKey(key => next.some(item => item.key === key) ? key : next[0]?.key ?? '');
    } catch (err) {if (mounted.current && request === catalogGeneration.current) {setProviders([]); setCatalogError(`无法读取识别服务：${message(err)}`);}}
    finally {if (mounted.current && request === catalogGeneration.current) setCatalogLoading(false);}
  }
  useEffect(() => {
    mounted.current = true; void loadProviders();
    return () => {mounted.current = false; generation.current++; catalogGeneration.current++;};
  }, []);
  const previousBaseline = useRef(baseline);
  useEffect(() => {
    if (previousBaseline.current === baseline) return;
    previousBaseline.current = baseline;
    if (localJob) {
      generation.current++; inFlight.current = false; setPhase('idle'); setPreview(null);
      setNotice('时间轴已改变，本机作业仍保留。可查询或停止，原结果不能添加到当前时间轴。');
    } else {reset(); setNotice('时间轴已改变，请重新准备识别音频。');}
  }, [baseline]);
  // A review belongs to these exact words, times and source, never a restored draft.
  useEffect(() => {setReviewKey(''); setAudition(null);}, [baseline, prepared, rawResult, rows]);

  const plan = useMemo(() => {
    if (!prepared || !preview?.can_apply) return {value: null, error: ''};
    try {
      const cues = correctedCues(timeline, prepared.source, rows);
      return {value: {cues, ...planRecognitionImport(timeline, cues, 'recognition-preview')}, error: ''};
    } catch (err) {return {value: null, error: message(err)};}
  }, [timeline, prepared, preview, rows]);
  const current = (request: number, base: string) => mounted.current && generation.current === request && baselineRef.current === base;

  async function prepare() {
    if (inFlight.current || busy || !range) return;
    reset(); const request = ++generation.current, base = baseline;
    inFlight.current = true; setPhase('preparing');
    try {
      const result = await callCapability<PreparedRecognition>('media.workbench.timeline.transcript.prepare', {workspace_root: workspace, timeline, media_paths: mediaPaths, transcription: selection});
      if (!current(request, base)) return;
      if (result.state !== 'ready' || !result.file || !result.source?.sha256) throw new Error('音频准备未完成，请重试。');
      setPrepared(result); setNotice('音频已在本机准备好，尚未发送给识别服务。');
      persist({version: 1, baseline: base, prepared: result, mode});
    } catch (err) {if (current(request, base)) setError(`音频准备失败：${message(err)}`);}
    finally {if (current(request, base)) {setPhase('idle'); inFlight.current = false;}}
  }

  async function validateResult(result: Record<string, unknown>, source: PreparedRecognition, request: number, base: string, restoredRows?: CorrectionRow[]) {
    setPhase('validating');
    const next = await callCapability<RecognitionPreview>('media.workbench.timeline.transcript.preview', {workspace_root: workspace, timeline, transcription: {source: source.source, provider_result: result}});
    if (!current(request, base)) return;
    if (!['preview', 'empty', 'untimed'].includes(next.state)) throw new Error('识别结果未能校验，请重新准备音频。');
    const nextRows = restoredRows ?? correctionRows(timeline, next.cues);
    setPreview(next); setRows(nextRows); setPage(0);
    setNotice(next.state === 'untimed' ? '服务只返回文字，未提供时间码。可复制文字；自动字幕需要带时间码的识别结果。' : next.state === 'empty' ? '没有识别到带时间码的文字，请检查音频内容或更换范围。' : '请核对文字与起止帧，再添加到时间轴。');
    persist({version: 1, baseline: base, prepared: source, result, rows: nextRows, mode});
  }

  async function recognize() {
    if (inFlight.current || busy || !prepared || !provider || (provider.kind !== 'local' && !consent) || rawResult || localJob) return;
    const request = ++generation.current, base = baseline;
    inFlight.current = true; setPhase('recognizing'); setError(''); setNotice(''); setConsent(false);
    try {
      if (provider.kind === 'local') {
        setLocalSubmitting(true);
        const [runtime, models] = await Promise.all([callCapability<LocalRecognitionRuntime>('media.ai.runtime.status', {}), callCapability<LocalRecognitionModels>('media.ai.models', {})]);
        if (!current(request, base)) return;
        if (!localRecognitionProviders(runtime, models).some(item => item.key === provider.key)) throw new Error('所选本机模型已不可用，请刷新后重试。');
        const submitted = await callCapability<{job: LocalRecognitionJob}>('media.ai.transcribe', {workspace_root: workspace, path: prepared.file, model: provider.model, ...(language ? {language} : {})});
        const job = checkedLocalJob(submitted.job, prepared, {model: provider.model, language});
        const ref = {id: job.id, model: provider.model, language};
        // Keep the handle even if the dialog/project was closed while submission returned.
        persist({version: 1, baseline: base, prepared, mode, localJob: ref});
        if (!current(request, base)) return;
        setLocalJob(ref); setLocalSubmitting(false);
        await watchLocalJob(ref, prepared, request, base, job);
        return;
      }
      // Recheck the exact user-selected service. Never silently reroute an upload.
      const available = recognitionProviders(await callCapability<ProviderCatalog>('media.provider.catalog', {}));
      if (!current(request, base)) return;
      if (!available.some(item => item.key === provider.key)) throw new Error('所选服务已不可用，请刷新服务后重新确认。');
      persist({version: 1, baseline: base, prepared, mode, interrupted: true});
      const result = await callCapability<Record<string, unknown>>('media.audio.transcribe', {file: prepared.file, service: provider.service, model: provider.model, format: 'verbose_json', ...(language ? {language} : {}), ...(mode === 'lyrics' ? {prompt: '请忠实转写演唱歌词，保留原语言，不翻译，不补写未听到的歌词。'} : {})});
      if (!current(request, base)) return;
      setRawResult(result); persist({version: 1, baseline: base, prepared, result, mode});
      await validateResult(result, prepared, request, base);
    } catch (err) {if (current(request, base)) setError(provider.kind === 'local' ? `本机识别未完成：${message(err)}。已有字幕未改变。` : `识别未完成：${message(err)}。已有字幕未改变；重新识别可能再次计费。`);}
    finally {if (current(request, base)) {inFlight.current = false; setLocalSubmitting(false); setPhase('idle');}}
  }

  async function watchLocalJob(ref: LocalRecognitionReference, source: PreparedRecognition, request: number, base: string, first?: LocalRecognitionJob) {
    let next = first;
    while (current(request, base)) {
      const job = checkedLocalJob(next ?? await callCapability('media.ai.job.status', {job_id: ref.id}), source, ref);
      if (!current(request, base)) return;
      setLocalStage(localRecognitionStage(job));
      if (job.status === 'completed') {
        const result = localRecognitionResult(job);
        setRawResult(result); setLocalJob(undefined);
        persist({version: 1, baseline: base, prepared: source, result, mode});
        await validateResult(result, source, request, base); return;
      }
      if (!localJobActive(job)) {
        setLocalJob(undefined); persist({version: 1, baseline: base, prepared: source, mode});
        if (job.status === 'cancelled') {setNotice('本机识别已停止，已有字幕未改变。可重新识别。'); return;}
        throw new Error(job.error || '本机识别失败，请检查音频与模型后重试。');
      }
      await new Promise(resolve => setTimeout(resolve, 1500)); next = undefined;
    }
  }

  async function resumeLocalJob() {
    if (inFlight.current || !localJob || !prepared) return;
    const request = ++generation.current, base = baseline;
    inFlight.current = true; setPhase('recognizing'); setError('');
    try {await watchLocalJob(localJob, prepared, request, base);}
    catch (err) {if (current(request, base)) setError(`本机作业查询未完成：${message(err)}。作业记录已保留，可再次查询或停止。`);}
    finally {if (current(request, base)) {inFlight.current = false; setPhase('idle');}}
  }

  async function cancelLocalJob() {
    if (cancelling.current || !localJob || localSubmitting) return;
    const ref = localJob, request = generation.current, base = baseline;
    cancelling.current = true; setCancelPending(true); setError('');
    try {
      const job = checkedLocalJob(await callCapability('media.ai.job.status', {job_id: ref.id}), prepared!, ref);
      if (localJobActive(job)) await callCapability('media.ai.job.cancel', {job_id: ref.id});
      if (!current(request, base)) return;
      setNotice('已请求停止本机识别，正在等待作业确认。');
      if (!inFlight.current) void resumeLocalJob();
    } catch (err) {if (current(request, base)) setError(`停止尚未确认：${message(err)}。可查询作业状态，关闭窗口不会停止作业。`);}
    finally {cancelling.current = false; if (mounted.current) setCancelPending(false);}
  }

  async function restoreResult() {
    if (inFlight.current || !rawResult || !prepared) return;
    const request = ++generation.current, base = baseline;
    inFlight.current = true; setError('');
    try {await validateResult(rawResult, prepared, request, base, initial.current?.rows !== undefined ? rows : undefined);}
    catch (err) {if (current(request, base)) setError(`结果校验失败：${message(err)}。请重新准备音频。`);}
    finally {if (current(request, base)) {inFlight.current = false; setPhase('idle');}}
  }

  async function add() {
    if (inFlight.current || busy || !plan.value || !prepared || !rawResult || !reviewed) return;
    const request = ++generation.current, base = baseline;
    inFlight.current = true; setPhase('applying'); setError('');
    try {
      await callCapability('media.workbench.timeline.transcript.preview', {workspace_root: workspace, timeline, transcription: {source: prepared.source, provider_result: rawResult}});
      if (!current(request, base)) return;
      if (!await onApply(plan.value.cues, base)) throw new Error('字幕未能添加，请检查时间轴状态后重试。');
      forgetDraft(); onClose();
    } catch (err) {if (current(request, base)) setError(message(err));}
    finally {if (current(request, base)) {inFlight.current = false; setPhase('idle');}}
  }
  function edit(index: number, patch: Partial<CorrectionRow>) {
    const next = rows.map((row, i) => i === index ? {...row, ...patch} : row);
    setRows(next);
    if (prepared) persist({version: 1, baseline, prepared, result: rawResult, rows: next, mode});
  }
  function close() {if (phase !== 'applying' && !localSubmitting) {generation.current++; onClose();}}

  return <TimelineToolDialog title="识别字幕" onClose={close}>
    <div className="subtitle-import transcription-dialog" aria-busy={pending}>
      {!prepared ? <>
        <div className="transcription-fields">
          <label className="timeline-task-field"><span>识别内容</span><select className="field" aria-label="识别内容" disabled={pending} value={mode} onChange={event => {reset(); setMode(event.target.value as typeof mode);}}><option value="dialogue">对白</option><option value="lyrics">歌词</option></select></label>
          <label className="timeline-task-field"><span>音频来源</span><select className="field" aria-label="音频来源" disabled={pending} value={scope} onChange={event => {reset(); setScope(event.target.value as typeof scope);}}><option value="clip">音频片段</option><option value="track">整条音轨</option><option value="range">时间轴范围</option></select></label>
          {scope !== 'range' ? <label className="timeline-task-field"><span>音频轨道</span><select className="field" aria-label="识别音频轨道" disabled={pending} value={trackId} onChange={event => {reset(); setTrackId(event.target.value); setClipId(audio.find(track => track.id === event.target.value)?.clips[0]?.id ?? '');}}>{audio.map((track, index) => <option key={track.id} value={track.id}>{track.name || `音轨 ${index + 1}`}{track.muted ? '（已静音）' : ''}</option>)}</select></label> : null}
          {scope === 'clip' ? <label className="timeline-task-field"><span>音频片段</span><select className="field" aria-label="识别音频片段" disabled={pending} value={clipId} onChange={event => {reset(); setClipId(event.target.value);}}>{audio.find(track => track.id === trackId)?.clips.map((clip, index) => <option key={clip.id} value={clip.id}>片段 {index + 1} · {(clip.start_frame / fps).toFixed(2)}–{((clip.start_frame + clip.duration_frames) / fps).toFixed(2)} 秒</option>)}</select></label> : null}
          {scope === 'range' ? <><label className="timeline-task-field"><span>起始帧</span><input className="field" aria-label="识别起始帧" inputMode="numeric" disabled={pending} value={start} onChange={event => {reset(); setStart(event.target.value);}} /></label><label className="timeline-task-field"><span>结束帧</span><input className="field" aria-label="识别结束帧" inputMode="numeric" disabled={pending} value={end} onChange={event => {reset(); setEnd(event.target.value);}} /></label></> : null}
        </div>
        <p>按时间轴裁切、变速与混音准备音频，仅包含可听音轨。独奏覆盖静音，与节目试听一致。每次最多 10 分钟。</p>
        {rangeError ? <p role="status">{rangeError}</p> : <p>已选 {((range!.end - range!.start) / fps).toFixed(2)} 秒 · {range!.start}–{range!.end} 帧</p>}
      </> : <div className="transcription-ready"><AudioLines size={18} /><span>{mode === 'lyrics' ? '歌词' : '对白'} · {prepared.duration_seconds.toFixed(2)} 秒 · {prepared.source.start_frame}–{prepared.source.start_frame + prepared.source.duration_frames} 帧</span><button type="button" className="btn btn-ghost" disabled={pending || busy || Boolean(localJob)} onClick={reset}>重新选择音频</button></div>}
      {localJob ? <section className="transcription-service" aria-label="本机字幕识别作业">
        <strong>本机 Whisper · {localJob.model}</strong>
        <p role="status">{localStage || '本机作业已保留，请查询进度。'}</p>
        <p>音频留在本机。关闭窗口后作业继续，重开可查询结果；停止确认前不会重复提交。</p>
        <button type="button" className="btn" disabled={cancelPending || localSubmitting || phase === 'validating'} onClick={() => void cancelLocalJob()}>{cancelPending ? '正在请求停止…' : '停止本机识别'}</button>
      </section> : null}
      {!preview && !localJob ? <section className="transcription-service" aria-label="字幕识别服务">
        <div className="transcription-service-title"><strong>识别服务</strong><button type="button" className="icon-btn" aria-label="刷新识别服务" title="刷新识别服务" disabled={pending || catalogLoading} onClick={() => void loadProviders()}><RefreshCw size={14} /></button></div>
        {catalogLoading ? <p role="status">正在读取识别服务…</p> : null}
        {catalogError ? <p className="subtitle-import-error" role="alert">{catalogError}</p> : null}
        {!catalogLoading && localMessage ? <p role="status">{localMessage}</p> : null}
        {!catalogLoading && !providers.length ? <p role="status">没有可用的语音识别服务。可准备本机模型，或在 Agent 的 AI 服务设置中配置语音转写服务，再刷新此处；也可返回导入 SRT。</p> : providers.length ? <>
          <label className="timeline-task-field"><span>服务与模型</span><select className="field" aria-label="字幕识别服务" value={providerKey} disabled={pending || Boolean(rawResult)} onChange={event => {setProviderKey(event.target.value); setConsent(false);}}>{providers.map(item => <option key={item.key} value={item.key}>{item.name}</option>)}</select></label>
          <label className="timeline-task-field"><span>语言</span><select className="field" aria-label="字幕识别语言" value={language} disabled={pending || Boolean(rawResult)} onChange={event => {setLanguage(event.target.value); setConsent(false);}}><option value="zh">中文</option><option value="en">英语</option><option value="ja">日语</option><option value="ko">韩语</option><option value="">自动检测</option></select></label>
          <p>{provider?.kind === 'local' ? '使用已安装的本机模型，不上传音频，不产生服务费用。' : provider?.pricingKnown ? '按服务公布价格计费，实际费用以服务账单为准。' : '此服务未提供价格估算，可能产生费用。'}{mode === 'lyrics' ? ' 歌词效果取决于模型对演唱的识别能力，不保证逐字对齐；建议明确选择歌曲语言。' : ''}</p>
          {prepared && !rawResult && provider?.kind !== 'local' ? <label className="transcription-consent"><input type="checkbox" disabled={pending} checked={consent} onChange={event => setConsent(event.target.checked)} /><span>同意向 {provider?.name} 发送这段音频，并承担识别费用</span></label> : null}
        </> : null}
      </section> : null}
      {notice ? <p role="status">{notice}</p> : null}
      {phase === 'preparing' ? <p role="status">正在本机准备音频…</p> : localSubmitting ? <p role="status">正在提交本机识别，请稍候再关闭。</p> : phase === 'recognizing' && !localJob ? <p role="status">正在识别。关闭后不再接收结果；已提交的识别可能仍计费。</p> : phase === 'validating' ? <p role="status">正在校验时间码与音频来源…</p> : null}
      {preview?.state === 'untimed' ? <label className="timeline-task-field"><span>转写文字（无时间码）</span><textarea className="field subtitle-import-source" aria-label="无时间码转写文字" readOnly value={preview.text ?? ''} /></label> : null}
      {preview?.can_apply ? <section className="transcription-corrections" aria-label="识别字幕校正">
        <strong>{rows.length} 条字幕 · 起止帧按序列时间显示</strong>
        <p>伴奏也可能被误识别为文字，请试听并删除无关内容。</p>
        <RecognitionAudition key={prepared!.source.sha256} workspace={workspace} prepared={prepared!} fps={fps} request={audition} />
        {(preview.clipped_count || preview.skipped_count) ? <p>范围边界已截短 {preview.clipped_count ?? 0} 条，跳过 {preview.skipped_count ?? 0} 条，请核对。</p> : null}
        <ol start={page * 20 + 1}>{rows.slice(page * 20, page * 20 + 20).map((row, localIndex) => {const index = page * 20 + localIndex; return <li key={index}>
          <div className="transcription-cue-time"><input className="field" aria-label={`字幕 ${index + 1} 起始帧`} inputMode="numeric" value={row.start} disabled={pending} onChange={event => edit(index, {start: event.target.value})} /><span>→</span><input className="field" aria-label={`字幕 ${index + 1} 结束帧`} inputMode="numeric" value={row.end} disabled={pending} onChange={event => edit(index, {end: event.target.value})} /><button type="button" className="icon-btn" aria-label={`试听识别字幕 ${index + 1}`} title="试听本条字幕原音" disabled={pending} onClick={() => setAudition({row: {...row}, index})}><Play size={13} /></button><button type="button" className="icon-btn" aria-label={`移除识别字幕 ${index + 1}`} disabled={pending} onClick={() => {const next = rows.filter((_, i) => i !== index); setRows(next); setPage(Math.min(page, Math.max(0, Math.ceil(next.length / 20) - 1))); if (prepared) persist({version: 1, baseline, prepared, result: rawResult, rows: next, mode});}}><Trash2 size={14} /></button></div>
          <textarea className="field" aria-label={`识别字幕 ${index + 1} 文字`} value={row.text} disabled={pending} maxLength={10000} onChange={event => edit(index, {text: event.target.value})} />
        </li>;})}</ol>
        {rows.length > 20 ? <div className="timeline-task-actions"><button type="button" className="btn" disabled={pending || page === 0} onClick={() => setPage(page - 1)}>上一页</button><span>{page + 1} / {Math.ceil(rows.length / 20)}</span><button type="button" className="btn" disabled={pending || (page + 1) * 20 >= rows.length} onClick={() => setPage(page + 1)}>下一页</button></div> : null}
        <p>{!rows.length ? '已移除全部识别字幕，时间轴未改变。' : plan.value ? `将新增 ${plan.value.clips.length} 条字幕，跳过 ${plan.value.skipped} 条重复内容。保留已有字幕，可一次撤销。` : plan.error}</p>
        <label className="transcription-consent"><input type="checkbox" aria-label="已核对识别字幕" checked={reviewed} disabled={pending || !plan.value} onChange={event => setReviewKey(event.target.checked ? reviewFingerprint : '')} /><span>已核对字幕内容与时间</span></label>
      </section> : null}
      {error ? <p className="subtitle-import-error" role="alert">{error}</p> : null}
      {storageError ? <p className="subtitle-import-error" role="status">{storageError}</p> : null}
      <div className="timeline-task-actions">
        <button type="button" className="btn" disabled={phase === 'applying' || localSubmitting} onClick={close}>{pending ? '关闭' : '稍后继续'}</button>
        {localJob ? <button type="button" className="btn btn-primary" disabled={pending || busy} onClick={() => void resumeLocalJob()}>查询本机识别</button> : !prepared ? <button type="button" className="btn btn-primary" disabled={pending || busy || Boolean(rangeError)} onClick={() => void prepare()}>准备识别音频</button> : rawResult && !preview ? <button type="button" className="btn btn-primary" disabled={pending || busy} onClick={() => void restoreResult()}>校验识别结果</button> : !preview ? <button type="button" className="btn btn-primary" disabled={pending || busy || !provider || (provider.kind !== 'local' && !consent) || catalogLoading} onClick={() => void recognize()}>{provider?.kind === 'local' ? '开始本机识别' : '发送音频并识别'}</button> : <button type="button" className="btn btn-primary" disabled={pending || busy || !plan.value || !reviewed} onClick={() => void add()}>{phase === 'applying' ? '添加中…' : '添加到时间轴'}</button>}
      </div>
    </div>
  </TimelineToolDialog>;
}
