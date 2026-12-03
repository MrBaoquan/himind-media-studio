import test from 'node:test';
import assert from 'node:assert/strict';
import {lutOptions, lutTarget, inspectorTabs} from '../src/features/timeline/lut-library.ts';

test('LUT discovery excludes previews and unrelated presets, retaining fixed version and license', () => {
  const options = lutOptions([{id: 'film', version: '1.2.0', name: '胶片', license: 'CC-BY-4.0', resources: [{id: 'portrait', role: 'color-lut', path: 'looks/portrait.cube', description: '人像 · 作者'}, {id: 'preview', role: 'preview', path: 'preview.png'}, {id: 'bad', role: 'color-lut', path: 'script.js'}]}]);
  assert.equal(options.length, 1); assert.equal(options[0].name, '人像'); assert.equal(options[0].version, '1.2.0'); assert.equal(options[0].license, 'CC-BY-4.0');
  assert.equal(lutTarget(options[0]), 'assets/color-luts/film/1.2.0/portrait.cube');
  assert.throws(() => lutTarget({...options[0], resourceId: '../escape'}));
  assert.deepEqual(lutOptions([]), []);
});

test('property categories follow selected media without offering image grading to audio or subtitles', () => {
  assert.deepEqual(inspectorTabs('audio').map(([id]) => id), ['clip', 'audio', 'speed']);
  assert.deepEqual(inspectorTabs('subtitle').map(([id]) => id), ['clip']);
  assert.ok(inspectorTabs('video').some(([id]) => id === 'color'));
});
