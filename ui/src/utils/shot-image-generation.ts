export type GeneratedImageFile = {
  media_id?: string;
  path: string;
  mime_type?: string;
  size_bytes?: number;
  sha256?: string;
  width?: number;
  height?: number;
};

export type ShotImageGenerationResult = {
  provider: string;
  service_id: string;
  model: string;
  file: GeneratedImageFile;
};

export type PendingShotImage = {
  schema: 'himind.pending-shot-image.v1';
  workspace_root: string;
  creative_id: string;
  shot_id: string;
  request_fingerprint: string;
  prompt: string;
  reference_assets: string[];
  generated_at: string;
  result: ShotImageGenerationResult;
};

export const SHOT_IMAGE_SIZE = '1024x1536';

type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

function asRecord(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function finiteNumber(value: unknown): number | undefined {
  const number = Number(value);
  return Number.isFinite(number) && number >= 0 ? number : undefined;
}

export function normalizeShotImageResult(value: unknown): ShotImageGenerationResult {
  let payload = asRecord(value);
  for (let depth = 0; depth < 3; depth += 1) {
    const nested = asRecord(payload.structuredContent ?? payload.structured_content);
    if (!Object.keys(nested).length) break;
    payload = nested;
  }

  const file = Array.isArray(payload.files) ? asRecord(payload.files[0]) : {};
  const path = typeof file.path === 'string' ? file.path.trim() : '';
  if (!path) throw new Error('图片服务没有返回本机文件路径，无法保存到镜头');

  return {
    provider: typeof payload.provider === 'string' ? payload.provider : '',
    service_id: typeof payload.service_id === 'string' ? payload.service_id : '',
    model: typeof payload.model === 'string' ? payload.model : '',
    file: {
      media_id: typeof file.media_id === 'string' ? file.media_id : '',
      path,
      mime_type: typeof file.mime_type === 'string' ? file.mime_type : '',
      size_bytes: finiteNumber(file.size_bytes),
      sha256: typeof file.sha256 === 'string' ? file.sha256 : '',
      width: finiteNumber(file.width),
      height: finiteNumber(file.height),
    },
  };
}

export function shotImageRequestFingerprint(input: {
  creativeId: string;
  shotId: string;
  prompt: string;
  referenceAssets: string[];
  size?: string;
}): string {
  const normalized = JSON.stringify([
    input.creativeId,
    input.shotId,
    input.prompt.trim(),
    [...input.referenceAssets],
    input.size || '',
    1,
  ]);
  let hash = 2166136261;
  for (let index = 0; index < normalized.length; index += 1) {
    hash ^= normalized.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(16).padStart(8, '0');
}

export function composeShotImagePrompt(prompt: string, negativePrompt = ''): string {
  const visual = prompt.trim();
  const avoid = negativePrompt.trim();
  return avoid ? `${visual}
避免出现：${avoid}` : visual;
}

export function pendingShotImageMatchesRequest(pending: PendingShotImage, input: {
  creativeId: string;
  shotId: string;
  prompt: string;
  negativePrompt?: string;
  referenceAssets: string[];
  size?: string;
}): boolean {
  return pending.request_fingerprint === shotImageRequestFingerprint({
    creativeId: input.creativeId,
    shotId: input.shotId,
    prompt: composeShotImagePrompt(input.prompt, input.negativePrompt),
    referenceAssets: input.referenceAssets,
    size: input.size || SHOT_IMAGE_SIZE,
  });
}

export function pendingShotImageStorageKey(workspaceRoot: string, creativeId: string, shotId: string): string {
  return `himind:pending-shot-image:v1:${encodeURIComponent(workspaceRoot)}:${encodeURIComponent(creativeId)}:${encodeURIComponent(shotId)}`;
}

export function makePendingShotImage(input: {
  workspaceRoot: string;
  creativeId: string;
  shotId: string;
  requestFingerprint: string;
  prompt: string;
  referenceAssets: string[];
  result: unknown;
  generatedAt?: string;
}): PendingShotImage {
  return {
    schema: 'himind.pending-shot-image.v1',
    workspace_root: input.workspaceRoot,
    creative_id: input.creativeId,
    shot_id: input.shotId,
    request_fingerprint: input.requestFingerprint,
    prompt: input.prompt,
    reference_assets: [...input.referenceAssets],
    generated_at: input.generatedAt || new Date().toISOString(),
    result: normalizeShotImageResult(input.result),
  };
}

export async function createOrAttachShotImage<T>(
  existing: PendingShotImage | null,
  actions: {
    generate: () => Promise<PendingShotImage>;
    remember: (pending: PendingShotImage) => void;
    attach: (pending: PendingShotImage) => Promise<T>;
  },
): Promise<{pending: PendingShotImage; generated: boolean; attachment?: T; error?: unknown}> {
  const generated = existing === null;
  const pending = existing ?? await actions.generate();
  if (generated) actions.remember(pending);
  try {
    return {pending, generated, attachment: await actions.attach(pending)};
  } catch (error) {
    return {pending, generated, error};
  }
}

function isPendingShotImage(value: unknown, workspaceRoot: string, creativeId: string, shotId: string): value is PendingShotImage {
  const pending = asRecord(value);
  const result = asRecord(pending.result);
  const file = asRecord(result.file);
  return pending.schema === 'himind.pending-shot-image.v1'
    && pending.workspace_root === workspaceRoot
    && pending.creative_id === creativeId
    && pending.shot_id === shotId
    && typeof pending.request_fingerprint === 'string'
    && typeof pending.prompt === 'string'
    && typeof file.path === 'string'
    && file.path.trim().length > 0
    && Array.isArray(pending.reference_assets);
}

export function readPendingShotImage(
  storage: StorageLike | undefined,
  workspaceRoot: string,
  creativeId: string,
  shotId: string,
): PendingShotImage | null {
  if (!storage) return null;
  try {
    const raw = storage.getItem(pendingShotImageStorageKey(workspaceRoot, creativeId, shotId));
    if (!raw) return null;
    const value: unknown = JSON.parse(raw);
    return isPendingShotImage(value, workspaceRoot, creativeId, shotId) ? value : null;
  } catch {
    return null;
  }
}

export function writePendingShotImage(storage: StorageLike | undefined, pending: PendingShotImage): boolean {
  if (!storage) return false;
  try {
    storage.setItem(
      pendingShotImageStorageKey(pending.workspace_root, pending.creative_id, pending.shot_id),
      JSON.stringify(pending),
    );
    return true;
  } catch {
    return false;
  }
}

function pendingIdentity(pending: PendingShotImage): string {
  return `${pending.request_fingerprint}|${pending.result.file.media_id}|${pending.result.file.path}`;
}

export function clearPendingShotImage(storage: StorageLike | undefined, pending: PendingShotImage): boolean {
  if (!storage) return false;
  const key = pendingShotImageStorageKey(pending.workspace_root, pending.creative_id, pending.shot_id);
  try {
    const current = readPendingShotImage(storage, pending.workspace_root, pending.creative_id, pending.shot_id);
    if (!current) return true;
    if (pendingIdentity(current) !== pendingIdentity(pending)) return false;
    storage.removeItem(key);
    return true;
  } catch {
    return false;
  }
}
