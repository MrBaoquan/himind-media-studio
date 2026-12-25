import {timelineFps, timelineFrameFromTimecode, timelineTimecode as timecode} from './playback-clock';
import {snapTimelineDelta, timelineViewportCoordinates} from './viewport-coordinates';
import {fixedOverlayPoint} from '../../utils/plugin-viewport';
import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {AudioLines, Eye, EyeOff, Film, Focus, GripVertical, Link2, Lock, Magnet, Maximize2, MousePointer2, Plus, Scissors, SlidersHorizontal, Sparkles, Trash2, Unlock, Volume2, VolumeX, ZoomIn, ZoomOut} from 'lucide-react';
import type {Artifact, Timeline, TimelineClip, TimelineDiff, TimelineTool, TimelineTrack} from './types';
import {useArtifactBlob, useAudioPeaks} from './hooks';
import {friendlyClipName} from '../../utils/userFacing';
import {planClipSplit} from './split-command';
import {planClipDelete, rippleDeleteScope, rippleFollowScope} from './delete-command';
import {previewClipBounds} from './clip-drag';
import type {ClipDrag} from './clip-drag';
import {bindPointerGesture} from './pointer-gesture';
import {timelineShortcutFocus} from './shortcut-focus';
import {transitionCutPairs, transitionEffect, transitionWindow} from './cut-transitions';

type DragState = ClipDrag & {startX: number};
type Marquee = {x: number; y: number; width: number; height: number};
type ContextMenuState = {x: number; y: number; clip?: TimelineClip; track?: TimelineTrack; frame: number};
type CanvasProps = {
  timeline: Timeline;
  artifacts: Artifact[];
  workspace: string;
  playhead: number;
  onPlayhead: (frame: number) => void;
  selectedIds: string[];
  onSelect: (ids: string[], primary?: string) => void;
  tool: TimelineTool;
  onTool: (tool: TimelineTool) => void;
  snap: boolean;
  onSnap: (value: boolean) => void;
  rippleFollow: boolean;
  onRippleFollow: (value: boolean) => void;
  onApply: (commands: Array<Record<string, unknown>>) => Promise<void> | void;
  onSplitCaption?: (clipId: string, frame: number) => void;
  onEditTransition?: (clipId: string) => void;
  onInsertAt?: (trackId: string, frame: number, artifactId?: string) => void;
  diff?: TimelineDiff | null;
  onToast?: (message: string) => void;
  audioLevels?: Record<string, number>;
  height?: number;
};

const GUTTER = 184;
const ROW_HEIGHT: Record<string, number> = {video: 58, audio: 58, subtitle: 48};

function clamp(value: number, min: number, max: number) { return Math.max(min, Math.min(max, value)); }
function roleLabel(role?: string) {
  if (!role) return '';
  const key = role.toLowerCase();
  if (key === 'text') return '文本';
  if (key === 'voiceover' || key === 'narration' || key === 'voice') return '旁白';
  if (key === 'bgm' || key === 'music') return '音乐';
  if (key === 'sfx' || key === 'sound') return '音效';
  if (key === 'overlay') return '叠加';
  if (key === 'program') return '节目';
  return role;
}
function rulerLabel(frame: number, fps: number) {
  const total = Math.round(frame / Math.max(1, fps));
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
}
function clipEnd(clip: TimelineClip) { return clip.start_frame + clip.duration_frames; }

function diffState(diff: TimelineDiff | null | undefined, clipId: string) {
  if (!diff) return '';
  if (diff.added.some((item) => item.clip_id === clipId)) return 'added';
  if (diff.changed.some((item) => item.clip_id === clipId)) return 'changed';
  return '';
}

function chooseTick(pxPerFrame: number, fps: number) {
  const candidates = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800].map((seconds) => seconds * Math.max(1, fps));
  for (const frames of candidates) if (frames * pxPerFrame >= 68) return frames;
  return candidates[candidates.length - 1];
}

function Filmstrip({workspace, artifact, width, height}: {workspace: string; artifact?: Artifact; width: number; height: number}) {
  const {url} = useArtifactBlob(workspace, artifact?.artifact_id, Boolean(artifact), artifact?.kind);
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const canvas = ref.current;
    if (!canvas || !url) return;
    let cancelled = false;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const cssWidth = Math.max(48, Math.round(width));
    const cssHeight = Math.max(24, Math.round(height));
    canvas.width = Math.round(cssWidth * dpr);
    canvas.height = Math.round(cssHeight * dpr);
    const context = canvas.getContext('2d');
    if (!context) return;
    context.scale(dpr, dpr);
    context.fillStyle = '#111412';
    context.fillRect(0, 0, cssWidth, cssHeight);
    const drawCover = (source: CanvasImageSource, sourceWidth: number, sourceHeight: number, x: number, y: number, w: number, h: number) => {
      const scale = Math.max(w / Math.max(1, sourceWidth), h / Math.max(1, sourceHeight));
      const sw = w / scale, sh = h / scale;
      const sx = Math.max(0, (sourceWidth - sw) / 2), sy = Math.max(0, (sourceHeight - sh) / 2);
      context.drawImage(source, sx, sy, sw, sh, x, y, w, h);
    };
    const count = clamp(Math.floor(cssWidth / 46), 2, 7);
    if (artifact?.kind?.startsWith('image/')) {
      const image = new Image();
      image.onload = () => { if (!cancelled) for (let index = 0; index < count; index++) drawCover(image, image.naturalWidth, image.naturalHeight, index * (cssWidth / count), 0, cssWidth / count, cssHeight); };
      image.src = url;
      return () => { cancelled = true; };
    }
    const video = document.createElement('video');
    video.muted = true; video.preload = 'auto'; video.src = url;
    let index = 0;
    let seekHandler: (() => void) | null = null;
    const seekNext = () => {
      if (cancelled) return;
      if (index >= count) return;
      const at = ((index + 0.5) / count) * Math.max(0.1, Math.min(video.duration || 1, 12));
      try { video.currentTime = at; } catch { drawFallback(); }
    };
    const drawFallback = () => {
      context.fillStyle = 'rgba(145,183,160,.18)';
      for (let i = 0; i < 6; i++) context.fillRect(i * (cssWidth / 6) + 2, 4, cssWidth / 6 - 4, cssHeight - 8);
    };
    video.addEventListener('loadedmetadata', seekNext);
    video.addEventListener('loadeddata', () => { if (video.readyState >= 2) seekNext(); });
    seekHandler = () => {
      if (cancelled || index >= count) return;
      drawCover(video, video.videoWidth || 16, video.videoHeight || 9, index * (cssWidth / count), 0, cssWidth / count, cssHeight);
      context.fillStyle = 'rgba(0,0,0,.12)';
      context.fillRect(index * (cssWidth / count), 0, 1, cssHeight);
      index += 1;
      if (index < count) seekNext();
    };
    video.addEventListener('seeked', seekHandler);
    video.addEventListener('error', drawFallback);
    return () => { cancelled = true; video.removeAttribute('src'); video.load(); };
  }, [artifact?.kind, height, url, width]);
  return <canvas ref={ref} className="timeline-filmstrip" aria-hidden="true" style={{width: '100%', height: '100%'}} />;
}

