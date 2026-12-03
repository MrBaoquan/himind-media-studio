import assert from 'node:assert/strict';
import test from 'node:test';
import {reviewPreviewView} from '../src/utils/review-preview-state.ts';

test('review header and canvas share the loaded artifact state', () => {
  assert.deepEqual(reviewPreviewView({selected: true, imageReady: true, loading: false, error: '', projectStatus: 'ready'}), {
    state: 'ready', headline: '审片画面已生成', emptyTitle: '',
  });
  assert.equal(reviewPreviewView({selected: true, imageReady: false, loading: true, error: '', projectStatus: 'ready'}).headline, '正在读取审片画面');
  assert.equal(reviewPreviewView({selected: false, imageReady: false, loading: false, error: '', projectStatus: 'ready'}).state, 'unavailable');
});

test('review errors never fall back to the generated empty state', () => {
  const view = reviewPreviewView({selected: true, imageReady: false, loading: false, error: 'artifact read failed', projectStatus: 'ready'});
  assert.equal(view.state, 'error');
  assert.equal(view.headline, '审片画面读取失败');
});
