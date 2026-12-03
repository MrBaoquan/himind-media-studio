package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestContinuityPrepareExtractsPreviousLastFrame(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "连续性", Brief: map[string]any{"goal": "验证尾帧首帧"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{
		map[string]any{"id": "shot1", "shot": "wide", "duration_seconds": 1, "provider": "ai.video", "status": "generated"},
		map[string]any{"id": "shot2", "shot": "medium", "duration_seconds": 1, "provider": "ai.video", "status": "planned", "continuity": map[string]any{"previous_shot_id": "shot1"}},
	}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	videoRel := filepath.ToSlash(filepath.Join(".himind-media", "creatives", item.ID, "assets", "shot1", "clip.mp4"))
	videoPath := filepath.Join(root, filepath.FromSlash(videoRel))
	if err := os.MkdirAll(filepath.Dir(videoPath), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=160x90:d=1", "-frames:v", "24", "-pix_fmt", "yuv420p", "-y", videoPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create test video: %v %s", err, output)
	}
	_, rpcErr = shotAttachAsset(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", Path: videoPath, Provider: "ai.video", Model: "test", Status: "generated", Manifest: map[string]any{"resolution": "480p", "video_job_id": "job1"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result, rpcErr := shotContinuityPrepareCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot2", PreviousShotID: "shot1"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	continuity := result.(map[string]any)["continuity"].(map[string]any)
	ref := asString(continuity["first_frame_ref"])
	if ref == "" {
		t.Fatalf("missing continuity frame: %#v", continuity)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ref))); err != nil {
		t.Fatalf("continuity frame missing: %v", err)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot2 := asMapSlice(asMap(loaded.Storyboard)["shots"])[1]
	if asString(asMap(shot2["continuity"])["previous_shot_id"]) != "shot1" {
		t.Fatalf("continuity not persisted: %#v", shot2)
	}
}
