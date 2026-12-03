type AudioTrackState = {kind: string; muted?: boolean; solo?: boolean};

/** Established program/export convention: any audio Solo overrides Mute. */
export function audibleAudioTracks<T extends AudioTrackState>(tracks: T[]): T[] {
  const audio = tracks.filter(track => track.kind === 'audio');
  const solo = audio.some(track => track.solo);
  return audio.filter(track => solo ? Boolean(track.solo) : !track.muted);
}
