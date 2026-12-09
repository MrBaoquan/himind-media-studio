const END_PADDING_PX = 24;
const SNAP_DISTANCE_PX = 8;

export function timelineViewportCoordinates(width: number, gutter: number, duration: number, scale: number | null) {
  const viewportWidth = Math.max(1, width - gutter);
  const fitScale = Math.max(1, viewportWidth - END_PADDING_PX) / duration;
  const maxScale = Math.min(Math.max(fitScale * 12, 16), 16_000_000 / duration);
  const pxPerFrame = Math.max(fitScale, Math.min(maxScale, scale ?? fitScale));
  const laneWidth = duration * pxPerFrame;
  const contentWidth = gutter + laneWidth + END_PADDING_PX;
  const frameAt = (pixel: number) => Math.max(0, Math.min(duration, pixel / pxPerFrame));
  const scrollFor = (frame: number, pixel: number) => Math.max(0, Math.min(contentWidth - width, frame * pxPerFrame - pixel));
  return {viewportWidth, fitScale, pxPerFrame, laneWidth, contentWidth, frameAt, scrollFor};
}

export function snapTimelineDelta(delta: number, pxPerFrame: number, edges: readonly number[], targets: readonly number[], minDelta: number) {
  let snapped = Math.max(minDelta, Math.round(delta));
  let closest = Infinity;
  for (const target of targets) {
    for (const edge of edges) {
      const candidate = target - edge;
      const distance = Math.abs(candidate - delta) * pxPerFrame;
      if (candidate >= minDelta && distance <= SNAP_DISTANCE_PX && distance < closest) {
        snapped = candidate;
        closest = distance;
      }
    }
  }
  return snapped;
}
