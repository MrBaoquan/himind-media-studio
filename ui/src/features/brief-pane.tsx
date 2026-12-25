import {editingRules, profileFor} from '../utils/editing-profile';
import type {ProjectAccountSpace} from '../types';
import {useRef, useState} from 'react';
import {ArrowRight, Clapperboard, ExternalLink, Film, FolderKanban, Sparkles, UserRound} from 'lucide-react';
import type {ProjectDetail, ProjectSummary} from '../types';
import {ProjectBriefEditor} from './project-brief-editor';
import {humanizeStyle, humanizeTemplate} from '../utils/userFacing';
import {videoArtifacts} from '../utils/project-status';

export function BriefPane({
  account, actualSeconds, timelineRevision, onEdit,
  detail,
  onNext,
  onOpenCreative,
  onOpenCopilot,
  latestSourceRevision,
  workspace,
  onBriefSaved,
}: {
  account?: ProjectAccountSpace;
  actualSeconds?: number;
  timelineRevision?: number;
  onEdit: () => void;
  detail: ProjectDetail;
  workspace: string;
  onBriefSaved: (project: ProjectSummary) => void;
  latestSourceRevision?: number;
  onNext: () => void;
  onOpenCreative: () => void;
  onOpenCopilot: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const recipe = detail.project.recipe;
  const plan = detail.plan;
  const brief = {...plan?.brief, ...detail.brief};
  const narrative = plan?.narrative;
  const sourceCreative = detail.project.source_creative_id;
  const duration = brief?.duration_seconds ?? recipe?.duration_seconds ?? detail.project.duration_seconds;
  const goal = detail.brief?.goal || detail.project.creative_brief || plan?.brief?.goal || detail.project.description || '';
  const plannedGoal = plan?.brief?.goal;
  const videos = videoArtifacts(detail.artifacts ?? []);
  const quickCut = detail.project.mode === 'source_cut';
  const latest = videos[0];
  const paired = latest && detail.artifacts?.some(a => a.role === 'cover' && a.cover?.state === 'approved' &&
    a.cover.video_artifact_id === latest.artifact_id && !!latest.lineage?.timeline_sha256 && a.cover.timeline_sha256 === latest.lineage.timeline_sha256);
  const hasCreativeContext = Boolean(goal || sourceCreative || plan);
  const canEditGoal = detail.project.mode !== 'code';
  const primaryLabel = plan ? '查看创意' : sourceCreative ? '打开创作稿' : canEditGoal ? (goal ? '编辑需求' : '完善创作需求') : '打开创作副驾';
  const primaryAction = plan ? onNext : sourceCreative ? onOpenCreative : canEditGoal ? () => setEditing(true) : onOpenCopilot;
  function closeEditor() {
    setEditing(false);
    requestAnimationFrame(() => triggerRef.current?.focus());
  }

  return (
    <div className="h-full overflow-auto px-4 pb-8">
      <div className="mx-auto max-w-[1120px]">
        <header className="project-brief-header">
          <div className="min-w-0 flex-1">
            <div className="text-[12px] font-semibold" style={{color: 'var(--fg-dim)'}}>创作需求</div>
            <h2 className="project-brief-title mt-1 text-[20px] font-semibold">{goal || recipe?.title || detail.project.name}</h2>
            <div className="mt-1 flex flex-wrap items-center gap-2 text-[12px]" style={{color: 'var(--fg-dim)'}}>
              {quickCut && !detail.project.template_id && !detail.project.style_id && !detail.project.style_pack ? <span>素材快剪</span> : <><span>{humanizeTemplate(detail.project.template_id)}</span>
              <span>·</span>
              <span>{humanizeStyle(detail.project.style_id ?? detail.project.style_pack)}</span></>}
              <span>·</span>
              <span>项目资料 v{detail.project.revision}</span>
              {sourceCreative ? <><span>·</span><span>已应用创作稿第 {detail.project.source_creative_revision ?? '?'} 版{latestSourceRevision && latestSourceRevision !== detail.project.source_creative_revision ? ` · 最新第 ${latestSourceRevision} 版尚未应用` : ''}</span></> : null}
            </div>
          </div>
          <button ref={triggerRef} type="button" className={`btn ${editing || detail.project.mode === 'source_cut' ? '' : 'btn-primary'} shrink-0`} disabled={editing} onClick={primaryAction}>
            {plan ? <ArrowRight size={12} /> : sourceCreative ? <ExternalLink size={12} /> : <Sparkles size={12} />}
            {primaryLabel}
          </button>
        </header>

        {detail.project.mode === 'source_cut' && <section className="quickcut-overview">
          <div><strong>{account?.name || '当前项目'} · {timelineRevision ? '时间线 v' + timelineRevision : '尚未剪辑'}</strong>
            <p>{actualSeconds ? '当前剪辑 ' + actualSeconds + ' 秒' : '请先选择素材'} · {videos.length} 份成片 · {!latest ? '待生成视频' : paired ? '最新成片已关联封面' : '最新成片待关联封面'}</p>
            <p>账号规则 · {editingRules(profileFor(account))}</p></div>
          <button type="button" className="btn btn-primary" onClick={onEdit}>{actualSeconds ? '继续剪辑' : '选择素材'}</button>
        </section>}
        {editing ? <ProjectBriefEditor workspace={workspace} project={detail.project} onSaved={onBriefSaved} onClose={closeEditor} /> : null}

        <div className="grid gap-3 lg:grid-cols-3">
          <section className="surface p-4 lg:col-span-2">
            <div className="text-[11px] font-semibold" style={{color: 'var(--fg-muted)'}}>创作目标</div>
            <div className="mt-2 text-[13px] leading-6">{goal || recipe?.subtitle || (quickCut ? '可直接用项目原片剪辑，需要补充目标时点击「完善创作需求」。' : '还没有明确目标。先在创作稿中补齐目标、受众和平台。')}</div>
            {plannedGoal && plannedGoal !== goal ? <div className="mt-3 text-[12px] leading-6" style={{color: 'var(--fg-muted)'}}>创意计划中的目标：{plannedGoal}</div> : null}
            {narrative?.thesis ? (
              <div className="mt-4 rounded-lg border p-3" style={{borderColor: 'var(--line)', background: 'var(--ink-950)'}}>
                <div className="text-[10px] font-semibold uppercase tracking-[0.1em]" style={{color: 'var(--fg-dim)'}}>计划主张</div>
                <div className="mt-1 text-[12.5px] leading-6">{narrative.thesis}</div>
              </div>
            ) : null}
            <div className="mt-4 grid gap-2 sm:grid-cols-2">
              <div className="rounded-lg border p-3" style={{borderColor: 'var(--line)'}}>
                <div className="flex items-center gap-1.5 text-[10px]" style={{color: 'var(--fg-dim)'}}><UserRound size={11} /> 受众</div>
                <div className="mt-1 text-[12px]">{brief?.audience || '未指定'}</div>
              </div>
              <div className="rounded-lg border p-3" style={{borderColor: 'var(--line)'}}>
                <div className="flex items-center gap-1.5 text-[10px]" style={{color: 'var(--fg-dim)'}}><Film size={11} /> 平台 / 画幅</div>
                <div className="mt-1 text-[12px]">{brief?.platform || '未指定'}{recipe ? ` · ${recipe.canvas.width}×${recipe.canvas.height}` : ''}</div>
              </div>
              <div className="rounded-lg border p-3" style={{borderColor: 'var(--line)'}}>
                <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>{quickCut ? '需求目标时长' : '目标时长'}</div>
                <div className="mt-1 text-[12px]">{duration ? `${duration} 秒` : '未指定'}</div>
              </div>
              <div className="rounded-lg border p-3" style={{borderColor: 'var(--line)'}}>
                <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>语气</div>
                <div className="mt-1 text-[12px]">{brief?.tone || '未指定'}</div>
              </div>
            </div>
          </section>

          <section className="surface p-4">
            <div className="flex items-center gap-2 text-[11px] font-semibold"><FolderKanban size={12} style={{color: 'var(--accent)'}} />阶段状态</div>
            <div className="mt-3 space-y-2 text-[11px]">
              {quickCut && !plan && !detail.storyboard ? <>
                <StatusRow label="剪辑" ready={Boolean(actualSeconds)} detail={actualSeconds ? '当前 ' + actualSeconds + ' 秒' : '等待选材'} />
                <StatusRow label="最新成片" ready={Boolean(latest)} detail={latest ? latest.display_name || '已生成' : '尚未生成'} />
                <StatusRow label="封面" ready={Boolean(paired)} detail={paired ? '已关联最新成片' : latest ? '待关联' : '待生成视频'} />
              </> : <>
              <StatusRow label="创意" ready={hasCreativeContext} detail={plan ? `${plan.storyboard?.shots?.length ?? 0} 个镜头` : sourceCreative ? '创作稿已关联' : '尚未生成'} />
              <StatusRow label="分镜" ready={Boolean(plan?.storyboard?.shots?.length || detail.storyboard)} detail={plan?.storyboard?.shots?.length ? `${plan.storyboard.shots.length} 个镜头` : detail.storyboard ? '已有分镜稿' : '尚未建立'} />
              <StatusRow label="预览" ready={detail.project.preview_status === 'ready'} detail={detail.project.preview_status === 'ready' ? '可预览' : '需要生成'} />
              <StatusRow label="成片" ready={videos.length > 0} detail={videos.length + ' 个文件'} />
              </>}
            </div>
            <div className="mt-4 flex flex-wrap gap-2">
              {sourceCreative ? <button type="button" className="btn" onClick={onOpenCreative}><ExternalLink size={11} />打开创作稿</button> : null}
              <button type="button" className="btn btn-ghost" onClick={onOpenCopilot}><Clapperboard size={11} />打开创作副驾</button>
            </div>
          </section>
        </div>

        {(brief?.must_include?.length || brief?.must_avoid?.length || narrative?.constraints?.length || narrative?.risk_notes?.length) ? (
          <section className="surface mt-3 p-4">
            <div className="text-[11px] font-semibold">约束与风险</div>
            <div className="mt-2 grid gap-3 md:grid-cols-2">
              <div className="space-y-1.5">
                {(brief?.must_include ?? []).map((item) => <div key={item} className="text-[11px]">必须包含 · {item}</div>)}
                {(narrative?.constraints ?? []).map((item) => <div key={item} className="text-[11px]" style={{color: 'var(--fg-muted)'}}>约束 · {item}</div>)}
              </div>
              <div className="space-y-1.5">
                {(brief?.must_avoid ?? []).map((item) => <div key={item} className="text-[11px]" style={{color: 'var(--warn)'}}>避免 · {item}</div>)}
                {(narrative?.risk_notes ?? []).map((item) => <div key={item} className="text-[11px]" style={{color: 'var(--warn)'}}>风险 · {item}</div>)}
              </div>
            </div>
          </section>
        ) : null}
      </div>
    </div>
  );
}

function StatusRow({label, ready, detail}: {label: string; ready: boolean; detail: string}) {
  return (
    <div className="flex items-center gap-2 rounded-md border px-2.5 py-2" style={{borderColor: 'var(--line)'}}>
      <span className="h-1.5 w-1.5 rounded-full" style={{background: ready ? 'var(--ok)' : 'var(--fg-dim)'}} />
      <span className="font-medium">{label}</span>
      <span className="ml-auto truncate text-[10px]" style={{color: ready ? 'var(--fg-muted)' : 'var(--fg-dim)'}}>{detail}</span>
    </div>
  );
}
