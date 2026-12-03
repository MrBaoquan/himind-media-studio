import {colorAtFrame, colorKeyframes, type ColorValues} from './color-keyframes.ts';
import type {Timeline, TimelineClip, TimelineColor} from './types';

export type StaticColorGrade = ColorValues & {lut: string};
export function snapshotColorGrade(clip: TimelineClip, playhead: number): StaticColorGrade {
  const frame = Math.max(0, Math.min(clip.duration_frames - 1, Math.round(playhead - clip.start_frame)));
  return {...colorAtFrame(clip.color ?? {}, frame), lut: clip.color?.lut ?? ''};
}
function sameStaticGrade(color: TimelineColor | undefined, grade: StaticColorGrade) {
  if (colorKeyframes(color ?? {}).length) return false;
  const values = colorAtFrame(color ?? {}, 0);
  return (Object.keys(values) as (keyof ColorValues)[]).every(key => values[key] === grade[key]) && (color?.lut ?? '') === grade.lut;
}
/** Plan every selected target first; locked, missing or non-picture selections abort the whole paste. */
export function planColorGradePaste(timeline: Timeline, ids: string[], grade: StaticColorGrade | null) {
  type Command = {op: 'update_clip'; track_id: string; clip_id: string; clip: TimelineClip};
  const commands: Command[] = [], chosen = new Set(ids);
  const blocked = (reason: string) => ({commands: [] as Command[], reason});
  if (!grade) return blocked('先复制一个画面片段的当前调色。');
  if (!chosen.size) return blocked('先选择要粘贴调色的画面片段。');
  const targets = timeline.tracks.flatMap(track => track.clips.filter(clip => chosen.has(clip.id)).map(clip => ({track, clip})));
  if (targets.length !== chosen.size) return blocked('所选片段已变化，请重新选择。');
  for (const {track, clip} of targets) {
    if (track.kind !== 'video') return blocked('仅可粘贴到画面片段，请取消选择音频或字幕。');
    if (track.locked || clip.locked) return blocked('所选片段或轨道已锁定，请先解锁再粘贴。');
  }
  for (const {track, clip} of targets) {
    if (!sameStaticGrade(clip.color, grade)) commands.push({op: 'update_clip', track_id: track.id, clip_id: clip.id, clip: {...clip, color: {...grade}}});
  }
  return commands.length ? {commands, reason: ''} : blocked('所选片段已使用相同的静态调色。');
}
