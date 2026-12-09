import type {Timeline} from './types';
import {planSubtitleImport, type SubtitleCue} from './subtitle-import.ts';
import {audibleAudioTracks} from './audio-audibility.ts';
import {readLocalJobReference, type LocalRecognitionReference} from './local-transcription.ts';

export type RecognitionScope = {scope: 'clip' | 'track' | 'range'; track_id?: string; clip_id?: string; start_frame?: number; end_frame?: number};
export type RecognitionSource = {schema: string; timeline_sha256: string; timeline_revision: number; start_frame: number; duration_frames: number; sample_rate: number; path: string; sha256: string};
export type PreparedRecognition = {state: string; source: RecognitionSource; file: string; duration_seconds: number};
export type RecognitionPreview = {state: 'preview' | 'empty' | 'untimed'; cues: SubtitleCue[]; text?: string; can_apply: boolean; clipped_count?: number; skipped_count?: number};
export type RecognitionProvider = {key: string; kind?: 'local'; service: string; model: string; name: string; pricingKnown: boolean};
export type ProviderCatalog = {providers?: Array<{id: string; display_name?: string; has_api_key?: boolean; health?: {state?: string}; media_capabilities?: Array<{capability: string; model?: string; models?: string[]; adapter?: string; execution_mode?: string; eligible?: boolean; health?: {state?: string}; pricing?: {status?: string}}>} >};
export type CorrectionRow = {start: string; end: string; text: string};
export type RecognitionDraft = {version: 1; baseline: string; prepared: PreparedRecognition; result?: Record<string, unknown>; rows?: CorrectionRow[]; mode: 'dialogue' | 'lyrics'; interrupted?: boolean; localJob?: LocalRecognitionReference};

/** A UI invalidation key only. The application capability verifies SHA-256 independently. */
export function transcriptionBaseline(timeline: Timeline): string {
  return JSON.stringify(timeline);
}

export function recognitionProviders(catalog: ProviderCatalog): RecognitionProvider[] {
  const choices: RecognitionProvider[] = [];
  for (const provider of catalog.providers ?? []) {
    if (provider.health?.state !== 'ready') continue;
    for (const binding of provider.media_capabilities ?? []) {
      if (binding.capability !== 'audio.transcribe' || binding.execution_mode !== 'sync' || binding.health?.state !== 'ready' || !['openai-audio', 'fish-audio-asr'].includes(binding.adapter ?? '')) continue;
      for (const model of new Set([binding.model, ...(binding.models ?? [])].filter((value): value is string => Boolean(value)))) {
        const service = `custom:${provider.id}`;
        choices.push({key: JSON.stringify([service, model]), service, model, name: `${provider.display_name || provider.id} · ${model}`, pricingKnown: ['published', 'provider_catalog'].includes(binding.pricing?.status ?? '')});
      }
    }
  }
  return choices.filter((choice, index) => choices.findIndex(other => other.key === choice.key) === index);
}

export function validateRecognitionScope(timeline: Timeline, selection: RecognitionScope): {start: number; end: number} {
  const fps = timeline.timebase.num / timeline.timebase.den;
  if (!Number.isFinite(fps) || fps <= 0) throw new Error('时间轴时基无效，请重新打开项目。');
  const audible = audibleAudioTracks(timeline.tracks);
  let start = selection.start_frame ?? 0, end = selection.end_frame ?? timeline.duration_frames;
  let tracks = audible;
  if (selection.scope !== 'range') {
    tracks = audible.filter(track => track.id === selection.track_id);
    if (!tracks.length) throw new Error('所选轨道不可听，请检查静音与独奏。');
    if (selection.scope === 'clip') {
      const clip = tracks[0].clips.find(clip => clip.id === selection.clip_id);
      if (!clip) throw new Error('请选择一个音频片段。');
      start = clip.start_frame; end = Math.min(timeline.duration_frames, start + clip.duration_frames);
    } else {start = 0; end = timeline.duration_frames;}
  }
  if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < 0 || end <= start || end > timeline.duration_frames) throw new Error('识别范围必须位于序列内，且至少一帧。');
  if ((end - start) / fps > 600) throw new Error('每次最多识别 10 分钟，请缩小范围。');
  if (!tracks.some(track => track.clips.some(clip => clip.start_frame < end && clip.start_frame + clip.duration_frames > start))) throw new Error('所选范围没有可听音频。');
  return {start, end};
}

