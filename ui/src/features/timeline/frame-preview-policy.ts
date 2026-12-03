export type PreviewSource = {workspace: string; timeline: unknown; frame: number; playing: boolean; captions: boolean};

export function samePreviewSource(left: PreviewSource | null, right: PreviewSource) {
  return Boolean(left && left.workspace === right.workspace && left.timeline === right.timeline && left.frame === right.frame && left.playing === right.playing && left.captions === right.captions);
}

export function shouldAutoPreview(source: PreviewSource, previousAttempt: PreviewSource | null, enabled: boolean, pending: boolean) {
  return enabled && Boolean(source.timeline) && !source.playing && !pending && !samePreviewSource(previousAttempt, source);
}
