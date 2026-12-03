import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';

test('timeline loading is distinct from a confirmed empty timeline', async () => {
  const source = await readFile(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
  assert.match(source, /const \[timelineLoading, setTimelineLoading\] = useState\(true\)/);
  assert.match(source, /setTimelineLoading\(true\)/);
  assert.match(source, /finally \{\s*setTimelineLoading\(false\)/s);
  assert.match(source, /await retryCapacity\(\(\) => callCapability<any>\('media.workbench.timeline.get'/);
  assert.match(source, /if \(timelineLoading \|\| error\) return/);
  assert.match(source, /timelineLoading \? "正在读取时间轴…" : stageView\.emptyLabel/);
});

