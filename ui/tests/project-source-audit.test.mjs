import assert from 'node:assert/strict';
import test from 'node:test';
import {auditProjectSource} from '../src/utils/project-source-audit.ts';

test('project source audit reports revision drift, missing renderer input and video lineage', () => {
  const audit = auditProjectSource({project: {source_creative_id: 'creative-1', source_creative_revision: 22}, currentCreative: {id: 'creative-1', revision: 44}, latestVideo: {artifact_id: 'a1', lineage: {source_creative_id: 'creative-1', source_creative_revision: 22}}, timeline: {revision: 0}});
  assert.equal(audit.state, 'attention');
  assert.equal(audit.revisionDrift, true);
  assert.equal(audit.rendererInputReady, false);
  assert.equal(audit.latestVideoLineageMatches, true);
  assert.equal(audit.timeline, 'missing');
});

test('project source audit requires exact project and video creative revision', () => {
  const base = {project: {source_creative_id: 'creative-1', source_creative_revision: 44, renderer_input_projection: 'creative.production.data.lyric-cues.v1', renderer_input_data_sha256: 'a'.repeat(64)}, currentCreative: {id: 'creative-1', revision: 44}, latestVideo: {artifact_id: 'a1', lineage: {source_creative_id: 'creative-1', source_creative_revision: 44}}, timeline: {revision: 2}};
  const ready = auditProjectSource(base);
  assert.equal(ready.state, 'ready');
  assert.equal(ready.latestVideoLineageMatches, true);
  assert.equal(ready.timeline, 'ready');
  const wrongRevision = auditProjectSource({...base, latestVideo: {artifact_id: 'a1', lineage: {source_creative_id: 'creative-1', source_creative_revision: 43}}});
  assert.equal(wrongRevision.latestVideoLineageMatches, false);
  assert.equal(wrongRevision.state, 'attention');
});

test('project source audit does not invent a revision when source id is missing', () => {
  const audit = auditProjectSource({project: {}, currentCreative: {revision: 44}, latestVideo: null, timeline: null});
  assert.equal(audit.state, 'blocked');
  assert.equal(audit.projectCreativeRevision, 0);
  assert.equal(audit.revisionDrift, false);
});

test('submitted timeline is reported ready instead of missing', () => {
  const audit = auditProjectSource({
    project: {source_creative_id: 'creative-1', source_creative_revision: 25, renderer_input_projection: 'creative.production.data.science-scene-story.v1', renderer_input_data_sha256: 'a'.repeat(64)},
    currentCreative: {id: 'creative-1', revision: 25},
    latestVideo: {artifact_id: 'a1', lineage: {source_creative_id: 'creative-1', source_creative_revision: 25}},
    timeline: {state: 'ready', revision: 1},
    timelineStatus: 'ready',
  });
  assert.equal(audit.timeline, 'ready');
  assert.equal(audit.state, 'ready');
  assert.equal(audit.checks.find((check) => check.id === 'timeline')?.detail, '已记录 · 第 1 版');
});

test('timeline loading and read failure do not masquerade as missing', () => {
  const base = {
    project: {source_creative_id: 'creative-1', source_creative_revision: 25, renderer_input_projection: 'creative.production.data.science-scene-story.v1', renderer_input_data_sha256: 'a'.repeat(64)},
    currentCreative: {id: 'creative-1', revision: 25},
    latestVideo: {artifact_id: 'a1', lineage: {source_creative_id: 'creative-1', source_creative_revision: 25}},
  };
  const loading = auditProjectSource({...base, timelineStatus: 'loading'});
  assert.equal(loading.state, 'loading');
  assert.equal(loading.timeline, 'loading');
  assert.equal(loading.label, '正在核对来源');
  const failed = auditProjectSource({...base, timelineStatus: 'error'});
  assert.equal(failed.state, 'attention');
  assert.equal(failed.timeline, 'error');
  assert.match(failed.checks.find((check) => check.id === 'timeline')?.detail || '', /读取失败/);
});
