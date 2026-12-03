import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const source = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');

test('the main creative canvas reads through migration and saves through Canvas V2', () => {
  assert.match(source, /loadAtelierCanvasDataFor/);
  assert.match(source, /media\.workbench\.canvas\.v2\.migrate-v1/);
  assert.match(source, /media\.workbench\.canvas\.v2\.save/);
  assert.match(source, /canvasV2ToLegacyView\(/);
  assert.match(source, /canvasV2DocumentFromLegacyView\(/);
});

test('the main creative canvas no longer uses the V1 canvas save capability', () => {
  assert.doesNotMatch(source, /media\.workbench\.atelier\.canvas\.save/);
});
