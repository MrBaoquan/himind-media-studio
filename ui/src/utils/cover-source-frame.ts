import type {Artifact, Timeline} from '../features/timeline/types';

export type CoverTimelineContext = {timeline?: Timeline | null; timeline_revision?: number; timeline_sha256?: string};

export type CoverSourceFrame = {
  path: string;
  sha256: string;
  frame: number;
  time_ms: number;
  timeline_revision: number;
  timeline_sha256: string;
};

/** Render picture effects from the selected delivery's exact timeline, without
 * burning its titles a second time into the independently typeset cover. */
export function coverSourceFrame(context: CoverTimelineContext, video: Artifact, timeMs: number) {
  const timeline = context.timeline;
  const lineage = video.lineage;
  if (!timeline || !lineage?.timeline_sha256 || context.timeline_sha256 !== lineage.timeline_sha256 ||
      timeline.revision !== lineage.timeline_revision || context.timeline_revision !== lineage.timeline_revision) {
    throw new Error('所选成片与当前时间线版本不一致。请重新导出成片后再生成封面。');
  }
  const {num, den} = timeline.timebase;
  const frame = Math.round(timeMs * num / den / 1000);
  if (!Number.isFinite(timeMs) || timeMs < 0 || num <= 0 || den <= 0 || frame >= timeline.duration_frames) {
    throw new Error('封面画面超出当前成片范围，请重新选择。');
  }
  const clean = {...timeline, tracks: timeline.tracks.filter(track => track.kind !== 'subtitle' && track.kind !== 'text')};
  const media_paths = Object.fromEntries((clean.media || []).filter(media => media.uri).map(media => [media.id, media.uri]));
  return {timeline: clean, media_paths, start_frame: frame, burn_subtitles: false};
}
