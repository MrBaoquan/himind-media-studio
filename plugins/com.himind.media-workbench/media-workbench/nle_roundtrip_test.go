package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func roundtripFixture(t *testing.T, label string) (string, string, timelineDoc, string) {
	t.Helper()
	root := t.TempDir()
	projectID := "roundtrip-project"
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "Roundtrip", CreatedAt: now(), UpdatedAt: now(), Revision: 1}); err != nil {
		t.Fatal(err)
	}
	mediaPath := filepath.Join(root, "media", "aerial.mp4")
	if err := os.MkdirAll(filepath.Dir(mediaPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mediaPath, []byte("roundtrip-video"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, err := fileSHA256(mediaPath)
	if err != nil {
		t.Fatal(err)
	}
	base := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 3,
		Timebase: timelineTimebase{Num: 50, Den: 1}, DurationFrames: 50,
		Canvas: timelineCanvas{Width: 2160, Height: 3840},
		Media:  []timelineMediaRef{{ID: "media-aerial", Kind: "video", URI: "media/aerial.mp4", SHA256: hash}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Clips: []timelineClip{{ID: "clip-old", MediaID: "media-aerial", TrackID: "V1", DurationFrames: 50, SourceOutFrame: 50, Speed: 1}}}},
	}
	if err := writeJSON(timelineStorePath(root, projectID), base); err != nil {
		t.Fatal(err)
	}
	otio := map[string]any{
		"OTIO_SCHEMA": "Timeline.1",
		"metadata":    map[string]any{"Resolve_OTIO": map[string]any{"Resolve OTIO Meta Version": "1.0"}},
		"tracks": map[string]any{
			"OTIO_SCHEMA": "Stack.1",
			"markers": []any{map[string]any{
				"OTIO_SCHEMA": "Marker.2", "name": "Roundtrip Marker", "color": "BLUE",
				"metadata":     map[string]any{"Resolve_OTIO": map[string]any{"Note": "changed in Resolve"}},
				"marked_range": map[string]any{"OTIO_SCHEMA": "TimeRange.1", "start_time": map[string]any{"OTIO_SCHEMA": "RationalTime.1", "rate": 50, "value": 25}, "duration": map[string]any{"OTIO_SCHEMA": "RationalTime.1", "rate": 50, "value": 1}},
			}},
			"children": []any{map[string]any{
				"OTIO_SCHEMA": "Track.1", "name": "Video 1", "kind": "Video",
				"children": []any{map[string]any{
					"OTIO_SCHEMA": "Clip.2", "name": "aerial.mp4",
					"source_range":               map[string]any{"OTIO_SCHEMA": "TimeRange.1", "start_time": map[string]any{"OTIO_SCHEMA": "RationalTime.1", "rate": 50, "value": 10}, "duration": map[string]any{"OTIO_SCHEMA": "RationalTime.1", "rate": 50, "value": 60}},
					"media_references":           map[string]any{"DEFAULT_MEDIA": map[string]any{"OTIO_SCHEMA": "ExternalReference.1", "target_url": mediaPath}},
					"active_media_reference_key": "DEFAULT_MEDIA",
					"metadata":                   map[string]any{"Resolve_OTIO": map[string]any{"Link Group ID": 1}},
					"effects":                    []any{},
				}},
			}},
		},
	}
	otioData, err := json.MarshalIndent(otio, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	otioPath := filepath.Join(root, "roundtrip", label+".otio")
	if err := os.MkdirAll(filepath.Dir(otioPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otioPath, otioData, 0644); err != nil {
		t.Fatal(err)
	}
	return root, projectID, base, otioPath
}

func TestNleRoundtripImportsStandardOTIOAsNewRevision(t *testing.T) {
	root, projectID, base, otioPath := roundtripFixture(t, "timeline")
	baseHash, err := timelineDocumentSHA256(base)
	if err != nil {
		t.Fatal(err)
	}
	result, rpcErr := nleRoundtripApplyCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Path: otioPath, ExpectedRevision: base.Revision, ExpectedTimelineSHA256: baseHash, SessionID: "nle-roundtrip-one"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || payload["revision"] != base.Revision+1 || payload["clip_count"] != 1 || payload["marker_count"] != 2 {
		t.Fatalf("unexpected roundtrip result: %#v", payload)
	}
	timeline := payload["timeline"].(timelineDoc)
	if timeline.Revision != base.Revision+1 || len(timeline.Markers) != 2 || timeline.DurationFrames != 60 {
		t.Fatalf("unexpected imported timeline: %#v", timeline)
	}
	if timeline.Tracks[0].Clips[0].SourceInFrame != 10 || timeline.Tracks[0].Clips[0].SourceOutFrame != 70 {
		t.Fatalf("source range not preserved: %#v", timeline.Tracks[0].Clips[0])
	}
	manifest, err := workspaceFile(root, payload["manifest_path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(manifest); err != nil {
		t.Fatalf("roundtrip manifest missing: %v", err)
	}
}

func TestNleRoundtripRejectsBaseTimelineHashConflict(t *testing.T) {
	root, projectID, base, otioPath := roundtripFixture(t, "conflict")
	result, rpcErr := nleRoundtripApplyCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Path: otioPath, ExpectedRevision: base.Revision, ExpectedTimelineSHA256: "wrong-hash", SessionID: "nle-roundtrip-two"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || len(payload["blockers"].([]string)) != 1 || payload["blockers"].([]string)[0] != "TIMELINE_HASH_CONFLICT: the base timeline changed before round-trip import" {
		t.Fatalf("hash conflict should block: %#v", payload)
	}
	var current timelineDoc
	if err := readJSON(timelineStorePath(root, projectID), &current); err != nil {
		t.Fatal(err)
	}
	if current.Revision != base.Revision {
		t.Fatalf("conflict must not overwrite timeline: %#v", current)
	}
}
