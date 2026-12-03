package main

import (
	"encoding/json"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimelineOpacityExplicitZeroRoundtripAndValidation(t *testing.T) {
	for _, input := range []string{`{"id":"a"}`, `{"id":"a","opacity":0}`, `{"id":"a","opacity":0.5}`, `{"id":"a","opacity":1}`} {
		var clip timelineClip
		if err := json.Unmarshal([]byte(input), &clip); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(clip)
		if err != nil {
			t.Fatal(err)
		}
		var original, restored map[string]any
		_ = json.Unmarshal([]byte(input), &original)
		_ = json.Unmarshal(encoded, &restored)
		if original["opacity"] != restored["opacity"] {
			t.Fatalf("explicit value changed: %s -> %s", input, encoded)
		}
		if clip.Opacity == nil && clipOpacity(clip) != 1 {
			t.Fatal("legacy missing opacity must stay fully opaque")
		}
	}
	for _, value := range []float64{-.01, 1.01, math.Inf(1), math.NaN()} {
		doc := timelineDoc{Tracks: []timelineTrack{{ID: "v", Kind: "video", Clips: []timelineClip{{ID: "a", TrackID: "v", MediaID: "m", DurationFrames: 2, SourceOutFrame: 2, Opacity: &value}}}}}
		if !strings.Contains(strings.Join(validateTimeline(doc), "\n"), "CLIP_OPACITY_OUT_OF_RANGE") {
			t.Fatalf("invalid opacity accepted: %v", value)
		}
	}
}

// Assert known visible colors, not just equivalence between two paths sharing a bug.
func TestTimelineOpacityActualPrimaryAndOverlayPixels(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	for _, color := range []string{"white", "red", "blue"} {
		output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c="+color+":s=160x90:r=30:d=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", filepath.Join(root, color+".mp4")).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture: %v %s", err, output)
		}
	}
	for _, tc := range []struct {
		name     string
		opacity  float64
		overlay  bool
		expected [3]float64
	}{{"primary-zero", 0, false, [3]float64{0, 0, 0}}, {"primary-half", .5, false, [3]float64{127, 127, 127}}, {"primary-full", 1, false, [3]float64{255, 255, 255}}, {"overlay-zero", 0, true, [3]float64{253, 0, 0}}, {"overlay-half", .5, true, [3]float64{126, 0, 127}}, {"overlay-full", 1, true, [3]float64{0, 0, 254}}} {
		t.Run(tc.name, func(t *testing.T) {
			clip := timelineClip{ID: "base", TrackID: "v", MediaID: "white", DurationFrames: 30, SourceOutFrame: 30, Opacity: &tc.opacity}
			tracks := []timelineTrack{{ID: "v", Kind: "video", Clips: []timelineClip{clip}}}
			if tc.overlay {
				tracks[0].Clips[0].MediaID = "red"
				tracks[0].Clips[0].Opacity = nil
				tracks = append(tracks, timelineTrack{ID: "overlay", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "pip", TrackID: "overlay", MediaID: "blue", DurationFrames: 30, SourceOutFrame: 30, Transform: &timelineTransform{Scale: 1}, Opacity: &tc.opacity}}})
			}
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 30, Canvas: timelineCanvas{Width: 160, Height: 90}, Tracks: tracks}
			value, rpcErr := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"white": "white.mp4", "red": "red.mp4", "blue": "blue.mp4"}, StartFrame: 10})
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
			at := (45*160 + 80) * 3
			for channel, want := range tc.expected {
				if math.Abs(float64(raw[at+channel])-want) > 4 {
					t.Fatalf("pixel %v expected %v", raw[at:at+3], tc.expected)
				}
			}
		})
	}
}
