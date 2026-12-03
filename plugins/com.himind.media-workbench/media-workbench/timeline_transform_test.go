package main

import (
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimelinePrimaryTransformLegacyAndBounds(t *testing.T) {
	for _, transform := range []*timelineTransform{nil, {}, {Scale: 1}, {Scale: 1, Rotation: 360}} {
		if filter := primaryVideoTransformFilter(timelineClip{Transform: transform}, 160, 90); filter != "" {
			t.Fatalf("legacy identity should keep existing filter: %s", filter)
		}
	}
	for _, scale := range []float64{-.1, 4.01, math.NaN(), math.Inf(1)} {
		doc := timelineDoc{Tracks: []timelineTrack{{ID: "v", Kind: "video", Clips: []timelineClip{{ID: "a", TrackID: "v", MediaID: "m", DurationFrames: 2, SourceOutFrame: 2, Transform: &timelineTransform{Scale: scale}}}}}}
		if !strings.Contains(strings.Join(validateTimeline(doc), "\n"), "TRANSFORM_SCALE_INVALID") {
			t.Fatalf("invalid scale accepted: %v", scale)
		}
	}
}

// Known positions/colors detect silently ignored transform parameters, unlike
// comparing two render paths which could share the same omission.
func TestTimelinePrimaryTransformActualPixels(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	fixture := filepath.Join(root, "split.mp4")
	output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1,drawbox=x=80:y=0:w=80:h=90:color=blue:t=fill", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", fixture).CombinedOutput()
	if err != nil {
		t.Fatalf("fixture: %v %s", err, output)
	}
	red, blue, black := [3]byte{253, 0, 0}, [3]byte{0, 0, 254}, [3]byte{0, 0, 0}
	type sample struct {
		x, y int
		rgb  [3]byte
	}
	for _, tc := range []struct {
		name      string
		transform *timelineTransform
		samples   []sample
	}{
		{"legacy", nil, []sample{{20, 45, red}, {140, 45, blue}}},
		{"half", &timelineTransform{Scale: .5}, []sample{{10, 45, black}, {50, 45, red}, {110, 45, blue}, {80, 5, black}}},
		{"clockwise90", &timelineTransform{Scale: 1, Rotation: 90}, []sample{{10, 45, black}, {80, 10, red}, {80, 80, blue}}},
		{"double180", &timelineTransform{Scale: 2, Rotation: 180}, []sample{{20, 45, blue}, {140, 45, red}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clip := timelineClip{ID: "base", TrackID: "v", MediaID: "split", DurationFrames: 30, SourceOutFrame: 30, Transform: tc.transform}
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 30, Canvas: timelineCanvas{Width: 160, Height: 90}, Tracks: []timelineTrack{{ID: "v", Kind: "video", Clips: []timelineClip{clip}}}}
			value, rpcErr := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"split": "split.mp4"}, StartFrame: 10})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			result := value.(map[string]any)
			if result["state"] != "ready" {
				t.Fatalf("frame blocked: %+v", result)
			}
			raw, err := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(root, result["path"].(string)), "-frames:v", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
			if err != nil || len(raw) != 160*90*3 {
				t.Fatalf("decode: %v len=%d", err, len(raw))
			}
			for _, point := range tc.samples {
				at := (point.y*160 + point.x) * 3
				for channel, want := range point.rgb {
					if math.Abs(float64(raw[at+channel])-float64(want)) > 5 {
						t.Fatalf("%d,%d got %v want %v", point.x, point.y, raw[at:at+3], point.rgb)
					}
				}
			}
		})
	}
}
