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

test('new turns stay visible without hijacking an intentional scroll upward', () => {
  assert.match(panel, /const logRef = useRef<HTMLDivElement>/);
  assert.match(panel, /const stickToLogBottom = useRef\(true\)/);
  assert.match(panel, /element\.scrollHeight - element\.scrollTop - element\.clientHeight < 96/);
  assert.match(panel, /log\.scrollTop = log\.scrollHeight/);
  assert.match(panel, /stickToLogBottom\.current = true/);
  assert.match(panel, /scrollIntoView/);
  assert.match(panel, /prefers-reduced-motion/);
});

test('drawer and bottom modes trap keyboard focus while docked mode stays non-modal', () => {
  assert.match(panel, /layout\.mode === 'docked'/);
  assert.match(panel, /const trapFocus = \(event: KeyboardEvent\)/);
  assert.match(panel, /event\.shiftKey && document\.activeElement === first/);
  assert.match(panel, /!event\.shiftKey && document\.activeElement === last/);
  assert.match(panel, /aria-busy=\{watching \|\| restoring \|\| sending\}/);
  assert.match(panel, /if \(root\) root.inert = true/);
  assert.match(panel, /root\.inert = Boolean\(wasInert\)/);
});
