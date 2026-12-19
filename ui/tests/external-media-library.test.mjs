import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const picker = fs.readFileSync(new URL('../src/features/external-media-library.tsx', import.meta.url), 'utf8');
const libraries = fs.readFileSync(new URL('../src/features/use-media-libraries.ts', import.meta.url), 'utf8');
const timeline = fs.readFileSync(new URL('../src/features/timeline-editor.tsx', import.meta.url), 'utf8');
const mediaPanel = fs.readFileSync(new URL('../src/features/timeline/panels-media-inspector.tsx', import.meta.url), 'utf8');
const canvas = fs.readFileSync(new URL('../src/features/atelier-canvas.tsx', import.meta.url), 'utf8');
const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
const artifactRegister = fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/artifact_register.go', import.meta.url), 'utf8');
const manifest = JSON.parse(fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));

test('external media picker searches and previews shared library assets', () => {
  assert.match(picker, /useMediaLibraries\(!music \|\| online\)/);
  assert.match(libraries, /media-library\.repository\.list/);
  assert.match(picker, /media-library\.asset\.search/);
  assert.match(picker, /media-library\.asset\.preview/);
  assert.match(picker, /library_id: libraryID/);
  assert.match(picker, /scope: isLocal \? 'sources' : 'library'/);
  assert.match(picker, /asset\.tags\?\.includes\(preferredTag\)/);
  assert.match(picker, /kind: selected\.kind/);
  assert.match(picker, /prefer_stream: true/);
});

test('external media becomes a project ProductionAsset with traceable rights metadata', () => {
  assert.match(picker, /media\.workbench\.artifact\.register/);
  assert.match(picker, /artifact_role: 'source'/);
  assert.match(picker, /external_asset_ref/);
  assert.match(picker, /source_library_id: asset\.library_id \|\| \(isLocal \? '' : libraryID\)/);
  assert.match(picker, /source_asset_id: asset\.id/);
  assert.match(picker, /materialization_mode: 'copy'/);
  assert.match(picker, /rights_snapshot_at: new Date\(\)\.toISOString\(\)/);
  assert.match(artifactRegister, /ExternalAssetRef/);
  assert.match(artifactRegister, /item\.SHA256/);
  assert.match(artifactRegister, /MaterializedPath/);
  assert.match(artifactRegister, /deduplicated/);
});

test('timeline apply updates the visible preview before explicit save', () => {
  assert.match(timeline, /timelineRef\.current = result\.timeline;[\s\S]*setTimeline\(result\.timeline\);/);
  assert.match(timeline, /加入\$\{destination\}，保存后保留剪辑/);
});
test('timeline and canvas expose the same media library entry and canonical project identity', () => {
  assert.match(mediaPanel, /timeline-external-library-open/);
  assert.match(timeline, /<ExternalMediaLibraryPicker workspace=\{workspace\} projectId=\{projectId\}/);
  assert.match(timeline, /importedMedia\(artifact as Artifact\)/);
  assert.match(timeline, /!current \? await newTimeline\(artifact, media\) : await insertArtifact\(artifact, undefined, playhead, media\)/);
  assert.match(canvas, /canvas-external-library-open/);
  assert.match(canvas, /<ExternalMediaLibraryPicker workspace=\{workspaceRoot\} projectId=\{projectId\}/);
  assert.match(creative, /projectId=\{asText\(detail\.links\?\.project_id\)\}/);
});

test('manifest grants only the required media library bridge capabilities', () => {
  assert.ok(!manifest.capability_dependencies.includes('media-library.asset.search'));
  assert.ok(!manifest.capability_dependencies.includes('media-library.asset.preview'));
  for (const capability of ['get', 'verify', 'resolve', 'materialize', 'usage.record']) {
    assert.ok(manifest.capability_dependencies.includes(`media-library.asset.${capability}`));
  }
  const view = manifest.contributes.views.find((item) => item.id === 'media-workbench-projects');
  assert.ok(view.external_capabilities.includes('media-library.asset.search'));
  assert.ok(view.external_capabilities.includes('media-library.asset.preview'));
  const register = manifest.capabilities.find((item) => item.id === 'media.workbench.artifact.register');
  assert.ok(register.input_schema.properties.external_asset_ref);
});
