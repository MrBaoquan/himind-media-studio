import assert from 'node:assert/strict';
import test from 'node:test';
import {retryCapacity} from '../src/utils/capability-retry.ts';
import {readFile} from 'node:fs/promises';

test('retries only transient plugin capacity failures and returns the recovered value', async () => {
  let calls = 0;
  const waits = [];
  const result = await retryCapacity(async () => {
    calls += 1;
    if (calls < 3) throw new Error('plugin invocation limit reached');
    return 'timeline-ready';
  }, () => true, {attempts: 3, wait: async (delay) => { waits.push(delay); }});
  assert.equal(result, 'timeline-ready');
  assert.equal(calls, 3);
  assert.deepEqual(waits, [220, 440]);
});

test('retries transient local ledger lock contention', async () => {
  let calls = 0;
  const result = await retryCapacity(async () => {
    calls += 1;
    if (calls === 1) throw new Error('database is locked');
    if (calls === 2) throw new Error('local ledger schema initialization is busy');
    return 'candidates';
  }, () => true, {attempts: 3, wait: async () => undefined});
  assert.equal(result, 'candidates');
  assert.equal(calls, 3);
});

test('does not retry business errors or hidden failures', async () => {
  let calls = 0;
  await assert.rejects(() => retryCapacity(async () => {
    calls += 1;
    throw new Error('timeline not found');
  }, () => true, {wait: async () => undefined}), /timeline not found/);
  assert.equal(calls, 1);
});

test('stops retrying when the panel request is no longer active', async () => {
  let active = true;
  let calls = 0;
  await assert.rejects(() => retryCapacity(async () => {
    calls += 1;
    active = false;
    throw new Error('plugin invocation limit reached');
  }, () => active, {attempts: 3, wait: async () => undefined}), /request cancelled/);
  assert.equal(calls, 1);
});

test('timeline proxy preparation retries transient capacity exhaustion', async () => {
  const source = await readFile(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
  assert.match(source, /retryCapacity\(\(\) => callCapability<any>\('media\.workbench\.timeline\.proxy\.build'/);
  assert.match(source, /attempts: 3/);
  const proxyBlock = source.slice(source.indexOf('async function preparePreview'), source.indexOf('function replaceTimeline'));
  assert.match(proxyBlock, /retryCapacity/);
  assert.match(proxyBlock, /setPreviewError\(message\)/);
});

test('candidate and asset reads retry transient local ledger contention', async () => {
  const source = await readFile(new URL('../src/features/style-library.tsx', import.meta.url), 'utf8');
  assert.match(source, /retryCapacity\([\s\S]*?media\.workbench\.candidate\.list[\s\S]*?attempts: 6/);
  assert.match(source, /retryCapacity\([\s\S]*?media\.workbench\.asset\.list[\s\S]*?attempts: 6/);
  assert.match(source, /候选列表没有读取成功/);
  assert.match(source, /onRetry=\{onRetry\}/);
});
