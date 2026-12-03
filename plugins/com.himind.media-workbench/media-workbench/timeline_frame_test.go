package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTimelineFrameMatchesExportGraph(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	for _, fixture := range []struct{ name, color string }{{"base.mp4", "red"}, {"overlay.mp4", "blue"}} {
		output, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c="+fixture.color+":s=160x90:r=30000/1001:d=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", filepath.Join(root, fixture.name)).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture: %v %s", err, output)
		}
	}
	opacity := .7
	doc := timelineDoc{Schema: "himind.timeline.v1", Revision: 1, Timebase: timelineTimebase{Num: 30000, Den: 1001}, DurationFrames: 60, Canvas: timelineCanvas{Width: 160, Height: 90}, Tracks: []timelineTrack{
		{ID: "v", Kind: "video", Clips: []timelineClip{{ID: "base", TrackID: "v", MediaID: "base", DurationFrames: 30, SourceOutFrame: 30, Color: &timelineColor{Brightness: .05}}, {ID: "second", TrackID: "v", MediaID: "overlay", StartFrame: 30, DurationFrames: 30, SourceOutFrame: 30, TransitionIn: &timelineTransition{Type: "dissolve", DurationFrames: 6}}}},
		{ID: "overlay", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "pip", TrackID: "overlay", MediaID: "overlay", StartFrame: 3, DurationFrames: 20, SourceOutFrame: 20, Transform: &timelineTransform{Scale: .5}, Opacity: &opacity}}},
	}}
	paths := map[string]string{"base": "base.mp4", "overlay": "overlay.mp4"}
	before, _ := json.Marshal(doc)
	value, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths, OutputPath: "reference.mp4", SkipQA: true})
	if rpcErr != nil || value.(map[string]any)["ok"] != true {
		t.Fatalf("reference export: %v %+v", rpcErr, value)
	}
	decode := func(path string, frame int) []byte {
		t.Helper()
		args := []string{"-hide_banner", "-loglevel", "error", "-i", path}
		if frame >= 0 {
			args = append(args, "-vf", fmt.Sprintf("select=eq(n\\,%d)", frame))
		}
		args = append(args, "-frames:v", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
		out, err := exec.Command("ffmpeg", args...).Output()
		if err != nil || len(out) != 160*90*3 {
			t.Fatalf("decode %s: %v bytes=%d", path, err, len(out))
		}
		return out
	}
	for _, frame := range []int{0, 1, 12, 25, 28, 32, 42, 53, 59} {
		result, err := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths, StartFrame: frame})
		if err != nil {
			t.Fatal(err)
		}
		m := result.(map[string]any)
		if m["state"] != "ready" || m["frame"] != frame || m["sequence_frames"] != 60 {
			t.Fatalf("frame response: %+v", m)
		}
		a, b := decode(filepath.Join(root, m["path"].(string)), -1), decode(filepath.Join(root, "reference.mp4"), frame)
		total := 0.0
		for i := range a {
			total += math.Abs(float64(a[i]) - float64(b[i]))
		}
		if mean := total / float64(len(a)); mean > 3 {
			t.Fatalf("frame %d differs from decoded H264 mean=%f", frame, mean)
		}
	}
	after, _ := json.Marshal(doc)
	if string(before) != string(after) {
		t.Fatal("frame preview mutated source timeline")
	}
	if _, err := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths, StartFrame: 60}); err == nil {
		t.Fatal("frame beyond sequence end accepted")
	}
	if _, err := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths, StartFrame: -1}); err == nil {
		t.Fatal("negative frame accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "timeline.json")); !os.IsNotExist(err) {
		t.Fatal("frame verification created a saved timeline")
	}
}
