package main

import (
	"path/filepath"
	"testing"
)

func TestProjectPreviewSummaryReturnsOnlyProjectDeliverables(t *testing.T) {
	root, id := t.TempDir(), "preview-sample"
	projectPath := filepath.Join(root, metadataDir, projectDir, id, "project.json")
	if err := writeJSON(projectPath, project{ID: id, Name: "预览样本", Recipe: map[string]any{"payload": "not needed by the library"}}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(timelineStorePath(root, id), timelineDoc{Revision: 21}); err != nil {
		t.Fatal(err)
	}
	entries := []artifact{
		{ID: "video-21", ProjectID: id, Kind: "video/mp4", Role: "delivery", Ready: true},
		{ID: "cover-20", ProjectID: id, Kind: "image/png", Role: "cover", Ready: true,
			Cover: &coverMetadata{State: "approved", VideoArtifactID: "video-20", TimelineRevision: 20}},
		{ID: "source", ProjectID: id, Kind: "video/mp4", Role: "source", Ready: true},
		{ID: "unavailable", ProjectID: id, Kind: "video/mp4", Role: "delivery"},
		{ID: "outside", ProjectID: "other-project", Kind: "video/mp4", Role: "delivery", Ready: true},
	}
	for _, item := range entries {
		if err := writeJSON(filepath.Join(root, metadataDir, artifactDir, item.ID+".json"), item); err != nil {
			t.Fatal(err)
		}
	}
	result, failure := projectPreviewSummary(requestInput{WorkspaceRoot: root, ProjectID: id})
	if failure != nil {
		t.Fatal(failure)
	}
	doc := result.(map[string]any)
	digest, err := fileSHA256(timelineStorePath(root, id))
	if err != nil || doc["timeline_revision"] != 21 || doc["timeline_sha256"] != digest || doc["timeline"] != nil || doc["recipe"] != nil {
		t.Fatalf("unexpected summary: %#v, %v", doc, err)
	}
	videos, covers := doc["videos"].([]artifact), doc["covers"].([]artifact)
	if len(videos) != 1 || videos[0].ID != "video-21" || len(covers) != 1 || covers[0].ID != "cover-20" ||
		covers[0].Cover.State != "approved" || covers[0].Cover.TimelineRevision != 20 {
		t.Fatalf("summary changed or mixed deliverables: %#v", doc)
	}
}
