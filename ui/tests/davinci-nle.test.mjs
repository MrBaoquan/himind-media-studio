import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import {davinciRenderSpecification, davinciActionAvailability, davinciProbeFromMcp, nleExchangeMessage, parseMcpTextPayload} from '../src/utils/davinci-nle.ts';

const adapter = fs.readFileSync(new URL('../src/features/nle-bridge.ts', import.meta.url), 'utf8');
const manifest = JSON.parse(fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));
const timelineEditor = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
const panel = fs.readFileSync(new URL('../src/features/davinci-panel.tsx', import.meta.url), 'utf8');

test('parses official MCP text payloads without treating wrapped JSON as UI text', () => {
  const payload = parseMcpTextPayload({content: [{type: 'text', text: '{"running":true,"version":"21.2"}'}]});
  assert.deepEqual(payload, {running: true, version: '21.2'});
  assert.equal(parseMcpTextPayload({content: [{type: 'text', text: 'not-json'}]}), null);
});

test('turns exchange codes into actionable product copy', () => {
  assert.match(nleExchangeMessage('OTIO_EFFECTS_IGNORED'), /特效/);
  assert.match(nleExchangeMessage('MEDIA_RIGHTS_UNSPECIFIED: aerial-tower'), /aerial-tower/);
  assert.match(nleExchangeMessage('REVISION_CONFLICT: expected 3, current 4'), /重新准备/);
});

test('maps Resolve status to an explicit availability state', () => {
  const running = davinciProbeFromMcp({content: [{type: 'text', text: '{"running":true,"version":"21.2"}'}]});
  assert.equal(running.available, true);
  assert.equal(running.running, true);
  assert.equal(running.version, '21.2');
  const stopped = davinciProbeFromMcp({content: [{type: 'text', text: '{"running":false,"version":"21.2"}'}]});
  assert.equal(stopped.available, true);
  assert.equal(stopped.running, false);
  assert.match(stopped.error, /未运行/);
});

test('application adapter uses only official safe MCP status and the project handoff capability', () => {
  assert.match(adapter, /mcp\.davinci_resolve\.get_resolve_status/);
  assert.match(adapter, /media\.workbench\.nle\.handoff\.prepare/);
  assert.doesNotMatch(adapter, /run_script_unsafe/);
  assert.match(adapter, /adapter: 'davinci-resolve'/);
});

test('manifest exposes only selected DaVinci tools and no unsafe script bridge', () => {
  const view = manifest.contributes.views.find((item) => item.id === 'media-workbench-projects');
  for (const id of ['get_resolve_status', 'run_script', 'get_image', 'get_thumbnails', 'describe_grade']) {
    assert.ok(view.external_capabilities.includes(`mcp.davinci_resolve.${id}`), `missing ${id}`);
  }
  assert.ok(!view.external_capabilities.some((id) => id.includes('run_script_unsafe')));
  assert.ok(!view.external_capabilities.some((id) => id.includes('install_extras_package')));
  const capability = manifest.capabilities.find((item) => item.id === 'media.workbench.nle.handoff.prepare');
  assert.ok(capability);
  assert.equal(capability.input_schema.properties.adapter.enum[0], 'davinci-resolve');
  const qa = manifest.capabilities.find((item) => item.id === 'media.workbench.nle.qa.record');
  assert.ok(qa);
  assert.deepEqual(qa.input_schema.properties.frame_mime.enum, ['image/jpeg', 'image/png', 'image/webp']);
  assert.ok(qa.input_schema.required.includes('expected_timeline_sha256'));
});
test('timeline exposes one DaVinci handoff entry with explicit saved/offline gating', () => {
  assert.match(timelineEditor, /data-testid="timeline-davinci-open"/);
  assert.match(timelineEditor, /<DavinciHandoffPanel/);
  assert.match(panel, /probeDavinciResolve/);
  assert.match(panel, /prepareDavinciHandoff/);
  assert.match(panel, /data-testid="davinci-prepare-handoff"/);
  assert.match(panel, /data-testid="davinci-send-resolve"/);
  assert.match(panel, /data-testid="davinci-render-start"/);
  assert.match(panel, /data-testid="davinci-adopt-library"/);
  assert.match(panel, /data-testid="davinci-roundtrip-import"/);
  assert.match(adapter, /roundtripDavinciTimeline/);
  assert.match(adapter, /media\.workbench\.nle\.roundtrip\.apply/);
  assert.match(adapter, /captureDavinciQA/);
  assert.match(adapter, /mcp\.davinci_resolve\.get_thumbnails/);
  assert.match(adapter, /mcp\.davinci_resolve\.get_image/);
  assert.match(adapter, /mcp\.davinci_resolve\.describe_grade/);
  assert.match(adapter, /media\.workbench\.nle\.qa\.record/);
  assert.match(panel, /data-testid="davinci-qa-capture"/);
  assert.match(panel, /data-testid="davinci-render-cancel"/);
  assert.match(adapter, /cancelDavinciRender/);
  assert.match(adapter, /DAVINCI_CANCEL_SCRIPT_VERSION/);
  assert.match(adapter, /StopRendering/);
  assert.match(panel, /media-library\.asset\.adopt/);
  assert.match(panel, /media\.workbench\.artifact\.register/);
  assert.match(adapter, /DAVINCI_RENDER_SCRIPT_VERSION/);
  assert.match(panel, /data-testid="davinci-prepare-handoff" disabled=\{!actions.prepare\}/);
  assert.match(panel, /data-testid="davinci-send-resolve" disabled=\{!actions.send\}/);
  assert.match(panel, /role="dialog"/);
  assert.match(panel, /aria-modal="true"/);
  assert.match(adapter, /sendHandoffToDavinci/);
  assert.match(adapter, /DAVINCI_SEND_SCRIPT_VERSION/);
  assert.match(adapter, /mcp\.davinci_resolve\.run_script/);
  assert.match(adapter, /PROJECT_EXISTS/);
  assert.match(adapter, /PROJECT_EXISTS_NOT_CURRENT/);
  assert.match(panel, /sendResult\?\.state === 'existing'/);
  assert.match(adapter, /bytes\.fromhex/);
  assert.match(adapter, /IMPORT_TIMEOUT_UNVERIFIED/);
  assert.match(adapter, /ImportTimelineFromFile/);
});

