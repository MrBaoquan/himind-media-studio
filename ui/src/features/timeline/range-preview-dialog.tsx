import {useEffect, useState} from 'react';
import {bytesToBlob, callCapability, readPreviewFile} from '../../api/capability';
import {exportBlockersText} from '../../utils/export-blockers';
import {timelineCommandBlockers} from './command-blockers';
import {timelineFps, timelineTimecode} from './playback-clock';
import {TimelineToolDialog} from './tool-dialog';
import type {Artifact, Timeline} from './types';

type RangeResult = {
  state: string;
  path?: string;
  start_frame?: number;
  duration_frames?: number;
  blockers?: unknown;
};

export function RangePreviewDialog({workspace, timeline, artifacts, frame, preset, captions, seconds = 8, loop = false, onClose}: {
  workspace: string;
  timeline: Timeline;
  artifacts: Artifact[];
  frame: number;
  preset: string;
  captions: boolean;
  seconds?: number;
  loop?: boolean;
  onClose: () => void;
}) {
  const fps = timelineFps(timeline.timebase);
  const count = Math.min(timeline.duration_frames, Math.max(1, Math.floor(seconds * fps)));
  const start = Math.max(0, Math.min(Math.floor(frame - count / 2), timeline.duration_frames - count));
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{timeline: Timeline; start: number; count: number; preset: string; captions: boolean; url: string} | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    let url = '';
    setError('');
    setResult(null);
    const paths = Object.fromEntries((timeline.media ?? []).filter(item => item.uri).map(item => [item.id, item.uri]));
    for (const artifact of artifacts) {
      if (artifact.path && !paths[artifact.artifact_id]) paths[artifact.artifact_id] = artifact.path;
    }
    // Start after mount so Strict Mode's effect replay does not submit twice.
    const timer = window.setTimeout(async () => {
      try {
        const preview = await callCapability<RangeResult>('media.workbench.timeline.preview.range', {
          workspace_root: workspace, timeline, media_paths: paths, start_frame: start,
          duration_frames: count, delivery_preset: preset, burn_subtitles: captions,
        });
        if (!active) return;
        if (preview.state !== 'ready' || !preview.path) {
          const blockers = preview.blockers;
          throw new Error((Array.isArray(blockers) && blockers.every(value => typeof value === 'string') ? timelineCommandBlockers(blockers) : exportBlockersText(blockers)) || '预览未生成，请检查素材后重试。');
        }
        if (preview.start_frame !== start || preview.duration_frames !== count) {
          throw new Error('预览区间与请求不一致，请重试。');
        }
        const file = await readPreviewFile(workspace, preview.path);
        if (!active) return;
        url = URL.createObjectURL(bytesToBlob(file.bytes, 'video/mp4'));
        setResult({timeline, start, count, preset, captions, url});
      } catch (cause) {
        if (active) setError(cause instanceof Error ? cause.message : String(cause));
      }
    }, 0);
    return () => {
      active = false;
      window.clearTimeout(timer);
      if (url) URL.revokeObjectURL(url);
    };
  }, [workspace, timeline, artifacts, start, count, preset, captions, attempt]);

  const current = result?.timeline === timeline && result.start === start &&
    result.count === count && result.preset === preset && result.captions === captions ? result : null;
  return <TimelineToolDialog title="区间效果预览" onClose={onClose}>
    <div className="timeline-range-preview" data-testid="timeline-range-preview">
      <p className="timeline-range-preview-time">
        {timelineTimecode(start, fps)} – {timelineTimecode(start + count, fps)}
        <span>{(count / fps).toFixed(1)} 秒 · {captions ? '含字幕' : '不含台词字幕'}</span>
      </p>
      {error ? <div role="alert">
        <p>{error}</p>
        <button type="button" className="btn" onClick={() => {
          setError('');
          setResult(null);
          setAttempt(attempt + 1);
        }}>重试预览</button>
      </div> : current ? <video controls loop={loop} preload="auto" src={current.url} aria-label="区间预览视频" data-testid="timeline-range-video"
        onError={() => setError('区间视频无法播放，请重试。')} /> : <p role="status">正在生成区间预览…</p>}
    </div>
  </TimelineToolDialog>;
}
