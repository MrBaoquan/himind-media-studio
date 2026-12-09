import catalog from '../../../../plugins/com.himind.media-workbench/media-workbench/catalog/timeline-transitions.json';
import type {Timeline, TimelineClip, TimelineTransition} from './types';

export const transitionGroups: {group: string; effects: {label: string; options: {id: string; label?: string}[]}[]}[] = catalog;
const effects = transitionGroups.flatMap(group => group.effects);

export function transitionEffect(id: string) {
  return effects.find(effect => effect.options.some(option => option.id === id)) ?? effects[0];
}

export function transitionCutPairs(timeline: Timeline) {
  const track = timeline.tracks.find(item => item.kind === 'video' && !item.muted && item.clips.length);
  if (!track) return [];
  const clips = [...track.clips].sort((a, b) => a.start_frame - b.start_frame);
  return clips.slice(1).flatMap((right, i) => {
    const left = clips[i];
    return left.start_frame + left.duration_frames === right.start_frame ? [{left, right, track}] : [];
  });
}

export function transitionWindow(frames: number, alignment: TimelineTransition['alignment']) {
  const before = alignment === 'end' ? frames : alignment === 'center' ? Math.floor(frames / 2) : 0;
  return {before, after: frames - before};
}

export function transitionFrameLimit(timeline: Timeline, left: TimelineClip, right: TimelineClip, alignment: TimelineTransition['alignment']) {
  if ((left.speed ?? 1) !== 1 || (right.speed ?? 1) !== 1) return 0;
  const leftMedia = timeline.media?.find(item => item.id === left.media_id);
  const rightMedia = timeline.media?.find(item => item.id === right.media_id);
  const fps = timeline.timebase.num / timeline.timebase.den;
  const leftLength = leftMedia?.video_duration_seconds ? Math.floor(leftMedia.video_duration_seconds * fps + 1e-7) : leftMedia?.duration_frames ?? 0;
  const leftTail = leftMedia?.kind === 'image' ? right.duration_frames : Math.max(0, Math.max(leftLength, left.source_out_frame ?? 0) - (left.source_in_frame ?? 0) - left.duration_frames);
  const rightHead = rightMedia?.kind === 'image' ? left.duration_frames : right.source_in_frame ?? 0;
  const pairs = transitionCutPairs(timeline);
  const previousPair = pairs.find(pair => pair.right.id === left.id && pair.left.id === left.transition_in?.from_clip_id);
  const nextPair = pairs.find(pair => pair.left.id === right.id && pair.right.transition_in?.from_clip_id === right.id);
  const previous = previousPair ? transitionWindow(left.transition_in?.duration_frames ?? 0, left.transition_in?.alignment).after : 0;
  const next = nextPair ? transitionWindow(nextPair.right.transition_in?.duration_frames ?? 0, nextPair.right.transition_in?.alignment).before : 0;
  const before = Math.min(Math.max(0, left.duration_frames - previous), rightHead);
  const after = Math.min(Math.max(0, right.duration_frames - next), leftTail);
  if (alignment === 'end') return before;
  if (alignment === 'start') return after;
  return Math.min(2 * before + 1, 2 * after);
}
