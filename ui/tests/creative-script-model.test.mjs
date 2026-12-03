import assert from 'node:assert/strict';
import test from 'node:test';
import {assignScenesToBeats, duplicateNarrationGroups, durationDecisionRecord, durationDecisionSummary, mergeReviewIssueDrafts, missingShotDraft, missingShotPlan, nextShotID, sceneAssignmentCoverage, sceneBeatCoverage, scriptDurationDecision, scriptReviewIssueDraft, scriptReviewQueue, shotGenerationBatchPreflight, shotGenerationConfirmation, shotGenerationConfirmationState, shotGenerationGate, shotGenerationReadiness, shotGenerationScopeGate} from '../src/utils/creative-script-model.ts';

test('duplicate narration groups identify repeated pairs without changing script order', () => {
  const beats = [
    {id: 'b1', narration: '这枚硬币，昨天也在这里。'},
    {id: 'b2', narration: '这枚硬币，昨天也在这里。'},
    {id: 'b3', narration: '别替所有人决定。'},
    {id: 'b4', narration: '  别替所有人决定。 '},
    {id: 'b5', narration: '不同台词'},
    {id: 'b6', narration: ''},
  ];
  const before = JSON.stringify(beats);
  const groups = duplicateNarrationGroups(beats);
  assert.deepEqual(groups.map((group) => ({key: group.key, indexes: group.indexes, beatIds: group.beatIds})), [
    {key: '这枚硬币，昨天也在这里。', indexes: [0, 1], beatIds: ['b1', 'b2']},
    {key: '别替所有人决定。', indexes: [2, 3], beatIds: ['b3', 'b4']},
  ]);
  assert.equal(JSON.stringify(beats), before);
});

test('scene coverage reports beats with valid, missing and unknown scene IDs', () => {
  const scenes = [{id: 'scene-a'}, {id: 'scene-b'}];
  const beats = [
    {id: 'b1', scene_id: 'scene-a'},
    {id: 'b2', scene_id: ''},
    {id: 'b3', scene_id: 'scene-missing'},
    {id: 'b4', scene_id: 'scene-b'},
  ];
  const before = JSON.stringify({scenes, beats});
  const coverage = sceneAssignmentCoverage(beats, scenes);
  assert.deepEqual(coverage.rows.map((row) => [row.beatId, row.state, row.sceneIndex]), [
    ['b1', 'linked', 0], ['b2', 'missing', -1], ['b3', 'unknown', -1], ['b4', 'linked', 1],
  ]);
  assert.equal(coverage.linkedCount, 2);
  assert.equal(coverage.missingCount, 2);
  assert.deepEqual(coverage.unassignedBeatIds, ['b2', 'b3']);
  assert.deepEqual(coverage.sceneCounts, [{sceneId: 'scene-a', count: 1}, {sceneId: 'scene-b', count: 1}]);
  assert.equal(JSON.stringify({scenes, beats}), before);
});

test('shot generation confirmation snapshots selected readiness and becomes stale after revision changes', () => {
  const readiness = shotGenerationReadiness({
    scenes: [{id: 'scene-a', location: '麦地'}],
    providers: [{id: 'ai.image', name: 'AI 图片'}, {id: 'ai.video', name: 'AI 视频'}],
    videoCosts: {'480p': 1.16, '720p': 2.5},
    shots: [
      {id: 'shot01', beat_id: 'b1', scene_id: 'scene-a', provider: 'ai.image', visual: '麦浪', duration_seconds: 5},
      {id: 'shot02', beat_id: 'b2', scene_id: 'scene-a', provider: 'ai.video', visual: '站台', generation_reason: '人物转身', video_resolution: '720p', duration_seconds: 6},
    ],
  });
  const confirmation = shotGenerationConfirmation({creativeRevision: 4, readiness, createdAt: '2026-11-01T00:00:00Z'});
  assert.deepEqual(confirmation.shot_ids, ['shot01', 'shot02']);
  assert.equal(confirmation.image_count, 1);
  assert.equal(confirmation.video_count, 1);
  assert.equal(confirmation.estimated_video_cost_cny, 2.5);
  assert.equal(confirmation.budget_limit_cny, 2.5);
  assert.equal(shotGenerationConfirmationState(confirmation, 4), 'current');
  assert.equal(shotGenerationConfirmationState(confirmation, 5), 'stale');
  assert.equal(shotGenerationConfirmationState(null, 4), 'none');
});

