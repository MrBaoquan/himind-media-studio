export function subtitleFrameSeconds(frame: number, fps: number) {
  return Number((frame / fps).toFixed(6));
}

export function normalizeSubtitleSeconds(seconds: number, fps: number) {
  return subtitleFrameSeconds(Math.round(seconds * fps), fps);
}
