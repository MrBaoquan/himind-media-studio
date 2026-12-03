import {useEffect, useState} from 'react';
import {AlertTriangle, Archive, CheckCircle2, ChevronDown, ChevronUp, Loader2, RefreshCw} from 'lucide-react';
import {callCapability, hosted} from '../api/capability';
import type {Artifact} from '../types';
import {
  MEDIA_ASSET_PACK_LICENSES,
  defaultMediaAssetPackDraft,
  existingMediaAssetPacksForArtifact,
  mediaAssetPackArtifactEligible,
  mediaAssetPackFieldErrors,
  nextMediaAssetPackVersion,
  validateMediaAssetPackDraft,
  type MediaAssetPackDraft,
  type MediaAssetPackExisting,
  type MediaAssetPackField,
} from './media-asset-pack-form';

type CapabilityIssue = {message?: string; code?: string; path?: string};
type MediaAssetPackResponse = {
  state?: string;
  pack?: {id?: string; version?: string; name?: string};
  pack_path?: string;
  source_sha256?: string;
  blockers?: CapabilityIssue[];
  validation?: {issues?: CapabilityIssue[]};
};

function issueText(value: unknown): string {
  if (!value || typeof value !== 'object') return '';
  const payload = value as MediaAssetPackResponse;
  const issues = [...(payload.blockers ?? []), ...(payload.validation?.issues ?? [])];
  return issues.map((issue) => issue.message || issue.code || issue.path).filter(Boolean).join('；');
}

function capabilityErrorText(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error);
  const lower = message.toLowerCase();
  if (lower.includes('artifact') && lower.includes('not found')) return '没有找到这个视频产物，请刷新项目后重试。';
  if (lower.includes('outside workspace')) return '视频文件不在当前工作区，无法沉淀为资产包。';
  if (lower.includes('ffmpeg')) return '预览画面生成失败，请确认本机视频处理能力后重试。';
  return message || '资产包没有创建完成，请重试。';
}