export function correctionRows(timeline: Timeline, cues: SubtitleCue[]): CorrectionRow[] {
  const fps = timeline.timebase.num / timeline.timebase.den;
  return cues.map(cue => ({start: String(Math.round(cue.start * fps)), end: String(Math.round(cue.end * fps)), text: cue.text}));
}

export function recognitionAuditionRange(source: RecognitionSource, row: CorrectionRow, fps: number) {
  const start = /^\d+$/.test(row.start) ? Number(row.start) : NaN;
  const end = /^\d+$/.test(row.end) ? Number(row.end) : NaN;
  if (!Number.isFinite(fps) || fps <= 0 || !Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < source.start_frame || end > source.start_frame + source.duration_frames || end <= start) {
    throw new Error('请先输入识别范围内的有效起止帧，再试听本条字幕。');
  }
  return {start: (start - source.start_frame) / fps, end: (end - source.start_frame) / fps};
}

export function correctedCues(timeline: Timeline, source: RecognitionSource, rows: CorrectionRow[]): SubtitleCue[] {
  const fps = timeline.timebase.num / timeline.timebase.den;
  if (!rows.length || rows.length > 2000) throw new Error('字幕数量须为 1–2000 条。');
  return rows.map((row, index) => {
    const start = /^\d+$/.test(row.start) ? Number(row.start) : NaN;
    const end = /^\d+$/.test(row.end) ? Number(row.end) : NaN;
    if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < source.start_frame || end > source.start_frame + source.duration_frames || end <= start) throw new Error(`第 ${index + 1} 条时间无效，请输入识别范围内的起止帧。`);
    if (!row.text.trim() || row.text.length > 10000) throw new Error(`第 ${index + 1} 条文字须为 1–10000 字。`);
    return {start: start / fps, end: end / fps, text: row.text.trim()};
  });
}

export function planRecognitionImport(timeline: Timeline, cues: SubtitleCue[], token: string) {
  // Validate the entire correction before filtering: no invalid partial import.
  planSubtitleImport(timeline, cues, 'validation');
  const fps = timeline.timebase.num / timeline.timebase.den;
  const key = (start: number, end: number, text: string) => JSON.stringify([start, end, text.trim()]);
  const existing = new Set(timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text').flatMap(track => track.clips.map(clip => key(clip.start_frame, clip.start_frame + clip.duration_frames, clip.text ?? ''))));
  const unique = cues.filter(cue => {
    const id = key(Math.round(cue.start * fps), Math.round(cue.end * fps), cue.text);
    if (existing.has(id)) return false;
    existing.add(id); return true;
  });
  if (!unique.length) throw new Error('这些字幕已在时间轴中，无需重复添加。');
  return {...planSubtitleImport(timeline, unique, token), skipped: cues.length - unique.length};
}

export function readRecognitionDraft(raw: string | null, baseline: string): RecognitionDraft | null {
  if (!raw || raw.length > 4 * 1024 * 1024) return null;
  try {
    const draft = JSON.parse(raw) as RecognitionDraft;
    if (draft.version !== 1 || draft.baseline !== baseline || !draft.prepared?.source?.sha256 || !draft.prepared.file || !['dialogue', 'lyrics'].includes(draft.mode)) return null;
    if (draft.result && JSON.stringify(draft.result).length > 2 * 1024 * 1024) return null;
    if (draft.localJob && !readLocalJobReference(draft.localJob)) return null;
    if (draft.rows && (!Array.isArray(draft.rows) || draft.rows.length > 2000 || !draft.rows.every(row => typeof row.start === 'string' && typeof row.end === 'string' && typeof row.text === 'string'))) return null;
    return draft;
  } catch {return null;}
}
