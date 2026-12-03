import {useEffect, useRef, useState} from 'react';
import {Pause, Play, RefreshCw} from 'lucide-react';
import {usePreviewBlob} from './hooks';
import {recognitionAuditionRange, type CorrectionRow, type PreparedRecognition} from './transcription';

export type AuditionRequest = {row: CorrectionRow; index: number} | null;

/** The prepared WAV already includes Timeline speed/mix; seek relative to its range. */
export function RecognitionAudition({workspace, prepared, fps, request}: {
  workspace: string; prepared: PreparedRecognition; fps: number; request: AuditionRequest;
}) {
  const audio = useRef<HTMLAudioElement>(null);
  const [range, setRange] = useState<{start: number; end: number; label: string} | null>(null);
  const [retry, setRetry] = useState(0), [playing, setPlaying] = useState(false), [position, setPosition] = useState(0);
  const [error, setError] = useState('');
  const media = usePreviewBlob(workspace, prepared.file, Boolean(range), 'audio/wav', retry);
  useEffect(() => {
    if (!request) {audio.current?.pause(); return;}
    try {setError(''); setRange({...recognitionAuditionRange(prepared.source, request.row, fps), label: `字幕 ${request.index + 1}`});}
    catch (err) {audio.current?.pause(); setError(err instanceof Error ? err.message : String(err));}
  }, [request, prepared.source, fps]);
  useEffect(() => {
    const player = audio.current;
    if (!player || !media.url || !range) return;
    let cancelled = false;
    const play = () => {
      if (cancelled) return;
      player.currentTime = range.start;
      setPosition(range.start);
      void player.play().catch(() => {if (!cancelled) setError('试听未能开始，请重试。');});
    };
    if (player.readyState >= 1) play();
    else player.addEventListener('loadedmetadata', play, {once: true});
    return () => {cancelled = true; player.removeEventListener('loadedmetadata', play); player.pause();};
  }, [media.url, range, retry]);
  useEffect(() => {const player = audio.current; return () => player?.pause();}, []);
  const failure = error || media.error;
  return <section className="transcription-audition" aria-label="识别原音试听">
    <div className="transcription-audition-controls">
      <button type="button" className="icon-btn" aria-label={playing ? '暂停识别音频' : '试听识别音频'} title={playing ? '暂停试听' : '试听所选原音'} disabled={media.loading} onClick={() => {
        if (playing) audio.current?.pause();
        else {setError(''); setRange({start: 0, end: prepared.duration_seconds, label: '所选原音'});}
      }}>{playing ? <Pause size={14} /> : <Play size={14} />}</button>
      <span role="status">{media.loading ? '正在读取原音…' : playing ? `正在试听 · ${range?.label}` : '试听原音，核对内容与时间'}</span>
      <span className="transcription-audition-time" aria-label="试听序列帧">{prepared.source.start_frame + Math.round(position * fps)} 帧</span>
    </div>
    <audio ref={audio} src={media.url || undefined} preload="metadata" onPlay={() => {setError(''); setPlaying(true);}} onPause={() => setPlaying(false)} onEnded={() => setPlaying(false)} onTimeUpdate={() => {
      const player = audio.current;
      if (!player) return;
      setPosition(Math.min(range?.end ?? player.currentTime, player.currentTime));
      if (range && player.currentTime >= range.end) player.pause();
    }} onError={() => {setPlaying(false); setError('原音无法播放，请重试或重新准备音频。');}} />
    {failure ? <div className="transcription-audition-error" role="alert"><span>原音试听失败：{failure}</span><button type="button" className="icon-btn" aria-label="重试原音试听" title="重试试听" onClick={() => {setError(''); setRetry(value => value + 1);}}><RefreshCw size={14} /></button></div> : null}
  </section>;
}
