import type {Timeline, TimelineClip, TimelineTextStyle} from './types';

export function textDefaults(style?: TimelineTextStyle): Required<Omit<TimelineTextStyle, 'caption_align'>> {
  return {font_family: style?.font_family ?? '', font_size: style?.font_size ?? 64, color: style?.color ?? '#FFFFFF', bold: style?.bold ?? true, position_x: style?.position_x ?? 0.5, position_y: style?.position_y ?? 0.5};
}
export function activeTextClips(timeline: Timeline, frame: number) {
  return timeline.tracks.filter(track => track.kind === 'subtitle' && track.role === 'text' && !track.muted)
    .sort((a, b) => a.index - b.index).flatMap(track => track.clips.filter(clip => frame >= clip.start_frame && frame < clip.start_frame + clip.duration_frames));
}
export function planAddText(timeline: Timeline, frame: number, token: string) {
  const fps = timeline.timebase.num / Math.max(1, timeline.timebase.den);
  const at = Math.max(0, Math.round(frame));
  const duration = Math.max(1, Math.min(Math.round(3 * fps), Math.max(1, timeline.duration_frames - at)));
  const end = at + duration;
  const track = timeline.tracks.find(track => track.kind === 'subtitle' && track.role === 'text' && !track.locked && !track.muted && !track.clips.some(c => c.start_frame < end && c.start_frame + c.duration_frames > at));
  let index = 1;
  while (timeline.tracks.some(t => t.id === `TXT${index}`)) index++;
  const trackId = track?.id ?? `TXT${index}`;
  const clip: TimelineClip = {id: `text-${token}`, track_id: trackId, start_frame: at, duration_frames: duration, text: '输入文本', text_style: textDefaults()};
  const commands: Array<Record<string, unknown>> = track ? [] : [{op: 'add_track', track_id: trackId, track_kind: 'subtitle', track_role: 'text'}];
  // Overwrite is safe here because the selected text track has no intersecting clip.
  commands.push({op: 'overwrite', track_id: trackId, at_frame: at, clip});
  return {clip, commands};
}
