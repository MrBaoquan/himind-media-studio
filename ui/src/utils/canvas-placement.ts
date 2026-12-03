export type CanvasPlacementRect = {
  x: number;
  y: number;
  width?: number;
  height?: number;
};

type PlacementNode = {
  width?: number;
  height?: number;
};

function finite(value: unknown, fallback: number): number {
  const number = Number(value);
  return Number.isFinite(number) ? number : fallback;
}

type NormalizedPlacementRect = {x: number; y: number; width: number; height: number};

function intersects(a: NormalizedPlacementRect, b: NormalizedPlacementRect, gap: number): boolean {
  return a.x < b.x + b.width + gap
    && a.x + a.width + gap > b.x
    && a.y < b.y + b.height + gap
    && a.y + a.height + gap > b.y;
}

export function placeCanvasNodeWithoutOverlap(
  requested: {x: number; y: number},
  node: PlacementNode,
  existing: CanvasPlacementRect[],
  gap = 24,
): {x: number; y: number} {
  const width = Math.max(1, finite(node.width, 300));
  const height = Math.max(1, finite(node.height, 220));
  const rects = existing.map((item) => ({
    x: finite(item.x, 0),
    y: finite(item.y, 0),
    width: Math.max(1, finite(item.width, width)),
    height: Math.max(1, finite(item.height, height)),
  }));
  const requestedRect = {x: finite(requested.x, 0), y: finite(requested.y, 0), width, height};
  if (!rects.some((item) => intersects(requestedRect, item, gap))) return {x: requestedRect.x, y: requestedRect.y};

  const stepX = Math.max(48, width + gap);
  const stepY = Math.max(48, height + gap);
  for (let ring = 1; ring <= 8; ring += 1) {
    for (let dx = -ring; dx <= ring; dx += 1) {
      for (let dy = -ring; dy <= ring; dy += 1) {
        if (Math.abs(dx) !== ring && Math.abs(dy) !== ring) continue;
        const candidate = {x: requestedRect.x + dx * stepX, y: requestedRect.y + dy * stepY, width, height};
        if (!rects.some((item) => intersects(candidate, item, gap))) return {x: candidate.x, y: candidate.y};
      }
    }
  }
  return {x: requestedRect.x + stepX, y: requestedRect.y + stepY};
}