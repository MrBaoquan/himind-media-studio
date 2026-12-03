import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';

test('source manifest diagnostics expose field, problem and next action', async () => {
  const source = await readFile(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
  assert.match(source, /data-source-manifest-issues/);
  assert.match(source, /data-source-manifest-issue=/);
  assert.match(source, /asText\(issue\.path\)/);
  assert.match(source, /asText\(issue\.message\)/);
  assert.match(source, /asText\(issue\.remediation\)/);
});

