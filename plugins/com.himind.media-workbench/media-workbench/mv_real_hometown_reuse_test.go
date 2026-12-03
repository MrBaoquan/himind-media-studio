package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRealHometownMVLocalAssetReuseEndToEnd(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	sourceVideo, err := filepath.Abs(filepath.Join("..", "..", "..", "tea-flower-hometown-mv", "out", "video-dither-v2.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	const sourceSHA256 = "7f444c1fa25ade98568d9660ab8a34745b6ca4e949345b64685444bdd6385dfd"
	info, err := os.Stat(sourceVideo)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("local 34-second MV integration artifact is not available")
		}
		t.Fatalf("real hometown MV output is unavailable: %v", err)
	}
	hash, err := fileSHA256(sourceVideo)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 120138922 || hash != sourceSHA256 {
		t.Fatalf("real MV output changed: size=%d sha=%s", info.Size(), hash)
	}
	root := t.TempDir()
	audiblePath := filepath.Join(root, "real-hometown-mv-with-temp-audio-34s.mp4")
	mutedPath := filepath.Join(root, "real-hometown-mv-muted-34s.mp4")
	muxCommand := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-i", sourceVideo,
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=34",
		"-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy", "-c:a", "aac", "-b:a", "64k", "-shortest", "-movflags", "+faststart", audiblePath)
	if output, err := muxCommand.CombinedOutput(); err != nil {
		t.Fatalf("add temporary audio to real MV: %v\n%s", err, output)
	}
	audibleProbe, err := probeVisualMedia(audiblePath)
	if err != nil || !audibleProbe.HasAudio {
		t.Fatalf("temporary audible fixture is invalid: probe=%#v err=%v", audibleProbe, err)
	}
	command := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", audiblePath, "-map", "0:v:0", "-an", "-c:v", "copy", "-movflags", "+faststart", mutedPath)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("mute real MV: %v\n%s", err, output)
	}
	mutedProbe, err := probeVisualMedia(mutedPath)
	if err != nil || mutedProbe.HasAudio {
		t.Fatalf("muted fixture still has audio: probe=%#v err=%v", mutedProbe, err)
	}
	mutedSHA256, err := fileSHA256(mutedPath)
	if err != nil {
		t.Fatal(err)
	}
	projectItem := project{ID: "project-real-mv-local-reuse", Name: "Real hometown MV local asset reuse", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now(), Revision: 1}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)
	const artifactID = "video-artifact-real-hometown-mv-muted"
	registered, rpcErr := artifactRegisterCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, Path: mutedPath, ArtifactID: artifactID, Renderer: "browser-code"})
	if rpcErr != nil {
		t.Fatalf("register real MV artifact: %v", rpcErr)
	}
	artifactItem := registered.(map[string]any)["artifact"].(artifact)
	if artifactItem.SHA256 != mutedSHA256 || !artifactItem.Ready {
		t.Fatalf("artifact registration lost real MV identity: %#v", artifactItem)
	}
	visualResult, rpcErr := qualityVisual(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, VideoPath: artifactItem.Path, Times: "2,9,16,23,30"})
	if rpcErr != nil {
		t.Fatalf("real MV visual QA: %v", rpcErr)
	}
	visual := visualResult.(visualReport)
	checkStatus := map[string]string{}
	for _, check := range visual.Checks {
		checkStatus[check.ID] = check.Status
	}
	if !visual.OK || visual.Metrics["frames"] != 1020 || visual.Metrics["width"] != 1080 || visual.Metrics["height"] != 1920 || visual.Metrics["duration"] != 34.0 || visual.Metrics["audio"] != false {
		t.Fatalf("real MV QA metrics mismatch: %#v", visual)
	}
	if checkStatus["black_frames"] != "passed" || checkStatus["freeze"] != "passed" || checkStatus["banding"] != "passed" {
		t.Fatalf("real MV QA did not pass all required visual checks: %#v", visual.Checks)
	}
	if asInt(visual.Metrics["banding_worst_levels"]) < 12 || asInt(visual.Metrics["banding_worst_flat_run_px"]) > 86 {
		t.Fatalf("real MV QA exceeded the claimed banding thresholds: %#v", visual.Metrics)
	}
	for _, warning := range visual.Warnings {
		if strings.Contains(warning, "静帧") || strings.Contains(warning, "平坦段") {
			t.Fatalf("real MV QA emitted a blocking visual warning: %s", warning)
		}
	}
	t.Logf("real MV QA metrics=%#v warnings=%#v", visual.Metrics, visual.Warnings)
	qaEvidence := map[string]any{"schema": "himind.visual-qa-evidence.v1", "passed": true, "artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256, "metrics": visual.Metrics, "checks": visual.Checks, "warnings": visual.Warnings}
	catalogResult, rpcErr := timelineMediaCatalogCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID})
	if rpcErr != nil {
		t.Fatalf("real MV timeline catalog: %v", rpcErr)
	}
	mediaItems := catalogResult.(map[string]any)["items"].([]timelineMediaRef)
	if len(mediaItems) != 1 || mediaItems[0].ID != artifactItem.ID || mediaItems[0].DurationFrames != 1020 {
		t.Fatalf("real MV catalog mismatch: %#v", mediaItems)
	}
	media := mediaItems[0]
	timeline := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: media.DurationFrames, Canvas: timelineCanvas{Width: media.Width, Height: media.Height}, Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Name: "歌词视觉", Clips: []timelineClip{{ID: "clip-real-mv", MediaID: media.ID, TrackID: "V1", StartFrame: 0, DurationFrames: media.DurationFrames, SourceOutFrame: media.DurationFrames, Speed: 1}}}}, Media: []timelineMediaRef{media}}
	saved, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, Timeline: timeline})
	if rpcErr != nil || saved.(map[string]any)["state"] != "ready" {
		t.Fatalf("real MV timeline save: result=%#v err=%v", saved, rpcErr)
	}
	read, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID})
	if rpcErr != nil || read.(map[string]any)["state"] != "ready" {
		t.Fatalf("real MV timeline readback: result=%#v err=%v", read, rpcErr)
	}
	verifiedTimeline := read.(map[string]any)["timeline"].(timelineDoc)
	if verifiedTimeline.Revision != 1 || verifiedTimeline.DurationFrames != 1020 || verifiedTimeline.Tracks[0].Clips[0].MediaID != artifactItem.ID {
		t.Fatalf("real MV timeline lineage mismatch: %#v", verifiedTimeline)
	}
	timelineSHA256, err := fileSHA256(timelineStorePath(root, projectItem.ID))
	if err != nil {
		t.Fatal(err)
	}
	pack := writeRealHometownMediaPackFixture(t, root, sourceVideo, mutedPath)
	candidateResult, rpcErr := candidateSave(requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack", BaseStyleID: pack.ID, BaseStyleVersion: pack.Version, Changes: map[string]any{"workflow": "real-local-mv", "source_project": "tea-flower-hometown-mv", "source_output_sha256": sourceSHA256, "muted_output_sha256": mutedSHA256, "artifact_id": artifactItem.ID, "timeline_revision": verifiedTimeline.Revision, "payload_resource": "media"}, Evidence: []any{map[string]any{"kind": "real-local-output", "project_dir": "tea-flower-hometown-mv", "source_sha256": sourceSHA256, "source_size_bytes": info.Size(), "muted_sha256": mutedSHA256, "audio": false}, map[string]any{"kind": "video-artifact", "artifact_id": artifactItem.ID, "sha256": artifactItem.SHA256}, map[string]any{"kind": "visual-qa", "artifact_id": artifactItem.ID, "report": qaEvidence}, map[string]any{"kind": "timeline", "project_id": projectItem.ID, "revision": verifiedTimeline.Revision, "sha256": timelineSHA256, "media_id": artifactItem.ID}}, SourceManifestRefs: nil})
	if rpcErr != nil {
		t.Fatalf("real MV candidate save: %v", rpcErr)
	}
	candidateItem := candidateResult.(map[string]any)["candidate"].(candidate)
	promoted, rpcErr := candidatePromote(requestInput{WorkspaceRoot: root, CandidateID: candidateItem.ID, Version: "1.0.0", Value: map[string]any{"license": "original", "approved_by": "local-user", "golden": []any{}, "rights_basis": "creator_owned", "permissions": map[string]any{sourcePermissionCrossProject: "allowed", sourcePermissionPublicOutput: "unknown", sourcePermissionRedistribution: "unknown"}, "qa": qaEvidence, "contract": map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": pack.ID, "version": pack.Version}}})
	if rpcErr != nil {
		t.Fatalf("real MV candidate promotion: %v", rpcErr)
	}
	promotion := promoted.(map[string]any)
	if promotion["state"] != "promoted" {
		t.Fatalf("real MV candidate blocked: %#v", promotion)
	}
	asset := promotion["asset"].(reusableAsset)
	if asset.Rights["basis"] != "creator_owned" || asString(asMap(asset.Rights["permissions"])[sourcePermissionCrossProject]) != "allowed" || asString(asMap(asset.Rights["permissions"])[sourcePermissionPublicOutput]) != "unknown" {
		t.Fatalf("real MV asset rights changed: %#v", asset.Rights)
	}
	assetPath, assetPathErr := reusableAssetFile(root, asset.ID, asset.Version)
	if assetPathErr != nil {
		t.Fatal(assetPathErr)
	}
	var persistedAsset reusableAsset
	if err := readJSON(assetPath, &persistedAsset); err != nil {
		t.Fatal(err)
	}
	if got := reusableAssetDigest(persistedAsset); got != asset.SHA256 {
		t.Fatalf("real MV asset digest changed after persistence: stored=%s recomputed=%s", asset.SHA256, got)
	}
	addReusableAssetTargetProject(t, root, "project-real-mv-second")
	packaged, packageErr := assetPackPackage(requestInput{WorkspaceRoot: root, PackID: pack.ID, Version: pack.Version, Output: filepath.ToSlash(filepath.Join("dist", pack.ID+"-"+pack.Version+".hmpack"))})
	if packageErr != nil {
		t.Fatalf("real hometown MV media package: %v", packageErr)
	}
	packagePayload := packaged.(map[string]any)
	packagePath := packagePayload["package_path"].(string)
	packageSHA256 := packagePayload["package_sha256"].(string)
	if bound := bindReusableAssetFixtureWithResources(t, root, asset, packagePath, packageSHA256, []string{"media"}).(map[string]any); bound["state"] != "bound" {
		t.Fatalf("real hometown MV media payload binding failed: %#v", bound)
	}
	resolved, resolveErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-real-mv-second"})
	if resolveErr != nil || resolved.(map[string]any)["state"] != "resolved" || resolved.(map[string]any)["scope"] != "cross_project" {
		t.Fatalf("real MV second-project resolution: result=%#v err=%v", resolved, resolveErr)
	}
	materialized, materializeErr := reusableAssetMaterialize(requestInput{WorkspaceRoot: root, ProjectID: "project-real-mv-second", AssetID: asset.ID, Version: asset.Version})
	if materializeErr != nil {
		t.Fatalf("real MV materialization: %v", materializeErr)
	}
	materializedPayload := materialized.(map[string]any)
	if materializedPayload["state"] != "materialized" {
		t.Fatalf("real MV materialization did not complete: %#v", materializedPayload)
	}
	useRecord := materializedPayload["use_record"].(reusableAssetUseRecord)
	if len(useRecord.Resources) != 1 || useRecord.Resources[0].ID != "media" || useRecord.Resources[0].Type != "video" || len(useRecord.Resources[0].Files) != 1 {
		t.Fatalf("real MV materialization did not retain the media payload: %#v", useRecord.Resources)
	}
	materializedVideo := filepath.Join(root, filepath.FromSlash(materializedPayload["materialized_path"].(string)), filepath.FromSlash(useRecord.Resources[0].Files[0].Path))
	materializedSHA256, err := fileSHA256(materializedVideo)
	if err != nil {
		t.Fatalf("materialized real MV video is unreadable: %v", err)
	}
	if materializedSHA256 != mutedSHA256 {
		t.Fatalf("materialized real MV video changed: got=%s want=%s", materializedSHA256, mutedSHA256)
	}
	uses, usesErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: "project-real-mv-second"})
	if usesErr != nil {
		t.Fatalf("real MV uses: %v", usesErr)
	}
	items := uses.(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["state"] != "verified" {
		t.Fatalf("real MV use record not verified: %#v", uses)
	}
	t.Logf("real MV asset=%s@%s timeline=%d muted_sha=%s package_sha=%s materialized_sha=%s", asset.ID, asset.Version, verifiedTimeline.Revision, mutedSHA256, packageSHA256, materializedSHA256)
}

func writeRealHometownMediaPackFixture(t *testing.T, root, sourceVideo, mutedPath string) assetPack {
	t.Helper()
	writeAssetPackFixture(t, root)
	sourceDir := filepath.Join(root, "asset-packs", "demo")
	packDir := filepath.Join(root, "asset-packs", "real-hometown-mv-local")
	if err := copyAssetDir(sourceDir, packDir); err != nil {
		t.Fatalf("copy real MV pack template: %v", err)
	}
	mediaRelative := "media/hometown-mv-34s-muted.mp4"
	mediaPath := filepath.Join(packDir, filepath.FromSlash(mediaRelative))
	if err := copyAssetPath(mutedPath, mediaPath); err != nil {
		t.Fatalf("copy real MV payload into asset pack: %v", err)
	}
	previewRelative := "preview/sheet.jpg"
	previewPath := filepath.Join(packDir, filepath.FromSlash(previewRelative))
	previewCommand := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-ss", "2", "-i", sourceVideo, "-frames:v", "1", "-q:v", "2", previewPath)
	if output, err := previewCommand.CombinedOutput(); err != nil {
		t.Fatalf("render real MV pack preview: %v\n%s", err, output)
	}
	pack := assetPack{
		Schema: "himind.asset-pack.v1", ID: "real-hometown-mv-local", Version: "1.0.0",
		Name: "Real hometown MV media", Description: "Local 34-second code-animation media payload with audio removed",
		License: "original", Attribution: "HiMind Atelier local sample",
		Provenance: map[string]any{"source": "tea-flower-hometown-mv", "license": "original", "changes": []string{"temporary test audio removed", "code-generated visuals retained"}},
		Resources: []assetResource{
			{ID: "template", Type: "template", Path: "template", Role: "render-template", Runtime: "browser-code", Entry: "render.mjs"},
			{ID: "preview", Type: "image", Path: previewRelative, Role: "preview", Mime: "image/jpeg"},
			{ID: "media", Type: "video", Path: mediaRelative, Role: "final-cut", Mime: "video/mp4"},
		},
		Entrypoints: []assetEntrypoint{{ID: "render", Resource: "template", Runtime: "browser-code", Entry: "render.mjs"}},
		Tags:        []string{"video", "mv", "local-sample"},
	}
	if err := writeJSON(filepath.Join(packDir, assetPackManifestName), pack); err != nil {
		t.Fatalf("write real MV asset pack manifest: %v", err)
	}
	found, ok := findAssetPack(root, pack.ID, pack.Version)
	if !ok {
		t.Fatalf("real MV media pack was not discoverable")
	}
	return found
}
