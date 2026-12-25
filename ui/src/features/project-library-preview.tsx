import {useEffect, useRef, useState} from 'react';
import {ArrowRight, Film, FolderOpen, Image as ImageIcon, Play} from 'lucide-react';
import {callCapability} from '../api/capability';
import {UserError} from '../components/ui';
import type {Artifact, ProjectSummary} from '../types';
import {retryCapacity} from '../utils/capability-retry';
import {candidateLabel, candidateRevisionState, matchesTimelineVersion, pairedPreviewCover, selectPreviewCandidate} from '../utils/delivery-candidate';
import {ArtifactVideo} from './artifact-video';
import {useArtifactBlob} from './timeline/hooks';
import {latestExportedFiles, openDeliveryArtifact} from '../utils/delivery-output';

type PreviewSummary = {
  project_id: string;
  timeline_revision?: number;
  timeline_sha256?: string;
  videos: Artifact[];
  covers: Artifact[];
};

export type ProjectPreviewAction =
  | {kind: 'continue'; hasTimeline?: boolean}
  | {kind: 'review' | 'cover'; artifact: Artifact; seconds: number};

const IMMEDIATE_VIDEO_BYTES = 24 * 1024 * 1024;
const versionDate = new Intl.DateTimeFormat('zh-CN', {month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false});

function previewVersionLabel(item: Artifact, covers: Artifact[]) {
  const time = Date.parse(item.created_at);
  const kind = item.publications?.some(entry => entry.state === 'published') ? '已交付'
    : item.render_draft_job_id ? '工作稿' : pairedPreviewCover(covers, item) ? '封面已确认' : '';
  return [candidateLabel(item), kind,
    item.delivery_spec ? item.delivery_spec.width + '×' + item.delivery_spec.height : '',
    Number.isFinite(time) ? versionDate.format(time) : ''].filter(Boolean).join(' · ');
}

function PreviewCover({workspace, artifact}: {workspace: string; artifact: Artifact}) {
  const [retry, setRetry] = useState(0);
  const [failed, setFailed] = useState(false);
  const cover = useArtifactBlob(workspace, artifact.artifact_id, true, artifact.kind, retry);
  if (cover.error || failed) return <UserError error={cover.error || '封面文件无法显示'} context="读取封面" compact onRetry={() => {setFailed(false); setRetry(value => value + 1);}} />;
  if (!cover.url) return <p role="status">正在读取封面…</p>;
  return <img src={cover.url} alt={artifact.cover?.title || '所选成片的封面'} onError={() => setFailed(true)} />;
}

