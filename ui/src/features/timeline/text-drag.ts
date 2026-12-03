export type TextPoint = {x: number; y: number};
export type TextBounds = {width: number; height: number; textWidth: number; textHeight: number};

export function dragTextPosition(origin: TextPoint, delta: TextPoint, bounds: TextBounds, free = false) {
  const axis = (value: number, pixels: number, extent: number) => {
    const half = Math.min(0.5, Math.max(0, extent / Math.max(1, pixels) / 2));
    const clamped = Math.max(half, Math.min(1 - half, value));
    const targets = [half, 0.1 + half, 0.5, 0.9 - half, 1 - half].filter(v => v >= half && v <= 1 - half);
    const nearest = targets.reduce((best, v) => Math.abs(v - clamped) < Math.abs(best - clamped) ? v : best, targets[0]);
    const snapped = !free && Math.abs(nearest - clamped) * pixels <= 5;
    return {value: snapped ? nearest : clamped, guide: snapped ? nearest : null};
  };
  const x = axis(origin.x + delta.x / Math.max(1, bounds.width), bounds.width, bounds.textWidth);
  const y = axis(origin.y + delta.y / Math.max(1, bounds.height), bounds.height, bounds.textHeight);
  return {x: x.value, y: y.value, guideX: x.guide, guideY: y.guide};
}
