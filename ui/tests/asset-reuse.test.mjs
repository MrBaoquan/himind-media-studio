import assert from 'node:assert/strict';
import test from 'node:test';
import {assetReuseContextLabel, assetReuseReadiness} from '../src/features/asset-reuse.ts';

const video = {id: 'media', type: 'video', path: 'media/final.mp4'};

test('source-linked media needs a verified reuse scope before it becomes ready', () => {
  const pack = {
    id: 'source-video', version: '1.0.0', resources: [{...video, source_manifest_refs: ['src-a']}],
    provenance: {rights: {cross_project_reuse: 'allowed'}},
  };
  assert.equal(assetReuseReadiness(pack, pack.resources).state, 'ready');
  assert.equal(assetReuseReadiness(pack, pack.resources).label, '可进入项目复用');
});

test('denied or unknown source reuse remains visibly blocked or needs review', () => {
  const denied = {resources: [{...video, source_manifest_refs: ['src-a']}], provenance: {rights: {cross_project_reuse: 'denied'}}};
  const unknown = {resources: [{...video, source_manifest_refs: ['src-a']}], provenance: {rights: {cross_project_reuse: 'unknown'}}};
  assert.equal(assetReuseReadiness(denied, denied.resources).state, 'blocked');
  assert.equal(assetReuseReadiness(unknown, unknown.resources).state, 'review');
});

test('project media without confirmed publishing rights is usable locally but not presented as release-approved', () => {
  const pack = {
    resources: [video], license: 'creator_owned',
    provenance: {source: 'project-artifact', rights: {public_output: 'unknown', redistribution: 'unknown'}},
  };
  const view = assetReuseReadiness(pack, pack.resources);
  assert.equal(view.state, 'review');
  assert.equal(view.label, '发布前核对权利');
});

test('audio-only or missing media resources cannot be used as shot pictures', () => {
  const audio = {resources: [{id: 'music', type: 'audio', path: 'media/music.m4a'}]};
  assert.equal(assetReuseReadiness(audio, audio.resources).state, 'blocked');
  assert.equal(assetReuseReadiness({resources: []}, []).state, 'blocked');
});

test('asset library context names both creative and shot without inventing a binding', () => {
  assert.equal(assetReuseContextLabel({creativeId: 'creative-1', creativeTitle: '麦地来信', shotId: 'shot1', shotLabel: '站台回望'}), '麦地来信 · 站台回望');
  assert.equal(assetReuseContextLabel(null), '');
});
