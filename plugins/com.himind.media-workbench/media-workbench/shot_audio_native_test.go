package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCreativeNativeAudioExtractAll(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "原生音频", Brief: map[string]any{"goal": "提取测试"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	videoRel := filepath.ToSlash(filepath.Join(".himind-media", "creatives", item.ID, "assets", "shot01", "video", "clip.mp4"))
	videoPath := filepath.Join(root, filepath.FromSlash(videoRel))
	if err := os.MkdirAll(filepath.Dir(videoPath), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=black:s=160x90:d=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-shortest", "-c:v", "libx264", "-c:a", "aac", "-y", videoPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture video: %v %s", err, out)
	}
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot01", "provider": "ai.video", "selected_take_id": "take-a",
		"takes": []any{map[string]any{"id": "take-a", "kind": "video", "status": "selected", "path": videoRel, "generation_manifest": map[string]any{"path": videoRel}}},
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result, rpcErr := creativeNativeAudioExtractAllCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["total"] != 1 || payload["ready"] != 1 {
		t.Fatalf("unexpected extraction result: %#v", payload)
	}
	meta := asMapSlice(payload["items"])[0]
	if asString(meta["status"]) != "ready" || !isShotAudioPath(asString(meta["path"])) {
		t.Fatalf("native audio not extracted: %#v", meta)
	}
}

func isShotAudioPath(path string) bool {
	switch filepath.Ext(path) {
	case ".m4a", ".wav", ".mp3", ".aac":
		return true
	}
	return false
}
