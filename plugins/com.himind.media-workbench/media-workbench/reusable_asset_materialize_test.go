package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func materializeReusableAssetFixture(t *testing.T, root string, sourceRef string) (reusableAsset, string) {
	t.Helper()
	asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, sourceRef)
	if result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any); result["state"] != "bound" {
		t.Fatalf("payload binding failed: %#v", result)
	}
	addReusableAssetTargetProject(t, root, "project-2")
	return asset, packagePath
}

func TestReusableAssetMaterializeRecordsProjectScopedPayload(t *testing.T) {
	root := t.TempDir()
	asset, _ := materializeReusableAssetFixture(t, root, "")
	result, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "materialized" || payload["materialized_path"] != filepath.ToSlash(filepath.Join(metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version)) {
		t.Fatalf("unexpected materialization result: %#v", payload)
	}
	target := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version)
	if !fileExists(filepath.Join(target, "resources", "template", "render.mjs")) || !fileExists(filepath.Join(target, "use.json")) {
		t.Fatalf("materialization did not copy the selected resource and provenance record: %s", target)
	}
	uses, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	usesPayload := uses.(map[string]any)
	if usesPayload["total"] != 1 || len(usesPayload["items"].([]any)) != 1 || usesPayload["items"].([]any)[0].(map[string]any)["state"] != "verified" {
		t.Fatalf("project use listing must verify the materialized payload: %#v", usesPayload)
	}
}

