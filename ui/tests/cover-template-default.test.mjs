import assert from 'node:assert/strict';
import test from 'node:test';
import {coverTemplateReference, resolveDefaultCoverTemplate, resolveSavedCoverTemplate} from '../src/utils/cover-template.ts';

const older = {
  id: 'yilu-chinese-dance', name: '旧版', pack_id: 'yilu-art-cover', pack_version: '1.2.0',
  style_id: 'chinese-dance', brand_id: 'yilu-fanhua', template_sha256: '1'.repeat(64),
};
const current = {...older, name: '当前版', pack_version: '1.3.0', template_sha256: '2'.repeat(64), editable_title_lines: true};
const anotherBrand = {...current, id: 'other-brand-style', pack_id: 'other-brand', brand_id: 'other'};

test('project defaults resolve to the newest installed matching brand style', () => {
  const selected = resolveDefaultCoverTemplate([older, current, anotherBrand], {...coverTemplateReference(older), template_id: older.id, style_id: older.style_id});
  assert.equal(selected, current);
});

test('saved template pins still resolve their exact installed version', () => {
  const pin = {...coverTemplateReference(older), template_id: older.id, style_id: older.style_id};
  assert.equal(resolveSavedCoverTemplate([older, current], pin), older);
  assert.equal(resolveSavedCoverTemplate([current], pin), undefined);
});

test('default resolution preserves the exact brand style when no current replacement exists', () => {
  const pin = {...coverTemplateReference(older), template_id: older.id, style_id: older.style_id};
  const selected = resolveDefaultCoverTemplate([older, anotherBrand], pin);
  assert.equal(selected, older);
});