const ready = {busy: false, dirty: false, online: true, revision: 7,
  handoff: {state: 'ready', timeline_revision: 7}, sent: false, artifact: true, library: true};

test('offline preparation remains local while Resolve operations require a live connection', () => {
  const offline = davinciActionAvailability({...ready, online: false, sent: true});
  assert.equal(offline.prepare, true);
  for (const op of ['send', 'render', 'qa', 'roundtrip']) assert.equal(offline[op], false, op);
  assert.equal(offline.adopt, true);
  assert.equal(davinciActionAvailability(ready).send, true);
  const sent = davinciActionAvailability({...ready, sent: true});
  assert.equal(sent.send, false);
  for (const op of ['render', 'qa', 'roundtrip']) assert.equal(sent[op], true, op);
});

test('an in-flight handoff operation excludes every competing operation', () => {
  for (const sent of [false, true]) {
    const result = davinciActionAvailability({...ready, busy: true, sent});
    for (const op of ['prepare', 'send', 'render', 'qa', 'roundtrip', 'adopt']) assert.equal(result[op], false, op);
  }
});

test('unsaved or changed timelines cannot send, render or overwrite with an old roundtrip', () => {
  for (const state of [{dirty: true}, {revision: 8}, {revision: 6}]) {
    const result = davinciActionAvailability({...ready, ...state, sent: true});
    for (const op of ['send', 'render', 'qa', 'roundtrip']) assert.equal(result[op], false, op);
    assert.equal(result.prepare, !state.dirty);
    assert.equal(result.adopt, true, 'an existing output can still be adopted');
  }
  assert.equal(davinciActionAvailability({...ready, revision: 8}).stale, true);
  assert.equal(davinciActionAvailability(ready).stale, false);
});

test('missing or blocked packages and missing adoption destinations stay unavailable', () => {
  for (const handoff of [null, {state: 'blocked', timeline_revision: 7}]) {
    const result = davinciActionAvailability({...ready, handoff, sent: true});
    assert.equal(result.prepare, true);
    for (const op of ['send', 'render', 'qa', 'roundtrip']) assert.equal(result[op], false, op);
  }
  assert.equal(davinciActionAvailability({...ready, artifact: false}).adopt, false);
  assert.equal(davinciActionAvailability({...ready, library: false}).adopt, false);
});

test('Resolve render specification preserves fractional rates and the saved canvas', () => {
  for (const [num, den, fps] of [[30000, 1001, 29.97002997002997], [24000, 1001, 23.976023976023978], [60000, 1001, 59.94005994005994], [50, 1, 50]]) {
    const result = davinciRenderSpecification({canvas: {width: 320, height: 180}, timebase: {num, den}});
    assert.equal(result.width, 320);
    assert.equal(result.height, 180);
    assert.equal(result.frameRate, fps);
    assert.ok(Math.abs(result.frameRate * den - num) < 0.000001);
    assert.ok(result.frameRateLabel.includes(den === 1 ? '50fps' : `${num}/${den}`));
  }
});

test('invalid Resolve output specifications are rejected without silently substituting 4K/50fps', () => {
  for (const value of [0, -1, 1.5, NaN, Infinity, Number.MAX_SAFE_INTEGER + 1]) {
    for (const key of ['width', 'height', 'num', 'den']) {
      const input = {canvas: {width: 1920, height: 1080}, timebase: {num: 30000, den: 1001}};
      input[['width', 'height'].includes(key) ? 'canvas' : 'timebase'][key] = value;
      assert.equal(davinciRenderSpecification(input), null, key + ': ' + value);
    }
  }
});

test('a failed integrity check blocks Resolve actions but permits offline recheck and reprepare', () => {
  const result = davinciActionAvailability({...ready, sent: true, invalid: true});
  for (const op of ['send', 'render', 'qa', 'roundtrip']) assert.equal(result[op], false, op);
  assert.equal(result.validate, true);
  assert.equal(result.prepare, true);
  assert.equal(davinciActionAvailability({...ready, online: false}).validate, true);
  assert.equal(davinciActionAvailability({...ready, busy: true}).validate, false);
  assert.equal(davinciActionAvailability({...ready, dirty: true}).validate, false);
  assert.equal(davinciActionAvailability({...ready, revision: 9}).validate, false);
  assert.equal(davinciActionAvailability({...ready, handoff: null}).validate, false);
  assert.match(nleExchangeMessage('HANDOFF_MANIFEST_CHANGED'), /清单.*变化/);
  assert.match(nleExchangeMessage('HANDOFF_FILE_CHANGED: fcpxml'), /交换文件.*变化/);
});
