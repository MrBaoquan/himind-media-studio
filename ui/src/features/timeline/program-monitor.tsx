import {timelineFps, timelineTimecode as timecode, clipPlaybackRate, clipSourceTime, syncPreviewMedia} from './playback-clock';
import {useCallback, useEffect, useMemo, useRef, useState, type CSSProperties} from 'react';
import {Captions, Focus, Monitor, Maximize2, Minimize2, Pause, Play, ScanLine, Shield, SkipBack, SkipForward} from 'lucide-react';
import type {Artifact, Timeline, TimelineClip, TimelineMediaRef, TimelineTrack, TimelineTextStyle, TimelineTransform} from './types';
import {useArtifactBlob, usePreviewBlob, usePersistentState} from './hooks';
import {UserError} from '../../components/ui';
import {friendlyMediaLabel} from '../../utils/userFacing';
import {monitorObjectPosition, monitorPrimaryTransform, monitorOverlayGeometry, monitorOverlayTransform} from './monitor-framing';
import {MonitorTextLayer} from './monitor-text-layer';
import {MonitorCaptionLayer} from './monitor-caption-layer';
import {MonitorSafeArea} from './monitor-safe-area';
import {supportsDouyin} from './douyin-safe-area';
import {SafeTextAction} from './safe-text-action';
import {MonitorPictureLayer, type PicturePreview} from './monitor-picture-layer';
import {hasTimelineCaptions} from './caption-layout';
import {useFrameVerification} from './use-frame-verification';
import {RangePreviewDialog} from './range-preview-dialog';
import {activeClipAt, monitorBuffersAt, monitorPictureStatus, type PictureStatus} from './monitor-pictures';


export {activeClipAt} from './monitor-pictures';

type BufferStatus = PictureStatus;

function clipMediaKind(clip: TimelineClip | undefined, artifact: Artifact | undefined, mediaRef: TimelineMediaRef | undefined) {
  if (mediaRef?.kind === 'image' || artifact?.kind?.startsWith('image/')) return 'image/png';
  if (mediaRef?.kind === 'video' || artifact?.kind?.startsWith('video/')) return 'video/mp4';
  return artifact?.kind ?? '';
}

