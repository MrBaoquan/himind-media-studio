import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const review = fs.readFileSync(new URL('../../docs/canvas-beef-parity-maturity.md', import.meta.url), 'utf8');

test('canvas maturity review records the production score and evidence boundary', () => {
  assert.match(review, /综合成熟度 4\.0\/5/);
  assert.match(review, /核心门槛最低 4\.0\/5/);
  assert.match(review, /C3 仍为 3\.4/);
  assert.match(review, /240 节点/);
  assert.match(review, /r8-canvas-performance\.log/);
  assert.match(review, /不宣称功能逐项对齐/);
});

test('BeefTV gap review stays honest about remaining breadth', () => {
  assert.match(review, /尚未覆盖 1000\+ 节点/);
  assert.match(review, /外部 Provider\/Renderer\/Asset Pack/);
  assert.match(review, /BeefTV 仍未做桌面端独立实测/);
  assert.match(review, /AI 短剧/);
});

