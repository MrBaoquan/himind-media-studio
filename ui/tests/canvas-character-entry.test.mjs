import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
const canvas = fs.readFileSync(new URL('../src/features/atelier-canvas.tsx', import.meta.url), 'utf8');
const library = fs.readFileSync(new URL('../src/features/character-library.tsx', import.meta.url), 'utf8');
const registry = fs.readFileSync(new URL('../src/features/canvas-command-registry.ts', import.meta.url), 'utf8');

test('canvas character entry references the library and syncs missing characters before node creation', () => {
  assert.match(creative, /async function createCanvasObject\(kind: 'scene' \| 'shot' \| 'asset_anchor' \| 'character'/);
  assert.match(creative, /media\.workbench\.character\.library\.sync/);
  assert.match(creative, /versionedCharacter/);
  assert.doesNotMatch(creative, /loadAtelierCanvasDataFor\(applied\.creative/);
  assert.match(canvas, /待同步版本/);
  assert.match(creative, /domain_ref|canvasV2NodeFromLegacyNode/);
  assert.match(canvas, /character:\$\{characterID\}/);
  assert.match(canvas, /character_library_snapshot/);
assert.match(canvas, /'source_manifest', 'character'/);
  assert.match(creative, /placeCanvasNodeWithoutOverlap/);
  assert.match(library, /style=\{\{color: 'var\(--fg\)'\}\}/);
  assert.match(canvas, /onUseInCanvas/);
  assert.match(canvas, /focusCharacterId=\{characterFocusID\}/);
  assert.match(library, /onUseInCanvas/);
  assert.match(registry, /create\.character/);
  assert.match(registry, /character\.open/);
});