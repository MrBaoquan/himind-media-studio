import assert from 'node:assert/strict';
import test from 'node:test';
import {matchesLibraryQuery, selectedResource} from '../src/utils/library-search.ts';

const style = {id: 'title', pack_id: 'color', version: '2.0', name: '标题', aliases: ['Intro'], tasks: ['开场']};

test('catalog matches all search terms across names, aliases, tasks and versions', () => {
  assert.equal(matchesLibraryQuery(style, ' 标题  INTRO 开场 2.0 '), true);
  assert.equal(matchesLibraryQuery(style, '标题 1.0'), false);
  assert.equal(matchesLibraryQuery(style, '   '), true);
  assert.equal(matchesLibraryQuery({...style, aliases: undefined, tasks: undefined}, 'Intro'), false);
});

test('resource details always use the object from the current result page', () => {
  const old = {id: 'a', path: 'old'};
  const next = {id: 'a', path: 'new'};
  const first = {id: 'b', path: 'other'};
  assert.equal(selectedResource([first, next], old.id), next);
  assert.equal(selectedResource([first], old.id), first);
  assert.equal(selectedResource([], old.id), null);
});
