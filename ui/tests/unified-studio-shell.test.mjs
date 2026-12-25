import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const canvas = fs.readFileSync(new URL('../src/features/atelier-canvas.tsx', import.meta.url), 'utf8');
const timeline = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
const styles = fs.readFileSync(new URL('../src/styles.css', import.meta.url), 'utf8');

test('canvas exposes one unified editing surface instead of standard/professional modes', () => {
  assert.doesNotMatch(canvas, /atelier-experience-switch/);
  assert.doesNotMatch(canvas, /chooseExperienceMode/);
  assert.match(canvas, /data-experience="unified"/);
  assert.match(canvas, /连接内容/);
  assert.match(canvas, /扩展节点/);
});

test('timeline uses contextual tools with a toolbar AI dialog and delivery stage', () => {
  assert.doesNotMatch(timeline, /timeline-mode-switch/);
  assert.doesNotMatch(timeline, /timeline-mode-easy/);
  assert.doesNotMatch(timeline, /timeline-quick-tools/);
  assert.doesNotMatch(timeline, /快捷成片工具/);
  assert.match(timeline, /aiDialogOpen && <TimelineToolDialog title="AI 修改"/);
  assert.doesNotMatch(timeline, /timeline-ai-dock/);
  assert.match(timeline, /timeline-auto-edit-open/);
  assert.match(timeline, /返回剪辑/);
  assert.match(timeline, /进入导出与交付/);
  assert.match(app, /stage === 'deliver'/);
  assert.match(app, /durationConflict \|\| stage !== 'review'/);
});

test('timeline low-frequency tools use an unclipped portal menu with keyboard navigation', () => {
  assert.match(timeline, /createPortal/);
  assert.match(timeline, /timeline-more-menu-popover/);
  assert.match(timeline, /aria-haspopup="menu"/);
  assert.match(timeline, /ArrowDown/);
  assert.match(timeline, /ArrowUp/);
  assert.match(timeline, /event\.stopPropagation\(\)/);
});
test('missing source media is explicit instead of an endless loading state', () => {
  assert.match(timeline, /这个片段没有可用的媒体文件，请重新链接素材后重试。/);
  assert.match(timeline, /const mediaError = registeredSource\.error/);
  assert.match(timeline, /showSource && !selectedSource && !selectedArtifact/);
});
test('editing keeps the timeline reachable when error cards increase height', () => {
  assert.match(styles, /\.timeline-editor \{[^}]*overflow-y: auto;/);
  assert.match(styles, /\.timeline-editor-header \{[^}]*position: sticky; top: 0;/);
});
test('shell separates project tools from creation stages and keeps the dark editing island', () => {
  assert.match(app, /className="workbench-topbar"/);
  assert.match(app, /gridTemplateRows: libraryOpen \? '48px minmax\(0, 1fr\) 28px' : '96px minmax\(0, 1fr\) 28px'/);
  assert.match(app, /<ProjectLibrary active=\{libraryOpen\}[\s\S]*!libraryOpen \?[\s\S]*workbench-main-grid/);
  assert.match(app, /workbench-topbar[\s\S]*workbench-stagebar[\s\S]*workbench-main-grid/);
  assert.match(styles, /R34 \/ A17/);
  assert.match(styles, /\.timeline-editor {[\s\S]*--ink-950: var\(--editor-bg\)/);
  assert.match(styles, /border-radius: var\(--radius-panel\) var\(--radius-panel\) 0 0/);
  assert.match(styles, /\.timeline-editor \.ai-creation-bar \.btn-primary[\s\S]*background: var\(--editor-surface-raised\)/);
  assert.match(timeline, /data-empty=\{!hasTimelineContent\}/);
  assert.match(timeline, /data-testid="timeline-export-open"/);
});

test('A17 narrow shell keeps the transport and status facts inside 320px', () => {
  assert.match(app, /className="workbench-shell/);
  assert.match(styles, /\.workbench-shell:not\(\[data-stage="library"\]\) \{ grid-template-rows: 92px 1fr 28px !important/);
  assert.match(styles, /\.program-monitor-controls \.nle-transport-duration \{ display: none/);
  assert.match(styles, /\.studio-status-bar > :nth-child\(2\)/);
});

test('A17 timeline keeps an explicit ruler gutter and timecode alignment contract', () => {
  assert.match(timeline, /timeline-commit-status/);
  assert.match(timeline, /timeline-save-state/);
  assert.match(styles, /\.timeline-canvas-tick[^}]*font-variant-numeric: tabular-nums/);
  assert.match(styles, /\.timeline-canvas-playhead {[^}]*background: var\(--editor-playhead\)/);
});
