import assert from 'node:assert/strict';
import test from 'node:test';
import {reviewPreviewFailure, reviewPreviewView} from '../src/utils/review-preview-state.ts';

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

test('review generation requires a usable artifact and distinguishes business failures', () => {
  assert.equal(reviewPreviewFailure({}, true), null);
  assert.match(reviewPreviewFailure({state: 'ready'}, false).message, /未生成可显示/);
  assert.deepEqual(reviewPreviewFailure({
    state: 'blocked', retryable: true,
    blockers: [{message: 'at validate (route.js:74)', remediation: '检查地图锚点'}],
    output: 'Error: Duplicate anchor: start\r\n    at validate (route.js:74)',
  }, false), {message: 'Duplicate anchor: start。检查地图锚点', retryable: true});
  assert.equal(reviewPreviewFailure({state: 'blocked', blockers: [{retryable: false}]}, true).retryable, false);
});
