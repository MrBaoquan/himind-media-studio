import assert from 'node:assert/strict';
import test from 'node:test';
import {assetPackCategory, assetPackMediaResources, assetPackMediaSummary, assetPackPrimaryMedia, assetPackPreviewResource, assetPackReuseReference} from '../src/features/asset-library.ts';

const stylePack = {
  schema: 'himind.asset-pack.v1', id: 'lyric-karaoke', version: '1.0.0', name: '歌词视觉',
  resources: [
    {id: 'template', type: 'template', path: 'template', role: 'render-template'},
    {id: 'preview', type: 'image', path: 'preview/sheet.jpg', role: 'preview'},
  ],
};
const mediaPack = {
  schema: 'himind.asset-pack.v1', id: 'hometown-final', version: '1.0.1', name: '故乡成片',
  resources: [
    {id: 'media', type: 'video', path: 'media/final.mp4', role: 'final-cut', mime: 'video/mp4', format: 'mp4'},
    {id: 'preview', type: 'image', path: 'preview/sheet.jpg', role: 'preview', mime: 'image/jpeg', format: 'jpg'},
    {id: 'music', type: 'audio', path: 'media/music.m4a', role: 'music', mime: 'audio/mp4'},
  ],
};

test('classifies style templates and reusable media packs without conflating them', () => {
  assert.equal(assetPackCategory(stylePack), 'style');
  assert.equal(assetPackCategory(mediaPack), 'media');
  assert.equal(assetPackCategory({...mediaPack, resources: [...mediaPack.resources, stylePack.resources[0]]}), 'style');
});

test('media packs expose primary media, reusable resources, preview, and stable reference', () => {
  assert.equal(assetPackPrimaryMedia(mediaPack).path, 'media/final.mp4');
  assert.equal(assetPackPreviewResource(mediaPack).path, 'preview/sheet.jpg');
  assert.deepEqual(assetPackMediaResources(mediaPack).map((resource) => resource.id), ['media', 'music']);
  assert.equal(assetPackMediaSummary(mediaPack), '1 段视频 · 1 段音频');
  assert.equal(assetPackReuseReference(mediaPack), 'hometown-final@1.0.1');
});

test('style packs do not masquerade as media libraries', () => {
  assert.deepEqual(assetPackMediaResources(stylePack), []);
  assert.equal(assetPackPrimaryMedia(stylePack), undefined);
  assert.equal(assetPackPreviewResource(stylePack).path, 'preview/sheet.jpg');
});