func TestDataChartReelReusableAssetEndToEnd(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := toolPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	root := t.TempDir()
	pack, ok := findAssetPack(root, "data-chart-reel", "1.0.0")
	if !ok || pack.Source != "repository" {
		t.Fatalf("expected repository data-chart-reel@1.0.0, got pack=%#v found=%t", pack, ok)
	}
	if validation := validateAssetPack(pack); validation["valid"] != true {
		t.Fatalf("repository data-chart-reel pack contract failed: %#v", validation)
	}
	previewPath := filepath.Join(pack.Path, "preview", "sheet.jpg")
	if !fileExists(previewPath) || !fileExists(filepath.Join(pack.Path, "template", "render.mjs")) {
		t.Fatalf("data-chart-reel smoke preview or render entry is missing under %s", pack.Path)
	}

	projectItem := project{
		ID: "project-r111-data-chart", Name: "R111 data chart production sample",
		Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now(), Revision: 1,
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)

	const expectedSourceSHA256 = "3817676ea31498f0ec79049920577204cac6570da6d5394e0bd5ae9c0447a438"
	sourceVideo, err := filepath.Abs(filepath.Join("testdata", "data-chart-reel-r59-output.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	sourceSHA256, err := fileSHA256(sourceVideo)
	if err != nil {
		t.Fatal(err)
	}
	if sourceSHA256 != expectedSourceSHA256 {
		t.Fatalf("R59 production fixture changed: got %s want %s", sourceSHA256, expectedSourceSHA256)
	}
	registered, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, Path: sourceVideo,
		ArtifactID: "video-artifact-1793209969825145100", Renderer: "browser-code",
	})
	if rpcErr != nil {
		t.Fatalf("production artifact registration returned RPC error: %v", rpcErr)
	}
	artifactItem := registered.(map[string]any)["artifact"].(artifact)
	if artifactItem.SHA256 != expectedSourceSHA256 || !artifactItem.Ready {
		t.Fatalf("registered production artifact lost its source digest or ready state: %#v", artifactItem)
	}
	visualResult, rpcErr := qualityVisual(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, VideoPath: artifactItem.Path, Times: "1.5,5,8.5",
	})
	if rpcErr != nil {
		t.Fatalf("production video QA returned RPC error: %v", rpcErr)
	}
	visual := visualResult.(visualReport)
	if !visual.OK || visual.Metrics["frames"] != 300 || visual.Metrics["width"] != 1080 || visual.Metrics["height"] != 1920 {
		t.Fatalf("real production output did not pass the current visual QA contract: %#v", visual)
	}
	qaEvidence := map[string]any{
		"schema": "himind.visual-qa-evidence.v1", "passed": visual.OK,
		"artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256,
		"metrics": visual.Metrics, "checks": visual.Checks, "warnings": visual.Warnings,
	}
	qaPayload, err := json.Marshal(qaEvidence)
	if err != nil {
		t.Fatal(err)
	}
	var normalizedQAEvidence map[string]any
	if err := json.Unmarshal(qaPayload, &normalizedQAEvidence); err != nil {
		t.Fatal(err)
	}
	qaEvidence = normalizedQAEvidence

	catalogResult, rpcErr := timelineMediaCatalogCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID})
	if rpcErr != nil {
		t.Fatalf("production artifact catalog returned RPC error: %v", rpcErr)
	}
	catalog := catalogResult.(map[string]any)
	mediaItems := catalog["items"].([]timelineMediaRef)
	if len(mediaItems) != 1 || mediaItems[0].ID != artifactItem.ID || mediaItems[0].SHA256 != artifactItem.SHA256 {
		t.Fatalf("timeline catalog did not preserve the verified output identity: %#v", catalog)
	}
	media := mediaItems[0]
	frames := media.DurationFrames
	fps := int(parseRate(media.FPS))
	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: fps, Den: 1},
		DurationFrames: frames, Canvas: timelineCanvas{Width: media.Width, Height: media.Height},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Name: "成片", Clips: []timelineClip{{
			ID: "clip-r111-data-chart", MediaID: media.ID, TrackID: "V1", StartFrame: 0,
			DurationFrames: frames, SourceOutFrame: frames, Speed: 1,
		}}}}, Media: []timelineMediaRef{media},
	}
	savedTimeline, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, Timeline: timeline})
	if rpcErr != nil || savedTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("production Timeline save failed: result=%#v err=%v", savedTimeline, rpcErr)
	}
	readTimeline, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID})
	if rpcErr != nil || readTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("production Timeline readback failed: result=%#v err=%v", readTimeline, rpcErr)
	}
	verifiedTimeline := readTimeline.(map[string]any)["timeline"].(timelineDoc)
	if verifiedTimeline.Revision != 1 || verifiedTimeline.Tracks[0].Clips[0].MediaID != artifactItem.ID {
		t.Fatalf("Timeline readback lost the generated artifact link: %#v", verifiedTimeline)
	}
	timelineSHA256, err := fileSHA256(timelineStorePath(root, projectItem.ID))
	if err != nil {
		t.Fatal(err)
	}
	previewSHA256, err := fileSHA256(previewPath)
	if err != nil {
		t.Fatal(err)
	}
	entryPath := filepath.Join(pack.Path, "template", "render.mjs")
	entrySHA256, err := fileSHA256(entryPath)
	if err != nil {
		t.Fatal(err)
	}
	candidateResult, rpcErr := candidateSave(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack",
		Changes: map[string]any{
			"asset_pack_id": pack.ID, "asset_pack_version": pack.Version,
			"resource_ids": []any{"template"}, "runtime": "browser-code",
			"render_job_id": "render-1793209969825145100", "output_artifact_id": artifactItem.ID,
			"output_artifact_sha256": artifactItem.SHA256, "timeline_revision": verifiedTimeline.Revision,
			"synthetic_data": true,
		},
		Evidence: []any{
			map[string]any{"kind": "asset-pack-manifest", "pack_id": pack.ID, "version": pack.Version, "source": pack.Source, "license": pack.License},
			map[string]any{"kind": "smoke-preview", "path": "preview/sheet.jpg", "sha256": previewSHA256},
			map[string]any{"kind": "render-entry", "path": "template/render.mjs", "sha256": entrySHA256},
			map[string]any{"kind": "video-artifact", "render_job_id": "render-1793209969825145100", "artifact_id": artifactItem.ID, "sha256": artifactItem.SHA256},
			map[string]any{"kind": "visual-qa", "artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256, "report": qaEvidence},
			map[string]any{"kind": "timeline", "project_id": projectItem.ID, "revision": verifiedTimeline.Revision, "sha256": timelineSHA256, "media_id": artifactItem.ID, "clip_id": "clip-r111-data-chart"},
		},
	})
	if rpcErr != nil {
		t.Fatalf("candidate save returned RPC error: %v", rpcErr)
	}
	candidate := candidateResult.(map[string]any)["candidate"].(candidate)
	promoted, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: candidate.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "MIT", "approved_by": "user", "rights_basis": "creator_owned",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          qaEvidence,
			"contract":    map[string]any{"schema": "himind.asset-pack.v1", "pack_id": pack.ID, "version": pack.Version},
		},
	})
	if rpcErr != nil {
		t.Fatalf("candidate promotion returned RPC error: %v", rpcErr)
	}
	promotePayload := promoted.(map[string]any)
	if promotePayload["state"] != "promoted" {
		t.Fatalf("data-chart-reel candidate was not promoted: %#v", promotePayload)
	}
	asset := promotePayload["asset"].(reusableAsset)
	promotedAssetPath, err := reusableAssetFile(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	var persistedAsset reusableAsset
	if err := readJSON(promotedAssetPath, &persistedAsset); err != nil {
		t.Fatal(err)
	}
	if digest := reusableAssetDigest(persistedAsset); digest != persistedAsset.SHA256 {
		t.Fatalf("promoted asset digest changed on JSON readback: returned=%s persisted=%s recomputed=%s", asset.SHA256, persistedAsset.SHA256, digest)
	}
	contract := asMap(asset.Contract)
	if asString(contract["schema"]) != "himind.asset-pack.v1" || asString(contract["pack_id"]) != pack.ID || asString(contract["version"]) != pack.Version {
		t.Fatalf("promoted asset must retain the exact data-chart-reel pack contract: %#v", asset.Contract)
	}
	if asset.CandidateID != candidate.ID || len(asset.Evidence) != len(candidate.Evidence) || asString(asset.QA["artifact_id"]) != artifactItem.ID || asString(asset.QA["artifact_sha256"]) != artifactItem.SHA256 || asset.QA["passed"] != true {
		t.Fatalf("promoted asset lost the candidate, generated output, or actual QA lineage: candidate=%s evidence=%#v qa=%#v", asset.CandidateID, asset.Evidence, asset.QA)
	}
	var artifactEvidence, qaReportEvidence, timelineEvidence map[string]any
	for _, raw := range asset.Evidence {
		evidence := asMap(raw)
		switch asString(evidence["kind"]) {
		case "video-artifact":
			artifactEvidence = evidence
		case "visual-qa":
			qaReportEvidence = evidence
		case "timeline":
			timelineEvidence = evidence
		}
	}
	if asString(artifactEvidence["artifact_id"]) != artifactItem.ID || asString(artifactEvidence["sha256"]) != artifactItem.SHA256 || asString(artifactEvidence["render_job_id"]) != "render-1793209969825145100" {
		t.Fatalf("promoted asset lost the source render identity: %#v", artifactEvidence)
	}
	if asString(qaReportEvidence["artifact_id"]) != artifactItem.ID || asString(qaReportEvidence["artifact_sha256"]) != artifactItem.SHA256 || asMap(qaReportEvidence["report"])["passed"] != true {
		t.Fatalf("promoted asset QA is not bound to the generated artifact: %#v", qaReportEvidence)
	}
	if asString(timelineEvidence["media_id"]) != artifactItem.ID || asInt(timelineEvidence["revision"]) != verifiedTimeline.Revision || timelineEvidence["sha256"] != timelineSHA256 {
		t.Fatalf("promoted asset lost the read-back Timeline lineage: %#v", timelineEvidence)
	}
	assetPermissions := asMap(asset.Rights["permissions"])
	if asset.Rights["basis"] != "creator_owned" || asString(assetPermissions[sourcePermissionCrossProject]) != "allowed" {
		t.Fatalf("promotion must retain explicit creator-owned and cross-project scope: %#v", asset.Rights)
	}
	if assetPermissions[sourcePermissionPublicOutput] != "unknown" || assetPermissions[sourcePermissionRedistribution] != "unknown" {
		t.Fatalf("cross-project reuse must not infer public-output or redistribution rights: %#v", asset.Rights)
	}

	addReusableAssetTargetProject(t, root, "project-2")
	packaged, packageErr := assetPackPackage(requestInput{
		WorkspaceRoot: root, PackID: pack.ID, Version: pack.Version,
		Output: filepath.ToSlash(filepath.Join("dist", pack.ID+"-"+pack.Version+".hmpack")),
	})
	if packageErr != nil {
		t.Fatalf("data-chart-reel packaging returned RPC error: %v", packageErr)
	}
	packagePayload := packaged.(map[string]any)
	if packagePayload["valid"] != true || packagePayload["state"] != "packaged" {
		t.Fatalf("data-chart-reel package was not created: %#v", packagePayload)
	}
	packagePath := packagePayload["package_path"].(string)
	packageSHA256 := packagePayload["package_sha256"].(string)

	bound := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any)
	if bound["state"] != "bound" {
		t.Fatalf("data-chart-reel template binding failed: %#v", bound)
	}
	resolved, resolveErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2",
	})
	if resolveErr != nil {
		t.Fatalf("cross-project reusable asset resolution returned RPC error: %v", resolveErr)
	}
	resolvePayload := resolved.(map[string]any)
	if resolvePayload["state"] != "resolved" || resolvePayload["scope"] != "cross_project" || resolvePayload["payload_state"] != "package_available" {
		t.Fatalf("cross-project resolution failed or inferred materialization: %#v", resolvePayload)
	}

	materialized, materializeErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	})
	if materializeErr != nil || materialized.(map[string]any)["state"] != "materialized" {
		t.Fatalf("data-chart-reel template materialization failed: result=%#v err=%v", materialized, materializeErr)
	}
	uses, usesErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
	if usesErr != nil {
		t.Fatalf("project reusable asset query returned RPC error: %v", usesErr)
	}
	usesPayload := uses.(map[string]any)
	items := usesPayload["items"].([]any)
	if usesPayload["total"] != 1 || len(items) != 1 || items[0].(map[string]any)["state"] != "verified" {
		t.Fatalf("materialized project asset must be verified on readback: %#v", usesPayload)
	}
	record, ok := items[0].(map[string]any)["record"].(reusableAssetUseRecord)
	if !ok || record.Scope != "cross_project" || record.AssetID != asset.ID || record.PackID != pack.ID || record.PackVersion != pack.Version || record.PackageSHA256 != packageSHA256 {
		t.Fatalf("project use record lost asset/package/scope lineage: %#v", items[0])
	}
	if len(record.Resources) != 1 || record.Resources[0].ID != "template" || len(record.Resources[0].Files) == 0 {
		t.Fatalf("project use record must identify the selected template resource and files: %#v", record.Resources)
	}
	materializedPath := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version, "resources", "template", "render.mjs")
	materializedEntry, err := os.ReadFile(materializedPath)
	if err != nil {
		t.Fatalf("materialized render entry is missing: %v", err)
	}
	sourceEntry, err := os.ReadFile(filepath.Join(pack.Path, "template", "render.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if string(materializedEntry) != string(sourceEntry) {
		t.Fatal("materialized data-chart-reel render entry differs from the packaged source")
	}
}

