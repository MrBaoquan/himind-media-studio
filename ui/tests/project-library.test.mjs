import {test} from 'node:test';
import assert from 'node:assert/strict';
import {libraryLayout, libraryArtifacts} from '../src/utils/project-library.ts';

const video = {artifact_id: 'v2', state: 'current', cover_id: 'c2'};
const latest = {video_id: 'v2', video_path: 'out/a.mp4', cover_path: 'out/a.jpg'};
const project = {workspace_root: 'demo', library_media: {...video, latest_export: latest}};

test('project library: breakpoint widths include gaps, date, menu and title minimum', () => {
  const mode = w => libraryLayout(w, 200, 80, 76).mode;
  assert.deepEqual([523,524,525,679,680,681].map(mode), ['stacked','compact','compact','compact','full','full']);
  assert.equal(libraryLayout(690,246,80,76).mode, 'compact');
  assert.equal(libraryLayout(702,245.5,80,76).mode, 'full');
  assert.equal(libraryLayout(524,246,146,100).mode, 'stacked');
  assert.equal(libraryLayout(720,246,80,76).columns, '68px minmax(0, 1fr) 246px 108px 32px');
});

test('project library: each available command stays reachable once, with its original destination', () => {
  for (const [media, kinds] of [
    [project.library_media, ['file','cover','folder']],
    [{...video,latest_export: {...latest,cover_path: undefined}}, ['file','folder']],
    [video, ['preview','preview-cover']],
    [{...video,cover_id: undefined}, ['preview']],
    [{state: 'empty'}, []],
    [undefined, []],
  ]) {
    const item = {...project, library_media:media};
    const wide = libraryArtifacts(item,true);
    const narrow = libraryArtifacts(item,false);
    assert.deepEqual(wide.inline.map(a=>a.kind),kinds);
    assert.deepEqual(wide.menu,[]);
    assert.deepEqual(narrow.inline,wide.inline.slice(0,1));
    assert.deepEqual([...narrow.inline,...narrow.menu],wide.inline);
  }
  assert.deepEqual(libraryArtifacts(project,false).menu,[
    {kind:'cover',id:'v2',path:'out/a.jpg'}, {kind:'folder',id:'v2',path:'out/a.mp4'},
  ]);
});

test('project library: missing directory and invalid exports never offer stale file commands', () => {
  for (const full of [true,false]) {
    const missing=libraryArtifacts({...project,project_link_state:'missing'},full);
    assert.deepEqual([...missing.inline,...missing.menu],[]);
    for (const changed of [{video_id:'v1'},{video_path:''}]) {
      const result=libraryArtifacts({...project,library_media:{...video, latest_export:{...latest,...changed}}},full);
      assert.equal(result.exported,false);
      assert.deepEqual([...result.inline,...result.menu].map(a=>a.kind),['preview','preview-cover']);
    }
  }
});
