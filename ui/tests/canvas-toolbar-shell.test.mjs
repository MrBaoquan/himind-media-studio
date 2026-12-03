import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const canvas = fs.readFileSync(new URL('../src/features/atelier-canvas.tsx', import.meta.url), 'utf8');
const styles = fs.readFileSync(new URL('../src/styles.css', import.meta.url), 'utf8');

test('canvas command strip keeps advanced actions secondary or in the create surface', () => {
  const matches = canvas.match(/atelier-toolbar-secondary/g) || [];
  assert.ok(matches.length >= 4, `expected advanced toolbar controls to stay grouped, got ${matches.length}`);
  assert.match(canvas, /atelier-exit-label/);
  assert.match(canvas, /CanvasCreatePalette/);
  assert.match(canvas, /atelier-create-button/);
});

test('canvas create palette supports click, drag, search, and focus return', () => {
  const palette = fs.readFileSync(new URL('../src/features/canvas-create-palette.tsx', import.meta.url), 'utf8');
  assert.match(palette, /role="dialog"/);
  assert.match(palette, /搜索画布节点类型/);
  assert.match(palette, /draggable=\{false\}/);
  assert.match(palette, /onDragStart=\{\(event\) =>/);
  assert.match(palette, /onPointerDrop\(item\.id, event\.clientX, event\.clientY\)/);
  assert.match(palette, /returnFocusRef\.current\?\.focus\(\)/);
  assert.match(canvas, /CANVAS_CREATE_MIME/);
  assert.match(canvas, /createCanvasPaletteItemAt\(createID, point\)/);
  assert.match(canvas, /createCanvasPaletteItemAtClient/);
});

test('atelier stage flexes to the remaining panel height instead of a fixed viewport clamp', () => {
  assert.match(canvas, /height: expanded \? undefined : 'auto'/);
  assert.match(canvas, /minHeight: expanded \? 0 : 320/);
  assert.match(canvas, /flex: '1 1 0'/);
  assert.doesNotMatch(canvas, /calc\(100dvh - 500px\)/);
});

test('narrow command strip uses three ordered rows and hides advanced toolbar controls', () => {
  assert.match(styles, /max-width: 760px/);
  assert.match(styles, /\.atelier-toolbar-main \{ flex: 1 1 100%; order: 1;/);
  assert.match(styles, /\.atelier-view-switch \{ flex: 1 1 100%; order: 2;/);
  assert.match(styles, /\.atelier-toolbar-tail \{ flex: 1 1 100%; order: 3;/);
  assert.match(styles, /\.atelier-toolbar-secondary \{ display: none !important; \}/);
});

test('narrow mode and scope controls keep at least 28px height', () => {
  assert.match(styles, /\.atelier-experience-switch button \{ min-width: 28px; height: 28px;/);
  assert.match(styles, /\.atelier-scope-switch button \{ min-width: 38px; min-height: 28px;/);
});


test('dragging a port to empty canvas offers compatible downstream node creation', () => {
  const palette = fs.readFileSync(new URL('../src/features/canvas-create-palette.tsx', import.meta.url), 'utf8');
  assert.match(palette, /CanvasPortCreateMenu/);
  assert.match(palette, /创建兼容下游节点/);
  assert.match(palette, /创建后自动连线/);
  assert.match(canvas, /setPortCreateMenu\(\{/);
  assert.match(canvas, /addLocalCanvasNodeAt\(type, portCreateMenu\.worldX, portCreateMenu\.worldY, portCreateMenu\.sourceID\)/);
});

test('minimap uses one roving focus item instead of one tab stop per object', () => {
  assert.match(canvas, /tabIndex=\{index === minimapItemIndex \? 0 : -1\}/);
  assert.match(canvas, /data-minimap-index=\{index\}/);
  assert.match(canvas, /handleMinimapItemKey\(event, index, node\)/);
  assert.match(canvas, /focusMinimapItem\(/);
});

test('canvas stage keyboard moves or resizes the selected node set', () => {
  assert.match(canvas, /nudgeSelectedNodes\(/);
  assert.match(canvas, /resizeSelectedNodes\(/);
  assert.match(canvas, /event\.target !== event\.currentTarget/);
  assert.match(canvas, /Alt\+ArrowUp Alt\+ArrowDown Alt\+ArrowLeft Alt\+ArrowRight/);
});

test('detail canvas objects use one roving focus and expose object keyboard operations', () => {
  assert.match(canvas, /role="button" tabIndex=\{id === rovingNodeID \? 0 : -1\} aria-pressed=\{selected\}/);
  assert.match(canvas, /onFocus=\{\(\) => setKeyboardNodeID\(id\)\}/);
  assert.match(canvas, /handleCanvasNodeKeyDown\(event, node\)/);
  assert.match(canvas, /event\.shiftKey && event\.key === 'F10'/);
  assert.match(canvas, /resizeSelectedNodes\(dx, dy, activeIDs\)/);
  assert.match(canvas, /nudgeSelectedNodes\(dx, dy, activeIDs\)/);
});

test('keyboard connection can start from a port and submit a target with Enter', () => {
  assert.match(canvas, /startKeyboardConnection\(node\)/);
  assert.match(canvas, /if \(connectMode\) \{\s*handleConnect\(id\);/);
  assert.match(canvas, /if \(connectMode\) handleConnect\(id\);/);
  assert.match(canvas, /autoFocus=\{index === 0\}/);
});

test('narrow canvas surfaces become bottom sheets and ports keep a 24px hit target', () => {
  assert.match(styles, /\.atelier-tools-panel \{[\s\S]*?position: fixed !important;[\s\S]*?max-height: 60dvh;/);
  assert.match(styles, /\.canvas-context-menu \{[\s\S]*?bottom: 0 !important;[\s\S]*?border-radius: 16px 16px 0 0;/);
  assert.match(styles, /\.atelier-sidecar \{[\s\S]*?position: fixed !important;[\s\S]*?max-height: 60dvh;/);
  assert.match(styles, /width: var\(--atelier-hit-target, 24px\);/);
  assert.match(styles, /height: var\(--atelier-hit-target, 24px\);/);
});

test('unsaved confirmation defaults to the safe action and save state has one clean source', () => {
  const confirm = fs.readFileSync(new URL('../src/components/confirm-dialog.tsx', import.meta.url), 'utf8');
  assert.match(confirm, /tone === 'danger' \|\| tone === 'warning' \? cancelRef\.current : confirmRef\.current/);
  assert.match(canvas, /onSave && dirty \? <button type="button" className="btn atelier-save"/);
  assert.doesNotMatch(canvas, /所有修改已保存/);
  assert.match(canvas, /布局有未保存修改/);
});

test('reduced motion explicitly disables canvas surface animation', () => {
  assert.match(styles, /@media \(prefers-reduced-motion: reduce\) \{[\s\S]*?\.atelier-sidecar,[\s\S]*?\.atelier-minimap,[\s\S]*?\.atelier-node,[\s\S]*?transition: none !important;/);
});

test('minimap pointer targets and auxiliary copy pass the maturity floor', () => {
  assert.match(canvas, /Math\.max\(width, 24\)/);
  assert.match(canvas, /Math\.max\(height, 24\)/);
  assert.match(styles, /\.atelier-frame-hint \{ color: rgba\(214, 218, 208, \.72\); \}/);
  assert.match(styles, /\.atelier-overview-group-label small \{ color: rgba\(214, 218, 208, \.74\); \}/);
  assert.match(styles, /\.atelier-story-step-production\[data-tone="quiet"\] \{ color: rgba\(214, 218, 208, \.78\); \}/);
});

test('undo can return to the saved canvas and connection dialogs restore node focus', () => {
  const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
  assert.match(creative, /atelierCanvasBaselineRef\.current = clone\(result\.view\)/);
  assert.match(creative, /setDirty\(dirtyOverride \?\? !jsonEqual\(next, atelierCanvasBaselineRef\.current \?\? asRecord\(detail\?\.atelier_canvas\)\)\)/);
  assert.match(canvas, /baselineUndoRef\.current = historyRef\.current\.past\.length === 0/);
  assert.match(canvas, /onChange\(clone\(previous\), !baselineUndoRef\.current\)/);
  assert.match(canvas, /function dismissPendingConnection\(restoreFocus = true\)/);
  assert.match(canvas, /focusCanvasNode\(targetID\)/);
  assert.match(canvas, /if \(attempts < 5\) window\.setTimeout\(attemptFocus, 32\)/);
  assert.match(canvas, /const modifier = event\.ctrlKey \|\| event\.metaKey;[\s\S]*?if \(effectiveScope === 'story'\)/);
});

test('narrow inspector owns the bottom sheet without an overlapping minimap', () => {
  assert.match(styles, /\.atelier-v2\[data-inspector="true"\] \.atelier-minimap \{ display: none; \}/);
  assert.match(canvas, /className="atelier-sidecar" role="region" aria-label="节点详情与关系"/);
  assert.match(canvas, /onPointerDown=\{\(event\) => event\.stopPropagation\(\)\}/);
  assert.match(canvas, /onWheel=\{\(event\) => event\.stopPropagation\(\)\}/);
  assert.match(canvas, /atelier-sidecar-head/);
  assert.match(canvas, /aria-keyshortcuts="Escape"/);
  assert.match(canvas, /function onInspectorEscape\(event: KeyboardEvent\)/);
  assert.match(canvas, /event\.stopImmediatePropagation\(\)/);
  assert.match(canvas, /transientOverlayOpen = Boolean\(contextMenu \|\| createPaletteOpen \|\| portCreateMenu \|\| agentPlanOpen \|\| connectionDrag \|\| pendingConnection \|\| connectMode\)/);
  assert.match(canvas, /window\.addEventListener\('keydown', onInspectorEscape, true\)/);
  assert.match(styles, /max-height: min\(52dvh, 460px\)/);
});

test('tiny canvases keep snap in the tools menu instead of clipping the toolbar', () => {
  assert.match(styles, /\.studio-body\[data-atelier-focus="true"\] \.atelier-v2 \.atelier-snap-toggle[\s\S]*?display: none;/);
  assert.match(canvas, /data-active=\{snapEnabled\} aria-pressed=\{snapEnabled\} onClick=\{\(\) => chooseSnapEnabled\(!snapEnabled\)\}/);
});

test('canvas snap preference is discoverable, persistent, and toggleable from the toolbar', () => {
  assert.match(canvas, /CANVAS_SNAP_STORAGE_KEY/);
  assert.match(canvas, /function readCanvasSnapEnabled/);
  assert.match(canvas, /function writeCanvasSnapEnabled/);
  assert.match(canvas, /function chooseSnapEnabled/);
  assert.match(canvas, /className="btn h-7 atelier-snap-toggle"/);
  assert.match(canvas, /aria-pressed=\{snapEnabled\}/);
  assert.match(canvas, /chooseSnapEnabled\(!snapEnabled\)/);
});

test('node dragging starts from persisted world coordinates rather than overview projection', () => {
  assert.match(canvas, /const currentRect = nodeRect\(current\);/);
  assert.match(canvas, /return \[\{id: nodeID, x: currentRect\.x, y: currentRect\.y\}\]/);
  assert.match(canvas, /if \(overviewMode \|\| mapMode\)/);
  assert.match(canvas, /focusGlobalNodes\(\[node\]\)/);
  assert.doesNotMatch(canvas, /const projected = storyOverview\.rects\.get\(nodeID\);/);
});

test('minimap supports click navigation and relative live pointer-drag panning', () => {
  assert.match(canvas, /function startMiniMapPan\(event: ReactPointerEvent<SVGSVGElement>\)/);
  assert.match(canvas, /function moveMiniMapPan\(event: ReactPointerEvent<SVGSVGElement>\)/);
  assert.match(canvas, /onPointerMove=\{moveMiniMapPan\}/);
  assert.match(canvas, /setPointerCapture\(event\.pointerId\)/);
  assert.match(canvas, /startX: event\.clientX/);
  assert.match(canvas, /startCameraX: offsetX/);
  assert.match(canvas, /const dx = event\.clientX - drag\.startX;/);
  assert.match(canvas, /minimapDragCanvasViewport\(\{x: drag\.startCameraX, y: drag\.startCameraY, zoom\}, dx, dy\)/);
  assert.match(canvas, /startedOnNode: Boolean\(target\?\.closest\?\.\('\[data-minimap-node="true"\]'\)\)/);
  assert.match(canvas, /else if \(!drag\.startedOnNode\) \{[\s\S]*?navigateMiniMapAt\(event\.clientX, event\.clientY\)/);
  assert.match(canvas, /suppressMinimapClickUntilRef\.current = performance\.now\(\) \+ 250/);
  assert.match(styles, /\.atelier-minimap-svg \{ touch-action: none; user-select: none; \}/);
});

test('focus canvas stage fills the remaining workspace height', () => {
  assert.match(canvas, /flex: '1 1 0'/);
  assert.match(styles, /\.studio-body\[data-atelier-focus="true"\] \.atelier-canvas-layout:not\(\.is-expanded\) > \.atelier-stage \{[\s\S]*?flex: 1 1 0;/);
  assert.match(styles, /\.studio-body\[data-atelier-focus="true"\] \.studio-canvas-focus \{ position: absolute; inset: 0; height: auto; \}/);
  assert.match(styles, /\.studio-body\[data-atelier-focus="true"\] \{ grid-template-rows: minmax\(0, 1fr\); \}/);
  assert.match(styles, /min-height: 240px !important;/);
  assert.match(styles, /\.studio-body\[data-atelier-focus="true"\] \.studio-canvas-focus > #creative-panel/);
  assert.match(styles, /\.studio-canvas-focus > #creative-panel > \[data-atelier-focus-anchor\]/);
  assert.match(canvas, /NARROW_CANVAS_MAX_WIDTH = 520/);
  assert.match(canvas, /NARROW_CANVAS_MIN_ZOOM = \.9/);
  assert.match(canvas, /onWheel=\{\(event\) => \{ const list = event\.currentTarget\.querySelector\('\.atelier-story-nav-list'\)/);
  assert.match(canvas, /normalizeCanvasTakeCopy\(asText\(selectedMedia\.status_label\)\)/);
  assert.doesNotMatch(canvas, /选中后加载预览/);
});

test('visible Ctrl+D duplicate shortcut is wired to the canvas command', () => {
  assert.match(canvas, /modifier && event\.key\.toLowerCase\(\) === 'd'[\s\S]{0,120}duplicateSelection\(\)/);
});
test('canvas node execution wires apply before execute with approval and result binding', () => {
  assert.match(canvas, /data-testid="canvas-node-execution-config"/);
  assert.match(canvas, /data-testid="canvas-run-node"/);
  assert.match(canvas, /media\.workbench\.canvas\.action-plan\.apply/);
  assert.match(canvas, /media\.workbench\.canvas\.action-plan\.execute/);
  assert.match(canvas, /media\.workbench\.canvas\.v2\.get/);
  assert.match(canvas, /canvasExecutionLiveState/);
  assert.match(canvas, /confirmation_token: built\.confirmationToken/);
});