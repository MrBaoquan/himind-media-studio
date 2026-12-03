import assert from 'node:assert/strict';
import test from 'node:test';
import {clearStyleSampleVideo, replaceStyleSampleVideo} from '../src/utils/style-sample-video.ts';

test('replacing a style sample releases the previous object URL', () => {
  const revoked = [];
  const current = {path: 'old.mp4', url: 'blob:old'};
  const next = replaceStyleSampleVideo(current, 'round-229-style-sample.mp4', (path) => `blob:${path}`, (url) => revoked.push(url));
  assert.deepEqual(revoked, ['blob:old']);
  assert.deepEqual(next, {path: 'round-229-style-sample.mp4', url: 'blob:round-229-style-sample.mp4'});
});

test('clearing a style sample releases it without leaving a preview', () => {
  const revoked = [];
  assert.equal(clearStyleSampleVideo({path: 'sample.mp4', url: 'blob:sample'}, (url) => revoked.push(url)), null);
  assert.deepEqual(revoked, ['blob:sample']);
  assert.deepEqual(clearStyleSampleVideo(null, (url) => revoked.push(url)), null);
});