import type {Timeline, TimelineClip} from './types';

export type SubtitleCue = {start: number; end: number; text: string};
export const subtitleImportLimit = 2000;
export const subtitleImportBytes = 2 * 1024 * 1024;

function timestamp(value: string): number {
  const match = /^(\d{2,}):([0-5]\d):([0-5]\d)[,.](\d{3})$/.exec(value.trim());
  if (!match) return NaN;
  return Number(match[1]) * 3600 + Number(match[2]) * 60 + Number(match[3]) + Number(match[4]) / 1000;
}

export function parseSrt(source: string): SubtitleCue[] {
  if (new TextEncoder().encode(source).length > subtitleImportBytes) throw new Error('字幕文件不能超过 2 MB。');
  const normalized = source.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').trim();
  if (!normalized) throw new Error('请选择 SRT 文件或粘贴字幕内容。');
  const blocks = normalized.split(/\n[\t ]*\n+/);
  if (blocks.length > subtitleImportLimit) throw new Error('每次最多导入 2000 条字幕，请拆分文件。');
  return blocks.map((block, index) => {
    const lines = block.split('\n');
    if (/^\d+$/.test(lines[0].trim())) lines.shift();
    const range = lines.shift()?.trim().split(/\s+-->\s+/);
    if (!range || range.length !== 2) throw new Error(`第 ${index + 1} 条缺少有效时间码，请使用 00:00:01,000 --> 00:00:02,000。`);
    const start = timestamp(range[0]), end = timestamp(range[1]);
    if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) throw new Error(`第 ${index + 1} 条时间范围无效，请检查起止时间。`);
    // Formatting stays plain text; never interpret imported markup as HTML.
    const text = lines.join('\n').replace(/<\/?(?:b|i|u|font)(?:\s[^>]*)?>/gi, '').trim();
    if (!text) throw new Error(`第 ${index + 1} 条没有文本，请补充后重新预览。`);
    return {start, end, text};
  });
}

/** Builds one atomic command batch against the application's only Timeline. */
export function planSubtitleImport(timeline: Timeline, cues: SubtitleCue[], token: string) {
  const fps = timeline.timebase.num / timeline.timebase.den;
  if (!Number.isFinite(fps) || fps <= 0 || !Number.isSafeInteger(timeline.duration_frames) || timeline.duration_frames < 1) throw new Error('时间轴时基或时长无效，请重新打开项目。');
  if (!cues.length) throw new Error('没有可导入的字幕，请选择其他文件或来源。');
  if (cues.length > subtitleImportLimit) throw new Error('每次最多导入 2000 条字幕，请拆分文件。');
  const ordered = cues.map((cue, index) => {
    if (!Number.isFinite(cue.start) || !Number.isFinite(cue.end) || cue.start < 0 || cue.end <= cue.start || typeof cue.text !== 'string' || !cue.text.trim()) throw new Error(`第 ${index + 1} 条字幕的时间或文本无效。`);
    const start = Math.round(cue.start * fps), end = Math.round(cue.end * fps);
    if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start >= end) throw new Error(`第 ${index + 1} 条不足一帧，请调整时间。`);
    if (end > timeline.duration_frames) throw new Error(`第 ${index + 1} 条超出时间轴结尾，请先延长序列或调整字幕时间。`);
    return {start, end, text: cue.text.trim(), index};
  }).sort((a, b) => a.start - b.start || a.index - b.index);
  const trackIds = new Set(timeline.tracks.map(track => track.id));
  const clipIds = new Set(timeline.tracks.flatMap(track => track.clips.map(clip => clip.id)));
  const lanes: Array<{id: string; end: number}> = [];
  const commands: Array<Record<string, unknown>> = [];
  const clips: TimelineClip[] = [];
  for (const item of ordered) {
    let lane = lanes.find(lane => lane.end <= item.start);
    if (!lane) {
      let index = 1;
      while (trackIds.has(`S${index}`)) index++;
      lane = {id: `S${index}`, end: 0}; lanes.push(lane); trackIds.add(lane.id);
      commands.push({op: 'add_track', track_id: lane.id, track_kind: 'subtitle', track_role: 'caption'});
    }
    const stem = `caption-${token}-${item.index + 1}`;
    let id = stem, suffix = 1;
    while (clipIds.has(id)) id = `${stem}-${suffix++}`;
    clipIds.add(id);
    const clip: TimelineClip = {id, track_id: lane.id, start_frame: item.start, duration_frames: item.end - item.start, text: item.text};
    clips.push(clip); commands.push({op: 'overwrite', track_id: lane.id, at_frame: item.start, clip});
    lane.end = item.end;
  }
  return {commands, clips, trackIds: lanes.map(lane => lane.id)};
}
