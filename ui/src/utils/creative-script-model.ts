const asArray = (value: any): any[] => Array.isArray(value) ? value : [];
const asText = (value: any): string => value === null || value === undefined ? '' : String(value);

export type DuplicateNarrationGroup = {
  key: string;
  indexes: number[];
  beatIds: string[];
  count: number;
};

export function duplicateNarrationGroups(beats: any[]): DuplicateNarrationGroup[] {
  const groups = new Map<string, {indexes: number[]; beatIds: string[]}>();
  beats.forEach((beat, index) => {
    const key = asText(beat?.narration).trim();
    if (key.length < 2) return;
    const current = groups.get(key) ?? {indexes: [], beatIds: []};
    current.indexes.push(index);
    const beatId = asText(beat?.id).trim();
    if (beatId) current.beatIds.push(beatId);
    groups.set(key, current);
  });
  return [...groups.entries()]
    .filter(([, group]) => group.indexes.length > 1)
    .map(([key, group]) => ({key, indexes: group.indexes, beatIds: group.beatIds, count: group.indexes.length}));
}

export type SceneAssignmentState = 'linked' | 'missing' | 'unknown';

export type SceneAssignmentRow = {
  beat: any;
  beatId: string;
  sceneId: string;
  sceneIndex: number;
  state: SceneAssignmentState;
};

export function sceneAssignmentCoverage(beats: any[], scenes: any[]): {
  rows: SceneAssignmentRow[];
  linkedCount: number;
  missingCount: number;
  unassignedBeatIds: string[];
  sceneCounts: Array<{sceneId: string; count: number}>;
} {
  const sceneIds = scenes.map((scene) => asText(scene?.id).trim()).filter(Boolean);
  const rows = beats.map((beat): SceneAssignmentRow => {
    const sceneId = asText(beat?.scene_id).trim();
    const sceneIndex = sceneId ? sceneIds.indexOf(sceneId) : -1;
    return {
      beat,
      beatId: asText(beat?.id).trim(),
      sceneId,
      sceneIndex,
      state: !sceneId ? 'missing' : sceneIndex >= 0 ? 'linked' : 'unknown',
    };
  });
  const counts = new Map(sceneIds.map((sceneId) => [sceneId, 0]));
  for (const row of rows) {
    if (row.state === 'linked') counts.set(row.sceneId, (counts.get(row.sceneId) ?? 0) + 1);
  }
  return {
    rows,
    linkedCount: rows.filter((row) => row.state === 'linked').length,
    missingCount: rows.filter((row) => row.state !== 'linked').length,
    unassignedBeatIds: rows.filter((row) => row.state !== 'linked').map((row) => row.beatId).filter(Boolean),
    sceneCounts: [...counts.entries()].map(([sceneId, count]) => ({sceneId, count})),
  };
}

export type SceneBeatCoverageRow = {
  sceneId: string;
  sceneIndex: number;
  beatIds: string[];
  shotIds: string[];
  uncoveredBeatIds: string[];
  orphanShotIds: string[];
  beatSeconds: number;
  shotSeconds: number;
};

export function sceneBeatCoverage(beats: any[], scenes: any[], shots: any[]): {rows: SceneBeatCoverageRow[]; uncoveredCount: number; orphanShotCount: number; unassignedScriptShotCount: number} {
  const rows = scenes.map((scene, sceneIndex): SceneBeatCoverageRow => {
    const sceneId = asText(scene?.id).trim();
    const sceneBeats = beats.filter((beat) => asText(beat?.scene_id).trim() === sceneId);
    const beatIds = sceneBeats.map((beat) => asText(beat?.id).trim()).filter(Boolean);
    const beatIdSet = new Set(beatIds);
    const sceneShots = shots.filter((shot) => asText(shot?.scene_id).trim() === sceneId);
    const coveredBeatIds = new Set(sceneShots.map((shot) => asText(shot?.beat_id).trim()).filter(Boolean));
    return {
      sceneId,
      sceneIndex,
      beatIds,
      shotIds: sceneShots.map((shot) => asText(shot?.id).trim()).filter(Boolean),
      uncoveredBeatIds: beatIds.filter((beatId) => !coveredBeatIds.has(beatId)),
      orphanShotIds: sceneShots.map((shot) => asText(shot?.id).trim()).filter(Boolean).filter((shotId) => {
        const shot = sceneShots.find((item) => asText(item?.id).trim() === shotId);
        const beatId = asText(shot?.beat_id).trim();
        return Boolean(beatId) && !beatIdSet.has(beatId);
      }),
      beatSeconds: sceneBeats.reduce((sum, beat) => sum + (Number(beat?.duration_seconds) || 0), 0),
      shotSeconds: sceneShots.reduce((sum, shot) => sum + (Number(shot?.duration_seconds) || 0), 0),
    };
  });
  const unassignedBeatIds = new Set(beats.filter((beat) => !asText(beat?.scene_id).trim()).map((beat) => asText(beat?.id).trim()).filter(Boolean));
  const unassignedScriptShotCount = shots.filter((shot) => unassignedBeatIds.has(asText(shot?.beat_id).trim())).length;
  return {
    rows,
    uncoveredCount: rows.reduce((sum, row) => sum + row.uncoveredBeatIds.length, 0),
    orphanShotCount: rows.reduce((sum, row) => sum + row.orphanShotIds.length, 0),
    unassignedScriptShotCount,
  };
}

