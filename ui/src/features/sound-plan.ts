import type {Artifact, PlanShot} from '../types';
import type {Timeline, TimelineClip, TimelineMediaRef, TimelineTrack} from './timeline/types';
import {musicDuckGain, type NarrationWindow} from './timeline/audio-gain.ts';

export type SoundCue = {id: string; label: string; start: number; end: number};
export type MarkerInput = {label: string; start: string; end: string};
export function markerProblem(marker: MarkerInput, duration: number): {field: keyof MarkerInput; message: string} | null {
  if (!marker.label.trim()) return {field: 'label', message: '请填写标记名称。'};
  const start = Number(marker.start), end = Number(marker.end);
  if (!marker.start.trim() || !Number.isFinite(start) || start < 0) return {field: 'start', message: '请填写不小于 0 的起点秒数。'};
  if (duration > 0 && start >= duration) return {field: 'start', message: '起点须早于项目结束时间。'};
  if (!marker.end.trim() || !Number.isFinite(end) || end <= start) return {field: 'end', message: '终点须晚于起点。'};
  if (duration > 0 && end > duration) return {field: 'end', message: `终点不能超过项目时长 ${Number(duration.toFixed(2))} 秒。`};
  return null;
}
export type VoiceTake = {id: string; uri: string; sha256: string; seconds: number; signature: string};
export type SoundDraft = {
  text?: string; offset?: number; speed?: number; voice?: string; musicOnly?: boolean;
  gain?: number; fadeIn?: number; fadeOut?: number; take?: VoiceTake; previous?: VoiceTake;
};
export type SoundPlan = {
  provider?: string; model?: string; voice?: string; picture?: string; embeddedMusic?: boolean;
  drafts?: Record<string, SoundDraft>; markers?: SoundCue[];
  duck?: Timeline['music_ducking'];
};

export const DEFAULT_DUCK = {depth_db: 9, attack_seconds: 0.10, release_seconds: 0.35};
const anchorId = (cue: SoundCue) => 'sound-cue:' + cue.id;

export function timedStoryboardRow(line: string): (SoundCue & {time: string; description: string}) | undefined {
  const row = line.trim();
  if (!row.startsWith('|')) return undefined;
  const [time, label, ...details] = row.replace(/^\||\|$/g, '').split('|').map(value => value.trim());
  const interval = time?.match(/^(\d+(?:\.\d+)?)\s*(?:秒|s)?\s*[-–—~至]\s*(\d+(?:\.\d+)?)\s*(?:秒|s)?$/i);
  if (!interval || !label) return undefined;
  const start = Number(interval[1]);
  const end = Number(interval[2]);
  if (!Number.isFinite(end) || start >= end) return undefined;
  return {id: 'code-' + start + '-' + end, label, start, end, time, description: details.join(' ')};
}

export function soundCues(markdown: string | undefined, shots: PlanShot[]): SoundCue[] {
  const scenes: SoundCue[] = [];
  for (const line of (markdown || '').split(/\r?\n/)) {
    const row = timedStoryboardRow(line);
    if (row) {
      const {id, label, start, end} = row;
      scenes.push({id, label, start, end});
    }
  }
  if (scenes.length) return scenes;
  let cursor = 0;
  const occurrences = new Map<string, number>();
  return shots.flatMap(shot => {
    const duration = Number(shot.duration_seconds);
    if (!(duration > 0) || !Number.isFinite(duration)) return [];
    const key = shot.id || shot.beat_id || [shot.shot, shot.title].filter(Boolean).join(':');
    const occurrence = occurrences.get(key) ?? 0;
    occurrences.set(key, occurrence + 1);
    const start = cursor;
    cursor += duration;
    return [{id: 'shot-' + key + '-' + occurrence, label: shot.title || shot.shot, start, end: cursor}];
  });
}

export function isSoundPicture(artifact: Artifact): boolean {
  return (artifact.kind === 'video' || artifact.kind.startsWith('video/')) && artifact.ready !== false && Boolean(artifact.path);
}

export function defaultSoundPicture(artifacts: Artifact[]): Artifact | undefined {
  return artifacts.find(artifact => isSoundPicture(artifact) && artifact.role === 'delivery') ?? artifacts.find(isSoundPicture);
}

export function timelineFromSoundPicture(media: TimelineMediaRef, embeddedMusic: boolean): Timeline {
  const [num, den = 1] = (media.fps || '30/1').split('/').map(Number);
  const seconds = media.video_duration_seconds ?? 0;
  if (!media.width || !media.height || !Number.isInteger(num) || !Number.isInteger(den) || num <= 0 || den <= 0 || !(seconds > 0)) {
    throw new Error('无法读取底片的画幅、帧率或时长。');
  }
  const frames = Math.round(seconds * num / den);
  const track = (id: string, kind: string, duration: number, role?: string): TimelineTrack => ({
    id, kind, role, index: kind === 'video' ? 0 : 1, name: kind === 'video' ? '底片' : embeddedMusic ? '底片配乐' : '底片原声',
    clips: [{id: id + '-picture', track_id: id, media_id: media.id, start_frame: 0, duration_frames: duration, source_in_frame: 0, source_out_frame: duration, speed: 1, linked_group: 'sound-picture'}],
  });
  const audioFrames = Math.min(frames, Math.floor((media.audio_duration_seconds ?? 0) * num / den));
  return {
    schema: 'himind.timeline.v1', revision: 0, timebase: {num, den}, duration_frames: frames,
    canvas: {width: media.width, height: media.height}, media: [media],
    tracks: [track('V1','video',frames), ...(audioFrames > 0 ? [track('A1','audio',audioFrames,embeddedMusic ? 'music' : 'ambience')] : [])],
  };
}

