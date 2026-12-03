import type {TimelineTransform} from './types';

export function monitorClipScale(transform?: TimelineTransform, primary = true): number {
  return transform?.scale && transform.scale > 0 ? transform.scale : primary ? 1 : 0.35;
}

export function monitorOverlayTransform(transform?: TimelineTransform): string {
  return `translate(-50%, -50%) rotate(${(transform?.rotation ?? 0) % 360}deg)`;
}

export function monitorOverlaySize(source: {width: number; height: number}, transform?: TimelineTransform) {
  const scale = monitorClipScale(transform, false);
  const inputWidth = source.width;
  const inputHeight = source.height;
  const width = Math.max(2, Math.trunc(inputWidth * scale / 2) * 2);
  const height = Math.max(2, Math.round(inputHeight * width / inputWidth / 2) * 2);
  return {width, height};
}

/** Upper pictures use original-source pixels, not proxy pixels or canvas cover sizing. */
export function monitorOverlayGeometry(source: {width: number; height: number}, canvas: {width: number; height: number}, transform?: TimelineTransform) {
  const {width, height} = monitorOverlaySize({width: source.width || canvas.width, height: source.height || canvas.height}, transform);
  return {width: `${width / canvas.width * 100}%`, height: `${height / canvas.height * 100}%`, left: `${50 + (transform?.position_x ?? 0) * 100}%`, top: `${50 + (transform?.position_y ?? 0) * 100}%`};
}

/** Legacy zero means unspecified. Match the main picture's centered post-fit transform. */
export function monitorPrimaryTransform(transform?: TimelineTransform): string {
  const scale = monitorClipScale(transform);
  const rotation = (transform?.rotation ?? 0) % 360;
  return `scale(${scale}) rotate(${rotation}deg)`;
}

/** Match the exporter's scale+crop rule, including FFmpeg's crop-boundary clamp. */
export function monitorObjectPosition(source: {width: number; height: number}, canvas: {width: number; height: number}, positionX = 0, positionY = 0): string {
  if (!source.width || !source.height || !canvas.width || !canvas.height) return '50% 50%';
  const scale = Math.max(canvas.width / source.width, canvas.height / source.height);
  const position = (input: number, output: number, offset: number) => {
    const overflow = input - output;
    return overflow > 0.01 ? Math.max(0, Math.min(1, 0.5 + offset * input / overflow)) * 100 : 50;
  };
  return `${position(source.width * scale, canvas.width, positionX)}% ${position(source.height * scale, canvas.height, positionY)}%`;
}
