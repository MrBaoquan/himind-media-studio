package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func transitionTestTimeline() timelineDoc {
	return timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, Canvas: timelineCanvas{Width: 128, Height: 72}, DurationFrames: 36,
		Media: []timelineMediaRef{{ID: "left-media", Kind: "video", DurationFrames: 60}, {ID: "right-media", Kind: "video", DurationFrames: 60}},
		Tracks: []timelineTrack{{ID: "v", Kind: "video", Clips: []timelineClip{
			{ID: "left", TrackID: "v", MediaID: "left-media", StartFrame: 0, DurationFrames: 18, SourceInFrame: 3, SourceOutFrame: 21},
			{ID: "right", TrackID: "v", MediaID: "right-media", StartFrame: 18, DurationFrames: 18, SourceInFrame: 6, SourceOutFrame: 24},
		}}}}
}

func TestTimelineCutTransitionCatalogRendersEveryVariant(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	if len(videoTransitionIDs) != 33 {
		t.Fatalf("catalog has %d transition variants, want 33", len(videoTransitionIDs))
	}
	for id := range videoTransitionIDs {
		t.Run(id, func(t *testing.T) {
			doc := transitionTestTimeline()
			clips := doc.Tracks[0].Clips
			clips[1].TransitionIn = &timelineTransition{Type: id, DurationFrames: 8, Alignment: "center", FromClipID: "left"}
			plan, blockers := videoCutTransitionPlan(doc, clips)
			if len(blockers) != 0 {
				t.Fatal(blockers)
			}
			parts, label, _ := buildVideoSequence([]string{"[0:v]", "[1:v]"}, clips, plan, 30, 1, 128, 72, 36)
			graph := strings.Join(parts, ";")
			pixels, err := exec.Command(ffmpeg, "-hide_banner", "-v", "error", "-filter_complex_threads", "1", "-f", "lavfi", "-i", "color=red:s=128x72:r=30:d=0.734,drawbox=x=12:y=14:w=20:h=24:c=yellow:t=fill", "-f", "lavfi", "-i", "color=blue:s=128x72:r=30:d=0.734,drawbox=x=78:y=37:w=36:h=24:c=white:t=fill", "-filter_complex", graph, "-map", label, "-fps_mode", "passthrough", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
			if err != nil {
				if runErr, ok := err.(*exec.ExitError); ok {
					t.Fatal(err, string(runErr.Stderr))
				}
				t.Fatal(err)
			}
			const size = 128 * 72 * 3
			if len(pixels) != 36*size {
				t.Fatalf("got %d frames, want 36", len(pixels)/size)
			}
			first, middle, last := pixels[:size], pixels[18*size:19*size], pixels[35*size:]
			if bytes.Equal(middle, first) || bytes.Equal(middle, last) {
				t.Fatal("effect did not produce an intermediate frame")
			}
		})
	}
}

func TestTimelineCutTransitionUsesRealHandlesAndKeepsCut(t *testing.T) {
	for _, alignment := range []string{"start", "center", "end"} {
		t.Run(alignment, func(t *testing.T) {
			doc := transitionTestTimeline()
			clips := doc.Tracks[0].Clips
			clips[1].TransitionIn = &timelineTransition{Type: "smoothleft", DurationFrames: 6, Alignment: alignment, FromClipID: "left"}
			plan, blockers := videoCutTransitionPlan(doc, clips)
			if len(blockers) != 0 {
				t.Fatal(blockers)
			}
			cut := plan[1]
			left, right := extendVideoTransitionClip(clips[0], 0, cut.after, false), extendVideoTransitionClip(clips[1], cut.before, 0, false)
			if left.SourceOutFrame != 21+cut.after || right.SourceInFrame != 6-cut.before || right.SourceOutFrame != 24 || right.StartFrame != 18 || left.DurationFrames+right.DurationFrames-6 != 36 {
				t.Fatalf("incorrect source or sequence range: left=%+v right=%+v", left, right)
			}
		})
	}
	doc := transitionTestTimeline()
	right := doc.Tracks[0].Clips[1]
	right.TransitionIn = &timelineTransition{Type: "wipeleft", DurationFrames: 16, Alignment: "center", FromClipID: "left"}
	if _, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "update_clip", TrackID: "v", ClipID: "right", Clip: &right}}); len(blockers) != 1 || blockers[0] != "CUT_TRANSITION_HANDLES: right" {
		t.Fatalf("expected insufficient source handles, got %v", blockers)
	}
	right.TransitionIn.Type = "custom"
	if validVideoCutTransition(right.TransitionIn, true) {
		t.Fatal("unlisted FFmpeg effect accepted")
	}
}

func TestTimelineCutTransitionPreviewAndExportMatch(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	for _, item := range []struct{ name, input string }{{"left", "testsrc2"}, {"right", "smptebars"}} {
		out, err := exec.Command(ffmpeg, "-hide_banner", "-v", "error", "-f", "lavfi", "-i", item.input+"=s=128x72:r=30:d=2", "-c:v", "libx264", "-y", filepath.Join(root, item.name+".mp4")).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture: %v %s", err, out)
		}
	}
	doc := transitionTestTimeline()
	doc.Tracks[0].Clips[1].TransitionIn = &timelineTransition{Type: "smoothleft", Alignment: "center", DurationFrames: 10, FromClipID: "left"}
	in := requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"left-media": "left.mp4", "right-media": "right.mp4"}, OutputPath: "export.mp4", SkipQA: true}
	if result, err := timelineExportCapability(in); err != nil || result.(map[string]any)["ok"] != true {
		t.Fatalf("export: %v %+v", err, result)
	}
	in.StartFrame, in.DurationFrames, in.DeliveryPreset = 12, 14, "master"
	result, rpcErr := timelineRangePreviewCapability(in)
	if rpcErr != nil || result.(map[string]any)["state"] != "ready" {
		t.Fatalf("preview: %v %+v", rpcErr, result)
	}
	decode := func(file string) []byte {
		t.Helper()
		out, err := exec.Command(ffmpeg, "-hide_banner", "-v", "error", "-i", filepath.Join(root, file), "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const imageBytes = 128 * 72
	full := decode("export.mp4")
	excerpt := decode(result.(map[string]any)["path"].(string))
	if len(full) != 36*imageBytes || len(excerpt) != 14*imageBytes {
		t.Fatalf("invalid output extent: export=%d preview=%d", len(full)/imageBytes, len(excerpt)/imageBytes)
	}
	for i := 0; i < 14; i++ {
		frame := full[(12+i)*imageBytes : (13+i)*imageBytes]
		this := excerpt[i*imageBytes : (i+1)*imageBytes]
		var distance int
		for x := range frame {
			difference := int(frame[x]) - int(this[x])
			distance += max(difference, -difference)
		}
		if distance > 5*imageBytes {
			t.Fatalf("preview frame %d diverges from export by %.2f gray levels", i, float64(distance)/imageBytes)
		}
	}
}
