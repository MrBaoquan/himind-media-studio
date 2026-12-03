package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAudioBusUsesProgramTempoFadesSoloAndIsolatedReports(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	source := filepath.Join(root, "tone.wav")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=8", source).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	paths := map[string]string{"tone": "tone.wav"}
	previous := ""
	var previousBytes []byte
	for _, speed := range []float64{0.5, 1, 2} {
		t.Run(fmt.Sprintf("speed%g", speed), func(t *testing.T) {
			clip := timelineClip{ID: "voice", TrackID: "voice", MediaID: "tone", StartFrame: 30, DurationFrames: 60, SourceInFrame: 30, SourceOutFrame: 30 + int(60*speed), Speed: speed, VolumeDB: -6,
				TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 12}, TransitionOut: &timelineTransition{Type: "fade", DurationFrames: 12}}
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30000, Den: 1001}, DurationFrames: 150, Canvas: timelineCanvas{Width: 160, Height: 90},
				Tracks: []timelineTrack{{ID: "voice", Kind: "audio", Role: "narration", Solo: true, Muted: true, VolumeDB: 6, Clips: []timelineClip{clip}},
					{ID: "other", Kind: "audio", Role: "voice", Clips: []timelineClip{{ID: "excluded", TrackID: "other", MediaID: "tone", StartFrame: 0, DurationFrames: 30, SourceOutFrame: 30}}}}}
			before, _ := json.Marshal(doc)
			value, rpcErr := timelineAudioBusInspectCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: paths})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			result := value.(map[string]any)
			if result["state"] != "ready" || result["dialogue_window_count"] != 1 || result["dialogue_dominant_count"] != 1 || result["dialogue_dominance"] != "passed" {
				t.Fatalf("audible solo narration with no competing bus must dominate: %#v", result)
			}
			window := result["dialogue_windows"].([]audioBusWindow)[0]
			if window.ClipID != "voice" || math.Abs(window.StartSeconds-1.001) > .0001 || math.Abs(window.DurationSeconds-2.002) > .0001 || window.SFXLUFS != -90 || window.MusicLUFS != -90 {
				t.Fatalf("program-time window and silent buses incorrect: %+v", window)
			}
			stem := result["stems"].(map[string]string)["voice"]
			if stem == previous {
				t.Fatal("new inspection overwrote the previous report")
			}
			if previous != "" {
				after, _ := os.ReadFile(filepath.Join(root, previous))
				if !bytes.Equal(after, previousBytes) {
					t.Fatal("earlier inspection file changed")
				}
			}
			data, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", filepath.Join(root, stem), "-ac", "1", "-ar", "48000", "-f", "f32le", "pipe:1").Output()
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(float64(len(data)/4)/48000-5.005) > .001 {
				t.Fatalf("stem must retain full sequence including trailing silence: %d samples", len(data)/4)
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
			middle := rms(1.8, 2.2)
			if middle < .07 || middle > .10 || rms(0, .9) > .0001 || rms(3.1, 4.9) > .0001 || rms(1.01, 1.03) >= middle*.1 || rms(2.97, 2.99) >= middle*.1 {
				t.Fatalf("actual stem timing/fade/gain mismatch: start%g middle%g tail%g", rms(1.01, 1.03), middle, rms(3.1, 4.9))
			}
			after, _ := json.Marshal(doc)
			if !bytes.Equal(before, after) {
				t.Fatal("inspection mutated Timeline")
			}
			previous = stem
			previousBytes, _ = os.ReadFile(filepath.Join(root, stem))
		})
	}
}

func TestAudioBusMissingMediaAndMeasurementsDoNotReportSuccess(t *testing.T) {
	root := t.TempDir()
	doc := timelineDoc{Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 60, Canvas: timelineCanvas{Width: 160, Height: 90}, Tracks: []timelineTrack{{ID: "voice", Kind: "audio", Role: "voice", Clips: []timelineClip{{ID: "v", TrackID: "voice", MediaID: "missing", DurationFrames: 60, SourceOutFrame: 60}}}}}
	if _, rpcErr := timelineAudioBusInspectCapability(requestInput{WorkspaceRoot: root, Timeline: doc}); rpcErr == nil {
		t.Fatal("missing audible media silently produced a ready report")
	}
	if value, err := measureAudioWindow(root, "", 0, 2); err != nil || value != -90 {
		t.Fatalf("absent bus must mean silence: %g %v", value, err)
	}
	if _, err := measureAudioWindow(root, "missing.wav", 0, 2); err == nil {
		t.Fatal("failed measurement returned success")
	}
	doc.Tracks[0].Muted = true
	value, rpcErr := timelineAudioBusInspectCapability(requestInput{WorkspaceRoot: root, Timeline: doc})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := value.(map[string]any)
	if result["dialogue_window_count"] != 0 || result["dialogue_dominance"] == "passed" {
		t.Fatalf("muted-only voice invented a dialogue window or pass: %#v", result)
	}
}
