import {useEffect, useRef, useState} from 'react';
import {callCapability} from '../api/capability';
import {useEditorNavigationGuard, useNavigationGuard} from '../components/navigation-guard';
import type {ProjectSummary} from '../types';

export function ProjectBriefEditor({workspace, project, onSaved, onClose}: {
  workspace: string;
  project: ProjectSummary;
  onSaved: (project: ProjectSummary) => void;
  onClose: () => void;
}) {
  const [baseProject] = useState(project);
  const initialGoal = baseProject.creative_brief || '';
  const [goal, setGoal] = useState(initialGoal);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const busyRef = useRef(false);
  const {navigate} = useNavigationGuard();
  useEffect(() => { inputRef.current?.focus(); }, []);

  async function save() {
    if (busyRef.current) return false;
    if (!goal.trim()) {
      setError('请输入创作需求。');
      inputRef.current?.focus();
      return false;
    }
    busyRef.current = true;
    setBusy(true);
    setError('');
    try {
      const result = await callCapability<{project?: ProjectSummary; state?: string}>(
        'media.workbench.project.update', {
          workspace_root: workspace, project_id: baseProject.id,
          expected_updated_at: baseProject.updated_at, creative_brief: goal.trim(),
        });
      if (result.state === 'blocked' || !result.project) {
        setError('项目已更新，当前需求未保存。保留文本，刷新项目后重新编辑。');
        return false;
      }
      onSaved(result.project);
      onClose();
      return true;
    } catch {
      setError('需求未保存。文本仍保留，请重试。');
      return false;
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  }
  useEditorNavigationGuard({label: '创作需求', dirty: goal !== initialGoal, busy,
    save, discard: () => setGoal(initialGoal)});

  function close() { void navigate(onClose); }
  return <form className="project-brief-editor surface" aria-label="编辑创作需求"
    aria-busy={busy} onSubmit={event => {event.preventDefault(); void save();}}>
    <label htmlFor="project-brief-goal">创作需求</label>
    <textarea ref={inputRef} id="project-brief-goal" className="field" rows={4}
      value={goal} disabled={busy} aria-invalid={Boolean(error)}
      aria-describedby={error ? 'project-brief-error' : 'project-brief-hint'}
      placeholder="想讲什么、给谁看、希望多长"
      onChange={event => {setGoal(event.target.value); setError('');}}
      onKeyDown={event => {
        if (event.nativeEvent.isComposing) return;
        if (event.key === 'Escape') {event.preventDefault(); event.stopPropagation(); close();}
        if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {event.preventDefault(); void save();}
      }} />
    <p id="project-brief-hint">保存到当前项目；已有创意计划保留原版本。</p>
    {error ? <p id="project-brief-error" role="alert">{error}</p> : null}
    <footer><button type="button" className="btn" disabled={busy} onClick={close}>取消</button>
      <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '保存中…' : '保存需求'}</button></footer>
  </form>;
}
