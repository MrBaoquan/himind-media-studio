import type {TimelineClip} from './types';

export type ClipDrag = {
  clipId: string; trackId: string; mode: 'move' | 'trim-left' | 'trim-right';
  originalStart: number; originalDuration: number; delta: number; ripple: boolean;
};

/** Transient geometry only. The application Timeline remains the sole saved document. */
export function previewClipBounds(clip: TimelineClip, drag: ClipDrag | null) {
  let start = clip.start_frame, duration = clip.duration_frames;
  if (!drag || clip.track_id !== drag.trackId) return {start, duration};
  if (clip.id === drag.clipId) {
    if (drag.mode === 'move') start = Math.max(0, drag.originalStart + drag.delta);
    else {
      if (drag.mode === 'trim-left' && !drag.ripple) start = drag.originalStart + drag.delta;
      duration = Math.max(1, drag.originalDuration + (drag.mode === 'trim-left' ? -drag.delta : drag.delta));
    }
  } else if (drag.ripple && drag.mode !== 'move' && start >= drag.originalStart + drag.originalDuration) {
    start += drag.mode === 'trim-left' ? -drag.delta : drag.delta;
  }
  return {start, duration};
}
