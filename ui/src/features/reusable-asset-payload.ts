import type {AssetPack, ProjectSummary} from '../types';

export type ReusableAssetRecord = {
  id: string;
  version: string;
  candidate_id: string;
  source_project_id: string;
  sha256?: string;
  contract?: Record<string, unknown>;
};

export type ReusableAssetResolution = {
  state?: string;
  payload_state?: string;
  payload?: {
    pack_id?: string;
    pack_version?: string;
    package_path?: string;
    package_sha256?: string;
    resource_ids?: string[];
    resources?: unknown[];
  } | null;
  blockers?: Array<{message?: string; code?: string; path?: string}>;
};

export function normalizeWorkspaceRoot(value: string): string {
  return value.replaceAll('\\', '/').replace(/\/+$/, '').toLowerCase();
}

export function assetPackContract(asset: ReusableAssetRecord): {kind: 'none'} | {kind: 'invalid'} | {kind: 'valid'; id: string; version: string} {
  const contract = asset.contract;
  if (contract?.schema !== 'himind.asset-pack.v1') return {kind: 'none'};
  const id = typeof contract.pack_id === 'string' ? contract.pack_id.trim() : '';
  const version = typeof contract.version === 'string' ? contract.version.trim() : '';
  return id && version ? {kind: 'valid', id, version} : {kind: 'invalid'};
}

export function findContractAssetPack(asset: ReusableAssetRecord, packs: AssetPack[]): AssetPack | null {
  const contract = assetPackContract(asset);
  if (contract.kind !== 'valid') return null;
  return packs.find((pack) => pack.id === contract.id && pack.version === contract.version) ?? null;
}

export function projectsInWorkspace(projects: ProjectSummary[], workspaceRoot: string): ProjectSummary[] {
  const root = normalizeWorkspaceRoot(workspaceRoot);
  if (!root) return [];
  return projects.filter((project) => project.workspace_root && normalizeWorkspaceRoot(project.workspace_root) === root);
}

export function reusableAssetPayloadAvailable(resolution: ReusableAssetResolution | null): boolean {
  const resources = resolution?.payload?.resources ?? resolution?.payload?.resource_ids;
  return resolution?.state === 'resolved'
    && resolution.payload_state === 'package_available'
    && Boolean(resolution.payload?.package_path && resolution.payload.package_sha256)
    && Array.isArray(resources)
    && resources.length > 0;
}

export function reusableAssetPackageOutput(asset: ReusableAssetRecord, pack: AssetPack, nonce: string): string {
  const safe = (value: string) => value.replace(/[^A-Za-z0-9._-]/g, '-');
  return `dist/asset-packages/reusable-${safe(asset.id)}-${safe(asset.version)}-${safe(pack.id)}-${safe(pack.version)}-${safe(nonce)}.hmpack`;
}
