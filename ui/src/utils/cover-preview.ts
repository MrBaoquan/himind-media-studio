export const coverLayerNames = {title: '主标题', detail: '副标题', brand: '品牌字'} as const;
export type CoverLayer = keyof typeof coverLayerNames;
export type CoverCanvasLayer = CoverLayer | 'title-1' | 'title-2';
export const coverCanvasLayerNames = {...coverLayerNames, 'title-1': '主标题第 1 行', 'title-2': '主标题第 2 行'} as const;
export const coverCanvasLayers = Object.keys(coverCanvasLayerNames) as CoverCanvasLayer[];
export type CoverTitleAlignment = 'left' | 'center' | 'right';
export type CoverTitleLine = {align?: CoverTitleAlignment; x?: number; y?: number};
export type CoverTitleLayout = {lines: CoverTitleLine[]};
export type CoverAdjustments = {brightness?: number; contrast?: number; saturation?: number; warmth?: number};
export type CoverBox = {role: string; line?: number; align?: CoverTitleAlignment; text?: string; x: number; y: number; width: number; height: number; color?: string};

export function coverCanvasLayer({role, line}: {role: string; line?: number}) {
  if (role === 'title' && line === 1) return 'title-1';
  if (role === 'title' && line === 2) return 'title-2';
  return role;
}

export type CoverPreviewInput = {
  video: string;
  source?: string;
  time: number | null;
  template: string;
  width: number;
  height: number;
  title: string;
  detail: string;
  focus: number;
  focus_x?: number;
  pack_id?: string;
  pack_version?: string; pack_content_sha256?: string;
  style_id?: string;
  brand_id?: string;
  template_sha256?: string;
  engine_version?: string;
  typography?: CoverTypography;
  title_layout?: CoverTitleLayout;
  adjustments?: CoverAdjustments;
  style_overrides?: CoverStyleOverrides;
};

/** A preview is confirmable only for the exact inputs used to render its pixels. */
export function coverPreviewKey(input: CoverPreviewInput) {
  const layer = (value?: CoverTextOverride) => [
    value?.font || '', value?.font_size || 0, value?.x ?? null, value?.y ?? null, value?.color?.toLowerCase() || '',
    value?.bold ?? null, value?.italic ?? null, value?.underline ?? null, value?.outline ?? null, value?.shadow ?? null,
    value?.outline !== false ? value?.outline_width || 0 : 0, value?.outline !== false ? value?.outline_color?.toLowerCase() || '' : '',
    value?.align || '', value?.width || 0, value?.line_height || 0, value?.accent?.toLowerCase() || '',
  ];
  const color = input.adjustments;
  const titleLayout = input.title_layout?.lines.map(line => [line.align ?? '', line.x ?? null, line.y ?? null]);
  const style = Object.entries(input.style_overrides ?? {}).filter(([, value]) => value !== undefined).sort(([a], [b]) => a.localeCompare(b));
  return JSON.stringify([input.video, input.source || '', input.time, input.template, input.width, input.height, input.title.trim(), input.detail.trim(),
    input.focus_x ?? 50, input.focus, input.pack_id || '', input.pack_version || '', input.pack_content_sha256 || '', input.style_id || '', input.brand_id || '', input.template_sha256 || '', input.engine_version || '',
    layer(input.typography?.title), layer(input.typography?.detail), layer(input.typography?.brand), input.typography?.plain_background ?? null,
    color?.brightness || 0, color?.contrast || 0, color?.saturation || 0, color?.warmth || 0, titleLayout ?? null, style]);
}

export function coverLayerBounds(boxes: CoverBox[], layer: CoverCanvasLayer) {
  const matching = boxes.filter(box => coverCanvasLayer(box) === layer);
  if (!matching.length) return null;
  const x = Math.min(...matching.map(b => b.x));
  const y = Math.min(...matching.map(b => b.y));
  return {
    x, y, width: Math.max(...matching.map(b => b.x + b.width)) - x,
    height: Math.max(...matching.map(b => b.y + b.height)) - y,
    centerX: (matching[0].x + matching[0].width / 2),
    ...(matching[0].align ? {align: matching[0].align} : {}),
  };
}

export function coverDragPosition(start: {x: number; y: number}, distance: {x: number; y: number}, bounds: {width: number; height: number; align?: CoverTitleAlignment}, canvas: {width: number; height: number}) {
  const width = bounds.width / canvas.width * 100;
  const before = bounds.align === 'left' ? 0 : bounds.align === 'right' ? width : width / 2;
  const minX = Math.max(bounds.align ? 4 : 10, Math.ceil(4 + before - 1e-6));
  const maxX = Math.min(bounds.align ? 96 : 90, Math.floor(96 - width + before + 1e-6));
  const minY = 3;
  const maxY = Math.max(minY, Math.min(90, Math.floor(92 - bounds.height / canvas.height * 100)));
  return {
    x: minX > maxX ? start.x : Math.max(minX, Math.min(maxX, Math.round(start.x + distance.x))),
    y: Math.max(minY, Math.min(maxY, Math.round(start.y + distance.y))),
  };
}

export function currentCoverPreview<T>(inputKey: string, rendered: {key: string; result: T} | null): T | null {
  return rendered?.key === inputKey ? rendered.result : null;
}
export type CoverTextOverride = {
  font?: string; font_size?: number; x?: number; y?: number; color?: string;
  width?: number; line_height?: number; align?: CoverTitleAlignment; accent?: string;
  bold?: boolean; italic?: boolean; underline?: boolean; outline?: boolean; shadow?: boolean;
  outline_width?: number; outline_color?: string;
};
export type CoverTypography = Partial<Record<CoverLayer, CoverTextOverride>> & {plain_background?: boolean};
export type CoverStyleOverrides = {
  brand_text?: string;
  veil_color?: string; veil_strength?: number; veil_center?: number; veil_spread?: number;
  grade?: boolean; grade_black?: string; grade_white?: string;
  frame?: boolean; grain?: boolean; accent?: boolean; accent_color?: string;
  seal?: boolean; seal_width?: number; seal_right?: number; seal_bottom?: number;
  seal_opacity?: number;
  detail_gap?: number; text_bottom?: number; grain_strength?: number;
  frame_width?: number; frame_inset?: number; frame_color?: string; frame_opacity?: number;
};

