package main

import (
	"fmt"
	"testing"
)

func TestShotVideoJobUpdatePersistsWithoutWholeStoryboardRewrite(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "视频任务测试", Brief: map[string]any{"goal": "验证视频任务状态持久化"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{
		WorkspaceRoot: root,
		CreativeID:    item.ID,
		Section:       "storyboard",
		Value: map[string]any{"shots": []any{map[string]any{
			"id": "shot1", "shot": "establishing", "duration_seconds": 5,
			"provider": "ai.video", "prompt": "夜色中的控制室，缓慢推进", "status": "planned",
		}}},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result, rpcErr := shotVideoJobUpdate(requestInput{
		WorkspaceRoot:   root,
		CreativeID:      item.ID,
		ShotID:          "shot1",
		JobID:           "media_job_test",
		Status:          "running",
		Progress:        37,
		Provider:        "ai.video",
		Model:           "doubao-seedance-2-0-mini-260615",
		Prompt:          "夜色中的控制室，缓慢推进",
		ReferenceAssets: []string{"shot-assets/shot1.png"},
		DurationSeconds: 5,
		Manifest: map[string]any{
			"video_request_fingerprint": "fp-test",
			"resolution":                "720p",
			"style_transfer_reference": map[string]any{
				"schema":                 "himind.style-transfer-reference.v1",
				"style_profile_id":       "style-source-test",
				"source_manifest_sha256": "source-manifest-version-test",
			},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result.(map[string]any)["state"] != "running" {
		t.Fatalf("unexpected result: %#v", result)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	if shot["video_job_id"] != "media_job_test" || shot["video_job_state"] != "running" || shot["status"] != "generating" {
		t.Fatalf("job state not persisted: %#v", shot)
	}
	manifest := asMap(shot["generation_manifest"])
	if manifest["video_request_fingerprint"] != "fp-test" || manifest["resolution"] != "720p" {
		t.Fatalf("manifest not merged: %#v", manifest)
	}
	job := asMap(shot["video_job"])
	jobStyleReference := asMap(job["style_transfer_reference"])
	if asString(jobStyleReference["style_profile_id"]) != "style-source-test" || asString(jobStyleReference["source_manifest_sha256"]) != "source-manifest-version-test" {
		t.Fatalf("video job lost style reference lineage: %#v", job)
	}
	_, rpcErr = shotVideoJobUpdate(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", JobID: "media_job_test", Status: "failed", Progress: 100,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot = asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	job = asMap(shot["video_job"])
	jobStyleReference = asMap(job["style_transfer_reference"])
	if asString(jobStyleReference["style_profile_id"]) != "style-source-test" {
		t.Fatalf("video job status update discarded style reference lineage: %#v", job)
	}
	_, rpcErr = shotVideoJobUpdate(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", JobID: "media_job_test", Status: "succeeded", Progress: 100,
		Manifest: map[string]any{
			"video_job_state":                 "succeeded",
			"output_style_audit_state":        "completed",
			"output_style_audit_id":           "audit-output-test",
			"output_style_audit_path":         ".himind-media/style-audits/output/report.json",
			"output_style_audit_decision":     "needs_review",
			"output_style_audit_review_state": "required",
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot = asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	manifest = asMap(shot["generation_manifest"])
	if shot["video_job_state"] != "succeeded" || asString(manifest["artifact_id"]) != "" ||
		asString(manifest["output_style_audit_id"]) != "audit-output-test" ||
		asString(manifest["output_style_audit_review_state"]) != "required" {
		t.Fatalf("success and output audit must persist without a project artifact: %#v", shot)
	}
}

func TestShotVideoJobUpdatesMatchingCandidateTake(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "候选任务", Brief: map[string]any{"goal": "候选 Take 更新"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "shot": "video", "duration_seconds": 5, "provider": "ai.video", "status": "generated", "selected_take_id": "take-selected",
		"generation_manifest": map[string]any{"video_job_id": "job-selected", "selected": true},
		"takes": []any{
			map[string]any{"id": "take-selected", "status": "selected", "path": "selected.mp4", "generation_manifest": map[string]any{"video_job_id": "job-selected"}},
			map[string]any{"id": "take-candidate", "status": "candidate", "path": "candidate.mp4", "generation_manifest": map[string]any{"video_job_id": "job-candidate"}},
		},
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	_, rpcErr = shotVideoJobUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", JobID: "job-candidate", Status: "succeeded", Progress: 100, Provider: "ai.video", Model: "test", Manifest: map[string]any{
		"artifact_id":                          "artifact-candidate",
		"style_transfer_reference":             map[string]any{"style_profile_id": "style-candidate", "reference_style_audit_id": "audit-reference", "source_manifest_sha256": "source-hash-candidate"},
		"output_style_audit_state":             "completed",
		"output_style_audit_id":                "audit-generated-candidate",
		"output_style_audit_path":              ".himind-media/style-audits/generated/report.json",
		"output_style_audit_decision":          "approved",
		"output_style_audit_review_state":      "not_required",
		"output_style_audit_target_video_path": "candidate.mp4",
	}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, _ := loadCreative(root, item.ID)
	shot := asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	takes := asMapSlice(shot["takes"])
	candidateManifest := asMap(takes[1]["generation_manifest"])
	candidateStyleReference := asMap(candidateManifest["style_transfer_reference"])
	if asString(candidateManifest["artifact_id"]) != "artifact-candidate" || asString(candidateStyleReference["style_profile_id"]) != "style-candidate" ||
		asString(candidateStyleReference["reference_style_audit_id"]) != "audit-reference" ||
		asString(candidateManifest["output_style_audit_id"]) != "audit-generated-candidate" ||
		asString(candidateManifest["output_style_audit_target_video_path"]) != "candidate.mp4" ||
		asString(candidateManifest["output_style_audit_review_state"]) != "not_required" {
		t.Fatalf("candidate take manifest not updated: %#v", takes)
	}
	rootManifest := asMap(shot["generation_manifest"])
	if asString(rootManifest["video_job_id"]) != "job-selected" || asString(rootManifest["artifact_id"]) != "" {
		t.Fatalf("selected take manifest must not be replaced: %#v", rootManifest)
	}
}

func TestShotVideoJobTerminalStatesPersist(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "终态任务", Brief: map[string]any{"goal": "验证失败取消完成状态"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "provider": "ai.video", "status": "planned", "duration_seconds": 5,
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	for index, state := range []string{"failed", "canceled", "succeeded"} {
		jobID := fmt.Sprintf("job-%s", state)
		_, rpcErr = shotVideoJobUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", JobID: jobID, Status: state, Progress: index * 50, Provider: "ai.video", Error: map[bool]string{true: "provider failed", false: ""}[state == "failed"]})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		loaded, err := loadCreative(root, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		shot := asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
		if asString(shot["video_job_id"]) != jobID || asString(shot["video_job_state"]) != state {
			t.Fatalf("terminal state %s not persisted: %#v", state, shot)
		}
	}
}