func TestReusableAssetMaterializeIsIdempotentAndRejectsDifferentTarget(t *testing.T) {
	root := t.TempDir()
	asset, packagePath := materializeReusableAssetFixture(t, root, "")
	input := requestInput{WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version}
	first, rpcErr := reusableAssetMaterialize(input)
	if rpcErr != nil || first.(map[string]any)["state"] != "materialized" {
		t.Fatalf("first materialization failed: result=%#v err=%v", first, rpcErr)
	}
	target := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version)
	original, err := os.ReadFile(filepath.Join(target, "resources", "template", "render.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	second, rpcErr := reusableAssetMaterialize(input)
	if rpcErr != nil || second.(map[string]any)["state"] != "already_materialized" {
		t.Fatalf("repeated materialization must be idempotent: result=%#v err=%v", second, rpcErr)
	}
	if after, _ := os.ReadFile(filepath.Join(target, "resources", "template", "render.mjs")); string(after) != string(original) {
		t.Fatal("idempotent materialization changed the copied file")
	}
	if err := os.WriteFile(filepath.Join(target, "resources", "template", "render.mjs"), []byte("different"), 0644); err != nil {
		t.Fatal(err)
	}
	conflict, rpcErr := reusableAssetMaterialize(input)
	if rpcErr != nil || !reusableAssetBlockerCodes(conflict)["REUSABLE_ASSET_PROJECT_TARGET_CONFLICT"] {
		t.Fatalf("changed target must block without overwrite: result=%#v err=%v", conflict, rpcErr)
	}
	if changed, _ := os.ReadFile(filepath.Join(target, "resources", "template", "render.mjs")); string(changed) != "different" {
		t.Fatal("target conflict must leave the existing file untouched")
	}
	uses, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
	if rpcErr != nil || uses.(map[string]any)["items"].([]any)[0].(map[string]any)["state"] != "blocked" {
		t.Fatalf("project use query must report modified payload files: result=%#v err=%v", uses, rpcErr)
	}
	if _, err := os.Stat(packagePath); err != nil {
		t.Fatal("materialization must not remove the source package")
	}
}

func TestReusableAssetMaterializeBlocksRevokedSourceWithoutSideEffects(t *testing.T) {
	root := t.TempDir()
	ref := "src-materialize-rights"
	asset, _ := materializeReusableAssetFixture(t, root, ref)
	manifestPath, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := readJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	asMap(manifest["rights"])["permissions"] = map[string]any{
		sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "denied",
		sourcePermissionRedistribution: "allowed",
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	})
	if rpcErr != nil || !reusableAssetBlockerCodes(result)["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
		t.Fatalf("revoked source permission must block new materialization: result=%#v err=%v", result, rpcErr)
	}
	target := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("blocked materialization must not create a project asset directory: %s", target)
	}
}

