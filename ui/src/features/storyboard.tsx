import {useEffect, useRef, useState} from 'react';
import {CheckCircle2, ExternalLink, Film, Loader2, Maximize2, MonitorPlay, Play, RefreshCw} from 'lucide-react';
import {callCapability, readArtifactText} from '../api/capability';
import {UserError} from '../components/ui';
import {useArtifactBlob} from './timeline/hooks';
import {humanizeMediaKind, humanizeRenderer, humanizeTemplate} from '../utils/userFacing';
import type {Recipe} from '../types';

type ProjectArtifact = {
  artifact_id: string;
  kind: string;
  path: string;
  size: number;
  sha256: string;
  created_at?: string;
  renderer?: string;
  ready?: boolean;
};

type ProjectDetailLite = {
  latest_video?: ProjectArtifact | null;
  artifacts?: ProjectArtifact[];
};

type VideoMeta = {
  duration: number;
  width: number;
  height: number;
};

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B';
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`;
  if (value >= 1024) return `${(value / 1024).toFixed(0)} KB`;
  return `${value} B`;
}

function aspectRatioLabel(width: number, height: number): string {
  const gcd = (a: number, b: number): number => (b === 0 ? Math.abs(a) : gcd(b, a % b));
  const divisor = gcd(width, height) || 1;
  return `${width / divisor}:${height / divisor}`;
}

function canvasLabel(recipe: Recipe | null): string {
  if (!recipe) return '画幅未设置';
  return `${recipe.canvas.width}×${recipe.canvas.height} · ${recipe.canvas.fps}fps`;
}

function durationLabel(seconds?: number): string {
  if (!seconds || seconds <= 0) return '—';
  const minutes = Math.floor(seconds / 60);
  const rest = Math.round(seconds % 60);
  return minutes ? `${minutes}:${String(rest).padStart(2, '0')}` : `${rest} 秒`;
}

export function PreviewPane({
  recipe,
  workspace,
  projectId,
  generateSignal,
}: {
  recipe: Recipe | null;
  workspace: string;
  projectId: string | null;
  generateSignal: number;
}) {
  const [html, setHtml] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [latestVideo, setLatestVideo] = useState<ProjectArtifact | null>(null);
  const [artifacts, setArtifacts] = useState<ProjectArtifact[]>([]);
  const [openingVideo, setOpeningVideo] = useState(false);
  const [mode, setMode] = useState<'final' | 'motion'>('final');
  const [videoMeta, setVideoMeta] = useState<VideoMeta | null>(null);
  const generationRef = useRef(0);
  const stageRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const latestVideoBlob = useArtifactBlob(workspace, latestVideo?.artifact_id, Boolean(latestVideo), latestVideo?.kind);

  useEffect(() => {
    generationRef.current += 1;
    setHtml(null);
    setError(null);
    setBusy(false);
    setLatestVideo(null);
    setArtifacts([]);
    setMode('final');
    setVideoMeta(null);
  }, [projectId]);

  useEffect(() => {
    if (!projectId || !workspace) return;
    let cancelled = false;
    (async () => {
      try {
        const detail = await callCapability<ProjectDetailLite>('media.workbench.project.get', {
          workspace_root: workspace,
          project_id: projectId,
        });
        if (cancelled) return;
        setLatestVideo(detail.latest_video ?? null);
        setArtifacts(detail.artifacts ?? []);
      } catch {
        if (!cancelled) {
          setLatestVideo(null);
          setArtifacts([]);
        }
      }
    })();
    return () => { cancelled = true; };
  }, [projectId, workspace]);

  async function openLatestVideo() {
    if (!latestVideo) return;
    setOpeningVideo(true);
    setError(null);
    try {
      await callCapability('media.workbench.artifact.open', {
        workspace_root: workspace,
        artifact_id: latestVideo.artifact_id,
        mode: 'file',
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setOpeningVideo(false);
    }
  }

  async function generate() {
    if (!projectId) return;
    const token = ++generationRef.current;
    setBusy(true);
    setError(null);
    try {
      const preview = await callCapability<{artifact?: {artifact_id?: string}}>('media.workbench.preview.player', {
        workspace_root: workspace,
        project_id: projectId,
      });
      if (token !== generationRef.current) return;
      const artifactId = preview?.artifact?.artifact_id ?? '';
      if (!artifactId) throw new Error('预览文件没有生成完成，请重试。');
      const nextHtml = await readArtifactText(workspace, artifactId);
      if (token !== generationRef.current) return;
      setHtml(nextHtml);
      setMode('motion');
    } catch (err) {
      if (token === generationRef.current) setError(err instanceof Error ? err.message : String(err));
    } finally {
      if (token === generationRef.current) setBusy(false);
    }
  }

  useEffect(() => {
    if (generateSignal > 0) void generate();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [generateSignal]);

  async function enterFullscreen() {
    const target = mode === 'final' ? videoRef.current : mode === 'motion' ? iframeRef.current : stageRef.current;
    try { await target?.requestFullscreen(); } catch { /* Browser may reject fullscreen outside a gesture. */ }
  }

  const canvas = recipe?.canvas;
  const isPortrait = Boolean(canvas && canvas.width < canvas.height);
  const ratio = canvas ? aspectRatioLabel(canvas.width, canvas.height) : '16:9';
  const duration = videoMeta?.duration ?? recipe?.duration_seconds ?? 0;
  const stageError = latestVideoBlob.error || error;
  const hasFinal = Boolean(latestVideo);
  const hasMotion = Boolean(html);
  const showingFinal = mode === 'final' && hasFinal;

  return (
    <div className="preview-workbench">
      <div className="preview-toolbar">
        <div className="preview-toolbar-title">
          <span className="preview-toolbar-icon"><MonitorPlay size={17} /></span>
          <div>
            <h2>{recipe?.title || '节目预览'}</h2>
            <p>{humanizeTemplate(recipe?.template_id)} · {ratio} · {durationLabel(duration)}</p>
          </div>
        </div>
        <div className="preview-toolbar-actions">
          <div className="preview-mode-switch" role="tablist" aria-label="预览类型">
            <button type="button" role="tab" aria-selected={mode === 'final'} data-active={mode === 'final'} onClick={() => setMode('final')} disabled={!hasFinal}>成片</button>
            <button type="button" role="tab" aria-selected={mode === 'motion'} data-active={mode === 'motion'} onClick={() => setMode('motion')} disabled={!hasMotion}>动效预览</button>
          </div>
          {mode === 'motion' || !hasMotion ? (
            <button type="button" className="btn" onClick={() => void generate()} disabled={busy}>
              {busy ? <Loader2 size={12} className="animate-spin" /> : mode === 'motion' ? <RefreshCw size={12} /> : <Play size={12} />}
              {busy ? '正在生成…' : mode === 'motion' ? '重新生成' : '生成动效预览'}
            </button>
          ) : null}
          <button type="button" className="btn" onClick={() => void enterFullscreen()} disabled={!hasFinal && !hasMotion}>
            <Maximize2 size={12} />全屏
          </button>
          <button type="button" className="btn" onClick={() => void openLatestVideo()} disabled={!latestVideo || openingVideo}>
            {openingVideo ? <Loader2 size={12} className="animate-spin" /> : <ExternalLink size={12} />}
            {openingVideo ? '打开中…' : '系统播放器'}
          </button>
        </div>
      </div>

      <div className="preview-stage-area">
        <div ref={stageRef} className={`preview-stage-frame ${isPortrait ? 'is-portrait' : 'is-landscape'}`} style={{aspectRatio: canvas ? `${canvas.width} / ${canvas.height}` : '16 / 9'}}>
          <div className="preview-stage-badge">
            <span>{mode === 'final' ? '成片' : '动效预览'}</span>
            <span>{canvasLabel(recipe)}</span>
          </div>

          {showingFinal && latestVideoBlob.loading ? (
            <div className="preview-stage-empty"><Loader2 size={22} className="animate-spin" /><span>正在载入成片…</span></div>
          ) : null}

          {showingFinal && latestVideoBlob.url ? (
            <video
              key={latestVideo?.artifact_id}
              ref={videoRef}
              src={latestVideoBlob.url}
              controls
              playsInline
              preload="metadata"
              onLoadedMetadata={(event) => {
                const video = event.currentTarget;
                setVideoMeta({duration: video.duration, width: video.videoWidth, height: video.videoHeight});
              }}
            />
          ) : null}

          {mode === 'motion' && html ? (
            <iframe
              ref={iframeRef}
              title="动效预览"
              srcDoc={html}
              sandbox="allow-scripts allow-same-origin"
            />
          ) : null}

          {!showingFinal && !(mode === 'motion' && html) && !latestVideoBlob.loading ? (
            <div className="preview-stage-empty">
              <span className="preview-empty-icon"><Film size={26} /></span>
              <strong>{hasFinal ? '成片预览不可用' : '还没有可预览的成片'}</strong>
              <span>{hasFinal ? '可以重试载入，或使用系统播放器打开。' : '生成动效预览，或完成渲染后在这里检查画面。'}</span>
              <button type="button" className="btn btn-primary" onClick={() => void generate()} disabled={!projectId || busy}>
                {busy ? <Loader2 size={12} className="animate-spin" /> : <Play size={12} />}
                {busy ? '正在生成…' : '生成动效预览'}
              </button>
            </div>
          ) : null}
        </div>
      </div>

      {stageError ? <div className="preview-error-slot"><UserError error={stageError} context={mode === 'motion' ? '生成动效预览' : '载入成片预览'} onRetry={() => void (mode === 'motion' ? generate() : latestVideoBlob.url ? openLatestVideo() : generate())} compact /></div> : null}

      <div className="preview-meta-strip">
        <div className="preview-meta-item"><span>画幅</span><strong>{ratio} · {canvasLabel(recipe)}</strong></div>
        <div className="preview-meta-item"><span>时长</span><strong>{durationLabel(duration)}</strong></div>
        <div className="preview-meta-item"><span>成片文件</span><strong>{latestVideo ? `${formatBytes(latestVideo.size)} · ${humanizeRenderer(latestVideo.renderer)}` : '尚未生成'}</strong></div>
        <div className="preview-meta-status" data-ready={Boolean(hasFinal)}>
          {hasFinal ? <CheckCircle2 size={13} /> : <Film size={13} />}
          <span>{hasFinal ? `成片已就绪 · ${humanizeMediaKind(latestVideo?.kind)}` : '等待成片'}</span>
        </div>
      </div>

      <div className="preview-bottom-note">
        <span>{hasMotion ? '动效预览用于检查节奏、转场和字幕位置。' : '生成动效预览后，成片与动效预览可在这里切换。'}</span>
        <span>文件 {artifacts.length} 个</span>
      </div>
    </div>
  );
}
