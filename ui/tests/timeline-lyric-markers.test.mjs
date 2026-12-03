import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';

test('timeline canvas renders lyric markers from the timeline projection and seeks on click', async () => {
  const source = await readFile(new URL('../src/features/timeline/canvas.tsx', import.meta.url), 'utf8');
  assert.match(source, /marker\.kind === 'lyric'/);
  assert.match(source, /className=\"timeline-lyric-marker\"/);
  assert.match(source, /onPlayhead\(marker\.frame \?\? 0\)/);
  assert.match(source, /aria-label=\{`跳到歌词/);
});

test('timeline editor overlays project creative lyric cues without changing the saved timeline', async () => {
  const source = await readFile(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
  assert.match(source, /media\.workbench\.project\.get/);
  assert.match(source, /media\.workbench\.creative\.get/);
  assert.match(source, /creative\.production\.data\.lyric_cues/);
  assert.match(source, /timeline=\{renderedTimeline\}/);
  assert.match(source, /markers: \[\.\.\.nonCreativeLyrics, \.\.\.creativeLyricMarkers\]/);
});

test('lyric markers use the creative projection times without changing Timeline business duration', async () => {
  const source = await readFile(new URL('../src/features/timeline/canvas.tsx', import.meta.url), 'utf8');
  const block = source.slice(source.indexOf('const lyricMarkers'), source.indexOf('const primaryId'));
  assert.match(block, /timeline\.markers/);
  assert.doesNotMatch(block, /duration_frames\s*=/);
});