export function nextShotID(shots: any[]): string {
  const used = new Set(shots.map((shot) => asText(shot?.id).trim()).filter(Boolean));
  let index = shots.length + 1;
  while (used.has(`shot${String(index).padStart(2, '0')}`)) index += 1;
  return `shot${String(index).padStart(2, '0')}`;
}

export function missingShotDraft(input: {shots: any[]; sceneId: string; beat: any}): Record<string, any> {
  const sceneId = asText(input.sceneId).trim();
  const beatId = asText(input.beat?.id).trim();
  return {
    id: nextShotID(input.shots),
    shot: 'cinematic',
    scene_id: sceneId,
    beat_id: beatId,
    duration_seconds: Number(input.beat?.duration_seconds) || 5,
    visual: asText(input.beat?.visual_intent) || asText(input.beat?.narration) || asText(input.beat?.on_screen_text),
    text: asText(input.beat?.on_screen_text),
    provider: '',
    technique: '',
    prompt: '',
    fallback_provider: '',
    status: 'planned',
    reference_assets: [],
    anchor_ids: [],
  };
}

export type MissingShotPlanItem = {
  beatId: string;
  sceneId: string;
  sceneLabel: string;
  shotId: string;
  durationSeconds: number;
  visual: string;
};

export function missingShotPlan(input: {beats: any[]; scenes: any[]; shots: any[]; sceneId?: string}): MissingShotPlanItem[] {
  const sceneId = asText(input.sceneId).trim();
  const coverage = sceneBeatCoverage(input.beats, input.scenes, input.shots);
  const uncovered = new Set(coverage.rows.flatMap((row) => row.uncoveredBeatIds));
  const sceneByID = new Map(input.scenes.map((scene, index) => [asText(scene?.id).trim(), {scene, index}]));
  let shotIndex = input.shots.length + 1;
  const usedIds = new Set(input.shots.map((shot) => asText(shot?.id).trim()).filter(Boolean));
  const items: MissingShotPlanItem[] = [];
  for (const beat of input.beats) {
    const beatId = asText(beat?.id).trim();
    const beatSceneId = asText(beat?.scene_id).trim();
    if (!beatId || !beatSceneId || uncovered.size === 0 || !uncovered.has(beatId)) continue;
    if (sceneId && beatSceneId !== sceneId) continue;
    while (usedIds.has(`shot${String(shotIndex).padStart(2, '0')}`)) shotIndex += 1;
    const shotId = `shot${String(shotIndex).padStart(2, '0')}`;
    usedIds.add(shotId);
    shotIndex += 1;
    const scene = sceneByID.get(beatSceneId);
    items.push({
      beatId,
      sceneId: beatSceneId,
      sceneLabel: asText(scene?.scene?.location) || '未命名场景',
      shotId,
      durationSeconds: Number(beat?.duration_seconds) || 5,
      visual: asText(beat?.visual_intent) || asText(beat?.narration) || asText(beat?.on_screen_text),
    });
  }
  return items;
}

export type ShotReadinessState = 'ready' | 'blocked' | 'warning';
export type ShotReadinessItem = {
  shotId: string;
  beatId: string;
  sceneLabel: string;
  provider: string;
  providerLabel: string;
  durationSeconds: number;
  estimatedCostCny: number | null;
  issues: string[];
  warnings: string[];
  state: ShotReadinessState;
};

