import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const editor = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
const preview = fs.readFileSync(new URL('../src/features/timeline-roughcut-preview.tsx', import.meta.url), 'utf8');
const bar = fs.readFileSync(new URL('../src/features/ai-creation-bar.tsx', import.meta.url), 'utf8');
const styles = fs.readFileSync(new URL('../src/styles.css', import.meta.url), 'utf8');

test('AI rough cut stays in the canonical Timeline with a dedicated task entry', () => {
  assert.match(editor, /previewAIRoughCutPlan\(autoRequest\)/);
  assert.match(editor, /media\.workbench\.timeline\.ai-roughcut\.plan/);
  assert.match(editor, /onPlan=\{previewCommandPlan\}/);
  assert.match(editor, /apply\.adapter === 'timeline\.replace'/);
  assert.match(editor, /replaceTimeline\(roughCut\.preview\.target_timeline/);
  assert.match(editor, /<TimelineRoughCutPreview/);
  assert.doesNotMatch(editor, /timeline-ai-engine|secondTimeline|new TimelineEngine/);
});

test('rough cut preview shows selection, pace, transitions and differences', () => {
  assert.match(preview, /AI 粗剪计划/);
  assert.match(preview, /cue \{item\.cue_index \+ 1\}/);
  assert.match(preview, /transition === 'fade'/);
  assert.match(preview, /diff\.summary\.added/);
  assert.match(preview, /应用粗剪/);
  assert.match(preview, /undo\/redo/);
  assert.match(styles, /timeline-roughcut-preview/);
  assert.match(styles, /@media \(max-width: 760px\)/);
});

test('the shared AI bar supports an explicit planner mode', () => {
  assert.match(bar, /leadingControl/);
  assert.match(bar, /placeholder = ''/);
  assert.match(bar, /placeholder \|\| copy\.placeholder/);
});