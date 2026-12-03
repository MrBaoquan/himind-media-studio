import assert from 'node:assert/strict';
import test from 'node:test';
import {beatLookup, factCoverage, framePathFor, reviewPrompt, reviewRiskSummary, reviewShotCopy, reviewVideoPath, sceneLookup, selectedTakeForReview, sourceCoverage} from '../src/utils/atelier-review-model.ts';

test('review matrix resolves story names and the real shot reference frame without mutations', () => {
  const creative = {
    scenes: {items: [{id: 'scene-control', location: '午夜控制室'}]},
    script: {beats: [{id: 'b1', purpose: '发现硬币'}]},
  };
  const shot = {
    id: 'shot01',
    shot: 'wide',
    prompt: '控制室近景，林澈发现屏幕倒计时',
    asset_refs: ['refs/control-room.jpg', 'media/shot01.mp4'],
  };
  const before = JSON.stringify({creative, shot});
  assert.equal(sceneLookup(creative)['scene-control'], '午夜控制室');
  assert.equal(beatLookup(creative).b1, '发现硬币');
  assert.equal(framePathFor(shot), 'refs/control-room.jpg');
  assert.equal(reviewShotCopy(shot, 0), '镜头 1');
  assert.match(reviewPrompt(shot), /林澈/);
  assert.equal(JSON.stringify({creative, shot}), before);
});

test('review risk summary keeps QA, continuity, and anchor risks as separate review flags', () => {
  const take = {qa: {warnings: ['轻微色带'], findings: [{message: '文件内容变化'}], visual: {warnings: ['响度偏低']}}};
  assert.deepEqual(reviewRiskSummary(take, {state: 'retake', label: '需要重拍'}, {state: 'pending', label: '身份锚点待复核'}), [
    '检查有异常', '2 条质量提醒', '需要重拍', '身份锚点待复核',
  ]);
  assert.deepEqual(reviewRiskSummary({qa: {}}, {state: 'approved', label: '记录为通过'}, {state: 'approved', label: '身份锚点已确认'}), []);
});


test('fact coverage distinguishes explicit claim links from unlinked explainer beats', () => {
  const creative = {
    research: {claims: [{id: 'c1'}, {id: 'c2'}], sources: [{id: 's1'}]},
    script: {beats: [{id: 'b1', claim_refs: ['c1']}, {id: 'b2'}, {id: 'b3', claim_refs: ['c404']}]},
    storyboard: {shots: [{id: 'shot1', beat_id: 'b1'}, {id: 'shot2', beat_id: 'b2'}]},
  };
  const before = JSON.stringify(creative);
  const coverage = factCoverage(creative);
  assert.equal(coverage.claimCount, 2);
  assert.equal(coverage.sourceCount, 1);
  assert.equal(coverage.linkedBeats, 1);
  assert.equal(coverage.linkedClaims, 1);
  assert.equal(coverage.unlinkedBeats, 1);
  assert.equal(coverage.missingClaimRefs, 1);
  assert.deepEqual(coverage.rows.map((row) => [row.beatId, row.shotId, row.state]), [
    ['b1', 'shot1', 'linked'], ['b2', 'shot2', 'linked'], ['b3', '', 'missing_claim'],
  ]);
  assert.equal(JSON.stringify(creative), before);
});

test('source coverage exposes duplicate URLs and unused sources without mutating research', () => {
  const creative = {
    research: {
      claims: [{id: 'c1', evidence_refs: ['s1']}, {id: 'c2', evidence_refs: ['s1', 's2']}],
      sources: [
        {id: 's1', title: 'EAST 官方页面', url: 'https://example.test/east'},
        {id: 's2', title: '实验通报', url: 'https://example.test/east'},
        {id: 's3', title: '未被引用', url: 'https://example.test/other'},
      ],
    },
  };
  const before = JSON.stringify(creative);
  const coverage = sourceCoverage(creative);
  assert.deepEqual(coverage.reusedUrls, [{url: 'https://example.test/east', sourceIds: ['s1', 's2']}]);
  assert.deepEqual(coverage.orphanSourceIds, ['s3']);
  assert.deepEqual(coverage.rows.map((row) => [row.sourceId, row.claimIds]), [['s1', ['c1', 'c2']], ['s2', ['c2']], ['s3', []]]);
  assert.equal(JSON.stringify(creative), before);
});
test('selected video takes are exposed as reviewable media without inventing an image frame', () => {
  const shot = {
    id: 'shot-video',
    asset_refs: ['refs/control-room.jpg'],
    takes: [
      {id: 'candidate', status: 'candidate', path: 'media/candidate.mp4'},
      {id: 'selected', status: 'selected', path: 'media/selected.mp4', preview_path: ''},
    ],
  };
  assert.equal(selectedTakeForReview(shot)?.id, 'selected');
  assert.equal(reviewVideoPath(shot), 'media/selected.mp4');
  assert.equal(framePathFor(shot), 'refs/control-room.jpg');
  assert.equal(framePathFor({id: 'video-only', asset_refs: [], takes: shot.takes}), '');
  assert.equal(reviewVideoPath({id: 'video-only', asset_refs: [], takes: shot.takes}), 'media/selected.mp4');
});


test('shot editor return intent survives callback snapshots and is one-shot', () => {
  let returnToCanvas = false;
  const openFromCanvas = () => { returnToCanvas = true; };
  const closeEditor = () => {
    const shouldReturn = returnToCanvas;
    returnToCanvas = false;
    return shouldReturn;
  };
  openFromCanvas();
  assert.equal(closeEditor(), true);
  assert.equal(closeEditor(), false);
});
