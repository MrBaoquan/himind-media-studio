import {Activity, Boxes, Flag, ShieldCheck} from 'lucide-react';
import type {ProjectDetail} from '../types';
import {humanizeJobStatus} from '../utils/userFacing';
import {activeProductionJob, completedStageCount, qaStatusView, videoArtifacts} from '../utils/project-status';

export function StatusBar({
  detail,
  hosted,
  stageDone,
  contextLabel,
}: {
  detail: ProjectDetail | null;
  hosted: boolean;
  stageDone: Record<string, boolean>;
  contextLabel?: string;
}) {
  const job = activeProductionJob(detail?.jobs ?? []);
  const videos = videoArtifacts(detail?.artifacts ?? []);
  const qa = qaStatusView(videos);
  const qaColor = qa.tone === 'ok' ? 'var(--ok)' : qa.tone === 'warn' ? 'var(--warn)' : qa.tone === 'err' ? 'var(--err)' : 'var(--fg-dim)';
  const doneStages = completedStageCount(stageDone);

  return (
    <footer
      className="studio-status-bar flex items-center gap-4 px-3 text-[10.5px]"
      style={{borderTop: '1px solid var(--line)', background: 'var(--ink-900)', color: 'var(--fg-dim)'}}
    >
      {contextLabel ? <span>{contextLabel}</span> : <><span className="flex items-center gap-1.5">
        <Activity size={11} />
        {job ? `${humanizeJobStatus(job.status)} ${job.progress}%` : '无运行任务'}
      </span>
      <span className="flex items-center gap-1.5">
        <Boxes size={11} />
        成片 {videos.length}
      </span>
      <span className="flex items-center gap-1.5" style={{color: qaColor}}>
        <ShieldCheck size={11} />
        成片检查 {qa.label}
      </span>
      <span className="flex items-center gap-1.5">
        <Flag size={11} />
        已就绪 {detail ? `${doneStages}/6` : '—'}
      </span>
      </>}
      <span className="ml-auto flex items-center gap-1.5">
        <span
          className="inline-block h-1.5 w-1.5 rounded-full"
          style={{background: hosted ? 'var(--ok)' : 'var(--warn)'}}
        />
        {hosted ? '本机服务已连接' : '浏览器预览模式'}
      </span>
    </footer>
  );
}
