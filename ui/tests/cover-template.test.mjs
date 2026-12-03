import assert from 'node:assert/strict';
import test from 'node:test';
import {coverTemplateKey} from '../src/utils/cover-template.ts';
import {coverPreviewKey} from '../src/utils/cover-preview.ts';
import {assetPackCategory} from '../src/features/asset-library.ts';

test('cover packages never enter video project creation', () => {
  assert.equal(assetPackCategory({resources: [{type:'template',role:'cover-template',runtime:'himind-cover-v1'}]}), 'cover');
});
test('pack version, style, brand, content and engine changes expire a preview', () => {
  const input = {video:'v',time:0,template:'fullbleed-v1',width:1080,height:1440,title:'标题',detail:'副标题',focus:50,pack_id:'p',pack_version:'1.0.0',pack_content_sha256:'pack-digest',style_id:'gold',brand_id:'b',template_sha256:'abc',engine_version:'1.0.0'};
  for (const key of ['pack_id','pack_version','pack_content_sha256','style_id','brand_id','template_sha256','engine_version']) assert.notEqual(coverPreviewKey(input), coverPreviewKey({...input,[key]:'changed'}));
  assert.notEqual(coverTemplateKey({id:'fullbleed-v1',pack_id:'p',pack_version:'1.0.0',style_id:'gold'}), coverTemplateKey({id:'fullbleed-v1',pack_id:'p',pack_version:'2.0.0',style_id:'gold'}));
});
