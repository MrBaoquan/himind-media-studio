import test from 'node:test';
import assert from 'node:assert/strict';
import {draftStorageKey, parseLocalDraft, canRestoreDraft, createLocalDraft, revertLocalDraftWrite} from '../src/utils/local-draft.ts';

test('recovery isolates workspace, object and section; malformed records cannot restore', () => {
  const key = draftStorageKey('C:\\work', 'project-1', 'timeline');
  assert.equal(key, draftStorageKey('c:/work', 'project-1', 'timeline'));
  assert.notEqual(key, draftStorageKey('c:/work', 'project-2', 'timeline'));
  assert.notEqual(key, draftStorageKey('c:/work', 'project-1', 'script'));
  assert.equal(parseLocalDraft('{broken', key), null);
  assert.equal(parseLocalDraft(JSON.stringify({schema:'himind.local-draft.v1',key:'another',base:'4',savedAt:'now',value:{}}), key), null);
});
test('a newer saved version must not be overwritten by local recovery', () => {
  const key = draftStorageKey('c:/work', 'p', 'timeline');
  const draft = parseLocalDraft(JSON.stringify({schema:'himind.local-draft.v1', key, base:'4', savedAt:'2026-11-12T00:00:00Z', value:{timeline:{revision:4},commands:[{op:'mute'}]}}), key);
  assert.ok(draft);
  assert.equal(canRestoreDraft(draft, '4'), true);
  assert.equal(canRestoreDraft(draft, '5'), false);
  assert.equal(draft.value.commands[0].op, 'mute');
});

test('editing with a pending recovery preserves the newest text and one earlier draft across reopen', () => {
  const key = draftStorageKey('c:/work', 'series-1', 'series');
  const old = createLocalDraft(key, 'r1', {tone: 'older unsaved'}, null, '2026-11-12T00:00:00Z');
  const latest = createLocalDraft(key, 'r2', {tone: 'new local edit'}, old, '2026-11-12T01:00:00Z');
  const reopened = parseLocalDraft(JSON.stringify(latest), key);
  assert.equal(reopened.value.tone, 'new local edit');
  assert.equal(reopened.previous.value.tone, 'older unsaved');
  assert.equal(canRestoreDraft(reopened, 'r2'), true);
  assert.equal(canRestoreDraft(reopened, 'r3'), false);
  const next = createLocalDraft(key, 'r2', {tone: 'next keystroke'}, reopened);
  assert.equal(next.previous.value.tone, 'older unsaved');
  assert.equal(next.previous.previous, undefined);
  assert.equal(createLocalDraft(key, 'r2', {}, {...old, key: 'another'}).previous, undefined);
});

test('undo to the saved timeline removes only its safety copy, preserving recovery and other windows', () => {
  const key = draftStorageKey('c:/work', 'p', 'timeline');
  const values = new Map();
  const storage = {getItem: k => values.get(k) ?? null, setItem: (k,v) => values.set(k,v), removeItem: k => values.delete(k)};
  const old = JSON.stringify(createLocalDraft(key, '3', {commands:[{op:'retime'}]}, null));
  const blade = JSON.stringify(createLocalDraft(key, '3', {commands:[{op:'blade'}]}, null));
  storage.setItem(key, blade);
  assert.equal(revertLocalDraftWrite(storage, {key, written:blade, previous:null}), true);
  assert.equal(storage.getItem(key), null);
  storage.setItem(key, blade);
  assert.equal(revertLocalDraftWrite(storage, {key, written:blade, previous:old}), true);
  assert.deepEqual(parseLocalDraft(storage.getItem(key),key).value.commands, [{op:'retime'}]);
  storage.setItem(key, 'another-window');
  assert.equal(revertLocalDraftWrite(storage, {key, written:blade, previous:old}), false);
  assert.equal(storage.getItem(key), 'another-window');
});
