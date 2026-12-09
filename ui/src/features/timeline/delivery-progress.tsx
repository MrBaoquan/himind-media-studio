import {CheckCircle2, CircleAlert, FileDown, Film, Image, XCircle} from 'lucide-react';
import {UserError} from '../../components/ui';
import {TimelineToolDialog} from './tool-dialog';
import type {TimelineRenderJob} from './render-job';

export type DeliveryProgress = {
  phase: 'render' | 'verify' | 'save' | 'cover' | 'finished' | 'partial' | 'failed' | 'cancelled';
  detail?: string;
  path?: string;
  library?: boolean;
  destination?: boolean;
};

const jobLabels: Record<string, string> = {
  queued: '排队中',
  preparing: '正在检查素材',
  encoding: '正在编码视频',
  mastering: '正在处理音频',
  verifying: '正在检查成片',
};

const phaseLabels: Record<DeliveryProgress['phase'], string> = {
  render: '正在提交导出',
  verify: '正在检查成片',
  save: '正在保存文件',
  cover: '视频已生成，等待封面',
  finished: '导出完成',
  partial: '文件已保存，交付未完成',
  failed: '导出失败',
  cancelled: '导出已取消',
};

export function DeliveryProgressDialog({task, job, hasReference, watching, cancelling, storageError, onClose, onResume, onCancel, onShowVideo, onShowCover}: {
  task: DeliveryProgress | null;
  job: TimelineRenderJob | null;
  hasReference: boolean;
  watching: boolean;
  cancelling: boolean;
  storageError: string;
  onClose: () => void;
  onResume: () => void;
  onCancel: () => void;
  onShowVideo: () => void;
  onShowCover: () => void;
}) {
  const phase = task?.phase ?? 'render';
  const active = phase === 'render' || phase === 'verify' || phase === 'save';
  const waiting = hasReference && !watching && phase !== 'verify' && phase !== 'save';
  const progress = hasReference && phase === 'render' && job && !waiting ? job.progress : undefined;
  const heading = cancelling ? '正在取消导出' : waiting ? '可恢复的导出任务'
    : phase === 'render' && hasReference && job ? (jobLabels[job.status] || '正在读取作业结果') : phaseLabels[phase];
  const Icon = phase === 'finished' ? CheckCircle2 : phase === 'cover' ? Image : phase === 'partial' || phase === 'failed' ? CircleAlert
    : phase === 'cancelled' ? XCircle : FileDown;

  return <TimelineToolDialog title="导出进度" onClose={onClose}>
    <div className="delivery-progress-content" data-export-phase={waiting ? 'recoverable' : phase} data-testid="timeline-delivery-progress">
      <div className="delivery-progress-heading" role="status">
        <Icon size={20} aria-hidden="true" />
        <strong>{heading}</strong>
        {progress !== undefined && <span aria-hidden="true">{progress}%</span>}
      </div>
      {active && !waiting && <progress aria-label="视频导出进度" aria-valuetext={progress === undefined ? heading : undefined} value={progress} max={100} />}
      {phase === 'render' && hasReference && watching && job?.message && job.message !== heading && <p>{job.message}</p>}
      {task?.detail && (phase === 'failed' ? <UserError error={task.detail} context="导出视频" compact /> : <p>{task.detail}</p>)}
      {phase === 'partial' && <p data-testid="timeline-delivery-partial" className="delivery-progress-path">{task?.path}</p>}
      {phase === 'finished' && task?.destination && <div data-testid="timeline-delivery-published">
        {task.path && <p className="delivery-progress-path">{task.path}</p>}
      </div>}
      {task?.path && phase !== 'partial' && !task.destination && <p className="delivery-progress-path">{task.path}</p>}
      {task?.library && <p>成片已保存到媒体资源库。</p>}
      {storageError && <p role="status">{storageError}</p>}
      {phase === 'cover' && <p>确认封面后可保存视频和封面。</p>}
      <div className="timeline-task-actions delivery-progress-actions">
        {hasReference && <button type="button" className="btn" disabled={cancelling} onClick={onCancel}>取消导出</button>}
        {waiting && <button type="button" className="btn btn-primary" disabled={cancelling} onClick={onResume}>继续查看进度</button>}
        {phase === 'cover' ? <button type="button" className="btn btn-primary" onClick={onShowCover}><Image size={14} />制作配套封面</button>
          : phase === 'finished' || phase === 'partial' ? <button type="button" className="btn btn-primary" onClick={onShowVideo}><Film size={14} />查看成片</button>
            : <button type="button" className={waiting ? 'btn' : 'btn btn-primary'} onClick={onClose}>{active && !waiting ? '后台继续' : '返回设置'}</button>}
      </div>
    </div>
  </TimelineToolDialog>;
}
