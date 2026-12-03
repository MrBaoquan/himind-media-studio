package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMediaFactGraphProjectsCanonicalOwnersWithoutCopyingState(t *testing.T) {
	root := t.TempDir()
	projectID := "project-media-facts"
	creativeID := "creative-1001"
	shotID := "shot01"
	takeID := "take01"
	artifactID := "artifact-delivery-01"

	mediaPath := filepath.Join(root, metadataDir, creativeDir, creativeID, "assets", shotID, "clip.mp4")
	if err := os.MkdirAll(filepath.Dir(mediaPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mediaPath, []byte("media-fact-fixture"), 0644); err != nil {
		t.Fatal(err)
	}
	mediaHash, err := fileSHA256(mediaPath)
	if err != nil {
		t.Fatal(err)
	}

	creative := creativePackage{
		Version: creativePackageVersion, ID: creativeID, Revision: 3, Status: "draft", Title: "统一事实夹具",
		Brief:  map[string]any{"creative_path": "drama", "title": "统一事实夹具"},
		Story:  map[string]any{"logline": "same facts"},
		Scenes: map[string]any{"items": []any{map[string]any{"id": "scene01", "location": "studio"}}},
		Assets: map[string]any{"items": []any{map[string]any{"id": "asset-definition-01", "type": "video", "kind": "video", "title": "主素材", "path": relativeWorkspacePath(root, mediaPath), "sha256": mediaHash}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{
			"id": shotID, "scene_id": "scene01", "status": "generated", "selected_take_id": takeID, "qa_status": "passed",
			"takes": []any{map[string]any{
				"id": takeID, "status": "selected", "kind": "video", "path": relativeWorkspacePath(root, mediaPath), "sha256": mediaHash, "qa_status": "passed",
				"qa": map[string]any{"status": "passed", "passed": true, "media_sha256": mediaHash},
			}},
		}}},
		Production: map[string]any{}, Links: map[string]any{"project_id": projectID},
		CreatedAt: "2026-11-10T00:00:00Z", UpdatedAt: "2026-11-10T00:00:01Z",
	}
	creative.Production["timeline_take_fingerprint"] = creativeTakeFingerprint(creative)
	creative.Production["timeline_stale"] = false
	creative.RawOwnerWriteForTest(t, root)

	projectItem := project{
		ID: projectID, Name: "统一事实项目", Mode: "code", Renderer: "browser-code",
		SourceCreativeID: creativeID, SourceCreativeRevision: creative.Revision, SourceCreativeHash: "creative-hash",
		CreatedAt: "2026-11-10T00:00:00Z", UpdatedAt: "2026-11-10T00:00:02Z", Revision: 2,
	}
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), projectItem); err != nil {
		t.Fatal(err)
	}

	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 2, Timebase: timelineTimebase{Num: 25, Den: 1}, DurationFrames: 50,
		Canvas: timelineCanvas{Width: 1080, Height: 1920},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Clips: []timelineClip{{
			ID: "clip01", MediaID: "media01", TrackID: "V1", StartFrame: 0, DurationFrames: 50, SourceOutFrame: 50,
			SourceCreativeID: creativeID, SourceShotID: shotID, SourceTakeID: takeID, SourceArtifactID: artifactID,
		}}}},
		Media: []timelineMediaRef{{ID: "media01", Kind: "video", URI: relativeWorkspacePath(root, mediaPath), SHA256: mediaHash, DurationFrames: 50}},
	}
	timelinePath := timelineStorePath(root, projectID)
	if err := writeJSON(timelinePath, timeline); err != nil {
		t.Fatal(err)
	}

	artifactPath := filepath.Join(root, metadataDir, artifactDir, artifactID+".mp4")
	if err := os.MkdirAll(filepath.Dir(artifactPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifactPath, []byte("delivery-fixture"), 0644); err != nil {
		t.Fatal(err)
	}
	deliveryHash, err := fileSHA256(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	delivery := artifact{
		ID: artifactID, Kind: "video/mp4", Title: "交付", Role: "delivery", Path: artifactPath,
		Size: int64(len("delivery-fixture")), SHA256: deliveryHash, ProjectID: projectID,
		CreatedAt: "2026-11-10T00:00:03Z", Renderer: "timeline-ffmpeg", Ready: true,
		Lineage: &renderLineage{TimelineRevision: 2, SourceCreativeID: creativeID, SourceCreativeRevision: creative.Revision},
	}
	if err := writeJSON(artifactPath+".json", delivery); err != nil {
		t.Fatal(err)
	}
	production := map[string]any{
		"schema": "himind.production-record.v1", "id": "production-media-facts", "revision": 1,
		"status": "reviewed", "creative": map[string]any{"creative_id": creativeID, "revision": creative.Revision},
		"deliverables": []any{map[string]any{"id": "delivery-record-01", "kind": "video/mp4", "path": relativeWorkspacePath(root, artifactPath), "sha256": deliveryHash}},
		"lineage":      map[string]any{"source_creative_id": creativeID, "parent_production_ids": []any{}, "source_manifest_ids": []any{}, "generator_manifest_ids": []any{}},
	}
	if err := writeJSON(filepath.Join(root, metadataDir, "productions", "production-media-facts", "production.json"), production); err != nil {
		t.Fatal(err)
	}

	before := countRegularFiles(t, filepath.Join(root, metadataDir))
	graph, rpcErr := buildMediaFactGraph(root, projectID, "")
	if rpcErr != nil {
		t.Fatalf("build graph: %s", rpcErr.Message)
	}
	after := countRegularFiles(t, filepath.Join(root, metadataDir))
	if before != after {
		t.Fatalf("read-only graph changed file count: before=%d after=%d", before, after)
	}
	if graph["state"] != "ready" || graph["read_only"] != true || graph["schema"] != mediaFactGraphSchemaV1 {
		t.Fatalf("unexpected graph envelope: %#v", graph)
	}
	if asString(graph["project_id"]) != projectID || asString(graph["creative_id"]) != creativeID {
		t.Fatalf("unexpected identity: %#v", graph)
	}
	counts := asMap(graph["counts"])
	if asInt(counts["shots"]) != 1 || asInt(counts["takes"]) != 1 || asInt(counts["timeline_clips"]) != 1 || asInt(counts["deliveries"]) != 1 {
		t.Fatalf("unexpected counts: %#v", counts)
	}
	deliveries := asMapSlice(graph["deliveries"])
	if len(deliveries) != 1 || len(asStringSlice(deliveries[0]["artifact_refs"])) != 1 || len(asStringSlice(deliveries[0]["production_refs"])) != 1 {
		t.Fatalf("delivery facts were not deduplicated by file identity: %#v", deliveries)
	}
	if len(asMapSlice(graph["mode_lenses"])) != 3 {
		t.Fatalf("expected three shared mode lenses: %#v", graph["mode_lenses"])
	}

	byCreative, rpcErr := buildMediaFactGraph(root, "", creativeID)
	if rpcErr != nil || asString(byCreative["project_id"]) != projectID {
		t.Fatalf("creative lookup did not resolve project: err=%v graph=%#v", rpcErr, byCreative)
	}
}

func TestMediaFactGraphBlocksDuplicateShotIdentity(t *testing.T) {
	root := t.TempDir()
	projectID := "project-duplicate-shot"
	creativeID := "creative-1002"
	creative := creativePackage{
		Version: creativePackageVersion, ID: creativeID, Revision: 1, Status: "draft", Title: "Duplicate",
		Brief: map[string]any{"creative_path": "source_cut"}, Story: map[string]any{}, Scenes: map[string]any{"items": []any{}}, Assets: map[string]any{"items": []any{}},
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "shot01", "takes": []any{map[string]any{"id": "take01", "status": "candidate"}}},
			map[string]any{"id": "shot01", "takes": []any{map[string]any{"id": "take02", "status": "candidate"}}},
		}},
		Production: map[string]any{}, Links: map[string]any{"project_id": projectID}, CreatedAt: "2026-11-10T00:00:00Z", UpdatedAt: "2026-11-10T00:00:01Z",
	}
	creative.RawOwnerWriteForTest(t, root)
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "Duplicate", SourceCreativeID: creativeID, SourceCreativeRevision: 1, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	graph, rpcErr := buildMediaFactGraph(root, projectID, "")
	if rpcErr != nil {
		t.Fatalf("build graph: %s", rpcErr.Message)
	}
	if graph["state"] != "blocked" || !hasMediaFactIssue(graph, "SHOT_ID_DUPLICATE", "error") {
		t.Fatalf("duplicate shot identity was not blocked: %#v", graph)
	}
}

func (item creativePackage) RawOwnerWriteForTest(t *testing.T, root string) {
	t.Helper()
	if err := writeJSON(filepath.Join(creativeRoot(root, item.ID), "creative.json"), item); err != nil {
		t.Fatal(err)
	}
}

func countRegularFiles(t *testing.T, root string) int {
	t.Helper()
	count := 0
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			count++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return count
}

func hasMediaFactIssue(graph map[string]any, code, severity string) bool {
	for _, item := range asMapSlice(graph["issues"]) {
		if asString(item["code"]) == code && asString(item["severity"]) == severity {
			return true
		}
	}
	return false
}
