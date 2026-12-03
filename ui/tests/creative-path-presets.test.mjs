import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import {fileURLToPath} from 'node:url';
import {CROSS_TYPE_EVIDENCE, CREATIVE_PATH_PRESETS, creativePathPresetFields, crossTypeEvidenceFor, crossTypeReadinessSummary, emptyCreativePathDraft, findCreativePathPreset, getCreativePathPreset} from '../src/utils/creative-path-presets.ts';

test('exposes the five cross-type creative paths with complete existing-pack defaults', () => {
  assert.deepEqual(CREATIVE_PATH_PRESETS.map((preset) => preset.id), ['mv', 'drama', 'explainer', 'source_cut', 'style_transfer']);
  for (const preset of CREATIVE_PATH_PRESETS) {
    assert.ok(preset.label && preset.description && preset.titlePlaceholder && preset.topicPlaceholder);
    assert.match(preset.stylePack, /^[a-z0-9-]+$/);
    assert.match(preset.styleVersion, /^\d+\.\d+\.\d+$/);
    assert.ok(preset.requiredData.length > 0);
    assert.ok(preset.requiredAssets.length > 0);
    assert.ok(preset.qualityGates.length > 0);
    assert.ok(preset.qualityGates.every((gate) => ['safe_area', 'text_bounds', 'text_overlap', 'determinism'].includes(gate)));
    assert.equal(new Set(preset.requiredData).size, preset.requiredData.length);
    assert.equal(new Set(preset.requiredAssets).size, preset.requiredAssets.length);
  }
});

test('every recommended style pack and exact version exists in the repository', () => {
  const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
  for (const preset of CREATIVE_PATH_PRESETS) {
    const packRoot = path.join(repoRoot, 'style-packs', preset.stylePack);
    const assetPack = JSON.parse(fs.readFileSync(path.join(packRoot, 'asset-pack.json'), 'utf8'));
    const templatePack = JSON.parse(fs.readFileSync(path.join(packRoot, 'template', 'style-pack.json'), 'utf8'));
    assert.equal(assetPack.id, preset.stylePack);
    assert.equal(assetPack.version, preset.styleVersion);
    assert.equal(templatePack.id, preset.stylePack);
    assert.equal(templatePack.version, preset.styleVersion);
  }
});
test('preset selection returns editable defaults and a versioned path identity', () => {
  const fields = creativePathPresetFields('mv');
  assert.equal(fields.creative_path, 'mv');
  assert.equal(fields.creative_path_preset_version, '1.0.0');
  assert.equal(fields.style_pack, 'lyric-karaoke');
  assert.equal(fields.style_version, '1.0.0');
  assert.match(fields.constraints, /歌词时间/);
});

test('a new draft starts empty while retaining the selected path defaults', () => {
  const draft = emptyCreativePathDraft('mv');
  assert.equal(draft.title, '');
  assert.equal(draft.topic, '');
  assert.equal(draft.goal, '');
  assert.equal(draft.creative_path, 'mv');
  assert.equal(draft.style_pack, 'lyric-karaoke');
  assert.equal(draft.duration_seconds, '30');
});
test('unknown legacy path ids do not masquerade as a selected preset', () => {
  assert.equal(findCreativePathPreset(''), undefined);
  assert.equal(findCreativePathPreset('legacy-format'), undefined);
  assert.equal(getCreativePathPreset('').id, 'explainer');
});

test('cross-type matrix covers every creative path without claiming human approval', () => {
  assert.deepEqual(CROSS_TYPE_EVIDENCE.map((entry) => entry.id), CREATIVE_PATH_PRESETS.map((preset) => preset.id));
  for (const entry of CROSS_TYPE_EVIDENCE) {
    assert.equal(entry.technicalChain, 'verified');
    assert.equal(entry.realSample, 'partial');
    assert.equal(entry.humanApproval, 'pending');
    assert.ok(entry.technicalEvidence.length > 0);
    assert.ok(entry.sampleEvidence.length > 0);
    assert.ok(entry.remaining.length > 0);
    assert.equal(crossTypeReadinessSummary(entry.id).tone, 'warn');
  }
  assert.equal(crossTypeEvidenceFor('legacy-format'), undefined);
  assert.equal(crossTypeReadinessSummary('legacy-format').tone, 'dim');
});
