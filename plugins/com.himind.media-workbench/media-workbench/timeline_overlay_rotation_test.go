package main

import (
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTimelineOverlayRotationActualAlphaPixels(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	root := t.TempDir()
	for name, graph := range map[string]string{"green": "color=c=0x00ff00:s=160x90:r=30:d=1", "split": "color=c=red:s=80x40:r=30:d=1,drawbox=x=40:y=0:w=40:h=40:color=blue:t=fill"} {
		if output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", graph, "-c:v", "ffv1", "-y", filepath.Join(root, name+".mkv")).CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v %s", err, output)
		}
	}
	type sample struct {
		x, y int
		rgb  [3]byte
	}
	red, blue, green := [3]byte{253, 0, 0}, [3]byte{0, 0, 254}, [3]byte{0, 255, 0}
	for _, tc := range []struct {
		angle, opacity float64
		samples        []sample
	}{
		{90, 1, []sample{{80, 20, red}, {80, 70, blue}, {45, 45, green}}},
		{-90, 1, []sample{{80, 20, blue}, {80, 70, red}, {45, 45, green}}},
		{180, 1, []sample{{55, 45, blue}, {105, 45, red}, {20, 45, green}}},
		{45, .5, []sample{{66, 31, [3]byte{126, 127, 0}}, {94, 59, [3]byte{0, 127, 127}}, {42, 8, green}, {115, 8, green}}},
	} {
		t.Run(fmt.Sprintf("%g-alpha%g", tc.angle, tc.opacity), func(t *testing.T) {
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, Canvas: timelineCanvas{Width: 160, Height: 90}, DurationFrames: 30, Tracks: []timelineTrack{
				{ID: "base", Kind: "video", Clips: []timelineClip{{ID: "base", TrackID: "base", MediaID: "green", DurationFrames: 30, SourceOutFrame: 30}}},
				{ID: "upper", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "upper", TrackID: "upper", MediaID: "split", DurationFrames: 30, SourceOutFrame: 30, Opacity: &tc.opacity, Transform: &timelineTransform{Scale: 1, Rotation: tc.angle}}}},
			}}
			value, rpcErr := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"green": "green.mkv", "split": "split.mkv"}, StartFrame: 10})
			if rpcErr != nil || value.(map[string]any)["state"] != "ready" {
				t.Fatalf("frame: %v %+v", rpcErr, value)
			}
			pixels, err := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(root, value.(map[string]any)["path"].(string)), "-frames:v", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
			if err != nil || len(pixels) != 160*90*3 {
				t.Fatalf("decode: %v len%d", err, len(pixels))
			}
			for _, at := range tc.samples {
				offset := (at.y*160 + at.x) * 3
				for channel, want := range at.rgb {
					if math.Abs(float64(pixels[offset+channel])-float64(want)) > 7 {
						t.Fatalf("%d,%d got%v want%v", at.x, at.y, pixels[offset:offset+3], at.rgb)
					}
				}
			}
		})
	}
}
