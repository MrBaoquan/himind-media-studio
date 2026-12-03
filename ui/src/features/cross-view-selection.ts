export const TIMELINE_FOCUS_EVENT = 'himind:focus-timeline-object';
export type TimelineFocusDetail = {projectId: string; object: CreativeObjectRef};

export type CreativeObjectType = 'script_beat' | 'scene' | 'shot' | 'asset_anchor' | 'artifact' | 'timeline_time';

export type CreativeObjectRef = {
  type: CreativeObjectType;
  id: string;
  creativeId?: string;
  artifactId?: string;
};

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

export function isCreativeObjectRef(value: unknown): value is CreativeObjectRef {
  const object = value as Record<string, any>;
  return Boolean(object && ['script_beat', 'scene', 'shot', 'asset_anchor', 'artifact', 'timeline_time'].includes(text(object.type)) && text(object.id));
}

export function creativeObjectKey(object: CreativeObjectRef | null | undefined): string {
  if (!object) return '';
  return `${object.type}:${object.id}`;
}

export function sameCreativeObject(left?: CreativeObjectRef | null, right?: CreativeObjectRef | null): boolean {
  return Boolean(left && right && left.type === right.type && left.id === right.id && (!left.creativeId || !right.creativeId || left.creativeId === right.creativeId));
}

export function creativeObjectRefFromCanvasNode(node: Record<string, any> | null | undefined, creativeId = ''): CreativeObjectRef | null {
  if (!node) return null;
  const type = text(node.ref_type);
  if (!['script_beat', 'scene', 'shot', 'asset_anchor', 'artifact'].includes(type)) return null;
  const id = type === 'artifact'
    ? text(asRecord(node.__v2).artifact_ref?.artifact_id) || text(node.ref_id)
    : text(node.ref_id);
  if (!id) return null;
  return {
    type: type as CreativeObjectType,
    id,
    creativeId: text(creativeId) || undefined,
    artifactId: type === 'artifact' ? id : undefined,
  };
}

export function creativeObjectRefForShot(shot: Record<string, any>, creativeId = ''): CreativeObjectRef | null {
  const id = text(shot?.id);
  if (!id) return null;
  const selectedTake = asArray(shot?.takes).find((take) => text(take?.id) === text(shot?.selected_take_id))
    ?? asArray(shot?.takes).find((take) => text(take?.status) === 'selected');
  return {type: 'shot', id, creativeId: text(creativeId) || undefined, artifactId: text(selectedTake?.artifact_id) || undefined};
}

export function creativeObjectRefForScene(scene: Record<string, any>, creativeId = ''): CreativeObjectRef | null {
  const id = text(scene?.id);
  return id ? {type: 'scene', id, creativeId: text(creativeId) || undefined} : null;
}

export function timelineClipMatchesObject(clip: Record<string, any> | null | undefined, object?: CreativeObjectRef | null): boolean {
  if (!clip || !object) return false;
  if (object.type === 'shot') return text(clip.source_shot_id) === object.id || text(clip.id) === 'creative-' + object.id || text(clip.id) === 'creative-sfx-' + object.id;
  if (object.type === 'scene') return text(clip.source_scene_id) === object.id;
  if (object.type === 'asset_anchor') return text(clip.source_anchor_id) === object.id || text(clip.source_asset_id) === object.id;
  if (object.type === 'artifact') return text(clip.source_artifact_id) === object.id || text(clip.media_id) === object.id;
  return false;
}

function asRecord(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function asArray(value: unknown): any[] {
  return Array.isArray(value) ? value : [];
}
