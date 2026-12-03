import assert from 'node:assert/strict';
import test from 'node:test';
import {
  creativeObjectKey,
  creativeObjectRefForScene,
  creativeObjectRefForShot,
  creativeObjectRefFromCanvasNode,
  isCreativeObjectRef,
  sameCreativeObject,
  TIMELINE_FOCUS_EVENT,
  timelineClipMatchesObject,
} from '../src/features/cross-view-selection.ts';

test('canvas nodes project to stable domain or artifact refs', () => {
  const scene = creativeObjectRefFromCanvasNode({ref_type: 'scene', ref_id: 'scene-1'}, 'creative-1');
  assert.deepEqual(scene, {type: 'scene', id: 'scene-1', creativeId: 'creative-1', artifactId: undefined});
  const artifact = creativeObjectRefFromCanvasNode({ref_type: 'artifact', ref_id: 'local-node', __v2: {artifact_ref: {artifact_id: 'artifact-1'}}});
  assert.deepEqual(artifact, {type: 'artifact', id: 'artifact-1', creativeId: undefined, artifactId: 'artifact-1'});
  assert.equal(creativeObjectKey(scene), 'scene:scene-1');
});

test('shot selection carries the selected take artifact lineage', () => {
  const shot = creativeObjectRefForShot({id: 'shot-1', selected_take_id: 'take-2', takes: [{id: 'take-1', artifact_id: 'artifact-1'}, {id: 'take-2', artifact_id: 'artifact-2'}]}, 'creative-1');
  assert.deepEqual(shot, {type: 'shot', id: 'shot-1', creativeId: 'creative-1', artifactId: 'artifact-2'});
  assert.deepEqual(creativeObjectRefForScene({id: 'scene-1'}, 'creative-1'), {type: 'scene', id: 'scene-1', creativeId: 'creative-1'});
});

test('object identity does not fall back to titles or indices', () => {
  assert.equal(sameCreativeObject({type: 'shot', id: 'shot-1'}, {type: 'shot', id: 'shot-1'}), true);
  assert.equal(sameCreativeObject({type: 'shot', id: 'shot-1'}, {type: 'shot', id: 'shot-2'}), false);
  assert.equal(sameCreativeObject({type: 'shot', id: 'shot-1', creativeId: 'a'}, {type: 'shot', id: 'shot-1', creativeId: 'b'}), false);
});

test('timeline focus event accepts only stable object refs', () => {
  assert.equal(TIMELINE_FOCUS_EVENT, 'himind:focus-timeline-object');
  assert.equal(isCreativeObjectRef({type: 'shot', id: 'shot-1'}), true);
  assert.equal(isCreativeObjectRef({type: 'shot', id: ''}), false);
  assert.equal(isCreativeObjectRef({id: 'shot-1'}), false);
});

test('timeline clips resolve to the same scene, shot, anchor and artifact IDs', () => {
  const clip = {source_scene_id: 'scene-1', source_shot_id: 'shot-1', source_anchor_id: 'anchor-1', source_artifact_id: 'artifact-1', media_id: 'take-shot-1-take-1'};
  assert.equal(timelineClipMatchesObject(clip, {type: 'scene', id: 'scene-1'}), true);
  assert.equal(timelineClipMatchesObject(clip, {type: 'shot', id: 'shot-1'}), true);
  assert.equal(timelineClipMatchesObject(clip, {type: 'asset_anchor', id: 'anchor-1'}), true);
  assert.equal(timelineClipMatchesObject(clip, {type: 'artifact', id: 'artifact-1'}), true);
  assert.equal(timelineClipMatchesObject(clip, {type: 'shot', id: 'shot-2'}), false);
  assert.equal(timelineClipMatchesObject({id: 'creative-shot-legacy'}, {type: 'shot', id: 'shot-legacy'}), true);
});
