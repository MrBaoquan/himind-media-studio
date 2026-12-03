import {useState} from 'react';
import {callCapability} from '../api/capability';
import {Badge} from '../components/ui';
import {friendlyMessage, summarizeProjectRebuildPlan} from '../utils/project-rebuild-plan';
import type {ProjectRebuildPlan} from '../utils/project-rebuild-plan';

type ExecuteResult = {
  state?: string;
  blockers?: string[];
  timeline_revision?: number;
  recoverable?: boolean;
};

export function ProjectRebuildPlanPanel({workspace, projectID, creativeID}: {workspace: string; projectID: string; creativeID?: string}) {
  const [plan, setPlan] = useState<ProjectRebuildPlan | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [executeResult, setExecuteResult] = useState<ExecuteResult | null>(null);
  const view = plan ? summarizeProjectRebuildPlan(plan) : null;

  async function preview() {
    if (busy) return;
    setBusy(true); setError(''); setConfirming(false); setExecuteResult(null);
    try {
      const result = await callCapability<ProjectRebuildPlan>('media.workbench.project.rebuild.plan', {workspace_root: workspace, project_id: projectID, creative_id: creativeID});
      setPlan(result);
    } catch (failure) {
      setPlan(null); setError(failure instanceof Error ? failure.message : String(failure));
    } finally { setBusy(false); }
  }

  async function execute() {
    if (busy || !plan?.preview_token) return;
    setBusy(true); setError('');
    try {
      const result = await callCapability<ExecuteResult>('media.workbench.project.rebuild.execute', {
        workspace_root: workspace, project_id: projectID, creative_id: creativeID,
        confirmation_token: plan.preview_token, confirmed: true,
      });
      setExecuteResult(result);
      if (result.state !== 'committed' && result.state !== 'already_committed') {
        setError((result.blockers ?? []).join('；') || '执行未完成，可重新预检后重试。');
      }
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    } finally { setBusy(false); setConfirming(false); }
  }

  return <>
    <div className="mt-2 flex flex-wrap items-center gap-1.5 border-t pt-2" style={{borderColor: 'var(--line)'}}>
      <button type="button" className="btn h-6" disabled={busy || !creativeID} data-project-rebuild-plan-open onClick={() => void preview()}>{busy ? '正在预检…' : plan ? '重新预检' : '生成重建预览'}</button>
      <span className="text-[9px] leading-4" style={{color: 'var(--fg-dim)'}}>只读预检，不会写入项目或时间线</span>
    </div>
    {busy || plan || error ? <div className="mt-2 rounded border p-2" data-project-rebuild-plan={view?.state ?? (error ? 'error' : 'loading')}>
      {busy ? <div className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>正在核对页面数据和可组装镜头…</div> : null}
      {error ? <div role="alert" className="text-[9.5px] leading-4" style={{color: 'var(--err)'}}>{friendlyMessage(error)}</div> : null}
      {view ? <>
        <div className="flex flex-wrap items-center gap-1.5"><span className="text-[10px] font-semibold">重建预览</span><Badge tone={view.tone}>{view.canApply ? '可以生成计划' : '先补齐条件'}</Badge><span className="ml-auto text-[9px]" style={{color: 'var(--fg-dim)'}}>{view.revisionLabel}</span></div>
        <div className="mt-1.5 grid grid-cols-2 gap-1.5 text-[9px] leading-4">
          <div><span style={{color:'var(--fg-dim)'}}>绑定：</span>{view.boundLabel}</div>
          <div><span style={{color:'var(--fg-dim)'}}>页面输入：</span>{view.inputLabel}</div>
          <div><span style={{color:'var(--fg-dim)'}}>时间线：</span>{view.timelineLabel}</div>
          <div><span style={{color:'var(--fg-dim)'}}>素材：</span>{view.missingLabel}</div>
        </div>
        {view.blockerLabels.length ? <div className="mt-1.5 space-y-1">{view.blockerLabels.map(label => <div key={label} className="rounded px-2 py-1 text-[9px] leading-4" style={{background:'var(--err-soft)', color:'var(--fg)'}}>{label}</div>)}</div> : null}
        {view.stepLabels.length ? <div className="mt-1.5 space-y-1">{view.stepLabels.map(label => <div key={label} className="rounded px-2 py-1 text-[9px] leading-4" style={{border:'1px solid var(--line)', color:'var(--fg-muted)'}}>{label}</div>)}</div> : null}
        {view.cautionLabels.length ? <div className="mt-1.5 text-[9px] leading-4" style={{color:'var(--warn)'}}>{view.cautionLabels.join(' · ')}</div> : null}
        {view.canApply ? <div className="mt-2 border-t pt-2" style={{borderColor:'var(--line)'}}>
          {!confirming ? <button type="button" className="btn h-6" data-project-rebuild-plan-execute onClick={() => setConfirming(true)}>确认并执行</button> : <>
            <div className="text-[9px] leading-4" style={{color:'var(--fg-muted)'}}>将更新页面数据、重建时间线，并使稿件回到草稿。确认后才会写入。</div>
            <div className="mt-1 flex gap-1"><button type="button" className="btn h-6" disabled={busy} data-project-rebuild-plan-confirm onClick={() => void execute()}>确认执行两步</button><button type="button" className="btn btn-ghost h-6" onClick={() => setConfirming(false)}>取消</button></div>
          </>}
        </div> : null}
        {executeResult?.state === 'committed' || executeResult?.state === 'already_committed' ? <div className="mt-1.5 text-[9px] leading-4" style={{color:'var(--ok)'}}>重建已完成 · 时间线第 {executeResult.timeline_revision ?? '—'} 版</div> : null}
      </> : null}
    </div> : null}
  </>;
}