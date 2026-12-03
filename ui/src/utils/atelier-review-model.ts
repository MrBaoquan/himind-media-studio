const asArray = (value: any): any[] => Array.isArray(value) ? value : [];
const asRecord = (value: any): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value : {};
const asText = (value: any): string => value === null || value === undefined ? '' : String(value);

export function selectedTakeForReview(shot: Record<string, any>): Record<string, any> | null {
  const takes = asArray(shot.takes);
  const selectedID = asText(shot.selected_take_id).trim();
  return (selectedID ? takes.find((take) => asText(take?.id) === selectedID) : null)
    ?? takes.find((take) => asText(take?.status) === 'selected')
    ?? null;
}

export function framePathFor(shot: Record<string, any>): string {
  const take = selectedTakeForReview(shot);
  const explicit = asText(shot.review_frame_path || shot.preview_frame_path || shot.poster_path || take?.preview_path || take?.thumbnail_path).trim();
  if (explicit) return explicit;
  const image = [...asArray(shot.asset_refs), asText(take?.path), asText(take?.generation_manifest?.path)]
    .map(asText)
    .find((value) => /\.(?:png|jpe?g|webp|gif)$/iu.test(value));
  return image || '';
}

export function reviewVideoPath(shot: Record<string, any>): string {
  const take = selectedTakeForReview(shot);
  const path = asText(take?.path || take?.generation_manifest?.path).trim();
  if (path && /\.(?:mp4|webm|mov|m4v)$/iu.test(path)) return path;
  return asArray(shot.asset_refs).map(asText).find((value) => /\.(?:mp4|webm|mov|m4v)$/iu.test(value)) || '';
}

export function reviewShotCopy(shot: Record<string, any>, index: number): string {
  const title = asText(shot.title || shot.visual || shot.action || shot.description).trim();
  if (title) return title;
  return `镜头 ${index + 1}`;
}

export function reviewPrompt(shot: Record<string, any>): string {
  return asText(shot.prompt || shot.visual || shot.action || shot.description).trim();
}

export function reviewRiskSummary(take: Record<string, any>, continuity: {state: string; label: string}, anchor: {state: string; label: string} | null): string[] {
  const qa = asRecord(take.qa);
  const findings = [...asArray(qa.findings), ...asArray(asRecord(qa.visual).findings)].filter(Boolean);
  const warnings = [...asArray(qa.warnings), ...asArray(asRecord(qa.visual).warnings)].filter(Boolean);
  const flags: string[] = [];
  if (findings.length) flags.push('检查有异常');
  if (warnings.length) flags.push(`${warnings.length} 条质量提醒`);
  if (continuity.state === 'retake' || continuity.state === 'stale') flags.push(continuity.label);
  if (anchor && (anchor.state === 'pending' || anchor.state === 'missing')) flags.push(anchor.label);
  return flags;
}

function workspaceMediaPath(root: string, value: string): string {
  const normalized = value.replaceAll('\\', '/');
  if (/^(?:[a-zA-Z]:\/|\/\/|\/)/u.test(normalized)) return normalized;
  return `${root.replace(/[\\/]+$/u, '')}/${normalized.replace(/^[\/]+/u, '')}`;
}

export function sceneLookup(creative: Record<string, any> | null | undefined): Record<string, string> {
  const result: Record<string, string> = {};
  for (const scene of asArray(asRecord(creative?.scenes).items)) {
    const id = asText(scene?.id);
    if (!id) continue;
    result[id] = asText(scene?.location || scene?.name || scene?.title) || id;
  }
  return result;
}

export function beatLookup(creative: Record<string, any> | null | undefined): Record<string, string> {
  const result: Record<string, string> = {};
  for (const beat of asArray(asRecord(creative?.script).beats)) {
    const id = asText(beat?.id);
    if (!id) continue;
    result[id] = asText(beat?.purpose || beat?.label || beat?.narration || beat?.on_screen_text) || id;
  }
  return result;
}



export type FactCoverageRow = {
  beat: Record<string, any>;
  beatId: string;
  claimIds: string[];
  resolvedClaims: string[];
  missingClaimIds: string[];
  required: boolean;
  shot: Record<string, any> | null;
  shotId: string;
  state: 'linked' | 'missing_claim';
};

