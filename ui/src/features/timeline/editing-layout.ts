export const editingLayout = {
  dockWidth: 1000,
  centerMin: 640,
  leftMin: 220, leftMax: 420, leftDefault: 280,
  rightMin: 260, rightMax: 460, rightDefault: 360,
  timelineMin: 152, timelineDefault: 228,
  monitorMin: 196, compactMonitorMin: 150, divider: 14,
  sourceMin: 28, sourceMax: 60, sourceDefault: 42,
} as const;

export function clampLayout(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, Number.isFinite(value) ? Math.round(value) : min));
}

export function dockedEditingLayout(width: number, leftOpen: boolean, rightOpen: boolean, leftWidth: number, rightWidth: number) {
  const spec = editingLayout;
  const available = Math.max(0, Math.floor(width) - spec.centerMin);
  const docked = width >= spec.dockWidth &&
    available >= (leftOpen ? spec.leftMin : 0) + (rightOpen ? spec.rightMin : 0);
  const right = docked && rightOpen ? clampLayout(rightWidth, spec.rightMin, Math.min(spec.rightMax, available - (leftOpen ? spec.leftMin : 0))) : 0;
  const left = docked && leftOpen ? clampLayout(leftWidth, spec.leftMin, Math.min(spec.leftMax, available - right)) : 0;
  return {
    docked, left, right,
    leftMax: Math.min(spec.leftMax, available - right),
    rightMax: Math.min(spec.rightMax, available - left),
  };
}
