import assert from 'node:assert/strict';
import test from 'node:test';
import {workbenchBreadcrumbContext} from '../src/utils/workbench-breadcrumb.ts';

test('an active creative supersedes a stale project breadcrumb', () => {
  assert.deepEqual(
    workbenchBreadcrumbContext(true, '天空为什么是蓝色的？', {id: 'creative-wheat', title: '麦地来信', revision: 59}),
    {kind: 'creative', label: '麦地来信', revision: 59},
  );
});

test('creative loading falls back to the section label without guessing a project', () => {
  assert.deepEqual(workbenchBreadcrumbContext(true, '天空为什么是蓝色的？', null), {kind: 'creative', label: '创作稿', revision: undefined});
});

test('project breadcrumb remains available outside the creative workspace', () => {
  assert.deepEqual(workbenchBreadcrumbContext(false, '天空为什么是蓝色的？', null), {kind: 'project', label: '天空为什么是蓝色的？'});
});