test('shot generation gate requires a current confirmation, confirmed scope and budget', () => {
  const readiness = shotGenerationReadiness({
    scenes: [{id: 'scene-a', location: '麦地'}],
    providers: [{id: 'ai.image', name: 'AI 图片'}, {id: 'ai.video', name: 'AI 视频'}],
    videoCosts: {'480p': 1.16, '720p': 2.5},
    shots: [
      {id: 'shot01', beat_id: 'b1', scene_id: 'scene-a', provider: 'ai.image', visual: '麦浪', duration_seconds: 5},
      {id: 'shot02', beat_id: 'b2', scene_id: 'scene-a', provider: 'ai.video', visual: '站台', generation_reason: '人物转身', video_resolution: '720p', duration_seconds: 6},
      {id: 'shot03', beat_id: '', scene_id: '', provider: '', visual: '', duration_seconds: 4},
    ],
  });
  const confirmation = shotGenerationConfirmation({creativeRevision: 4, readiness, shotIds: ['shot01', 'shot02'], budgetLimitCny: 2.5});
  const gate = (shotId, creativeRevision = 4, committedVideoCostCny = 0, currentConfirmation = confirmation) => shotGenerationGate({confirmation: currentConfirmation, creativeRevision, readiness, shotId, committedVideoCostCny});
  assert.equal(gate('shot02').allowed, true);
  assert.equal(gate('shot02', 4, 2.5).code, 'budget_exceeded');
  assert.equal(gate('shot03').code, 'shot_not_confirmed');
  assert.equal(gate('shot02', 5).code, 'confirmation_stale');
  assert.equal(gate('shot02', 4, 0, null).code, 'confirmation_missing');
  assert.equal(gate('shot02', 4, 0, {...confirmation, blocked_shot_ids: ['shot03']}).code, 'confirmation_blocked');
  const blockedReadiness = {...readiness, items: readiness.items.map((item) => item.shotId === 'shot02' ? {...item, state: 'blocked'} : item)};
  assert.equal(shotGenerationGate({confirmation, creativeRevision: 4, readiness: blockedReadiness, shotId: 'shot02'}).code, 'shot_blocked');
});

test('shot readiness blocks incomplete drafts and estimates only AI video cost', () => {
  const scenes = [{id: 'scene-a', location: '麦地'}];
  const providers = [{id: 'ai.image', name: 'AI 图片', available: true}, {id: 'ai.video', name: 'AI 视频', available: true}];
  const shots = [
    {id: 'shot01', beat_id: 'b1', scene_id: 'scene-a', provider: 'ai.image', visual: '麦浪', duration_seconds: 5},
    {id: 'shot02', beat_id: 'b2', scene_id: 'scene-a', provider: 'ai.video', visual: '站台', generation_reason: '人物转身', video_resolution: '720p', duration_seconds: 6},
    {id: 'shot03', beat_id: '', scene_id: '', provider: '', visual: '', duration_seconds: 4},
  ];
  const snapshot = JSON.stringify({scenes, providers, shots});
  const result = shotGenerationReadiness({shots, scenes, providers, videoCosts: {'480p': 1.16, '720p': 2.5}});
  assert.equal(result.items[0].state, 'ready');
  assert.equal(result.items[1].state, 'warning');
  assert.match(result.items[1].warnings.join('|'), /720p/);
  assert.equal(result.items[2].state, 'blocked');
  assert.ok(result.items[2].issues.length >= 4);
  assert.equal(result.imageCount, 1);
  assert.equal(result.videoCount, 1);
  assert.equal(result.estimatedVideoCostCny, 2.5);
  assert.equal(result.readyCount, 1);
  assert.equal(result.warningCount, 1);
  assert.equal(result.blockedCount, 1);
  assert.equal(JSON.stringify({scenes, providers, shots}), snapshot);
});

