import test from 'node:test';
import assert from 'node:assert/strict';
import {coverDragPosition, coverLayerBounds, coverPreviewKey, currentCoverPreview} from '../src/utils/cover-preview.ts';

test('a rendered cover cannot be confirmed for a different frame, candidate or layout', () => {
  const input = {video:'delivery-1',time:0,template:'neutral-title-v1',width:1080,height:1440,title:'标题',detail:'说明',focus:42};
  const result = {files:[{sha256:'original-pixels'}]};
  const rendered = {key:coverPreviewKey(input),result};
  assert.equal(currentCoverPreview(coverPreviewKey(input),rendered),result);
  for (const change of [{time:1666},{video:'delivery-2'},{template:'wanmei-d-v1'},{width:1920,height:1080},{title:'新标题'},{detail:'新说明'},{focus:60}]) {
    assert.equal(currentCoverPreview(coverPreviewKey({...input,...change}),rendered),null);
  }
  assert.equal(currentCoverPreview(coverPreviewKey({...input,title:' 标题 '}),rendered),result);
  // A late response for the old selection must stay invalid after the user changes inputs.
  assert.equal(currentCoverPreview(coverPreviewKey({...input,time:3333}),{...rendered}),null);
  for (const typography of [{title:{font:'zcool-xiaowei'}},{title:{font_size:108}},{title:{x:50}},{brand:{y:5}},{plain_background:true}]) {
    assert.equal(currentCoverPreview(coverPreviewKey({...input,typography}),rendered),null);
  }
  assert.equal(currentCoverPreview(coverPreviewKey({...input,typography:{}}),rendered),result);
  assert.equal(currentCoverPreview(coverPreviewKey({...input,adjustments:{saturation:40}}),rendered),null);
  assert.equal(currentCoverPreview(coverPreviewKey({...input,adjustments:{saturation:0}}),rendered),result);
});

test('drag positions track the rendered layer and stop at canvas safe edges', () => {
  const bounds = coverLayerBounds([
    {role:'title',x:400,y:400,width:200,height:100},
    {role:'detail',x:400,y:520,width:300,height:40},
    {role:'brand',x:100,y:100,width:800,height:100},
  ], 'title');
  assert.deepEqual(bounds, {x:400,y:400,width:300,height:160,centerX:500});
  assert.deepEqual(coverDragPosition({x:50,y:30},{x:60,y:90},bounds,{width:1000,height:2000}),{x:81,y:84});
});
