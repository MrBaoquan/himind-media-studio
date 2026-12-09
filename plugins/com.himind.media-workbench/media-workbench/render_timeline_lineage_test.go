package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTimelineExportProject(t *testing.T) (string, project, timelineDoc, map[string]string) {
	t.Helper()
	root := t.TempDir()
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	mediaPath := makeColorClip(t, root, "lineage-source.mp4", "blue")
	item := project{
		ID: "lineage-project", Name: "Lineage project", Mode: "code", SourceHash: "sha256:project-source",
		SourceCreativeID: "creative-lineage", SourceCreativeRevision: 25, SourceCreativeHash: "creative-hash",
		RendererInputContractID: "science-sketch.scene-story", RendererInputContractVersion: "1.0.0",
		RendererInputProjection: codeDataProjectionScienceSceneStory, RendererInputDataSHA256: "a" + strings.Repeat("0", 63),
		RendererInputValidation: "verified",
	}
	creative := creativePackage{
		Version: creativePackageVersionV1, ID: item.SourceCreativeID, Revision: item.SourceCreativeRevision,
		Status: "approved", Title: "Lineage fixture", Brief: map[string]any{"goal": "lineage"},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot1", "selected_take_id": "take1", "takes": []any{map[string]any{"id": "take1", "sha256": "fixture"}}}}},
		Production: map[string]any{"duration_seconds": 1.0, "continuity_review_policy": "advisory"},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, metadataDir, projectDir, item.ID), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, item.ID, "project.json"), item); err != nil {
		t.Fatal(err)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 10, Den: 1},
		Canvas: timelineCanvas{Width: 160, Height: 90},
		Media:  []timelineMediaRef{{ID: "m1", Kind: "video", URI: "lineage-source.mp4"}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Clips: []timelineClip{{
			ID: "c1", MediaID: "m1", TrackID: "V1", StartFrame: 0, DurationFrames: 10, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1,
		}}}},
	}
	saved, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, Timeline: doc})
	if rpcErr != nil || saved.(map[string]any)["state"] != "ready" {
		t.Fatalf("save timeline: %v %#v", rpcErr, saved)
	}
	var persisted timelineDoc
	if err := readJSON(timelineStorePath(root, item.ID), &persisted); err != nil {
		t.Fatal(err)
	}
	return root, item, persisted, map[string]string{"m1": mediaPath}
}

func TestTimelineRenderRegistersCreativeAndTimelineLineage(t *testing.T) {
	root, item, doc, mediaPaths := setupTimelineExportProject(t)
	result, rpcErr := renderTimeline(root, requestInput{WorkspaceRoot: root, ProjectID: item.ID, Timeline: doc, MediaPaths: mediaPaths, DeliveryPreset: "master"})
	if rpcErr != nil {
		t.Fatalf("render timeline: %+v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "completed" {
		t.Fatalf("render state = %#v", payload)
	}
	artifactItem, ok := payload["artifact"].(artifact)
	if !ok {
		t.Fatalf("artifact payload = %#v", payload["artifact"])
	}
	lineage := artifactItem.Lineage
	if lineage == nil {
		t.Fatal("artifact lineage is missing")
	}
	if lineage.SourceCreativeID != item.SourceCreativeID || lineage.SourceCreativeRevision != item.SourceCreativeRevision || lineage.SourceCreativeHash != item.SourceCreativeHash {
		t.Fatalf("creative lineage mismatch: %#v", lineage)
	}
	if lineage.RendererInputContractID != item.RendererInputContractID || lineage.RendererInputProjection != item.RendererInputProjection || lineage.RendererInputDataSHA256 != item.RendererInputDataSHA256 {
		t.Fatalf("renderer input lineage mismatch: %#v", lineage)
	}
	timelineSHA, err := fileSHA256(timelineStorePath(root, item.ID))
	if err != nil {
		t.Fatal(err)
	}
	if lineage.TimelineRevision != doc.Revision || lineage.TimelineSHA256 != timelineSHA {
		t.Fatalf("timeline lineage mismatch: %#v", lineage)
	}
	var persisted artifact
	if err := readJSON(filepath.Join(root, metadataDir, artifactDir, artifactItem.ID+".mp4.json"), &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Lineage == nil || persisted.Lineage.TimelineRevision != doc.Revision || persisted.Lineage.SourceCreativeRevision != 25 {
		t.Fatalf("persisted artifact lineage mismatch: %#v", persisted.Lineage)
	}
	if persisted.DeliverySpec == nil || persisted.DeliverySpec.Preset != "master" ||
		persisted.DeliverySpec.Width != 160 || persisted.DeliverySpec.Height != 90 {
		t.Fatalf("expected probed output specification, got %#v", persisted.DeliverySpec)
	}
}

func TestTimelineRenderRejectsUnsavedPreview(t *testing.T) {
	root, item, doc, mediaPaths := setupTimelineExportProject(t)
	doc.Tracks[0].Clips[0].DurationFrames = 9
	before, err := os.ReadDir(filepath.Join(root, metadataDir, artifactDir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	result, rpcErr := renderTimeline(root, requestInput{WorkspaceRoot: root, ProjectID: item.ID, Timeline: doc, MediaPaths: mediaPaths, DeliveryPreset: "master"})
	if rpcErr != nil {
		t.Fatalf("render timeline: %+v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || !stringSliceContains(payload["blockers"].([]string), "TIMELINE_PREVIEW_STALE") {
		t.Fatalf("expected stale preview blocker, got %#v", payload)
	}
	after, err := os.ReadDir(filepath.Join(root, metadataDir, artifactDir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("stale preview created artifact files: before=%d after=%d", len(before), len(after))
	}
}

func stringSliceContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