export function shotGenerationReadiness(input: {
  shots: any[];
  scenes: any[];
  providers: any[];
  videoCosts: Record<string, number>;
}): {items: ShotReadinessItem[]; readyCount: number; blockedCount: number; warningCount: number; imageCount: number; videoCount: number; estimatedVideoCostCny: number} {
  const sceneByID = new Map(input.scenes.map((scene) => [asText(scene?.id).trim(), scene]));
  const providerByID = new Map(input.providers.map((provider) => [asText(provider?.id).trim(), provider]));
  const items = input.shots.map((shot): ShotReadinessItem => {
    const shotId = asText(shot?.id).trim();
    const beatId = asText(shot?.beat_id).trim();
    const sceneId = asText(shot?.scene_id).trim();
    const provider = asText(shot?.provider).trim();
    const providerInfo = providerByID.get(provider);
    const providerLabel = asText(providerInfo?.name) || provider || '未选择生成方式';
    const issues: string[] = [];
    const warnings: string[] = [];
    if (!shotId) issues.push('缺少镜头编号');
    if (!beatId) issues.push('未关联脚本段落');
    if (!sceneId) issues.push('未关联场景');
    else if (!sceneByID.has(sceneId)) issues.push('关联场景不存在');
    if (!provider) issues.push('未选择生成方式');
    else if (providerInfo && providerInfo.available === false) issues.push('生成方式当前不可用');
    const prompt = asText(shot?.prompt || shot?.visual).trim();
    if (!prompt) issues.push('缺少画面描述');
    if (provider === 'ai.video' && !asText(shot?.generation_reason).trim()) issues.push('未填写使用视频生成的原因');
    if (provider === 'ai.video' && asText(shot?.status) === 'generated' && !asText(shot?.selected_take_id)) warnings.push('已有生成结果但尚未采用版本');
    if (asText(shot?.status) === 'failed') warnings.push('上次生成失败，需要重试');
    if (provider === 'ai.video') {
      const resolution = asText(shot?.video_resolution) === '720p' ? '720p' : '480p';
      if (resolution === '720p') warnings.push('720p 成本更高');
    }
    const resolution = asText(shot?.video_resolution) === '720p' ? '720p' : '480p';
    const estimatedCostCny = provider === 'ai.video' ? Number(input.videoCosts[resolution] ?? 0) || 0 : null;
    return {shotId, beatId, sceneLabel: asText(sceneByID.get(sceneId)?.location) || (sceneId ? '未命名场景' : '未关联场景'), provider, providerLabel, durationSeconds: Number(shot?.duration_seconds) || 0, estimatedCostCny, issues, warnings, state: issues.length ? 'blocked' : warnings.length ? 'warning' : 'ready'};
  });
  return {
    items,
    readyCount: items.filter((item) => item.state === 'ready').length,
    blockedCount: items.filter((item) => item.state === 'blocked').length,
    warningCount: items.filter((item) => item.state === 'warning').length,
    imageCount: items.filter((item) => item.provider === 'ai.image').length,
    videoCount: items.filter((item) => item.provider === 'ai.video').length,
    estimatedVideoCostCny: items.reduce((sum, item) => sum + (item.estimatedCostCny ?? 0), 0),
  };
}

export type ShotGenerationConfirmation = {
  schema: 'himind.video.shot-generation-confirmation.v1';
  creative_revision: number;
  created_at: string;
  shot_ids: string[];
  blocked_shot_ids: string[];
  warning_shot_ids: string[];
  image_count: number;
  video_count: number;
  estimated_video_cost_cny: number;
  budget_limit_cny: number;
  summary: string;
};

export type ShotGenerationGate = {
  allowed: boolean;
  code: 'allowed' | 'confirmation_missing' | 'confirmation_stale' | 'confirmation_blocked' | 'shot_not_confirmed' | 'shot_blocked' | 'shot_running' | 'budget_exceeded';
  message: string;
  confirmationCostCny: number;
  shotCostCny: number;
  budgetLimitCny: number;
  projectedCostCny: number;
};