test('missing shot plan previews only uncovered beat-owned scenes and supports scene filtering', () => {
  const scenes = [{id: 'scene-a', location: '麦地'}, {id: 'scene-b', location: '车站'}];
  const beats = [
    {id: 'b1', scene_id: 'scene-a', duration_seconds: 5, visual_intent: '麦浪'},
    {id: 'b2', scene_id: 'scene-a', duration_seconds: 6, visual_intent: '坟头'},{id: 'b3', scene_id: 'scene-b', duration_seconds: 4},
  ];
  const shots = [{id: 'shot01', scene_id: 'scene-a', beat_id: 'b1', duration_seconds: 5}];
  const snapshot = JSON.stringify({scenes, beats, shots});
  const plan = missingShotPlan({beats, scenes, shots});
  assert.deepEqual(plan.map((item) => ({beatId: item.beatId, sceneId: item.sceneId, shotId: item.shotId})), [
    {beatId: 'b2', sceneId: 'scene-a', shotId: 'shot02'},
    {beatId: 'b3', sceneId: 'scene-b', shotId: 'shot03'},
  ]);
  assert.equal(plan[0].durationSeconds, 6);
  assert.equal(plan[0].visual, '坟头');
  assert.equal(plan[0].sceneLabel, '麦地');
  assert.deepEqual(missingShotPlan({beats, scenes, shots, sceneId: 'scene-b'}).map((item) => item.beatId), ['b3']);
  assert.equal(JSON.stringify({scenes, beats, shots}), snapshot);
});

test('missing shot drafts preserve the target scene and beat without mutating existing shots', () => {
  const shots = [{id: 'shot01'}, {id: 'shot02'}];
  const beat = {id: 'b3', narration: '车站', visual_intent: '黎明站台', on_screen_text: '别回头', duration_seconds: 7.5};
  const snapshot = JSON.stringify({shots, beat});
  assert.equal(nextShotID(shots), 'shot03');
  const draft = missingShotDraft({shots, sceneId: 'scene-b', beat});
  assert.equal(draft.id, 'shot03');
  assert.equal(draft.scene_id, 'scene-b');
  assert.equal(draft.beat_id, 'b3');
  assert.equal(draft.duration_seconds, 7.5);
  assert.equal(draft.visual, '黎明站台');
  assert.equal(draft.text, '别回头');
  assert.equal(draft.status, 'planned');
  assert.equal(JSON.stringify({shots, beat}), snapshot);
});

test('scene coverage distinguishes script ownership, shot coverage, and shots on unassigned script beats', () => {
  const scenes = [{id: 'scene-a'}, {id: 'scene-b'}];
  const beats = [
    {id: 'b1', scene_id: 'scene-a', duration_seconds: 5},
    {id: 'b2', scene_id: 'scene-a', duration_seconds: 5},
    {id: 'b3', scene_id: 'scene-b', duration_seconds: 5},
    {id: 'b4', scene_id: '', duration_seconds: 5},
  ];
  const shots = [
    {id: 'shot01', scene_id: 'scene-a', beat_id: 'b1', duration_seconds: 5},
    {id: 'shot02', scene_id: 'scene-a', beat_id: 'b2', duration_seconds: 5},
    {id: 'shot03', scene_id: 'scene-b', beat_id: 'b3', duration_seconds: 5},
    {id: 'shot04', scene_id: 'scene-a', beat_id: 'b4', duration_seconds: 5},
  ];
  const snapshot = JSON.stringify({scenes, beats, shots});
  const coverage = sceneBeatCoverage(beats, scenes, shots);
  assert.equal(coverage.rows[0].beatIds.join(','), 'b1,b2');
  assert.equal(coverage.rows[0].shotIds.join(','), 'shot01,shot02,shot04');
  assert.deepEqual(coverage.rows[0].orphanShotIds, ['shot04']);
  assert.equal(coverage.rows[1].uncoveredBeatIds.length, 0);
  assert.equal(coverage.uncoveredCount, 0);
  assert.equal(coverage.orphanShotCount, 1);
  assert.equal(coverage.unassignedScriptShotCount, 1);
  assert.equal(JSON.stringify({scenes, beats, shots}), snapshot);
});

