import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {
  defaultMediaAssetPackDraft,
  defaultMediaAssetPackID,
  existingMediaAssetPacksForArtifact,
  mediaAssetPackArtifactEligible,
  mediaAssetPackFieldErrors,
  nextMediaAssetPackVersion,
  validateMediaAssetPackDraft,
} from '../src/features/media-asset-pack-form.ts';

test('default media asset pack identity is safe, deterministic and distinguishes long IDs', () => {
  const id = defaultMediaAssetPackID('Video_Project 8b56', 'Artifact_Final 01');
  assert.match(id, /^[a-z0-9][a-z0-9-]{1,63}$/);
  assert.ok(!id.includes('_'));
  assert.equal(id, defaultMediaAssetPackID('Video_Project 8b56', 'Artifact_Final 01'));
  const firstLong = defaultMediaAssetPackID(`${'p'.repeat(80)}-first`, `${'a'.repeat(80)}-first`);
  const secondLong = defaultMediaAssetPackID(`${'p'.repeat(80)}-second`, `${'a'.repeat(80)}-second`);
  assert.notEqual(firstLong, secondLong);
  assert.ok(firstLong.length <= 64);
  const draft = defaultMediaAssetPackDraft('麦地来信', 'video-project-8b56', 'artifact-final-01');
  assert.equal(draft.name, '麦地来信 · 成片');
  assert.equal(draft.version, '1.0.0');
});

test('media asset pack requires QA, identity, version and a production declaration', () => {
  const draft = defaultMediaAssetPackDraft('麦地来信', 'project-1', 'artifact-1');
  assert.equal(mediaAssetPackArtifactEligible(true, 'passed'), true);
  assert.equal(mediaAssetPackArtifactEligible(true, 'warning', false), false);
  assert.equal(mediaAssetPackArtifactEligible(true, 'warning', true), true);
  assert.match(validateMediaAssetPackDraft(draft, false), /成片检查/);
  draft.license = 'original';
  assert.equal(validateMediaAssetPackDraft(draft, true), '');
  draft.name = '';
  assert.match(validateMediaAssetPackDraft(draft, true), /名称/);
  draft.name = '媒体包样片';
  draft.packID = 'Invalid Pack';
  assert.match(validateMediaAssetPackDraft(draft, true), /短横线/);
  draft.packID = 'invalid_pack';
  assert.match(validateMediaAssetPackDraft(draft, true), /短横线/);
  draft.packID = 'valid-pack';
  draft.version = '1.0';
  assert.match(validateMediaAssetPackDraft(draft, true), /版本号/);
});

test('field errors and next version support accessible correction and version iteration', () => {
  const draft = defaultMediaAssetPackDraft('项目', 'project-1', 'artifact-1');
  const errors = mediaAssetPackFieldErrors(draft);
  assert.match(errors.license, /制作声明/);
  draft.license = 'original';
  draft.packID = 'valid-pack';
  assert.equal(nextMediaAssetPackVersion(draft.version), '1.0.1');
  assert.equal(nextMediaAssetPackVersion('2.9.999'), '2.9.1000');
  assert.equal(nextMediaAssetPackVersion('draft'), 'draft');
});

test('existing packs are matched by exact artifact hash and shown newest first', () => {
  const packs = [
    {id: 'pack-old', version: '1.0.1', resources: [{type: 'video', role: 'final-cut'}], provenance: {artifact_id: 'artifact-1', artifact_sha256: 'AABB'}},
    {id: 'pack-new', version: '1.0.10', resources: [{type: 'video', role: 'final-cut'}], provenance: {artifact_id: 'artifact-1', artifact_sha256: 'aabb'}},
    {id: 'pack-other-hash', version: '9.0.0', resources: [{type: 'video', role: 'final-cut'}], provenance: {artifact_id: 'artifact-1', artifact_sha256: 'ccdd'}},
    {id: 'pack-other-artifact', version: '10.0.0', resources: [{type: 'video', role: 'final-cut'}], provenance: {artifact_id: 'artifact-2', artifact_sha256: 'aabb'}},
    {id: 'pack-no-video', version: '20.0.0', resources: [{type: 'image', role: 'preview'}], provenance: {artifact_id: 'artifact-1', artifact_sha256: 'aabb'}},
  ];
  assert.deepEqual(
    existingMediaAssetPacksForArtifact(packs, 'artifact-1', 'aabb').map((pack) => pack.id),
    ['pack-new', 'pack-old'],
  );
  assert.deepEqual(existingMediaAssetPacksForArtifact(packs, 'artifact-1', ''), []);
});

test('asset pack panel checks existing versions before offering a new one', async () => {
  const source = await readFile(new URL('../src/features/media-asset-pack-panel.tsx', import.meta.url), 'utf8');
  assert.match(source, /media\.workbench\.asset\.list/);
  assert.match(source, /existingMediaAssetPacksForArtifact/);
  assert.match(source, /已沉淀为资产包/);
  assert.match(source, /新建下一版本/);
});

test('recorded quality requires the exact artifact identity and hash', async () => {
  const source = await readFile(new URL('../src/features/review.tsx', import.meta.url), 'utf8');
  assert.match(source, /media\.workbench\.quality\.artifact\.record/);
  assert.match(source, /artifact_id:\s*latest\.artifact_id/);
  assert.match(source, /sha256:\s*latest\.sha256/);
  assert.doesNotMatch(source, /media\.workbench\.quality\.visual/);
});