export function ProjectLibraryPreview({project, active, initialTab = 'video', initialVideoId = '', onOpen}: {
  project: ProjectSummary;
  active: boolean;
  initialTab?: 'video' | 'cover';
  initialVideoId?: string;
  onOpen: (action: ProjectPreviewAction) => void;
}) {
  const workspace = project.workspace_root || '';
  const [summary, setSummary] = useState<PreviewSummary | null>(null);
  const [status, setStatus] = useState<'loading' | 'ready' | 'error'>('loading');
  const [error, setError] = useState('');
  const [openError, setOpenError] = useState<{id: string; message: string}>();
  const [attempt, setAttempt] = useState(0);
  const [tab, setTab] = useState<'video' | 'cover'>(initialTab);
  const [candidateId, setCandidateId] = useState(initialVideoId);
  const [requestedVideo, setRequestedVideo] = useState(initialVideoId);
  const [videoRetry, setVideoRetry] = useState(0);
  const position = useRef({id: '', seconds: 0});

  useEffect(() => {
    if (!active) return;
    if (!workspace) {setStatus('error'); setError('项目目录未记录'); return;}
    let live = true;
    setStatus('loading'); setError('');
    void retryCapacity(() => callCapability<PreviewSummary>('media.workbench.project.preview', {workspace_root: workspace, project_id: project.id}), () => live)
      .then(result => {
        if (!live || !result) return;
        setSummary(result);
        setStatus('ready');
      })
      .catch(reason => {
        if (!live) return;
        setStatus('error');
        setError(reason instanceof Error ? reason.message : String(reason));
      });
    return () => {live = false;};
  }, [active, workspace, project.id, project.revision, attempt]);

  const videos = summary?.videos ?? [];
  const candidate = status === 'ready' ? candidateId ? videos.find(item => item.artifact_id === candidateId)
    : selectPreviewCandidate(videos, '', summary?.timeline_revision, summary?.timeline_sha256) : undefined;
  const cover = pairedPreviewCover(summary?.covers ?? [], candidate);
  const exported = candidate ? latestExportedFiles([candidate]) : undefined;
  const current = candidate && matchesTimelineVersion(candidate, summary?.timeline_revision, summary?.timeline_sha256);
  const location = () => candidate && position.current.id === candidate.artifact_id ? position.current.seconds : 0;
  const videoRequested = candidate && (candidate.size <= IMMEDIATE_VIDEO_BYTES || requestedVideo === candidate.artifact_id);

  return <div className="project-preview">
    <header className="project-preview-heading">
      <div className="segmented" role="group" aria-label="项目预览类型">
        <button type="button" className="segmented-item" aria-pressed={tab === 'video'} onClick={() => setTab('video')}><Film size={13} />视频</button>
        <button type="button" className="segmented-item" aria-pressed={tab === 'cover'} onClick={() => setTab('cover')}><ImageIcon size={13} />封面</button>
      </div>
      {status === 'ready' && videos.length > 0 ? <label className="project-preview-picker"><span>成片版本</span><select className="field" value={candidate?.artifact_id ?? ''} onChange={event => {setOpenError(undefined); setCandidateId(event.target.value);}}>
        {!candidate && <option value="" disabled>选择其他版本</option>}
        {videos.map(item => <option key={item.artifact_id} value={item.artifact_id}>{previewVersionLabel(item, summary?.covers || [])}</option>)}
      </select></label> : null}
    </header>
    <div className="project-preview-media" data-mode={tab} aria-busy={status === 'loading'}>
      {status === 'loading' ? <p role="status">正在读取项目预览…</p> : status === 'error' ?
        <UserError error={error} context="读取项目预览" compact onRetry={() => setAttempt(value => value + 1)} /> : !candidate ?
        <p>{candidateId ? '所选成片已不可用' : '尚无成片'}</p> : tab === 'cover' ?
        cover && active ? <PreviewCover key={cover.artifact_id} workspace={workspace} artifact={cover} /> : <p>该成片暂无已确认封面</p> :
        !videoRequested ? <button type="button" className="btn" onClick={() => setRequestedVideo(candidate.artifact_id)}><Play size={14} />加载视频预览</button> :
        active ? <ArtifactVideo key={candidate.artifact_id + ':' + videoRetry} workspace={workspace} artifact={candidate}
          initialSeconds={location()} label="项目库成片播放器"
          onTime={seconds => {position.current = {id: candidate.artifact_id, seconds};}} onRetry={() => setVideoRetry(value => value + 1)} /> : null}
    </div>
    {openError && openError.id === candidate?.artifact_id && <UserError error={openError.message} context="打开导出文件夹" compact />}
    <footer className="project-preview-footer" data-testid="library-preview-footer">
      {candidate ? <span>{candidateRevisionState(candidate, summary?.timeline_revision, summary?.timeline_sha256)}{cover ? ' · 封面已确认' : ''}</span> : null}
      <div className="project-preview-actions" role="group" aria-label="所选项目操作">
        {exported && <button type="button" className="btn" onClick={() => {
          setOpenError(undefined);
          void openDeliveryArtifact(workspace, exported.video_id, exported.video_path, 'folder')
            .catch(reason => setOpenError({id: exported.video_id, message: reason instanceof Error ? reason.message : String(reason)}));
        }}><FolderOpen size={14} />打开所在文件夹</button>}
        <button type="button" className={candidate ? 'btn btn-ghost' : 'btn btn-primary'} onClick={() => onOpen({kind: 'continue', hasTimeline: Boolean(summary?.timeline_revision || project.has_timeline)})}>继续创作<ArrowRight size={14} /></button>
        {candidate && tab === 'video' ? <button type="button" className="btn btn-primary" onClick={() => onOpen({kind: 'review', artifact: candidate, seconds: location()})}>进入审片</button> : null}
        {candidate && tab === 'cover' && current ? <button type="button" className="btn btn-primary" onClick={() => onOpen({kind: 'cover', artifact: candidate, seconds: location()})}>打开封面工作台</button> : null}
      </div>
    </footer>
  </div>;
}