function Waveform({workspace, artifact, color}: {workspace: string; artifact?: Artifact; color: string}) {
  const {blob} = useArtifactBlob(workspace, artifact?.artifact_id, Boolean(artifact), artifact?.kind);
  const peaks = useAudioPeaks(blob, 96);
  return <div className="timeline-waveform" aria-hidden="true" style={{display: 'flex', alignItems: 'center', gap: 1}}>
    {(peaks.length ? peaks : Array.from({length: 24}, (_, index) => 0.12 + (index % 5) * 0.05)).map((peak, index) => <span key={index} style={{flex: '1 1 0', height: `${clamp(peak * 100, 8, 100)}%`, background: color, opacity: .9, borderRadius: 1}} />)}
  </div>;
}

function ClipView({clip, track, timeline, artifacts, workspace, pxPerFrame, selected, primary, diff, dragPreview, onPointerDown, onSelect, onContextMenu, onSeek, onTransition}: {
  clip: TimelineClip; track: TimelineTrack; timeline: Timeline; artifacts: Artifact[]; workspace: string; pxPerFrame: number;
  selected: boolean; primary: boolean; diff: TimelineDiff | null | undefined;
  dragPreview: ClipDrag | null;
  onPointerDown: (event: React.PointerEvent, clip: TimelineClip, mode: DragState['mode']) => void;
  onSelect: (ids: string[], primary?: string) => void; onContextMenu: (event: React.MouseEvent, clip: TimelineClip) => void;
  onSeek: (frame: number) => void;
  onTransition: (edge: 'in' | 'out', frames: number) => void;
}) {
  const {start, duration} = previewClipBounds(clip, dragPreview);
  const width = Math.max(12, duration * pxPerFrame);
  const left = start * pxPerFrame;
  const artifact = artifacts.find((item) => item.artifact_id === clip.media_id);

  const media = timeline.media?.find(item => item.id === clip.media_id);
  const clipIndex = Math.max(0, timeline.tracks.flatMap(item => item.clips).findIndex(item => item.id === clip.id));
  const displayName = track.kind === 'subtitle' ? clip.text?.trim() || (track.role === 'text' ? '未命名文本' : '空字幕') :
    friendlyClipName(clip.id, track.kind === 'audio' ? 'audio' : artifact?.kind ?? media?.kind ?? track.kind, clipIndex,
      track.kind === 'audio' ? track.name || artifact?.title : artifact?.title);
  const state = diffState(diff, clip.id);
  const isAudio = track.kind === 'audio' || artifact?.kind?.startsWith('audio/');
  const isSubtitle = track.kind === 'subtitle';
  const isPip = track.index > 1 && track.kind === 'video';
  const [transitionDrag, setTransitionDrag] = useState<{edge: 'in' | 'out'; startX: number; base: number; frames: number} | null>(null);
  const transitionCleanup = useRef<(() => void) | null>(null);
  useEffect(() => () => transitionCleanup.current?.(), []);
  const transitionIn = transitionDrag?.edge === 'in' ? transitionDrag.frames : (clip.transition_in?.duration_frames ?? 0);
  const transitionOut = transitionDrag?.edge === 'out' ? transitionDrag.frames : (clip.transition_out?.duration_frames ?? 0);
  const beginTransition = (edge: 'in' | 'out') => (event: React.PointerEvent<HTMLSpanElement>) => {
    event.stopPropagation(); event.preventDefault();
    if (event.button !== 0 || clip.locked || track.locked) return;
    transitionCleanup.current?.();
    const base = edge === 'in' ? transitionIn : transitionOut;
    const current = {edge, startX: event.clientX, base, frames: base};
    setTransitionDrag({...current});
    const clear = () => { transitionCleanup.current = null; setTransitionDrag(null); };
    transitionCleanup.current = bindPointerGesture({target: event.currentTarget, pointerId: event.pointerId, kind: 'transition-drag',
      move: moveEvent => {
        current.frames = clamp(Math.round(base + (moveEvent.clientX - current.startX) / pxPerFrame), 0, Math.max(0, Math.min(60, clip.duration_frames - 1)));
        setTransitionDrag({...current});
      },
      cancel: clear,
      commit: () => { clear(); if (current.frames !== base) onTransition(edge, current.frames); },
    });
  };
  return <div
    className="timeline-clip"
    data-testid={`timeline-clip-${clip.id}`}
    data-timeline-clip={clip.id}
    data-active={selected}
    data-primary={primary}
    data-diff={state}
    data-kind={track.kind}
    data-pip={isPip}
    role="button"
    tabIndex={0}
    aria-label={`${displayName}，${timecode(clip.start_frame, timelineFps(timeline.timebase))}，${clip.duration_frames} 帧`}
    title={`${displayName} · ${clip.start_frame}–${clipEnd(clip)}f`}
    style={{left, width, background: selected ? 'var(--accent)' : isSubtitle ? 'color-mix(in srgb, var(--warn) 16%, var(--ink-850))' : isAudio ? 'color-mix(in srgb, var(--ok) 14%, var(--ink-850))' : 'var(--accent-soft)', borderColor: selected ? 'var(--accent)' : isSubtitle ? 'color-mix(in srgb, var(--warn) 45%, var(--line))' : 'var(--accent-line)', color: selected ? 'var(--accent-contrast)' : 'var(--fg)'}}
    onPointerDown={(event) => { event.stopPropagation(); onPointerDown(event, clip, 'move'); }}
    onContextMenu={(event) => { event.preventDefault(); event.stopPropagation(); onContextMenu(event, clip); }}
    onKeyDown={(event) => {
      if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onSelect([clip.id], clip.id); }
    }}
    onDoubleClick={() => onSeek(clip.start_frame)}
  >
    <div className="timeline-clip-media" aria-hidden="true">
      {isSubtitle ? null : isAudio ? <Waveform workspace={workspace} artifact={artifact} color="var(--ok)" /> : artifact ? <Filmstrip workspace={workspace} artifact={artifact} width={Math.max(48, width)} height={30} /> : <span className="timeline-clip-empty"><Film size={12} /> {displayName}</span>}
    </div>
    <div className="timeline-clip-label">
      <span className="timeline-clip-name">{isSubtitle ? (clip.text || displayName) : displayName}</span>
      <span className="timeline-clip-meta">{timecode(start, timelineFps(timeline.timebase))} · {duration}f{clip.speed && clip.speed !== 1 ? ` · ${clip.speed}×` : ''}</span>
    </div>
    {isPip ? <span className="timeline-clip-badge">画中画</span> : null}
    {clip.color?.keyframes?.length ? <span className="timeline-clip-badge timeline-clip-badge-kf">关键帧 {clip.color.keyframes.length}</span> : null}
    {transitionIn > 0 && !clip.transition_in?.alignment ? <span className="timeline-transition-band timeline-transition-band-in" style={{width: Math.min(width, transitionIn * pxPerFrame)}} aria-hidden="true" /> : null}
    {transitionOut > 0 ? <span className="timeline-transition-band timeline-transition-band-out" style={{width: Math.min(width, transitionOut * pxPerFrame)}} aria-hidden="true" /> : null}
    {!clip.transition_in?.alignment && <span className="timeline-transition-handle timeline-transition-in" data-testid={`timeline-transition-in-${clip.id}`} title={clip.locked || track.locked ? '解锁片段或轨道后调整转场' : `转场入 ${transitionIn} 帧`} aria-label="转场入手柄" aria-disabled={clip.locked || track.locked || undefined} onPointerDown={beginTransition('in')} />}
    <span className="timeline-transition-handle timeline-transition-out" data-testid={`timeline-transition-out-${clip.id}`} title={clip.locked || track.locked ? '解锁片段或轨道后调整转场' : `转场出 ${transitionOut} 帧`} aria-label="转场出手柄" aria-disabled={clip.locked || track.locked || undefined} onPointerDown={beginTransition('out')} />
    <span className="timeline-trim-handle timeline-trim-left" aria-hidden="true" onPointerDown={(event) => { event.stopPropagation(); onPointerDown(event, clip, 'trim-left'); }} />
    <span className="timeline-trim-handle timeline-trim-right" aria-hidden="true" onPointerDown={(event) => { event.stopPropagation(); onPointerDown(event, clip, 'trim-right'); }} />
  </div>;
}

