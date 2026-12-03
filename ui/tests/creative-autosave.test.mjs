import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');

test('dirty canvas layouts auto-save after idle and keep explicit save fallback', () => {
  assert.match(creative, /activeTab !== 'atelier' \|\| !dirty \|\| busy \|\| loading/);
  assert.match(creative, /window\.setTimeout\(\(\) => \{[\s\S]*?saveSection\(\{automatic: true\}\)[\s\S]*?\}, 1800\)/);
  assert.match(creative, /画布已自动保存为第 \$\{result\.creative\.revision\} 版/);
  assert.match(creative, /onSave=\{\(\) => void saveSection\(\)\}/);
  assert.match(creative, /absorbCreative\(result\.creative\);\s*setDirty\(false\);/);
});