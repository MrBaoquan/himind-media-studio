import test from 'node:test';
import assert from 'node:assert/strict';
import {samePreviewSource, shouldAutoPreview} from '../src/features/timeline/frame-preview-policy.ts';
test('paused edits, LUT removal, seek and undo each request the new source while identical attempts do not loop', () => {
  const timeline = {}, source = {workspace:'a',timeline,frame:90,playing:false,captions:true};
  assert.equal(shouldAutoPreview(source,null,true,false),true);
  assert.equal(shouldAutoPreview({...source},source,true,false),false);
  for (const next of [{...source,timeline:{}},{...source,frame:100},{...source,workspace:'b'},{...source,captions:false}]) {
    assert.equal(samePreviewSource(source,next),false);
    assert.equal(shouldAutoPreview(next,source,true,false),true);
  }
});
test('ongoing work and playback suppress extra requests, newest source resumes when work settles', () => {
  const source={workspace:'a',timeline:{},frame:90,playing:false,captions:true}, latest={...source,timeline:{}};
  assert.equal(shouldAutoPreview(latest,source,true,true),false);
  assert.equal(shouldAutoPreview(latest,source,true,false),true);
  assert.equal(shouldAutoPreview({...latest,playing:true},source,true,false),false);
  assert.equal(shouldAutoPreview(latest,source,false,false),false);
  assert.equal(shouldAutoPreview({...latest,timeline:null},source,true,false),false);
});
