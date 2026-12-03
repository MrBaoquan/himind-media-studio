import assert from 'node:assert/strict';
import test from 'node:test';
import {resolveEditorLeave} from '../src/utils/navigation-decision.ts';

function session(patch = {}) {
  return {label: 'test', dirty: true, busy: false, save: async () => true, discard() { throw Error('unexpected discard'); }, ...patch};
}
test('cancel and in-flight editing keep the session without invoking save/discard', async () => {
  const neverSave = () => { throw Error('unexpected save'); };
  assert.equal(await resolveEditorLeave(session({save: neverSave}), 'cancel'), false);
  assert.equal(await resolveEditorLeave(session({busy: true, save: neverSave}), 'save'), false);
  assert.equal(await resolveEditorLeave(session({busy: true}), 'discard'), false);
});
test('navigation waits for persistence and respects a failed save', async () => {
  let finish, navigated = false;
  const leaving = resolveEditorLeave(session({save: () => new Promise((resolve) => { finish = resolve; })}), 'save').then((ok) => { if (ok) navigated = true; });
  await Promise.resolve();
  assert.equal(navigated, false);
  finish(false);
  await leaving;
  assert.equal(navigated, false);
  assert.equal(await resolveEditorLeave(session(), 'save'), true);
});
test('discard resets a dirty session exactly once; clean sessions need no save', async () => {
  let discarded = 0;
  assert.equal(await resolveEditorLeave(session({discard() { discarded++; }}), 'discard'), true);
  assert.equal(discarded, 1);
  assert.equal(await resolveEditorLeave(session({dirty: false, save() { throw Error('unexpected save'); }}), 'save'), true);
});
