import {previewAudioGain, audioFadeEnvelope, musicDuckGain, registerPreviewGain, updatePreviewGain} from './audio-gain';
import {timelineFps, clipPlaybackRate, clipSourceTime, syncPreviewMedia} from './playback-clock';
import {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import type {Timeline, TimelineClip, TimelineMediaRef, TimelineTrack} from './types';
import {useArtifactBlob, usePreviewBlob} from './hooks';
import {audibleAudioTracks, isMusicTrack, narrationWindows} from './audio-audibility';


type RegisterAnalyser = (clipId: string, trackId: string, analyser: AnalyserNode | null) => void;

function AudioClipPlayer({workspace, clip, track, mediaRef, playhead, playing, fps, active, audible, preload, duckGain, ensureContext, registerAnalyser}: {
  workspace: string; clip: TimelineClip; track: TimelineTrack; playhead: number; playing: boolean;
  mediaRef?: TimelineMediaRef;
  fps: number; active: boolean; audible: boolean; preload: boolean; duckGain: number;
  ensureContext: () => AudioContext; registerAnalyser: RegisterAnalyser;
}) {
  const inClip = playhead >= clip.start_frame && playhead < clip.start_frame + clip.duration_frames;
  const enabled = audible && (inClip || preload);
  const path = mediaRef?.uri || '';
  const localMedia = usePreviewBlob(workspace, path, enabled);
  const artifact = useArtifactBlob(workspace, clip.media_id, enabled && (!path || Boolean(localMedia.error)));
  const url = localMedia.url || artifact.url;
  const ref = useRef<HTMLAudioElement>(null);
  const sourceRef = useRef<MediaElementAudioSourceNode | null>(null);
  const gainRef = useRef<GainNode | null>(null);
  const gainContextRef = useRef<AudioContext | null>(null);
  const unregisterGainRef = useRef<(() => void) | null>(null);
  const analyserRef = useRef<AnalyserNode | null>(null);
  const target = clipSourceTime(clip, playhead, fps);
  const rate = clipPlaybackRate(clip.speed);
  const gain = previewAudioGain(track.volume_db, clip.volume_db) * audioFadeEnvelope(clip, playhead) * duckGain;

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

  return <audio ref={ref} src={url} preload="auto" data-source-time={inClip ? target : clipSourceTime(clip, playhead, fps, false)} data-timeline-rate={rate} data-track-id={track.id} data-clip-id={clip.id} data-audible={audible ? 'true' : 'false'} data-preload={preload ? 'true' : 'false'} data-duck-gain={duckGain} style={{display: 'none'}} />;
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

  const tracks = timeline?.tracks;
  const audioTracks = useMemo(() => tracks?.filter(track => track.kind === 'audio') ?? [], [tracks]);
  const audibleTracks = useMemo(() => audibleAudioTracks(audioTracks), [audioTracks]);
  const audibleIds = useMemo(() => new Set(audibleTracks.map(track => track.id)), [audibleTracks]);
  const mediaRefs = timeline?.media;
  const mediaById = useMemo(() => new Map(mediaRefs?.map(media => [media.id, media])), [mediaRefs]);
  const fps = timelineFps(timeline?.timebase);
  const voiceWindows = useMemo(() => narrationWindows(audibleTracks, fps), [audibleTracks, fps]);
  const duckGain = musicDuckGain(voiceWindows, playhead / fps, timeline?.music_ducking);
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
      const audible = audibleIds.has(track.id);
      const mediaRef = clip.media_id ? mediaById.get(clip.media_id) : undefined;
      return <AudioClipPlayer key={JSON.stringify([track.id, clip.id, clip.media_id, mediaRef?.uri])} workspace={workspace} clip={clip} track={track} mediaRef={mediaRef} playhead={playhead} playing={playing} fps={fps} active={running} audible={audible} preload={preload} duckGain={audible && isMusicTrack(track) ? duckGain : 1} ensureContext={ensureContext} registerAnalyser={registerAnalyser} />;
    })}
  </div>;
}
