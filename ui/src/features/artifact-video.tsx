import {useEffect, useState, type RefObject} from 'react';
import {callCapability,hosted} from '../api/capability';
import {UserError} from '../components/ui';
import type {Artifact} from '../types';
import {useArtifactBlob} from './timeline/hooks';
import {MonitorSafeArea} from './timeline/monitor-safe-area';
import {supportsDouyin} from './timeline/douyin-safe-area';

export function ArtifactVideo({workspace, artifact, player, onTime, onRetry, initialSeconds = 0, label = '所选成片播放器'}: {
  workspace: string;
  artifact: Artifact;
  player?: RefObject<HTMLVideoElement | null>;
  onTime: (seconds: number) => void;
  onRetry: () => void;
  initialSeconds?: number;
  label?: string;
}) {
  const [fallback, setFallback] = useState(!hosted);
  const {blob, error: readError} = useArtifactBlob(workspace, artifact.artifact_id, fallback, 'video/mp4');
  const [url, setUrl] = useState('');
  const [changed, setChanged] = useState(false);
  const [ready, setReady] = useState(false);
  const [vertical, setVertical] = useState(false);
  const [guide, setGuide] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!hosted) return;
    let closed=false;
    setUrl('');setReady(false);setChanged(false);setError('');setFallback(false);
    void callCapability<{stream_url?:string; integrity?:string}>('media.workbench.artifact.read',{
      workspace_root:workspace,artifact_id:artifact.artifact_id,playback:true,
    }).then(result=>{
      if(closed)return;
      setChanged(result?.integrity==='changed');
      if(result?.stream_url && /^http:\/\/127\.0\.0\.1:\d+\/plugin-media\?ticket=/.test(result.stream_url)) setUrl(result.stream_url);
      else setFallback(true);
    }).catch(reason=>{if(!closed)setError(String(reason))});
    return ()=>{closed=true};
  },[workspace,artifact.artifact_id,artifact.sha256]);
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
    {failure ? <UserError error={failure} context="加载成片" onRetry={onRetry} /> : <div className="review-video-controls"><span role="status">{ready ? (changed ? '文件有变化，当前仅供预览' : '成片可播放') : '正在加载成片…'}</span>
      {ready && <button type="button" className="btn" disabled={!vertical} aria-pressed={vertical && guide}
        title={vertical ? '绿框为关键信息区，红色为遮挡参考。仅预览，不改成片。' : '仅适用于 9:16 竖屏成片'}
        onClick={() => setGuide(value => !value)}>抖音安全区</button>}
    </div>}
    {url && !failure ? <div className="review-video-stage"><video ref={player} src={url} controls={ready} playsInline preload="auto" aria-label={label}
      onLoadedMetadata={event => {
        const video = event.currentTarget;
        setVertical(supportsDouyin(video.videoWidth, video.videoHeight));
        if (initialSeconds > 0 && Number.isFinite(video.duration)) video.currentTime = Math.min(initialSeconds, Math.max(0, video.duration - 0.05));
      }}
      onCanPlay={() => setReady(true)}
      onTimeUpdate={event => onTime(event.currentTarget.currentTime)}
      onError={() => setError('无法继续播放，请重试以重新打开成片。')} />
      {ready && guide && vertical ? <MonitorSafeArea /> : null}
    </div> : null}
  </div>;
}
