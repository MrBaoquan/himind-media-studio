package main

import (
	"bytes"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

// Encode the source frame index in eight black/white blocks. This catches
// real seek and clock errors which matching Timeline ranges cannot detect.
func TestTimelineExportNumberedFrameSplitContinuity(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	source := filepath.Join(root, "numbered.mkv")
	var pixels bytes.Buffer
	for frame := 0; frame < 240; frame++ {
		for y := 0; y < 90; y++ {
			for x := 0; x < 160; x++ {
				value := byte(0)
				if frame&(1<<(x/20)) != 0 {
					value = 255
				}
				pixels.Write([]byte{value, value, value})
			}
		}
	}
	encode := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "rawvideo", "-pixel_format", "rgb24", "-video_size", "160x90", "-framerate", "30", "-i", "-", "-c:v", "ffv1", "-y", source)
	encode.Stdin = &pixels
	if out, err := encode.CombinedOutput(); err != nil {
		t.Fatalf("source fixture: %v %s", err, out)
	}
	decode := func(path string) []int {
		t.Helper()
		out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", path, "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		const size = 160 * 90
		if len(out)%size != 0 {
			t.Fatal("invalid decoded size")
		}
		frames := make([]int, len(out)/size)
		for n := range frames {
			for bit := 0; bit < 8; bit++ {
				if out[n*size+16*160+bit*20+10] > 128 {
					frames[n] |= 1 << bit
				}
			}
		}
		return frames
	}
	for _, tc := range []struct {
		speed          float64
		cut, tolerance int
	}{{.5, 24, 0}, {1, 23, 0}, {2, 23, 0}, {.5, 23, 1}} {
		t.Run(fmt.Sprintf("%.1fx/cut%d", tc.speed, tc.cut), func(t *testing.T) {
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 80, Canvas: timelineCanvas{Width: 160, Height: 90}, Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "c", TrackID: "V1", MediaID: "m", DurationFrames: 80, SourceInFrame: 30, SourceOutFrame: 30 + int(math.Round(80*tc.speed)), Speed: tc.speed}}}}}
			split, b := applyTimelineCommands(doc, []timelineCommand{{Op: "blade", TrackID: "V1", ClipID: "c", AtFrame: tc.cut}})
			if len(b) > 0 {
				t.Fatal(b)
			}
			var sequences [][]int
			for i, timeline := range []timelineDoc{doc, split} {
				path := fmt.Sprintf("%.1f-%d-%d.mp4", tc.speed, tc.cut, i)
				result, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: timeline, MediaPaths: map[string]string{"m": "numbered.mkv"}, OutputPath: path})
				if rpcErr != nil {
					t.Fatal(rpcErr)
				}
				if result.(map[string]any)["ok"] != true {
					t.Fatalf("blocked export: %+v", result)
				}
				sequences = append(sequences, decode(filepath.Join(root, path)))
			}
			if len(sequences[0]) != 80 || len(sequences[1]) != 80 {
				t.Fatalf("duration changed: %d/%d", len(sequences[0]), len(sequences[1]))
			}
			if tc.speed == 1 && sequences[0][0] != 30 {
				t.Fatalf("inaccurate seek: got source %d want 30", sequences[0][0])
			}
			for frame, a := range sequences[0] {
				b := sequences[1][frame]
				if math.Abs(float64(a-b)) > float64(tc.tolerance) {
					t.Fatalf("frame %d: source %d vs %d, allowed %d", frame, a, b, tc.tolerance)
				}
			}
		})
	}
}
