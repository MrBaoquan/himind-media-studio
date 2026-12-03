import assert from 'node:assert/strict';
import test from 'node:test';
import {storyBeatProductionStatus} from '../src/utils/atelier-story-overview-strip.ts';

test('a beat without shots asks for storyboard before production', () => {
  assert.deepEqual(storyBeatProductionStatus([]), {shotCount: 0, readyCount: 0, label: '待分镜', tone: 'quiet'});
});

test('a beat with shots and no takes is waiting for output', () => {
  assert.deepEqual(storyBeatProductionStatus([{id: 's1'}, {id: 's2'}]), {shotCount: 2, readyCount: 0, label: '待出片', tone: 'attention'});
});

test('partial takes show production in progress', () => {
  assert.deepEqual(storyBeatProductionStatus([{takes: [{path: 'a.mp4'}]}, {takes: []}]), {shotCount: 2, readyCount: 1, label: '制作中', tone: 'progress'});
});

test('all shots with durable take references are ready', () => {
  assert.deepEqual(storyBeatProductionStatus([{takes: [{artifact_id: 'a'}]}, {takes: [{id: 't'}]}]), {shotCount: 2, readyCount: 2, label: '已出片', tone: 'ready'});
});
