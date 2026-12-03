import {previewAudioGain, audioFadeEnvelope, registerPreviewGain, updatePreviewGain} from './audio-gain';
import {timelineFps, clipPlaybackRate, clipSourceTime, syncPreviewMedia} from './playback-clock';
import {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import type {Timeline, TimelineClip, TimelineTrack} from './types';
import {useArtifactBlob} from './hooks';
import {audibleAudioTracks} from './audio-audibility';


type RegisterAnalyser = (clipId: string, trackId: string, analyser: AnalyserNode | null) => void;

function AudioClipPlayer({workspace, clip, track, playhead, playing, fps, active, audible, preload, ensureContext, registerAnalyser}: {
  workspace: string; clip: TimelineClip; track: TimelineTrack; playhead: number; playing: boolean;
  fps: number; active: boolean; audible: boolean; preload: boolean;
  ensureContext: () => AudioContext; registerAnalyser: RegisterAnalyser;
}) {
  const inClip = playhead >= clip.start_frame && playhead < clip.start_frame + clip.duration_frames;
  const {url} = useArtifactBlob(workspace, clip.media_id, audible && (inClip || preload));
  const ref = useRef<HTMLAudioElement>(null);
  const sourceRef = useRef<MediaElementAudioSourceNode | null>(null);
  const gainRef = useRef<GainNode | null>(null);
  const gainContextRef = useRef<AudioContext | null>(null);
  const unregisterGainRef = useRef<(() => void) | null>(null);
  const analyserRef = useRef<AnalyserNode | null>(null);
  const target = clipSourceTime(clip, playhead, fps);
  const rate = clipPlaybackRate(clip.speed);
  const gain = previewAudioGain(track.volume_db, clip.volume_db) * audioFadeEnvelope(clip, playhead);

  useEffect(() => {
    const audio = ref.current;
    if (!audio || !url || sourceRef.current) return;
    try {
      const context = ensureContext();
      const source = context.createMediaElementSource(audio);
      const gainNode = context.createGain();
      gainNode.gain.value = gain;
      audio.volume = 1;
      const analyser = context.createAnalyser();
      analyser.fftSize = 256;
      source.connect(gainNode);
      gainNode.connect(analyser);
      analyser.connect(context.destination);
      gainRef.current = gainNode;
      gainContextRef.current = context;
      unregisterGainRef.current = registerPreviewGain(audio, gainNode, context);
      sourceRef.current = source;
      analyserRef.current = analyser;
      registerAnalyser(clip.id, track.id, analyser);
    } catch {}
  }, [url, clip.id, track.id, ensureContext, registerAnalyser, gain]);

  useEffect(() => {
    if (gainRef.current && gainContextRef.current) updatePreviewGain(gainRef.current, gainContextRef.current, gain);
  }, [gain]);

  useEffect(() => () => {
    registerAnalyser(clip.id, track.id, null);
    unregisterGainRef.current?.();
    gainRef.current?.disconnect();
    gainRef.current = null;
    gainContextRef.current = null;
    unregisterGainRef.current = null;
    sourceRef.current?.disconnect();
    analyserRef.current?.disconnect();
    sourceRef.current = null;
    analyserRef.current = null;
  }, [clip.id, track.id, registerAnalyser]);

  useEffect(() => {
    const audio = ref.current;
    if (!audio || !url) return;
    const running = active && audible && inClip && playing;
    if (!running && !audio.paused) audio.pause();
    const sync = () => {
      audio.volume = 1;
      try { syncPreviewMedia(audio, inClip ? target : clipSourceTime(clip, playhead, fps, false), rate, 0.15, running); } catch {}
    };
    sync();
    audio.addEventListener('loadedmetadata', sync, {once: true});
    if (!running) {
      if (!audio.paused) audio.pause();
    } else if (audio.paused) {
      void ensureContext().resume().catch(() => {});
      void audio.play().catch(() => {});
    }
    return () => audio.removeEventListener('loadedmetadata', sync);
  }, [url, playhead, playing, active, audible, inClip, preload, fps, clip.source_in_frame, clip.start_frame, clip.speed, target, rate, ensureContext]);

  return <audio ref={ref} src={url} preload="auto" data-source-time={inClip ? target : clipSourceTime(clip, playhead, fps, false)} data-timeline-rate={rate} data-track-id={track.id} data-clip-id={clip.id} data-audible={audible ? 'true' : 'false'} data-preload={preload ? 'true' : 'false'} style={{display: 'none'}} />;
}

export function TimelineAudioMixer({timeline, workspace, playhead, playing, active = true, onLevels}: {
  timeline: Timeline | null; workspace: string; playhead: number; playing: boolean; active?: boolean;
  onLevels?: (levels: Record<string, number>) => void;
}) {
  const [pageVisible, setPageVisible] = useState(true);
  const contextRef = useRef<AudioContext | null>(null);
  const analysersRef = useRef<Map<string, {trackId: string; analyser: AnalyserNode}>>(new Map());
  const ensureContext = useCallback(() => {
    if (!contextRef.current) {
      const Ctor = window.AudioContext ?? (window as any).webkitAudioContext;
      contextRef.current = new Ctor();
    }
    return contextRef.current;
  }, []);
  const registerAnalyser = useCallback<RegisterAnalyser>((clipId, trackId, analyser) => {
    if (analyser) analysersRef.current.set(clipId, {trackId, analyser});
    else analysersRef.current.delete(clipId);
  }, []);

  useEffect(() => {
    const update = () => setPageVisible(document.visibilityState === 'visible');
    update();
    document.addEventListener('visibilitychange', update);
    return () => document.removeEventListener('visibilitychange', update);
  }, []);

  useEffect(() => {
    const resume = () => { void contextRef.current?.resume().catch(() => {}); };
    document.addEventListener('pointerdown', resume, {once: true});
    return () => document.removeEventListener('pointerdown', resume);
  }, []);

  useEffect(() => {
    if (!playing) { onLevels?.({}); return; }
    let frame = 0;
    let lastUpdate = 0;
    const tick = (now: number) => {
      if (now - lastUpdate >= 100) {
        lastUpdate = now;
        const levels: Record<string, number> = {};
        for (const {trackId, analyser} of analysersRef.current.values()) {
          const data = new Uint8Array(analyser.fftSize);
          analyser.getByteTimeDomainData(data);
          let sum = 0;
          for (const value of data) { const sample = (value - 128) / 128; sum += sample * sample; }
          const level = Math.min(1, Math.sqrt(sum / data.length) * 3.2);
          levels[trackId] = Math.max(levels[trackId] || 0, level);
        }
        onLevels?.(levels);
      }
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [playing, onLevels]);

  const audioTracks = timeline?.tracks.filter((track) => track.kind === 'audio') ?? [];
  const audibleTracks = new Set(audibleAudioTracks(audioTracks).map(track => track.id));
  const fps = timelineFps(timeline?.timebase);
  const running = active && pageVisible;
  const windowed = useMemo(() => {
    return audioTracks.flatMap((track) => {
      const sorted = [...track.clips].sort((left, right) => left.start_frame - right.start_frame);
      const currentIndex = sorted.findIndex((clip) => playhead >= clip.start_frame && playhead < clip.start_frame + clip.duration_frames);
      const nextIndex = currentIndex >= 0 ? currentIndex + 1 : sorted.findIndex((clip) => clip.start_frame > playhead);
      const indices = [...new Set([currentIndex, nextIndex].filter((index) => index >= 0 && index < sorted.length))];
      return indices.map((index) => ({track, clip: sorted[index], preload: index !== currentIndex}));
    });
  }, [audioTracks, playhead]);
  return <div className="timeline-audio-mixer" aria-hidden="true">
    {windowed.map(({track, clip, preload}) => {
      const audible = audibleTracks.has(track.id);
      return <AudioClipPlayer key={`${track.id}-${clip.id}`} workspace={workspace} clip={clip} track={track} playhead={playhead} playing={playing} fps={fps} active={running} audible={audible} preload={preload} ensureContext={ensureContext} registerAnalyser={registerAnalyser} />;
    })}
  </div>;
}
