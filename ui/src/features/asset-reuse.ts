export type AssetReuseContext = {
  creativeId: string;
  creativeTitle: string;
  shotId: string;
  shotLabel: string;
};

export type AssetReuseReadiness = {
  state: 'ready' | 'review' | 'blocked' | 'unknown';
  label: string;
  detail: string;
};

function asRecord(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function asText(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

function permissionState(asset: Record<string, any>, scope: string): string {
  const direct = asRecord(asset.rights).permissions;
  const nested = asRecord(asRecord(asset.provenance).rights).permissions;
  const state = asText(asRecord(direct)[scope] || asRecord(nested)[scope]).toLowerCase();
  return state === 'allowed' || state === 'denied' ? state : 'unknown';
}

export function assetReuseReadiness(pack: Record<string, any>, mediaResources: Array<Record<string, any>>): AssetReuseReadiness {
  if (!mediaResources.length) return {state: 'blocked', label: '不能作为镜头素材', detail: '资源包没有图片或视频资源。'};
  const resources = mediaResources.filter((resource) => ['image', 'video'].includes(asText(resource.type).toLowerCase()));
  if (!resources.length) return {state: 'blocked', label: '不能作为镜头素材', detail: '当前媒体资源不包含图片或视频。'};
  const sourceRefs = resources.flatMap((resource) => Array.isArray(resource.source_manifest_refs) ? resource.source_manifest_refs : []).map(asText).filter(Boolean);
  const provenanceRights = asRecord(asRecord(pack.provenance).rights);
  if (sourceRefs.length) {
    const recordedCrossProject = asText(provenanceRights.cross_project_reuse).toLowerCase();
    const crossProject = recordedCrossProject === 'allowed' || recordedCrossProject === 'denied' ? recordedCrossProject : permissionState(pack, 'cross_project_reuse');
    if (crossProject === 'denied') return {state: 'blocked', label: '跨项目复用受限', detail: '来源明确禁止跨项目复用。'};
    if (crossProject !== 'allowed') return {state: 'review', label: '使用前核对来源', detail: '来源型素材需要核验跨项目复用与公开输出权限。'};
    return {state: 'ready', label: '可进入项目复用', detail: '来源已声明跨项目复用；复制和关联时仍需再次校验。'};
  }
  const rights = asRecord(asRecord(pack.provenance).rights);
  const publicOutput = asText(rights.public_output).toLowerCase();
  const redistribution = asText(rights.redistribution).toLowerCase();
  if (publicOutput === 'denied' || redistribution === 'denied') return {state: 'blocked', label: '复用范围受限', detail: '资产记录包含禁止使用或再分发的声明。'};
  if (publicOutput === 'unknown' || redistribution === 'unknown') return {state: 'review', label: '发布前核对权利', detail: '可作为本地素材，但公开与再分发范围尚未确认。'};
  return {state: 'ready', label: '可进入项目复用', detail: '资源已登记可用；复制和关联时仍需再次校验。'};
}

export function assetReuseContextLabel(context: AssetReuseContext | null | undefined): string {
  if (!context) return '';
  return `${context.creativeTitle || context.creativeId} · ${context.shotLabel || context.shotId}`;
}



