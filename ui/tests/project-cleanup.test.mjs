import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {test} from 'node:test';

test('project cleanup separates the main version from regenerable cache', async () => {
  const library = await readFile(new URL('../src/features/project-library.tsx', import.meta.url), 'utf8');
  assert.match(library, /清理缓存与旧版本/);
  assert.match(library, /media\.workbench\.project\.cleanup\.plan/);
  assert.match(library, /media\.workbench\.project\.cleanup\.apply/);
  assert.match(library, /独立工程会同时清理可重建缓存/);
  assert.match(library, /当前主版本/);
});

test('cleanup capabilities are read-only to plan and confirmed to apply', async () => {
  const manifest = JSON.parse(await readFile(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));
  const capabilities = new Map(manifest.capabilities.map(item => [item.id, item]));
  assert.equal(capabilities.get('media.workbench.project.cleanup.plan')?.risk_level, 'read_only');
  assert.equal(capabilities.get('media.workbench.project.cleanup.apply')?.risk_level, 'local_write');
  assert.deepEqual(capabilities.get('media.workbench.project.cleanup.apply')?.input_schema.required, ['workspace_root', 'project_id', 'confirmed']);
});