import type {Timeline, TimelineClip} from './types';

export type CaptionEditTarget = {mode: 'split' | 'merge'; clipId: string; frame: number};
export function captionTextBoundaries(text: string) {
  const segments = [...new Intl.Segmenter(undefined, {granularity: 'grapheme'}).segment(text)];
  const first = text.search(/\S/u), end = text.trimEnd().length;
  return segments.flatMap((part, index) => part.index > first && part.index < end && part.index > 0 ? [{
    offset: part.index,
    label: `${index > 12 ? '…' : ''}${segments.slice(Math.max(0, index - 12), index).map(item => item.segment).join('')} │ ${segments.slice(index, index + 12).map(item => item.segment).join('')}${segments.length > index + 12 ? '…' : ''}`,
  }] : []);
}
export function captionTarget(timeline: Timeline, clipId: string) {
  const track = timeline.tracks.find(t => t.kind === 'subtitle' && t.role !== 'text' && t.clips.some(c => c.id === clipId));
  const clip = track?.clips.find(c => c.id === clipId);
  if (!track || !clip) throw new Error('请先选择一条台词字幕。');
  if (track.locked || clip.locked) throw new Error('字幕或轨道已锁定，请先解锁。');
  return {track, clip};
}

export function captionTextParts(text: string, offset: number): [string, string] {
  const boundaries = new Set([...new Intl.Segmenter(undefined, {granularity: 'grapheme'}).segment(text)].map(part => part.index));
  if (!Number.isInteger(offset) || offset <= 0 || offset >= text.length || !boundaries.has(offset)) throw new Error('在原文中选择完整字符之间的断点。');
  const parts: [string, string] = [text.slice(0, offset), text.slice(offset)];
  if (parts.some(part => !part.trim())) throw new Error('拆分后两条字幕都需要文字，请重新选择断点。');
  return parts;
}

export function planCaptionSplit(timeline: Timeline, clipId: string, frame: number, offset: number) {
  const {track, clip} = captionTarget(timeline, clipId);
  if (!Number.isSafeInteger(frame) || frame <= clip.start_frame || frame >= clip.start_frame + clip.duration_frames) throw new Error('将播放头移到字幕内部再拆分，两侧至少保留一帧。');
  if (frame >= timeline.duration_frames) throw new Error('播放头超出序列范围，请移回序列内。');
  const parts = captionTextParts(clip.text || '', offset);
  return {revision: timeline.revision, parts, commands: [{op: 'split_subtitle', track_id: track.id, clip_id: clip.id, at_frame: frame, text_parts: parts}]};
}

function mergeMetadata(clip: TimelineClip) {
  const {id: _id, text: _text, start_frame: _start, duration_frames: _duration, ...metadata} = clip;
  return {...metadata, speed: clip.speed || 1};
}
function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object') return false;
  const keys = Object.keys(a);
  return keys.length === Object.keys(b).length && keys.every(key => Object.hasOwn(b, key) && sameValue((a as Record<string, unknown>)[key], (b as Record<string, unknown>)[key]));
}
export function captionMergePair(timeline: Timeline, clipId: string) {
  const {track, clip: left} = captionTarget(timeline, clipId);
  const ordered = [...track.clips].sort((a, b) => a.start_frame - b.start_frame);
  const right = ordered[ordered.findIndex(c => c.id === left.id) + 1];
  if (!right) throw new Error('这已是当前轨道最后一条字幕，无法向后合并。');
  if (right.locked) throw new Error('下一条字幕已锁定，请先解锁。');
  const gap = right.start_frame - left.start_frame - left.duration_frames;
  if (gap < 0 || ordered.some(c => c.id !== left.id && c.id !== right.id && c.start_frame < right.start_frame + right.duration_frames && c.start_frame + c.duration_frames > left.start_frame)) throw new Error('合并范围有重叠字幕，请先调整时间。');
  if (right.start_frame + right.duration_frames > timeline.duration_frames) throw new Error('字幕超出序列结尾，请先调整时间。');
  if (!left.text?.trim() || !right.text?.trim()) throw new Error('两条字幕都需要文字，请先补全文字。');
  if ([left, right].some(c => c.transition_in || c.transition_out || c.color?.keyframes?.length) || !sameValue(mergeMetadata(left), mergeMetadata(right))) throw new Error('两条字幕的样式、来源或效果不同，请先统一后再合并。');
  return {track, left, right, gap};
}
export function planCaptionMerge(timeline: Timeline, clipId: string, joiner: string, fillGap: boolean) {
  const pair = captionMergePair(timeline, clipId);
  if (!['', ' ', '\n'].includes(joiner)) throw new Error('请选择有效的文字连接方式。');
  if (pair.gap > 0 && !fillGap) throw new Error('合并会填满两条字幕间的空白，请先确认。');
  return {revision: timeline.revision, ...pair, text: pair.left.text! + joiner + pair.right.text!, commands: [{op: 'merge_subtitles', track_id: pair.track.id, clip_ids: [pair.left.id, pair.right.id], joiner, fill_gap: fillGap}]};
}
