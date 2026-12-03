import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const review = fs.readFileSync(new URL('../../docs/canvas-beef-parity-maturity.md', import.meta.url), 'utf8');
const evidence = fs.readFileSync(new URL('../../../.himind/long-tasks/20261106-canvas-execution-plane/evidence/r8-beef-parity-review.md', import.meta.url), 'utf8');

test('canvas maturity review records the production score and evidence boundary', () => {
  assert.match(review, /综合成熟度 4\.0\/5/);
  assert.match(review, /核心门槛最低 4\.0\/5/);
  assert.match(review, /C3 仍为 3\.4/);
  assert.match(review, /240 节点/);
  assert.match(review, /r8-canvas-performance\.log/);
  assert.match(review, /不宣称功能逐项对齐/);
});

test('BeefTV gap review stays honest about remaining breadth', () => {
  assert.match(evidence, /综合 4\.0\/5/);
  assert.match(evidence, /C3 仍只有 3\.4/);
  assert.match(evidence, /1000\+ 节点/);
  assert.match(evidence, /外部 Renderer/);
  assert.match(evidence, /不宣称对其运行时质量做过独立实测/);
  assert.match(evidence, /AI 短剧/);
});

