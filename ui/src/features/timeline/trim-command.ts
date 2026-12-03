import type {Timeline} from './types';

export type TrimEdge = 'left' | 'right';
type TrimCommand = {op: 'trim_edge'; track_id: string; clip_id: string; edge: TrimEdge; delta_frames: number; ripple: boolean};
export type ClipTrimPlan = {command: TrimCommand | null; reason: string};

function planEdge(timeline: Timeline | null, clipId: string, edge: TrimEdge, delta: number, ripple: boolean): ClipTrimPlan {
  const track = timeline?.tracks.find(t => t.clips.some(c => c.id === clipId));
  const clip = track?.clips.find(c => c.id === clipId);
  if (!track || !clip) return {command: null, reason: '先选择要修剪的片段。'};
  if (track.locked || clip.locked) return {command: null, reason: '片段或轨道已锁定，请先解锁再修剪。'};
  if (!Number.isInteger(delta) || delta === 0) return {command: null, reason: '播放头已在该边界，无需修剪。'};
  const start = clip.start_frame + (edge === 'left' && !ripple ? delta : 0);
  const duration = clip.duration_frames + (edge === 'left' ? -delta : delta);
  if (start < 0 || duration < 1) return {command: null, reason: '修剪后须保留至少一帧，且不能超出时间轴起点。'};
  const end = clip.start_frame + clip.duration_frames;
  for (const other of track.clips) {
    if (other.id === clip.id) continue;
    let otherStart = other.start_frame;
    if (ripple) {
      if (otherStart < end && otherStart + other.duration_frames > clip.start_frame) return {command: null, reason: '所在轨道有重叠片段，请先处理重叠再波纹修剪。'};
      if (otherStart >= end) {
        if (other.locked) return {command: null, reason: '波纹修剪会移动已锁定的后续片段，请先解锁。'};
        otherStart += duration - clip.duration_frames;
      }
    }
    if (start < otherStart + other.duration_frames && otherStart < start + duration) return {command: null, reason: '修剪会与同轨片段重叠，请使用波纹修剪或调整边界。'};
  }
  return {command: {op: 'trim_edge', track_id: track.id, clip_id: clip.id, edge, delta_frames: delta, ripple}, reason: ''};
}

export function planClipTrim(timeline: Timeline | null, clipId: string, frame: number, edge: TrimEdge, ripple = false): ClipTrimPlan {
  const clip = timeline?.tracks.flatMap(t => t.clips).find(c => c.id === clipId);
  if (!clip) return {command: null, reason: '先选择要修剪的片段。'};
  const end = clip.start_frame + clip.duration_frames;
  if (!Number.isInteger(frame) || frame < clip.start_frame || frame > end) return {command: null, reason: '将播放头移到所选片段内部再修剪。'};
  return planEdge(timeline, clipId, edge, frame - (edge === 'left' ? clip.start_frame : end), ripple);
}

export function planClipDurationStep(timeline: Timeline | null, clipId: string, seconds: number): ClipTrimPlan {
  const num = timeline?.timebase.num ?? 0, den = timeline?.timebase.den ?? 0;
  if (!Number.isFinite(num) || !Number.isFinite(den) || num <= 0 || den <= 0 || !Number.isFinite(seconds) || seconds === 0) return {command: null, reason: '时间基准无效，无法换算修剪时长。'};
  const frames = Math.max(1, Math.round(Math.abs(seconds) * num / den)) * Math.sign(seconds);
  return planEdge(timeline, clipId, 'right', frames, true);
}

export function trimShortcut(event: Pick<KeyboardEvent, 'code' | 'key' | 'shiftKey' | 'ctrlKey' | 'metaKey' | 'altKey'>): {edge: TrimEdge; ripple: boolean} | null {
  if (event.ctrlKey || event.metaKey || event.altKey) return null;
  const edge = event.code === 'BracketLeft' || event.key === '[' || event.key === '{' ? 'left' : event.code === 'BracketRight' || event.key === ']' || event.key === '}' ? 'right' : null;
  return edge ? {edge, ripple: event.shiftKey} : null;
}