test('duration decision distinguishes target, script, storyboard and timeline facts', () => {
  const decision = scriptDurationDecision({targetSeconds: 90, scriptSeconds: 90, storyboardSeconds: 60, timelineSeconds: 60});
  assert.equal(decision.targetSeconds, 90);
  assert.equal(decision.scriptSeconds, 90);
  assert.equal(decision.storyboardSeconds, 60);
  assert.equal(decision.timelineSeconds, 60);
  assert.equal(decision.scriptGap, 30);
  assert.equal(decision.timelineGap, 0);
  assert.equal(decision.needsDecision, true);
  assert.equal(decision.label, '脚本比已制作内容多 30 秒');
  const aligned = scriptDurationDecision({targetSeconds: 60, scriptSeconds: 60, storyboardSeconds: 60, timelineSeconds: 60});
  assert.equal(aligned.needsDecision, false);
  assert.equal(aligned.label, '需求、脚本与已制作内容一致');
  const noTimeline = scriptDurationDecision({targetSeconds: 34, scriptSeconds: 34, storyboardSeconds: 34, timelineSeconds: 0});
  assert.equal(noTimeline.needsDecision, false);
  assert.equal(noTimeline.timelineGap, 0);
  assert.equal(noTimeline.label, '需求、脚本与已制作内容一致');
});

test('duration decisions persist the creator choice without changing durations', () => {
  const script = {
    logline: '归乡',
    beats: [{id: 'b1', narration: '麦地', duration_seconds: 45}, {id: 'b2', narration: '车站', duration_seconds: 45}],
  };
  const before = JSON.stringify(script);
  const result = durationDecisionRecord(script, {
    action: 'extend_storyboard',
    note: '先保留完整歌词叙事，后续补足分镜',
    decidedAt: '2026-10-31T15:00:00.000Z',
  });
  assert.equal(result.duration_decision.action, 'extend_storyboard');
  assert.equal(result.duration_decision.label, '保留完整脚本，后续补足镜头');
  assert.equal(result.duration_decision.note, '先保留完整歌词叙事，后续补足分镜');
  assert.deepEqual(result.beats, script.beats);
  assert.equal(JSON.stringify(script), before);
  assert.deepEqual(durationDecisionSummary(script), {state: 'undecided', action: '', label: '尚未记录处理方式', note: ''});
  assert.deepEqual(durationDecisionSummary(result), {state: 'decided', action: 'extend_storyboard', label: '保留完整脚本，后续补足镜头', note: '先保留完整歌词叙事，后续补足分镜'});
});

test('clearing a duration decision removes only the decision field', () => {
  const script = {logline: '归乡', beats: [{id: 'b1', duration_seconds: 5}], duration_decision: {action: 'shorten_script'}};
  const cleared = durationDecisionRecord(script, null);
  assert.deepEqual(cleared, {logline: '归乡', beats: [{id: 'b1', duration_seconds: 5}]});
  assert.equal(script.duration_decision.action, 'shorten_script');
});





test('bulk scene assignment changes only explicitly selected beats and preserves unrelated fields', () => {
  const beats = [
    {id: 'b1', scene_id: '', narration: '麦地', duration_seconds: 7.5},
    {id: 'b2', scene_id: 'scene-old', narration: '车站', duration_seconds: 7.5},
    {id: 'b3', scene_id: '', narration: '坟头', duration_seconds: 7.5},
  ];
  const before = JSON.stringify(beats);
  const result = assignScenesToBeats(beats, ['b1', 'b3'], 'scene-field');
  assert.deepEqual(result.changedIndexes, [0, 2]);
  assert.deepEqual(result.beats.map((beat) => beat.scene_id), ['scene-field', 'scene-old', 'scene-field']);
  assert.equal(result.beats[0].narration, '麦地');
  assert.equal(result.beats[2].duration_seconds, 7.5);
  assert.equal(JSON.stringify(beats), before);
});