func TestReusableAssetMaterializeFailureLeavesNoPartialWrite(t *testing.T) {
	root := t.TempDir()
	asset, packagePath := materializeReusableAssetFixture(t, root, "")
	if err := os.Remove(packagePath); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	})
	if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_PAYLOAD_PACKAGE_DIGEST_MISMATCH"] {
		t.Fatalf("missing package must be blocked before writing: result=%#v err=%v", result, rpcErr)
	}
	base := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets")
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatalf("failed materialization left project output: %s", base)
	}
	entries, err := os.ReadDir(filepath.Dir(packagePath))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".reusable-asset-stage-") {
			t.Fatalf("failed materialization left staging directory: %s", entry.Name())
		}
	}
}

func TestReusableAssetUsesRejectsUnknownFieldsAndTrailingJSON(t *testing.T) {
	tests := []struct {
		name      string
		extraJSON string
		append    bool
	}{
		{name: "unknown field", extraJSON: `,"unrecognized":true}`},
		{name: "trailing value", extraJSON: ` {}`, append: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			asset, _ := materializeReusableAssetFixture(t, root, "")
			if result, rpcErr := reusableAssetMaterialize(requestInput{
				WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
			}); rpcErr != nil || result.(map[string]any)["state"] != "materialized" {
				t.Fatalf("fixture materialization failed: result=%#v err=%v", result, rpcErr)
			}
			usePath := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version, "use.json")
			data, err := os.ReadFile(usePath)
			if err != nil {
				t.Fatal(err)
			}
			jsonText := strings.TrimSpace(string(data))
			if test.append {
				jsonText += test.extraJSON
			} else {
				jsonText = strings.TrimSuffix(jsonText, "}") + test.extraJSON
			}
			if err := os.WriteFile(usePath, []byte(jsonText), 0644); err != nil {
				t.Fatal(err)
			}
			result, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			items := result.(map[string]any)["items"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["state"] != "blocked" {
				t.Fatalf("strict use record decoding must block %s: %#v", test.name, result)
			}
		})
	}
}

