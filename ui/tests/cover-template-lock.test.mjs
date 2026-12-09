import assert from 'node:assert/strict';
import test from 'node:test';
import {coverTemplateKey, coverTemplateReference, matchesCoverTemplatePin} from '../src/utils/cover-template.ts';

const original = {
  id: 'wanmei-final-html-v1',
  name: 'original',
  pack_id: 'wanmei-shiguang-cover-final',
  pack_version: '1.0.0',
  pack_content_sha256: 'f'.repeat(64),
  style_id: 'editorial-gold-original',
  brand_id: 'wanmei-shiguang',
  template_sha256: '2'.repeat(64),
  engine_version: '1.0.0',
};

test('restoring a pinned cover detects changes under the same catalog key', () => {
  const pin = coverTemplateReference(original);
  assert.ok(matchesCoverTemplatePin(original, pin));
  for (const [field, value] of Object.entries({
    pack_content_sha256: 'e'.repeat(64), template_sha256: '3'.repeat(64),
    engine_version: '1.1.0', brand_id: 'another-brand',
  })) {
    const changed = {...original, [field]: value};
    assert.equal(coverTemplateKey(changed), coverTemplateKey(original));
    assert.equal(matchesCoverTemplatePin(changed, pin), false, field);
  }
  assert.ok(matchesCoverTemplatePin(original, {pack_id: original.pack_id}));
});
