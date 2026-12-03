package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMVLyricReelReusableAssetEndToEnd(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := toolPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}

	root := t.TempDir()
	pack, ok := findAssetPack(root, "lyric-karaoke", "1.0.0")
	if !ok || pack.Source != "repository" {
		t.Fatalf("expected repository lyric-karaoke@1.0.0, got pack=%#v found=%t", pack, ok)
	}
	if validation := validateAssetPack(pack); validation["valid"] != true {
		t.Fatalf("repository lyric-karaoke pack contract failed: %#v", validation)
	}
	previewPath := filepath.Join(pack.Path, "preview", "sheet.jpg")
	entryPath := filepath.Join(pack.Path, "template", "render.mjs")
	if !fileExists(previewPath) || !fileExists(entryPath) {
		t.Fatalf("lyric-karaoke smoke preview or render entry is missing under %s", pack.Path)
	}

	projectItem := project{
		ID: "project-r114-mv-lyric", Name: "R114 MV lyric visual production sample",
		Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now(), Revision: 1,
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)

	const (
		expectedSourceSHA256 = "5dd3bdf278c8fcdb535dafb4364db81566e3e3de90d4b1e4ef803e6fa3205a2f"
		sourceEvidenceID     = "round-90-mv-browser-render"
		artifactID           = "video-artifact-r90-mv-browser-code"
	)
	sourceVideo, err := filepath.Abs(filepath.Join("testdata", "mv-lyric-r90-no-audio.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(sourceVideo)
	if err != nil {
		t.Fatal(err)
	}
	sourceSHA256, err := fileSHA256(sourceVideo)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 2073294 || sourceSHA256 != expectedSourceSHA256 {
		t.Fatalf("R90 MV fixture changed: size=%d sha=%s", info.Size(), sourceSHA256)
	}

	registered, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, Path: sourceVideo,
		ArtifactID: artifactID, Renderer: "browser-code",
	})
	if rpcErr != nil {
		t.Fatalf("MV artifact registration returned RPC error: %v", rpcErr)
	}
	artifactItem := registered.(map[string]any)["artifact"].(artifact)
	if artifactItem.SHA256 != expectedSourceSHA256 || artifactItem.Size != info.Size() || !artifactItem.Ready {
		t.Fatalf("registered MV artifact lost source digest, size, or ready state: %#v", artifactItem)
	}

	visualResult, rpcErr := qualityVisual(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, VideoPath: artifactItem.Path,
		Times: "0.4,1.1,1.8",
	})
	if rpcErr != nil {
		t.Fatalf("MV visual QA returned RPC error: %v", rpcErr)
	}
	visual := visualResult.(visualReport)
	if !visual.OK || visual.Metrics["frames"] != 66 || visual.Metrics["width"] != 1080 || visual.Metrics["height"] != 1920 || visual.Metrics["audio"] != false {
		t.Fatalf("R90 MV output did not pass the current visual QA contract: %#v", visual)
	}
	t.Logf("MV visual QA metrics=%#v warnings=%#v checks=%#v", visual.Metrics, visual.Warnings, visual.Checks)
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
		t.Fatalf("MV artifact catalog returned RPC error: %v", rpcErr)
	}
	catalog := catalogResult.(map[string]any)
	mediaItems := catalog["items"].([]timelineMediaRef)
	if len(mediaItems) != 1 || mediaItems[0].ID != artifactItem.ID || mediaItems[0].SHA256 != artifactItem.SHA256 {
		t.Fatalf("Timeline catalog did not preserve verified MV output identity: %#v", catalog)
	}
	media := mediaItems[0]
	frames := media.DurationFrames
	fps := int(parseRate(media.FPS))
	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: fps, Den: 1},
		DurationFrames: frames, Canvas: timelineCanvas{Width: media.Width, Height: media.Height},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Name: "歌词视觉", Clips: []timelineClip{{
			ID: "clip-r114-mv-lyric", MediaID: media.ID, TrackID: "V1", StartFrame: 0,
			DurationFrames: frames, SourceOutFrame: frames, Speed: 1,
		}}}}, Media: []timelineMediaRef{media},
	}
	savedTimeline, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, Timeline: timeline})
	if rpcErr != nil || savedTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("MV Timeline save failed: result=%#v err=%v", savedTimeline, rpcErr)
	}
	readTimeline, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID})
	if rpcErr != nil || readTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("MV Timeline readback failed: result=%#v err=%v", readTimeline, rpcErr)
	}
	verifiedTimeline := readTimeline.(map[string]any)["timeline"].(timelineDoc)
	if verifiedTimeline.Revision != 1 || verifiedTimeline.DurationFrames != 66 || verifiedTimeline.Tracks[0].Clips[0].MediaID != artifactItem.ID {
		t.Fatalf("Timeline readback lost the generated MV artifact link: %#v", verifiedTimeline)
	}
	timelineSHA256, err := fileSHA256(timelineStorePath(root, projectItem.ID))
	if err != nil {
		t.Fatal(err)
	}
	previewSHA256, err := fileSHA256(previewPath)
	if err != nil {
		t.Fatal(err)
	}
	entrySHA256, err := fileSHA256(entryPath)
	if err != nil {
		t.Fatal(err)
	}

	candidateResult, rpcErr := candidateSave(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack",
		Changes: map[string]any{
			"asset_pack_id": pack.ID, "asset_pack_version": pack.Version,
			"resource_ids": []any{"template"}, "runtime": "browser-code",
			"source_evidence_id": sourceEvidenceID, "output_artifact_id": artifactItem.ID,
			"output_artifact_sha256": artifactItem.SHA256, "timeline_revision": verifiedTimeline.Revision,
			"fixture": true,
		},
		Evidence: []any{
			map[string]any{"kind": "asset-pack-manifest", "pack_id": pack.ID, "version": pack.Version, "source": pack.Source, "license": pack.License},
			map[string]any{"kind": "source-video", "source_evidence_id": sourceEvidenceID, "bytes": info.Size(), "sha256": expectedSourceSHA256, "audio": false},
			map[string]any{"kind": "smoke-preview", "path": "preview/sheet.jpg", "sha256": previewSHA256},
			map[string]any{"kind": "render-entry", "path": "template/render.mjs", "sha256": entrySHA256},
			map[string]any{"kind": "video-artifact", "source_evidence_id": sourceEvidenceID, "artifact_id": artifactItem.ID, "sha256": artifactItem.SHA256},
			map[string]any{"kind": "visual-qa", "artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256, "report": qaEvidence},
			map[string]any{"kind": "timeline", "project_id": projectItem.ID, "revision": verifiedTimeline.Revision, "sha256": timelineSHA256, "media_id": artifactItem.ID, "clip_id": "clip-r114-mv-lyric"},
		},
	})
	if rpcErr != nil {
		t.Fatalf("MV candidate save returned RPC error: %v", rpcErr)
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
		t.Fatalf("MV candidate promotion returned RPC error: %v", rpcErr)
	}
	promotePayload := promoted.(map[string]any)
	if promotePayload["state"] != "promoted" {
		t.Fatalf("MV candidate was not promoted: %#v", promotePayload)
	}
	asset := promotePayload["asset"].(reusableAsset)
	assetPath, err := reusableAssetFile(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	var persistedAsset reusableAsset
	if err := readJSON(assetPath, &persistedAsset); err != nil {
		t.Fatal(err)
	}
	if digest := reusableAssetDigest(persistedAsset); digest != persistedAsset.SHA256 {
		t.Fatalf("promoted MV asset digest changed on JSON readback: returned=%s persisted=%s recomputed=%s", asset.SHA256, persistedAsset.SHA256, digest)
	}
	contract := asMap(asset.Contract)
	if asString(contract["schema"]) != "himind.asset-pack.v1" || asString(contract["pack_id"]) != pack.ID || asString(contract["version"]) != pack.Version {
		t.Fatalf("promoted MV asset must retain the exact lyric pack contract: %#v", asset.Contract)
	}
	if asset.CandidateID != candidate.ID || asString(asset.QA["artifact_id"]) != artifactItem.ID || asString(asset.QA["artifact_sha256"]) != artifactItem.SHA256 || asset.QA["passed"] != true {
		t.Fatalf("promoted MV asset lost candidate, artifact, or QA lineage: asset=%#v", asset)
	}
	var sourceEvidence, artifactEvidence, qaReportEvidence, timelineEvidence map[string]any
	for _, raw := range asset.Evidence {
		evidence := asMap(raw)
		switch asString(evidence["kind"]) {
		case "source-video":
			sourceEvidence = evidence
		case "video-artifact":
			artifactEvidence = evidence
		case "visual-qa":
			qaReportEvidence = evidence
		case "timeline":
			timelineEvidence = evidence
		}
	}
	if asString(sourceEvidence["source_evidence_id"]) != sourceEvidenceID || asInt(sourceEvidence["bytes"]) != int(info.Size()) || asString(sourceEvidence["sha256"]) != expectedSourceSHA256 || sourceEvidence["audio"] != false {
		t.Fatalf("promoted MV asset lost source video evidence: %#v", sourceEvidence)
	}
	if asString(artifactEvidence["artifact_id"]) != artifactItem.ID || asString(artifactEvidence["sha256"]) != artifactItem.SHA256 || asString(artifactEvidence["source_evidence_id"]) != sourceEvidenceID {
		t.Fatalf("promoted MV asset lost Artifact lineage: %#v", artifactEvidence)
	}
	if asString(qaReportEvidence["artifact_id"]) != artifactItem.ID || asString(qaReportEvidence["artifact_sha256"]) != artifactItem.SHA256 || asMap(qaReportEvidence["report"])["passed"] != true {
		t.Fatalf("promoted MV asset QA is not bound to the generated artifact: %#v", qaReportEvidence)
	}
	if asString(timelineEvidence["media_id"]) != artifactItem.ID || asInt(timelineEvidence["revision"]) != verifiedTimeline.Revision || timelineEvidence["sha256"] != timelineSHA256 {
		t.Fatalf("promoted MV asset lost read-back Timeline lineage: %#v", timelineEvidence)
	}
	assetPermissions := asMap(asset.Rights["permissions"])
	if asset.Rights["basis"] != "creator_owned" || asString(assetPermissions[sourcePermissionCrossProject]) != "allowed" {
		t.Fatalf("MV promotion must retain explicit creator-owned and cross-project scope: %#v", asset.Rights)
	}
	if assetPermissions[sourcePermissionPublicOutput] != "unknown" || assetPermissions[sourcePermissionRedistribution] != "unknown" {
		t.Fatalf("MV cross-project reuse must not infer public-output or redistribution rights: %#v", asset.Rights)
	}

	addReusableAssetTargetProject(t, root, "project-2")
	packaged, packageErr := assetPackPackage(requestInput{
		WorkspaceRoot: root, PackID: pack.ID, Version: pack.Version,
		Output: filepath.ToSlash(filepath.Join("dist", pack.ID+"-"+pack.Version+".hmpack")),
	})
	if packageErr != nil {
		t.Fatalf("lyric-karaoke packaging returned RPC error: %v", packageErr)
	}
	packagePayload := packaged.(map[string]any)
	if packagePayload["valid"] != true || packagePayload["state"] != "packaged" {
		t.Fatalf("lyric-karaoke package was not created: %#v", packagePayload)
	}
	packagePath := packagePayload["package_path"].(string)
	packageSHA256 := packagePayload["package_sha256"].(string)
	bound := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any)
	if bound["state"] != "bound" {
		t.Fatalf("lyric-karaoke template binding failed: %#v", bound)
	}
	resolved, resolveErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2",
	})
	if resolveErr != nil {
		t.Fatalf("MV cross-project reusable asset resolution returned RPC error: %v", resolveErr)
	}
	resolvePayload := resolved.(map[string]any)
	if resolvePayload["state"] != "resolved" || resolvePayload["scope"] != "cross_project" || resolvePayload["payload_state"] != "package_available" {
		t.Fatalf("MV cross-project resolution failed or inferred materialization: %#v", resolvePayload)
	}
	materialized, materializeErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version,
	})
	if materializeErr != nil || materialized.(map[string]any)["state"] != "materialized" {
		t.Fatalf("lyric-karaoke template materialization failed: result=%#v err=%v", materialized, materializeErr)
	}
	uses, usesErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-2"})
	if usesErr != nil {
		t.Fatalf("MV project reusable asset query returned RPC error: %v", usesErr)
	}
	usesPayload := uses.(map[string]any)
	items := usesPayload["items"].([]any)
	if usesPayload["total"] != 1 || len(items) != 1 || items[0].(map[string]any)["state"] != "verified" {
		t.Fatalf("materialized MV project asset must be verified on readback: %#v", usesPayload)
	}
	record, ok := items[0].(map[string]any)["record"].(reusableAssetUseRecord)
	if !ok || record.Scope != "cross_project" || record.AssetID != asset.ID || record.PackID != pack.ID || record.PackVersion != pack.Version || record.PackageSHA256 != packageSHA256 {
		t.Fatalf("MV project use record lost asset/package/scope lineage: %#v", items[0])
	}
	materializedEntryPath := filepath.Join(root, metadataDir, projectDir, "project-2", "reusable-assets", asset.ID, asset.Version, "resources", "template", "render.mjs")
	materializedEntry, err := os.ReadFile(materializedEntryPath)
	if err != nil {
		t.Fatalf("materialized lyric-karaoke render entry is missing: %v", err)
	}
	sourceEntry, err := os.ReadFile(entryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(materializedEntry) != string(sourceEntry) {
		t.Fatal("materialized lyric-karaoke render entry differs from packaged source")
	}
}
