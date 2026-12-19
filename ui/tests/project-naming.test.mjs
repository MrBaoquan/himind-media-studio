import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import {normalizeProjectName, projectFolderName, projectNameError} from '../src/utils/project-naming.ts';

const createDialog = fs.readFileSync(new URL('../src/features/create-dialog.tsx', import.meta.url), 'utf8');
const manifest = JSON.parse(fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));

test('project names normalize whitespace and keep their readable folder names', () => {
  assert.equal(normalizeProjectName('  手臂延展   练习  '), '手臂延展 练习');
  assert.equal(projectFolderName('手臂延展练习'), '手臂延展练习');
  assert.equal(projectFolderName('Dance-01'), 'Dance-01');
  assert.equal(projectFolderName('2026 舞蹈练习'), '2026 舞蹈练习');
  assert.equal(projectNameError('手臂延展练习'), '');
});

test('project naming policy reports length, unsafe characters, and reserved Windows names', () => {
  assert.equal(projectNameError('arm-training'), '');
  assert.equal(projectNameError('手臂延展练习手臂延展练习手臂延展练习'), '项目名称最多 16 个字符');
  assert.equal(projectNameError('手臂/延展'), '项目名称不能包含文件夹不支持的字符');
  assert.equal(projectNameError('con.txt'), '项目名称不能使用 Windows 保留设备名');
  assert.equal(projectNameError('unsafe\u0085name'), '项目名称不能包含文件夹不支持的字符');
  assert.equal(projectFolderName('手臂/延展'), '');
});

test('project creation previews the Chinese folder and enables the shared naming contract', () => {
  assert.match(createDialog, /projectFolderName\(name\)/);
  assert.match(createDialog, /英文和数字也可以/u);
  assert.match(createDialog, /naming_policy_version:'1'/);
  assert.ok(manifest.capabilities.some(item => item.id === 'media.workbench.project.naming.rules'));
  assert.ok(!manifest.capabilities.some(item => item.id.includes('project.rename')));
});

test('legacy projects remain browsable without exposing a persistent migration action', () => {
  const library = fs.readFileSync(new URL('../src/features/project-library.tsx', import.meta.url), 'utf8');
  assert.match(library, /项目库/);
  assert.doesNotMatch(library, /ProjectNamingMigrationDialog|media\.workbench\.project\.rename/);
  assert.doesNotMatch(library, /迁移旧项目/);
});
