import assert from 'node:assert/strict';
import test from 'node:test';
import {markTimelineSaved, previewTimelineCommands, replaceTimelinePreview, timelineSaveInput, timelineSnapshotsEqual} from '../src/utils/timeline-commit-state.ts';

test('preview commands accumulate as dirty but do not imply persistence', () => {
  let state = {dirty: false, pending: []};
  state = previewTimelineCommands(state, [{op: 'trim'}]);
  state = previewTimelineCommands(state, [{op: 'move'}]);
  assert.equal(state.dirty, true);
  assert.deepEqual(state.pending.map((item) => item.op), ['trim', 'move']);
  assert.deepEqual(timelineSaveInput({timeline: {revision: 7}}, state), {timeline: {revision: 7}, commands: [{op: 'trim'}, {op: 'move'}]});
});

test('undo back to the saved snapshot becomes clean and clears pending commands', () => {
  const saved = {revision: 7, tracks: [{id: 'V1', clips: [{id: 'c1', start_frame: 0}]}]};
  const edited = {revision: 8, tracks: [{id: 'V1', clips: [{id: 'c1', start_frame: 12}]}]};
  assert.deepEqual(replaceTimelinePreview({dirty: true, pending: [{op: 'move'}]}, edited, saved), {dirty: true, pending: []});
  assert.deepEqual(replaceTimelinePreview({dirty: true, pending: [{op: 'move'}]}, saved, saved), {dirty: false, pending: []});
});

test('snapshot comparison is structural and ignores object key order', () => {
  assert.equal(timelineSnapshotsEqual({revision: 7, tracks: [{id: 'V1', clips: []}]}, {tracks: [{clips: [], id: 'V1'}], revision: 7}), true);
  assert.equal(timelineSnapshotsEqual({revision: 8, tracks: []}, {revision: 7, tracks: []}), false);
});

test('only a successful save clears dirty and pending commands', () => {
  assert.deepEqual(markTimelineSaved(), {dirty: false, pending: []});
});
