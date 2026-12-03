import assert from 'node:assert/strict';
import test from 'node:test';
import {createMediaLibraryReader, deliveryLibraryBlocker} from '../src/utils/media-library.ts';

test('simultaneous library reads share transport, but settled reads are fresh', async () => {
  let calls = 0;
  let resolve;
  const read = createMediaLibraryReader(() => { calls++; return new Promise((done) => { resolve = done; }); });
  const first = read(), second = read();
  assert.equal(first, second);
  await Promise.resolve();
  assert.equal(calls, 1);
  resolve({libraries: [{id: 'lib-1', name: '素材'}]});
  assert.equal((await first)[0].name, '素材');
  const next = read();
  assert.notEqual(first, next);
  await Promise.resolve();
  assert.equal(calls, 2);
  resolve({libraries: []});
  assert.deepEqual(await next, []);
});

test('failure and malformed results release the pending read for recovery', async () => {
  let calls = 0;
  const read = createMediaLibraryReader(async () => {
    calls++;
    if (calls === 1) throw Error('temporary transport failure');
    if (calls === 2) return {};
    return {libraries: [{id: 'recovered', name: '已恢复'}]};
  });
  await assert.rejects(read(), /temporary transport failure/);
  await assert.rejects(read(), /读取不完整/);
  assert.equal((await read())[0].id, 'recovered');
  assert.equal(calls, 3);
});

test('delivery keeps the intended destination explicit when a target cannot be used', () => {
  assert.equal(deliveryLibraryBlocker('', [], 'error'), '');
  assert.match(deliveryLibraryBlocker('saved-target', [], 'error'), /重新读取/);
  assert.match(deliveryLibraryBlocker('saved-target', [], 'ready'), /原目标库/);
  const target = {id: 'saved-target', name: '目标库', root_uri: '', access_mode: 'contribute', state: 'online'};
  assert.equal(deliveryLibraryBlocker(target.id, [target], 'ready'), '');
  assert.match(deliveryLibraryBlocker(target.id, [{...target, access_mode: 'read_only'}], 'ready'), /只读/);
  assert.match(deliveryLibraryBlocker(target.id, [{...target, state: 'offline'}], 'ready'), /离线/);
});
