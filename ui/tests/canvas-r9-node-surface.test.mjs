import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const canvas = fs.readFileSync(new URL('../src/features/atelier-canvas.tsx', import.meta.url), 'utf8');
const menu = fs.readFileSync(new URL('../src/features/canvas-context-menu.tsx', import.meta.url), 'utf8');

test('all local canvas node types share one edit and selection path', () => {
  assert.match(canvas, /LOCAL_CANVAS_NODE_TYPES/);
  for (const type of ['note', 'frame', 'generator', 'operation', 'workflow', 'artifact']) {
    assert.ok(canvas.includes(`'${type}'`), `missing local node type ${type}`);
  }
  assert.match(canvas, /const localSelectionCount = selectedNodes\.filter\(\(node\) => isLocalCanvasNode\(node\)\)/);
  assert.match(canvas, /const isLocalNode = isLocalCanvasNode\(node\)/);
  assert.match(canvas, /isLocalCanvasNode\(selectedNode\)/);
  assert.doesNotMatch(canvas, /\['note', 'frame'\] \.includes/);
});

test('node surface exposes editing, lock, duplicate and downstream creation', () => {
  for (const token of [
    'data-local-node-editor',
    'selectedNodeLocked',
    'data-locked={locked}',
    'duplicateSelection()',
    'toggleSelectedNodeLock()',
    "addLocalCanvasNodeAt('generator'",
    "addLocalCanvasNodeAt('operation'",
    "addLocalCanvasNodeAt('workflow'",
    'generate.downstream',
  ]) assert.ok(canvas.includes(token), `missing ${token}`);
});

test('context menu escape closes only the menu', () => {
  const escapeHandler = menu.slice(menu.indexOf("event.key === 'Escape'"), menu.indexOf('onClose();', menu.indexOf("event.key === 'Escape'")));
  assert.match(escapeHandler, /event\.preventDefault\(\)/);
  assert.match(escapeHandler, /event\.stopPropagation\(\)/);
  assert.match(escapeHandler, /event\.stopImmediatePropagation\(\)/);
});