function KeyframeLane({clip, timeline, pxPerFrame, onSeek}: {clip: TimelineClip; timeline: Timeline; pxPerFrame: number; onSeek: (frame: number) => void}) {
  const keyframes = clip.color?.keyframes ?? [];
  if (!keyframes.length) return null;
  return <div className="timeline-keyframe-lane" style={{left: clip.start_frame * pxPerFrame, width: Math.max(16, clip.duration_frames * pxPerFrame)}}>
    <span className="timeline-keyframe-label">关键帧</span>
    {keyframes.map((keyframe, index) => <button key={index} type="button" className="timeline-keyframe-dot" style={{left: `${(keyframe.frame / Math.max(1, clip.duration_frames)) * 100}%`}} title={`关键帧 ${keyframe.frame}f · 亮度 ${keyframe.brightness ?? 0}`} aria-label={`关键帧 ${keyframe.frame}`} onClick={(event) => { event.stopPropagation(); onSeek(clip.start_frame + keyframe.frame); }} />)}
  </div>;
}

export function TimelineCanvas({timeline, artifacts, workspace, playhead, onPlayhead, selectedIds, onSelect, tool, onTool, snap, onSnap, rippleFollow, onRippleFollow, onApply, onSplitCaption, onEditTransition, onInsertAt, diff, onToast, audioLevels = {}}: CanvasProps) {
  const cutPairs = useMemo(() => transitionCutPairs(timeline), [timeline]);
  const scrollRef = useRef<HTMLDivElement>(null);
  const innerRef = useRef<HTMLDivElement>(null);
  const [viewport, setViewport] = useState({width: 900, scrollLeft: 0});
  const [view, setView] = useState<{scale: number | null}>({scale: null});
  const pendingAnchor = useRef<{frame: number; pixel: number} | null>(null);
  const [timecodeDraft, setTimecodeDraft] = useState<string | null>(null);
  const [timecodeError, setTimecodeError] = useState(false);
  const [marquee, setMarquee] = useState<Marquee | null>(null);
  const [menu, setMenu] = useState<ContextMenuState | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const [trackMenuOpen, setTrackMenuOpen] = useState(false);
  const [trackHeightPreview, setTrackHeightPreview] = useState<{trackId: string; height: number} | null>(null);
  const [draggedTrackId, setDraggedTrackId] = useState('');
  const [dropTargetId, setDropTargetId] = useState('');
  const [editingTrackId, setEditingTrackId] = useState('');
  const [editingName, setEditingName] = useState('');
  const [volumeDraft, setVolumeDraft] = useState<Record<string, number>>({});
  const [dragPreview, setDragPreview] = useState<ClipDrag | null>(null);
  const dragRef = useRef<DragState | null>(null);
  const dragCleanupRef = useRef<(() => void) | null>(null);
  const trackResizeCleanup = useRef<(() => void) | null>(null);
  useEffect(() => () => { dragCleanupRef.current?.(); trackResizeCleanup.current?.(); dragRef.current = null; }, []);
  const marqueeRef = useRef<{startX: number; startY: number; additive: boolean} | null>(null);
  const fps = timelineFps(timeline.timebase);
  const duration = useMemo(() => timeline.tracks.reduce((end, track) => track.clips.reduce((latest, clip) => Math.max(latest, clipEnd(clip)), end), Math.max(1, timeline.duration_frames)), [timeline]);
  useLayoutEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const measure = () => setViewport((current) => current.width === element.clientWidth ? current : {width: element.clientWidth, scrollLeft: element.scrollLeft});
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  const geometry = useMemo(() => timelineViewportCoordinates(viewport.width, GUTTER, duration, view.scale), [viewport.width, duration, view]);
  const {pxPerFrame, laneWidth, viewportWidth} = geometry;
  const windowStart = Math.max(0, Math.floor(geometry.frameAt(viewport.scrollLeft - 32)));
  const windowEnd = Math.min(duration, Math.ceil(geometry.frameAt(viewport.scrollLeft + viewportWidth + 32)));
  useLayoutEffect(() => {
    const element = scrollRef.current;
    const inner = innerRef.current;
    const anchor = pendingAnchor.current;
    if (!element || !inner || !anchor) return;
    const targetScroll = geometry.scrollFor(anchor.frame, anchor.pixel);
    let retries = 0;
    let animationFrame = requestAnimationFrame(applyAnchor);
    function applyAnchor() {
      if (pendingAnchor.current !== anchor) return;
      // WebView can still report the previous scroll range when the first zoom creates overflow.
      const maxScroll = element!.scrollWidth - element!.clientWidth;
      if (retries < 4 && (Math.abs(inner!.offsetWidth - geometry.contentWidth) > 1 || targetScroll > maxScroll + 1)) {
        retries += 1;
        animationFrame = requestAnimationFrame(applyAnchor);
        return;
      }
      pendingAnchor.current = null;
      element!.scrollLeft = targetScroll;
      const scrollLeft = element!.scrollLeft;
      setViewport(current => current.scrollLeft === scrollLeft ? current : {...current, scrollLeft});
    }
    return () => cancelAnimationFrame(animationFrame);
  }, [geometry]);
  const tickFrames = chooseTick(pxPerFrame, fps);
  const ticks = useMemo(() => {
    const result: number[] = [];
    for (let frame = Math.floor(windowStart / tickFrames) * tickFrames; frame <= windowEnd; frame += tickFrames) result.push(frame);
    return result;
  }, [tickFrames, windowEnd, windowStart]);
  const visibleClips = timeline.tracks.flatMap((track) => track.clips.filter((clip) => clipEnd(clip) >= windowStart && clip.start_frame <= windowEnd));
  const lyricMarkers = useMemo(() => (timeline.markers ?? [])
    .filter((marker) => marker.kind === 'lyric' && Number.isFinite(marker.frame) && (marker.frame ?? 0) >= windowStart && (marker.frame ?? 0) <= windowEnd)
    .sort((left, right) => (left.frame ?? 0) - (right.frame ?? 0)), [timeline.markers, windowEnd, windowStart]);
  const primaryId = selectedIds[0] || '';
  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds]);
  const selectedBounds = useMemo(() => {
    if (!selectedSet.size) return null;
    let start = Infinity, end = 0;
    for (const track of timeline.tracks) for (const clip of track.clips) {
      if (!selectedSet.has(clip.id)) continue;
      start = Math.min(start, clip.start_frame);
      end = Math.max(end, clipEnd(clip));
    }
    return start < end ? {start, end} : null;
  }, [selectedSet, timeline.tracks]);

  function setViewScale(scale: number | null, frame: number, pixel: number) {
    pendingAnchor.current = {frame, pixel};
    setView({scale});
  }
  function zoomBy(factor: number, pointerPixel?: number) {
    const scrollLeft = scrollRef.current?.scrollLeft ?? viewport.scrollLeft;
    const playheadPixel = playhead * pxPerFrame - scrollLeft;
    const pixel = pointerPixel ?? (playheadPixel >= 0 && playheadPixel <= viewportWidth ? playheadPixel : viewportWidth / 2);
    const frame = pointerPixel === undefined ? playhead : geometry.frameAt(scrollLeft + pixel);
    const next = timelineViewportCoordinates(viewport.width, GUTTER, duration, pxPerFrame * factor).pxPerFrame;
    if (next !== pxPerFrame) setViewScale(next === geometry.fitScale ? null : next, frame, pixel);
  }
  function fitSelection() {
    if (!selectedBounds) return;
    const {start, end} = selectedBounds;
    setViewScale(Math.max(1, viewportWidth - 24) / (end - start), (start + end) / 2, viewportWidth / 2);
  }
  function seekAndReveal(frame: number) {
    const element = scrollRef.current;
    if (element) {
      const pixel = frame * pxPerFrame - element.scrollLeft;
      if (pixel < 0 || pixel > viewportWidth - 8) element.scrollLeft = geometry.scrollFor(frame, viewportWidth / 2);
    }
    onPlayhead(frame);
  }
  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    function zoomAtPointer(event: WheelEvent) {
      if (!event.ctrlKey || !event.deltaY || dragRef.current) return;
      const pixel = event.clientX - element!.getBoundingClientRect().left - element!.clientLeft - GUTTER;
      if (pixel < 0 || pixel > viewportWidth) return;
      event.preventDefault();
      zoomBy(event.deltaY < 0 ? 1.25 : 0.8, pixel);
    }
    element.addEventListener('wheel', zoomAtPointer, {passive: false});
    return () => element.removeEventListener('wheel', zoomAtPointer);
  }, [geometry, playhead, viewport.scrollLeft]);

  function nextTrackID(kind: 'video' | 'audio' | 'subtitle') {
    const prefix = kind === 'video' ? 'V' : kind === 'audio' ? 'A' : 'S';
    const used = new Set(timeline.tracks.map((track) => track.id));
    let index = 1;
    while (used.has(prefix + index)) index += 1;
    return prefix + index;
  }
  function addTrack(kind: 'video' | 'audio' | 'subtitle') {
    void onApply([{op: 'add_track', track_id: nextTrackID(kind), track_kind: kind}]);
  }
  function setTrackState(track: TimelineTrack, patch: {muted?: boolean; locked?: boolean; solo?: boolean; name?: string; color?: string; volume_db?: number}) {
    const command: Record<string, unknown> = {op: 'set_track_state', track_id: track.id};
    if (patch.muted !== undefined) command.muted = patch.muted;
    if (patch.locked !== undefined) command.locked = patch.locked;
    if (patch.solo !== undefined) command.solo = patch.solo;
    if (patch.name !== undefined) command.track_name = patch.name;
    if (patch.color !== undefined) command.track_color = patch.color;
    if (patch.volume_db !== undefined) command.track_volume_db = patch.volume_db;
    void onApply([command]);
  }
  function commitVolume(track: TimelineTrack) {
    const draft = volumeDraft[track.id];
    if (draft === undefined) return;
    setTrackState(track, {volume_db: draft});
    setVolumeDraft((current) => { const next = {...current}; delete next[track.id]; return next; });
  }
  function defaultTrackColor(kind: string) {
    return kind === 'audio' ? '#7fb898' : kind === 'subtitle' ? '#d8b978' : '#91b7a0';
  }
  function commitTrackName(track: TimelineTrack) {
    const name = editingName.trim();
    setEditingTrackId('');
    if (!name || name === (track.name || track.id)) return;
    setTrackState(track, {name});
  }
  function dropTrack(target: TimelineTrack) {
    const sourceId = draggedTrackId;
    setDraggedTrackId('');
    setDropTargetId('');
    if (!sourceId || sourceId === target.id) return;
    const source = timeline.tracks.find((track) => track.id === sourceId);
    if (!source || source.kind !== target.kind) return;
    const sameKind = timeline.tracks.filter((track) => track.kind === target.kind);
    const targetIndex = sameKind.findIndex((track) => track.id === target.id);
    if (targetIndex >= 0) void onApply([{op: 'reorder_track', track_id: sourceId, target_index: targetIndex}]);
  }
  function removeTrack(track: TimelineTrack) {
    void onApply([{op: 'remove_track', track_id: track.id}]);
  }
  function beginTrackResize(event: React.PointerEvent, track: TimelineTrack, currentHeight: number) {
    event.preventDefault();
    event.stopPropagation();
    if (event.button !== 0) return;
    trackResizeCleanup.current?.();
    const startY = event.clientY;
    let nextHeight = currentHeight;
    const clear = () => { trackResizeCleanup.current = null; setTrackHeightPreview(null); };
    trackResizeCleanup.current = bindPointerGesture({target: event.currentTarget as HTMLElement, pointerId: event.pointerId, kind: 'track-resize',
      move: moveEvent => {
        nextHeight = clamp(Math.round(currentHeight + moveEvent.clientY - startY), 28, 160);
        setTrackHeightPreview({trackId: track.id, height: nextHeight});
      }, cancel: clear,
      commit: () => { clear(); if (nextHeight !== currentHeight) void onApply([{op: 'set_track_height', track_id: track.id, height: nextHeight}]); },
    });
  }
  function applyDensity(density: 'compact' | 'standard' | 'high') {
    const sizes = density === 'compact' ? {video: 44, audio: 46, subtitle: 38} : density === 'high' ? {video: 72, audio: 72, subtitle: 58} : {video: 54, audio: 56, subtitle: 46};
    void onApply(timeline.tracks.map((track) => ({op: 'set_track_height', track_id: track.id, height: sizes[track.kind as keyof typeof sizes] ?? 48})));
  }
  function positionAtClientX(clientX: number) {
    const rect = innerRef.current?.getBoundingClientRect();
    if (!rect) return 0;
    return geometry.frameAt(clientX - rect.left - GUTTER);
  }
  function frameAtClientX(clientX: number) {
    return Math.round(positionAtClientX(clientX));
  }
  function snapTargets(ignored?: ReadonlySet<string>) {
    const targets = [0, playhead];
    for (const track of timeline.tracks) for (const clip of track.clips) {
      if (!ignored?.has(clip.id)) targets.push(clip.start_frame, clipEnd(clip));
    }
    return targets;
  }
  function dropMedia(event: React.DragEvent, trackId: string) {
    event.preventDefault();
    const artifactId = event.dataTransfer.getData('application/x-himind-artifact');
    if (!artifactId) return;
    const position = positionAtClientX(event.clientX);
    const frame = snap ? snapTimelineDelta(position, pxPerFrame, [0], snapTargets(), 0) : Math.round(position);
    onInsertAt?.(trackId, frame, artifactId);
  }
  function splitClipAtFrame(clip: TimelineClip, frame: number) {
    const plan = planClipSplit(timeline, clip.id, frame);
    const track = timeline.tracks.find(track => track.id === clip.track_id);
    if (plan.command && track?.kind === 'subtitle' && track.role !== 'text') onSplitCaption?.(clip.id, frame);
    else if (plan.command) void onApply([plan.command]);
    else onToast?.(plan.reason);
  }
  function beginClipPointer(event: React.PointerEvent, clip: TimelineClip, mode: DragState['mode']) {
    if (event.button !== 0) return;
    event.preventDefault();
    if (tool === 'blade') {
      const at = frameAtClientX(event.clientX);
      splitClipAtFrame(clip, at);
      return;
    }
    if ((tool === 'trim' || tool === 'ripple') && mode === 'move') mode = 'trim-right';
    if (event.shiftKey || event.metaKey || event.ctrlKey) {
      const next = selectedSet.has(clip.id) ? selectedIds.filter((id) => id !== clip.id) : [...selectedIds, clip.id];
      onSelect(next, next.includes(clip.id) ? clip.id : next[0]);
      return;
    }
    const keepSelection = mode === 'move' && selectedSet.has(clip.id) && selectedIds.length > 1;
    if (!keepSelection) onSelect([clip.id], clip.id);
    const track = timeline.tracks.find((item) => item.id === clip.track_id);
    const moveIds = new Set(keepSelection ? selectedIds : [clip.id]);
    let earliest = clip.start_frame;
    let locked = clip.locked || track?.locked || (tool === 'ripple' && track?.clips.some((item) => item.id !== clip.id && item.start_frame >= clipEnd(clip) && item.locked));
    if (mode === 'move') {
      const groups = new Set<string>();
      for (const lane of timeline.tracks) for (const item of lane.clips) {
        if (moveIds.has(item.id) && item.linked_group) groups.add(item.linked_group);
      }
      for (const lane of timeline.tracks) for (const item of lane.clips) {
        if (!moveIds.has(item.id) && !(item.linked_group && groups.has(item.linked_group))) continue;
        moveIds.add(item.id);
        earliest = Math.min(earliest, item.start_frame);
        locked ||= lane.locked || item.locked;
      }
    }
    const moveEdges = [clip.start_frame, clipEnd(clip)];
    const moveTargets = snap && mode === 'move' && !locked ? snapTargets(moveIds) : [];
    dragCleanupRef.current?.();
    const state: DragState = {clipId: clip.id, trackId: clip.track_id, mode, startX: event.clientX, originalStart: clip.start_frame, originalDuration: clip.duration_frames, delta: 0, ripple: tool === 'ripple', moveIds};
    const startScroll = scrollRef.current?.scrollLeft ?? 0;
    let started = false;
    dragRef.current = state;
    const clear = () => { dragCleanupRef.current = null; dragRef.current = null; setDragPreview(null); };
    dragCleanupRef.current = bindPointerGesture({target: event.currentTarget as HTMLElement, pointerId: event.pointerId, kind: 'clip-drag', move: moveEvent => {
      const current = dragRef.current;
      if (!current) return;
      const movement = moveEvent.clientX - current.startX + (scrollRef.current?.scrollLeft ?? startScroll) - startScroll;
      if (!started && Math.abs(movement) < 4) return;
      if (!started && locked) onToast?.('操作会影响已锁定片段，请先解锁。');
      started = true;
      if (locked) return;
      const rawDelta = movement / pxPerFrame;
      let delta = Math.round(rawDelta);
      if (current.mode === 'move') delta = snapTimelineDelta(rawDelta, pxPerFrame, moveEdges, moveTargets, -earliest);
      if (current.mode === 'trim-left') delta = clamp(delta, -current.originalStart, current.originalDuration - 1);
      if (current.mode === 'trim-right') delta = clamp(delta, 1 - current.originalDuration, Math.max(1, duration - clipEnd(clip)));
      current.delta = delta;
      setDragPreview({...current});
    }, cancel: clear, commit: () => {
      const current = dragRef.current;
      clear();
      if (!started && keepSelection) onSelect([clip.id], clip.id);
      if (!current || current.delta === 0) return;
      if (current.mode === 'move') void onApply([{op: 'move', track_id: current.trackId, clip_id: current.clipId, clip_ids: [...moveIds], at_frame: current.originalStart + current.delta}]);
      else void onApply([{op: 'trim_edge', track_id: current.trackId, clip_id: current.clipId, edge: current.mode === 'trim-left' ? 'left' : 'right', delta_frames: current.delta, ripple: current.ripple}]);
    }});
  }
  function beginMarquee(event: React.PointerEvent) {
    if (event.button !== 0 || tool !== 'select') return;
    const additive = event.shiftKey || event.metaKey || event.ctrlKey;
    marqueeRef.current = {startX: event.clientX, startY: event.clientY, additive};
    setMarquee({x: event.clientX, y: event.clientY, width: 0, height: 0});
    const move = (moveEvent: PointerEvent) => {
      const start = marqueeRef.current;
      if (!start) return;
      setMarquee(normalizeRect(start.startX, start.startY, moveEvent.clientX, moveEvent.clientY));
    };
    const up = (upEvent: PointerEvent) => {
      const start = marqueeRef.current;
      marqueeRef.current = null;
      setMarquee(null);
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
      if (!start) return;
      const rect = normalizeRect(start.startX, start.startY, upEvent.clientX, upEvent.clientY);
      if (rect.width < 4 && rect.height < 4) { onPlayhead(frameAtClientX(upEvent.clientX)); return; }
      const found: string[] = [];
      document.querySelectorAll('[data-timeline-clip]').forEach((element) => {
        const box = element.getBoundingClientRect();
        if (box.right >= rect.x && box.left <= rect.x + rect.width && box.bottom >= rect.y && box.top <= rect.y + rect.height) found.push(element.getAttribute('data-timeline-clip') || '');
      });
      const ids = found.filter(Boolean);
      onSelect(start.additive ? Array.from(new Set([...selectedIds, ...ids])) : ids, ids[0]);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
  }
  function beginRuler(event: React.PointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    const seek = (clientX: number) => onPlayhead(frameAtClientX(clientX));
    seek(event.clientX);
    const move = (moveEvent: PointerEvent) => seek(moveEvent.clientX);
    const up = () => { window.removeEventListener('pointermove', move); window.removeEventListener('pointerup', up); };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
  }
  useLayoutEffect(() => {
    const element = menuRef.current;
    if (!menu || !element) return;
    const rect = element.getBoundingClientRect();
    const point = fixedOverlayPoint(menu.x, menu.y, rect.width, rect.height);
    element.style.left = `${point.left}px`;
    element.style.top = `${point.top}px`;
  }, [menu]);
  useEffect(() => {
    const close = () => setMenu(null);
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') setMenu(null); };
    window.addEventListener('pointerdown', close);
    window.addEventListener('keydown', escape);
    window.addEventListener('resize', close);
    window.addEventListener('blur', close);
    return () => { window.removeEventListener('pointerdown', close); window.removeEventListener('keydown', escape); window.removeEventListener('resize', close); window.removeEventListener('blur', close); };
  }, []);
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      const target = event.target as HTMLElement | null;
      if (event.defaultPrevented || event.isComposing || document.querySelector('dialog[open], [role="dialog"], [role="menu"]') || timelineShortcutFocus(target) === 'blocked') return;
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      const key = event.key.toLowerCase();
      if (key === 'v') { event.preventDefault(); onTool('select'); }
      else if (key === 'c') { event.preventDefault(); onTool('blade'); }
      else if (key === 't') { event.preventDefault(); onTool('trim'); }
      else if (key === 'r') { event.preventDefault(); onTool('ripple'); }
      else if (key === '+' || key === '=') { event.preventDefault(); zoomBy(1.25); }
      else if (key === '-') { event.preventDefault(); zoomBy(0.8); }
      else if (key === 'f') { event.preventDefault(); if (event.shiftKey) fitSelection(); else setViewScale(null, 0, 0); }
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onTool, geometry, playhead, selectedBounds, viewport.scrollLeft]);
  const topLine = GUTTER + playhead * pxPerFrame;
  const menuClip = menu?.clip;
  const menuCut = cutPairs.find(pair => pair.right.id === menuClip?.id);
  const menuIds = menuClip ? selectedIds.includes(menuClip.id) ? selectedIds : [menuClip.id] : [];
  const menuDelete = planClipDelete(timeline, menuIds);
  const menuRippleDelete = planClipDelete(timeline, menuIds, true, rippleFollow);
  function deleteFromMenu(ripple = false) {
    const plan = planClipDelete(timeline, menuIds, ripple, rippleFollow);
    setMenu(null);
    if (plan.commands.length) void onApply(plan.commands); else onToast?.(plan.reason);
  }
  return <div className="timeline-canvas" data-tool={tool} data-testid="timeline-canvas" style={{'--timeline-gutter': `${GUTTER}px`} as React.CSSProperties}>
    <div className="timeline-canvas-toolbar">
      <div className="timeline-tool-group" role="toolbar" aria-label="时间轴工具">
        {([['select', '选择', MousePointer2, 'V'], ['blade', '刀片', Scissors, 'C'], ['trim', '修剪', SlidersHorizontal, 'T'], ['ripple', '波纹', Sparkles, 'R']] as const).map(([value, label, Icon, shortcut]) => <button key={value} type="button" className="timeline-tool" data-active={tool === value} aria-pressed={tool === value} data-testid={`timeline-tool-${value}`} onClick={() => onTool(value)} title={value === 'ripple' ? '同轨波纹修剪：拖动片头或片尾，后续片段跟随；其他轨道不联动（R）' : `${label} (${shortcut})`} aria-label={label}><Icon size={13} /><span>{label}</span><kbd>{shortcut}</kbd></button>)}
      </div>
      <div className="timeline-tool-spacer" />
      <button type="button" className="timeline-tool" data-active={snap} aria-pressed={snap} onClick={() => onSnap(!snap)} title="吸附 (N)"><Magnet size={13} /><span>吸附</span></button>
      <button type="button" className="timeline-tool" data-testid="timeline-ripple-follow" data-active={rippleFollow} aria-pressed={rippleFollow} aria-label="字幕和音效跟随波纹删除" onClick={() => onRippleFollow(!rippleFollow)} title={rippleFollowScope}><Link2 size={13} /><span>字幕和音效跟随</span></button>
      <button type="button" className="timeline-tool" onClick={() => zoomBy(0.8)} title="缩小 (-)" aria-label="缩小" disabled={pxPerFrame === geometry.fitScale}><ZoomOut size={13} /></button>
      <button type="button" className="timeline-tool" onClick={() => zoomBy(1.25)} title="放大 (+)" aria-label="放大"><ZoomIn size={13} /></button>
      <button type="button" className="timeline-tool" onClick={() => setViewScale(null, 0, 0)} title="适应全片 (F)" aria-label="适应全片"><Maximize2 size={13} /></button>
      <button type="button" className="timeline-tool" onClick={fitSelection} title="适应选区 (Shift+F)" aria-label="适应选区" disabled={!selectedBounds}><Focus size={13} /></button>
      <input className="timeline-jump-timecode" data-testid="timeline-jump-timecode" aria-label="跳转到时码" aria-invalid={timecodeError || undefined} title="跳转到时码（小时:分钟:秒:帧）" spellCheck={false} value={timecodeDraft ?? timecode(playhead, fps)} onFocus={event => event.currentTarget.select()} onChange={event => {setTimecodeError(false); setTimecodeDraft(event.target.value);}} onBlur={() => {setTimecodeDraft(null); setTimecodeError(false);}} onKeyDown={event => {
        if (event.key === 'Escape') { event.currentTarget.blur(); return; }
        if (event.key !== 'Enter') return;
        event.preventDefault();
        const frame = timelineFrameFromTimecode(event.currentTarget.value, fps);
        if (frame === null || frame > duration) {setTimecodeError(true); onToast?.(`请输入有效时码（00:00:00:00 至 ${timecode(duration, fps)}）。`); return;}
        seekAndReveal(frame);
        event.currentTarget.blur();
      }} />
      <span className="timeline-canvas-stats">{visibleClips.length}/{timeline.tracks.reduce((sum, track) => sum + track.clips.length, 0)} 个片段</span>
    </div>
    <div className="timeline-canvas-scroll" ref={scrollRef} onScroll={(event) => { const scrollLeft = event.currentTarget.scrollLeft; setViewport((current) => ({...current, scrollLeft})); }}>
      <div className="timeline-canvas-inner" ref={innerRef} style={{width: geometry.contentWidth, minHeight: '100%'}} onPointerDown={(event) => { if (event.target === event.currentTarget) beginMarquee(event); }}>
        <div className="timeline-canvas-ruler-row" data-testid="timeline-ruler-row">
          <div className="timeline-canvas-gutter"><span>轨道</span><button type="button" className="timeline-track-add" data-testid="timeline-track-add" title="添加轨道" aria-label="添加轨道" onClick={() => setTrackMenuOpen((value) => !value)}><Plus size={11} /></button></div>
          <div className="timeline-canvas-ruler" style={{width: laneWidth}} onPointerDown={beginRuler} role="slider" aria-label="播放头" aria-valuemin={0} aria-valuemax={duration} aria-valuenow={playhead} aria-valuetext={timecode(playhead, fps)} tabIndex={0} onKeyDown={event => {
            if (event.target !== event.currentTarget) return;
            const frame = {Home: 0, End: duration, ArrowLeft: playhead - 1, ArrowRight: playhead + 1}[event.key];
            if (frame === undefined) return;
            event.preventDefault();
            event.stopPropagation();
            seekAndReveal(clamp(frame, 0, duration));
          }}>
            {ticks.map((frame) => <span key={frame} className="timeline-canvas-tick" style={{left: frame * pxPerFrame}}>{rulerLabel(frame, fps)}</span>)}
            {lyricMarkers.map((marker, index) => <button key={marker.id || `lyric-${index}`} type="button" className="timeline-lyric-marker" style={{left: (marker.frame ?? 0) * pxPerFrame}} title={`歌词 ${timecode(marker.frame ?? 0, fps)} · ${marker.label || ''}`} aria-label={`跳到歌词 ${marker.label || index + 1}`} onPointerDown={(event) => event.stopPropagation()} onClick={(event) => { event.stopPropagation(); onPlayhead(marker.frame ?? 0); }}><span>{marker.label || `歌词 ${index + 1}`}</span></button>)}
            <span className="timeline-canvas-playhead-handle" data-testid="timeline-playhead-handle" style={{left: playhead * pxPerFrame}} title={timecode(playhead, fps)} />
          </div>
        </div>
        {timeline.tracks.map((track) => {
          const defaultHeight = ROW_HEIGHT[track.kind] ?? 50;
          const rowHeight = trackHeightPreview?.trackId === track.id ? trackHeightPreview.height : (track.height || defaultHeight);
          return <div key={track.id} className="timeline-canvas-track" data-track-id={track.id} data-kind={track.kind} data-muted={track.muted} data-drop-target={dropTargetId === track.id} style={{height: rowHeight}}>
            <div className="timeline-canvas-track-head" data-kind={track.kind} data-muted={track.muted} data-locked={track.locked} data-drop-target={dropTargetId === track.id} onContextMenu={(event) => { event.preventDefault(); event.stopPropagation(); setMenu({x: event.clientX, y: event.clientY, track, frame: playhead}); }} onDragOver={(event) => { if (!draggedTrackId) return; const source = timeline.tracks.find((item) => item.id === draggedTrackId); if (!source || source.kind !== track.kind) return; event.preventDefault(); event.dataTransfer.dropEffect = 'move'; setDropTargetId(track.id); }} onDragLeave={() => { if (dropTargetId === track.id) setDropTargetId(''); }} onDrop={(event) => { event.preventDefault(); dropTrack(track); }}>
              <span className="timeline-track-grip" draggable title="拖动排序" onDragStart={(event) => { setDraggedTrackId(track.id); event.dataTransfer.effectAllowed = 'move'; event.dataTransfer.setData('text/plain', track.id); }} onDragEnd={() => { setDraggedTrackId(''); setDropTargetId(''); }}><GripVertical size={11} /></span>
              <label className="timeline-track-color" style={{background: track.color || defaultTrackColor(track.kind)}} title="轨道颜色">
                <input type="color" value={track.color || defaultTrackColor(track.kind)} onChange={(event) => setTrackState(track, {color: event.target.value})} aria-label="轨道颜色" />
              </label>
              <div className="timeline-track-main">
                {editingTrackId === track.id ? <input className="timeline-track-name-input" aria-label="轨道名称" autoFocus value={editingName} onChange={(event) => setEditingName(event.target.value)} onBlur={() => commitTrackName(track)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); commitTrackName(track); } else if (event.key === 'Escape') { setEditingTrackId(''); } }} /> : <span className="timeline-track-name" title={`${track.name || track.id}（双击重命名）`} onDoubleClick={() => { setEditingTrackId(track.id); setEditingName(track.name || track.id); }}>{track.name || (track.role === 'text' ? '文本轨道' : track.id)}</span>}
                {track.kind === 'audio' ? <div className="timeline-track-volume-row" title={`轨道音量 ${volumeDraft[track.id] ?? track.volume_db ?? 0} dB`}>
                  <input type="range" min={-60} max={12} step={1} value={volumeDraft[track.id] ?? track.volume_db ?? 0} onChange={(event) => setVolumeDraft((current) => ({...current, [track.id]: Number(event.target.value)}))} onPointerUp={() => commitVolume(track)} onBlur={() => commitVolume(track)} onKeyUp={() => commitVolume(track)} aria-label="轨道音量" />
                  <span>{volumeDraft[track.id] ?? track.volume_db ?? 0}</span>
                </div> : null}
                <span className="timeline-track-kind">{roleLabel(track.role)}{track.kind === 'audio' && track.volume_db ? <em className="timeline-track-gain">{track.volume_db > 0 ? '+' : ''}{track.volume_db}dB</em> : null}</span>
              </div>
              {track.kind === 'audio' ? <span className="timeline-track-meter" title={`电平 ${Math.round((audioLevels[track.id] ?? 0) * 100)}%`}><span style={{height: `${Math.max(2, Math.round((audioLevels[track.id] ?? 0) * 100))}%`}} /></span> : null}
              <div className="timeline-track-controls" role="group" aria-label={(track.name || track.id) + '轨道操作'}>
                <button type="button" className="timeline-track-btn" data-active={track.muted} title={track.kind === 'audio' ? (track.muted ? '取消静音' : '静音轨道') : (track.muted ? '显示轨道' : '隐藏轨道')} aria-label={track.kind === 'audio' ? '静音轨道' : '隐藏轨道'} aria-pressed={Boolean(track.muted)} onClick={() => setTrackState(track, {muted: !track.muted})}>{track.kind === 'audio' ? (track.muted ? <VolumeX size={11} /> : <Volume2 size={11} />) : (track.muted ? <EyeOff size={11} /> : <Eye size={11} />)}</button>
                {track.kind === 'audio' ? <button type="button" className="timeline-track-btn timeline-track-btn-solo" data-active={track.solo} title={track.solo ? '取消独奏（独奏覆盖静音）' : '独奏（覆盖静音）'} aria-label="独奏轨道" aria-pressed={Boolean(track.solo)} onClick={() => setTrackState(track, {solo: !track.solo})}>S</button> : null}
                <button type="button" className="timeline-track-btn" data-active={track.locked} title={track.locked ? '解锁轨道' : '锁定轨道'} aria-label="锁定轨道" aria-pressed={Boolean(track.locked)} onClick={() => setTrackState(track, {locked: !track.locked})}>{track.locked ? <Lock size={11} /> : <Unlock size={11} />}</button>
              </div>
              <span className="timeline-track-resize" title="拖动调整轨道高度" onPointerDown={(event) => beginTrackResize(event, track, rowHeight)} />
            </div>
            <div className="timeline-canvas-lane" style={{left: GUTTER, width: laneWidth}} onPointerDown={beginMarquee} onContextMenu={(event) => { event.preventDefault(); setMenu({x: event.clientX, y: event.clientY, track, frame: frameAtClientX(event.clientX)}); }} onDragOver={(event) => { event.preventDefault(); event.dataTransfer.dropEffect = 'copy'; }} onDrop={(event) => dropMedia(event, track.id)}>
              {track.clips.filter((clip) => clipEnd(clip) >= windowStart && clip.start_frame <= windowEnd).map((clip) => <ClipView key={clip.id} clip={clip} track={track} timeline={timeline} artifacts={artifacts} workspace={workspace} pxPerFrame={pxPerFrame} selected={selectedSet.has(clip.id)} primary={primaryId === clip.id} diff={diff} dragPreview={dragPreview} onPointerDown={beginClipPointer} onSelect={onSelect} onContextMenu={(event, target) => { if (!selectedIds.includes(target.id)) onSelect([target.id], target.id); setMenu({x: event.clientX, y: event.clientY, clip: target, track, frame: frameAtClientX(event.clientX)}); }} onTransition={(edge, frames) => {
                const transition = frames > 0 ? {type: 'fade', duration_frames: frames} : undefined;
                const patch = edge === 'in' ? {transition_in: transition} : {transition_out: transition};
                void onApply([{op: 'update_clip', track_id: clip.track_id, clip_id: clip.id, clip: {...clip, ...patch}}]);
              }} onSeek={onPlayhead} />)}
              {onEditTransition && cutPairs.filter(pair => pair.track.id === track.id && pair.right.start_frame >= windowStart && pair.right.start_frame <= windowEnd).map(({left, right}) => {
                const edge = right.transition_in;
                const active = Boolean(edge && (!edge.alignment || edge.from_clip_id === left.id));
                if (!active && !selectedSet.has(right.id) && !selectedSet.has(left.id)) return null;
                const {before, after} = transitionWindow(active ? edge?.duration_frames ?? 0 : 0, edge?.alignment);
                const label = `${active ? transitionEffect(edge?.type ?? '').label : '添加转场'} · ${timecode(right.start_frame, fps)}`;
                return <div className="timeline-cut-transition-marker" key={right.id} style={{left: right.start_frame * pxPerFrame}} data-active={active}>
                  {active && <span aria-hidden="true" style={{left: -before * pxPerFrame, width: (before + after) * pxPerFrame}} />}
                  <button type="button" title={label} aria-label={label} disabled={track.locked || left.locked || right.locked} onPointerDown={event => event.stopPropagation()} onClick={() => onEditTransition(right.id)} onContextMenu={event => {event.preventDefault(); event.stopPropagation(); setMenu({x: event.clientX, y: event.clientY, clip: right, track, frame: right.start_frame});}}><Sparkles size={13} /></button>
                </div>;
              })}
              {selectedIds.map((id) => { const clip = track.clips.find((item) => item.id === id); return clip ? <KeyframeLane key={`kf-${id}`} clip={clip} timeline={timeline} pxPerFrame={pxPerFrame} onSeek={onPlayhead} /> : null; })}
              {selectedIds.length === 1 ? track.clips.filter((clip) => clip.id === selectedIds[0]).map((clip) => { const bounds = previewClipBounds(clip, dragPreview); return <span key={clip.id} className="timeline-selection-band" style={{left: bounds.start * pxPerFrame, width: Math.max(12, bounds.duration * pxPerFrame)}} />; }) : null}
            </div>
          </div>;
        })}
        <div className="timeline-canvas-playhead" data-testid="timeline-playhead-line" style={{left: topLine}} aria-hidden="true" />
        {marquee ? <div className="timeline-marquee" style={{left: marquee.x - (innerRef.current?.getBoundingClientRect().left || 0), top: marquee.y - (innerRef.current?.getBoundingClientRect().top || 0), width: marquee.width, height: marquee.height}} /> : null}
      </div>
    </div>
    {trackMenuOpen ? <div className="timeline-track-menu" role="menu" aria-label="添加轨道">
      <button type="button" role="menuitem" onClick={() => { setTrackMenuOpen(false); addTrack('video'); }}>视频轨 V</button>
      <button type="button" role="menuitem" onClick={() => { setTrackMenuOpen(false); addTrack('audio'); }}>音频轨 A</button>
      <button type="button" role="menuitem" onClick={() => { setTrackMenuOpen(false); addTrack('subtitle'); }}>字幕轨 S</button>
      <div className="timeline-track-menu-sep" />
      <button type="button" role="menuitem" onClick={() => { setTrackMenuOpen(false); applyDensity('compact'); }}>紧凑高度</button>
      <button type="button" role="menuitem" onClick={() => { setTrackMenuOpen(false); applyDensity('standard'); }}>标准高度</button>
      <button type="button" role="menuitem" onClick={() => { setTrackMenuOpen(false); applyDensity('high'); }}>高轨道</button>
    </div> : null}
    {menu ? <div ref={menuRef} className="timeline-context-menu" data-testid="timeline-context-menu" style={{left: menu.x, top: menu.y}} onPointerDown={(event) => event.stopPropagation()} role="menu" aria-label="时间轴操作">
      <div className="timeline-context-title">{menuClip ? friendlyClipName(menuClip.id, artifacts.find((item) => item.artifact_id === menuClip.media_id)?.kind, Math.max(0, timeline.tracks.flatMap((item) => item.clips).findIndex((item) => item.id === menuClip.id)), artifacts.find((item) => item.artifact_id === menuClip.media_id)?.title) : menu.track ? `${menu.track.name || roleLabel(menu.track.role)} · ${timecode(menu.frame, fps)}` : '时间轴'}</div>
      {menuClip ? <>
        {menuCut && onEditTransition && <button type="button" role="menuitem" disabled={menuCut.track.locked || menuCut.left.locked || menuCut.right.locked} onClick={() => {setMenu(null); onEditTransition(menuCut.right.id);}}>编辑转场…</button>}
        <button type="button" role="menuitem" disabled={!planClipSplit(timeline, menuClip.id, playhead).command} title={planClipSplit(timeline, menuClip.id, playhead).reason || '在播放头分割当前片段'} onClick={() => { setMenu(null); splitClipAtFrame(menuClip, playhead); }}>在播放头分割</button>
        <button type="button" role="menuitem" disabled={!menuDelete.commands.length} title={menuDelete.reason || '删除所选片段，保留空隙（Delete）'} onClick={() => deleteFromMenu()}>删除（留空）</button>
        <button type="button" role="menuitem" disabled={!menuRippleDelete.commands.length} title={menuRippleDelete.reason || `波纹删除（Shift+Delete）：${menuRippleDelete.commands[0]?.ripple_follow ? rippleFollowScope : rippleDeleteScope}`} onClick={() => deleteFromMenu(true)}>波纹删除</button>
        <div className="timeline-context-sep" />
        <button type="button" role="menuitem" onClick={() => { setMenu(null); void onApply([{op: 'retime', track_id: menuClip.track_id, clip_id: menuClip.id, speed: 0.5, ripple: true}]); }}>变速 0.5×</button>
        <button type="button" role="menuitem" onClick={() => { setMenu(null); void onApply([{op: 'retime', track_id: menuClip.track_id, clip_id: menuClip.id, speed: 1, ripple: true}]); }}>恢复 1×</button>
        <button type="button" role="menuitem" onClick={() => { setMenu(null); void onApply([{op: 'retime', track_id: menuClip.track_id, clip_id: menuClip.id, speed: 2, ripple: true}]); }}>变速 2×</button>
        <div className="timeline-context-sep" />
        <button type="button" role="menuitem" onClick={() => { setMenu(null); void onApply([{op: 'link', clip_ids: selectedIds.length ? selectedIds : [menuClip.id], linked_group: 'av-' + Date.now()}]); }}>联动所选 A/V</button>
        <button type="button" role="menuitem" onClick={() => { setMenu(null); void onApply([{op: 'unlink', clip_ids: selectedIds.length ? selectedIds : [menuClip.id]}]); }}>解除联动</button>
      </> : menu.track ? <>
        <button type="button" role="menuitem" onClick={() => { setMenu(null); setTrackState(menu.track!, {muted: !menu.track!.muted}); }}>{menu.track.muted ? '显示 / 取消静音' : '隐藏 / 静音轨道'}</button>
        <button type="button" role="menuitem" onClick={() => { setMenu(null); setTrackState(menu.track!, {locked: !menu.track!.locked}); }}>{menu.track.locked ? '解锁轨道' : '锁定轨道'}</button>
        <button type="button" role="menuitem" onClick={() => { setMenu(null); void onApply([{op: 'set_track_height', track_id: menu.track!.id, height: 0}]); }}>重置轨道高度</button>
        <div className="timeline-context-sep" />
        <button type="button" role="menuitem" onClick={() => { setMenu(null); onInsertAt?.(menu.track!.id, menu.frame); }}>在播放头插入素材</button>
        <button type="button" role="menuitem" disabled={menu.track.clips.length > 0} title={menu.track.clips.length > 0 ? '仅空轨道可删除' : '删除空轨道'} onClick={() => { setMenu(null); removeTrack(menu.track!); }}>删除空轨道</button>
      </> : null}
    </div> : null}
  </div>;
}

function normalizeRect(x1: number, y1: number, x2: number, y2: number): Marquee {
  return {x: Math.min(x1, x2), y: Math.min(y1, y2), width: Math.abs(x2 - x1), height: Math.abs(y2 - y1)};
}
