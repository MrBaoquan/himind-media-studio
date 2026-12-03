import type {TimelineTransform} from './types';
import type {PicturePoint} from './picture-drag';
import {monitorOverlaySize} from './monitor-framing.ts';

export type PictureCorner = 'nw' | 'ne' | 'sw' | 'se';
export const pictureCorners: PictureCorner[] = ['nw', 'ne', 'sw', 'se'];
export const pictureCornerLabels: Record<PictureCorner, string> = {nw: '左上', ne: '右上', sw: '左下', se: '右下'};
type Size = {width: number; height: number};
export type PictureResizeBounds = Size & {source: Size; canvas: Size};

/** Project onto the rotated diagonal to retain aspect ratio and the opposite
 * corner. Alt uses the half diagonal instead, keeping the center stationary. */
export function resizePictureTransform(origin: TimelineTransform, delta: PicturePoint, bounds: PictureResizeBounds, corner: PictureCorner, fromCenter = false): TimelineTransform {
  const scale = origin.scale && origin.scale > 0 ? origin.scale : .35;
  const x = origin.position_x ?? 0, y = origin.position_y ?? 0, angle = (origin.rotation ?? 0) * Math.PI / 180;
  if (![scale, x, y, angle, delta.x, delta.y, bounds.width, bounds.height, bounds.source.width, bounds.source.height, bounds.canvas.width, bounds.canvas.height].every(Number.isFinite)
    || [bounds.width, bounds.height, bounds.source.width, bounds.source.height, bounds.canvas.width, bounds.canvas.height].some(value => value <= 0)) return {...origin};
  const before = monitorOverlaySize(bounds.source, origin);
  const localX = before.width / bounds.canvas.width * bounds.width * (corner.endsWith('e') ? 1 : -1);
  const localY = before.height / bounds.canvas.height * bounds.height * (corner.startsWith('s') ? 1 : -1);
  const dx = localX * Math.cos(angle) - localY * Math.sin(angle);
  const dy = localX * Math.sin(angle) + localY * Math.cos(angle);
  const vectorFactor = fromCenter ? .5 : 1;
  const ratio = 1 + (delta.x * dx + delta.y * dy) / ((dx * dx + dy * dy) * vectorFactor);
  const nextScale = Math.max(.001, Math.min(4, scale * ratio));
  const after = monitorOverlaySize(bounds.source, {scale: nextScale});
  // The renderer rounds to even source pixels. Use those exact dimensions for
  // the fixed anchor, including tiny pictures and clamped scale limits.
  const changeX = fromCenter ? 0 : (after.width - before.width) / bounds.canvas.width * bounds.width * (corner.endsWith('e') ? 1 : -1) / 2;
  const changeY = fromCenter ? 0 : (after.height - before.height) / bounds.canvas.height * bounds.height * (corner.startsWith('s') ? 1 : -1) / 2;
  return {...origin, scale: nextScale,
    position_x: x + (changeX * Math.cos(angle) - changeY * Math.sin(angle)) / bounds.width,
    position_y: y + (changeX * Math.sin(angle) + changeY * Math.cos(angle)) / bounds.height};
}
