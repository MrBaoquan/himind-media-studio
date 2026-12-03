package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNextMasteringAdjustment(t *testing.T) {
	tests := []struct {
		name       string
		lufs       float64
		peak       float64
		targetLUFS float64
		apply      bool
		gain       float64
		reason     string
	}{
		{name: "both targets met", lufs: -16.20, peak: -1.58, targetLUFS: -16, apply: false},
		{name: "loudness met peak exceeded", lufs: -16.20, peak: -1.27, targetLUFS: -16, apply: true, gain: -0.33, reason: "true_peak"},
		{name: "lower peak gain also corrects loudness", lufs: -14.50, peak: -0.80, targetLUFS: -16, apply: true, gain: -1.50, reason: "loudness+true_peak"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := nextMasteringAdjustment(test.lufs, test.peak, test.targetLUFS)
			if got.Apply != test.apply {
				t.Fatalf("Apply = %v, want %v", got.Apply, test.apply)
			}
			if got.Reason != test.reason {
				t.Fatalf("Reason = %q, want %q", got.Reason, test.reason)
			}
			if diff := got.GainDB - test.gain; diff < -0.0001 || diff > 0.0001 {
				t.Fatalf("GainDB = %.4f, want %.4f", got.GainDB, test.gain)
			}
		})
	}
}

func TestMasteringTargetsRequireLoudnessAndPeak(t *testing.T) {
	tests := []struct {
		name string
		lufs float64
		peak float64
		met  bool
	}{
		{name: "loudness only fails peak gate", lufs: -16.20, peak: -1.27, met: false},
		{name: "peak corrected but loudness still outside gate", lufs: -17.20, peak: -1.58, met: false},
		{name: "both gates met", lufs: -16.20, peak: -1.58, met: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := masteringTargetsMet(test.lufs, test.peak, -16); got != test.met {
				t.Fatalf("masteringTargetsMet() = %v, want %v", got, test.met)
			}
		})
	}
}

func makeColorClip(t *testing.T, dir, name, color string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c="+color+":s=160x90:d=1:r=10", "-pix_fmt", "yuv420p", "-fflags", "+bitexact", "-flags:v", "+bitexact", "-map_metadata", "-1", "-y", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture %s: %v: %s", name, err, output)
	}
	return path
}

func TestTimelineMixCombinesClassroomSoundWithMusic(t *testing.T) {
	graph := buildAudioMixFilter([]string{"[classroom]", "[score]"}, []string{"ambience", "music"}, -16)
	if len(graph) != 2 || graph[0] != "[classroom][score]amix=inputs=2:duration=longest:normalize=0[loudin]" {
		t.Fatalf("classroom and music must both feed the final mix: %v", graph)
	}
}

func TestTimelineExportDeterministic(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	m1 := makeColorClip(t, root, "a.mp4", "red")
	m2 := makeColorClip(t, root, "b.mp4", "green")
	m3 := makeColorClip(t, root, "c.mp4", "blue")
	_ = m1
	_ = m2
	_ = m3
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 10, Den: 1},
		Canvas: timelineCanvas{Width: 160, Height: 90},
		Media: []timelineMediaRef{
			{ID: "m1", Kind: "video", URI: "a.mp4", SourceManifestRef: "src-a"},
			{ID: "m2", Kind: "video", URI: "b.mp4", SourceManifestRefs: []string{"src-b", "src-a"}},
			{ID: "m3", Kind: "video", URI: "c.mp4"},
		},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Clips: []timelineClip{
			{ID: "c1", MediaID: "m1", TrackID: "V1", StartFrame: 0, DurationFrames: 5, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1},
			{ID: "c2", MediaID: "m2", TrackID: "V1", StartFrame: 5, DurationFrames: 5, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1},
			{ID: "c3", MediaID: "m3", TrackID: "V1", StartFrame: 10, DurationFrames: 5, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1},
		}}},
	}
	media := map[string]string{"m1": "a.mp4", "m2": "b.mp4", "m3": "c.mp4"}
	first, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: media, OutputPath: "out1.mp4"})
	if rpcErr != nil {
		t.Fatalf("export 1: %+v", rpcErr)
	}
	second, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: media, OutputPath: "out2.mp4"})
	if rpcErr != nil {
		t.Fatalf("export 2: %+v", rpcErr)
	}
	a := first.(map[string]any)
	b := second.(map[string]any)
	if a["clip_count"] != 3 {
		t.Fatalf("clip_count = %v", a["clip_count"])
	}
	refs := a["source_manifest_refs"].([]string)
	if len(refs) != 2 || refs[0] != "src-a" || refs[1] != "src-b" {
		t.Fatalf("export lineage should be unique, ordered, and include each used source: %#v", refs)
	}
	if a["sha256"] != b["sha256"] {
		t.Fatalf("non-deterministic: %v vs %v", a["sha256"], b["sha256"])
	}
	if _, err := os.Stat(filepath.Join(root, "out1.mp4")); err != nil {
		t.Fatal(err)
	}
}
func TestTimelineExportTransitionNormalizesXfadeTimebase(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	_ = makeColorClip(t, root, "a.mp4", "red")
	_ = makeColorClip(t, root, "b.mp4", "blue")
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 10, Den: 1},
		Canvas: timelineCanvas{Width: 160, Height: 90},
		Media:  []timelineMediaRef{{ID: "m1", Kind: "video", URI: "a.mp4"}, {ID: "m2", Kind: "video", URI: "b.mp4"}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Clips: []timelineClip{
			{ID: "c1", MediaID: "m1", TrackID: "V1", StartFrame: 0, DurationFrames: 10, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1},
			{ID: "c2", MediaID: "m2", TrackID: "V1", StartFrame: 10, DurationFrames: 10, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1, TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 2}},
		}}},
	}
	result, rpcErr := timelineExportCapability(requestInput{
		WorkspaceRoot: root, Timeline: doc,
		MediaPaths: map[string]string{"m1": "a.mp4", "m2": "b.mp4"},
		OutputPath: "transition.mp4", DeliveryPreset: "master",
	})
	if rpcErr != nil {
		t.Fatalf("transition export: %+v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || payload["clip_count"] != 2 {
		t.Fatalf("unexpected transition export payload: %#v", payload)
	}
	if _, err := os.Stat(filepath.Join(root, "transition.mp4")); err != nil {
		t.Fatal(err)
	}
}
