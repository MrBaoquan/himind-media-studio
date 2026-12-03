package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDramaProductionLineageReadsBackOneCreativeTakeAndReusableAsset(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	if _, err := toolPath("ffprobe"); err != nil {
		t.Skip("ffprobe not available")
	}

	root := t.TempDir()
	videoPath := filepath.Join(root, "drama-take.mp4")
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-loglevel", "error", "-f", "lavfi",
		"-i", "testsrc2=size=480x854:rate=24:duration=2",
		"-vf", "noise=alls=20:allf=t+u", "-frames:v", "48", "-c:v", "mpeg4", "-q:v", "1", "-pix_fmt", "yuv420p", "-an", "-y", videoPath,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate isolated drama take: %v: %s", err, output)
	}

	created, rpcErr := creativeCreate(requestInput{
		WorkspaceRoot: root, Title: "Synthetic Drama Lineage", Brief: map[string]any{"goal": "验证剧情生产记录身份链"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	creative := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{
		WorkspaceRoot: root, CreativeID: creative.ID, Section: "story",
		Value: map[string]any{"logline": "一名返乡青年在车站认出旧友", "episode_arc": []any{"离乡", "重逢", "抉择"}},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	_, rpcErr = creativeUpdate(requestInput{
		WorkspaceRoot: root, CreativeID: creative.ID, Section: "script",
		Value: map[string]any{"logline": "车站重逢", "beats": []any{map[string]any{"id": "beat-arrival", "title": "抵达车站", "duration_seconds": 2}}},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	_, rpcErr = creativeUpdate(requestInput{
		WorkspaceRoot: root, CreativeID: creative.ID, Section: "storyboard",
		Value: map[string]any{"shots": []any{map[string]any{
			"id": "shot-arrival", "shot": "wide", "beat_id": "beat-arrival", "duration_seconds": 2,
		}}},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}

	attached, rpcErr := shotAttachAsset(requestInput{
		WorkspaceRoot: root, CreativeID: creative.ID, ShotID: "shot-arrival", Path: videoPath,
		Provider: "test-fixture", Model: "ffmpeg-testsrc2", Status: "generated",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	creative, err = loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := asMapSlice(asMap(creative.Storyboard)["shots"])[0]
	takeID := asString(shot["selected_take_id"])
	if takeID == "" || asString(asMap(attached.(map[string]any)["shot"])["selected_take_id"]) != takeID {
		t.Fatalf("attached Take was not selected in the saved storyboard: %#v", shot)
	}

	qaResult, rpcErr := shotTakeQACapability(requestInput{
		WorkspaceRoot: root, CreativeID: creative.ID, ShotID: "shot-arrival", TakeID: takeID,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	qa := qaResult.(map[string]any)["qa"].(map[string]any)
	if qa["passed"] != true {
		t.Fatalf("synthetic test video must pass Take QA before timeline assembly: %#v", qa)
	}
	creative, err = loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot = asMapSlice(asMap(creative.Storyboard)["shots"])[0]
	takes := asMapSlice(shot["takes"])
	var selectedTake map[string]any
	for _, take := range takes {
		if asString(take["id"]) == takeID {
			selectedTake = take
			break
		}
	}
	if selectedTake == nil || asString(selectedTake["qa_status"]) != "passed" || asMap(selectedTake["qa"])["media_sha256"] != asString(selectedTake["sha256"]) {
		t.Fatalf("saved Take QA is not bound to the selected video bytes: %#v", selectedTake)
	}
	takePath := asString(selectedTake["path"])
	takeSHA := asString(selectedTake["sha256"])
	if takeSHA == "" {
		t.Fatalf("selected Take has no persisted media digest: %#v", selectedTake)
	}

	buildResult, rpcErr := timelineFromCreativeCapability(requestInput{WorkspaceRoot: root, CreativeID: creative.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	built := buildResult.(map[string]any)
	if built["state"] != "ready" || asInt(built["clip_count"]) != 1 {
		t.Fatalf("selected drama Take did not produce one Timeline clip: %#v", built)
	}
	generatedTimeline := built["timeline"].(timelineDoc)
	projectID := "project-drama-lineage"
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	projectItem := project{
		ID: projectID, Name: "Synthetic Drama Lineage", Mode: "template", Revision: 1,
		SourceCreativeID: creative.ID, SourceCreativeRevision: creative.Revision, SourceCreativeHash: creativeHash,
		CreatedAt: now(), UpdatedAt: now(),
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), projectItem)
	persistedProject, err := loadProject(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if persistedProject.SourceCreativeID != creative.ID || persistedProject.SourceCreativeRevision != creative.Revision || persistedProject.SourceCreativeHash != creativeHash {
		t.Fatalf("Project did not preserve the exact CreativePackage revision and digest: %#v", persistedProject)
	}
	_, rpcErr = timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Timeline: generatedTimeline})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	readTimeline, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	verifiedTimeline := readTimeline.(map[string]any)["timeline"].(timelineDoc)
	if verifiedTimeline.Revision != 1 || len(verifiedTimeline.Tracks) == 0 || len(verifiedTimeline.Tracks[0].Clips) != 1 {
		t.Fatalf("saved Timeline readback is incomplete: %#v", verifiedTimeline)
	}
	mediaSHA, err := fileSHA256(timelineStorePath(root, projectID))
	if err != nil {
		t.Fatal(err)
	}
	timelineID := "timeline-" + projectID

	writeAssetPackFixture(t, root)
	packManifestPath := filepath.Join(root, "asset-packs", "demo", assetPackManifestName)
	var pack assetPack
	if err := readJSON(packManifestPath, &pack); err != nil {
		t.Fatal(err)
	}
	pack.License = "test-fixture-only"
	pack.Resources = append(pack.Resources, assetResource{
		ID: "drama-take", Type: "video", Path: "media/drama", Role: "selected-drama-take",
		Mime: "video/mp4", Description: "Synthetic Take output for isolated drama asset lineage",
	})
	if err := writeJSON(packManifestPath, pack); err != nil {
		t.Fatal(err)
	}
	packVideoDir := filepath.Join(root, "asset-packs", "demo", "media", "drama")
	if err := os.MkdirAll(packVideoDir, 0755); err != nil {
		t.Fatal(err)
	}
	takeBytes, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	packVideoPath := filepath.Join(packVideoDir, "take.mp4")
	if err := os.WriteFile(packVideoPath, takeBytes, 0644); err != nil {
		t.Fatal(err)
	}
	takeInfo, err := os.Stat(videoPath)
	if err != nil {
		t.Fatal(err)
	}

	candidateResult, rpcErr := candidateSave(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, CandidateType: "template_variant",
		Changes: map[string]any{
			"creative_id": creative.ID, "creative_revision": creative.Revision, "creative_sha256": creativeHash,
			"shot_id": "shot-arrival", "take_id": takeID, "take_sha256": takeSHA,
			"timeline_id": timelineID, "timeline_revision": verifiedTimeline.Revision, "timeline_sha256": mediaSHA,
			"asset_pack_id": pack.ID, "asset_pack_version": pack.Version, "resource_ids": []any{"drama-take"},
		},
		Evidence: []any{
			map[string]any{"kind": "creative-package", "creative_id": creative.ID, "revision": creative.Revision, "sha256": creativeHash},
			map[string]any{"kind": "drama-take", "creative_id": creative.ID, "creative_revision": creative.Revision, "shot_id": "shot-arrival", "take_id": takeID, "sha256": takeSHA, "qa": qa},
			map[string]any{"kind": "timeline", "timeline_id": timelineID, "revision": verifiedTimeline.Revision, "sha256": mediaSHA, "take_id": takeID},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	candidateItem := candidateResult.(map[string]any)["candidate"].(candidate)
	if candidateItem.ProjectID != projectID || len(candidateItem.Evidence) != 3 {
		t.Fatalf("Candidate did not persist its drama production evidence: %#v", candidateItem)
	}
	readCandidate, rpcErr := candidateGet(requestInput{WorkspaceRoot: root, CandidateID: candidateItem.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	persistedCandidate := readCandidate.(map[string]any)["candidate"].(candidate)
	if asString(persistedCandidate.Changes["creative_id"]) != creative.ID ||
		asInt(persistedCandidate.Changes["creative_revision"]) != creative.Revision ||
		asString(persistedCandidate.Changes["creative_sha256"]) != creativeHash ||
		asString(persistedCandidate.Changes["shot_id"]) != "shot-arrival" ||
		asString(persistedCandidate.Changes["take_id"]) != takeID ||
		asString(persistedCandidate.Changes["take_sha256"]) != takeSHA ||
		asString(persistedCandidate.Changes["timeline_id"]) != timelineID ||
		asInt(persistedCandidate.Changes["timeline_revision"]) != verifiedTimeline.Revision ||
		asString(persistedCandidate.Changes["timeline_sha256"]) != mediaSHA ||
		asString(persistedCandidate.Changes["asset_pack_id"]) != pack.ID ||
		asString(persistedCandidate.Changes["asset_pack_version"]) != pack.Version ||
		len(asAnySlice(persistedCandidate.Changes["resource_ids"])) != 1 || asAnySlice(persistedCandidate.Changes["resource_ids"])[0] != "drama-take" {
		t.Fatalf("Candidate readback lost the CreativePackage/Take/Timeline identity chain: %#v", persistedCandidate.Changes)
	}
	assertDramaLineageEvidence(t, persistedCandidate.Evidence, creative.ID, creative.Revision, creativeHash, "shot-arrival", takeID, takeSHA, timelineID, verifiedTimeline.Revision, mediaSHA)
	promotion, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: candidateItem.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "test-fixture-only", "approved_by": "test-fixture", "rights_basis": "creator_owned",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": qa["passed"], "take_id": takeID, "media_sha256": qa["media_sha256"]},
			"contract":    map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": pack.ID, "version": pack.Version},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	promoted := promotion.(map[string]any)
	if promoted["state"] != "promoted" {
		t.Fatalf("QA-approved synthetic drama Candidate was not promoted: %#v", promoted)
	}
	asset := promoted["asset"].(reusableAsset)
	assetPath, err := reusableAssetFile(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	var persistedAsset reusableAsset
	if err := readJSON(assetPath, &persistedAsset); err != nil {
		t.Fatal(err)
	}
	if persistedAsset.CandidateID != candidateItem.ID || persistedAsset.SHA256 == "" || reusableAssetDigest(persistedAsset) != persistedAsset.SHA256 || asMap(persistedAsset.QA)["take_id"] != takeID {
		t.Fatalf("reusable asset lost its Candidate or QA Take identity: %#v", persistedAsset)
	}
	assetPermissions := asMap(persistedAsset.Rights["permissions"])
	if assetPermissions[sourcePermissionCrossProject] != "allowed" ||
		assetPermissions[sourcePermissionPublicOutput] != "unknown" ||
		assetPermissions[sourcePermissionRedistribution] != "unknown" {
		t.Fatalf("cross-project reuse must not infer public output or redistribution rights: %#v", assetPermissions)
	}
	assetContract := asMap(persistedAsset.Contract)
	if asString(assetContract["schema"]) != reusableAssetPackContractSchema || asString(assetContract["pack_id"]) != pack.ID || asString(assetContract["version"]) != pack.Version {
		t.Fatalf("reusable asset lost its exact drama Asset Pack contract: %#v", persistedAsset.Contract)
	}
	assertDramaLineageEvidence(t, persistedAsset.Evidence, creative.ID, creative.Revision, creativeHash, "shot-arrival", takeID, takeSHA, timelineID, verifiedTimeline.Revision, mediaSHA)

	packaged, rpcErr := assetPackPackage(requestInput{
		WorkspaceRoot: root, PackID: pack.ID, Version: pack.Version, Output: "dist/drama-take.hmpack",
	})
	if rpcErr != nil || packaged.(map[string]any)["valid"] != true || packaged.(map[string]any)["state"] != "packaged" {
		t.Fatalf("drama Take Asset Pack packaging failed: result=%#v err=%v", packaged, rpcErr)
	}
	packagePayload := packaged.(map[string]any)
	packagePath := packagePayload["package_path"].(string)
	packageSHA256 := asString(packagePayload["package_sha256"])
	inspected, err := inspectAssetPackage(packagePath)
	if err != nil {
		t.Fatalf("inspect drama Take Asset Pack: %v", err)
	}
	packagedTake, ok := inspected.Files["media/drama/take.mp4"]
	if !ok || packagedTake.Size != takeInfo.Size() || packagedTake.SHA256 != takeSHA {
		t.Fatalf("drama Asset Pack does not contain the selected Take bytes: %#v", packagedTake)
	}

	targetProjectID := "project-drama-reuse-target"
	addReusableAssetTargetProject(t, root, targetProjectID)
	relativePackagePath, err := filepath.Rel(root, packagePath)
	if err != nil {
		t.Fatal(err)
	}
	bound, rpcErr := reusableAssetPayloadBind(requestInput{
		WorkspaceRoot: root, AssetID: persistedAsset.ID, Version: persistedAsset.Version,
		PackagePath: filepath.ToSlash(relativePackagePath), PackageSHA256: packageSHA256,
		ResourceIDs: []string{"drama-take"},
	})
	if rpcErr != nil || bound.(map[string]any)["state"] != "bound" {
		t.Fatalf("drama reusable asset payload binding failed: result=%#v err=%v", bound, rpcErr)
	}
	binding := bound.(map[string]any)["binding"].(reusableAssetPayloadBinding)
	if binding.AssetID != persistedAsset.ID || binding.AssetVersion != persistedAsset.Version || binding.AssetSHA256 != persistedAsset.SHA256 ||
		binding.PackID != pack.ID || binding.PackVersion != pack.Version || binding.PackageSHA256 != packageSHA256 ||
		len(binding.Resources) != 1 || binding.Resources[0].ID != "drama-take" || len(binding.Resources[0].Files) != 1 || binding.Resources[0].Files[0].SHA256 != takeSHA {
		t.Fatalf("drama reusable asset binding lost package or Take identity: %#v", binding)
	}
	resolved, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, ProjectID: targetProjectID, AssetID: persistedAsset.ID, Version: persistedAsset.Version,
	})
	if rpcErr != nil || resolved.(map[string]any)["state"] != "resolved" || resolved.(map[string]any)["scope"] != "cross_project" {
		t.Fatalf("drama reusable asset did not resolve for the target project: result=%#v err=%v", resolved, rpcErr)
	}
	materialized, rpcErr := reusableAssetMaterialize(requestInput{
		WorkspaceRoot: root, ProjectID: targetProjectID, AssetID: persistedAsset.ID, Version: persistedAsset.Version,
	})
	if rpcErr != nil || materialized.(map[string]any)["state"] != "materialized" {
		t.Fatalf("drama reusable asset materialization failed: result=%#v err=%v", materialized, rpcErr)
	}
	materializedTakePath := filepath.Join(root, metadataDir, projectDir, targetProjectID, "reusable-assets", persistedAsset.ID, persistedAsset.Version, "resources", "drama-take", "take.mp4")
	materializedTakeSHA, err := fileSHA256(materializedTakePath)
	if err != nil || materializedTakeSHA != takeSHA {
		t.Fatalf("materialized drama Take digest changed: got=%s want=%s err=%v", materializedTakeSHA, takeSHA, err)
	}
	uses, rpcErr := reusableAssetUses(requestInput{WorkspaceRoot: root, ProjectID: targetProjectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	usesPayload := uses.(map[string]any)
	items := usesPayload["items"].([]any)
	if usesPayload["total"] != 1 || len(items) != 1 || items[0].(map[string]any)["state"] != "verified" {
		t.Fatalf("target project drama asset use did not verify: %#v", usesPayload)
	}
	useRecord := items[0].(map[string]any)["record"].(reusableAssetUseRecord)
	if useRecord.ProjectID != targetProjectID || useRecord.SourceProjectID != projectID || useRecord.Scope != "cross_project" ||
		useRecord.AssetID != persistedAsset.ID || useRecord.AssetVersion != persistedAsset.Version || useRecord.AssetSHA256 != persistedAsset.SHA256 ||
		useRecord.BindingSHA256 != binding.SHA256 || useRecord.PackID != pack.ID || useRecord.PackVersion != pack.Version || useRecord.PackageSHA256 != packageSHA256 ||
		len(useRecord.Resources) != 1 || useRecord.Resources[0].ID != "drama-take" || len(useRecord.Resources[0].Files) != 1 ||
		useRecord.Resources[0].Files[0].Size != takeInfo.Size() || useRecord.Resources[0].Files[0].SHA256 != takeSHA {
		t.Fatalf("verified drama use record lost cross-project asset or Take identity: %#v", useRecord)
	}

	record := map[string]any{
		"schema": "himind.production-record.v1", "id": "production-drama-lineage", "revision": 1,
		"created_at": now(), "status": "reviewed", "workflow_run_id": "workflow_run_drama-lineage-001",
		"workflow":     map[string]any{"id": "workflow.drama.short", "version": "1.0.0", "family": "drama", "mode": "deterministic"},
		"creative":     map[string]any{"creative_id": creative.ID, "revision": creative.Revision},
		"inputs":       map[string]any{"creative_sha256": creativeHash, "shot_id": "shot-arrival", "take_id": takeID, "take_sha256": takeSHA, "take_qa_id": "qa-" + takeID, "take_qa_media_sha256": asString(qa["media_sha256"])},
		"timeline":     map[string]any{"id": timelineID, "version": verifiedTimeline.Schema, "revision": verifiedTimeline.Revision, "sha256": mediaSHA},
		"assets":       []any{},
		"deliverables": []any{map[string]any{"id": "deliverable-" + takeID, "kind": "video/mp4", "path": takePath, "sha256": takeSHA}},
		"qa_reports":   []any{map[string]any{"id": "qa-" + takeID, "status": "passed", "blocking_count": 0}},
		"approvals":    []any{map[string]any{"id": "approval-drama-1", "revision": 1, "approved_by": "test-fixture", "approved_at": now(), "scope": "render"}},
		"costs":        map[string]any{"currency": "USD", "estimated_usd": 0, "actual_usd": 0},
		"lineage": map[string]any{
			"parent_production_ids": []any{}, "source_manifest_ids": []any{}, "generator_manifest_ids": []any{},
			"candidate_ids": []any{candidateItem.ID}, "task_ids": []any{},
			"source_creative_id": creative.ID, "source_creative_revision": creative.Revision,
		},
		"metadata": map[string]any{
			"reusable_asset_id": persistedAsset.ID, "reusable_asset_version": persistedAsset.Version, "reusable_asset_sha256": persistedAsset.SHA256,
			"asset_pack_id": pack.ID, "asset_pack_version": pack.Version, "asset_package_sha256": packageSHA256,
			"asset_binding_sha256": binding.SHA256, "target_project_id": targetProjectID, "target_use_record_sha256": useRecord.SHA256,
		},
	}
	if issues := validateProductionRecord(record); len(issues) != 0 {
		t.Fatalf("linked drama ProductionRecord did not validate: %#v", issues)
	}
	written, rpcErr := productionRecordCapability(requestInput{WorkspaceRoot: root, Document: record})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if written.(map[string]any)["state"] != "recorded" {
		t.Fatalf("ProductionRecord was not saved: %#v", written)
	}
	readRecord, rpcErr := productionGetCapability(requestInput{WorkspaceRoot: root, ProductionID: "production-drama-lineage"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	persistedRecord := readRecord.(map[string]any)["production"].(map[string]any)
	creativeRef := asMap(persistedRecord["creative"])
	timelineRef := asMap(persistedRecord["timeline"])
	lineage := asMap(persistedRecord["lineage"])
	deliverable := asMapSlice(persistedRecord["deliverables"])[0]
	qaReport := asMapSlice(persistedRecord["qa_reports"])[0]
	assetRef := asMap(persistedRecord["metadata"])
	if asString(creativeRef["creative_id"]) != creative.ID || asInt(creativeRef["revision"]) != creative.Revision ||
		asString(lineage["source_creative_id"]) != creative.ID || asInt(lineage["source_creative_revision"]) != creative.Revision {
		t.Fatalf("ProductionRecord lost the exact saved CreativePackage revision: %#v", persistedRecord)
	}
	inputs := asMap(persistedRecord["inputs"])
	if asString(inputs["creative_sha256"]) != creativeHash || asString(inputs["take_id"]) != takeID ||
		asString(inputs["take_sha256"]) != takeSHA || asString(inputs["take_qa_id"]) != "qa-"+takeID ||
		asString(inputs["take_qa_media_sha256"]) != takeSHA {
		t.Fatalf("ProductionRecord lost the CreativePackage/Take/QA digest chain: %#v", inputs)
	}
	if asString(timelineRef["id"]) != timelineID || asInt(timelineRef["revision"]) != verifiedTimeline.Revision || asString(timelineRef["sha256"]) != mediaSHA {
		t.Fatalf("ProductionRecord lost the read-back Timeline identity: %#v", timelineRef)
	}
	if len(asStringSlice(lineage["candidate_ids"])) != 1 || asStringSlice(lineage["candidate_ids"])[0] != candidateItem.ID ||
		asString(deliverable["sha256"]) != takeSHA || asString(qaReport["id"]) != "qa-"+takeID || qaReport["status"] != "passed" {
		t.Fatalf("ProductionRecord Candidate/Take/QA references diverged: %#v", persistedRecord)
	}
	if asString(assetRef["reusable_asset_id"]) != persistedAsset.ID || asString(assetRef["reusable_asset_version"]) != persistedAsset.Version || asString(assetRef["reusable_asset_sha256"]) != persistedAsset.SHA256 {
		t.Fatalf("ProductionRecord lost the promoted reusable asset identity: %#v", assetRef)
	}
	if asString(assetRef["asset_pack_id"]) != pack.ID || asString(assetRef["asset_pack_version"]) != pack.Version ||
		asString(assetRef["asset_package_sha256"]) != packageSHA256 || asString(assetRef["asset_binding_sha256"]) != binding.SHA256 ||
		asString(assetRef["target_project_id"]) != targetProjectID || asString(assetRef["target_use_record_sha256"]) != useRecord.SHA256 {
		t.Fatalf("ProductionRecord lost the Asset Pack and second-project use lineage: %#v", assetRef)
	}
}

func assertDramaLineageEvidence(t *testing.T, evidence []any, creativeID string, creativeRevision int, creativeSHA string, shotID string, takeID string, takeSHA string, timelineID string, timelineRevision int, timelineSHA string) {
	t.Helper()
	if len(evidence) != 3 {
		t.Fatalf("expected exactly three Candidate evidence entries, got %#v", evidence)
	}
	byKind := make(map[string]map[string]any, len(evidence))
	for _, raw := range evidence {
		item := asMap(raw)
		kind := asString(item["kind"])
		if kind == "" {
			t.Fatalf("Candidate evidence is missing its kind: %#v", raw)
		}
		if _, exists := byKind[kind]; exists {
			t.Fatalf("duplicate Candidate evidence kind %q: %#v", kind, evidence)
		}
		byKind[kind] = item
	}
	if len(byKind) != 3 {
		t.Fatalf("expected CreativePackage, Take, and Timeline evidence, got %#v", evidence)
	}

	creative := byKind["creative-package"]
	if asString(creative["creative_id"]) != creativeID || asInt(creative["revision"]) != creativeRevision || asString(creative["sha256"]) != creativeSHA {
		t.Fatalf("CreativePackage evidence identity mismatch: %#v", creative)
	}
	take := byKind["drama-take"]
	qa := asMap(take["qa"])
	if asString(take["creative_id"]) != creativeID || asInt(take["creative_revision"]) != creativeRevision ||
		asString(take["shot_id"]) != shotID || asString(take["take_id"]) != takeID || asString(take["sha256"]) != takeSHA ||
		asString(qa["take_id"]) != takeID || asString(qa["media_sha256"]) != takeSHA || qa["passed"] != true {
		t.Fatalf("Take/QA evidence identity mismatch: %#v", take)
	}
	timeline := byKind["timeline"]
	if asString(timeline["timeline_id"]) != timelineID || asInt(timeline["revision"]) != timelineRevision ||
		asString(timeline["sha256"]) != timelineSHA || asString(timeline["take_id"]) != takeID {
		t.Fatalf("Timeline evidence identity mismatch: %#v", timeline)
	}
}
