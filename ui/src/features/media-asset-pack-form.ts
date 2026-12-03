export type MediaAssetPackDraft = {
  name: string;
  packID: string;
  version: string;
  license: string;
  description: string;
  attribution: string;
};

export type MediaAssetPackField = 'name' | 'packID' | 'version' | 'license';
export type MediaAssetPackFieldErrors = Partial<Record<MediaAssetPackField, string>>;

export const MEDIA_ASSET_PACK_LICENSES = [
  {value: '', label: '请选择制作声明'},
  {value: 'original', label: '原创 / 自有'},
  {value: 'licensed', label: '已获授权'},
  {value: 'local-study', label: '仅限本地研究'},
  {value: 'other', label: '其他 / 待确认'},
] as const;

const packIDPattern = /^[a-z0-9][a-z0-9-]{1,63}$/;
const versionPattern = /^[0-9]+\.[0-9]+\.[0-9]+$/;

function assetPackIDSegment(value: string): string {
  return value.toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/-+/g, '-').replace(/^-+|-+$/g, '');
}

function stableIdentityHash(value: string): string {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(36).padStart(7, '0');
}

export function defaultMediaAssetPackID(projectID: string, artifactID: string): string {
  const projectPart = assetPackIDSegment(projectID).slice(0, 20).replace(/-+$/g, '') || 'project';
  const artifactPart = assetPackIDSegment(artifactID).slice(-20).replace(/^-+/g, '') || 'artifact';
  const identity = stableIdentityHash(`${projectID}\0${artifactID}`);
  const compact = `${projectPart}-${artifactPart}-${identity}-final`.slice(0, 64).replace(/-+$/g, '');
  return packIDPattern.test(compact) ? compact : 'media-asset-pack';
}

export function defaultMediaAssetPackDraft(projectName: string, projectID: string, artifactID: string): MediaAssetPackDraft {
  return {
    name: `${projectName || '项目'} · 成片`,
    packID: defaultMediaAssetPackID(projectID, artifactID),
    version: '1.0.0',
    license: '',
    description: '',
    attribution: '',
  };
}

export function mediaAssetPackArtifactEligible(artifactReady: boolean, qualityStatus?: string, qualityOK?: boolean): boolean {
  return artifactReady && (qualityStatus === 'passed' || (qualityStatus === 'warning' && qualityOK === true));
}

export function mediaAssetPackFieldErrors(draft: MediaAssetPackDraft): MediaAssetPackFieldErrors {
  const errors: MediaAssetPackFieldErrors = {};
  if (!draft.name.trim()) errors.name = '请填写资产包名称。';
  if (!packIDPattern.test(draft.packID.trim())) errors.packID = '使用小写字母、数字和短横线，长度 2–64 位。';
  if (!versionPattern.test(draft.version.trim())) errors.version = '使用 1.0.0 这样的三段版本号。';
  if (!draft.license.trim()) errors.license = '请选择制作声明。';
  return errors;
}

export function validateMediaAssetPackDraft(draft: MediaAssetPackDraft, qualityEligible: boolean): string {
  if (!qualityEligible) return '请先通过成片检查，再沉淀为资产包。';
  return Object.values(mediaAssetPackFieldErrors(draft))[0] ?? '';
}

export function nextMediaAssetPackVersion(version: string): string {
  const match = version.trim().match(/^(\d+)\.(\d+)\.(\d+)$/);
  if (!match) return version;
  return `${match[1]}.${match[2]}.${(BigInt(match[3]) + 1n).toString()}`;
}

export type MediaAssetPackExisting = {
  id?: string;
  version?: string;
  name?: string;
  path?: string;
  provenance?: {
    artifact_id?: string;
    artifact_sha256?: string;
  };
  resources?: Array<{type?: string; role?: string}>;
};

function comparePackVersions(left: string, right: string): number {
  const parse = (value: string) => value.split('.').map((part) => Number.parseInt(part, 10) || 0);
  const a = parse(left);
  const b = parse(right);
  for (let index = 0; index < Math.max(a.length, b.length); index += 1) {
    const delta = (a[index] ?? 0) - (b[index] ?? 0);
    if (delta !== 0) return delta;
  }
  return 0;
}

/** Find the newest immutable pack already made from this exact artifact hash. */
export function existingMediaAssetPacksForArtifact(
  packs: MediaAssetPackExisting[],
  artifactID: string,
  artifactSHA256: string,
): MediaAssetPackExisting[] {
  const expectedSHA = artifactSHA256.trim().toLowerCase();
  if (!artifactID.trim() || !expectedSHA) return [];
  return packs
    .filter((pack) => (pack.resources ?? []).some((resource) => resource.type === 'video' && (resource.role === 'final-cut' || resource.role === 'media')))
    .filter((pack) => pack.provenance?.artifact_id === artifactID && pack.provenance.artifact_sha256?.trim().toLowerCase() === expectedSHA)
    .sort((left, right) => comparePackVersions(right.version ?? '', left.version ?? ''));
}
