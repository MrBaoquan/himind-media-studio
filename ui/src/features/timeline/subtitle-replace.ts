import type {Timeline, TimelineClip} from './types';

export type SubtitleReplaceOptions = {query: string; replacement: string; trackId: string | null; caseSensitive: boolean};
export type SubtitleReplaceChange = {clipId: string; trackId: string; startFrame: number; before: string; after: string; occurrences: number};
export type SubtitleReplacePlan = {revision: number; changes: SubtitleReplaceChange[]; locked: number; occurrences: number; error: string; commands: Array<Record<string, unknown>>};

/** A literal replacement is one batch in the application's existing Timeline history. */
export function planSubtitleReplace(timeline: Timeline, options: SubtitleReplaceOptions): SubtitleReplacePlan {
  const {query, replacement, trackId, caseSensitive} = options;
  if (!query) throw new Error('请输入要查找的文本。');
  if (query.length > 2000 || replacement.length > 10000) throw new Error('查找或替换文本过长，请缩短后重试。');
  const tracks = timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text' && (trackId === null || track.id === trackId));
  if (!tracks.length) throw new Error('当前范围没有字幕轨道，请重新选择。');
  const pattern = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), caseSensitive ? 'gu' : 'giu');
  const changes: SubtitleReplaceChange[] = [], commands: Array<Record<string, unknown>> = [];
  let locked = 0, occurrences = 0, empty = 0;
  for (const track of tracks) for (const clip of track.clips) {
    let count = 0;
    const before = clip.text || '';
    const after = before.replace(pattern, () => {count++; return replacement;});
    if (!count || before === after) continue;
    if (track.locked || clip.locked) {locked++; continue;}
    occurrences += count;
    if (!after.trim()) empty++;
    changes.push({clipId: clip.id, trackId: track.id, startFrame: clip.start_frame, before, after, occurrences: count});
    commands.push({op: 'update_clip', track_id: track.id, clip_id: clip.id, clip: {...clip, text: after} satisfies TimelineClip});
  }
  const error = empty ? `替换后有 ${empty} 条字幕为空，请修改替换文本；删除字幕请在时间轴操作。` : changes.length > 2000 ? '每次最多替换 2000 条字幕，请缩小范围。' : '';
  return {revision: timeline.revision, changes, locked, occurrences, error, commands: error ? [] : commands};
}