function VideoBuffer({workspace, clip, artifact, mediaRef, proxyPath, originalSizeHint, active, playing, playhead, fps, onStatus, onSize, retryKey, canvas, primary}: {
  workspace: string;
  clip: TimelineClip;
  artifact?: Artifact;
  mediaRef?: TimelineMediaRef;
  proxyPath: string;
  originalSizeHint?: {width: number; height: number};
  active: boolean;
  playing: boolean;
  playhead: number;
  fps: number;
  onStatus: (id: string, status: BufferStatus) => void;
  onSize: (id: string, size: {width: number; height: number}) => void;
  retryKey: number;
  canvas: {width: number; height: number};
  primary: boolean;
}) {
  const mediaKind = clipMediaKind(clip, artifact, mediaRef);
  const isImage = mediaKind.startsWith('image/');
  const [sourceSize, setSourceSize] = useState({width: mediaRef?.width || 0, height: mediaRef?.height || 0});
  const [playbackError, setPlaybackError] = useState('');
  const [ready, setReady] = useState(false);
  const proxyBlob = usePreviewBlob(workspace, proxyPath, Boolean(proxyPath), mediaKind, retryKey);
  const artifactBlob = useArtifactBlob(
    workspace,
    artifact?.artifact_id,
    Boolean(artifact?.ready && (!proxyPath || proxyBlob.error)),
    mediaKind,
    retryKey,
  );
  const url = proxyBlob.url || artifactBlob.url;
  const usingProxy = Boolean(proxyBlob.url && proxyPath !== mediaRef?.uri && proxyPath !== artifact?.path);
  const loading = !url && (proxyBlob.loading || artifactBlob.loading || Boolean(proxyPath));
  const error = playbackError || (!url ? artifactBlob.error || (!artifactBlob.loading ? proxyBlob.error : '') : '');
  const originalSize = originalSizeHint ?? (ready && !usingProxy ? sourceSize :
    {width: mediaRef?.width || 0, height: mediaRef?.height || 0});
  useEffect(() => {
    if (originalSize.width > 0 && originalSize.height > 0) onSize(clip.id, originalSize);
  }, [clip.id, originalSize.width, originalSize.height, onSize]);
  const mediaStyle = {
    objectFit: primary && clip.transform?.fit !== 'contain' ? 'cover' : 'contain',
    objectPosition: primary && clip.transform?.fit !== 'contain' ? monitorObjectPosition(sourceSize, canvas, clip.transform?.position_x, clip.transform?.position_y) : '50% 50%',
    ...(primary ? {transform: monitorPrimaryTransform(clip.transform)} : {inset: 'auto', ...monitorOverlayGeometry(originalSize, canvas, clip.transform), transform: monitorOverlayTransform(clip.transform), background: 'transparent'}),
    '--clip-opacity': clip.opacity ?? 1,
  } as CSSProperties & {'--clip-opacity': number};
  const videoRef = useRef<HTMLVideoElement>(null);
  const targetTime = clipSourceTime(clip, playhead, fps, active);
  const rate = clipPlaybackRate(clip.speed);

  useEffect(() => {
    setReady(false);
    setPlaybackError('');
  }, [clip.id, retryKey, url]);

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !url || isImage) return;
    const sync = () => {
      if (!playing && !video.paused) video.pause();
      try { syncPreviewMedia(video, targetTime, rate, active ? 0.12 : 0.04, active && playing); } catch {}
    };
    sync();
    if (video.readyState >= 1) sync();
    else video.addEventListener('loadedmetadata', sync, {once: true});
    return () => video.removeEventListener('loadedmetadata', sync);
  }, [active, playing, clip.source_in_frame, fps, isImage, targetTime, rate, url]);

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !url || isImage) return;
    if (!active || !playing) {
      if (!video.paused) video.pause();
      return;
    }
    if (ready && video.paused) void video.play().catch(() => {});
  }, [active, isImage, playing, ready, url]);

  useEffect(() => {
    if (!active) return;
    if (error) onStatus(clip.id, {label: '媒体读取失败', error, loading: false, ready: false});
    else if (ready) onStatus(clip.id, {label: usingProxy ? '代理预览' : '原片预览', error: '', loading: false, ready: true,
      proxy: usingProxy, width: sourceSize.width, height: sourceSize.height});
    else if (url) onStatus(clip.id, {label: usingProxy ? '正在准备代理' : '正在读取素材', error: '', loading: true, ready: false});
    else onStatus(clip.id, {label: loading ? '正在读取代理' : '未就绪', error: '', loading, ready: false});
  }, [active, clip.id, error, loading, onStatus, ready, sourceSize, url, usingProxy]);

  if (!url) return null;
  if (isImage) {
    return <img key={retryKey} className="program-monitor-buffer" style={mediaStyle} data-active={active} data-buffer-clip={clip.id} src={url} alt={active ? '节目画面' : '预加载画面'} onLoad={(event) => {setSourceSize({width: event.currentTarget.naturalWidth, height: event.currentTarget.naturalHeight}); setReady(true);}} onError={() => setPlaybackError('图片无法读取，请重试或在素材属性中重新关联文件。')} />;
  }
  return <video
    ref={videoRef}
    key={retryKey}
    className="program-monitor-buffer"
    style={mediaStyle}
    data-active={active}
    data-buffer-clip={clip.id}
    data-source-time={targetTime}
    data-timeline-rate={rate}
    src={url}
    aria-label={active ? '节目画面' : '预加载画面'}
    muted
    playsInline
    preload="auto"
    onLoadedMetadata={(event) => setSourceSize({width: event.currentTarget.videoWidth, height: event.currentTarget.videoHeight})}
    onCanPlay={() => setReady(true)}
    onLoadedData={() => setReady(true)}
    onError={(event) => {
      const message = event.currentTarget.error?.message || '视频无法解码';
      setReady(false);
      setPlaybackError(message);
    }}
  />;
}

