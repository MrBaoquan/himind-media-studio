package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestStyleTransferReusableAssetLineageEndToEnd(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := toolPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}

	root := t.TempDir()
	const (
		originProjectID = "project-style-r121-origin"
		targetProjectID = "project-style-r121-target"
		sourceRef       = "src-style-transfer-r121"
		profileID       = "style-reference-r121"
		auditID         = "style-audit-r121"
		artifactID      = "artifact-style-output-r121"
		packID          = "style-transfer-r121"
		packVersion     = "1.0.0"
		refRelative     = "sources/reference.mp4"
		targetRelative  = "projects/style-r121/render/output.mp4"
		packVideoPath   = "media/style-output/output.mp4"
	)

	generateVideo := func(relative, pattern string) []byte {
		t.Helper()
		path, err := workspaceFile(root, relative)
		if err != nil {
			t.Fatalf("resolve synthetic video path %s: %v", relative, err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", pattern,
			"-t", "2.4", "-an", "-c:v", "mpeg4", "-q:v", "4", "-pix_fmt", "yuv420p", "-movflags", "+faststart", path,
		)
		if output, runErr := command.CombinedOutput(); runErr != nil {
			t.Fatalf("generate isolated synthetic video %s: %v: %s", relative, runErr, output)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read generated synthetic video %s: %v", relative, err)
		}
		if len(data) == 0 {
			t.Fatalf("generated synthetic video %s is empty", relative)
		}
		return data
	}
	referenceBytes := generateVideo(refRelative, "smptebars=size=320x240:rate=10")
	outputBytes := generateVideo(targetRelative, "testsrc2=size=320x240:rate=10")
	referenceSHA, outputSHA := fileSHA256Bytes(referenceBytes), fileSHA256Bytes(outputBytes)

	originProject := project{
		ID: originProjectID, Name: "Style transfer isolated lineage", Mode: "code",
		Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now(), Revision: 1,
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, originProjectID, "project.json"), originProject)

	manifest := validSourceManifestDoc()
	manifest["asset_id"], manifest["path"] = sourceRef, refRelative
	manifest["source"] = map[string]any{
		"type": "generator", "provider": "media-workbench integration fixture", "query": "synthetic video style reference",
		"retrieved_at": now(),
	}
	manifest["rights"] = map[string]any{
		"status": "verified", "license": "test-owned synthetic fixture", "commercial_use": true,
		"attribution_required": false, "permissions": map[string]any{
			sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "allowed",
			sourcePermissionPublicOutput: "unknown", sourcePermissionRedistribution: "allowed",
		},
	}
	manifest["integrity"] = map[string]any{
		"sha256": referenceSHA, "size_bytes": len(referenceBytes), "mime": "video/mp4",
		"width": 320, "height": 240, "duration_seconds": 2.4,
	}
	manifest["usage"] = map[string]any{
		"project_id": originProjectID, "purpose": "isolated style-transfer lineage test",
		"transformations": []any{"style analysis fixture only"},
	}
	manifest["reference"] = map[string]any{"reference_id": "reference-r121", "transferable": true}
	manifestPath, err := atelierSourceManifestPath(root, sourceRef)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	if issues := validateSourceManifest(manifest); len(issues) != 0 {
		t.Fatalf("style reference SourceManifest is invalid: %#v", issues)
	}

	profile := map[string]any{
		"schema": atelierStyleProfileSchema, "id": profileID, "analyzer_version": "fixture-v1", "created_at": now(),
		"source":  map[string]any{"path": refRelative, "sha256": referenceSHA},
		"visual":  map[string]any{"palette": []any{"paper-white", "ink-black"}, "contrast": "medium"},
		"editing": map[string]any{"median_shot_length_seconds": 2.4, "cut_rhythm": "steady"},
		"dimensions": []any{map[string]any{
			"dimension": "editing.cut_rhythm", "observed": "short, steady cuts", "confidence": 0.8,
			"transferable": true, "evidence": []any{1.2, 3.6},
		}},
		"keyframes": []any{}, "notes": []any{}, "confidence": 0.8,
	}
	targetProfileID := "style-target-r121"
	targetProfile := map[string]any{
		"schema": atelierStyleProfileSchema, "id": targetProfileID, "analyzer_version": "fixture-v1", "created_at": now(),
		"source":     map[string]any{"path": targetRelative, "sha256": outputSHA},
		"visual":     map[string]any{"palette": []any{"warm-white", "field-gold"}, "contrast": "medium"},
		"editing":    map[string]any{"median_shot_length_seconds": 2.2, "cut_rhythm": "steady"},
		"dimensions": []any{}, "keyframes": []any{}, "notes": []any{}, "confidence": 0.8,
	}
	writeLineageStyleArtifact(t, root, "style-profiles", profileID, "style-profile.json", profile)
	targetProfilePath := filepath.ToSlash(filepath.Join(metadataDir, "style-audits", auditID, "target-style-profile.json"))
	writeLineageStyleArtifact(t, root, "style-audits", auditID, "target-style-profile.json", targetProfile)
	audit := map[string]any{
		"schema": atelierStyleAuditSchema, "id": auditID, "created_at": now(),
		"reference_profile_id": profileID, "target_profile_id": targetProfileID,
		"target_video_path": targetRelative, "target_profile_path": targetProfilePath,
		"style_fidelity":     map[string]any{"score": 0.72, "dimensions": []any{map[string]any{"dimension": "editing.cut_rhythm", "score": 0.72}}},
		"content_similarity": map[string]any{"score": 0.15},
		"identity_risk":      map[string]any{"score": 0.0, "flags": []any{}, "blocked": false},
		"decision":           "approved", "blockers": []any{}, "warnings": []any{}, "manual_review_required": false,
		"transferable_rules": []any{"steady short cuts"}, "non_transferable_elements": []any{"reference footage"},
		"fixture_only": true,
	}
	writeLineageStyleArtifact(t, root, "style-audits", auditID, "style-audit.json", audit)

	beforeLink, sourceReadErr := sourceManifestGet(requestInput{WorkspaceRoot: root, SourceManifestRef: sourceRef})
	if sourceReadErr != nil || beforeLink.(map[string]any)["state"] != "ready" {
		t.Fatalf("style reference manifest read failed: result=%#v err=%v", beforeLink, sourceReadErr)
	}
	initialManifestHash := asString(beforeLink.(map[string]any)["manifest_sha256"])
	var originalManifest map[string]any
	if err := readJSON(manifestPath, &originalManifest); err != nil {
		t.Fatal(err)
	}
	originalRights := asMap(originalManifest["rights"])
	linked, rpcErr := sourceStyleTransferLink(requestInput{
		WorkspaceRoot: root, SourceManifestRef: sourceRef, ExpectedManifestSHA256: initialManifestHash,
		StyleProfileID: profileID, StyleAuditID: auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
	})
	if rpcErr != nil || linked.(map[string]any)["state"] != "updated" {
		t.Fatalf("style profile/audit linkage failed: result=%#v err=%v", linked, rpcErr)
	}
	linkedManifest, rpcErr := sourceManifestGet(requestInput{WorkspaceRoot: root, SourceManifestRef: sourceRef})
	if rpcErr != nil {
		t.Fatalf("linked SourceManifest readback failed: %v", rpcErr)
	}
	linkedPayload := linkedManifest.(map[string]any)
	savedManifest := asMap(linkedPayload["manifest"])
	if !reflect.DeepEqual(originalRights, asMap(savedManifest["rights"])) {
		t.Fatalf("style linkage changed the source permission scopes: before=%#v after=%#v", originalRights, savedManifest["rights"])
	}
	styleTransfer := asMap(linkedPayload["style_transfer"])
	profileProjection, auditProjection := asMap(styleTransfer["profile"]), asMap(styleTransfer["audit"])
	if styleTransfer["profile_record_state"] != "ready" || profileProjection["source_hash_match"] != "match" ||
		styleTransfer["audit_record_state"] != "ready" || auditProjection["state"] != "approved" || auditProjection["target_freshness"] != "match" {
		t.Fatalf("SourceManifest did not read back current style evidence: %#v", styleTransfer)
	}
	linkedManifestSHA := asString(linkedPayload["manifest_sha256"])

	registered, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, Path: targetRelative,
		ArtifactID: artifactID, Renderer: "browser-code-fixture",
	})
	if rpcErr != nil {
		t.Fatalf("original target artifact registration failed: %v", rpcErr)
	}
	artifactItem := registered.(map[string]any)["artifact"].(artifact)
	if !artifactItem.Ready || artifactItem.SHA256 != outputSHA || artifactItem.Size != int64(len(outputBytes)) {
		t.Fatalf("registered target output identity changed: %#v", artifactItem)
	}
	qaResult, rpcErr := qualityVisual(requestInput{WorkspaceRoot: root, ProjectID: originProjectID, VideoPath: artifactItem.Path})
	if rpcErr != nil {
		t.Fatalf("original target visual QA failed to run: %v", rpcErr)
	}
	visual := qaResult.(visualReport)
	if !visual.OK || visual.Metrics["frames"] == nil || visual.Metrics["width"] != 320 || visual.Metrics["height"] != 240 {
		t.Fatalf("original target did not pass current visual QA/probe: %#v", visual)
	}
	qaEvidence := map[string]any{
		"schema": "himind.visual-qa-evidence.v1", "passed": visual.OK,
		"artifact_id": artifactItem.ID, "artifact_sha256": artifactItem.SHA256,
		"metrics": visual.Metrics, "checks": visual.Checks, "warnings": visual.Warnings, "fixture_only": true,
	}
	qaBytes, err := json.Marshal(qaEvidence)
	if err != nil {
		t.Fatal(err)
	}
	var normalizedQAEvidence map[string]any
	if err := json.Unmarshal(qaBytes, &normalizedQAEvidence); err != nil {
		t.Fatal(err)
	}
	qaEvidence = normalizedQAEvidence

	catalogResult, rpcErr := timelineMediaCatalogCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID})
	if rpcErr != nil {
		t.Fatalf("target Timeline media catalog failed: %v", rpcErr)
	}
	catalog := catalogResult.(map[string]any)
	mediaItems := catalog["items"].([]timelineMediaRef)
	if len(mediaItems) != 1 || mediaItems[0].ID != artifactItem.ID || mediaItems[0].SHA256 != outputSHA {
		t.Fatalf("Timeline catalog lost target output identity: %#v", catalog)
	}
	media := mediaItems[0]
	fps := int(parseRate(media.FPS))
	if fps <= 0 || media.DurationFrames <= 0 {
		t.Fatalf("Timeline catalog returned invalid target duration: %#v", media)
	}
	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: fps, Den: 1},
		DurationFrames: media.DurationFrames, Canvas: timelineCanvas{Width: media.Width, Height: media.Height},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Name: "Original style-transfer output", Clips: []timelineClip{{
			ID: "clip-style-output-r121", MediaID: media.ID, TrackID: "V1", StartFrame: 0,
			DurationFrames: media.DurationFrames, SourceOutFrame: media.DurationFrames, Speed: 1,
		}}}}, Media: []timelineMediaRef{media},
	}
	savedTimeline, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID, Timeline: timeline})
	if rpcErr != nil || savedTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("target Timeline save failed: result=%#v err=%v", savedTimeline, rpcErr)
	}
	readTimeline, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: originProjectID})
	if rpcErr != nil || readTimeline.(map[string]any)["state"] != "ready" {
		t.Fatalf("target Timeline readback failed: result=%#v err=%v", readTimeline, rpcErr)
	}
	verifiedTimeline := readTimeline.(map[string]any)["timeline"].(timelineDoc)
	if verifiedTimeline.Revision != 1 || verifiedTimeline.Tracks[0].Clips[0].MediaID != artifactItem.ID {
		t.Fatalf("Timeline readback lost the target artifact link: %#v", verifiedTimeline)
	}
	timelineSHA, err := fileSHA256(timelineStorePath(root, originProjectID))
	if err != nil {
		t.Fatal(err)
	}
	profilePath, err := atelierStyleArtifactPath(root, "style-profiles", profileID, "style-profile.json")
	if err != nil {
		t.Fatal(err)
	}
	profileSHA, err := fileSHA256(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	auditPath, err := atelierStyleArtifactPath(root, "style-audits", auditID, "style-audit.json")
	if err != nil {
		t.Fatal(err)
	}
	auditSHA, err := fileSHA256(auditPath)
	if err != nil {
		t.Fatal(err)
	}

	writeStyleTransferLineageAssetPack(t, root, outputBytes, sourceRef)
	pack, found := findAssetPack(root, packID, packVersion)
	if !found {
		t.Fatal("isolated style-transfer Asset Pack was not registered")
	}
	if validation := validateAssetPack(pack); validation["valid"] != true {
		t.Fatalf("isolated original-output Asset Pack is invalid: %#v", validation)
	}

	candidateResult, rpcErr := candidateSave(requestInput{
		WorkspaceRoot: root, ProjectID: originProjectID, CandidateType: "style_pack",
		SourceManifestRefs: []string{sourceRef},
		Changes: map[string]any{
			"style_profile_id": profileID, "style_audit_id": auditID,
			"asset_pack_id": packID, "asset_pack_version": packVersion, "resource_ids": []any{"style-output"},
			"output_artifact_id": artifactItem.ID, "output_artifact_sha256": outputSHA,
			"timeline_revision": verifiedTimeline.Revision,
		},
		Evidence: []any{
			map[string]any{"kind": "source-manifest", "ref": sourceRef, "sha256": linkedManifestSHA, "reference_video_sha256": referenceSHA},
			map[string]any{"kind": "style-profile", "id": profileID, "sha256": profileSHA, "source_sha256": referenceSHA},
			map[string]any{"kind": "style-audit", "id": auditID, "sha256": auditSHA, "target_video_sha256": outputSHA, "decision": "approved", "fixture_only": true},
			map[string]any{"kind": "video-artifact", "artifact_id": artifactItem.ID, "sha256": outputSHA, "fixture_only": true},
			map[string]any{"kind": "visual-qa", "artifact_id": artifactItem.ID, "artifact_sha256": outputSHA, "report": qaEvidence},
			map[string]any{"kind": "timeline", "project_id": originProjectID, "revision": verifiedTimeline.Revision, "sha256": timelineSHA, "media_id": artifactItem.ID, "clip_id": "clip-style-output-r121"},
		},
	})
	if rpcErr != nil {
		t.Fatalf("style-transfer candidate save failed: %v", rpcErr)
	}
	candidate := candidateResult.(map[string]any)["candidate"].(candidate)
	if candidate.Status != "proposed" || !reflect.DeepEqual(candidate.SourceManifestRefs, []string{sourceRef}) || len(candidate.Evidence) != 6 {
		t.Fatalf("candidate did not retain style/source/output lineage: %#v", candidate)
	}
	promoted, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: candidate.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "test-owned synthetic fixture", "approved_by": "test-fixture-only", "rights_basis": "source_manifests",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"}, "qa": qaEvidence,
			"contract": map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": packID, "version": packVersion},
		},
	})
	if rpcErr != nil || promoted.(map[string]any)["state"] != "promoted" {
		t.Fatalf("style-transfer candidate promotion failed: result=%#v err=%v", promoted, rpcErr)
	}
	asset := promoted.(map[string]any)["asset"].(reusableAsset)
	permissions := asMap(asset.Rights["permissions"])
	if asset.SourceProjectID != originProjectID || asset.CandidateID != candidate.ID || len(asset.SourceManifestRefs) != 1 || asset.SourceManifestRefs[0] != sourceRef ||
		asset.Rights["basis"] != "source_manifests" || asString(permissions[sourcePermissionCrossProject]) != "allowed" ||
		asString(permissions[sourcePermissionRedistribution]) != "allowed" || asString(permissions[sourcePermissionPublicOutput]) != "unknown" {
		t.Fatalf("promoted style asset lost its source rights or publication boundary: asset=%#v permissions=%#v", asset, permissions)
	}
	assetProfileEvidence, assetAuditEvidence := false, false
	for _, raw := range asset.Evidence {
		evidence := asMap(raw)
		if asString(evidence["kind"]) == "style-profile" && asString(evidence["source_sha256"]) == referenceSHA {
			assetProfileEvidence = true
		}
		if asString(evidence["kind"]) == "style-audit" && asString(evidence["target_video_sha256"]) == outputSHA {
			assetAuditEvidence = true
		}
	}
	if !assetProfileEvidence || !assetAuditEvidence || asString(asset.QA["artifact_sha256"]) != outputSHA || asset.QA["passed"] != true {
		t.Fatalf("promoted asset lost style profile/audit or output QA evidence: evidence=%#v qa=%#v", asset.Evidence, asset.QA)
	}

	packageOutput := filepath.ToSlash(filepath.Join("dist", packID+"-"+packVersion+".hmpack"))
	packaged, rpcErr := assetPackPackage(requestInput{
		WorkspaceRoot: root, PackID: packID, Version: packVersion, Output: packageOutput,
	})
	if rpcErr != nil || packaged.(map[string]any)["state"] != "packaged" || packaged.(map[string]any)["valid"] != true {
		t.Fatalf("style output Asset Pack packaging failed: result=%#v err=%v", packaged, rpcErr)
	}
	packagePayload := packaged.(map[string]any)
	packagePath := asString(packagePayload["package_path"])
	packageSHA := asString(packagePayload["package_sha256"])
	inspected, err := inspectAssetPackage(packagePath)
	if err != nil {
		t.Fatalf("inspect packaged style output: %v", err)
	}
	packedVideo, found := inspected.Files[packVideoPath]
	if !found || packedVideo.Size != int64(len(outputBytes)) || !strings.EqualFold(packedVideo.SHA256, outputSHA) {
		t.Fatalf(".hmpack did not include the original target video byte-for-byte: %#v", packedVideo)
	}
	videoEntries := 0
	for path, file := range inspected.Files {
		if strings.Contains(strings.ToLower(path), "reference") {
			t.Fatalf("reference video leaked into .hmpack: %s", path)
		}
		if strings.EqualFold(filepath.Ext(path), ".mp4") {
			videoEntries++
			if path != packVideoPath || file.SHA256 != outputSHA {
				t.Fatalf("unexpected packaged video resource: path=%s file=%#v", path, file)
			}
		}
	}
	if videoEntries != 1 {
		t.Fatalf(".hmpack must carry only the original target video resource, got %d video entries", videoEntries)
	}
	if len(inspected.Manifest.SourceRights) != 1 {
		t.Fatalf(".hmpack must retain exactly one source rights snapshot: %#v", inspected.Manifest.SourceRights)
	}
	packSourceRight := inspected.Manifest.SourceRights[0]
	if packSourceRight.SourceManifestRef != sourceRef || packSourceRight.SourceManifestSHA256 != linkedManifestSHA ||
		packSourceRight.CheckedScope != sourcePermissionRedistribution || packSourceRight.Permissions[sourcePermissionPublicOutput] != "unknown" {
		t.Fatalf(".hmpack source rights snapshot lost scope or manifest digest: %#v", packSourceRight)
	}

	relativePackage, err := filepath.Rel(root, packagePath)
	if err != nil {
		t.Fatal(err)
	}
	bound, rpcErr := reusableAssetPayloadBind(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version,
		PackagePath: filepath.ToSlash(relativePackage), PackageSHA256: packageSHA, ResourceIDs: []string{"style-output"},
	})
	if rpcErr != nil || bound.(map[string]any)["state"] != "bound" {
		t.Fatalf("style output .hmpack binding failed: result=%#v err=%v", bound, rpcErr)
	}
	binding := bound.(map[string]any)["binding"].(reusableAssetPayloadBinding)
	if binding.AssetSHA256 != asset.SHA256 || binding.PackageSHA256 != packageSHA || len(binding.SourceManifests) != 1 ||
		binding.SourceManifests[0].Ref != sourceRef || binding.SourceManifests[0].SHA256 != linkedManifestSHA ||
		len(binding.Resources) != 1 || binding.Resources[0].ID != "style-output" || len(binding.Resources[0].Files) != 1 ||
		binding.Resources[0].Files[0].SHA256 != outputSHA {
		t.Fatalf("payload binding lost source or output identity: %#v", binding)
	}

	addReusableAssetTargetProject(t, root, targetProjectID)
	resolved, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: targetProjectID,
	})
	if rpcErr != nil || resolved.(map[string]any)["state"] != "resolved" || resolved.(map[string]any)["payload_state"] != "package_available" {
		t.Fatalf("second-project style asset resolve failed: result=%#v err=%v", resolved, rpcErr)
	}
	materialized, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: targetProjectID, AssetID: asset.ID, Version: asset.Version,
	})
	if rpcErr != nil || materialized.(map[string]any)["state"] != "materialized" {
		t.Fatalf("second-project style asset materialization failed: result=%#v err=%v", materialized, rpcErr)
	}
	uses, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: targetProjectID})
	if rpcErr != nil {
		t.Fatalf("second-project style asset use query failed: %v", rpcErr)
	}
	usesPayload := uses.(map[string]any)
	items := usesPayload["items"].([]any)
	if usesPayload["total"] != 1 || len(items) != 1 || asString(items[0].(map[string]any)["state"]) != "verified" {
		t.Fatalf("second-project use record did not verify: %#v", usesPayload)
	}
	useRecord, ok := items[0].(map[string]any)["record"].(reusableAssetUseRecord)
	if !ok || useRecord.Scope != "cross_project" || useRecord.ProjectID != targetProjectID ||
		useRecord.SourceProjectID != originProjectID || useRecord.AssetID != asset.ID || useRecord.AssetVersion != asset.Version ||
		useRecord.PackageSHA256 != packageSHA || len(useRecord.SourceManifests) != 1 ||
		useRecord.SourceManifests[0].Ref != sourceRef || useRecord.SourceManifests[0].SHA256 != linkedManifestSHA ||
		len(useRecord.Resources) != 1 || useRecord.Resources[0].ID != "style-output" || len(useRecord.Resources[0].Files) != 1 ||
		useRecord.Resources[0].Files[0].SHA256 != outputSHA {
		t.Fatalf("verified use record lost style/source/package lineage: %#v", items[0])
	}
	materializedRoot := filepath.Join(root, metadataDir, projectDir, targetProjectID, "reusable-assets", asset.ID, asset.Version)
	materializedVideoPath := filepath.Join(materializedRoot, filepath.FromSlash(useRecord.Resources[0].Files[0].Path))
	materializedVideo, err := os.ReadFile(materializedVideoPath)
	if err != nil || fileSHA256Bytes(materializedVideo) != outputSHA || !reflect.DeepEqual(materializedVideo, outputBytes) {
		t.Fatalf("materialized second-project output differs from original target: path=%s err=%v", materializedVideoPath, err)
	}
}

