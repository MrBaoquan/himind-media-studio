import type {Timeline} from './types';

export type PictureStatus = {label: string; error: string; loading: boolean; ready: boolean; proxy?: boolean; width?: number; height?: number};

/** Document order is the exporter's compositing order; index is not a second layer order. */
export function monitorBuffersAt(timeline: Timeline | null, frame: number) {
  const tracks = timeline?.tracks.filter(track => track.kind === 'video' && !track.muted && track.clips.length > 0) ?? [];
  return tracks.flatMap((track, index) => {
    const sorted = [...track.clips].sort((left, right) => left.start_frame - right.start_frame);
    const current = sorted.find(clip => frame >= clip.start_frame && frame < clip.start_frame + clip.duration_frames);
    const next = sorted.find(clip => clip.start_frame > frame);
    return [current, next].filter(clip => clip !== undefined).map(clip => ({clip, track, primary: index === 0, active: clip === current}));
  });
}

export function activeClipAt(timeline: Timeline | null, frame: number) {
  const pictures = monitorBuffersAt(timeline, frame).filter(item => item.active);
  return [...pictures].reverse().find(item => (item.clip.opacity ?? 1) > 0) ?? pictures[0] ?? null;
}

/** Every visible layer must be ready; an upper success must not hide a lower read error. */
export function monitorPictureStatus(pictures: ReturnType<typeof monitorBuffersAt>, statuses: Record<string, PictureStatus>): PictureStatus {
  const visible = pictures.filter(item => item.active && (item.clip.opacity ?? 1) > 0);
  const failed = visible.find(item => statuses[item.clip.id]?.error);
  if (failed) return {...statuses[failed.clip.id], label: '媒体读取失败', error: `视频轨道 ${failed.track.index + 1}：${statuses[failed.clip.id].error}`};
  if (visible.some(item => !statuses[item.clip.id]?.ready)) return {label: '正在载入画面', error: '', loading: true, ready: false};
  if (visible.length === 1) return statuses[visible[0].clip.id];
  const proxy = visible.some(item => statuses[item.clip.id]?.proxy);
  return {label: proxy ? '多轨预览 · 含代理' : '多轨预览', error: '', loading: false, ready: true};
}
