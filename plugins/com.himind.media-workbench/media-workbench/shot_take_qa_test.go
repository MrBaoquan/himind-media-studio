package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestShotTakeQAPersistsVisualAndContinuityReport(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "QA", Brief: map[string]any{"goal": "视频 QA"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "shot": "video", "duration_seconds": 1, "provider": "ai.video", "status": "generated", "character_ids": []any{"char1"},
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	videoPath := filepath.Join(root, "qa.mp4")
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=480x854:d=1", "-frames:v", "24", "-pix_fmt", "yuv420p", "-y", videoPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, output)
	}
	_, rpcErr = shotAttachAsset(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", Path: videoPath, Provider: "ai.video", Model: "test", Status: "generated", Manifest: map[string]any{"requested_resolution": "480p", "video_job_id": "job1"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, _ := loadCreative(root, item.ID)
	takeID := asString(asMapSlice(asMap(loaded.Storyboard)["shots"])[0]["selected_take_id"])
	result, rpcErr := shotTakeQACapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", TakeID: takeID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	qa := result.(map[string]any)["qa"].(map[string]any)
	if _, ok := qa["visual"]; !ok {
		t.Fatalf("visual report missing: %#v", qa)
	}
	loaded, _ = loadCreative(root, item.ID)
	take := asMapSlice(asMap(asMapSlice(asMap(loaded.Storyboard)["shots"])[0])["takes"])[0]
	if asString(take["qa_status"]) == "" || asMap(take["qa"])["schema"] != "himind.shot-take-qa.v1" {
		t.Fatalf("QA not persisted: %#v", take)
	}
	if _, err := os.Stat(videoPath); err != nil {
		t.Fatal(err)
	}
}
