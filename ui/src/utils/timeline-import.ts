import type {Timeline, TimelineMediaRef} from '../features/timeline/types';

/** Commands target the application's one timeline; embedded sound stays linked to picture. */
export function mediaImportPlan(timeline: Pick<Timeline, 'timebase' | 'tracks'>, artifact: {artifact_id: string; kind?: string}, media?: TimelineMediaRef, atFrame = 0, preferredTrack?: string, token = String(Date.now())) {
  const kind = artifact.kind?.startsWith('audio/') ? 'audio' : 'video';
  const still = artifact.kind?.startsWith('image/') || media?.kind === 'image';
  const fps = timeline.timebase.num / timeline.timebase.den;
  const seconds = still ? undefined : kind === 'audio' ? media?.audio_duration_seconds : media?.video_duration_seconds;
  const duration = Math.max(1, Math.round((Number.isFinite(seconds) && Number(seconds) > 0 ? Number(seconds) : 3) * fps));
  const commands: Array<Record<string, unknown>> = [];
  const linked = !still && kind === 'video' && Number(media?.audio_duration_seconds) > 0;
  function insert(trackKind: string, suffix: string, preferred?: string, frames = duration) {
    const track = timeline.tracks.find((item) => (!preferred || item.id === preferred) && item.kind === trackKind && !item.locked);
    const prefix = trackKind === 'audio' ? 'A' : 'V';
    let nextIndex = 1;
    while (timeline.tracks.some((item) => item.id === `${prefix}${nextIndex}`)) nextIndex++;
    const id = track?.id || `${prefix}${nextIndex}`;
    if (!track) commands.push({op: 'add_track', track_id: id, track_kind: trackKind});
    commands.push({op: 'insert', track_id: id, at_frame: atFrame, clip: {id: `clip-${token}-${suffix}`, media_id: artifact.artifact_id, track_id: id, start_frame: atFrame, duration_frames: frames, source_in_frame: 0, source_out_frame: frames, speed: 1, ...(linked ? {linked_group: `import-${token}`} : {})}});
  }
  insert(kind, kind, preferredTrack);
  if (linked) insert('audio', 'sound', undefined, Math.min(duration, Math.max(1, Math.round(Number(media?.audio_duration_seconds) * fps))));
  return {commands, duration};
}

export function audioImportPlan(timeline: Pick<Timeline, 'timebase' | 'tracks' | 'duration_frames'>, media: TimelineMediaRef, role: 'music' | 'sfx' | 'narration', playhead: number, token = String(Date.now())) {
  const seconds = media.audio_duration_seconds || 0;
  if (!Number.isFinite(seconds) || seconds <= 0) throw new Error('无法读取音频时长。');
  const fps = timeline.timebase.num / timeline.timebase.den;
  const audioFrames = Math.max(1, Math.floor(seconds * fps));
  if (role === 'narration' && (!Number.isSafeInteger(playhead) || playhead < 0 || playhead + audioFrames > timeline.duration_frames)) {
    throw new Error('旁白超出时间轴，请提前入点或缩短文稿。');
  }
  const atFrame = role === 'music' ? 0 : Math.max(0, Math.min(playhead, timeline.duration_frames - 1));
  const duration = timeline.duration_frames > 0 ? Math.min(audioFrames, timeline.duration_frames - atFrame) : audioFrames;
  const emptyTrack = timeline.tracks.find(track => track.kind === 'audio' && track.role === role && !track.locked && !track.muted &&
    track.clips.every(clip => clip.start_frame + clip.duration_frames <= atFrame || clip.start_frame >= atFrame + duration));
  let trackNumber = 1;
  while (timeline.tracks.some(track => track.id === `A${trackNumber}`)) trackNumber++;
  const trackID = emptyTrack?.id || `A${trackNumber}`;
  const commands: Array<Record<string, unknown>> = [];
  if (!emptyTrack) {
    commands.push({op: 'add_track', track_id: trackID, track_kind: 'audio', track_role: role});
    const levels = {music: {name: '配乐', volume: -18}, sfx: {name: '音效', volume: -10}, narration: {name: '旁白', volume: 0}};
    const level = levels[role];
    commands.push({op: 'set_track_state', track_id: trackID, track_name: level.name, track_volume_db: level.volume});
  }
  commands.push({op: 'overwrite', track_id: trackID, at_frame: atFrame, clip: {
    id: `clip-${token}-${role}`, media_id: media.id, track_id: trackID, start_frame: atFrame,
    duration_frames: duration, source_in_frame: 0, source_out_frame: duration, speed: 1,
  }});
  return commands;
}
