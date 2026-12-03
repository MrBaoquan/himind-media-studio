export type TimelineCommitState = {
  dirty: boolean;
  pending: Array<Record<string, unknown>>;
};

function canonicalJSON(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(canonicalJSON).join(',')}]`;
  if (value && typeof value === 'object') {
    return `{${Object.entries(value as Record<string, unknown>)
      .sort(([left], [right]) => left.localeCompare(right))
      .map(([key, item]) => `${JSON.stringify(key)}:${canonicalJSON(item)}`)
      .join(',')}}`;
  }
  return JSON.stringify(value);
}

export function timelineSnapshotsEqual(left: unknown, right: unknown): boolean {
  return canonicalJSON(left) === canonicalJSON(right);
}

export function previewTimelineCommands(state: TimelineCommitState, commands: Array<Record<string, unknown>>): TimelineCommitState {
  return {dirty: true, pending: [...state.pending, ...commands]};
}

export function replaceTimelinePreview(_state: TimelineCommitState, currentTimeline: unknown, savedTimeline: unknown): TimelineCommitState {
  return {dirty: !timelineSnapshotsEqual(currentTimeline, savedTimeline), pending: []};
}

export function markTimelineSaved(): TimelineCommitState {
  return {dirty: false, pending: []};
}

export function timelineSaveInput(base: Record<string, unknown>, state: TimelineCommitState) {
  return {...base, commands: state.pending};
}
