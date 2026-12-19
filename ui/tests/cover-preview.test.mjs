import test from 'node:test';
import assert from 'node:assert/strict';
import {coverDragPosition, coverLayerBounds, coverPreviewKey, currentCoverPreview} from '../src/utils/cover-preview.ts';

test('a rendered cover cannot be confirmed for a different frame, candidate or layout', () => {
  const input = {video:'delivery-1',time:0,template:'neutral-title-v1',width:1080,height:1440,title:'标题',detail:'说明',focus:42};
  const result = {files:[{sha256:'original-pixels'}]};
  const rendered = {key:coverPreviewKey(input),result};
  assert.equal(currentCoverPreview(coverPreviewKey(input),rendered),result);
  assert.equal(currentCoverPreview(coverPreviewKey({...input,source:'frame-a'}),rendered),null);
  for (const change of [{time:1666},{video:'delivery-2'},{template:'wanmei-d-v1'},{width:1920,height:1080},{title:'新标题'},{detail:'新说明'},{focus:60}]) {
    assert.equal(currentCoverPreview(coverPreviewKey({...input,...change}),rendered),null);
  }
  assert.equal(currentCoverPreview(coverPreviewKey({...input,title:' 标题 '}),rendered),result);
  // A late response for the old selection must stay invalid after the user changes inputs.
  assert.equal(currentCoverPreview(coverPreviewKey({...input,time:3333}),{...rendered}),null);
  for (const typography of [{title:{font:'zcool-xiaowei'}},{title:{font_size:108}},{title:{x:50}},{title:{color:'#194147'}},{detail:{color:'#ffffff'}},{detail:{font_size:32}},{title:{bold:true}},{detail:{italic:true}},{detail:{outline:true}},{brand:{shadow:true}},{brand:{y:5}},{plain_background:true}]) {
    assert.equal(currentCoverPreview(coverPreviewKey({...input,typography}),rendered),null);
  }
  assert.equal(currentCoverPreview(coverPreviewKey({...input,typography:{}}),rendered),result);
  assert.equal(currentCoverPreview(coverPreviewKey({...input,adjustments:{saturation:40}}),rendered),null);
  assert.equal(currentCoverPreview(coverPreviewKey({...input,adjustments:{saturation:0}}),rendered),result);
  const outlined = {detail:{outline:true}};
  const outlineKey = coverPreviewKey({...input,typography:outlined});
  for (const stroke of [{outline_width:8},{outline_color:'#ffe892'}]) {
    assert.notEqual(coverPreviewKey({...input,typography:{detail:{...outlined.detail,...stroke}}}),outlineKey);
    assert.notEqual(coverPreviewKey({...input,typography:{detail:stroke}}),rendered.key);
  }
  assert.notEqual(coverPreviewKey({...input, focus_x: 0}), rendered.key);
  assert.notEqual(coverPreviewKey({...input, typography: {title: {outline: false}}}), rendered.key);
  assert.notEqual(coverPreviewKey({...input, typography: {plain_background: false}}), rendered.key);
  assert.notEqual(coverPreviewKey({...input, style_overrides: {seal: false}}), rendered.key);
});

test('drag positions track the rendered layer and stop at canvas safe edges', () => {
  const boxes = [
    {role:'title',x:400,y:400,width:200,height:100},
    {role:'detail',x:400,y:520,width:300,height:40},
    {role:'brand',x:100,y:100,width:800,height:100},
  ];
  const bounds = coverLayerBounds(boxes, 'title');
  assert.deepEqual(bounds, {x:400,y:400,width:200,height:100,centerX:500});
  assert.deepEqual(coverLayerBounds(boxes, 'detail'), {x:400,y:520,width:300,height:40,centerX:550});
  assert.deepEqual(coverDragPosition({x:50,y:30},{x:60,y:90},bounds,{width:1000,height:2000}),{x:86,y:87});
});
test('a title line placement invalidates the confirmed preview independently', () => {
  const input = {video: 'video', time: 0, template: 'fullbleed-v1', width: 1080, height: 1440, title: '中国舞\n身韵训练', detail: '', focus: 42};
  const original = coverPreviewKey({...input, title_layout: {lines: [{align: 'left'}, {align: 'right'}]}});
  const changed = coverPreviewKey({...input, title_layout: {lines: [{align: 'left'}, {align: 'right', y: 32}]}});
  assert.notEqual(original, changed);
  assert.equal(currentCoverPreview(changed, {key: original, result: {}}), null);
  const canvas = {width: 1080, height: 1440};
  const bounds = {width: 216, height: 80};
  assert.equal(coverDragPosition({x: 4, y: 20}, {x: -8, y: 0}, {...bounds, align: 'left'}, canvas).x, 4);
  assert.equal(coverDragPosition({x: 96, y: 20}, {x: 8, y: 0}, {...bounds, align: 'right'}, canvas).x, 96);
});