export function findSoundClip(timeline: Timeline | null, cue: SoundCue) {
  const matches = timeline?.tracks.flatMap(track => track.clips.filter(clip => clip.source_anchor_id === anchorId(cue)).map(clip => ({track, clip}))) ?? [];
  if (matches.length > 1) throw new Error('该旁白在剪辑中已被拆分或复制。请在剪辑页调整这些片段。');
  return matches.at(0);
}

export function voiceSignature(plan: SoundPlan, draft: SoundDraft, provider?: string, model?: string): string {
  return JSON.stringify([provider ?? plan.provider, model ?? plan.model, (draft.voice || plan.voice || '').trim(), (draft.text || '').trim(), draft.speed ?? 1]);
}

export function musicDuckDepth(windows: readonly NarrationWindow[], current: number, duck = DEFAULT_DUCK): number {
  const gain = musicDuckGain(windows, current, duck);
  return gain < 1 ? -20 * Math.log10(gain) : 0;
}

export function soundPlacement(cue: SoundCue, draft: SoundDraft, timeline: Timeline, take: VoiceTake, keep?: TimelineClip) {
  const fps = timeline.timebase.num / timeline.timebase.den;
  const planned = Math.round((cue.start + (draft.offset ?? 0)) * fps);
  const start = keep?.start_frame ?? planned;
  const end = Math.min(timeline.duration_frames, Math.round(cue.end * fps));
  const duration = Math.floor(take.seconds * fps + 1e-6);
  if (!Number.isFinite(fps) || fps <= 0 || !Number.isSafeInteger(start) || start < Math.round(cue.start * fps) || start >= end || !Number.isSafeInteger(duration) || duration < 1) {
    throw new Error('旁白入点或时长无效，请检查分镜区间。');
  }
  if (start + duration > end) throw new Error('旁白超过分镜 ' + ((start + duration - end) / fps).toFixed(2) + ' 秒。');
  return {start,duration,planned};
}

export function availableNarrationTrack(track: TimelineTrack, start: number, duration: number, excludeClip?: string): boolean {
  return track.kind === 'audio' && (track.role === 'narration' || track.role === 'voice') &&
    !track.locked && !track.muted && track.clips.every(clip => clip.id === excludeClip ||
      clip.start_frame + clip.duration_frames <= start || clip.start_frame >= start + duration);
}

export function timelineWithSoundCue(timeline: Timeline, cue: SoundCue, draft: SoundDraft, take: VoiceTake | undefined, duck: SoundPlan['duck'], keepPosition = false): Timeline {
  const current = findSoundClip(timeline, cue);
  if (current && (current.track.locked || current.clip.locked || current.clip.linked_group)) throw new Error('该旁白已锁定或与其他片段链接，请在剪辑页解除后重试。');
  const tracks = timeline.tracks.map(track => ({...track, clips: track.clips.filter(clip => clip.id !== current?.clip.id)}));
  const next = {...timeline, tracks, music_ducking: duck ?? DEFAULT_DUCK};
  if (draft.musicOnly) return next;
  if (!take) throw new Error('请先为这个镜头生成旁白。');
  const {start,duration} = soundPlacement(cue,draft,timeline,take,keepPosition ? current?.clip : undefined);
  const available = (track: TimelineTrack) => availableNarrationTrack(track, start, duration);
  let track = current ? tracks.find(item => item.id === current.track.id) : tracks.find(available);
  if (track && !available(track)) throw new Error('旁白与同轨片段重叠，或音轨已静音。请检查剪辑位置。');
  if (!track) {
    let index = 1;
    while (tracks.some(item => item.id === 'A' + index)) index++;
    track = {id: 'A' + index, index: Math.max(0, ...tracks.map(item => item.index)) + 1, kind: 'audio', role: 'narration', name: '旁白', clips: []};
    tracks.push(track);
  }
  const fps = timeline.timebase.num / timeline.timebase.den;
  const transition = (seconds: number | undefined, value: TimelineClip['transition_in']) => {
    const frames = Math.min(duration, seconds === undefined ? value?.duration_frames ?? 0 : Math.round(seconds * fps));
    return frames > 0 ? {type: seconds === undefined ? value?.type || 'fade' : 'fade', duration_frames: frames} : undefined;
  };
  track.clips.push({
    id: current?.clip.id ?? take.id + '-clip', track_id: track.id, media_id: take.id,
    start_frame: start, duration_frames: duration, source_in_frame: 0, source_out_frame: duration, speed: 1,
    source_anchor_id: anchorId(cue), volume_db: draft.gain ?? current?.clip.volume_db,
    transition_in: transition(draft.fadeIn,current?.clip.transition_in), transition_out: transition(draft.fadeOut,current?.clip.transition_out),
  });
  track.clips.sort((left,right) => left.start_frame - right.start_frame);
  return {...next, media: [...(timeline.media ?? []).filter(media => media.id !== take.id), {id: take.id, kind: 'audio', uri: take.uri, sha256: take.sha256, audio_duration_seconds: take.seconds}]};
}
