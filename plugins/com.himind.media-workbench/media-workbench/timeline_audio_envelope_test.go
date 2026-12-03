package main

import (
	"encoding/binary"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAudioExportFadesAndClipBoundaryAtBothSpeeds(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	for _, speed := range []float64{0.5, 1, 2} {
		t.Run(map[float64]string{0.5: "half", 1: "normal", 2: "double"}[speed], func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "tone.wav")
			cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=4", source)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("fixture: %v %s", err, out)
			}
			clip := timelineClip{ID: "audio", TrackID: "A1", MediaID: "tone", StartFrame: 0, DurationFrames: 30, SourceOutFrame: 120, Speed: speed,
				TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 12}, TransitionOut: &timelineTransition{Type: "fade", DurationFrames: 12}}
			doc := timelineDoc{Timebase: timelineTimebase{Num: 30, Den: 1}, Tracks: []timelineTrack{{ID: "A1", Kind: "audio", Clips: []timelineClip{clip}}}}
			args := []string{"-hide_banner", "-loglevel", "error"}
			filters, labels, _ := buildAudioFilters(root, requestInput{MediaPaths: map[string]string{"tone": "tone.wav"}}, doc, 30, 1, 0, &args)
			if len(filters) != 1 || len(labels) != 1 {
				t.Fatalf("audio route missing: %v", filters)
			}
			args = append(args, "-filter_complex", strings.Join(filters, ";"), "-map", labels[0], "-ac", "1", "-ar", "48000", "-f", "f32le", "pipe:1")
			data, err := exec.Command("ffmpeg", args...).Output()
			if err != nil {
				t.Fatalf("render: %v; %v", err, args)
			}
			samples := len(data) / 4
			if samples < 47900 || samples > 48100 {
				t.Fatalf("audio escaped declared one-second clip: %d samples", samples)
			}
			rms := func(start, end float64) float64 {
				from, to := int(start*48000), int(end*48000)
				sum := 0.0
				for i := from; i < to; i++ {
					v := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:])))
					sum += v * v
				}
				return math.Sqrt(sum / float64(to-from))
			}
			middle := rms(0.48, 0.52)
			if middle < 0.04 || rms(0.01, 0.03) >= middle*0.1 || rms(0.97, 0.99) >= middle*0.1 {
				t.Fatalf("fade endpoint waveform not attenuated: first=%g middle=%g last=%g", rms(0.01, 0.03), middle, rms(0.97, 0.99))
			}
		})
	}
}
