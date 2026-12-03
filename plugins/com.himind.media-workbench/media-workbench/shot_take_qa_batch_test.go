package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func createBatchQATestVideo(t *testing.T, root string) (string, string) {
	t.Helper()
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	path := filepath.Join(root, "take.mp4")
	command := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=320x568:rate=24", "-t", "0.6",
		"-pix_fmt", "yuv420p", "-c:v", "libx264", path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create take video: %v\n%s", err, output)
	}
	hash, err := fileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, hash
}

func TestShotTakeQABatchRebindsLegacyQAAndEnablesTimeline(t *testing.T) {
	root := t.TempDir()
	videoPath, videoHash := createBatchQATestVideo(t, root)
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "批量 QA", Brief: map[string]any{"goal": "刷新旧版 Take 检查"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	shots := []any{}
	for index, shotID := range []string{"shot1", "shot2"} {
		takeID := "take-" + shotID
		shots = append(shots, map[string]any{
			"id": shotID, "shot": "video", "duration_seconds": 0.6, "provider": "ai.video", "status": "generated",
			"selected_take_id": takeID, "qa_status": "passed",
			"takes": []any{map[string]any{
				"id": takeID, "kind": "video", "status": "selected", "path": filepath.Base(videoPath), "sha256": videoHash,
				"legacy_backfill": true, "qa_status": "passed", "qa": map[string]any{"passed": true, "shot_id": shotID, "take_id": takeID},
				"generation_manifest": map[string]any{"requested_duration_seconds": 0.6, "requested_resolution": "480p"},
			}},
			"reference_assets": []any{"asset-lin"},
			"character_ids":    []any{"char-lin"},
			"_test_index":      index,
		})
	}
	item.Storyboard = map[string]any{"shots": shots}
	item.Status = "approved"
	item.Approval = map[string]any{"approved_revision": 2}
	item.Revision = 2
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := shotTakeQABatchCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: "stale"}); rpcErr == nil {
		t.Fatal("stale snapshot must block batch QA")
	}
	result, rpcErr := shotTakeQABatchCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt, Times: "0%"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || asInt(payload["checked_count"]) != 2 {
		t.Fatalf("unexpected batch QA result: %#v", payload)
	}
	updated, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != loaded.Revision+1 || updated.Status != "draft" || asInt(asMap(updated.Approval)["approved_revision"]) != 0 {
		t.Fatalf("batch QA must create exactly one draft revision: before=%d after=%d status=%s approval=%#v", loaded.Revision, updated.Revision, updated.Status, updated.Approval)
	}
	for _, shot := range asMapSlice(asMap(updated.Storyboard)["shots"]) {
		take := asMapSlice(shot["takes"])[0]
		qa := asMap(take["qa"])
		if asString(take["qa_status"]) != "passed" || asString(qa["media_sha256"]) != videoHash || asString(take["sha256"]) != videoHash {
			t.Fatalf("legacy take QA was not rebound to media hash: %#v", take)
		}
	}
	timeline, rpcErr := timelineFromCreativeCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatalf("timeline after batch QA: %s", rpcErr.Message)
	}
	timelinePayload := timeline.(map[string]any)
	if timelinePayload["state"] != "ready" || asInt(timelinePayload["clip_count"]) != 2 {
		t.Fatalf("timeline should assemble after batch QA: %#v", timelinePayload)
	}
}

func TestShotTakeQABatchReportsMissingSelectedTakeWithoutLosingOtherResults(t *testing.T) {
	root := t.TempDir()
	videoPath, videoHash := createBatchQATestVideo(t, root)
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "批量 QA 缺失", Brief: map[string]any{"goal": "缺失 Take 可恢复"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	item.Storyboard = map[string]any{"shots": []any{
		map[string]any{"id": "shot1", "selected_take_id": "take1", "takes": []any{map[string]any{"id": "take1", "kind": "video", "status": "selected", "path": filepath.Base(videoPath), "sha256": videoHash}}},
		map[string]any{"id": "shot2", "selected_take_id": "missing", "takes": []any{map[string]any{"id": "other", "kind": "video", "status": "candidate", "path": "missing.mp4"}}},
	}}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	loaded, _ := loadCreative(root, item.ID)
	result, rpcErr := shotTakeQABatchCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || asInt(payload["checked_count"]) != 1 {
		t.Fatalf("missing selected take should be reported after checking valid takes: %#v", payload)
	}
}
