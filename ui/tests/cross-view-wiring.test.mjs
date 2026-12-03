import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
const canvas = fs.readFileSync(new URL('../src/features/atelier-canvas.tsx', import.meta.url), 'utf8');
const storyboard = fs.readFileSync(new URL('../src/features/atelier-storyboard-timeline.tsx', import.meta.url), 'utf8');
const timeline = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
const timelineTypes = fs.readFileSync(new URL('../src/features/timeline/types.ts', import.meta.url), 'utf8');

test('creative workspace owns one cross-view selection context and passes it to canvas', () => {
  assert.match(creative, /const \[crossViewSelection, setCrossViewSelection\]/);
  assert.match(creative, /focusObject=\{crossViewSelection\}/);
  assert.match(creative, /onSelectObject=\{setCrossViewSelection\}/);
  assert.match(creative, /onOpenTimeline\(projectID, crossViewSelection\)/);
});

test('canvas and storyboard synchronize selection by stable object IDs', () => {
  assert.match(canvas, /creativeObjectRefFromCanvasNode\(selectedNode, creativeID\)/);
  assert.match(canvas, /sameCreativeObject\(creativeObjectRefFromCanvasNode\(node, creativeID\), focusObject\)/);
  assert.match(storyboard, /data-shot-id=\{asText\(shot.id\)\}/);
  assert.match(storyboard, /sameCreativeObject\(selectedObject, \{type: 'shot'/);
});

test('timeline stores lineage IDs and focuses matching clips without copying business fields', () => {
  for (const field of ['source_creative_id', 'source_scene_id', 'source_shot_id', 'source_take_id', 'source_asset_id', 'source_anchor_id', 'source_artifact_id']) {
    assert.ok(timelineTypes.includes(field), `missing ${field}`);
  }
  assert.match(timeline, /timelineClipMatchesObject/);
  assert.match(timeline, /onFocusConsumed\?\.\(\)/);
});
