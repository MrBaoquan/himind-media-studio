import {useState} from 'react';
import {Box, Clapperboard, FileVideo, FolderOpen, Sparkles, X} from 'lucide-react';
import {callCapability, hosted} from '../api/capability';
import type {Artifact, ConstraintPayload, CreativeSummary, ProjectDetail} from '../types';
import {humanizeQualityStatus, humanizeRole, humanizeShot} from '../utils/userFacing';
import {Inspector} from './inspector';
import {MediaAssetPackPanel} from './media-asset-pack-panel';

export type WorkspaceSelection =
  | {kind: 'project'}
  | {kind: 'shot'; index: number}
  | {kind: 'asset'; artifact: Artifact}
  | {kind: 'creative'; creative: CreativeSummary};

export function ContextInspector({
  detail,
  constraints,
  workspace,
  selection,
  onRefresh,
  compact = false,
  onClose,
  currentCreative,
  onOpenCreative,
  onOpenCopilot,
}: {
  detail: ProjectDetail | null;
  constraints: ConstraintPayload | null;
  workspace: string;
  selection: WorkspaceSelection;
  onRefresh: () => void | Promise<void>;
  compact?: boolean;
  onClose?: () => void;
  currentCreative?: {id: string; title: string; revision: number} | null;
  onOpenCreative?: () => void;
  onOpenCopilot?: (prompt?: string) => void;
}) {
  if (selection.kind === 'shot' && detail) {
    const plannedShot = detail.plan?.storyboard?.shots?.[selection.index];
    const recipeStoryboard = Array.isArray((detail.project.recipe?.data as any)?.storyboard) ? (detail.project.recipe?.data as any).storyboard : [];
    const shot = plannedShot ?? recipeStoryboard[selection.index];
    if (shot) {
    return (
      <div className="flex h-full flex-col overflow-auto">
        <div className="border-b p-3" style={{borderColor: 'var(--line)'}}>
          <div className="flex items-center gap-2"><Clapperboard size={13} style={{color: 'var(--accent)'}} /><span className="text-[11px] font-semibold">镜头属性</span></div>
          <div className="mt-1 text-[10px]" style={{color: 'var(--fg-dim)'}}>第 {selection.index + 1} 个镜头</div>
        </div>
        <div className="space-y-3 p-3">
          <div>
            <div className="text-[15px] font-semibold">{shot.title || humanizeShot(shot.shot)}</div>
            <div className="mt-1 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>{humanizeShot(shot.shot)} · {humanizeRole(shot.role)} · {shot.duration_seconds}s</div>
          </div>
          <dl className="space-y-2">
            <InfoRow label="数据绑定" value={shot.data_binding || '—'} />
            <InfoRow label="叙事作用" value={shot.role ? humanizeRole(shot.role) : '—'} />
            <InfoRow label="时长" value={`${shot.duration_seconds}s`} />
          </dl>
          {shot.rationale ? <div className="rounded-lg border p-2.5 text-[10.5px] leading-5" style={{borderColor: 'var(--line)', color: 'var(--fg-muted)'}}>{shot.rationale}</div> : null}
          <div className="rounded-lg border p-2.5 text-[10px] leading-4" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
            选中分镜后可在剪辑阶段定位素材与时间。片段级变换、速度和音频属性在剪辑属性面板中编辑。
          </div>
        </div>
      </div>
    );
    }
  }
  if (selection.kind === 'asset') {
    const artifact = selection.artifact;
    return (
      <div className="flex h-full flex-col overflow-auto">
        <div className="border-b p-3" style={{borderColor: 'var(--line)'}}>
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="flex items-center gap-2"><Box size={13} style={{color: 'var(--accent)'}} /><span className="text-[11px] font-semibold">{artifact.kind.startsWith('video/') ? '成片属性' : '素材属性'}</span></div>
              <div className="mt-1 break-all text-[10px]" style={{color: 'var(--fg-dim)'}}>{artifact.artifact_id}</div>
            </div>
            {compact ? <button type="button" className="icon-btn shrink-0" aria-label="关闭属性" title="关闭属性" onClick={onClose}><X size={13} /></button> : null}
          </div>
        </div>
        <div className="space-y-3 p-3">
          <dl className="space-y-2">
            <InfoRow label="类型" value={humanizeArtifactKind(artifact.kind)} />
            <InfoRow label="大小" value={formatBytes(artifact.size)} />
            <InfoRow label="质量" value={artifact.quality_status ? humanizeQualityStatus(artifact.quality_status) : '未检查'} />
            <InfoRow label="创建时间" value={artifact.created_at ? new Date(artifact.created_at).toLocaleString('zh-CN') : '—'} />
          </dl>
          <ArtifactLocation key={`${artifact.artifact_id}:${artifact.path}`} artifact={artifact} workspace={workspace} />
          {artifact.kind.startsWith('video/') ? (
            <MediaAssetPackPanel
              workspace={workspace}
              projectID={detail?.project.id ?? artifact.project_id ?? ''}
              projectName={detail?.project.name ?? '项目'}
              artifact={artifact}
            />
          ) : null}
          {artifact.kind.startsWith('video/') ? <ArtifactLineageDetails artifact={artifact} /> : null}
        </div>
      </div>
    );
  }
  if (selection.kind === 'creative') {
    return (
      <div className="flex h-full flex-col overflow-auto">
        <div className="border-b p-3" style={{borderColor: 'var(--line)'}}>
          <div className="flex items-center gap-2"><Sparkles size={13} style={{color: 'var(--accent)'}} /><span className="text-[11px] font-semibold">创作稿</span></div>
        </div>
        <div className="space-y-3 p-3">
          <div className="text-[14px] font-semibold">{selection.creative.title}</div>
          <dl className="space-y-2">
            <InfoRow label="状态" value={creativeStatus(selection.creative.status)} />
            <InfoRow label="版本" value={`第 ${selection.creative.revision} 版`} />
            <InfoRow label="视频项目" value={selection.creative.project_id ? '已创建' : '尚未创建'} />
          </dl>
        </div>
      </div>
    );
  }
  return <Inspector detail={detail} constraints={constraints} workspace={workspace} onRefresh={onRefresh} currentCreative={currentCreative} onOpenCreative={onOpenCreative} onOpenCopilot={onOpenCopilot} />;
}

