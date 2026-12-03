import {useEffect, useMemo, useState} from 'react';
import {AlertTriangle, CheckCircle2, FileArchive, FolderInput, Loader2, PackageCheck, RefreshCw, ShieldCheck} from 'lucide-react';
import {callCapability} from '../api/capability';
import type {AssetPack, ProjectSummary} from '../types';
import {
  assetPackContract,
  findContractAssetPack,
  projectsInWorkspace,
  reusableAssetPackageOutput,
  reusableAssetPayloadAvailable,
  type ReusableAssetRecord,
  type ReusableAssetResolution,
} from './reusable-asset-payload';

type CapabilityIssue = {message?: string; code?: string; path?: string};
type PendingPackage = {path: string; sha256: string; resourceIDs: string[]};
type MaterializedState = {state: string; path?: string; recordVerified: boolean};

function issueText(value: unknown): string {
  if (!value || typeof value !== 'object') return '';
  const result = value as {blockers?: CapabilityIssue[]; issues?: CapabilityIssue[]};
  const issues = [...(result.blockers ?? []), ...(result.issues ?? [])];
  return issues.map((issue) => issue.message || issue.code || issue.path).filter(Boolean).join('；');
}

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function assetPackKey(pack: AssetPack): string {
  return `${pack.id}@${pack.version}`;
}

