import assert from 'node:assert/strict';
import test from 'node:test';
import {approvedVideoCover, candidateLabel, candidateRevisionState, candidateFeedbackPrefix, matchesTimelineVersion, pairedPreviewCover, selectPreviewCandidate} from '../src/utils/delivery-candidate.ts';

test('same-title outputs remain distinguishable even at the same creation time', () => {
  const one = {title:'成片',path:'one.mp4',artifact_id:'artifact-12345678',created_at:'2026-11-12T00:00:00Z'};
  assert.notEqual(candidateLabel(one), candidateLabel({...one,path:'two.mp4',artifact_id:'artifact-87654321'}));
});
test('missing or old lineage cannot claim to be the current timeline version', () => {
  const timelineHash = 'b'.repeat(64);
  const matching = {lineage:{timeline_revision:4, timeline_sha256:timelineHash}};
  assert.match(candidateRevisionState({artifact_id:'a'}, 4), /未记录/);
  assert.match(candidateRevisionState({lineage:{timeline_revision:3}}, 4), /当前第 4 版/);
  assert.match(candidateRevisionState(matching, 4, 'c'.repeat(64)), /当前内容未匹配/);
  assert.equal(candidateRevisionState(matching, 4, timelineHash), '当前时间线第 4 版');
  assert.equal(matchesTimelineVersion(matching, 4), false);
  assert.equal(matchesTimelineVersion(matching, 5, timelineHash), false);
});
test('timecode review notes are scoped by both artifact identity and content digest', () => {
  const one = {artifact_id:'video-a',sha256:'a'.repeat(64),lineage:{timeline_revision:3}};
  assert.notEqual(candidateFeedbackPrefix(one),candidateFeedbackPrefix({...one,sha256:'b'.repeat(64)}));
  assert.notEqual(candidateFeedbackPrefix(one),candidateFeedbackPrefix({...one,artifact_id:'video-b'}));
});

test('library opens the current export by default and keeps an explicit history selection', () => {
  const current = {artifact_id: 'edition-21', lineage: {timeline_revision: 21, timeline_sha256: 'a'.repeat(64)}};
  const historical = {artifact_id: 'edition-20', lineage: {timeline_revision: 20, timeline_sha256: 'b'.repeat(64)}};
  const newerUnrelated = {artifact_id: 'alternate-21', lineage: {timeline_revision: 21, timeline_sha256: 'c'.repeat(64)}};
  const ordered = [newerUnrelated, current, historical];
  assert.equal(selectPreviewCandidate(ordered, '', 21, current.lineage.timeline_sha256), current);
  assert.equal(selectPreviewCandidate(ordered, historical.artifact_id, 21, current.lineage.timeline_sha256), historical);
  assert.equal(selectPreviewCandidate([historical], '', 21, current.lineage.timeline_sha256), historical);
  assert.equal(selectPreviewCandidate([], '', 21, current.lineage.timeline_sha256), undefined);
});

test('library only shows the cover confirmed for the selected export and exact timeline', () => {
  const timeline = 'b'.repeat(64);
  const video = {artifact_id: 'edition-20', lineage: {timeline_revision: 20, timeline_sha256: timeline}};
  const approved = {ready: true, role: 'cover', kind: 'image/png', cover: {
    video_artifact_id: 'edition-20', timeline_revision: 20, timeline_sha256: timeline, state: 'approved',
  }};
  assert.equal(pairedPreviewCover([approved], video), approved);
  assert.equal(pairedPreviewCover([approved], {...video, artifact_id: 'edition-21'}), undefined);
  assert.equal(pairedPreviewCover([approved], {...video, lineage: {...video.lineage, timeline_sha256: 'c'.repeat(64)}}), undefined);
  assert.equal(pairedPreviewCover([{...approved, cover: {...approved.cover, state: 'draft'}}], video), undefined);
});

test('review and delivery require a ready approved still of the exact video and timeline', () => {
  const lineage = {timeline_revision: 2, timeline_sha256: 'a'.repeat(64)};
  const video = {artifact_id: 'b', lineage};
  const cover = {ready: true, role: 'cover', kind: 'image/jpeg', cover: {...lineage, video_artifact_id: 'b', state: 'approved'}};
  const invalid = [{...cover, ready: false}, {...cover, kind: 'video/mp4'},
    ...[{video_artifact_id: 'a'}, {timeline_revision: 1}, {timeline_sha256: 'b'.repeat(64)}, {state: 'draft'}, {state: undefined}]
      .map(fields => ({...cover, cover: {...cover.cover, ...fields}}))];
  assert.equal(approvedVideoCover(invalid, video), undefined);
  assert.equal(approvedVideoCover([...invalid, cover], video), cover);
  assert.equal(approvedVideoCover([cover], undefined), undefined);
});
