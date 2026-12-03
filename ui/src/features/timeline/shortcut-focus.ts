/** Editing shortcuts are available on the playhead without taking over its native seek keys. */
export function timelineShortcutFocus(target: HTMLElement | null): 'playhead' | 'editing' | 'blocked' {
  if (target?.closest('[role="tablist"], .timeline-side-panel, video, audio')) return 'blocked';
  if (target?.matches('input.program-monitor-scrub')) return 'playhead';
  if (target?.matches('input, textarea, select') || target?.isContentEditable) return 'blocked';
  return 'editing';
}