function ArtifactLocation({artifact, workspace}: {artifact: Artifact; workspace: string}) {
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<{kind: 'success' | 'error'; text: string} | null>(null);
  const canReveal = hosted && artifact.ready && Boolean(artifact.path);

  async function revealArtifact() {
    if (!canReveal || busy) return;
    setBusy(true);
    setFeedback(null);
    try {
      const result = await callCapability<{
        opened?: boolean;
        state?: string;
        blockers?: Array<{message?: string}>;
      }>('media.workbench.artifact.open', {
        workspace_root: workspace,
        artifact_id: artifact.artifact_id,
        mode: 'folder',
      });
      if (result?.state === 'blocked') {
        throw new Error(result.blockers?.[0]?.message || '系统未能打开文件夹');
      }
      if (result?.opened !== true) throw new Error('系统未能打开产物');
      setFeedback({kind: 'success', text: '已在文件管理器中打开所在文件夹。'});
    } catch (error) {
      setFeedback({kind: 'error', text: humanizeArtifactLocationError(error)});
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="space-y-2 border-t pt-3" style={{borderColor: 'var(--line)'}} aria-label="文件位置">
      <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>文件位置</div>
      <div className="break-all font-mono text-[9px] leading-4" style={{color: 'var(--fg-muted)'}} title={artifact.path || undefined}>
        {artifact.path || '未登记'}
      </div>
      <button
        type="button"
        className="btn w-full"
        onClick={() => void revealArtifact()}
        disabled={!canReveal || busy}
        title={!hosted ? '本地文件定位仅在 Agent 中可用' : !artifact.ready ? '产物尚未就绪' : !artifact.path ? '未登记文件位置' : '在文件管理器中显示此文件'}
      >
        <FolderOpen size={12} />{busy ? '正在打开…' : '在文件夹中显示'}
      </button>
      {!hosted ? <p className="text-[10px]" style={{color: 'var(--fg-dim)'}}>本地文件定位仅在 Agent 中可用。</p> : null}
      {feedback ? <p role="status" aria-live="polite" className="text-[10px] leading-4" style={{color: feedback.kind === 'error' ? 'var(--err)' : 'var(--ok)'}}>{feedback.text}</p> : null}
    </section>
  );
}

function humanizeArtifactLocationError(error: unknown): string {
  const message = error instanceof Error ? error.message.toLowerCase() : String(error).toLowerCase();
  if (message.includes('artifact file is missing')) return '登记的文件已不存在，请刷新项目核对产物状态。';
  if (message.includes('artifact not found')) return '产物登记已失效或尚未就绪，请刷新项目后重试。';
  if (message.includes('outside workspace') || message.includes('must stay inside')) return '文件位于当前工作区之外，无法从创作台定位。';
  if (message.includes('artifact_open_failed') || message.includes('系统未能打开产物')) return '系统未能打开文件夹，请根据上方路径手动查找。';
  return '无法定位产物文件，请检查文件位置后重试。';
}

function ArtifactLineageDetails({artifact}: {artifact: Artifact}) {
  const lineage = artifact.lineage;
  return (
    <section className="border-t pt-3" style={{borderColor: 'var(--line)'}} aria-label="生成来源">
      <div className="mb-2 flex items-center gap-2 text-[11px] font-semibold"><FileVideo size={13} style={{color: 'var(--accent)'}} />生成来源</div>
      {lineage ? <>
        <dl className="space-y-2">
          <InfoRow label="项目版本" value={lineage.project_revision ? `第 ${lineage.project_revision} 版` : '未记录'} />
          <InfoRow label="创作稿" value={lineage.source_creative_id ? `${lineage.source_creative_id}${lineage.source_creative_revision ? ` · 第 ${lineage.source_creative_revision} 版` : ''}` : '未关联'} />
          <InfoRow label="渲染器" value={humanizeRenderer(artifact.renderer)} />
          <InfoRow label="输入约定" value={lineage.renderer_input_contract_id ? `${lineage.renderer_input_contract_id}${lineage.renderer_input_contract_version ? ` · ${lineage.renderer_input_contract_version}` : ''}` : '未记录'} />
          <InfoRow label="输入校验" value={humanizeInputValidation(lineage.renderer_input_validation)} />
        </dl>
        <details className="mt-3 text-[10px]" style={{color: 'var(--fg-dim)'}}>
          <summary className="cursor-pointer">校验信息</summary>
          <dl className="mt-2 space-y-2">
            <InfoRow label="数据投影" value={lineage.renderer_input_projection || '—'} />
            <HashRow label="源码摘要" value={lineage.source_hash} />
            <HashRow label="创作稿摘要" value={lineage.source_creative_hash} />
            <HashRow label="输入摘要" value={lineage.renderer_input_data_sha256} />
          </dl>
        </details>
      </> : <p className="text-[10.5px] leading-5" style={{color: 'var(--fg-dim)'}}>生成时未记录来源版本；无法回查创作稿和渲染输入。</p>}
    </section>
  );
}

function HashRow({label, value}: {label: string; value?: string}) {
  return value ? <div className="border-b pb-2" style={{borderColor: 'var(--line)'}}><dt className="mb-1">{label}</dt><dd className="break-all font-mono text-[9px]" title={value}>{value}</dd></div> : null;
}

function humanizeRenderer(renderer?: string): string {
  if (renderer === 'browser-code') return '浏览器代码渲染';
  if (renderer === 'browser-code-web') return '网页播放版渲染';
  if (renderer?.startsWith('template')) return '模板渲染';
  return renderer || '未记录';
}

function humanizeInputValidation(status?: string): string {
  if (status === 'verified') return '已验证';
  if (status === 'schema_validated') return '已通过结构校验';
  if (status === 'unverified') return '未验证';
  return status || '未记录';
}

function InfoRow({label, value}: {label: string; value: string}) {
  return (
    <div className="flex items-start gap-3 border-b pb-2 text-[10.5px]" style={{borderColor: 'var(--line)'}}>
      <dt className="w-16 shrink-0" style={{color: 'var(--fg-dim)'}}>{label}</dt>
      <dd className="min-w-0 flex-1 break-words text-right" style={{color: 'var(--fg-muted)'}}>{value}</dd>
    </div>
  );
}

function humanizeArtifactKind(kind: string): string {
  if (kind.startsWith('video/')) return '成片视频';
  if (kind.startsWith('image/')) return '图片素材';
  if (kind.startsWith('audio/')) return '音频素材';
  if (kind.startsWith('preview/')) return '审查图';
  return kind || '未知素材';
}

function formatBytes(size: number): string {
  if (!Number.isFinite(size) || size <= 0) return '—';
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function creativeStatus(status: string): string {
  if (status === 'approved') return '已确认';
  if (status === 'materialized') return '已创建项目';
  return '草稿';
}
