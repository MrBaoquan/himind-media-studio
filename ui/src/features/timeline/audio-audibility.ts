import type {NarrationWindow} from './audio-gain';
import type {TimelineTrack} from './types';

type AudioTrackState = {kind: string; muted?: boolean; solo?: boolean};

/** Established program/export convention: any audio Solo overrides Mute. */
export function audibleAudioTracks<T extends AudioTrackState>(tracks: T[]): T[] {
  const audio = tracks.filter(track => track.kind === 'audio');
  const solo = audio.some(track => track.solo);
  return audio.filter(track => solo ? Boolean(track.solo) : !track.muted);
}

export function isMusicTrack(track: TimelineTrack): boolean {
  return track.kind === 'audio' && (track.role === 'music' || track.role === 'bgm');
}

export function narrationWindows(audibleTracks: TimelineTrack[], fps: number, excludeClip?: string): NarrationWindow[] {
  return audibleTracks.flatMap(track => {
    if (track.role !== 'voice' && track.role !== 'narration') return [];
    return track.clips.filter(clip => clip.id !== excludeClip).map(clip => ({
      start: clip.start_frame / fps,
      end: (clip.start_frame + clip.duration_frames) / fps,
    }));
  });
}