export function shotGenerationConfirmation(input: {
  creativeRevision: number;
  readiness: {items: ShotReadinessItem[]};
  shotIds?: string[];
  createdAt?: string;
  budgetLimitCny?: number;
}): ShotGenerationConfirmation {
  const selected = new Set((input.shotIds?.length ? input.shotIds : input.readiness.items.filter((item) => item.state !== 'blocked').map((item) => item.shotId)).map(asText).filter(Boolean));
  const items = input.readiness.items.filter((item) => selected.has(item.shotId));
  const blocked = items.filter((item) => item.state === 'blocked').map((item) => item.shotId);
  const warnings = items.filter((item) => item.state === 'warning').map((item) => item.shotId);
  const imageCount = items.filter((item) => item.provider === 'ai.image').length;
  const videoCount = items.filter((item) => item.provider === 'ai.video').length;
  const estimated = items.reduce((sum, item) => sum + (item.estimatedCostCny ?? 0), 0);
  const requestedBudget = Number(input.budgetLimitCny);
  const budget = Number.isFinite(requestedBudget) && requestedBudget >= 0 ? requestedBudget : estimated;
  return {
    schema: 'himind.video.shot-generation-confirmation.v1',
    creative_revision: Number(input.creativeRevision) || 0,
    created_at: asText(input.createdAt) || new Date().toISOString(),
    shot_ids: items.map((item) => item.shotId),
    blocked_shot_ids: blocked,
    warning_shot_ids: warnings,
    image_count: imageCount,
    video_count: videoCount,
    estimated_video_cost_cny: Number(estimated.toFixed(2)),
    budget_limit_cny: Number(budget.toFixed(2)),
    summary: `${items.length} 个镜头 · 图片 ${imageCount} · 视频 ${videoCount} · 公开牌价估算约 ¥${estimated.toFixed(2)} · 本轮上限 ¥${budget.toFixed(2)}`,
  };
}

export function shotGenerationConfirmationState(confirmation: any, creativeRevision: number): 'none' | 'current' | 'stale' | 'blocked' {
  if (!confirmation || !asText(confirmation.schema)) return 'none';
  if (Number(confirmation.creative_revision) !== Number(creativeRevision)) return 'stale';
  if (asArray(confirmation.blocked_shot_ids).length) return 'blocked';
  return 'current';
}

export function shotGenerationGate(input: {
  confirmation: any;
  creativeRevision: number;
  readiness: {items: ShotReadinessItem[]};
  shotId: string;
  committedVideoCostCny?: number;
}): ShotGenerationGate {
  const confirmationCost = Number(input.confirmation?.estimated_video_cost_cny) || 0;
  const shot = input.readiness.items.find((item) => item.shotId === input.shotId);
  const shotCost = Number(shot?.estimatedCostCny) || 0;
  const budget = Number(input.confirmation?.budget_limit_cny);
  const budgetLimit = Number.isFinite(budget) && budget >= 0 ? budget : confirmationCost;
  const committed = Math.max(0, Number(input.committedVideoCostCny) || 0);
  const projected = Number((committed + shotCost).toFixed(2));
  const result = (allowed: boolean, code: ShotGenerationGate['code'], message: string): ShotGenerationGate => ({allowed, code, message, confirmationCostCny: confirmationCost, shotCostCny: shotCost, budgetLimitCny: budgetLimit, projectedCostCny: projected});
  const state = shotGenerationConfirmationState(input.confirmation, input.creativeRevision);
  if (state === 'none') return result(false, 'confirmation_missing', '先生成确认单，核对本次镜头范围和费用');
  if (state === 'stale') return result(false, 'confirmation_stale', '确认单已过期，请按当前稿件重新记录');
  if (state === 'blocked') return result(false, 'confirmation_blocked', '确认单包含需要补全的镜头');
  if (!shot || !asArray(input.confirmation?.shot_ids).map(asText).includes(input.shotId)) return result(false, 'shot_not_confirmed', '当前镜头不在确认单范围内，请重新记录');
  if (shot.state === 'blocked') return result(false, 'shot_blocked', '先补全当前镜头的生成条件');
  if (shotCost > budgetLimit + 0.001 || projected > budgetLimit + 0.001) return result(false, 'budget_exceeded', `本次预计 ¥${projected.toFixed(2)}，超过确认单上限 ¥${budgetLimit.toFixed(2)}`);
  return result(true, 'allowed', '确认单有效，可以提交本镜头的生成任务');
}

