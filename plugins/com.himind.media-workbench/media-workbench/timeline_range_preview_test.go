package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTimelineRangePreviewPreservesProgramTime(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	run := func(arguments ...string) []byte {
		t.Helper()
		output, err := exec.Command(ffmpeg, append([]string{"-hide_banner", "-loglevel", "error"}, arguments...)...).Output()
		if err != nil {
			detail := ""
			if processError, ok := err.(*exec.ExitError); ok {
				detail = string(processError.Stderr)
			}
			t.Fatalf("ffmpeg: %v %s", err, detail)
		}
		return output
	}
	for _, color := range []string{"red", "blue"} {
		run("-f", "lavfi", "-i", "color="+color+":s=160x90:r=30:d=1", "-c:v", "libx264", "-y", filepath.Join(root, color+".mp4"))
	}
	run("-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=0.4", "-y", filepath.Join(root, "tone.wav"))
	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 1, Timebase: timelineTimebase{Num: 30, Den: 1},
		DurationFrames: 60, Canvas: timelineCanvas{Width: 160, Height: 90},
		Tracks: []timelineTrack{
			{ID: "v", Kind: "video", Clips: []timelineClip{
				{ID: "left", TrackID: "v", MediaID: "red", DurationFrames: 30, SourceOutFrame: 30},
				{ID: "right", TrackID: "v", MediaID: "blue", StartFrame: 30, DurationFrames: 30, SourceOutFrame: 30, TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 6}},
			}},
			{ID: "a", Kind: "audio", Index: 1, Clips: []timelineClip{
				{ID: "beep", TrackID: "a", MediaID: "tone", StartFrame: 30, DurationFrames: 12, SourceOutFrame: 12},
			}},
		},
	}
	request := requestInput{WorkspaceRoot: root, Timeline: timeline, MediaPaths: map[string]string{"red": "red.mp4", "blue": "blue.mp4", "tone": "tone.wav"}, StartFrame: 25, DurationFrames: 20}
	before, _ := json.Marshal(timeline)
	result, rpcErr := timelineRangePreviewCapability(request)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || payload["start_frame"] != 25 || payload["duration_frames"] != 20 || payload["has_audio"] != true {
		t.Fatalf("unexpected preview response: %v", payload)
	}
	path := filepath.Join(root, payload["path"].(string))
	video := run("-i", path, "-an", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	const frameSize = 160 * 90 * 3
	if got := len(video) / frameSize; got != 20 {
		t.Fatalf("decoded %d frames, want 20", got)
	}
	for _, frame := range []int{25, 32, 36, 44} {
		still, err := timelineFrameCapability(requestInput{WorkspaceRoot: root, Timeline: timeline, MediaPaths: request.MediaPaths, StartFrame: frame})
		if err != nil {
			t.Fatal(err)
		}
		expected := run("-i", filepath.Join(root, still.(map[string]any)["path"].(string)), "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
		if len(expected) != frameSize {
			t.Fatalf("invalid still size %d", len(expected))
		}
		actual := video[(frame-25)*frameSize : (frame-24)*frameSize]
		var difference float64
		for i := range expected {
			difference += math.Abs(float64(expected[i]) - float64(actual[i]))
		}
		if mean := difference / frameSize; mean > 3 {
			t.Fatalf("source frame %d differs from range frame, mean difference %.2f", frame, mean)
		}
	}
	after, _ := json.Marshal(request.Timeline)
	if string(before) != string(after) {
		t.Fatal("preview changed the timeline")
	}
	audio := run("-i", path, "-vn", "-ac", "1", "-ar", "48000", "-f", "u8", "-")
	if len(audio) < 30000 || len(audio) > 33024 {
		t.Fatalf("unexpected audio length %d", len(audio))
	}
	energy := func(start, end int) float64 {
		var sum float64
		for _, sample := range audio[start:end] {
			sum += math.Abs(float64(sample) - 128)
		}
		return sum / float64(end-start)
	}
	if quiet, tone := energy(0, 5000), energy(10000, 15000); quiet > 0.5 || tone < 2 {
		t.Fatalf("audio should start at its program-time offset, silence %.2f tone %.2f", quiet, tone)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, artifactDir)); !os.IsNotExist(err) {
		t.Fatal("range preview registered a delivery")
	}
	for _, invalid := range []requestInput{
		{WorkspaceRoot: root, Timeline: timeline, StartFrame: 59, DurationFrames: 2},
		{WorkspaceRoot: root, Timeline: timeline, StartFrame: -1, DurationFrames: 1},
		{WorkspaceRoot: root, Timeline: timeline, StartFrame: 25, DurationFrames: 20, MediaPaths: map[string]string{"red": "missing.mp4"}},
	} {
		if _, err := timelineRangePreviewCapability(invalid); err == nil {
			t.Fatalf("invalid range or media accepted: start=%d length=%d", invalid.StartFrame, invalid.DurationFrames)
		}
	}
}
