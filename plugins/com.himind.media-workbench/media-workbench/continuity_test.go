package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContinuityScopeCopyAndGate(t *testing.T) {
	root := t.TempDir()
	src := writeCodeDemo(t, root)
	raw, e := projectImport(requestInput{WorkspaceRoot: root, SourceDir: src, Name: "metro-v3"})
	if e != nil {
		t.Fatal(e)
	}
	item := raw.(map[string]any)["project"].(project)
	point := checkpoint{Key: "logo", Label: "轨道标志", Source: "reel/reel.js", Seconds: 4}
	input := requestInput{WorkspaceRoot: root, ProjectID: item.ID, Studio: studioChange{Action: "confirm", Point: point}}
	if _, e := studioUpdate(input); e != nil {
		t.Fatal(e)
	}
	if _, e := studioUpdate(input); e == nil {
		t.Fatal("stale write")
	}
	if err := os.WriteFile(filepath.Join(src, "dates.js"), []byte("2026"), 0600); err != nil {
		t.Fatal(err)
	}
	if b := codePreflight(root, src, item, input, ""); len(b) > 0 {
		t.Fatal(b)
	}
	copied, err := projectDuplicate(requestInput{WorkspaceRoot: root, SourceProjectID: item.ID, Name: "metro-v4"})
	if err != nil {
		t.Fatal(err)
	}
	copy := copied.(map[string]any)["project"].(project)
	dir, _ := sourceRootForProject(root, copy)
	if dir == src || copy.StylePack != item.StylePack || copy.PreviewStatus == "ready" {
		t.Fatal(copy)
	}
	if e := os.Remove(filepath.Join(dir, "reel", "reel.js")); e != nil {
		t.Fatal(e)
	}
	b := codePreflight(root, dir, copy, input, "")
	if len(b) != 1 || !strings.Contains(asString(b[0]["message"]), "轨道标志") {
		t.Fatal(b)
	}
	if b := codePreflight(root, src, item, input, ""); len(b) > 0 {
		t.Fatal(b)
	}
	input.DurationSeconds = 300
	if b := codePreflight(root, src, item, input, ""); len(b) != 1 {
		t.Fatal(b)
	}
	if _, e := archivePaths(root, item, studioChange{Note: "第五版", Files: map[string]string{"master": "../film.mp4"}}); e == nil {
		t.Fatal("escape")
	}
	if !inspectionLive(job{UpdatedAt: now(), Status: "quality"}) || inspectionLive(job{UpdatedAt: time.Now().Add(-time.Minute).Format(time.RFC3339), Status: "quality"}) {
		t.Fatal("heartbeat")
	}
}
func TestContinuityMediaReuse(t *testing.T) {
	root := t.TempDir()
	src := writeCodeDemo(t, root)
	r, fail := projectImport(requestInput{WorkspaceRoot: root, SourceDir: src, Name: "metro-v5"})
	if fail != nil {
		t.Fatal(fail)
	}
	item := r.(map[string]any)["project"].(project)
	dir := filepath.Join(root, metadataDir, artifactDir)
	os.MkdirAll(dir, 0755)
	build := func(id, col, spec string) artifact {
		path := filepath.Join(dir, id+".mp4")
		if e := revisionCommand(context.Background(), "-f", "lavfi", "-i", "color="+col+spec, "-f", "lavfi", "-i", "sine=frequency=100:duration=3", "-c:v", "libx264", "-c:a", "aac", path); e != nil {
			t.Fatal(e)
		}
		a, e := makeArtifact(id, "video/mp4", path, item.ID, "fixture", true)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	a := build("film-red", "red", ":s=320x240:r=30:d=3")
	b := build("film-blue", "blue", ":s=320x240:r=30:d=3")
	edit := studioChange{Action: "patch", Base: a.ID, Replacement: b.ID, From: 1, To: 2}
	patched, e := renderRevision(root, item, edit, handoffRecord{})
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		im, e := decodeVideoFrame(patched.Path, float64(i)+.5)
		if e != nil {
			t.Fatal(e)
		}
		red, _, blue, _ := im.At(12, 12).RGBA()
		if (blue > red) != (i == 1) {
			t.Fatal(i)
		}
	}
	files, _ := filepath.Glob(filepath.Join(root, metadataDir, "cache", "revision", "*.mp4"))
	if len(files) != 3 {
		t.Fatal(files)
	}
	old, _ := os.Stat(files[0])
	if _, e = renderRevision(root, item, edit, handoffRecord{}); e != nil {
		t.Fatal(e)
	}
	newer, _ := os.Stat(files[0])
	if old.ModTime() != newer.ModTime() {
		t.Fatal("cache miss")
	}
	portrait := build("film-portrait", "blue", ":s=180x320:r=24:d=1")
	edit.Replacement = portrait.ID
	result, err := studioUpdate(requestInput{WorkspaceRoot: root, ProjectID: item.ID, Studio: edit})
	if err != nil {
		t.Fatal(err)
	}
	fit := result.(map[string]any)["artifact"].(artifact)
	if _, _, e := findArtifactRecord(root, item.ID, fit.ID); e != nil {
		t.Fatal(e)
	}
	meta, e := probeVideoHeader(fit.Path)
	if e != nil || meta.FPS != 30 || meta.Width != 320 || meta.Height != 240 || meta.Frames != 90 || !meta.HasAudio {
		t.Fatal(meta, e)
	}
	im, e := decodeVideoFrame(fit.Path, 1.5)
	if e != nil {
		t.Fatal(e)
	}
	_, _, center, _ := im.At(160, 120).RGBA()
	_, _, side, _ := im.At(5, 120).RGBA()
	if center < 40000 || side > 3000 {
		t.Fatal("portrait must fit with padding", center, side)
	}
	edit.To = 2.2
	if _, e = renderRevision(root, item, edit, handoffRecord{}); e == nil {
		t.Fatal("accepted short replacement")
	}
	if e = revisionCommand(context.Background(), "-f", "lavfi", "-i", "sine=frequency=900:duration=0.6", filepath.Join(root, "hello.wav")); e != nil {
		t.Fatal(e)
	}
	cues := handoffRecord{Cues: []speechCue{{ID: "stop", At: 1, Pause: .15, File: "hello.wav", Duck: -8}}}
	if _, e = renderRevision(root, item, studioChange{Action: "mix", Base: a.ID}, cues); e != nil {
		t.Fatal(e)
	}
	d, e := archivePaths(root, item, studioChange{Note: "第五版", Files: map[string]string{"master": a.Path, "mobile": b.Path}})
	if e != nil || d.Digests["master"] != a.SHA256 || d.Inspection != "未走平台质检" {
		t.Fatal(d, e)
	}
}
