import assert from 'node:assert/strict';
import test from 'node:test';
import {MEDIA_FACT_LENSES, mediaFactIdentity, mediaFactIssueSummary, mediaFactLensView, mediaFactStateLabel, parseMediaFactLens} from '../src/features/media-facts.ts';

const graph = {
  schema: 'himind.media-fact-graph.v1',
  state: 'attention',
  read_only: true,
  project_id: '90-fddf33c6',
  creative_id: 'creative-1792596687745699400',
  project: {id: '90-fddf33c6', name: '统一事实夹具', revision: 5, mode: 'code', renderer: 'browser-code'},
  creative: {id: 'creative-1792596687745699400', revision: 358},
  assets: [{id: 'asset-1'}, {id: 'asset-2'}],
  shots: [{id: 'shot01', selected_take_id: 'take01'}, {id: 'shot02', selected_take_id: 'take02'}],
  takes: [{id: 'take01'}, {id: 'take02'}],
  timeline: {state: 'ready', id: 'timeline-90-fddf33c6', revision: 2, clip_count: 29, media_count: 28, source_shot_ids: ['shot01', 'shot02'], source_take_ids: ['take01', 'take02']},
  qa: [{id: 'take01:qa'}, {id: 'take02:qa'}],
  deliveries: [{id: 'delivery-1'}],
  mode_lenses: MEDIA_FACT_LENSES.map((item) => ({id: item.id, label: item.label, available: true, shared_objects: ['project'], counts: {}})),
  counts: {assets: 2, shots: 2, takes: 2, qa: 2, deliveries: 1, timeline_clips: 29},
  issues: [
    {code: 'PROJECT_CREATIVE_SNAPSHOT_STALE', severity: 'warning', scope: 'project', object_id: '90-fddf33c6', message: '项目固定旧版本', remediation: '确认后重建'},
  ],
};

test('media facts keep one shared identity across the three mode lenses', () => {
  assert.equal(parseMediaFactLens('source_cut'), 'source_cut');
  assert.equal(parseMediaFactLens('unknown'), 'short_drama');
  assert.equal(mediaFactStateLabel(graph), '需核对');
  assert.match(mediaFactIdentity(graph), /项目 r5/);
  assert.match(mediaFactIdentity(graph), /创作稿 r358/);
  assert.match(mediaFactIdentity(graph), /时间线 r2/);
  const before = JSON.stringify(graph);
  const drama = mediaFactLensView(graph, 'short_drama');
  const edit = mediaFactLensView(graph, 'source_cut');
  const code = mediaFactLensView(graph, 'code_animation');
  assert.equal(JSON.stringify(graph), before, 'lens projection must not mutate shared facts');
  assert.equal(drama.metrics[0].value, '2');
  assert.equal(edit.metrics[0].value, '29');
  assert.equal(code.references[0].value, 'browser-code');
  assert.equal(mediaFactIssueSummary(graph), '0 个阻断 · 1 个需核对');
});
