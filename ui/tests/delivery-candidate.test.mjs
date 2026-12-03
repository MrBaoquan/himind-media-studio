import assert from 'node:assert/strict';
import test from 'node:test';
import {candidateLabel, candidateRevisionState, candidateFeedbackPrefix} from '../src/utils/delivery-candidate.ts';

test('same-title outputs remain distinguishable even at the same creation time', () => {
  const one = {title:'成片',path:'one.mp4',artifact_id:'artifact-12345678',created_at:'2026-11-12T00:00:00Z'};
  assert.notEqual(candidateLabel(one), candidateLabel({...one,path:'two.mp4',artifact_id:'artifact-87654321'}));
});
test('missing or old lineage cannot claim to be the current timeline version', () => {
  assert.match(candidateRevisionState({artifact_id:'a'}, 4), /未记录/);
  assert.match(candidateRevisionState({lineage:{timeline_revision:3}}, 4), /当前第 4 版.*重新审阅/);
  assert.equal(candidateRevisionState({lineage:{timeline_revision:4}}, 4), '时间线第 4 版');
});
test('timecode review notes are scoped by both artifact identity and content digest', () => {
  const one = {artifact_id:'video-a',sha256:'a'.repeat(64),lineage:{timeline_revision:3}};
  assert.notEqual(candidateFeedbackPrefix(one),candidateFeedbackPrefix({...one,sha256:'b'.repeat(64)}));
  assert.notEqual(candidateFeedbackPrefix(one),candidateFeedbackPrefix({...one,artifact_id:'video-b'}));
});
