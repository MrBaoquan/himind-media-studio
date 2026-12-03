import {useEffect, useRef, useState} from 'react';
import {Maximize, Pause, Play, Volume2, VolumeX} from 'lucide-react';
import {shotTakeMedia} from '../utils/shot-take-media';

function mediaTime(seconds: number) {
  const value = Math.floor(Number.isFinite(seconds) ? Math.max(0, seconds) : 0);
  return `${Math.floor(value / 60)}:${String(value % 60).padStart(2, '0')}`;
}

/** DOM controls keep preview keyboard input in the editor's modal scope. */
function TakePlayback({kind, label, url, onError}: {kind: 'audio' | 'video'; label: string; url: string; onError: () => void}) {
  const player = useRef<HTMLDivElement>(null);
  const media = useRef<HTMLMediaElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [time, setTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const [message, setMessage] = useState('');
  useEffect(() => {
    const update = () => setFullscreen(document.fullscreenElement === player.current);
    document.addEventListener('fullscreenchange', update);
    return () => document.removeEventListener('fullscreenchange', update);
  }, []);
  const updateDuration = () => {
    const value = media.current?.duration;
    setDuration(value && Number.isFinite(value) ? value : 0);
  };
  const togglePlayback = () => {
    const element = media.current;
    if (!element) return;
    setMessage('');
    if (!element.paused) element.pause();
    else void element.play().catch(() => setMessage('播放未能开始，请重试预览。'));
  };
  const events = {
    onLoadedMetadata: updateDuration,
    onDurationChange: updateDuration,
    onTimeUpdate: () => setTime(media.current?.currentTime || 0),
    onPlay: () => setPlaying(true),
    onPause: () => setPlaying(false),
    onEnded: () => setPlaying(false),
    onVolumeChange: () => {
      setVolume(media.current?.volume ?? 1);
      setMuted(media.current?.muted ?? false);
    },
    onWaiting: () => setMessage('正在缓冲…'),
    onPlaying: () => setMessage(''),
    onError,
  };
  const previewLabel = `${label}预览`;
  return <div ref={player} className="shot-take-player" role="group" aria-label={`${label}版本预览`}>
    {kind === 'video'
      ? <video ref={element => { media.current = element; }} src={url} playsInline preload="metadata" tabIndex={-1} aria-label={`${label}画面`} {...events} />
      : <audio ref={element => { media.current = element; }} src={url} preload="metadata" hidden {...events} />}
    <div className="shot-take-transport">
      <input type="range" className="shot-take-seek" min={0} max={duration || 1} step={0.1} value={Math.min(time, duration)} disabled={!duration}
        aria-label={`${previewLabel}进度`} aria-valuetext={`${mediaTime(time)}，共 ${mediaTime(duration)}`}
        onChange={event => { if (media.current) { media.current.currentTime = Number(event.target.value); setTime(media.current.currentTime); } }} />
      <div className="shot-take-transport-row">
        <button type="button" className="icon-btn" aria-label={`${playing ? '暂停' : '播放'}${previewLabel}`} title={`${playing ? '暂停' : '播放'}${previewLabel}`} onClick={togglePlayback}>
          {playing ? <Pause size={14} aria-hidden="true" /> : <Play size={14} aria-hidden="true" />}
        </button>
        <span className="shot-take-time" aria-hidden="true">{mediaTime(time)} / {mediaTime(duration)}</span>
        <button type="button" className="icon-btn" aria-label={`${muted || volume === 0 ? '取消静音' : '静音'}${previewLabel}`} title={muted || volume === 0 ? '取消静音' : '静音'} onClick={() => {
          if (!media.current) return;
          if (volume === 0) media.current.volume = 1;
          media.current.muted = !(muted || volume === 0);
        }}>{muted || volume === 0 ? <VolumeX size={14} aria-hidden="true" /> : <Volume2 size={14} aria-hidden="true" />}</button>
        <input type="range" className="shot-take-volume" min={0} max={1} step={0.05} value={muted ? 0 : volume} aria-label={`${previewLabel}音量`} aria-valuetext={`${Math.round((muted ? 0 : volume) * 100)}%`}
          onChange={event => { if (media.current) { media.current.volume = Number(event.target.value); media.current.muted = false; } }} />
        <select className="field-input shot-take-rate" aria-label={`${previewLabel}速度`} defaultValue="1" onChange={event => { if (media.current) media.current.playbackRate = Number(event.target.value); }}>
          <option value="0.5">0.5×</option><option value="1">1×</option><option value="1.5">1.5×</option><option value="2">2×</option>
        </select>
        {kind === 'video' ? <button type="button" className="icon-btn" aria-label={fullscreen ? '退出全屏视频预览' : '全屏视频预览'} title={fullscreen ? '退出全屏视频预览' : '全屏视频预览'} onClick={() => {
          const surface = player.current;
          if (fullscreen) void document.exitFullscreen().catch(() => setMessage('全屏未能退出，请按 Esc 重试。'));
          else if (surface) void surface.requestFullscreen().catch(() => setMessage('全屏未能打开，可继续在当前窗口预览。'));
        }}><Maximize size={14} aria-hidden="true" /></button> : null}
      </div>
    </div>
    {message ? <p className="shot-take-playback-status" role="status">{message}</p> : null}
  </div>;
}

export function ShotTakePreview({take, url}: {take: Record<string, any>; url: string}) {
  const media = shotTakeMedia(take);
  const [failed, setFailed] = useState(false);
  useEffect(() => setFailed(false), [url]);
  if (failed) return <p className="mt-2 text-[12px]" role="status" style={{color: 'var(--warn)'}}>预览未能加载，请确认文件可读后重新预览。</p>;
  const label = `${media.label}版本预览`;
  if (media.kind === 'image') return <img src={url} alt={label} className="mt-2 max-h-[260px] w-full rounded object-contain" onError={() => setFailed(true)} />;
  if (media.kind === 'audio' || media.kind === 'video') return <TakePlayback key={`${media.kind}:${url}`} kind={media.kind} label={media.label} url={url} onError={() => setFailed(true)} />;
  return <p className="mt-2 text-[12px]" role="status">此文件类型暂不支持内嵌预览。</p>;
}
