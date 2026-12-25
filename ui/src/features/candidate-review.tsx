import {useEffect, useRef, useState} from 'react';
import {callCapability} from '../api/capability';
import {UserError} from '../components/ui';
import {retryCapacity} from '../utils/capability-retry';
import {approvedVideoCover, candidateFeedbackPrefix, candidateLabel, candidateRevisionState, matchesTimelineVersion} from '../utils/delivery-candidate';
import {videoArtifacts, qaStatusView} from '../utils/project-status';
import {ArtifactVideo} from './artifact-video';
import type {Timeline} from './timeline/types';
import type {Artifact, ProjectSummary} from '../types';
import {TIMELINE_FOCUS_EVENT} from './cross-view-selection';

type ReviewComment = {id: string; frame: number; timecode: string; text: string; status: string};

export function CandidateReview({project, workspace, artifacts, onRefresh, onExport, initialCandidate}: {
  project: ProjectSummary; workspace: string; artifacts: Artifact[]; onRefresh: () => void | Promise<void>; onExport?: () => void;
  initialCandidate?: {artifactId: string; seconds: number};
}) {
  const candidates = videoArtifacts(artifacts).filter((item) => item.ready !== false);
  const [selectedId, setSelectedId] = useState(initialCandidate?.artifactId || '');
  const [retry, setRetry] = useState(0);
  // ReviewPane keys this session by workspace and project. Never reuse a draft for a replaced file.
  const [drafts, setDrafts] = useState<Record<string, {time: number; note: string}>>({});
  const [comments, setComments] = useState<ReviewComment[]>([]);
  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [timelineHash, setTimelineHash] = useState('');
  const [loadingVersion, setLoadingVersion] = useState(true);
  const [versionError, setVersionError] = useState(false);
  const [versionAttempt, setVersionAttempt] = useState(0);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const currentExports = candidates.filter(item => matchesTimelineVersion(item, timeline?.revision, timelineHash));
  const current = currentExports[0];
  const historical = candidates.filter(item => !currentExports.includes(item));
  const alternateExports = currentExports.slice(1);
  const selected = selectedId ? candidates.find(item => item.artifact_id === selectedId) : current;
  const missingSelection = Boolean(selectedId && !selected);
  const cover = approvedVideoCover(artifacts, selected);
  const isCurrentExport = Boolean(selected && currentExports.includes(selected));
  const player = useRef<HTMLVideoElement>(null);
  const newestExport = candidates[0]?.artifact_id ?? '';
  const qa = qaStatusView(selected ? [selected] : []);
  const prefix = selected ? candidateFeedbackPrefix(selected) : '';
  const initialTime = initialCandidate && initialCandidate.artifactId === selected?.artifact_id ? initialCandidate.seconds : 0;
  const {time, note} = drafts[prefix] ?? {time: initialTime, note: ''};
  function updateDraft(change: {time?: number; note?: string}) {
    if (!prefix) return;
    setDrafts(previous => ({
      ...previous, [prefix]: {...(previous[prefix] ?? {time: initialTime, note: ''}), ...change},
    }));
  }
  const setTime = (value: number) => updateDraft({time: value});
  const setNote = (value: string) => updateDraft({note: value});
  const visibleComments = comments.filter((item) => prefix && item.text.startsWith(prefix));
  const fps = timeline ? timeline.timebase.num / (timeline.timebase.den || 1) : 30;

  useEffect(() => {
    setSelectedId(initialCandidate?.artifactId || ''); setComments([]);
    setError(''); setNotice('');
    let active = true;
    const scope = {workspace_root: workspace, project_id: project.id};
    void retryCapacity(() => callCapability<{items?: ReviewComment[]}>('media.workbench.timeline.comment.list', scope), () => active)
      .then(result => { if (active) setComments(result.items ?? []); })
      .catch(reason => { if (active) setError(String(reason)); });
    return () => { active = false; };
  }, [workspace, project.id, initialCandidate?.artifactId]);

  useEffect(() => {
    setLoadingVersion(true); setVersionError(false);
    let active = true;
    const scope = {workspace_root: workspace, project_id: project.id};
    void retryCapacity(() => callCapability<{timeline?: Timeline; timeline_sha256?: string}>('media.workbench.cover.context', scope), () => active)
      .then(result => { if (active) { setTimeline(result.timeline ?? null); setTimelineHash(result.timeline_sha256 ?? ''); } })
      .catch(() => { if (active) setVersionError(true); })
      .finally(() => { if (active) setLoadingVersion(false); });
    return () => { active = false; };
  }, [workspace, project.id, newestExport, versionAttempt]);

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
      await callCapability('media.workbench.quality.artifact.record', {workspace_root: workspace, project_id: project.id, artifact_id: selected.artifact_id, sha256: selected.sha256,background:true,inspection:'deep'});
      setNotice('已启动后台复检，可在续作与交付中继续查看。');
      window.dispatchEvent(new Event('studio-checks'));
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
      <div><h2>审片{selected ? ' · ' + candidateLabel(selected) : ''}</h2><p role="status">{loadingVersion ? '正在核对当前时间线…' : versionError ? '当前时间线版本读取失败' : timeline
        ? `当前时间线第 ${timeline.revision} 版 · ${current ? '有对应成片' : '尚无对应成片'}`
        : '尚无时间线'}</p></div>
      <div className="flex flex-wrap gap-2">
        {versionError && <button type="button" className="btn" onClick={() => setVersionAttempt(value => value + 1)}>重试读取版本</button>}
        <button type="button" className="btn" onClick={() => editAt(isCurrentExport ? time : 0)}>{timeline ? '查看当前时间线' : '返回剪辑'}</button>
        {timeline && onExport && <button type="button" className="btn btn-primary" onClick={onExport}>导出当前时间线</button>}
      </div>
    </header>
    {(historical.length > 0 || alternateExports.length > 0 || missingSelection) && <label className="candidate-review-selector">{current ? '选择成片' : '历史成片'}<select className="field" value={missingSelection ? selectedId : selected === current ? '' : selectedId} disabled={Boolean(busy)} onChange={(event) => {setSelectedId(event.target.value); setError(''); setNotice('');}}>
      {missingSelection && <option value={selectedId} disabled>所选成片不可用</option>}
      <option value="">{current ? candidateLabel(current) + ' · 当前' : `选择历史成片（${historical.length}）`}</option>
      {alternateExports.length > 0 && <optgroup label="当前版其他导出">{alternateExports.map(item => <option key={item.artifact_id} value={item.artifact_id}>{candidateLabel(item)}</option>)}</optgroup>}
      {historical.length > 0 && <optgroup label="历史成片">{historical.map(item => <option key={item.artifact_id} value={item.artifact_id}>{candidateLabel(item)}</option>)}</optgroup>}
    </select></label>}
    <div className="candidate-review-body">
      <div className="candidate-review-player">
        {selected ? <>
          <ArtifactVideo key={prefix + ':' + retry} workspace={workspace} artifact={selected} player={player} onTime={setTime} onRetry={() => setRetry(value => value + 1)}
            initialSeconds={time} />
          <p>{!loadingVersion && !versionError && !isCurrentExport && '历史成片 · '}{candidateRevisionState(selected, timeline?.revision, timelineHash)}</p>
          <p>{cover ? '已确认封面 · ' + (cover.display_name || cover.title || cover.path.split(/[\\/]/).pop()) : '所选成片暂无已确认的封面'}</p>
          <p>当前时间 {time.toFixed(2)} 秒 · 画面检查：{qa.label}</p>
          <div className="flex flex-wrap gap-2"><button type="button" className="btn" disabled={Boolean(busy) || !selected.sha256} onClick={() => void checkSelected()}>{busy === 'qa' ? '检查中…' : '检查所选成片'}</button><button type="button" className="btn" onClick={() => setRetry((value) => value + 1)}>重新读取视频</button></div>
          <details><summary>文件与版本</summary><p className="break-all">{selected.path}</p><p className="break-all">{selected.sha256}</p><p>检查仅针对所选文件；时间线或创作稿变化后需重新生成并审阅。</p></details>
        </> : <div className="candidate-review-empty"><h3>{loadingVersion ? '正在读取成片版本…' : missingSelection ? '所选成片不可用' : '当前没有可播放的成片'}</h3>{!loadingVersion && !versionError && <p>{candidates.length ? '请从上方选择要审阅的成片。' : timeline ? '导出当前版后可在这里审片。' : '保存时间线并导出后可审片。'}</p>}</div>}
      </div>
      <aside className="candidate-review-notes" aria-label="时间码意见">
        <h3>时间码意见 · {visibleComments.length}</h3>
        <label>当前时间（秒）<input className="field" type="number" min={0} step={0.01} value={Number(time.toFixed(2))} disabled={!selected} onChange={(event) => {const next = Math.max(0, Number(event.target.value) || 0); setTime(next); if (player.current) player.current.currentTime = next;}} /></label>
        <label>修改意见<textarea className="field" rows={3} value={note} disabled={!selected || Boolean(busy)} onChange={(event) => setNote(event.target.value)} placeholder="例如：这里的切镜晚了半秒" /></label>
        {Object.values(drafts).some(draft => draft.note.trim()) && <p>切换成片会保留草稿。离开审片前，请在对应版本记录意见。</p>}
        <button type="button" className="btn btn-primary" disabled={!selected || !note.trim() || Boolean(busy)} onClick={() => void saveNote()}>{busy === 'note' ? '保存中…' : '记录意见'}</button>
        {!visibleComments.length ? <p>{selected ? '所选版本没有时间码意见。' : '选择成片后可记录意见。'}</p> : visibleComments.map((item) => <article key={item.id}><strong>{item.timecode} · {item.status === 'resolved' ? '已处理' : '待处理'}</strong><p>{item.text.slice(prefix.length).trim()}</p><div className="flex flex-wrap gap-2"><button type="button" className="btn" onClick={() => {const seconds = item.frame / fps; setTime(seconds); if (player.current) player.current.currentTime = seconds;}}>播放此处</button>{isCurrentExport && <button type="button" className="btn" onClick={() => editAt(item.frame / fps)}>到时间线此处</button>}<button type="button" className="btn" disabled={Boolean(busy) || item.status === 'resolved'} onClick={() => void resolve(item.id)}>标记已处理</button></div></article>)}
      </aside>
    </div>
    <UserError error={error} context="成片审阅" compact />{notice ? <p role="status">{notice}</p> : null}
  </section>;
}
