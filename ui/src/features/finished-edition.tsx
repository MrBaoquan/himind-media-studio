import {candidateLabel, namingProblem, suggestedEdition, suggestedWorkTitle} from '../utils/delivery-candidate';
import {useState} from 'react';
import {callCapability} from '../api/capability';
import type {Artifact} from './timeline/types';
import {TimelineToolDialog} from './timeline/tool-dialog';

export function FinishedEdition({workspace, projectName, projectId, hash, revision, files, onClose, onRegistered}: {
  workspace: string; projectName: string; projectId: string; hash: string; revision: number; files: string[];
  onClose: () => void; onRegistered: (video: Artifact, cover?: Artifact) => void;
}) {
  const [path, setPath] = useState('');
  const [cover, setCover] = useState('');
  const [work, setWork] = useState(suggestedWorkTitle(projectName));
  const [typedTitle, setTitle] = useState<string>();
  const title = typedTitle ?? suggestedEdition(path, work);
  const problem = namingProblem(work, 50) || namingProblem(title, 24, true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [confirmed, setConfirmed] = useState(false);
  async function register() {
    if (problem || !hash || busy || !confirmed || !path.trim()) return;
    setBusy(true);
    setError('');
    try {
      const result = await callCapability<{artifact: Artifact; cover?: Artifact}>('media.workbench.artifact.register', {
        workspace_root: workspace, project_id: projectId, expected_timeline_sha256: hash,
        path: path.trim(), image_path: cover.trim() || undefined, naming: {work_title: work.trim(), edition_name: title.trim()}, artifact_role: 'delivery',
      });
      onRegistered(result.artifact, result.cover);
    } catch (e) {
      setError(e instanceof Error ? e.message : '登记失败，请核对文件。');
      setBusy(false);
    }
  }
  return <TimelineToolDialog title="登记后期成片" onClose={() => {if (!busy) onClose();}}>
    <p>从项目文件夹选择文件或输入相对路径。登记会保存新副本，保留原文件和历史版本。</p>
    <p className="edition-folder">{workspace}</p>
    <fieldset className="edition-fields" disabled={busy}>
      <label>最终视频 · MP4<input className="field" list="edition-videos" placeholder="选择或输入文件名" value={path} onChange={e => {setPath(e.target.value);setTitle(undefined);setConfirmed(false);}} /></label>
      <datalist id="edition-videos">{files.filter(s => /\.mp4$/i.test(s)).map(s => <option value={s} key={s} />)}</datalist>
      <label>已完成的封面 · 可选<input className="field" list="edition-images" placeholder="PNG 或 JPEG，不再套用模板" value={cover} onChange={e => {setCover(e.target.value);setConfirmed(false);}} /></label>
      <datalist id="edition-images">{files.filter(s => /\.(png|jpe?g)$/i.test(s)).map(s => <option value={s} key={s} />)}</datalist>
      <label>作品名<input className="field" maxLength={50} value={work} onChange={e=>setWork(e.target.value)} /></label>
      <label>版本名 · 可选<input className="field" placeholder="例如 多人展示版" maxLength={24} value={title} onChange={e => setTitle(e.target.value)} /></label>
      <label className="delivery-checkbox"><input type="checkbox" checked={confirmed} onChange={e=>setConfirmed(e.target.checked)} />我已确认所选文件对应时间线第 {revision} 版</label>
    </fieldset>
    {(problem || error) && <p role="alert">{problem || error}</p>}
    <div className="timeline-task-actions"><button type="button" className="btn btn-primary" disabled={!!problem || !path.trim() || !confirmed || busy || !hash} onClick={() => void register()}>{busy ? '正在核对文件…' : '确认登记'}</button></div>
  </TimelineToolDialog>;
}


export function RenameDelivery({workspace, projectId, projectName, video, onClose, onSaved}: {
  workspace: string; projectId: string; projectName: string; video: Artifact; onClose: () => void; onSaved: () => void;
}) {
  const [work, setWork] = useState(video.resolved_naming?.work_title || suggestedWorkTitle(projectName));
  const [edition, setEdition] = useState(video.resolved_naming?.edition_name || '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const problem = namingProblem(work, 50) || namingProblem(edition, 24, true);
  async function save() {
    if (problem || busy || !video.sha256) return;
    setBusy(true);
    try {
      await callCapability('media.workbench.delivery.rename', {
        workspace_root: workspace, project_id: projectId, artifact_id: video.artifact_id, sha256: video.sha256,
        naming: {work_title: work.trim(), edition_name: edition.trim()},
      });
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setBusy(false);
    }
  }
  return <TimelineToolDialog title="重命名成片" onClose={() => {if (!busy) onClose();}}>
    <p className="edition-folder">所选成片　{candidateLabel(video)}</p>
    <fieldset className="edition-fields" disabled={busy}>
      <label>作品名<input className="field" maxLength={50} value={work} onChange={e => {setWork(e.target.value);setError('');}} /></label>
      <label>版本名（可选）<input className="field" maxLength={24} placeholder="例如 多人展示版" value={edition} onChange={e => {setEdition(e.target.value);setError('');}} /></label>
      <p className="delivery-scope">名称会同步到项目库、审片和后续导出。项目名和已导出的文件保持不变。</p>
      {(problem || error) && <p role="alert">{problem || error}</p>}
    </fieldset>
    <div className="timeline-task-actions">
      <button type="button" className="btn" disabled={busy} onClick={onClose}>取消</button>
      <button type="button" className="btn btn-primary" disabled={busy || !!problem || !video.sha256} onClick={() => void save()}>{busy ? '保存中…' : '保存名称'}</button>
    </div>
  </TimelineToolDialog>;
}
