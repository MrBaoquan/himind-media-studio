import {useEffect, useRef, useState} from 'react';
import {callCapability} from '../api/capability';
import {UserError} from '../components/ui';
import {retryCapacity} from '../utils/capability-retry';
import {candidateFeedbackPrefix, candidateLabel, candidateRevisionState} from '../utils/delivery-candidate';
import {videoArtifacts, qaStatusView} from '../utils/project-status';
import {useArtifactBlob} from './timeline/hooks';
import type {Timeline} from './timeline/types';
import type {Artifact, ProjectSummary} from '../types';
import {TIMELINE_FOCUS_EVENT} from './cross-view-selection';

type ReviewComment = {id: string; frame: number; timecode: string; text: string; status: string};

export function CandidateReview({project, workspace, artifacts, onRefresh}: {
  project: ProjectSummary; workspace: string; artifacts: Artifact[]; onRefresh: () => void | Promise<void>;
}) {
  const candidates = videoArtifacts(artifacts).filter((item) => item.ready !== false);
  const [selectedId, setSelectedId] = useState('');
  const selected = candidates.find((item) => item.artifact_id === selectedId) || null;
  const [retry, setRetry] = useState(0);
  const [time, setTime] = useState(0);
  const [note, setNote] = useState('');
  const [comments, setComments] = useState<ReviewComment[]>([]);
  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const player = useRef<HTMLVideoElement>(null);
  const media = useArtifactBlob(workspace, selected?.artifact_id, Boolean(selected), selected?.kind, retry);
  const qa = qaStatusView(selected ? [selected] : []);
  const prefix = selected ? candidateFeedbackPrefix(selected) : '';
  const visibleComments = comments.filter((item) => prefix && item.text.startsWith(prefix));
  const fps = timeline ? timeline.timebase.num / (timeline.timebase.den || 1) : 30;

  useEffect(() => {
    setSelectedId(''); setTime(0); setNote(''); setComments([]); setTimeline(null); setError(''); setNotice('');
    let active = true;
    void (async () => {
      const loaded = await retryCapacity(() => callCapability<any>('media.workbench.timeline.get', {workspace_root: workspace, project_id: project.id}), () => active);
      if (active) setTimeline(loaded?.timeline || null);
      const listed = await retryCapacity(() => callCapability<any>('media.workbench.timeline.comment.list', {workspace_root: workspace, project_id: project.id}), () => active);
      if (active) setComments(listed?.items || []);
    })().catch((reason) => { if (active) setError(String(reason)); });
    return () => { active = false; };
  }, [workspace, project.id]);

  function editAt(seconds: number) {
    window.dispatchEvent(new CustomEvent(TIMELINE_FOCUS_EVENT, {detail: {projectId: project.id, object: {type: 'timeline_time', id: String(Math.max(0, seconds))}}}));
  }
  async function saveNote() {
    if (!selected || !note.trim() || busy) return;
    setBusy('note'); setError(''); setNotice('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.comment.add', {workspace_root: workspace, project_id: project.id, time, note: `${prefix}\n${note.trim()}`, category: 'review', timeline: timeline || undefined});
      if (result?.state !== 'ready' || !result.comment) throw new Error('意见未保存，请重试。');
      setComments((current) => [...current, result.comment]); setNote(''); setNotice('时间码意见已保存到此成片版本。');
    } catch (reason) { setError(String(reason)); } finally { setBusy(''); }
  }
  async function checkSelected() {
    if (!selected || busy) return;
    setBusy('qa'); setError(''); setNotice('');
    try {
      const result = await callCapability<any>('media.workbench.quality.artifact.record', {workspace_root: workspace, project_id: project.id, artifact_id: selected.artifact_id, sha256: selected.sha256});
      setNotice(result?.quality?.ok ? '所选成片画面检查通过；内容与权利仍需分别确认。' : '所选成片画面检查有待处理项。');
      await onRefresh();
    } catch (reason) { setError(String(reason)); } finally { setBusy(''); }
  }
  async function resolve(id: string) {
    setBusy(id); setError('');
    try {
      const result = await callCapability<any>('media.workbench.timeline.comment.resolve', {workspace_root: workspace, project_id: project.id, feedback_id: id, status: 'resolved'});
      if (result?.state !== 'ready') throw new Error('意见状态未更新，请重试。');
      setComments((current) => current.map((item) => item.id === id ? {...item, status: 'resolved'} : item));
    } catch (reason) { setError(String(reason)); } finally { setBusy(''); }
  }

  return <section className="candidate-review" aria-label="成片审阅">
    <header className="candidate-review-header">
      <div><h2>审片</h2><p>{project.name} · 选择版本后播放并记录意见</p></div>
      <button type="button" className="btn" onClick={() => editAt(time)}>返回剪辑</button>
    </header>
    <label className="candidate-review-selector">审阅成片<select className="field" value={selected?.artifact_id || ''} disabled={Boolean(busy)} onChange={(event) => {setSelectedId(event.target.value); setTime(0); setNote(''); setRetry((value) => value + 1); setError(''); setNotice('');}}>
      <option value="">选择要审阅的成片（{candidates.length}）</option>{candidates.map((item) => <option key={item.artifact_id} value={item.artifact_id}>{candidateLabel(item)}</option>)}
    </select></label>
    <div className="candidate-review-body">
      <div className="candidate-review-player">
        {selected ? <>
          {media.loading ? <p role="status">正在读取所选成片…</p> : null}
          {media.error ? <UserError error={media.error} context="读取成片" onRetry={() => setRetry((value) => value + 1)} /> : media.url ? <video key={selected.artifact_id + ':' + retry} ref={player} src={media.url} controls preload="metadata" aria-label="所选成片播放器" onTimeUpdate={(event) => setTime(event.currentTarget.currentTime)} onError={() => setError('此成片暂时无法播放。可重新读取或返回剪辑核对媒体。')} /> : null}
          <p>{candidateRevisionState(selected, timeline?.revision)}</p>
          <p>当前时间 {time.toFixed(2)} 秒 · 画面检查：{qa.label}</p>
          <div className="flex flex-wrap gap-2"><button type="button" className="btn" disabled={Boolean(busy) || !selected.sha256} onClick={() => void checkSelected()}>{busy === 'qa' ? '检查中…' : '检查所选成片'}</button><button type="button" className="btn" onClick={() => setRetry((value) => value + 1)}>重新读取视频</button></div>
          <details><summary>文件与版本</summary><p className="break-all">{selected.path}</p><p className="break-all">{selected.sha256}</p><p>检查仅针对所选文件；时间线或创作稿变化后需重新生成并审阅。</p></details>
        </> : <div className="candidate-review-empty"><h3>{candidates.length ? '选择成片开始审阅' : '还没有可审阅的成片'}</h3><p>{candidates.length ? '每份成片独立记录画面检查和时间码意见。' : '返回剪辑完成时间线，再到导出生成成片。'}</p><button type="button" className="btn" onClick={() => editAt(0)}>前往剪辑</button></div>}
      </div>
      <aside className="candidate-review-notes" aria-label="时间码意见">
        <h3>时间码意见 · {visibleComments.length}</h3>
        <label>当前时间（秒）<input className="field" type="number" min={0} step={0.01} value={Number(time.toFixed(2))} disabled={!selected} onChange={(event) => {const next = Math.max(0, Number(event.target.value) || 0); setTime(next); if (player.current) player.current.currentTime = next;}} /></label>
        <label>修改意见<textarea className="field" rows={3} value={note} disabled={!selected || Boolean(busy)} onChange={(event) => setNote(event.target.value)} placeholder="例如：这里的切镜晚了半秒" /></label>
        <button type="button" className="btn btn-primary" disabled={!selected || !note.trim() || Boolean(busy)} onClick={() => void saveNote()}>{busy === 'note' ? '保存中…' : '记录意见'}</button>
        {!visibleComments.length ? <p>所选版本没有时间码意见。</p> : visibleComments.map((item) => <article key={item.id}><strong>{item.timecode} · {item.status === 'resolved' ? '已处理' : '待处理'}</strong><p>{item.text.slice(prefix.length).trim()}</p><div className="flex flex-wrap gap-2"><button type="button" className="btn" onClick={() => {const seconds = item.frame / fps; setTime(seconds); if (player.current) player.current.currentTime = seconds;}}>播放此处</button><button type="button" className="btn" onClick={() => editAt(item.frame / fps)}>到时间线此处</button><button type="button" className="btn" disabled={Boolean(busy) || item.status === 'resolved'} onClick={() => void resolve(item.id)}>标记已处理</button></div></article>)}
      </aside>
    </div>
    <UserError error={error} context="成片审阅" compact />{notice ? <p role="status">{notice}</p> : null}
  </section>;
}