export function shotGenerationScopeGate(input: {confirmation: any; creativeRevision: number; readiness: {items: ShotReadinessItem[]}; shotId: string}): Pick<ShotGenerationGate, 'allowed' | 'code' | 'message'> {
  const state = shotGenerationConfirmationState(input.confirmation, input.creativeRevision);
  if (state === 'none') return {allowed: false, code: 'confirmation_missing', message: '先生成确认单，核对本次镜头范围'};
  if (state === 'stale') return {allowed: false, code: 'confirmation_stale', message: '确认单已过期，请按当前稿件重新记录'};
  if (state === 'blocked') return {allowed: false, code: 'confirmation_blocked', message: '确认单包含需要补全的镜头'};
  const shot = input.readiness.items.find((item) => item.shotId === input.shotId);
  if (!shot || !asArray(input.confirmation?.shot_ids).map(asText).includes(input.shotId)) return {allowed: false, code: 'shot_not_confirmed', message: '当前镜头不在确认单范围内，请重新记录'};
  if (shot.state === 'blocked') return {allowed: false, code: 'shot_blocked', message: '先补全当前镜头的生成条件'};
  return {allowed: true, code: 'allowed', message: '确认单有效，镜头在本次制作范围内'};
}
export type ShotGenerationBatchItem = ShotGenerationGate & {
  shotId: string;
  cumulativeCostCny: number;
};

export function shotGenerationBatchPreflight(input: {
  confirmation: any;
  creativeRevision: number;
  readiness: {items: ShotReadinessItem[]};
  shotIds: string[];
  committedVideoCostCny?: number;
  runningShotIds?: string[];
}): {items: ShotGenerationBatchItem[]; allowedShotIds: string[]; blockedShotIds: string[]; estimatedAllowedCostCny: number} {
  const running = new Set((input.runningShotIds ?? []).map(asText).filter(Boolean));
  let committed = Math.max(0, Number(input.committedVideoCostCny) || 0);
  const seen = new Set<string>();
  const items = input.shotIds.map(asText).filter((shotId) => shotId && !seen.has(shotId) && Boolean(seen.add(shotId))).map((shotId) => {
    const shot = input.readiness.items.find((item) => item.shotId === shotId);
    const shotCost = Number(shot?.estimatedCostCny) || 0;
    const gate = running.has(shotId)
      ? {allowed: false, code: 'shot_running' as const, message: '已有生成任务在运行，不能重复提交', confirmationCostCny: Number(input.confirmation?.estimated_video_cost_cny) || 0, shotCostCny: shotCost, budgetLimitCny: Number(input.confirmation?.budget_limit_cny) || 0, projectedCostCny: Number((committed + shotCost).toFixed(2))}
      : shotGenerationGate({confirmation: input.confirmation, creativeRevision: input.creativeRevision, readiness: input.readiness, shotId, committedVideoCostCny: committed});
    if (gate.allowed) committed = Number((committed + shotCost).toFixed(2));
    return {...gate, shotId, cumulativeCostCny: committed};
  });
  return {
    items,
    allowedShotIds: items.filter((item) => item.allowed).map((item) => item.shotId),
    blockedShotIds: items.filter((item) => !item.allowed).map((item) => item.shotId),
    estimatedAllowedCostCny: committed,
  };
}
export type ScriptDurationFacts = {
  targetSeconds: number;
  scriptSeconds: number;
  storyboardSeconds: number;
  timelineSeconds: number;
  scriptGap: number;
  timelineGap: number;
  needsDecision: boolean;
  label: string;
};

