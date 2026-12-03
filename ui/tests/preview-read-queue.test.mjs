import assert from 'node:assert/strict';
import test from 'node:test';
import {createPreviewReadQueue} from '../src/utils/preview-read-queue.ts';

test('limits concurrent preview reads and drains every queued frame', async () => {
  const queue = createPreviewReadQueue(3);
  let active = 0;
  let peak = 0;
  const completed = [];
  await Promise.all(Array.from({length: 12}, (_, index) => queue.run(async () => {
    active += 1;
    peak = Math.max(peak, active);
    await new Promise((resolve) => setTimeout(resolve, 4));
    completed.push(index);
    active -= 1;
  })));
  assert.equal(peak, 3);
  assert.equal(completed.length, 12);
  assert.equal(active, 0);
});

test('a rejected preview read releases its slot for the next frame', async () => {
  const queue = createPreviewReadQueue(1);
  await assert.rejects(() => queue.run(async () => { throw new Error('unavailable'); }), /unavailable/);
  assert.equal(await queue.run(async () => 'ready'), 'ready');
  assert.equal(await queue.idle(), true);
});
