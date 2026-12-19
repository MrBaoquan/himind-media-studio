import profile from '../../../../plugins/com.himind.media-workbench/media-workbench/schemas/douyin-safe-area.json' with {type: 'json'};
import type {Timeline, TimelineClip, TimelineTextStyle} from './types';
import {textDefaults} from './text-tools.ts';

export const douyin = profile;
export function supportsDouyin(width: number, height: number) {
  return width > 0 && height > 0 && width * profile.height === height * profile.width;
}

type Box = {x: number; y: number; w: number; h: number; start: number; end: number};
type Measure = (text: string, style: ReturnType<typeof textDefaults>) => number;
const [left, top, width, height] = profile.core;
const right = left + width, bottom = top + height;
const clamp = (v: number, min: number, max: number) => Math.min(max, Math.max(min, v));
const intersects = (a: Box, b: Box) => Math.abs(a.x - b.x) < (a.w + b.w) / 2 + 6 &&
  Math.abs(a.y - b.y) < (a.h + b.h) / 2 + 6;
export const headingBottom = Math.min(...profile.occlusions.filter(([x,y]) => x >= right && y>top).map(([,y]) => y)) - 24;
const isHeading = (b: Box) => b.y + b.h/2 <= headingBottom;
const rightFor = (b:Box) => isHeading(b) ? profile.width-left : right;
function inside(b: Box) {
  return b.x - b.w / 2 >= left && b.y - b.h / 2 >= top && b.x + b.w / 2 <= rightFor(b) && b.y + b.h / 2 <= bottom;
}

// Work in 1080-wide units, matching timelineTitleASS and the monitor. Reserve
// simultaneous titles before moving any of them, including locked obstacles.
export function planDouyinText(timeline: Timeline, measure: Measure) {
  const commands: Array<{op: 'update_clip'; track_id: string; clip_id: string; clip: TimelineClip}> = [];
  const result = {commands, smaller: 0, locked: 0, blocked: 0, total: 0};
  if (!supportsDouyin(timeline.canvas.width, timeline.canvas.height)) return result;
  function bounds(clip: TimelineClip, size: number): Box {
    const style = {...textDefaults(clip.text_style), font_size: size};
    const lines = (clip.text || '').split(/\r\n?|\n/);
    const w = lines.reduce((max, line) => Math.max(max, measure(line, style)), 0);
    return {x: style.position_x * profile.width, y: style.position_y * profile.height,
      w: Math.ceil(w) + 16, h: Math.ceil(lines.length * size * 1.25) + 16,
      start: clip.start_frame, end: clip.start_frame + clip.duration_frames};
  }
  const items = timeline.tracks.filter(t => !t.muted && t.kind === 'subtitle' && t.role === 'text')
    .flatMap(t => t.clips.filter(c => c.text?.trim()).map(clip => ({
      clip, locked: t.locked || clip.locked, box: bounds(clip, textDefaults(clip.text_style).font_size),
    })));
  result.total = items.length;
  for (const item of items) {
    const {clip, box} = item;
    const width = rightFor(box)-left;
    const centerTitle = isHeading(box) && Math.abs(box.x-(left+right)/2) < 0.51;
    if (inside(box) && !centerTitle) continue;
    if (item.locked) { result.locked++; continue; }
    const obstacles = items.filter(other => other !== item && other.box.start < box.end && box.start < other.box.end).map(other => other.box);
    const original = textDefaults(clip.text_style).font_size;
    let size = original;
    let b = box;
    // Never shrink just to resolve a collision or silently truncate a title.
    if (box.w > width || box.h > height) {
      size = Math.max(12, Math.floor(original * Math.min((width - 16) / (box.w - 16), (height - 16) / (box.h - 16))));
      b = bounds(clip, size);
      while (size > 12 && (b.w > width || b.h > height)) b = bounds(clip, --size);
    }
    if (b.w > width || b.h > height) { result.blocked++; continue; }
    const x = clamp(centerTitle ? profile.width/2 : b.x, left + b.w / 2, rightFor(b) - b.w / 2);
    const y = clamp(b.y, top + b.h / 2, bottom - b.h / 2);
    const candidates = [{...b, x, y}];
    for (const o of obstacles) {
      for (const sign of [-1, 1]) {
        candidates.push({...b, x, y: o.y + sign * ((o.h + b.h) / 2 + 8)},
          {...b, x: o.x + sign * ((o.w + b.w) / 2 + 8), y});
      }
    }
    const distance = (v: Box) => Math.hypot(v.x - box.x, v.y - box.y);
    const next = candidates.sort((a, b) => distance(a) - distance(b))
      .find(c => inside(c) && !obstacles.some(o => intersects(o, c)));
    if (!next) { result.blocked++; continue; }
    item.box = next;
    const text_style: TimelineTextStyle = {...clip.text_style, position_x: next.x / profile.width, position_y: next.y / profile.height};
    if (size !== original) { text_style.font_size = size; result.smaller++; }
    commands.push({op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, text_style}});
  }
  return result;
}
