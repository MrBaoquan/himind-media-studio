export const coverLayerNames = {title: '主标题', detail: '副标题', brand: '品牌字'} as const;
export type CoverLayer = keyof typeof coverLayerNames;
export type CoverAdjustments = {brightness?: number; contrast?: number; saturation?: number; warmth?: number};
export type CoverBox = {role: string; x: number; y: number; width: number; height: number; color?: string};

export type CoverPreviewInput = {
  video: string;
  time: number | null;
  template: string;
  width: number;
  height: number;
  title: string;
  detail: string;
  focus: number;
  pack_id?: string;
  pack_version?: string; pack_content_sha256?: string;
  style_id?: string;
  brand_id?: string;
  template_sha256?: string;
  engine_version?: string;
  typography?: CoverTypography;
  adjustments?: CoverAdjustments;
};

/** A preview is confirmable only for the exact inputs used to render its pixels. */
export function coverPreviewKey(input: CoverPreviewInput) {
  const layer = (value?: CoverTextOverride) => [
    value?.font || '', value?.font_size || 0, value?.x ?? null, value?.y ?? null, value?.color?.toLowerCase() || '',
    Boolean(value?.bold), Boolean(value?.italic), Boolean(value?.underline), Boolean(value?.outline), Boolean(value?.shadow),
    value?.outline ? value.outline_width || 0 : 0, value?.outline ? value.outline_color?.toLowerCase() || '' : '',
  ];
  const color = input.adjustments;
  return JSON.stringify([input.video, input.time, input.template, input.width, input.height, input.title.trim(), input.detail.trim(), input.focus, input.pack_id || '', input.pack_version || '', input.pack_content_sha256 || '', input.style_id || '', input.brand_id || '', input.template_sha256 || '', input.engine_version || '', layer(input.typography?.title), layer(input.typography?.detail), layer(input.typography?.brand), Boolean(input.typography?.plain_background), color?.brightness || 0, color?.contrast || 0, color?.saturation || 0, color?.warmth || 0]);
}

export function coverLayerBounds(boxes: CoverBox[], layer: CoverLayer) {
  const matching = boxes.filter(box => box.role === layer);
  if (!matching.length) return null;
  const x = Math.min(...matching.map(b => b.x));
  const y = Math.min(...matching.map(b => b.y));
  return {
    x, y, width: Math.max(...matching.map(b => b.x + b.width)) - x,
    height: Math.max(...matching.map(b => b.y + b.height)) - y,
    centerX: (matching[0].x + matching[0].width / 2),
  };
}

export function coverDragPosition(start: {x: number; y: number}, distance: {x: number; y: number}, bounds: {width: number; height: number}, canvas: {width: number; height: number}) {
  const halfWidth = bounds.width / canvas.width * 50;
  const minX = Math.min(50, Math.max(10, Math.ceil(4 + halfWidth)));
  const minY = 3;
  const maxY = Math.max(minY, Math.min(90, Math.floor(92 - bounds.height / canvas.height * 100)));
  return {
    x: Math.max(minX, Math.min(100 - minX, Math.round(start.x + distance.x))),
    y: Math.max(minY, Math.min(maxY, Math.round(start.y + distance.y))),
  };
}

export function currentCoverPreview<T>(inputKey: string, rendered: {key: string; result: T} | null): T | null {
  return rendered?.key === inputKey ? rendered.result : null;
}
export type CoverTextOverride = {
  font?: string; font_size?: number; x?: number; y?: number; color?: string;
  bold?: boolean; italic?: boolean; underline?: boolean; outline?: boolean; shadow?: boolean;
  outline_width?: number; outline_color?: string;
};
export type CoverTypography = Partial<Record<CoverLayer, CoverTextOverride>> & {plain_background?: boolean};

