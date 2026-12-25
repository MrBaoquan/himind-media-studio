import {useEffect, useRef} from 'react';
import {Activity, CheckCircle2, Clock3, Film, ShieldCheck, X} from 'lucide-react';
import type {ProjectDetail} from '../types';
import type {ShotJobQueueItem} from '../utils/video-job-reconciliation';
import {humanizeJobStage, humanizeJobStatus, humanizeQualityStatus} from '../utils/userFacing';
import {taskRecords, videoArtifacts} from '../utils/project-status';
import {candidateLabel} from '../utils/delivery-candidate';
import {MediaArchive} from './media-archive';

export function TaskCenter({
  open,
	workspace,
  detail,
  onClose,
  onGoReview,
  onGoDeliver,
  shotJobs = [],
  onOpenShot,
  restoreFocusOnClose = true,
}: {
  open: boolean;
	workspace?: string;
  detail: ProjectDetail | null;
  onClose: () => void;
  onGoReview: () => void;
  onGoDeliver: (artifactId: string) => void;
  shotJobs?: ShotJobQueueItem[];
  onOpenShot?: (shotId: string, action?: ShotJobQueueItem['action']) => void;
  restoreFocusOnClose?: boolean;
}) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);
  const onCloseRef = useRef(onClose);
  const restoreFocusOnCloseRef = useRef(restoreFocusOnClose);
  restoreFocusOnCloseRef.current = restoreFocusOnClose;
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;
    const activeElement = document.activeElement as HTMLElement | null;
    previousFocusRef.current = activeElement && activeElement !== document.body
      ? activeElement
      : document.querySelector<HTMLElement>('button[title="任务中心"]');
    // Keep background content out of both keyboard navigation and the accessibility tree.
    const background: Array<{element: HTMLElement; inert: boolean}> = [];
    for (let branch = dialogRef.current?.parentElement; branch?.parentElement; branch = branch.parentElement) {
      for (const sibling of branch.parentElement.children) {
        if (sibling !== branch && sibling instanceof HTMLElement) {
          background.push({element: sibling, inert: sibling.inert});
          sibling.inert = true;
        }
      }
      if (branch.parentElement === document.body) break;
    }
    const focusTimer = window.setTimeout(() => closeRef.current?.focus(), 0);
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing) return;
      if (event.key === 'Escape') {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== 'Tab' || !dialogRef.current) return;
      const focusable = [...dialogRef.current.querySelectorAll<HTMLElement>('button:not(:disabled), summary, a[href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])')]
        .filter((element) => element.offsetParent !== null);
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => {
      window.clearTimeout(focusTimer);
      document.removeEventListener('keydown', onKeyDown);
      for (const {element, inert} of background) element.inert = inert;
      const returnTarget = previousFocusRef.current;
      window.requestAnimationFrame(() => {
        if (restoreFocusOnCloseRef.current && returnTarget?.isConnected) returnTarget.focus();
      });
    };
  }, [open]);

  if (!open) return null;
  const jobs = taskRecords(detail?.jobs);
  const videos = videoArtifacts(detail?.artifacts ?? []);
  const previews = (detail?.artifacts ?? []).filter((item) => item.kind.startsWith('preview/'));
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center" style={{background: 'rgba(0,0,0,.42)'}} onClick={onClose}>
      <div ref={dialogRef} className="task-center-dialog flex min-h-0 w-[min(720px,92vw)] max-h-[82vh] flex-col overflow-hidden rounded-xl border" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-modal="true" aria-labelledby="task-center-title">
        <div className="flex items-center gap-2 border-b px-4 py-3" style={{borderColor: 'var(--line)'}}>
          <Activity size={14} style={{color: 'var(--accent)'}} />
          <strong id="task-center-title" className="text-[13px]">任务中心</strong>
          <span className="badge" data-task-center-count>{jobs.length + shotJobs.length}</span>
          <button ref={closeRef} type="button" className="icon-btn ml-auto" onClick={onClose} aria-label="关闭任务中心"><X size={14} /></button>
        </div>
        <div className="task-center-content min-h-0 overflow-auto p-4" tabIndex={0} role="region" aria-label="任务和成片">
          <section className="mb-4" data-shot-job-queue>
            <div className="mb-2 flex flex-wrap items-center gap-2 text-[12px] font-semibold" style={{color: 'var(--fg-dim)'}}>
              <span>镜头生成任务</span>
              <span className="badge">{shotJobs.length}</span>
              {shotJobs.filter((item) => item.category === 'running').length ? <span className="badge" style={{color: 'var(--warn)'}}>运行中 {shotJobs.filter((item) => item.category === 'running').length}</span> : null}
              {shotJobs.filter((item) => item.category === 'awaiting_archive').length ? <span className="badge" style={{color: 'var(--accent)'}}>待归档 {shotJobs.filter((item) => item.category === 'awaiting_archive').length}</span> : null}
              {shotJobs.filter((item) => item.category === 'failed').length ? <span className="badge" style={{color: 'var(--err)'}}>失败 {shotJobs.filter((item) => item.category === 'failed').length}</span> : null}
            </div>
            {shotJobs.length ? <div className="space-y-2">{shotJobs.map((item) => (
              <div key={`${item.shotId}-${item.jobId}`} className="flex flex-wrap items-center gap-3 rounded-lg border p-3" data-shot-job={item.shotId} data-shot-job-category={item.category} style={{borderColor: item.category === 'failed' ? 'rgba(230,80,80,.35)' : item.category === 'running' ? 'rgba(230,189,62,.3)' : 'var(--line)'}}>
                <button type="button" className="flex min-w-0 flex-1 basis-64 items-center gap-2 text-left" data-open-shot={item.shotId} data-open-shot-action="open" onClick={() => onOpenShot?.(item.shotId, 'open')}>
                  <JobIcon status={item.category === 'awaiting_archive' ? 'completed' : item.category} />
                  <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><span className="block text-[13px] font-medium" data-shot-job-title>{item.title || item.shotId}</span><span className="mt-0.5 block text-[12px]" style={{color: 'var(--fg-muted)'}}>{shotJobCategoryLabel(item.category)}{item.category === 'running' ? ` · ${item.progress}%` : ''}{item.resolution ? ` · ${item.resolution}` : ''}</span></span>
                </button>
                <button type="button" className="btn h-7 shrink-0" data-shot-job-action={item.action} onClick={() => onOpenShot?.(item.shotId, item.action)} aria-label={`${shotJobActionLabel(item.action)}：${item.title || item.shotId}`} title={shotJobActionLabel(item.action)}>{shotJobActionLabel(item.action)}</button>
              </div>
            ))}</div> : <EmptyLine text="当前稿件没有镜头生成任务" />}
          </section>
          <section>
            <div className="mb-2 text-[12px] font-semibold" style={{color: 'var(--fg-dim)'}}>运行与历史</div>
            {jobs.length ? <div className="space-y-2">{jobs.map((job) => (
              <div key={job.job_id} className="rounded-lg border p-3" style={{borderColor: 'var(--line)'}}>
                <div className="flex items-center gap-2">
                  <JobIcon status={job.status} />
                  <span className="text-[13px] font-medium">{humanizeJobStage(job.stage)}</span>
                  <span className="ml-auto text-[12px]" style={{color: 'var(--fg-muted)'}}>{humanizeJobStatus(job.status)}{!['failed', 'error', 'cancelled', 'canceled'].includes(job.status) ? ` · ${job.progress ?? 0}%` : ''}</span>
                </div>
                {job.message ? <div className="mt-1 text-[13px]" style={{color: 'var(--fg-muted)'}}>{summarizeJobMessage(job.message, job.status)}</div> : null}
                {job.message && summarizeJobMessage(job.message, job.status) !== job.message ? <details className="mt-1 text-[12px]" style={{color: 'var(--fg-dim)'}}><summary className="cursor-pointer">诊断详情</summary><pre className="mt-1 max-h-24 overflow-auto whitespace-pre-wrap break-all">{job.message}</pre></details> : null}
                {!['failed', 'error', 'cancelled', 'canceled'].includes(job.status) ? <div className="mt-2 h-1 overflow-hidden rounded-full" style={{background: 'var(--ink-800)'}}>
                  <div className="h-full rounded-full" style={{width: `${Math.max(0, Math.min(100, job.progress ?? 0))}%`, background: job.status === 'failed' ? 'var(--err)' : 'var(--accent)'}} />
                </div> : null}
              </div>
            ))}</div> : <EmptyLine text="还没有任务记录" />}
          </section>

          {workspace ? <MediaArchive workspace={workspace} /> : null}
          <section className="mt-4">
            <div className="mb-2 text-[12px] font-semibold" style={{color: 'var(--fg-dim)'}}>成片</div>
            {videos.length ? <div className="space-y-2">{videos.map((artifact) => (
              <button key={artifact.artifact_id} type="button" disabled={artifact.ready === false} aria-label={`${artifact.ready === false ? '成片不可用' : '打开导出设置'} · ${candidateLabel(artifact)}`} className="flex w-full items-center gap-2 rounded-lg border p-3 text-left" style={{borderColor: 'var(--line)'}} onClick={() => onGoDeliver(artifact.artifact_id)}>
                <Film size={13} style={{color: 'var(--accent)'}} />
                <span className="min-w-0 flex-1 text-[13px] break-words">{candidateLabel(artifact)}</span>
                <span className="badge">{artifact.ready === false ? '不可用' : artifact.quality_status ? humanizeQualityStatus(artifact.quality_status) : '待检查'}</span>
              </button>
            ))}</div> : <EmptyLine text="还没有成片" />}
          </section>

          <section className="mt-4">
            <div className="mb-2 text-[12px] font-semibold" style={{color: 'var(--fg-dim)'}}>审片资料</div>
            {previews.length ? (
              <button type="button" className="flex w-full items-center gap-2 rounded-lg border p-3 text-left" style={{borderColor: 'var(--line)'}} onClick={onGoReview}>
                <ShieldCheck size={13} style={{color: 'var(--accent)'}} />
                <span className="text-[13px]">{previews.length} 个审片画面与检查记录</span>
                <span className="ml-auto text-[12px]" style={{color: 'var(--fg-dim)'}}>去审片</span>
              </button>
            ) : <EmptyLine text="还没有审查材料" />}
          </section>
        </div>
      </div>
    </div>
  );
}

