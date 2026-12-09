import type {Timeline} from './types';

/** Track and clip gains add in dB, including positive headroom, as in the renderer. */
export function previewAudioGain(trackDb = 0, clipDb = 0) {
  const finite = (value: number) => Number.isFinite(value) ? value : 0;
  return Math.pow(10, (finite(trackDb) + finite(clipDb)) / 20);
}

type FadedClip = {start_frame: number; duration_frames: number; transition_in?: {type: string; duration_frames?: number}; transition_out?: {type: string; duration_frames?: number}};

/** Linear fades are evaluated in timeline frames after retiming, as in audio export. */
export function audioFadeEnvelope(clip: FadedClip, frame: number) {
  const local = Math.max(0, Math.min(clip.duration_frames, frame - clip.start_frame));
  const length = (fade?: FadedClip['transition_in']) => fade?.type === 'fade' ? Math.max(0, Math.min(clip.duration_frames, fade.duration_frames ?? 0)) : 0;
  const fadeIn = length(clip.transition_in), fadeOut = length(clip.transition_out);
  return (fadeIn ? Math.min(1, local / fadeIn) : 1) * (fadeOut ? Math.min(1, (clip.duration_frames - local) / fadeOut) : 1);
}

export type NarrationWindow = {start: number; end: number};

/** Mirrors the renderer's linear-amplitude music bus envelope. */
export function musicDuckGain(windows: readonly NarrationWindow[], seconds: number, duck?: Timeline['music_ducking']): number {
  if (!duck?.depth_db) return 1;
  const {attack_seconds: attack, release_seconds: release} = duck;
  let amount = 0;
  for (const {start, end} of windows) {
    const fadeIn = attack > 0 ? (seconds - start + attack) / attack : Number(seconds >= start);
    const fadeOut = release > 0 ? (end + release - seconds) / release : Number(seconds < end);
    amount = Math.max(amount, Math.min(1, fadeIn, fadeOut));
  }
  return 1 - (1 - previewAudioGain(-duck.depth_db)) * amount;
}

const previewGains = new WeakMap<HTMLMediaElement, {node: GainNode; context: BaseAudioContext}>();

export function registerPreviewGain(media: HTMLMediaElement, node: GainNode, context: BaseAudioContext) {
  const entry = {node, context};
  previewGains.set(media, entry);
  return () => {if (previewGains.get(media) === entry) previewGains.delete(media);};
}

/** Explicit support diagnostics read the real AudioParam, never the media source URL. */
export function previewGainState(media: HTMLMediaElement) {
  const entry = previewGains.get(media);
  return entry ? {gain: entry.node.gain.value, context: entry.context.state, mediaVolume: media.volume} : null;
}

export function updatePreviewGain(node: GainNode, context: BaseAudioContext, value: number) {
  if (context.state === 'running') {
    node.gain.cancelScheduledValues(context.currentTime);
    node.gain.setTargetAtTime(value, context.currentTime, 0.01);
  } else node.gain.value = value;
}
