package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreativeMontageKeepsCopyAndTrim(t *testing.T) {
	item := creativePackage{ID: "creative-test", Brief: map[string]any{"duration_seconds": 10}, Copy: map[string]any{"schema": contentCopySchema, "screen": map[string]any{"main": "城市慢慢亮起来", "sub": "十秒钟，留给故乡"}}}
	video := timelineMediaRef{ID: "video", Kind: "video", URI: "source.mp4", VideoDurationSeconds: 25, DurationFrames: 750}
	music := timelineMediaRef{ID: "music", Kind: "audio", URI: "bgm.mp3", AudioDurationSeconds: 40, DurationFrames: 1200}
	doc, err := montageTimeline(item, video, music, map[string]any{"video_start_seconds": 2.5, "music_start_seconds": 12})
	if err != nil {
		t.Fatal(err)
	}
	if doc.DurationFrames != 300 || doc.Tracks[0].Muted || doc.Tracks[0].Clips[0].SourceInFrame != 75 || doc.Tracks[1].Clips[0].SourceInFrame != 360 {
		t.Fatal("duration/trim mismatch")
	}
	if doc.Tracks[2].Clips[0].Text != "城市慢慢亮起来" || doc.Tracks[3].Clips[0].Text != "十秒钟，留给故乡" {
		t.Fatal("adopted copy was rewritten")
	}
	if !strings.Contains(timelineTitleASS(doc), "城市慢慢亮起来") {
		t.Fatal("copy missing from render input")
	}
	if _, err = montageTimeline(item, video, music, map[string]any{"music_start_seconds": 35}); err == nil {
		t.Fatal("short audio range accepted")
	}
	if _, err = montageTimeline(item, music, video, nil); err == nil {
		t.Fatal("reversed media kinds accepted")
	}
}

func TestCreativeMontageCoverLimitsDoNotRewriteScreen(t *testing.T) {
	item := creativePackage{Copy: map[string]any{"screen": map[string]any{"main": strings.Repeat("长", 31), "sub": "视频文字"}}}
	if _, err := montageCoverDraft(item); err == nil {
		t.Fatal("oversized cover silently accepted")
	}
	item.Copy["cover"] = map[string]any{"main": "封面短标题", "sub": "封面短说明"}
	draft, err := montageCoverDraft(item)
	if err != nil || draft.Title != "封面短标题" || asString(asMap(item.Copy["screen"])["main"]) != strings.Repeat("长", 31) {
		t.Fatal("cover and screen copy were not independent", err)
	}
}

func TestCreativeMontageRetryPreservesTimelineEdits(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := toolPath(tool); err != nil {
			t.Skip(tool + " unavailable")
		}
	}
	in := inspirationTestInput(t)
	for _, fixture := range []struct{ name, graph string }{{"video.mp4", "color=c=blue:s=160x90:r=30:d=12"}, {"music.wav", "sine=frequency=440:duration=12"}} {
		out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", fixture.graph, "-y", filepath.Join(in.WorkspaceRoot, fixture.name)).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture failed: %s %v", out, err)
		}
	}
	imported, rpcErr := creativeImportSeed(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := imported.(map[string]any)["creative"].(creativePackage)
	request := requestInput{WorkspaceRoot: in.WorkspaceRoot, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt, Value: map[string]any{"video_path": "video.mp4", "music_path": "music.wav"}}
	prepared, rpcErr := creativeMontagePrepare(request)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	first := prepared.(map[string]any)
	id := first["project_id"].(string)
	projectRoot := first["workspace_root"].(string)
	var doc timelineDoc
	if err := readJSON(timelineStorePath(projectRoot, id), &doc); err != nil {
		t.Fatal(err)
	}
	doc.Tracks[2].Clips[0].Text = "用户在时间线改过的文字"
	if saved, err := timelineSaveCapability(requestInput{WorkspaceRoot: projectRoot, ProjectID: id, Timeline: doc}); err != nil || asString(asMap(saved)["state"]) != "ready" {
		t.Fatal("could not save timeline edit", err)
	}
	replayed, rpcErr := creativeMontagePrepare(request)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	second := replayed.(map[string]any)
	if second["project_id"] != id || second["reused"] != true {
		t.Fatal("retry created a different project")
	}
	if err := readJSON(timelineStorePath(projectRoot, id), &doc); err != nil || doc.Tracks[2].Clips[0].Text != "用户在时间线改过的文字" {
		t.Fatal("retry overwrote timeline edit", err)
	}
}
