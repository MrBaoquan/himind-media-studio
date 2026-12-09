type Timebase = {num: number; den: number};
type SourceClip = {start_frame: number; source_in_frame?: number; speed?: number};

export function timelineFps(timebase?: Timebase) {
  const num = timebase?.num, den = timebase?.den;
  return num && den && Number.isFinite(num) && Number.isFinite(den) && num > 0 && den > 0 ? num / den : 30;
}

export function clipPlaybackRate(speed?: number) {
  return speed && Number.isFinite(speed) && speed > 0 ? Math.max(0.25, Math.min(4, speed)) : 1;
}

export function clipSourceTime(clip: SourceClip, frame: number, fps: number, active = true) {
  return Math.max(0, (clip.source_in_frame ?? 0) + (active ? Math.max(0, frame - clip.start_frame) * clipPlaybackRate(clip.speed) : 0)) / fps;
}

/** Paused edits need an exact seek; only a running transport may retain small clock drift. */
export function syncPreviewMedia(media: Pick<HTMLMediaElement, 'currentTime' | 'playbackRate' | 'preservesPitch'>, target: number, rate: number, tolerance: number, playing = true) {
  media.playbackRate = rate;
  media.preservesPitch = true;
  if (Number.isFinite(target) && Math.abs(media.currentTime - target) > (playing ? tolerance : 1e-6)) media.currentTime = Math.max(0, target);
}

/** Non-drop-frame labels use an integer nominal frame count; seconds use num / den. */
function nominalFramesPerSecond(fps: number) {
  return Math.max(1, Math.round(Number.isFinite(fps) && fps > 0 ? fps : 30));
}

export function timelineTimecode(frame: number, fps: number) {
  const nominal = nominalFramesPerSecond(fps);
  const total = Math.max(0, Math.round(Number.isFinite(frame) ? frame : 0));
  const seconds = Math.floor(total / nominal), ff = total % nominal;
  return `${String(Math.floor(seconds / 3600)).padStart(2, '0')}:${String(Math.floor(seconds / 60) % 60).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}:${String(ff).padStart(2, '0')}`;
}

export function timelineFrameFromTimecode(input: string, fps: number) {
  const parts = input.trim().split(/[:：]/);
  if (parts.length < 2 || parts.length > 4 || parts.some(part => !/^\d+$/.test(part))) return null;
  const [hours, minutes, seconds, frames = 0] = (parts.length === 2 ? ['0', ...parts] : parts).map(Number);
  const nominal = nominalFramesPerSecond(fps);
  const total = ((hours * 60 + minutes) * 60 + seconds) * nominal + frames;
  return minutes < 60 && seconds < 60 && frames < nominal && Number.isSafeInteger(total) ? total : null;
}