export type SourceCoverageRow = {
  sourceId: string;
  title: string;
  url: string;
  publisher: string;
  claimIds: string[];
};

export function sourceCoverage(creative: Record<string, any> | null | undefined): {rows: SourceCoverageRow[]; reusedUrls: Array<{url: string; sourceIds: string[]}>; orphanSourceIds: string[]} {
  const claims = asArray(asRecord(creative?.research).claims);
  const sources = asArray(asRecord(creative?.research).sources);
  const rows = sources.map((source): SourceCoverageRow => {
    const sourceId = asText(source?.id).trim();
    return {
      sourceId,
      title: asText(source?.title).trim(),
      url: asText(source?.url).trim(),
      publisher: asText(source?.publisher).trim(),
      claimIds: claims.filter((claim) => asArray(claim?.evidence_refs).map(asText).includes(sourceId)).map((claim) => asText(claim?.id)).filter(Boolean),
    };
  });
  const byURL = new Map<string, string[]>();
  for (const row of rows) {
    if (!row.url) continue;
    const ids = byURL.get(row.url) ?? [];
    ids.push(row.sourceId);
    byURL.set(row.url, ids);
  }
  return {
    rows,
    reusedUrls: [...byURL.entries()].filter(([, ids]) => ids.length > 1).map(([url, sourceIds]) => ({url, sourceIds})),
    orphanSourceIds: rows.filter((row) => row.claimIds.length === 0).map((row) => row.sourceId),
  };
}
export function factCoverage(creative: Record<string, any> | null | undefined): {rows: FactCoverageRow[]; claimCount: number; sourceCount: number; linkedBeats: number; linkedClaims: number; unlinkedBeats: number; missingClaimRefs: number; applicable: boolean; requiredRows: FactCoverageRow[]} {
  const claims = new Map(asArray(asRecord(creative?.research).claims).map((claim) => [asText(claim?.id), claim]));
  const shots = asArray(asRecord(creative?.storyboard).shots);
  const beats = asArray(asRecord(creative?.script).beats);
  const brief = asRecord(creative?.brief);
  const path = asText(brief.creative_path);
  const scenes = Array.isArray(creative?.scenes) ? creative.scenes : asArray(asRecord(creative?.scenes).items);
  const fictional = ['drama', 'mv'].includes(path) || (path !== 'explainer' && scenes.some((scene) => asArray(scene.character_ids).length || asArray(scene.dialogue).length));
  const checkAll = brief.fact_check_required === true || path === 'explainer' || !fictional;
  const rows = beats.map((beat): FactCoverageRow => {
    const beatId = asText(beat?.id);
    const claimIds = Array.from(new Set([...asArray(beat?.claim_refs), ...asArray(beat?.claim_ids)].map((value) => asText(value).trim()).filter(Boolean)));
    const resolvedClaims = claimIds.filter((id) => claims.has(id));
    const missingClaimIds = claimIds.filter((id) => !claims.has(id));
    const shot = shots.find((item) => asText(item?.beat_id) === beatId) ?? null;
    return {beat, beatId, claimIds, resolvedClaims, missingClaimIds, required: checkAll || claimIds.length > 0 || beat.requires_fact_check === true, shot, shotId: asText(shot?.id), state: missingClaimIds.length ? 'missing_claim' : 'linked'};
  });
  const requiredRows = rows.filter((row) => row.required);
  return {
    rows,
    requiredRows,
    applicable: checkAll || requiredRows.length > 0 || claims.size > 0,
    claimCount: claims.size,
    sourceCount: asArray(asRecord(creative?.research).sources).filter((source) => asText(source?.id)).length,
    linkedBeats: rows.filter((row) => row.resolvedClaims.length > 0).length,
    linkedClaims: new Set(rows.flatMap((row) => row.resolvedClaims)).size,
    unlinkedBeats: requiredRows.filter((row) => row.claimIds.length === 0).length,
    missingClaimRefs: rows.reduce((total, row) => total + row.missingClaimIds.length, 0),
  };
}

