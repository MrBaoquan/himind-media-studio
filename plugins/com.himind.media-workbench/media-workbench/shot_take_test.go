package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShotTakesAreAppendOnlyAndSelectable(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "Take 测试", Brief: map[string]any{"goal": "验证候选镜头"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "shot": "medium", "duration_seconds": 5, "provider": "ai.video", "prompt": "角色转身", "status": "planned",
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	takeA := filepath.Join(root, "take-a.mp4")
	takeB := filepath.Join(root, "take-b.mp4")
	if err := os.WriteFile(takeA, []byte("video-a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(takeB, []byte("video-b"), 0644); err != nil {
		t.Fatal(err)
	}
	for index, path := range []string{takeA, takeB} {
		manifest := map[string]any{"video_job_id": "job-" + string(rune('a'+index)), "requested_resolution": "480p"}
		_, rpcErr = shotAttachAsset(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", Path: path,
			Provider: "ai.video", Model: "doubao-seedance-test", Prompt: "角色转身", Status: "generated", Manifest: manifest})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	takes := asMapSlice(shot["takes"])
	if len(takes) != 2 {
		t.Fatalf("expected 2 takes, got %#v", takes)
	}
	firstID := asString(takes[0]["id"])
	secondID := asString(takes[1]["id"])
	if asString(shot["selected_take_id"]) != firstID || asString(takes[1]["status"]) != "candidate" {
		t.Fatalf("first take should stay selected: %#v", shot)
	}
	_, rpcErr = shotTakeSelectCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", TakeID: secondID, TakeAction: "select"})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "尚未通过检查") {
		t.Fatalf("video Take without QA must not be adopted: %#v", rpcErr)
	}
	secondPath := asString(takes[1]["path"])
	secondHash, err := fileSHA256(filepath.Join(root, filepath.FromSlash(secondPath)))
	if err != nil {
		t.Fatal(err)
	}
	takes[1]["qa_status"] = "passed"
	takes[1]["qa"] = map[string]any{"passed": true, "media_sha256": secondHash}
	takes[1]["sha256"] = secondHash
	shot["takes"] = anyMapSlice(takes)
	shots := asMapSlice(asMap(loaded.Storyboard)["shots"])
	shots[0] = shot
	storyboard := asMap(loaded.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	loaded.Storyboard = storyboard
	if err := writeCreative(root, &loaded); err != nil {
		t.Fatal(err)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondPathOnDisk := filepath.Join(root, filepath.FromSlash(secondPath))
	if err := os.WriteFile(secondPathOnDisk, []byte("video-b-replaced-after-qa"), 0644); err != nil {
		t.Fatal(err)
	}
	staleResult, staleErr := shotTakeSelectCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt, ShotID: "shot1", TakeID: secondID, TakeAction: "select"})
	if staleErr == nil || !strings.Contains(staleErr.Message, "检查报告已失效") {
		t.Fatalf("take selection must reject media changed after QA: result=%#v error=%#v", staleResult, staleErr)
	}
	if err := os.WriteFile(secondPathOnDisk, []byte("video-b"), 0644); err != nil {
		t.Fatal(err)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	selected, rpcErr := shotTakeSelectCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt, ShotID: "shot1", TakeID: secondID, TakeAction: "select"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	selectedShot := selected.(map[string]any)["shot"].(map[string]any)
	if asString(selectedShot["selected_take_id"]) != secondID {
		t.Fatalf("take selection failed: %#v", selectedShot)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot = asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	if asString(shot["selected_take_id"]) != secondID || asString(asMap(shot["generation_manifest"])["video_job_id"]) != "job-b" {
		t.Fatalf("selected take was not promoted: %#v", shot)
	}
}

func TestLegacyVideoShotBackfillsOneSelectedTake(t *testing.T) {
	root := t.TempDir()
	_, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "旧视频", Brief: map[string]any{"goal": "兼容旧数据"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	items, _ := os.ReadDir(filepath.Join(root, metadataDir, creativeDir))
	itemID := items[0].Name()
	path := filepath.Join(root, ".himind-media", "creatives", itemID, "assets", "shot1", "legacy.mp4")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("legacy-video"), 0644); err != nil {
		t.Fatal(err)
	}
	rel := filepath.ToSlash(filepath.Join(".himind-media", "creatives", itemID, "assets", "shot1", "legacy.mp4"))
	writeCreativeTestJSON(t, filepath.Join(creativeRoot(root, itemID), "creative.json"), map[string]any{
		"version": creativePackageVersion, "id": itemID, "revision": 2, "status": "draft", "title": "旧视频",
		"brief": map[string]any{"goal": "兼容旧数据"}, "research": map[string]any{"mode": "none", "claims": []any{}, "sources": []any{}},
		"story": map[string]any{}, "characters": map[string]any{"items": []any{}}, "scenes": map[string]any{"items": []any{}}, "assets": map[string]any{"items": []any{}},
		"script": map[string]any{"beats": []any{}}, "storyboard": map[string]any{"shots": []any{map[string]any{
			"id": "shot1", "provider": "ai.video", "status": "generated", "asset_refs": []any{rel},
			"generation_manifest": map[string]any{"path": rel, "sha256": "legacy-sha", "video_job_id": "legacy-job", "provider": "ai.video"},
		}}},
		"production": map[string]any{"mode": "code", "duration_seconds": 5}, "approval": map[string]any{"approved_revision": 0}, "links": map[string]any{},
	})
	loaded, err := loadCreative(root, itemID)
	if err != nil {
		t.Fatal(err)
	}
	shot := asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	takes := asMapSlice(shot["takes"])
	if len(takes) != 1 || asString(takes[0]["status"]) != "selected" || asString(shot["selected_take_id"]) == "" {
		t.Fatalf("legacy take backfill failed: %#v", shot)
	}
}

func TestNormalizeShotTakesDropsInvalidVideoKindAndRepairsSelection(t *testing.T) {
	shot := map[string]any{
		"id": "shot06", "selected_take_id": "take-image",
		"takes": []any{
			map[string]any{"id": "take-image", "kind": "video", "status": "selected", "path": "assets/scene.jpg"},
			map[string]any{"id": "take-video", "kind": "video", "status": "candidate", "path": "assets/shot06.mp4"},
		},
	}
	normalizeShotTakes(shot)
	takes := asMapSlice(shot["takes"])
	if len(takes) != 1 || asString(takes[0]["id"]) != "take-video" || asString(takes[0]["status"]) != "selected" {
		t.Fatalf("invalid video take was not removed and selection repaired: %#v", shot)
	}
	if asString(shot["selected_take_id"]) != "take-video" {
		t.Fatalf("selected_take_id still points to invalid take: %#v", shot)
	}
}

func TestNormalizeShotTakesClearsStaleSelectionWhenNoValidTakeRemains(t *testing.T) {
	shot := map[string]any{
		"id": "shot04", "selected_take_id": "take-image",
		"takes": []any{map[string]any{"id": "take-image", "kind": "video", "status": "selected", "path": "assets/scene.jpg"}},
	}
	normalizeShotTakes(shot)
	if len(asMapSlice(shot["takes"])) != 0 || asString(shot["selected_take_id"]) != "" {
		t.Fatalf("stale selection was not cleared: %#v", shot)
	}
}

func TestNormalizeShotTakesPreservesCandidatesWithoutSelection(t *testing.T) {
	shot := map[string]any{
		"id": "shot08", "selected_take_id": "",
		"takes": []any{
			map[string]any{"id": "take-a", "kind": "image", "status": "candidate", "path": "assets/take-a.png"},
			map[string]any{"id": "take-b", "kind": "image", "status": "candidate", "path": "assets/take-b.png"},
		},
	}

	normalizeShotTakes(shot)

	if asString(shot["selected_take_id"]) != "" {
		t.Fatalf("normalization should not choose a candidate: %#v", shot)
	}
	for _, take := range asMapSlice(shot["takes"]) {
		if asString(take["status"]) != "candidate" {
			t.Fatalf("unselected take should remain a candidate: %#v", take)
		}
	}
}

func TestSelectingNewTakeResolvesRequestedContinuityRetake(t *testing.T) {
	shot := map[string]any{
		"id": "shot07", "selected_take_id": "take-old",
		"takes": []any{
			map[string]any{"id": "take-old", "kind": "video", "status": "selected", "path": "assets/shot07-old.mp4"},
			map[string]any{"id": "take-new", "kind": "video", "status": "candidate", "path": "assets/shot07-new.mp4", "sha256": strings.Repeat("a", 64)},
		},
		"retake_task":       map[string]any{"id": "retake-1", "state": "requested", "target_take_id": "take-old"},
		"continuity_review": map[string]any{"schema": continuityReviewSchema, "status": "retake"},
		"continuity":        map[string]any{"review_status": "retake", "previous_shot_id": "shot06"},
	}
	resolveContinuityRetakeOnTakeSelection(shot, "take-old", "reviewer")
	if asString(asMap(shot["retake_task"])["state"]) != "requested" {
		t.Fatalf("reselecting the rejected take must not resolve the retake: %#v", shot)
	}
	if len(asMap(shot["continuity_review"])) == 0 {
		t.Fatalf("reselecting the rejected take must not erase the prior review: %#v", shot)
	}
	resolveContinuityRetakeOnTakeSelection(shot, "take-new", "reviewer")
	task := asMap(shot["retake_task"])
	if asString(task["state"]) != "resolved" || asString(task["resolved_take_id"]) != "take-new" || asString(task["resolved_by"]) != "reviewer" {
		t.Fatalf("selecting a different archived take must resolve the retake with provenance: %#v", task)
	}
	if len(asMap(shot["continuity_review"])) != 0 || asString(asMap(shot["continuity"])["review_status"]) != "pending" {
		t.Fatalf("new take must require a fresh continuity review: %#v", shot)
	}
}

func TestUpsertShotTakeExplicitSelectionPromotesNewImage(t *testing.T) {
	shot := map[string]any{
		"id": "shot1", "selected_take_id": "take-old",
		"takes": []any{map[string]any{"id": "take-old", "status": "selected", "kind": "image", "path": "old.png", "sha256": "old-hash"}},
	}
	manifest := map[string]any{"artifact_id": "artifact-new"}
	take := upsertShotTake(shot, requestInput{Status: "selected", Provider: "deterministic", Model: "image.crop"}, "new.png", "new-hash", manifest, ".png")
	if got := asString(shot["selected_take_id"]); got != asString(take["id"]) {
		t.Fatalf("new explicitly selected take was not promoted: %#v", shot)
	}
	takes := asMapSlice(shot["takes"])
	if len(takes) != 2 || asString(takes[0]["status"]) != "candidate" || asString(takes[1]["status"]) != "selected" {
		t.Fatalf("take statuses were not updated: %#v", takes)
	}
	if got := asString(asMap(shot["generation_manifest"])["artifact_id"]); got != "artifact-new" {
		t.Fatalf("shot manifest was not updated: %#v", shot)
	}
}

func TestUpsertShotTakeReusesHashAndRefreshesLineage(t *testing.T) {
	shot := map[string]any{
		"id": "shot1", "selected_take_id": "",
		"takes": []any{map[string]any{"id": "take-existing", "status": "candidate", "kind": "image", "path": "crop.png", "sha256": "same-hash", "generation_manifest": map[string]any{"artifact_id": "old"}}},
	}
	manifest := map[string]any{"artifact_id": "artifact-new", "source_artifact_id": "artifact-source"}
	take := upsertShotTake(shot, requestInput{Status: "selected", Provider: "deterministic"}, "crop.png", "same-hash", manifest, ".png")
	if asString(take["id"]) != "take-existing" || len(asMapSlice(shot["takes"])) != 1 {
		t.Fatalf("equivalent result should reuse identity: %#v", shot)
	}
	if got := asString(asMap(take["generation_manifest"])["artifact_id"]); got != "artifact-new" {
		t.Fatalf("lineage was not refreshed: %#v", take)
	}
	if got := asString(asMap(shot["generation_manifest"])["source_artifact_id"]); got != "artifact-source" {
		t.Fatalf("shot manifest was not refreshed: %#v", shot)
	}
	if got := asString(shot["selected_take_id"]); got != "take-existing" {
		t.Fatalf("equivalent result was not selected: %#v", shot)
	}
}