func writeLineageStyleArtifact(t *testing.T, root, directory, id, filename string, value map[string]any) {
	t.Helper()
	path, err := atelierStyleArtifactPath(root, directory, id, filename)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(path, value); err != nil {
		t.Fatal(err)
	}
}

func writeStyleTransferLineageAssetPack(t *testing.T, root string, output []byte, sourceRef string) string {
	t.Helper()
	packRoot := filepath.Join(root, "asset-packs", "style-transfer-r121")
	for _, dir := range []string{"template", "preview", "media/style-output"} {
		if err := os.MkdirAll(filepath.Join(packRoot, filepath.FromSlash(dir)), 0755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]byte{
		"template/render.mjs":           []byte("export const fixture = true;\n"),
		"media/style-output/output.mp4": output,
	}
	for relative, data := range files {
		if err := os.WriteFile(filepath.Join(packRoot, filepath.FromSlash(relative)), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeTestJPEG(t, filepath.Join(packRoot, "preview", "sheet.jpg"))
	pack := assetPack{
		Schema: "himind.asset-pack.v1", ID: "style-transfer-r121", Version: "1.0.0",
		Name: "Style transfer fixture", License: "test-owned synthetic fixture",
		Resources: []assetResource{
			{ID: "template", Type: "template", Path: "template", Role: "render-template", Runtime: "browser-code", Entry: "render.mjs"},
			{ID: "preview", Type: "image", Path: "preview/sheet.jpg", Role: "preview", Mime: "image/jpeg"},
			{ID: "style-output", Type: "video", Path: "media/style-output", Role: "original-output", Mime: "video/mp4", SourceManifestRefs: []string{sourceRef}},
		},
		Entrypoints: []assetEntrypoint{{ID: "render", Resource: "template", Runtime: "browser-code", Entry: "render.mjs"}},
	}
	if err := writeJSON(filepath.Join(packRoot, assetPackManifestName), pack); err != nil {
		t.Fatal(err)
	}
	return packRoot
}

func fileSHA256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
