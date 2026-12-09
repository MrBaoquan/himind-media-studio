import assert from 'node:assert/strict';
import test from 'node:test';
import {coverTemplateKey, coverTemplateLabel, selectableCoverTemplates} from '../src/utils/cover-template.ts';
import {coverPreviewKey} from '../src/utils/cover-preview.ts';
import {assetPackCategory} from '../src/features/asset-library.ts';

test('new cover choices hide historical versions and use readable brand labels', () => {
  const neutral = {id:'neutral-title-v1',name:'简洁标题 · 无品牌'};
  const wanmei = {id:'wanmei-final-html-v1',name:'中英联署原版',pack_id:'wanmei-shiguang-cover-final',pack_version:'1.0.0',signature_cn:'皖美拾光'};
  const yilu = {id:'fullbleed-v1',name:'中国舞 · 蓝字实拍',pack_id:'yilu-art-cover',pack_version:'1.2.0',style_id:'chinese-dance',brand_id:'yilu-fanhua',signature_cn:'艺　　 /　　路　　 /　　繁　　 /　　华'};
  const history = ['ink-gold','jade-mist','burgundy-silk','slate-poetry'].map(style_id => ({...yilu,style_id,pack_version:'1.1.0'}));
  const catalog = [neutral, wanmei, ...history, yilu];
  assert.deepEqual(selectableCoverTemplates(catalog).map(coverTemplateLabel), [
    '简洁标题 · 无品牌', '皖美拾光 · 中英联署原版', '艺路繁华 · 中国舞',
  ]);
  assert.equal(catalog.length, 7);
  const future = {...yilu,pack_version:'1.10.0'};
  assert.deepEqual(selectableCoverTemplates([future, yilu]), [future]);
});

test('cover packages never enter video project creation', () => {
  assert.equal(assetPackCategory({resources: [{type:'template',role:'cover-template',runtime:'himind-cover-v1'}]}), 'cover');
});
test('pack version, style, brand, content and engine changes expire a preview', () => {
  const input = {video:'v',time:0,template:'fullbleed-v1',width:1080,height:1440,title:'标题',detail:'副标题',focus:50,pack_id:'p',pack_version:'1.0.0',pack_content_sha256:'pack-digest',style_id:'gold',brand_id:'b',template_sha256:'abc',engine_version:'1.0.0'};
  for (const key of ['pack_id','pack_version','pack_content_sha256','style_id','brand_id','template_sha256','engine_version']) assert.notEqual(coverPreviewKey(input), coverPreviewKey({...input,[key]:'changed'}));
  assert.notEqual(coverTemplateKey({id:'fullbleed-v1',pack_id:'p',pack_version:'1.0.0',style_id:'gold'}), coverTemplateKey({id:'fullbleed-v1',pack_id:'p',pack_version:'2.0.0',style_id:'gold'}));
});