test('script review queue separates unresolved, recorded, and decided work without mutation', () => {
  const duplicateGroups = duplicateNarrationGroups([
    {id: 'b1', narration: '麦地'},{id: 'b2', narration: '麦地'},{id: 'b3', narration: '车站'},
  ]);
  const feedback = [scriptReviewIssueDraft({kind: 'duplicate_narration', key: '麦地', beatIds: ['b1', 'b2'], id: 'diag-dup', createdAt: '2026-11-01T00:00:00Z'})];
  const input = {duplicateGroups, sceneAssignment: {unassignedBeatIds: ['b1', 'b2']}, durationNeedsDecision: true, durationLabel: '脚本比已制作内容多 30 秒', durationDecision: {state: 'decided', label: '保留完整脚本，后续补足镜头'}, feedback};
  const snapshot = JSON.stringify(input);
  const queue = scriptReviewQueue(input);
  assert.equal(queue.items.length, 3);
  assert.equal(queue.todoCount, 1);
  assert.equal(queue.recordedCount, 1);
  assert.equal(queue.decidedCount, 1);
  assert.equal(queue.items.find((item) => item.kind === 'duplicate_narration').state, 'recorded');
  assert.equal(queue.items.find((item) => item.kind === 'scene_assignment').state, 'todo');
  assert.equal(queue.items.find((item) => item.kind === 'duration').state, 'decided');
  assert.equal(JSON.stringify(input), snapshot);
});

test('script diagnostics become reviewable feedback and do not duplicate existing notes', () => {
  const duplicate = scriptReviewIssueDraft({kind: 'duplicate_narration', key: '麦地', beatIds: ['b1', 'b2'], id: 'diag-dup', createdAt: '2026-11-01T00:00:00Z'});
  const scene = scriptReviewIssueDraft({kind: 'scene_assignment', key: 'b3', beatIds: ['b3'], sceneLabel: '麦地', id: 'diag-scene', createdAt: '2026-11-01T00:00:00Z'});
  assert.equal(duplicate.target_type, 'script');
  assert.equal(duplicate.target_id, 'b1');
  assert.equal(duplicate.severity, 'risk');
  assert.equal(duplicate.status, 'open');
  assert.deepEqual(duplicate.beat_ids, ['b1', 'b2']);
  assert.equal(duplicate.source_kind, 'duplicate_narration');
  assert.equal(duplicate.created_at, '2026-11-01T00:00:00Z');
  assert.equal(duplicate.source_key, '麦地');
  assert.match(duplicate.finding, /刻意重复/);
  assert.match(scene.finding, /麦地/);
  const first = mergeReviewIssueDrafts([], [duplicate, scene]);
  assert.equal(first.added, 2);
  assert.equal(first.skipped, 0);
  const second = mergeReviewIssueDrafts(first.items, [duplicate, scene]);
  assert.equal(second.added, 0);
  assert.equal(second.skipped, 2);
  assert.equal(second.items.length, 2);
});

test('batch preflight accumulates only approved costs and blocks running duplicates', () => {
  const readiness = shotGenerationReadiness({
    scenes: [{id: 'scene-a', location: '麦地'}],
    providers: [{id: 'ai.video', name: 'AI 视频'}],
    videoCosts: {'480p': 1.16, '720p': 2.5},
    shots: [
      {id: 'shot01', beat_id: 'b1', scene_id: 'scene-a', provider: 'ai.video', visual: '麦浪', generation_reason: '风吹麦浪', video_resolution: '480p', duration_seconds: 5},
      {id: 'shot02', beat_id: 'b2', scene_id: 'scene-a', provider: 'ai.video', visual: '站台', generation_reason: '人物转身', video_resolution: '480p', duration_seconds: 5},
      {id: 'shot03', beat_id: 'b3', scene_id: 'scene-a', provider: 'ai.video', visual: '坟头', generation_reason: '远景推近', video_resolution: '480p', duration_seconds: 5},
    ],
  });
  const confirmation = shotGenerationConfirmation({creativeRevision: 7, readiness, budgetLimitCny: 2.4});
  const batch = shotGenerationBatchPreflight({confirmation, creativeRevision: 7, readiness, shotIds: ['shot01', 'shot01', 'shot02', 'shot03'], runningShotIds: ['shot03']});
  assert.deepEqual(batch.items.map((item) => [item.shotId, item.code]), [
    ['shot01', 'allowed'], ['shot02', 'allowed'], ['shot03', 'shot_running'],
  ]);
  assert.deepEqual(batch.allowedShotIds, ['shot01', 'shot02']);
  assert.equal(batch.estimatedAllowedCostCny, 2.32);
  assert.equal(batch.items[1].cumulativeCostCny, 2.32);
});
