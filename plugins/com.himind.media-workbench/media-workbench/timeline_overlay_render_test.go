package main

import (
	"bytes"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTimelineOverlayColorAnimationAlphaAndExclusiveEnd(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	for _, color := range []string{"black", "gray"} {
		if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c="+color+":s=160x90:r=30000/1001:d=3", "-c:v", "ffv1", "-y", filepath.Join(root, color+".mkv")).CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v %s", err, out)
		}
	}
	for _, opacity := range []float64{1, .5, 0} {
		t.Run(fmt.Sprintf("alpha%g", opacity), func(t *testing.T) {
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30000, Den: 1001}, Canvas: timelineCanvas{Width: 160, Height: 90}, DurationFrames: 40, Tracks: []timelineTrack{
				{ID: "v", Kind: "video", Clips: []timelineClip{{ID: "base", TrackID: "v", MediaID: "black", DurationFrames: 40, SourceOutFrame: 40}}},
				{ID: "upper", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "overlay", TrackID: "upper", MediaID: "gray", StartFrame: 8, DurationFrames: 20, SourceOutFrame: 20, Opacity: &opacity, Transform: &timelineTransform{Scale: 1}, Color: &timelineColor{Keyframes: []timelineColorKeyframe{{Frame: 0}, {Frame: 10, Brightness: .3}, {Frame: 19}}}}}},
			}}
			result, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"black": "black.mkv", "gray": "gray.mkv"}, OutputPath: fmt.Sprintf("color-%g.mp4", opacity), SkipQA: true})
			if rpcErr != nil || result.(map[string]any)["ok"] != true {
				t.Fatalf("render: %v %+v", rpcErr, result)
			}
			raw, err := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(root, fmt.Sprintf("color-%g.mp4", opacity)), "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
			const size = 160 * 90 * 3
			if err != nil || len(raw) != 40*size {
				t.Fatalf("decode: %v size%d", err, len(raw))
			}
			// FFmpeg eq grades limited-range video luma; RGB brightness is not
			// simply 128 + .3*255. The known graded gray is approximately 213.
			for _, tc := range []struct{ frame, want int }{{7, 0}, {8, 128}, {18, 213}, {27, 128}, {28, 0}, {39, 0}} {
				want := float64(tc.want) * opacity
				at := tc.frame*size + (45*160+80)*3
				for _, actual := range raw[at : at+3] {
					if math.Abs(float64(actual)-want) > 6 {
						t.Fatalf("frame%d actual%v want%.1f", tc.frame, raw[at:at+3], want)
					}
				}
			}
		})
	}
}

func TestTimelineOverlayRationalSpeedUsesSelectedSourceAndOutputFrames(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	var pixels bytes.Buffer
	for ordinal := 1; ordinal <= 120; ordinal++ {
		for y := 0; y < 90; y++ {
			for x := 0; x < 160; x++ {
				value := byte(0)
				if ordinal&(1<<(x/20)) != 0 {
					value = 255
				}
				pixels.Write([]byte{value, value, value})
			}
		}
	}
	encode := exec.Command("ffmpeg", "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", "160x90", "-r", "30000/1001", "-i", "-", "-c:v", "ffv1", "-y", filepath.Join(root, "numbered.mkv"))
	encode.Stdin = &pixels
	if out, err := encode.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=160x90:r=30000/1001:d=3", "-c:v", "ffv1", "-y", filepath.Join(root, "black.mkv")).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	for _, speed := range []float64{.5, 1, 2} {
		t.Run(fmt.Sprintf("speed%g", speed), func(t *testing.T) {
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30000, Den: 1001}, Canvas: timelineCanvas{Width: 160, Height: 90}, DurationFrames: 40, Tracks: []timelineTrack{
				{ID: "v", Kind: "video", Clips: []timelineClip{{ID: "base", TrackID: "v", MediaID: "black", DurationFrames: 40, SourceOutFrame: 40}}},
				{ID: "upper", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "upper", TrackID: "upper", MediaID: "numbered", StartFrame: 8, DurationFrames: 20, SourceInFrame: 10, SourceOutFrame: 10 + int(20*speed), Speed: speed, Transform: &timelineTransform{Scale: 1}}}},
			}}
			filename := fmt.Sprintf("speed-%g.mp4", speed)
			result, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"black": "black.mkv", "numbered": "numbered.mkv"}, OutputPath: filename, SkipQA: true})
			if rpcErr != nil || result.(map[string]any)["ok"] != true {
				t.Fatalf("render: %v %+v", rpcErr, result)
			}
			raw, err := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(root, filename), "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
			const size = 160 * 90
			if err != nil || len(raw) != 40*size {
				t.Fatalf("decode: %v size%d", err, len(raw))
			}
			for frame := 0; frame < 40; frame++ {
				actual := 0
				for bit := 0; bit < 8; bit++ {
					if raw[frame*size+45*160+bit*20+10] > 128 {
						actual |= 1 << bit
					}
				}
				want := 0
				if frame >= 8 && frame < 28 {
					want = 11 + int(float64(frame-8)*speed)
				}
				if actual != want {
					t.Fatalf("frame%d source%d want%d", frame, actual, want)
				}
			}
		})
	}
}
