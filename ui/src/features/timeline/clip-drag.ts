import type {TimelineClip} from './types';

export type ClipDrag = {
  clipId: string; trackId: string; mode: 'move' | 'trim-left' | 'trim-right';
  originalStart: number; originalDuration: number; delta: number; ripple: boolean;
  moveIds?: ReadonlySet<string>;
};

/** Transient geometry only. The application Timeline remains the sole saved document. */
export function previewClipBounds(clip: TimelineClip, drag: ClipDrag | null) {
  let start = clip.start_frame, duration = clip.duration_frames;
  if (!drag) return {start, duration};
  if (drag.mode === 'move') {
    if (drag.moveIds ? drag.moveIds.has(clip.id) : clip.id === drag.clipId && clip.track_id === drag.trackId) start = Math.max(0, start + drag.delta);
    return {start, duration};
  }
  if (clip.track_id !== drag.trackId) return {start, duration};
  if (clip.id === drag.clipId) {
    if (drag.mode === 'trim-left' && !drag.ripple) start = drag.originalStart + drag.delta;
    duration = Math.max(1, drag.originalDuration + (drag.mode === 'trim-left' ? -drag.delta : drag.delta));
  } else if (drag.ripple && start >= drag.originalStart + drag.originalDuration) {
    start += drag.mode === 'trim-left' ? -drag.delta : drag.delta;
  }
  return {start, duration};
}