export function scriptDurationDecision(input: {targetSeconds: number; scriptSeconds: number; storyboardSeconds: number; timelineSeconds: number}): ScriptDurationFacts {
  const targetSeconds = Number(input.targetSeconds) || 0;
  const scriptSeconds = Number(input.scriptSeconds) || 0;
  const storyboardSeconds = Number(input.storyboardSeconds) || 0;
  const timelineSeconds = Number(input.timelineSeconds) || 0;
  const scriptGap = scriptSeconds - storyboardSeconds;
  const timelineGap = timelineSeconds > 0 ? timelineSeconds - storyboardSeconds : 0;
  const needsDecision = Math.abs(scriptGap) >= 0.5 || Math.abs(timelineGap) >= 0.5;
  let label = '需求、脚本与已制作内容一致';
  if (Math.abs(scriptGap) >= 0.5) label = scriptGap > 0 ? `脚本比已制作内容多 ${Math.abs(scriptGap)} 秒` : `脚本比已制作内容少 ${Math.abs(scriptGap)} 秒`;
  else if (Math.abs(timelineGap) >= 0.5) label = timelineGap > 0 ? `时间线比已制作内容多 ${Math.abs(timelineGap)} 秒` : `时间线比已制作内容少 ${Math.abs(timelineGap)} 秒`;
  return {targetSeconds, scriptSeconds, storyboardSeconds, timelineSeconds, scriptGap, timelineGap, needsDecision, label};
}
export type ScriptDurationAction = 'shorten_script' | 'extend_storyboard' | 'new_project_version' | 'accept_current_cut';
export type ScriptDurationRecord = {
  action: ScriptDurationAction;
  label: string;
  note: string;
  decided_at: string;
};
export type ScriptDurationDecisionInput = {
  action: ScriptDurationAction;
  note?: string;
  decidedAt?: string;
};
const durationActionLabels: Record<ScriptDurationAction, string> = {
  shorten_script: '缩短脚本，匹配当前剪辑',
  extend_storyboard: '保留完整脚本，后续补足镜头',
  new_project_version: '另建项目版本，从头制作',
  accept_current_cut: '接受当前成片，脚本只作留存',
};
export function durationDecisionSummary(script: any): {state: 'undecided' | 'decided'; action: string; label: string; note: string} {
  const decision = script?.duration_decision && typeof script.duration_decision === 'object' ? script.duration_decision : null;
  const action = decision ? asText(decision.action) : '';
  if (!action) return {state: 'undecided', action: '', label: '尚未记录处理方式', note: ''};
  return {state: 'decided', action, label: asText(decision.label) || durationActionLabels[action as ScriptDurationAction] || '已记录处理方式', note: asText(decision.note)};
}
export function durationDecisionRecord(script: any, input: ScriptDurationDecisionInput | null): any {
  const next = {...(script || {})};
  if (!input) {
    delete next.duration_decision;
    return next;
  }
  next.duration_decision = {
    action: input.action,
    label: durationActionLabels[input.action],
    note: asText(input.note).trim(),
    decided_at: asText(input.decidedAt) || new Date().toISOString(),
  };
  return next;
}




export type SceneAssignmentPatch = {
  index: number;
  beatId: string;
  sceneId: string;
};

export function assignScenesToBeats(beats: any[], beatIds: string[], sceneId: string): {beats: any[]; changedIndexes: number[]} {
  const targets = new Set(beatIds.map((id) => asText(id).trim()).filter(Boolean));
  const changedIndexes: number[] = [];
  const next = beats.map((beat, index) => {
    const beatId = asText(beat?.id).trim();
    if (!targets.has(beatId) || asText(beat?.scene_id).trim() === sceneId) return beat;
    changedIndexes.push(index);
    return {...beat, scene_id: sceneId};
  });
  return {beats: next, changedIndexes};
}

export type ScriptReviewIssueKind = 'duplicate_narration' | 'scene_assignment';
export type ScriptReviewIssueDraft = {
  id: string;
  target_type: 'script';
  target_id: string;
  finding: string;
  severity: 'risk' | 'opportunity';
  status: 'open';
  resolution: string;
  source: 'script_diagnostic';
  source_kind: ScriptReviewIssueKind;
  source_key: string;
  beat_ids: string[];
  created_at: string;
  created_from: string;
};

export function scriptReviewIssueDraft(input: {
  kind: ScriptReviewIssueKind;
  key: string;
  beatIds: string[];
  targetId?: string;
  sceneLabel?: string;
  id?: string;
  createdAt?: string;
}): ScriptReviewIssueDraft {
  const beatIds = Array.from(new Set(input.beatIds.map((value) => asText(value).trim()).filter(Boolean)));
  const targetId = asText(input.targetId).trim() || beatIds[0] || '';
  const createdAt = asText(input.createdAt) || new Date().toISOString();
  const suffix = (input.key || targetId || createdAt).replace(/[^a-zA-Z0-9_-]+/gu, '-').slice(0, 24);
  const finding = input.kind === 'duplicate_narration'
    ? `重复台词待确认：${input.key}（涉及 ${beatIds.join('、') || '未编号段落'}）。请判断是刻意重复、对白回声或误粘贴。`
    : `未关联场景待确认：${beatIds.join('、') || targetId || '未编号段落'}。请判断归属${asText(input.sceneLabel).trim() ? `到「${asText(input.sceneLabel).trim()}」` : '到哪一场'}。`;
  return {
    id: asText(input.id).trim() || `diag-${input.kind}-${suffix || Date.now().toString(36)}`,
    target_type: 'script',
    target_id: targetId,
    finding,
    severity: 'risk',
    status: 'open',
    resolution: '',
    source: 'script_diagnostic',
    source_kind: input.kind,
    source_key: input.key,
    beat_ids: beatIds,
    created_at: createdAt,
    created_from: createdAt,
  };
}

