package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShotTakeQARequirementBindsApprovalToCurrentVideoBytes(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "take.mp4")
	original := []byte("fixture-video-v1")
	if err := os.WriteFile(videoPath, original, 0644); err != nil {
		t.Fatal(err)
	}
	hash, err := fileSHA256(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	take := map[string]any{
		"id": "take-1", "path": "take.mp4", "kind": "video", "sha256": hash, "qa_status": "passed",
		"qa": map[string]any{"passed": true, "media_sha256": hash},
	}
	if blocker := shotTakeQARequirement(root, take); blocker != "" {
		t.Fatalf("fresh passing QA must allow the take, got %s", blocker)
	}

	if err := os.WriteFile(videoPath, []byte("fixture-video-v2"), 0644); err != nil {
		t.Fatal(err)
	}
	if blocker := shotTakeQARequirement(root, take); blocker != "VIDEO_TAKE_QA_STALE" {
		t.Fatalf("changed media must invalidate QA, got %s", blocker)
	}
	take["qa_status"] = "failed"
	if blocker := shotTakeQARequirement(root, take); blocker != "VIDEO_TAKE_QA_REQUIRED" {
		t.Fatalf("failed QA must block promotion, got %s", blocker)
	}
}

func TestShotTakeQARequirementDoesNotRequireVideoQAForImages(t *testing.T) {
	if blocker := shotTakeQARequirement(t.TempDir(), map[string]any{"path": "still.png", "kind": "image"}); blocker != "" {
		t.Fatalf("image takes should retain their existing QA path, got %s", blocker)
	}
}

func TestTimelineRejectsVideoTakeWithoutPassingQA(t *testing.T) {
	item := creativePackage{ID: "creative-test", Storyboard: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "selected_take_id": "take-1",
		"takes": []any{map[string]any{"id": "take-1", "status": "selected", "kind": "video", "path": "missing.mp4"}},
	}}}}
	_, err := buildTimelineFromCreative(t.TempDir(), item, "fade", 6, nil)
	if err == nil || !strings.Contains(err.Error(), "视频版本尚未通过检查") {
		t.Fatalf("timeline must stop before consuming a video without QA, got %v", err)
	}
}