func TestReusableAssetUsesRejectsPackageFileOutsideDeclaredResource(t *testing.T) {
	root := t.TempDir()
	asset, _ := materializeReusableAssetFixture(t, root, "")
	if result, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	}); rpcErr != nil || result.(map[string]any)["state"] != "materialized" {
		t.Fatalf("fixture materialization failed: result=%#v err=%v", result, rpcErr)
	}
	useDir := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version)
	usePath := filepath.Join(useDir, "use.json")
	var record reusableAssetUseRecord
	if err := readJSON(usePath, &record); err != nil {
		t.Fatal(err)
	}
	record.Resources[0].Files[0].PackagePath = "other/render.mjs"
	record.SHA256 = reusableAssetUseRecordDigest(record)
	if err := writeJSON(usePath, record); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	items := result.(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["state"] != "blocked" {
		t.Fatalf("a file from outside the declared package resource must be blocked: %#v", result)
	}
}

func TestReusableAssetUsesRejectsChangedPackageToProjectPathMapping(t *testing.T) {
	root := t.TempDir()
	asset, _ := materializeReusableAssetFixture(t, root, "")
	if result, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	}); rpcErr != nil || result.(map[string]any)["state"] != "materialized" {
		t.Fatalf("fixture materialization failed: result=%#v err=%v", result, rpcErr)
	}
	useDir := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version)
	usePath := filepath.Join(useDir, "use.json")
	var record reusableAssetUseRecord
	if err := readJSON(usePath, &record); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(useDir, filepath.FromSlash(record.Resources[0].Files[0].Path))
	record.Resources[0].Files[0].Path = "resources/template/relocated/render.mjs"
	newPath := filepath.Join(useDir, filepath.FromSlash(record.Resources[0].Files[0].Path))
	if err := os.MkdirAll(filepath.Dir(newPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	record.SHA256 = reusableAssetUseRecordDigest(record)
	if err := writeJSON(usePath, record); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	items := result.(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["state"] != "blocked" {
		t.Fatalf("a changed source-to-project path mapping must be blocked: %#v", result)
	}
}
