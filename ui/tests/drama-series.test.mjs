import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const audioPanel = fs.readFileSync(new URL('../src/features/audio-panel.tsx', import.meta.url), 'utf8');
const seriesPanel = fs.readFileSync(new URL('../src/features/drama-series-panel.tsx', import.meta.url), 'utf8');
const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
const plugin = JSON.parse(fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));
const capabilityIds = new Set(plugin.capabilities.map((item) => item.id));

test('short drama UI calls application-layer dialogue, review, series and board capabilities', () => {
  assert.match(audioPanel, /media\.workbench\.audio\.dialogue\.build/);
  assert.match(audioPanel, /生成角色对白/);
  assert.match(audioPanel, /角色音色许可受限时允许生成/);
  assert.match(creative, /media\.workbench\.creative\.review\.run/);
  assert.match(creative, /运行创意审查/);
  assert.match(seriesPanel, /media\.workbench\.drama\.series\.save/);
  assert.match(seriesPanel, /media\.workbench\.drama\.episode\.create/);
  assert.match(seriesPanel, /media\.workbench\.drama\.character\.sync/);
  assert.match(seriesPanel, /media\.workbench\.drama\.production\.board/);
});

test('short drama capabilities remain in the application plugin, not a new extension', () => {
  for (const id of [
    'media.workbench.creative.review.run',
    'media.workbench.drama.series.save',
    'media.workbench.drama.series.list',
    'media.workbench.drama.series.get',
    'media.workbench.drama.episode.create',
    'media.workbench.drama.character.sync',
    'media.workbench.drama.production.board',
  ]) assert.ok(capabilityIds.has(id), `missing capability ${id}`);
  assert.match(seriesPanel, /管理跨集故事与角色设定/);
  assert.doesNotMatch(seriesPanel, /Agent Core/);
});
