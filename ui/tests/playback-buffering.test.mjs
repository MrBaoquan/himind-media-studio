import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const monitor = fs.readFileSync(new URL('../src/features/timeline/program-monitor.tsx', import.meta.url), 'utf8');
const mixer = fs.readFileSync(new URL('../src/features/timeline/audio-mixer.tsx', import.meta.url), 'utf8');
const styles = fs.readFileSync(new URL('../src/styles.css', import.meta.url), 'utf8');

test('program monitor is proxy-first and preloads the next clip', () => {
  assert.match(monitor, /usePreviewBlob\(workspace, proxyPath/);
  assert.match(monitor, /!proxyPath \|\| proxyBlob\.error/);
  assert.match(monitor, /program-monitor-buffer/);
  assert.match(styles, /\.program-monitor-buffer\[data-active="true"\]/);
});

test('audio mixer keeps only current and next clips and throttles level updates', () => {
  assert.match(mixer, /audible && \(inClip \|\| preload\)/);
  assert.match(mixer, /currentIndex \+ 1/);
  assert.match(mixer, /index < sorted\.length/);
  assert.match(mixer, /now - lastUpdate >= 100/);
  assert.match(mixer, /data-preload=/);
});

test('audio preview reads local timeline media before falling back to an artifact ID', () => {
  assert.match(mixer, /const path = mediaRef\?\.uri \|\| ''/);
  assert.match(mixer, /usePreviewBlob\(workspace, path, enabled\)/);
  assert.match(mixer, /useArtifactBlob\(workspace, clip\.media_id, enabled && \(!path \|\| Boolean\(localMedia\.error\)\)\)/);
  assert.match(mixer, /mediaById\.get\(clip\.media_id\)/);
});
