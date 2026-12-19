import {mockCapability} from './mock';

type Invoke = (cmd: string, args?: unknown) => Promise<unknown>;

// 宿主注入两种可能的桥（不同 Tauri 版本）。都没有时进入浏览器 mock 模式。
const host: Invoke | undefined =
  (window as any).__TAURI__?.core?.invoke ?? (window as any).__TAURI_INTERNALS__?.invoke;

export const hosted = Boolean(host);

/** 调用插件能力。宿主模式下走内核的审批通道。 */
export async function callCapability<T>(id: string, input: Record<string, unknown>): Promise<T> {
  if (host) {
    const invoke = () => host('invoke_plugin_view_capability', {capabilityId: id, input}) as Promise<T>;
    try { return await invoke(); } catch (reason) {
      if (!/transport closed|channel closed|broken pipe|connection reset/i.test(String(reason))) throw reason;
      if (!['media.workbench.project.context','media.workbench.render.status','media.workbench.project.get',
        'media.workbench.project.list','media.cover.template.list','media.workbench.artifact.read'].includes(id))
        throw new Error('连接中断，结果尚未确认。请先在任务中心或续作记录中核对，避免重复提交。' + ' ' + id);
      await new Promise(resolve => setTimeout(resolve, 500));
      return invoke();
    }
  }
  return mockCapability<T>(id, input);
}

type ArtifactReadChunk = {
  base64?: string;
  size?: number;
  offset?: number;
  next_offset?: number;
  eof?: boolean;
  kind?: string;
};

// Keep each JSON-RPC response below the host's 16 MiB limit after base64 growth.
const ARTIFACT_READ_CHUNK_BYTES = 8 * 1024 * 1024;

export function decodeBase64Bytes(base64: string): Uint8Array {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index);
  return bytes;
}

export function bytesToBlob(bytes: Uint8Array, type: string): Blob {
  const buffer = new ArrayBuffer(bytes.byteLength);
  new Uint8Array(buffer).set(bytes);
  return new Blob([buffer], {type});
}

export type ArtifactReadResult = {
  bytes: Uint8Array;
  kind?: string;
  size: number;
};

/**
 * Read an artifact through the host's bounded response channel.
 *
 * Newer plugins return paged content (`next_offset`/`eof`). The fallback keeps
 * browser mocks and older plugins working when they return a single payload.
 */
export async function readArtifact(workspaceRoot: string, artifactId: string): Promise<ArtifactReadResult> {
  const parts: Uint8Array[] = [];
  let offset = 0;
  let totalSize = 0;
  let kind: string | undefined;

  for (;;) {
    const result = await callCapability<ArtifactReadChunk>('media.workbench.artifact.read', {
      workspace_root: workspaceRoot,
      artifact_id: artifactId,
      offset,
      max_bytes: ARTIFACT_READ_CHUNK_BYTES,
    });
    if (!result?.base64) throw new Error('产物内容为空，无法读取');
    if (!kind && result.kind) kind = result.kind;

    const bytes = decodeBase64Bytes(result.base64);
    parts.push(bytes);
    if (typeof result.size === 'number' && result.size >= totalSize) totalSize = result.size;

    if (typeof result.next_offset !== 'number') break;
    if (result.eof === true || result.next_offset <= offset) break;
    offset = result.next_offset;
  }

  const length = parts.reduce((sum, part) => sum + part.length, 0);
  if (totalSize > 0 && length !== totalSize) {
    throw new Error(`产物读取不完整（${length}/${totalSize} 字节）`);
  }
  const bytes = new Uint8Array(length);
  let cursor = 0;
  for (const part of parts) {
    bytes.set(part, cursor);
    cursor += part.length;
  }
  return {bytes, kind, size: totalSize || length};
}

export async function readPreviewFile(workspaceRoot: string, path: string): Promise<ArtifactReadResult> {
  const parts: Uint8Array[] = [];
  let offset = 0;
  let totalSize = 0;
  let kind: string | undefined;

  for (;;) {
    const result = await callCapability<ArtifactReadChunk>('media.workbench.media.preview.read', {
      workspace_root: workspaceRoot,
      path,
      offset,
      max_bytes: ARTIFACT_READ_CHUNK_BYTES,
    });
    if (!result?.base64) throw new Error('预览内容为空，无法读取');
    if (!kind && result.kind) kind = result.kind;
    const bytes = decodeBase64Bytes(result.base64);
    parts.push(bytes);
    if (typeof result.size === 'number' && result.size >= totalSize) totalSize = result.size;
    if (typeof result.next_offset !== 'number') break;
    if (result.eof === true || result.next_offset <= offset) break;
    offset = result.next_offset;
  }

  const length = parts.reduce((sum, part) => sum + part.length, 0);
  if (totalSize > 0 && length !== totalSize) throw new Error(`预览读取不完整（${length}/${totalSize} 字节）`);
  const bytes = new Uint8Array(length);
  let cursor = 0;
  for (const part of parts) {
    bytes.set(part, cursor);
    cursor += part.length;
  }
  return {bytes, kind, size: totalSize || length};
}

export async function readArtifactBytes(workspaceRoot: string, artifactId: string): Promise<Uint8Array> {
  return (await readArtifact(workspaceRoot, artifactId)).bytes;
}

export async function readArtifactText(workspaceRoot: string, artifactId: string): Promise<string> {
  const result = await readArtifact(workspaceRoot, artifactId);
  return new TextDecoder('utf-8').decode(result.bytes);
}

/** 调用宿主内置命令（非能力通道，不经审批）。 */
export async function hostInvoke<T>(cmd: string, args?: unknown): Promise<T> {
  if (!host) throw new Error(`宿主不可用：${cmd}`);
  return (await host(cmd, args)) as T;
}
