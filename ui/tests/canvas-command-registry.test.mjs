import assert from 'node:assert/strict';
import test from 'node:test';
import {filterCanvasCommands} from '../src/features/canvas-command-registry.ts';

const context = {
  canCreateDomain: true,
  canDeleteNode: true,
  canDeleteEdge: true,
  canPaste: true,
  canSelectAll: true,
  canDuplicateNode: true,
  canGenerateDownstream: true,
  canOpenCharacter: false,
  canAlignNodes: true,
  canDistributeNodes: true,
  canGroupNodes: true,
  canAutoLayoutNodes: true,
  nodeLocked: false,
};

test('canvas context exposes creation, paste and view commands', () => {
  const ids = filterCanvasCommands('canvas', context).map(command => command.id);
  for (const id of ['create.note', 'create.frame', 'create.folder', 'create.scene', 'create.shot', 'create.anchor', 'create.character', 'create.generator', 'create.operation', 'create.workflow', 'edit.paste', 'view.fit', 'view.select-all']) {
    assert.ok(ids.includes(id), `missing ${id}`);
  }
});

test('node context exposes copy, duplicate, lock, delete, connect and downstream', () => {
  const ids = filterCanvasCommands('node', context).map(command => command.id);
  for (const id of ['edit.copy', 'edit.duplicate', 'edit.lock', 'edit.delete-node', 'layout.align-left', 'layout.align-center', 'layout.align-right', 'layout.align-top', 'layout.align-middle', 'layout.align-bottom', 'layout.distribute-horizontal', 'layout.distribute-vertical', 'layout.frame', 'layout.folder', 'layout.auto', 'connect.start', 'generate.downstream']) {
    assert.ok(ids.includes(id), `missing ${id}`);
  }
  const single = filterCanvasCommands('node', {...context, canAlignNodes: false, canDistributeNodes: false, canAutoLayoutNodes: false}).map(command => command.id);
  assert.ok(!single.includes('layout.align-left'));
  assert.ok(!single.includes('layout.distribute-horizontal'));
  assert.ok(!single.includes('layout.auto'));
  assert.ok(!ids.includes('edit.unlock'));
  assert.ok(filterCanvasCommands('node', {...context, nodeLocked: true}).map(command => command.id).includes('edit.unlock'));
});

test('character nodes expose a direct four-view entry without polluting generic domain nodes', () => {
  const node = filterCanvasCommands('node', {...context, canOpenCharacter: true}).map(command => command.id);
  assert.ok(node.includes('character.open'));
  assert.ok(!filterCanvasCommands('node', context).map(command => command.id).includes('character.open'));
});

test('standard mode keeps common commands and withholds node-graph specialists', () => {
  const canvas = filterCanvasCommands('canvas', context, '', {includeAdvanced: false}).map(command => command.id);
  assert.ok(canvas.includes('create.note'));
  assert.ok(canvas.includes('create.scene'));
  assert.ok(!canvas.includes('create.generator'));
  assert.ok(!canvas.includes('create.workflow'));
  const node = filterCanvasCommands('node', context, '', {includeAdvanced: false}).map(command => command.id);
  assert.ok(node.includes('edit.copy'));
  assert.ok(node.includes('layout.frame'));
  assert.ok(!node.includes('layout.align-left'));
  assert.ok(!node.includes('connect.start'));
  assert.ok(!node.includes('generate.downstream'));
});
test('edge context only exposes deletion when the edge is mutable', () => {
  assert.deepEqual(filterCanvasCommands('edge', {...context, canDeleteEdge: true}).map(command => command.id), ['edge.delete']);
  assert.deepEqual(filterCanvasCommands('edge', {...context, canDeleteEdge: false}).map(command => command.id), []);
});

test('command search filters by user-facing label and id', () => {
  assert.deepEqual(filterCanvasCommands('canvas', context, '镜头').map(command => command.id), ['create.shot']);
  assert.deepEqual(filterCanvasCommands('canvas', context, 'create.note').map(command => command.id), ['create.note']);
});

