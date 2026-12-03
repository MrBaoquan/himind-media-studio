import assert from 'node:assert/strict';
import test from 'node:test';
import {timelineStageView} from '../src/utils/timeline-stage.ts';

test('timeline empty state follows the active workspace stage', () => {
  assert.equal(timelineStageView('pro').stageLabel, '剪辑');
  assert.equal(timelineStageView('pro').workspaceTitle, '剪辑工作台');
  assert.equal(timelineStageView('deliver').stageLabel, '导出');
  assert.equal(timelineStageView('deliver').workspaceTitle, '导出与交付');
  assert.match(timelineStageView('deliver').emptyMessage, /没有时间轴/);
});

test('returning from a blocked export moves back to editing', () => {
  assert.equal(timelineStageView('deliver').returnMode, 'pro');
  assert.equal(timelineStageView('easy').returnMode, 'easy');
});