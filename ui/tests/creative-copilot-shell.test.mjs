import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';

const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
const panel = fs.readFileSync(new URL('../src/features/creative-copilot/panel.tsx', import.meta.url), 'utf8');
const css = fs.readFileSync(new URL('../src/features/creative-copilot/panel.css', import.meta.url), 'utf8');
const timeline = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');

test('App hosts one creative-level copilot across project and creative workspaces', () => {
  assert.match(app, /<CreativeCopilot workspace=/);
  assert.match(app, /copilotOpen=\{copilotOpen\}/);
  assert.match(app, /onToggleCopilot=/);
  assert.match(app, /resolveCopilotLayout/);
  assert.match(app, /paddingRight: copilotLayout\.reserveWidth/);
  assert.equal((app.match(/<CreativeCopilot workspace=/g) || []).length, 2);
});

test('copilot context carries stage, creative, project, timeline and current selection', () => {
  assert.match(app, /schema: 'himind\.media-workbench\.copilot-context\.v1'/);
  assert.match(app, /stage,\n\s+selection: copilotSelection/);
  assert.match(app, /timelineSelection/);
  assert.match(app, /kind: 'artifact'/);
  assert.match(app, /kind: 'shot'/);
  assert.match(timeline, /onSelectionChange\?: \(selection: TimelineSelectionSnapshot \| null\)/);
  assert.match(timeline, /onSelectionChange\?\.\(selectedClip/);
});

test('the panel persists conversation identity and restores host turns', () => {
  assert.match(panel, /copilotSessionKey\(workspace, context\.creative\.id\)/);
  assert.match(panel, /normalizeConversationId\(localStorage\.getItem\(key\)\)/);
  assert.match(panel, /sdk\.create\(\{workspace, conversationId\}\)/);
  assert.match(panel, /client\.restore\(\{after\}\)/);
  assert.match(panel, /mergeTurns\(current, restored\)/);
});

test('context changes require an explicit choice and can pin the previous target', () => {
  assert.match(panel, /上下文已变化/);
  assert.match(panel, /使用新上下文/);
  assert.match(panel, /固定旧目标/);
  assert.match(panel, /clearPin/);
  assert.match(panel, /transition\?\.kind === 'changed'/);
});

test('copilot layout exposes docked, drawer and bottom modes without a permanent canvas squeeze', () => {
  assert.match(css, /\.creative-copilot\[data-mode='docked'\]/);
  assert.match(css, /\.creative-copilot\[data-mode='drawer'\]/);
  assert.match(css, /\.creative-copilot\[data-mode='bottom'\]/);
  assert.match(css, /width: 380px/);
  assert.match(css, /max-height: min\(60dvh, 620px\)/);
  assert.match(panel, /showLauncher/);
});
