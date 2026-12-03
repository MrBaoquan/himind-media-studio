import {useEffect, useRef, useState} from 'react';
import {Pause, Play, StepBack, StepForward} from 'lucide-react';
import {callCapability} from '../api/capability';
import {useArtifactBlob} from './timeline/hooks';
import type {Artifact} from './timeline/types';

function formatPosition(seconds: number) {
  const milliseconds = Math.round(seconds * 1000);
  const minutes = String(Math.floor(milliseconds / 60000)).padStart(2, '0');
  const second = String(Math.floor(milliseconds / 1000) % 60).padStart(2, '0');
  return `${minutes}:${second}.${String(milliseconds % 1000).padStart(3, '0')}`;
}

export function CoverFramePicker({workspace, artifact, selectedTimeMs, onChoose}: {
  workspace: string;
  artifact: Artifact;
  selectedTimeMs: number | null;
  onChoose: (timeMs: number, still: string) => void;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const displayedTime = useRef<number | null>(null);
  const initialTimeMs = useRef(selectedTimeMs);
  const [retry, setRetry] = useState(0);
  const [playbackError, setPlaybackError] = useState('');
  const [duration, setDuration] = useState(0);
  const [position, setPosition] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [seeking, setSeeking] = useState(false);
  const [ready, setReady] = useState(false);
  const [specs, setSpecs] = useState<{fps?: number; duration_ms?: number}>();
  const media = useArtifactBlob(workspace, artifact.artifact_id, true, artifact.kind, retry);

  useEffect(() => {
    let active = true;
    void callCapability<{video?: typeof specs}>('media.toolkit.probe', {workspace_root: workspace, path: artifact.path})
      .then(result => {if (active) setSpecs(result.video);})
      .catch(() => {if (active) setSpecs(undefined);});
    return () => {active = false;};
  }, [workspace, artifact.path, retry]);

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    let callback = 0;
    if (video.requestVideoFrameCallback) {
      const next: VideoFrameRequestCallback = (_, frame) => {
        displayedTime.current = frame.mediaTime;
        callback = video.requestVideoFrameCallback(next);
      };
      callback = video.requestVideoFrameCallback(next);
    }
    return () => {
      video.cancelVideoFrameCallback?.(callback);
      video.pause();
      displayedTime.current = null;
    };
  }, [media.url, retry]);

  const fps = Number(specs?.fps) || 0;
  const pictureDuration = Number(specs?.duration_ms) > 0 ? Math.min(duration, Number(specs?.duration_ms) / 1000) : duration;
  const lastFrame = fps > 0 ? Math.max(0, Math.round(pictureDuration * fps) - 1) : 0;
  const lastPosition = fps > 0 ? lastFrame / fps : Math.max(0, pictureDuration - 0.001);
  const shownPosition = Math.min(position, lastPosition);
  const frameIndex = fps > 0 ? Math.min(lastFrame, Math.floor(shownPosition * fps + 0.0001)) : 0;

  function seek(seconds: number) {
    const video = videoRef.current;
    if (!video || !ready) return;
    video.pause();
    const target = Math.min(lastPosition, Math.max(0, seconds));
    // Seek just inside the requested frame to avoid a floating-point boundary.
    video.currentTime = fps > 0 ? Math.min(pictureDuration - 0.001, target + 0.25 / fps) : target;
    setSeeking(video.seeking);
    setPosition(video.currentTime);
  }

  function togglePlayback() {
    const video = videoRef.current;
    if (!video) return;
    if (!video.paused) video.pause();
    else void video.play().catch(() => setPlaybackError('视频无法播放，请重试。'));
  }

  function chooseFrame() {
    const video = videoRef.current;
    if (!video || !video.paused || video.seeking || !ready) return;
    const displayed = displayedTime.current;
    const tolerance = fps > 0 ? 1 / fps : 0.1;
    const time = displayed !== null && Math.abs(displayed - video.currentTime) < tolerance
      ? displayed : (fps > 0 ? frameIndex / fps : shownPosition);
    let still = '';
    try {
      const canvas = document.createElement('canvas');
      const scale = Math.min(1, 720 / Math.max(video.videoWidth, video.videoHeight));
      canvas.width = Math.round(video.videoWidth * scale);
      canvas.height = Math.round(video.videoHeight * scale);
      canvas.getContext('2d')?.drawImage(video, 0, 0, canvas.width, canvas.height);
      still = canvas.toDataURL('image/jpeg', 0.9);
    } catch {
      // The full-resolution extraction supplies the preview if the player frame cannot be read.
    }
    onChoose(Math.round(Math.min(lastPosition, time) * 1000), still);
  }

  const error = playbackError || media.error;
  if (error) return <div className="cover-dock-empty" role="alert">
    <span>无法读取成片。请重试或选择其他视频。</span>
    <button type="button" className="btn" onClick={() => {
      setPlaybackError('');
      setReady(false);
      setPlaying(false);
      setSeeking(false);
      setRetry(value => value + 1);
    }}>重试读取视频</button>
  </div>;
  if (!media.url) return <div className="cover-dock-empty" role="status">正在读取成片…</div>;

  return <section className="cover-frame-picker" aria-label="从视频选帧">
    <video
      key={retry}
      ref={videoRef}
      src={media.url}
      preload="auto"
      muted
      playsInline
      aria-label="封面选帧视频"
      onLoadedMetadata={event => {
        const video = event.currentTarget;
        if (!Number.isFinite(video.duration) || video.duration <= 0) return;
        setDuration(video.duration);
        if (initialTimeMs.current !== null) {
          const start = initialTimeMs.current / 1000;
          video.currentTime = Math.min(video.duration - 0.001, start + (fps > 0 ? 0.25 / fps : 0.001));
        }
      }}
      onLoadedData={() => setReady(true)}
      onTimeUpdate={event => setPosition(event.currentTarget.currentTime)}
      onSeeking={() => {displayedTime.current = null; setSeeking(true);}}
      onSeeked={event => {setPosition(event.currentTarget.currentTime); setSeeking(false);}}
      onPlay={() => setPlaying(true)}
      onPause={() => setPlaying(false)}
      onEnded={() => setPlaying(false)}
      onError={() => setPlaybackError('视频无法解码。')}
    />
    <input type="range" min={0} max={fps > 0 ? lastFrame : Math.round(lastPosition * 1000)} step={1}
      value={fps > 0 ? frameIndex : Math.round(shownPosition * 1000)} disabled={!ready}
      aria-label="封面视频进度" aria-valuetext={formatPosition(shownPosition)}
      onChange={event => seek(Number(event.target.value) / (fps > 0 ? fps : 1000))} />
    <div className="cover-frame-transport">
      <button type="button" className="btn" onClick={togglePlayback} disabled={!ready} aria-label={playing ? '暂停成片' : '播放成片'} title={playing ? '暂停成片' : '播放成片'}>{playing ? <Pause size={14} /> : <Play size={14} />}</button>
      <button type="button" className="btn" onClick={() => seek((frameIndex - 1) / fps)} disabled={!ready || !fps || frameIndex <= 0} aria-label="上一帧" title="上一帧"><StepBack size={14} /></button>
      <button type="button" className="btn" onClick={() => seek((frameIndex + 1) / fps)} disabled={!ready || !fps || frameIndex >= lastFrame} aria-label="下一帧" title="下一帧"><StepForward size={14} /></button>
      <span>{formatPosition(shownPosition)}</span>
    </div>
    <button type="button" className="btn" disabled={!ready || seeking || playing} onClick={chooseFrame}>使用当前帧</button>
    {selectedTimeMs !== null && <p role="status">已选帧 {formatPosition(selectedTimeMs / 1000)}</p>}
  </section>;
}
