import type {Timeline} from './types';

export type ClipSplitPlan =
  | {command: {op: 'blade'; track_id: string; clip_id: string; at_frame: number}; reason: ''}
  | {command: null; reason: string};

// Every split entry uses an explicit timeline frame; never fall back to midpoint.
export function planClipSplit(timeline: Timeline | null, clipId: string, frame: number): ClipSplitPlan {
  const track = timeline?.tracks.find((item) => item.clips.some((clip) => clip.id === clipId));
  const clip = track?.clips.find((item) => item.id === clipId);
  if (!track || !clip) return {command: null, reason: '先选择要分割的片段。'};
  if (track.locked || clip.locked) return {command: null, reason: '片段或轨道已锁定，解锁后再分割。'};
  if (!Number.isInteger(frame) || frame <= clip.start_frame || frame >= clip.start_frame + clip.duration_frames) {
    return {command: null, reason: '将播放头移到片段内部再分割，片头和片尾不能分割。'};
  }
  return {command: {op: 'blade', track_id: track.id, clip_id: clip.id, at_frame: frame}, reason: ''};
}
