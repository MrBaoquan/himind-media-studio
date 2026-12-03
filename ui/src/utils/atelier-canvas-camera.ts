export type CanvasRect = {x: number; y: number; width: number; height: number};
export type CanvasViewport = {x: number; y: number; zoom: number};
export type CanvasSize = {width: number; height: number};

export const CANVAS_MIN_ZOOM = .06;
export const MAP_ZOOM_THRESHOLD = .12;
export const OVERVIEW_ZOOM_THRESHOLD = .7;
export type CanvasZoomMode = 'focus' | 'map' | 'overview' | 'detail';

export function canvasZoomMode(scope: 'story' | 'all', zoom: number): CanvasZoomMode {
  if (scope !== 'all') return 'focus';
  if (zoom < MAP_ZOOM_THRESHOLD) return 'map';
  if (zoom < OVERVIEW_ZOOM_THRESHOLD) return 'overview';
  return 'detail';
}
const GLOBAL_PADDING = 70;
const FOCUS_PADDING = 52;
const INSPECTOR_RESERVE = 340;

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value));
}

function contentBounds(rects: CanvasRect[]): CanvasRect | null {
  if (!rects.length) return null;
  return rects.reduce((acc, rect) => {
    const minX = Math.min(acc.x, rect.x);
    const minY = Math.min(acc.y, rect.y);
    const maxX = Math.max(acc.x + acc.width, rect.x + rect.width);
    const maxY = Math.max(acc.y + acc.height, rect.y + rect.height);
    return {x: minX, y: minY, width: maxX - minX, height: maxY - minY};
  }, {...rects[0]});
}

export function fittedCanvasViewport(
  rects: CanvasRect[],
  size: CanvasSize,
  options: {padding?: number; reserveInspector?: boolean; minZoom?: number; maxZoom?: number} = {},
): CanvasViewport {
  const padding = options.padding ?? FOCUS_PADDING;
  const bounds = contentBounds(rects);
  if (!bounds) return {x: 0, y: 0, zoom: 1};
  const usableWidth = Math.max(240, Number(size.width) - (options.reserveInspector ? INSPECTOR_RESERVE : 0));
  const usableHeight = Math.max(180, Number(size.height));
  const maxZoom = options.maxZoom ?? 1.25;
  const minZoom = Math.min(maxZoom, Math.max(CANVAS_MIN_ZOOM, options.minZoom ?? CANVAS_MIN_ZOOM));
  const nextZoom = clamp(Math.min(
    (usableWidth - padding * 2) / Math.max(1, bounds.width),
    (usableHeight - padding * 2) / Math.max(1, bounds.height),
  ), minZoom, maxZoom);
  return {
    x: (usableWidth - bounds.width * nextZoom) / 2 - bounds.x * nextZoom,
    y: (usableHeight - bounds.height * nextZoom) / 2 - bounds.y * nextZoom,
    zoom: nextZoom,
  };
}

export function globalCanvasViewport(rects: CanvasRect[], size: CanvasSize): CanvasViewport {
  return fittedCanvasViewport(rects, size, {padding: GLOBAL_PADDING, reserveInspector: false});
}

export function focusCanvasViewport(rects: CanvasRect[], size: CanvasSize, reserveInspector: boolean, minZoom = CANVAS_MIN_ZOOM): CanvasViewport {
  return fittedCanvasViewport(rects, size, {padding: FOCUS_PADDING, reserveInspector, minZoom});
}

export type CanvasPanKey = 'ArrowLeft' | 'ArrowRight' | 'ArrowUp' | 'ArrowDown';

// Keyboard panning is expressed in screen space so each key press moves the
// viewport by a predictable fraction of what the creator can currently see.
export function keyboardPanCanvasViewport(
  viewport: CanvasViewport,
  size: CanvasSize,
  key: string,
  fraction = .22,
): CanvasViewport | null {
  if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(key)) return null;
  const step = Math.max(.05, Math.min(.5, Number(fraction) || .22));
  const dx = Math.max(1, Math.max(1, Number(size.width) || 0) * step);
  const dy = Math.max(1, Math.max(1, Number(size.height) || 0) * step);
  const zoom = Number(viewport.zoom) || 1;
  if (key === 'ArrowLeft') return {x: viewport.x + dx, y: viewport.y, zoom};
  if (key === 'ArrowRight') return {x: viewport.x - dx, y: viewport.y, zoom};
  if (key === 'ArrowUp') return {x: viewport.x, y: viewport.y + dy, zoom};
  return {x: viewport.x, y: viewport.y - dy, zoom};
}

// Minimap dragging moves the viewport rectangle in direct manipulation space:
// dragging the viewport right moves the camera right, so canvas content shifts
// left. This mirrors keyboard arrow panning and avoids the inverted-map feel.
export function minimapDragCanvasViewport(
  viewport: CanvasViewport,
  screenDX: number,
  screenDY: number,
): CanvasViewport {
  const zoom = Number(viewport.zoom) || 1;
  return {
    x: (Number(viewport.x) || 0) - (Number(screenDX) || 0),
    y: (Number(viewport.y) || 0) - (Number(screenDY) || 0),
    zoom,
  };
}

