import layout from '../../../../plugins/com.himind.media-workbench/media-workbench/schemas/caption-layout.json' with {type: 'json'};
import type {Timeline} from './types';

/** Shared with the application renderer, measured on a 1080px-wide canvas. */
export const captionLayout = layout;

export function captionLines(text: string, maxUnits = layout.wrap_units): string[] {
  const lines: string[] = [];
  for (const paragraph of text.replace(/\r\n?/g, '\n').trim().split('\n')) {
    let line = '', units = 0;
    for (const char of paragraph) {
      const width = /[\p{M}\u200d\ufe00-\ufe0f]/u.test(char) ? 0 : char.codePointAt(0)! < 128 ? layout.ascii_width : 1;
      if (units + width > maxUnits && line) {lines.push(line); line = ''; units = 0;}
      line += char; units += width;
    }
    lines.push(line);
  }
  return lines;
}

export function captionRows(timeline: Timeline, frame: number) {
  const rows = activeCaptionClips(timeline, frame).flatMap(clip => {
    const style = clip.text_style;
    const size = style?.font_size || layout.font_size;
    const align = style?.caption_align ?? 'center';
    const x = style?.caption_align || style?.position_x === undefined
      ? align === 'left' ? layout.horizontal_margin : align === 'right' ? 1 - layout.horizontal_margin : .5
      : style.position_x;
    const units = Math.min(layout.wrap_units, layout.reference_width * (1 - 2 * layout.horizontal_margin) / size);
    return captionLines(clip.text ?? '', units).map((text, index) => ({
      clip, text, index, size, align, x, y: style?.position_y ?? 1 - layout.bottom_margin,
      centerY: style?.position_y !== undefined, offset: 0,
    }));
  });
  let offset = 0;
  for (let index = rows.length - 1; index >= 0; index--) {
    rows[index].offset = offset;
    offset += rows[index].size * layout.line_height;
  }
  return rows;
}

export function activeCaptionClips(timeline: Timeline, frame: number) {
  return timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text' && !track.muted)
    .flatMap(track => track.clips.filter(clip => clip.text?.trim() && frame >= clip.start_frame && frame < clip.start_frame + clip.duration_frames))
    .sort((left, right) => left.start_frame - right.start_frame);
}

export function hasTimelineCaptions(timeline: Timeline | null): boolean {
  return Boolean(timeline?.tracks.some(track => track.kind === 'subtitle' && track.role !== 'text' && track.clips.some(clip => clip.text?.trim())));
}
