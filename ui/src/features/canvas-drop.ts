export const CANVAS_DROP_MIME = 'application/x-himind-canvas-item';
export const CANVAS_ARTIFACT_MIME = 'application/x-himind-artifact';

export type CanvasDropPoint = {x: number; y: number};
export type CanvasDropSource = 'file' | 'asset' | 'chapter';

export type CanvasDropItem = {
  source: CanvasDropSource;
  id: string;
  title: string;
  subtitle?: string;
  mediaType?: string;
  artifactId?: string;
  path?: string;
  sizeBytes?: number;
  chapterType?: 'script_beat' | 'scene' | 'shot';
};

export type CanvasDropCompatibility = {
  accepted: boolean;
  mode: 'create' | 'bind';
  relation?: 'reference' | 'related';
  reason: string;
};

export type CanvasDropNodePlan = {
  id: string;
  refType: 'artifact' | 'script_beat' | 'scene' | 'shot';
  node: Record<string, any>;
};

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

function finiteNumber(value: unknown): number {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

function fileName(path: string): string {
  return path.split(/[\\/]/).filter(Boolean).pop() || path;
}

function mediaDataType(mimeType: string): string {
  if (mimeType.startsWith('image/')) return 'image';
  if (mimeType.startsWith('video/')) return 'video';
  if (mimeType.startsWith('audio/')) return 'audio';
  return 'artifact';
}

export function canvasDropItemFromFile(file: {name?: string; type?: string; size?: number; path?: string}, index = 0): CanvasDropItem {
  const name = text(file.name) || `本地素材 ${index + 1}`;
  return {
    source: 'file',
    id: text(file.path) || `file-${index}-${name}`,
    title: name,
    subtitle: text(file.path) ? '桌面文件 · 待登记到项目素材' : '桌面文件 · 浏览器未提供路径，需在素材库完成登记',
    mediaType: text(file.type),
    path: text(file.path),
    sizeBytes: Math.max(0, finiteNumber(file.size)),
  };
}

export function canvasDropItemFromAsset(asset: Record<string, any>): CanvasDropItem {
  const artifactId = text(asset.artifactId) || text(asset.artifact_id);
  const id = artifactId || text(asset.id) || text(asset.asset_id);
  const path = text(asset.path || asset.source_path);
  const title = text(asset.title || asset.name || asset.label) || fileName(path) || id || '素材';
  return {
    source: 'asset',
    id,
    title,
    subtitle: text(asset.subtitle || asset.description) || '素材库引用',
    mediaType: text(asset.mediaType || asset.mime_type || asset.mime || asset.kind || asset.type),
    artifactId,
    path,
    sizeBytes: Math.max(0, finiteNumber(asset.size_bytes || asset.size)),
  };
}

export function canvasDropItemFromChapter(chapter: Record<string, any>): CanvasDropItem {
  const chapterType = text(chapter.chapterType) === 'scene'
    ? 'scene'
    : text(chapter.chapterType) === 'shot' ? 'shot' : 'script_beat';
  return {
    source: 'chapter',
    id: text(chapter.id),
    title: text(chapter.title) || text(chapter.id) || '项目章节',
    subtitle: text(chapter.subtitle || chapter.text),
    chapterType,
    mediaType: 'text',
  };
}

export function serializeCanvasDropItem(item: CanvasDropItem): string {
  return JSON.stringify(item);
}

export function parseCanvasDropItem(raw: string): CanvasDropItem | null {
  if (!raw.trim()) return null;
  try {
    const value = JSON.parse(raw) as Record<string, any>;
    const source = text(value.source);
    if (source !== 'file' && source !== 'asset' && source !== 'chapter') return null;
    const id = text(value.id);
    const title = text(value.title);
    if (!id || !title) return null;
    return {
      source,
      id,
      title,
      subtitle: text(value.subtitle) || undefined,
      mediaType: text(value.mediaType) || undefined,
      artifactId: text(value.artifactId) || undefined,
      path: text(value.path) || undefined,
      sizeBytes: Math.max(0, finiteNumber(value.sizeBytes)),
      chapterType: source === 'chapter'
        ? text(value.chapterType) === 'scene' ? 'scene' : text(value.chapterType) === 'shot' ? 'shot' : 'script_beat'
        : undefined,
    };
  } catch {
    return null;
  }
}

export function isSupportedCanvasDropFile(item: CanvasDropItem): boolean {
  if (item.source !== 'file') return true;
  if (/^(image|video|audio)\//i.test(text(item.mediaType))) return true;
  return /\.(png|jpe?g|webp|gif|bmp|avif|mp4|mov|m4v|webm|mkv|mp3|wav|m4a|aac|ogg|flac)$/i.test(item.title);
}

export function dataTransferHasCanvasDrop(types: readonly string[], fileCount = 0): boolean {
  return fileCount > 0 || types.includes(CANVAS_DROP_MIME) || types.includes(CANVAS_ARTIFACT_MIME);
}

export function canvasDropCompatibility(targetType: string, item: CanvasDropItem): CanvasDropCompatibility {
  if (item.source === 'chapter') {
    if (['script_beat', 'scene', 'frame'].includes(targetType)) {
      return {accepted: true, mode: 'bind', relation: 'related', reason: '将章节放到兼容节点旁并建立可撤销关系'};
    }
    return {accepted: false, mode: 'create', reason: '章节只兼容脚本节拍、场景或画框；将在落点新建章节节点'};
  }
  if (['shot', 'asset_anchor', 'source_manifest', 'candidate', 'artifact'].includes(targetType)) {
    return {accepted: true, mode: 'bind', relation: 'reference', reason: '将素材引用绑定到该节点'};
  }
  return {accepted: false, mode: 'create', reason: '该节点不接受素材绑定；将在落点新建产物节点'};
}

export function canvasDropNodePlan(item: CanvasDropItem, point: CanvasDropPoint, stamp: number, index = 0): CanvasDropNodePlan {
  const offset = index * 26;
  if (item.source === 'chapter') {
    const refType = item.chapterType || 'script_beat';
    const id = `${refType}-drop-${stamp}-${index}`;
    const metadata = {
      node_definition_id: refType,
      title: item.title,
      text: item.subtitle || '从项目章节拖入的画布引用',
      dropped_from: 'project_chapter',
    };
    return {
      id,
      refType,
      node: {
        id,
        ref_type: refType,
        ref_id: item.id,
        x: point.x + offset,
        y: point.y + offset,
        width: refType === 'script_beat' ? 300 : 280,
        height: 170,
        metadata,
        __v2: {
          id,
          kind: 'domain_ref',
          title: item.title,
          x: point.x + offset,
          y: point.y + offset,
          width: refType === 'script_beat' ? 300 : 280,
          height: 170,
          ports: [{id: 'out', direction: 'output', data_type: 'text'}],
          domain_ref: {type: refType, id: item.id},
          metadata,
        },
      },
    };
  }

  const artifactId = item.artifactId || item.id || `artifact-drop-${stamp}-${index}`;
  const id = `artifact-drop-${stamp}-${index}`;
  const mimeType = item.mediaType || 'application/octet-stream';
  const metadata = {
    node_definition_id: 'media-artifact',
    title: item.title,
    text: item.subtitle || '从素材库或桌面拖入的产物引用',
    artifact_id: artifactId,
    media_type: mimeType,
    source_path: item.path || '',
    size_bytes: item.sizeBytes || 0,
    source_kind: item.source,
    registration_state: item.source === 'asset' || item.artifactId ? 'registered' : 'unregistered',
  };
  return {
    id,
    refType: 'artifact',
    node: {
      id,
      ref_type: 'artifact',
      ref_id: artifactId,
      x: point.x + offset,
      y: point.y + offset,
      width: 300,
      height: 190,
      metadata,
      __v2: {
        id,
        kind: 'artifact',
        title: item.title,
        x: point.x + offset,
        y: point.y + offset,
        width: 300,
        height: 190,
        ports: [
          {id: 'in', direction: 'input', data_type: mediaDataType(mimeType)},
          {id: 'out', direction: 'output', data_type: mediaDataType(mimeType)},
        ],
        artifact_ref: {artifact_id: artifactId, mime_type: mimeType, path: item.path || ''},
        metadata,
      },
    },
  };
}

export function canvasDropBindingEdge(item: CanvasDropItem, createdNodeID: string, targetNodeID: string, stamp: number, relation: 'reference' | 'related' = 'reference'): Record<string, any> {
  const id = `edge-drop-${targetNodeID}-${createdNodeID}-${stamp}`;
  const dataType = item.source === 'chapter' ? 'text' : mediaDataType(item.mediaType || '');
  return {
    id,
    source_node_id: createdNodeID,
    target_node_id: targetNodeID,
    relation,
    __v2: {
      id,
      source_node_id: createdNodeID,
      source_port_id: 'out',
      target_node_id: targetNodeID,
      target_port_id: 'in',
      data_type: dataType,
      relation,
      metadata: {origin: 'drag-drop'},
    },
  };
}
