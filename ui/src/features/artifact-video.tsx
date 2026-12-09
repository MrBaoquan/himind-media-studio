import {useEffect, useState, type RefObject} from 'react';
import {UserError} from '../components/ui';
import type {Artifact} from '../types';
import {useArtifactBlob} from './timeline/hooks';

export function ArtifactVideo({workspace, artifact, player, onTime, onRetry, initialSeconds = 0, label = '所选成片播放器'}: {
  workspace: string;
  artifact: Artifact;
  player?: RefObject<HTMLVideoElement | null>;
  onTime: (seconds: number) => void;
  onRetry: () => void;
  initialSeconds?: number;
  label?: string;
}) {
  const {blob, error: readError} = useArtifactBlob(workspace, artifact.artifact_id, true, 'video/mp4');
  const [url, setUrl] = useState('');
  const [ready, setReady] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!blob) return;
    const source = URL.createObjectURL(blob);
    setUrl(source);
    return () => URL.revokeObjectURL(source);
  }, [blob]);

  useEffect(() => {
    if (!url || ready || error) return;
    const timer = window.setTimeout(() => setError('成片已读取，但播放器未能准备画面。'), 15000);
    return () => window.clearTimeout(timer);
  }, [url, ready, error]);

  const failure = readError || error;
  return <div aria-label="成片播放状态" data-testid="review-video" data-state={failure ? 'error' : ready ? 'ready' : 'loading'}>
    {failure ? <UserError error={failure} context="加载成片" onRetry={onRetry} /> : <p role="status">{ready ? '成片可播放' : '正在加载成片…'}</p>}
    {url && !failure ? <video ref={player} src={url} controls={ready} playsInline preload="auto" aria-label={label}
      onLoadedMetadata={event => {
        const video = event.currentTarget;
        if (initialSeconds > 0 && Number.isFinite(video.duration)) video.currentTime = Math.min(initialSeconds, Math.max(0, video.duration - 0.05));
      }}
      onCanPlay={() => setReady(true)}
      onTimeUpdate={event => onTime(event.currentTarget.currentTime)}
      onError={() => setError('播放器无法解码成片。')} /> : null}
  </div>;
}