export function ReusableAssetPayloadPanel({
  workspace,
  candidateID,
  assetPacks,
  assetPacksLoading,
  assetPacksError,
  onRetryAssetPacks,
}: {
  workspace: string;
  candidateID: string;
  assetPacks: AssetPack[];
  assetPacksLoading: boolean;
  assetPacksError: string | null;
  onRetryAssetPacks: () => void;
}) {
  const [asset, setAsset] = useState<ReusableAssetRecord | null>(null);
  const [resolution, setResolution] = useState<ReusableAssetResolution | null>(null);
  const [projects, setProjects] = useState<ProjectSummary[]>([]);
  const [assetLoading, setAssetLoading] = useState(true);
  const [assetError, setAssetError] = useState<string | null>(null);
  const [projectError, setProjectError] = useState<string | null>(null);
  const [selectedPackKey, setSelectedPackKey] = useState('');
  const [selectedResourceIDs, setSelectedResourceIDs] = useState<string[]>([]);
  const [targetProjectID, setTargetProjectID] = useState('');
  const [pendingPackage, setPendingPackage] = useState<PendingPackage | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [actionBusy, setActionBusy] = useState<'package' | 'bind' | 'materialize' | null>(null);
  const [materialized, setMaterialized] = useState<MaterializedState | null>(null);

  async function loadContext() {
    setAssetLoading(true);
    setAssetError(null);
    setProjectError(null);
    setActionError(null);
    setNotice(null);
    try {
      const result = await callCapability<{items?: ReusableAssetRecord[]}>('media.workbench.reusable-asset.list', {workspace_root: workspace});
      const found = result.items?.find((item) => item.candidate_id === candidateID) ?? null;
      if (!found) {
        setAsset(null);
        setResolution(null);
        setAssetError('没有找到该候选对应的正式资产记录。');
        return;
      }
      setAsset(found);
      const outcomes = await Promise.allSettled([
        callCapability<ReusableAssetResolution>('media.workbench.reusable-asset.resolve', {
          workspace_root: workspace,
          project_id: found.source_project_id,
          asset_id: found.id,
          version: found.version,
        }),
        callCapability<{items?: ProjectSummary[]}>('media.workbench.project.list', {workspace_root: workspace}),
      ]);
      const resolved = outcomes[0];
      if (resolved.status === 'fulfilled') setResolution(resolved.value);
      else {
        setResolution(null);
        setAssetError(`资产状态读取失败：${errorText(resolved.reason)}`);
      }
      const projectList = outcomes[1];
      if (projectList.status === 'fulfilled') {
        const matching = projectsInWorkspace(projectList.value.items ?? [], workspace);
        setProjects(matching);
        setTargetProjectID((current) => matching.some((project) => project.id === current) ? current : '');
      } else {
        setProjects([]);
        setProjectError(errorText(projectList.reason));
      }
    } catch (error) {
      setAsset(null);
      setResolution(null);
      setAssetError(errorText(error));
    } finally {
      setAssetLoading(false);
    }
  }

  useEffect(() => {
    setAsset(null);
    setResolution(null);
    setPendingPackage(null);
    setMaterialized(null);
    setSelectedResourceIDs([]);
    setSelectedPackKey('');
    setTargetProjectID('');
    void loadContext();
  }, [candidateID, workspace]);

  const declaredContract = asset ? assetPackContract(asset) : null;
  const fixedPack = asset && declaredContract?.kind === 'valid' ? findContractAssetPack(asset, assetPacks) : null;
  const selectedPack = declaredContract?.kind === 'valid'
    ? fixedPack
    : assetPacks.find((pack) => assetPackKey(pack) === selectedPackKey) ?? null;
  const selectedProject = projects.find((project) => project.id === targetProjectID) ?? null;
  const payloadAvailable = reusableAssetPayloadAvailable(resolution);
  const payloadResources = resolution?.payload?.resources?.length ?? resolution?.payload?.resource_ids?.length ?? 0;
  const sourceProject = projects.find((project) => project.id === asset?.source_project_id);
  const resourceSelection = useMemo(() => new Set(selectedResourceIDs), [selectedResourceIDs]);

  useEffect(() => {
    if (!asset) return;
    const contract = assetPackContract(asset);
    setSelectedPackKey(contract.kind === 'valid' ? `${contract.id}@${contract.version}` : '');
    setSelectedResourceIDs([]);
    setPendingPackage(null);
    setMaterialized(null);
  }, [asset?.id, asset?.version]);

  function toggleResource(resourceID: string) {
    setSelectedResourceIDs((current) => current.includes(resourceID)
      ? current.filter((item) => item !== resourceID)
      : [...current, resourceID]);
  }

  async function refreshResolution(currentAsset = asset) {
    if (!currentAsset) return null;
    const result = await callCapability<ReusableAssetResolution>('media.workbench.reusable-asset.resolve', {
      workspace_root: workspace,
      project_id: currentAsset.source_project_id,
      asset_id: currentAsset.id,
      version: currentAsset.version,
    });
    setResolution(result);
    return result;
  }

  async function bindPackage(packageInfo: PendingPackage) {
    if (!asset) return;
    setActionBusy('bind');
    setActionError(null);
    setNotice(null);
    try {
      const result = await callCapability<{state?: string; blockers?: CapabilityIssue[]}>('media.workbench.reusable-asset.bind-payload', {
        workspace_root: workspace,
        asset_id: asset.id,
        version: asset.version,
        package_path: packageInfo.path,
        package_sha256: packageInfo.sha256,
        resource_ids: packageInfo.resourceIDs,
      });
      if (!['bound', 'already_bound'].includes(result.state ?? '')) {
        setActionError(issueText(result) || '文件包未能关联；资产状态没有改变。');
        return;
      }
      setPendingPackage(null);
      setNotice(result.state === 'already_bound' ? '该文件包已关联。' : '文件包已关联，摘要和来源校验通过。');
      const refreshed = await refreshResolution(asset);
      if (refreshed && !reusableAssetPayloadAvailable(refreshed)) {
        setActionError(issueText(refreshed) || '关联已写入，但重新读取时未能验证文件包。');
      }
    } catch (error) {
      setActionError(errorText(error));
    } finally {
      setActionBusy(null);
    }
  }

  async function packageAndBind() {
    if (!asset || !selectedPack || selectedResourceIDs.length === 0) return;
    setActionBusy('package');
    setActionError(null);
    setNotice(null);
    const output = reusableAssetPackageOutput(asset, selectedPack, `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`);
    try {
      const packaged = await callCapability<{
        valid?: boolean;
        package_sha256?: string;
        issues?: CapabilityIssue[];
      }>('media.workbench.asset.pack', {
        workspace_root: workspace,
        pack_id: selectedPack.id,
        version: selectedPack.version,
        output,
      });
      if (packaged.valid !== true || !packaged.package_sha256) {
        setActionError(issueText(packaged) || '资源包校验未通过，尚未生成文件包。');
        return;
      }
      const nextPackage = {path: output, sha256: packaged.package_sha256, resourceIDs: [...selectedResourceIDs]};
      setPendingPackage(nextPackage);
      await bindPackage(nextPackage);
    } catch (error) {
      setActionError(errorText(error));
    } finally {
      setActionBusy(null);
    }
  }

  async function materializeToProject() {
    if (!asset || !selectedProject || !payloadAvailable) return;
    setActionBusy('materialize');
    setActionError(null);
    setNotice(null);
    setMaterialized(null);
    try {
      const result = await callCapability<{state?: string; materialized_path?: string; blockers?: CapabilityIssue[]}>(
        'media.workbench.reusable-asset.materialize',
        {workspace_root: workspace, project_id: selectedProject.id, asset_id: asset.id, version: asset.version},
      );
      if (!['materialized', 'already_materialized'].includes(result.state ?? '')) {
        setActionError(issueText(result) || '文件没有复制到项目；现有文件未被覆盖。');
        return;
      }
      const uses = await callCapability<{items?: Array<{state?: string; record?: {asset_id?: string; asset_version?: string; project_id?: string}}> }>(
        'media.workbench.reusable-asset.uses', {workspace_root: workspace, project_id: selectedProject.id},
      );
      const recordVerified = (uses.items ?? []).some((item) => item.state === 'verified'
        && item.record?.asset_id === asset.id
        && item.record?.asset_version === asset.version
        && item.record?.project_id === selectedProject.id);
      setMaterialized({state: result.state ?? 'materialized', path: result.materialized_path, recordVerified});
      setNotice(recordVerified ? '项目文件与使用记录均已核验。' : '文件已复制，但暂未核验到对应的使用记录。');
    } catch (error) {
      setActionError(errorText(error));
    } finally {
      setActionBusy(null);
    }
  }

  return (
    <section className="rounded-lg border p-3" style={{borderColor: 'var(--line-strong)', background: 'var(--ink-850)'}} aria-label="可复用文件">
      <div className="flex items-center gap-2">
        <PackageCheck size={14} style={{color: 'var(--accent)'}} />
        <div className="text-[11px] font-medium">可复用文件</div>
        {assetLoading ? <Loader2 size={12} className="animate-spin" style={{color: 'var(--fg-dim)'}} /> : null}
        <button type="button" className="icon-btn ml-auto" title="刷新资产状态" aria-label="刷新资产状态" onClick={() => void loadContext()} disabled={assetLoading || actionBusy !== null}>
          <RefreshCw size={12} />
        </button>
      </div>
      <p className="mt-1 text-[10px] leading-5" style={{color: 'var(--fg-dim)'}}>审批记录与文件内容分开保存。文件通过摘要和来源校验后，才能复制到其他项目。</p>

      {assetLoading ? <div role="status" className="mt-3 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>正在读取正式资产…</div> : null}
      {!assetLoading && assetError ? <div className="mt-3 flex items-start gap-2 text-[10px]" role="alert" style={{color: 'var(--warn)'}}><AlertTriangle size={12} className="mt-0.5 shrink-0" /><span>{assetError}</span></div> : null}
      {!assetLoading && asset ? (
        <div className="mt-3 space-y-3">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[10px]">
            <span className="font-mono">{asset.id}@{asset.version}</span>
            <span style={{color: 'var(--fg-dim)'}}>来源项目：{sourceProject?.name || asset.source_project_id}</span>
            <span className="badge" style={{color: payloadAvailable ? 'var(--ok)' : resolution?.state === 'blocked' ? 'var(--warn)' : 'var(--fg-dim)'}}>
              {payloadAvailable ? '文件包已关联' : resolution?.state === 'blocked' ? '当前不可复用' : resolution?.payload_state === 'metadata_only' ? '只有审批记录' : '正在核对文件'}
            </span>
          </div>

          {resolution?.state === 'blocked' ? (
            <div className="flex items-start gap-2 text-[10px]" role="alert" style={{color: 'var(--warn)'}}><ShieldCheck size={12} className="mt-0.5 shrink-0" /><span>{issueText(resolution) || '来源权利或资产完整性检查未通过。'}</span></div>
          ) : null}

          {!resolution && !assetError ? <div role="status" className="text-[10px]" style={{color: 'var(--fg-dim)'}}>正在核验资产权利和文件状态…</div> : null}

          {resolution?.state === 'resolved' && resolution.payload_state === 'metadata_only' ? (
            <div className="space-y-2 border-t pt-3" style={{borderColor: 'var(--line)'}}>
              <div className="text-[10px] font-medium" style={{color: 'var(--fg-muted)'}}>关联一个 Asset Pack</div>
              {declaredContract?.kind === 'invalid' ? <div className="text-[10px]" role="alert" style={{color: 'var(--warn)'}}>资产登记的资源包身份不完整，不能自动改绑。</div> : null}
              {declaredContract?.kind === 'valid' ? (
                <div className="text-[10px]" style={{color: fixedPack ? 'var(--fg-muted)' : 'var(--warn)'}}>
                  {fixedPack ? `${fixedPack.name} · ${fixedPack.id}@${fixedPack.version}` : `资源库中找不到已登记版本 ${declaredContract.id}@${declaredContract.version}`}
                </div>
              ) : (
                <label className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>资源包
                  <select className="field mt-1 w-full" value={selectedPackKey} onChange={(event) => { setSelectedPackKey(event.target.value); setSelectedResourceIDs([]); setPendingPackage(null); }} disabled={assetPacksLoading || actionBusy !== null}>
                    <option value="">选择资源包版本</option>
                    {assetPacks.map((pack) => <option key={assetPackKey(pack)} value={assetPackKey(pack)}>{pack.name} · {pack.id}@{pack.version}</option>)}
                  </select>
                </label>
              )}
              {assetPacksError ? <div className="flex flex-wrap items-center gap-2 text-[10px]" role="alert" style={{color: 'var(--warn)'}}><span>资源包列表读取失败：{assetPacksError}</span><button type="button" className="btn" onClick={onRetryAssetPacks} disabled={assetPacksLoading || actionBusy !== null}><RefreshCw size={11} />重试读取</button></div> : null}
              {selectedPack ? (
                <>
                  <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>勾选要随资产复用的内容。未勾选的资源不会复制到项目。</div>
                  <div className="max-h-36 overflow-auto border-y" style={{borderColor: 'var(--line)'}}>
                    {selectedPack.resources.map((resource) => (
                      <label key={resource.id} className="flex min-h-9 items-center gap-2 border-b px-1.5 py-1 last:border-b-0" style={{borderColor: 'var(--line)', color: 'var(--fg-muted)'}}>
                        <input type="checkbox" checked={resourceSelection.has(resource.id)} onChange={() => toggleResource(resource.id)} disabled={actionBusy !== null} />
                        <span className="min-w-0 flex-1 truncate text-[10px]" title={resource.path}>{resource.description || resource.id}<span className="ml-2 font-mono" style={{color: 'var(--fg-dim)'}}>{resource.type} · {resource.path}</span></span>
                      </label>
                    ))}
                    {!selectedPack.resources.length ? <div className="px-2 py-3 text-[10px]" style={{color: 'var(--warn)'}}>这个资源包没有可关联的资源。</div> : null}
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <button type="button" className="btn btn-primary" onClick={() => void packageAndBind()} disabled={actionBusy !== null || selectedResourceIDs.length === 0 || assetPacksLoading || (declaredContract?.kind === 'valid' && !fixedPack) || declaredContract?.kind === 'invalid'}>
                      {actionBusy === 'package' || actionBusy === 'bind' ? <Loader2 size={12} className="animate-spin" /> : <FileArchive size={12} />}
                      {actionBusy === 'package' ? '正在生成文件包…' : actionBusy === 'bind' ? '正在校验并关联…' : '生成并关联文件包'}
                    </button>
                    <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>执行时会再次核验来源许可与文件摘要。</span>
                  </div>
                </>
              ) : null}
              {pendingPackage ? (
                <div className="flex flex-wrap items-center gap-2 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>
                  <span className="min-w-0 flex-1 break-all">文件包已生成：{pendingPackage.path}</span>
                  <button type="button" className="btn" onClick={() => void bindPackage(pendingPackage)} disabled={actionBusy !== null}><RefreshCw size={11} />重试关联</button>
                </div>
              ) : null}
            </div>
          ) : null}

          {resolution?.state === 'resolved' && resolution.payload_state === 'package_available' && !payloadAvailable ? (
            <div className="text-[10px]" role="alert" style={{color: 'var(--warn)'}}>文件包解析结果缺少路径、摘要或资源清单，不能复制到项目。请刷新后重新核验。</div>
          ) : null}

          {payloadAvailable && resolution?.payload ? (
            <>
              <div className="border-t pt-3 text-[10px]" style={{borderColor: 'var(--line)'}}>
                <div className="flex items-center gap-1.5" style={{color: 'var(--ok)'}}><CheckCircle2 size={12} />文件包与所选资源已通过校验</div>
                <div className="mt-1 break-all font-mono" style={{color: 'var(--fg-dim)'}}>{resolution.payload.package_path}</div>
                <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1" style={{color: 'var(--fg-dim)'}}>
                  <span>{resolution.payload.pack_id}@{resolution.payload.pack_version}</span>
                  <span>{payloadResources} 项资源</span>
                  <span className="font-mono">SHA-256 {resolution.payload.package_sha256}</span>
                </div>
              </div>
              <div className="space-y-2 border-t pt-3" style={{borderColor: 'var(--line)'}}>
                <label className="block text-[10px]" style={{color: 'var(--fg-dim)'}}>目标项目
                  <select className="field mt-1 w-full" value={targetProjectID} onChange={(event) => { setTargetProjectID(event.target.value); setMaterialized(null); setNotice(null); }} disabled={projects.length === 0 || actionBusy !== null}>
                    <option value="">选择要复制到的项目</option>
                    {projects.map((project) => <option key={project.id} value={project.id}>{project.name} · {project.id}</option>)}
                  </select>
                </label>
                {projectError ? <div className="flex items-center gap-2 text-[10px]" role="alert" style={{color: 'var(--warn)'}}><span>项目列表读取失败：{projectError}</span><button type="button" className="btn" onClick={() => void loadContext()} disabled={assetLoading || actionBusy !== null}><RefreshCw size={11} />重试</button></div> : null}
                {!projectError && !projects.length ? <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>当前工作区没有可用的目标项目。</div> : null}
                <div className="flex flex-wrap items-center gap-2">
                  <button type="button" className="btn btn-primary" onClick={() => void materializeToProject()} disabled={!selectedProject || actionBusy !== null}>
                    {actionBusy === 'materialize' ? <Loader2 size={12} className="animate-spin" /> : <FolderInput size={12} />}
                    {actionBusy === 'materialize' ? '正在复制并校验…' : '复制到项目'}
                  </button>
                  <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>已有文件不会覆盖；目标权利会在复制前重新核验。</span>
                </div>
                {materialized ? (
                  <div className="flex items-start gap-2 text-[10px]" role="status" style={{color: materialized.recordVerified ? 'var(--ok)' : 'var(--warn)'}}>
                    {materialized.recordVerified ? <CheckCircle2 size={12} className="mt-0.5 shrink-0" /> : <AlertTriangle size={12} className="mt-0.5 shrink-0" />}
                    <span>{materialized.state === 'already_materialized' ? '项目中已有同一资产版本' : '已复制到项目'}{materialized.path ? `：${materialized.path}` : ''} · {materialized.recordVerified ? '使用记录已核验' : '使用记录待核验'}</span>
                  </div>
                ) : null}
              </div>
            </>
          ) : null}
        </div>
      ) : null}

      {actionError ? <div className="mt-3 text-[10px]" role="alert" style={{color: 'var(--warn)'}}>{actionError}</div> : null}
      {notice ? <div className="mt-2 text-[10px]" role="status" style={{color: materialized?.recordVerified === false ? 'var(--warn)' : 'var(--ok)'}}>{notice}</div> : null}
    </section>
  );
}
