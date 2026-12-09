import type {ReactNode} from 'react';
import {Box, ChevronRight, Film, FolderKanban, Library, Lightbulb, PackageCheck, Plus, Search, Video} from 'lucide-react';
import type {Artifact, CreativeSummary, ProjectSummary} from '../types';
import {Empty} from '../components/ui';
import {isSourceArtifact, videoArtifacts} from '../utils/project-status';
import {candidateLabel} from '../utils/delivery-candidate';
import {friendlyMediaLabel, friendlyProjectName, humanizeMediaKind, humanizeQualityStatus, humanizeStyle, humanizeTemplate} from '../utils/userFacing';

export function WorkspaceRail({
  projects,
  creatives,
  artifacts,
  selectedId,
  selectedWorkspace,
  selectedCreativeId,
  selectedArtifactId,
  query,
  onQuery,
  loading,
  onSelectProject,
  onOpenCreative,
  onSelectArtifact,
  onOpenStyleLibrary,
  onNewProject,
}: {
  projects: ProjectSummary[];
  creatives: CreativeSummary[];
  artifacts: Artifact[];
  selectedId: string | null;
  selectedWorkspace?: string;
  selectedCreativeId: string | null;
  selectedArtifactId: string | null;
  query: string;
  onQuery: (value: string) => void;
  loading: boolean;
  onSelectProject: (id: string, workspaceRoot?: string) => void;
  onOpenCreative: (creative: CreativeSummary) => void;
  onSelectArtifact: (artifact: Artifact) => void;
  onOpenStyleLibrary: () => void;
  onNewProject: () => void;
}) {
  const value = query.trim().toLowerCase();
  const visibleProjects = projects.filter((project) => {
    if (!value) return true;
    return [friendlyProjectName(project.name, project.id, project.template_id), humanizeTemplate(project.template_id), humanizeStyle(project.style_id ?? project.style_pack)].join(' ').toLowerCase().includes(value);
  });
  const visibleCreatives = creatives.filter((creative) => !value || `${creative.title} ${creative.id} ${creative.status}`.toLowerCase().includes(value));
  const artifactMatches = (artifact: Artifact) => !value || `${artifact.title || ''} ${artifact.path || ''} ${artifact.artifact_id} ${artifact.kind}`.toLowerCase().includes(value);
  const isSourceVideo = isSourceArtifact;
  const media = artifacts.filter((artifact) => (artifact.kind.startsWith('image/') || artifact.kind.startsWith('audio/') || artifact.kind.startsWith('preview/') || (artifact.kind.startsWith('video/') && isSourceVideo(artifact))) && artifactMatches(artifact));
  const deliveries = videoArtifacts(artifacts).filter(artifactMatches);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="px-3 pb-2 pt-3">
        <h2 className="workbench-rail-title">项目与素材</h2>
        <label className="relative block">
          <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2" style={{color: 'var(--fg-dim)'}} />
          <input className="field pl-7" aria-label="搜索项目、创作稿或素材" placeholder="搜索项目 / 创作稿 / 素材" value={query} onChange={(event) => onQuery(event.target.value)} />
        </label>
        {value ? <button type="button" className="btn btn-ghost mt-1" onClick={() => onQuery('')}>清除搜索</button> : null}
      </div>
      <div className="min-h-0 flex-1 overflow-auto px-2 pb-3">
        <RailSection title="项目" icon={<FolderKanban size={11} />} count={visibleProjects.length}>
          {loading ? <div className="px-2 py-3 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>正在读取项目…</div> : visibleProjects.length ? visibleProjects.map((project) => (
            <button key={JSON.stringify([project.workspace_root, project.id])} type="button" className="nav-item" data-active={project.id === selectedId && (!selectedWorkspace || !project.workspace_root || project.workspace_root === selectedWorkspace)} onClick={() => onSelectProject(project.id, project.workspace_root)} title={friendlyProjectName(project.name, project.id, project.template_id)}>
              <Film size={12} className="shrink-0 opacity-70" />
              <span className="min-w-0 flex-1 truncate">{friendlyProjectName(project.name, project.id, project.template_id)}</span>
              {project.mode === 'code' ? <span className="badge shrink-0">代码</span> : null}
              <span className="shrink-0 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>第 {project.revision} 版</span>
            </button>
          )) : <RailEmpty text={value ? '没有匹配的项目' : '还没有项目'} action={value ? undefined : '新建项目'} onAction={onNewProject} />}
        </RailSection>

        <RailSection title="创作稿" icon={<Lightbulb size={11} />} count={visibleCreatives.length}>
          {visibleCreatives.length ? visibleCreatives.slice(0, 12).map((creative) => (
            <button key={creative.id} type="button" className="nav-item" data-active={creative.id === selectedCreativeId} onClick={() => onOpenCreative(creative)} title={creative.title}>
              <Lightbulb size={12} className="shrink-0 opacity-70" />
              <span className="min-w-0 flex-1 truncate">{creative.title}</span>
              <span className="shrink-0 text-[9px]" style={{color: 'var(--fg-dim)'}}>第 {creative.revision} 版</span>
            </button>
          )) : <RailEmpty text={value ? '没有匹配的创作稿' : '还没有创作稿'} />}
        </RailSection>

        <RailSection title="素材" icon={<Library size={11} />} count={media.length}>
          <button type="button" className="nav-item" onClick={onOpenStyleLibrary}>
            <Library size={12} className="shrink-0 opacity-70" />
            <span className="min-w-0 flex-1">资产库</span>
            <ChevronRight size={11} style={{color: 'var(--fg-dim)'}} />
          </button>
          {media.slice(0, 10).map((artifact, index) => (
            <button key={artifact.artifact_id} type="button" className="nav-item" data-active={artifact.artifact_id === selectedArtifactId} onClick={() => onSelectArtifact(artifact)} title={artifact.path || artifact.artifact_id}>
              <Box size={12} className="shrink-0 opacity-70" />
              <span className="min-w-0 flex-1 truncate">{friendlyMediaLabel({id: artifact.artifact_id, kind: artifact.kind, title: artifact.title, index})}</span>
              <span className="shrink-0 text-[9px]" style={{color: 'var(--fg-dim)'}}>{humanizeMediaKind(artifact.kind)}</span>
            </button>
          ))}
          {!media.length ? <RailEmpty text={value ? '没有匹配的素材' : '当前项目还没有媒体素材'} /> : null}
        </RailSection>

        <RailSection title="成片" icon={<PackageCheck size={11} />} count={deliveries.length}>
          {deliveries.slice(0, 10).map((artifact) => (
            <button key={artifact.artifact_id} type="button" className="nav-item" data-active={artifact.artifact_id === selectedArtifactId} onClick={() => onSelectArtifact(artifact)} title={`${candidateLabel(artifact)} · ${artifact.path}`}>
              <Video size={12} className="shrink-0 opacity-70" />
              <span className="min-w-0 flex-1 text-left break-words">{candidateLabel(artifact)}</span>
              <span className="shrink-0 text-[9px]" style={{color: 'var(--fg-dim)'}}>{artifact.quality_status ? humanizeQualityStatus(artifact.quality_status) : '待检查'}</span>
            </button>
          ))}
          {!deliveries.length ? <RailEmpty text={value ? '没有匹配的成片' : '还没有成片'} /> : null}
        </RailSection>
      </div>
    </div>
  );
}

function RailSection({title, icon, count, children}: {title: string; icon: React.ReactNode; count: number; children: React.ReactNode}) {
  return (
    <details open className="rail-section">
      <summary className="rail-section-head">
        <span className="flex items-center gap-1.5">{icon}{title}</span>
        <span className="ml-auto badge">{count}</span>
        <ChevronRight size={10} className="rail-section-chevron" />
      </summary>
      <div className="space-y-0.5 pb-2">{children}</div>
    </details>
  );
}

function RailEmpty({text, action, onAction}: {text: string; action?: string; onAction?: () => void}) {
  return (
    <div className="px-2 py-2 text-[10px]" style={{color: 'var(--fg-dim)'}}>
      {text}
      {action && onAction ? <button type="button" className="ml-1 underline" onClick={onAction}>{action}</button> : null}
    </div>
  );
}

function artifactLabel(artifact: Artifact): string {
  const path = artifact.path || artifact.artifact_id;
  const name = path.split(/[\\/]/).pop() || path;
  return name;
}
