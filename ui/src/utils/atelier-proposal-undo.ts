function record(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

export function latestUndoableProposal(proposals: any[] | null | undefined, currentRevision: unknown): Record<string, any> | null {
  const latest = [...(Array.isArray(proposals) ? proposals : [])]
    .reverse()
    .find((proposal) => String(proposal?.status || '') === 'applied');
  if (!latest) return null;
  const appliedRevision = Number(latest.applied_revision);
  const revision = Number(currentRevision);
  if (!Number.isFinite(appliedRevision) || !Number.isFinite(revision) || appliedRevision !== revision) return null;
  const undo = record(latest.undo_record);
  const kind = String(undo.kind || '');
  if (kind === 'canvas_layout' || kind === 'canvas_v2_layout') return latest;
  if (kind === 'shot_resource_link' && undo.changed !== false) return latest;
  return null;
}
