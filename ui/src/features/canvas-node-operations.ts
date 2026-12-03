export type CanvasLayoutRect = {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
  locked?: boolean;
  type?: string;
};

export type CanvasResizeHandle = 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw';
export type CanvasAlignment = 'left' | 'center' | 'right' | 'top' | 'middle' | 'bottom';
export type CanvasDistribution = 'horizontal' | 'vertical';
export type CanvasPosition = {x: number; y: number};

function number(value: unknown, fallback = 0): number {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

export function resizeCanvasRect(
  rect: CanvasLayoutRect,
  handle: CanvasResizeHandle,
  deltaX: number,
  deltaY: number,
  minWidth = 120,
  minHeight = 80,
): CanvasLayoutRect {
  let x = number(rect.x);
  let y = number(rect.y);
  let width = Math.max(minWidth, number(rect.width));
  let height = Math.max(minHeight, number(rect.height));
  const right = x + width;
  const bottom = y + height;
  const west = handle.includes('w');
  const east = handle.includes('e');
  const north = handle.includes('n');
  const south = handle.includes('s');
  if (east) width = Math.max(minWidth, width + deltaX);
  if (south) height = Math.max(minHeight, height + deltaY);
  if (west) {
    const nextX = Math.min(right - minWidth, x + deltaX);
    width = right - nextX;
    x = nextX;
  }
  if (north) {
    const nextY = Math.min(bottom - minHeight, y + deltaY);
    height = bottom - nextY;
    y = nextY;
  }
  return {...rect, x, y, width, height};
}

export function alignCanvasRects(rects: CanvasLayoutRect[], alignment: CanvasAlignment): Record<string, CanvasPosition> {
  const movable = rects.filter((rect) => !rect.locked);
  if (movable.length < 2) return {};
  const minX = Math.min(...movable.map((rect) => rect.x));
  const minY = Math.min(...movable.map((rect) => rect.y));
  const maxX = Math.max(...movable.map((rect) => rect.x + rect.width));
  const maxY = Math.max(...movable.map((rect) => rect.y + rect.height));
  return Object.fromEntries(movable.map((rect) => {
    if (alignment === 'left') return [rect.id, {x: minX, y: rect.y}];
    if (alignment === 'center') return [rect.id, {x: minX + (maxX - minX - rect.width) / 2, y: rect.y}];
    if (alignment === 'right') return [rect.id, {x: maxX - rect.width, y: rect.y}];
    if (alignment === 'top') return [rect.id, {x: rect.x, y: minY}];
    if (alignment === 'middle') return [rect.id, {x: rect.x, y: minY + (maxY - minY - rect.height) / 2}];
    return [rect.id, {x: rect.x, y: maxY - rect.height}];
  }));
}

export function distributeCanvasRects(rects: CanvasLayoutRect[], axis: CanvasDistribution): Record<string, CanvasPosition> {
  const movable = rects.filter((rect) => !rect.locked).sort((a, b) => axis === 'horizontal' ? a.x + a.width / 2 - (b.x + b.width / 2) : a.y + a.height / 2 - (b.y + b.height / 2));
  if (movable.length < 3) return {};
  const first = movable[0];
  const last = movable[movable.length - 1];
  const firstCenter = axis === 'horizontal' ? first.x + first.width / 2 : first.y + first.height / 2;
  const lastCenter = axis === 'horizontal' ? last.x + last.width / 2 : last.y + last.height / 2;
  const step = (lastCenter - firstCenter) / (movable.length - 1);
  return Object.fromEntries(movable.map((rect, index) => {
    const center = firstCenter + step * index;
    return [rect.id, axis === 'horizontal'
      ? {x: center - rect.width / 2, y: rect.y}
      : {x: rect.x, y: center - rect.height / 2}];
  }));
}

export function autoArrangeCanvasRects(rects: CanvasLayoutRect[], options: {columns?: number; gapX?: number; gapY?: number} = {}): Record<string, CanvasPosition> {
  const movable = rects.filter((rect) => !rect.locked);
  if (movable.length < 2) return {};
  const columns = Math.max(1, Math.min(movable.length, Math.round(options.columns || Math.ceil(Math.sqrt(movable.length)))));
  const gapX = Math.max(0, number(options.gapX, 48));
  const gapY = Math.max(0, number(options.gapY, 48));
  const ordered = [...movable].sort((a, b) => Math.abs(a.y - b.y) > 8 ? a.y - b.y : a.x - b.x);
  const minX = Math.min(...ordered.map((rect) => rect.x));
  const minY = Math.min(...ordered.map((rect) => rect.y));
  const rows: CanvasLayoutRect[][] = [];
  for (let index = 0; index < ordered.length; index += columns) rows.push(ordered.slice(index, index + columns));
  const columnWidths = Array.from({length: columns}, (_, column) => Math.max(...ordered.filter((_, index) => index % columns === column).map((rect) => rect.width), 0));
  const rowHeights = rows.map((row) => Math.max(...row.map((rect) => rect.height), 0));
  const positions: Record<string, CanvasPosition> = {};
  rows.forEach((row, rowIndex) => {
    let x = minX;
    const y = minY + rowHeights.slice(0, rowIndex).reduce((sum, height) => sum + height + gapY, 0);
    row.forEach((rect, column) => {
      positions[rect.id] = {x, y};
      x += columnWidths[column] + gapX;
    });
  });
  return positions;
}

export function canvasFrameRect(rects: CanvasLayoutRect[], options: {horizontalPadding?: number; header?: number; bottomPadding?: number} = {}): CanvasLayoutRect | null {
  if (!rects.length) return null;
  const horizontalPadding = Math.max(0, number(options.horizontalPadding, 36));
  const header = Math.max(0, number(options.header, 68));
  const bottomPadding = Math.max(0, number(options.bottomPadding, 36));
  const minX = Math.min(...rects.map((rect) => rect.x));
  const minY = Math.min(...rects.map((rect) => rect.y));
  const maxX = Math.max(...rects.map((rect) => rect.x + rect.width));
  const maxY = Math.max(...rects.map((rect) => rect.y + rect.height));
  return {
    id: '',
    x: minX - horizontalPadding,
    y: minY - header,
    width: maxX - minX + horizontalPadding * 2,
    height: maxY - minY + header + bottomPadding,
  };
}