export function MediaAssetPackPanel({
  workspace,
  projectID,
  projectName,
  artifact,
}: {
  workspace: string;
  projectID: string;
  projectName: string;
  artifact: Artifact;
}) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState<MediaAssetPackDraft>(() => defaultMediaAssetPackDraft(projectName, projectID, artifact.artifact_id));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<MediaAssetPackResponse | null>(null);
  const [existingPacks, setExistingPacks] = useState<MediaAssetPackExisting[]>([]);
  const [checkingExisting, setCheckingExisting] = useState(false);
  const [touched, setTouched] = useState<ReadonlySet<MediaAssetPackField>>(() => new Set());

  useEffect(() => {
    setOpen(false);
    setDraft(defaultMediaAssetPackDraft(projectName, projectID, artifact.artifact_id));
    setBusy(false);
    setError(null);
    setCreated(null);
    setExistingPacks([]);
    setTouched(new Set());
  }, [artifact.artifact_id, projectID, projectName]);

  useEffect(() => {
    let active = true;
    if (!hosted || !workspace || !artifact.artifact_id || !artifact.sha256) {
      setExistingPacks([]);
      return () => { active = false; };
    }
    setCheckingExisting(true);
    void callCapability<{items?: MediaAssetPackExisting[]}>('media.workbench.asset.list', {workspace_root: workspace})
      .then((result) => {
        if (!active) return;
        setExistingPacks(existingMediaAssetPacksForArtifact(result.items ?? [], artifact.artifact_id, artifact.sha256));
      })
      .catch(() => {
        if (active) setExistingPacks([]);
      })
      .finally(() => {
        if (active) setCheckingExisting(false);
      });
    return () => { active = false; };
  }, [artifact.artifact_id, artifact.sha256, workspace]);

  const formID = `media-pack-form-${artifact.artifact_id}`;
  const fieldID = (field: MediaAssetPackField, suffix: 'input' | 'error') => `${formID}-${field}-${suffix}`;
  const qualityEligible = mediaAssetPackArtifactEligible(artifact.ready, artifact.quality_status, artifact.quality_report?.ok);
  const allowMockMediaPack = typeof window !== 'undefined' && new URLSearchParams(window.location.search).get('e2e-media-pack') === '1';
  const validation = validateMediaAssetPackDraft(draft, qualityEligible);
  const fieldErrors = mediaAssetPackFieldErrors(draft);
  const canCreate = Boolean((hosted || allowMockMediaPack) && !busy && !validation);
  const latestExisting = existingPacks[0] ?? null;
  const update = (key: keyof MediaAssetPackDraft, value: string) => {
    setDraft((current) => ({...current, [key]: value}));
    setError(null);
    setCreated(null);
  };
  const markTouched = (field: MediaAssetPackField) => setTouched((current) => new Set(current).add(field));
  const fieldAria = (field: MediaAssetPackField) => {
    const invalid = touched.has(field) && Boolean(fieldErrors[field]);
    return {ariaInvalid: invalid || undefined, ariaDescribedBy: invalid ? fieldID(field, 'error') : undefined};
  };

  async function createPack() {
    const problem = validateMediaAssetPackDraft(draft, qualityEligible);
    if (problem) {
      setTouched(new Set(Object.keys(fieldErrors) as MediaAssetPackField[]));
      setError(problem);
      return;
    }
    if (!hosted && !allowMockMediaPack) {
      setError('资产包写入仅在本机 Agent 中可用。');
      return;
    }
    setBusy(true);
    setError(null);
    setCreated(null);
    try {
      const result = await callCapability<MediaAssetPackResponse>('media.workbench.asset.media-pack.create', {
        workspace_root: workspace,
        project_id: projectID,
        artifact_id: artifact.artifact_id,
        pack_id: draft.packID.trim(),
        version: draft.version.trim(),
        name: draft.name.trim(),
        license: draft.license.trim(),
        description: draft.description.trim(),
        attribution: draft.attribution.trim(),
      });
      if (result.state !== 'created' && result.state !== 'already_created') {
        setError(issueText(result) || '资产包没有创建完成，请检查后重试。');
        return;
      }
      setCreated(result);
      try {
        const refreshed = await callCapability<{items?: MediaAssetPackExisting[]}>('media.workbench.asset.list', {workspace_root: workspace});
        setExistingPacks(existingMediaAssetPacksForArtifact(refreshed.items ?? [], artifact.artifact_id, artifact.sha256));
      } catch {
        setExistingPacks((current) => [
          {id: result.pack?.id ?? draft.packID, version: result.pack?.version ?? draft.version, name: result.pack?.name ?? draft.name, path: result.pack_path},
          ...current.filter((pack) => !(pack.id === (result.pack?.id ?? draft.packID) && pack.version === (result.pack?.version ?? draft.version))),
        ]);
      }
      setTouched(new Set());
    } catch (err) {
      setError(capabilityErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  function prepareNextVersion() {
    const baseVersion = created?.pack?.version || latestExisting?.version || draft.version;
    setDraft((current) => ({...current, version: nextMediaAssetPackVersion(baseVersion)}));
    setCreated(null);
    setError(null);
    setTouched(new Set());
  }

  return (
    <section className="border-t pt-3" style={{borderColor: 'var(--line)'}} aria-label="沉淀为资产包">
      <div className="flex items-start gap-2">
        <Archive size={13} className="mt-0.5 shrink-0" style={{color: 'var(--accent)'}} />
        <div className="min-w-0 flex-1">
          <div className="flex items-center justify-between gap-2">
            <div className="text-[11px] font-semibold">沉淀为资产包</div>
            <button type="button" className="icon-btn shrink-0" aria-expanded={open} aria-controls={formID} aria-label={open ? '收起资产包表单' : '展开资产包表单'} title={open ? '收起资产包表单' : '展开资产包表单'} onClick={() => setOpen((value) => !value)}>
              {open ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
            </button>
          </div>
          <p className="mt-1 text-[10px] leading-4" style={{color: 'var(--fg-dim)'}}>把已通过成片检查的视频保存到本机资产库，后续可在其他项目复用。</p>
        </div>
      </div>

      {checkingExisting ? <div className="mt-2 text-[10px]" role="status" style={{color: 'var(--fg-dim)'}}>正在核对这份成片的资产包版本…</div> : null}
      {!checkingExisting && latestExisting ? (
        <div className="mt-2 rounded-md border px-2.5 py-2 text-[10px] leading-4" role="status" style={{borderColor: 'rgba(70,180,130,.3)', background: 'rgba(70,180,130,.07)'}}>
          <div className="flex items-center gap-2" style={{color: 'var(--ok)'}}><CheckCircle2 size={12} /><strong>已沉淀为资产包</strong></div>
          <div className="mt-1 break-all" style={{color: 'var(--fg-muted)'}}>{latestExisting.name || latestExisting.id}@{latestExisting.version}</div>
          {latestExisting.path ? <div className="mt-1 break-all" style={{color: 'var(--fg-dim)'}}>{latestExisting.path}</div> : null}
          <button type="button" className="btn mt-2 w-full" onClick={() => { setOpen(true); prepareNextVersion(); }} disabled={busy}>
            <RefreshCw size={11} />新建下一版本
          </button>
        </div>
      ) : null}

      {!qualityEligible ? (
        <div className="mt-2 flex items-start gap-2 rounded-md border px-2.5 py-2 text-[10px] leading-4" style={{borderColor: 'rgba(240,190,90,.28)', background: 'rgba(240,190,90,.06)', color: 'var(--warn)'}} role="status">
          <AlertTriangle size={12} className="mt-0.5 shrink-0" />
          <span>{!artifact.ready ? '视频产物尚未就绪，暂时不能沉淀。' : '请先通过成片检查，再沉淀为资产包。'}</span>
        </div>
      ) : null}

      {open && qualityEligible ? (
        <div id={formID} className="mt-3 space-y-2">
          {artifact.quality_status === 'warning' ? <div className="text-[9.5px] leading-4" role="status" style={{color: 'var(--warn)'}}>成片检查有提醒，但已通过；资产包会保留这份检查结论。</div> : null}
          <label htmlFor={fieldID('name', 'input')} className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>资产包名称
            <input id={fieldID('name', 'input')} className="field mt-1 w-full" value={draft.name} maxLength={80} onChange={(event) => update('name', event.target.value)} onBlur={() => markTouched('name')} aria-invalid={fieldAria('name').ariaInvalid} aria-describedby={fieldAria('name').ariaDescribedBy} />
            {touched.has('name') && fieldErrors.name ? <span id={fieldID('name', 'error')} className="mt-1 block text-[9.5px] leading-4" style={{color: 'var(--warn)'}}>{fieldErrors.name}</span> : null}
          </label>
          <label htmlFor={fieldID('packID', 'input')} className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>资产包 ID
            <input id={fieldID('packID', 'input')} className="field mt-1 w-full font-mono" value={draft.packID} maxLength={64} spellCheck={false} onChange={(event) => update('packID', event.target.value.toLowerCase())} onBlur={() => markTouched('packID')} aria-invalid={fieldAria('packID').ariaInvalid} aria-describedby={fieldAria('packID').ariaDescribedBy} />
            {touched.has('packID') && fieldErrors.packID ? <span id={fieldID('packID', 'error')} className="mt-1 block text-[9.5px] leading-4" style={{color: 'var(--warn)'}}>{fieldErrors.packID}</span> : null}
          </label>
          <div className="grid grid-cols-2 gap-2">
            <label htmlFor={fieldID('version', 'input')} className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>版本
              <input id={fieldID('version', 'input')} className="field mt-1 w-full font-mono" value={draft.version} maxLength={24} onChange={(event) => update('version', event.target.value)} onBlur={() => markTouched('version')} aria-invalid={fieldAria('version').ariaInvalid} aria-describedby={fieldAria('version').ariaDescribedBy} />
              {touched.has('version') && fieldErrors.version ? <span id={fieldID('version', 'error')} className="mt-1 block text-[9.5px] leading-4" style={{color: 'var(--warn)'}}>{fieldErrors.version}</span> : null}
            </label>
            <label htmlFor={fieldID('license', 'input')} className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>制作声明
              <select id={fieldID('license', 'input')} className="field mt-1 w-full" value={draft.license} onChange={(event) => update('license', event.target.value)} onBlur={() => markTouched('license')} aria-invalid={fieldAria('license').ariaInvalid} aria-describedby={fieldAria('license').ariaDescribedBy}>
                {MEDIA_ASSET_PACK_LICENSES.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
              </select>
              {touched.has('license') && fieldErrors.license ? <span id={fieldID('license', 'error')} className="mt-1 block text-[9.5px] leading-4" style={{color: 'var(--warn)'}}>{fieldErrors.license}</span> : null}
            </label>
          </div>
          <label className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>署名（可选）
            <input className="field mt-1 w-full" value={draft.attribution} maxLength={120} onChange={(event) => update('attribution', event.target.value)} />
          </label>
          <label className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>说明（可选）
            <textarea className="field mt-1 min-h-14 w-full resize-y" value={draft.description} maxLength={240} onChange={(event) => update('description', event.target.value)} />
          </label>
          <p className="text-[9.5px] leading-4" style={{color: 'var(--fg-dim)'}}>制作声明只记录当前信息，不会自动授予公开发布或再分发权利。</p>
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" className="btn btn-primary" onClick={() => void createPack()} disabled={!canCreate} aria-busy={busy}>
              {busy ? <Loader2 size={12} className="animate-spin" /> : <Archive size={12} />}
              {busy ? '正在复制并生成预览…' : '创建资产包'}
            </button>
            {created ? <button type="button" className="btn" onClick={prepareNextVersion} disabled={busy}><RefreshCw size={11} />准备下一个版本</button> : null}
          </div>
          {!hosted && !allowMockMediaPack ? <div className="text-[10px]" role="status" style={{color: 'var(--fg-dim)'}}>仅在本机 Agent 中可创建资产包。</div> : null}
          {validation && open && !busy ? <div className="text-[10px]" role="status" style={{color: 'var(--fg-dim)'}}>{validation}</div> : null}
          {error ? <div className="flex items-start gap-2 text-[10px] leading-4" role="alert" style={{color: 'var(--warn)'}}><AlertTriangle size={12} className="mt-0.5 shrink-0" /><span>{error}</span></div> : null}
          {created ? (
            <div className="flex items-start gap-2 rounded-md border px-2.5 py-2 text-[10px] leading-4" role="status" style={{borderColor: 'rgba(70,180,130,.3)', background: 'rgba(70,180,130,.07)', color: 'var(--ok)'}}>
              <CheckCircle2 size={12} className="mt-0.5 shrink-0" />
              <span className="min-w-0">
                <strong>{created.state === 'already_created' ? '这个版本已在资产库中' : '已保存到本机资产库'}</strong>
                <span className="mt-1 block break-all" style={{color: 'var(--fg-muted)'}}>{created.pack?.id || draft.packID}@{created.pack?.version || draft.version} · {created.pack_path}</span>
              </span>
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
