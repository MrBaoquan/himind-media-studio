import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const timeline = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
const projectTree = fs.readFileSync(new URL('../src/features/project-tree.tsx', import.meta.url), 'utf8');
const coverDock = fs.readFileSync(new URL('../src/features/cover-dock.tsx', import.meta.url), 'utf8');
const progress = fs.readFileSync(new URL('../src/features/timeline/delivery-progress.tsx', import.meta.url), 'utf8');
const review = fs.readFileSync(new URL('../src/features/review.tsx', import.meta.url), 'utf8');
const projectLibrary = fs.readFileSync(new URL('../src/features/project-library.tsx', import.meta.url), 'utf8');
const manifest = fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8');
const manifestJson = JSON.parse(manifest);

test('delivery export shows the project destination and offers an explicit retained version', () => {
  assert.match(timeline, /himind\.workbench\.delivery\.media-library-id/);
  assert.match(timeline, /data-testid="timeline-delivery-directory"/);
  assert.match(timeline, /data-testid="timeline-delivery-keep-version"/);
  assert.match(timeline, /keepDeliveryVersion, setKeepDeliveryVersion\] = useState\(false\)/);
  assert.match(timeline, /media\.workbench\.delivery\.plan/);
  assert.match(timeline, /replaces: directoryPlan\.plan\.previous_batch_id/);
  assert.match(timeline, /openDeliveryFile\(video\.artifact_id, result\.published_path, 'folder'\)/);
  assert.match(timeline, /data-testid="timeline-delivery-media-library"/);
  assert.match(timeline, /media\.workbench\.delivery\.publish/);
  assert.match(timeline, /useMediaLibraries\(active && mode === 'deliver'\)/);
  assert.match(progress, /timeline-delivery-published/);
  assert.match(progress, /timeline-delivery-partial/);
  assert.match(progress, /value=\{progress\}/);
  assert.match(timeline, /onClick=\{\(\) => void startDelivery\(\)\}/);
  assert.match(timeline, /导出视频和封面/);
  assert.match(timeline, /renderTimeline\('independent'\).*另存独立视频版本/);
  assert.match(manifest, /media\.workbench\.delivery\.publish/);
  assert.match(manifest, /media-library\.asset\.adopt/);
  assert.match(manifest, /artifact_role/);
  assert.match(projectTree, /isSourceVideo/);
  assert.match(manifest, /com\.himind\.media-library/);
  const view = manifestJson.contributes.views.find((item) => item.id === 'media-workbench-projects');
  assert.ok(view.external_capabilities.includes('media-library.repository.list'));
  assert.ok(!manifestJson.capability_dependencies.includes('media-library.repository.list'));
  assert.ok(manifestJson.capability_dependencies.includes('media-library.asset.adopt'));
  assert.equal(manifestJson.capabilities.find((item) => item.id === 'media.workbench.render.start')?.timeout_seconds, 1800);
});

test('cover workbench is project-bound, offers neutral and legacy templates and binds to video', () => {
  assert.match(coverDock, /media\.workbench\.cover\.context/);
  assert.match(coverDock, /media\.toolkit\.frames\.extract/);
  assert.match(coverDock, /media\.cover\.layout\.render/);
  assert.match(coverDock, /artifact_role: 'cover'/);
  assert.match(coverDock, /media\.cover\.template\.list/);
  assert.match(coverDock, /void confirmCover\(\)/);
  assert.match(coverDock, /result\?\.cover_draft/);
  assert.match(coverDock, /onChoose=\{\(timeMs, still\)/);
  assert.match(coverDock, /aria-label="封面画布"/);
  assert.match(coverDock, /neutral-title-v1/);
  assert.match(coverDock, /parseConfirmedCoverCopy/);
  assert.match(coverDock, /已确认 cover-copy\.v1/);
  assert.match(coverDock, /CoverDraftCard/);
  assert.match(review, /CoverDraftCard/);
  assert.match(timeline, /cover_artifact_id/);
  assert.match(timeline, /同时导出封面/);
  assert.match(timeline, /video_only: !cover/);
  assert.match(timeline, /onRegistered=\{completeDelivery\}/);
  assert.match(coverDock, /确认封面并完成导出/);
  for (const source of [progress, projectLibrary]) {
    assert.match(source, /打开视频/);
    assert.match(source, /打开封面/);
  }
  assert.match(manifest, /media\.workbench\.cover\.context/);
  assert.match(manifest, /media\.workbench\.cover\.draft\.save/);
  assert.match(manifest, /cover_artifact_id/);
  assert.ok(manifestJson.capability_dependencies.includes('media.cover.*'));
  assert.ok(manifestJson.capability_dependencies.includes('media.toolkit.*'));
  const artifactSchema = manifestJson.capabilities.find((item) => item.id === 'media.workbench.artifact.register')?.input_schema?.properties;
  assert.ok(artifactSchema?.cover);
  assert.ok(artifactSchema?.artifact_role?.enum?.includes('cover'));
});
