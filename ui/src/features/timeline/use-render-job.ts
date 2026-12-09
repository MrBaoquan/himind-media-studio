import {useEffect, useRef, useState} from 'react';
import {callCapability} from '../../api/capability';
import {checkedRenderJob, readRenderReference, renderJobTerminal, type RenderReference, type TimelineRenderJob} from './render-job';

export class ExportDetached extends Error {}
export class ExportCancelled extends Error {}
export function useTimelineRenderJob(workspace: string, projectId: string) {
  const key = `himind.render.v1:${workspace}:${projectId}`;
  const scope = useRef(key), mounted = useRef(true), inFlight = useRef(false);
  scope.current = key;
  const load = () => {try {return readRenderReference(localStorage.getItem(key), projectId);} catch {return null;}};
  const [reference, setReference] = useState<RenderReference | null>(load);
  const [job, setJob] = useState<TimelineRenderJob | null>(null), [watching, setWatching] = useState(false);
  const [cancelling, setCancelling] = useState(false), [storageError, setStorageError] = useState('');
  const current = () => mounted.current && scope.current === key;
  useEffect(() => {
    mounted.current = true; inFlight.current = false; setReference(load()); setJob(null); setWatching(false); setCancelling(false);
    return () => {mounted.current = false;};
  }, [key]);
  const keep = (ref: RenderReference) => {
    try {localStorage.setItem(key, JSON.stringify(ref));} catch {if (current()) setStorageError('导出任务未能保存在本机，关闭后请从任务列表查询。');}
    if (current()) setReference(ref);
  };
  const forget = () => {
    try {localStorage.removeItem(key);} catch {if (current()) setStorageError('本机导出引用未能清除，重开后可再次查询确认。');}
    if (current()) setReference(null);
  };
  async function watch(ref: RenderReference, initial?: any): Promise<any> {
    let next = initial;
    while (current()) {
      const response = next ?? await callCapability<any>('media.workbench.render.status', {workspace_root: workspace, job_id: ref.job_id});
      if (!current()) throw new ExportDetached();
      const latest = checkedRenderJob(response.job, projectId, ref.job_id);
      setJob(latest);
      if (renderJobTerminal(latest)) {
        if (latest.status === 'completed') {
          if (!response.artifact || (response.artifact.artifact_id ?? response.artifact.id) !== latest.artifact_id) throw new Error('导出产物与作业不一致，请从项目产物库检查。');
          forget();
          return {...response, state: 'completed'};
        }
        forget();
        if (latest.status === 'cancelled') throw new ExportCancelled(latest.message || '未完成的文件未登记为成片。');
        throw new Error(latest.message || '导出失败，请检查素材后重试。');
      }
      await new Promise(resolve => setTimeout(resolve, 750)); next = undefined;
    }
    throw new ExportDetached();
  }
  async function run(input?: Record<string, unknown>, onAccepted?: () => void): Promise<any> {
    if (inFlight.current) throw new Error('正在查询导出，请稍候。');
    const saved = load();
    if (input && (reference || saved)) throw new Error('已有导出任务，请先查询或取消，避免重复导出。');
    inFlight.current = true; setWatching(true); setStorageError('');
    try {
      if (!input) {
        const ref = reference ?? saved;
        if (!ref) throw new Error('没有可恢复的导出任务。');
        return await watch(ref);
      }
      const response = await callCapability<any>('media.workbench.render.start', {...input, background: true});
      if (!response.job) return response;
      const accepted = checkedRenderJob(response.job, projectId);
      if (response.state === 'completed' && response.reused && accepted.status === 'completed') {
        if ((response.artifact?.artifact_id ?? response.artifact?.id) !== accepted.artifact_id) throw new Error('复用成片与作业不一致，请从项目产物库检查。');
        return response;
      }
      const ref = {job_id: accepted.job_id, project_id: projectId};
      keep(ref);
      if (current()) onAccepted?.();
      return await watch(ref, response);
    } finally {if (current()) {inFlight.current = false; setWatching(false);}}
  }
  async function cancel() {
    const ref = reference ?? load();
    if (!ref || cancelling) return;
    setCancelling(true);
    try {
      const response = await callCapability<any>('media.workbench.render.cancel', {workspace_root: workspace, job_id: ref.job_id});
      if (current()) setJob({...checkedRenderJob(response.job, projectId, ref.job_id), message: response.message || response.job.message});
    } finally {if (current()) setCancelling(false);}
  }
  return {reference, job, watching, cancelling, storageError, run, cancel};
}