export type ScriptReviewQueueState = 'todo' | 'recorded' | 'decided';
export type ScriptReviewQueueItem = {
  id: string;
  kind: 'duplicate_narration' | 'scene_assignment' | 'duration';
  state: ScriptReviewQueueState;
  title: string;
  detail: string;
  targetId: string;
  beatIds: string[];
  sourceKey: string;
};

export function scriptReviewQueue(input: {
  duplicateGroups: DuplicateNarrationGroup[];
  sceneAssignment: {unassignedBeatIds: string[]};
  durationNeedsDecision: boolean;
  durationLabel: string;
  durationDecision: {state: 'undecided' | 'decided'; label: string};
  feedback: any[];
}): {items: ScriptReviewQueueItem[]; todoCount: number; recordedCount: number; decidedCount: number} {
  const diagnosticFeedback = input.feedback.filter((item) => item?.source === 'script_diagnostic');
  const signature = (kind: string, sourceKey: string, beatIds: string[]) => `${kind}:${sourceKey}:${[...beatIds].sort().join(',')}`;
  const recorded = new Set(diagnosticFeedback.map((item) => signature(asText(item?.source_kind), asText(item?.source_key), asArray(item?.beat_ids).map(asText))));
  const sceneKey = input.sceneAssignment.unassignedBeatIds.join(',');
  const items: ScriptReviewQueueItem[] = [];
  for (const group of input.duplicateGroups) {
    const key = signature('duplicate_narration', group.key, group.beatIds);
    items.push({
      id: `duplicate:${group.key}`,
      kind: 'duplicate_narration',
      state: recorded.has(key) ? 'recorded' : 'todo',
      title: `核对重复台词：${group.key}`,
      detail: `${group.count} 段使用同一台词，需判断保留、改写或确认是有意重复`,
      targetId: group.beatIds[0] || '',
      beatIds: group.beatIds,
      sourceKey: group.key,
    });
  }
  if (input.sceneAssignment.unassignedBeatIds.length) {
    const beatIds = [...input.sceneAssignment.unassignedBeatIds];
    const key = signature('scene_assignment', sceneKey, beatIds);
    items.push({
      id: `scene:${beatIds.join(',')}`,
      kind: 'scene_assignment',
      state: recorded.has(key) ? 'recorded' : 'todo',
      title: `确认 ${beatIds.length} 段未分场的归属`,
      detail: '为段落关联场景，或先记录为审校意见留待决定',
      targetId: beatIds[0] || '',
      beatIds,
      sourceKey: sceneKey,
    });
  }
  if (input.durationNeedsDecision) {
    items.push({
      id: 'duration',
      kind: 'duration',
      state: input.durationDecision.state === 'decided' ? 'decided' : 'todo',
      title: input.durationLabel,
      detail: input.durationDecision.state === 'decided' ? `已记录处理方式：${input.durationDecision.label}` : '先记录缩短脚本、补足镜头、另建版本或接受当前成片',
      targetId: '',
      beatIds: [],
      sourceKey: 'duration',
    });
  }
  return {
    items,
    todoCount: items.filter((item) => item.state === 'todo').length,
    recordedCount: items.filter((item) => item.state === 'recorded').length,
    decidedCount: items.filter((item) => item.state === 'decided').length,
  };
}

export function mergeReviewIssueDrafts(existing: any[], incoming: ScriptReviewIssueDraft[]): {items: any[]; added: number; skipped: number} {
  const items = [...existing];
  const signatures = new Set(items.map((item) => `${asText(item?.target_type)}:${asText(item?.target_id)}:${asText(item?.finding)}`));
  let added = 0;
  let skipped = 0;
  for (const draft of incoming) {
    const signature = `${draft.target_type}:${draft.target_id}:${draft.finding}`;
    if (signatures.has(signature)) {
      skipped += 1;
      continue;
    }
    signatures.add(signature);
    items.push(draft);
    added += 1;
  }
  return {items, added, skipped};
}
