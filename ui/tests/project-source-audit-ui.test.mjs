import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';

test('project source audit renders concrete facts and reads Timeline through the domain capability', async () => {
  const source = await readFile(new URL('../src/features/inspector.tsx', import.meta.url), 'utf8');
  assert.match(source, /data-project-source-check-state=\{check\.state\}/);
  assert.match(source, /\{check\.detail\}/);
  assert.match(source, /media\.workbench\.timeline\.get/);
  assert.match(source, /timelineStatus/);
});

test('Timeline retry is gated by the read-error state', async () => {
  const source = await readFile(new URL('../src/features/inspector.tsx', import.meta.url), 'utf8');
  assert.match(source, /sourceAudit\.timeline === 'error'/);
  assert.match(source, /data-timeline-retry/);
  assert.match(source, />重试读取<\/button>/);
  assert.doesNotMatch(source, /sourceAudit\.timeline === 'missing'[^]*data-timeline-retry/);
});