export function ProgramMonitor({onFitText, timeline, artifacts, workspace, playhead, onPlayhead, playing, onPlaying, height = 220, previewPaths = {}, previewSizes = {}, previewPending = false, selectedText = '', textBusy = false, onSelectText, onEditText, onUpdateText, onSelectPicture, onUpdatePicture, onSetCoverFrame, verifySignal = 0, deliveryPreset, burnSubtitles}: {
  onFitText?: (commands: Array<Record<string, unknown>>) => Promise<boolean>;
  verifySignal?: number;
  deliveryPreset: string;
  burnSubtitles: boolean;
  timeline: Timeline | null; artifacts: Artifact[]; workspace: string; playhead: number;
  onPlayhead: (frame: number) => void; playing: boolean; onPlaying: (value: boolean) => void; height?: number;
  previewPaths?: Record<string, string>; previewPending?: boolean;
  previewSizes?: Record<string, {width: number; height: number}>;
  selectedText?: string; textBusy?: boolean; onSelectText?: (id: string) => void; onEditText?: (id: string) => void; onUpdateText?: (id: string, style: TimelineTextStyle) => void;
  onSelectPicture?: (id: string) => void; onUpdatePicture?: (id: string, transform: TimelineTransform) => void;
  onSetCoverFrame?: () => void;
}) {
  const fps = timelineFps(timeline?.timebase);
  const duration = Math.max(1, timeline?.duration_frames ?? 1, ...(timeline?.tracks.flatMap((track) => track.clips.map((item) => item.start_frame + item.duration_frames)) ?? [0]));
  const safePlayhead = Math.min(Math.max(0, playhead), Math.max(0, duration - 1));
  const active = useMemo(() => activeClipAt(timeline, safePlayhead), [safePlayhead, timeline]);
  const clip = active?.clip;
  const artifact = artifacts.find((item) => item.artifact_id === clip?.media_id);
  const mediaRef = timeline?.media?.find((item) => item.id === clip?.media_id);
  const mediaKind = clipMediaKind(clip, artifact, mediaRef);
  const clipIndex = Math.max(0, (timeline?.tracks.flatMap((track) => track.clips) ?? []).findIndex((item) => item.id === clip?.id));
  const clipLabel = friendlyMediaLabel({id: clip?.media_id, kind: mediaKind, title: artifact?.title, index: clipIndex});
  const aspect = timeline ? `${timeline.canvas.width} / ${timeline.canvas.height}` : '9 / 16';
  const buffers = useMemo(() => monitorBuffersAt(timeline, safePlayhead), [safePlayhead, timeline]);
  const [bufferStatuses, setBufferStatuses] = useState<Record<string, BufferStatus>>({});
  const [pictureSizes, setPictureSizes] = useState<Record<string, {width: number; height: number}>>({});
  const [picturePreview, setPicturePreview] = useState<PicturePreview>(null);
  const reportPictureSize = useCallback((id: string, size: {width: number; height: number}) => {
    setPictureSizes(previous => previous[id]?.width === size.width && previous[id]?.height === size.height ? previous : {...previous, [id]: size});
  }, []);
  const reportBufferStatus = useCallback((id: string, status: BufferStatus) => {
    setBufferStatuses(previous => {
      const old = previous[id];
      return old && old.label === status.label && old.error === status.error && old.ready === status.ready &&
        old.loading === status.loading && old.width === status.width && old.height === status.height ? previous : {...previous, [id]: status};
    });
  }, []);
  const bufferStatus = monitorPictureStatus(buffers, bufferStatuses);
  const [retryKey, setRetryKey] = useState(0);
  const [showGuides, setShowGuides] = useState(false);
  const [pictureZoom, setPictureZoom] = useState<'fit' | 'actual'>('fit');
  const [showDouyinSafeArea, setShowDouyinSafeArea] = useState(false);
  const isVerticalCanvas = Boolean(timeline && supportsDouyin(timeline.canvas.width, timeline.canvas.height));
  const [showCaptions, setShowCaptions] = usePersistentState('himind.timeline.preview.captions', true);
  const [rangeRequest, setRangeRequest] = useState<{
    timeline: Timeline; artifacts: Artifact[]; frame: number; preset: string; captions: boolean;
  } | null>(null);
  const verification = useFrameVerification({workspace, timeline, artifacts, frame: safePlayhead, playing, captions: showCaptions, auto: Boolean(clip) && rangeRequest === null});
  const hasVideo = Boolean(timeline?.tracks.some(track => track.kind === 'video' && !track.muted && track.clips.length > 0));
  const handledVerify = useRef(verifySignal);
  useEffect(() => {
    if (handledVerify.current === verifySignal) return;
    handledVerify.current = verifySignal;
    if (!playing) void verification.verify();
  }, [verifySignal, playing, verification.verify]);
  const verifiedFrame = Boolean(verification.url && !verification.error);
  const hasCaptions = hasTimelineCaptions(timeline);
  const stageShellRef = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const [stageWidth, setStageWidth] = useState(0);
  useEffect(() => {
    const stage = stageRef.current; if (!stage) return;
    const observer = new ResizeObserver(() => setStageWidth(stage.clientWidth));
    observer.observe(stage); setStageWidth(stage.clientWidth);
    return () => observer.disconnect();
  }, []);
  const fullscreenTriggerRef = useRef<HTMLButtonElement>(null);
  const [pictureFullscreen, setPictureFullscreen] = useState(false);
  const [fullscreenError, setFullscreenError] = useState('');
  useEffect(() => {
    const sync = () => {
      const next = document.fullscreenElement === stageShellRef.current;
      setPictureFullscreen(previous => {
        if (previous && !next) fullscreenTriggerRef.current?.focus({preventScroll: true});
        return next;
      });
    };
    document.addEventListener('fullscreenchange', sync);
    return () => document.removeEventListener('fullscreenchange', sync);
  }, []);
  const playheadRef = useRef(playhead);
  const onPlayheadRef = useRef(onPlayhead);
  const onPlayingRef = useRef(onPlaying);
  useEffect(() => { playheadRef.current = playhead; }, [playhead]);
  useEffect(() => { onPlayheadRef.current = onPlayhead; }, [onPlayhead]);
  useEffect(() => { onPlayingRef.current = onPlaying; }, [onPlaying]);
  useEffect(() => {
    if (!playing) return;
    let last = performance.now();
    let raf = 0;
    const tick = (now: number) => {
      const elapsed = Math.max(0, now - last) / 1000;
      last = now;
      const next = Math.min(duration - 1, Math.max(0, playheadRef.current + elapsed * fps));
      playheadRef.current = next;
      onPlayheadRef.current(next);
      if (next >= duration - 1) { onPlayingRef.current(false); return; }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [duration, fps, playing]);

  async function enterFullscreen() {
    setFullscreenError('');
    try {
      if (!stageShellRef.current || !document.fullscreenEnabled) throw new Error('fullscreen unavailable');
      await stageShellRef.current.requestFullscreen();
    } catch { setFullscreenError('画面全屏暂不可用，可继续在监视器预览。'); }
  }

  return <div className="program-monitor nle-monitor" data-frame-rate={fps} data-playhead-frame={safePlayhead} data-playing={playing}>
    <div className="nle-monitor-head">
      <div className="nle-monitor-title"><span className="nle-monitor-kicker">成片</span><strong>节目监视器</strong></div>
      <div className="nle-monitor-head-meta">
        <span className="nle-live-dot" data-live={playing} />
        {verifiedFrame ? <button type="button" className="btn btn-ghost" onClick={verification.clear}>返回编辑预览</button> : null}
        <span className="badge" title={bufferStatus.error} data-monitor-source={verifiedFrame ? '导出帧核对' : bufferStatus.label}>{verifiedFrame ? '导出帧核对' : clip ? bufferStatus.label : '无画面'}</span>
        <span>{timeline ? `画布 ${timeline.canvas.width}×${timeline.canvas.height}` : '无时间轴'}</span>
        <details className="program-monitor-display" onBlur={event => {
          if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) event.currentTarget.open = false;
        }} onKeyDown={event => {
          if (event.key !== 'Escape' || !event.currentTarget.open) return;
          event.preventDefault(); event.stopPropagation();
          event.currentTarget.open = false;
          event.currentTarget.querySelector('summary')?.focus();
        }}>
          <summary className="icon-btn" aria-label={showDouyinSafeArea && isVerticalCanvas ? '监视器显示，抖音安全区已开启' : '监视器显示'} title="监视器显示" data-guide-active={showDouyinSafeArea && isVerticalCanvas}><Monitor size={15} />显示</summary>
          <div className="program-monitor-display-menu" aria-label="监视器显示设置">
            {bufferStatus.proxy && bufferStatus.width && bufferStatus.height ? <p>代理预览 {bufferStatus.width}×{bufferStatus.height}</p> : null}
            <label>画面缩放<select className="field" value={pictureZoom} onChange={event => setPictureZoom(event.target.value === 'actual' ? 'actual' : 'fit')}><option value="fit">适合窗口</option><option value="actual">100%</option></select></label>
            <button type="button" className="btn" aria-pressed={showGuides} onClick={() => setShowGuides(value => !value)}><ScanLine size={14} />画面辅助信息与安全框</button>
            <button type="button" className="btn" aria-pressed={isVerticalCanvas && showDouyinSafeArea} disabled={!isVerticalCanvas} title={isVerticalCanvas ? '绿框为重要内容区，红色为遮挡参考，仅供预览' : '适用于 9:16 画布'} onClick={() => setShowDouyinSafeArea(value => !value)}><Shield size={14} />抖音 9:16 安全区</button>
            {showDouyinSafeArea && isVerticalCanvas && timeline && onFitText ? <SafeTextAction timeline={timeline} disabled={textBusy || playing || verifiedFrame} apply={onFitText} /> : null}
            <button type="button" className="btn" aria-pressed={showCaptions && hasCaptions} disabled={!hasCaptions} title="仅切换监视器字幕" onClick={() => setShowCaptions(value => !value)}><Captions size={14} />字幕预览</button>
            <button type="button" className="btn" aria-pressed={verifiedFrame} disabled={!hasVideo || playing || verification.pending} onClick={() => void verification.verify()}><Focus size={14} />核对当前帧</button>
            <button type="button" className="btn" disabled={!hasVideo} onClick={event => {
              if (!timeline) return;
              event.currentTarget.closest('details')?.removeAttribute('open');
              onPlaying(false);
              setRangeRequest({timeline, artifacts, frame: safePlayhead, preset: deliveryPreset, captions: burnSubtitles});
            }}>预览区间</button>
          </div>
        </details>
      </div>
    </div>
    <div ref={stageShellRef} className="nle-monitor-stage-shell" data-picture-zoom={pictureFullscreen ? 'fit' : pictureZoom} style={{'--monitor-aspect': timeline ? timeline.canvas.width / timeline.canvas.height : 9 / 16} as CSSProperties}>
      <div ref={stageRef} className="program-monitor-stage nle-monitor-stage" style={{aspectRatio: aspect, maxHeight: height, backgroundColor: '#000',
        '--program-width': `${timeline?.canvas.width ?? 1080}px`,
        '--program-height': `${timeline?.canvas.height ?? 1920}px`,
      } as CSSProperties}>
        {pictureFullscreen ? <button type="button" className="btn program-monitor-exit-fullscreen" aria-label="退出画面全屏" onClick={() => void document.exitFullscreen().catch(() => setFullscreenError('未能退出画面全屏，请按 Esc 重试。'))}><Minimize2 size={16} />退出画面全屏</button> : null}
        {pictureFullscreen && fullscreenError ? <p className="program-monitor-fullscreen-error" role="status">{fullscreenError}</p> : null}
        {buffers.map((item) => {
          const itemArtifact = artifacts.find((artifactItem) => artifactItem.artifact_id === item.clip.media_id);
          const itemMedia = timeline?.media?.find((mediaItem) => mediaItem.id === item.clip.media_id);
          const previewClip = picturePreview?.id === item.clip.id ? {...item.clip, transform: picturePreview.transform} : item.clip;
          return <VideoBuffer key={item.clip.id} workspace={workspace} clip={previewClip} artifact={itemArtifact} mediaRef={itemMedia} proxyPath={previewPaths[item.clip.media_id ?? ''] ?? ''} originalSizeHint={previewSizes[item.clip.media_id ?? '']} active={item.active && (item.clip.opacity ?? 1) > 0} playing={playing} playhead={safePlayhead} fps={fps} onStatus={reportBufferStatus} onSize={reportPictureSize} retryKey={retryKey} canvas={timeline!.canvas} primary={item.primary} />;
        })}
        {!verifiedFrame && (!clip || (!bufferStatus.ready && !bufferStatus.error)) ? <div className="nle-monitor-empty"><span>{previewPending ? '正在准备代理画面…' : clip ? '正在载入画面…' : timeline ? '当前播放头没有视频片段' : '还没有时间轴'}</span></div> : null}
        {!verifiedFrame && clip && bufferStatus.error ? <UserError error={bufferStatus.error} context="节目监视器加载画面" onRetry={() => {setBufferStatuses({}); setRetryKey((value) => value + 1);}} compact /> : null}
        {verifiedFrame ? <img className="program-monitor-verified-frame" data-testid="verified-export-frame" src={verification.url} alt={`导出核对第 ${Math.floor(safePlayhead)} 帧`} onError={verification.imageFailed} /> : null}
        {timeline && !verifiedFrame ? <MonitorPictureLayer timeline={timeline} frame={safePlayhead} stage={stageRef} sizes={pictureSizes} selected={selectedText} disabled={textBusy || pictureFullscreen || playing || !bufferStatus.ready} onSelect={onSelectPicture} onUpdate={onUpdatePicture} onPreview={setPicturePreview} /> : null}
        {timeline && showCaptions && !verifiedFrame ? <MonitorCaptionLayer timeline={timeline} frame={safePlayhead} stageWidth={stageWidth} /> : null}
        {timeline && !verifiedFrame ? <MonitorTextLayer timeline={timeline} frame={safePlayhead} stage={stageRef} stageWidth={stageWidth} selected={selectedText} disabled={textBusy || pictureFullscreen || playing} onSelect={onSelectText} onEdit={onEditText} onUpdate={onUpdateText} /> : null}
        {showGuides ? <><div className="program-monitor-safe" aria-hidden="true" />{clip ? <div className="nle-stage-label">{clipLabel}<span>视频轨道</span></div> : null}<div className="nle-stage-format">{timecode(safePlayhead, fps)}</div></> : null}
        {isVerticalCanvas && showDouyinSafeArea ? <MonitorSafeArea /> : null}
      </div>
    </div>
    {!pictureFullscreen && fullscreenError ? <p className="timeline-fullscreen-message" role="status">{fullscreenError}</p> : null}
    <div className="nle-transport program-monitor-controls">
      <div className="nle-transport-buttons">
        <button type="button" className="icon-btn" title="上一帧" aria-label="上一帧" onClick={() => onPlayhead(Math.max(0, safePlayhead - 1))}><SkipBack size={14} /></button>
        <button type="button" className="program-monitor-play" title={playing ? '暂停' : '播放'} aria-label={playing ? '暂停' : '播放'} onClick={() => onPlaying(!playing)}>{playing ? <Pause size={15} /> : <Play size={15} />}</button>
        <button type="button" className="icon-btn" title="下一帧" aria-label="下一帧" onClick={() => onPlayhead(Math.min(duration - 1, safePlayhead + 1))}><SkipForward size={15} /></button>
        <button ref={fullscreenTriggerRef} type="button" className="icon-btn" title="仅全屏预览画面（Esc 返回）" aria-label="全屏预览画面" onClick={() => void enterFullscreen()}><Maximize2 size={13} /></button>
      </div>
      <span className="nle-transport-time">{timecode(safePlayhead, fps)}</span>
      <input className="program-monitor-scrub nle-scrub" type="range" min={0} max={duration - 1} value={Math.floor(safePlayhead)} onChange={(event) => onPlayhead(Number(event.target.value))} aria-label="播放头位置" />
      <span className="program-monitor-duration nle-transport-duration">{timecode(duration, fps)}</span>
      {onSetCoverFrame ? <button type="button" className="btn btn-ghost program-monitor-cover-action" aria-label="设为封面" title="设为封面" data-testid="timeline-set-cover" disabled={textBusy || playing || !clip} onClick={onSetCoverFrame}><ScanLine size={14} /><span>设为封面</span></button> : null}
    </div>
    {verification.error ? <UserError error={verification.error} context="核对当前帧" onRetry={() => void verification.verify()} compact /> : null}
    <p className="monitor-preview-scope" role="status">{verification.pending ? '正在更新调色与合成效果…' : verifiedFrame ? `导出效果 · 第 ${Math.floor(safePlayhead)} 帧 · 字幕${showCaptions ? '开启' : '关闭'}${verification.result?.sequence_frames !== timeline?.duration_frames ? ` · 成片 ${verification.result?.sequence_frames} 帧，与时间轴长度不同` : ''}；暂停编辑后自动更新。` : `${clip && bufferStatus.ready ? `${bufferStatus.label}${bufferStatus.width && bufferStatus.height ? ` ${bufferStatus.width}×${bufferStatus.height}` : ''} · ` : ''}暂停后核对调色与合成效果。`}</p>
    {rangeRequest && <RangePreviewDialog workspace={workspace} {...rangeRequest} onClose={() => setRangeRequest(null)} />}
  </div>;
}
