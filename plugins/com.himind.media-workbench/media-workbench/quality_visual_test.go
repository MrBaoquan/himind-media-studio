package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisualDetectorParsers(t *testing.T) {
	if got := parseFrameRate("30000/1001"); math.Abs(got-29.97002997) > 0.001 {
		t.Fatalf("parseFrameRate = %v", got)
	}
	if got := countDetectorEvents("black_start:1.2 black_end:2.0 black_start:3.0", "black_start"); got != 2 {
		t.Fatalf("black events = %d", got)
	}
	if got := countDetectorEvents("freeze_start: 5.0 freeze_end: 7.0", "freeze_start"); got != 1 {
		t.Fatalf("freeze events = %d", got)
	}
	output := "[Parsed_ebur128_0] I: -22.2 LUFS\n[Parsed_ebur128_0] Peak: -13.6 dBFS\n"
	if got := lastFloatMatch(output, `I:\s*(-?\d+(?:\.\d+)?)\s*LUFS`); math.Abs(got+22.2) > 0.001 {
		t.Fatalf("integrated loudness = %v", got)
	}
	if got := lastFloatMatch(output, `Peak:\s*(-?\d+(?:\.\d+)?)\s*dBFS`); math.Abs(got+13.6) > 0.001 {
		t.Fatalf("true peak = %v", got)
	}
	times := parseTimeList("1.5, 5, 9")
	if len(times) != 3 || times[0] != 1.5 || times[2] != 9 {
		t.Fatalf("parseTimeList = %#v", times)
	}
	relative := relativeSampleTimes(30)
	if len(relative) != 3 || math.Abs(relative[0]-4.5) > 0.001 || math.Abs(relative[1]-15) > 0.001 || math.Abs(relative[2]-25.5) > 0.001 {
		t.Fatalf("relativeSampleTimes = %#v", relative)
	}
}

func TestApplyVisualQuality(t *testing.T) {
	passed := &job{}
	applyVisualQuality(passed, visualReport{OK: true})
	if passed.QualityStatus != "passed" || passed.QualityReport == nil {
		t.Fatalf("passed quality = %+v", passed)
	}
	warned := &job{}
	applyVisualQuality(warned, visualReport{OK: true, Warnings: []string{"freeze"}})
	if warned.QualityStatus != "warning" {
		t.Fatalf("warning quality = %+v", warned)
	}
	failed := &job{}
	applyVisualQuality(failed, visualReport{OK: false})
	if failed.QualityStatus != "failed" {
		t.Fatalf("failed quality = %+v", failed)
	}
}

func TestRecordVisualQualityArtifactBindsExactFileAndWarnings(t *testing.T) {
	root := t.TempDir()
	video := filepath.Join(root, metadataDir, artifactDir, "artifact-quality-bind.mp4")
	if err := os.MkdirAll(filepath.Dir(video), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(video, []byte("quality-bind-video"), 0644); err != nil {
		t.Fatal(err)
	}
	item, err := makeArtifact("artifact-quality-bind", "video/mp4", video, "project-quality-bind", "timeline-ffmpeg", true)
	if err != nil {
		t.Fatal(err)
	}
	report := visualReport{OK: true, Warnings: []string{"intentional hold"}, Metrics: map[string]any{"frames": 1020}, Checks: []visualCheck{{ID: "frames", Status: "passed", Level: "error", Detail: "1020 frames"}}}
	recorded, rpcErr := recordVisualQualityArtifact(root, "project-quality-bind", item.ID, item.SHA256, report)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if recorded.QualityStatus != "warning" || recorded.QualityReport["ok"] != true {
		t.Fatalf("recorded quality mismatch: %#v", recorded)
	}
	var persisted artifact
	if err := readJSON(video+".json", &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.QualityStatus != "warning" || persisted.QualityReport["ok"] != true {
		t.Fatalf("quality report was not persisted: %#v", persisted)
	}
	if _, rpcErr := recordVisualQualityArtifact(root, "project-quality-bind", item.ID, strings.Repeat("0", 64), report); rpcErr == nil {
		t.Fatal("stale artifact hash should be rejected")
	}
	if _, rpcErr := recordVisualQualityArtifact(root, "another-project", item.ID, item.SHA256, report); rpcErr == nil {
		t.Fatal("artifact from another project should be rejected")
	}
}
