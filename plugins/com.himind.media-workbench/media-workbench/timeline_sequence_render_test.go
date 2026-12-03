package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTimelineExportKeepsAbsoluteFramesGapsAndSound(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	for _, den := range []int{1, 1001} {
		num := 30
		if den == 1001 {
			num = 30000
		}
		t.Run(fmt.Sprintf("%d_%d", num, den), func(t *testing.T) {
			root := t.TempDir()
			var pixels bytes.Buffer
			for n := 1; n <= 120; n++ {
				for y := 0; y < 90; y++ {
					for x := 0; x < 160; x++ {
						value := byte(0)
						if n&(1<<(x/20)) != 0 {
							value = 255
						}
						pixels.Write([]byte{value, value, value})
					}
				}
			}
			encode := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", "160x90", "-r", fmt.Sprintf("%d/%d", num, den), "-i", "-", "-c:v", "ffv1", "-y", filepath.Join(root, "source.mkv"))
			encode.Stdin = &pixels
			if out, err := encode.CombinedOutput(); err != nil {
				t.Fatalf("fixture: %v %s", err, out)
			}
			if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=0.2", "-y", filepath.Join(root, "pulse.wav")).CombinedOutput(); err != nil {
				t.Fatalf("audio fixture: %v %s", err, out)
			}
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: num, Den: den}, Canvas: timelineCanvas{Width: 160, Height: 90}, DurationFrames: 112, Tracks: []timelineTrack{
				{ID: "v", Kind: "video", Clips: []timelineClip{
					{ID: "a", TrackID: "v", MediaID: "m", StartFrame: 8, DurationFrames: 20, SourceInFrame: 10, SourceOutFrame: 20, Speed: .5},
					{ID: "b", TrackID: "v", MediaID: "m", StartFrame: 40, DurationFrames: 20, SourceInFrame: 30, SourceOutFrame: 50, Speed: 1, TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 6}},
					{ID: "c", TrackID: "v", MediaID: "m", StartFrame: 60, DurationFrames: 20, SourceInFrame: 50, SourceOutFrame: 90, Speed: 2, TransitionIn: &timelineTransition{Type: "dissolve", DurationFrames: 6}},
					{ID: "d", TrackID: "v", MediaID: "m", StartFrame: 80, DurationFrames: 20, SourceInFrame: 90, SourceOutFrame: 110, Speed: 1, TransitionOut: &timelineTransition{Type: "fade", DurationFrames: 6}},
				}},
				{ID: "a", Kind: "audio", Clips: []timelineClip{{ID: "pulse", TrackID: "a", MediaID: "sound", StartFrame: 80, DurationFrames: 4, SourceOutFrame: 4}}},
			}}
			before, _ := json.Marshal(doc)
			paths := map[string]string{"m": "source.mkv", "sound": "pulse.wav"}
			result, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths, OutputPath: "sequence.mp4", SkipQA: true})
			if rpcErr != nil || result.(map[string]any)["ok"] != true {
				t.Fatalf("export: %v %+v", rpcErr, result)
			}
			if seconds := result.(map[string]any)["duration_seconds"].(float64); math.Abs(seconds-112*float64(den)/float64(num)) > 1e-9 {
				t.Fatalf("wrong duration: %f", seconds)
			}
			decoded, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", filepath.Join(root, "sequence.mp4"), "-an", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
			const size = 160 * 90
			if err != nil || len(decoded) != 112*size {
				t.Fatalf("decode: %v frames=%f want112", err, float64(len(decoded))/size)
			}
			ordinal := func(frame int) int {
				value := 0
				for bit := 0; bit < 8; bit++ {
					if decoded[frame*size+16*160+bit*20+10] > 128 {
						value |= 1 << bit
					}
				}
				return value
			}
			for _, span := range [][2]int{{0, 8}, {28, 40}, {100, 112}} {
				for frame := span[0]; frame < span[1]; frame++ {
					if ordinal(frame) != 0 {
						t.Fatalf("gap frame%d shows source%d", frame, ordinal(frame))
					}
				}
			}
			for frame := 8; frame < 28; frame++ {
				if want := 11 + (frame-8)/2; ordinal(frame) != want {
					t.Fatalf("0.5x frame%d source%d want%d", frame, ordinal(frame), want)
				}
			}
			for _, span := range []struct{ start, end, source, speed int }{{46, 60, 37, 1}, {66, 80, 63, 2}, {80, 94, 91, 1}} {
				for frame := span.start; frame < span.end; frame++ {
					if want := span.source + (frame-span.start)*span.speed; ordinal(frame) != want {
						t.Fatalf("absolute frame%d source%d want%d", frame, ordinal(frame), want)
					}
				}
			}
			if ordinal(40) != 0 {
				t.Fatal("incoming transition after a gap must begin from black")
			}
			if value := decoded[43*size+16*160+5*20+10]; value < 70 || value > 190 {
				t.Fatalf("gap fade has no intermediate blend: %d", value)
			}
			if ordinal(60) != 50 {
				t.Fatalf("adjacent dissolve must start with the held outgoing source49, got%d", ordinal(60))
			}
			if value := decoded[63*size+16*160+10]; value < 70 || value > 190 {
				t.Fatalf("adjacent dissolve has no intermediate blend: %d", value)
			}
			if decoded[99*size+16*160+6*20+10] >= decoded[94*size+16*160+6*20+10] {
				t.Fatal("outgoing fade did not decrease a white source block")
			}
			audio, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", filepath.Join(root, "sequence.mp4"), "-vn", "-ac", "1", "-ar", "48000", "-f", "f32le", "-").Output()
			if err != nil {
				t.Fatal(err)
			}
			first := -1
			for i := 0; i+4 <= len(audio); i += 4 {
				if math.Abs(float64(math.Float32frombits(binary.LittleEndian.Uint32(audio[i:])))) > .01 {
					first = i / 4
					break
				}
			}
			if first < 0 || math.Abs(float64(first)/48000-80*float64(den)/float64(num)) > .02 {
				t.Fatalf("audio moved: first pulse=%f expected=%f", float64(first)/48000, 80*float64(den)/float64(num))
			}
			frameResult, frameErr := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths, StartFrame: 111})
			if frameErr != nil || frameResult.(map[string]any)["sequence_frames"] != 112 {
				t.Fatalf("last gap frame verification: %v %+v", frameErr, frameResult)
			}
			after, _ := json.Marshal(doc)
			if !bytes.Equal(before, after) {
				t.Fatal("export mutated Timeline")
			}
		})
	}
}
