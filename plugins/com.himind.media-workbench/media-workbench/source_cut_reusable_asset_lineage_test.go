package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSyntheticVideoReusableAssetLineageEndToEnd(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := toolPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}

	root := t.TempDir()
	const (
		originProjectID  = "project-synthetic-origin"
		targetProjectID  = "project-synthetic-target"
		sourceRef        = "src-synthetic-owned-video"
		sourceArtifactID = "artifact-synthetic-source"
		artifactID       = "artifact-synthetic-video-cut"
	)

	origin := project{
		ID: originProjectID, Name: "Synthetic video asset lineage", Mode: "code",
		Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now(), Revision: 1,
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, origin.ID, "project.json"), origin)

	writeAssetPackFixture(t, root)
	packRoot := filepath.Join(root, "asset-packs", "demo")
	videoRelative := filepath.ToSlash(filepath.Join("asset-packs", "demo", "media", "synthetic-video", "clip.mp4"))
	sourceRelative := filepath.ToSlash(filepath.Join("asset-packs", "demo", "fixtures", "synthetic-source.mp4"))
	sourcePath, err := workspaceFile(root, sourceRelative)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:rate=10",
		"-vf", "noise=alls=12:allf=t+u:all_seed=314159",
		"-t", "2.4", "-an", "-c:v", "mpeg4", "-q:v", "4", "-pix_fmt", "yuv420p", "-movflags", "+faststart", sourcePath,
	)
	if output, runErr := command.CombinedOutput(); runErr != nil {
		t.Fatalf("generate test-owned synthetic MP4: %v: %s", runErr, output)
	}
	sourceInfo, err := os.Stat(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	sourceSHA256, err := fileSHA256(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if sourceInfo.Size() <= 0 || len(sourceSHA256) != 64 {
		t.Fatalf("synthetic source has invalid integrity data: size=%d sha256=%q", sourceInfo.Size(), sourceSHA256)
	}

	packManifestPath := filepath.Join(packRoot, assetPackManifestName)
	var pack assetPack
	if err := readJSON(packManifestPath, &pack); err != nil {
		t.Fatal(err)
	}
	pack.Resources = append(pack.Resources, assetResource{
		ID: "video", Type: "video", Path: "media/synthetic-video", Role: "edited-source-clip",
		Mime: "video/mp4", Description: "Timeline-edited output generated inside this isolated Go test", SourceManifestRefs: []string{sourceRef},
	})
	if err := writeJSON(packManifestPath, pack); err != nil {
		t.Fatal(err)
	}

	sourceManifest := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": sourceRef, "kind": "video", "path": sourceRelative,
		"source": map[string]any{
			"type": "generator", "provider": "media-workbench-test", "query": "ffmpeg testsrc2 synthetic pattern",
		},
		"rights": map[string]any{
			"status": "verified", "license": "isolated synthetic test fixture", "commercial_use": false,
			"attribution_required": false,
			"permissions": map[string]any{
				sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "allowed",
				sourcePermissionPublicOutput: "unknown", sourcePermissionRedistribution: "allowed",
			},
		},
		"integrity": map[string]any{
			"sha256": sourceSHA256, "size_bytes": sourceInfo.Size(), "mime": "video/mp4",
			"width": 320, "height": 240, "duration_seconds": 2.4,
		},
		"usage": map[string]any{
			"project_id": originProjectID, "purpose": "isolated reusable asset integration test",
			"transformations": []any{"ffmpeg synthetic test pattern"},
		},
		"status": "ready",
	}
	manifestPath, err := atelierSourceManifestPath(root, sourceRef)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(manifestPath, sourceManifest); err != nil {
		t.Fatal(err)
	}
	sourceManifestSHA256, err := fileSHA256(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if issues := validateSourceManifest(sourceManifest); len(issues) != 0 {
		t.Fatalf("synthetic source manifest is invalid: %#v", issues)
	}

	registered, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Path: sourceRelative,
		ArtifactID: sourceArtifactID, Renderer: "test-synthetic-video-source",
	})
	if rpcErr != nil {
		t.Fatalf("synthetic source Artifact registration: %v", rpcErr)
	}
	sourceArtifact := registered.(map[string]any)["artifact"].(artifact)
	if !sourceArtifact.Ready || sourceArtifact.Size != sourceInfo.Size() || sourceArtifact.SHA256 != sourceSHA256 {
		t.Fatalf("registered source Artifact lost the generated video's identity: %#v", sourceArtifact)
	}

	catalogResult, rpcErr := timelineMediaCatalogCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID})
	if rpcErr != nil {
		t.Fatalf("synthetic video Timeline catalog: %v", rpcErr)
	}
	catalog := catalogResult.(map[string]any)
	mediaItems := catalog["items"].([]timelineMediaRef)
	if catalog["state"] != "ready" || len(mediaItems) != 1 || mediaItems[0].ID != sourceArtifact.ID || mediaItems[0].SHA256 != sourceSHA256 {
		t.Fatalf("Timeline catalog did not return the generated artifact: %#v", catalog)
	}
	media := mediaItems[0]
	commercialUse := false
	media.SourceManifestRef = sourceRef
	media.RightsStatus = "verified"
	media.CommercialUse = &commercialUse
	frames := media.DurationFrames
	fps := int(parseRate(media.FPS))
	if frames <= 0 || fps <= 0 {
		t.Fatalf("Timeline media probe returned invalid duration or fps: %#v", media)
	}
	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: fps, Den: 1},
		DurationFrames: frames, Canvas: timelineCanvas{Width: media.Width, Height: media.Height},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Name: "Synthetic source", Clips: []timelineClip{{
			ID: "clip-synthetic-video", MediaID: media.ID, TrackID: "V1", StartFrame: 0,
			DurationFrames: frames, SourceOutFrame: frames, Speed: 1,
		}}}}, Media: []timelineMediaRef{media},
	}
	savedTimeline, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID, Timeline: timeline})
	if rpcErr != nil || savedTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("synthetic source Timeline save failed: result=%#v err=%v", savedTimeline, rpcErr)
	}
	timeline = savedTimeline.(map[string]any)["timeline"].(timelineDoc)
	leftTrim, rpcErr := timelineApply(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Timeline: timeline,
		Commands: []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "clip-synthetic-video", Edge: "left", DeltaFrames: 4}},
	})
	if rpcErr != nil || leftTrim.(map[string]any)["ok"] != true {
		t.Fatalf("synthetic Timeline non-zero source-in trim failed: result=%#v err=%v", leftTrim, rpcErr)
	}
	timeline = leftTrim.(map[string]any)["timeline"].(timelineDoc)
	rightTrim, rpcErr := timelineApply(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Timeline: timeline,
		Commands: []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "clip-synthetic-video", Edge: "right", DeltaFrames: -5}},
	})
	if rpcErr != nil || rightTrim.(map[string]any)["ok"] != true {
		t.Fatalf("synthetic Timeline right-edge trim failed: result=%#v err=%v", rightTrim, rpcErr)
	}
	timeline = rightTrim.(map[string]any)["timeline"].(timelineDoc)
	cutClip := timeline.Tracks[0].Clips[0]
	expectedFrames := frames - 9
	if cutClip.SourceInFrame != 4 || cutClip.DurationFrames != expectedFrames {
		t.Fatalf("Timeline edit did not preserve the requested non-zero inpoint and duration: %#v", cutClip)
	}
	savedTimeline, rpcErr = timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID, Timeline: timeline})
	if rpcErr != nil || savedTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("edited synthetic Timeline save failed: result=%#v err=%v", savedTimeline, rpcErr)
	}
	readTimeline, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID})
	if rpcErr != nil || readTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("edited synthetic Timeline readback failed: result=%#v err=%v", readTimeline, rpcErr)
	}
	verifiedTimeline := readTimeline.(map[string]any)["timeline"].(timelineDoc)
	if verifiedTimeline.Revision != 3 || verifiedTimeline.Tracks[0].Clips[0].MediaID != sourceArtifact.ID || verifiedTimeline.DurationFrames != frames {
		t.Fatalf("Timeline readback lost source identity or revision: %#v", verifiedTimeline)
	}
	// Full-sequence export preserves the four leading and five trailing empty
	// frames left by non-ripple trims. Extracting a reusable source clip is an
	// explicit selection: normalize a copy, never collapse the saved sequence.
	fullValue, fullErr := timelineExportCapability(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Timeline: verifiedTimeline,
		MediaPaths: map[string]string{sourceArtifact.ID: sourceRelative}, OutputPath: "sequence-with-gaps.mp4",
	})
	if fullErr != nil || fullValue.(map[string]any)["state"] != "ready" {
		t.Fatalf("full Timeline export: %v %+v", fullErr, fullValue)
	}
	fullProbe, probeErr := probeVisualMedia(filepath.Join(root, "sequence-with-gaps.mp4"))
	if probeErr != nil || fullProbe.Frames != frames {
		t.Fatalf("full Timeline must preserve its saved duration: frames=%d want%d err=%v", fullProbe.Frames, frames, probeErr)
	}
	cutTimeline := timelineEditCopy(verifiedTimeline)
	cutTimeline.DurationFrames = cutClip.DurationFrames
	cutTimeline.Tracks[0].Clips[0].StartFrame = 0
	exportValue, rpcErr := timelineExportCapability(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Timeline: cutTimeline,
		MediaPaths: map[string]string{sourceArtifact.ID: sourceRelative}, OutputPath: videoRelative,
	})
	if rpcErr != nil {
		t.Fatalf("edited source Timeline export failed: %v", rpcErr)
	}
	export := exportValue.(map[string]any)
	if export["state"] != "ready" || asInt(export["clip_count"]) != 1 {
		t.Fatalf("edited source Timeline export was not ready: %#v", export)
	}
	registered, rpcErr = artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Path: videoRelative,
		ArtifactID: artifactID, Renderer: "timeline-ffmpeg-source-cut",
	})
	if rpcErr != nil {
		t.Fatalf("Timeline-cut Artifact registration: %v", rpcErr)
	}
	artifactItem := registered.(map[string]any)["artifact"].(artifact)
	cutInfo, err := os.Stat(filepath.Join(root, filepath.FromSlash(videoRelative)))
	if err != nil {
		t.Fatal(err)
	}
	cutSHA256, err := fileSHA256(filepath.Join(root, filepath.FromSlash(videoRelative)))
	if err != nil {
		t.Fatal(err)
	}
	if !artifactItem.Ready || artifactItem.Size != cutInfo.Size() || artifactItem.SHA256 != cutSHA256 || cutSHA256 == sourceSHA256 {
		t.Fatalf("Timeline-cut Artifact lost its output identity or did not differ from the source: artifact=%#v source_sha256=%s", artifactItem, sourceSHA256)
	}
	actualCut, err := probeVisualMedia(filepath.Join(root, filepath.FromSlash(videoRelative)))
	if err != nil {
		t.Fatalf("ffprobe Timeline-cut frame count: %v", err)
	}
	if actualCut.Frames != expectedFrames || math.Abs(actualCut.Duration-float64(expectedFrames)/float64(fps)) > 0.02 {
		t.Fatalf("Timeline export duration does not match the edited clip: frames=%d duration=%.3fs expected_frames=%d expected_duration=%.3fs source_in=%d source_out=%d", actualCut.Frames, actualCut.Duration, expectedFrames, float64(expectedFrames)/float64(fps), cutClip.SourceInFrame, cutClip.SourceOutFrame)
	}
	if cutClip.SourceOutFrame != cutClip.SourceInFrame+expectedFrames {
		t.Fatalf("right-edge trim did not persist the selected source range: %#v", cutClip)
	}
	exportDuration, ok := export["duration_seconds"].(float64)
	if !ok || math.Abs(exportDuration-float64(expectedFrames)/float64(fps)) > 0.001 {
		t.Fatalf("Timeline export metadata duration differs from the edited clip: got=%v expected=%v", export["duration_seconds"], float64(expectedFrames)/float64(fps))
	}
	if verifiedTimeline.DurationFrames != frames || verifiedTimeline.Tracks[0].Clips[0].StartFrame != 4 {
		t.Fatal("selection export changed the saved Timeline interval")
	}
	qaResult, rpcErr := qualityVisual(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, VideoPath: artifactItem.Path,
	})
	if rpcErr != nil {
		t.Fatalf("Timeline-cut visual QA: %v", rpcErr)
	}
	visual := qaResult.(visualReport)
	if !visual.OK || asInt(visual.Metrics["frames"]) != expectedFrames || visual.Metrics["width"] != 320 || visual.Metrics["height"] != 240 {
		t.Fatalf("Timeline-cut video failed visual QA or frame/dimension checks: %#v", visual)
	}
	for _, check := range visual.Checks {
		if check.Status == "failed" && check.Level == "error" {
			t.Fatalf("Timeline-cut video has a blocking visual QA check: %#v", check)
		}
	}
	qaEvidence := map[string]any{
		"schema": "himind.visual-qa-evidence.v1", "passed": visual.OK,
		"artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256,
		"metrics": visual.Metrics, "checks": visual.Checks, "warnings": visual.Warnings,
		"fixture_only": true,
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
	timelineSHA256, err := fileSHA256(timelineStorePath(root, originProjectID))
	if err != nil {
		t.Fatal(err)
	}

	candidateResult, rpcErr := candidateSave(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, CandidateType: "style_pack",
		SourceManifestRefs: []string{sourceRef},
		Changes: map[string]any{
			"asset_pack_id": pack.ID, "asset_pack_version": pack.Version, "resource_ids": []any{"video"},
			"output_artifact_id": artifactItem.ID, "output_artifact_sha256": artifactItem.SHA256,
			"timeline_revision": verifiedTimeline.Revision, "timeline_sha256": timelineSHA256, "fixture_only": true,
		},
		Evidence: []any{
			map[string]any{"kind": "source-manifest", "ref": sourceRef, "fixture_only": true},
			map[string]any{"kind": "source-video", "path": sourceRelative, "bytes": sourceInfo.Size(), "sha256": sourceSHA256},
			map[string]any{"kind": "video-artifact", "artifact_id": artifactItem.ID, "sha256": artifactItem.SHA256},
			map[string]any{"kind": "visual-qa", "artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256, "report": qaEvidence},
			map[string]any{"kind": "timeline", "project_id": originProjectID, "revision": verifiedTimeline.Revision, "sha256": timelineSHA256, "media_id": sourceArtifact.ID, "output_artifact_id": artifactItem.ID},
		},
	})
	if rpcErr != nil {
		t.Fatalf("synthetic video candidate save: %v", rpcErr)
	}
	candidateItem := candidateResult.(map[string]any)["candidate"].(candidate)
	promoted, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: candidateItem.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "isolated synthetic test fixture", "approved_by": "test-fixture-only",
			"rights_basis": "source_manifests",
			"permissions":  map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":           qaEvidence,
			"contract":     map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": pack.ID, "version": pack.Version},
		},
	})
	if rpcErr != nil || promoted.(map[string]any)["state"] != "promoted" {
		t.Fatalf("synthetic video candidate promotion failed: result=%#v err=%v", promoted, rpcErr)
	}
	promotePayload := promoted.(map[string]any)
	asset := promotePayload["asset"].(reusableAsset)
	promotedCandidate := promotePayload["candidate"].(candidate)
	if promotedCandidate.Status != "promoted" || promotedCandidate.ID != candidateItem.ID || promotedCandidate.PromotedAssetPath == "" {
		t.Fatalf("candidate promotion state or asset link was not persisted: %#v", promotedCandidate)
	}
	assetPermissions := asMap(asset.Rights["permissions"])
	if asset.Rights["basis"] != "source_manifests" || asset.Status != "approved" || asset.ApprovedBy != "test-fixture-only" || asset.CandidateID != candidateItem.ID || asset.SourceProjectID != originProjectID {
		t.Fatalf("promoted asset did not preserve isolated source review metadata: %#v", asset)
	}
	if asString(assetPermissions[sourcePermissionCrossProject]) != "allowed" || asString(assetPermissions[sourcePermissionRedistribution]) != "allowed" || asString(assetPermissions[sourcePermissionPublicOutput]) != "unknown" {
		t.Fatalf("promoted asset rights did not preserve the separate test scopes: %#v", asset.Rights)
	}
	if len(asset.SourceManifestRefs) != 1 || asset.SourceManifestRefs[0] != sourceRef || asString(asset.QA["artifact_id"]) != artifactItem.ID || asString(asset.QA["artifact_sha256"]) != artifactItem.SHA256 || asset.QA["passed"] != true {
		t.Fatalf("promoted asset lost source or QA lineage: %#v", asset)
	}
	evidenceByKind := make(map[string]map[string]any, len(asset.Evidence))
	for _, raw := range asset.Evidence {
		evidence := asMap(raw)
		kind := asString(evidence["kind"])
		if kind == "" || evidenceByKind[kind] != nil {
			t.Fatalf("promoted asset evidence has an empty or duplicate kind: %#v", asset.Evidence)
		}
		evidenceByKind[kind] = evidence
	}
	if len(evidenceByKind) != 5 {
		t.Fatalf("promoted asset should retain exactly five lineage evidence records, got %#v", evidenceByKind)
	}
	manifestEvidence := evidenceByKind["source-manifest"]
	if asString(manifestEvidence["ref"]) != sourceRef || manifestEvidence["fixture_only"] != true {
		t.Fatalf("promoted asset lost source manifest evidence: %#v", manifestEvidence)
	}
	sourceVideoEvidence := evidenceByKind["source-video"]
	if asString(sourceVideoEvidence["path"]) != sourceRelative || asInt(sourceVideoEvidence["bytes"]) != int(sourceInfo.Size()) || asString(sourceVideoEvidence["sha256"]) != sourceSHA256 {
		t.Fatalf("promoted asset lost source video integrity evidence: %#v", sourceVideoEvidence)
	}
	artifactEvidence := evidenceByKind["video-artifact"]
	if asString(artifactEvidence["artifact_id"]) != artifactItem.ID || asString(artifactEvidence["sha256"]) != artifactItem.SHA256 {
		t.Fatalf("promoted asset lost Artifact evidence: %#v", artifactEvidence)
	}
	qaEvidenceRecord := evidenceByKind["visual-qa"]
	if asString(qaEvidenceRecord["artifact_id"]) != artifactItem.ID || asString(qaEvidenceRecord["artifact_sha256"]) != artifactItem.SHA256 || asMap(qaEvidenceRecord["report"])["passed"] != true {
		t.Fatalf("promoted asset lost visual QA evidence: %#v", qaEvidenceRecord)
	}
	timelineEvidence := evidenceByKind["timeline"]
	if asString(timelineEvidence["project_id"]) != originProjectID || asInt(timelineEvidence["revision"]) != verifiedTimeline.Revision || asString(timelineEvidence["sha256"]) != timelineSHA256 || asString(timelineEvidence["media_id"]) != sourceArtifact.ID || asString(timelineEvidence["output_artifact_id"]) != artifactItem.ID {
		t.Fatalf("promoted asset lost Timeline evidence: %#v", timelineEvidence)
	}

	addReusableAssetTargetProject(t, root, targetProjectID)
	packaged, rpcErr := assetPackPackage(requestInput{
		WorkspaceRoot: root, PackID: pack.ID, Version: pack.Version, Output: "dist/synthetic-video.hmpack",
	})
	if rpcErr != nil {
		t.Fatalf("synthetic video Asset Pack packaging: %v", rpcErr)
	}
	packagePayload := packaged.(map[string]any)
	if packagePayload["valid"] != true || packagePayload["state"] != "packaged" {
		t.Fatalf("synthetic video .hmpack was not created: %#v", packagePayload)
	}
	packagePath := packagePayload["package_path"].(string)
	packageSHA256 := packagePayload["package_sha256"].(string)
	inspected, err := inspectAssetPackage(packagePath)
	if err != nil {
		t.Fatalf("inspect synthetic video .hmpack: %v", err)
	}
	packagedVideo, ok := inspected.Files["media/synthetic-video/clip.mp4"]
	if !ok || packagedVideo.Size != cutInfo.Size() || packagedVideo.SHA256 != cutSHA256 {
		t.Fatalf(".hmpack did not contain the exact synthetic video payload: %#v", packagedVideo)
	}
	if len(inspected.Manifest.SourceRights) != 1 || inspected.Manifest.SourceRights[0].SourceManifestRef != sourceRef || inspected.Manifest.SourceRights[0].SourceManifestSHA256 != sourceManifestSHA256 || inspected.Manifest.SourceRights[0].CheckedScope != sourcePermissionRedistribution || inspected.Manifest.SourceRights[0].Permissions[sourcePermissionCrossProject] != "allowed" || inspected.Manifest.SourceRights[0].Permissions[sourcePermissionRedistribution] != "allowed" || inspected.Manifest.SourceRights[0].Permissions[sourcePermissionPublicOutput] != "unknown" {
		t.Fatalf(".hmpack did not retain scoped source rights evidence: %#v", inspected.Manifest.SourceRights)
	}

	relativePackagePath, err := filepath.Rel(root, packagePath)
	if err != nil {
		t.Fatal(err)
	}
	boundValue, rpcErr := reusableAssetPayloadBind(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version,
		PackagePath: filepath.ToSlash(relativePackagePath), PackageSHA256: packageSHA256,
		ResourceIDs: []string{"video"},
	})
	if rpcErr != nil || boundValue.(map[string]any)["state"] != "bound" {
		t.Fatalf("synthetic video reusable asset package binding failed: result=%#v err=%v", boundValue, rpcErr)
	}
	binding := boundValue.(map[string]any)["binding"].(reusableAssetPayloadBinding)
	if binding.AssetID != asset.ID || binding.AssetVersion != asset.Version || binding.AssetSHA256 != asset.SHA256 || binding.PackID != pack.ID || binding.PackVersion != pack.Version || binding.PackageSHA256 != packageSHA256 || len(binding.Resources) != 1 || binding.Resources[0].ID != "video" || len(binding.Resources[0].Files) != 1 || binding.Resources[0].Files[0].SHA256 != cutSHA256 || len(binding.SourceManifests) != 1 || binding.SourceManifests[0].Ref != sourceRef || binding.SourceManifests[0].SHA256 != sourceManifestSHA256 {
		t.Fatalf("reusable asset binding lost the selected video resource or source manifest: %#v", binding)
	}

	resolved, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, ProjectID: targetProjectID, AssetID: asset.ID, Version: asset.Version,
	})
	if rpcErr != nil || resolved.(map[string]any)["state"] != "resolved" || resolved.(map[string]any)["scope"] != "cross_project" {
		t.Fatalf("synthetic reusable asset resolution failed: result=%#v err=%v", resolved, rpcErr)
	}
	materialized, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: targetProjectID, AssetID: asset.ID, Version: asset.Version,
	})
	if rpcErr != nil || materialized.(map[string]any)["state"] != "materialized" {
		t.Fatalf("synthetic reusable asset materialization failed: result=%#v err=%v", materialized, rpcErr)
	}
	materializedVideoPath := filepath.Join(root, metadataDir, projectDir, targetProjectID, "reusable-assets", asset.ID, asset.Version, "resources", "video", "clip.mp4")
	materializedInfo, err := os.Stat(materializedVideoPath)
	if err != nil {
		t.Fatalf("materialized synthetic video missing: %v", err)
	}
	materializedSHA256, err := fileSHA256(materializedVideoPath)
	if err != nil {
		t.Fatal(err)
	}
	if materializedInfo.Size() != cutInfo.Size() || materializedSHA256 != cutSHA256 {
		t.Fatalf("materialized video differs from Timeline-cut output: size=%d sha256=%s; output size=%d sha256=%s", materializedInfo.Size(), materializedSHA256, cutInfo.Size(), cutSHA256)
	}

	uses, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: targetProjectID})
	if rpcErr != nil {
		t.Fatalf("query synthetic reusable asset use record: %v", rpcErr)
	}
	usesPayload := uses.(map[string]any)
	items := usesPayload["items"].([]any)
	if usesPayload["total"] != 1 || len(items) != 1 || items[0].(map[string]any)["state"] != "verified" {
		t.Fatalf("materialized target project use record did not verify: %#v", usesPayload)
	}
	record := items[0].(map[string]any)["record"].(reusableAssetUseRecord)
	if record.ProjectID != targetProjectID || record.SourceProjectID != originProjectID || record.Scope != "cross_project" || record.AssetID != asset.ID || record.AssetVersion != asset.Version || record.AssetSHA256 != asset.SHA256 || record.BindingSHA256 != binding.SHA256 || record.PackID != pack.ID || record.PackVersion != pack.Version || record.PackageSHA256 != packageSHA256 || len(record.SourceManifests) != 1 || record.SourceManifests[0].Ref != sourceRef || record.SourceManifests[0].SHA256 != sourceManifestSHA256 {
		t.Fatalf("verified use record lost source, package, or project lineage: %#v", record)
	}
	if len(record.Resources) != 1 || record.Resources[0].ID != "video" || len(record.Resources[0].Files) != 1 || record.Resources[0].Files[0].Size != cutInfo.Size() || record.Resources[0].Files[0].SHA256 != cutSHA256 {
		t.Fatalf("verified use record lost the materialized video file identity: %#v", record.Resources)
	}

	t.Logf("synthetic source bytes=%d sha256=%s; Timeline cut bytes=%d sha256=%s source_in=%d source_out=%d frames=%d/%d QA warnings=%#v Timeline revision=%d source manifest sha256=%s package sha256=%s materialized sha256=%s", sourceInfo.Size(), sourceSHA256, cutInfo.Size(), cutSHA256, cutClip.SourceInFrame, cutClip.SourceOutFrame, actualCut.Frames, expectedFrames, visual.Warnings, verifiedTimeline.Revision, sourceManifestSHA256, packageSHA256, materializedSHA256)
}
