import type {Timeline} from './types';

export const rippleDeleteScope = '仅收拢所在轨道的后续片段，其他轨道不联动。';
export const rippleFollowScope = '波纹删除主轨时，字幕和音效一起裁切、收拢，配乐留在原位。';
type DeleteCommand = {op: 'lift' | 'ripple_delete'; track_id: string; clip_id: string; ripple_follow?: true};
export type ClipDeletePlan = {commands: DeleteCommand[]; reason: string};

// Plan the whole selection before submitting; never silently skip locked/missing clips.
export function planClipDelete(timeline: Timeline | null, ids: string[], ripple = false, follow = false): ClipDeletePlan {
  const chosen = new Set(ids);
  if (!timeline || !chosen.size) return {commands: [], reason: '先选择要删除的片段。'};
  const clips = timeline.tracks.flatMap(track => track.clips.filter(clip => chosen.has(clip.id)).map(clip => ({track, clip})));
  if (clips.length !== chosen.size) return {commands: [], reason: '所选片段已变化，请重新选择后删除。'};
  const primary = timeline.tracks.find(track => track.kind === 'video' && !track.muted && track.clips.length);
  const follows = ripple && follow && clips.some(({track}) => track === primary);
  if (follows && clips.some(({track}) => track !== primary)) {
    return {commands: [], reason: '请只选择主视频轨片段，再使用字幕和音效跟随。'};
  }
  if (follows) {
    const start = Math.min(...clips.map(({clip}) => clip.start_frame));
    const locked = timeline.tracks.some(track => {
      const role = track.role?.trim().toLowerCase();
      const eligible = (track.kind === 'subtitle' && role !== 'text') || (track.kind === 'audio' && (role === 'sfx' || role === 'sound'));
      return eligible && track.clips.some(clip => (track.locked || clip.locked) && clip.start_frame + clip.duration_frames > start);
    });
    if (locked) return {commands: [], reason: '字幕或音效跟随范围内有锁定。请解锁，或关闭字幕和音效跟随。'};
  }
  const commands: DeleteCommand[] = [];
  for (const {track, clip} of clips) {
    if (track.locked || clip.locked) return {commands: [], reason: '片段或轨道已锁定，请先解锁再删除。'};
    if (ripple) {
      const end = clip.start_frame + clip.duration_frames;
      if (track.clips.some(other => other.id !== clip.id && other.start_frame < end && other.start_frame + other.duration_frames > clip.start_frame)) {
        return {commands: [], reason: '所在轨道有重叠片段，请先处理重叠，或使用删除（留空）。'};
      }
      if (track.clips.some(other => other.locked && other.start_frame >= end)) {
        return {commands: [], reason: '波纹删除会移动已锁定的后续片段，请先解锁，或使用删除（留空）。'};
      }
    }
  }
  // Delete later clips first, preserving original positions while collapsing each track.
  for (const {track, clip} of [...clips].sort((a, b) => b.clip.start_frame - a.clip.start_frame)) {
    commands.push({op: ripple ? 'ripple_delete' : 'lift', track_id: track.id, clip_id: clip.id, ...(follows ? {ripple_follow: true} : {})});
  }
  return {commands, reason: ''};
}
