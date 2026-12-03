import test from 'node:test';
import assert from 'node:assert/strict';
import {latestUndoableProposal} from '../src/utils/atelier-proposal-undo.ts';

test('only the latest applied proposal at the current revision is undoable', () => {
  const proposals = [
    {proposal_id: 'old', status: 'applied', applied_revision: 8, undo_record: {kind: 'canvas_layout'}},
    {proposal_id: 'latest', status: 'applied', applied_revision: 9, undo_record: {kind: 'canvas_layout'}},
    {proposal_id: 'pending', status: 'pending', applied_revision: 9},
  ];
  assert.equal(latestUndoableProposal(proposals, 9)?.proposal_id, 'latest');
  assert.equal(latestUndoableProposal(proposals, 10), null);
});

test('Canvas V2 proposals remain undoable until the creative changes', () => {
  const proposal = {proposal_id: 'v2', status: 'applied', applied_revision: 70, undo_record: {kind: 'canvas_v2_layout'}};
  assert.equal(latestUndoableProposal([proposal], 70)?.proposal_id, 'v2');
  assert.equal(latestUndoableProposal([proposal], 71), null);
});
test('resource no-ops and incomplete undo records are not offered', () => {
  assert.equal(latestUndoableProposal([{status: 'applied', applied_revision: 3, undo_record: {kind: 'shot_resource_link', changed: false}}], 3), null);
  assert.equal(latestUndoableProposal([{status: 'applied', applied_revision: 3, undo_record: {kind: 'canvas_layout'}}], '3')?.status, 'applied');
  assert.equal(latestUndoableProposal([{status: 'applied', applied_revision: 3, undo_record: {}}], 3), null);
});
