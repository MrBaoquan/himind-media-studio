import test from 'node:test';
import assert from 'node:assert/strict';
import {captionFontRequest, defaultFontFamily, fontCSS, resolveFontFamily} from '../src/features/timeline/media-fonts.ts';

const fonts = [{family: 'Microsoft YaHei', available: true}, {family: 'SimHei', available: true}, {family: 'KaiTi', available: false}];
test('available font selection and missing-font fallback agree with default and empty catalog semantics', () => {
  assert.equal(resolveFontFamily('SimHei', fonts), 'SimHei');
  for (const request of [undefined, '', 'KaiTi', 'Uninstalled font', 'Arial,\\fnInjected']) assert.equal(resolveFontFamily(request, fonts), defaultFontFamily);
  assert.equal(resolveFontFamily('missing', fonts.slice(1)), 'SimHei');
  assert.equal(resolveFontFamily('SimHei', []), '');
  assert.equal(fontCSS(resolveFontFamily('Arial,\\fnInjected', fonts)), '"Microsoft YaHei", sans-serif');
});
test('caption clip overrides inherit track default without changing the saved request when unavailable', () => {
  const track = {font_family: 'SimHei'}, clip = {text_style: {font_family: 'KaiTi'}};
  const before = structuredClone({track, clip});
  assert.equal(captionFontRequest({}, track), 'SimHei');
  assert.equal(captionFontRequest({text_style: {font_family: ''}}, track), 'SimHei');
  assert.equal(resolveFontFamily(captionFontRequest(clip, track), fonts), defaultFontFamily);
  assert.equal(captionFontRequest(clip, track), 'KaiTi');
  assert.deepEqual({track, clip}, before);
});
