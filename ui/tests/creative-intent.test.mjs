import assert from 'node:assert/strict';
import test from 'node:test';
import {isCodeAnimationCreative} from '../src/utils/creative-intent.ts';

test('drama intent takes precedence over the renderer for new and legacy projects', () => {
  const production = {mode: 'code', renderer: 'browser-code'};
  assert.equal(isCodeAnimationCreative({brief: {creative_path: 'drama'}, production}), false);
  assert.equal(isCodeAnimationCreative({production: {...production, data: {scenes: [{character_ids: ['lin'], dialogue: [{text: 'hello'}]}]}}}), false);
  assert.equal(isCodeAnimationCreative({production, storyboard: {shots: [{provider: 'ai.video'}]}}), false);
});
test('source cutting is not code animation; code scenes without dramatic structure remain compatible', () => {
  assert.equal(isCodeAnimationCreative({brief: {creative_path: 'source_cut'}, production: {mode: 'code'}}), false);
  assert.equal(isCodeAnimationCreative({production: {renderer: 'browser-code', data: {scenes: [{title: 'chart'}]}}}), true);
  assert.equal(isCodeAnimationCreative({brief: {creative_path: 'code_animation'}}), true);
  assert.equal(isCodeAnimationCreative(null), false);
});