function shotJobCategoryLabel(category: ShotJobQueueItem['category']): string {
  if (category === 'running') return '运行中';
  if (category === 'awaiting_archive') return '已完成，待归档';
  if (category === 'failed') return '失败，需重试';
  if (category === 'canceled') return '已取消';
  return '已保存';
}

function shotJobActionLabel(action: ShotJobQueueItem['action']): string {
  if (action === 'archive') return '打开镜头归档';
  if (action === 'retry') return '打开镜头重试';
  if (action === 'wait') return '打开查看';
  return '打开镜头';
}
function JobIcon({status}: {status: string}) {
  if (['completed', 'succeeded', 'success', 'complete', 'done'].includes(status)) return <CheckCircle2 size={13} style={{color: 'var(--ok)'}} />;
  if (['failed', 'error'].includes(status)) return <X size={13} style={{color: 'var(--err)'}} />;
  if (['cancelled', 'canceled'].includes(status)) return <X size={13} style={{color: 'var(--fg-muted)'}} />;
  return <Clock3 size={13} style={{color: 'var(--warn)'}} />;
}

function summarizeJobMessage(message: string, status: string): string {
  // Workers may retain their last running message after cancellation.
  if (['cancelled', 'canceled'].includes(status.trim().toLowerCase())) return '任务已取消。';
  const firstLine = message.split(/\r?\n/).find((line) => line.trim())?.trim() || '任务正在处理';
  if (message.includes('Remotion 渲染失败') || /file:\/\/|node:internal|\bEPERM\b|\bEOF\b|\.(?:mjs|cjs|tsx?|go|rs):\d/i.test(message)) return '渲染任务失败。展开诊断查看原因，再到导出页重试。';
  return firstLine.length > 160 ? `${firstLine.slice(0, 160)}…` : firstLine;
}

function EmptyLine({text}: {text: string}) {
  return <div className="rounded-lg border px-3 py-4 text-center text-[12px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>{text}</div>;
}
