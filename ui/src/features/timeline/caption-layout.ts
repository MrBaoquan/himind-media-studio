import layout from '../../../../plugins/com.himind.media-workbench/media-workbench/schemas/caption-layout.json' with {type: 'json'};
import type {Timeline} from './types';

/** Shared with the application renderer, measured on a 1080px-wide canvas. */
export const captionLayout = layout;

export function captionLines(text: string): string[] {
  const lines: string[] = [];
  for (const paragraph of text.replace(/\r\n?/g, '\n').trim().split('\n')) {
    let line = '', units = 0;
    for (const char of paragraph) {
      const width = /[\p{M}\u200d\ufe00-\ufe0f]/u.test(char) ? 0 : char.codePointAt(0)! < 128 ? layout.ascii_width : 1;
      if (units + width > layout.wrap_units && line) {lines.push(line); line = ''; units = 0;}
      line += char; units += width;
    }
    lines.push(line);
  }
  return lines;
}

export function activeCaptionClips(timeline: Timeline, frame: number) {
  return timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text' && !track.muted)
    .flatMap(track => track.clips.filter(clip => clip.text?.trim() && frame >= clip.start_frame && frame < clip.start_frame + clip.duration_frames))
    .sort((left, right) => left.start_frame - right.start_frame);
}

export function hasTimelineCaptions(timeline: Timeline | null): boolean {
  return Boolean(timeline?.tracks.some(track => track.kind === 'subtitle' && track.role !== 'text' && track.clips.some(clip => clip.text?.trim())));
}
